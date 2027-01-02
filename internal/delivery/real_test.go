package delivery

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// These tests fetch mise and the tools of the three stacks from the network, some 300 MB. They run
// only with AGENITY_TEST_MISE=1; the rest of the package has a stand-in for mise.

// realTools is the folder with what runs the commands, and the program there.
func realTools(t *testing.T) (folder, program string) {
	t.Helper()
	if os.Getenv("CHEPHERD_TEST_MISE") == "" && os.Getenv("AGENITY_TEST_MISE") == "" {
		t.Skip("AGENITY_TEST_MISE=1 fetches mise and the tools from the network")
	}
	folder = filepath.Join(os.TempDir(), "agenity-test-tools")
	program, err := toRun.Program(t.Context(), filepath.Join(folder, toRun.Name))
	if err != nil {
		t.Fatal(err)
	}
	return folder, program
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=ben", "-c", "user.email=ben@example.org", "-c", "commit.gpgsign=false", "-c", "init.defaultBranch=main"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// faults are a planted one for each stack: the program does something else than its test wants.
var faults = map[string]struct{ file, was, is, says string }{
	"web":    {"src/greeting.ts", "Hello, ", "Good bye, ", "src/greeting.test.ts"},
	"go":     {"main.go", "Hello, ", "Good bye, ", "main_test.go:"},
	"python": {"main.py", "Hello, ", "Good bye, ", "tests/test_main.py::"},
}

// The commands are the project's own: a clean clone runs them with mise alone. No Agenity is there.
func TestTheCommandsRunWithoutAgenity(t *testing.T) {
	_, mise := realTools(t)
	for _, stack := range Stacks(allKits) {
		t.Run(stack, func(t *testing.T) {
			src, clone, home := folder(t, map[string]string{"README.md": "# app\n"}), filepath.Join(t.TempDir(), "clone"), t.TempDir()
			if _, err := WriteLine(src, Wanted{Stack: stack}); err != nil {
				t.Fatal(err)
			}
			gitIn(t, src, "init", "-q")
			gitIn(t, src, "add", "-A")
			gitIn(t, src, "commit", "-qm", "The line stands")
			gitIn(t, src, "clone", "-q", src, clone)
			run := func(want int, args ...string) string {
				t.Helper()
				cmd := exec.Command(mise, args...)
				cmd.Dir = clone
				cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + home, "MISE_TRUSTED_CONFIG_PATHS=" + clone, "MISE_YES=1", "NO_COLOR=1", "GOFLAGS=-modcacherw", "GOTOOLCHAIN=local"}
				out, _ := cmd.CombinedOutput()
				if got := cmd.ProcessState.ExitCode(); got != want {
					t.Fatalf("mise %v: exit %d, not %d\n%s", args, got, want, out)
				}
				return string(out)
			}
			run(0, "run", "setup")
			run(0, "run", "check:fast")
			run(0, "run", "check")
			for _, none := range []string{"walk", "deploy", "undo"} {
				if out := run(None, "run", none); !strings.Contains(out, "yet") {
					t.Errorf("%s does not say that there is none: %s", none, out)
				}
			}
			if stack != "python" {
				run(0, "run", "build")
				if out, err := os.ReadDir(filepath.Join(clone, "out")); err != nil || len(out) == 0 {
					t.Errorf("build made nothing: %v", err)
				}
			}
			if left := gitIn(t, clone, "status", "--porcelain"); left != "" {
				t.Errorf("the commands left files that nobody ignores or changed some:\n%s", left)
			}
			f := faults[stack]
			text := read(t, clone, f.file)
			if !strings.Contains(text, f.was) {
				t.Fatalf("there is no %q in %s", f.was, f.file)
			}
			put(t, clone, map[string]string{f.file: strings.Replace(text, f.was, f.is, 1)})
			if out := run(1, "run", "check"); !strings.Contains(out, f.says) {
				t.Errorf("the fault is not named:\n%s", out)
			}
		})
	}
}
