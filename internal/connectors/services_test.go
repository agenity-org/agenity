package connectors

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/forge/forgetest"
)

// valley is a made-up provider that speaks the open form of each kind, with one account.
func valley(t *testing.T) *httptest.Server {
	forgetest.Needs(t, "gitlab") // the made-up server speaks as one
	t.Helper()
	mux := http.NewServeMux()
	says := func(way, answer string) {
		mux.HandleFunc(way, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer s3cret-of-the-valley" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, answer)
		})
	}
	says("POST /v1/chat/completions", `{"choices":[{"message":{"content":"yes"}}]}`)
	says("POST /v1/audio/speech", "RIFF-a-word")
	says("POST /v1/audio/transcriptions", `{"text":"yes"}`)
	says("GET /programs", `{"programs":[{"id":"p1","phase":"running"}]}`)
	says("POST /map/draw", `{"nodes":["one"]}`)
	says("POST /pdf/read", `{"pages":[{"width":300,"height":200,"words":[{"text":"Agenity","left":40,"right":120,"base":100,"size":24}]}]}`)
	says("POST /scans/read", `{"words":[{"text":"L","left":100,"right":136,"base":160,"size":60}]}`)
	says("POST /safe/look", `{"found":[]}`)
	says("GET /api/v4/user", `{"username":"anna"}`)
	says("GET /Users", `{"totalResults":2,"Resources":[{"id":"1","userName":"anna","emails":[{"value":"anna@example.com"}],"groups":[{"display":"makers"}]},{"id":"2","userName":"gone","active":false}]}`)
	mux.HandleFunc("PROPFIND /files/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>/files/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response><d:response><d:href>/files/plan.md</d:href></d:response></d:multistatus>`)
	})
	mux.HandleFunc("POST /mcp", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID     int
			Method string
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		switch {
		case q.Method == "initialize":
			w.Header().Set("Mcp-Session-Id", "one")
			_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{}}`, q.ID)
		case r.Header.Get("Mcp-Session-Id") != "one":
			w.WriteHeader(http.StatusBadRequest)
		case q.Method == "tools/list":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":{\"tools\":[{\"name\":\"search\"},{\"name\":\"draw\"}]}}\n\n", q.ID)
		default:
			w.WriteHeader(http.StatusAccepted)
		}
	})
	var s *httptest.Server
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"issuer":%q,"authorization_endpoint":"%[1]s/in","token_endpoint":"%[1]s/token","jwks_uri":"%[1]s/keys"}`, s.URL)
	})
	mux.HandleFunc("POST /events", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h := hmac.New(sha256.New, []byte("s3cret-of-the-valley"))
		h.Write(b)
		if r.Header.Get("X-Hub-Signature-256") != "sha256="+hex.EncodeToString(h.Sum(nil)) || r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusForbidden)
		}
	})
	s = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func valleyFile(at string) Files {
	return Files{FileName: []byte(strings.ReplaceAll(strings.ReplaceAll(`version: agenity.org/v1
kind: connector
id: valley
name: Valley
about: A made-up provider of everything.
gives:
  - {kind: models, form: openai-chat, address: AT/v1, models: [{id: small, name: Small}]}
  - {kind: voice, address: AT/v1, listens: {model: ear}, speaks: {model: mouth, voices: [anna]}}
  - {kind: place, form: places, address: AT}
  - {kind: code, server: gitlab, address: AT}
  - {kind: documents, address: AT/files/}
  - {kind: tools, address: AT/mcp}
  - {kind: sign-in, address: AT, people: {form: scim, address: AT}}
  - {kind: events, address: AT/events}
  - {kind: map, address: AT/map}
  - {kind: pdf, address: AT/pdf}
  - {kind: scans, address: AT/scans, letters: [Latin]}
  - {kind: safety, looks_for: secret, address: AT/safe}
  - {kind: release, program: {name: lift, version: 1.0.0, from: "https://get.example.com/", files: {linux/amd64: {name: lift, sha256: SUM}}}}
asks: [{id: account, name: Valley account}]
faults:
  - {status: 401, says: Valley does not know this key., link: "https://valley.example.com/keys"}
`, "AT", at), "SUM", aSum))}
}

// A provider that speaks the open forms needs a file and nothing else. Each kind is called once and says what came.
func TestATryOfEachKind(t *testing.T) {
	alone(t)
	at := valley(t)
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	it, err := s.Read(valleyFile(at.URL), nil, map[string]string{"account": "s3cret-of-the-valley"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		Models:    "small answers.",
		Voice:     "It says a word and writes it down.",
		Place:     "It takes orders. 1 program runs there now.",
		Code:      "It knows you as anna.",
		Documents: "It has 1 file or folder there.",
		Tools:     "It has 2 tools: search, draw.",
		SignIn:    "People can sign in there. It knows 1 person.",
		Events:    "It took a call that was signed.",
		Map:       "It draws a map.",
		PDF:       "It reads a PDF file.",
		Scans:     "It reads the picture of a page.",
		Safety:    "It looks for secrets.",
	}
	quiet := func(f Found) bool { // a program for a step is not called
		if f.Kind == Release && (f.Came == Works || f.Came == Fails) {
			t.Errorf("%+v", f)
		}
		return f.Kind == Release
	}
	for _, f := range s.Try(t.Context(), it, nil) {
		if quiet(f) {
			continue
		}
		if f.Came != Works || !strings.HasPrefix(f.Says, want[f.Kind]) {
			t.Errorf("%s: %s: %s", f.Kind, f.Came, f.Says)
		}
	}

	if it, err = s.Read(valleyFile(at.URL), nil, map[string]string{"account": "the-one-of-another-valley"}); err != nil {
		t.Fatal(err)
	}
	for _, f := range s.Try(t.Context(), it, nil) {
		if slices.Contains([]string{Models, Voice, Place, Code, Map, PDF, Scans, Safety}, f.Kind) && (f.Came != Fails || f.Says != "Valley does not know this key." || f.Link != "https://valley.example.com/keys") {
			t.Errorf("%s with a wrong key, in the words of the provider: %+v", f.Kind, f)
		}
	}
	at.Close()
	(&http.Client{Transport: s.For(it.ID)}).CloseIdleConnections() // or a call may still find one that has just ended
	for _, f := range s.Try(t.Context(), it, nil) {
		if !quiet(f) && (f.Came != Fails || f.Says != strings.TrimPrefix(at.URL, "http://")+" does not answer.") {
			t.Errorf("%s while nobody answers: %+v", f.Kind, f)
		}
	}
}

// A model of one's own is loaded with the first question, and that takes a while. A try waits as long as the call that it makes.
func TestATryWaitsForAServiceThatIsSlowAtFirst(t *testing.T) {
	if one := calls(nil).Timeout; tryTime < one {
		t.Errorf("a call may take %s, and a try of it gives up after %s", one, tryTime)
	}
}

// The groups of a person come along, and who cannot sign in any more is not among the people.
func TestThePeopleOfASignIn(t *testing.T) {
	alone(t)
	at := valley(t)
	s, _ := added(t, valleyFile(at.URL), map[string]string{"valley.account": "s3cret-of-the-valley"})
	it, _ := s.Get("valley")
	g, _ := it.gift(SignIn, "")
	is, err := s.signInOf(it, g)
	if err != nil {
		t.Fatal(err)
	}
	all, err := is.People(t.Context())
	if err != nil || len(all) != 1 || all[0].Email != "anna@example.com" || !slices.Equal(all[0].Groups, []string{"makers"}) {
		t.Errorf("%+v %v", all, err)
	}
}
