package runtime

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/limits"
)

// Nobody waits for the yes of a person who has not switched that on (docs/adr/0098). Each kind of question has a limit of the area "You are
// asked", and it is shipped with "no". Whoever would ask looks here first, and goes on by a way of its own where nobody is asked.

// MayAsk is the one place that says whether the work of a project waits for a person when this comes.
func (r *Runtime) MayAsk(project string, when limits.ID) bool { return r.limits().Is(project, when) }

// MayAskAt is the same for who knows only the repository.
func (r *Runtime) MayAskAt(repo string, when limits.ID) bool { return r.LimitAt(repo, when) != 0 }

// AgentAsks says whether something of this kind waits for the person when an agent sends it. What only their hands can do always does. Else it
// is a question in the conversation in which they are now, or of a lead that plans, where they want to be asked before bigger work.
func (r *Runtime) AgentAsks(from string, kind foryou.Kind) bool {
	is, _ := r.Standing(from)
	switch {
	case from == Itself || !foryou.Asks(kind) || kind == foryou.Task || r.MayAsk(is.Team, limits.AgentsAsk):
		return true
	case kind == foryou.Question:
		return is.Leads() && r.MayAsk(is.Team, limits.AskFirst) || r.IsWith(r.forWhom(from), is.id)
	}
	return false
}

// asksNobody is for words of an agent that end with a question where nobody is asked: it waits for nothing. When they end its turn, it is told to
// go on, once for each message of the person. of is that message.
func (r *Runtime) asksNobody(m told, of string) {
	if m.kind != "" || m.daemon || m.instead || m.quiet || !isQuestion(m.body) || r.AgentAsks(m.from, foryou.Question) {
		return
	}
	r.mu.Lock()
	d, tell := r.wantedLocked(m.from), false
	if d != nil {
		d.asked = time.Time{}
		if of = cmp.Or(of, m.id); m.answers && d.ownWay != of {
			d.ownWay, tell = of, true
		}
	}
	r.mu.Unlock()
	if tell {
		r.goesOnAlone(m.from, "")
	}
}

func (r *Runtime) goesOnAlone(name, question string) {
	r.hears(name, "This is Agenity, not the person. Nobody answers your question"+question+": here the person is not asked. Take your own best answer and go on. Tell it with agenity.send_to_session to operator, kind decision, with what it would take to turn it back.")
}

func (r *Runtime) hears(name, text string) {
	r.mu.Lock()
	tell := r.workHooks.Tell
	r.mu.Unlock()
	if tell == nil {
		return
	}
	if err := tell(name, text); err != nil {
		fmt.Fprintf(os.Stderr, "[for-you] %s does not hear that nobody answers its question: %v\n", name, err)
	}
}

// AsksNoMore ends what the person would not be asked any more: it lies there from before, or they have left the conversation in which it came. Whoever
// waited for it goes on.
func (r *Runtime) AsksNoMore() {
	r.allowsInItsOwn(context.Background())
	for _, q := range r.asked() {
		name, now, tell := r.NameNow(q.By), "", func(string) {}
		switch {
		case name == "" || q.Talking || q.Plan+q.Does != "" || strings.HasPrefix(q.Text, automationAsks):
			continue
		case q.Ask != "": // an Agenity before this one has asked what becomes of it
			now, tell = name+" goes on without it.", func(name string) {
				r.hears(name, "This is Agenity. The person is not asked any more what becomes of "+q.Ask+", of which nothing has come. Go on without it: take your own best way, and tell it with agenity.send_to_session to operator, kind decision.")
			}
		case q.Proof: // whoever waits for that is asked again, see runtimehttp/asks_in_place.go
			if r.MayAskAt(q.Repo, limits.ProofAsk) {
				continue
			}
			now = "another agent looks."
		case q.Checks != "":
			if r.MayAsk(q.Team, limits.ReadersAsk) || r.Limit(q.Team, limits.TestChanges) == limits.ByThePerson {
				continue
			}
			now, tell = "an agent that has not written it says it.", func(name string) {
				r.hears(name, "This is Agenity. The person is not asked any more whether your change of the checks may stay. Call agenity.change_checks with branch and why again: then an agent that has not written it looks at it.")
			}
		case r.AgentAsks(name, q.Kind):
			continue
		default:
			now, tell = name+" takes its own best answer and goes on.", func(name string) { r.goesOnAlone(name, " “"+shortLine(q.Text, 200)+"”") }
		}
		if q, ended := r.forYou.End(q.ID, foryou.Gone, "You are not asked this any more: "+now, time.Now()); ended {
			r.wakeForPerson(q.Team)
			tell(name)
		}
	}
}
