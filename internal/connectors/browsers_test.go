package connectors

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/builtin"
)

const (
	hillsBrowser = `{kind: browser, has: Kestrel, version: [{files: [hills.lock], words: 'hills (\d+)'}], from: ["https://get.hills.example.com/"]}`
	here1        = `has: Kestrel`
	here2        = `version: [{files: [hills.lock], words: 'hills (\d+)'}]`
	here3        = `from: ["https://get.hills.example.com/"]`
)

// A tool that has browsers in a form of its own needs a folder with an adapter, and no line in the program.
func TestABrowserIsNamedThroughAnAdapter(t *testing.T) {
	alone(t)
	f := hills(hillsBrowser, adapted)
	f["run"] = []byte(`#!/bin/bash
asked=$(cat)
if [ "$PATH_INFO" != /files ] || [ "$AGENITY_ACCOUNT" != s3cret ]; then printf 'Status: 404\n\n'; exit; fi
version=$(grep -o '"version":"[0-9]*"' <<< "$asked" | tr -dc 0-9)
processor=$(grep -o 'a[mr][dm]64' <<< "$asked")
printf 'Content-Type: application/json\n\n{"files":[{"folder":"kestrel-%s","from":["https://get.hills.example.com/%s/%s.zip"]}]}' "$version" "${version:-newest}" "$processor"
`)
	s, _ := added(t, f, map[string]string{"hills.account": "s3cret"})
	s.Boxes(&stage{t: t})
	c := s.Browsers("hills")
	if c.Why != "" || c.By.ID != "hills" || c.By.Name != "Hills" || c.By.Mark == "" || c.By.Called("5") != "Kestrel for Hills 5" {
		t.Fatalf("%+v", c)
	}
	files, err := c.By.Tool.Files(t.Context(), nil, "5", "arm64")
	if err != nil || len(files) != 1 || files[0].Folder != "kestrel-5" || !slices.Equal(files[0].From, []string{"https://get.hills.example.com/5/arm64.zip"}) || c.By.Usable(files) != nil {
		t.Errorf("%+v %v", files, err)
	}
	it, _ := s.Get("hills")
	if says, err := s.tryBrowser(t.Context(), it, it.Gives[0]); err != nil || says != "It names 1 file for its newest Kestrel." {
		t.Errorf("%q %v", says, err)
	}
}

// Whoever was chosen has the browsers, and the others are named beside: the tests of a project can be made for one of them.
func TestWhoHasTheBrowsers(t *testing.T) {
	alone(t)
	s, _ := added(t, hills(hillsBrowser[:len(hillsBrowser)-1]+`, address: "https://hills.example.com"}`, ""), nil)
	knows := func(name, text string) func(browsers.Known) string {
		return func(k browsers.Known) string { return k.Wanted(name, []byte(text)) }
	}
	c := s.Browsers("hills")
	if by, version, why := c.Wants(knows("hills.lock", "hills 5")); by.ID != "hills" || by.Tool == nil || version != "5" || why != "" {
		t.Errorf("%+v %q %q", by, version, why)
	}
	if len(c.Others) != len(browsers.Built.IDs()) || slices.ContainsFunc(c.Others, func(by browsers.By) bool { return by.ID == "hills" }) {
		t.Errorf("beside it: %+v", c.Others)
	}
	usual := s.Browsers("")
	want := "nothing is set up for it"
	if usual.Why == "" {
		want = usual.By.Name + " was chosen for the browsers, and the project needs one of Hills"
	}
	for chosen, want := range map[string]string{"": want, builtin.Nobody: "it is switched off", "moor": "what was chosen for it is not there any more"} {
		if by, version, why := s.Browsers(chosen).Wants(knows("hills.lock", "hills 5")); by.ID != "hills" || version != "5" || why != want {
			t.Errorf("with %q: %+v %q %q, want %q", chosen, by, version, why, want)
		}
	}
	if by, version, why := c.Wants(knows("moor.lock", "moor 5")); by.ID != "" || version != "" || why != "" {
		t.Errorf("a project without such tests: %+v %q %q", by, version, why)
	}
}

// Where the files lie a person can type, for a copy of their own. Without it nobody has the browsers, and the other ones are there.
func TestTheBrowsersComeFromAMirror(t *testing.T) {
	alone(t)
	f := hills(strings.Replace(hillsBrowser[:len(hillsBrowser)-1], "https://get.hills.example.com/", "{mirror}/kestrel/", 1)+`, address: "https://hills.example.com"}`,
		"asks: [{id: account, name: Hills account, fields: [{id: mirror, name: Mirror}]}]\n")
	for typed, want := range map[string]string{"": "the address of Hills is missing", "https://files.example.org/": ""} {
		s := &Shelf{}
		if err := s.Open(t.TempDir()); err != nil {
			t.Fatal(err)
		}
		it, err := s.Read(f, map[string]string{"mirror": typed}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Yes(it, "hills.zip", "anna"); err != nil {
			t.Fatal(err)
		}
		c := s.Browsers("hills")
		if c.Why != want || want == "" && !slices.Equal(c.By.From, []string{"https://files.example.org/kestrel/"}) {
			t.Errorf("%q: %+v", typed, c)
		}
	}
}

// What an author gets wrong is said, and nobody gets a variable that decides how a program runs.
func TestWhatABrowserOfAPersonMayNotSay(t *testing.T) {
	alone(t)
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	reads := func(gives string) error {
		_, err := s.Read(hills("{kind: browser, address: \"https://hills.example.com\", "+gives+"}", ""), nil, nil)
		return err
	}
	all := strings.Join([]string{here1, here2, here3}, ", ")
	if err := reads(all + `, sets: {HILLS_AT: "{folder}/x"}, lacks: {browser: none}, others: {Plover: no plover}, libraries: hills libraries`); err != nil {
		t.Fatal(err)
	}
	for gives, why := range map[string]string{
		here2 + ", " + here3: "has: want the name",
		here1 + ", " + here3: "version: want 1 to",
		here1 + ", " + here2: "from: want 1 to",
		strings.Replace(all, "hills.lock", "../hills.lock", 1):                       "is no name of a file",
		strings.Replace(all, `(\d+)`, `\d+`, 1):                                      "one group",
		strings.Replace(all, `(\d+)`, `(\d+`, 1):                                     "no regular expression",
		strings.Replace(all, "example.com/\"", "example.com/a\"", 1):                 "want the folder below which",
		strings.Replace(all, "https://get.hills.example.com/", "{mirror}/", 1):       "{mirror} is no field",
		strings.Replace(all, "example.com/\"", "example.com/../\"", 1):               "want the folder below which",
		all + `, sets: {LD_PRELOAD: "{folder}/x.so"}`:                                "LD_PRELOAD",
		all + `, sets: {PATH: "{folder}"}`:                                           "PATH",
		all + `, sets: {NODE_OPTIONS: "--require x"}`:                                "NODE_OPTIONS",
		all + `, sets: {AGENITY_X: "1"}`:                                             "AGENITY_X",
		all + `, sets: {HILLS_AT: "{home}"}`:                                         "{home}",
		all + `, lacks: {browser: "("}`:                                              "no regular expression",
		all + `, others: {Plover: ""}`:                                               "others",
		all + ", libraries: \"a `b`\"":                                               "libraries",
		all + `, form: image`:                                                        "image",
		strings.Replace(all, here1, "has: "+strings.Repeat("K", 41), 1):              "has",
		strings.Replace(all, `'hills (\d+)'`, `'`+strings.Repeat("(a)", 200)+`'`, 1): "words",
	} {
		if err := reads(gives); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s\n  says %v, want %q", gives, err, why)
		}
	}
	// A tool and nobody: see Doer.
	if c := s.Browsers(builtin.Nobody); c.Why != "it is switched off" || c.By.ID != "" {
		t.Errorf("with nobody: %+v", c)
	}
}
