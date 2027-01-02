package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/register"
)

// someLog is a log in memory.
type someLog struct {
	mu     sync.Mutex
	events []ledger.Event
	broken bool
}

func (l *someLog) Append(_ context.Context, events ...ledger.Event) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.broken {
		return errors.New("the disk is full")
	}
	for _, e := range events {
		if err := ledger.Check(e); err != nil {
			return err
		}
	}
	l.events = append(l.events, events...)
	return nil
}

func (l *someLog) Read(_ context.Context, project string, _ time.Time) ([]ledger.Event, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(l.events), func(e ledger.Event) bool { return e.Project != project }), nil
}

// has are the events since the last time, in a few words each.
func (l *someLog) has() (words []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range l.events {
		d := e.Data
		said := fmt.Sprintf("#%d %s by %s", e.Ticket, e.Kind, e.By.Agent)
		switch e.Kind {
		case ledger.TokensUsed:
			said += fmt.Sprintf(" on %s: %s %d %d %d %d", e.By.Model, d.Activity, d.Calls, d.In, d.Cached, d.Out)
			if d.Account != "" {
				said += " with " + d.Account
			}
		case ledger.WorkHandedOver:
			said += fmt.Sprintf(" to %s because %s", d.To, d.Why)
		case ledger.LimitReached:
			said += fmt.Sprintf(" until then %v", !d.Until.IsZero())
		case ledger.RoundRed:
			said += " at " + d.How
		}
		if d.Why == ledger.Walked {
			said += " " + d.Why
		}
		words = append(words, said)
	}
	l.events = nil
	slices.Sort(words)
	return words
}

func expect(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n%s\nand not\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

const thePageOfAnn = "https://git.example.org/ann/page"

// What a program uses that asks its model through Agenity stands at the ticket at which its agent
// works then, with what it was for.
func TestWhatATicketUses(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	if _, err := startsOne(t, r, lead, "ada", "house/big"); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	repo, none := thePageOfAnn, ""
	ada := r.wantedLocked("ada")
	ada.repo, r.wantedLocked("lead").repo = &repo, &none
	r.mu.Unlock()
	calls := func(of string) {
		r.CountModel(ModelCall{Model: register.Model{ID: "big"}, agent: of}, Spent{In: 100, Cached: 40, Out: 5, USD: 7})
	}

	calls(ada.id) // nobody keeps a log
	log := &someLog{}
	r.KeepLog(log)
	calls(ada.id) // it has no ticket yet
	r.WorksAt("ada", 7, false)
	calls(ada.id)
	calls(ada.id)
	calls(lead.ID) // it works in no repository
	expect(t, "before it hands in", log.has())
	r.HandedIn("ada", 7, false)
	expect(t, "when it hands in", log.has(), "#0 tokens by ada on big: planning 1 100 40 5", "#7 tokens by ada on big: build 2 200 80 10")
	calls(ada.id) // a reviewer has sent it back
	r.WorksAt("ada", 8, false)
	calls(ada.id)
	r.HandedIn("ada", 7, true) // the lead closes it, and ada is at another one by now
	calls(ada.id)
	log.broken = true
	r.BookUse()
	log.broken = false
	calls(ada.id)
	r.BookUse()
	expect(t, "all of it, also what could not be written before", log.has(), "#7 tokens by ada on big: rework 1 100 40 5", "#8 tokens by ada on big: build 3 300 120 15")
	r.HandedIn("ada", 8, true)
	calls(ada.id)
	r.BookUse()
	r.BookUse()
	expect(t, "after its ticket is closed", log.has(), "#0 tokens by ada on big: planning 1 100 40 5")

	// A lead that begins with a ticket and gives it away works at that one no more, and has built nothing.
	r.mu.Lock()
	r.wantedLocked("lead").repo = &repo
	r.mu.Unlock()
	r.WorksAt("lead", 5, false)
	calls(lead.ID)
	if err := r.GiveTicket("ada", Ticket{thePageOfAnn, 5}); err != nil {
		t.Fatal(err)
	}
	calls(lead.ID)
	calls(ada.id)
	r.BookUse()
	expect(t, "the lead gives a ticket away", log.has(), "#0 tokens by lead on big: planning 2 200 80 10", "#5 tokens by ada on big: build 1 100 40 5")

	// A ticket that was given is the one that it works at, also when nobody has moved it.
	r.mu.Lock()
	ada.tickets = []Ticket{{thePageOfAnn, 8}, {thePageOfAnn, 9}}
	delete(r.books.at, ada.id)
	r.mu.Unlock()
	calls(ada.id)
	r.mu.Lock()
	ada.spec.Carries = []string{"code-reviewer"}
	r.mu.Unlock()
	calls(ada.id)
	r.BookUse()
	r.mu.Lock()
	ada.spec.ClaudeAccount = "one-of-two" // two subscriptions at one ticket are two lines
	r.mu.Unlock()
	calls(ada.id)
	r.BookUse()
	expect(t, "a ticket that was given", log.has(), "#9 tokens by ada on big: build 1 100 40 5", "#9 tokens by ada on big: review 1 100 40 5", "#9 tokens by ada on big: review 1 100 40 5 with one-of-two")
	for account, said := range map[string]string{ofInstallation("open-models"): " with installation:open-models", "ada@example.org": ""} {
		r.mu.Lock()
		ada.spec.ClaudeAccount = account
		r.mu.Unlock()
		calls(ada.id)
		r.BookUse()
		expect(t, "on "+account, log.has(), "#9 tokens by ada on big: review 1 100 40 5"+said)
	}
	r.mu.Lock()
	ada.spec.ClaudeAccount = ""
	ada.about = about{Ticket: Ticket{thePageOfAnn, 5}, Reads: true}
	r.mu.Unlock()
	r.HandedIn("ada", 9, true) // what it has built itself is proven while it reads the work of somebody else
	calls(ada.id)
	r.BookUse()
	expect(t, "its own is closed while it reads another", log.has(), "#5 tokens by ada on big: review 1 100 40 5")

	// The next Agenity knows at what they worked.
	log.events = []ledger.Event{
		{ID: "1", At: time.Now(), Project: thePageOfAnn, Ticket: 3, Kind: ledger.WorkBuilt, From: ledger.Own},
		{ID: "2", At: time.Now(), Project: thePageOfAnn, Ticket: 3, Kind: ledger.WorkStarted, By: ledger.By{Agent: "ada"}, From: ledger.Own},
	}
	r.KeepLog(log)
	log.has()
	calls(ada.id)
	r.BookUse()
	expect(t, "after a restart", log.has(), "#3 tokens by ada on big: rework 1 100 40 5")
}

// How long boxes work for an agent stands at the ticket at which it works then, and one event says it for all since the last.
func TestTheBoxesOfAnAgentStandAtItsTicket(t *testing.T) {
	r := planHouse(t)
	if _, err := startsOne(t, r, someLead(t, r), "ada", "house/big"); err != nil {
		t.Fatal(err)
	}
	repo := thePageOfAnn
	r.mu.Lock()
	r.wantedLocked("ada").repo = &repo
	r.mu.Unlock()
	log := &someLog{}
	r.KeepLog(log)
	r.UsedBox("ada", 0, 2*time.Minute, "")
	r.WorksAt("ada", 7, false)
	if n := r.TicketNow("ada"); n != 7 {
		t.Errorf("it works at #%d", n)
	}
	r.UsedBox("ada", 0, time.Minute, "")
	r.UsedBox("ada", 0, 30*time.Second, "")
	r.UsedBox("nobody", 0, time.Hour, "")
	log.broken = true
	r.BookUse()
	log.broken = false
	r.UsedBox("ada", 0, 200*time.Millisecond, "") // it is counted, and no box works for no time
	r.BookUse()
	r.BookUse()
	var got []string
	for _, e := range log.events {
		if err := ledger.Check(e); e.Kind != ledger.BoxUsed || e.By.Agent != "ada" || e.By.ID == "" || e.Project != thePageOfAnn || err != nil {
			t.Errorf("it notes %+v: %v", e, err)
		}
		got = append(got, fmt.Sprintf("#%d %d in %d s", e.Ticket, e.Data.Tries, e.Data.Seconds))
	}
	slices.Sort(got)
	expect(t, "the log", got, "#0 1 in 120 s", "#7 3 in 91 s")
}

// A file that an agent reads whole for the third time at one ticket was read again. The log says how often, and never which one.
func TestWhatIsReadAgain(t *testing.T) {
	r := planHouse(t)
	if _, err := startsOne(t, r, someLead(t, r), "ada", "house/big"); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	r.mu.Lock()
	repo := thePageOfAnn
	r.wantedLocked("ada").repo = &repo
	info := r.info[r.byName["ada"]]
	info.AgentSlug, info.ClaudeUUID, info.claudeHome = "claude-code", "the-talk", home
	folder := talkDirs(info.talksIn(), info.Cwd, info.folder)[0]
	r.mu.Unlock()
	log := &someLog{}
	r.KeepLog(log)
	r.WorksAt("ada", 7, false)
	n := 0
	reads := func(talk string, parts ...string) {
		t.Helper()
		path := filepath.Join(folder, talk+".jsonl")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		for _, part := range parts {
			n++
			fmt.Fprintf(f, `{"type":"assistant","timestamp":%q,"message":{"id":"m%d","model":"claude","content":[%s],"usage":{"input_tokens":1}}}`+"\n", time.Now().Add(time.Second).UTC().Format(time.RFC3339Nano), n, part)
		}
	}
	use := func(name, input string) string {
		return fmt.Sprintf(`{"type":"text","text":"now"},{"type":"tool_use","id":"t","name":%q,"input":%s}`, name, input)
	}
	whole, part := use("Read", `{"file_path":"/w/secret.go"}`), use("Read", `{"file_path":"/w/secret.go","offset":5,"limit":9}`)
	is := func(what string, want ...string) {
		t.Helper()
		r.BookUse()
		var got []string
		for _, e := range log.events {
			if e.Kind != ledger.FilesRead {
				continue
			}
			if err := ledger.Check(e); err != nil || e.Project != thePageOfAnn || e.By.Agent != "ada" {
				t.Errorf("it notes %+v: %v", e, err)
			}
			got = append(got, fmt.Sprintf("#%d %d of %d again", e.Ticket, e.Data.Times, e.Data.Tries))
		}
		log.events = nil
		expect(t, what, got, want...)
	}
	reads("the-talk", part, use("Edit", `{"file_path":"/w/secret.go"}`), use("Read", `"a word"`), `{"type":"text","text":"\"Read\""}`)
	is("none of them whole")
	reads("the-talk", whole, whole, use("Read", `{"file_path":"/w/other.go"}`), part)
	is("twice is no more than one needs", "#7 0 of 3 again")
	reads("the-talk", whole, whole)
	reads("the-talk/subagents/agent-1", whole) // it knows nothing of what the other one has read
	is("the third time and the fourth", "#7 2 of 3 again")
	r.WorksAt("ada", 8, false)
	reads("the-talk", whole)
	is("another ticket", "#8 0 of 1 again")
}

// What an agent has used before its round was red is in the log before that, so nothing of it counts as done again.
func TestWhatWasUsedBeforeARoundStandsBeforeIt(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	for _, name := range []string{"ada", "ben"} {
		if _, err := startsOne(t, r, lead, name, "house/big"); err != nil {
			t.Fatal(err)
		}
	}
	repo, log := thePageOfAnn, &someLog{}
	r.mu.Lock()
	ada, ben := r.wantedLocked("ada"), r.wantedLocked("ben")
	ada.repo, ben.repo = &repo, &repo
	r.mu.Unlock()
	r.KeepLog(log)
	uses := func(d *desired, in int64) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.usesLocked(d, "m", ledger.Tokens{Calls: 1, In: in})
	}
	r.WorksAt("ada", 7, false)
	r.WorksAt("ben", 7, false)
	uses(ada, 10)
	uses(ben, 20)
	r.Checked("ada", thePageOfAnn, 7, "", "check", false)
	uses(ada, 30)
	r.BookUse()
	var got []string
	for _, e := range log.events {
		got = append(got, fmt.Sprintf("%s %d", e.Kind, e.Data.In))
	}
	slices.Sort(got[:min(2, len(got))])
	expect(t, "the log", got, "tokens 10", "tokens 20", "round.red 0", "tokens 30")
}

// Whoever has another name or goes on for one that is gone gets what was tried for it.
func TestWhoGoesOnForAnAgent(t *testing.T) {
	r := planHouse(t)
	if _, err := startsOne(t, r, someLead(t, r), "ada", "house/big"); err != nil {
		t.Fatal(err)
	}
	id := r.By("ada").ID
	if err := r.Rename(Doer{}, "ada", "eva"); err != nil {
		t.Fatal(err)
	}
	if name, now := r.GoesOn(id); name != "eva" || now != id {
		t.Errorf("under another name it is %q %q", name, now)
	}
	r.mu.Lock()
	next := r.wantedLocked("lead")
	delete(r.desired, id)
	next.tookFrom = id
	r.mu.Unlock()
	if name, now := r.GoesOn(id); name != "lead" || now != next.id {
		t.Errorf("after somebody took over it is %q %q", name, now)
	}
	for _, id := range []string{"", "gone"} {
		if name, now := r.GoesOn(id); name != "" || now != "" {
			t.Errorf("for %q goes on %q %q", id, name, now)
		}
	}
}

// Claude Code writes down itself what it uses, a line for each part of an answer.
func TestWhatClaudeCodeUses(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	if _, err := startsOne(t, r, lead, "ada", "house/big"); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	r.mu.Lock()
	repo := thePageOfAnn
	ada := r.wantedLocked("ada")
	ada.repo = &repo
	info := r.info[r.byName["ada"]]
	info.AgentSlug, info.ClaudeUUID, info.claudeHome = "claude-code", "the-talk", home
	folder := talkDirs(info.talksIn(), info.Cwd, info.folder)[0]
	r.mu.Unlock()
	line := func(at time.Time, id, model string, in, written, cached, out int) string {
		return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":%q,"model":%q,"content":[{"type":"text","text":"the key is 1234"}],"usage":{"input_tokens":%d,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d,"output_tokens":%d}}}`+"\n",
			at.UTC().Format(time.RFC3339Nano), id, model, in, written, cached, out)
	}
	says := func(file string, lines ...string) {
		t.Helper()
		path := filepath.Join(folder, file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err == nil {
			_, err = f.WriteString(strings.Join(lines, ""))
			err = errors.Join(err, f.Close())
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	log := &someLog{}
	says("the-talk.jsonl", line(time.Now().Add(-time.Hour), "old", "claude", 1000, 1000, 1000, 1000)) // the last Agenity has counted it
	r.KeepLog(log)
	now := time.Now().Add(time.Second)
	r.WorksAt("ada", 7, false)
	whole := line(now, "c", "claude", 1, 2, 3, 4)
	says("the-talk.jsonl",
		`{"type":"user","timestamp":"`+now.Format(time.RFC3339)+`","message":{"role":"user","content":"\"usage\" of the door"}}`+"\n",
		line(now, "a", "claude", 10, 20, 70, 1), line(now, "a", "claude", 10, 20, 70, 9), // the same answer
		line(now, "", "<synthetic>", 5, 5, 5, 5), whole[:40])
	r.EndsTurn(Caller{ID: ada.id, Name: "ada"}, "")
	says("the-talk.jsonl", whole[40:], line(now, "a", "claude", 0, 0, 0, 0))
	says("the-talk/subagents/agent-1.jsonl", line(now, "x", "a-small-one", 5, 0, 0, 1))
	r.HandedIn("ada", 7, false)
	expect(t, "what it used", log.has(), "#7 tokens by ada on a-small-one: build 1 5 0 1", "#7 tokens by ada on claude: build 3 106 73 13")
	r.BookUse()
	expect(t, "a second time", log.has())

	home = t.TempDir() // it has moved, and its conversation lies somewhere else
	r.mu.Lock()
	info.claudeHome = home
	was := folder
	folder = talkDirs(info.talksIn(), info.Cwd, info.folder)[0]
	r.mu.Unlock()
	if err := os.CopyFS(folder, os.DirFS(was)); err != nil {
		t.Fatal(err)
	}
	r.BookUse()
	expect(t, "the same conversation in another folder", log.has())
	says("the-talk.jsonl", line(now, "d", "claude", 1, 0, 0, 1)) // in the middle of a turn
	if err := r.Stop("ada"); err != nil {
		t.Fatal(err)
	}
	r.BookUse()
	expect(t, "what it used until it was stopped", log.has(), "#7 tokens by ada on claude: rework 1 1 0 1")
}

// Another agent goes on, on another subscription. The log says who, and why.
func TestTheLogOfAHandOver(t *testing.T) {
	h := newShiftHouse(t)
	h.r.mu.Lock()
	repo := thePageOfAnn
	h.r.wantedLocked("lead").repo, h.r.wantedLocked("helper").repo = &repo, &repo
	h.r.mu.Unlock()
	log := &someLog{}
	h.r.KeepLog(log)
	h.uses("helper", 93, 2*time.Hour)
	h.shift("newest")
	expect(t, "both hand over", log.has(), "#0 work.handed_over by lead to lead because limit", "#7 work.handed_over by helper to helper because limit")

	h.r.mu.Lock()
	h.r.shifts.meterOf("work").Five.add(h.now, 96, h.now.Add(4*time.Hour), 1, usualShiftRules.Look)
	h.r.mu.Unlock()
	h.uses("lead", 97, 2*time.Hour)
	for range 5 {
		h.look(time.Second)
	}
	expect(t, "nothing has room", log.has(), "#0 limit.reached by helper until then true", "#0 limit.reached by lead until then true")
	h.look(2 * time.Hour)
	expect(t, "it is fresh again", log.has(), "#0 limit.reset by helper", "#0 limit.reset by lead")

	if err := h.r.GiveTicket("lead", Ticket{thePageOfAnn, 7}); err != nil {
		t.Fatal(err)
	}
	expect(t, "the lead takes the ticket", log.has(), "#7 work.handed_over by helper to lead because given")
	if err := h.r.GiveTicket("lead", Ticket{thePageOfAnn, 7}); err != nil {
		t.Fatal(err)
	}
	expect(t, "it has it already", log.has())

	h.r.Checked("lead", thePageOfAnn, 7, "", "walk", true)
	h.r.Checked("lead", thePageOfAnn, 7, "", "", true)
	h.r.Checked("lead", thePageOfAnn, 7, "", "its test", false) // the name of a step can have several words
	h.r.Checked("gone", thePageOfAnn, 0, "", "", false)
	expect(t, "four pushes are checked", log.has(), "#0 round.green by gone", "#7 round.green by lead walked", "#7 round.red by lead at its_test", "#7 round.red by lead at walk walked")
}
