// Package report prints what each mishap did to a person's answers.
package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/navingamage/dogear/internal/mishap"
)

// Count returns how many mishaps ended a given way, leaving out accepted losses.
func Count(r *mishap.Report, v mishap.Verdict) int {
	n := 0
	for _, x := range r.Results {
		if x.Verdict == v && !x.Allowed {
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
		if x.Allowed {
			mark, code, x.Fix = "~", dim, ""
			state += " (allowed)"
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
		fmt.Fprintf(w, "\n  %s %s\n", paint(red, "✗"), wrap(l, 4))
	}
	if len(fixes) > 0 {
		fmt.Fprintln(w)
		for _, f := range fixes {
			fmt.Fprintf(w, "  → %s\n", wrap(f, 4))
		}
	}
	fmt.Fprintf(w, "\n  %s\n\n", Summary(r))
}

// Summary is the one line verdict.
func Summary(r *mishap.Report) string {
	tried := len(r.Results) - Count(r, mishap.Skipped)
	lost := Count(r, mishap.Lost) + Count(r, mishap.Warned)
	s := fmt.Sprintf("%d of %d mishaps cost the person their answers.", lost, tried)
	if lost == 0 {
		s = fmt.Sprintf("Every answer survived all %d mishaps.", tried)
		if known := tried - Count(r, mishap.Kept); known > 0 {
			s = fmt.Sprintf("Answers survived %d of %d mishaps, and the other losses are accepted.", tried-known, tried)
		}
	}
	if len(r.Leftovers) > 0 {
		s += " Some answers stayed behind for the next person to find."
	}
	return s
}

func wrap(s string, indent int) string {
	const width = 78
	var b strings.Builder
	col := indent
	for i, word := range strings.Fields(s) {
		n := len([]rune(word))
		if i > 0 {
			if col+1+n > width {
				b.WriteString("\n" + strings.Repeat(" ", indent))
				col = indent
			} else {
				b.WriteByte(' ')
				col++
			}
		}
		b.WriteString(word)
		col += n
	}
	return b.String()
}
