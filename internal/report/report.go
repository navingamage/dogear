// Package report prints what each mishap did to a person's answers.
package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/navingamage/dogear/internal/mishap"
)

// Count returns how many mishaps ended a given way.
func Count(r *mishap.Report, v mishap.Verdict) int {
	n := 0
	for _, x := range r.Results {
		if x.Verdict == v {
			n++
		}
	}
	return n
}

// Text writes the report for a person to read.
func Text(w io.Writer, r *mishap.Report, colour bool) {
	paint := func(code, s string) string {
		if !colour {
			return s
		}
		return code + s + "\x1b[0m"
	}
	const red, yellow, green, dim, bold = "\x1b[31m", "\x1b[33m", "\x1b[32m", "\x1b[2m", "\x1b[1m"
	fmt.Fprintf(w, "\n%s\n\n", paint(bold, r.URL))

	fixes := []string{}
	for _, x := range r.Results {
		mark, code, state := "✓", green, "kept"
		switch x.Verdict {
		case mishap.Lost, mishap.Warned:
			mark, code = "✗", red
			state = fmt.Sprintf("lost %d of %d answers", len(x.Missing), x.Answers)
			if x.Verdict == mishap.Warned {
				mark, code = "!", yellow
			}
		case mishap.Skipped:
			mark, code, state = "·", dim, "not tried"
		}
		fmt.Fprintf(w, "  %s %-42s %s\n", paint(code, mark), x.What, state)
		if x.Note != "" {
			fmt.Fprintf(w, "    %s\n", paint(dim, x.Note))
		}
		if n := len(x.Missing); n > 0 && n < x.Answers {
			fmt.Fprintf(w, "    %s\n", paint(dim, "gone: "+strings.Join(x.Missing, ", ")))
		}
		known := x.Fix == ""
		for _, f := range fixes {
			known = known || f == x.Fix
		}
		if !known {
			fixes = append(fixes, x.Fix)
		}
	}
	for _, l := range r.Leftovers {
		fmt.Fprintf(w, "\n  %s %s\n", paint(yellow, "!"), l)
	}
	if len(fixes) > 0 {
		fmt.Fprintln(w)
		for _, f := range fixes {
			fmt.Fprintf(w, "  → %s\n", f)
		}
	}
	fmt.Fprintf(w, "\n  %s\n\n", Summary(r))
}

// Summary is the one line verdict.
func Summary(r *mishap.Report) string {
	tried := len(r.Results) - Count(r, mishap.Skipped)
	lost := Count(r, mishap.Lost) + Count(r, mishap.Warned)
	if lost == 0 {
		return fmt.Sprintf("Every answer survived all %d mishaps.", tried)
	}
	return fmt.Sprintf("%d of %d mishaps cost the person their answers.", lost, tried)
}
