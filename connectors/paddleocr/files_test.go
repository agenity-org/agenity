package paddleocr

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/pinned"
)

func TestFilesComeOnceAndWithTheirSum(t *testing.T) {
	are := Files
	t.Cleanup(func() { Files = are })
	served := map[string]string{"one": strings.Repeat("a", 1<<20) + "b", "two": "the second"}
	Files = nil
	for _, name := range []string{"one", "two"} {
		sum := sha256.Sum256([]byte(served[name]))
		Files = append(Files, pinned.File{Name: name, Size: int64(len(served[name])), Sum: hex.EncodeToString(sum[:])})
	}
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		asked = append(asked, name)
		if served[name] == "" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(served[name]))
	}))
	defer server.Close()
	dir := filepath.Join(t.TempDir(), "files")
	var came []int64
	fetch := func() error {
		asked, came = nil, nil
		return pinned.Fetch(t.Context(), Files, dir, func(f pinned.File) string { return server.URL + "/" + f.Name }, func(n int64) { came = append(came, n) })
	}
	lies := func() (all []string) {
		is, _ := os.ReadDir(dir)
		for _, f := range is {
			all = append(all, f.Name())
		}
		return all
	}

	was := served["two"]
	for name, content := range map[string]string{"another": "the Second", "longer": was + "!", "shorter": was[1:], "none": ""} {
		served["two"] = content
		if err := fetch(); err == nil || !strings.HasPrefix(err.Error(), "two: ") {
			t.Errorf("%s: %v", name, err)
		} else if name == "none" && !strings.Contains(err.Error(), "404") {
			t.Errorf("it does not say why: %v", err)
		}
		if pinned.Here(Files, dir) || !slices.Equal(lies(), []string{"one"}) {
			t.Errorf("%s: %v lie there", name, lies())
		}
	}
	served["two"] = was
	if err := fetch(); err != nil || !pinned.Here(Files, dir) || !slices.Equal(asked, []string{"two"}) { // the first one came before
		t.Errorf("%v, asked for %v", err, asked)
	}
	if !slices.IsSorted(came) || came[len(came)-1] != pinned.Size(Files) || pinned.Size(Files) != int64(1<<20+1+len(was)) {
		t.Errorf("%v came of %d", came, pinned.Size(Files))
	}
	if err := os.WriteFile(filepath.Join(dir, "one"), []byte(strings.Repeat("c", 1<<20+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := fetch(); err != nil || !slices.Equal(asked, []string{"one"}) {
		t.Errorf("a damaged one: %v, asked for %v", err, asked)
	}
	if err := fetch(); err != nil || len(asked) != 0 {
		t.Errorf("all are there: %v, asked for %v", err, asked)
	}
	if err := os.WriteFile(filepath.Join(dir, "one"), []byte(strings.Repeat("c", 1<<20+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := open(t.Context(), dir, 1); err == nil || !strings.Contains(err.Error(), "one is damaged") {
		t.Errorf("a damaged one was opened: %v", err)
	}
	Files = append(Files, pinned.File{Name: "three", Size: 1})
	if err := pinned.Fetch(t.Context(), Files, dir, func(f pinned.File) string { return f.From }, func(int64) {}); err == nil {
		t.Error("one without an address")
	}
}

// Whoever changes what the engine is built of changes what a release holds of others.
func TestTheNoticeNamesWhatTheEngineIsBuiltOf(t *testing.T) {
	lock, err := os.ReadFile("engine/Cargo.lock")
	if err != nil {
		t.Fatal(err)
	}
	notice, err := os.ReadFile("licences/NOTICE.txt")
	if err != nil {
		t.Fatal(err)
	}
	all := regexp.MustCompile(`(?m)^name = "(.+)"\nversion = "(.+)"$`).FindAllSubmatch(lock, -1)
	if len(all) < 10 {
		t.Fatalf("%d crates", len(all))
	}
	for _, c := range all {
		if name := string(c[1]); name != "engine" && !strings.Contains(string(notice), "\n  "+name+" "+string(c[2])+"\n") {
			t.Errorf("%s %s is not named", name, c[2])
		}
	}
	for _, f := range Files {
		if !strings.Contains(string(notice), f.Name) {
			t.Errorf("%s is not named", f.Name)
		}
		if at := strings.TrimPrefix(f.From, makers); at != f.From && !strings.Contains(string(notice), strings.Split(at, "/")[0]) {
			t.Errorf("where %s comes from is not named", f.Name)
		}
	}
}

func TestLettersOf(t *testing.T) {
	got, err := lettersOf([]byte("Global:\n  model_name: x\nPostProcess:\n  name: CTCLabelDecode\n  character_dict:\n  - a\n  - 'ب'\n  - \"'\"\n"))
	if err != nil || !slices.Equal(got, []string{"", "a", "ب", "'", " "}) {
		t.Errorf("%q, %v", got, err)
	}
	for _, bad := range []string{"", "PostProcess: 3", "PostProcess:\n  name: x\n", "\t"} {
		if _, err := lettersOf([]byte(bad)); err == nil {
			t.Errorf("%q lists letters", bad)
		}
	}
}
