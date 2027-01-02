package main

import (
	"debug/buildinfo"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The text comes from what `go list` says, a program knows itself what is linked into it.
func TestTheNoticesNameEveryModuleOfTheProgram(t *testing.T) {
	t.Chdir("../..")
	bin := filepath.Join(t.TempDir(), "agenity")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	info, err := buildinfo.ReadFile(bin)
	if err != nil || len(info.Deps) == 0 {
		t.Fatalf("%v: %v", info, err)
	}
	parts, err := goModules()
	if err != nil {
		t.Fatal(err)
	}
	text, err := noticesOf(parts)
	if err != nil {
		t.Fatal(err)
	}
	if err := missing(info, text); err != nil {
		t.Error(err)
	}
	for _, want := range []string{"==== Go go1.", "Copyright 2009 The Go Authors"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in the text", want)
		}
	}
	one := (part{name: info.Deps[0].Path, version: info.Deps[0].Version}).title()
	if err := missing(info, strings.Replace(text, one, "", 1)); err == nil || !strings.Contains(err.Error(), info.Deps[0].Path) {
		t.Errorf("%s is gone from the text: %v", info.Deps[0].Path, err)
	}
	if err := check(bin); err == nil || !strings.Contains(err.Error(), "tag dashboard") {
		t.Errorf("a program without the dashboard: %v", err)
	}
}

func TestAPackageOfThePageNeedsALicenceText(t *testing.T) {
	for name, c := range map[string]struct {
		files       map[string]string
		says, fails string
	}{
		"a licence and a notice": {files: map[string]string{"LICENSE.md": "the terms\n", "NOTICE": "the names", "license.js": "code"},
			says: "\n==== @a/b 1.2.3\n\n-- LICENSE.md\n\nthe terms\n\n-- NOTICE\n\nthe names\n"},
		"no text":          {fails: "@a/b 1.2.3 has no licence text"},
		"only a notice":    {files: map[string]string{"NOTICE": "the names"}, fails: "@a/b 1.2.3 has no licence text"},
		"an empty licence": {files: map[string]string{"LICENSE": "\n"}, fails: "@a/b 1.2.3 has no licence text"},
	} {
		t.Run(name, func(t *testing.T) {
			modules := t.TempDir()
			folder := filepath.Join(modules, "x/node_modules/@a/b")
			if err := os.MkdirAll(folder, 0o700); err != nil {
				t.Fatal(err)
			}
			files := map[string]string{"package.json": `{"name": "@a/b", "version": "1.2.3"}`, "../../../../packages-in-the-page.json": `["x/node_modules/@a/b"]`}
			for _, builder := range []string{"astro", "vite"} {
				if err := os.Mkdir(filepath.Join(modules, builder), 0o700); err != nil {
					t.Fatal(err)
				}
				files["../../../../"+builder+"/package.json"] = `{"name": "` + builder + `", "version": "4.5.6"}`
				files["../../../../"+builder+"/LICENSE"] = "its terms"
			}
			for file, text := range c.files {
				files[file] = text
			}
			for file, text := range files {
				if err := os.WriteFile(filepath.Join(folder, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			parts, err := npmPackages(modules)
			if err != nil {
				t.Fatal(err)
			}
			text, err := noticesOf(parts)
			if c.fails != "" {
				if err == nil || !strings.Contains(err.Error(), c.fails) {
					t.Errorf("%v: %s", err, text)
				}
				return
			}
			if err != nil || !strings.HasSuffix(text, c.says) || strings.Contains(text, "code") {
				t.Errorf("%v: %q", err, text)
			}
			for _, builder := range []string{"astro", "vite"} { // they add code that is in no file
				if !strings.Contains(text, "==== "+builder+" 4.5.6\n\n-- LICENSE\n\nits terms\n") {
					t.Errorf("no licence of %s: %q", builder, text)
				}
			}
		})
	}
}

func TestAToolBringsItsLicences(t *testing.T) {
	folder := t.TempDir()
	licences := filepath.Join(folder, "reader", "licences")
	if err := os.MkdirAll(licences, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(licences, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("LICENSE.reader.txt", "You may use it.")
	if _, err := partsOfTools(folder); err == nil {
		t.Error("licences without a word about what they are for")
	}
	write("ABOUT", "Reader 1.2, with its models\n")
	parts, err := partsOfTools(folder)
	if err != nil {
		t.Fatal(err)
	}
	text, err := noticesOf(parts)
	if err != nil || !strings.Contains(text, "==== Reader 1.2, with its models\n\n-- LICENSE.reader.txt\n\nYou may use it.\n") {
		t.Errorf("%q, %v", text, err)
	}
}

func TestADashboardWithoutItsListStopsTheBuild(t *testing.T) {
	modules := t.TempDir()
	if _, err := npmPackages(modules); err == nil || !strings.Contains(err.Error(), "npm run build") {
		t.Errorf("no list: %v", err)
	}
	if err := os.WriteFile(filepath.Join(modules, "packages-in-the-page.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := npmPackages(modules); err == nil || !strings.Contains(err.Error(), "listed no package") {
		t.Errorf("an empty list: %v", err)
	}
}
