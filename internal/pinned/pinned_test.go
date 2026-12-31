package pinned

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func file(name, content, from string) File {
	sum := sha256.Sum256([]byte(content))
	return File{Name: name, Size: int64(len(content)), Sum: hex.EncodeToString(sum[:]), From: from}
}

func TestOnlyTheRightFileIsTaken(t *testing.T) {
	served, asked := "the model", 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		_, _ = w.Write([]byte(served))
	}))
	defer server.Close()
	from := func(f File) string { return f.From }
	files := []File{file("model", "the model", server.URL)}
	dir := filepath.Join(t.TempDir(), "new")
	came := int64(0)
	if err := Fetch(t.Context(), files, dir, from, func(n int64) { came = n }); err != nil || !Here(files, dir) || came != Size(files) {
		t.Fatalf("%v, %d of %d", err, came, Size(files))
	}
	is, err := files[0].Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(is); err != nil || string(b) != "the model" {
		t.Errorf("%q, %v", b, err)
	}
	_ = is.Close()
	if err := Fetch(t.Context(), files, dir, from, func(int64) {}); err != nil || asked != 1 {
		t.Errorf("what is here is fetched again: %d times, %v", asked, err)
	}

	// Somebody has changed it, and nobody has the right one.
	if err := os.WriteFile(filepath.Join(dir, "model"), []byte("the m0del"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := files[0].Open(dir); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("a changed file is opened: %v", err)
	}
	served = "the m0del"
	if err := Fetch(t.Context(), files, dir, from, func(int64) {}); err == nil {
		t.Error("another file was taken")
	}
	if err := Fetch(t.Context(), files, dir, func(File) string { return "" }, func(int64) {}); err == nil {
		t.Error("a changed file stays, because there is no address")
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("parts are left: %v", left)
	}
}
