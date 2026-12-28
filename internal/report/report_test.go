package report

import (
	"strings"
	"testing"

	"github.com/navingamage/dogear/internal/mishap"
)

func TestText(t *testing.T) {
	r := &mishap.Report{URL: "http://localhost", Leftovers: []string{"A draft remains."}, Results: []mishap.Result{
		{What: "One", Verdict: mishap.Lost, Answers: 3, Missing: []string{"Name"}, Fix: "Save it."},
		{What: "Two", Verdict: mishap.Warned, Answers: 1, Missing: []string{"Name"}, Fix: "Save it.", Note: "it asked"},
		{What: "Three", Verdict: mishap.Kept, Answers: 3},
		{What: "Four", Verdict: mishap.Skipped, Note: "no cookies"},
	}}
	var b strings.Builder
	Text(&b, r, false)
	out := b.String()
	for _, want := range []string{"lost 1 of 3 answers", "gone: Name", "it asked", "not tried", "A draft remains.", "2 of 3 mishaps"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Count(out, "Save it.") != 1 {
		t.Error("the same advice should be given once")
	}
}
