package runtime

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	gitea "github.com/agenity-org/agenity/connectors/gitea/server"
	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

// standInPodman does with files what podman does with the container of the built-in Git server:
// `there` and `running` are the container, `label` is what it was made with, `image` says that the
// image is loaded. A start changes the folder, as a new version does. With `offline` nothing can be
// loaded, and with `falls` Gitea ends at its start. With `other` somebody else is where it should be:
// then it says so and stays without listening, unless it is `silent`. A `strange` one works in the folder of another Agenity.
const standInPodman = `#!/bin/sh
cd '%[1]s' || exit 1
echo "$*" >> calls
case "$*" in
*' /data/gitea/public/assets '*) while test $# -gt 1; do shift; done; mkdir -p shown; cat > "shown/$1" ;;
*' image exists '*) test -e image ;;
*' pull '*) test ! -e offline || { echo 'Error: no route to host'; exit 125; }; touch image ;;
*' ps -a '*) test ! -e there || echo chepherd-gitea ;;
*' ps '*) test ! -e running || echo chepherd-gitea ;;
*'.Config.Labels'*) cat label ;;
*'.RestartCount'*) if test -e falls; then echo 'true 3'; else echo 'true 0'; fi ;;
*'.Mounts'*) test -e strange && echo /elsewhere/data || echo '%[2]s/data' ;;
*' inspect '*) echo %[3]s ;;
*' stop '*) rm running ;;
*' restart '*) touch anew ;;
*' rm '*) rm -f there running label lost ;;
*' logs '*)
  echo '2026/12/30 22:10:01 cmd/web.go:93:runWeb() [I] Starting'
  test ! -e lost || echo '2026/12/30 22:10:02 cmd/web.go:388:listen() [E] Failed to start server: listen tcp :3000: bind: address already in use'
  test ! -e falls || printf '%%s\n' '2026/12/30 22:10:02 routers/init.go:61:mustInit() [F] ORM engine: the disk is full' 'Received signal 15' ;;
*' run '*)
  touch there running
  test ! -e other || test -e silent || touch lost
  echo "$*" | sed 's/.*--label agenity-git-server=\([^ ]*\).*/\1/' > label
  echo changed >> '%[2]s/data/gitea/gitea.db' ;;
*'user create'*) echo 'Command error: CreateUser: user already exists [name: chepherd-admin]'; exit 1 ;;
esac
`

// containerAddress is an address of this computer that is only for this test until it ends, as a
// container has one of its own. Tests of other processes stand beside this one, and some of them let
// somebody else listen at the port of Gitea for a while. So another port says whose it is.
func containerAddress(t *testing.T) string {
	t.Helper()
	var err error
	for i := 78; i < 255; i++ {
		ip := fmt.Sprintf("127.0.0.%d", i)
		ln, no := net.Listen("tcp", fmt.Sprintf("%s:%d", ip, gitea.Port+1))
		if no == nil {
			t.Cleanup(func() { ln.Close() })
			return ip
		}
		err = no
	}
	t.Skipf("this computer has no second address of its own: %v", err) // macOS
	return ""
}

// withOldGitea is a runtime in the container of scripts/start.sh, whose built-in Git server is
// still that of an earlier Agenity, and the folder of its podman.
func withOldGitea(t *testing.T) (r *Runtime, podman string, h *giteatest.Host) {
	t.Helper()
	r, podman, h, _ = withOldGiteaAndSomebody(t)
	return r, podman, h
}

// withOldGiteaAndSomebody is the same, with a way to do something while the server does not listen.
func withOldGiteaAndSomebody(t *testing.T) (r *Runtime, podman string, h *giteatest.Host, away func(func())) {
	t.Helper()
	podman, h = t.TempDir(), giteatest.Open("", gitea.AdminUser, "markerStored")
	ip := containerAddress(t)
	h.URL = fmt.Sprintf("http://%s:%d", ip, gitea.Port)
	h.Make(gitea.AdminUser+"/shop", false)
	r = &Runtime{stateDir: t.TempDir(), containerRuntime: inPodman()}
	dir := filepath.Join(r.stateDir, "embedded-gitea")
	put(t, filepath.Join(podman, "label"), "\n")
	put(t, filepath.Join(podman, "there"), "")
	put(t, filepath.Join(podman, "running"), "")
	put(t, filepath.Join(dir, "data", "gitea", "gitea.db"), "of 1.21\n")
	put(t, filepath.Join(dir, "credentials.json"), `{"clone_url_base":"http://10.0.0.2:3000","admin_user":"chepherd-admin","admin_pass":"markerStored"}`)
	t.Cleanup(func() { gitTrouble.Store("") })
	return r, podman, h, inAStandInContainer(t, podman, r.stateDir, ip, h)
}

// inAStandInContainer has the folder podman answer as the podman beside which Agenity runs, with h in the container of the built-in Git
// server. away does something while that one does not listen.
func inAStandInContainer(t *testing.T, podman, state, ip string, h *giteatest.Host) (away func(func())) {
	t.Helper()
	answers := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if isThere(filepath.Join(podman, "falls")) || isThere(filepath.Join(podman, "lost")) || !isThere(filepath.Join(podman, "running")) {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if os.Remove(filepath.Join(podman, "anew")) == nil {
			h.StartAnew()
		}
		if name, ok := strings.CutPrefix(req.URL.Path, "/assets/"); ok {
			http.ServeFile(w, req, filepath.Join(podman, "shown", filepath.Base(name)))
			return
		}
		h.ServeHTTP(w, req)
	})
	listens := func() *http.Server {
		t.Helper()
		ln, err := net.Listen("tcp", strings.TrimPrefix(h.URL, "http://"))
		if err != nil {
			t.Skipf("the test needs %s: %v", h.URL, err)
		}
		srv := &http.Server{Handler: answers}
		go srv.Serve(ln)
		t.Cleanup(func() { srv.Close() })
		return srv
	}
	srv := listens()
	away = func(do func()) {
		t.Helper()
		srv.Close()
		do()
		srv = listens()
	}

	inTheContainer(t)
	put(t, filepath.Join(podman, "podman"), fmt.Sprintf(standInPodman, podman, filepath.Join(state, "embedded-gitea"), ip))
	if err := os.Chmod(filepath.Join(podman, "podman"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", podman+":"+os.Getenv("PATH"))
	return away
}

func content(path string) string { b, _ := os.ReadFile(path); return string(b) }

// The folder that an earlier version wrote is copied once, after that one has ended and before the
// new one starts on it, and then its projects get their logins. That happens when Agenity starts,
// and nobody has to do anything.
func TestTheBuiltInGitMovesToTheNewVersion(t *testing.T) {
	r, podman, h := withOldGitea(t)
	withGrace(t, 0)
	dir := filepath.Join(r.stateDir, "embedded-gitea")
	was := os.Stderr
	said := must1(os.Create(filepath.Join(t.TempDir(), "said")))(t)
	os.Stderr = said
	defer func() { os.Stderr = was }()
	r.StartBuiltInGit(false)
	select {
	case <-r.gitServerEnded:
	case <-time.After(time.Minute):
		t.Fatalf("the new version does not run. podman was asked:\n%s", content(filepath.Join(podman, "calls")))
	}
	info := stands(t, r, "")
	os.Stderr = was

	calls := content(filepath.Join(podman, "calls"))
	order := []string{" stop --time 60 chepherd-gitea", " rm -f chepherd-gitea", " pull " + gitea.Image, " run -d "}
	for i, at := 0, 0; i < len(order); i++ {
		next := strings.Index(calls[at:], order[i])
		if next < 0 || strings.Count(calls, order[i]) != 1 {
			t.Fatalf("%q is not there once and in its turn:\n%s", order[i], calls)
		}
		at += next
	}
	for _, line := range strings.Split(calls, "\n") {
		if strings.Contains(line, " run -d ") {
			if !strings.HasSuffix(line, " "+gitea.Image) || !strings.Contains(line, "-e GITEA__service__DISABLE_REGISTRATION=true ") {
				t.Errorf("it starts another image, or strangers can register: %s", line)
			}
			if !strings.Contains(line, "-e GITEA__repository__ALLOW_FORK_WITHOUT_MAXIMUM_LIMIT=false ") || !strings.Contains(line, "-e GITEA__session__PROVIDER=memory ") {
				t.Errorf("an account can make forks, or a page stays open with a login that has ended: %s", line)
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
	if info.CloneURLBase != h.URL {
		t.Errorf("it has another address: %s", info.CloneURLBase)
	}
	settled(t, r, h, "shop")
	if h.May(gitea.AdminUser, "markerStored", its("shop")) != "" {
		t.Error("the password of before goes on")
	}
	if line := content(said.Name()); strings.Count(line, "\n") != 1 || !strings.Contains(line, "To go back: stop Agenity, move "+dir+" away, rename "+kept+" to that") {
		t.Errorf("the log says %q", line)
	}

	// Agenity starts again, once with the container still there and once without.
	startsAnew(r)
	stands(t, r, "")
	if n := strings.Count(content(filepath.Join(podman, "calls")), " run -d "); n != 1 {
		t.Errorf("a container of this version was started %d times", n)
	}
	for _, name := range []string{"there", "running"} {
		if err := os.Remove(filepath.Join(podman, name)); err != nil {
			t.Fatal(err)
		}
	}
	put(t, filepath.Join(podman, "offline"), "") // the image is there
	stands(t, r, "")
	if all := must1(filepath.Glob(dir + "-*"))(t); len(all) != 1 || content(filepath.Join(kept, "data", "gitea", "gitea.db")) != "of 1.21\n" {
		t.Errorf("there is another copy, or it was written again: %q", all)
	}
}

// The container of the version before has the same Gitea and not all settings of this one: it is made
// anew, once, on the folder that is there.
func TestTheContainerIsMadeAnewForItsSettings(t *testing.T) {
	r, podman, _ := withOldGitea(t)
	dir := filepath.Join(r.stateDir, "embedded-gitea")
	put(t, filepath.Join(podman, "label"), gitea.Image+"\n")
	put(t, filepath.Join(dir, "version"), gitea.Version+"\n")
	for range 2 {
		startsAnew(r)
		stands(t, r, "")
		if calls := content(filepath.Join(podman, "calls")); strings.Count(calls, " run -d ") != 1 || strings.Count(calls, " stop ") != 1 {
			t.Fatalf("podman was asked:\n%s", calls)
		}
	}
	if all := must1(filepath.Glob(dir + "-*"))(t); len(all) != 0 {
		t.Errorf("there is a copy of the same version: %q", all)
	}
}

// scripts/stop.sh removes the container with that of Agenity, so mostly only the folder is left.
func TestTheBuiltInGitDoesNotStart(t *testing.T) {
	r, podman, h := withOldGitea(t)
	dir := filepath.Join(r.stateDir, "embedded-gitea")
	for _, name := range []string{"there", "running"} {
		if err := os.Remove(filepath.Join(podman, name)); err != nil {
			t.Fatal(err)
		}
	}
	put(t, filepath.Join(podman, "falls"), "")
	want := "The built-in Git server does not run: Gitea " + gitea.Version + " does not start: ORM engine: the disk is full." +
		" What it had before, as Gitea 1.21 left it, lies in " + dir + "-1.21."
	for range 2 { // the second start does not copy what the first one changed
		_, err := EnsureBuiltInGit(r.stateDir, "shop")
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
		if strings.Contains(line, " run -d ") && !strings.HasSuffix(line, " "+gitea.Image) {
			t.Errorf("another version was started: %s", line)
		}
	}

	if err := os.Remove(filepath.Join(podman, "falls")); err != nil {
		t.Fatal(err)
	}
	stands(t, r, "")
	if got := BuiltInGitTrouble(r.stateDir, h.URL); got != "" {
		t.Errorf("it runs, and the page says %q", got)
	}
}

// The agents are in the same network as the container. One that listens where the server should be gets
// no login, and when it has gone the server is back.
func TestSomebodyElseIsWhereTheContainerShouldBe(t *testing.T) {
	r, podman, h, away := withOldGiteaAndSomebody(t)
	withGrace(t, 0)
	was := gitea.Starts
	gitea.Starts = time.Second
	t.Cleanup(func() { gitea.Starts = was })
	file := func(name string) string { return filepath.Join(podman, name) }
	for _, tc := range []struct {
		name, says string
		with       []string
		started    int
	}{
		{"at its first start", "Failed to start server: listen tcp :3000: bind: address already in use", []string{"other"}, 3},
		{"after podman has started it again", "Failed to start server: listen tcp :3000: bind: address already in use", []string{"other", "lost"}, 2},
		{"and it does not say so", "another program answers at the address", []string{"other", "silent"}, 0},
	} {
		before := strings.Count(content(file("calls")), " run -d ")
		if slices.Contains(tc.with, "silent") {
			startsAnew(r) // Agenity has been started again
		}
		for _, name := range tc.with {
			put(t, file(name), "")
		}
		away(func() {
			other := somebodyAt(t, h.URL, http.StatusOK)
			for _, project := range []string{"shop", ""} { // with "" it is only started
				if _, err := EnsureBuiltInGit(r.stateDir, project); err == nil || !strings.Contains(err.Error(), tc.says) {
					t.Errorf("%s: a person reads %v", tc.name, err)
				}
				if info := theAdmin(t, r); info.Answers() {
					t.Errorf("%s: Agenity takes it for its server", tc.name)
				}
			}
			other.leaves()
		})
		if err := os.Remove(file("other")); err != nil {
			t.Fatal(err)
		}
		if _, err := EnsureBuiltInGit(r.stateDir, "shop"); err != nil {
			t.Errorf("%s: the other one has gone, and it is not back: %v", tc.name, err)
		}
		if n := strings.Count(content(file("calls")), " run -d ") - before; n != tc.started {
			t.Errorf("%s: it was started %d times, want %d", tc.name, n, tc.started)
		}
	}
	calls := content(file("calls"))
	shown := must1(filepath.Glob(filepath.Join(podman, "shown", "*")))(t)
	for _, one := range shown {
		if text := content(one); text == "" || strings.Contains(calls, text) {
			t.Errorf("who sees the processes of the computer reads what it answers with: %q", text)
		}
	}
	if len(shown) == 0 {
		t.Error("nobody asked it who it is")
	}
}

// Without the new version, or without a copy, nothing starts and the folder stays as it is.
func TestTheBuiltInGitStaysAsItIs(t *testing.T) {
	for _, tc := range []struct{ name, file, content, want string }{
		{"no internet", "offline", "", "Gitea " + gitea.Version + " cannot be loaded, and nothing was changed: Error: no route to host."},
		{"no room", "cp", "#!/bin/sh\nfor to; do :; done\nmkdir \"$to\"\necho \"cp: error writing '$to': No space left on device\" >&2\nexit 1\n", "No space left on device"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, podman, _ := withOldGitea(t)
			dir := filepath.Join(r.stateDir, "embedded-gitea")
			put(t, filepath.Join(podman, tc.file), tc.content)
			if err := os.Chmod(filepath.Join(podman, tc.file), 0o755); err != nil {
				t.Fatal(err)
			}
			_, err := EnsureBuiltInGit(r.stateDir, "shop")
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
	if !regexp.MustCompile(`^docker\.io/gitea/gitea:` + regexp.QuoteMeta(gitea.Version) + `@sha256:[0-9a-f]{64}$`).MatchString(gitea.Image) {
		t.Errorf("the image is %s, without its version or its digest", gitea.Image)
	}
	script := string(must1(os.ReadFile("../../scripts/board-real-gitea.sh"))(t))
	line := regexp.MustCompile(`(?m)^version=.*$`).FindString(script)
	cmd := exec.Command("bash", "-s")
	cmd.Dir = "../.."
	cmd.Stdin = strings.NewReader(line + "\necho \"$version\"\n")
	if out, err := cmd.Output(); err != nil || strings.TrimSpace(string(out)) != gitea.Version {
		t.Errorf("the script takes version %q (%v), Agenity starts %s", out, err, gitea.Version)
	}
	if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(gitea.Version) + `\) noted=[0-9a-f]{64} ;;$`).MatchString(script) {
		t.Errorf("the script has no checksum for the program of %s", gitea.Version)
	}
}

// Where nobody was chosen to be the built-in Git server, the one of before does not go on in its container, and what it has stays. Under the
// same name there can be that of another Agenity: that one is left alone.
func TestTheContainerOfTheBuiltInGitEndsWhenNobodyIsChosen(t *testing.T) {
	for _, strange := range []bool{false, true} {
		t.Run(fmt.Sprintf("of another Agenity %v", strange), func(t *testing.T) {
			r, podman, _ := withOldGitea(t)
			if strange {
				put(t, filepath.Join(podman, "strange"), "")
			}
			dir := filepath.Join(r.stateDir, "embedded-gitea")
			login := content(filepath.Join(dir, "credentials.json"))
			startsGitServer(r.stateDir, builtin.Nobody, false)
			endGitServersOfBefore(r.stateDir)
			if isThere(filepath.Join(podman, "there")) != strange {
				t.Errorf("podman was asked:\n%s", content(filepath.Join(podman, "calls")))
			}
			if content(filepath.Join(dir, "data", "gitea", "gitea.db")) != "of 1.21\n" || content(filepath.Join(dir, "credentials.json")) != login {
				t.Error("its folder is not as it was")
			}
			const shop = "http://10.0.0.2:3000/chepherd-admin/shop.git"
			if said := BuiltInGitSilent(shop); !strings.HasPrefix(said, "Gitea, the built-in Git server that has this project, does not run: nobody was chosen") {
				t.Errorf("who works at its project reads %q", said)
			}
		})
	}
}
