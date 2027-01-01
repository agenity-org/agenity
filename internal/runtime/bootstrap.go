// Package runtime — BootstrapShepherd: drive a shepherd session into
// its watch loop. Lives in the runtime package (instead of cmd/) so
// the HTTP template-apply path can invoke it for shepherds spawned
// dynamically (not just the cmd/run.go startup shepherd).
package runtime

import (
	"errors"
	"fmt"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
)

// BootstrapShepherd starts the shepherd's watch + tick loop on the given
// session. Returns immediately; the loop runs in a goroutine. Calling
// this on a non-shepherd session is a no-op (in case operator confusion).
//
// The hardcoded name "shepherd" in the original cmd/run.go version is
// replaced by the actual agent name so multiple shepherds (one per team)
// can each run their own loop.
//
// It is saved that this shepherd has rounds: one that comes back goes on with them
// only then.
func (r *Runtime) BootstrapShepherd(sess *session.Session, agentName string) {
	r.mu.Lock()
	if d := r.wantedLocked(agentName); d != nil && !d.rounds {
		d.rounds = true
		_ = r.saveLocked(d)
	}
	r.mu.Unlock()
	go r.shepherdLoop(sess, agentName)
}

func (r *Runtime) shepherdLoop(sess *session.Session, name string) {
	if !r.AwaitStart(sess, name) {
		return
	}
	time.Sleep(r.shepherdStartTime) // with 5 s its first message got lost (#88)

	// Anti-rot context handoff: if a prior shepherd of the same name
	// recorded a shepherd_handoff event before exiting, surface its
	// summary into the new shepherd's kickoff so it picks up where the
	// retired one left off.
	handoff := r.findShepherdHandoff(name)
	if handoff != "" {
		r.Poke(sess, "Inherited handoff from your retired predecessor (you replaced an older shepherd of the same name as part of anti-rot rotation): "+handoff)
		time.Sleep(2 * time.Second)
	}
	kickoff := fmt.Sprintf(`You are the shepherd named %q. Each tick, do this in order:

1. agenity.list_memberships(agent=%q) → find your team(s)
2. For each team, agenity.list_memberships(team=<team>) → find workers (members with role 'worker' or anything non-shepherd)
3. For each worker:
   a. agenity.read_pane(name=<worker>, lines=60) → observe its state
   b. Council composition: if reviewers in the same team have recorded per-axis assessments, you can read them with agenity.list_reviews(target=<worker>). Use the lowest score per axis (most conservative judgment) when reviewers disagree. If no reviewers exist, use your own judgment from the pane.
   c. agenity.set_scorecard(name=<worker>, G, V, F, E, D, note=<short evidence>)
   d. agenity.record_verdict(name=<worker>, verdict='silent'|'praise'|'coach'|'intervene', message=<brief>)
4. Only call agenity.alert_human when something is HIGH SIGNAL: kind='finished' (PR merged, walk shipped), 'problem' (build broke, worker stuck 3+ ticks despite intervention), or 'question' (nobody but the operator can answer it; say why, only this one calls them). Routine observations go to agenity.note(target=<worker>, body=<obs>) or agenity.record_event.

For your first observation of a worker, use baseline scores 5/5/5/5/5 with note 'first observation; baseline scores'. From the second tick onward, scores reflect real evidence.`, name, name)
	r.Poke(sess, kickoff)
	sess.Tell()

	// Sentinel: if shepherd doesn't call any MCP tool within 90s, the
	// kickoff was probably eaten by the splash. Re-send it once.
	go func() {
		time.Sleep(90 * time.Second)
		live, _ := r.Get(name)
		if live == nil || live != sess {
			return
		}
		// Check recent events for this shepherd as actor
		events := r.Events(50)
		seen := false
		for _, e := range events {
			if e.Actor == name || (e.Actor == "shepherd" && e.Meta != nil && e.Meta["reviewer"] == name) {
				seen = true
				break
			}
		}
		if !seen {
			r.RecordEvent(Event{
				Kind: "shepherd_kickoff_retry", Actor: "runtime",
				Body: fmt.Sprintf("shepherd %q didn't tool-call in 90s; resending kickoff", name),
				Meta: map[string]any{"name": name},
			})
			r.Poke(sess, kickoff)
		}
	}()
	r.watchTeam(sess, name)
}

// watchTeam is the loop of a shepherd that knows its task.
func (r *Runtime) watchTeam(sess *session.Session, name string) {
	// Event-driven: every new spawn (other than this shepherd) triggers an
	// immediate sweep so the operator sees the shepherd react in real time.
	r.AddSpawnHook(func(_ *session.Session, n string) {
		if _, info := r.Get(n); n == name || info != nil && info.CameBack {
			return
		}
		go func(target string) {
			time.Sleep(3 * time.Second)
			live, _ := r.Get(name)
			if live == nil || live != sess {
				return
			}
			r.Poke(sess, fmt.Sprintf("A new session was just spawned: %q. Do an immediate agenity.list + agenity.read_pane(%q, 40) to assess what it's doing, then update its scorecard.", target, target))
		}(n)
	})

	// Adaptive tick loop: interval is derived from the worst trust band of any
	// worker in the shepherd's team(s). Trusted=30m, Standard=10m,
	// Concerned=5m, Crisis=2m. Fresh shepherds start at Standard (10m) and
	// adapt after the first scorecard lands.
	const maxTicksBeforeRefresh = 50
	tickCount := 0

	// Look up the shepherd's team(s) to scope the band query.
	shepherdTeams := func() []string {
		r.mu.Lock()
		defer r.mu.Unlock()
		info, err := r.agentLocked(name)
		if err != nil {
			return nil
		}
		return info.Shepherding
	}

	nextInterval := func() time.Duration {
		band := r.TeamWorstBand(shepherdTeams())
		return BandTickInterval(band)
	}

	for {
		interval := nextInterval()
		select {
		case <-time.After(interval):
		}
		live, _ := r.Get(name)
		if live == nil || live != sess {
			return
		} else if r.restsInPause(sess.ID) {
			continue
		}
		tickCount++
		if tickCount >= maxTicksBeforeRefresh {
			r.RecordEvent(Event{
				Kind: "shepherd_refresh", Actor: "runtime",
				Body: fmt.Sprintf("shepherd %q hit tick limit (%d); refreshing for anti-rot", name, maxTicksBeforeRefresh),
				Meta: map[string]any{"name": name},
			})
			r.Poke(sess, "FINAL TICK before refresh: write a 5-line summary of the current state of your watch via agenity.record_event(kind='shepherd_handoff', body='<summary>'). I'll spawn a replacement in 15s with this summary as its boot context. Use kind='shepherd_handoff' EXACTLY — your successor's bootstrap looks it up by kind+actor.")
			go r.respawnShepherd(name, sess)
			return
		}

		// Context-size triggered rotation: compact at 70%, respawn at 90%.
		if _, si := r.Get(name); si != nil {
			if si.ContextSize > 0 && si.ContextTokens > 0 {
				pct := float64(si.ContextTokens) / float64(si.ContextSize)
				if pct >= 0.90 {
					r.RecordEvent(Event{
						Kind: "shepherd_context_respawn", Actor: "runtime",
						Body: fmt.Sprintf("shepherd %q at %.0f%% context; respawning", name, pct*100),
						Meta: map[string]any{"name": name},
					})
					r.Poke(sess, "CONTEXT LIMIT IMMINENT (≥90%): write a 5-line handoff via agenity.record_event(kind='shepherd_handoff', body='<summary>') NOW before I respawn you.")
					go r.respawnShepherd(name, sess)
					return
				} else if pct >= 0.70 {
					r.RecordEvent(Event{
						Kind: "shepherd_context_compact", Actor: "runtime",
						Body: fmt.Sprintf("shepherd %q at %.0f%% context; requesting compact", name, pct*100),
						Meta: map[string]any{"name": name},
					})
					r.Poke(sess, "Context window at 70%+. Run /compact now to summarise and free space before the next tick.")
				}
			}
		}

		band := r.TeamWorstBand(shepherdTeams())
		r.Poke(sess, fmt.Sprintf("Tick (shepherd %q, band=%s): agenity.list_memberships(agent=%q) to find your teams, then for each worker in those teams call agenity.read_pane → agenity.set_scorecard → agenity.record_verdict. Update scores based on what changed since last tick. Stay quiet unless alert_human is needed.", name, band, name))
	}
}

// AwaitStart waits until the agent takes messages, however long its start takes
// or a question stays open. It returns false when the agent has ended before:
// then nothing may be typed. claude-code shows when it is ready; the others get
// the time that they need for their start.
func (r *Runtime) AwaitStart(sess *session.Session, name string) bool {
	if _, info := r.Get(name); info != nil && register.IsClaude(info.AgentSlug) {
		return AnswerFirstQuestions(sess)
	}
	if o := r.overOf(sess.ID); o != nil {
		return o.takes()
	}
	select {
	case <-sess.Done():
		return false
	case <-time.After(r.otherStartTime):
		return true
	}
}

// Poke types body into the terminal of the agent and sends it, as soon as nothing of a
// person is in the way there. It is for what comes again by itself: in a project that is paused nobody hears it.
func (r *Runtime) Poke(sess *session.Session, body string) {
	if r.restsInPause(sess.ID) || r.saysOver(sess.ID, body) {
		return
	}
	_ = r.typeWhenFree(sess, body, func() error { typeAndEnter(sess, body); return nil })
}

// typeAndEnter presses Enter by itself: claude-code takes one that comes with the text
// for a part of it (#76). Neither counts as typed by a person.
func typeAndEnter(sess *session.Session, body string) {
	_, _ = sess.Inject([]byte(body))
	time.Sleep(120 * time.Millisecond)
	_, _ = sess.Inject([]byte("\r"))
}

// respawnShepherd retires the current shepherd session + spawns a
// replacement with the same name + role + team. Called from the tick
// loop when the tick counter hits the rotation limit (anti-rot).
// The replacement reads the prior shepherd's handoff via findShepherdHandoff.
// See ReplaceShepherd for what happens while no account works.
func (r *Runtime) respawnShepherd(name string, oldSess *session.Session) {
	time.Sleep(r.shepherdHandoffTime) // let the dying shepherd finish writing handoff

	newInfo, newSess, err := r.ReplaceShepherd(name, oldSess)
	if err != nil {
		r.RecordEvent(Event{
			Kind: "shepherd_respawn_failed", Actor: "runtime",
			Body: fmt.Sprintf("respawn of shepherd %q failed: %v", name, err),
			Meta: map[string]any{"name": name},
		})
		return
	}
	r.RecordEvent(Event{
		Kind: "shepherd_respawned", Actor: "runtime",
		Body: fmt.Sprintf("shepherd %q respawned (id=%s) after anti-rot rotation", name, newInfo.ID),
		Meta: map[string]any{"name": name},
	})
	r.BootstrapShepherd(newSess, name)
}

// ReplaceShepherd stops the shepherd that runs in old and starts it again as it is
// wanted, with a new conversation. The account for the new one is chosen first.
// While nobody is signed in to it, the old one stays, and it is tried again as often as
// the background looks at the accounts: nobody else would replace it.
func (r *Runtime) ReplaceShepherd(name string, old *session.Session) (*SessionInfo, *session.Session, error) {
	var spec SpawnSpec
	var release func()
	for said := false; ; said = true {
		live, info := r.Get(name)
		if live != old || info == nil {
			return nil, nil, fmt.Errorf("somebody else stopped or replaced %q", name)
		}
		var err error
		if spec, err = r.specAgain(info); err != nil {
			return nil, nil, err
		}
		if err = r.couldRead(spec); err == nil {
			err = r.settleFolder(&spec)
		}
		if err == nil {
			err = r.chooseAccount(&spec)
		}
		if err == nil {
			// Claimed only now: a person may restart it during the wait.
			if _, release, err = r.claim(name); err == nil {
				if spec.account == "" || r.hasAccount(spec.account) {
					break
				}
				release()
				err = errors.New("its account was removed just now")
			} else if !errors.Is(err, ErrBusy) {
				return nil, nil, err // stopped meanwhile
			}
		}
		if !said {
			r.RecordEvent(Event{
				Kind: "shepherd_respawn_failed", Actor: "runtime",
				Body: fmt.Sprintf("shepherd %q is not replaced yet: %v. It stays, and this is tried again every %v", name, err, r.accountsEvery),
				Meta: map[string]any{"name": name},
			})
		}
		time.Sleep(r.accountsEvery)
	}
	defer release()
	// The stop also unmaps the name, so that the new one can take it.
	if err := r.stop(name, old.ID); err != nil && !errors.Is(err, errStillRuns) {
		return nil, nil, err
	}
	time.Sleep(4 * betweenAgents)
	info, s, err := r.Spawn(spec)
	if err != nil {
		r.notStarted(spec.desired, err)
	}
	return info, s, err
}

// findShepherdHandoff scans recent events for a shepherd_handoff record
// authored by an agent with the same name (the retired predecessor).
// Returns its summary body, or "" if no handoff is found.
// Used by anti-rot to seed the fresh replacement shepherd with context.
func (r *Runtime) findShepherdHandoff(name string) string {
	events := r.Events(200)
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.Kind == "shepherd_handoff" && e.Actor == name {
			return e.Body
		}
	}
	return ""
}
