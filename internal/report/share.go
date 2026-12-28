package report

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"strings"

	"github.com/navingamage/dogear/internal/mishap"
)

//go:embed report.html
var page string

var tmpl = template.Must(template.New("report").Funcs(template.FuncMap{
	"picture": func(b []byte) template.URL {
		return template.URL("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b))
	},
}).Parse(page))

func isLost(x mishap.Result) bool { return x.Verdict == mishap.Lost || x.Verdict == mishap.Warned }

// outcome is how one mishap ended, in a few words.
func outcome(x mishap.Result) string {
	switch {
	case x.Allowed:
		return fmt.Sprintf("lost %d of %d answers (allowed)", len(x.Missing), x.Answers)
	case isLost(x):
		return fmt.Sprintf("lost %d of %d answers", len(x.Missing), x.Answers)
	case x.Verdict == mishap.Skipped:
		return "not tried"
	}
	return "kept"
}

// HTML writes one file with everything in it, pictures included, that can be
// sent to somebody who will never run the tool.
func HTML(w io.Writer, r *mishap.Report) error {
	type row struct {
		mishap.Result
		Outcome string
		Class   string
		Gone    string
	}
	var rows []row
	for _, x := range r.Results {
		c := string(x.Verdict)
		if x.Allowed {
			c = "skipped"
		}
		gone := ""
		if len(x.Missing) < x.Answers {
			gone = strings.Join(x.Missing, ", ")
		}
		rows = append(rows, row{x, outcome(x), c, gone})
	}
	return tmpl.Execute(w, map[string]any{"Report": r, "Rows": rows, "Summary": Summary(r)})
}

// cell makes text safe inside a Markdown table.
func cell(s string) string {
	return strings.NewReplacer("|", "\\|", "<", "&lt;", "\n", " ").Replace(s)
}

// Markdown writes the report for the summary page of a GitHub Actions run.
func Markdown(w io.Writer, r *mishap.Report) {
	fmt.Fprintf(w, "### What the form loses: %s\n\n%s\n\n| | Mishap | Answers | Fix |\n|---|---|---|---|\n", cell(r.URL), Summary(r))
	for _, x := range r.Results {
		mark, fix := "✅", ""
		switch {
		case x.Allowed, x.Verdict == mishap.Skipped:
			mark = ""
		case isLost(x):
			mark, fix = "❌", x.Fix
		}
		fmt.Fprintf(w, "| %s | %s | %s | %s |\n", mark, cell(x.What), outcome(x), cell(fix))
	}
	fmt.Fprintln(w)
	for _, l := range r.Leftovers {
		fmt.Fprintf(w, "- ❌ %s\n", cell(l))
	}
}

// Annotate marks the run with each problem, in the form GitHub reads.
func Annotate(w io.Writer, r *mishap.Report) {
	esc := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	for _, x := range r.Results {
		if isLost(x) && !x.Allowed {
			fmt.Fprintf(w, "::error title=Lost answers (%s)::%s\n", x.ID, esc.Replace(fmt.Sprintf("%s: %s. %s", x.What, outcome(x), x.Fix)))
		}
	}
	for _, l := range r.Leftovers {
		fmt.Fprintf(w, "::error title=Left behind::%s\n", esc.Replace(l))
	}
}
