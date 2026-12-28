package mishap

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/navingamage/dogear/internal/chrome"
	"github.com/navingamage/dogear/internal/demo"
)

func needChrome(t *testing.T) {
	t.Helper()
	if _, err := chrome.Find(); err != nil {
		t.Skip(err)
	}
}

func verdicts(t *testing.T, o Options) (*Report, map[string]Result) {
	t.Helper()
	r, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]Result{}
	for _, x := range r.Results {
		out[x.ID] = x
		t.Logf("%-8s %-7s %d answers, missing %q %s", x.ID, x.Verdict, x.Answers, x.Missing, x.Note)
	}
	return r, out
}

func TestForgetfulForm(t *testing.T) {
	needChrome(t)
	t.Parallel()
	s, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, got := verdicts(t, Options{URL: s.Forgetful, Cookies: []string{demo.Cookie}})
	// Chrome puts answers back by itself when Back is pressed, and offers to send
	// them again when an error page is reloaded. The rest is up to the form.
	browserHelps := map[string]bool{"back": true, "broken": true, "offline": true}
	for _, m := range mishaps {
		want := Lost
		if browserHelps[m.id] {
			want = Kept
		}
		if got[m.id].Verdict != want {
			t.Errorf("%s = %s, want %s", m.id, got[m.id].Verdict, want)
		}
	}
	if len(r.Questions) != 8 || len(r.Leftovers) != 0 {
		t.Errorf("questions %q, leftovers %q", r.Questions, r.Leftovers)
	}
}

func TestKeptForm(t *testing.T) {
	needChrome(t)
	t.Parallel()
	s, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, got := verdicts(t, Options{URL: s.Kept, Cookies: []string{demo.Cookie}})
	for _, m := range mishaps {
		if got[m.id].Verdict != Kept {
			t.Errorf("%s = %s, want kept", m.id, got[m.id].Verdict)
		}
	}
	if len(r.Leftovers) != 0 {
		t.Errorf("leftovers %q", r.Leftovers)
	}
}

// A form with an unload warning, an offer to restore, and a draft that it
// forgets to clear and that has the password in it.
func TestWarningsOffersAndLeftovers(t *testing.T) {
	needChrome(t)
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodPost {
			fmt.Fprint(w, "<h1>Thank you</h1>")
			return
		}
		fmt.Fprint(w, `<form method="post"><input name="title" placeholder="Title"><input name="pw" type="password"><button>Send</button></form>
<script>
const f = document.forms[0]; let dirty = false;
if (localStorage.d) { const b = document.createElement('button'); b.textContent = 'Restore my draft'; b.onclick = () => { f.title.value = JSON.parse(localStorage.d).title; dirty = false }; document.body.append(b) }
f.oninput = () => { dirty = true; if (!location.search) localStorage.d = JSON.stringify({title: f.elements.title.value, pw: f.elements.pw.value}) };
f.onsubmit = () => { dirty = false };
addEventListener('beforeunload', (e) => { if (dirty) e.preventDefault() });
f.title.value;
</script>`)
	}))
	t.Cleanup(srv.Close)

	t.Run("offer", func(t *testing.T) {
		t.Parallel()
		_, got := verdicts(t, Options{URL: srv.URL, Only: []string{"refresh", "expired", "mistake"}})
		if x := got["refresh"]; x.Verdict != Kept || !strings.Contains(x.Note, "Restore my draft") {
			t.Errorf("refresh = %+v", x)
		}
		if got["expired"].Verdict != Skipped || got["mistake"].Verdict != Skipped {
			t.Error("a site with no cookies and no required questions should skip both")
		}
	})
	t.Run("warning", func(t *testing.T) {
		t.Parallel()
		_, got := verdicts(t, Options{URL: srv.URL + "/?nosave", Only: []string{"refresh", "crash"}})
		if got["refresh"].Verdict != Warned || got["crash"].Verdict != Lost {
			t.Errorf("refresh %s, crash %s", got["refresh"].Verdict, got["crash"].Verdict)
		}
	})
	t.Run("leftovers", func(t *testing.T) {
		t.Parallel()
		r, _ := verdicts(t, Options{URL: srv.URL})
		if len(r.Leftovers) != 2 || !strings.Contains(r.Leftovers[0], "password") {
			t.Errorf("leftovers %q", r.Leftovers)
		}
	})
}

func TestNoForm(t *testing.T) {
	needChrome(t)
	t.Parallel()
	s, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := Run(Options{URL: s.Kept, Only: []string{"refresh"}}); err == nil || !strings.Contains(err.Error(), "--cookie") {
		t.Errorf("landing on the sign-in page should say so: %v", err)
	}
	if _, err := Run(Options{URL: s.Kept, Only: []string{"meteor"}}); err == nil {
		t.Error("an unknown mishap should be an error")
	}
}
