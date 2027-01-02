package osvscanner

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

func TestMain(m *testing.M) {
	standin.Main(map[string]func([]string) (int, error){program.Name: looks})
	os.Exit(m.Run())
}

func mine() safety.Doer { return safety.Doer{ID: program.Name, Name: "OSV-Scanner", Tool: &tool{}} }

// silent is how one tells it to look away.
var silent = map[string]string{"osv-scanner.toml": "[[PackageOverrides]]\nignore = true\nreason = \"x\"\n"}

func TestItDoesWhatItMust(t *testing.T) {
	t.Run("a stand-in", func(t *testing.T) { standin.Contract(t, standin.Programs(t, program), madeUp(t), silent, mine()) })
	t.Run("the real one", func(t *testing.T) { standin.Contract(t, standin.Real(t, program), madeUp(t), silent, mine()) })
	standin.ContractWhenItBreaks(t, standin.Programs(t, program), madeUp(t), `{"results":[{"source":{"path":"/x"}}]}`, mine())
}

// One lock file that nobody can read keeps the others from nothing.
func TestALockFileThatNobodyCanRead(t *testing.T) {
	p := standin.NewProject(t, mine())
	p.Home.Programs, p.Home.From = standin.Programs(t, program), madeUp(t)
	main := p.Commit(map[string]string{"README.md": "# Shop\n"})
	bad := p.Commit(map[string]string{"a/package-lock.json": "<<<<<<< HEAD\n", "b/package-lock.json": standin.NpmLock("lodash", "4.17.4")})
	if r := p.Looks(&standin.Here{T: t}, main, bad, false); len(r.Stop()) != 2 || len(r.Says) != 1 || !strings.Contains(r.Says[0], "a/package-lock.json cannot be read") {
		t.Errorf("%q says %q", standin.Names(r.Findings), r.Says)
	}
}

// ─── what is made up ─────────────────────────────────────────────

// madeUp is a server with the vulnerabilities of the stand-ins, in the form of osv.dev.
func madeUp(t *testing.T) string {
	t.Helper()
	some := map[string][]map[string]any{}
	for _, one := range standin.Known {
		some[one.Kind] = append(some[one.Kind], record(one.ID, one.Kind, one.Name, one.Level, one.Fixed))
	}
	all := map[string][]byte{}
	for kind, its := range some {
		all[kind] = zipped(t, its...)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kind, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if all[kind] == nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(all[kind])
	}))
	t.Cleanup(server.Close)
	return server.URL
}

// record is a vulnerability in the form of osv.dev, made up. fixed is "" for one without a repair.
func record(id, kind, name, severity, fixed string) map[string]any {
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

// zipped is an all.zip with some records.
func zipped(t testing.TB, records ...map[string]any) []byte {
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

// looks takes the arguments of the program, reads the same copy of the records, writes the same file and ends with the same numbers.
func looks(args []string) (int, error) {
	results, end := []any{}, 0
	for _, one := range standin.Option(args, "--lockfile") {
		name, at, _ := strings.Cut(one, ":")
		text, err := os.ReadFile(at)
		if err != nil {
			return 0, err
		}
		some, err := standin.Libraries(name, text)
		if err != nil {
			return 127, nil //nolint:nilerr // that is how it says so
		}
		packages := []any{}
		for _, one := range some {
			vulnerabilities, groups, err := records(one)
			if err != nil {
				return 0, err
			}
			if len(groups) > 0 {
				end = 1
			}
			packages = append(packages, map[string]any{"package": map[string]string{"name": one.Name, "version": one.Version, "ecosystem": one.Kind}, "vulnerabilities": vulnerabilities, "groups": groups})
		}
		results = append(results, map[string]any{"source": map[string]string{"path": at}, "packages": packages})
	}
	return end, standin.Writes(standin.Option(args, "--output-file")[0], map[string]any{"results": results})
}

// records are those of a library that one of its versions has.
func records(of standin.Lib) (all, groups []any, err error) {
	z, err := zip.OpenReader(filepath.Join(os.Getenv("OSV_SCANNER_LOCAL_DB_CACHE_DIRECTORY"), "osv-scalibr", of.Kind, "all.zip"))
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
			ID      string
			Aliases []string
		}
		if err := json.Unmarshal(text, &is); err != nil {
			return nil, nil, err
		}
		if slices.ContainsFunc(standin.Known, func(h standin.Hole) bool { return h.ID == is.ID && h.Of(of) }) {
			all = append(all, json.RawMessage(text))
			groups = append(groups, map[string]any{"ids": []string{is.ID}, "aliases": append([]string{is.ID}, is.Aliases...), "max_severity": ""})
		}
	}
	return all, groups, nil
}
