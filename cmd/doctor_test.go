package cmd

import (
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// colours are what the program puts around a text in a terminal, or with FORCE_COLOR=1.
var colours = regexp.MustCompile("\x1b\\[[0-9;]*m")

// doctor returns what `agenity doctor` prints, without colours, on a machine with
// only these programs and with this chepherd.service ("" = none). It fails when
// doctor changes anything there, or calls systemctl.
func doctor(t *testing.T, unit string, programs ...string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", home)
	for _, p := range programs {
		does := "echo 1.0"
		switch p {
		case "systemctl":
			does = `echo "$@" > "$HOME/systemctl was called"`
		case "claude": // nobody is signed in to it
			does = `[ "$1" = --version ] && echo 1.0`
		}
		if err := os.WriteFile(filepath.Join(home, p), []byte("#!/bin/sh\n"+does+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if unit != "" {
		if err := os.MkdirAll(filepath.Dir(serviceFile(home)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(serviceFile(home), []byte(unit), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := contents(t, home)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	nobody, err := os.Open(os.DevNull) // no person answers a question
	if err != nil {
		t.Fatal(err)
	}
	defer nobody.Close()
	stdin, stdout := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = nobody, w
	err = runDoctor(doctorCmd, nil)
	os.Stdin, os.Stdout = stdin, stdout
	w.Close()
	out, _ := io.ReadAll(r)
	if err != nil {
		t.Fatalf("doctor: %v\n%s", err, out)
	}
	if after := contents(t, home); !maps.Equal(before, after) {
		t.Errorf("doctor changed something.\nbefore: %q\nafter:  %q", before, after)
	}
	return colours.ReplaceAllString(string(out), "")
}

func serviceFile(home string) string {
	return filepath.Join(home, ".config", "systemd", "user", "chepherd.service")
}

// contents returns the mode and the content of everything in dir.
func contents(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		var b []byte
		if !d.IsDir() {
			b, err = os.ReadFile(path)
		}
		all[path] = info.Mode().String() + " " + string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestDoctorAsksOnlyForWhatAgenityUses(t *testing.T) {
	out := doctor(t, "")
	for _, want := range []string{"✗ git ", "✗ claude ", "2 of 2 checks failed.", "agenity doctor --install"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	for _, old := range []string{"tmux", "✗ gh ", "service"} {
		if strings.Contains(out, old) {
			t.Errorf("%q in:\n%s", old, out)
		}
	}
}

// The token of a person is in no environment, so whoever runs this in a shell of his
// own reads what is missing.
func TestDoctorSaysWhoMayUseTheTools(t *testing.T) {
	refuses := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	defer refuses.Close()
	t.Setenv("CHEPHERD_MCP_URL", "ws"+strings.TrimPrefix(refuses.URL, "http"))
	t.Setenv("CHEPHERD_TOKEN", "")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	err = runDoctorMCP()
	os.Stdout = stdout
	w.Close()
	out, _ := io.ReadAll(r)
	if err == nil || !strings.Contains(string(out), "run it in an agent") || !strings.Contains(string(out), "set CHEPHERD_TOKEN to your sign-in token") {
		t.Errorf("%v, and it says:\n%s", err, out)
	}
}

// `agenity init` left a service that starts a command that is gone. install.sh
// writes a right one into the same file, with any folder of the person in it.
func TestDoctorFindsTheServiceOfInit(t *testing.T) {
	for line, old := range map[string]bool{
		"ExecStart=/home/ann/.local/bin/chepherd shadow":                                                   true,
		"ExecStart=/home/ann b/.local/bin/chepherd shadow":                                                 true,
		"ExecStart=/usr/local/bin/chepherd run --headless":                                                 false,
		"#ExecStart=/usr/local/bin/chepherd shadow":                                                        false,
		`ExecStart="/home/ann/.local/bin/chepherd" run --cwd "/home/ann/the shadow" --headless`:            false,
		`ExecStart="/home/ann/.local/bin/chepherd" run --cwd "/home/ann/chepherd shadow play" --headless`:  false,
		`ExecStart="/home/ann/.local/bin/chepherd" run --cwd "/home/ann/chepherd daemon notes" --headless`: false,
	} {
		out := doctor(t, "[Service]\nType=simple\n"+line+"\nRestart=on-failure\n", "systemctl")
		if got := strings.Contains(out, "service of an older version"); got != old {
			t.Errorf("%s: called old: %v, want %v\n%s", line, got, old, out)
		}
	}
}

// What doctor says about that service can be followed, also on a Mac, which has
// no systemctl.
func TestDoctorSaysHowToRemoveTheService(t *testing.T) {
	const unit = "[Service]\nExecStart=/usr/bin/chepherd shadow\n"
	out := doctor(t, unit, "systemctl")
	if want := "Run `systemctl --user disable --now chepherd`, then delete " + serviceFile(os.Getenv("HOME")); !strings.Contains(out, want) {
		t.Errorf("no %q in:\n%s", want, out)
	}
	out = doctor(t, unit)
	if want := "Delete " + serviceFile(os.Getenv("HOME")); !strings.Contains(out, want) || strings.Contains(out, "systemctl") {
		t.Errorf("without systemctl: no %q, or systemctl, in:\n%s", want, out)
	}
}

// A service that is left and a sign-in that is missing are nothing to install.
func TestDoctorOffersToInstallOnlyWhatIsMissing(t *testing.T) {
	const unit = "[Service]\nExecStart=/usr/bin/chepherd shadow\n"
	out := doctor(t, unit, "git", "claude")
	if !strings.Contains(out, "2 of 3 checks failed.") || strings.Contains(out, "--install") {
		t.Errorf("doctor says:\n%s", out)
	}
	doctorInstall = true
	t.Cleanup(func() { doctorInstall = false })
	out = doctor(t, unit, "git") // only claude can be installed
	if n := strings.Count(out, "run this command now"); n != 1 {
		t.Errorf("doctor --install asks %d times, want 1:\n%s", n, out)
	}
}
