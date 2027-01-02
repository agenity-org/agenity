package runtimehttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/sources/sourcestest"
)

// stranger is a place of documents that Agenity has never heard of, with a form of its own. Each key opens some of its files.
type stranger struct {
	*httptest.Server
	mu    sync.Mutex
	files map[string]string          // by their path
	opens map[string]map[string]bool // by the key, and then the folder at the top
	asked map[string]int
}

func newStranger(t *testing.T) *stranger {
	s := &stranger{files: map[string]string{}, opens: map[string]map[string]bool{}, asked: map[string]int{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		opens, is := s.opens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		if !is {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		may := func(p string) bool { return opens[strings.SplitN(strings.TrimPrefix(p, "/"), "/", 2)[0]] }
		s.asked[r.Method+" "+path.Base(r.URL.Path)]++
		switch r.URL.Path {
		case "/v3/file":
			text, is := s.files[r.URL.Query().Get("path")]
			if !is || !may(r.URL.Query().Get("path")) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte(text))
		case "/v3/list":
			all, seen := []map[string]any{}, map[string]bool{}
			for p, text := range s.files {
				rest, in := strings.CutPrefix(p, r.URL.Query().Get("folder"))
				name, _, deeper := strings.Cut(rest, "/")
				if !in || !may(p) || seen[name] {
					continue
				}
				seen[name] = true
				all = append(all, map[string]any{"name": name, "folder": deeper, "size": len(text), "changed": 1767225600, "version": text[:min(len(text), 40)]})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"entries": all})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *stranger) has(what string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked[what]
}

func (s *stranger) sets(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change()
}

// A place of documents of somebody else is connected, read and searched without one line in the program: here with the example that
// "agenity connector new --kind documents" writes (docs/adr/0097). Each person finds what their own key opens there.
func TestAPlaceOfDocumentsThatNobodyKnew(t *testing.T) {
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	there := newStranger(t)
	there.files["/plans/flour & salt.md"] = "# Flour\n\nThe heliotrope flour costs 41."
	there.files["/plans/2027/awning.md"] = "# The awning\n\nThe tuberose awning is rented until May."
	there.files["/diary/monday.md"] = "# Monday\n\nThe oleander is mine."
	there.opens["hers"] = map[string]bool{"plans": true, "diary": true}
	there.opens["another"] = map[string]bool{}

	files, err := connectors.Template(connectors.Documents)
	if err != nil {
		t.Fatal(err)
	}
	h := newConnected(t)
	it := connectorstest.Adds(t, files, map[string]string{"address": there.URL + "/v3"})
	h.rt.SetVault(keysOf{h.person.Vault})
	connectors.Here.Accounts(h.rt.KeyOf)
	t.Cleanup(func() { connectors.Here.Accounts(nil) })
	ask := it.Asks[0].ID
	for who, key := range map[string]string{h.ada(): "hers", h.grace(): "another"} {
		answer(t, h.person, who, "POST", "/api/v1/connectors/"+it.ID+"/account", `{"ask":"`+ask+`","values":{"key":"`+key+`"}}`, 200, nil)
	}
	service := h.has(h.ada()).Services[0]
	if service.Connector != it.ID || service.Name != it.Name || !service.Account {
		t.Fatalf("Ada can choose %+v", service)
	}

	var is struct{ ID string }
	if w := h.does(h.ada(), "POST", "/api/v1/sources/services", `{"service":"`+service.ID+`"}`, &is); is.ID == "" {
		t.Fatal(w.Code, w.Body)
	}
	var in struct{ Folders []struct{ ID, Name string } }
	h.does(h.ada(), "GET", "/api/v1/sources/"+is.ID+"/folders?drive="+is.ID, "", &in)
	if len(in.Folders) != 2 || in.Folders[0].ID != "/diary/" || in.Folders[1].ID != "/plans/" {
		t.Fatalf("its folders: %+v", in)
	}
	h.chooses(h.ada(), `{"team":"shop","drive":"`+is.ID+`","folder":"/plans/","title":"Plans"}`)
	if p := h.has(h.ada()).Connections[0].Places; len(p) != 1 || p[0].Files != 2 || there.has("GET file") != 2 {
		t.Errorf("%+v, and %d files were fetched", p, there.has("GET file"))
	}
	for words, want := range map[string]string{"heliotrope flour": "costs 41", "tuberose awning": "rented until May", "oleander": ""} {
		for _, way := range ways {
			got, finds := h.asks(way, "search", "q", words), want != "" && strings.HasPrefix(way, "Ada")
			if want != "" && strings.Contains(got, want) != finds || strings.Contains(got, "is mine") {
				t.Errorf("%s looks for %s: %s", way, words, got)
			}
		}
	}
	if there.has("HEAD file") == 0 {
		t.Error("nobody asked there whether she may still open it")
	}
	if w := h.does(h.grace(), "POST", "/api/v1/sources/services", `{"service":"`+service.ID+`"}`, nil); w.Code != http.StatusOK && w.Code != http.StatusCreated {
		t.Errorf("Grace with a key of her own: %d %s", w.Code, w.Body)
	}

	// What she may not open there any more is not found here, at once.
	there.sets(func() { there.opens["hers"]["plans"] = false })
	if got := h.asks("Ada's page", "search", "q", "heliotrope flour"); strings.Contains(got, "costs 41") {
		t.Errorf("Ada finds what is closed to her there: %s", got)
	}
}

// A place at which each person signs in stands under "Connectors" like any other. There everybody reads their own sign-in and nobody else's, also
// who may change this Agenity.
func TestTheConnectorOfAPlaceShowsEachTheirOwn(t *testing.T) {
	h := newConnected(t)
	connectorstest.Brings(t, sourcestest.Connector)
	h.at.Drive("g", "Cabinet", "grace", "")
	h.at.Put("g", "work", "", "Payroll/", "")
	h.at.Put("g", "1", "work", "pay.md", "# Pay\n\nThe heliotrope pays 41.")
	if w := h.does(h.ada(), "PUT", "/api/v1/sources/registration", `{"kind":"cabinet","client":"`+theProgram+`"}`, nil); w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body)
	}
	if to := h.signsIn(h.grace(), "grace", `{"kind":"cabinet","from":"?team=shop"}`); !strings.Contains(to, "source=connected") {
		t.Fatal(to)
	}
	h.chooses(h.grace(), `{"team":"shop","drive":"g","folder":"work","title":"Payroll"}`)
	id := h.has(h.grace()).Connections[0].ID
	accounts := func(token string) (all []shownAccount, text string) {
		t.Helper()
		var is struct{ Connectors []shownConnector }
		text = answer(t, h.person, token, "GET", "/api/v1/connectors", "", 200, &is).Body.String()
		for _, c := range is.Connectors {
			if c.ID == sourcestest.Name {
				return c.Accounts, text
			}
		}
		t.Fatal("the place is no connector")
		return nil, ""
	}
	if all, _ := accounts(h.grace()); len(all) != 1 || all[0].ID != id || all[0].Kept != connectors.Documents || !all[0].Mine {
		t.Errorf("Grace reads %+v", all)
	}
	if all, text := accounts(h.ada()); len(all) != 0 || strings.Contains(text, id) || strings.Contains(text, "grace@") || strings.Contains(text, "Payroll") {
		t.Errorf("Ada reads of Grace: %+v", all)
	}
	if text := answer(t, h.person, h.ada(), "GET", "/api/v1/connectors/"+sourcestest.Name+"/uses", "", 200, nil).Body.String(); strings.Contains(text, "grace@") || strings.Contains(text, "Payroll") || strings.Contains(text, id) {
		t.Errorf("what uses it names what is Grace's: %s", text)
	}
}
