package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// What claude-code 2.1.357 writes into the file of the conversation. The daemon learns from it
// why an agent does not answer.
const (
	realAnswer = `{"type":"assistant","timestamp":"%s","message":{"model":"claude-opus-5","usage":{"input_tokens":7}}}`
	question   = `{"type":"user","timestamp":"%s","message":{"role":"user","content":"hello"}}`
	ended      = `{"type":"assistant","timestamp":"%s","message":{"model":"<synthetic>"},"apiErrorParams":{"login_expired":true},"error":"authentication_failed","isApiErrorMessage":true}`
	refused401 = `{"type":"assistant","timestamp":"%s","message":{"model":"<synthetic>"},"apiErrorParams":{"own_words":"Please run /login"},"error":"authentication_failed","isApiErrorMessage":true,"apiErrorStatus":401}`
	limited    = `{"type":"assistant","timestamp":"%s","message":{"model":"<synthetic>"},"apiErrorParams":{"rate_limit_info":{"status":"rejected","resetsAt":%d}},"quotaLimits":{"status":"rejected","resetsAt":%[2]d},"error":"rate_limit","isApiErrorMessage":true,"apiErrorStatus":429}`
	notice     = `{"type":"system","timestamp":"%s","error":{"status":429},"content":"Usage limit reached"}`
)

func TestWhyAnAgentDoesNotAnswer(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	ago := func(line string, minutes int, more ...any) string {
		return fmt.Sprintf(line, append([]any{now.Add(-time.Duration(minutes) * time.Minute).UTC().Format(time.RFC3339Nano)}, more...)...)
	}
	soon := now.Add(time.Hour)
	for name, c := range map[string]struct {
		lines    []string
		account  string // that the daemon gave the agent
		kind     string
		answered int // minutes ago, 0 for never
	}{
		"it answers":                      {lines: []string{ago(ended, 9), ago(realAnswer, 5), ago(question, 1)}},
		"its sign-in has ended":           {lines: []string{ago(realAnswer, 9), ago(question, 5), ago(ended, 5), ago(question, 1), ago(ended, 1), "", "{torn"}, kind: HaltSignIn, answered: 9},
		"it never answered":               {lines: []string{ago(question, 5), ago(ended, 5)}, kind: HaltSignIn},
		"refused in a container":          {lines: []string{ago(realAnswer, 9), ago(refused401, 5)}, account: "work", kind: HaltSignIn, answered: 9},
		"a key of its own is refused":     {lines: []string{ago(realAnswer, 9), ago(refused401, 5)}},
		"the limit is reached":            {lines: []string{ago(realAnswer, 9), ago(limited, 5, soon.Unix()), ago(notice, 5)}, kind: HaltLimit, answered: 9},
		"the limit is over":               {lines: []string{ago(limited, 5, now.Add(-time.Second).Unix())}},
		"too many requests in one moment": {lines: []string{ago(limited, 5, 0)}},
		"a time that says nothing":        {lines: []string{ago(limited, 5, soon.UnixMilli())}},
		"the service has a fault":         {lines: []string{ago(strings.ReplaceAll(strings.ReplaceAll(ended, "authentication_failed", "server_error"), "true}", "false}"), 5)}},
		"a long time without an answer":   {lines: append(slices.Repeat([]string{ago(question, 30)}, 300), ago(ended, 5)), kind: HaltSignIn, answered: 30},
	} {
		t.Run(name, func(t *testing.T) {
			r := withContainers(t)
			home := filepath.Join(r.stateDir, "agents/ann/home")
			write(t, filepath.Join(home, ".claude/projects/-x/talk.jsonl"), strings.Join(c.lines, "\n")+"\n")
			r.info["1"] = &SessionInfo{ID: "1", Name: "ann", AgentSlug: "claude-code", ClaudeAccount: c.account, AgentHomeDir: home, Cwd: "/x"}
			got := r.List()[0].Halt
			if c.kind == "" {
				if got != nil {
					t.Fatalf("it says %+v, want nothing", got)
				}
				return
			}
			if got == nil || got.Kind != c.kind {
				t.Fatalf("it says %+v, want %s", got, c.kind)
			}
			if c.kind == HaltLimit && (got.Until == nil || !got.Until.Equal(soon)) {
				t.Errorf("the limit ends at %v, want %v", got.Until, soon)
			}
			switch {
			case c.answered == 0 && got.Answered != nil:
				t.Errorf("it answered at %v, want never", got.Answered)
			case c.answered != 0 && (got.Answered == nil || !got.Answered.Equal(now.Add(-time.Duration(c.answered)*time.Minute))):
				t.Errorf("it answered at %v, want %d minutes ago", got.Answered, c.answered)
			}
		})
	}
}

// It goes away with the next sign-in that works, before the agent asks again. claude-code
// itself writes the file too: it empties it when the sign-in cannot be renewed.
func TestANewSignInEndsIt(t *testing.T) {
	refused := time.Now().Add(-time.Minute)
	for name, c := range map[string]struct {
		signIn  string
		written time.Time
		ended   bool
	}{
		"a new one":         {signIn("new", time.Hour), time.Now(), false},
		"the one before":    {signIn("old", time.Hour), refused.Add(-time.Minute), true},
		"claude emptied it": {`{"claudeAiOauth":{"accessToken":"","refreshToken":"","expiresAt":0}}`, refused.Add(time.Second), true},
	} {
		for _, mode := range []string{"containers", "one home"} {
			t.Run(name+", "+mode, func(t *testing.T) {
				r := withContainers(t)
				info := &SessionInfo{ID: "1", Name: "ann", AgentSlug: "claude-code", AgentHomeDir: filepath.Join(r.stateDir, "agents/ann/home"), Cwd: "/x"}
				path, account := filepath.Join(info.AgentHomeDir, ".claude/.credentials.json"), "work"
				if mode == "one home" {
					r.containerRuntime = &BareExecRuntime{}
					info.AgentHomeDir = os.Getenv("HOME")
					path, account = filepath.Join(info.AgentHomeDir, ".claude/.credentials.json"), hostAccount
				} else {
					info.ClaudeAccount = account
				}
				write(t, filepath.Join(info.AgentHomeDir, ".claude/projects/-x/talk.jsonl"), fmt.Sprintf(ended, refused.Format(time.RFC3339Nano))+"\n")
				write(t, path, c.signIn)
				if err := os.Chtimes(path, c.written, c.written); err != nil {
					t.Fatal(err)
				}
				r.info["1"] = info
				if got := r.List()[0].Halt; (got != nil) != c.ended {
					t.Errorf("it says %+v, want ended %v", got, c.ended)
				}
				if got := r.EndedAccounts(); slices.Contains(got, account) != c.ended {
					t.Errorf("the ended accounts are %v, want ended %v", got, c.ended)
				}
			})
		}
	}
}

// After a new sign-in the same agents go on: each on the account gets it, and those whose
// request was refused are told, as claude-code asks nothing again by itself.
func TestAgentsGoOnWithANewSignIn(t *testing.T) {
	for name, c := range map[string]struct {
		before, account string
		pushed          string // to the agents on the account before
	}{
		"the same account":                 {"work", "work", "AT-new"},
		"the machine's is replaced":        {hostAccount, "work", "AT-new"},
		"one more account":                 {"", "work", ""},
		"without containers there is one ": {hostAccount, hostAccount, ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := withContainers(t)
			shared := c.account == hostAccount
			if shared {
				r.containerRuntime = &BareExecRuntime{}
			}
			r.vault = &inMemoryVault{data: map[string]string{"work": signIn("new", time.Hour)}}
			pushed := map[string]string{}
			r.credPusher = func(agent, _, payload string) error {
				pushed[agent] = accessTokenIn(payload)
				if strings.Contains(payload, "RT-") {
					t.Errorf("%s got the refresh token", agent)
				}
				return nil
			}
			now := time.Now().UTC().Format(time.RFC3339Nano)
			heard := map[string]string{}
			for name, line := range map[string]string{
				"refused": fmt.Sprintf(ended, now),
				"idle":    fmt.Sprintf(realAnswer, now),
				"limit":   fmt.Sprintf(limited, now, time.Now().Add(time.Hour).Unix()),
				"other":   fmt.Sprintf(ended, now),
			} {
				home, account := filepath.Join(r.stateDir, "agents", name, "home"), c.before
				if name == "other" {
					account = "another"
				}
				if shared {
					account = ""
				}
				write(t, filepath.Join(home, ".claude/projects/-x/talk.jsonl"), line+"\n")
				heard[name] = filepath.Join(t.TempDir(), "heard")
				sess, err := session.New(name, session.Spec{Command: []string{"/bin/sh", "-c", "exec cat > " + heard[name]}})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = sess.Close() })
				r.mu.Lock()
				r.sessions[name], r.byName[name] = sess, name
				r.info[name] = &SessionInfo{ID: name, Name: name, AgentSlug: "claude-code", ClaudeAccount: account, AgentHomeDir: home, Cwd: "/x"}
				r.mu.Unlock()
			}

			r.SignedInAgain(c.before, c.account)

			told := map[string]bool{"refused": c.before != "", "limit": c.before != "", "other": shared, "idle": false}
			for name, want := range told {
				got := ""
				for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && !strings.HasSuffix(got, "\n"); time.Sleep(20 * time.Millisecond) {
					b, _ := os.ReadFile(heard[name])
					if got = string(b); !want {
						break
					}
				}
				if strings.Contains(got, claudeIsBack) != want {
					t.Errorf("%s was told %q, want told %v", name, got, want)
				}
			}
			for name, want := range map[string]string{"refused": c.pushed, "limit": c.pushed, "idle": c.pushed, "other": ""} {
				if pushed[name] != want {
					t.Errorf("%s got the sign-in %q, want %q", name, pushed[name], want)
				}
				if account := r.info[name].ClaudeAccount; c.pushed != "" && name != "other" && account != c.account {
					t.Errorf("%s is on %q, want %s", name, account, c.account)
				}
			}
		})
	}
}

// One that is stopped meanwhile does not start later on the account that has ended.
func TestAStoppedAgentTakesTheNewAccount(t *testing.T) {
	r := withContainers(t)
	r.vault = &inMemoryVault{data: map[string]string{"new": signIn("new", time.Hour)}}
	for id, account := range map[string]string{"stopped": "old", "other": "third"} {
		r.desired[id] = &desired{id: id, state: stateStopped, stopped: true, spec: SpawnSpec{Name: id, ClaudeTokenID: account, ClaudeAccount: account}}
	}
	r.SignedInAgain("old", "new")
	for id, want := range map[string]string{"stopped": "new", "other": "third"} {
		if s := r.desired[id].spec; s.ClaudeAccount != want || s.ClaudeTokenID == "old" || !r.desired[id].stopped {
			t.Errorf("%s starts on %q (picked %q), want %s", id, s.ClaudeAccount, s.ClaudeTokenID, want)
		}
		delete(r.desired, id)
	}
}

// One that could not start for want of a sign-in is tried at once, not after its pause.
func TestANewSignInStartsThoseThatWaitForOne(t *testing.T) {
	r := withContainers(t)
	d := &desired{id: "1", state: stateWaiting, next: time.Now().Add(time.Hour)}
	r.desired["1"] = d
	r.SignedInAgain("", "work")
	if time.Until(d.next) > 0 {
		t.Errorf("the next try is at %v, want now", d.next)
	}
	delete(r.desired, "1")
}
