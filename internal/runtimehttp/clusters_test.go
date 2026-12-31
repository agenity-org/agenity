package runtimehttp

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/buildings"
	"github.com/agenity-org/agenity/internal/line"
)

func TestAPersonConnectsACluster(t *testing.T) {
	s, _, _ := bareServer(t)
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	ask := func(method, path, body string, into any) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		text, _ := io.ReadAll(res.Body)
		if into != nil {
			if err := json.Unmarshal(text, into); err != nil {
				t.Fatalf("%s %s: %v: %s", method, path, err, text)
			}
		}
		return res.StatusCode, string(text)
	}
	if code, text := ask("GET", "/api/v1/clusters", "", nil); code != 200 || !strings.Contains(text, `"clusters":[]`) || !strings.Contains(text, noClusters) {
		t.Errorf("an Agenity that takes none: %d %s", code, text)
	}
	if code, _ := ask("POST", "/api/v1/clusters", `{"name":"cellar"}`, nil); code != 409 {
		t.Errorf("one that takes none expects one: %d", code)
	}

	key := func(n byte) ed25519.PrivateKey { return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{n}, 32)) }
	all, err := buildings.Open(t.TempDir(), key(1), func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(all.Host().Close)
	s.Clusters = &Clusters{Buildings: all, Why: "This Agenity has no address."}
	if code, text := ask("POST", "/api/v1/clusters", `{"name":"cellar"}`, nil); code != 409 || !strings.Contains(text, "no address") || len(all.List()) != 0 {
		t.Errorf("without an address: %d %s", code, text)
	}
	s.Clusters.To, s.Clusters.Why = "ws"+strings.TrimPrefix(srv.URL, "http")+BuildingPath, ""
	s.Clusters.Chart, s.Clusters.Version = "oci://registry.example.org/charts/agenity", "1.2.3"
	if code, text := ask("POST", "/api/v1/clusters", `{"name":"$(id)"}`, nil); code != 400 || !strings.Contains(text, "A name has up to 40") {
		t.Errorf("a name that is none: %d %s", code, text)
	}
	var one expected
	if code, text := ask("POST", "/api/v1/clusters", `{"name":"Cellar"}`, &one); code != 200 {
		t.Fatalf("%d %s", code, text)
	}
	// The command is one line of plain signs, so it is the same in every shell.
	form := regexp.MustCompile(`^helm upgrade --install agenity-here oci://registry\.example\.org/charts/agenity --version 1\.2\.3 --namespace agenity --create-namespace --set-string home\.line=([A-Za-z0-9_-]+)$`)
	is := form.FindStringSubmatch(one.Command)
	if is == nil {
		t.Fatalf("the command is %q", one.Command)
	}
	if left := time.Until(one.Until); left > buildings.Lasts || left < buildings.Lasts-time.Minute {
		t.Errorf("it counts for %v", left)
	}
	text, _ := base64.RawURLEncoding.DecodeString(is[1])
	var door line.Door
	if err := json.Unmarshal(text, &door); err != nil || door.As != one.ID || door.Token == "" {
		t.Fatalf("its door: %+v, %v", door, err)
	}
	if _, text := ask("GET", "/api/v1/clusters", "", nil); strings.Contains(text, door.Token) || !strings.Contains(text, `"state":"expected"`) || !strings.Contains(text, `"to":"127.0.0.1:`) {
		t.Errorf("the page reads: %s", text)
	}

	ctx, cancel := context.WithCancel(context.Background())
	over := make(chan struct{})
	post := &line.Post{Door: door, Key: key(7), Say: t.Logf, Orders: http.NotFoundHandler()}
	go func() { defer close(over); _ = post.Run(ctx) }()
	defer func() { cancel(); <-over }()
	var now struct{ Clusters []buildings.Shown }
	for end := time.Now().Add(20 * time.Second); len(now.Clusters) == 0 || now.Clusters[0].State != buildings.Here; time.Sleep(10 * time.Millisecond) {
		ask("GET", "/api/v1/clusters", "", &now)
		if time.Now().After(end) {
			t.Fatalf("it calls, and the page does not say so: %+v", now)
		}
	}
	if code, _ := ask("DELETE", "/api/v1/clusters/"+one.ID, "", nil); code != 200 || len(all.List()) != 0 {
		t.Errorf("it cannot be taken out: %d", code)
	}
	for _, gone := range []string{"DELETE /api/v1/clusters/" + one.ID, "POST /api/v1/clusters/" + one.ID + "/again"} {
		method, path, _ := strings.Cut(gone, " ")
		if code, _ := ask(method, path, "", nil); code != 404 {
			t.Errorf("%s: %d", gone, code)
		}
	}
}

// Where others are let in too, only the first person connects a cluster: the code of all goes there.
func TestWhoConnectsACluster(t *testing.T) {
	h := theTwo(t, "link")
	all, err := buildings.Open(t.TempDir(), ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)), func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(all.Host().Close)
	h.person.Clusters = &Clusters{Buildings: all, To: "wss://agenity.example.org" + BuildingPath}
	answer(t, h.person, h.grace(), "POST", "/api/v1/clusters", `{"name":"cellar"}`, 403, nil)
	answer(t, h.person, "", "POST", "/api/v1/clusters", `{"name":"cellar"}`, 401, nil)
	var one expected
	answer(t, h.person, h.ada(), "POST", "/api/v1/clusters", `{"name":"cellar"}`, 200, &one)
	answer(t, h.person, h.grace(), "GET", "/api/v1/clusters", "", 200, nil)
	answer(t, h.person, h.grace(), "DELETE", "/api/v1/clusters/"+one.ID, "", 403, nil)
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/clusters/"+one.ID, "", 200, nil)
}
