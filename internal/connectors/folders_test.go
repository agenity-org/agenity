package connectors

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/fit"
	"github.com/agenity-org/agenity/internal/forge/forgetest"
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
	forgetest.Needs(t, "github") // one of the programs takes a key from its folder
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

// An ID whose maker we know reads as its maker writes it, also where no file has an entry for it.
func TestTheNamesThatTheFoldersKnow(t *testing.T) {
	alone(t)
	for id, name := range map[string]string{
		"claude-opus-5-6[1m]":       "Opus 5.6",
		"claude/claude-sonnet-5-6":  "Sonnet 5.6",
		"claude-haiku-4-5-20251001": "Haiku 4.5",
		"opus":                      "Opus",
		"gpt-5":                     "GPT-5",
		"gpt-5.5-codex":             "GPT-5.5 Codex",
		"glm-5.2":                   "GLM-5.2",
		"kimi-k2.5":                 "Kimi K2.5",
		"gemini-2.5-pro":            "Gemini 2.5 Pro",
		"deepseek-v4-pro":           "DeepSeek V4 Pro",
		"our-models/qwen2.5:32b":    "our-models/qwen2.5:32b",
	} {
		if got := register.NameOf(id); got != name {
			t.Errorf("%q is called %q, not %q", id, got, name)
		}
	}
}

// How much of a skill a model needs follows from what was counted, and a sentence stands where nothing was.
func TestWhatTheFoldersSayOfSkillsFollowsFromWhatWasCounted(t *testing.T) {
	alone(t)
	fits := register.Current().Fits
	if len(fits) < 15 {
		t.Errorf("only %d", len(fits))
	}
	for _, e := range fits {
		if e.By != fit.ByUs {
			t.Errorf("%v: by %q", e.Models, e.By)
		}
		if len(e.Counts) > 0 && fit.Decide(e.Counts, fit.Usual.More) != e.Level {
			t.Errorf("%v: the counts do not say %s", e.Models, e.Level)
		}
	}
}

// What runs on a computer that somebody rents, beside Agenity or in the page is one certain image with certain models.
func TestTheVoicesOfTheFolders(t *testing.T) {
	alone(t)
	certain := regexp.MustCompile(`/resolve/[0-9a-f]{40}/`)
	for _, v := range register.Current().Voices {
		for _, p := range v.At {
			if p.About == "" || v.Listens == nil || (v.Speaks == nil) != (p.Place == register.OnDevice) {
				t.Errorf("%s at %s does not say who gets the sound, or it has one half only", v.ID, p.Place)
			}
			if p.Place == register.OnDevice && (!certain.MatchString(p.From) || p.By == "" || len(p.Files) == 0) {
				t.Errorf("%s: %d files from %s for %q, which can be others tomorrow", v.ID, len(p.Files), p.From, p.By)
			}
			for _, o := range []*register.ProgramOrder{p.Listens, p.Speaks, p.Program} {
				if o == nil {
					continue
				}
				if !regexp.MustCompile(`@sha256:[0-9a-f]{64}$`).MatchString(o.Image) {
					t.Errorf("%s: %s can be another image tomorrow", v.ID, o.Image)
				}
				for _, u := range regexp.MustCompile(`https://\S+`).FindAllString(strings.Join(o.Args, " ")+" "+o.Settings.Text, -1) {
					if !certain.MatchString(u) {
						t.Errorf("%s: %s can be another model tomorrow", v.ID, u)
					}
				}
			}
		}
	}
}

// Anybody's program for a voice can run beside Agenity: nothing in the program knows it. One in the page has the rights of the
// page, so that is for what comes with Agenity.
func TestAVoiceProgramOfAPerson(t *testing.T) {
	alone(t)
	const near = `{kind: voice, id: hills-near, name: Near, listens: {model: ear}, speaks: {model: mouth, voices: [anna]}, hears: Nobody else hears you., %s}`
	beside := `beside: {image: "registry.example.com/reed:1", args: [--port, "{port}"], key_env: KEY, memory_mib: 1, cores: 1}`
	s, _ := added(t, hills(fmt.Sprintf(near, beside), ""), nil)
	at := map[string]register.VoicePlace{}
	plugged, _ := s.Entries()
	for _, v := range plugged.Voices {
		for _, p := range v.At {
			at[v.ID+" "+p.Place] = p
		}
	}
	for _, place := range []string{register.Here, register.InCluster} {
		if p := at["hills-near "+place]; p.Program == nil || p.Program.Image != "registry.example.com/reed:1" || p.About != "Nobody else hears you." || p.Account != "" {
			t.Errorf("%s: %+v", place, p)
		}
	}
	page := `page: {from: "https://models.example.com/", files: [{name: a, sha256: ` + strings.Repeat("0", 64) + `, bytes: 1, languages: [en]}]}`
	both := fmt.Sprintf(near, page+", "+beside)
	for gift, want := range map[string]string{
		strings.NewReplacer("listens: {model: ear}", "listens: {languages: [en]}", "speaks: {model: mouth, voices: [anna]}, ", "").Replace(fmt.Sprintf(near, page)): "page is for the voices that come with Agenity",
		both: "one of these",
		fmt.Sprintf(near, `address: "https://voice.example.com/v1", `+beside): "one of these",
	} {
		if _, err := s.Read(hills(gift, ""), nil, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", gift, err)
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
	forgetest.Needs(t, "github") // one of the models is in its folder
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
