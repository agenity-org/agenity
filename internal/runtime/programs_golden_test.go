package runtime

import (
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
)

var updateGolden = flag.Bool("update", false, "write testdata/programs/*.golden anew")

// recorder stands where the start of an agent's process or container is.
type recorder struct{ got *SpawnRequest }

var errRecorded = errors.New("recorded")

func (recorder) Mode() string                            { return "recorder" }
func (recorder) Terminate(context.Context, string) error { return nil }
func (r recorder) Spawn(_ context.Context, req SpawnRequest) (*SpawnArtifact, error) {
	*r.got = req
	return nil, errRecorded
}

// everyAccount has one credential of each kind that a program can use.
func everyAccount() *fakeVault {
	v := &fakeVault{creds: map[string]fakeCred{}}
	for _, p := range []string{"claude-oauth", "anthropic-api", "openai-api", "google-api", "groq-api", "cerebras-api", "dashscope-api", "gemini-oauth", "qwen-oauth", "copilot-oauth", "github-pat", "openrouter", "newapi"} {
		v.creds[p] = fakeCred{meta: VaultCredMeta{ID: p, Provider: p, Label: p}, value: "value-of-" + p}
	}
	return v
}

// What each program gets when it starts: its command, its variables and the files
// that are written for it. The lists that say so move out of the code, and nothing
// that an agent gets may change with that unnoticed.
//
//	go test ./internal/runtime -run TestWhatEachProgramGets -update
func TestWhatEachProgramGets(t *testing.T) {
	// The one with the number 1000 has a name in the image already.
	kept, user := os.Environ(), daemonUser
	daemonUser = func() (int, int) { return 1234, 1234 }
	t.Cleanup(func() {
		daemonUser = user
		os.Clearenv()
		for _, kv := range kept {
			k, v, _ := strings.Cut(kv, "=")
			_ = os.Setenv(k, v)
		}
	})
	for _, slug := range agentcatalog.AllSlugs() {
		t.Run(slug, func(t *testing.T) {
			var out strings.Builder
			for _, home := range []bool{false, true} {
				for _, full := range []bool{false, true} {
					fmt.Fprintf(&out, "##### %s, %s\n%s\n", map[bool]string{false: "in a container", true: "in the person's home"}[home],
						map[bool]string{false: "no account, no model", true: "every account, a model and a prompt"}[full], startOf(t, slug, home, full))
				}
			}
			path := filepath.Join("testdata", "programs", slug+".golden")
			if *updateGolden {
				write(t, path, out.String())
				fmt.Printf("GOLDEN %s\n%sGOLDEN-END\n", path, out.String())
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			had, has := withoutTheGone(strings.Split(string(want), "\n")), strings.Split(out.String(), "\n")
			if slices.Equal(had, has) {
				return
			}
			for i := range max(len(had), len(has)) {
				a, b := "", ""
				if i < len(had) {
					a = had[i]
				}
				if i < len(has) {
					b = has[i]
				}
				if a != b {
					t.Fatalf("line %d of %s\n was %q\n is  %q", i+1, path, a, b)
				}
			}
		})
	}
}

// withoutTheGone leaves the keys of those makers out whose connector is not here: scripts/without-providers.sh takes the
// folders of some away. In the whole tree that is none.
func withoutTheGone(lines []string) []string {
	return slices.DeleteFunc(lines, func(l string) bool {
		_, maker, is := strings.Cut(l, "=value-of-")
		maker, key := strings.CutSuffix(maker, "-api")
		if !is || !key || maker == "dashscope" { // that one is of the connector qwen
			return false
		}
		_, err := os.Stat(filepath.Join("..", "..", "connectors", maker))
		return errors.Is(err, os.ErrNotExist)
	})
}

func startOf(t *testing.T, slug string, bare, full bool) string {
	os.Clearenv()
	root := t.TempDir()
	home, state, work := filepath.Join(root, "home"), filepath.Join(root, "state"), filepath.Join(root, "work")
	for _, d := range []string{home, state, work} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range map[string]string{"HOME": home, "PATH": "/nowhere", "TMPDIR": root, "CHEPHERD_MCP_URL": "ws://127.0.0.1:1/mcp", "CHEPHERD_FORCE_BAREEXEC": "1", "CHEPHERD_AGENTS_BESIDE": "1"} {
		_ = os.Setenv(k, v)
	}
	r, err := New(state)
	if err != nil {
		t.Fatal(err)
	}
	if !bare {
		r.containerRuntime = &PodmanRuntime{}
	}
	var got SpawnRequest
	r.spawner = recorder{&got}
	spec := SpawnSpec{Name: "a1", AgentSlug: slug, Team: "team-x", Role: "worker", Cwd: work}
	if full {
		r.SetVault(everyAccount())
		if slug == "claude-code" {
			connected(t, r, "work")
		}
		spec.StatSheet.ModelTier, spec.SystemPrompt = "source/model-1", "OWN PROMPT"
	}
	_, _, err = r.Spawn(spec)
	var out strings.Builder
	if !errors.Is(err, errRecorded) {
		fmt.Fprintf(&out, "does not start: %v\n", err)
	}
	for _, a := range got.Argv {
		if len(a) > 200 {
			a = digest(a)
		}
		fmt.Fprintf(&out, "arg %s\n", a)
	}
	env := slices.Clone(got.Env)
	slices.Sort(env)
	for _, kv := range env {
		fmt.Fprintf(&out, "env %s\n", kv)
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || strings.HasPrefix(p, work) {
			return nil
		}
		b, _ := os.ReadFile(p)
		switch rel, _ := filepath.Rel(root, p); {
		case strings.Contains(rel, "secrets"), strings.HasSuffix(rel, "settings.json"), strings.HasSuffix(rel, "opencode.json"), strings.HasSuffix(rel, "mcp-config.json"), strings.HasSuffix(rel, "mcp.json"):
			fmt.Fprintf(&out, "file %s\n%s\n", rel, b)
		case strings.HasSuffix(rel, ".md"):
			fmt.Fprintf(&out, "text %s %s\n", rel, digest(string(b)))
		default:
			fmt.Fprintf(&out, "also %s\n", rel)
		}
		return nil
	})
	s := out.String()
	exe, _ := os.Executable()
	for _, p := range [][2]string{{root, "ROOT"}, {exe, "PROGRAM"}} {
		s = strings.ReplaceAll(s, p[0], p[1])
	}
	for _, p := range [][2]string{
		{`spawn-\d+`, "spawn-N"},
		{`[0-9a-f]{64}`, "HASH"},
		{`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`, "UUID"},
		{`(CHEPHERD_TOKEN=|Bearer |"CHEPHERD_TOKEN": ?")[A-Za-z0-9_\-.]{12,}`, "${1}SECRET"},
	} {
		s = regexp.MustCompile(p[0]).ReplaceAllString(s, p[1])
	}
	return s
}

func digest(s string) string {
	return fmt.Sprintf("(%d bytes, %x)", len(s), sha256.Sum256([]byte(s)))[:40] + ")"
}
