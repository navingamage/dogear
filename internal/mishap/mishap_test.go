package mishap

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/navingamage/dogear/internal/chrome"
	"github.com/navingamage/dogear/internal/demo"
	"github.com/navingamage/dogear/internal/draft"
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
	browserHelps := map[string]bool{"back": true, "broken": true, "offline": true, "rotate": true}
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

// fragile is a page with the parts that are easy to get wrong when saving a
// form: rows that share a name, a list with several choices, a rich editor, a
// question that appears later, and a framework that ignores plain assignment.
const fragile = `<!doctype html><div id="app"></div><script>
setTimeout(() => {
  app.innerHTML = '<form data-keep><input name="row"><input name="row"><select name="help" multiple><option>food</option><option>rent</option><option>heat</option></select>' +
    '<label><input type="checkbox" name="job" value="yes"> I have a job</label><span id="more"></span><input name="name"><input name="secret" data-private><button>Send</button></form>';
  const f = document.forms[0];
  const state = {name: ''};
  // What React does: assignment on the element itself goes unseen.
  const own = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value');
  let seen = '';
  Object.defineProperty(f.elements.name, 'value', {get() { return own.get.call(this) }, set(v) { seen = v; own.set.call(this, v) }, configurable: true});
  f.elements.name.addEventListener('input', (e) => { const v = own.get.call(e.target); if (v !== seen) { seen = v; state.name = v } });
  f.elements.job.addEventListener('change', (e) => { setTimeout(() => { more.innerHTML = e.target.checked ? '<input name="employer">' : '' }, 50) });
  window.state = state;
}, 100);
</script><script src="/keep.js"></script>`

func TestKeepScript(t *testing.T) {
	needChrome(t)
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/keep.js" {
			w.Header().Set("Content-Type", "text/javascript")
			fmt.Fprint(w, draft.Script)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/other" {
			fmt.Fprint(w, `<p>Another page</p><script src="/keep.js"></script>`)
			return
		}
		fmt.Fprint(w, fragile)
	}))
	defer srv.Close()
	b, err := chrome.Launch(chrome.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	p, err := b.DefaultContext().NewPage()
	if err != nil {
		t.Fatal(err)
	}
	eval := func(js string) string {
		t.Helper()
		var out string
		if err := p.Eval(js, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	open := func(path string) {
		t.Helper()
		if err := p.Goto(srv.URL + path); err != nil {
			t.Fatal(err)
		}
		time.Sleep(500 * time.Millisecond)
	}
	open("/")
	eval(`(async () => {
  const f = document.forms[0], say = (el) => el.dispatchEvent(new Event('input', {bubbles: true}));
  f.elements.row[0].value = 'first'; say(f.elements.row[0]);
  f.elements.row[1].value = 'second'; say(f.elements.row[1]);
  f.elements.help.options[0].selected = f.elements.help.options[2].selected = true; say(f.elements.help);
  f.elements.job.click();
  await new Promise((r) => setTimeout(r, 120));
  f.elements.employer.value = 'Bakery'; say(f.elements.employer);
  f.elements.name.value = 'Rosa'; say(f.elements.name);
  f.elements.secret.value = 'hidden'; say(f.elements.secret);
  return '';
})()`)
	const answers = `(() => { const f = document.forms[0]; return [f.elements.row[0].value, f.elements.row[1].value, [...f.elements.help.selectedOptions].map((o) => o.value), f.elements.employer?.value, f.elements.name.value, state.name, f.elements.secret.value].join() })()`
	open("/")
	if got := eval(answers); got != "first,second,food,heat,Bakery,Rosa,Rosa," {
		t.Errorf("came back as %q", got)
	}
	if got := eval(`JSON.stringify(localStorage)`); strings.Contains(got, "hidden") {
		t.Error("a private answer was stored")
	}
	// Clearing removes the stored copy, and can be undone.
	eval(`document.forms[0].reset(), ''`)
	if got := eval(`Object.keys(localStorage).join()`); got != "" {
		t.Errorf("after clearing, storage still has %q", got)
	}
	eval(`[...document.querySelectorAll('button')].find((b) => b.textContent === 'Bring them back').click(), ''`)
	time.Sleep(200 * time.Millisecond)
	if got := eval(answers); !strings.HasPrefix(got, "first,second,food,heat,") {
		t.Errorf("undo gave %q", got)
	}
	// A draft that has run out goes whichever page is opened next, and one that
	// a single page app reports as received goes at once.
	eval(`localStorage.setItem('keep:/old#0', JSON.stringify({until: Date.now() - 1, answers: {a: 'b'}})), ''`)
	open("/other")
	if got := eval(`Object.keys(localStorage).join()`); got != "keep:/#0" {
		t.Errorf("storage has %q", got)
	}
	eval(`document.body.insertAdjacentHTML('beforeend', '<p data-keep-clear>Received</p>'), ''`)
	time.Sleep(100 * time.Millisecond)
	if got := eval(`Object.keys(localStorage).join()`); got != "" {
		t.Errorf("after it was received, storage has %q", got)
	}
}

// The second page of a longer form, with a rich text editor and Back before
// Next, whose first page has to be answered to reach it.
func TestStep(t *testing.T) {
	needChrome(t)
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/story" {
			fmt.Fprint(w, `<form method="post"><div contenteditable aria-label="Your story" style="min-height:4em"></div><input name="phone"><button type="button">Back</button><button>Next</button></form>
<script>const e = document.querySelector('[contenteditable]'); e.innerText = localStorage.story || ''; e.oninput = () => { localStorage.story = e.innerText }</script>`)
			return
		}
		if r.Method == http.MethodPost && r.FormValue("name") != "" {
			http.Redirect(w, r, "/story", http.StatusSeeOther)
			return
		}
		fmt.Fprint(w, `<form method="post"><label>Name <input name="name" required></label><button>Next</button></form>`)
	}))
	defer srv.Close()
	r, got := verdicts(t, Options{URL: srv.URL, Step: 2, Only: []string{"refresh"}, Allow: []string{"refresh"}, Pictures: true})
	x := got["refresh"]
	if x.Verdict != Lost || x.Answers != 2 || strings.Join(x.Missing, "") != "phone" || !x.Allowed || len(x.Picture) == 0 || len(r.Before) == 0 {
		t.Errorf("%s, missing %q, allowed %v", x.Verdict, x.Missing, x.Allowed)
	}
}
