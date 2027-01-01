package runtime

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

// An agent whose money is used up cannot go on, whatever it tries: the gate on the way to its model refuses each call
// (model_gate.go). So the daemon knows by itself who rests, why and until when, and says so to everybody who asks
// (docs/adr/0048). Nothing of it is stored but that the agent is told as soon as it can go on (desired.owed).

// noMoney is an ErrSpent with what a person reads of it.
type noMoney struct {
	halt Halt
	says string // to an agent
}

func (u *noMoney) Error() string { return ErrSpent.Error() + ": " + u.says }
func (u *noMoney) Unwrap() error { return ErrSpent }

// usedUpLocked is why the gate passes on no call of d now, nil when it does, and for an agent whose calls cost
// nothing that is counted. The caller holds mu.
func (r *Runtime) usedUpLocked(d *desired) *noMoney {
	source, pays := takesMoney(d.withLead(Plan{})[0])
	if !pays {
		return nil
	}
	if no := r.spentLocked(d); no != nil && !r.getsMoreLocked(d) {
		return no
	}
	return r.today.spent(source, r.perDay(source))
}

// getsMoreLocked says whether the next call of d brings money without a yes, see planGoesOnLocked. The caller holds mu.
func (r *Runtime) getsMoreLocked(d *desired) bool {
	return slices.ContainsFunc(append([]string{d.id}, d.above()...), func(id string) bool {
		a := r.desired[id]
		return a != nil && r.unaskedLocked(a) > a.used()
	})
}

// restsLocked is that as everybody hears it who asks for the agents, nil while d has money or does not run. The caller holds mu.
func (r *Runtime) restsLocked(d *desired) *Halt {
	no := r.usedUpLocked(d)
	if no == nil || d.state != stateRuns {
		return nil
	}
	h := no.halt
	if !d.last.IsZero() {
		h.Answered = new(d.last)
	}
	return &h
}

// rests are the agents that cannot go on for want of money, by their IDs.
func (r *Runtime) rests() map[string]*Halt {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := map[string]*Halt{}
	for id, d := range r.desired {
		if h := r.restsLocked(d); h != nil {
			all[id] = h
		}
	}
	return all
}

// isRefused notes that the gate has passed on no call of an agent: it is told when it can go on. It returns why.
func (r *Runtime) isRefused(by Caller, why *noMoney) error {
	r.mu.Lock()
	d := r.desired[by.ID]
	first := d != nil && !d.refusedMoney
	if d != nil {
		d.refusedMoney = true
		if !d.owed && !d.spec.itself {
			d.owed = true
			_ = r.saveLocked(d) // what is not saved is saved with the next change
		}
	}
	r.mu.Unlock()
	if first { // its program asks again and again
		r.RecordEvent(Event{Kind: "money_used_up", Actor: by.Name, Body: why.Error()})
	}
	return why
}

// holdsBack is why a message that an agent has not read is not typed now, "" when it is: its model would not be
// asked. The agent hears of it as soon as it can go on.
func (r *Runtime) holdsBack(message string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range r.desired {
		if d.spec.itself || !slices.Contains(d.work.Unread, message) {
			continue
		}
		if no := r.usedUpLocked(d); no != nil {
			d.owed, d.typed.messages, d.work.Waits = true, without(d.typed.messages, message), without(d.work.Waits, message)
			_ = r.saveLocked(d)
			return no.says
		}
	}
	return ""
}

// goOnWithMoney tells the agents whose models take calls again: a new day has begun, or a person has given them more.
// Each hears it once, and only one that was refused or that has got a message meanwhile.
func (r *Runtime) goOnWithMoney(halted map[string]*Halt) {
	type one struct {
		*desired
		name   string
		unread []string
	}
	var goOn []one
	r.mu.Lock()
	tell := r.workHooks.Tell
	for _, d := range r.desired {
		if !d.owed || halted[d.id] != nil || r.pausedLocked(d) || d.rests != nil || d.shift != nil || d.led != "" || d.state != stateRuns || r.sessions[r.byName[d.spec.Name]] == nil {
			continue
		}
		d.owed = false
		if r.saveLocked(d) != nil { // the next Agenity would tell it once more
			d.owed = true
			continue
		}
		goOn = append(goOn, one{d, d.spec.Name, slices.Clone(d.work.Unread)})
	}
	r.mu.Unlock()
	for _, o := range goOn {
		if r.isToldToGoOn(o.desired) { // of a restart, and with it of all this
			continue
		}
		text := moneyText + unreadText(o.unread)
		if tell == nil {
			r.sayTo(o.desired, text)
		} else if err := tell(o.name, text); err != nil { // it never got there
			fmt.Fprintf(os.Stderr, "[agenity-goes-on] %s could not be told that its model takes calls again: %v\n", o.name, err)
			r.mu.Lock()
			o.owed = true
			r.mu.Unlock()
		}
	}
}

const moneyText = "This is Agenity, not the person. Nobody waits for an answer to this message. There is money for your model again. Go on with your work where you stopped."

// unreadText names messages that nobody has read, "" when there are none. It is one line, for it can be typed.
func unreadText(messages []string) string {
	if len(messages) == 0 {
		return ""
	}
	return " These messages nobody has read yet. Read each one with agenity.get_task, and answer what is open: " + strings.Join(messages, ", ") + "."
}
