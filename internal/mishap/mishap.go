// Package mishap fills in a form, lets something ordinary go wrong, and counts
// the answers that are still there afterwards.
package mishap

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/navingamage/dogear/internal/chrome"
)

//go:embed detect.js
var detectJS string

//go:embed fill.js
var fillJS string

// Verdict is how a mishap turned out.
type Verdict string

const (
	Kept    Verdict = "kept"
	Warned  Verdict = "warned" // lost, but the browser asked first
	Lost    Verdict = "lost"
	Skipped Verdict = "skipped"
)

// Result is what one mishap did to the answers.
type Result struct {
	ID      string   `json:"id"`
	What    string   `json:"what"`
	Verdict Verdict  `json:"verdict"`
	Answers int      `json:"answers"`
	Missing []string `json:"missing,omitempty"` // labels of the answers that went
	Note    string   `json:"note,omitempty"`
	Fix     string   `json:"fix,omitempty"`
	Allowed bool     `json:"allowed,omitempty"` // accepted, so it does not count
	Picture []byte   `json:"-"`                 // what they were left looking at, as a JPEG
}

// Report covers every mishap, and what is left on the computer afterwards.
type Report struct {
	URL       string   `json:"url"`
	Questions []string `json:"questions"`
	Results   []Result `json:"results"`
	Leftovers []string `json:"leftovers,omitempty"`
	Before    []byte   `json:"-"` // the form filled in, as a JPEG
}

// Options says which form to test and how.
type Options struct {
	URL      string
	Form     string        // selector for the form, the largest when empty
	Cookies  []string      // name=value, to arrive signed in
	Settle   time.Duration // time allowed for an autosave after the last answer
	Step     int           // which page of a longer form, the first when zero
	Only     []string
	Allow    []string // mishaps whose losses are accepted
	Pictures bool     // photograph what is left
	Workers  int
	Browser  chrome.Options
	Done     func(string)
}

type field struct {
	Index    int    `json:"index"`
	Key      string `json:"key"`
	Group    string `json:"group"`
	Type     string `json:"type"`
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
	Value    string `json:"value"`
}

type mishap struct {
	id, what, fix string
	run           func(*session) (string, error)
}

var errSkip = errors.New("skipped")

// List describes every mishap, in the order they are reported.
func List() [][2]string {
	var out [][2]string
	for _, m := range mishaps {
		out = append(out, [2]string{m.id, m.what})
	}
	return out
}

const autosave = "Save answers as they are typed and put them back when the page opens. `dogear script` prints one way to."

var mishaps = []mishap{
	{"refresh", "The page is refreshed", autosave, func(s *session) (string, error) {
		s.net.reset()
		if err := s.p.Call("Page.reload", nil, nil); err != nil {
			return "", err
		}
		s.net.quiet(8 * time.Second)
		return "", nil
	}},
	{"back", "They follow a link, then press Back", autosave, func(s *session) (string, error) {
		s.net.reset()
		if err := s.p.Goto("about:blank"); err != nil {
			return "", err
		}
		return "", s.backToForm()
	}},
	{"close", "The tab is closed and opened again", autosave, func(s *session) (string, error) {
		if err := s.p.Call("Page.close", nil, nil); err != nil && !errors.Is(err, chrome.ErrClosed) {
			// The reply is lost with the tab, which is the outcome wanted.
			_ = err
		}
		return "", s.reopen()
	}},
	{"crash", "The browser crashes, or the battery dies",
		"Save on every change. A page that saves as it closes never gets the chance here.", func(s *session) (string, error) {
			go s.p.Call("Page.crash", nil, nil) // never answered
			time.Sleep(400 * time.Millisecond)
			return "", s.reopen()
		}},
	{"mistake", "They leave one question blank and send it",
		"Send the form back with every answer filled in, and point at the one that is missing.", func(s *session) (string, error) {
			blank := -1
			for _, f := range s.fields {
				if f.Required && (f.Type == "text" || f.Type == "email" || f.Type == "tel" || f.Type == "textarea") {
					blank = f.Index
					delete(s.typed, f.Key)
					break
				}
			}
			if blank < 0 {
				return "no question is marked as required", errSkip
			}
			clearIt := fmt.Sprintf(`(el => { el.value = ''; el.dispatchEvent(new Event('input', {bubbles: true})); el.dispatchEvent(new Event('change', {bubbles: true})); if (window.__form.tagName === 'FORM') window.__form.noValidate = true })(window.__fields[%d])`, blank)
			if err := s.p.Eval(clearIt, nil); err != nil {
				return "", err
			}
			if err := s.submit(); err != nil {
				return "", err
			}
			if now, err := s.read(); err == nil && len(now) == 0 {
				return "the form was accepted with a question left blank", errSkip
			}
			return "", nil
		}},
	{"clear", "They press Clear instead of Send",
		"Take the button away, or offer to undo it.", func(s *session) (string, error) {
			var pressed bool
			err := s.p.Eval(`(() => { const el = window.__form.querySelector('button[type=reset],input[type=reset]'); if (el) el.click(); return !!el })()`, &pressed)
			if err == nil && !pressed {
				return "there is no button that clears the form", errSkip
			}
			return "", err
		}},
	{"language", "They switch the page to another language",
		"Carry the answers over, or save them as they are typed under a name both languages share.", func(s *session) (string, error) {
			s.net.reset()
			var pressed bool
			err := s.p.Eval(`(() => {
  const now = (document.documentElement.lang || 'en').slice(0, 2).toLowerCase();
  const el = [...document.querySelectorAll('a[hreflang],a[lang]')].find((a) => {
    const to = (a.hreflang || a.lang).slice(0, 2).toLowerCase();
    return to !== now && to !== 'x-' && a.origin === location.origin && a.getBoundingClientRect().width > 1;
  });
  if (el) el.click();
  return !!el;
})()`, &pressed)
			if err != nil {
				return "", err
			}
			if !pressed {
				return "there is no link marked as another language", errSkip
			}
			s.net.quiet(8 * time.Second)
			return "", nil
		}},
	{"rotate", "They turn the phone, or resize the window",
		"Keep one set of fields and change the layout with CSS.", func(s *session) (string, error) {
			for _, size := range [][2]int{{390, 844}, {844, 390}} {
				if err := s.p.Call("Emulation.setDeviceMetricsOverride", chrome.M{"width": size[0], "height": size[1], "deviceScaleFactor": 1, "mobile": false}, nil); err != nil {
					return "", err
				}
				time.Sleep(400 * time.Millisecond)
			}
			return "", nil
		}},
	{"offline", "The connection drops as they send it",
		"Send with script, keep the page up when it fails, and offer to try again.", func(s *session) (string, error) {
			offline := func(on bool) error {
				return s.p.Call("Network.emulateNetworkConditions", chrome.M{"offline": on, "latency": 0, "downloadThroughput": -1, "uploadThroughput": -1}, nil)
			}
			if err := offline(true); err != nil {
				return "", err
			}
			if err := s.submit(); err != nil {
				return "", err
			}
			if err := offline(false); err != nil {
				return "", err
			}
			return "", s.backToForm()
		}},
	{"broken", "The server fails as they send it",
		"Send with script, keep the page up when it fails, and offer to try again.", func(s *session) (string, error) {
			s.p.On("Fetch.requestPaused", func(raw json.RawMessage) {
				var e struct {
					ID      string `json:"requestId"`
					Request struct {
						Method string `json:"method"`
					} `json:"request"`
				}
				json.Unmarshal(raw, &e)
				if e.Request.Method == "GET" {
					s.p.Call("Fetch.continueRequest", chrome.M{"requestId": e.ID}, nil)
					return
				}
				s.p.Call("Fetch.fulfillRequest", chrome.M{
					"requestId": e.ID, "responseCode": 503,
					"responseHeaders": []chrome.M{{"name": "Content-Type", "value": "text/html"}},
					"body":            base64.StdEncoding.EncodeToString([]byte("<title>503</title><h1>Service unavailable</h1>")),
				}, nil)
			})
			if err := s.p.Call("Fetch.enable", nil, nil); err != nil {
				return "", err
			}
			if err := s.submit(); err != nil {
				return "", err
			}
			if err := s.p.Call("Fetch.disable", nil, nil); err != nil {
				return "", err
			}
			return "", s.backToForm()
		}},
	{"expired", "They took too long and were signed out",
		"Keep the answers through signing in again, and send the person back to them.", func(s *session) (string, error) {
			saved, err := s.cookies()
			if err != nil {
				return "", err
			}
			if len(saved) == 0 {
				return "the site sets no cookies, so there is no session to lose", errSkip
			}
			if err := s.p.Call("Network.clearBrowserCookies", nil, nil); err != nil {
				return "", err
			}
			if err := s.submit(); err != nil {
				return "", err
			}
			if s.intact() {
				return "", nil // it never left the page
			}
			// Signing in again brings the same cookies back.
			if err := s.p.Call("Network.setCookies", chrome.M{"cookies": saved}, nil); err != nil {
				return "", err
			}
			s.net.reset()
			if err := s.p.Goto(s.at); err != nil {
				return "", err
			}
			s.net.quiet(8 * time.Second)
			return "", nil
		}},
}

// Run puts the form through every mishap, each in a browser of its own.
func Run(o Options) (*Report, error) {
	if o.Workers < 1 {
		o.Workers = 4
	}
	if o.Settle == 0 {
		o.Settle = time.Second
	}
	for _, id := range o.Allow {
		if !slices.ContainsFunc(mishaps, func(m mishap) bool { return m.id == id }) {
			return nil, fmt.Errorf("there is no mishap called %q, see `dogear list`", id)
		}
	}
	chosen := mishaps
	if len(o.Only) > 0 {
		chosen = nil
		for _, id := range o.Only {
			found := false
			for _, m := range mishaps {
				if m.id == id {
					chosen, found = append(chosen, m), true
				}
			}
			if !found {
				return nil, fmt.Errorf("there is no mishap called %q, see `dogear list`", id)
			}
		}
	}
	b, err := chrome.Launch(o.Browser)
	if err != nil {
		return nil, err
	}
	defer b.Close()

	r := &Report{URL: o.URL, Results: make([]Result, len(chosen))}
	errs := make([]error, len(chosen)+1)
	slots := make(chan struct{}, o.Workers)
	var wg sync.WaitGroup
	start := func(name string, f func() error, slot *error) {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if err := f(); err != nil {
				*slot = fmt.Errorf("%s: %w", name, err)
			}
			if o.Done != nil {
				o.Done(name)
			}
		})
	}
	for i, m := range chosen {
		start(m.id, func() error {
			res, err := try(b, o, m)
			r.Results[i] = res
			return err
		}, &errs[i])
	}
	if len(o.Only) == 0 || o.Pictures {
		start("afterwards", func() error { return r.afterwards(b, o) }, &errs[len(chosen)])
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return r, nil
}

func try(b *chrome.Browser, o Options, m mishap) (res Result, err error) {
	res = Result{ID: m.id, What: m.what}
	s, err := begin(b, o)
	if err != nil {
		return res, err
	}
	defer s.ctx.Close()
	note, err := m.run(s)
	if errors.Is(err, errSkip) {
		res.Verdict, res.Note = Skipped, note
		return res, nil
	}
	if err != nil {
		return res, err
	}
	res.Answers = len(s.typed)
	defer func() {
		lost := res.Verdict == Lost || res.Verdict == Warned
		res.Allowed = lost && slices.Contains(o.Allow, m.id)
		if o.Pictures && lost {
			res.Picture, _ = s.p.Picture()
		}
	}()
	if s.delivered {
		res.Verdict, res.Note = Kept, "reloading the error page sent them"
		return res, nil
	}
	res.Missing = s.settleMissing()
	if len(res.Missing) > 0 {
		if label, err := s.pressRestore(); err != nil {
			return res, err
		} else if label != "" {
			if left := s.settleMissing(); len(left) < len(res.Missing) {
				res.Missing = left
				res.Note = fmt.Sprintf("after pressing %q", label)
			}
		}
	}
	switch {
	case len(res.Missing) == 0:
		res.Verdict = Kept
	case s.wasWarned():
		res.Verdict, res.Fix = Warned, m.fix
		res.Note = "the browser asked before leaving"
	default:
		res.Verdict, res.Fix = Lost, m.fix
	}
	return res, nil
}

// afterwards sends the form properly and then looks for answers that should no
// longer be on the computer.
func (r *Report) afterwards(b *chrome.Browser, o Options) error {
	s, err := begin(b, o)
	if err != nil {
		return err
	}
	defer s.ctx.Close()
	for _, f := range s.fields {
		if _, ok := s.typed[f.Key]; ok {
			r.Questions = append(r.Questions, f.Label)
		}
	}
	if o.Pictures {
		s.p.Eval("scrollTo(0, 0)", nil)
		r.Before, _ = s.p.Picture()
	}
	if len(o.Only) > 0 {
		return nil
	}
	stored := func() (string, error) {
		var all string
		err := s.p.Eval(`(() => { try { return JSON.stringify({...localStorage}) } catch { return '' } })()`, &all)
		return all, err
	}
	if s.password != "" {
		if all, err := stored(); err == nil && strings.Contains(all, s.password) {
			r.Leftovers = append(r.Leftovers, "The password was saved in the browser's storage, where anyone using the computer can read it.")
		}
	}
	if err := s.submit(); err != nil {
		return err
	}
	if s.intact() {
		return nil // it did not go through, so there is nothing to say about after
	}
	if all, err := stored(); err == nil {
		for _, v := range s.typed {
			if len(v) > 5 && strings.Contains(all, v) {
				r.Leftovers = append(r.Leftovers, "Answers stay in the browser's storage after the form has been sent. Clear them once it is received.")
				return nil
			}
		}
	}
	s.net.reset()
	if err := s.p.Goto(s.at); err != nil {
		return err
	}
	s.net.quiet(8 * time.Second)
	if s.intact() {
		r.Leftovers = append(r.Leftovers, "Opening the form again after sending it shows the last person's answers.")
	}
	return nil
}

// session is one person part way through the form.
type session struct {
	o        Options
	ctx      *chrome.Context
	p        *chrome.Page
	net      *network
	at       string // address of the page being tested
	fields   []field
	typed    map[string]string // answers that differ from what the form began with
	password string

	// delivered is set when reloading an error page sent the answers after all.
	delivered bool

	mu     sync.Mutex
	warned bool
}

func begin(b *chrome.Browser, o Options) (*session, error) {
	ctx, err := b.NewContext()
	if err != nil {
		return nil, err
	}
	s := &session{o: o, ctx: ctx, at: o.URL}
	if err := s.start(); err != nil {
		ctx.Close()
		return nil, err
	}
	return s, nil
}

func (s *session) open() error {
	p, err := s.ctx.NewPage()
	if err != nil {
		return err
	}
	s.p, s.net = p, watch(p)
	p.OnDialog(func(kind, _ string) {
		if kind == "beforeunload" {
			s.mu.Lock()
			s.warned = true
			s.mu.Unlock()
		}
	})
	return nil
}

func (s *session) wasWarned() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.warned
}

func (s *session) start() error {
	if err := s.open(); err != nil {
		return err
	}
	if err := s.p.SetCookies(s.at, s.o.Cookies); err != nil {
		return err
	}
	if err := s.p.Goto(s.at); err != nil {
		return err
	}
	s.net.quiet(8 * time.Second)
	for step := 1; ; step++ {
		if err := s.look(); err != nil {
			return err
		}
		if step >= s.o.Step {
			break
		}
		before := s.fields
		if err := s.fill(); err != nil {
			return err
		}
		if err := s.submit(); err != nil {
			return err
		}
		if now, err := s.read(); err == nil && slices.EqualFunc(now, before, func(a, b field) bool { return a.Key == b.Key }) {
			return fmt.Errorf("step %d would not let made-up answers through, so step %d was never reached", step, step+1)
		}
	}
	if s.o.Step > 1 {
		if err := s.p.Eval("location.href", &s.at); err != nil {
			return err
		}
	}

	before := map[string]string{}
	for _, f := range s.fields {
		before[f.Key] = f.Value
	}
	if err := s.fill(); err != nil {
		return err
	}
	now, err := s.read()
	if err != nil {
		return err
	}
	s.typed = map[string]string{}
	for _, f := range now {
		if f.Type == "password" {
			s.password = f.Value
			continue
		}
		if f.Value != before[f.Key] && f.Value != "" && f.Value != "false" {
			s.typed[f.Key] = f.Value
		}
	}
	if len(s.typed) == 0 {
		return errors.New("none of the questions would take an answer")
	}
	s.fields = now
	time.Sleep(s.o.Settle)
	return nil
}

// look finds the questions on the page.
func (s *session) look() error {
	var err error
	if s.fields, err = s.read(); err != nil {
		return err
	}
	for _, f := range s.fields {
		if f.Type != "password" {
			return nil
		}
	}
	var at string
	s.p.Eval("location.href", &at)
	return fmt.Errorf("there is no form to fill in at %s\n  if you have to be signed in to see it, pass --cookie name=value", at)
}

func (s *session) read() ([]field, error) {
	sel, _ := json.Marshal(s.o.Form)
	var out []field
	err := s.p.Eval("("+detectJS+")("+string(sel)+")", &out)
	return out, err
}

func (s *session) fill() error {
	done := map[string]bool{}
	for _, f := range s.fields {
		text := ""
		switch f.Type {
		case "select", "checkbox":
		case "radio":
			if done[f.Group] {
				continue
			}
			done[f.Group] = true
		case "date":
			text = "2024-03-18"
		case "month":
			text = "2024-03"
		case "time":
			text = "09:30"
		case "datetime-local":
			text = "2024-03-18T09:30"
		case "range", "color":
			continue
		default:
			if err := s.p.Eval(fmt.Sprintf("(el => { el.focus(); el.select && el.select() })(window.__fields[%d])", f.Index), nil); err != nil {
				return err
			}
			if err := s.p.Type(answer(f)); err != nil {
				return err
			}
			if err := s.p.Eval(fmt.Sprintf("(el => { el.dispatchEvent(new Event('change', {bubbles: true})); el.blur() })(window.__fields[%d])", f.Index), nil); err != nil {
				return err
			}
			continue
		}
		if err := s.p.Eval(fmt.Sprintf("(%s)(%d, %q)", fillJS, f.Index, text), nil); err != nil {
			return err
		}
	}
	return nil
}

func answer(f field) string {
	switch f.Type {
	case "password":
		return "Correct-horse-7-battery"
	case "email":
		return "rosa.marsh@example.com"
	case "tel":
		return "+1 202 555 0143"
	case "number":
		return "3"
	case "url":
		return "https://example.com/rosa"
	case "textarea":
		return "The heating stopped in January and the landlord has not answered since. " +
			"My son has asthma and the damp in his room is making it worse."
	}
	switch f.Kind {
	case "email":
		return "rosa.marsh@example.com"
	case "phone":
		return "+1 202 555 0143"
	case "postcode":
		return "62701"
	case "date":
		return "03/18/2024"
	case "address":
		return "14 Main Street, Flat 2"
	case "city":
		return "Springfield"
	case "name":
		return "Rosa Marsh"
	}
	return "Answer to question " + fmt.Sprint(f.Index+1)
}

func (s *session) submit() error {
	s.net.reset()
	err := s.p.Eval("window.__submit ? window.__submit.click() : window.__form.requestSubmit && window.__form.requestSubmit()", nil)
	if err != nil {
		return err
	}
	s.net.settle(12*time.Second, func() bool { return refused(s.p) })
	return nil
}

// backToForm does what people do when the form has gone: press Back. When the
// error page has taken over the form's own place there is nothing to go back
// to, so they press Reload, which may send the answers again.
func (s *session) backToForm() error {
	if s.formShown() {
		return nil
	}
	entries, at, err := s.p.History()
	if err != nil {
		return err
	}
	want, _ := url.Parse(s.at)
	s.net.reset()
	for i := at - 1; i >= 0; i-- {
		if u, err := url.Parse(entries[i].URL); err != nil || u.Host != want.Host {
			continue
		}
		if err := s.p.Call("Page.navigateToHistoryEntry", chrome.M{"entryId": entries[i].ID}, nil); err != nil {
			return err
		}
		s.net.settle(8*time.Second, nil)
		return nil
	}
	if err := s.p.Call("Page.reload", nil, nil); err != nil {
		return err
	}
	s.net.settle(8*time.Second, nil)
	s.delivered = s.net.delivered() && !s.formShown()
	return nil
}

func (s *session) formShown() bool {
	now, err := s.read()
	return err == nil && len(now) >= len(s.fields)/2 && len(now) > 0
}

// reopen starts a new tab in the same browser.
func (s *session) reopen() error {
	if err := s.open(); err != nil {
		return err
	}
	if err := s.p.Goto(s.at); err != nil {
		return err
	}
	s.net.quiet(8 * time.Second)
	return nil
}

func (s *session) cookies() ([]chrome.M, error) {
	var out struct {
		Cookies []chrome.M `json:"cookies"`
	}
	if err := s.p.Call("Network.getCookies", chrome.M{"urls": []string{s.at}}, &out); err != nil {
		return nil, err
	}
	for _, c := range out.Cookies {
		// Read-only details that Chrome will not take back.
		for _, k := range []string{"size", "session", "sourceScheme", "sourcePort", "partitionKey", "partitionKeyOpaque"} {
			delete(c, k)
		}
		if e, ok := c["expires"].(float64); ok && e < 0 {
			delete(c, "expires")
		}
	}
	return out.Cookies, nil
}

func (s *session) missing() []string {
	now, err := s.read()
	have := map[string]string{}
	if err == nil {
		for _, f := range now {
			have[f.Key] = f.Value
		}
	}
	var out []string
	for _, f := range s.fields {
		if want, ok := s.typed[f.Key]; ok && have[f.Key] != want {
			out = append(out, f.Label)
		}
	}
	return out
}

func (s *session) intact() bool { return len(s.missing()) == 0 }

// settleMissing gives a page that restores its answers time to do it.
func (s *session) settleMissing() []string {
	chrome.WaitFor(3*time.Second, s.intact)
	return s.missing()
}

// pressRestore looks for an offer to bring a draft back, and takes it.
func (s *session) pressRestore() (string, error) {
	var label string
	err := s.p.Eval(`(() => {
  const offer = /\b(restore|resume|recover)\b|continue (where|your|from)|pick up where|use (my |your )?(saved|draft)|load (my |your )?draft|\bundo\b|bring .{0,20}back/i;
  for (const el of document.querySelectorAll('button,a,[role=button]')) {
    const r = el.getBoundingClientRect();
    const text = (el.innerText || '').trim();
    if (r.width > 1 && text.length < 60 && offer.test(text)) { el.click(); return text; }
  }
  return '';
})()`, &label)
	if label != "" {
		s.net.quiet(5 * time.Second)
	}
	return label, err
}
