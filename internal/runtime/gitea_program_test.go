package runtime

import (
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

const standInToken = "0123456789abcdef0123456789abcdef01234567"

// TestStandInGitea is no test: it is the program gitea for the ones below, which start this
// binary under that name.
func TestStandInGitea(t *testing.T) {
	if os.Getenv("STAND_IN_GITEA") == "" {
		t.Skip("only for the other tests")
	}
	args := os.Args[slices.Index(os.Args, "--")+1:]
	ini, args := args[1], args[2:] // --config <file>
	does := args[min(2, len(args)-1)]
	dir := filepath.Dir(ini)
	note := func(name, text string) {
		f, _ := os.OpenFile(filepath.Join(dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		defer f.Close()
		fmt.Fprintln(f, text)
	}
	is := func(name string) bool { _, err := os.Stat(filepath.Join(dir, name)); return err == nil }
	note("calls", strings.Join(args, " "))
	note("environment", strings.Join(os.Environ(), "\n"))
	switch {
	case is("broken"):
		fmt.Println("generated random password is 'markerNotUsed'\nCommand error: the disk is full")
		os.Exit(1)
	case args[0] == "migrate":
	case does == "create":
		fmt.Println("generated random password is 'markerPassword'")
		if is("user") {
			fmt.Println("Command error: CreateUser: user already exists [name: agenity]")
			os.Exit(1)
		}
		note("user", "agenity")
	case does == "generate-access-token":
		fmt.Println(standInToken)
	case strings.Join(args, " ") == "manager shutdown":
		b, _ := os.ReadFile(filepath.Join(dir, "process"))
		pid, _ := strconv.Atoi(string(b))
		if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	if args[0] != "web" {
		os.Exit(0)
	}
	address, err := giteaAddress(dir)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	for is("slow") {
		time.Sleep(10 * time.Millisecond)
	}
	_ = os.WriteFile(filepath.Join(dir, "process"), []byte(strconv.Itoa(os.Getpid())), 0o600)
	server := giteatest.Open(filepath.Join(dir, "gitea.json"), giteaOwner, standInToken)
	err = http.ListenAndServe(strings.TrimPrefix(address, "http://"), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/repos") {
			note("repositories", r.URL.Path)
		}
		if name, ok := strings.CutPrefix(r.URL.Path, "/assets/"); ok {
			http.ServeFile(w, r, filepath.Join(dir, "custom", "public", "assets", filepath.Base(name)))
			return
		}
		server.ServeHTTP(w, r)
	}))
	// Gitea does not end when another program has its port, only when it is told to.
	fmt.Println("2026/12/31 10:00:00 cmd/web.go:388:listen() [E] Failed to start server:", err)
	told := make(chan os.Signal, 1)
	signal.Notify(told, syscall.SIGTERM)
	select {
	case <-told:
	case <-time.After(time.Minute):
	}
	fmt.Println("[no logger writer]: PID: 7. Background context for manager closed - context canceled - Shutting down.")
	os.Exit(1)
}

// withStandInGitea is a runtime without containers, on a machine that has the program.
func withStandInGitea(t *testing.T) *Runtime {
	t.Helper()
	bin, self := t.TempDir(), must1(os.Executable())(t)
	script := fmt.Sprintf("#!/bin/sh\nSTAND_IN_GITEA=1 exec '%s' -test.run='^TestStandInGitea$' -- \"$@\"\n", self)
	if err := os.WriteFile(filepath.Join(bin, "gitea"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("CHEPHERD_VAULT_MARKER", "marker-secret")
	was := giteaFirstPort
	giteaFirstPort = portForLater()
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &BareExecRuntime{}}
	t.Cleanup(func() { r.endBuiltInGit(); giteaFirstPort = was })
	return r
}

// portForLater is one that nobody has, and that nobody gets either before the test listens there: the system gives those from 32768
// on to whoever asks for any. By chance, as the stand-in of another run of these tests would answer in place of this one.
func portForLater() int {
	for {
		port := 12000 + rand.IntN(20000)
		if ln, err := net.Listen("tcp", fmt.Sprint("127.0.0.1:", port)); err == nil {
			ln.Close()
			return port
		}
	}
}

func must1[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestBuiltInGitWithoutContainers(t *testing.T) {
	r := withStandInGitea(t)
	if besideAgents() {
		t.Skip("this machine has the podman of scripts/start.sh")
	}
	if !r.ReachesEmbeddedGitea() {
		t.Fatal("the program is there, and no built-in Git server is offered")
	}
	if address, _ := r.EmbeddedGitea(); address != "" {
		t.Fatalf("nobody has used it, and it has the address %s", address)
	}
	info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	dir := filepath.Join(r.stateDir, "built-in-git")
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	if info.AdminPass != standInToken || !strings.HasPrefix(info.CloneURLBase, "http://127.0.0.1:") {
		t.Fatalf("got %s and another token than the server gave", info.CloneURLBase)
	}
	if address, login := r.EmbeddedGitea(); address != info.CloneURLBase || login != giteaOwner+":"+standInToken {
		t.Errorf("the account has the address %q", address)
	}
	if read("repositories") != "/api/v1/user/repos\n" {
		t.Errorf("the project was not made: %q", read("repositories"))
	}
	if strings.Contains(read("environment"), "marker-secret") {
		t.Error("the program got a variable of Agenity's environment")
	}
	if strings.Contains(read("calls"), "marker") || strings.Contains(read("calls"), "--password ") {
		t.Errorf("a password stands on a command line: %s", read("calls"))
	}
	for _, name := range []string{"credentials.json", "app.ini"} {
		if mode := must1(os.Stat(filepath.Join(dir, name)))(t).Mode().Perm(); mode != 0o600 {
			t.Errorf("%s can be read by others: %v", name, mode)
		}
	}

	// A second project needs no second server.
	must1(EnsureEmbeddedGitea(r.stateDir, "blog"))(t)
	if n := strings.Count(read("calls"), "web"); n != 1 {
		t.Errorf("the server was started %d times", n)
	}

	// The next start of Agenity finds the same address and the same account.
	r.endBuiltInGit()
	if info.answers() {
		t.Fatal("it runs on after Agenity has ended")
	}
	r.StartBuiltInGit(false)
	for end := time.Now().Add(20 * time.Second); !info.answers(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it does not come back with Agenity")
		}
	}
	if n := strings.Count(read("calls"), "create"); n != 1 {
		t.Errorf("the account was made %d times", n)
	}
}

func TestBuiltInGitComesBackByItself(t *testing.T) {
	r := withStandInGitea(t)
	info := must1(EnsureEmbeddedGitea(r.stateDir, ""))(t)
	giteaMu.Lock()
	pid := giteaRun.cmd.Process.Pid
	giteaMu.Unlock()
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		giteaMu.Lock()
		again := giteaRun != nil && giteaRun.cmd.Process.Pid != pid
		giteaMu.Unlock()
		if again && info.answers() {
			return
		}
		if time.Now().After(end) {
			t.Fatal("it was killed and stays away")
		}
	}
}

// On a small computer, and with new tables after an update, the first answer can take longer than anybody
// waits for it. The server is left to it, whoever asks meanwhile and as often as they ask.
func TestBuiltInGitThatStartsSlowly(t *testing.T) {
	r := withStandInGitea(t)
	info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	starts, hangs := giteaStarts, giteaHangs
	t.Cleanup(func() { r.endBuiltInGit(); giteaStarts, giteaHangs = starts, hangs })
	r.endBuiltInGit()
	giteaStarts = time.Second
	stands := make(chan struct{}, 10)
	OnBuiltInGit(func() { stands <- struct{}{} })
	t.Cleanup(func() { OnBuiltInGit(func() {}) })
	dir := filepath.Join(r.stateDir, "built-in-git")
	begun := func() int { b, _ := os.ReadFile(filepath.Join(dir, "calls")); return strings.Count(string(b), "web") }
	slowly := func(on bool) {
		t.Helper()
		if on {
			put(t, filepath.Join(dir, "slow"), "")
		} else if err := os.Remove(filepath.Join(dir, "slow")); err != nil {
			t.Fatal(err)
		}
	}
	waits := func(n int) {
		t.Helper()
		for range 3 {
			_, err := EnsureEmbeddedGitea(r.stateDir, "shop")
			if err == nil || !strings.Contains(err.Error(), "is still starting") {
				t.Errorf("who needs it hears %v", err)
			}
		}
		if begun() != n || !BuiltInGitStarts(info.CloneURLBase) || BuiltInGitTrouble(r.stateDir, info.CloneURLBase) != "" {
			t.Errorf("it was started %d times, want %d, and a person reads %q", begun(), n, BuiltInGitSilent(info.CloneURLBase))
		}
	}
	comes := func(when string, n int) {
		t.Helper()
		slowly(false)
		select {
		case <-stands:
		case <-time.After(3 * giteaFirstPause):
			t.Fatalf("nobody hears that it stands %s", when)
		}
		if !info.answers() || begun() != n {
			t.Errorf("%s it was started %d times, want %d", when, begun(), n)
		}
	}

	slowly(true)
	other := somebodyAt(t, info.CloneURLBase, http.StatusOK) // it is not the server, whatever it says
	r.StartBuiltInGit(false)
	waits(2)
	other.leaves()
	comes("after the start of Agenity", 2)

	// The same when it ends by itself, and nobody else asks for it.
	slowly(true)
	giteaMu.Lock()
	run := giteaRun
	giteaMu.Unlock()
	_ = syscall.Kill(-run.cmd.Process.Pid, syscall.SIGKILL)
	<-run.ended
	for end := time.Now().Add(3 * giteaFirstPause); begun() < 3 && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
	}
	time.Sleep(2 * giteaStarts)
	comes("after it has ended", 3)

	// One that has never answered after a long time does not start, and gets another try.
	slowly(true)
	r.endBuiltInGit()
	waits(4)
	giteaHangs = 0
	if _, err := EnsureEmbeddedGitea(r.stateDir, "shop"); err == nil || begun() != 5 {
		t.Errorf("one that hangs was started %d times: %v", begun(), err)
	}
}

func TestBuiltInGitThatDoesNotStart(t *testing.T) {
	r := withStandInGitea(t)
	dir := filepath.Join(r.stateDir, "built-in-git")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := EnsureEmbeddedGitea(r.stateDir, "shop")
	if err == nil || !strings.Contains(err.Error(), "the disk is full") || strings.Contains(err.Error(), "marker") {
		t.Fatalf("got %v, want the reason and no password", err)
	}
	// What broke off after the account was made goes on from there.
	if err := os.Remove(filepath.Join(dir, "broken")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "user"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t); info.AdminPass != standInToken {
		t.Error("it has no token")
	}
}

func TestNoBuiltInGitWithoutTheProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &BareExecRuntime{}}
	if r.ReachesEmbeddedGitea() {
		t.Error("there is neither a container nor the program, and it is offered")
	}
	r.StartBuiltInGit(true) // does nothing
}

// Who connects an account means that one: new projects go there and not to the built-in server.
func TestTheAccountForNewProjects(t *testing.T) {
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &BareExecRuntime{}}
	is := func(want string) {
		t.Helper()
		if got := r.DefaultGitAccount(true, ""); got != want {
			t.Errorf("a new project goes to %q, want %q", got, want)
		}
	}
	is("embedded")
	old := &GitProvider{ID: "old", Kind: GitProviderGitHub, RepoURL: "https://github.com", Token: "made-up", Login: "ada", RegisteredAt: time.Unix(1, 0)}
	if err := UpsertGitProvider(r.stateDir, old); err != nil {
		t.Fatal(err)
	}
	is("old")
	builtin := string(GitProviderEmbedded)
	if err := r.ChangeSetup(nil, &builtin, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	is("embedded")
}

// While it starts nobody has to ask it, and whoever would have asked hears when it stands. Its own
// address is in no sentence for a person.
func TestBuiltInGitTellsWhenItStands(t *testing.T) {
	r := withStandInGitea(t)
	stands := make(chan struct{}, 10)
	OnBuiltInGit(func() { stands <- struct{}{} })
	t.Cleanup(func() { OnBuiltInGit(func() {}) })
	hears := func(when string) {
		t.Helper()
		select {
		case <-stands:
		case <-time.After(30 * time.Second):
			t.Fatalf("nobody hears that it stands %s", when)
		}
	}
	info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	hears("after its first start")
	project, dir := info.CloneURLForRepo("shop"), filepath.Join(r.stateDir, "built-in-git")
	refused := func() string {
		return gitRefusal(project, "Connection refused", fmt.Errorf("exit status 128"), true).Words
	}
	if BuiltInGitStarts(project) || !IsBuiltInGit(project) || IsBuiltInGit("https://git.example.org/ann/shop") {
		t.Error("it stands, and it is this one alone")
	}
	if says := refused(); says != "The built-in Git server does not answer now. Try again in a minute." {
		t.Errorf("a person reads %q", says)
	}

	r.endBuiltInGit()
	slow := filepath.Join(dir, "slow")
	if err := os.WriteFile(slow, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r.StartBuiltInGit(false)
	if !BuiltInGitStarts(project) || BuiltInGitStarts("https://git.example.org/ann/shop") {
		t.Error("it starts, and nobody knows it")
	}
	if says := refused(); says != "The built-in Git server is starting. This takes a moment." {
		t.Errorf("a person reads %q", says)
	}
	if _, _, err := r.Mirror(t.Context(), project); err == nil || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("the memory says %v", err)
	}
	select {
	case <-stands:
		t.Fatal("it does not answer, and they hear that it stands")
	case <-time.After(700 * time.Millisecond): // longer than from one look to the next
	}
	if err := os.Remove(slow); err != nil {
		t.Fatal(err)
	}
	hears("after a slow start")
	if BuiltInGitStarts(project) || BuiltInGitSilent("https://git.example.org/ann/shop") != "" {
		t.Error("it stands, and they say that it starts")
	}
	must1(EnsureEmbeddedGitea(r.stateDir, "blog"))(t) // it stands already
	if len(stands) != 0 {
		t.Error("they hear it again without a start")
	}

	// It ends by itself. It starts again, and everybody knows it.
	giteaMu.Lock()
	pid := giteaRun.cmd.Process.Pid
	giteaMu.Unlock()
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	for end := time.Now().Add(giteaFirstPause / 2); !BuiltInGitStarts(project); time.Sleep(10 * time.Millisecond) { // before the next one is started
		if time.Now().After(end) {
			t.Fatal("it has ended, and nobody knows it")
		}
	}
	hears("after it has ended")

	// It cannot start: that is a reason, and no "in a moment".
	r.endBuiltInGit()
	giteaTrouble.Store("The built-in Git server does not run: the disk is full.")
	t.Cleanup(func() { giteaTrouble.Store("") })
	giteaComes.Store(true)
	if BuiltInGitStarts(project) || refused() != "The built-in Git server does not run: the disk is full." {
		t.Errorf("a person reads %q", refused())
	}
}
