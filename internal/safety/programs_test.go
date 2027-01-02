package safety

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// The version before goes when a new one is there, and another program whose name begins like this one stays. A connector can call one as it likes.
func TestTheVersionBeforeGoesAndNoOtherProgram(t *testing.T) {
	all := &Programs{Dir: t.TempDir(), From: t.TempDir()}
	brings := func(name, version string) string {
		t.Helper()
		text := name + " " + version
		if err := os.WriteFile(filepath.Join(all.From, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(text))
		at, err := all.Path(t.Context(), Program{Name: name, Version: version, Files: map[string][2]string{"linux/amd64": {name, hex.EncodeToString(sum[:])}}}, "linux", "amd64")
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	before, longer := brings("lift", "1.0.0"), brings("lift-more", "1.0.0")
	now := brings("lift", "2.0.0")
	for at, stays := range map[string]bool{before: false, longer: true, now: true} {
		if _, err := os.Stat(at); (err == nil) != stays {
			t.Errorf("%s is there: %v", at, err == nil)
		}
	}
}
