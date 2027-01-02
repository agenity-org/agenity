package connectors

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/codemap"
)

// A tool that draws a map in a form of its own needs a folder with an adapter, and no line in the program.
func TestAMapIsDrawnThroughAnAdapter(t *testing.T) {
	alone(t)
	f := hills("{kind: map}", adapted)
	f["run"] = []byte(`#!/bin/bash
printf 'Content-Type: application/json\n\n'
asked=$(cat)
case "$PATH_INFO" in
/draw) printf '{"lines":"%s"}' "$(grep -o 'main.go' <<< "$asked" | wc -l)" ;;
/explain) grep -q '"lines":"1"' <<< "$asked" && grep -q '"node":"here"' <<< "$asked" && printf '{"text":"one line, for %s"}' "$AGENITY_ACCOUNT" ;;
/path) printf '{"text":"from there to here"}' ;;
esac
`)
	s, _ := added(t, f, map[string]string{"hills.account": "s3cret"})
	s.Boxes(&stage{t: t})
	is, err := s.Mapper("hills")
	if err != nil || is.ID != "hills" || is.Name != "Hills" {
		t.Fatalf("%+v %v", is, err)
	}
	source, file := t.TempDir(), filepath.Join(t.TempDir(), "map")
	if err := os.WriteFile(filepath.Join(source, "main.go"), []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := is.Tool.Draw(t.Context(), codemap.Drawing{Source: source, Map: file}); err != nil {
		t.Fatal(err)
	}
	if says, err := is.Tool.Explain(t.Context(), file, "here"); err != nil || says != "one line, for s3cret" {
		t.Errorf("%q %v", says, err)
	}
	if says, err := is.Tool.Path(t.Context(), file, "there", "here"); err != nil || says != "from there to here" {
		t.Errorf("%q %v", says, err)
	}
}

// Who does a job is what was chosen, and else the tool of the image. Nobody does it where that is switched off, was taken away or never was.
func TestWhoDoesAJob(t *testing.T) {
	alone(t)
	s, _ := added(t, hills("{kind: map, address: \"https://hills.example.com\"}", ""), nil)
	here := codemap.Built.IDs()
	who := func(chosen string) string {
		it, _, err := s.Doer(Map, chosen)
		if err != nil {
			return err.Error()
		}
		return it.ID
	}
	want := "nothing is set up for it"
	if i := slices.IndexFunc(s.CanDo(Map), func(it Item) bool { return slices.Contains(here, it.ID) }); i >= 0 {
		want = s.CanDo(Map)[i].ID
	}
	for chosen, want := range map[string]string{
		"": want, "hills": "hills", builtin.Nobody: "it is switched off", builtin.Gone: "what was chosen for it is not there any more", "moor": "what was chosen for it is not there any more",
	} {
		if is := who(chosen); is != want {
			t.Errorf("with %q it is %q, want %q", chosen, is, want)
		}
	}
	if err := s.Switch("hills", Map, "hills", false); err != nil {
		t.Fatal(err)
	}
	if is := who("hills"); is != "Hills is switched off" {
		t.Errorf("one that is switched off: %q", is)
	}
	if !OneDoes(Map) || OneDoes(Tools) {
		t.Error("one tool at a time draws the map, and there can be many with tools")
	}
}

// What a person adds does not run in Agenity itself, and hides nothing of the work of an agent.
func TestAMapOfAPersonIsNoPartOfAgenity(t *testing.T) {
	alone(t)
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for gives, why := range map[string]string{
		"{kind: map, form: image}":                                                "image",
		"{kind: map, address: \"https://hills.example.com\", leaves: [src]}":       "leaves",
		"{kind: map, address: \"https://hills.example.com\", leaves: [\"../up\"]}": "leaves",
	} {
		if _, err := s.Read(hills(gives, ""), nil, nil); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", gives, err)
		}
	}
}
