package runtime

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/tlstest"
)

// bothMakers stands in for the makers of Codex and of Claude Code, at their own names (internal/e2e/testdata/makers.mjs).
type bothMakers struct {
	at string // its address here

	mu  sync.Mutex
	log strings.Builder
}

// makersStandIn starts it, with a certificate for these names. authority is the file with who has signed that.
func makersStandIn(t *testing.T, names ...string) (m *bothMakers, authority string) {
	folder := t.TempDir()
	tlstest.Site(t, folder, names...)
	c := exec.CommandContext(t.Context(), "node", "../e2e/testdata/makers.mjs", folder)
	c.Env, c.Stderr = append(os.Environ(), "PORT=0"), os.Stderr
	out, err := c.StdoutPipe()
	if err == nil {
		err = c.Start()
	}
	if err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(out)
	if !lines.Scan() {
		t.Fatal("the stand-in of the makers has not started")
	}
	m = &bothMakers{at: "127.0.0.1:" + strings.TrimPrefix(lines.Text(), "at ")}
	read := make(chan struct{})
	go func() {
		defer close(read)
		for lines.Scan() {
			m.mu.Lock()
			fmt.Fprintln(&m.log, lines.Text())
			m.mu.Unlock()
		}
	}()
	t.Cleanup(func() { <-read; _ = c.Wait() }) // t.Context has ended it
	return m, filepath.Join(folder, "ca.crt")
}

// said is its log until now.
func (m *bothMakers) said() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.log.String()
}

// The real Codex and the real Claude Code in a container whose network lets them go nowhere: somebody signs in to ChatGPT
// there, and each answers over Agenity. What they run finds no way, and a host of the other one is refused, with a line.
// AGENITY_REAL_PROGRAMS is a folder with both, of the versions of Dockerfile.agent. Without it nothing is tried here.
func TestTheRealProgramsReachTheirMakersThroughAgenity(t *testing.T) {
	programs := os.Getenv("AGENITY_REAL_PROGRAMS")
	if programs == "" {
		t.Skip("AGENITY_REAL_PROGRAMS names no folder with the real programs")
	}
	for slug, c := range map[string]struct{ binary, account, file, has, another string }{
		"codex": {binary: "codex", account: "chatgpt", file: "auth.json", another: "claude-code"},
		"claude-code": {binary: "claude", account: "work", file: signInFileName, another: "codex",
			has: fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"made-up","refreshToken":"made-up","expiresAt":%d,"scopes":["user:inference","user:profile"],"subscriptionType":"max"}}`, time.Now().Add(240*time.Hour).UnixMilli())},
	} {
		t.Run(slug, func(t *testing.T) {
			a := newAfar(t)
			var names []string
			for _, p := range register.Current().Providers {
				names = append(names, p.Hosts...)
			}
			m, authority := makersStandIn(t, names...)
			t.Setenv("CODEX_CA_CERTIFICATE", authority)
			t.Setenv("NODE_EXTRA_CA_CERTS", authority)
			for _, name := range []string{"HTTPS_PROXY", "https_proxy"} { // the closed network: who goes on his own comes nowhere
				t.Setenv(name, "http://127.0.0.1:1")
			}

			r := a.daemon()
			disks := a.hasFoldersOfItsOwn(r)
			a.program(c.binary, "#!/bin/sh\nunset https_proxy\nexec "+filepath.Join(programs, c.binary)+` "$@"`+"\n")
			if c.has != "" {
				write(t, filepath.Join(disks, c.account, c.file), c.has)
			}
			makers := a.reachesMakers(r)
			r.Makers.Directly = func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, m.at)
			}
			t.Cleanup(func() {
				_, lines := makers.did()
				asked := strings.Fields(m.said())
				slices.Sort(asked)
				t.Logf("%d connections, over which it asked for %v", strings.Count(lines, `"admitted"`), slices.Compact(asked))
			})

			info, s, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: slug, Where: "kubernetes", RepoURL: a.git, ClaudeTokenID: c.account})
			if err != nil {
				t.Fatal(err)
			}
			if c.has == "" {
				a.shows(s, "MADE-4242")
			}
			run := r.farOf(info.ID)
			until(t, "it has begun", func() bool { now := infoOf(r, "ada"); return now != nil && now.Far != nil && now.Far.State == "runs" })
			for tries := 0; !strings.Contains(m.said(), "asked "); tries++ { // it takes some time until it takes what somebody types
				if tries == 20 {
					t.Fatalf("it says nothing to its model: %s", s.RingSnapshot())
				}
				for _, keys := range []string{"look around", "\r"} {
					_, _ = s.Write([]byte(keys))
					time.Sleep(time.Second)
				}
				time.Sleep(2 * time.Second)
			}
			a.shows(s, "heard-42") // it says that to what its command says, and to nothing else

			if env := "\n" + a.in(run, `cat "$HOME/env-of-a-command"`); !strings.Contains(env, "\nHOME=") || strings.Contains(env, "\nHTTPS_PROXY=") {
				t.Errorf("a command of it has %s", env)
			}
			if at := strings.TrimSpace(mustRead(t, filepath.Join(disks, c.account, c.file))); !strings.HasPrefix(at, "{") {
				t.Errorf("its sign-in is %q", at)
			}
			waits := func(waits bool) { // as before a move: no agent is in the container
				r.mu.Lock()
				defer r.mu.Unlock()
				if delete(r.far.ready, run.ID); waits {
					delete(r.far.runs, run.ID)
					r.readyLocked(run)
				} else {
					r.far.runs[run.ID] = run
				}
			}
			_, before := makers.did()
			waits(true)
			var who bytes.Buffer
			if err := r.far.host.Run(t.Context(), run.ID, asksWho(c.account), nil, &who); err != nil {
				t.Errorf("who is signed in: %v", err)
			}
			waits(false)
			_, after := makers.did()
			t.Logf("for the question who is signed in came %q", strings.TrimPrefix(after, before))
			if is, understood := signerOf(c.account).reads(who.String()); !understood || !is.signedIn {
				t.Errorf("who is signed in: %s", &who)
			}
			its, another := aHostOf(t, slug), aHostOf(t, c.another)
			if out := a.in(run, asksOver(another, "")); strings.TrimSpace(out) != "403" {
				t.Errorf("%s: %q", another, out)
			}
			_, lines := makers.did()
			for _, want := range []string{`"host":"` + its + `","verdict":"admitted"`, `"host":"` + another + `","verdict":"not-its-maker"`} {
				if !strings.Contains(lines, `"agent":"ada",`+want) {
					t.Errorf("no line with %s", want)
				}
			}
			if strings.Contains(lines, `"other-name"`) {
				t.Error("it hides to whom it goes")
			}
		})
	}
}
