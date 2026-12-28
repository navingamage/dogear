// Package demo serves the same benefits form twice. One loses answers in the
// usual ways and the other keeps them.
package demo

import (
	"fmt"
	"html"
	"net"
	"net/http"
	"strings"

	"github.com/navingamage/dogear/internal/draft"
)

// Cookie signs in to either form.
const Cookie = "session=demo"

// Server is the pair of running forms.
type Server struct {
	Forgetful, Kept string
	close           []func()
}

// Start serves both on this machine only.
func Start() (*Server, error) {
	s := &Server{}
	for _, v := range []struct {
		url  *string
		keep bool
	}{{&s.Forgetful, false}, {&s.Kept, true}} {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			s.Close()
			return nil, err
		}
		srv := &http.Server{Handler: site(v.keep)}
		go srv.Serve(l)
		s.close = append(s.close, func() { srv.Close() })
		*v.url = "http://" + l.Addr().String() + "/apply"
	}
	return s, nil
}

// Close stops both.
func (s *Server) Close() {
	for _, c := range s.close {
		c()
	}
}

func site(keep bool) http.Handler {
	show := func(w http.ResponseWriter, title, body string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// Pages about a signed-in person are commonly sent this way.
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>%s</title>
<style>body{font:16px/1.5 system-ui;max-width:36rem;margin:2rem auto}label{display:block;margin:.7rem 0}input,select,textarea{font:inherit;display:block;width:100%%}input[type=checkbox]{display:inline;width:auto}</style></head>
<body><h1>%s</h1>%s</body></html>`, title, title, body)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/keep.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		fmt.Fprint(w, draft.Script)
	})
	mux.HandleFunc("/sign-in", func(w http.ResponseWriter, r *http.Request) {
		show(w, "Sign in", `<p>Your session has expired.</p><form method="post"><label>Password <input type="password" name="password"></label><button>Sign in</button></form>`)
	})
	mux.HandleFunc("/apply", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("session"); err != nil || c.Value != "demo" {
			http.Redirect(w, r, "/sign-in", http.StatusSeeOther)
			return
		}
		if r.Method != http.MethodPost {
			show(w, "Apply for housing support", form(keep, "", nil))
			return
		}
		for _, name := range []string{"name", "email", "phone", "address", "moved", "situation", "reason"} {
			if strings.TrimSpace(r.PostFormValue(name)) == "" {
				back := r
				if !keep {
					back = nil // the blank form comes back, as if nothing had been typed
				}
				show(w, "Apply for housing support", form(keep, `<p role="alert">Please answer every question.</p>`, back))
				return
			}
		}
		script := ""
		if keep {
			script = keepScript
		}
		show(w, "Application received", `<p data-keep-clear>We will write to you within ten days.</p>`+script)
	})
	return mux
}

const keepScript = `<script src="/keep.js" defer></script>`

func form(keep bool, message string, r *http.Request) string {
	val := func(name string) string {
		if r == nil {
			return ""
		}
		return html.EscapeString(r.PostFormValue(name))
	}
	sel := func(name, option string) string {
		if r != nil && r.PostFormValue(name) == option {
			return " selected"
		}
		return ""
	}
	tick := ""
	if val("children") != "" {
		tick = " checked"
	}
	attr, script := "", ""
	if keep {
		attr, script = " data-keep", keepScript
	}
	return message + `<form method="post"` + attr + `>
<label>Full name <input name="name" autocomplete="name" required value="` + val("name") + `"></label>
<label>Email <input name="email" type="email" required value="` + val("email") + `"></label>
<label>Phone number <input name="phone" type="tel" required value="` + val("phone") + `"></label>
<label>Current address <input name="address" required value="` + val("address") + `"></label>
<label>Date you moved in <input name="moved" type="date" required value="` + val("moved") + `"></label>
<label>Who do you live with? <select name="situation" required><option value="">Choose</option><option` + sel("situation", "Alone") + `>Alone</option><option` + sel("situation", "With family") + `>With family</option></select></label>
<label><input name="children" type="checkbox" value="yes"` + tick + `> There are children in the home</label>
<label>Tell us what has happened <textarea name="reason" rows="6" required>` + val("reason") + `</textarea></label>
<button>Send application</button></form>` + script
}
