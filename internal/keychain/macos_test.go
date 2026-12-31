package keychain

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every program of a computer can read the line of a command that runs. So a secret goes to the keyring of macOS over
// the standard input, and what it says to have kept is read again: a command that it reads there fails without an exit code.
func TestASecretStandsInNoCommandLine(t *testing.T) {
	dir := t.TempDir()
	// It does what "security" does with these commands, and notes how it was called.
	fake := `#!/bin/sh
cd ` + dir + `
echo "$*" >> called
if [ "$1" = -i ]; then
  read -r line; eval "set -- $line"
  [ -f full ] && { echo "security: there is no room" >&2; exit 0; }
  [ "$1 $2 $3 $4 $5 $7" = "add-generic-password -U -a chepherd -s -w" ] || exit 1
  printf '%s' "$8" > "kept.$6"; exit 0
fi
[ "$2 $3 $4" = "-a chepherd -s" ] || exit 1
[ -f "kept.$5" ] || { echo "security: The specified item could not be found in the keychain." >&2; exit 44; }
case $1 in find-generic-password) cat "kept.$5"; echo;; delete-generic-password) rm "kept.$5";; esac
`
	if err := os.WriteFile(filepath.Join(dir, "security"), []byte(fake), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	b := newMacOSBackend()
	if _, err := b.Get("own"); !errors.Is(err, ErrNotFound) {
		t.Errorf("nothing is there: %v", err)
	}
	for _, secret := range []string{"5ec4e7", `with "marks" and \ and 'these' and a blank`} {
		if err := b.Set("own", secret); err != nil {
			t.Fatal(err)
		}
		if got, err := b.Get("own"); got != secret || err != nil {
			t.Errorf("kept %q as %q, %v", secret, got, err)
		}
	}
	called, err := os.ReadFile(filepath.Join(dir, "called"))
	if err != nil || strings.Contains(string(called), "5ec4e7") || strings.Contains(string(called), "marks") {
		t.Errorf("every program could read it: %s, %v", called, err)
	}
	for _, secret := range []string{"two\nlines", strings.Repeat("x", 5000)} {
		if err := b.Set("own", secret); err == nil {
			t.Errorf("%d letters cannot go in whole, and nobody hears of it", len(secret))
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "full"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := b.Set("own", "an0ther"); err == nil || strings.Contains(err.Error(), "an0ther") || !strings.Contains(err.Error(), "no room") {
		t.Errorf("it was not kept: %v", err)
	}
	if err := b.Delete("own"); err != nil {
		t.Error(err)
	}
	if err := b.Delete("own"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
}
