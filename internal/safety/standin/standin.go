// Package standin has made-up tools for what internal/safety looks for, for tests that must run without a network and in a second. Each starts a program in the
// place of the search, as a tool in the image does, but knows only a few rules. A test program becomes that program when it is started under its name, see
// Main. What a real tool must do as well is in Contract.
package standin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/safety"
)

// Main belongs at the beginning of a TestMain. It does not come back when the program was started as one that looks. more are those that only this test has.
func Main(more map[string]func(args []string) (int, error)) {
	name := filepath.Base(os.Args[0])
	run, is := more[name]
	if part, own := strings.CutPrefix(name, standIn); own && slices.Contains(safety.Parts, part) {
		run, is = looks, true
	}
	if !is {
		return
	}
	end, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		end = 2
	}
	syscall.Exit(end) // os.Exit sleeps for a second in a program with -race, and nobody can tell a stand-in not to: its environment comes from Agenity
}

const standIn = "stand-in-"

// Name is that of the stand-in for a part: of its program, and of its connector.
func Name(part string) string { return standIn + part }

// Program is the record of a stand-in. There is no such file anywhere.
func Program(part string) safety.Program {
	p := safety.Program{Name: Name(part), Version: "1.0", From: "https://releases.example.org/", Files: map[string][2]string{}}
	for _, kind := range []string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"} {
		p.Files[kind] = [2]string{p.Name, "no such sum"}
	}
	return p
}

// Programs is a folder with the stand-ins where real ones would lie (safety.Programs.Dir), and with those of more, by their name and version.
func Programs(t testing.TB, more ...safety.Program) *safety.Programs {
	t.Helper()
	this, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	all := &safety.Programs{Dir: t.TempDir(), From: t.TempDir()}
	for _, part := range safety.Parts {
		more = append(more, Program(part))
	}
	for _, one := range more {
		at := filepath.Join(all.Dir, one.Name+"-"+one.Version+"-"+runtime.GOOS+"-"+runtime.GOARCH)
		if err := os.MkdirAll(at, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(this, filepath.Join(at, one.Name)); err != nil {
			text, err := os.ReadFile(this)
			if err == nil {
				err = os.WriteFile(filepath.Join(at, one.Name), text, 0o755)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	return all
}

// Real is a folder with a program from the page of its maker, and with the stand-ins. It fetches some 70 MB, so it does only with AGENITY_TEST_SAFE=1, or with
// AGENITY_TEST_SAFE=<a folder that has the files>.
func Real(t testing.TB, program safety.Program) *safety.Programs {
	t.Helper()
	from := os.Getenv("AGENITY_TEST_SAFE")
	if from == "" {
		t.Skip("AGENITY_TEST_SAFE=1 fetches the program from the network")
	}
	kept := &safety.Programs{Dir: filepath.Join(os.TempDir(), "agenity-test-safe")}
	if from != "1" {
		kept.From = from
	}
	at, err := kept.Here(context.Background(), program)
	all := Programs(t)
	dir := filepath.Join(all.Dir, filepath.Base(filepath.Dir(at)))
	if err == nil {
		err = errors.Join(os.Mkdir(dir, 0o755), os.Symlink(at, filepath.Join(dir, program.Name)))
	}
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// Tool is the stand-in for a part. Its fields let it go wrong.
type Tool struct {
	Part string
	Err  error          // it does not look
	Says *safety.Answer // it says this, whatever is there
	// List is what it knows of libraries: of which day, and of which kinds nothing.
	List func(kinds []string) (day time.Time, none []string, err error)
}

func (*Tool) Version() (release, rules string) { return "1.0", "" }
func (*Tool) Server() string                   { return "lists.example.org" }

var began = time.Now()

func (o *Tool) Wants(_ context.Context, _ *safety.Home, kinds []string, _ bool) (day time.Time, none []string, err error) {
	if o.List != nil {
		return o.List(kinds)
	}
	return began, nil, nil // one list for all the time that a test runs
}

func (o *Tool) Look(ctx context.Context, w *safety.Work) (all safety.Answer, err error) {
	if o.Err != nil {
		return all, o.Err
	} else if o.Says != nil {
		return *o.Says, nil
	}
	program := Program(o.Part)
	at, err := w.Brings(ctx, program)
	if err != nil {
		return all, err
	}
	folder := map[string]string{safety.Library: "locks", safety.Secret: "look", safety.Insecure: "look/c"}[o.Part]
	code, text, err := w.Run(ctx, safety.Command{Program: program.Name, At: at, Args: []string{o.Part, "{safe}/" + folder, "{safe}/out/" + o.Part}, Out: o.Part})
	if err != nil {
		return all, err
	}
	if code > 0 {
		return all, fmt.Errorf("%s ended with %d", program.Name, code)
	}
	if err := json.Unmarshal(text, &all); err != nil {
		return all, err
	}
	for i := range all.Found {
		f, _ := w.File(all.Found[i].File)
		all.Found[i].File = f.Name
	}
	for i := range all.Libraries {
		f, _ := w.File(all.Libraries[i].File)
		all.Libraries[i].File = f.Name
	}
	unread := map[string]string{}
	for at, why := range all.Unread {
		f, _ := w.File(at)
		unread[f.Name] = why
	}
	all.Unread = unread
	return all, nil
}

// forPart is somebody who looks for one part, see For.
type forPart struct {
	safety.Tool
	part string
}

// For says for which part somebody looks who is no part of the image, see By.
func For(part string, d safety.Doer) safety.Doer {
	d.Tool = forPart{d.Tool, part}
	return d
}

// By lets the stand-ins look, and for one of the parts somebody else where more says so.
func By(more ...safety.Doer) func(repo, part string) (safety.Doer, error) {
	return func(_, part string) (safety.Doer, error) {
		for _, one := range more {
			its := safety.Built[part].Has(one.ID)
			switch tool := one.Tool.(type) {
			case *Tool:
				its = tool.Part == part
			case forPart:
				its = tool.part == part
			}
			if its {
				return one, nil
			}
		}
		return safety.Doer{ID: Name(part), Name: Name(part), Tool: &Tool{Part: part}}, nil
	}
}

// Registers puts the stand-ins into the image, for the tests of a daemon. It is called in an init(). Files are their connectors, and Programs has
// what they run.
func Registers() {
	for _, part := range safety.Parts {
		safety.Built[part].Register([]byte("id: "+Name(part)), &Tool{Part: part})
	}
}

// Files are the connectors of the stand-ins in the image.
func Files() (all []string) {
	for _, part := range safety.Parts {
		all = append(all, fmt.Sprintf("version: agenity.org/v1\nkind: connector\nid: %s\nname: %s\nabout: Made up for a test.\ngives: [{kind: safety, looks_for: %s, form: image}]\n", Name(part), Name(part), part))
	}
	return all
}

// looks is the program: what to look for, in which folder, and where the answer goes.
func looks(args []string) (int, error) {
	texts, err := Texts(args[1])
	if err != nil {
		return 0, err
	}
	for _, text := range texts {
		if args[0] == safety.Insecure && bytes.Contains(text, []byte(Breaks)) {
			return 2, nil
		}
	}
	return 0, Writes(args[2], Answer(args[0], texts))
}

// Texts are all files below a folder.
func Texts(root string) (all map[string][]byte, err error) {
	all = map[string][]byte{}
	return all, filepath.WalkDir(root, func(at string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		all[at], err = os.ReadFile(at)
		return err
	})
}

// Option is what an option of a program says, each time that it stands there.
func Option(args []string, name string) (all []string) {
	for i, one := range args {
		if one == name && i+1 < len(args) {
			all = append(all, args[i+1])
		} else if value, is := strings.CutPrefix(one, name+"="); is {
			all = append(all, value)
		}
	}
	return all
}

// Writes puts something into a file as JSON.
func Writes(to string, what any) error {
	text, err := json.Marshal(what)
	if err != nil {
		return err
	}
	return os.WriteFile(to, text, 0o600)
}

// Breaks is a line at which the stand-in for the code ends with a fault.
const Breaks = "// the program breaks here"

// Secret is one that no server knows, the same for the same number. It is put together here, so that nobody finds one in this repository.
func Secret(n int) string {
	const letters = "R7tKq2ZxW9bLmV4cYp8HsD3fJg6NnTa5QeUiXoB1"
	return "gh" + "p_" + (letters[n%len(letters):] + letters + letters)[:36]
}

var secrets = []struct {
	id, level string
	is        *regexp.Regexp
}{
	{"github-pat", safety.High, regexp.MustCompile(`gh` + `p_[A-Za-z0-9]{36}`)},
	{"generic-password", safety.Low, regexp.MustCompile(`(?i)password\s*=\s*"?\w{12,}`)},
}

var code = []struct {
	id, of, words, repair string
	is                    *regexp.Regexp
}{
	{"js-shell-with-a-value-in-it", ".ts .js .tsx .jsx", "A value is written into a line for the shell.", "Call the program itself with execFile or spawn.", regexp.MustCompile("\\bexec\\(`[^`]*\\$\\{")},
	{"js-runs-text-as-code", ".ts .js .tsx .jsx", "A text runs as code.", "Read it as JSON.", regexp.MustCompile(`\beval\([a-z]`)},
	{"py-shell-with-a-value-in-it", ".py", "A shell runs a text with a value in it.", "Give a list.", regexp.MustCompile(`subprocess\.run\(f".*shell=True`)},
	{"go-shell-with-a-value-in-it", ".go", "A shell runs a text with a value in it.", "Start the program itself.", regexp.MustCompile(`exec\.Command\("sh", "-c", .*\+`)},
}

// Answer is what the stand-ins find in some files, by their names.
func Answer(part string, texts map[string][]byte) (all safety.Answer) {
	all.Found, all.Libraries, all.Unread = []safety.Hit{}, []safety.Named{}, map[string]string{}
	for name, text := range texts {
		if part == safety.Library {
			its, err := Libraries(filepath.Base(name), text)
			if err != nil {
				all.Unread[name] = err.Error()
				continue
			}
			for _, one := range its {
				all.Libraries = append(all.Libraries, safety.Named{File: name, Name: one.Name, Version: one.Version})
				for _, its := range Known {
					if its.Of(one) {
						all.Found = append(all.Found, its.hit(name, one))
					}
				}
			}
			continue
		}
		n := 0
		for line := range strings.Lines(string(text)) {
			n++
			for _, r := range secrets {
				if part == safety.Secret && r.is.MatchString(line) {
					all.Found = append(all.Found, safety.Hit{File: name, Line: n, Rule: r.id, Level: r.level})
				}
			}
			for _, r := range code {
				if part == safety.Insecure && strings.Contains(" "+r.of+" ", " "+filepath.Ext(name)+" ") && r.is.MatchString(line) {
					all.Found = append(all.Found, safety.Hit{File: name, Line: n, Rule: r.id, Level: safety.High, Words: r.words, Repair: r.repair})
				}
			}
		}
	}
	return all
}

var forms = map[string]struct {
	kind string
	is   *regexp.Regexp
}{
	"package-lock.json": {"npm", regexp.MustCompile(`"node_modules/([^"]+)":\s*\{\s*"version":\s*"([^"]+)"`)},
	"go.mod":            {"Go", regexp.MustCompile(`(?m)^(?:require )?\s*(\S+\.\S+/\S+) v(\S+)$`)},
	"requirements.txt":  {"PyPI", regexp.MustCompile(`(?m)^([\w.-]+)[=>]=(\S+)`)},
}

// A Lib is a library in a lock file.
type Lib struct{ Kind, Name, Version string }

// Libraries are those in a lock file, by its name.
func Libraries(called string, text []byte) (all []Lib, err error) {
	form, known := forms[called]
	if !known {
		return nil, fmt.Errorf("the stand-in does not know %s", called)
	}
	if bytes.Contains(text, []byte("<<<")) {
		return nil, fmt.Errorf("%s ends in the middle", called)
	}
	for _, m := range form.is.FindAllStringSubmatch(string(text), -1) {
		all = append(all, Lib{form.kind, strings.ToLower(m[1]), m[2]})
	}
	return all, nil
}

// A Hole is a vulnerability that is made up, in a library that there is. Fixed is "" for one without a repair.
type Hole struct{ ID, Kind, Name, Level, Fixed string }

// Known are all of them.
var Known = []Hole{
	{"GHSA-aaaa-aaaa-0001", "npm", "lodash", safety.High, "4.17.21"}, {"GHSA-aaaa-aaaa-0002", "npm", "lodash", safety.Critical, "4.17.20"}, {"GHSA-aaaa-aaaa-0003", "npm", "minimist", safety.High, "1.2.6"}, {"GHSA-aaaa-aaaa-0010", "npm", "event-stream", safety.High, ""},
	{"MAL-2026-0004", "npm", "left-pad", "", ""}, {"GHSA-aaaa-aaaa-0009", "npm", "ms", safety.Low, "2.1.0"},
	{"GO-2026-0005", "Go", "golang.org/x/text", safety.High, "0.3.8"}, {"GO-2026-0006", "Go", "stdlib", safety.High, "1.99.0"},
	{"GHSA-aaaa-aaaa-0007", "PyPI", "jinja2", safety.High, "2.11.3"}, {"GHSA-aaaa-aaaa-0008", "PyPI", "requests", safety.High, "2.31.0"},
}

// Also is the name of it that everybody uses.
func (h Hole) Also() string { return "CVE-2026-" + h.ID[len(h.ID)-4:] }

// Of says whether that version has it.
func (h Hole) Of(l Lib) bool {
	number := func(text string) (n int) {
		for part := range strings.SplitSeq(text, ".") {
			one, _ := strconv.Atoi(part)
			n = n*1000 + one
		}
		return n
	}
	return h.Kind == l.Kind && h.Name == l.Name && (h.Fixed == "" || number(l.Version) < number(h.Fixed))
}

func (h Hole) hit(file string, l Lib) safety.Hit {
	one := safety.Hit{File: file, Rule: h.ID, Also: []string{h.Also()}, Level: h.Level, Words: "Made up for a test in " + h.Name, Library: l.Name, Version: l.Version, Fixed: h.Fixed, Evil: strings.HasPrefix(h.ID, "MAL-")}
	if strings.HasPrefix(h.ID, "GO-") { // nobody looks it up by that name
		one.Rule, one.Also = h.Also(), []string{h.ID}
	}
	return one
}
