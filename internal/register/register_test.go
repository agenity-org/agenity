package register

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// again lets the next look at the folder happen now.
func again() *Set {
	mu.Lock()
	looked = time.Time{}
	mu.Unlock()
	return Current()
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWhatIsShipped(t *testing.T) {
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	s := again()
	if len(s.Problems) > 0 || len(s.Programs) < 11 || len(s.Providers) < 10 || len(s.Places) < 2 {
		t.Fatalf("%d programs, %d providers, %d places, problems %v", len(s.Programs), len(s.Providers), len(s.Places), s.Problems)
	}
	accounts := map[string]bool{}
	for _, p := range s.Providers {
		accounts[p.Account] = true
	}
	for _, p := range s.Programs {
		if p.Name == "" || p.About == "" {
			t.Errorf("%s has no name or says nothing about itself", p.ID)
		}
		for _, k := range p.Keys {
			if !accounts[k.From] {
				t.Errorf("%s takes a key from %s, and no provider has that kind of account", p.ID, k.From)
			}
		}
	}
}

// How Agenity talks with a program is data, and what cannot be is refused with the last good state left.
func TestHowAProgramIsSpokenWith(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	s := again()
	for id, want := range map[string]bool{"opencode": true, "claude-code": false, "codex": false, "sovereign-shell": false} {
		p, ok := s.Program(id)
		if !ok || p.SpeaksACP() != want {
			t.Errorf("%s speaks ACP: %v, want %v", id, p.SpeaksACP(), want)
		}
	}
	file := filepath.Join(dir, "made.yaml")
	const made = "version: agenity.org/v1\nkind: program\nid: made\nname: Made up\ncommand: {binary: /opt/made}\n"
	put(t, file, made+"drive: [acp, terminal]\nacp: {args: [speaks], env: {MADE: '{}'}}\n")
	s = again()
	if p, ok := s.Program("made"); !ok || !p.SpeaksACP() || p.ACP.Env["MADE"] != "{}" || len(s.Problems) > 0 {
		t.Fatalf("made is %+v, problems %v", p, s.Problems)
	}
	for _, wrong := range []string{
		"drive: [telepathy]\n",
		"drive: [acp, terminal]\n",
		"drive: [acp]\nacp: {binary: made-acp}\n",
		"drive: [acp]\nacp: {args: [acp], env: {\"A B\": x}}\n",
	} {
		put(t, file, made+wrong)
		if s = again(); len(s.Problems) != 1 || !strings.Contains(s.Problems[0], file) {
			t.Errorf("%q has the problems %v", wrong, s.Problems)
		}
	}
	put(t, file, made+"drive: [terminal, acp]\nacp: {args: [acp]}\n") // the first one counts
	if p, ok := again().Program("made"); !ok || p.SpeaksACP() {
		t.Error("a program whose terminal is better is spoken with over ACP")
	}
}

func TestWhatFitsTogether(t *testing.T) {
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	s := again()
	for _, c := range []struct{ program, provider, want string }{
		{"claude-code", "claude", Own},
		{"claude-code", "deepseek", ""}, // it speaks that interface, and nothing gives it the address yet
		{"claude-code", "copilot-token", ""},
		{"opencode", "deepseek", OpenAIChat},
		{"opencode", "claude", ""}, // a subscription works in Claude Code only
		{"qwen-code", "qwen-login", Own},
		{"copilot", "copilot-login", Own},
		{"copilot", "copilot-token", Own},
		{"copilot", "claude", ""},
		{"sovereign-shell", "deepseek", ""},
		{"qwen-code", "dashscope", OpenAIChat},
		{"qwen-code", "deepseek", ""}, // it would need its address
		{"lean-coder", "groq", OpenAIChat},
	} {
		p, _ := s.Program(c.program)
		q, ok := s.Provider(c.provider)
		if got := Fits(p, q); !ok || got != c.want {
			t.Errorf("%s with %s: %q, want %q", c.program, c.provider, got, c.want)
		}
	}
}

// An installation adds a source of models and changes a program, both without a restart; a
// mistake leaves the last good state and says where it is.
func TestTheFolderOfTheInstallation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	if _, ok := again().Provider("gateway"); ok {
		t.Fatal("there is a gateway already")
	}
	file := filepath.Join(dir, "models", "gateway.yaml")
	gateway := "version: agenity.org/v1\nkind: provider\nid: gateway\nname: Our gateway\naccount: gateway-api\noffers: {openai-chat: \"http://gateway.example:8080/v1\"}\nmodels:\n  - {id: glm-5, context: 200000}\n"
	put(t, file, gateway)
	put(t, filepath.Join(dir, "..data", "models", "gateway.yaml"), "not: read")
	put(t, filepath.Join(dir, "opencode.yml"), "version: agenity.org/v1\nkind: program\nid: opencode\nname: Mine\ncommand: {binary: /opt/opencode}\nspeaks: [openai-chat]\nany_source: true\n")
	s := again()
	g, ok := s.Provider("gateway")
	p, _ := s.Program("opencode")
	if !ok || g.Models[0].Context != 200000 || p.Command.Binary != "/opt/opencode" || Fits(p, g) != OpenAIChat || len(s.Problems) > 0 {
		t.Fatalf("gateway %+v, opencode %+v, problems %v", g, p, s.Problems)
	}
	for _, wrong := range []string{
		strings.Replace(gateway, "context", "contxt", 1),
		strings.Replace(gateway, "agenity.org/v1", "agenity.org/v9", 1),
		strings.Replace(gateway, "openai-chat", "telepathy", 1),
		strings.Replace(gateway, "http://", "http://me:secret@", 1),
		strings.Replace(gateway, "id: gateway", "id: ../gateway", 1),
		strings.Replace(gateway, "context: 200000", "price: {in: -1}", 1),
		strings.Replace(gateway, "context: 200000", "price: {in: 1, peak: {times: 2, utc: [1-4]}}", 1),
		"{",
	} {
		put(t, file, wrong)
		s = again()
		if g, ok = s.Provider("gateway"); !ok || g.Models[0].Context != 200000 || len(s.Problems) != 1 || !strings.Contains(s.Problems[0], file) {
			t.Errorf("after %q: found %v %+v, problems %v", wrong, ok, g, s.Problems)
		}
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, ok = again().Provider("gateway"); ok {
		t.Error("the file is gone, and its entry is not")
	}
}

func TestTheGitServersOfTheInstallation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	file := filepath.Join(dir, "git.yaml")
	entry := "version: agenity.org/v1\nkind: git\nid: company\nname: Our Gitea\nserver: gitea\naddress: https://git.example.com\nkey_file: /run/secrets/git/token\nclient_id: agenity\nclient_secret_file: /run/secrets/git/client\n"
	put(t, file, entry)
	if s := again(); len(s.Git) != 1 || s.Git[0].Server != "gitea" || s.Git[0].KeyFile == "" || s.Git[0].ClientID != "agenity" || s.Git[0].ClientSecretFile == "" || len(s.Problems) > 0 {
		t.Fatalf("%+v, problems %v", s.Git, s.Problems)
	}
	for _, wrong := range []string{
		strings.Replace(entry, "server: gitea", "server: svn", 1),
		strings.Replace(entry, "https://", "https://me:secret@", 1),
		strings.Replace(entry, "https://", "", 1),
		strings.Replace(entry, "/run/", "run/", 1),
		strings.Replace(entry, "file: /run/secrets/git/client", "file: client", 1),
		strings.Replace(entry, "client_id: agenity\n", "", 1),
		strings.Replace(entry, "client_id: agenity\n", "client_id_file: id\n", 1),
		entry + "client_id_file: /run/secrets/git/id\n",
		strings.Replace(entry, "id: company", "id: ../company", 1),
	} {
		put(t, file, wrong)
		if s := again(); len(s.Git) != 1 || s.Git[0].Address != "https://git.example.com" || len(s.Problems) != 1 {
			t.Errorf("after %q: %+v, problems %v", wrong, s.Git, s.Problems)
		}
	}
}

// A server such as Gitea makes the ID of a client up, and the installation may get it later.
func TestTheIDOfAClientInAFile(t *testing.T) {
	id := filepath.Join(t.TempDir(), "id")
	g := Git{ID: "company", Server: "gitea", Address: "https://git.example.com", ClientIDFile: id, ClientSecretFile: "/run/secrets/git/client"}
	if err := g.check(); err != nil || g.Client() != "" {
		t.Fatalf("before the file is there: %v, %q", err, g.Client())
	}
	put(t, id, "made-up-id\n")
	if g.Client() != "made-up-id" {
		t.Errorf("the ID is %q", g.Client())
	}
}

// People add sources of models on the page. The file of the installation wins, and nothing
// else is taken from their folder.
func TestWhatPeopleAdd(t *testing.T) {
	dir, theirs := t.TempDir(), t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	Added(theirs)
	t.Cleanup(func() { Added("") })
	p := Provider{ID: "own-house", Name: "Our house", Account: "own-house", Offers: map[string]string{OpenAIChat: "https://models.example.com/v1"}, Models: []Model{{ID: "big", Leads: true}}}
	b, err := p.YAML()
	if err != nil || p.Check() != nil {
		t.Fatal(err, p.Check())
	}
	put(t, filepath.Join(theirs, "own-house.yaml"), string(b))
	put(t, filepath.Join(theirs, "x.yaml"), "version: agenity.org/v1\nkind: program\nid: x\nname: X\ncommand: {binary: /bin/sh}\n---\nversion: agenity.org/v1\nkind: place\nid: y\nname: Y\ntrust: own\nready: true\n")
	s := again()
	got, _ := s.Provider("own-house")
	if got.Name != "Our house" || len(got.Models) != 1 || !got.Models[0].Leads || got.Offers[OpenAIChat] != p.Offers[OpenAIChat] {
		t.Errorf("%+v, problems %v", got, s.Problems)
	}
	if _, there := s.Program("x"); there {
		t.Error("a program is taken from there")
	}
	for _, place := range s.Places {
		if place.ID == "y" {
			t.Error("a place is taken from there")
		}
	}
	put(t, filepath.Join(dir, "house.yaml"), strings.Replace(string(b), "Our house", "The house of the installation", 1))
	if got, _ := again().Provider("own-house"); got.Name != "The house of the installation" {
		t.Errorf("%+v", got)
	}
}

// A person copies the examples in the README as they stand.
func TestTheExamplesInTheReadme(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	for i, rest := range strings.Split(string(readme), "```yaml\n")[1:] {
		example, _, _ := strings.Cut(rest, "```")
		put(t, filepath.Join(dir, strings.Repeat("x", i+1)+".yaml"), example)
	}
	s := again()
	house, ok := s.Provider("house")
	opencode, _ := s.Program("opencode")
	if !ok || len(s.Problems) > 0 || Fits(opencode, house) != OpenAIChat || house.Models[0].Price.Out != 1.20 {
		t.Errorf("%+v, problems %v", house, s.Problems)
	}
	if voice, _ := s.Provider("voice"); voice.Speech == nil || voice.Speech.Voices[0] != "anna" || voice.KeyFile == "" {
		t.Errorf("%+v", voice)
	}
	if small, _ := s.Voice("small"); len(small.At) != 1 || small.At[0].Program != nil || small.At[0].Address == "" {
		t.Errorf("the small voice of an installation without containers: %+v", small)
	}
}

func TestWhatASourceNeedsToTalk(t *testing.T) {
	offers := map[string]string{OpenAIAudio: "https://voice.example/v1"}
	for why, p := range map[string]Provider{
		"speech needs offers":     {Speech: &Speech{Listen: "ear"}},
		"the model that listens":  {Offers: offers, Speech: &Speech{}},
		"speech needs voices":     {Offers: offers, Speech: &Speech{Speak: "mouth"}},
		"want the full path":      {Offers: offers, KeyFile: "key"},
		"a source that takes one": {Offers: map[string]string{Own: ""}, KeyFile: "/key"},
		"needs over":              {Models: []Model{{ID: "m", Price: &Price{Long: &Long{In: 1}}}}},
		"such as en":              {Offers: offers, Speech: &Speech{Listen: "ear", Languages: []string{"en-US"}}},
		"":                        {Offers: offers, Speech: &Speech{Listen: "ear"}},
	} {
		p.ID, p.Account = "voice", "voice-key"
		if err := p.check(); why == "" && err != nil || why != "" && (err == nil || !strings.Contains(err.Error(), why)) {
			t.Errorf("want %q, got %v", why, err)
		}
	}
}

// The names of the models of Claude carry their version: the API refuses the short ones, which
// only the program itself knows.
func TestTheModelsOfClaude(t *testing.T) {
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	for _, id := range []string{"claude", "anthropic"} {
		p, _ := again().Provider(id)
		if len(p.Models) < 3 {
			t.Errorf("%s has %d models", id, len(p.Models))
		}
		for _, m := range p.Models {
			if strings.Count(m.ID, "-") < 3 {
				t.Errorf("%s: %q has no version", id, m.ID)
			}
		}
	}
}

func TestWhatTokensCost(t *testing.T) {
	p := Price{In: 1, Cached: 0.1, Out: 10, Peak: &Peak{Times: 2, UTC: []string{"01:00-04:00", "06:00-10:00"}}}
	for at, want := range map[string]float64{
		"2026-12-28T06:00:00Z":      11 * 2, // a Monday
		"2026-12-28T10:00:00+04:00": 11 * 2,
		"2026-12-28T10:00:00Z":      11,
		"2026-12-27T06:00:00Z":      11, // a Sunday
	} {
		when, err := time.Parse(time.RFC3339, at)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.Of(1_000_000, 0, 1_000_000, when); math.Abs(got-want) > 1e-9 {
			t.Errorf("at %s it costs %v, want %v", at, got, want)
		}
	}
	if got := p.Of(1_000_000, 500_000, 0, time.Unix(0, 0)); math.Abs(got-0.55) > 1e-9 {
		t.Errorf("half of it from the cache costs %v", got)
	}
	long := Price{In: 0.10, Cached: 0.01, Out: 0.50, Long: &Long{Over: 100_000, In: 0.50, Cached: 0.05, Out: 2.50}}
	for in, want := range map[int64]float64{100_000: 0.5055, 100_001: 2.5275005} {
		if got := long.Of(in, 50_000, 1_000_000, time.Unix(0, 0)); math.Abs(got-want) > 1e-9 {
			t.Errorf("%d tokens in: %f", in, got)
		}
	}
	if got := (Price{In: 1}).Of(1_000_000, 500_000, 0, time.Unix(0, 0)); got != 1 {
		t.Errorf("without a price for the cache it costs %v", got)
	}
}
