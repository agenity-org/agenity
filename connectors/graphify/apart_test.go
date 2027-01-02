package graphify

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The program graphify is one in Python, and Python loads modules out of the home and out of the folder in which it starts. Where no agent runs
// beside Agenity it loads only those of the image.
func TestTheMapLoadsNothingOfTheHome(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3 here")
	}
	home, ran := t.TempDir(), filepath.Join(t.TempDir(), "ran")
	t.Setenv("HOME", home)
	out, err := exec.Command(python, "-c", "import site; print(site.getusersitepackages())").Output()
	if err != nil {
		t.Fatal(err)
	}
	modules, write := strings.TrimSpace(string(out)), "open("+`"`+ran+`"`+", \"a\").write(\"ran \")\n"
	for name, text := range map[string]string{
		filepath.Join(modules, "usercustomize.py"): write,
		filepath.Join(home, "graphify.sh"):         "#!" + python + "\n",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(home)
	p := program(filepath.Join(home, "graphify.sh"))
	loads := func() string {
		t.Helper()
		_ = os.Remove(ran)
		if out, err := p.command(t.Context()).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		b, _ := os.ReadFile(ran)
		return string(b)
	}
	if got := loads(); got == "" {
		t.Skip("this python3 loads nothing of a home")
	}
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	if got := loads(); got != "" {
		t.Errorf("modules of the home ran beside Agenity: %s", got)
	}
}
