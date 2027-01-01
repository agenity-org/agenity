package connectors

import (
	"regexp"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/register"
)

// alone is an Agenity with the connectors that come with it and nothing else.
func alone(t *testing.T) {
	t.Helper()
	register.Added(t.TempDir())
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	t.Setenv("CHEPHERD_CONNECTORS_DIR", t.TempDir())
	register.Changed()
	t.Cleanup(func() { register.Added(""); register.Changed() })
}

// The connectors that come with Agenity are folders like those of anybody else: nothing is wrong with one of them, and
// none needs a right that the others have not.
func TestTheFoldersThatComeWithAgenity(t *testing.T) {
	alone(t)
	s := &Shelf{}
	all := s.All()
	if len(all) == 0 || len(s.Problems()) > 0 {
		t.Fatalf("%d connectors, problems %v", len(all), s.Problems())
	}
	for _, it := range all {
		if it.Origin != BuiltIn || it.Name == "" || it.About == "" || it.Page == "" {
			t.Errorf("%s has no name, no sentence or no page", it.ID)
		}
		if b, mime := it.Sign(); len(b) == 0 || mime != "image/svg+xml" {
			t.Errorf("%s has no sign", it.ID)
		}
		if strings.Contains(it.About, "—") {
			t.Errorf("%s: a dash that people do not write", it.ID)
		}
	}
	set := register.Current()
	if len(set.Problems) > 0 {
		t.Errorf("problems %v", set.Problems)
	}
	accounts := map[string]bool{}
	for _, p := range set.Providers {
		accounts[p.Account] = true
	}
	for _, p := range set.Programs {
		for _, k := range p.Keys {
			if !accounts[k.From] {
				t.Errorf("%s takes a key from %s, and no connector has that kind of account", p.ID, k.From)
			}
		}
	}
}

// What runs on a computer that somebody rents is one certain image with certain models.
func TestTheVoicesOfTheFolders(t *testing.T) {
	alone(t)
	for _, v := range register.Current().Voices {
		for _, p := range v.At {
			if !p.AtConnector() {
				continue
			}
			if p.About == "" || v.Listens == nil || v.Speaks == nil {
				t.Errorf("%s at %s does not say who gets the sound, or it has one half only", v.ID, p.Place)
			}
			for _, o := range []*register.ProgramOrder{p.Listens, p.Speaks} {
				if o == nil {
					continue
				}
				if !regexp.MustCompile(`@sha256:[0-9a-f]{64}$`).MatchString(o.Image) {
					t.Errorf("%s: %s can be another image tomorrow", v.ID, o.Image)
				}
				for _, a := range o.Args {
					if strings.HasPrefix(a, "https://") && !regexp.MustCompile(`/resolve/[0-9a-f]{40}/`).MatchString(a) {
						t.Errorf("%s: %s can be another model tomorrow", v.ID, a)
					}
				}
			}
		}
	}
}

func TestEachModelHasAName(t *testing.T) {
	alone(t)
	n := 0
	for _, p := range register.Current().Providers {
		for _, m := range p.Models {
			if n++; m.Name == "" || m.Name == m.ID || strings.HasPrefix(m.Name, "claude-") {
				t.Errorf("%s of %s is shown as %q", m.ID, p.ID, m.Name)
			}
		}
	}
	if n < 15 {
		t.Errorf("only %d models", n)
	}
}

func TestWhatFitsTogether(t *testing.T) {
	alone(t)
	s := register.Current()
	for _, c := range []struct{ program, provider, want string }{
		{"claude-code", "claude", register.Own},
		{"claude-code", "deepseek", ""}, // it speaks that interface, and nothing gives it the address yet
		{"claude-code", "copilot-token", ""},
		{"opencode", "deepseek", register.OpenAIChat},
		{"opencode", "claude", ""}, // a subscription works in Claude Code only
		{"qwen-code", "qwen-login", register.Own},
		{"copilot", "copilot-login", register.Own},
		{"copilot", "copilot-token", register.Own},
		{"copilot", "claude", ""},
		{"sovereign-shell", "deepseek", ""},
		{"qwen-code", "dashscope", register.OpenAIChat},
		{"qwen-code", "deepseek", ""}, // it would need its address
		{"lean-coder", "groq", register.OpenAIChat},
	} {
		p, _ := s.Program(c.program)
		q, ok := s.Provider(c.provider)
		if got := register.Fits(p, q); !ok || got != c.want {
			t.Errorf("%s with %s: %q, want %q", c.program, c.provider, got, c.want)
		}
	}
}

// The names of the models of Claude carry their version: the API refuses the short ones, which
// only the program itself knows.
func TestTheModelsOfClaude(t *testing.T) {
	alone(t)
	for _, id := range []string{"claude", "anthropic"} {
		p, _ := register.Current().Provider(id)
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
