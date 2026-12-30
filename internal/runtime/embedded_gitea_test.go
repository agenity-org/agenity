package runtime

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// standInPodman does with files what podman does with the container of the built-in Git server:
// `there` and `running` are the container, `label` is what it was made with, `image` says that the
// image is loaded. A start changes the folder, as a new version does. With `offline` nothing can be
// loaded, and with `falls` Gitea ends at its start.
const standInPodman = `#!/bin/sh
cd '%[1]s' || exit 1
echo "$*" >> calls
case "$*" in
*' image exists '*) test -e image ;;
*' pull '*) test ! -e offline || { echo 'Error: no route to host'; exit 125; }; touch image ;;
*' ps -a '*) test ! -e there || echo chepherd-gitea ;;
*' ps '*) test ! -e running || echo chepherd-gitea ;;
*'.Config.Labels'*) cat label ;;
*'.RestartCount'*) if test -e falls; then echo 'true 3'; else echo 'true 0'; fi ;;
*' inspect '*) echo 127.0.0.78 ;;
*' stop '*) rm running ;;
*' rm '*) rm -f there running label ;;
*' logs '*) printf '%%s\n' '2026/12/30 22:10:01 cmd/web.go:93:runWeb() [I] Starting' '2026/12/30 22:10:02 routers/init.go:61:mustInit() [F] ORM engine: the disk is full' 'Received signal 15' ;;
*' run '*)
  touch there running
  echo "$*" | sed 's/.*--label agenity-git-server=\([^ ]*\).*/\1/' > label
  echo changed >> '%[2]s/data/gitea/gitea.db' ;;
*'user create'*) echo 'Command error: CreateUser: user already exists [name: chepherd-admin]'; exit 1 ;;
esac
`

// withOldGitea is a runtime in the container of scripts/start.sh, whose built-in Git server is
// still that of an earlier Agenity, and the folder of its podman.
func withOldGitea(t *testing.T) (r *Runtime, podman string) {
	t.Helper()
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.78:%d", giteaInternalPort))
	if err != nil {
		t.Skipf("the test needs 127.0.0.78:%d: %v", giteaInternalPort, err)
	}
	podman = t.TempDir()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if isThere(filepath.Join(podman, "falls")) || !isThere(filepath.Join(podman, "running")) {
			w.WriteHeader(http.StatusBadGateway)
		}
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })

	inTheContainer(t)
	r = &Runtime{stateDir: t.TempDir(), containerRuntime: &PodmanRuntime{}}
	dir := filepath.Join(r.stateDir, "embedded-gitea")
	put(t, filepath.Join(podman, "podman"), fmt.Sprintf(standInPodman, podman, dir))
	if err := os.Chmod(filepath.Join(podman, "podman"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", podman+":"+os.Getenv("PATH"))
	put(t, filepath.Join(podman, "label"), "\n")
	put(t, filepath.Join(podman, "there"), "")
	put(t, filepath.Join(podman, "running"), "")
	put(t, filepath.Join(dir, "data", "gitea", "gitea.db"), "of 1.21\n")
	put(t, filepath.Join(dir, "credentials.json"), `{"clone_url_base":"http://10.0.0.2:3000","admin_user":"chepherd-admin","admin_pass":"markerStored"}`)
	giteaCached = nil
	t.Cleanup(func() { giteaCached = nil; giteaTrouble.Store("") })
	return r, podman
}

func content(path string) string { b, _ := os.ReadFile(path); return string(b) }

// The folder that an earlier version wrote is copied once, after that one has ended and before the
// new one starts on it. That happens when Agenity starts, and nobody has to do anything.
func TestTheBuiltInGitMovesToTheNewVersion(t *testing.T) {
	r, podman := withOldGitea(t)
	dir := filepath.Join(r.stateDir, "embedded-gitea")
	was := os.Stderr
	said := must1(os.Create(filepath.Join(t.TempDir(), "said")))(t)
	os.Stderr = said
	defer func() { os.Stderr = was }()
	r.StartBuiltInGit(false)
	for end := time.Now().Add(20 * time.Second); content(filepath.Join(dir, "version")) != giteaVersion+"\n"; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the new version does not run. podman was asked:\n%s", content(filepath.Join(podman, "calls")))
		}
	}
	info := must1(EnsureEmbeddedGitea(r.stateDir, ""))(t) // waits until that is done
	os.Stderr = was

	calls := content(filepath.Join(podman, "calls"))
	order := []string{" stop --time 60 chepherd-gitea", " rm -f chepherd-gitea", " pull " + giteaImage, " run -d "}
	for i, at := 0, 0; i < len(order); i++ {
		next := strings.Index(calls[at:], order[i])
		if next < 0 || strings.Count(calls, order[i]) != 1 {
			t.Fatalf("%q is not there once and in its turn:\n%s", order[i], calls)
		}
		at += next
	}
	for _, line := range strings.Split(calls, "\n") {
		if strings.Contains(line, " run -d ") {
			if !strings.HasSuffix(line, " "+giteaImage) || !strings.Contains(line, "-e GITEA__service__DISABLE_REGISTRATION=true ") {
				t.Errorf("it starts another image, or strangers can register: %s", line)
			}
			if strings.Contains(line, " -p ") || strings.Contains(line, "--publish") {
				t.Errorf("it is reached from outside: %s", line)
			}
		}
	}

	kept := dir + "-1.21"
	if got := content(filepath.Join(kept, "data", "gitea", "gitea.db")); got != "of 1.21\n" {
		t.Errorf("the copy has %q", got)
	}
	if !strings.Contains(content(filepath.Join(kept, "credentials.json")), "markerStored") {
		t.Error("the copy lacks the password, so nobody can go back")
	}
	if got := content(filepath.Join(dir, "data", "gitea", "gitea.db")); got != "of 1.21\nchanged\n" {
		t.Errorf("the new version has %q", got)
	}
	if info.AdminPass != "markerStored" || info.CloneURLBase != "http://127.0.0.78:3000" {
		t.Errorf("it has another account or address: %s", info.CloneURLBase)
	}
	if line := content(said.Name()); strings.Count(line, "\n") != 1 || !strings.Contains(line, "To go back: stop Agenity, move "+dir+" away, rename "+kept+" to that") {
		t.Errorf("the log says %q", line)
	}

	// Agenity starts again, once with the container still there and once without.
	giteaCached = nil
	must1(EnsureEmbeddedGitea(r.stateDir, ""))(t)
	if n := strings.Count(content(filepath.Join(podman, "calls")), " run -d "); n != 1 {
		t.Errorf("a container of this version was started %d times", n)
	}
	for _, name := range []string{"there", "running"} {
		if err := os.Remove(filepath.Join(podman, name)); err != nil {
			t.Fatal(err)
		}
	}
	put(t, filepath.Join(podman, "offline"), "") // the image is there
	must1(EnsureEmbeddedGitea(r.stateDir, ""))(t)
	if all := must1(filepath.Glob(dir + "-*"))(t); len(all) != 1 || content(filepath.Join(kept, "data", "gitea", "gitea.db")) != "of 1.21\n" {
		t.Errorf("there is another copy, or it was written again: %q", all)
	}
}

// scripts/stop.sh removes the container with that of Agenity, so mostly only the folder is left.
func TestTheBuiltInGitDoesNotStart(t *testing.T) {
	r, podman := withOldGitea(t)
	dir := filepath.Join(r.stateDir, "embedded-gitea")
	for _, name := range []string{"there", "running"} {
		if err := os.Remove(filepath.Join(podman, name)); err != nil {
			t.Fatal(err)
		}
	}
	put(t, filepath.Join(podman, "falls"), "")
	want := "The built-in Git server does not run: Gitea " + giteaVersion + " does not start: ORM engine: the disk is full." +
		" What it had before, as Gitea 1.21 left it, lies in " + dir + "-1.21."
	for range 2 { // the second start does not copy what the first one changed
		_, err := EnsureEmbeddedGitea(r.stateDir, "shop")
		if err == nil || err.Error() != want {
			t.Fatalf("got  %v\nwant %s", err, want)
		}
		if got := content(filepath.Join(dir+"-1.21", "data", "gitea", "gitea.db")); got != "of 1.21\n" {
			t.Fatalf("the copy has %q", got)
		}
		if isThere(filepath.Join(podman, "there")) {
			t.Fatal("podman starts it again and again")
		}
	}
	if got := BuiltInGitTrouble(r.stateDir, "http://10.0.0.2:3000"); got != want {
		t.Errorf("the page says %q", got)
	}
	if got := BuiltInGitTrouble(r.stateDir, "https://git.example.org"); got != "" {
		t.Errorf("of another server the page says %q", got)
	}
	for _, line := range strings.Split(content(filepath.Join(podman, "calls")), "\n") {
		if strings.Contains(line, " run -d ") && !strings.HasSuffix(line, " "+giteaImage) {
			t.Errorf("another version was started: %s", line)
		}
	}

	if err := os.Remove(filepath.Join(podman, "falls")); err != nil {
		t.Fatal(err)
	}
	must1(EnsureEmbeddedGitea(r.stateDir, ""))(t)
	if got := BuiltInGitTrouble(r.stateDir, "http://127.0.0.78:3000"); got != "" {
		t.Errorf("it runs, and the page says %q", got)
	}
}

// Without the new version, or without a copy, nothing starts and the folder stays as it is.
func TestTheBuiltInGitStaysAsItIs(t *testing.T) {
	for _, tc := range []struct{ name, file, content, want string }{
		{"no internet", "offline", "", "Gitea " + giteaVersion + " cannot be loaded, and nothing was changed: Error: no route to host."},
		{"no room", "cp", "#!/bin/sh\nfor to; do :; done\nmkdir \"$to\"\necho \"cp: error writing '$to': No space left on device\" >&2\nexit 1\n", "No space left on device"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, podman := withOldGitea(t)
			dir := filepath.Join(r.stateDir, "embedded-gitea")
			put(t, filepath.Join(podman, tc.file), tc.content)
			if err := os.Chmod(filepath.Join(podman, tc.file), 0o755); err != nil {
				t.Fatal(err)
			}
			_, err := EnsureEmbeddedGitea(r.stateDir, "shop")
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "nothing was changed") {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
			if calls := content(filepath.Join(podman, "calls")); strings.Contains(calls, " run -d ") {
				t.Errorf("something was started:\n%s", calls)
			}
			if got := content(filepath.Join(dir, "data", "gitea", "gitea.db")); got != "of 1.21\n" {
				t.Errorf("the folder has %q", got)
			}
			if all := must1(filepath.Glob(dir + "-*"))(t); len(all) != 0 {
				t.Errorf("there is half a copy: %q", all)
			}
		})
	}
}

// The version stands in one place, and the script that tries it out takes it from there.
func TestOneVersionOfTheBuiltInGit(t *testing.T) {
	if !regexp.MustCompile(`^docker\.io/gitea/gitea:` + regexp.QuoteMeta(giteaVersion) + `@sha256:[0-9a-f]{64}$`).MatchString(giteaImage) {
		t.Errorf("the image is %s, without its version or its digest", giteaImage)
	}
	script := string(must1(os.ReadFile("../../scripts/board-real-gitea.sh"))(t))
	line := regexp.MustCompile(`(?m)^version=.*$`).FindString(script)
	cmd := exec.Command("bash", "-s")
	cmd.Dir = "../.."
	cmd.Stdin = strings.NewReader(line + "\necho \"$version\"\n")
	if out, err := cmd.Output(); err != nil || strings.TrimSpace(string(out)) != giteaVersion {
		t.Errorf("the script takes version %q (%v), Agenity starts %s", out, err, giteaVersion)
	}
	if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(giteaVersion) + `\) noted=[0-9a-f]{64} ;;$`).MatchString(script) {
		t.Errorf("the script has no checksum for the program of %s", giteaVersion)
	}
}
