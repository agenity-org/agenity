package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// aLeadInItsClone starts a lead here, in a clone of Agenity whose repository has an account.
func (a *afar) aLeadInItsClone(r *Runtime) Caller {
	a.t.Helper()
	a.folder = filepath.Join(a.state, "workspaces", "demo")
	write(a.t, filepath.Join(a.folder, "x"), "")
	clones, _ := json.Marshal(map[string][]string{"demo": {GitServer(a.git)}})
	write(a.t, cloneServersPath(a.state), string(clones))
	info, _, err := r.Spawn(SpawnSpec{Name: "boss", AgentSlug: "claude-code", Cwd: a.folder, RepoURL: a.git, ClaudeTokenID: "work"})
	if err != nil {
		a.t.Fatal(err)
	}
	return Caller{ID: info.AgentID, Name: "boss"}
}

// helps starts a helper of a lead. Nobody says where.
func (a *afar) helps(r *Runtime, by Caller, name string) *SessionInfo {
	a.t.Helper()
	info, _, err := r.SpawnFor(by, SpawnSpec{Name: name, AgentSlug: "claude-code", Team: "one"})
	if err != nil {
		a.t.Fatal(err)
	}
	return info
}

// signsIn answers the question for an account, and types this into the window.
func (a *afar) signsIn(r *Runtime, account, types string) *ClaudeLogin {
	a.t.Helper()
	l, err := r.StartLoginThere("", account)
	if err != nil {
		a.t.Fatal(err)
	}
	if types != "" {
		a.shows(l.Session, "Paste code")
		if _, err := l.Session.Write([]byte(types + "\r")); err != nil {
			a.t.Fatal(err)
		}
	}
	select {
	case <-l.over:
	case <-time.After(20 * time.Second):
		a.t.Fatalf("the window does not end: %s", l.Session.RingSnapshot())
	}
	return l
}

func (a *afar) ordered() int {
	a.there.mu.Lock()
	defer a.there.mu.Unlock()
	return len(a.there.orders)
}

// An agent on an account that nobody has signed in to in the cluster works here, and the page asks
// once for the account, however many agents are on it. After the sign-in in a small container, which
// goes away again, the next one starts there and finds it.
func TestNobodyWaitsForASignInInTheCluster(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	disks := a.hasFoldersOfItsOwn(r)
	boss := a.aLeadInItsClone(r)
	for _, name := range []string{"ada", "bob"} {
		if info := a.helps(r, boss, name); info.Where != "" || info.Cwd != a.folder {
			t.Errorf("%s starts in %q, in the folder %q", name, info.Where, info.Cwd)
		}
	}
	if where := r.StartsIn("kubernetes", &SpawnSpec{AgentSlug: "claude-code", ClaudeTokenID: "work", ByPerson: true}); where != "here" {
		t.Errorf("one that a person starts goes to %q", where)
	}
	if where := r.StartsIn("kubernetes", &SpawnSpec{AgentSlug: "opencode"}); where != "kubernetes" {
		t.Errorf("OpenCode needs no sign-in, and goes to %q", where)
	}
	if n := a.ordered(); n != 0 {
		t.Fatalf("%d containers were ordered, and wait for a person", n)
	}
	asks := func() (all []string) {
		for _, one := range r.SignInsThere("") {
			all = append(all, one.Account+": "+strings.Join(one.Agents, " "))
			if len(one.Waits) > 0 {
				t.Errorf("they work, and it says that these wait: %q", one.Waits)
			}
		}
		return all
	}
	if got := asks(); !slices.Equal(got, []string{"work: ada bob boss", "newest: "}) {
		t.Errorf("the page asks %q", got)
	}

	l := a.signsIn(r, "work", "max")
	if over, is := l.Over(); !over || !is {
		t.Fatalf("over %v, signed in %v: %s", over, is, l.Session.RingSnapshot())
	}
	if text := string(l.Session.RingSnapshot()); !strings.Contains(text, `for all agents of the account "ann@example.org" in the cluster`) {
		t.Errorf("the window says %s", text)
	}
	if o := a.there.orders[0]; o.SignIn != "work" || !strings.HasPrefix(o.Name, r.farName()) || len(o.Settings) != 1 {
		t.Errorf("the order is %+v", o)
	}
	if left := a.there.runs(); len(left) != 0 {
		t.Errorf("still there: %q", left)
	}
	if b, _ := os.ReadFile(filepath.Join(disks, "work", signInFileName)); string(b) != "max" {
		t.Errorf("on the disk of the account is %q", b)
	}
	if got := asks(); !slices.Equal(got, []string{"newest: "}) {
		t.Errorf("after it the page asks %q", got)
	}
	info := a.helps(r, boss, "cid")
	if info.Where != "kubernetes" || info.ClaudeAccount != "work" {
		t.Fatalf("the next one starts in %q on %q", info.Where, info.ClaudeAccount)
	}
	s, _ := r.Get("cid")
	a.shows(s, "I am cid")
	if text := string(s.RingSnapshot()); strings.Contains(text, "Paste code") {
		t.Errorf("somebody has to sign in once more: %s", text)
	}

	// Whoever presses the button again, on another device, reads that it is done. The stand-in has one
	// computer, so the agent makes room first.
	if err := r.Stop("cid"); err != nil {
		t.Fatal(err)
	}
	if over, is := a.signsIn(r, "work", "").Over(); !over || !is {
		t.Errorf("a second window: over %v, signed in %v", over, is)
	}
	// The note outlives Agenity.
	r = a.daemon()
	a.hasFoldersOfItsOwn(r)
	if got := asks(); !slices.Equal(got, []string{"newest: "}) {
		t.Errorf("after a restart the page asks %q", got)
	}
}

// Whoever signs in as somebody else reads as whom the agents work, and nothing is kept. So it is when
// the window is closed, and when a wrong code was typed.
func TestASignInInTheClusterThatDoesNotCount(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	disks := a.hasFoldersOfItsOwn(r)
	for types, says := range map[string]string{
		"max bob@example.org": `You signed in as bob@example.org, but this is the account "ann@example.org", and its agents work as ann@example.org.`,
		"wrong":               "",
	} {
		l := a.signsIn(r, "work", types)
		if _, is := l.Over(); is || !strings.Contains(strings.NewReplacer("\r\n", " ").Replace(string(l.Session.RingSnapshot())), says) {
			t.Errorf("%s: signed in %v, and the window says %s", types, is, l.Session.RingSnapshot())
		}
		if isThere(filepath.Join(disks, "work", signInFileName)) {
			t.Errorf("%s: a sign-in is on the disk", types)
		}
	}
	l, err := r.StartLoginThere("", "work")
	if err != nil {
		t.Fatal(err)
	}
	a.shows(l.Session, "Paste code")
	l.End()
	if left := a.there.runs(); len(left) != 0 || r.signedInThere("work") || len(r.SignInsThere("")) != 2 {
		t.Errorf("after the window was closed: %q run, signed in %v, %+v", left, r.signedInThere("work"), r.SignInsThere(""))
	}
	for _, no := range []string{"gone", "host", "", "../x"} {
		if _, err := r.StartLoginThere("", no); err == nil {
			t.Errorf("a window for %q", no)
		}
	}
	a.there.full.Store(true)
	if _, err := r.StartLoginThere("", "work"); err == nil || !strings.Contains(err.Error(), "The cluster is full.") {
		t.Errorf("a full cluster says %v", err)
	}
	if err := r.ChangeSetup(&[]string{"here"}, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := r.SignInsThere(""); len(got) != 0 {
		t.Errorf("no agent may run there, and the page asks %+v", got)
	}
}

// Agenity ends while a window is open. The next one takes the container away.
func TestAWindowThatAgenityLeftIsTakenAway(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	a.hasFoldersOfItsOwn(r)
	l, err := r.StartLoginThere("", "work")
	if err != nil {
		t.Fatal(err)
	}
	a.shows(l.Session, "Paste code")
	r.sweep("kubernetes")
	if left := a.there.runs(); len(left) != 1 {
		t.Fatalf("while it is open there are %q", left)
	}
	r = a.daemon()
	a.hasFoldersOfItsOwn(r)
	if err := r.LoadAgents(t.Context(), true); err != nil { // before that it knows of no container whose it is
		t.Fatal(err)
	}
	r.sweep("kubernetes")
	if left := a.there.runs(); len(left) != 0 {
		t.Errorf("the next Agenity leaves %q", left)
	}
}

// Where no agent may run here, one on Claude goes there and asks in its terminal, and the page asks
// too. When its sign-in there has ended since, the question is there again.
func TestAnAgentThatCanOnlyRunInTheCluster(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	disks := a.hasFoldersOfItsOwn(r)
	if err := r.ChangeSetup(&[]string{"kubernetes"}, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	spec := SpawnSpec{Name: "ada", AgentSlug: "claude-code", ClaudeTokenID: "work", RepoURL: a.git}
	if spec.Where = r.StartsIn(r.PlaceFor(spec.AgentSlug), &spec); spec.Where != "kubernetes" {
		t.Fatalf("it goes to %q", spec.Where)
	}
	if _, _, err := r.Spawn(spec); err != nil {
		t.Fatal(err)
	}
	s, _ := r.Get("ada")
	a.shows(s, "Paste code")
	waits := func() bool {
		asks := r.SignInsThere("")
		return len(asks) == 2 && asks[0].Account == "work" && slices.Equal(asks[0].Agents, []string{"ada"}) && slices.Equal(asks[0].Waits, []string{"ada"})
	}
	until(t, "the page asks for the account that it waits for", waits)
	if _, err := s.Write([]byte("max\r")); err != nil {
		t.Fatal(err)
	}
	a.shows(s, "I am ada")
	until(t, "nobody is asked any more", func() bool { return r.signedInThere("work") && len(r.SignInsThere("")) == 1 })
	if err := r.Stop("ada"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(disks, "work", signInFileName)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Spawn(spec); err != nil {
		t.Fatal(err)
	}
	until(t, "the page asks again", waits)
}

// A lead in the cluster has no folder here that it could share. A helper that has to stay here gets a
// clone of the repository of its lead, on a branch of its own.
func TestAHelperThatStaysHereForALeadInTheCluster(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	a.hasFoldersOfItsOwn(r)
	a.signsIn(r, "work", "max")
	lead, _, err := r.Spawn(SpawnSpec{Name: "boss", AgentSlug: "claude-code", Where: "kubernetes", RepoURL: a.git, ClaudeTokenID: "work"})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := r.Get("boss")
	a.shows(s, "I am boss")
	info, s, err := r.SpawnFor(Caller{ID: lead.AgentID, Name: "boss"}, SpawnSpec{Name: "ada", AgentSlug: "claude-code", Team: "one", ClaudeTokenID: "newest"})
	if err != nil {
		t.Fatal(err)
	}
	a.shows(s, "I am ada")
	if info.Where != "" || info.Cwd == "" || info.Branch != "agenity/ada" || info.RepoURL != strings.TrimSuffix(a.git, ".git") || !isThere(filepath.Join(info.Cwd, "README.md")) {
		t.Errorf("it works in %q, in %q, on %q of %q", info.Where, info.Cwd, info.Branch, info.RepoURL)
	}
	if b, err := os.ReadFile(filepath.Join(info.Cwd, ".git", "config")); err != nil || strings.Contains(string(b), gitPassword) || !strings.Contains(string(b), "helper") {
		t.Errorf("its clone has the settings %s (%v)", b, err)
	}
	if projects, err := r.Projects(); err != nil || len(projects) != 0 {
		t.Errorf("the projects of the person: %+v, %v", projects, err)
	}
}

// An agent in the cluster waits for a sign-in while another Agenity comes. That one asks for it too.
func TestTheNextAgenityAsksForASignInToo(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	a.hasFoldersOfItsOwn(r)
	if _, _, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes", ClaudeTokenID: "work", RepoURL: a.git}); err != nil {
		t.Fatal(err)
	}
	s, _ := r.Get("ada")
	a.shows(s, "Paste code")
	waits := func() bool {
		return slices.ContainsFunc(r.SignInsThere(""), func(one SignInThere) bool { return one.Account == "work" && slices.Equal(one.Waits, []string{"ada"}) })
	}
	until(t, "the page asks", waits)
	r.Shutdown(5 * time.Second)
	r = a.daemon()
	a.hasFoldersOfItsOwn(r)
	comeBack(t, r, 1)
	until(t, "the page asks again", waits)
	until(t, "the card says it", func() bool { return farStateOf(r, "ada").State == "sign_in" })
	s, _ = r.Get("ada")
	if _, err := s.Write([]byte("max\r")); err != nil {
		t.Fatal(err)
	}
	a.shows(s, "I am ada")
	until(t, "nobody is asked any more", func() bool { return r.signedInThere("work") && !waits() })
}

// What becomes of a sign-in in the window hangs on what is said about it. Without an answer of Agenity, which ends just
// then, it stays, and nothing is said about it that nobody knows.
func TestASignInThatNobodyHasJudged(t *testing.T) {
	bin, home := t.TempDir(), t.TempDir()
	did := filepath.Join(home, "did")
	write(t, filepath.Join(bin, "claude"), "#!/bin/sh\necho \"$*\" >> "+did+"\n[ \"$2\" != status ] || [ -f "+home+"/in ] || exit 1\n[ \"$2\" != login ] || : > "+home+"/in\n")
	write(t, filepath.Join(bin, "curl"), "#!/bin/sh\ncat > /dev/null\ncat "+home+"/says\n")
	for _, name := range []string{"claude", "curl"} {
		ok(t, os.Chmod(filepath.Join(bin, name), 0o755))
	}
	window := func(says string) (code int, out, all string) {
		write(t, filepath.Join(home, "says"), says)
		_, _ = os.Remove(did), os.Remove(filepath.Join(home, "in"))
		cmd := exec.Command("bash", "-c", farSignIn)
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin", "AGENITY_HOME=http://nobody", "AGENITY_ACCOUNT=ann"}
		cmd.Dir = home
		b, _ := cmd.CombinedOutput()
		return cmd.ProcessState.ExitCode(), string(b), mustRead(t, did)
	}
	if code, out, all := window("yes"); code != 0 || strings.Contains(all, "logout") {
		t.Errorf("code %d, it did %s and says %s", code, all, out)
	}
	if code, out, all := window("You signed in as bob."); code != 1 || !strings.Contains(all, "auth logout") || !strings.HasSuffix(out, "You signed in as bob.\n") {
		t.Errorf("code %d, it did %s and says %s", code, all, out)
	}
	if code, out, all := window(""); code != 1 || strings.Contains(all, "logout") {
		t.Errorf("nobody has said anything against it. Code %d, it did %s and says %s", code, all, out)
	}

	r := newAfar(t).daemon()
	for said, says := range map[string]string{
		"":                    "Claude Code did not say who has signed in, so this sign-in does not count and is taken away again. Try it once more.",
		`{"loggedIn": false}`: "Nobody is signed in to Claude here.",
		`{"loggedIn": true}`:  "yes",
	} {
		w := httptest.NewRecorder()
		sign := &signRun{account: "work"}
		r.signHome(w, httptest.NewRequest(http.MethodPost, "/signed-in", strings.NewReader(said)), sign)
		if w.Body.String() != says || sign.done != (says == "yes") {
			t.Errorf("to %q it says %q, signed in %v", said, w.Body, sign.done)
		}
	}
}
