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
//
// A few places mean one provider and no kind of service: how this project itself is built, or the one Git server that comes
// with Agenity. They stand in testdata/names-kept.txt, each with its reason.

// noPlace are the providers that stand nowhere any more, each with how it is written within a word. checkAgent is none.
var noPlace = map[string]string{"openova": "Open[oO]va", "iogrid": "I[oO][gG][rR]id", "kagent": "Kagent"}

// alsoCalled are the providers whose services have names of their own.
var alsoCalled = map[string]string{"microsoft": `onedrive|sharepoint`}

// notRead are no sources: what comes from others, tests, the texts about the program, and the table of numbers, which is
// written from the names of the folders.
var notRead = regexp.MustCompile(`^(\.git|docs|connectors|web/(tests|dist|node_modules|test-results)|mobile/(app/(tests|node_modules)|core/target)|relay/(\.git|bin)|build)/|^internal/limits/technical\.tsv$|(^|/)(node_modules|testdata|target|\.venv|Pods)/|_test\.go$|test/[^/]+\.go$|(^|/)(CHANGELOG|LICENSE[^/]*|README|UAT_MESH_GOLIVE)(\.md)?$|(\.lock|-lock\.json|/go\.sum|^go\.sum|/go\.mod|^go\.mod)$|^(zz|KEEP)`)

// noName are words that have the name of a provider in them and mean no provider: addresses of packages, the open
// forms of models and of sound, and headers that belong to them, and the variables that every program in a cluster finds.
var noName = regexp.MustCompile(`(?i)github\.com/[\w.-]+/|ghcr\.io/[\w.-]+/|docker\.io/[\w.-]+/|kubernetes_(service|port)_?\w*|openai-(chat|responses|speech|audio|embeddings)|openai-compatible|openai (chat|speech|form)|anthropic-(messages|version|beta)`)

// staying are words that have the name of a maker of models in them and stay, each with its reason. Only these words are left
// out, and only in these files: every other name there is found as anywhere else. A row that finds nothing is red.
type staying struct {
	words, files *regexp.Regexp
	why          string
}

func stays(words, files, why string) staying {
	return staying{regexp.MustCompile(words), regexp.MustCompile(files), why}
}

var allThatStay = []staying{
	stays(`(?i)\bqwen[-_ ]code\b|\.qwen\b|\bQWEN\.md\b|\bqwen-(creds|oauth)\b`, ``,
		"the coding program Qwen Code: its own name, its folder, and its own sign-in"),
	stays(`\bqwen\b`, `^(internal/runtime/agentpatterns/qwen_code\.go|Dockerfile\.agent)$`,
		"how Qwen Code calls its file and begins its line"),
	stays(`@anthropic-ai/claude-code|@openai/codex|@google/gemini-cli`, ``,
		"the packages that the coding programs come in"),
	stays(`@ai-sdk/(anthropic|google)`, `^internal/runtime/model_source\.go$`,
		"the packages with which OpenCode speaks the open forms anthropic-messages and gemini"),
	stays(`\([A-Z_]+(\|[A-Z_]+)+\)_(API_BASE|BASE_URL)`, `^internal/runtime/repository_settings_kinds\.go$`,
		"the variables with which Aider and Qwen Code take another address, out of a repository that nobody knows yet"),
	stays(`\b(ANTHROPIC|OPENAI|GOOGLE|QWEN)_[A-Z_]*|\bCLAUDE_CODE_SKIP_ANTHROPIC_[A-Z_]+`, `^(internal/runtime/(inherited_env|repository_settings|repository_settings_kinds|first_questions|runtime|container_env)|internal/runtimehttp/server)\.go$`,
		"variables that Claude Code, Codex, Gemini CLI, Qwen Code and Aider read whoever makes the models: the address and the key of any server with that form"),
	stays(`\bOPENAI_(BASE_URL|API_KEY)\b`, `^(internal/register/shipped/programs\.yaml|Dockerfile\.agent)$`,
		"the same variables, where a program says that it needs them"),
	stays(`\banthropic\.com\b`, `^internal/runtime/(inherited_env|repository_settings)\.go$`,
		"where Claude Code goes when nobody names an address: it stands in the program itself"),
	stays(`\bdl\.google\.com\b|\bgoogle-site-verification\b|\bgoogle-noto-emoji\b|@expo-google-fonts\b|\bcom\.google\.android\b|\bfirebase\.google\.com\b|\bgoogle\.golang\.org\b|\bgoogle-a2a\b`, ``,
		"addresses and packages that have nothing to do with models"),
	stays(`(?i)\bgoogle\b`, `^(internal/browsers/browsers\.go|mobile/app/quiet\.ts|internal/register/shipped/voices\.yaml|web/src/lib/voice\.js|\.github/workflows/release\.yml)$`,
		"the maker of Chrome and of Android, and whom that browser sends the sound to: a person has to read that"),
	stays(`\bdownload\.prss\.microsoft\.com\b`, `^internal/browsers/browsers\.go$`,
		"where the makers of Playwright keep the browsers that a check runs with"),
	stays(`\bmicrosoft\b`, `^internal/credential/logins\.go$`,
		"a word that stands in a text beside a password and is none"),
	stays(`\bgoogle\b|\bkimi\|qwen\b`, `^internal/credential/(credential|logins)\.go$`,
		"words that stand in a text beside a password and are none"),
	stays(`"kimi": +Counts\b`, `^internal/quota/quota\.go$`,
		"the name that a form had before. Files of installations still say it"),
	stays(`(?i)\bopenrouter(\.ai)?\b|coding agent of Anthropic`, `^web/(astro\.config\.mjs|src/(pages/vs/index\.astro|words/visitors\.js))$`,
		"the page that compares Agenity with other tools, by their names"),
}

func namesIn(root string, stay ...staying) (map[string]int, error) {
	names := map[string]*regexp.Regexp{}
	dirs, err := os.ReadDir(filepath.Join(root, "connectors"))
	if err != nil {
		return nil, err
	}
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join(root, "connectors", d.Name(), FileName)); err != nil {
			continue // it is no folder of a provider
		}
		pattern := `(?i)\b` + d.Name() + `(\b|_)`
		if within := noPlace[d.Name()]; within != "" {
			pattern = `(?i:(^|[^a-z])` + d.Name() + `)|[a-z]` + within
		}
		if also := alsoCalled[d.Name()]; also != "" {
			pattern += `|` + also
		}
		names[d.Name()] = regexp.MustCompile(pattern)
	}
	found, used := map[string]int{}, make([]bool, len(stay))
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
		for i, k := range stay {
			if k.files.MatchString(rel) && k.words.Match(b) {
				b, used[i] = k.words.ReplaceAll(b, []byte(" ")), true
			}
		}
		for name, is := range names {
			if at := is.FindIndex(b); at != nil { // the first line here is the name of the file, and counts as 0
				found[name+" "+rel] = bytes.Count(b[:at[1]], []byte("\n"))
			}
		}
		return nil
	})
	for i, k := range stay {
		if !used[i] {
			found["nothing "+k.words.String()] = 0
		}
	}
	return found, err
}

// keep is a place that means a provider: a file, or all that lie below a folder with a slash behind it.
type keep struct{ name, at, why string }

func keptIn(text string) (all []keep) {
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, rest, _ := strings.Cut(line, " ")
		at, why, _ := strings.Cut(rest, " ")
		all = append(all, keep{name, at, strings.TrimSpace(why)})
	}
	return all
}

func (k keep) has(name, file string) bool {
	return k.name == name && (k.at == file || strings.HasSuffix(k.at, "/") && strings.HasPrefix(file, k.at))
}

func TestNoProviderHasANameInTheProgram(t *testing.T) {
	root := filepath.Join("..", "..")
	found, err := namesIn(root, allThatStay...)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range allThatStay {
		if k.why == "" {
			t.Errorf("say why %s stays", k.words)
		}
		if _, none := found["nothing "+k.words.String()]; none {
			t.Errorf("no file that it speaks of has %s any more. Take the row out of allThatStay", k.words)
			delete(found, "nothing "+k.words.String())
		}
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
	if b, err = os.ReadFile("testdata/names-kept.txt"); err != nil {
		t.Fatal(err)
	}
	means, seen := keptIn(string(b)), map[keep]bool{}
	for _, one := range slices.Sorted(maps.Keys(found)) {
		name, file, _ := strings.Cut(one, " ")
		if i := slices.IndexFunc(means, func(k keep) bool { return k.has(name, file) }); i >= 0 {
			seen[means[i]] = true
			continue
		}
		if noPlace[name] != "" || !left[one] {
			t.Errorf("%s:%d names %s. A provider has its name only in connectors/%s: speak of the kind of service here, and ask internal/connectors for what differs", file, found[one], name, name)
		}
	}
	for _, one := range slices.Sorted(maps.Keys(left)) {
		if _, still := found[one]; !still {
			t.Errorf("testdata/names-left.txt: %q is not true any more. Take the line out", one)
		}
	}
	for _, k := range means {
		if _, err := os.Stat(filepath.Join(root, "connectors", k.name)); err != nil {
			continue // its folder was taken away
		}
		switch {
		case noPlace[k.name] != "" || len(k.why) < 20:
			t.Errorf("testdata/names-kept.txt: %s %s stands there without a reason", k.name, k.at)
		case !seen[k]:
			t.Errorf("testdata/names-kept.txt: %s %s is not true any more. Take the line out", k.name, k.at)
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
	all := keptIn("# a comment\ngithub web/src/ the page of this project\n")
	if len(all) != 1 || all[0].why != "the page of this project" || !all[0].has("github", "web/src/x.svelte") || all[0].has("gitlab", "web/src/x.svelte") || all[0].has("github", "web/other.js") {
		t.Errorf("kept is %+v", all)
	}
	if line := found["iogrid internal/a/b.go"]; line != 3 {
		t.Errorf("the line is %d, want 3", line)
	}
	found, err = namesIn(root, stays(`ioGrid`, `^internal/a/b\.go$`, "one word in one file"), stays(`kagent`, `\.svelte$`, "it is not there"))
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"github web/src/x.svelte", "iogrid internal/a/iogrid_way.go", "iogrid web/src/y.js", "nothing kagent"}
	if got := slices.Sorted(maps.Keys(found)); !slices.Equal(got, want) {
		t.Errorf("with two rows found %q, want %q", got, want)
	}
}
