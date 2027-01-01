package connectors

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The program knows kinds of service and never a name (docs/adr/0077). This test reads all sources and is red for the name
// of a provider outside of its folder in connectors/. What was there before this rule is in testdata/names-left.txt, by
// provider and file. That list only gets shorter: a file that lost the name has to lose its line, and no line comes in.

// noPlace are the providers that stand nowhere any more, each with how it is written within a word. checkAgent is none.
var noPlace = map[string]string{"openova": "Open[oO]va", "iogrid": "I[oO][gG][rR]id", "kagent": "Kagent"}

// notRead are no sources: what comes from others, tests, and the texts about the program.
var notRead = regexp.MustCompile(`^(\.git|docs|connectors|web/(tests|dist|node_modules|test-results)|mobile/(app/(tests|node_modules)|core/target)|internal/safety/rules|internal/ocr/engine/target|relay/(\.git|bin)|build)/|(^|/)(node_modules|testdata|target|\.venv|Pods)/|_test\.go$|test/[^/]+\.go$|(^|/)(CHANGELOG|LICENSE[^/]*|README|UAT_MESH_GOLIVE)(\.md)?$|(\.lock|-lock\.json|/go\.sum|^go\.sum|/go\.mod|^go\.mod)$|^(zz|KEEP)`)

// noName are words that have the name of a provider in them and mean no provider: addresses of packages, the two open
// forms of models, and headers that belong to them.
var noName = regexp.MustCompile(`(?i)github\.com/[\w.-]+/|ghcr\.io/[\w.-]+/|openai-(chat|responses|speech)|openai-compatible|openai (chat|speech|form)|anthropic-(messages|version|beta)`)

func namesIn(root string) (map[string]int, error) {
	names := map[string]*regexp.Regexp{}
	dirs, err := os.ReadDir(filepath.Join(root, "connectors"))
	if err != nil {
		return nil, err
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		pattern := `(?i)\b` + d.Name() + `(\b|_)`
		if within := noPlace[d.Name()]; within != "" {
			pattern = `(?i:(^|[^a-z])` + d.Name() + `)|[a-z]` + within
		}
		names[d.Name()] = regexp.MustCompile(pattern)
	}
	found := map[string]int{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && notRead.MatchString(rel+"/") {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || notRead.MatchString(rel) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 { // no text
			return nil
		}
		b = noName.ReplaceAll(append([]byte(path.Base(rel)+"\n"), b...), []byte(" "))
		for name, is := range names {
			if at := is.FindIndex(b); at != nil { // the first line here is the name of the file, and counts as 0
				found[name+" "+rel] = bytes.Count(b[:at[1]], []byte("\n"))
			}
		}
		return nil
	})
	return found, err
}

func TestNoProviderHasANameInTheProgram(t *testing.T) {
	root := filepath.Join("..", "..")
	found, err := namesIn(root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("testdata/names-left.txt")
	if err != nil {
		t.Fatal(err)
	}
	left := map[string]bool{}
	for line := range strings.Lines(string(b)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			left[line] = true
		}
	}
	for _, one := range slices.Sorted(maps.Keys(found)) {
		name, file, _ := strings.Cut(one, " ")
		if noPlace[name] != "" || !left[one] {
			t.Errorf("%s:%d names %s. A provider has its name only in connectors/%s: speak of the kind of service here, and ask internal/connectors for what differs", file, found[one], name, name)
		}
	}
	for _, one := range slices.Sorted(maps.Keys(left)) {
		if _, still := found[one]; !still {
			t.Errorf("testdata/names-left.txt: %q is not true any more. Take the line out", one)
		}
	}
}

// The test itself can be wrong, so it has one.
func TestTheNamesAreFound(t *testing.T) {
	root := t.TempDir()
	for file, text := range map[string]string{
		"connectors/iogrid/connector.yaml":  "id: iogrid",
		"connectors/kagent/connector.yaml":  "id: kagent",
		"connectors/github/connector.yaml":  "id: github",
		"internal/a/a.go":                   "package a\n\nimport \"github.com/somebody/iolib\"\n\nfunc checkAgent() {}\n",
		"internal/a/b.go":                   "package a\n\n// goes to ioGrid\n",
		"internal/a/iogrid_way.go":          "package a\n",
		"internal/a/b_test.go":              "package a // kagent",
		"internal/a/kagent_x/testdata/a.md": "kagent",
		"web/src/x.svelte":                  "<a href=\"https://github.com\">x</a>",
		"web/src/y.js":                      "onpickagent, defaultIOGrid",
		"CHANGELOG.md":                      "kagent",
	} {
		p := filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	found, err := namesIn(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"github web/src/x.svelte", "iogrid internal/a/b.go", "iogrid internal/a/iogrid_way.go", "iogrid web/src/y.js"}
	if got := slices.Sorted(maps.Keys(found)); !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
	if line := found["iogrid internal/a/b.go"]; line != 3 {
		t.Errorf("the line is %d, want 3", line)
	}
}
