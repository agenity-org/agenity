package runtimehttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/phones"
	"github.com/agenity-org/agenity/internal/rooms"
)

// aHub is one that the phones of a test ask. It is made before them and so ends after them: its end
// waits for whoever still asks something, and that can be 25 s.
func aHub(t *testing.T) (address string) {
	hub := httptest.NewServer(rooms.NewHub())
	t.Cleanup(hub.Close)
	return hub.URL
}

func phonesOf(t *testing.T, hub string) *phones.Phones {
	t.Helper()
	p, err := phones.New(phones.Options{Dir: t.TempDir(), Hub: hub})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// onPhone asks as the phone of this person does, and gives what it hears.
func (h *twoPeople) onPhone(person, path string, code int) string {
	h.t.Helper()
	w, r := httptest.NewRecorder(), httptest.NewRequest("GET", "/api/v1"+path, nil)
	h.person.whatAPhoneAsks().ServeHTTP(w, r.WithContext(h.person.inNameOf(r.Context(), person)))
	if w.Code != code {
		h.t.Errorf("%s: %d %.200s, and not %d", path, w.Code, w.Body, code)
	}
	return w.Body.String()
}

// Whoever finds a phone finds no key, no terminal and no setting with it.
func TestAPhoneHasNoWayToWhatIsSecret(t *testing.T) {
	s := &Server{Phones: phonesOf(t, "")}
	h := noWayUp(s.whatAPhoneAsks())
	for _, one := range []string{
		"GET /api/v1/vault", "POST /api/v1/vault", "GET /api/v1/claude-accounts", "POST /api/v1/claude-logins", "GET /api/v1/setup", "PUT /api/v1/setup",
		"GET /api/v1/sessions", "POST /api/v1/sessions", "DELETE /api/v1/sessions/lead", "GET /api/v1/sessions/lead/stream", "GET /api/v1/git-providers",
		"GET /api/v1/phones", "POST /api/v1/phones", "DELETE /api/v1/phones/a", "POST /api/v1/jwt/mint", "PUT /api/v1/voice", "PUT /api/v1/rules/roles",
		"POST /api/v1/teams", "DELETE /api/v1/teams/a", "POST /api/v1/teams/a/messages", "GET /api/v1/teams/a/canon", "GET /api-v08/v1/vault", "GET /", "GET /app/",
		"GET /api/v1/kanban?repo=https://git.example.org/ada/app", "GET /api/v1/kanban/ticket?repo=https://git.example.org/ada/app&number=1", "POST /api/v1/kanban/move", "POST /api/v1/kanban/size", "POST /api/v1/kanban/epic", "POST /api/v1/kanban/epics", "POST /api/v1/kanban/tickets", "POST /api/v1/teams/shop/flow", "POST /api/v1/teams/shop/pause",
		"POST /api/v1/teams/a/tickets/1", "PUT /api/v1/teams/a/tickets/1", "DELETE /api/v1/teams/a/tickets/1", "POST /api/v1/teams/a/tickets/1/pictures/x",
		"GET /api/v1/history/a/raw", "GET /api/v1/steps/stream", "GET /api/v1/records", "GET /api/v1/mine/along", "DELETE /api/v1/mine", "DELETE /api/v1/mine?sure=all",
		"POST /api/v1/teams/a/memory/lesson", "PUT /api/v1/sources/registration", "POST /api/v1/sources/sign-in", "POST /api/v1/sources/code", "GET /api/v1/sources/a/folders", "POST /api/v1/sources/a/places", "POST /api/v1/sources/a/read", "DELETE /api/v1/sources/a",
	} {
		method, path, _ := strings.Cut(one, " ")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader("{}")))
		if w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: a phone gets %d %s", one, w.Code, w.Body)
		}
	}
	// One thing of the person's own is read, noted, changed and forgotten there. This server has none, and says so itself.
	for _, one := range []string{
		"GET /api/v1/mine", "GET /api/v1/mine/search?q=a", "GET /api/v1/mine/open?id=a", "POST /api/v1/mine", "PATCH /api/v1/mine/a", "DELETE /api/v1/mine/a", "PUT /api/v1/mine/off-the-record",
	} {
		method, path, _ := strings.Cut(one, " ")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader("{}")))
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: a phone gets %d %s", one, w.Code, w.Body)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/teams/..%2Fa/raci", nil))
	if w.Code == http.StatusOK {
		t.Error("a phone gets out of the folder of a team")
	}
}

func TestThePageAsksForACode(t *testing.T) {
	ask := func(s *Server, method, path string) (int, map[string]any) {
		mux := http.NewServeMux()
		s.phoneRoutes(mux)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader("{}")))
		var said map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &said); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
		}
		return w.Code, said
	}
	if code, said := ask(&Server{}, "GET", "/api/v1/phones"); code != http.StatusServiceUnavailable || said["error"] == "" {
		t.Error("phones are off", code, said)
	}
	none := &Server{Phones: phonesOf(t, "")}
	if code, said := ask(none, "GET", "/api/v1/phones"); code != http.StatusOK || said["hub"] != "" || len(said["phones"].([]any)) != 0 {
		t.Error("the list", code, said)
	}
	if code, said := ask(none, "POST", "/api/v1/phones"); code != http.StatusConflict || !strings.Contains(said["error"].(string), "--hub-url") {
		t.Error("without a hub", code, said)
	}
	if code, _ := ask(none, "DELETE", "/api/v1/phones/a"); code != http.StatusNotFound {
		t.Error("a phone that is not there", code)
	}
	away := httptest.NewServer(http.NotFoundHandler()) // it has no rooms
	defer away.Close()
	if code, said := ask(&Server{Phones: phonesOf(t, away.URL)}, "POST", "/api/v1/phones"); code != http.StatusBadGateway || !strings.HasPrefix(said["error"].(string), "There is no code now") {
		t.Error("the hub cannot do it", code, said)
	}
}

// What the app does not have opens as the page, in the browser of the phone. So it hears where that is, but never an address that is the
// phone itself there, and never one that whoever asks has written into the request.
func TestAPhoneHearsWhereThePageIs(t *testing.T) {
	for at, said := range map[string]any{
		"https://agenity.example": "https://agenity.example", "http://192.168.1.20:8080": "http://192.168.1.20:8080",
		"": nil, "http://localhost:8080": nil, "http://127.0.0.1:8080": nil, "http://[::1]:8080": nil, "http://0.0.0.0:8080": nil,
	} {
		s := &Server{Phones: phonesOf(t, ""), PublicURL: at}
		w, r := httptest.NewRecorder(), httptest.NewRequest("GET", "/api/v1/phone", nil)
		r.Host = "elsewhere.example"
		r.Header.Set("X-Forwarded-Host", "elsewhere.example")
		s.whatAPhoneAsks().ServeHTTP(w, r)
		var is map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &is); err != nil || w.Code != http.StatusOK || is["address"] != said || is["version"] != Version {
			t.Errorf("%q: %d %s %v, and not %v", at, w.Code, w.Body, err, said)
		}
	}
}
