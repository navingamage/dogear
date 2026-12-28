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
	show := func(w http.ResponseWriter, r *http.Request, title, body string) {
		lang, t := language(r)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// Pages about a signed-in person are commonly sent this way.
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, `<!doctype html><html lang="%s"><head><meta charset="utf-8"><title>%s</title>
<style>body{font:16px/1.5 system-ui;max-width:36rem;margin:2rem auto}label{display:block;margin:.7rem 0}input,select,textarea{font:inherit;display:block;width:100%%}input[type=checkbox]{display:inline;width:auto}</style></head>
<body><h1>%s</h1>%s</body></html>`, lang, t(title), t(title), body)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/keep.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		fmt.Fprint(w, draft.Script)
	})
	mux.HandleFunc("/sign-in", func(w http.ResponseWriter, r *http.Request) {
		show(w, r, "Sign in", `<p>Your session has expired.</p><form method="post"><label>Password <input type="password" name="password"></label><button>Sign in</button></form>`)
	})
	mux.HandleFunc("/apply", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("session"); err != nil || c.Value != "demo" {
			http.Redirect(w, r, "/sign-in", http.StatusSeeOther)
			return
		}
		if r.Method != http.MethodPost {
			show(w, r, "Apply for housing support", form(r, keep, "", nil))
			return
		}
		for _, name := range []string{"name", "email", "phone", "address", "moved", "situation", "reason"} {
			if strings.TrimSpace(r.PostFormValue(name)) == "" {
				back := r
				if !keep {
					back = nil // the blank form comes back, as if nothing had been typed
				}
				show(w, r, "Apply for housing support", form(r, keep, "Please answer every question.", back))
				return
			}
		}
		script := ""
		if keep {
			script = keepScript
		}
		show(w, r, "Application received", `<p data-keep-clear>We will write to you within ten days.</p>`+script)
	})
	return mux
}

const keepScript = `<script src="/keep.js" defer></script>`

// french covers the words on the form, for the link that changes language.
var french = map[string]string{
	"Apply for housing support": "Demander une aide au logement", "Please answer every question.": "Répondez à toutes les questions.",
	"Full name": "Nom complet", "Email": "Courriel", "Phone number": "Téléphone", "Current address": "Adresse actuelle",
	"Date you moved in": "Date d'arrivée", "Who do you live with?": "Avec qui vivez-vous ?", "Choose": "Choisir",
	"Alone": "Seul", "With family": "En famille", "There are children in the home": "Des enfants vivent au foyer",
	"Tell us what has happened": "Dites-nous ce qui s'est passé", "Send application": "Envoyer", "Clear": "Effacer",
}

func language(r *http.Request) (string, func(string) string) {
	if r.URL.Query().Get("lang") != "fr" {
		return "en", func(s string) string { return s }
	}
	return "fr", func(s string) string {
		if f, ok := french[s]; ok {
			return f
		}
		return s
	}
}

// form writes the questions. answers is the request to fill them in from, if
// there is one.
func form(page *http.Request, keep bool, message string, answers *http.Request) string {
	lang, t := language(page)
	val := func(name string) string {
		if answers == nil {
			return ""
		}
		return html.EscapeString(answers.PostFormValue(name))
	}
	sel := func(name, option string) string {
		if answers != nil && answers.PostFormValue(name) == option {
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
	if message != "" {
		message = `<p role="alert">` + t(message) + `</p>`
	}
	other := `<p><a href="?lang=fr" hreflang="fr">Français</a></p>`
	if lang == "fr" {
		other = `<p><a href="?lang=en" hreflang="en">English</a></p>`
	}
	return other + message + `<form method="post"` + attr + `>
<label>` + t("Full name") + ` <input name="name" autocomplete="name" required value="` + val("name") + `"></label>
<label>` + t("Email") + ` <input name="email" type="email" required value="` + val("email") + `"></label>
<label>` + t("Phone number") + ` <input name="phone" type="tel" required value="` + val("phone") + `"></label>
<label>` + t("Current address") + ` <input name="address" required value="` + val("address") + `"></label>
<label>` + t("Date you moved in") + ` <input name="moved" type="date" required value="` + val("moved") + `"></label>
<label>` + t("Who do you live with?") + ` <select name="situation" required><option value="">` + t("Choose") + `</option><option value="alone"` + sel("situation", "alone") + `>` + t("Alone") + `</option><option value="family"` + sel("situation", "family") + `>` + t("With family") + `</option></select></label>
<label><input name="children" type="checkbox" value="yes"` + tick + `> ` + t("There are children in the home") + `</label>
<label>` + t("Tell us what has happened") + ` <textarea name="reason" rows="6" required>` + val("reason") + `</textarea></label>
<button>` + t("Send application") + `</button> <button type="reset">` + t("Clear") + `</button></form>` + script
}
