package connectors

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/kits"
)

// A language that nobody knew. The rest of it is in internal/kits.
const hillsTongue = `{kind: kit, part: tongue, says: Tongue, projects: [tongue.toml], endings: [.tng], hosts: [packs.tongue.example],
     commands: {check: {run: [tongue test]}}, reports: [{file: out.xml, form: junit}]}`

func nobodyChose(string) string { return "" }

// A file with commands is a language of its own as soon as somebody has added it, and no line of the program knows it.
func TestALanguageThatNobodyKnew(t *testing.T) {
	alone(t)
	s, _ := added(t, hills(hillsTongue, ""), nil)
	it, g, err := s.Doer("kit/tongue", "")
	if err != nil || it.ID != "hills" || g.Form != FormCommands || g.By != "" {
		t.Fatalf("%+v %+v %v", it.ID, g.head, err)
	}
	all := s.Kits(nobodyChose)
	k := all.For("tongue")
	if k == nil || !slices.Contains(all.Hosts(), "packs.tongue.example") || !slices.Contains(PartsOf(Kit), kits.Starts) {
		t.Fatalf("it is not there: %+v", all)
	}
	if f := s.Try(t.Context(), it, nil)[0]; f.Came != Untried || !strings.Contains(f.Says, "tongue") {
		t.Errorf("to try it says %+v", f)
	}
	// Nobody does it: then the rest goes on without it, as it does when it is switched off or away.
	for _, chosen := range []string{builtin.Nobody, builtin.Gone} {
		without := s.Kits(func(job string) string { return map[string]string{"kit/tongue": chosen}[job] })
		if without.For("tongue") != nil || len(without.Kits) != len(all.Kits)-1 {
			t.Errorf("%s: %d kits of %d", chosen, len(without.Kits), len(all.Kits))
		}
	}
	if err := s.Switch("hills", Kit, g.ID, false); err != nil {
		t.Fatal(err)
	}
	if s.Kits(nobodyChose).For("tongue") != nil {
		t.Error("it is switched off, and there")
	}
}

// For a language that the image knows, somebody's own does it only when somebody chooses it or the one of the image is off.
func TestTheLanguageOfTheImageGoesFirst(t *testing.T) {
	alone(t)
	known := kits.All().Known()
	if len(known) == 0 {
		t.Skip("no language is part of this image")
	}
	part := known[0].Part
	f := hills(strings.Replace(hillsTongue, "part: tongue", "part: "+part, 1), "")
	f[FileName] = []byte(strings.Replace(string(f[FileName]), "name: Hills", "name: A hill", 1)) // before all others
	s, _ := added(t, f, nil)
	ours := s.Kits(nobodyChose).For(part)
	if ours != known[0] {
		t.Errorf("without a choice it is %+v", ours)
	}
	if k := s.Kits(func(string) string { return "hills" }).For(part); k == nil || k.Own == nil {
		t.Errorf("the chosen one is %+v", k)
	}
	it, g, err := s.Doer(Kit+"/"+part, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Switch(it.ID, Kit, g.ID, false); err != nil {
		t.Fatal(err)
	}
	if k := s.Kits(nobodyChose).For(part); k == nil || k.Own == nil {
		t.Errorf("the other one is %+v", k)
	}
}

const ownForm = "reports: [{file: out.tng, form: own, tool: tester}]"

// A report in a form of its own is read by the service of its connector.
func TestAServiceReadsAReport(t *testing.T) {
	alone(t)
	says := `{"tests":{"run":3,"red":1,"skipped":2},"found":{"tidy":4},"first":"a.tng:3: no\nmore"}`
	at := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var asked map[string]string
		if err := json.NewDecoder(r.Body).Decode(&asked); err != nil || r.Method+" "+r.URL.Path != "POST /read" || asked["part"] != "tongue" || asked["file"] != "out.tng" {
			t.Errorf("%s %s %v %v", r.Method, r.URL.Path, asked, err)
		}
		_, _ = fmt.Fprint(w, says)
	}))
	defer at.Close()
	text := strings.Replace(hillsTongue, "reports: [{file: out.xml, form: junit}]", ownForm+", form: json, address: \""+at.URL+"\"", 1)
	s, _ := added(t, hills(text, ""), nil)
	k := s.Kits(nobodyChose).For("tongue")
	if k == nil || len(k.Results) != 1 {
		t.Fatalf("%+v", k)
	}
	went, err := k.Results[0].Read(t.Context(), []byte("3 1 2"))
	if err != nil || went.Tests.Run != 3 || went.Tests.Red != 1 || went.Tests.Skipped != 2 || went.Tests.Tools[0] != "tester" || went.Found["tidy"] != 4 || went.First != "a.tng:3: no" {
		t.Errorf("%+v %v", went, err)
	}
	it, _ := s.Get("hills")
	if f := s.Try(t.Context(), it, nil)[0]; f.Came != Works {
		t.Errorf("to try it says %+v", f)
	}
	for _, says = range []string{`{}`, `fine`, `{"tests":{"run":1,"red":2}}`} {
		if _, err := k.Results[0].Read(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "Hills answers something that Agenity does not understand") {
			t.Errorf("%s: %v", says, err)
		}
	}
}

// Or by the adapter of its folder.
func TestAnAdapterReadsAReport(t *testing.T) {
	alone(t)
	f := hills(strings.Replace(hillsTongue, "reports: [{file: out.xml, form: junit}]", ownForm+", form: json", 1), adapted)
	f["run"] = []byte(`#!/bin/bash
printf 'Content-Type: application/json\n\n'
asked=$(cat)
[ "$PATH_INFO" = /read ] && grep -q '"text":"two fine"' <<< "$asked" && printf '{"tests":{"run":2,"red":0,"skipped":0}}'
`)
	s, _ := added(t, f, map[string]string{"hills.account": "s3cret"})
	s.Boxes(&stage{t: t})
	went, err := s.Kits(nobodyChose).For("tongue").Results[0].Read(context.Background(), []byte("two fine"))
	if err != nil || went.Tests == nil || went.Tests.Run != 2 {
		t.Errorf("%+v %v", went, err)
	}
}

// What a file says of a language fits its form, and nobody writes into it what only the image can do.
func TestWhatAFileCannotSayOfALanguage(t *testing.T) {
	alone(t)
	for name, c := range map[string]struct{ gives, want string }{
		"no part":                      {"{kind: kit}", "want the language in small letters"},
		"two words":                    {strings.Replace(hillsTongue, "part: tongue", "part: my tongue", 1), "want the language in small letters"},
		"who runs the commands":        {strings.Replace(hillsTongue, "part: tongue", "part: "+kits.Starts, 1), "is part of Agenity. A file says how it is for a language"},
		"of the image":                 {"{kind: kit, part: tongue, form: image}", "no tool hills is part of Agenity"},
		"of the image, with more":      {strings.Replace(hillsTongue, "part: tongue", "part: tongue, form: image", 1), "only the part stands here"},
		"an address that nobody calls": {strings.Replace(hillsTongue, "part: tongue", "part: tongue, address: \"https://a.example.com\"", 1), "nobody is called"},
		"a form that nobody reads":     {strings.Replace(hillsTongue, "form: junit", "form: own", 1), "the form of the service is json"},
		"a service for nothing":        {strings.Replace(hillsTongue, "part: tongue", "part: tongue, form: json, address: \"https://a.example.com\"", 1), "there is nothing to ask"},
		"a host with a star":           {strings.Replace(hillsTongue, "packs.tongue.example", "\"*.tongue.example\"", 1), "no name of a host on the internet"},
		"no project":                   {"{kind: kit, part: tongue}", "projects: none is there"},
	} {
		if _, err := (&Shelf{}).Read(hills(c.gives, ""), nil, nil); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

// The language in docs/PLUGINS.md is a connector as it stands there, and so it says each thing of which the page speaks.
func TestTheLanguageOnThePage(t *testing.T) {
	b, err := os.ReadFile("../../docs/PLUGINS.md")
	if err != nil {
		t.Fatal(err)
	}
	_, text, _ := strings.Cut(string(b), "\n## A language of your own\n")
	_, text, _ = strings.Cut(text, "```yml\n")
	text, _, _ = strings.Cut(text, "```")
	c, err := Parse([]byte(text))
	if err != nil || len(c.Gives) != 1 || c.Gives[0].Kit == nil {
		t.Fatalf("%v %+v", err, c)
	}
	if g := c.Gives[0].Kit; g.Part != "elixir" || len(g.Hosts) != 2 || len(g.Commands) != 3 || len(g.Reports) != 1 || len(g.Tools) != 2 {
		t.Errorf("%+v", g)
	}
}
