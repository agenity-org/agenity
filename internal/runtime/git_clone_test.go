package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// gitSays puts a git on the PATH that does this instead of talking to a server.
func gitSays(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "git")
	put(t, path, "#!/bin/sh\nfor last; do :; done\n"+script)
	if err := os.Chmod(path, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	was := gitStall
	gitStall = 2 * time.Second // eight times the pauses below: a busy machine stretches them
	t.Cleanup(func() { gitStall = was })
}

// A clone ends when nothing comes any more, and never because it is a big one.
func TestAClonesLimitIsTimeWithoutProgress(t *testing.T) {
	const address = "https://git.example.org/o/r.git"
	clone := func(t *testing.T) (dir string, err error, took time.Duration) {
		r, state := bareRuntime(t)
		dir = filepath.Join(state, "workspaces", "o-r")
		start := time.Now()
		err = r.CloneRepository("", dir, address, "ada", "leakme", false)
		return dir, err, time.Since(start)
	}
	const settings = `mkdir -p "$last/.git"; printf '[remote "origin"]\n\turl = ` + address + `\n' > "$last/.git/config"` + "\n"

	t.Run("a server that says nothing more", func(t *testing.T) {
		gitSays(t, "echo Cloning... >&2\nsleep 60 &\nwait\n")
		dir, err, took := clone(t)
		if err == nil || !strings.Contains(err.Error(), "git.example.org stopped answering") || took > 30*time.Second {
			t.Errorf("after %v: %v", took, err)
		}
		if exists(dir) {
			t.Error("half a clone stays there")
		}
	})
	t.Run("one that says something now and then", func(t *testing.T) {
		gitSays(t, "for i in 1 2 3 4 5 6 7 8 9 10; do printf \"Receiving objects: $i%%\\r\" >&2; sleep 0.25; done\n"+settings)
		if dir, err, took := clone(t); err != nil || !exists(filepath.Join(dir, ".git")) || took < gitStall {
			t.Errorf("after %v: %v", took, err)
		}
	})
	t.Run("one that sends without a word", func(t *testing.T) {
		gitSays(t, settings+"for i in 1 2 3 4 5 6 7 8 9 10; do echo more >> \"$last/pack\"; sleep 0.25; done\n")
		if dir, err, took := clone(t); err != nil || !exists(filepath.Join(dir, "pack")) || took < gitStall {
			t.Errorf("after %v: %v", took, err)
		}
	})
}

// What git says is for the log; a person reads what to do, without the address with
// a token, without a folder of the machine.
func TestWhatGitSaysInPlainWords(t *testing.T) {
	const address = "https://git.example.org/o/r.git"
	for said, c := range map[string]struct {
		account  bool
		contains string
		private  bool
	}{
		"fatal: could not read Username for 'https://git.example.org': terminal prompts disabled":                 {false, "is private, or there is none", true},
		"remote: Repository not found.\nfatal: repository 'https://git.example.org/o/r.git/' not found":           {false, "is private, or there is none", true},
		"remote: Invalid username or token.\nfatal: Authentication failed for 'https://git.example.org/o/r.git/'": {true, "does not accept the token", true},
		"remote: Repository not found.": {true, "does not see this repository", true},
		"fatal: unable to access 'https://git.example.org/o/r.git/': The requested URL returned error: 403":                 {true, "does not see this repository", true},
		"fatal: unable to access 'https://git.example.org/o/r.git/': Could not resolve host: git.example.org":               {false, "does not answer", false},
		"fatal: unable to access 'https://x/': Failed to connect to git.example.org port 443 after 1 ms: Couldn't connect":  {true, "does not answer", false},
		"fatal: unable to access 'https://x/': SSL certificate problem: self-signed certificate":                            {false, "certificate", false},
		"fatal: https://git.example.org/o/r.git/info/refs not valid: is this a git repository?":                             {false, "no repository at this address", false},
		"error: RPC failed; curl 56 GnuTLS recv error\nfatal: early EOF":                                                    {true, "broke off", false},
		"fatal: unable to access 'https://git.example.org/o/r.git/': Proxy CONNECT aborted":                                 {true, "broke off", false},
		"fatal: unable to access 'https://git.example.org/o/r.git/': Empty reply from server":                               {false, "broke off", false},
		"fatal: unable to access 'https://x/': OpenSSL SSL_connect: SSL_ERROR_SYSCALL in connection to git.example.org:443": {true, "broke off", false},
		"fatal: unable to access 'https://git.example.org/o/r.git/': The requested URL returned error: 503":                 {true, "broke off", false},
		"fatal: write error: No space left on device":                                                                       {true, "disk of this Agenity takes nothing more", false},
		"fatal: /home/someone/secret-place: something else":                                                                 {true, "finds the reason in its log", false},
	} {
		err := gitRefusal(address, said, errors.New("exit status 128"), c.account)
		if !strings.Contains(err.Words, c.contains) || err.Private != c.private {
			t.Errorf("%q becomes %+v", said, *err)
		}
		if strings.Contains(err.Words, "/home/") || strings.Contains(err.Words, "fatal") {
			t.Errorf("%q becomes %q", said, err.Words)
		}
	}
}

// The words of a program that cannot make a folder name the folder: not for a person.
func TestACloneThatFindsNoPlaceNamesNoFolder(t *testing.T) {
	r, state := bareRuntime(t)
	gitSays(t, `mkdir -p "$last/.git"; printf '[core]\n' > "$last/.git/config"`+"\n")
	dir := filepath.Join(state, "workspaces", "o-r")
	put(t, filepath.Join(dir, "mine.txt"), "work of a person\n")
	err := r.CloneRepository("", dir, "https://git.example.org/o/r.git", "", "", false)
	if err == nil || strings.Contains(err.Error(), state) || !strings.Contains(err.Error(), "other files already") {
		t.Errorf("a clone over files says: %v", err)
	}
	if got(t, filepath.Join(dir, "mine.txt")) != "work of a person\n" {
		t.Error("the file of the person is gone")
	}
}
