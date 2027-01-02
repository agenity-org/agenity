package runtime

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

// Going on that leads nowhere (a circuit breaker for goes_on.go).
//
// An agent that goes on after a restart can be the reason for the next one: it begins the same
// large build, the memory is used up, the system ends all of them, and so on through the night.
// Each round costs a turn of each agent, and nobody sees it. So an agent that was told to go on
// so many times in vain within an hour (limits.InVain) stands still. The person reads that once,
// with what is known of the last end. Nobody has to come for it (docs/adr/0098): after a pause it is
// told once more, and when that is in vain too, the next pause is twice as long. The work goes on at
// once when they do something for it: they write to one of the team, type into its terminal, start it
// or change its model.
//
// A telling after which work went forward was not in vain. That is a commit of the agent or its
// ticket closed, for a lead also a commit of one of its agents or any ticket of its project closed.
// Both are still there after the next restart, so nobody does them again. Files that are in no
// commit do not count, and no words: a build that is cut off leaves files too.
//
// But agents commit at the end of each step because Agenity asks for it (method.go), and one that
// brings all down each time may do so before. So there is a number that nobody is told more often
// within an hour (limits.AnHour), whatever went forward.
//
// The same holds for an agent whose own container ends again and again, as when each try of a build
// uses up its memory (lost in elsewhere.go). Then the others go on, and the line names that agent.
// Such ends can lie so far apart that three never fall into one hour, and go on all night. Each
// costs a turn of the agent, which reads everything again, and one of its lead. So such an agent is
// not told more often than that within aNight either. Its lead hears it once.
//
// A program that ends by itself soon after each start needs none of this: it is not started any
// more after some tries (limits.Starts).
const (
	aNight     = 12 * time.Hour // also the longest pause
	firstPause = time.Hour
)

// pause is how long it stands still, by how often it has.
func (w *work) pause() time.Duration {
	long := firstPause
	for n := 1; n < w.Times && long < aNight; n++ {
		long *= 2
	}
	return min(long, aNight)
}

// stood is how often it stood still, and was told again in vain. What came after a night of good work is another matter.
func (w *work) stood(now time.Time) int {
	if now.Sub(w.Stood) > w.pause()+aNight {
		return 0
	}
	return w.Times
}

func (w *work) standsStill(now time.Time) {
	if w.Times = w.stood(now); w.Times == 0 {
		w.Said = false
	}
	w.Stands, w.Stood, w.Times = true, now, w.Times+1
}

// triesAgain lets those go on whose pause is over.
func (r *Runtime) triesAgain(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var c changed
	for _, d := range r.desired {
		if d.work.Stands && !r.stopping && now.Sub(d.work.Stood) >= d.work.pause() {
			d.work.Word, d.work.Stands = now, false
			c.agents = append(c.agents, d)
		}
	}
	if c.agents != nil {
		_ = r.changeLocked(c)
	}
}

// told is when an agent was told to go on within the last hour, since the person did something
// for it last, or its pause was over.
func (w *work) told(now time.Time) []time.Time { return w.since(w.Told, now.Add(-time.Hour)) }

func (w *work) since(all []time.Time, begin time.Time) []time.Time {
	return slices.DeleteFunc(slices.Clone(all), func(t time.Time) bool { return t.Before(begin) || !t.After(w.Word) })
}

// allNight is whether its container has ended again now, after so many times within aNight.
func (w *work) allNight(now time.Time, most patience) bool {
	return w.Cut != nil && w.Cut.ofItsContainer() && len(w.since(w.Lost, now.Add(-aNight))) >= most.hour
}

// within is in how much time an agent was told so often that it stands still.
func (w *work) within(now time.Time, most patience) string {
	if len(w.told(now)) < most.vain && w.allNight(now, most) {
		return "12 hours"
	}
	return "an hour"
}

// goesOnForPersonLocked notes that the person did something for d. All that stand still in its
// team, and those below it, go on. The caller holds mu.
func (r *Runtime) goesOnForPersonLocked(d *desired) {
	me, _ := r.standingLocked(d.spec.Name)
	var c changed
	for _, o := range r.desired {
		if len(o.work.Told) == 0 && !o.work.Stands && o.work.Times == 0 {
			continue
		}
		if is, _ := r.standingLocked(o.spec.Name); o == d || me.Team != "" && is.Team == me.Team || slices.Contains(o.above(), d.id) {
			o.work.Word, o.work.Stands, o.work.Said, o.work.Times = time.Now(), false, false, 0
			c.agents = append(c.agents, o)
		}
	}
	if c.agents != nil {
		_ = r.changeLocked(c)
	}
}

// leadsNowhere is whether d is not told to go on, because that has led nowhere so often. It
// stands still then.
func (r *Runtime) leadsNowhere(ctx context.Context, d *desired, info *SessionInfo, is Standing, o open, hooks WorkHooks) bool {
	r.mu.Lock()
	now, most := time.Now(), r.patience(d)
	told, allNight := d.work.told(now), d.work.allNight(now, most)
	r.mu.Unlock()
	n := len(told)
	if !allNight && (n < most.vain || n < most.hour && r.wentForward(ctx, d, info, is, o, hooks, told[n-most.vain])) {
		return false
	}
	r.mu.Lock()
	now = time.Now()
	stands := r.desired[d.id] == d && !r.stopping && d.work.Cut != nil && (len(d.work.told(now)) >= most.vain || d.work.allNight(now, most)) // else the person has just written
	within, own := d.work.within(now, most), stands && d.work.Cut.ofItsContainer()
	pause := time.Duration(0)
	if stands {
		d.work.standsStill(now)
		own, pause = own && d.work.Times == 1, d.work.pause()
		_ = r.saveLocked(d)
	}
	r.mu.Unlock()
	if stands {
		r.RecordEvent(Event{Kind: "work_stands_still", Actor: "runtime", Body: fmt.Sprintf("agent %q was told again and again within %s to go on, and is told again in %s", info.Name, within, pause), Meta: map[string]any{"name": info.Name}})
	}
	if name, lead := r.nameAndLead(d); own && lead != "" { // who else waits for it
		r.typeTo(lead, fmt.Sprintf("[agenity] %q stands still now: its container has ended again and again within %s, each time in the middle of its work. %s Agenity tells it to go on again in an hour, and then after longer pauses. The person has read that. You can give it a smaller or another piece with agenity.send_to_session: it runs in a new container and knows nothing of before. Or take it away with agenity.stop_session.", name, within, o.cut.Why))
	}
	return true
}

// wentForward is whether something of the work of d was finished since a time. What cannot be
// looked up does not count.
func (r *Runtime) wentForward(ctx context.Context, d *desired, info *SessionInfo, is Standing, o open, hooks WorkHooks, since time.Time) bool {
	commits := func(info *SessionInfo) bool {
		s, err := r.workSince(ctx, info, since)
		return err == nil && s.Commits
	}
	if commits(info) {
		return true
	}
	board := o.board
	if board == nil {
		board, _ = r.ticketsNow(ctx, hooks, is)
	}
	for _, t := range board {
		if t.Closed.After(since) && (o.leads || slices.ContainsFunc(o.tickets, func(m Ticket) bool { return m.Number == t.Number })) {
			return true
		}
	}
	if !o.leads {
		return false
	}
	var team []*SessionInfo
	r.mu.Lock()
	for _, one := range r.agentsOfLocked(d) {
		if info := r.info[r.byName[one.spec.Name]]; info != nil && !info.Exited {
			team = append(team, copyOf(info))
		}
	}
	r.mu.Unlock()
	return slices.ContainsFunc(team, commits)
}

// saysWhoStands tells the person once who stands still, as soon as it is known of all of a team.
func (r *Runtime) saysWhoStands(now time.Time) {
	r.mu.Lock()
	var speaker *desired
	var stand []*desired
	others := false // somebody of the team goes on
	why := r.lastEnd
	own := "" // what has ended, when it was not Agenity but what one agent has of its own
	within, does := "an hour", "It is tried again in an hour, and then after longer pauses. Write here, and it goes on at once."
	for _, d := range r.desired {
		if speaker != nil || !d.work.Stands || d.work.Said {
			continue
		}
		s, open := r.speaksForLocked(d), false
		stand, others = nil, false
		for _, o := range r.desired {
			if o.spec.itself || r.speaksForLocked(o) != s {
				continue
			}
			open = open || r.comesLocked(o, now) && now.Sub(r.loaded) <= r.pace.team
			others = others || !o.work.Turn.IsZero()
			if o.work.Stands {
				stand = append(stand, o)
			}
		}
		if !open {
			speaker = s
			if c := d.work.Cut; c != nil && c.Own { // that is of this one alone
				stand, why, own = []*desired{d}, c.Why, "program"
				if why != "" {
					own, within = "container", d.work.within(now, r.patience(d))
				}
				if c.Memory {
					does += " Say how it can do that in smaller steps, or it ends the same way."
				}
			} else {
				stand = slices.DeleteFunc(stand, func(o *desired) bool { return o.work.Cut != nil && o.work.Cut.Own })
			}
		}
	}
	if speaker == nil || r.stopping {
		r.mu.Unlock()
		return
	}
	slices.SortFunc(stand, func(a, b *desired) int { return a.created.Compare(b.created) })
	who, ended := "", "Agenity has ended"
	for i, d := range stand {
		switch d.work.Said = true; {
		case i > 0 && i == len(stand)-1:
			who += " and "
		case i > 0:
			who += ", "
		}
		who += d.spec.Name
	}
	switch {
	case own != "":
		ended, who = "The "+own+" of "+who+" has ended", who+" stands still"
	case !others:
		who = "the work stands still"
	case len(stand) == 1:
		who += " stands still"
	default:
		who += " stand still"
	}
	err := r.changeLocked(changed{agents: stand})
	r.mu.Unlock()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-goes-on] that work stands still is not saved, and is said again after the next restart: %v\n", err)
	}
	r.tellPerson(speaker, strings.Join(strings.Fields(fmt.Sprintf("%s again and again within %s, each time in the middle of this work. So that nothing more is used up in vain, %s now. %s %s", ended, within, who, why, does)), " "))
}

// ─── how Agenity itself ended ────────────────────────────────────

// Agenity writes into the file last-alive each half a minute that it runs, and at once when the
// memory gets low and when it is told to stop. When it is killed, the next one reads there until
// when it ran, and what is known of the reason. At an orderly end the rows say when that was.
const (
	saysItRuns = 30 * time.Second

	runsWell    = "runs"
	runsLow     = "runs, and the memory is nearly used up"
	wasToldStop = "was told to stop"
)

// saysItRunsLocked writes how Agenity is. The caller holds mu.
func (r *Runtime) saysItRunsLocked(now time.Time, how string) {
	if r.stateDir == "" || how == r.saidHow && now.Sub(r.saidAlive) < saysItRuns {
		return
	}
	r.saidAlive, r.saidHow = now, how
	if err := os.WriteFile(r.lastAlive(), []byte(now.UTC().Format(time.RFC3339)+"\n"+how+"\n"), 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-goes-on] that Agenity runs cannot be noted: %v\n", err)
	}
}

func (r *Runtime) isAlive(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopping {
		return
	}
	how := runsWell
	if r.memoryLow {
		how = runsLow
	}
	r.saysItRunsLocked(now, how)
}

// howItEndedLast reads when Agenity ran last, zero when nobody knows, and says to the person what
// is known of its end.
func howItEndedLast(file string) (at time.Time, why string) {
	is, err := os.Stat(file)
	if err != nil {
		return time.Time{}, ""
	}
	text, _ := os.ReadFile(file)
	_, how, _ := strings.Cut(string(text), "\n")
	switch strings.TrimSpace(how) {
	case runsWell:
		why = "The last time it ended without a word: it crashed, or the system ended it, as it does when the memory is used up."
	case runsLow:
		why = "The last time its memory was nearly used up right before, and then the system ends it. " + ownContainers
	case wasToldStop:
		why = "The last time it was told to stop from outside, as an update does, or a cluster that takes it for dead."
	}
	return is.ModTime(), why
}
