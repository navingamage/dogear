package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/navingamage/dogear/internal/chrome"
	"github.com/navingamage/dogear/internal/demo"
)

func TestCommands(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 2, "dogear check"},
		{[]string{"help"}, 0, "Exit status"},
		{[]string{"list"}, 0, "battery dies"},
		{[]string{"script"}, 0, "data-keep-clear"},
		{[]string{"check"}, 2, "address of one page"},
		{[]string{"check", "https://example.org/apply"}, 2, "--submit-to example.org"},
		{[]string{"check", "localhost", "--allow", "meteor"}, 2, "no mishap called"},
	} {
		var out, errw strings.Builder
		if code := run(c.args, &out, &errw); code != c.code || !strings.Contains(out.String()+errw.String(), c.want) {
			t.Errorf("%v exited %d and printed %s%s", c.args, code, out.String(), errw.String())
		}
	}
}

func TestCheckExitStatus(t *testing.T) {
	if _, err := chrome.Find(); err != nil {
		t.Skip(err)
	}
	s, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, c := range []struct {
		name, url string
		code      int
		want      string
	}{
		{"forgetful", s.Forgetful, 1, "lost 8 of 8 answers"},
		{"kept", s.Kept, 0, "survived all 2 mishaps"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var out, errw strings.Builder
			code := run([]string{"check", c.url, "--cookie", demo.Cookie, "--only", "refresh,crash"}, &out, &errw)
			if code != c.code || !strings.Contains(out.String(), c.want) {
				t.Errorf("exited %d and printed\n%s%s", code, out.String(), errw.String())
			}
		})
	}
}

// Answers left in storage are a failure, whatever survived. The files other
// people see are written along the way.
func TestLeftoversAndReports(t *testing.T) {
	if _, err := chrome.Find(); err != nil {
		t.Skip(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.Method == http.MethodPost {
			io.WriteString(w, "<h1>Thank you</h1>")
			return
		}
		io.WriteString(w, `<form method="post"><textarea name="story"></textarea><button>Send</button></form>
<script>const s = document.forms[0].story; s.value = localStorage.s || ''; s.oninput = () => { localStorage.s = s.value }</script>`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	html, summary := filepath.Join(dir, "r.html"), filepath.Join(dir, "s.md")
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_STEP_SUMMARY", summary)
	var out, errw strings.Builder
	if code := run([]string{"check", srv.URL, "--html", html}, &out, &errw); code != 1 {
		t.Fatalf("exited %d\n%s%s", code, out.String(), errw.String())
	}
	page, _ := os.ReadFile(html)
	md, _ := os.ReadFile(summary)
	if !strings.Contains(string(page), "data:image/jpeg;base64,") || !strings.Contains(string(md), "stay in the browser") {
		t.Errorf("summary:\n%s", md)
	}
	if !strings.Contains(out.String(), "Every answer survived") || !strings.Contains(errw.String(), "::error title=Left behind::") {
		t.Errorf("printed:\n%s%s", out.String(), errw.String())
	}
}
