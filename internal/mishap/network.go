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
}

func watch(p *chrome.Page) *network {
	n := &network{open: map[string]bool{}, posts: map[string]bool{}, posted: map[string]bool{}, last: time.Now()}
	p.On("Network.requestWillBeSent", func(raw json.RawMessage) {
		var e struct {
			ID      string `json:"requestId"`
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
			n.posts[e.ID] = true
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
		return len(n.open) == 0 && time.Since(n.last) > 350*time.Millisecond
	})
}

// delivered reports whether the server has accepted a submission since reset.
func (n *network) delivered() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.took
}
