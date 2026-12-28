// Command dogear finds out how a web form loses what people typed.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/navingamage/dogear/internal/demo"
	"github.com/navingamage/dogear/internal/draft"
	"github.com/navingamage/dogear/internal/mishap"
	"github.com/navingamage/dogear/internal/report"
)

// Version is set at build time. A copy from `go install` knows its own.
var Version = "dev"

const usage = `dogear finds out how your form loses what people typed.

  dogear check <url>    fill in the form, let things go wrong, count what survives
  dogear list           describe the mishaps
  dogear demo           try it on two built-in forms
  dogear script         print a script that keeps half-finished answers
  dogear version

Flags for check:
  --submit-to <host>       allow a host that is not on this machine or network
  --cookie <n=v>           a cookie to arrive with, to get past a sign-in (repeatable)
  --form <css>             which form, when the page has several
  --step <n>               test this step of a longer form, answering the ones before
  --settle <time>          wait for an autosave after the last answer (default 1s)
  --only <id,id>           try only some of the mishaps
  --allow <id,id>          losses you accept, so they do not fail the check
  --html <file>            also write a report with pictures, to show other people
  --workers <n>            mishaps at a time (default 4)
  --timeout <time>         longest wait for any one page (default 20s)
  --json                   print the report as JSON

Flags for demo:
  --serve                  only start the two forms, so you can try them yourself

Exit status: 0 nothing was lost or left behind, 1 something was, 2 the check could not run.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(errw, usage)
		return 2
	}
	switch args[0] {
	case "check":
		return check(args[1:], out, errw)
	case "list":
		for _, m := range mishap.List() {
			fmt.Fprintf(out, "%-9s %s\n", m[0], m[1])
		}
		return 0
	case "script":
		fmt.Fprint(out, draft.Script)
		return 0
	case "demo":
		fs := flag.NewFlagSet("demo", flag.ContinueOnError)
		serve := fs.Bool("serve", false, "")
		if _, code := parse(fs, args[1:], errw); code >= 0 {
			return code
		}
		if *serve {
			return serveDemo(out, errw)
		}
		return runDemo(out, errw)
	case "version", "--version":
		fmt.Fprintln(out, version())
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return 0
	}
	fmt.Fprintf(errw, "dogear: unknown command %q, try: dogear help\n", args[0])
	return 2
}

// list is a flag that can be given more than once.
type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

// parse reads flags wherever they are. The flag package stops at the first
// plain argument, and people put the address first. The int is an exit status,
// or -1 to carry on.
func parse(fs *flag.FlagSet, args []string, errw io.Writer) ([]string, int) {
	fs.SetOutput(errw)
	fs.Usage = func() { fmt.Fprint(errw, usage) }
	var plain []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, 0
			}
			return nil, 2
		}
		if fs.NArg() == 0 {
			return plain, -1
		}
		plain = append(plain, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func writeFile(name string, f func(io.Writer) error) error {
	file, err := os.Create(name)
	if err != nil {
		return err
	}
	if err := f(file); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// onGitHub adds to the summary page of a GitHub Actions run, and marks the run
// with what was found.
func onGitHub(errw io.Writer, summary func(io.Writer), annotate func()) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		return
	}
	annotate()
	name := os.Getenv("GITHUB_STEP_SUMMARY")
	if name == "" {
		return
	}
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(errw, "dogear: could not write the summary:", err)
		return
	}
	defer f.Close()
	summary(f)
}

func version() string {
	if Version == "dev" {
		if b, ok := debug.ReadBuildInfo(); ok && b.Main.Version != "" && b.Main.Version != "(devel)" {
			return b.Main.Version
		}
	}
	return Version
}

func check(args []string, out, errw io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(errw, "dogear:", err)
		return 2
	}
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	var o mishap.Options
	fs.Var((*list)(&o.Cookies), "cookie", "")
	fs.StringVar(&o.Form, "form", "", "")
	fs.DurationVar(&o.Settle, "settle", time.Second, "")
	fs.IntVar(&o.Workers, "workers", 4, "")
	fs.DurationVar(&o.Browser.Timeout, "timeout", 20*time.Second, "")
	fs.IntVar(&o.Step, "step", 1, "")
	html := fs.String("html", "", "")
	allow := fs.String("allow", "", "")
	only := fs.String("only", "", "")
	allowed := fs.String("submit-to", "", "")
	asJSON := fs.Bool("json", false, "")

	urls, code := parse(fs, args, errw)
	if code >= 0 {
		return code
	}
	if len(urls) != 1 {
		return fail(errors.New("give the address of one page with a form on it"))
	}
	o.URL = urls[0]
	if !strings.Contains(o.URL, "://") {
		o.URL = "http://" + o.URL
	}
	o.Only, o.Allow = ids(*only), ids(*allow)
	o.Pictures = *html != ""
	if err := permitted(o.URL, *allowed); err != nil {
		return fail(err)
	}
	if isTerminal(errw) {
		var n atomic.Int32
		o.Done = func(string) { fmt.Fprintf(errw, "\r\x1b[K  %d done...", n.Add(1)) }
	}
	r, err := mishap.Run(o)
	if o.Done != nil {
		fmt.Fprint(errw, "\r\x1b[K")
	}
	if err == nil && *html != "" {
		err = writeFile(*html, func(w io.Writer) error { return report.HTML(w, r) })
	}
	if err != nil {
		return fail(err)
	}
	if *asJSON {
		writeJSON(out, r)
	} else {
		report.Text(out, r, isTerminal(out))
	}
	onGitHub(errw, func(w io.Writer) { report.Markdown(w, r) }, func() { report.Annotate(errw, r) })
	if report.Count(r, mishap.Lost)+report.Count(r, mishap.Warned)+len(r.Leftovers) > 0 {
		return 1
	}
	return 0
}

func ids(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.ReplaceAll(s, " ", ""), ",")
}

// permitted stops this from sending nonsense to a stranger's service. It really
// submits the form, several times.
func permitted(raw, allowed string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".test") || host == strings.ToLower(allowed) {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		return nil
	}
	return fmt.Errorf("this submits the form several times, and %s is not on this machine or network\n  if it is a test copy that you run, add --submit-to %s", host, host)
}

func serveDemo(out, errw io.Writer) int {
	s, err := demo.Start()
	if err != nil {
		fmt.Fprintln(errw, "dogear:", err)
		return 2
	}
	defer s.Close()
	fmt.Fprintf(out, "forgetful  %s  an ordinary form\nkept       %s  the same form with the script from `dogear script`\n\nBoth need the cookie %s. Ctrl+C stops them.\n", s.Forgetful, s.Kept, demo.Cookie)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop
	return 0
}

func runDemo(out, errw io.Writer) int {
	s, err := demo.Start()
	if err != nil {
		fmt.Fprintln(errw, "dogear:", err)
		return 2
	}
	defer s.Close()
	forms := []struct{ name, url string }{
		{"an ordinary form", s.Forgetful}, {"the same form with the script from `dogear script`", s.Kept},
	}
	reports := make([]*mishap.Report, len(forms))
	errs := make([]error, len(forms))
	var wg sync.WaitGroup
	for i, f := range forms {
		wg.Go(func() {
			reports[i], errs[i] = mishap.Run(mishap.Options{URL: f.url, Cookies: []string{demo.Cookie}})
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		fmt.Fprintln(errw, "dogear:", err)
		return 2
	}
	for i, r := range reports {
		r.URL = forms[i].name
		report.Text(out, r, isTerminal(out))
	}
	return 0
}

func writeJSON(out io.Writer, v any) {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
