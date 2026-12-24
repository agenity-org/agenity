package runtime

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// asPerson lets the daemon believe that somebody with this number runs it.
func asPerson(t *testing.T, uid, gid int) {
	t.Helper()
	was := daemonUser
	daemonUser = func() (int, int) { return uid, gid }
	t.Cleanup(func() { daemonUser = was })
}

// The daemon writes into the home of an agent as long as the agent lives, and the agent
// into the folder of the person. So both have one number, where podman or docker does not
// see to it by itself.
func TestAnAgentHasTheNumberOfThePerson(t *testing.T) {
	engines(t, "yes", "yes")
	for _, c := range []struct {
		name           string
		uid            int
		system         string
		beside         bool
		podman, docker string
	}{
		{name: "a person", uid: 1001, podman: " --user 1001:100 --userns=keep-id ", docker: " --user 1001:100 "},
		{name: "a person with the number of the image's user", uid: 1000, podman: " --user 1000:100 --userns=keep-id ", docker: " --user 1000:100 "},
		{name: "root, which an agent never is", uid: 0},
		{name: "the daemon beside the agents, with their number", uid: 1000, beside: true},
		{name: "a virtual machine, which hands on the files as those of whoever asks", uid: 501, system: "darwin"},
	} {
		t.Run(c.name, func(t *testing.T) {
			asPerson(t, c.uid, 100)
			if c.system != "" {
				on(t, c.system)
			}
			if c.beside {
				inTheContainer(t)
			}
			for want, engine := range map[string]ContainerRuntime{"podman" + c.podman: &PodmanRuntime{}, "docker" + c.docker: &DockerRuntime{}} {
				args, _ := engine.SpawnArgs("ann", t.TempDir(), "", "/work", nil, []string{"claude"}, nil)
				line := strings.Join(args, " ")
				want = strings.TrimPrefix(want, engine.Name())
				if !strings.Contains(line, want) || strings.Count(line, "--user") != strings.Count(want, "--user") {
					t.Errorf("want %q in: %s", want, line)
				}
			}
		})
	}
}

// podman makes a copy of the image for that number, which takes half a minute. It is there
// before the first agent starts, and three that start at once wait for the same one. An
// image that was built anew needs another one.
func TestPodmanCopiesTheImageOnceBeforeAnAgentStarts(t *testing.T) {
	asPerson(t, 1001, 100)
	dir := t.TempDir()
	terminal, stderr := filepath.Join(dir, "terminal"), os.Stderr
	screen, err := os.Create(terminal)
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = screen
	t.Cleanup(func() { os.Stderr = stderr; _ = screen.Close() })
	sayAfter := copySays
	copySays = 50 * time.Millisecond
	t.Cleanup(func() { copySays = sayAfter })
	calls, full, id := filepath.Join(dir, "calls"), filepath.Join(dir, "full"), filepath.Join(dir, "id")
	put(t, id, "one")
	enginesDoing(t, map[string]string{"podman": `[ "$1" != image ] || exec cat '` + id + `'
echo "$@" >> '` + calls + `'
[ "$1" = create ] || exit 0
cp '` + terminal + `' '` + terminal + `.then'
sleep 0.2
[ ! -e '` + full + `' ] || { echo 'no space left on device' >&2; exit 125; }`})
	start := func(cr ContainerRuntime) error {
		_, err := (&LocalRuntimeSpawner{cr: cr}).Spawn(context.Background(), SpawnRequest{Name: "ann", Cwd: "/work"})
		return err
	}

	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	podman, ok := r.containerRuntime.(*PodmanRuntime)
	if !ok {
		t.Fatalf("it takes %s", r.containerRuntime.Name())
	}
	podman.instanceUUID = "x"
	put(t, full, "")
	if err := start(podman); err == nil || !strings.Contains(err.Error(), "needs as much free room on the disk as the image has, about 4 GB") || !strings.Contains(err.Error(), "no space left on device") {
		t.Errorf("the disk is full: %v", err)
	}
	// The terminal says it before the wait, the dashboard when it takes a while.
	if said := got(t, terminal+".then"); !strings.Contains(said, "podman makes the image of the agents ready for your user") {
		t.Errorf("before the wait the terminal says %q", said)
	}
	told := func() (n int) {
		for _, e := range r.Events(0) {
			if e.Kind == "agent-image" && strings.HasPrefix(e.Body, "Podman copies the image") {
				n++
			}
		}
		return n
	}
	if n := told(); n != 1 {
		t.Errorf("the dashboard says it %d times", n)
	}
	for _, path := range []string{full, calls} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	var all sync.WaitGroup
	for range 3 {
		all.Go(func() {
			if err := start(podman); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	const once = "create --replace --name agenity-image-x --user 1001:100 --userns=keep-id chepherd-agent:latest\nrm agenity-image-x\n"
	if c := got(t, calls); c != once {
		t.Errorf("podman was called with\n%s\nwant\n%s", c, once)
	}

	if n := told(); n != 2 { // for the two copies, not for each start
		t.Errorf("the dashboard says it %d times", n)
	}
	put(t, id, "two")
	copySays = 10 * time.Second // the copy is there from before, so it takes no time
	for range 2 {
		if err := start(podman); err != nil || got(t, calls) != once+once {
			t.Errorf("the image was built anew: %v, podman was called with\n%s", err, got(t, calls))
		}
	}

	if n := told(); n != 2 {
		t.Errorf("the dashboard speaks of a copy that was there: %d", n)
	}

	asPerson(t, 0, 0) // the image is right as it is
	if err := start(&PodmanRuntime{}); err != nil || got(t, calls) != once+once {
		t.Errorf("for root: %v, %s", err, got(t, calls))
	}
}

// With podman the agents of an earlier version had a number that nobody else has, and the
// daemon could not write into what they left. It takes that back at its start, before it
// looks there: the homes, the secrets and the clones.
func TestTheDaemonTakesBackWhatEarlierAgentsLeft(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write everywhere")
	}
	state, bin := t.TempDir(), t.TempDir()
	const address = "https://ada:leakme@git.example.org/o/r.git"
	home, secrets, workspaces := filepath.Join(state, "agents/ann/home"), filepath.Join(state, "agents/ann/secrets/spawn-1"), filepath.Join(state, "workspaces")
	gitea, typed := filepath.Join(workspaces, "embedded-demo"), filepath.Join(workspaces, SanitizeID(address))
	put(t, filepath.Join(home, "x"), "")
	put(t, filepath.Join(secrets, "x"), "")
	put(t, filepath.Join(gitea, ".git", "config"), oldConfig)
	put(t, filepath.Join(typed, ".git", "config"), "[remote \"origin\"]\n\turl = "+address+"\n")
	put(t, filepath.Join(state, "embedded-gitea", "credentials.json"), `{"clone_url_base":"http://10.0.0.2:3000","admin_pass":"leakme"}`)
	for path, mode := range map[string]os.FileMode{filepath.Join(gitea, ".git"): 0o555, typed: 0} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	calls := filepath.Join(bin, "calls")
	command := TakeBackCommand
	TakeBackCommand = []string{"/the/program", "take-back"}
	t.Cleanup(func() { TakeBackCommand = command })
	// Of all that it does, this test only needs that the folders are open then.
	enginesDoing(t, map[string]string{"podman": `[ "$1" = unshare ] || exit 0
echo "$@" >> '` + calls + `'
chmod 700 '` + workspaces + `'/* '` + workspaces + `'/*/.git`})

	asPerson(t, os.Getuid()+1, os.Getgid()) // so what lies here is somebody else's
	r, err := New(state)
	if err != nil {
		t.Fatal(err)
	}
	theirs := []string{"unshare /the/program take-back", state}
	for _, path := range []string{home, secrets, gitea, typed} {
		name, err := filepath.Rel(state, path)
		if err != nil {
			t.Fatal(err)
		}
		theirs = append(theirs, name)
	}
	once := strings.Join(theirs, " ") + "\n"
	if c := got(t, calls); c != once {
		t.Errorf("podman was called with\n%s\nwant\n%s", c, once)
	}
	c := got(t, filepath.Join(gitea, ".git", "config"))
	if strings.Contains(c, "leakme") || !strings.Contains(c, `[credential "http://10.0.0.2:3000"]`) {
		t.Errorf("the clone of the embedded Gitea has %s", c)
	}
	if c := got(t, filepath.Join(typed, ".git", "config")); strings.Contains(c, "leakme") {
		t.Errorf("the other clone has %s", c)
	}
	if env := r.prepareWorkspace(typed); len(env) != 1 || !strings.HasSuffix(env[0], "=ada:leakme") {
		t.Errorf("an agent gets %q", env)
	}
	if e := r.Events(0); len(e) != 1 {
		t.Errorf("%d events about a folder with a password in its name, want one", len(e))
	}

	for name, who := range map[string]func(t *testing.T){
		"all is the person's":          func(t *testing.T) { asPerson(t, os.Getuid(), os.Getgid()) },
		"root, who can write anywhere": func(t *testing.T) { asPerson(t, 0, 0) },
		"the daemon beside the agents": func(t *testing.T) { asPerson(t, os.Getuid()+1, os.Getgid()); inTheContainer(t) },
	} {
		t.Run(name, func(t *testing.T) {
			who(t)
			if _, err := New(state); err != nil || got(t, calls) != once {
				t.Errorf("%v, podman was called with\n%s", err, got(t, calls))
			}
		})
	}
}

// When a home stays closed for the daemon, nobody knows whether there is a conversation.
// The agent does not begin a new one then, which would leave the other behind.
func TestNoConversationIsLeftBehindInAClosedHome(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads it")
	}
	const id = "0b8f6a7e-3f0e-4c64-9d2c-8f3f4f1c2a10"
	state := t.TempDir()
	home := filepath.Join(state, "agents/a/home")
	talks := filepath.Join(home, ".claude/projects/-work")
	write(t, filepath.Join(talks, id+".jsonl"), "{}\n")
	d := &desired{conversation: id, spec: SpawnSpec{Name: "a", AgentSlug: "claude-code", Cwd: "/work"}}
	r := &Runtime{stateDir: state, containerRuntime: &PodmanRuntime{stateDir: state}}
	if err := os.Chmod(talks, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(talks, 0o700) })
	if got, err := r.conversation(d, home, true); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("it starts with %q, %v", got.args, err)
	}
	if err := os.Chmod(talks, 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := r.conversation(d, home, true); err != nil || !got.goes || strings.Join(got.args, " ") != "--resume "+id {
		t.Errorf("it goes on: %v, with %q, %v", got.goes, got.args, err)
	}
}

// The renewed sign-in reaches a running agent with podman and with docker, and stands on
// no command line. A process in the container writes it, so the file is the agent's.
func TestARenewedSignInIsWrittenInTheContainer(t *testing.T) {
	const renewed = `{"claudeAiOauth":{"accessToken":"leakme"}}`
	for _, engine := range []ContainerRuntime{&PodmanRuntime{}, &DockerRuntime{}} {
		dir := t.TempDir()
		file, line := filepath.Join(dir, "home", ".credentials.json"), filepath.Join(dir, "line")
		put(t, file, "a longer sign-in from before, which is replaced as a whole, not in part")
		other := map[string]string{"podman": "docker", "docker": "podman"}[engine.Name()]
		enginesDoing(t, map[string]string{ // exec -i <container> <command with the path at its end>
			engine.Name(): `echo "$@" > '` + line + `'; [ "$3" = chepherd-agent-ann ] || { echo 'no such container' >&2; exit 125; }; exec "$4" "$5" "$6" "$7" '` + file + `'`,
			other:         "exit 125",
		})
		r := &Runtime{containerRuntime: engine}
		if err := r.pushCredToContainer("ann", "chepherd-agent-ann", renewed); err != nil {
			t.Errorf("%s: %v", engine.Name(), err)
		}
		if got(t, file) != renewed {
			t.Errorf("%s: the agent has %s", engine.Name(), got(t, file))
		}
		if is, err := os.Stat(file); err != nil || is.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, %v", engine.Name(), is, err)
		}
		if left, _ := os.ReadDir(filepath.Dir(file)); len(left) != 1 {
			t.Errorf("%s: %d files are left", engine.Name(), len(left))
		}
		if l := got(t, line); strings.Contains(l, "leakme") || !strings.Contains(l, " /home/agent/.claude/.credentials.json") {
			t.Errorf("%s got %s", engine.Name(), l)
		}
		if err := r.pushCredToContainer("bob", "chepherd-agent-bob", renewed); err == nil || !strings.Contains(err.Error(), "no such container") {
			t.Errorf("%s: a container that is gone: %v", engine.Name(), err)
		}
	}
}

// docker leaves a folder to whoever has it. Root gives an agent a home where the agent,
// which is never root, cannot write.
func TestAsRootDockerSaysWhatToDo(t *testing.T) {
	engines(t, "yes", "yes")
	othersMayRun(t, true)
	for engine, want := range map[ContainerRuntime]string{&DockerRuntime{}: "start Agenity as another user, one who may use docker", &PodmanRuntime{}: ""} {
		r := &Runtime{stateDir: t.TempDir(), containerRuntime: engine}
		asPerson(t, 0, 0)
		if err := r.canStart(); (err != nil) != (want != "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", engine.Name(), err)
		}
		asPerson(t, 1001, 100)
		if err := r.canStart(); err != nil {
			t.Errorf("%s, for a person: %v", engine.Name(), err)
		}
	}
}
