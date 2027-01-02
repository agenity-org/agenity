package connectors

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheAddressOfAFolderInARepository(t *testing.T) {
	for typed, want := range map[string]string{
		"https://git.example.com/anna/hills":                            "https://git.example.com/anna/hills  .",
		" https://git.example.com/anna/hills.git/ ":                     "https://git.example.com/anna/hills.git  .",
		"https://git.example.com/anna/many#hills":                       "https://git.example.com/anna/many  hills",
		"https://git.example.com/anna/many/tree/main/voices/hills":      "https://git.example.com/anna/many main voices/hills",
		"https://git.example.com/a/b/many/-/tree/v2/hills/":             "https://git.example.com/a/b/many v2 hills",
		"https://git.example.com/anna/many/src/branch/main/hills":       "https://git.example.com/anna/many main hills",
		"http://git.example.com/anna/hills":                             "",
		"git@git.example.com:anna/hills.git":                            "",
		"file:///etc":                                                   "",
		"https://anna:word@git.example.com/anna/hills":                  "",
		"https://git.example.com/anna/many#../../etc":                   "",
		"https://git.example.com/anna/many/tree/--upload-pack=touch/it": "",
		"https://10.0.0.1/anna/hills":                                   "https://10.0.0.1/anna/hills  .", // a server at home
		"https://localhost:8443/a/b":                                    "",
		"https://git.localhost./a/b":                                    "",
		"https://127.0.0.1/a/b":                                         "",
		"https://127.1/a/b":                                             "",
		"https://2130706433/a/b":                                        "",
		"https://0x7f.1/a/b":                                            "",
		"https://[::1]/a/b":                                             "",
		"https://[::ffff:127.0.0.1]/a/b":                                "",
		"https://169.254.169.254/latest/meta-data":                      "",
		"": "",
	} {
		repo, ref, folder, err := repository(typed)
		if got := strings.Join([]string{repo, ref, folder}, " "); want == "" && err == nil || want != "" && (err != nil || got != want) {
			t.Errorf("%q: %q %v", typed, got, err)
		}
	}
}

func TestAFolderOutOfARepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git here")
	}
	dir := t.TempDir()
	write := func(name, is string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(is), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("README.md", "many")
	write("voices/hills/connector.yaml", "kind: connector\n")
	write("voices/hills/bin/run", "#!/bin/sh\n")
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Anna", "-c", "user.email=anna@example.com", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("add", ".")
	git("commit", "-q", "-m", "one")
	protocol = "file"
	t.Cleanup(func() { protocol = "https" })

	files, err := Fetch(t.Context(), "file://"+dir+"#voices/hills")
	if err != nil || len(files) != 2 || string(files["bin/run"]) != "#!/bin/sh\n" {
		t.Errorf("%v %v", files, err)
	}
	for at, want := range map[string]string{
		"file://" + dir:                 "there is no file connector.yaml in it. Name the folder that has one",
		"file://" + dir + "#nothing":    "there is no folder nothing in this repository",
		"file://" + dir + "/not/at/all": "cannot be fetched",
	} {
		if _, err := Fetch(t.Context(), at); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", at, err)
		}
	}
}

// Whoever fetches one for somebody who waits says what stands there when the time is over.
func TestARepositoryThatDoesNotCome(t *testing.T) {
	ctx, cancel := context.WithTimeoutCause(t.Context(), 0, errors.New("it has not come"))
	defer cancel()
	if _, err := Fetch(ctx, "https://git.example.com/anna/voices"); err == nil || err.Error() != "https://git.example.com/anna/voices cannot be fetched: it has not come" {
		t.Error(err)
	}
}

// Whoever has a repository does not send git on to another server.
func TestARepositoryThatLeadsOn(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git here")
	}
	protocol = "http"
	t.Cleanup(func() { protocol = "https" })
	asked := make(chan string, 10)
	inside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked <- r.URL.String(); w.WriteHeader(404) }))
	defer inside.Close()
	outside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, inside.URL+r.URL.Path+"?"+r.URL.RawQuery, http.StatusFound)
	}))
	defer outside.Close()
	_, err := Fetch(t.Context(), outside.URL+"/anna/hills")
	if err == nil {
		t.Error("it was fetched")
	}
	select {
	case at := <-asked:
		t.Errorf("another server was asked for %s (%v)", at, err)
	default:
	}
}
