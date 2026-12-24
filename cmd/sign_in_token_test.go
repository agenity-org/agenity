package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// signInToken is what one start on the state folder does with the person's token:
// the token it asks for, and what it says about it.
func signInToken(t *testing.T, state string) (token, says string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w
	_, token, err = setUpAuth("local", state)
	os.Stdout, os.Stderr = stdout, stderr
	_ = w.Close()
	b, _ := io.ReadAll(r)
	if err != nil {
		t.Fatalf("the start ends: %v", err)
	}
	return token, string(b)
}

// Earlier versions gave the person's token to every agent, so the first start of
// this one replaces it, once.
func TestTheSignInTokenIsReplacedOnce(t *testing.T) {
	const old = "the-token-from-before"
	const gaveIt = "earlier versions gave the old one to every agent"
	const stdio = `{"mcpServers": {"agenity": {"command": "agenity", "args": ["mcp"], "env": {"CHEPHERD_TOKEN": "` + old + `"}}}}`
	const overHTTP = `{"mcpServers": {"x": {"env": 1}, "chepherd": {"type": "http", "headers": {"Authorization": "Bearer ` + old + `"}}}}`
	const another = `{"mcpServers": {"the-token-from-before": {"env": {"KEY": "` + old + `"}}}}`
	for _, c := range []struct {
		what     string
		used     bool // an earlier version ran on this folder
		token    string
		replaced bool
		says     string
		renewed  bool   // this version ran there
		settings string // of an agent
	}{
		{"a new folder", false, "", true, "Bootstrap token (operator)", false, ""},
		{"a token that a person put into a new folder", false, old, false, "that was in ", false, ""},
		{"the folder of an earlier version", true, old, true, gaveIt, false, ""},
		{"an earlier version ran after this one", true, old, true, gaveIt, true, stdio},
		{"the same, over HTTP", true, old, true, gaveIt, true, overHTTP},
		{"a person gave the token to another tool of the agents", true, old, false, "", true, another},
		{"the folder of an earlier version, without its secret", false, old, true, gaveIt, false, stdio},
	} {
		t.Run(c.what, func(t *testing.T) {
			state := filepath.Join(t.TempDir(), "ann's [state]")
			printed := filepath.Join(state, "auth.printed")
			if err := os.MkdirAll(filepath.Join(state, "sessions/ada"), 0o700); err != nil {
				t.Fatal(err)
			}
			if c.used {
				write(t, filepath.Join(state, "auth.secret"), strings.Repeat("x", 32), 0o600)
			}
			if c.renewed {
				write(t, filepath.Join(state, "auth.renewed"), "", 0o600)
			}
			if c.settings != "" {
				write(t, filepath.Join(state, "sessions/ada/.mcp.json"), c.settings, 0o600)
			}
			if c.token != "" {
				write(t, printed, c.token, 0o600)
			}
			token, says := signInToken(t, state)
			if (token != old) != c.replaced || token == "" {
				t.Errorf("the token is %q", token)
			}
			if !strings.Contains(says, c.says) || c.replaced == false && strings.Contains(says, "every agent") {
				t.Errorf("it says %q", says)
			}
			if info, err := os.Stat(printed); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("the file with the token: %v, %v", info, err)
			}
			if again, says := signInToken(t, state); again != token || strings.Contains(says, "token") {
				t.Errorf("the second start has %q, the first had %q; it says %q", again, token, says)
			}
		})
	}
}

// A person can keep the file with the token elsewhere, with a link to it here.
func TestTheSignInTokenIsReplacedOnceBehindALink(t *testing.T) {
	const old = "the-token-from-before"
	state, elsewhere := t.TempDir(), filepath.Join(t.TempDir(), "token")
	write(t, filepath.Join(state, "auth.secret"), strings.Repeat("x", 32), 0o600)
	write(t, elsewhere, old, 0o600)
	if err := os.Symlink(elsewhere, filepath.Join(state, "auth.printed")); err != nil {
		t.Fatal(err)
	}
	token, _ := signInToken(t, state)
	if b, err := os.ReadFile(elsewhere); err != nil || string(b) != token || token == old {
		t.Errorf("the token is %q, and elsewhere stands %q, %v", token, b, err)
	}
}

// A token that cannot be replaced goes on working, and every start says so until
// it is replaced: nothing may note before that it was done, and a disk that is full
// may not take the old token away.
func TestATokenThatCannotBeReplaced(t *testing.T) {
	const old = "the-token-from-before"
	for _, cannot := range []string{"auth.printed.new", "auth.renewed.new", "auth.printed"} {
		t.Run(cannot, func(t *testing.T) {
			state := t.TempDir()
			printed, at := filepath.Join(state, "auth.printed"), filepath.Join(state, cannot)
			write(t, filepath.Join(state, "auth.secret"), strings.Repeat("x", 32), 0o600)
			write(t, printed, old, 0o600)
			if at == printed { // only its folder is there, and nothing can be put into its place
				if os.Geteuid() == 0 {
					t.Skip("root writes in every folder")
				}
				if err := os.Chmod(state, 0o500); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(state, 0o700) })
			} else if err := os.Mkdir(at, 0o700); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				token, says := signInToken(t, state)
				if token != old || !strings.Contains(says, "must be replaced") || !strings.Contains(says, printed) || strings.Contains(says, old) {
					t.Errorf("the token is %q, it says %q", token, says)
				}
				if b, err := os.ReadFile(printed); string(b) != old {
					t.Fatalf("the old token is gone: %q, %v", b, err)
				}
			}
			if at != printed {
				_ = os.Remove(at)
			} else if err := os.Chmod(state, 0o700); err != nil {
				t.Fatal(err)
			}
			if token, _ := signInToken(t, state); token == old {
				t.Error("the file can be written now, and the old token is still there")
			}
		})
	}
}

func write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}
