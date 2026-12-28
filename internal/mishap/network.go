package mishap

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/navingamage/dogear/internal/chrome"
)

// network follows a page's requests, to know when a submission has settled and
// how the server answered it.
type network struct {
	mu     sync.Mutex
	open   map[string]bool
	posts  map[string]bool // requests that carried the form, or loaded a page
	last   time.Time
	posted map[string]bool // requests that carried answers
	took   bool            // one of those was answered without an error
	active bool

	begun   bool // a page or the form was asked for, or a page arrived
	landing bool // a page was asked for and has not arrived
}

func watch(p *chrome.Page) *network {
	n := &network{open: map[string]bool{}, posts: map[string]bool{}, posted: map[string]bool{}, last: time.Now()}
	p.On("Network.requestWillBeSent", func(raw json.RawMessage) {
		var e struct {
			ID      string `json:"requestId"`
			Frame   string `json:"frameId"`
			Type    string `json:"type"`
			Request struct {
				Method string `json:"method"`
			} `json:"request"`
		}
		json.Unmarshal(raw, &e)
		n.mu.Lock()
		defer n.mu.Unlock()
		n.open[e.ID] = true
		n.last = time.Now()
		if e.Type == "Document" || e.Request.Method != "GET" && e.Request.Method != "OPTIONS" {
			n.posts[e.ID], n.begun = true, true
			n.landing = n.landing || e.Type == "Document" && e.Frame == p.Target()
			n.posted[e.ID] = e.Request.Method != "GET"
		}
	})
	p.On("Network.responseReceived", func(raw json.RawMessage) {
		var e struct {
			ID       string `json:"requestId"`
			Response struct {
				Status int `json:"status"`
			} `json:"response"`
		}
		json.Unmarshal(raw, &e)
		n.mu.Lock()
		defer n.mu.Unlock()
		if n.posts[e.ID] && n.active {
			n.took = n.took || n.posted[e.ID] && e.Response.Status < 400
		}
	})
	p.On("Page.frameNavigated", func(raw json.RawMessage) {
		var e struct {
			Frame struct {
				Parent string `json:"parentId"`
			} `json:"frame"`
		}
		json.Unmarshal(raw, &e)
		if e.Frame.Parent != "" {
			return
		}
		n.mu.Lock()
		defer n.mu.Unlock()
		n.begun, n.landing, n.last = true, false, time.Now()
	})
	done := func(raw json.RawMessage) {
		var e struct {
			ID string `json:"requestId"`
		}
		json.Unmarshal(raw, &e)
		n.mu.Lock()
		defer n.mu.Unlock()
		delete(n.open, e.ID)
		n.last = time.Now()
	}
	p.On("Network.loadingFinished", done)
	p.On("Network.loadingFailed", done)
	return n
}

// reset starts counting for a submission.
func (n *network) reset() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.active, n.took = true, false
	n.begun, n.landing = false, false
	n.last = time.Now()
	clear(n.open)
	clear(n.posts)
	clear(n.posted)
}

// quiet waits until no request has started or finished for a moment.
func (n *network) quiet(limit time.Duration) {
	chrome.WaitFor(limit, func() bool {
		n.mu.Lock()
		defer n.mu.Unlock()
		idle := time.Since(n.last)
		// A download never brings a page, so do not hold out for one.
		return len(n.open) == 0 && idle > 350*time.Millisecond && (!n.landing || idle > 3*time.Second)
	})
}

// settle waits for something that was just set off to begin, and then for it to
// finish. A site may think for a while before it sends anything, and a busy
// machine always does. When stopped returns true nothing is coming.
func (n *network) settle(limit time.Duration, stopped func() bool) {
	chrome.WaitFor(2*time.Second, func() bool {
		n.mu.Lock()
		begun := n.begun
		n.mu.Unlock()
		return begun || stopped != nil && stopped()
	})
	n.quiet(limit)
}

// refused reports whether the browser would not send the form.
func refused(p *chrome.Page) bool {
	var no bool
	err := p.Eval("(() => { const f = window.__form; return !!f && f.tagName === 'FORM' && !f.noValidate && !window.__submit?.formNoValidate && f.matches(':invalid') })()", &no)
	return err == nil && no
}

// delivered reports whether the server has accepted a submission since reset.
func (n *network) delivered() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.took
}
