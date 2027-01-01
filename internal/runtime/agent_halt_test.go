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
	noModel    = `{"type":"assistant","timestamp":"%s","message":{"model":"<synthetic>"},"error":"model_not_found","isApiErrorMessage":true,"apiErrorStatus":404}`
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
		"its account has no such model":   {lines: []string{ago(question, 5), ago(noModel, 5)}, kind: HaltModel},
		"it is on another model now":      {lines: []string{ago(noModel, 9), ago(question, 5), ago(realAnswer, 5)}},
		"too many requests in one moment": {lines: []string{ago(limited, 5, 0)}},
		"a time that says nothing":        {lines: []string{ago(limited, 5, soon.UnixMilli())}},
		"the subscription has ended":      {lines: []string{ago(strings.ReplaceAll(ended, "authentication_failed", "oauth_org_not_allowed"), 5)}, kind: HaltPlan},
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

// It goes away with the next sign-in that works, before the agent asks again. When claude-code
// cannot renew the sign-in it writes into its folder too, and then nobody is signed in.
func TestANewSignInEndsIt(t *testing.T) {
	refused := time.Now().Add(-time.Minute)
	for name, c := range map[string]struct {
		written time.Time
		is      bool // what Claude Code says
		ended   bool
	}{
		"a new one":           {time.Now(), true, false},
		"the one before":      {refused.Add(-time.Minute), true, true},
		"nobody can renew it": {time.Now(), false, true},
	} {
		for _, account := range []string{"work", hostAccount} {
			t.Run(name+", "+account, func(t *testing.T) {
				r := withContainers(t)
				info := &SessionInfo{ID: "1", Name: "ann", AgentSlug: "claude-code", AgentHomeDir: filepath.Join(r.stateDir, "agents/ann/home"), Cwd: "/x", ClaudeAccount: account}
				if account == hostAccount {
					r.containerRuntime = &BareExecRuntime{}
				}
				write(t, filepath.Join(info.AgentHomeDir, ".claude/projects/-x/talk.jsonl"), fmt.Sprintf(ended, refused.Format(time.RFC3339Nano))+"\n")
				write(t, filepath.Join(r.accountFolder("work"), "account.json"), "{}")
				path := filepath.Join(r.signInFolder(account), signInFileName)
				write(t, path, "made up")
				if err := os.Chtimes(path, c.written, c.written); err != nil {
					t.Fatal(err)
				}
				_, stamp := r.signInFileOf(account)
				r.claude.said = map[string]signInState{account: {signedIn: c.is, stamp: stamp}}
				r.info["1"] = info
				if got := r.List()[0].Halt; (got != nil) != c.ended {
					t.Errorf("it says %+v, want ended %v", got, c.ended)
				}
				if all := r.ClaudeAccounts(); all[len(all)-1].ID != account || all[len(all)-1].Ended != c.ended {
					t.Errorf("the accounts are %+v, want ended %v", all, c.ended)
				}
			})
		}
	}
}

// After a new sign-in the agents on the account whose request was refused are told, as
// claude-code asks nothing again by itself. When a person signed in it can be another plan, so
// one that has reached its limit tries again too.
func TestAgentsGoOnWithANewSignIn(t *testing.T) {
	for _, person := range []bool{true, false} {
		t.Run(fmt.Sprint("a person ", person), func(t *testing.T) {
			r := withContainers(t)
			now := time.Now().UTC().Format(time.RFC3339Nano)
			heard := map[string]string{}
			for name, line := range map[string]string{
				"refused": fmt.Sprintf(ended, now),
				"idle":    fmt.Sprintf(realAnswer, now),
				"limit":   fmt.Sprintf(limited, now, time.Now().Add(time.Hour).Unix()),
				"other":   fmt.Sprintf(ended, now),
			} {
				home, account := filepath.Join(r.stateDir, "agents", name, "home"), "work"
				if name == "other" {
					account = "another"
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

			r.signedIn("work", person)

			for name, want := range map[string]bool{"refused": true, "limit": person, "other": false, "idle": false} {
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
		})
	}
}

// One that could not start for want of a sign-in is tried at once, not after its pause.
func TestANewSignInStartsThoseThatWaitForOne(t *testing.T) {
	r := withContainers(t)
	d := &desired{id: "1", state: stateWaiting, next: time.Now().Add(time.Hour)}
	r.desired["1"] = d
	r.signedIn("work", false)
	if time.Until(d.next) > 0 {
		t.Errorf("the next try is at %v, want now", d.next)
	}
	delete(r.desired, "1")
}

// Two wait for somebody who does not come, and are due again whenever one is looked for. The third one can start, and gets
// its turn all the same. Those that are due since the same moment come as they were made.
func TestNobodyWaitsForItsTurnForEver(t *testing.T) {
	now := time.Now()
	r := &Runtime{desired: map[string]*desired{}, memory: func() memoryLeft { return memoryLeft{} }}
	for i, id := range []string{"lead", "helper", "box"} {
		r.desired[id] = &desired{id: id, spec: SpawnSpec{Name: id}, state: stateWaiting, attempts: 1, created: now.Add(time.Duration(i) * time.Second)}
	}
	r.TriesWaiting()
	var turns []string
	for range 6 {
		d, _ := r.nextBack()
		if d == nil {
			t.Fatalf("after %q nobody is tried", turns)
		}
		turns = append(turns, d.id)
		d.state, d.next = stateWaiting, time.Now()
	}
	if got := strings.Join(turns, " "); got != "lead helper box lead helper box" {
		t.Errorf("they are tried in the order %q", got)
	}
}

// Eight find no memory beside the one that starts. When there is some, they come as they were made.
func TestThoseThatWaitedForMemoryComeAsTheyWereMade(t *testing.T) {
	free := int64(0)
	r := &Runtime{desired: map[string]*desired{"first": {id: "first", state: stateStarting}}, memory: func() memoryLeft { return memoryLeft{known: true, free: free} }}
	var made, came []string
	for i := range 8 {
		id := fmt.Sprint("agent-", i)
		made = append(made, id)
		r.desired[id] = &desired{id: id, spec: SpawnSpec{Name: id, AgentSlug: "claude-code"}, state: stateWaiting, created: time.Now().Add(time.Duration(i) * time.Second)}
	}
	r.TriesWaiting()
	if d, _ := r.nextBack(); d != nil {
		t.Fatalf("%s starts without memory", d.id)
	}
	free = 1 << 40
	for range made {
		d, _ := r.nextBack()
		if d == nil {
			t.Fatalf("after %q nobody is tried", came)
		}
		came = append(came, d.id)
	}
	if !slices.Equal(came, made) {
		t.Errorf("they come as %q", came)
	}
}

// A lead waits for a helper that it started. When the helper has a model that is not there, the
// lead hears it once, and nobody else does.
func TestALeadHearsThatTheModelOfAHelperIsNotThere(t *testing.T) {
	h := newShiftHouse(t)
	_, info := h.r.Get("helper")
	write(t, filepath.Join(talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0], info.ClaudeUUID+".jsonl"), fmt.Sprintf(noModel, time.Now().UTC().Format(time.RFC3339Nano))+"\n")
	h.look(aLook)
	hears(t, h, "lead", "helper cannot work: its account has no model")
	for range 3 {
		h.look(aLook)
	}
	if lead, helper := h.heard("lead"), h.heard("helper"); len(lead) != 1 || len(helper) != 0 {
		t.Errorf("the lead heard %q, the helper %q", lead, helper)
	}
}

// Claude Code knows its models by their own names, and agenity.choices names those of other
// programs with their source. A lead may use either, and one that is not there is refused.
func TestTheNameOfAModelOfClaude(t *testing.T) {
	h := newShiftHouse(t)
	for _, name := range []string{"claude-haiku-5-5", "claude/claude-haiku-5-5", " claude/claude-haiku-5-5 "} {
		if got, err := h.r.modelFor("claude-code", name, Order{}); got != "claude-haiku-5-5" || err != nil {
			t.Errorf("%q is %q, %v", name, got, err)
		}
	}
	for _, name := range []string{"claude-haiku-9", "claude/claude-haiku-9", "deepseek/deepseek-flash", "claude/"} {
		if _, err := h.r.modelFor("claude-code", name, Order{}); err == nil || !strings.Contains(err.Error(), "claude-opus-5-6") || strings.Contains(err.Error(), "deepseek/deepseek-v4") {
			t.Errorf("%q: %v", name, err)
		}
	}
	if _, _, err := h.r.SpawnFor(h.caller("lead"), SpawnSpec{Name: "x", AgentSlug: "claude-code", StatSheet: AgentStatSheet{ModelTier: "claude-haiku-9"}}); err == nil || !strings.Contains(err.Error(), "claude-haiku-9") {
		t.Errorf("one starts on a model that is not there: %v", err)
	}
	var got SpawnRequest
	h.r.spawner = recorder{&got}
	_, _, _ = h.r.Spawn(SpawnSpec{Name: "y", AgentSlug: "claude-code", Cwd: h.folder, ClaudeTokenID: "work", StatSheet: AgentStatSheet{ModelTier: "claude/claude-haiku-5-5"}})
	if i := slices.Index(got.Argv, "--model"); i < 0 || got.Argv[i+1] != "claude-haiku-5-5" {
		t.Errorf("it starts as %q", got.Argv)
	}
}
