package githubapptest

import (
	"html/template"
	"net/http"
	"net/url"
	"strings"
)

var page = template.Must(template.New("").Parse(`<!doctype html><title>GitHub</title><h1>{{.Title}}</h1>{{range .Buttons}}<p><a href="{{.To}}">{{.Name}}</a></p>{{end}}`))

type button struct{ Name, To string }

// Pages is the host for a browser: before it stand the two pages at which a person says yes, the one that makes an App out of
// a manifest and the one that installs it. All else goes to the host. The buttons are links, because nobody signs in here.
func (h *Host) Pages() http.Handler {
	say := func(w http.ResponseWriter, title string, buttons ...button) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = page.Execute(w, map[string]any{"Title": title, "Buttons": buttons})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slug, installs := strings.CutPrefix(r.URL.Path, "/github-apps/") // as at a server of a company
		slug, installs2 := strings.CutSuffix(slug, "/installations/new")
		switch {
		case strings.HasSuffix(r.URL.Path, "/settings/apps/new") && r.Method == http.MethodPost:
			back, err := h.Create(h.URL+r.URL.Path, r.PostFormValue("manifest"), r.URL.Query().Get("state"))
			if err != nil {
				say(w, err.Error())
				return
			}
			say(w, "Create GitHub App", button{"Create", back})
		case installs && installs2 && r.URL.Query().Has("repository"):
			http.Redirect(w, r, h.Install(slug, r.URL.Query()["repository"]...), http.StatusFound)
		case installs && installs2:
			h.mu.Lock()
			all := url.Values{}
			for _, repo := range h.repositories {
				if a := h.app(slug); a != nil && strings.HasPrefix(repo.path, a.owner.name+"/") && len(all["repository"]) == 0 {
					all.Add("repository", repo.path)
				}
			}
			h.mu.Unlock()
			say(w, "Install "+slug, button{"Install for " + strings.Join(all["repository"], ", "), "?" + all.Encode()})
		default:
			h.ServeHTTP(w, r)
		}
	})
}
