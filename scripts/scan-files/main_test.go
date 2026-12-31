package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/ocr"
)

func TestOnlyTheNamedFilesGoIntoARelease(t *testing.T) {
	are := ocr.Files
	t.Cleanup(func() { ocr.Files = are })
	served := "a model"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(served)) }))
	defer server.Close()
	sum := func(s string) string { b := sha256.Sum256([]byte(s)); return hex.EncodeToString(b[:]) }
	ocr.Files = []ocr.File{{Name: "engine", Size: 10, Sum: sum("the engine")}, {Name: "model", Size: 7, Sum: sum("a model"), From: server.URL}}
	at := func(name, content string) string {
		file := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}

	to := filepath.Join(t.TempDir(), "files")
	if err := run([]string{at("built", "the engine"), to}); err != nil || !ocr.Here(to) {
		t.Errorf("%v, here: %v", err, ocr.Here(to))
	}
	if err := run([]string{at("built", "an engine!"), t.TempDir()}); err == nil || !strings.Contains(err.Error(), sum("an engine!")) {
		t.Errorf("another engine: %v", err)
	}
	served = "a mode1"
	if err := run([]string{at("built", "the engine"), t.TempDir()}); err == nil {
		t.Error("another model went into the release")
	}
	for _, wrong := range [][]string{nil, {"", to}, {at("built", "the engine")}} {
		if err := run(wrong); err == nil {
			t.Errorf("%q made a release", wrong)
		}
	}
}
