package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckName(t *testing.T) {
	for _, name := range []string{
		"iogrid-1", "Scrum Team", "solo-(supervised)", "v0.9_x", "oauth-capture-1766500000000000000", "crew-2", "a.b.c", "x",
		"ekip-çalışma", "团队", "🐑", "👩‍💻", "a:b", "@x", "#1", "a - b", strings.Repeat("n", maxNameBytes),
	} {
		if err := CheckName(name); err != nil {
			t.Errorf("%q is refused: %v", name, err)
		}
	}
	for _, name := range []string{
		"", ".", "..", "../x", "x/..", "a..b", "/", "/x", "a/b", `a\b`, ".x", "-x", "--rm", "a\nb", "a\x00b", "a\x7fb", "a\u0085b", "a\xffb",
		strings.Repeat("n", maxNameBytes+1), strings.Repeat("ş", maxNameBytes/2) + "n",
	} {
		if CheckName(name) == nil {
			t.Errorf("%q is not refused", name)
		}
	}
}

func TestAllowedNamesAreAllowedAndDifferent(t *testing.T) {
	saved := []string{"a/b", `a\b`, "a-b", "a-b-2", "", "..", "-", "x\xff", "..../y", strings.Repeat("ş", 300), strings.Repeat("ş", 301), "fine"}
	now, taken := AllowedNames(saved), map[string]string{}
	for _, old := range saved {
		name := now[old]
		if err := CheckName(name); err != nil {
			t.Errorf("%.20q comes back under a name that is refused: %v", old, err)
		}
		if other, is := taken[name]; is {
			t.Errorf("%.20q and %.20q both come back as %q", old, other, name)
		}
		taken[name] = old
	}
	for _, name := range []string{"a-b", "a-b-2", "fine"} {
		if now[name] != name {
			t.Errorf("%q was allowed and comes back as %q", name, now[name])
		}
	}
}

// An agent that was saved under a name that is refused today comes back after a
// restart of the daemon, with the home that holds its conversations.
func TestAnAgentWithAnOldNameComesBack(t *testing.T) {
	state := t.TempDir()
	talk := filepath.Join(state, "agents/web/api/home/talk")
	if err := os.MkdirAll(filepath.Dir(talk), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(talk, []byte("so far"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := (&Runtime{stateDir: state}).AgentsComeBack([]string{"web/api", "web-api", "../../out"})
	for old, want := range map[string]string{"web/api": "web-api-2", "web-api": "web-api", "../../out": "out"} {
		if now[old] != want {
			t.Errorf("%s comes back as %q, want %q", old, now[old], want)
		}
	}
	if b, err := os.ReadFile(filepath.Join(state, "agents/web-api-2/home/talk")); string(b) != "so far" {
		t.Errorf("its home did not come along: %q %v", b, err)
	}
}

// Its new name may be the one of somebody else who has a home already.
func TestAnAgentWithAnOldNameGetsNobodyElsesHome(t *testing.T) {
	state := t.TempDir()
	for name, body := range map[string]string{"web": "somebody else", "api": "somebody else", "-web": "so far"} {
		talk := filepath.Join(state, "agents", name, "home/talk")
		if err := os.MkdirAll(filepath.Dir(talk), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(talk, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, when := range []string{"at first", "again, when the daemon ended before it saved the new name"} {
		got := (&Runtime{stateDir: state}).AgentsComeBack([]string{"-web", "../../api", "web/home", "x/../api"})
		if got["-web"] != "web-2" || got["../../api"] != "api-2" || got["web/home"] != "web-home" || got["x/../api"] != "x-.-api" {
			t.Errorf("%s: they come back as %q", when, got)
		}
		if b, err := os.ReadFile(filepath.Join(state, "agents/web-2/home/talk")); string(b) != "so far" {
			t.Errorf("%s: its home did not come along: %q %v", when, b, err)
		}
	}
	for _, name := range []string{"web", "api"} {
		if b, _ := os.ReadFile(filepath.Join(state, "agents", name, "home/talk")); string(b) != "somebody else" {
			t.Errorf("the home of %s was touched: %q", name, b)
		}
	}
}
