package connectors

import (
	"cmp"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/stores"
)

// nothingGiven is an installation that says for no connector where it is.
func nothingGiven(t *testing.T) {
	t.Helper()
	for _, it := range (&Shelf{}).All() {
		for _, a := range it.Asks {
			for _, f := range a.Fields {
				if f.Setting != "" {
					t.Setenv("CHEPHERD_"+strings.TrimPrefix(f.Setting, "AGENITY_"), "")
				}
			}
		}
	}
}

// gives sets what an installation says for a connector, and skips the test when this Agenity has no such one.
func gives(t *testing.T, connector string, values map[string]string) {
	t.Helper()
	it, is := (&Shelf{}).Get(connector)
	if !is {
		t.Skipf("this Agenity has no %s", connector)
	}
	for _, a := range it.Asks {
		for _, f := range a.Fields {
			if v, is := values[f.ID]; is {
				t.Setenv("CHEPHERD_"+strings.TrimPrefix(f.Setting, "AGENITY_"), v)
			}
		}
	}
}

// What an installation has set before these tools were connectors goes on: the same settings give the same stores and the same model, and
// nobody has to choose one.
func TestTheSettingsOfAnInstallationGoOn(t *testing.T) {
	alone(t)
	nothingGiven(t)
	secret := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(secret, []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := func() stores.Now { return (&Shelf{}).Stores("", "", "") }
	if is := now(); is.Meaning.By != "" || is.Relations.By != "" {
		t.Errorf("nobody has named one: %q, %q", is.Meaning.By, is.Relations.By)
	}

	gives(t, "pgvector", map[string]string{"address": "postgres://agenity@db.example.com/agenity?sslmode=verify-full", "password": secret})
	gives(t, "neo4j", map[string]string{"address": "bolt://graph.example.com:7687", "password": secret})
	is := now()
	if is.Meaning.By != "pgvector" || is.Relations.By != "neo4j" {
		t.Fatalf("both are named: %q, %q", is.Meaning.By, is.Relations.By)
	}
	if home, err := is.Meaning.Open(); err != nil || home.Made() != "1" { // or what it has is made once more
		t.Errorf("%v", err)
	}
	if home, err := is.Relations.Open(); err != nil || home.Made() != "1" {
		t.Errorf("%v", err)
	}

	// A model that somebody else runs goes before one of Agenity's own.
	own := is.Model.By
	gives(t, "any-embeddings", map[string]string{"address": "http://models.example.com/v1", "model": "embed-default", "key": secret})
	if is = now(); is.Model.By == own || is.Model.By != "any-embeddings" {
		t.Errorf("the model behind an address: %q", is.Model.By)
	}
	if _, err := is.Model.Open(); err != nil {
		t.Error(err)
	}
	gives(t, "any-embeddings", map[string]string{"model": ""})
	if _, err := now().Model.Open(); err == nil || !strings.Contains(err.Error(), "has no name") {
		t.Errorf("a model without a name: %v", err)
	}

	// A wrong address is said, and the password in it is nowhere.
	gives(t, "pgvector", map[string]string{"address": "postgres://agenity:hidden@db.example.com/agenity"})
	gives(t, "neo4j", map[string]string{"address": "bolt://neo4j:hidden@graph.example.com:7687"})
	is = now()
	_, one := is.Meaning.Open()
	_, two := is.Relations.Open()
	for _, err := range []error{one, two} {
		if err == nil || !strings.Contains(err.Error(), "has a password in it") || strings.Contains(err.Error(), "hidden") {
			t.Errorf("a wrong address: %v", err)
		}
	}
}

// The installation has the last word about a connector that it has set up: nobody types another address, and its secret goes nowhere else.
func TestWhatTheInstallationSaysHolds(t *testing.T) {
	alone(t)
	nothingGiven(t)
	secret := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(secret, []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gives(t, "pgvector", map[string]string{"address": "postgres://agenity@db.example.com/agenity", "password": secret})
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	s.Accounts(func(string, To) string { return "typed by somebody" })
	it, _ := s.Get("pgvector")
	if !it.Given || !it.Ready || it.Values["address"] != "postgres://agenity@db.example.com/agenity" {
		t.Errorf("given %v, ready %v, %v", it.Given, it.Ready, it.Values)
	}
	if err := s.Fill("pgvector", map[string]string{"address": "postgres://agenity@other.example.com/agenity"}); err == nil || !strings.Contains(err.Error(), "the installation says where") {
		t.Errorf("another address: %v", err)
	}
	for _, to := range []To{{}, At("https://db.example.com"), {all: []string{toolAt("postgres://agenity@other.example.com/agenity")}, several: true}} {
		if is, err := s.secretOf(it, it.Gives[0], to)(); err != nil || is != "" || s.accountFor(it, it.Gives[0], to) != "" {
			t.Errorf("its secret goes to %v", to.origins())
		}
	}
	key := s.secretOf(it, it.Gives[0], To{all: []string{toolAt(it.Values["address"])}, several: true})
	for _, want := range []string{"first", "second"} {
		if err := os.WriteFile(secret, []byte(want+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if is, err := key(); err != nil || is != want {
			t.Errorf("%q %v, want %q", is, err, want)
		}
	}
	if err := os.Remove(secret); err != nil {
		t.Fatal(err)
	}
	if is, err := key(); err == nil || is != "" {
		t.Errorf("without the file: %q %v", is, err)
	}
}

// Nowhere else gets the secret of an installation: no address that only looks like the one that was set, nobody who names no address,
// and no other connector.
func TestTheSecretOfAnInstallationGoesNowhereElse(t *testing.T) {
	alone(t)
	nothingGiven(t)
	secret := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(secret, []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tool := func(address string) To { return To{all: []string{toolAt(address)}, several: true} }
	for connector, one := range map[string]struct {
		is    string
		right To
		wrong map[string]To
	}{
		"pgvector": {"postgres://agenity@db.example.com:5432/agenity?sslmode=verify-full", tool("postgres://agenity@db.example.com:5432/agenity?sslmode=verify-full"), map[string]To{
			"another port":               tool("postgres://agenity@db.example.com:5433/agenity?sslmode=verify-full"),
			"nothing encrypts it":        tool("postgres://agenity@db.example.com:5432/agenity?sslmode=disable"),
			"another host in the query":  tool("postgres://agenity@db.example.com:5432/agenity?sslmode=verify-full&host=other.example.com"),
			"a host that begins so":      tool("postgres://agenity@db.example.com.other.example.com:5432/agenity?sslmode=verify-full"),
			"the right one and another":  {all: []string{toolAt("postgres://db.example.com:5432/?sslmode=verify-full"), "https://other.example.com"}, several: true},
			"the program of an adapter":  {all: []string{ProgramMark + "pgvector"}, several: true},
			"several, and none is named": {several: true},
		}},
		"any-embeddings": {"https://models.example.com/v1", At("https://models.example.com/v1/embeddings"), map[string]To{
			"nothing encrypts it":      At("http://models.example.com/v1"),
			"another port":             At("https://models.example.com:8443/v1"),
			"the host is only a user":  At("https://models.example.com@other.example.com/v1"),
			"the host is only a path":  At("https://other.example.com/models.example.com"),
			"a host that is above it":  At("https://example.com/v1"),
			"the store of another one": tool("postgres://agenity@db.example.com:5432/agenity?sslmode=verify-full"),
		}},
	} {
		t.Run(connector, func(t *testing.T) {
			gives(t, connector, map[string]string{"address": one.is, "model": "embed-default", "password": secret, "key": secret})
			s := &Shelf{}
			it, _ := s.Get(connector)
			g := it.Gives[0]
			if is, err := s.secretOf(it, g, one.right)(); err != nil || is != "first" {
				t.Fatalf("at its own address: %q %v", is, err)
			}
			for what, to := range one.wrong {
				if is, err := s.secretOf(it, g, to)(); is != "" || err != nil || s.accountFor(it, g, to) != "" {
					t.Errorf("%s: it goes to %q", what, to.origins())
				}
			}
		})
	}
}

// showsSecret is a tool of the image that says which secret it got.
type showsSecret struct{}

func (showsSecret) Of(string) (stores.Opens[string], bool) {
	return func(with stores.With) (string, error) { return with.Secret() }, true
}

// Each address that an installation can set gets its secret, also one that only the driver of a database can read.
func TestTheSecretOfAnInstallationGoesToItsOwnAddress(t *testing.T) {
	alone(t)
	nothingGiven(t)
	secret := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(secret, []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, one := range []struct{ connector, address string }{
		{"pgvector", "postgres://agenity@DB.example.com/agenity?sslmode=verify-full"},
		{"pgvector", "postgres://agenity@one.example.com:5432,two.example.com:5432/agenity"},
		{"pgvector", "postgres://agenity@/agenity?host=/run/postgresql"},
		{"neo4j", "neo4j+s://graph.example.com:7687"},
		{"any-embeddings", "http://models.example.com:8080/v1"},
	} {
		t.Run(one.connector+" "+one.address, func(t *testing.T) {
			gives(t, one.connector, map[string]string{"address": one.address, "model": "embed-default", "password": secret, "key": secret})
			s := &Shelf{}
			it, _ := s.Get(one.connector)
			got, err := "", error(nil)
			if g := it.Gives[0]; g.Form == FormImage {
				got, err = opens(s, it, g, showsSecret{})
			} else {
				at, wrong := s.called(it, g)
				if wrong != nil {
					t.Fatal(wrong)
				}
				got, err = s.secretOf(it, g, At(at.address))()
			}
			if !it.Given || got != "first" || err != nil {
				t.Errorf("given %v, got %q, %v", it.Given, got, err)
			}
		})
	}
}

// heap is a made-up store: it has what it was given, and compares all of it.
type heap struct {
	t    *testing.T
	key  string
	held map[string]map[string]storeSource
	upTo map[string]int64
	says string // what it answers to /near instead
}

func (h *heap) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Index   string
		UpTo    int64 `json:"up_to"`
		Put     []storeSource
		Gone    []storeSource
		Project string
		Numbers []float32
		Readers struct{ Sets, Sources, Without []int64 }
	}
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil || r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer "+h.key || q.Index == "" {
		h.t.Errorf("%s %s: %v", r.Method, r.URL.Path, err)
	}
	var answer any = map[string]any{}
	switch r.URL.Path {
	case "/store/begin":
		if h.held[q.Index] == nil {
			h.held[q.Index] = map[string]storeSource{}
		}
		answer = map[string]any{"up_to": h.upTo[q.Index]}
	case "/store/take":
		for _, one := range q.Put {
			h.held[q.Index][one.Project+" "+one.Address] = one
		}
		for _, one := range q.Gone {
			delete(h.held[q.Index], one.Project+" "+one.Address)
		}
		h.upTo[q.Index] = q.UpTo
	case "/store/near":
		if h.says != "" {
			_, _ = w.Write([]byte(h.says))
			return
		}
		all := []map[string]any{}
		for _, one := range h.held[q.Index] {
			if one.Project != q.Project || !slices.Contains(q.Readers.Sets, one.Set) && !slices.Contains(q.Readers.Sources, one.Source) || slices.Contains(q.Readers.Without, one.Source) {
				continue
			}
			for _, p := range one.Passages {
				var near float32
				for i := range p.Numbers {
					near += p.Numbers[i] * q.Numbers[i]
				}
				all = append(all, map[string]any{"source": one.Source, "id": p.ID, "near": near})
			}
		}
		slices.SortFunc(all, func(a, b map[string]any) int { return cmp.Compare(b["near"].(float32), a["near"].(float32)) })
		answer = map[string]any{"passages": all}
	case "/store/drop":
		delete(h.held, q.Index)
		delete(h.upTo, q.Index)
	default:
		h.t.Errorf("nobody has said that it is asked %s", r.URL.Path)
	}
	_ = json.NewEncoder(w).Encode(answer)
}

// A store of somebody else needs its file and no line in the program.
func TestAStoreOfSomebodyElse(t *testing.T) {
	alone(t)
	nothingGiven(t)
	its := &heap{t: t, key: "s3cret", held: map[string]map[string]storeSource{}, upTo: map[string]int64{}}
	srv := httptest.NewServer(its)
	defer srv.Close()
	s, _ := added(t, hills(`{kind: meaning, form: json, address: "`+srv.URL+`/store", account: account}`, hillsKey), map[string]string{"hills.account": "s3cret"})
	if is := s.Stores("", "", ""); is.Meaning.By == "hills" {
		t.Error("nobody has chosen it")
	}
	now := s.Stores("hills", "", "").Meaning
	if now.By != "hills" || now.Name != "Hills" {
		t.Fatalf("%+v", now)
	}
	home, err := now.Open()
	if err != nil {
		t.Fatal(err)
	}
	if home.Made() == "1" {
		t.Error("what another store has under this name counts as its own")
	}
	ctx := t.Context()
	if upTo, err := home.Begin(ctx, "a"); err != nil || upTo != 0 {
		t.Fatal(upTo, err)
	}
	one := func(source, set int64, like ...float32) stores.Held {
		return stores.Held{Project: "shop", Address: "file:" + string(rune('a'+source)), Source: source, Set: set, Kind: "text", Means: []stores.Means{{Passage: 10 * source, Like: like}}}
	}
	if err := home.Take(ctx, "a", 7, []stores.Held{one(1, 1, 1, 0), one(2, 1, 0, 1), one(3, 2, 1, 0), one(4, 1, 1, 0)}, []stores.Held{{Project: "shop", Address: "file:x"}}); err != nil {
		t.Fatal(err)
	}
	if upTo, err := home.Begin(ctx, "a"); err != nil || upTo != 7 {
		t.Error(upTo, err)
	}
	q := stores.Near{Index: "a", Project: "shop", Like: []float32{1, 0}, Kinds: []string{"text"}, Seen: stores.Seen{Sets: []int64{1}, Not: []int64{4}}, Limit: 1}
	if all, err := home.Near(ctx, q); err != nil || len(all) != 1 || all[0] != (stores.Nearest{Source: 1, Passage: 10, How: 1}) {
		t.Errorf("%+v %v", all, err)
	}
	for _, wrong := range []string{`{"passages":[{"source":1,"id":10,"near":7}]}`, `["no"]`} { // it would lift one text above all others
		its.says = wrong
		if all, err := home.Near(ctx, q); err == nil || !strings.Contains(err.Error(), "does not understand") {
			t.Errorf("%s: %+v %v", wrong, all, err)
		}
	}
	its.says = ""
	if err := home.Drop(ctx, "a"); err != nil || len(its.held) != 0 {
		t.Error(err)
	}

	it, _ := s.Get("hills")
	tried := s.Try(ctx, it, func(string, To) string { return "s3cret" })
	if len(tried) != 1 || tried[0].Came != Works || !strings.Contains(tried[0].Says, "found it again") || len(its.held) != 0 {
		t.Errorf("%+v, %d indexes are left", tried, len(its.held))
	}
	if is := s.Stores(builtin.Nobody, "", ""); is.Meaning.By != "" {
		t.Error("it is switched off")
	}
}
