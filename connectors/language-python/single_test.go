package languagepython

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/kits"
)

// What its runner writes, as it has written it.
func TestWhatTheRunnerSays(t *testing.T) {
	var ones []kits.Test
	for _, name := range []string{"test_a", "test_b", "test_c", "test_d"} {
		ones = append(ones, kits.Test{File: "tests/test_a.py", Name: name})
	}
	asked := kits.Asked{Program: kits.Program{Texts: map[string]string{"tests/test_a.py": "from app.main import x\n"}}, Dir: ".", Ones: ones, Broken: []string{"app/main.py"}}
	heard := read(asked, loaded+"app.main\n.F\n=== short test summary info ===\nPASSED tests/test_a.py::test_a\nPASSED tests/test_a.py::TestIt::test_b[1-a b]\n"+
		"FAILED tests/test_a.py::TestIt::test_b[2] - assert 1 == 2\nERROR tests/test_a.py::test_c - no\nERROR tests/test_b.py\n")
	for i, want := range []kits.Colour{kits.Green, kits.Red, kits.Red, kits.NobodyKnows} {
		if heard.Colours[i] != want || len(heard.Spared) > 0 || heard.Ended {
			t.Errorf("%s is %d, and not %d (%+v)", ones[i].Name, heard.Colours[i], want, heard)
		}
	}
	// A copy that is installed was not broken, so what is green there says nothing.
	asked.Ones = ones[:1]
	if heard := read(asked, "PASSED tests/test_a.py::test_a\n"); len(heard.Spared) != 1 {
		t.Error("a test that looks at an installed copy is said to notice nothing")
	}
}

func TestHowTheTestsAreCalled(t *testing.T) {
	for says, want := range map[string]string{
		"ruff check . && uv run --no-sync --no-project pytest -q": "uv run --no-sync --no-project pytest",
		"[\"ruff check .\", \"CI=1 python3 -m pytest tests\"]":    "python3 -m pytest",
		".venv/bin/pytest":               ".venv/bin/pytest",
		"coverage run $X -m pytest\ntox": "uv run --no-sync pytest",
	} {
		if got := strings.Join(pytestOf(says, true), " "); got != want {
			t.Errorf("%q is called as %q, and not %q", says, got, want)
		}
	}
	if got := strings.Join(pytestOf("tox", false), " "); got != "python -m pytest" {
		t.Errorf("without a lock file it is %q", got)
	}
}

// Whoever waits for any fault does not get the one of a broken module.
func TestNobodyTakesTheFaultOfABrokenModule(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("there is no python3 here")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "shop.py"), []byte(brokenPython), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(python, "-B", "-c", "import shop\ntry:\n    shop.Price.of('tea') + 1\nexcept Exception:\n    pass\n")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "AgenityBroken") {
		t.Errorf("a test that takes any fault is content: %v\n%s", err, out)
	}
}
