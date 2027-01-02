package board

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

func newLog(t *testing.T) ledger.Log {
	t.Helper()
	return logIn(t, filepath.Join(t.TempDir(), "log.db"))
}

func logIn(t *testing.T, file string) ledger.Log {
	t.Helper()
	store, err := sqlite.NewStore(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return ledger.Open(store.Ledger())
}

type scribed struct {
	*Scribe
	t   *testing.T
	log ledger.Log
	h   *boardtest.Host
}

func scribe(t *testing.T, h *boardtest.Host, holders map[int]string) scribed {
	t.Helper()
	state := connected(t, runtime.GitProvider{Kind: h.Is(), RepoURL: h.URL, Token: h.Token})
	log := newLog(t)
	return scribed{NewScribe(state, log, func(string) map[int]ledger.By {
		all := map[int]ledger.By{}
		for n, name := range holders {
			all[n] = ledger.By{Agent: name}
		}
		return all
	}), t, log, h}
}

// read asks the server, and returns what is new in the log since the last time.
func (s scribed) read() (news []string) {
	s.t.Helper()
	before, err := s.log.Read(context.Background(), s.h.Repo(), time.Time{})
	if err != nil {
		s.t.Fatal(err)
	}
	if err := s.Read(context.Background(), s.h.Repo()+".git"); err != nil {
		s.t.Fatal(err)
	}
	all, err := s.log.Read(context.Background(), s.h.Repo(), time.Time{})
	if err != nil {
		s.t.Fatal(err)
	}
	all = slices.DeleteFunc(all, func(e ledger.Event) bool {
		return slices.ContainsFunc(before, func(b ledger.Event) bool { return b.ID == e.ID })
	})
	for _, e := range all {
		if e.Kind == ledger.ProofsBegan || e.Kind == ledger.EpicDone || e.Kind == ledger.ScoresRuled { // Agenity says these itself, see TestTheLogSaysOnceFromWhenOnClosingProvesNothing, TestAnEpicIsDone and TestTheScoresAndTheirRules
			continue
		}
		if e.From != string(s.h.Is()) && !e.Data.Estimated { // a time that is ours, see read
			s.t.Errorf("the event comes from %q", e.From)
		}
		news = append(news, inWords(e))
	}
	return news
}

func inWords(e ledger.Event) string {
	said := fmt.Sprintf("#%d %s %s", e.Ticket, e.At.Format("02 15:04"), e.Kind)
	d := e.Data
	for _, w := range []struct {
		is   bool
		what string
	}{
		{d.Points != 0, fmt.Sprintf(" %d", d.Points)}, {d.Was != 0, fmt.Sprintf(" was %d", d.Was)}, {d.Type != "", " " + d.Type}, {d.Back, " back"},
		{d.How != "", " " + d.How}, {d.Why != "", " because " + d.Why}, {d.Pull != 0, " by a pull request"},
		{e.By.Agent != "", " by " + e.By.Agent}, {e.By.Person, " by a person"}, {d.Estimated, " estimated"},
	} {
		if w.is {
			said += w.what
		}
	}
	return said
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n%s\nand not\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A project of some days, of which the log hears for the first time. Each thing stands there with
// the time that the server gives it, and nothing a second time.
func TestTheLogOfAProjectThatWasThereBefore(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
		h.Clock = func() time.Time { return now }
		at := func(day, hour int) { now = time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC) }
		ctx, b, s := context.Background(), open(t, h, h.Token), scribe(t, h, map[int]string{1: "ada"})
		do := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}

		door, err := b.Create(ctx, "The door opens", "Now it does not.\n\nWritten by the agent `lea` in Agenity.")
		do(err)
		at(10, 10)
		do(b.Estimate(ctx, door.Number, 3))
		at(11, 9)
		bell := h.Add(boardtest.Issue{Title: "A bell", Labels: []string{"status/parked", "type/task", "wall"}})
		at(11, 10)
		do(b.Move(ctx, door.Number, "status/in-progress"))
		at(11, 11)
		do(b.Estimate(ctx, door.Number, 5))
		at(12, 9)
		h.Push("ada", "ticket-1-door")
		pull, err := b.Offer(ctx, Fork{Own: true, Branch: "main", Repo: h.Repo(), Owner: "ada", ID: 1}, "ticket-1-door", "A hinge", "It turns. Closes #1, and #99 is another one.")
		do(err)
		at(12, 10)
		do(b.Move(ctx, door.Number, "status/uat"))
		at(13, 9)
		do(b.Merge(ctx, pull.Number, pull.Commit))
		at(13, 10)
		do(b.Change(ctx, door.Number, Change{Closed: ptr(true)}))
		at(14, 9)
		h.Edit(bell.Number, func(i *boardtest.Issue) { i.Closed, i.Reason = true, "not_planned" })

		want := map[string][]string{
			"github": {
				"#1 10 09:00 ticket.created by lea", "#1 10 10:00 ticket.sized 3", "#1 11 10:00 work.started by ada",
				"#1 11 11:00 ticket.sized 5", "#1 11 11:00 ticket.sized was 3", "#1 12 09:00 work.submitted by a pull request by ada",
				"#1 12 10:00 work.submitted uat by ada", "#1 12 10:00 work.laid_down work", "#1 13 09:00 work.built by a pull request", "#1 13 10:00 proof.passed closed",
				"#2 11 09:00 ticket.created by a person", "#2 11 09:00 ticket.parked", "#2 11 09:00 ticket.typed task", "#2 14 09:00 ticket.dropped because not_planned",
			},
			"gitlab": { // only what is there now, and its times
				"#1 10 09:00 ticket.created by lea", "#1 10 09:00 ticket.sized 5 estimated", "#1 12 09:00 work.submitted by a pull request by ada",
				"#1 13 09:00 work.built by a pull request", "#1 13 10:00 proof.passed closed estimated",
				"#2 11 09:00 ticket.created by a person", "#2 11 09:00 ticket.typed task estimated", "#2 14 09:00 proof.passed closed estimated",
			},
		}
		want["gitea"] = slices.Clone(want["github"])
		want["gitea"][13] = "#2 14 09:00 proof.passed closed" // it knows no reason
		want["example-git"] = want["gitlab"]                  // neither of them says when a label came
		same(t, "the first time", s.read(), want[string(h.Is())])
		same(t, "a second time", s.read(), nil)
		again := NewScribe(s.stateDir, s.log, s.holders) // after a restart
		same(t, "another one", scribed{again, t, s.log, h}.read(), nil)

		at(15, 9)
		do(b.Change(ctx, door.Number, Change{Closed: ptr(false)}))
		if dated(h) { // the others show one thing at a time, and nobody knows the times of two
			at(15, 10)
		}
		do(b.Estimate(ctx, door.Number, 8))
		sized := []string{"#1 15 09:00 ticket.reopened", "#1 15 10:00 ticket.sized 8", "#1 15 10:00 ticket.sized was 5"}
		if !dated(h) {
			sized = []string{"#1 15 09:00 ticket.reopened estimated", "#1 15 09:00 ticket.sized 8 was 5 estimated", "#1 15 09:00 work.submitted uat by ada estimated"}
		}
		same(t, "two days later", s.read(), sized)
		if is := ledger.Tickets(s.all())[1]; is.Label != 8 || is.Points != 8 || is.Shut || is.Proven {
			t.Errorf("ticket #1 is %+v", is)
		}
	})
}

func (s scribed) all() []ledger.Event {
	s.t.Helper()
	all, err := s.log.Read(context.Background(), s.h.Repo(), time.Time{})
	if err != nil {
		s.t.Fatal(err)
	}
	return all
}

// Where the history of a server has a hole, what the server shows now counts.
func TestWhatTheHistoryOfAServerDoesNotSay(t *testing.T) {
	for _, kind := range []string{"github", "gitea"} {
		h := boardtest.New(t, kind)
		now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
		h.Clock = func() time.Time { return now }
		h.Add(boardtest.Issue{Labels: []string{"points/5", "type/bug", "status/in-progress"}})
		h.Forget()
		s := scribe(t, h, nil)
		same(t, kind, s.read(), []string{
			"#1 10 09:00 ticket.created by a person", "#1 10 09:00 ticket.sized 5 estimated", "#1 10 09:00 ticket.typed bug estimated", "#1 10 09:00 work.started estimated",
		})
		now = now.Add(day)
		h.Edit(1, func(i *boardtest.Issue) { i.Labels = []string{"status/parked"} })
		h.Forget()
		same(t, kind+", a day later", s.read(), []string{
			"#1 11 09:00 ticket.sized was 5 estimated", "#1 11 09:00 ticket.typed estimated", "#1 11 09:00 ticket.parked estimated", "#1 11 09:00 work.laid_down work estimated",
		})
		same(t, kind+", and then", s.read(), nil)

		// What was changed a moment ago can be missing in the history for a while.
		now = time.Now()
		h.Edit(1, func(i *boardtest.Issue) { i.Labels = nil })
		h.Forget()
		same(t, kind+", just now", s.read(), nil)
	}
}

const day = 24 * time.Hour

// At the Git server all of them write with the account of the person. Whoever did it here is known here.
func TestTheLogKnowsWhoDidIt(t *testing.T) {
	h := boardtest.New(t, "github")
	h.Clock = time.Now
	ctx, b, s := context.Background(), open(t, h, h.Token), scribe(t, h, nil)
	h.Add(boardtest.Issue{})
	h.Add(boardtest.Issue{})
	for _, d := range []ledger.Event{
		{Ticket: 1, Kind: ledger.WorkStarted, By: ledger.By{Agent: "ada", Model: "a-model"}},
		{Ticket: 1, Kind: ledger.TicketSized, By: ledger.By{Agent: "ada"}, Data: ledger.Data{Points: 5, Why: ledger.Asked}},
		{Ticket: 1, Kind: ledger.TicketSized, By: ledger.By{Agent: "ben"}, Data: ledger.Data{Points: 8}}, // it was refused
	} {
		s.Did(h.Repo()+".git", d)
	}
	for _, err := range []error{b.Move(ctx, 1, "status/in-progress"), b.Estimate(ctx, 1, 5), b.Move(ctx, 2, "status/in-progress")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, line := range s.read() {
		if n, rest, _ := strings.Cut(line, " "); !strings.Contains(rest, "created") {
			got = append(got, n+rest[len("02 15:04"):])
		}
	}
	same(t, "who did it", got, []string{"#1 ticket.sized 5 because asked by ada", "#1 work.started by ada", "#2 work.started"})
	if all := s.all(); !slices.ContainsFunc(all, func(e ledger.Event) bool { return e.By.Model == "a-model" }) {
		t.Errorf("the model is missing: %+v", all)
	}
	(*Scribe)(nil).Did(h.Repo(), ledger.Event{}) // where nobody keeps a log
}

// What the server does not have any more is no work that is left. One that nobody may ask is there still.
func TestATicketThatIsGone(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Clock = func() time.Time { return time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC) }
		for range 3 {
			h.Add(boardtest.Issue{})
		}
		s := scribe(t, h, nil)
		s.read()
		h.Lose(2)
		same(t, "it is not looked for each time", s.read(), nil)
		s.of(h.Repo()).whole = time.Time{}
		got := s.read()
		if len(got) != 1 || !strings.HasPrefix(got[0], "#2 ") || !strings.HasSuffix(got[0], "ticket.dropped because gone estimated") {
			t.Errorf("the ticket that is gone: %q", got)
		}
		s.of(h.Repo()).whole = time.Time{}
		same(t, "and only once", s.read(), nil)
	})
}

// A project begins with tickets and without a commit. That is no trouble at the server.
func TestAProjectWithoutACommit(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Bare = true
		b := open(t, h, h.Token)
		if works, err := b.git.Works(context.Background(), time.Time{}); err != nil || len(works) != 0 {
			t.Errorf("its pull requests: %+v, %v", works, err)
		}
		h.Fail(500)
		if _, err := b.git.Works(context.Background(), time.Time{}); err == nil {
			t.Error("trouble at the server is no reason any more")
		}
	})
}

// A server that does not answer leaves the log as it is, and all of it comes later.
func TestTheLogWaitsForItsServer(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Add(boardtest.Issue{})
		s := scribe(t, h, nil)
		h.Fail(500)
		if err := s.Read(context.Background(), h.Repo()); err == nil || !strings.Contains(err.Error(), "has a problem at the moment") {
			t.Errorf("the reason: %v", err)
		}
		if all := s.all(); len(all) != 0 {
			t.Errorf("the log has %+v", all)
		}
		h.Fail(0)
		if got := s.read(); len(got) != 1 {
			t.Errorf("afterwards: %q", got)
		}
	})
}

func TestWhichTicketsAPullRequestIsFor(t *testing.T) {
	for _, c := range []struct {
		w    work
		want []int
	}{
		{work{Title: "The door (#7)", Text: "See #8. Closes #9, #10 and #11."}, []int{7, 9, 10, 11}},
		{work{Title: "A hinge", Text: "Fixes: #3\nfor #4\nRefs #3"}, []int{3, 4}},
		{work{Title: "A hinge", Text: "It weighs 5 kg and is #1 of its kind."}, nil},
		{work{Branch: "ticket-12"}, []int{12}},
		{work{Branch: "ada/issue_13-door"}, []int{13}},
		{work{Branch: "14-the-door-opens"}, []int{14}},
		{work{Branch: "release-2026"}, nil},
	} {
		if got := ticketsOf(c.w); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v is for %v, and not %v", c.w, got, c.want)
		}
	}
}

// aStory is a short way of a ticket, and what the log says of it.
func aStory(t *testing.T, state, repo string) {
	t.Helper()
	ctx := context.Background()
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	b, err := Open(state, repo)
	do(err)
	made, err := b.Create(ctx, "A bell", "It rings.\n\nWritten by the agent `lea` in Agenity.")
	do(err)
	do(b.Estimate(ctx, made.Number, 3))
	do(b.Move(ctx, made.Number, "status/in-progress"))
	do(b.Estimate(ctx, made.Number, 5))
	do(b.Move(ctx, made.Number, "status/uat"))
	do(b.Change(ctx, made.Number, Change{Closed: ptr(true)}))
	do(b.Change(ctx, made.Number, Change{Closed: ptr(false)}))
	log := newLog(t)
	s := NewScribe(state, log, func(string) map[int]ledger.By { return map[int]ledger.By{made.Number: {Agent: "ada"}} })
	for range 2 {
		do(s.Read(ctx, repo))
	}
	events, err := log.Read(ctx, runtime.RepoAddress(repo), time.Time{})
	do(err)
	var got []string
	for _, e := range events {
		if e.Ticket != made.Number {
			continue
		}
		if e.Data.Estimated || time.Since(e.At).Abs() > time.Hour {
			t.Errorf("nobody knows when it happened: %+v", e)
		}
		got = append(got, fmt.Sprintf("%s %d %d %s", e.Kind, e.Data.Points, e.Data.Was, e.By.Agent))
	}
	slices.Sort(got)
	want := []string{"proof.passed 0 0 ", "ticket.created 0 0 lea", "ticket.reopened 0 0 ", "ticket.sized 0 3 ", "ticket.sized 3 0 ", "ticket.sized 5 0 ", "work.laid_down 0 0 ", "work.started 0 0 ada", "work.submitted 0 0 ada"}
	if !slices.Equal(got, want) {
		t.Errorf("the log says\n%s\nand not\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTheLogOfOneTicket(t *testing.T) {
	for _, kind := range []string{"github", "gitea"} { // GitLab has no dated history here
		t.Run(kind, func(t *testing.T) {
			h := boardtest.New(t, kind)
			h.Clock = time.Now
			aStory(t, connected(t, runtime.GitProvider{Kind: runtime.GitProviderKind(kind), RepoURL: h.URL, Token: h.Token}), h.Repo())
		})
	}
}

// together lets nobody write before two want to.
type together struct {
	came atomic.Int32
	all  chan struct{}
}

type meets struct {
	ledger.Log
	at *together
}

func (m meets) Append(ctx context.Context, events ...ledger.Event) error {
	if m.at.came.Add(1) == 2 {
		close(m.at.all)
	}
	select {
	case <-m.at.all:
	case <-time.After(10 * time.Second):
		return errors.New("the other one did not come")
	}
	return m.Log.Append(ctx, events...)
}

// From when on closing a ticket proves nothing stands once in the log of a project, from the first reading
// on: before there is a ticket, when several read at the same moment, and when a reading was cut off.
func TestTheLogSaysOnceFromWhenOnClosingProvesNothing(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		ctx, state := context.Background(), connected(t, runtime.GitProvider{Kind: h.Is(), RepoURL: h.URL, Token: h.Token})
		reader := func(log ledger.Log) *Scribe {
			return NewScribe(state, log, func(string) map[int]ledger.By { return nil })
		}
		has := func(what string, log ledger.Log, want ...string) {
			t.Helper()
			all, err := log.Read(ctx, runtime.RepoAddress(h.Repo()), time.Time{})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, e := range all {
				got = append(got, fmt.Sprintf("#%d %s", e.Ticket, e.Kind))
			}
			same(t, what, got, want)
		}
		read := func(s *Scribe) {
			t.Helper()
			if err := s.Read(ctx, h.Repo()); err != nil {
				t.Fatal(err)
			}
		}

		log := newLog(t)
		s := reader(log)
		read(s)
		has("nobody has touched it yet", log, "#0 proofs.began", "#0 scores.ruled")
		h.Add(boardtest.Issue{Title: "The door opens"})
		read(s)
		read(reader(log)) // the Agenity after this one
		has("with a ticket, and read again", log, "#0 proofs.began", "#0 scores.ruled", "#1 ticket.created")

		// Two Agenities on one store, each with several who ask. Both have looked into the empty log, and
		// have the same to write, before the first one writes.
		file := filepath.Join(t.TempDir(), "log.db")
		log = logIn(t, file)
		both := &together{all: make(chan struct{})}
		errs := make(chan error, 8)
		for _, one := range []*Scribe{reader(meets{log, both}), reader(meets{logIn(t, file), both})} {
			for range cap(errs) / 2 {
				go func() { errs <- one.Read(ctx, h.Repo()) }()
			}
		}
		for range cap(errs) {
			if err := <-errs; err != nil {
				t.Errorf("one of them could not read: %v", err)
			}
		}
		has("two at the same moment", log, "#0 proofs.began", "#0 scores.ruled", "#1 ticket.created")

		// Cut off while the server is asked, and between the two entries. Half of a reading is none.
		file = filepath.Join(t.TempDir(), "log.db")
		log = logIn(t, file)
		s = reader(log)
		answers := make(chan struct{})
		h.Hold(answers)
		short, end := context.WithTimeout(ctx, 50*time.Millisecond)
		if err := s.Read(short, h.Repo()); err == nil {
			t.Error("a reading without an answer went well")
		}
		end()
		close(answers)
		has("cut off before the answer", log)
		rows, err := sql.Open("sqlite", file)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		do := func(statement string) {
			t.Helper()
			if _, err := rows.ExecContext(ctx, statement); err != nil {
				t.Fatal(err)
			}
		}
		do(`CREATE TRIGGER cut BEFORE INSERT ON ledger WHEN NEW.kind = 'proofs.began' BEGIN SELECT RAISE(ABORT, 'cut off'); END`)
		if err := s.Read(ctx, h.Repo()); err == nil || !strings.Contains(err.Error(), "cut off") {
			t.Errorf("a reading that could not be written: %v", err)
		}
		has("cut off between the two", log)
		do(`DROP TRIGGER cut`)
		read(s)
		has("read again after that", log, "#0 proofs.began", "#0 scores.ruled", "#1 ticket.created")
	})
}

// A Gitea that runs, see scripts/board-real-gitea.sh.
func TestTheLogAtARealGitea(t *testing.T) {
	address := os.Getenv("AGENITY_TEST_GITEA")
	if address == "" {
		t.Skip("AGENITY_TEST_GITEA names no Gitea")
	}
	token := os.Getenv("AGENITY_TEST_GITEA_TOKEN")
	state := connected(t, runtime.GitProvider{Kind: "gitea", RepoURL: address, Token: token})
	aStory(t, state, address+"/ada/app")

	// A project with commits, which is read after each thing that happens there.
	repo, ctx := address+"/ada/log", context.Background()
	api := func(method, path, body string) {
		t.Helper()
		req, _ := http.NewRequest(method, address+"/api/v1/repos/ada/log"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "token "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if said, _ := io.ReadAll(resp.Body); resp.StatusCode >= 300 {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, said)
		}
	}
	b, err := Open(state, repo)
	if err != nil {
		t.Fatal(err)
	}
	log := newLog(t)
	s := NewScribe(state, log, func(string) map[int]ledger.By { return map[int]ledger.By{1: {Agent: "ada"}} })
	var before []ledger.Event
	then := func(what string, err error, want ...string) {
		t.Helper()
		if err == nil {
			err = s.Read(ctx, repo)
		}
		all, wrong := log.Read(ctx, runtime.RepoAddress(repo), time.Time{})
		if err = cmp.Or(err, wrong); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		var got []string
		for _, e := range all {
			if !slices.ContainsFunc(before, func(b ledger.Event) bool { return b.ID == e.ID }) {
				n, rest, _ := strings.Cut(inWords(e), " ")
				got = append(got, n+rest[len("02 15:04"):])
			}
		}
		before = all
		same(t, what, got, want)
		time.Sleep(1100 * time.Millisecond) // the server counts in seconds
	}

	// The first reading says from when on closing a ticket proves nothing, and by which rules its scores are counted, also before there is one.
	then("nobody has touched it yet", nil, "#0 proofs.began", "#0 scores.ruled")
	_, err = b.Create(ctx, "The door opens", "Now it does not.")
	then("a ticket", err, "#1 ticket.created by a person")
	_, err = b.Create(ctx, "A window", "It is dark.")
	then("another one", err, "#2 ticket.created by a person")
	var last time.Time
	moved := func() { // else the list of what is new does not have the ticket, and nobody looks at its labels
		t.Helper()
		i, err := b.read(ctx, 1)
		if err != nil || !i.Updated.After(last) {
			t.Errorf("a label does not count as a change of the ticket: %v, and before %v; %v", i.Updated, last, err)
		}
		last = i.Updated
	}
	moved()
	then("its size", b.Estimate(ctx, 1, 3), "#1 ticket.sized 3")
	moved()
	then("no size", b.Estimate(ctx, 1, 0), "#1 ticket.sized was 3")
	moved()
	then("another size", b.Estimate(ctx, 1, 5), "#1 ticket.sized 5")
	then("a comment is nothing", alone(b.Comment(ctx, 1, "1")))
	api(http.MethodPost, "/contents/hinge", `{"new_branch":"ticket-1-door","content":"b2ls","message":"A hinge"}`)
	pull, err := b.Offer(ctx, Fork{Own: true, Branch: "main", Repo: repo, Owner: "ada", ID: 1}, "ticket-1-door", "A hinge", "It turns. Closes #1, and #99 is another one.")
	then("a pull request", err, "#1 work.submitted by a pull request by ada")
	then("it is merged, which closes the ticket", b.Merge(ctx, pull.Number, pull.Commit), "#1 work.built by a pull request", "#1 proof.passed closed")
	then("and nothing more", nil)
	api(http.MethodDelete, "/issues/2", "")
	s.of(runtime.RepoAddress(repo)).whole = time.Time{}
	then("a ticket that is gone", nil, "#2 ticket.dropped because gone estimated")
}
