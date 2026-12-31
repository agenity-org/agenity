// Package standin has stand-ins for the three programs of internal/safety, for tests that must run without a network and in a second: they
// take the same arguments, write the same files and end with the same numbers, but know only a few rules. A test program becomes one of
// them when it is started under its name, see Main. The tests with the real programs run with AGENITY_TEST_SAFE=1.
package standin

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// The three, as internal/safety calls them. Its own tests use this package, so it cannot ask there.
var three = map[string]func([]string) (int, error){"osv-scanner": libraries, "betterleaks": leaks, "opengrep": code}

// Main belongs at the beginning of a TestMain. It does not come back when the program was started as one of the three.
func Main() {
	run, is := three[filepath.Base(os.Args[0])]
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

// Programs is a folder with the three where the real ones would lie (safety.Programs.Dir). versionOf is safety.VersionOf.
func Programs(t testing.TB, versionOf func(string) string) string {
	t.Helper()
	this, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name := range three {
		at := filepath.Join(dir, name+"-"+versionOf(name)+"-"+runtime.GOOS+"-"+runtime.GOARCH)
		if err := os.MkdirAll(at, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(this, filepath.Join(at, name)); err != nil {
			text, err := os.ReadFile(this)
			if err == nil {
				err = os.WriteFile(filepath.Join(at, name), text, 0o755)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	return dir
}

// Record is a vulnerability in the form of osv.dev, made up. fixed is "" for one without a repair.
func Record(id, kind, name, severity, fixed string) map[string]any {
	events := []map[string]string{{"introduced": "0"}}
	if fixed != "" {
		events = append(events, map[string]string{"fixed": fixed})
	}
	form := "SEMVER"
	if kind == "PyPI" {
		form = "ECOSYSTEM"
	}
	return map[string]any{
		"id": id, "schema_version": "1.7.0", "modified": "2026-12-01T00:00:00Z", "summary": "Made up for a test in " + name, "aliases": []string{"CVE-2026-" + id[len(id)-4:]},
		"database_specific": map[string]any{"severity": severity},
		"affected":          []any{map[string]any{"package": map[string]string{"ecosystem": kind, "name": name}, "ranges": []any{map[string]any{"type": form, "events": events}}}},
	}
}

// Zip is an all.zip with some records.
func Zip(t testing.TB, records ...map[string]any) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, one := range records {
		w, err := z.Create(one["id"].(string) + ".json")
		if err == nil {
			err = json.NewEncoder(w).Encode(one)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Breaks is a line at which the stand-in for the code ends with a fault.
const Breaks = "// the program breaks here"

// Secret is one that no server knows, the same for the same number. It is put together here, so that nobody finds one in this repository.
func Secret(n int) string {
	const letters = "R7tKq2ZxW9bLmV4cYp8HsD3fJg6NnTa5QeUiXoB1"
	return "gh" + "p_" + (letters[n%len(letters):] + letters + letters)[:36]
}

func option(args []string, name string) (all []string) {
	for i, one := range args {
		if one == name && i+1 < len(args) {
			all = append(all, args[i+1])
		} else if value, is := strings.CutPrefix(one, name+"="); is {
			all = append(all, value)
		}
	}
	return all
}

func writes(to string, what any) error {
	text, err := json.Marshal(what)
	if err != nil {
		return err
	}
	return os.WriteFile(to, text, 0o600)
}

// each gives every line of the files below a folder.
func each(root string, line func(file string, n int, text string)) error {
	return filepath.WalkDir(root, func(at string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		text, err := os.ReadFile(at)
		if err != nil {
			return err
		}
		n := 0
		for one := range strings.Lines(string(text)) {
			n++
			line(at, n, one)
		}
		return nil
	})
}

func leaks(args []string) (int, error) {
	found := []map[string]any{}
	rules := []struct {
		id, sure string
		is       *regexp.Regexp
	}{{"github-pat", "high", regexp.MustCompile(`gh` + `p_[A-Za-z0-9]{36}`)}, {"generic-password", "low", regexp.MustCompile(`(?i)password\s*=\s*"?\w{12,}`)}}
	err := each(args[1], func(file string, n int, text string) {
		for _, r := range rules {
			if r.is.MatchString(text) {
				found = append(found, map[string]any{"RuleID": r.id, "File": file, "StartLine": n, "EndLine": n, "Attributes": map[string]string{"confidence": r.sure}})
			}
		}
	})
	if err != nil {
		return 0, err
	}
	end := 0
	if len(found) > 0 {
		end = 1
	}
	return end, writes(option(args, "--report-path")[0], found)
}

func code(args []string) (int, error) {
	found := []map[string]any{}
	rules := []struct {
		id, of string
		is     *regexp.Regexp
	}{
		{"js-shell-with-a-value-in-it", ".ts .js .tsx .jsx", regexp.MustCompile("\\bexec\\(`[^`]*\\$\\{")}, {"js-runs-text-as-code", ".ts .js .tsx .jsx", regexp.MustCompile(`\beval\([a-z]`)},
		{"py-shell-with-a-value-in-it", ".py", regexp.MustCompile(`subprocess\.run\(f".*shell=True`)},
		{"go-shell-with-a-value-in-it", ".go", regexp.MustCompile(`exec\.Command\("sh", "-c", .*\+`)},
	}
	breaks := false
	err := each(args[len(args)-1], func(file string, n int, text string) {
		breaks = breaks || strings.Contains(text, Breaks)
		for _, r := range rules {
			if strings.Contains(" "+r.of+" ", " "+filepath.Ext(file)+" ") && r.is.MatchString(text) {
				at := map[string]int{"line": n}
				found = append(found, map[string]any{"check_id": r.id, "path": file, "start": at, "end": at})
			}
		}
	})
	if err != nil {
		return 0, err
	}
	if breaks {
		return 2, nil
	}
	return 0, writes(option(args, "--json-output")[0], map[string]any{"results": found, "errors": []any{}, "paths": map[string]any{}})
}

var forms = map[string]struct {
	kind string
	is   *regexp.Regexp
}{
	"package-lock.json": {"npm", regexp.MustCompile(`"node_modules/([^"]+)":\s*\{\s*"version":\s*"([^"]+)"`)},
	"go.mod":            {"Go", regexp.MustCompile(`(?m)^(?:require )?\s*(\S+\.\S+/\S+) v(\S+)$`)},
	"requirements.txt":  {"PyPI", regexp.MustCompile(`(?m)^([\w.-]+)[=>]=(\S+)`)},
}

func libraries(args []string) (int, error) {
	results, end := []any{}, 0
	for _, one := range option(args, "--lockfile") {
		name, at, _ := strings.Cut(one, ":")
		form, known := forms[name]
		if !known {
			return 0, fmt.Errorf("the stand-in does not know %s", name)
		}
		text, err := os.ReadFile(at)
		if err != nil {
			return 0, err
		}
		if bytes.Contains(text, []byte("<<<")) {
			return 127, nil
		}
		packages := []any{}
		for _, m := range form.is.FindAllStringSubmatch(string(text), -1) {
			vulnerabilities, groups, err := records(form.kind, m[1], m[2])
			if err != nil {
				return 0, err
			}
			if len(groups) > 0 {
				end = 1
			}
			packages = append(packages, map[string]any{"package": map[string]string{"name": strings.ToLower(m[1]), "version": m[2], "ecosystem": form.kind}, "vulnerabilities": vulnerabilities, "groups": groups})
		}
		results = append(results, map[string]any{"source": map[string]string{"path": at}, "packages": packages})
	}
	return end, writes(option(args, "--output-file")[0], map[string]any{"results": results})
}

// records are those of a library that one of its versions has.
func records(kind, name, version string) (all, groups []any, err error) {
	z, err := zip.OpenReader(filepath.Join(os.Getenv("OSV_SCANNER_LOCAL_DB_CACHE_DIRECTORY"), "osv-scalibr", kind, "all.zip"))
	if err != nil {
		return nil, nil, err
	}
	defer z.Close()
	for _, f := range z.File {
		from, err := f.Open()
		if err != nil {
			return nil, nil, err
		}
		text, err := io.ReadAll(from)
		if err != nil {
			return nil, nil, err
		}
		var is struct {
			ID       string
			Aliases  []string
			Affected []struct {
				Package struct{ Name string }
				Ranges  []struct{ Events []map[string]string }
			}
		}
		if err := json.Unmarshal(text, &is); err != nil {
			return nil, nil, err
		}
		if len(is.Affected) > 0 && strings.EqualFold(is.Affected[0].Package.Name, name) && has(version, is.Affected[0].Ranges[0].Events) {
			all = append(all, json.RawMessage(text))
			groups = append(groups, map[string]any{"ids": []string{is.ID}, "aliases": append([]string{is.ID}, is.Aliases...), "max_severity": ""})
		}
	}
	return all, groups, nil
}

// has says whether a version of three numbers is one before the repair.
func has(version string, events []map[string]string) bool {
	number := func(text string) (n int) {
		for part := range strings.SplitSeq(text, ".") {
			one, _ := strconv.Atoi(part)
			n = n*1000 + one
		}
		return n
	}
	fixed := events[len(events)-1]["fixed"]
	return fixed == "" || number(version) < number(fixed)
}
