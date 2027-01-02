package blink

import (
	"testing"

	"github.com/agenity-org/agenity/internal/stores"
)

func TestWhereTheModelComesFrom(t *testing.T) {
	t.Setenv("CHEPHERD_MEANING_FILES", "")
	w := stores.With{Folder: t.TempDir(), From: func(file string) string { return "https://releases.example.com/" + file }}
	m := from(w)
	if m.from == nil || m.from(Files[0]) != "https://releases.example.com/"+Files[0].Name {
		t.Errorf("on a computer of somebody: %+v", m)
	}
	t.Setenv("CHEPHERD_MEANING_FILES", "/app/meaning-files")
	if m = from(w); m.dir != "/app/meaning-files" || m.from != nil {
		t.Errorf("an installation fetches a model: %+v", m)
	}
	m = &late{dir: t.TempDir()}
	if _, err := m.Of(t.Context(), []string{"flour"}); err == nil || m.comes {
		t.Errorf("a model that is not there says something, or is fetched: %v", err)
	}
	if err := m.Close(); err != nil {
		t.Error(err)
	}
	if _, err := m.Of(t.Context(), []string{"flour"}); err != errEnded {
		t.Errorf("after its end: %v", err)
	}
}
