package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/register"
)

// Agenity itself is an agent too: the one that the person speaks with above all projects
// (docs/adr/0019). It belongs to none, the daemon starts it by itself, and it does no work: it has
// no file, no shell and no repository, only the few tools of internal/mcpserver/itself.go. It tells
// the person what the leads have reported, and gives them what the person says.
//
// It is in no list of agents. Nothing of it is stored but its chat: each start begins a new
// conversation, and what counts of the earlier ones is in its briefing.

// Itself is the name of that agent, and of the team that its chat belongs to.
const Itself = "Agenity"

// itselfID is the same at every start, so that it stays one agent for what is kept about it.
var itselfID = uuid.NewSHA1(uuid.NameSpaceDNS, []byte("itself.agenity")).String()

// itselfFolder is the name of the empty folder that it runs in.
const itselfFolder = "agenity-itself"

// OfItself says whether Claude Code keeps the conversations of Agenity itself in a folder of this name.
func OfItself(folder string) bool { return strings.HasSuffix(folder, "-"+itselfFolder) }

// isItself says whether nobody else can have this name. It may differ in its letters' size only
// from what a person would take for Agenity.
func isItself(name string) bool { return strings.EqualFold(name, Itself) }

// Heard is something that somebody wrote to Agenity.
type Heard struct {
	From string // the name of an agent, "" for the person
	Lead bool   // of the project
	Team string // the project of that agent
	Told bool   // the agent told this to the person, who had asked it through Agenity
	Of   string // the message that its answer belongs to: of the person, or the open question of an agent
	Text string
	At   time.Time // when, see PersonsClock. Only Agenity gets it, beside the text
	// Place is what the person had in front of them on the page, as one line of JSON, "" where nobody knows it.
	Place string
	// Person is the ID of who says it, or of whom it was told to. "" is the first one, see people.go.
	Person string
	// On is on whose subscription it is answered: that person's, and for an agent that of who ordered its work.
	On string

	first *first    // Person asks From, who is at work, and Agenity answers first; see first_answer.go
	only  *[]string // who may have the words of From, nil for everybody; see only.go
}

// forPerson says whether the person waits for what Agenity says about it.
func (h Heard) forPerson() bool { return h.From == "" || h.Told || h.first != nil }

// sameTurn says whether Agenity hears both at once.
func (h Heard) sameTurn(o Heard) bool {
	return h.From == o.From && h.Told == o.Told && h.Person == o.Person && h.On == o.On && h.Place == o.Place && h.first == nil && o.first == nil
}

// ItselfHooks is what Agenity itself needs of the rest of the program. person is the one whose conversation it
// is, NoPerson when it is that with the agents.
type ItselfHooks struct {
	// Runs says on what for this person: a program and a model. ok is false while they have no account for one.
	Runs func(person string) (program, model string, ok bool)
	// Briefing is what it has to know at a start.
	Briefing func(person string) string
	// Projects is what the tool projects shows at this moment, in short and in one line of JSON. It
	// goes along with what the person says. nil where nobody knows it.
	Projects func(person string) string
	// Answer gives an agent of a project the answer to what it wrote to Agenity.
	Answer func(agent, text string)
	// Instead lets a model that is paid by use answer what was heard, while no subscription does.
	// nil where nobody lets it.
	Instead func(ctx context.Context, person, heard string) (words string, err error)
	// CutOff is what people said before this start of the program, and nobody has answered.
	CutOff func() []Heard
}

// ForNow is in each note that says on what it answers for a while.
const ForNow = " For now I answer on "

// itself is what the daemon knows about that agent. One message after the other is typed: so it is
// certain whom each answer is for, and on whose word it passes something on. Whoever needs the mu of
// the Runtime too takes that one first.
type itself struct {
	takes  sync.Mutex // whoever takes the next message, from the look at the projects on. It comes before both mu
	mu     sync.Mutex
	hooks  ItselfHooks
	people People          // nil while there is one
	with   string          // whose conversation it is, see startsWith
	on     string          // on whose subscription it answers now, or will next
	waits  []Heard         // not typed yet
	aside  []Heard         // the same, of those who have nothing on which it could answer. See putsAside
	asked  map[string]bool // who of them knows that
	now    []Heard         // what it answers at the moment
	since  time.Time
	ends   bool             // this conversation is over, and nothing more is typed into it
	did    *did             // what it has set going in this turn
	broken []leftOver       // what is left of the turns that broke off after that
	said   map[string]*said // by each person
	typed  int              // how many letters its conversation has
	why    string           // it does not run, and why

	refused map[string]bool           // the subscriptions on which its model gave no answer since the last one
	instead instead                   // it answers on another model for a while
	anew    bool                      // the person wants a new conversation, on what they have chosen
	left    string                    // for the person: why it leaves the subscription of its maker for that of another one
	guest   bool                      // it runs at another maker than the person has chosen, and they know it
	steps   []ItselfStep              // what it did without a program
	clocks  map[string]*time.Location // of each person, none while nobody has said it
	shown   string                    // the projects, as this conversation has got them last
	only    *[]string                 // who reads what goes out of this conversation, see only.go
}

// said are the words of a person since something was passed on.
type said struct {
	words []string
	used  bool // some were passed on: the next ones are about something new
}

// leftOver is what a person hears of a turn that broke off.
type leftOver struct{ person, text string }

// did is what one turn has set going, each in words that go on after "I have". Every turn has its
// own: a tool can take longer than its turn, and then it notes nothing for the next one.
type did struct {
	what   []string
	person string
}

func (d *did) some() bool { return d != nil && len(d.what) > 0 }

const (
	// mostTurn is after how long a turn that has not ended is given up.
	mostTurn = 90 * time.Second
	// mostTalk is from how many letters on Agenity begins a new conversation when it has nothing to
	// do. Each of its answers pays for all of them again.
	mostTalk = 120_000
	// mostHeard is how much of one message it gets.
	mostHeard = 24_000
	// mostPersonWords is how many of the last messages of the person it can quote.
	mostPersonWords = 6
)

// itselfLooks is how often somebody looks whether Agenity itself runs, when nobody has asked for it. Tests change it.
var itselfLooks = 3 * time.Second

// KeepItself lets Agenity itself run from now on, until ctx ends.
func (r *Runtime) KeepItself(ctx context.Context, hooks ItselfHooks) {
	r.itself.mu.Lock()
	r.itself.hooks = hooks
	r.itself.mu.Unlock()
	if hooks.CutOff != nil {
		for _, h := range hooks.CutOff() {
			r.HearsItself(h)
		}
	}
	for every := time.NewTicker(itselfLooks); ; {
		r.keepItself()
		select {
		case <-ctx.Done():
			every.Stop()
			return
		case <-every.C:
		case <-r.itselfWakes:
		}
	}
}

// keepItself starts Agenity itself when it does not run and could, and begins its conversation anew
// when that has become long or its subscription is full.
func (r *Runtime) keepItself() {
	if !r.inUse() {
		return
	}
	r.mu.Lock()
	d, stopping := r.desired[itselfID], r.stopping
	on := ""
	var state comingBack
	leaves := false
	if d != nil {
		state, on = d.state, d.spec.For
		leaves = r.itselfOff != "" && r.itselfOff == d.spec.ClaudeAccount
	}
	r.mu.Unlock()
	if stopping {
		return
	}
	r.putsAside()
	t, chosen := &r.itself, r.answersOnChosen(r.itselfBy()) // a model that is paid by use: it needs no program
	if d == nil && !chosen {
		r.startItself()
	}
	t.mu.Lock()
	anew := d != nil && (t.anew || chosen) && (len(t.now) == 0 || t.instead.answers)
	if d == nil && chosen {
		t.anew = false // nothing runs that could be on something else
	}
	t.mu.Unlock()
	if anew {
		_ = r.beginItselfAnew(d)
		r.typeToItself()
		return
	}
	if d == nil || state != stateRuns { // else BringBack starts it
		r.typeToItself()
		return
	}
	r.codexGaveNoAnswer(d)
	instead, moves := r.onInstead(), r.itselfMoves(d)
	t.mu.Lock()
	idle := len(t.now) == 0 && len(t.waits) == 0
	var lost []Heard
	left, hangs := "", len(t.now) > 0 && !t.instead.answers && time.Since(t.since) > mostTurn
	if hangs {
		// It may still work on that. The next message in the same conversation could then lend it
		// the word of somebody else, so this one ends.
		fmt.Fprintf(os.Stderr, "[agenity-itself] no answer came within %s, so it begins anew\n", mostTurn)
		if t.did.some() {
			t.hearsAgainLocked() // that puts nothing back then, and the person hears what was done
		} else if t.now[0].forPerson() {
			left = t.leftLocked("Please say it once more.")
		}
		lost, t.now = t.now, nil
	}
	other := len(t.now) == 0 && len(t.waits) > 0 && (t.whoseLocked(t.waits[0]) != t.with || t.waits[0].On != on)
	anew = hangs || idle && (leaves || moves || t.typed > mostTalk) || (t.instead.missed || other) && !instead && len(t.now) == 0
	t.ends = anew
	t.mu.Unlock()
	if anew || r.itselfHasNoRoom(d) {
		_ = r.beginItselfAnew(d)
		what := fmt.Sprintf("My model has not answered for %d seconds, and nobody told me why.", int(mostTurn.Seconds()))
		if hangs && !r.goesInstead(lost, what, "") && left != "" {
			r.itselfTells(lost[0].Person, "[failure] "+what+" I have begun anew. "+left)
		}
		return
	}
	r.typeToItself()
}

func (r *Runtime) startItself() {
	t := &r.itself
	t.mu.Lock()
	t.anew = false // before it is read what the person has chosen: whoever chooses later wants the next one
	t.mu.Unlock()
	with, on := t.startsWith()
	program, model, ok := t.hooks.Runs(on)
	if !ok {
		return
	}
	if register.IsClaude(program) && !r.claudeCallsTools() {
		t.says("The Claude Code of this computer is older than 2.1.118. Update it.")
		return
	}
	folder := filepath.Join(r.stateDir, "workspaces", itselfFolder)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.says(err.Error())
		return
	}
	_, _, err := r.Spawn(SpawnSpec{
		Name: Itself, Team: Itself, AgentSlug: program, Role: RoleWorker, Cwd: folder, itself: true, DisableGraphify: true,
		StatSheet: AgentStatSheet{ModelTier: model}, with: with, For: on,
	})
	if errors.Is(err, ErrBusy) {
		return // the one before it is still being stopped, and the next look starts it
	}
	if err != nil {
		t.says(err.Error())
		return
	}
	r.mu.Lock()
	r.itselfOff = ""
	r.mu.Unlock()
	t.says("")
	by := itsOrder(on)
	_, lacks, _ := r.itselfCouldRun("", by)
	t.mu.Lock()
	why, told := t.left, t.guest
	t.left, t.guest = "", lacks != ""
	t.mu.Unlock()
	if lacks == "" || told {
		return
	}
	if why == "" && roomOf(r.rooms(time.Now()), lacks).works {
		why = r.whyItLeaves(lacks, "rate_limit")
	}
	program, model = r.shown(Choice{program, model}, by)
	r.itselfTells(t.speaksWith(), fmt.Sprintf("[note] %s"+ForNow+"%s with %s.", cmp.Or(why, r.whyItLeaves(lacks, "authentication_failed")), program, model))
}

func (r *Runtime) whyItLeaves(on, reason string) string {
	what, helps, _ := r.whyNoAnswer(on, reason)
	if reason == "rate_limit" {
		return what // it goes back there by itself
	}
	return what + " " + helps
}

// leftOfItself says whether an agent is one that took the place of Agenity itself: until 0.35.0 it
// handed over like an agent of a project, and the next one was saved as such. At the next start it
// had the name, and Agenity itself could not run.
func leftOfItself(d *desired) bool {
	return d.id != itselfID && d.spec.Name == Itself && d.spec.Team == Itself && filepath.Base(d.spec.Cwd) == itselfFolder
}

// says notes why it does not run, and writes it into the log once.
func (t *itself) says(why string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if why != t.why && why != "" {
		fmt.Fprintf(os.Stderr, "[agenity-itself] it does not start: %s\n", why)
	}
	t.why = why
}

// itselfHasNoRoom says whether its subscription is full or refused and another one is not, of the same maker:
// its program runs on no other.
func (r *Runtime) itselfHasNoRoom(d *desired) bool {
	r.mu.Lock()
	on, by := d.spec.ClaudeAccount, d.spec.order()
	r.mu.Unlock()
	all := r.forOrder(r.rooms(time.Now()), by)
	is := roomOf(all, on)
	return (is.closed || is.barred) && itselfCanLeave(all, on)
}

// itselfCanLeave says whether Agenity itself can run on another subscription than this one. From one
// that Claude does not let it use it goes to no other one of that kind, and from one to the next only
// where the maker allows it.
func itselfCanLeave(all []room, on string) bool {
	is := roomOf(all, on)
	return slices.ContainsFunc(all, func(s room) bool {
		return s.id != on && s.maker == is.maker && !s.alone && s.works && !s.closed && s.use == ForAll && !(is.barred && s.barred)
	})
}

// beginItselfAnew ends it. The next look starts it, on the subscription with the most room.
func (r *Runtime) beginItselfAnew(d *desired) error {
	r.mu.Lock()
	r.itself.mu.Lock()
	still := r.desired[itselfID] == d
	r.itself.ends = still
	r.itself.mu.Unlock()
	r.mu.Unlock()
	if !still {
		return nil // somebody else has just ended it, and the next one is new already
	}
	r.tellsWhatBrokeOff()
	if err := r.Stop(d.spec.Name); err != nil {
		r.itself.mu.Lock()
		r.itself.ends = false
		r.itself.mu.Unlock()
		fmt.Fprintf(os.Stderr, "[agenity-itself] it goes on with its long conversation: %v\n", err)
		return err
	}
	r.wakeItself()
	return nil
}

func (r *Runtime) wakeItself() {
	select {
	case r.itselfWakes <- struct{}{}:
	default:
	}
}

// ItselfState says whether Agenity itself runs, and why not, as this person sees it. on is false where nobody lets
// it run.
func (r *Runtime) ItselfState(person string) (on, runs bool, why string) {
	if r.several() && !r.itselfCan(person) {
		return true, false, needsForItself
	} else if r.itselfBy().Person != person {
		return true, true, "" // it works for somebody else now, and comes when this one writes
	}
	if r.onInstead() {
		return true, true, ""
	}
	r.mu.Lock()
	d := r.desired[itselfID]
	if d != nil {
		runs, why = d.state == stateRuns, d.lastError
	}
	r.mu.Unlock()
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	if d == nil {
		why = r.itself.why
	}
	return r.itself.hooks.Runs != nil, runs, why
}

// ─── what it hears ───────────────────────────────────────────────

// PersonIsAt notes how many minutes the clock of a person is ahead of UTC. The daemon can run
// anywhere, so their page and their phone say it with each message.
func (r *Runtime) PersonIsAt(person string, minutes int) {
	if minutes < -12*60 || minutes > 14*60 {
		return // no clock is that far away
	}
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	if r.itself.clocks == nil {
		r.itself.clocks = map[string]*time.Location{}
	}
	r.itself.clocks[person] = time.FixedZone("", minutes*60)
}

// PersonsClock is what time it is now where the person is, in UTC while nobody knows where.
func (r *Runtime) PersonsClock(person string) time.Time {
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	return time.Now().In(cmp.Or(r.itself.clocks[person], time.UTC))
}

// OnTheClock is such a time as Agenity itself gets it. "UTC" alone says that nobody knows the zone.
func OnTheClock(at time.Time) string {
	zone := " UTC-07:00"
	if at.Location() == time.UTC {
		zone = " UTC"
	}
	return at.Format("Monday 2 January 2006, 15:04" + zone)
}

// aroundText is what stands before and behind the words of a message, see turnText. A model can repeat
// it, or put the like around its own words, and that is not for the person.
var aroundText = regexp.MustCompile(`\[[^\[\]]*, \w+ \d{1,2} \w+ \d{4}, \d\d:\d\d UTC[^\[\]]*\] *|(?m:^(?:PLACE|PROJECTS|FACTS) \{.*$)`)

// HearsItself gives Agenity a message. What the person says comes before what agents say.
func (r *Runtime) HearsItself(h Heard) {
	if h.On = h.Person; !h.forPerson() {
		h.On = "" // what comes from outside belongs to the person whose Agenity it is
		if by, known := r.OrderIn(h.From); known {
			h.On = by.Person
		}
	}
	if long := []rune(h.Text); len(long) > mostHeard {
		h.Text = string(long[:mostHeard]) + " … (cut here, the whole stands in the chat of the project)"
	}
	t := &r.itself
	t.mu.Lock()
	if h.first != nil { // the person waits
		at := slices.IndexFunc(t.waits, func(o Heard) bool { return o.From != "" && o.first == nil })
		if at < 0 {
			at = len(t.waits)
		}
		t.waits = slices.Insert(t.waits, at, h)
	} else if h.From == "" {
		is := t.said[h.Person]
		if is == nil || is.used {
			is = &said{}
		}
		if is.words = append(is.words, h.Text); len(is.words) > mostPersonWords {
			is.words = is.words[len(is.words)-mostPersonWords:]
		}
		if t.said == nil {
			t.said = map[string]*said{}
		}
		t.said[h.Person] = is
		at := slices.IndexFunc(t.waits, func(o Heard) bool { return o.From != "" })
		if at < 0 {
			at = len(t.waits)
		}
		t.waits = slices.Insert(t.waits, at, h)
	} else {
		t.waits = append(t.waits, h)
	}
	t.mu.Unlock()
	r.typeToItself()
}

// HasItself says whether Agenity itself is here: it runs, or it can as soon as it is started. Where
// no account is connected on which it could, there is none, and the person speaks with the leads. With
// several people it is here for all of them, and tells whoever has no account that one is missing.
func (r *Runtime) HasItself() bool {
	r.itself.mu.Lock()
	can := r.itself.hooks.Runs
	r.itself.mu.Unlock()
	if can == nil || !r.inUse() {
		return false
	}
	r.mu.Lock()
	started := r.desired[itselfID] != nil
	r.mu.Unlock()
	if started || r.several() {
		return true
	}
	return r.itselfCan("")
}

// ItselfWorks says whether it is about to answer this person, or an agent that works for them.
func (r *Runtime) ItselfWorks(person string) bool {
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	return len(r.itself.now) > 0 && r.itself.now[0].On == person && r.itself.now[0].first == nil // that one stands in another chat
}

// inUse is an installation that a person has set up, or that has agents from before there was a
// setup. Until then the page asks for what is missing, and Agenity has nobody to speak with. Where
// Agenity itself has run once it is in use for good, also when a person deletes the last agent. An
// installation that brings a model for it is in use from the beginning: there is somebody to ask.
func (r *Runtime) inUse() bool {
	r.mu.Lock()
	others := len(r.desired)
	if r.desired[itselfID] != nil {
		others--
	}
	r.mu.Unlock()
	if others > 0 || r.Setup().Finished || r.bringsSpeaker() {
		return true
	}
	_, err := os.Stat(filepath.Join(r.stateDir, "workspaces", itselfFolder))
	return err == nil
}

// toItself is the end of the way of a message to Agenity itself. It is stored as one that has
// arrived: when Agenity does not run now, it hears it as soon as it does.
func (d *A2ADeliverer) toItself(ctx context.Context, msg a2a.Message) (*a2a.Task, error) {
	text, err := a2a.ExtractText(msg)
	if err != nil {
		return d.failedTask(msg, err.Error()), err
	}
	task := d.workingTask(msg)
	task.Status.State = a2a.TaskStateCompleted
	d.persistTask(ctx, msg, task, "message/send")
	h := Heard{Text: text, At: d.rt.PersonsClock(msg.Person), Person: msg.Person, Of: msg.Talk, Place: msg.Place}
	if !IsPerson(msg.From) {
		is, _ := d.rt.Standing(msg.From)
		h.From, h.Team, h.Lead = msg.From, is.Team, is.Leads()
	}
	d.rt.HearsItself(h)
	return task, nil
}

// typeToItself types the next message when the turn before is over.
func (r *Runtime) typeToItself() {
	r.tellsWhatBrokeOff()
	r.putsAside()
	r.forgetsWhatIsOver()
	if r.onInstead() {
		r.answersInstead()
		return
	}
	if id, text := r.takesTurn(); id != "" {
		r.typeTo(id, text)
	}
}

// forgetsWhatIsOver leaves out the questions of agents that were answered while Agenity had something else
// to say, and those of the person that somebody else has answered first.
func (r *Runtime) forgetsWhatIsOver() {
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	r.itself.waits = slices.DeleteFunc(r.itself.waits, func(h Heard) bool {
		if h.first != nil {
			return time.Now().After(h.first.until)
		}
		q, known := r.forYou.One(h.Of)
		return h.Told && known && !q.Open()
	})
}

// takesTurn takes what is typed next, and into which session. id is "" when that is nothing.
func (r *Runtime) takesTurn() (id, text string) {
	t := &r.itself
	t.takes.Lock()
	defer t.takes.Unlock()
	projects, ok := t.looksAtProjects()
	if !ok {
		return "", ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	id = r.itselfRunsLocked()
	if id == "" || len(t.now) > 0 || len(t.waits) == 0 || t.ends || t.anew || t.instead.missed {
		return "", "" // it hears them when it runs and has answered
	}
	if is := r.desired[itselfID].spec; t.whoseLocked(t.waits[0]) != is.with || t.waits[0].On != is.For {
		r.wakeItself() // for somebody else it begins a conversation of their own
		return "", ""
	}
	if projects == t.shown {
		projects = "" // this conversation has it already
	} else if t.waits[0].From == "" {
		t.shown = projects
	}
	text = t.nextTurnLocked(projects)
	t.typed += len(text)
	return id, text
}

// looksAtProjects is what the next message of the person brings about the projects. ok is false when
// no message can be taken now. The look asks the Runtime, so the caller holds takes alone.
func (t *itself) looksAtProjects() (projects string, ok bool) {
	t.mu.Lock()
	ok = len(t.now) == 0 && len(t.waits) > 0
	look, whose := t.hooks.Projects, NoPerson
	if ok {
		whose = t.whoseLocked(t.waits[0])
	}
	t.mu.Unlock()
	if ok && look != nil {
		projects = look(whose)
	}
	return projects, ok
}

// itselfRunsLocked is the session in which it runs, "" while there is none. The caller holds mu.
func (r *Runtime) itselfRunsLocked() string {
	if d := r.desired[itselfID]; d != nil {
		if id := r.byName[d.spec.Name]; r.info[id] != nil && !r.info[id].Exited {
			return id
		}
	}
	return ""
}

// hearsAgainLocked puts back what a subscription was about to answer, but not what the model that is
// paid by use answers at the moment. What it has set something going about is not heard again: the
// next one would do the same a second time. The caller holds mu, and tellsWhatBrokeOff tells it.
func (t *itself) hearsAgainLocked() {
	if t.instead.answers {
		return
	}
	if len(t.now) > 0 && t.did.some() {
		if t.now[0].forPerson() {
			t.broken = append(t.broken, leftOver{t.now[0].Person, t.leftLocked("")})
		}
		t.now = nil
	}
	t.waits, t.now = slices.Concat(t.now, t.waits), nil
}

// tellsWhatBrokeOff tells the person of each turn that has set something going and gets no answer any
// more, as soon as that is certain.
func (r *Runtime) tellsWhatBrokeOff() {
	r.mu.Lock()
	t := &r.itself
	t.mu.Lock()
	if t.did.some() && (t.ends || r.itselfRunsLocked() == "") {
		t.hearsAgainLocked()
	}
	broke := t.broken
	t.broken = nil
	t.mu.Unlock()
	r.mu.Unlock()
	for _, left := range broke {
		r.itselfTells(left.person, "[note] "+left.text)
	}
}

// leftLocked says to the person what is left of the turn that gets no answer. again is what helps
// when that is nothing. The caller holds mu, and there is a turn.
func (t *itself) leftLocked(again string) string {
	if h := t.now[0]; h.Told {
		again = fmt.Sprintf("What %s has told you stands in the chat with %s.", h.From, h.From)
	}
	if !t.did.some() {
		return again
	}
	left := "I have " + strings.Join(slices.Compact(slices.Clone(t.did.what)), " and ") + ", but my model broke off before it could answer you."
	if t.now[0].Told {
		left += " " + again
	}
	return left
}

// nextTurnLocked takes the next message, with those that belong to it. projects goes along when it is
// from the person. The caller holds takes and mu.
func (t *itself) nextTurnLocked(projects string) string {
	n := 1
	for n < len(t.waits) && t.waits[n].sameTurn(t.waits[0]) {
		n++
	}
	t.now, t.waits = slices.Clone(t.waits[:n]), slices.Clone(t.waits[n:])
	t.since, t.did = time.Now(), &did{person: t.now[0].Person}
	for _, h := range t.now {
		t.only = both(t.only, h.only)
	}
	if t.now[0].From != "" {
		projects = ""
	}
	return turnText(t.now, projects)
}

// turnText is what is typed. It always begins with who says it: so it is never a command of the
// program that reads it, and Agenity can tell the person from an agent. Then comes when that was, for
// Agenity has no clock; of several messages it is when the first and the last one were said. projects
// is one line of JSON behind the words, or "", and so is the place that the person had in front of them. That
// they are there stands before the words, where nobody but the daemon writes.
func turnText(all []Heard, projects string) string {
	if all[0].first != nil {
		return firstText(all[0])
	}
	h := all[0]
	who := "the person"
	if h.From != "" {
		who = "the agent " + h.From
		if h.Lead {
			who = h.From + ", the lead"
		}
		who += " of the project " + h.Team
		if h.Told {
			who += ", tells the person"
		} else {
			who += ", writes to you, and the person does not see it"
		}
	}
	if last := all[len(all)-1].At; !last.IsZero() {
		who += ", " + OnTheClock(h.At)
		if until := OnTheClock(last); until != OnTheClock(h.At) {
			who += " to " + until
		}
	}
	var text []string
	for _, one := range all {
		text = append(text, one.Text)
	}
	switch place := h.Place != ""; {
	case place && projects != "":
		who += ", PLACE and PROJECTS in the last lines"
		text = append(text, "PLACE "+h.Place+"\nPROJECTS "+projects)
	case place:
		who += ", PLACE in the last line"
		text = append(text, "PLACE "+h.Place)
	case projects != "":
		who += ", PROJECTS in the last line"
		text = append(text, "PROJECTS "+projects)
	}
	said := namesNoFile.ReplaceAllString(strings.Join(text, "\n\n"), "$1@ $2")
	return "[" + who + "] " + strings.Map(onlyText, strings.ReplaceAll(said, "\r\n", "\n"))
}

// firstText is the same for a question that Agenity answers in place of an agent.
func firstText(h Heard) string {
	who := "the agent " + h.From
	if h.Lead {
		who = h.From + ", the lead"
	}
	head := fmt.Sprintf("[the person asks %s of the project %s, who is in the middle of a step, %s, FACTS in the last line] ", who, h.Team, OnTheClock(h.At))
	return head + strings.Map(onlyText, strings.ReplaceAll(namesNoFile.ReplaceAllString(h.Text+"\n\nFACTS "+h.first.facts, "$1@ $2"), "\r\n", "\n"))
}

// onlyText leaves out what a terminal takes for a key: an Enter in the middle would send the half.
func onlyText(c rune) rune {
	switch {
	case c == '\r':
		return '\n'
	case c == '\t':
		return ' '
	case c != '\n' && unicode.IsControl(c):
		return -1
	}
	return c
}

// namesNoFile finds what Claude Code would take for a file to read: "@" before a path. What an
// agent of a project writes shall not bring one in.
var namesNoFile = regexp.MustCompile(`(^|\s)@([/~.\\"'])`)

// begins is a new conversation: what had no answer in the one before, it hears once more. started
// calls it in the step in which the session comes into the list. Whoever finds it there types into
// it, and a message that is put back only after that would be typed twice.
func (t *itself) begins() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.hearsAgainLocked()
	t.typed, t.why, t.ends, t.shown, t.only = 0, "", false, "", nil
	t.instead.missed = t.instead.answers // this conversation does not know that answer
}

// ─── what it says ────────────────────────────────────────────────

// nothingToSay is what it answers when a message needs no answer.
const nothingToSay = "-"

// itselfSaid takes the last words of a turn of Agenity itself. instead says that they are those of
// the model that answers in place of a subscription.
func (r *Runtime) itselfSaid(words string, instead bool) (toPerson bool) {
	words = strings.TrimSpace(aroundText.ReplaceAllString(words, ""))
	t := &r.itself
	t.mu.Lock()
	if instead != t.instead.answers { // a turn that was given up. What it says is for nobody
		t.mu.Unlock()
		return false
	}
	t.instead.answers = false
	if !instead && len(t.now) > 0 { // not the late words of a turn that was given up
		t.instead.told = false
	}
	now, passed, answer, only := t.now, t.did.some(), t.hooks.Answer, t.only
	t.now, t.refused = nil, nil
	t.typed += len(words)
	t.mu.Unlock()
	defer r.wakeItself()
	if len(now) > 0 && now[0].first != nil {
		now[0].first.said(words) // also when it has nothing to say: then nobody waits any longer
		return false
	}
	if len(now) == 0 || words == "" || strings.Trim(words, "-–. ") == "" {
		return false
	}
	if now[0].forPerson() {
		for _, one := range now {
			r.forYou.Gets(one.Of, time.Now())
		}
		r.inbox(told{id: newMessage(time.Now()), from: Itself, person: now[0].Person, body: words, heard: words, only: only, of: now[len(now)-1].Of, with: now[0].Person})
		return true
	}
	if !passed && answer != nil { // else that agent hears from whom it was passed on to
		answer(now[0].From, words)
	}
	return false
}

// ofTheAccount are the reasons of Claude Code for no answer that another subscription does not have.
var ofTheAccount = []string{"rate_limit", "authentication_failed", "oauth_org_not_allowed", "account_on_hold", "billing_error", "model_not_found"}

// barsAgenity are those that do not end by themselves, see shiftBook.
var barsAgenity = []string{"oauth_org_not_allowed", "account_on_hold", "billing_error"}

// NoAnswer takes the reason why the model gave none in a turn of Agenity itself, and what Claude
// Code shows about it. When that lies in the subscription and there is another one, Agenity begins
// anew on that and hears the same message once more. Else the person reads the reason at once.
func (r *Runtime) NoAnswer(by Caller, reason, shown string) {
	r.mu.Lock()
	d := r.desired[by.ID]
	if d == nil || !d.spec.itself {
		r.mu.Unlock()
		return
	}
	on, order := d.spec.ClaudeAccount, d.spec.order()
	if d.spec.seat != nil {
		r.mu.Unlock()
		if slices.Contains(ofTheAccount, reason) {
			r.PlanIsFull(by.ID) // it is asked how full it is
		}
		d.spec.seat.says(saidThere{err: fmt.Errorf("its model gave no answer: %s", kindOfFault(reason, shown))})
		return
	}
	r.mu.Unlock()
	r.itself.mu.Lock()
	given := r.itself.instead.answers // a turn that was given up
	r.itself.mu.Unlock()
	if given {
		return
	}
	if short := []rune(strings.Join(strings.Fields(shown), " ")); len(short) > 300 {
		shown = string(short[:300]) + " …"
	} else {
		shown = string(short)
	}
	fmt.Fprintf(os.Stderr, "[agenity-itself] its model gave no answer: %s\n", kindOfFault(reason, shown))

	t, all := &r.itself, r.forOrder(r.rooms(time.Now()), order)
	maker := roomOf(all, on).maker
	t.mu.Lock()
	if t.refused == nil {
		t.refused = map[string]bool{}
	}
	t.refused[on] = true
	other := slices.ContainsFunc(all, func(s room) bool {
		return !t.refused[s.id] && s.maker == maker && !s.alone && s.works && !s.closed && s.use == ForAll
	})
	t.mu.Unlock()
	if slices.Contains(barsAgenity, reason) {
		r.mu.Lock()
		r.barLocked(on, time.Now())
		r.mu.Unlock()
	}
	if !other && slices.Contains(ofTheAccount, reason) && !(maker != "" && reason == "model_not_found") { // not each plan has each model
		if _, lacks, _ := r.itselfCouldRun(on, order); lacks != "" {
			other = true
			why := r.whyItLeaves(on, reason)
			t.mu.Lock()
			t.left = why
			t.mu.Unlock()
		}
	}
	if other && slices.Contains(ofTheAccount, reason) {
		r.mu.Lock()
		r.isBadLocked(on, time.Now())
		r.itselfOff = on
		r.mu.Unlock()
		go func() { _ = r.beginItselfAnew(d) }() // Claude Code waits until this call has ended
		return
	}
	t.mu.Lock()
	now := t.now
	t.refused = nil
	t.mu.Unlock()
	defer r.wakeItself()
	if len(now) == 0 {
		return
	}
	what, helps, again := r.whyNoAnswer(on, reason)
	says := r.nameOfItsProgram(d) + " says: " + shown
	if r.goesInstead(nil, what, strings.TrimSpace(helps+" "+says)) {
		return
	}
	t.mu.Lock()
	if len(t.now) > 0 {
		again = t.leftLocked(again)
	}
	t.now = nil
	t.mu.Unlock()
	if now[0].forPerson() {
		r.itselfTells(now[0].Person, strings.Join(slices.DeleteFunc([]string{"[failure]", what, helps, again, says}, func(s string) bool { return s == "" }), " "))
	}
}

// statusOf finds the one of the service in what Claude Code shows.
var statusOf = regexp.MustCompile(`^API Error: ([45]\d\d)\b`)

// kindOfFault is what the log gets of it: the text can hold words of the person.
func kindOfFault(reason, shown string) string {
	if status := statusOf.FindStringSubmatch(shown); status != nil {
		return reason + ", status " + status[1]
	}
	return reason
}

// whyNoAnswer says it to a person: what has happened, what helps, and whether to say it again.
func (r *Runtime) whyNoAnswer(on, reason string) (what, helps, again string) {
	name := r.accountName(on)
	if a, is := r.planByAccount(on); is {
		name, says := cmp.Or(a.Label, a.of.Name), "Under Agents you can change my model."
		switch reason {
		case "authentication_failed":
			return fmt.Sprintf("%s does not let me in any more.", name), "Connect it again under your picture, My subscriptions.", ""
		case "rate_limit":
			return fmt.Sprintf("On %s there is no room left.", name), says, ""
		case "model_not_found":
			return fmt.Sprintf("%s does not have this model.", name), says, ""
		}
		return fmt.Sprintf("My model on %s gave no answer.", name), "", "Please say it once more."
	}
	switch reason {
	case "authentication_failed":
		return fmt.Sprintf("Claude does not accept %s any more.", name), "Sign in to it again under your picture, My subscriptions.", ""
	case "rate_limit":
		return fmt.Sprintf("On %s there is no room left.", name), "", ""
	case "oauth_org_not_allowed", "account_on_hold", "billing_error":
		return fmt.Sprintf("Claude does not let me use %s now.", name), "Another one can be connected under your picture, My subscriptions.", ""
	}
	return fmt.Sprintf("My model on %s gave no answer.", name), "", "Please say it once more."
}

// ItselfOn is on what Agenity itself runs for this person: its program, its model and the subscription. While it
// works for somebody else it is what it would run on, and no subscription is named.
func (r *Runtime) ItselfOn(person string) (program, model, account string) {
	by, on := itsOrder(person), ""
	if now := r.itselfBy().Person == person; now && r.onInstead() || !now && r.answersOnChosen(by) {
		s, _ := r.insteadModel(by)
		return "", s.shownModel(), cmp.Or(s.provider.Name, s.provider.ID)
	} else if now {
		program, model, on = r.itselfRunsOn()
	} else if is, _, ok := r.itselfCouldRun("", by); ok {
		program, model = is.Program, is.Model
	} else if s, has := r.insteadModel(by); has {
		return "", s.shownModel(), cmp.Or(s.provider.Name, s.provider.ID)
	} else {
		return "", "", ""
	}
	program, model = r.shown(Choice{program, model}, by)
	if a, is := r.planByAccount(on); is {
		account = cmp.Or(a.Label, a.of.Name)
	} else if on != "" {
		account = strings.Trim(strings.TrimPrefix(r.accountName(on), "the account "), `"`)
	}
	return program, model, account
}

// nameOfItsProgram is that of the program of Agenity itself, for a person.
func (r *Runtime) nameOfItsProgram(d *desired) string {
	if p, _ := register.Current().Program(d.spec.AgentSlug); !register.IsClaude(p.ID) {
		return cmp.Or(p.Name, p.ID)
	}
	return "Claude"
}

// itselfRunsOn is the same as the register has it, for its program: what runs or is about to start.
func (r *Runtime) itselfRunsOn() (program, model, account string) {
	r.mu.Lock()
	d := r.desired[itselfID]
	if d != nil {
		program, model, account = d.spec.AgentSlug, d.spec.StatSheet.ModelTier, d.spec.ClaudeAccount
	}
	r.mu.Unlock()
	r.itself.mu.Lock()
	runs, anew, on := r.itself.hooks.Runs, r.itself.anew, r.itself.on
	r.itself.mu.Unlock()
	if (d == nil || anew) && runs != nil {
		program, model, _ = runs(on)
	}
	return program, model, account
}

// PassesOn is on whose word Agenity passes something on at this moment: that of the person, then
// words are all that they have said lately (see Quoted), or of an agent. What a lead answers the
// person is the word of that lead: such an answer could ask for something too.
func (r *Runtime) PassesOn() (by Heard, words []string, ok bool) {
	t := &r.itself
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.now) == 0 || t.now[0].first != nil { // what the person asks an agent has gone there already
		return Heard{}, nil, false
	}
	by = t.now[0]
	if by.From != "" {
		for _, one := range t.now {
			words = append(words, one.Text)
		}
		return by, words, true
	}
	if is := t.said[by.Person]; is != nil {
		words = slices.Clone(is.words)
	}
	return by, words, true
}

// SetsGoing notes what a tool of Agenity is about to do about what it hears, in words that go on
// after "I have". From then on that message is never heard once more, also when the turn breaks off
// while the tool still works. The tool says with ended whether it has worked, and what is done all
// the same when it has not.
func (r *Runtime) SetsGoing(what string) (ended func(err error, stays ...string)) {
	t := &r.itself
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.did == nil {
		t.did = &did{}
	}
	turn, waits := t.did, len(t.now) > 0 && t.now[0].forPerson()
	turn.what = append(turn.what, what)
	return func(err error, stays ...string) {
		t.mu.Lock()
		if err == nil {
			if is := t.said[turn.person]; is != nil {
				is.used = true
			}
		} else if at := slices.Index(turn.what, what); at >= 0 {
			turn.what = slices.Replace(turn.what, at, at+1, stays...)
		}
		over := t.did != turn || len(t.now) == 0
		t.mu.Unlock()
		if err != nil && over && waits { // else the model hears it, and says it
			r.itselfTells(turn.person, fmt.Sprintf("[failure] I have not %s after all: %v", what, err))
		}
	}
}

// ─── how it runs ─────────────────────────────────────────────────

// mayAll is the argument that lets an agent do everything in its container without a question.
const mayAll = "--dangerously-skip-permissions"

// itselfArgs are what it gets instead of the freedom of every other agent (mayAll): no tool but
// those of Agenity, all else is refused without a question, and nothing counts of what a person or
// a repository has set for other agents.
func (r *Runtime) itselfArgs(spec SpawnSpec) []string {
	return []string{"--tools", "", "--permission-mode", "dontAsk", "--allowedTools", "mcp__agenity__*", "--strict-mcp-config", "--setting-sources", "", "--disable-slash-commands", "--system-prompt", spec.briefed(r)}
}
