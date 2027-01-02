package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// Stop, start and start fresh, as a person means them: a stopped agent is still there.
//
// Stop and StopFor remove an agent. StopAndKeep only ends its program. The agent stays
// wanted, with its home, its conversation and its place in the teams, and nobody but a
// person starts it, also not the next daemon. Start goes on with its conversation, as
// Restart does. StartFresh begins a new one; the earlier one stays in the agent's home.
// An agent whose program ends by itself without an error, as with /exit, is stopped in the
// same way; see markExited.

// StopAndKeep ends the program of the agent called name, which stays in the list until
// somebody starts or removes it. The error is ErrNotSaved when it is stopped and the next
// daemon starts it again, and errStillRuns when its container could not be stopped. It is NotKept,
// and the agent goes on, when what it has in a container of its own could not be saved.
func (r *Runtime) StopAndKeep(by Doer, name string) error { return r.StopNow(by, name, false) }

// StopNow is StopAndKeep. With anyway somebody has read that, and it may be lost.
func (r *Runtime) StopNow(by Doer, name string, anyway bool) error {
	notSaved, still, err := r.stopAndKeep(name, anyway)
	if err != nil {
		return fmt.Errorf("runtime.Stop: %w", err)
	}
	r.did(by, "agent_stopped", fmt.Sprintf("agent %q was stopped", name), map[string]any{"name": name})
	r.mu.Lock()
	d := r.wantedLocked(name)
	r.mu.Unlock()
	if d != nil {
		r.isEnded(d, by, "has stopped it")
	}
	r.broadcast()
	if notSaved != nil {
		notSaved = fmt.Errorf("%q is stopped now, but it starts again when Agenity does, because %w. Stop it once more when Agenity can write again", name, notSaved)
	}
	return errors.Join(notSaved, still)
}

func (r *Runtime) stopAndKeep(name string, anyway bool) (notSaved, still, err error) {
	r.mu.Lock()
	d := r.wantedLocked(name)
	if _, err := r.agentLocked(name); err != nil && !errors.Is(err, ErrBusy) && d != nil && d.state != stateRuns {
		d.stopped, d.state, d.lastError, d.output, d.ended, d.missing = true, stateStopped, "", "", "", time.Time{}
		notSaved = r.saveLocked(d)
		r.mu.Unlock()
		r.endsLeft(d, anyway)
		return notSaved, nil, nil
	}
	r.mu.Unlock()

	agents, release, err := r.claim(name)
	if err != nil {
		return nil, nil, err
	}
	defer release()
	r.mu.Lock()
	if d = r.desired[agents[0].AgentID]; d == nil {
		r.mu.Unlock()
		return nil, nil, fmt.Errorf("somebody removed %q", name)
	}
	r.mu.Unlock()
	if err := r.mayEnd(d, anyway); err != nil {
		return nil, nil, err
	}
	r.mu.Lock()
	d.stopped, d.ended, d.missing = true, "", time.Time{} // first: when the daemon ends now, the next one does not start it
	notSaved = r.saveLocked(d)
	r.mu.Unlock()
	if err := r.stop(name, agents[0].ID); errors.Is(err, errStillRuns) || errors.As(err, new(*NotKept)) {
		still = err
	} // with another error it ended by itself meanwhile, and does not run either
	r.mu.Lock()
	defer r.mu.Unlock()
	d.state, d.lastError, d.output = stateStopped, "", ""
	return notSaved, still, nil
}

// IsStopped says whether the agent called name is one that somebody stopped, or that ended
// by itself.
func (r *Runtime) IsStopped(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	return d != nil && d.stopped
}

// StartFresh starts an agent, or restarts it, with a new conversation. Its files stay.
func (r *Runtime) StartFresh(name string) (*SessionInfo, error) {
	return r.StartNow(itDoes, name, false, false)
}

// WhyNot says why an agent has no session although there is one of this name or ID. It is
// nil for one that has a session, and when nobody knows it.
func (r *Runtime) WhyNot(agent string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := cmp.Or(r.desired[agent], r.wantedLocked(agent))
	if d == nil {
		return nil
	}
	_, err := r.agentLocked(d.spec.Name)
	return err
}

// leaves is why an agent is told nothing although its program still runs, and nil for any other one: the next one has its place already, as
// when it moves, and its program ends in a moment. Nobody would read there what comes now.
func (r *Runtime) leaves(info *SessionInfo) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if info == nil || info.AgentID == "" || r.desired[info.AgentID] != nil || r.wantedLocked(info.Name) == nil {
		return nil
	}
	return r.busyLocked(info.Name)
}

// busyLocked is the error for an agent that somebody is stopping, to start it again or to
// leave it stopped. The caller holds mu.
func (r *Runtime) busyLocked(name string) error {
	if d := r.wantedLocked(name); d != nil && d.stopped {
		return fmt.Errorf("%q is being stopped; %w", name, ErrBusy)
	}
	return fmt.Errorf("%q is being restarted or handed off; %w", name, ErrBusy)
}

// betweenLocked are the agents that somebody stops at this moment, to start them again or
// to leave them stopped. They have no session, and are listed all the same: else each
// restart takes the agent out of every list for a moment. The caller holds mu.
func (r *Runtime) betweenLocked() (all []*SessionInfo) {
	for name := range r.restarting {
		d := r.wantedLocked(name)
		if d == nil || d.spec.itself || d.state != stateRuns || r.info[r.byName[name]] != nil {
			continue
		}
		info := d.infoLocked()
		info.ComingBack = &ComingBack{State: stateStarting}
		if d.stopped {
			info.ComingBack.State = stateStopped
		}
		all = append(all, r.shownLocked(info))
	}
	return all
}

// CheckNewName is CheckName for the name that somebody gives an agent now. Without a
// space it can always be written as @name. The agents that have one with a space keep it.
func CheckNewName(name string) error {
	if near := strings.Join(strings.Fields(name), "-"); near != "" && strings.ContainsFunc(name, unicode.IsSpace) {
		return fmt.Errorf("a name cannot have a space in it. Try %q", near)
	}
	if isItself(name) {
		return errItsName
	}
	return CheckName(name)
}

var errItsName = fmt.Errorf("the name %s belongs to Agenity itself. Choose another one", Itself)

// ownHomeLocked is the home that a new agent called name gets back when the last agent of
// this name had one with a number, "" when it had none; see placeLocked. The caller holds mu.
func (r *Runtime) ownHomeLocked(name string, taken map[string]bool, spec SpawnSpec) string {
	for n := 2; ; n++ {
		place := fmt.Sprintf("%s-%d", name, n)
		if _, err := os.Lstat(filepath.Dir(r.whose(place))); err != nil {
			return ""
		}
		if of, _ := os.ReadFile(r.whose(place)); string(of) == name && !taken[place] && r.homeGoesTo(place, spec) {
			return place
		}
	}
}
