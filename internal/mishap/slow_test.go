package mishap

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A site that thinks before it sends must not be judged while it is thinking.
func TestSlowToSend(t *testing.T) {
	needChrome(t)
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if _, err := r.Cookie("in"); err != nil && r.Method == http.MethodPost {
			io.WriteString(w, "<h1>Sign in</h1>")
			return
		}
		if r.Method == http.MethodPost {
			io.WriteString(w, "<h1>Thank you</h1>")
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "in", Value: "yes", Path: "/"})
		io.WriteString(w, `<form method="post"><textarea name="story"></textarea><button>Send</button></form>
<script>const f = document.forms[0];
f.onsubmit = (e) => { e.preventDefault(); setTimeout(() => f.submit(), 900) }
if (location.search) { f.story.value = localStorage.s || ''; f.story.oninput = () => { localStorage.s = f.story.value } }</script>`)
	}))
	defer srv.Close()
	only := []string{"broken", "offline", "expired"}
	_, got := verdicts(t, Options{URL: srv.URL + "/?keeps", Only: only})
	for _, id := range only {
		if got[id].Verdict != Kept {
			t.Errorf("%s = %s, want kept", id, got[id].Verdict)
		}
	}
	if _, got = verdicts(t, Options{URL: srv.URL, Only: only}); got["expired"].Verdict != Lost {
		t.Errorf("expired = %s, and nothing was saved", got["expired"].Verdict)
	}
}
