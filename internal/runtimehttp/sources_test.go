package runtimehttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/folders"
	"github.com/agenity-org/agenity/internal/sources/sourcestest"
	"github.com/agenity-org/agenity/internal/vault"
	"github.com/agenity-org/agenity/internal/webdav"
	"github.com/agenity-org/agenity/internal/webdav/webdavtest"
)

const theProgram = "11111111-2222-3333-4444-555555555555"

// connected is the Library with a made-up place of documents.
type connected struct {
	*theLibrary
	at    *sourcestest.Service
	rests atomic.Bool
}

func newConnected(t *testing.T) *connected {
	h := &connected{theLibrary: newLibrary(t, ""), at: sourcestest.New(theProgram)}
	h.at.Known(t)
	h.itsOwn("dora") // ann calls the tools without a credential: she gets no document, whatever others may open
	h.at.Back = "http://localhost:9090" + sourcesBack
	keys, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
	h.works("the vault", err)
	h.person.Vault = keys
	theirs := AccountsOfPerson(h.person.People, keys)
	there := folders.Services{On: connectors.Here.DocumentServers, Way: func(service, person string) (webdav.Server, error) {
		return connectors.Here.DocumentsAt(service, theirs(person))
	}}
	h.person.Sources = sources.New(sources.Options{Services: there, Store: h.store.Sources(), Vault: keys, Memory: h.person.Memory, Kinds: map[string]sources.Kind{sourcestest.Name: h.at},
		Owners: SourceOwners(h.person.People), Rests: h.rests.Load})
	h.person.Memory.Behind(h.person.Sources)
	go h.person.Sources.Follow(t.Context())
	return h
}

// does sends a request from a browser at localhost.
func (h *connected) does(token, method, path, body string, into any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	h.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = "localhost:9090"
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.person.Handler().ServeHTTP(w, r)
	if into != nil {
		if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
			h.t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	return w
}

// comes is the browser that the place sends back: from another page, and without a sign-in here.
func (h *connected) comes(address string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", address, nil)
	r.Host = "localhost:9090"
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.Header.Set("Sec-Fetch-Mode", "navigate")
	r.Header.Set("Sec-Fetch-Dest", "document")
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.person.Handler().ServeHTTP(w, r)
	return w
}

type hers struct {
	Connections []sources.View
	Services    []sources.Service
	Signs       []signsIn
}

// place is the one place at which people sign in.
func (is hers) place(t *testing.T) signsIn {
	t.Helper()
	i := slices.IndexFunc(is.Signs, func(s signsIn) bool { return s.Kind == sourcestest.Name })
	if i < 0 {
		t.Fatalf("the page does not hear of it: %+v", is.Signs)
	}
	return is.Signs[i]
}

func (h *connected) has(token string) (is hers) {
	h.t.Helper()
	h.does(token, "GET", "/api/v1/sources?team=shop", "", &is)
	return is
}

// signsIn goes the whole way in the browser, and says where it ends.
func (h *connected) signsIn(token, as, body string) string {
	h.t.Helper()
	var go_ struct{ Address string }
	w := h.does(token, "POST", "/api/v1/sources/sign-in", body, &go_)
	at, err := h.at.Signs(go_.Address, as)
	h.works("the page of the place", err)
	u, _ := url.Parse(at)
	end := h.comes(u.RequestURI(), w.Result().Cookies()...)
	if text := end.Header().Get("Location"); end.Code != http.StatusSeeOther || strings.Contains(text, "code=") || strings.Contains(text, "state=") {
		h.t.Errorf("the browser goes on to %d %s", end.Code, text)
	}
	return end.Header().Get("Location")
}

func (h *connected) chooses(token, body string) {
	h.t.Helper()
	id := h.has(token).Connections[0].ID
	if w := h.does(token, "POST", "/api/v1/sources/"+id+"/places", body, nil); w.Code != http.StatusOK {
		h.t.Fatal(w.Code, w.Body)
	}
	h.isRead(token, id)
}

// isRead waits until a round has read all that lies in the last folder of a connection.
func (h *connected) isRead(token, id string) {
	h.t.Helper()
	eventually(h.t, "the folder is read", func() bool {
		all := h.has(token).Connections
		p := all[slices.IndexFunc(all, func(c sources.View) bool { return c.ID == id })].Places
		return len(p) > 0 && !p[len(p)-1].New && p[len(p)-1].Unread == 0
	})
}

func TestTheDocumentsOfOnePersonAreTheirs(t *testing.T) {
	h := newConnected(t)
	h.at.Drive("d", "Cabinet", "ada", "")
	h.at.Put("d", "work", "", "Work/", "")
	h.at.Put("d", "1", "work", "flour.md", "# Flour\n\nThe heliotrope flour costs 41.")
	h.at.Drive("s", "Contracts", "", "/sites/legal")
	h.at.Put("s", "2", "", "awning.md", "# The awning\n\nThe tuberose awning is rented until May.")
	h.at.Allow("/sites/legal")

	// The registration of the house: the first person writes it down.
	if is := h.has(h.ada()); is.place(t).Registration.Client != "" || !is.place(t).Registration.Browser || !is.place(t).Registration.May || len(is.Connections) != 0 {
		t.Errorf("at first: %+v", is)
	}
	if w := h.does(h.ada(), "POST", "/api/v1/sources/sign-in", `{"kind":"cabinet"}`, nil); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), sources.Registered) {
		t.Errorf("without a registration: %d %s", w.Code, w.Body)
	}
	for body, code := range map[string]int{`{"kind":"cabinet","client":"../common"}`: 422, `{"kind":"cabinet","client":"` + theProgram + `","tenant":"a/b"}`: 422, `{"kind":"another","client":"` + theProgram + `"}`: 409, `{"kind":"cabinet","client":"` + theProgram + `","tenant":"bakery.example.com"}`: 200} {
		if w := h.does(h.ada(), "PUT", "/api/v1/sources/registration", body, nil); w.Code != code {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if w := h.does(h.grace(), "PUT", "/api/v1/sources/registration", `{"kind":"cabinet"}`, nil); w.Code != http.StatusForbidden {
		t.Errorf("grace writes it down: %d", w.Code)
	}

	if to := h.signsIn(h.ada(), "nobody", `{"kind":"cabinet","from":"?view=connectors&team=shop&source=old"}`); to != "/app/?source=refused&team=shop&view=connectors#/connectors/cabinet" {
		t.Errorf("a no ends at %s", to)
	}
	if to := h.signsIn(h.ada(), "ada", `{"kind":"cabinet","from":"https://elsewhere.example.com/?team=shop"}`); !strings.HasPrefix(to, "/app/?") || !strings.Contains(to, "source=connected") {
		t.Errorf("it ends at %s", to)
	}
	h.chooses(h.ada(), `{"team":"shop","drive":"d","folder":"work","title":"Work"}`)
	for _, way := range ways {
		got := h.asks(way, "search", "q", "What does the heliotrope flour cost?")
		if want := strings.HasPrefix(way, "Ada"); strings.Contains(got, "costs 41") != want || strings.Contains(got, "document:") != want {
			t.Errorf("%s: %s", way, got) // dora works in the same project, and Grace may not open it
		}
		if got := h.asks(way, "open", "id", "document:cabinet/d/1"); strings.Contains(got, "costs 41") != strings.HasPrefix(way, "Ada") {
			t.Errorf("%s opens it: %s", way, got)
		}
	}
	id := h.has(h.ada()).Connections[0].ID
	if is := h.has(h.grace()); len(is.Connections) != 0 {
		t.Errorf("Grace sees %+v", is.Connections)
	}
	if got := h.onPhone("", "/sources?team=shop", 200); !strings.Contains(got, id) || !strings.Contains(got, `"Work"`) {
		t.Errorf("the phone of Ada says %s", got)
	}
	if got := h.onPhone(h.graceID, "/sources?team=shop", 200); strings.Contains(got, id) || !strings.Contains(got, `"connections":[]`) {
		t.Errorf("the phone of Grace says %s", got)
	}
	for _, c := range [][2]string{{"DELETE", ""}, {"POST", "/read"}, {"GET", "/folders?drive=d"}, {"GET", "/drives"}, {"POST", "/places"}} {
		if w := h.does(h.grace(), c[0], "/api/v1/sources/"+id+c[1], `{"team":"shop","drive":"d","folder":"work"}`, nil); w.Code != http.StatusNotFound {
			t.Errorf("Grace: %v %d %s", c, w.Code, w.Body)
		}
	}

	// An agent finds what all may open who read along with it: the one for whom it works, and whoever takes part.
	for token, as := range map[string]string{h.ada(): "ada", h.grace(): "grace"} {
		h.signsIn(token, as, `{"kind":"cabinet","sites":true}`)
		is := h.has(token)
		site := is.Connections[len(is.Connections)-1].ID
		if w := h.does(token, "POST", "/api/v1/sources/"+site+"/places", `{"team":"shop","drive":"s","title":"Contracts"}`, nil); w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
		h.isRead(token, site) // before it is closed for one of them
	}
	// Both are in the shop. In the bakery, which works on the same repository, Grace is alone at first.
	h.works("the shop is Grace's too", h.rt.Rights().Let("shop", rights.Who{Person: h.graceID, May: rights.Owns}))
	h.apart = true
	h.starts(h.graceID, "bakery", "cat", map[string]any{"roles": []string{"tech-lead"}})
	finds := func(agent string) bool {
		got := h.asks(agent+", who works for Grace", "search", "q", "tuberose awning")
		if there := strings.Contains(got, "rented until May"); there != strings.Contains(got, "name the document there and its place") {
			t.Errorf("an agent hears for whom it is, and only then: %s", got)
		}
		return strings.Contains(got, "rented until May")
	}
	eventually(t, "dora finds what both have", func() bool { return finds("dora") })
	h.at.Only("s", "2", "grace")
	if finds("dora") {
		t.Error("Ada is in the shop and reads what dora writes, and may not open it")
	}
	if !finds("cat") {
		t.Error("Grace may open it, and nobody else reads what cat writes")
	}
	h.works("letting Ada look", h.rt.Rights().Let("bakery", rights.Who{May: rights.Looks}))
	if finds("cat") {
		t.Error("Ada may look into the bakery now, reads what cat writes, and may not open it")
	}
	if got := ReadersOf(h.rt, nil)(runtime.Caller{Name: "dora"}); got != "" {
		t.Errorf("one that shows no credential asks for %q", got)
	}
	h.at.Only("s", "2")
	if !finds("dora") || !finds("cat") {
		t.Error("both may open it")
	}

	// No list and no other route has the key.
	var keys []map[string]any
	h.does(h.ada(), "GET", "/api/v1/vault", "", &keys)
	if len(keys) != 0 {
		t.Errorf("the list of keys has %v", keys)
	}
	for _, k := range h.person.Vault.List() {
		if w := h.does(h.ada(), "DELETE", "/api/v1/vault/"+k.ID, "", nil); w.Code != http.StatusNotFound {
			t.Errorf("another route takes it away: %d", w.Code)
		}
	}
	if env := strings.Join(h.person.gitAccess("", nil), " "); strings.Contains(env, "renewal-") {
		t.Error("an agent gets the key")
	}

	var receipt sources.Receipt
	h.does(h.ada(), "DELETE", "/api/v1/sources/"+id, "", &receipt)
	if receipt.Documents != 1 || !receipt.Key {
		t.Errorf("the receipt: %+v", receipt)
	}
	if got := h.asks("Ada's page", "search", "q", "heliotrope"); strings.Contains(got, "document:") || !strings.Contains(got, `"unknown":["heliotrope"]`) {
		t.Errorf("it is taken away, and there: %s", got)
	}
}

// A browser has one cookie for a sign-in. Whatever else comes back, a tab from before or a link from anywhere, leaves the one that runs.
func TestASignInRunsWhileAnotherTabComesBack(t *testing.T) {
	h := newConnected(t)
	h.at.Drive("d", "Cabinet", "ada", "")
	h.works("the registration", h.person.Sources.Register(t.Context(), sourcestest.Name, sources.Registration{Client: theProgram}))
	begins := func() (jar *http.Cookie, at string) {
		var to struct{ Address string }
		w := h.does(h.ada(), "POST", "/api/v1/sources/sign-in", `{"kind":"cabinet"}`, &to)
		end, err := h.at.Signs(to.Address, "ada")
		h.works("the page of the place", err)
		u, _ := url.Parse(end)
		return w.Result().Cookies()[0], u.RequestURI()
	}
	_, one := begins()
	jar, two := begins()
	for _, other := range []string{one, "/api/v1/sources/callback?state=x&code=y"} {
		w := h.comes(other, jar)
		if to := w.Header().Get("Location"); !strings.Contains(to, "source=late") || len(w.Result().Cookies()) != 0 {
			t.Errorf("%s: %s, and the cookies %v", other, to, w.Result().Cookies())
		}
	}
	w := h.comes(two, jar)
	if to := w.Header().Get("Location"); !strings.Contains(to, "source=connected") {
		t.Errorf("the one that runs ends at %s", to)
	}
	if c := w.Result().Cookies(); len(c) != 1 || c[0].MaxAge >= 0 {
		t.Errorf("its cookie stays: %v", c)
	}
}

// Where agents run as the same user as Agenity, what it keeps can be read by them. That is a question as soon as several persons are here.
func TestASignInRestsBesideTheAgentsOfOthers(t *testing.T) {
	h := newConnected(t)
	h.works("the registration", h.person.Sources.Register(t.Context(), sourcestest.Name, sources.Registration{Client: theProgram}))
	page := func() (is struct{ Rests, Contained bool }) {
		h.does(h.ada(), "GET", "/api/v1/sources?team=shop", "", &is)
		return is
	}
	if is := page(); is.Rests || is.Contained != h.rt.AgentsAreContained() {
		t.Errorf("%+v", is)
	}
	if rests := SourcesRest(h.rt, h.person.People)(); rests == h.rt.AgentsAreContained() {
		t.Errorf("two persons are here, and it rests: %v", rests)
	}
	alone, err := people.Open(t.TempDir(), "")
	h.works("the people", err)
	if SourcesRest(h.rt, alone)() {
		t.Error("one person alone")
	}
	h.rests.Store(true)
	if !page().Rests {
		t.Error("the page does not hear it")
	}
	for _, path := range []string{"sign-in", "code"} {
		if w := h.does(h.ada(), "POST", "/api/v1/sources/"+path, `{"kind":"cabinet"}`, nil); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"state":"resting"`) {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
}

func TestSigningInWhereNoBrowserComesBack(t *testing.T) {
	h := newConnected(t)
	h.at.Drive("d", "Cabinet", "ada", "")
	h.works("the registration", h.person.Sources.Register(t.Context(), sourcestest.Name, sources.Registration{Client: theProgram}))
	r := httptest.NewRequest("POST", "/api/v1/sources/sign-in", strings.NewReader(`{"kind":"cabinet"}`))
	r.Host = "agenity.example.com" // and nobody has said that this is the public address
	r.Header.Set("Authorization", "Bearer "+h.ada())
	w := httptest.NewRecorder()
	if h.person.Handler().ServeHTTP(w, r); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("it goes there and cannot come back: %d", w.Code)
	}
	var e sources.Entering
	h.does(h.ada(), "POST", "/api/v1/sources/code", `{"kind":"cabinet"}`, &e)
	if e.Code == "" || strings.Contains(e.At, e.Code) {
		t.Fatalf("%+v", e)
	}
	if w := h.does(h.grace(), "GET", "/api/v1/sources/code?id="+e.ID, "", nil); w.Code != http.StatusNotFound {
		t.Errorf("Grace looks at the code of Ada: %d", w.Code)
	}
	h.at.Entered(e.Code, "ada")
	eventually(t, "it is connected", func() bool {
		h.does(h.ada(), "GET", "/api/v1/sources/code?id="+e.ID, "", &e)
		return e.How == sources.Connected && len(h.has(h.ada()).Connections) == 1
	})
}

// A connector brings the folders, and each person finds in them what their own account opens there.
func TestTheFoldersOfAConnectorAreInTheLibrary(t *testing.T) {
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	connectorstest.Brings(t)
	h := newConnected(t)
	h.rt.SetVault(keysOf{h.person.Vault})
	connectors.Here.Accounts(h.rt.KeyOf)
	t.Cleanup(func() { connectors.Here.Accounts(nil) })
	there := webdavtest.New(t, "ada:hers", "grace:another")
	there.Put("/plans/flour.md", "# Flour\n\nThe heliotrope flour costs 41.")
	there.Put("/shared/awning.md", "# The awning\n\nThe tuberose awning is rented until May.")
	there.Hide("grace", "/plans/")
	addsConnector(t, h.twoPeople, h.ada(), aConnector+"id: meadow\nname: Meadow\ngives: [{kind: documents, form: webdav, address: \""+there.Address+"\"}]\nasks: [{id: account, name: Meadow account, fields: [{id: key, name: Key, secret: true}]}]\n",
		`{"meadow.account":{"key":"ada:hers"}}`)

	if all := h.has(h.ada()).Services; !slices.Equal(all, []sources.Service{{ID: "meadow", Connector: "meadow", Name: "Meadow", Account: true}}) {
		t.Errorf("Ada can choose from %+v", all)
	}
	if all := h.has(h.grace()).Services; len(all) != 1 || all[0].Account {
		t.Errorf("Grace has given no account: %+v", all)
	}
	connects := func(token, service string) (id string, w *httptest.ResponseRecorder) {
		var is struct{ ID string }
		w = h.does(token, "POST", "/api/v1/sources/services", `{"service":"`+service+`"}`, &is)
		return is.ID, w
	}
	if id, w := connects(h.grace(), "meadow"); id != "" || w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), `"state":"`+sources.NoAccount+`"`) {
		t.Errorf("Grace comes in with the account of Ada: %d %s", w.Code, w.Body)
	}
	if _, w := connects(h.ada(), "pond"); !strings.Contains(w.Body.String(), `"state":"`+sources.Off+`"`) {
		t.Errorf("a service that is not there: %d %s", w.Code, w.Body)
	}
	id, _ := connects(h.ada(), "meadow")
	var in struct {
		Drives  []sources.Drive
		Folders []sources.Folder
	}
	h.does(h.ada(), "GET", "/api/v1/sources/"+id+"/drives", "", &in)
	h.does(h.ada(), "GET", "/api/v1/sources/"+id+"/folders?drive="+id, "", &in)
	if len(in.Drives) != 1 || in.Drives[0].ID != id || len(in.Folders) != 2 || in.Folders[0].ID != "/plans/" {
		t.Fatalf("%+v", in)
	}
	for _, f := range []string{"plans", "shared"} {
		h.chooses(h.ada(), `{"team":"shop","drive":"`+id+`","folder":"/`+f+`/","title":"`+f+`"}`)
	}
	flour := regexp.MustCompile("document:connector/" + id + "/[a-z2-7]{16}").FindString(h.asks("Ada's page", "search", "q", "What does the heliotrope flour cost?"))
	if flour == "" {
		t.Fatal("Ada does not find it")
	}
	for _, way := range ways {
		want := strings.HasPrefix(way, "Ada")
		if got := h.asks(way, "search", "q", "What does the heliotrope flour cost?"); strings.Contains(got, "costs 41") != want || strings.Contains(got, "/plans") {
			t.Errorf("%s: %s", way, got)
		}
		if got := h.asks(way, "open", "id", "document:connector/"+id+"//plans/flour.md"); strings.Contains(got, "costs 41") {
			t.Errorf("%s opens it by where it lies: %s", way, got)
		}
		if got := h.asks(way, "open", "id", flour); strings.Contains(got, "costs 41") != want {
			t.Errorf("%s opens it: %s", way, got)
		}
	}
	if w := h.does(h.grace(), "GET", "/api/v1/sources/"+id+"/folders?drive="+id, "", nil); w.Code != http.StatusNotFound {
		t.Errorf("Grace looks through Ada's folders: %d %s", w.Code, w.Body)
	}

	answer(t, h.person, h.grace(), "POST", "/api/v1/connectors/meadow/account", `{"ask":"meadow.account","values":{"key":"grace:another"}}`, 200, nil)
	hers, _ := connects(h.grace(), "meadow")
	h.chooses(h.grace(), `{"team":"shop","drive":"`+hers+`","title":"All of it"}`)
	if got := h.asks("Grace's page", "search", "q", "tuberose awning"); !strings.Contains(got, "rented until May") {
		t.Errorf("Grace: %s", got)
	}
	if got := h.asks("Grace's page", "search", "q", "heliotrope flour"); strings.Contains(got, "costs 41") {
		t.Errorf("Grace may not open that folder there: %s", got)
	}

	uses := func(token, more string) string {
		return answer(t, h.person, token, "GET", "/api/v1/connectors/meadow/uses"+more, "", 200, nil).Body.String()
	}
	if got := uses(h.ada(), ""); !strings.Contains(got, "Your folders in the Library") || !strings.Contains(got, "Folders of somebody else") || !strings.Contains(got, "goes out of the Library") {
		t.Errorf("before it is taken away: %s", got)
	}
	if got := uses(h.ada(), "?kind=documents&gift=meadow"); !strings.Contains(got, "found again") {
		t.Errorf("before it is switched off: %s", got)
	}
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/connectors/meadow", "", 200, nil)
	for who, token := range map[string]string{"Ada": h.ada(), "Grace": h.grace()} {
		if is := h.has(token); len(is.Connections) != 0 || len(is.Services) != 0 {
			t.Errorf("%s still has %+v", who, is)
		}
		if got := h.asks(who+"'s page", "search", "q", "tuberose awning"); strings.Contains(got, "rented until May") {
			t.Errorf("%s still finds %s", who, got)
		}
	}
}

// What was read at a service goes when its connector has it no more: with another version, and with the connector itself. A service that
// stays is the same one, however many there are beside it.
func TestWhatWasReadGoesWithItsService(t *testing.T) {
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	connectorstest.Brings(t)
	h := newConnected(t)
	h.rt.SetVault(keysOf{h.person.Vault})
	connectors.Here.Accounts(h.rt.KeyOf)
	t.Cleanup(func() { connectors.Here.Accounts(nil) })
	there := webdavtest.New(t, "ada:hers")
	there.Put("/plans/flour.md", "# Flour\n\nThe heliotrope flour costs 41.")
	there.Put("/shared/awning.md", "# The awning\n\nThe tuberose awning is rented until May.")
	const plans, shared, voice = `{kind: documents, form: webdav, address: "ADDRESS"}`, `{kind: documents, id: meadow-shared, name: Shared, form: webdav, address: "ADDRESS/shared"}`, `{kind: voice, address: "ADDRESS", listens: {model: ear}, account: account}`
	file := func(gives ...string) string {
		return aConnector + "id: meadow\nname: Meadow\ngives: [" + strings.ReplaceAll(strings.Join(gives, ", "), "ADDRESS", there.Address) + "]\nasks: [{id: account, name: Meadow account, fields: [{id: key, name: Key, secret: true}]}]\n"
	}
	const account = `{"meadow.account":{"key":"ada:hers"}}`
	connects := func(service, folder string) {
		t.Helper()
		var is struct{ ID string }
		if w := h.does(h.ada(), "POST", "/api/v1/sources/services", `{"service":"`+service+`"}`, &is); is.ID == "" {
			t.Fatalf("%s: %d %s", service, w.Code, w.Body)
		}
		if w := h.does(h.ada(), "POST", "/api/v1/sources/"+is.ID+"/places", `{"team":"shop","drive":"`+is.ID+`","folder":"`+folder+`","title":"`+service+`"}`, nil); w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", service, w.Code, w.Body)
		}
		h.isRead(h.ada(), is.ID)
	}
	finds := func(when string, flour, awning bool) {
		t.Helper()
		if got := strings.Contains(h.asks("Ada's page", "search", "q", "What does the heliotrope flour cost?"), "costs 41"); got != flour {
			t.Errorf("%s: she finds the flour: %v", when, got)
		}
		if got := strings.Contains(h.asks("Ada's page", "search", "q", "tuberose awning"), "rented until May"); got != awning {
			t.Errorf("%s: she finds the awning: %v", when, got)
		}
		left := 0
		for _, one := range []bool{flour, awning} {
			if one {
				left++
			}
		}
		if is := h.has(h.ada()).Connections; len(is) != left {
			t.Errorf("%s: she has connected %+v", when, is)
		}
	}

	addsConnector(t, h.twoPeople, h.ada(), file(plans), account)
	connects("meadow", "/plans/")
	finds("at first", true, false)
	addsConnector(t, h.twoPeople, h.ada(), file(plans, shared), "")
	finds("with a second service beside it", true, false)
	connects("meadow/meadow-shared", "/")
	finds("with both", true, true)
	addsConnector(t, h.twoPeople, h.ada(), file(shared), "")
	finds("without the first one", false, true)
	addsConnector(t, h.twoPeople, h.ada(), file(voice), "")
	finds("without folders", false, false)
	addsConnector(t, h.twoPeople, h.ada(), file(plans, shared), "")
	finds("with folders again", false, false)
	connects("meadow/meadow-shared", "/")
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/connectors/meadow", "", 200, nil)
	finds("without the connector", false, false)
	addsConnector(t, h.twoPeople, h.ada(), file(plans, shared), account)
	finds("with the next one of this name", false, false)
}

// Another website can make a browser send a GET. Where nobody shows a token, it could use up what a service allows this person.
func TestAForeignPageCannotUseUpWhatAServiceAllows(t *testing.T) {
	h := newConnected(t)
	h.person.AuthToken = ""
	here := h.person.Handler() // one, because it counts
	asks := func(path, page string) int {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = "localhost:9090"
		if page != "" {
			r.Header.Set("X-Agenity-Page", page)
		}
		w := httptest.NewRecorder()
		here.ServeHTTP(w, r)
		return w.Code
	}
	for i := range 12 {
		path := "/api/v1/sources/none/" + []string{"drives", "folders"}[i%2]
		if code := asks(path, ""); (code == http.StatusTooManyRequests) != (i >= 10) {
			t.Fatalf("request %d for %s: %d", i+1, path, code)
		}
	}
	if code := asks("/api/v1/sources/none/drives", "1"); code == http.StatusTooManyRequests {
		t.Fatal("the page itself is held up by what others have asked")
	}
}
