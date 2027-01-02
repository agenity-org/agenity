package runtime

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
)

// Agenity talks with a program that can do that, and neither types into its terminal nor reads what
// stands there (docs/adr/0041). All that is different for such an agent stands in this file. What the
// program says is in the log first, and then has the effects that a tool call, a hook or a still screen has for the others.

// SpeakACPCommand is what stands in front of such a program, see drive.Carry.
const SpeakACPCommand = "speak-acp"

// aloneAfter is how many seconds a question of a program waits for Agenity. Each agent may do all in
// its own box, so the answer is known.
const aloneAfter = 10

// inItsBox is why Agenity says yes.
const inItsBox = "it may do that in its own box"

// Spoken is what the conversations need of others.
type Spoken struct {
	Log persistence.ConversationRepository
	// Person brings what a person writes in the terminal of an agent to it, as from the chat.
	Person func(a2a.Message) error
	// Again brings a message to its agent that is stored already.
	Again func(message string) error
}

// spokenWith are the agents that Agenity talks with.
type spokenWith struct {
	Spoken
	acp *drive.ACP

	mu  sync.Mutex
	on  map[string]*spoke // by the ID of the session
	not map[string]error  // by the ID of the agent: why it is in its terminal until Agenity starts again
}

// TalkOverACP lets Agenity talk with the programs that can do that. Without it all are in their terminals.
func (r *Runtime) TalkOverACP(s Spoken) {
	r.spoken.mu.Lock()
	defer r.spoken.mu.Unlock()
	r.spoken.Spoken, r.spoken.acp = s, drive.NewACP(s.Log)
	r.spoken.on, r.spoken.not = map[string]*spoke{}, map[string]error{}
	r.WhenSaid(asksOverACP, r.answersProgram)
}

// spoke is one of them, as long as its program runs.
type spoke struct {
	r       *Runtime
	by      Caller // its ID stays, and its name is that of the start
	program string
	reads   Lets // the word of a person for this start, which counts too when it goes on in its terminal
	conv    drive.Conversation
	dir     string // in which it works
	apart   bool   // in a container of its own
	session string
	sess    *session.Session
	view    *view
	ready   chan struct{} // closed when it takes messages
	begun   sync.Once
	halt    atomic.Pointer[Halt]
	typing  sync.Mutex   // one person after the other presses a key
	noted   atomic.Int64 // the newest event of which all that follows is done

	followed chan struct{} // closed when its conversation is over, and all that follows is done
}

// overOf is the conversation of a session, nil when that is in its terminal.
func (r *Runtime) overOf(id string) *spoke {
	r.spoken.mu.Lock()
	defer r.spoken.mu.Unlock()
	return r.spoken.on[id]
}

// goesOver says whether the next start of an agent is one that Agenity talks with. Arguments that somebody gave are
// for the program in its terminal.
func (r *Runtime) goesOver(d *desired, spec SpawnSpec, program register.Program) bool {
	r.spoken.mu.Lock()
	defer r.spoken.mu.Unlock()
	return r.spoken.acp != nil && program.SpeaksACP() && !spec.itself && len(spec.AgentArgs) == 0 && r.spoken.not[d.id] == nil
}

// overACP is the command of such a start, and the conversation that it goes on with. argv is the
// one for the terminal.
func (r *Runtime) overACP(d *desired, spec SpawnSpec, program register.Program, argv []string) (conv drive.Conversation, goes bool, order []string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if conv = cmp.Or(r.talkGoesOn(d), r.oldTalkOf(d)); spec.goesOn && conv != "" {
		goes = true
	} else if spec.goesOn {
		if conv, goes, err = r.spoken.acp.Last(ctx, d.id, program.ID); err != nil {
			return "", false, nil, fmt.Errorf("its conversation: %w", err)
		}
		r.mu.Lock()
		goes = goes && !d.hasLeftTalk(conv)
		r.mu.Unlock()
	}
	if !goes {
		conv = drive.Conversation(uuid.NewString())
	}
	agenity, dir := r.agentsProgram(), ".agenity/spoken/"+string(conv)
	if r.sharedHome() { // the home is the person's own
		dir = filepath.Join(r.stateDir, "sessions", spec.place, "spoken", string(conv))
	}
	if goes {
		program = r.knowsTalk(program, conv)
	}
	return conv, goes, carrierOf(agenity, dir, r.hasItsOwn(spec), program, argv, r.bringsTalk(d, cmp.Or(program.ACP.Binary, argv[0]), spec.Cwd, r.atTools(TalkPath))), nil
}

// carrierOf puts agenity in front of a program that is spoken with.
func carrierOf(agenity, dir string, apart bool, program register.Program, argv []string, brings *drive.Brings) []string {
	return []string{agenity, SpeakACPCommand, drive.Order{
		Dir: dir, Terminal: argv, Env: maps.Clone(program.ACP.Env), Alone: aloneAfter, Apart: apart, Brings: brings,
		Program: append([]string{cmp.Or(program.ACP.Binary, argv[0])}, program.ACP.Args...),
	}.String()}
}

// overThere is the same for an agent on another computer. first is what comes before its program in the container. begins says
// that its program is not there yet. One that is there stays as it was started: the run knows its conversation.
func (r *Runtime) overThere(d *desired, spec SpawnSpec, program register.Program, run *farRun, begins bool, argv []string, first int) ([]string, error) {
	if begins && run.Talk == "" && r.goesOver(d, spec, program) {
		conv, _, _, err := r.overACP(d, spec, program, argv[first:])
		if err != nil {
			return nil, err
		}
		r.mu.Lock()
		run.Talk = conv
		err = r.saveLocked(d) // before the order, as the run itself
		r.mu.Unlock()
		if err != nil {
			return nil, err
		}
	}
	if run.Talk == "" {
		return argv, nil
	}
	var brings *drive.Brings
	if begins {
		program = r.knowsTalk(program, run.Talk)
		brings = r.bringsTalk(d, cmp.Or(program.ACP.Binary, argv[first]), farFolder, farAddress+TalkPath)
	}
	return append(slices.Clone(argv[:first]), carrierOf(farProgram, ".agenity/spoken/"+string(run.Talk), true, program, argv[first:], brings)...), nil
}

// talksWith opens the conversation of an agent whose carrier has just begun in the terminal t.
// begins is closed when the carrier begins there, nil when it has.
func (r *Runtime) talksWith(id string, d *desired, spec SpawnSpec, program register.Program, conv drive.Conversation, dir string, t session.Program, begins <-chan struct{}) (*session.Session, error) {
	o := &spoke{r: r, by: Caller{Name: spec.Name, ID: d.id}, program: program.ID, reads: spec.Lets, conv: conv, dir: dir, apart: r.hasItsOwn(spec), session: id, ready: make(chan struct{}), followed: make(chan struct{})}
	o.view = newView(t, o.typed, func() { _ = r.spoken.acp.Cancel(context.Background(), conv) })
	o.view.private = func(person string) bool { return r.whoReads(d.id, person) == a2a.AnAnswer }
	o.view.name = r.NameOfPerson
	ctx := context.Background()
	from, err := r.spoken.acp.HeardTo(ctx, conv)
	if err != nil {
		_ = t.Signal(syscall.SIGKILL)
		return nil, errors.Join(err, t.Close())
	}
	o.noted.Store(from)
	o.sess = session.Of(id, o.view, session.Spec{RingBytes: spec.RingBytes})
	o.sess.Starting(true)
	r.spoken.mu.Lock()
	r.spoken.on[id] = o
	r.spoken.mu.Unlock()
	_, err = r.spoken.acp.Open(ctx, drive.Spec{
		ID: conv, Agent: d.id, Program: program.ID, Dir: dir, Line: t, Begins: begins, Who: o.who,
		Rule:  o.rules,
		Shows: o.view.shows, Unfit: func(why error) { go o.unfit(why) },
	})
	var effects, shown <-chan drive.Event
	if err == nil {
		effects, err = r.spoken.acp.Events(ctx, conv, from)
	}
	if err == nil {
		shown, err = r.spoken.acp.Events(ctx, conv, max(from-lastShown, 0))
	}
	if err != nil {
		close(o.followed)
		o.over()
		o.view.ends()
		_ = t.Signal(syscall.SIGKILL)
		return nil, errors.Join(err, o.sess.Close())
	}
	go func() {
		for e := range shown {
			o.view.tells(e)
		}
		o.view.ends()
	}()
	go func() {
		defer close(o.followed)
		for e := range effects {
			follows := o.reacts(e)
			o.noted.Store(e.N)
			if follows {
				if err := r.spoken.acp.Heard(ctx, conv, e.N); err != nil {
					log.Printf("[agenity-acp] %s: %v", o.by.Name, err) // then it comes again after a start, and does nothing
				}
			}
		}
		o.over()
	}()
	return o.sess, nil
}

func (o *spoke) over() {
	o.r.spoken.mu.Lock()
	defer o.r.spoken.mu.Unlock()
	if o.r.spoken.on[o.session] == o {
		delete(o.r.spoken.on, o.session)
	}
	o.begun.Do(func() { close(o.ready) })
}

// takes waits until it takes messages, and says whether it does.
func (o *spoke) takes() bool {
	select {
	case <-o.ready:
		return o.r.spoken.acp.Now(o.conv).Open
	case <-o.sess.Done():
		return false
	}
}

// works is whether it works, or is about to. The caller may hold mu of the runtime.
func (o *spoke) works() bool {
	now := o.r.spoken.acp.Now(o.conv)
	return now.Turn || now.Waits > 0 || now.Helpers > 0
}

// rests is whether it takes messages and has nothing to do, and Agenity has noted all that it did until then. The caller may hold
// mu of the runtime.
func (o *spoke) rests() bool {
	now := o.r.spoken.acp.Now(o.conv)
	return now.Open && !now.Turn && now.Waits == 0 && now.Helpers == 0 && o.noted.Load() >= now.Last
}

// activity is what stands for the bytes on a screen: who works is never still, however long a test
// of it takes, and who has ended its turn is still at once.
func (o *spoke) activity(lately int64, idle float64) (int64, float64) {
	if o.works() {
		return max(lately, 1), 0
	}
	return lately, max(idle, stillFor.Seconds())
}

// overLocked is the conversation of an agent, nil when it is in its terminal. The caller holds mu.
func (r *Runtime) overLocked(d *desired) *spoke {
	if act := r.activity[r.byName[d.spec.Name]]; act != nil {
		return act.over
	}
	return nil
}

// who is what each event carries of the agent.
func (o *spoke) who() drive.Who {
	r := o.r
	r.mu.Lock()
	defer r.mu.Unlock()
	who := drive.Who{Agent: o.by.Name, Program: o.program}
	if d := r.desired[o.by.ID]; d != nil {
		is, _ := r.standingLocked(d.spec.Name)
		who.Agent, who.Role, who.Project, who.Model = d.spec.Name, string(is.Role), is.Team, d.runsOn
	}
	return who
}

// ─── what an agent is told ───────────────────────────────────────

// tells gives an agent a message, when Agenity talks with it. It has come when this returns: the log
// has it, and the program gets it as soon as it can.
func (r *Runtime) tells(session string, m drive.Message) (over bool, err error) {
	o := r.overOf(session)
	if o == nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err = r.spoken.acp.Send(ctx, o.conv, m); err == nil {
		o.sess.Tell()
	}
	return true, err
}

// saysOver is the same for a word of Agenity itself that the others see typed. The step of the agent goes on with it.
func (r *Runtime) saysOver(session, text string) bool {
	id := uuid.NewString()
	over, err := r.tells(session, drive.Message{ID: id, Text: fmt.Sprintf("[agenity %s]\n%s", id, text), Says: text})
	if err != nil {
		log.Printf("[agenity-acp] a word of Agenity did not get to its agent: %v", err)
	}
	return over
}

// says is tells for a message to an agent, with what agenity.get_task says beside one.
//
// An agent that is not spoken with hears nothing without that tool, and beside its answer stands what the person wants
// (see CardFor). This one hears the message at once. The card may not come with it: the conversation is in the database and
// in the folder of the agent, and the card may be in neither (docs/adr/0042). So the message says to fetch it first.
func (r *Runtime) says(session, id string, msg a2a.Message, text string) (over bool, err error) {
	o := r.overOf(session)
	if o == nil {
		return false, nil
	}
	from, name := cmp.Or(msg.From, "daemon"), ""
	var waits []drive.ToldData
	if IsPerson(from) {
		r.takesPart(o.by, msg.Person) // before the look at the card: it can be the reason for a new one
		name = r.NameOfPerson(msg.Person)
	} else if len(msg.For) > 0 {
		name = r.WhoWaits(msg.For) + " Your last words in this turn go to them as your answer."
		for _, w := range msg.For {
			waits = append(waits, drive.ToldData{From: "operator", Talk: w.Talk, Person: w.Person, At: w.At})
		}
	}
	whole := wholeMessage(id, from, name, text)
	if r.card(o.by, false) != "" {
		whole += fmt.Sprintf("\n\n[agenity] Before anything else, call agenity.get_task with taskID=%s: beside this message it gives you what you have to know "+
			"about the person for whom you work.", id)
	}
	return r.tells(session, drive.Message{ID: id, From: from, Talk: msg.Talk, Person: msg.Person, Text: whole, Says: text, For: waits})
}

// wholeMessage is a message as a program reads it that gets all of it at once. person is the name of who wrote it, when there are several, and
// beside a message of Agenity itself what there is to say of the people who wait for the answer, when there are any.
func wholeMessage(id, from, person, text string) string {
	answer := fmt.Sprintf("Answer with agenity.send_to_session to %q when an answer is wanted.", from)
	switch {
	case from == "daemon": // nobody has that name
		from, answer = "Agenity", "Agenity itself says that. "+cmp.Or(person, "Nobody waits for an answer.")
	case IsPerson(from):
		answer = "This is the person. Your last words in this turn go to them as your answer."
		if person != "" {
			answer = fmt.Sprintf("This is %s, one of the people here. Your last words in this turn go to them as your answer.", person)
		}
	}
	return fmt.Sprintf("[agenity-message %s from=%s] %s\n\n%s", id, from, answer, text)
}

// TypesTo gives the keys of a person to the terminal of an agent. What two people type at the same time into one that is spoken with are two
// messages. A program in its own terminal knows one line.
func (r *Runtime) TypesTo(sess *session.Session, person string, keys []byte) error {
	if bytes.ContainsRune(keys, '\r') {
		r.PersonSaid(sess.ID, person)
	}
	if o := r.overOf(sess.ID); o != nil {
		o.typing.Lock()
		defer o.typing.Unlock()
		o.view.isTypedBy(person)
	}
	_, err := sess.Write(keys)
	return err
}

// typed is what a person has written in the terminal. private is when the agent waited for an answer of them alone meanwhile. That is one then,
// as in the chat: the terminal is open to all who are here, but there it goes by, and a message stays (docs/adr/0029, 6d).
func (o *spoke) typed(person, text string, private bool) {
	o.r.mu.Lock()
	name := o.by.Name
	if d := o.r.desired[o.by.ID]; d != nil {
		name = d.spec.Name
	}
	o.r.mu.Unlock()
	if o.r.spoken.Person == nil {
		return
	}
	reads := a2a.ForEverybody
	if private {
		reads = a2a.AnAnswer
	}
	err := o.r.spoken.Person(a2a.Message{Role: "user", Kind: "message", From: "operator", Person: person, Private: reads, ContextID: name,
		Parts: []a2a.Part{{Kind: "text", Text: text}}})
	if err != nil {
		o.view.shows([]byte("\r\n" + err.Error() + "\r\n"))
	}
}

// whoReads is the mark of what a person writes in the terminal of an agent now, see typed.
func (r *Runtime) whoReads(agent, person string) string {
	for _, q := range r.forYou.Waiting(foryou.Question) {
		if q.By == agent && r.WhoIsPerson(q.Person, q.At) == person {
			return a2a.AnAnswer
		}
	}
	return a2a.ForEverybody
}

// ─── what follows from what it says ──────────────────────────────

// reacts does what follows from an event, and says whether that was something. It can come again after a
// restart of Agenity, when that ended right behind it.
func (o *spoke) reacts(e drive.Event) bool {
	r, by := o.r, o.by
	switch e.Kind {
	case drive.Opened:
		var d drive.OpenedData
		e.Read(&d)
		o.begun.Do(func() { close(o.ready) })
		o.sess.Starting(false)
		if d.Resumed {
			r.goesOnThere(o)
		} else {
			r.beganAnew(o.session)
			r.lostTalk(o, d.Session)
		}
		if !d.Again {
			o.waitsNoMore("")
		}
	case drive.Asks:
		o.asksPerson(e)
	case drive.Answered:
		o.waitsNoMore(e.About)
	case drive.Closed:
		o.waitsNoMore("")
		return false
	case drive.TurnBegan, drive.SteeredNow:
		var d drive.ToldData
		e.Read(&d)
		r.TurnBegins(by)
		if IsPerson(d.From) {
			r.HeardPerson(by)
			r.AnswersTo(by, d.Talk, r.WhoIsPerson(d.Person, d.At))
		} else if len(d.For) > 0 {
			r.HeardFor(by, waiters(d.For))
		} else if d.From != "" {
			r.Heard(by, d.From)
		}
		if d.From != "" {
			r.HasRead(by, e.About)
			r.hasNow(by, o.session, e.About)
		}
	case drive.ToolBegan:
		var d drive.ToolData
		e.Read(&d)
		o.halt.Store(nil)
		if strings.HasSuffix(d.Name, "send_to_session") { // a message is talk, all else is work
			return false
		}
		r.Worked(by, time.Since(e.At))
	case drive.SaidAll: // somebody else has written meanwhile, and the next answer is theirs
		var d drive.AnswerData
		e.Read(&d)
		r.endsTurn(by, o.lastWords(e, d, true))
	case drive.TurnEnded:
		var d drive.EndedData
		e.Read(&d)
		o.waitsNoMore("")
		o.ended(e, d)
	case drive.Failed:
		var d drive.FailedData
		e.Read(&d)
		d = r.inItsWords(by.ID, d, e.Text)
		o.halt.Store(haltOf(d, e.At))
		log.Printf("[agenity-acp] %s: no answer (%s): %s", by.Name, d.Class, e.Text)
		r.RecordEvent(Event{Kind: "agent_no_answer", Actor: by.Name, Body: fmt.Sprintf("agent %q got no answer: %s", by.Name, e.Text), Meta: map[string]any{"name": by.Name, "class": d.Class}})
	case drive.NotTaken:
		o.saysNotTaken(e)
		r.RecordEvent(Event{Kind: "agent_not_told", Actor: by.Name, Body: fmt.Sprintf("agent %q did not take a message: %s", by.Name, e.Text), Meta: map[string]any{"name": by.Name, "message": e.About}})
	case drive.Noted:
		log.Printf("[agenity-acp] %s: %s", by.Name, e.Text) // once: with the time of the next start it would look as if it had happened then
	default:
		return false
	}
	return true
}

// ended is the end of a turn. For the others a hook says it, or a screen on which nothing moves.
func (o *spoke) ended(e drive.Event, d drive.EndedData) {
	r, by := o.r, o.by
	last := o.lastWords(e, d.AnswerData, d.Helpers > 0)
	switch d.Reason {
	case drive.Cut:
		r.cutOffOwn(by)
		return
	case drive.Cancelled: // a person has ended it: there is nothing to say about its work, but what it has said stands there
		if last.text != "" {
			last.text, last.goesOn = strings.TrimSpace(last.text)+"\n\n[It was stopped here.]", true
			r.endsTurn(by, last)
		}
		r.turnEnds(by)
		return
	case drive.Broke: // no answer came
		r.turnEnds(by)
		return
	}
	o.halt.Store(nil)
	if r.endsTurn(by, last); last.goesOn { // when its helpers are done, it speaks once more
		return
	}
	if missing := r.StepEnds(context.Background(), by); missing != "" {
		r.saysOver(o.session, missing)
	}
}

// lastWords are an answer of the agent, with those whom it is for.
func (o *spoke) lastWords(e drive.Event, of drive.AnswerData, goesOn bool) saidLast {
	last := saidLast{text: e.Text, size: of.Size, goesOn: goesOn, id: inTheChat(string(o.conv), e.ID)}
	for _, a := range of.For {
		if !IsPerson(a.From) {
			continue
		}
		person := o.r.WhoIsPerson(a.Person, a.At)
		last.isFor(asker{talk: a.Talk, person: person, read: a.Read}, o.r.NameOfPerson(person))
	}
	return last
}

// waiters are the people who wait for what comes of a message of Agenity itself.
func waiters(all []drive.ToldData) (who []a2a.Waiter) {
	for _, d := range all {
		who = append(who, a2a.Waiter{Talk: d.Talk, Person: d.Person, At: d.At})
	}
	return who
}

// saysNotTaken tells whoever wrote a message that the agent never got it, and whoever waits for what comes of one of Agenity itself.
func (o *spoke) saysNotTaken(e drive.Event) {
	var d drive.ToldData
	if e.Read(&d); IsPerson(d.From) {
		o.r.saysNotAnswered(o.by.Name, inTheChat(string(o.conv), e.ID), d.Talk, o.r.WhoIsPerson(d.Person, d.At), d.Says, e.Text)
	}
	for i, w := range waiters(d.For) {
		o.r.saysNotAnswered(o.by.Name, inTheChat(string(o.conv), fmt.Sprintf("%s#%d", e.ID, i+1)), w.Talk, o.r.WhoIsPerson(w.Person, w.At), "", e.Text)
	}
}

// saysNotAnswered puts that into the chat, once: of is the message, says what stands in it, and why the reason.
func (r *Runtime) saysNotAnswered(agent, id, of, person, says, why string) {
	body := "I have not answered this message"
	if name := r.NameOfPerson(person); name != "" {
		body = "For " + name + ": I have not answered your message"
	}
	if says != "" {
		body += fmt.Sprintf(" %q", shortLine(says, 80))
	}
	body = "[passed] " + body + ". " + why + " Send it again if you still want it."
	r.inbox(told{id: id, from: agent, body: body, heard: body, answers: true, of: of})
}

// hasNow notes a message that the program of an agent has got. After a death or a restart the driver gives it again by itself what
// it had not read, and then nobody else may tell it that once more, see open.has.
func (r *Runtime) hasNow(by Caller, session, message string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[by.ID]; d != nil {
		d.gets(session, message)
	}
}

// cutOffOwn notes that the program of an agent died in its work. It is told to go on, see goes_on.go.
func (r *Runtime) cutOffOwn(by Caller) { r.cutOffIn(by, "", false) }

// cutOffIn is the same for an agent that can be in its terminal by now. session is the one that ended: what its terminal has got since then was
// not cut off with it. mid is that it was in a turn, whatever its screen says since.
func (r *Runtime) cutOffIn(by Caller, session string, mid bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[by.ID]; d != nil && !r.stopping {
		own := d.work.Cut == nil // else Agenity itself had ended just before, and it hears of both as of one
		c := d.work.cutOff(time.Now())
		c.Own, c.Mid = c.Own || own, c.Mid || mid
		if session == "" || d.typed.session == session {
			d.typed = typed{} // that was cut off with it, and its next program runs in the same session
		}
		d.turnOver = time.Now()
		_ = r.saveLocked(d)
	}
}

// beganAnew corrects what stands in the list, when a program could not go on with its conversation.
func (r *Runtime) beganAnew(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if info := r.info[id]; info != nil && info.Resumed {
		info.Resumed, info.Note = false, "It began anew: its program does not know its earlier conversation any more."
	}
}

// haltOf is why an agent gets no answer, nil when that is a fault that the next try can be without.
func haltOf(f drive.FailedData, at time.Time) *Halt {
	h := &Halt{at: at}
	switch f.Class {
	case drive.OfSignIn:
		h.Kind = HaltSignIn
	case drive.OfModel:
		h.Kind = HaltModel
	case drive.OfLimit:
		h.Kind = HaltLimit
		until := at.Add(cmp.Or(f.After, 5*time.Minute))
		if h.Until = &until; f.Status == 402 {
			h.Kind, h.Until = HaltPlan, nil
		}
	default:
		return nil
	}
	return h
}

// ─── back into the terminal ──────────────────────────────────────

// stillStarts is whether an agent is still that of this session, or starts just now. Its carrier can end before its start is over,
// and only then it can be started again. When somebody else starts it meanwhile, that start knows that it belongs into its terminal.
func (r *Runtime) stillStarts(name, session string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := r.byName[name]
	return !r.stopping && (id == session || id == spawnPendingSentinel)
}

// opensNoneText is what the person reads when the program of an agent speaks ACP, and opens no conversation any more. The way
// into its terminal is no answer to that: the program may do no better there, and nobody would look.
const opensNoneText = "The program of %s cannot begin a conversation, also after it was started again: %s. "

// unfit starts an agent in its terminal whose program does not speak ACP, or not here.
func (o *spoke) unfit(why error) {
	r := o.r
	if errors.Is(why, drive.ErrNoCarrier) && !strings.Contains(o.view.shown(), "unknown command") {
		return // it did not start at all, and that has another reason
	}
	r.spoken.mu.Lock()
	r.spoken.not[o.by.ID] = why
	r.spoken.mu.Unlock()
	log.Printf("[agenity-acp] %s goes on in its terminal: %v", o.by.Name, why)
	r.RecordEvent(Event{Kind: "agent_in_its_terminal", Actor: "runtime",
		Body: fmt.Sprintf("agent %q goes on in its terminal, because its program cannot be spoken with: %v", o.by.Name, why), Meta: map[string]any{"name": o.by.Name}})
	r.mu.Lock()
	d := r.desired[o.by.ID]
	name := o.by.Name
	if d != nil {
		name = d.spec.Name
	}
	r.mu.Unlock()
	if d == nil {
		return
	}
	info, err := r.restart(itDoes, name, true, true, o.reads)
	for errors.Is(err, ErrBusy) && r.stillStarts(name, o.session) {
		time.Sleep(200 * time.Millisecond)
		info, err = r.restart(itDoes, name, true, true, o.reads)
	}
	if err != nil && !errors.Is(err, ErrBusy) {
		log.Printf("[agenity-acp] %s does not start in its terminal: %v", name, err)
	}
	if errors.Is(why, drive.ErrOpensNone) {
		text := fmt.Sprintf(opensNoneText, name, strings.TrimSuffix(strings.TrimPrefix(why.Error(), drive.ErrOpensNone.Error()+": "), "."))
		if err != nil && !errors.Is(err, ErrBusy) {
			text += fmt.Sprintf("It does not start in its terminal either: %v.", err)
		} else {
			text += "It goes on in its terminal now and gets there what it has not read. When no answer comes, look there. Once the cause is gone, start it anew."
		}
		r.tellPerson(d, text)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	select {
	case <-o.followed: // what it did until then is noted. What its conversation ends with follows here
	case <-ctx.Done():
	}
	waits, cut, err := r.spoken.acp.TakeBack(ctx, o.conv)
	if err != nil {
		log.Printf("[agenity-acp] what %s was told and never got cannot be read: %v", name, err)
	}
	if errors.Is(why, drive.ErrOpensNone) {
		r.spoken.mu.Lock()
		delete(r.spoken.not, o.by.ID) // that can be otherwise at its next start: a disk is full only until somebody makes room
		r.spoken.mu.Unlock()
	}
	for _, m := range waits {
		if m.From == "" && info != nil {
			r.typeTo(info.ID, cmp.Or(m.Says, m.Text))
		} else if m.From != "" && r.spoken.Again != nil {
			if err := r.spoken.Again(m.ID); err != nil {
				log.Printf("[agenity-acp] %s did not get %s: %v", name, m.ID, err)
			}
		}
	}
	if cut { // after the messages, so that it hears of none of them twice
		r.cutOffIn(o.by, o.session, true)
	}
}
