package runtime

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
)

// An agent runs a command on what lies in its folder now, in a box somewhere else (internal/delivery/try.go,
// docs/adr/0052). This is the way of these files out of its place: as one commit of git, and only with what
// Agenity does not have yet. Nothing changes there.

// Handed is what lay in the folder of an agent, as a commit.
type Handed struct {
	Commit string
	// Onto are commits that Agenity has and on which that one lies. What they have was not sent.
	Onto []string
	// Roots are those at which the history of this copy begins, as in one that was fetched without it.
	Roots []string
	// Folder is where the agent works, below the top of its repository, "" for the top.
	Folder string
	// Left names what stayed there because it looks like a key, is large, or is a repository of its own.
	Left []string
	KB   int
}

// TooMuch is the error when more would have to be handed in than may be.
type TooMuch struct{ KB, Most int }

func (t TooMuch) Error() string {
	return fmt.Sprintf("what no server has comes to %d MB in your folder, and a try takes at most %d MB of it. Commit and push what is large, or put it into .gitignore", t.KB>>10, t.Most>>10)
}

var (
	// tryTime is how long the place of an agent may take for it.
	tryTime = time.Minute
	hands   = make(chan struct{}, 4)
)

var isCommit = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// HandsIn writes a pack of git to out, with what lies in the folder of an agent now and is in none of the commits known. The pack is
// empty when all of it is there. With more than most KB nothing is written, and the error is a TooMuch.
func (r *Runtime) HandsIn(ctx context.Context, name string, known []string, most int, out io.Writer) (h Handed, err error) {
	_, info := r.Get(name)
	if info == nil {
		return h, ErrNoPlace
	}
	ctx, cancel := context.WithCancel(ctx)
	from, to := io.Pipe()
	over := make(chan struct{})
	go func() {
		defer close(over)
		_ = to.CloseWithError(r.inItsPlace(ctx, info, "try", strconv.Itoa(most)+"\n"+strings.Join(append(known, ""), "\n"), hands, tryTime, to))
	}()
	defer func() {
		cancel()
		_ = from.Close()
		<-over
	}()
	in := bufio.NewReader(from)
	head, follows, err := readHead(in)
	if err != nil {
		return h, err
	}
	answer, err := readAnswer(head)
	if err != nil {
		return h, err
	}
	for line := range strings.Lines(string(answer["facts"].bytes)) {
		word, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		switch commit := isCommit.MatchString(value); {
		case word == "none":
			return h, errors.New("you work in no repository of git, and only what lies in one can be tried")
		case word == "try" && commit:
			h.Commit = value
		case word == "onto" && commit:
			h.Onto = append(h.Onto, value)
		case word == "root" && commit:
			h.Roots = append(h.Roots, value)
		case word == "kb":
			h.KB, _ = strconv.Atoi(value)
		}
	}
	h.Left = namesIn(answer["left"])
	if at := string(answer["at"].bytes); at != "" {
		if h.Folder = strings.TrimPrefix(path.Clean(at), "/"); h.Folder != "" && !filepath.IsLocal(h.Folder) {
			return h, errOddAnswer
		}
	}
	switch {
	case h.Commit == "" || answer["facts"].cut:
		return h, errOddAnswer
	case h.KB > most:
		return h, TooMuch{h.KB, most}
	case !follows:
		return h, errOddAnswer
	}
	n, err := io.Copy(out, io.LimitReader(in, int64(most+1)<<10+1))
	if err == nil && n > int64(most+1)<<10 {
		err = errOddAnswer
	}
	return h, err
}

// GoesOn is who does now what the agent with that ID did: itself, by the name that it has now, or the one that has taken over from it.
// It is "" when nobody does.
func (r *Runtime) GoesOn(id string) (name, now string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[id]; d != nil {
		return d.spec.Name, d.id
	}
	for _, d := range r.desired {
		if d.tookFrom == id && id != "" {
			return d.spec.Name, d.id
		}
	}
	return "", ""
}

// boxUse is for whom and at which ticket a box worked.
type boxUse struct {
	agent  *desired
	ticket int
}

// ticketNow is the ticket at which an agent works. The caller holds Runtime.mu and books.mu.
func (b *books) ticketNow(d *desired) int {
	at, known := b.at[d.id]
	if !known && len(d.tickets) > 0 {
		return d.tickets[len(d.tickets)-1].Number
	}
	return at.ticket
}

// TicketNow is the ticket at which an agent works, 0 for none.
func (r *Runtime) TicketNow(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.books.mu.Lock()
	defer r.books.mu.Unlock()
	if d := r.wantedLocked(name); d != nil {
		return r.books.ticketNow(d)
	}
	return 0
}

// UsedBox notes that a box worked for an agent, at the ticket at which it works now. The log gets it with the tokens, every ten minutes:
// an event for each try would fill it.
func (r *Runtime) UsedBox(name string, took time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, b := r.wantedLocked(name), &r.books
	b.mu.Lock()
	defer b.mu.Unlock()
	if d == nil || b.log == nil {
		return
	}
	if b.boxes == nil {
		b.boxes = map[boxUse]ledger.Data{}
	}
	u := boxUse{d, b.ticketNow(d)}
	b.boxes[u] = ledger.Data{Tries: b.boxes[u].Tries + 1, Seconds: b.boxes[u].Seconds + max(int64(took.Seconds()+0.5), 1)}
}

// bookBoxes is bookUse for them.
func (r *Runtime) bookBoxes(of *desired) {
	b := &r.books
	b.mu.Lock()
	open := map[boxUse]ledger.Data{}
	for u, d := range b.boxes {
		if of == nil || u.agent == of {
			open[u] = d
			delete(b.boxes, u)
		}
	}
	b.mu.Unlock()
	var events []ledger.Event
	left := map[boxUse]ledger.Data{}
	for u, d := range open {
		repo, err := r.whichRepo(u.agent)
		if err != nil {
			left[u] = d
			continue
		}
		events = append(events, ledger.Event{Project: repo, Ticket: u.ticket, By: r.By(r.nameOf(u.agent)), Kind: ledger.BoxUsed, Data: d})
	}
	if len(events) > 0 && r.logs(events...) != nil {
		left = open
	}
	if len(left) == 0 {
		return
	}
	b.mu.Lock() // the next time
	defer b.mu.Unlock()
	for u, d := range left {
		b.boxes[u] = ledger.Data{Tries: b.boxes[u].Tries + d.Tries, Seconds: b.boxes[u].Seconds + d.Seconds}
	}
}

func (r *Runtime) nameOf(d *desired) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return d.spec.Name
}
