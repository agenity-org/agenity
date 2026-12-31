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
	"net/url"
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
	s.Clusters.ChartName, s.Clusters.NoChart = "agenity-1.2.3.tgz", "This Agenity is not a release."
	if code, text := ask("POST", "/api/v1/clusters", `{"name":"cellar"}`, nil); code != 409 || !strings.Contains(text, "not a release") || len(all.List()) != 0 {
		t.Errorf("without a chart: %d %s", code, text)
	}
	if _, text := ask("GET", "/api/v1/clusters", "", nil); !strings.Contains(text, "not a release") || strings.Contains(text, `"to"`) {
		t.Errorf("without a chart the page reads: %s", text)
	}
	s.Clusters.Chart, s.Clusters.NoChart, s.Clusters.From = []byte("a chart"), "", []string{"registry.example.org"}
	s.Clusters.Images, s.Clusters.Version = []string{"registry.example.org/a:1", "registry.example.org/b:1"}, "1.2.3"
	if code, text := ask("POST", "/api/v1/clusters", `{"name":"$(id)"}`, nil); code != 400 || !strings.Contains(text, "A name has up to 40") {
		t.Errorf("a name that is none: %d %s", code, text)
	}
	var one expected
	if code, text := ask("POST", "/api/v1/clusters", `{"name":"Cellar"}`, &one); code != 200 {
		t.Fatalf("%d %s", code, text)
	}
	// The command is one line of plain signs, so it is the same in every shell.
	form := regexp.MustCompile(`^helm upgrade --install agenity-(b[a-z0-9]{12}) http://127\.0\.0\.1:\d+/building/agenity-1\.2\.3\.tgz --namespace agenity --create-namespace --reset-then-reuse-values --set-string home\.line=([A-Za-z0-9_-]+)$`)
	is := form.FindStringSubmatch(one.Command)
	if is == nil || is[1] != one.ID || one.File != "" || one.Unseen != "" || one.Look != "kubectl --namespace agenity logs deployment/agenity-"+one.ID+"-pods" {
		t.Fatalf("the command is %q: %+v", one.Command, one)
	}
	if left := time.Until(one.Until); left > buildings.Lasts || left < buildings.Lasts-time.Minute {
		t.Errorf("it counts for %v", left)
	}
	text, _ := base64.RawURLEncoding.DecodeString(is[2])
	var door line.Door
	if err := json.Unmarshal(text, &door); err != nil || door.As != one.ID || door.Token == "" {
		t.Fatalf("its door: %+v, %v", door, err)
	}
	if _, text := ask("GET", "/api/v1/clusters", "", nil); strings.Contains(text, door.Token) || !strings.Contains(text, `"state":"expected"`) || !strings.Contains(text, `"to":"127.0.0.1:`) ||
		!strings.Contains(text, `"from":["registry.example.org"],"images":["registry.example.org/a:1","registry.example.org/b:1"]`) || !strings.Contains(text, `"remove":"helm uninstall agenity-`+one.ID+` --namespace agenity"`) {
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

// Helm has no sign-in, so it gets the chart without one, at the address that the cluster calls. Where something in
// front of Agenity asks for one, the person hears that before they type a command that cannot work.
func TestAClusterGetsTheChart(t *testing.T) {
	h := theTwo(t, "link")
	all, err := buildings.Open(t.TempDir(), ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)), func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(all.Host().Close)
	c := &Clusters{Buildings: all, Chart: []byte("a chart"), ChartName: "agenity-1.2.3.tgz"}
	h.person.Clusters = c
	itself := httptest.NewServer(h.person.Handler())
	defer itself.Close()
	direct := http.NewServeMux()
	h.person.ForClusters(direct)
	door := httptest.NewServer(direct)
	defer door.Close()
	gets := func(at string) (int, string) {
		t.Helper()
		resp, err := http.Get(at)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		text, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(text)
	}
	for _, at := range []string{itself.URL, door.URL} {
		for file, want := range map[string]int{"agenity-1.2.3.tgz": 200, "agenity-1.2.2.tgz": 200, "values.yaml": 404, "agenity-1.2.3": 404} {
			if code, text := gets(at + BuildingPath + "/" + file); code != want || (text == "a chart") != (want == 200) {
				t.Errorf("%s: %d %s", file, code, text)
			}
		}
	}
	if code, _ := gets(door.URL + "/api/v1/clusters"); code != 404 {
		t.Errorf("the address without a sign-in has the interface too: %d", code)
	}

	signIn := httptest.NewServer(http.RedirectHandler("https://sign-in.example.org/realms/people?state=1", http.StatusFound))
	defer signIn.Close()
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<title>Sign in</title>") }))
	defer page.Close()
	nobody := httptest.NewServer(http.NotFoundHandler())
	nobody.Close()
	for _, one := range []struct {
		name, at     string
		code         int
		says, unseen string
	}{
		{"itself", itself.URL, 200, "", ""},
		{"its door", door.URL + "/", 200, "", ""},
		{"behind a sign-in", signIn.URL, 409, "sends everybody on to sign-in.example.org before anybody reaches it", ""},
		{"behind a page to sign in", page.URL + "/agenity", 409, "Whoever runs this Agenity lets everything under /agenity/building through", ""},
		{"not from here", nobody.URL, 200, "", "Agenity itself does not reach its address 127.0.0.1:"},
	} {
		was := len(all.List())
		at, _ := url.Parse(one.at)
		c.To = "ws://" + at.Host + strings.TrimRight(at.Path, "/") + BuildingPath
		var says struct {
			expected
			Error string
		}
		answer(t, h.person, h.ada(), "POST", "/api/v1/clusters", `{"name":"`+one.name+`"}`, one.code, &says)
		if !strings.Contains(says.Error, one.says) || !strings.HasPrefix(says.Unseen, one.unseen) || (says.Unseen == "") != (one.unseen == "") {
			t.Errorf("%s: %+v", one.name, says)
		}
		if made := len(all.List()) - was; (made == 1) != (one.code == 200) {
			t.Errorf("%s: %d clusters are expected", one.name, made)
		}
	}

	// A hub passes lines on and has no files, so the person takes the chart from the page.
	c.To = "hub+https://hub.example.org"
	var one expected
	answer(t, h.person, h.ada(), "POST", "/api/v1/clusters", `{"name":"over the hub"}`, 200, &one)
	if one.File != "/building/agenity-1.2.3.tgz" || !strings.HasPrefix(one.Command, "helm upgrade --install agenity-"+one.ID+" ./agenity-1.2.3.tgz --namespace agenity ") {
		t.Errorf("over the hub: %+v", one)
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
	h.person.Clusters = &Clusters{Buildings: all, To: "hub+https://hub.example.org"}
	answer(t, h.person, h.grace(), "POST", "/api/v1/clusters", `{"name":"cellar"}`, 403, nil)
	answer(t, h.person, "", "POST", "/api/v1/clusters", `{"name":"cellar"}`, 401, nil)
	var one expected
	answer(t, h.person, h.ada(), "POST", "/api/v1/clusters", `{"name":"cellar"}`, 200, &one)
	answer(t, h.person, h.grace(), "GET", "/api/v1/clusters", "", 200, nil)
	answer(t, h.person, h.grace(), "DELETE", "/api/v1/clusters/"+one.ID, "", 403, nil)
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/clusters/"+one.ID, "", 200, nil)
}
