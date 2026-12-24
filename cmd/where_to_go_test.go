package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhereToGo(t *testing.T) {
	built, empty := t.TempDir(), t.TempDir()
	page := filepath.Join(built, "app", "index.html")
	if err := os.Mkdir(filepath.Dir(page), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(page, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	defer func(name string) { os.Args[0] = name }(os.Args[0])
	os.Args[0] = "/usr/local/bin/agenity"
	const address, build = "http://127.0.0.1:8080", "npm run build"
	commands := func(branch string) string {
		return "start Agenity with it:\n" +
			"  git clone " + branch + "https://github.com/agenity-org/agenity\n" +
			"  (cd agenity/web && npm ci && npm run build)\n" +
			"  agenity run --web-dir agenity/web/dist\n"
	}
	for name, c := range map[string]struct {
		listen, webDir, version string
		inside                  bool
		says, saysNot           []string
	}{
		"with the dashboard":    {"127.0.0.1:8080", built, "0.9.8", false, []string{address + "/app/"}, []string{build}},
		"on every address":      {"0.0.0.0:8080", built, "0.9.8", false, []string{address + "/app/"}, nil},
		"on every address, too": {":8080", built, "0.9.8", false, []string{address + "/app/"}, nil},
		"a program without it":  {"127.0.0.1:8080", "", "0.9.8", false, []string{"does not contain it", commands("--branch v0.9.8 ")}, []string{address}},
		"make build at a tag":   {"127.0.0.1:8080", "", "v0.9.8", false, []string{commands("--branch v0.9.8 ")}, nil},
		"after a tag":           {"127.0.0.1:8080", "", "v0.9.8-3-gc52b57e", false, []string{commands("")}, nil},
		"without tags":          {"127.0.0.1:8080", "", "c52b57e", false, []string{commands("")}, nil},
		"the image of main":     {"127.0.0.1:8080", "", "latest", false, []string{commands("")}, nil},
		"a build of a clone":    {"127.0.0.1:8080", "", "0.0.0-20261224-a1b4aa0+dirty", false, []string{commands("")}, []string{address}},
		"a folder without it":   {"127.0.0.1:8080", empty, "dev", false, []string{filepath.Join(empty, "app"), commands("")}, []string{address}},
		"a release":             {"127.0.0.1:8080", "", "0.9.8", true, []string{address + "/app/"}, []string{build}},
		"a wrong folder":        {"127.0.0.1:8080", empty, "0.9.8", true, []string{filepath.Join(empty, "app"), "without --web-dir"}, []string{address, build}},
		"nothing to connect to": {"", built, "0.9.8", false, []string{"--listen is empty"}, []string{"http"}},
	} {
		t.Run(name, func(t *testing.T) {
			defer func(v string) { Version = v }(Version)
			Version = c.version
			text := whereToGo(c.listen, c.webDir, c.inside)
			for _, want := range c.says {
				if !strings.Contains(text, want) {
					t.Errorf("it does not say %q: %s", want, text)
				}
			}
			for _, unwanted := range c.saysNot {
				if strings.Contains(text, unwanted) {
					t.Errorf("it says %q: %s", unwanted, text)
				}
			}
		})
	}
}
