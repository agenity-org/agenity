package connectors

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/register"
)

// forgeFile is a Git service with an adapter.
const forgeFile = `version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: The code of the dale.
picture: sign.svg
release: 1.0.0
gives:
  - {kind: code, by: adapter, address: "{address}", service: {rights: to write, tokens: [DALE_TOKEN]}}
asks:
  - {id: dale, name: Dale account, fields: [{id: address, name: Address}, {id: key, name: Token, secret: true}]}
adapter: run
reaches: ["{address}"]
`

func dale(text string) Files {
	return Files{FileName: []byte(text), "sign.svg": []byte("<svg/>"), "run": []byte("#!/bin/bash\n")}
}

// onShelf adds the file of a Git service, and takes it off when the test is over.
func onShelf(t *testing.T, text string) *Shelf {
	t.Helper()
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Open(t.TempDir()); err != nil {
			t.Error(err)
		}
	})
	it, err := s.Read(dale(text), map[string]string{"address": "https://git.dale.example"}, nil)
	if err == nil {
		err = s.Yes(it, "a folder", "ada")
	}
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A Git service that only an adapter knows is one like the others as long as its connector is on, and no longer.
func TestAGitServiceOfAConnector(t *testing.T) {
	alone(t)
	s := onShelf(t, forgeFile)
	its, there := forge.Of("dale")
	if !there || its.Name != "Dale" || its.Service == nil || its.Way == nil || its.Mark == "" || its.Rights != "to write" {
		t.Fatalf("%v %+v", there, its)
	}
	if api := its.API("https://git.dale.example"); api == "" || its.API("https://elsewhere.example") != "" {
		t.Errorf("the address of its adapter is %q", api)
	}
	all, _ := s.Entries()
	if !slices.ContainsFunc(all.Git, func(g register.Git) bool {
		return g.Server == "dale" && g.Address == "https://git.dale.example" && g.Adapted
	}) {
		t.Errorf("its entry: %+v", all.Git)
	}
	if kinds := Forms(Code); slices.Contains(kinds, "dale") {
		t.Errorf("another file could name it as a form: %q", kinds)
	}
	it, _ := s.Get("dale")
	if kinds := it.GitKinds(); !slices.Equal(kinds, []forge.Kind{"dale"}) {
		t.Errorf("%q", kinds)
	}
	if git, others := it.GitServices(it.Asks[0].ID); others || len(git) != 1 {
		t.Errorf("%+v %v", git, others)
	}

	if err := s.Switch("dale", Code, "dale", false); err != nil {
		t.Fatal(err)
	}
	if _, there := forge.Of("dale"); there {
		t.Error("it is known while it is off")
	}
	if err := s.Switch("dale", Code, "dale", true); err != nil {
		t.Fatal(err)
	}
	if _, there := forge.Of("dale"); !there {
		t.Error("it is on, and nobody knows it")
	}
	if err := s.Remove("dale"); err != nil {
		t.Fatal(err)
	}
	if _, there := forge.Of("dale"); there {
		t.Error("it is gone, and known")
	}
}

// What a file says of its own service holds there. Nothing of it can count for another one, or for a variable that is there.
func TestWhatAFileOfAGitServiceCannotSay(t *testing.T) {
	alone(t)
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	const facts = "{rights: to write, tokens: [DALE_TOKEN]}"
	for what, c := range map[string][3]string{
		"a public server":             {facts, "{hosts: [example.com]}", "hosts is for a service that Agenity speaks with itself"},
		"how the account is sent":     {facts, "{scheme: token}", "scheme is for a service"},
		"how a token looks":           {facts, "{looks: 'x+'}", "looks is for a service"},
		"what runs there":             {facts, "{workflow: {at: .x/y.yml}}", "workflow is for a service"},
		"a variable of somebody else": {facts, "{tokens: [PATH]}", `"PATH" has to begin with DALE_`},
		"the entry of a project":      {facts, "{files: [src]}", `files: "src" is no entry of a repository that begins with a dot`},
		"a page elsewhere":            {facts, `{links: {change: "https://evil.example.com/{number}"}}`, "is no path. It begins with /"},
		"a page one folder up":        {facts, `{links: {change: "/../{number}"}}`, "is no path. It begins with /"},
		"an endless status":           {facts, "{words: 100000}", "words: 100000"},
		"a form beside its adapter":   {"kind: code,", "kind: code, form: gitea,", "gitea is one that Agenity speaks itself, without an adapter"},
		"the facts of another":        {"kind: code, by: adapter,", "kind: code, form: gitea,", "Agenity knows what is so at a gitea"},
		"the name of another":         {"kind: code,", "kind: code, id: gitea,", "the id gitea is that of a Git service which Agenity knows"},
		"no address":                  {`address: "{address}",`, "", "address"},
	} {
		if !strings.Contains(forgeFile, c[0]) {
			t.Fatalf("%s: the file has no %q", what, c[0])
		}
		_, err := s.Read(dale(strings.Replace(forgeFile, c[0], c[1], 1)), map[string]string{"address": "https://git.dale.example"}, nil)
		if err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%s: want %q, got %v", what, c[2], err)
		}
	}
}

// A service that somebody adds takes the place of none that is there.
func TestTwoGitServicesOfOneName(t *testing.T) {
	alone(t)
	onShelf(t, forgeFile)
	first, _ := forge.Of("dale")
	second := onShelf(t, strings.Replace(forgeFile, "name: Dale\n", "name: Valley\n", 1))
	if now, _ := forge.Of("dale"); now.Name != first.Name {
		t.Errorf("%s has taken the place of %s", now.Name, first.Name)
	}
	if wrong := second.Problems(); len(wrong) != 1 || !strings.Contains(wrong[0], "there is a Git service dale already") {
		t.Errorf("%q", wrong)
	}
}
