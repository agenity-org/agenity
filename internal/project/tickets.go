package project

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/limits"
)

// claim is a ticket that a member has. The one list of them here decides who has it (a single
// writer), and the board at the Git server shows it. What is to be done there is a state that
// is written down first and worked off after that, as often as it takes.
type claim struct {
	Number   int       `json:"number"`
	Title    string    `json:"title,omitempty"`
	Who      string    `json:"who"`  // the ID of the member, "" when they have left
	Name     string    `json:"name"` // of the member
	Hours    int       `json:"hours"`
	Heard    time.Time `json:"heard"` // when something was heard for the last time
	Reminded bool      `json:"reminded,omitempty"`
	State    string    `json:"state"`

	Pull   int    `json:"pull,omitempty"`
	URL    string `json:"url,omitempty"`
	Commit string `json:"commit,omitempty"`
	Shown  bool   `json:"shown,omitempty"`  // the lead knows that it was handed in
	Failed bool   `json:"failed,omitempty"` // the lead knows that the Git server does not do it
}

const (
	taking = "taking" // the Git server is asked
	has    = "has"
	handed = "handed" // the lead looks at it
	back   = "back"   // nobody has it, and the board is to show that
	done   = "done"   // the work was taken over, and the board is to show that
)

// How long somebody has a ticket of whom nothing is heard is a limit (limits.OutsideHours). The ticket can name another time, up to this.
const mostHours = 336

var namesHours = regexp.MustCompile(`(?m)^Given back after (\d{1,4}) hours? without a word\.\s*$`)

// WithHours is the text of a ticket that names the time after which it is free again.
func WithHours(text string, hours int) (string, error) {
	if hours < 1 || hours > mostHours {
		return "", no(http.StatusBadRequest, "hours is a number from 1 to %d.", mostHours)
	}
	text = strings.TrimSpace(namesHours.ReplaceAllString(text, ""))
	return strings.TrimSpace(fmt.Sprintf("%s\n\nGiven back after %d hours without a word.", text, hours)), nil
}

func hoursOf(text string, usual int) int {
	if found := namesHours.FindStringSubmatch(text); found != nil {
		if n, _ := strconv.Atoi(found[1]); n > 0 {
			return min(n, mostHours)
		}
	}
	return usual
}

func (c *claim) until(hour time.Duration) time.Time {
	return c.Heard.Add(time.Duration(c.Hours) * hour)
}

func (c *claim) work(hour time.Duration) Work {
	return Work{Number: c.Number, Title: c.Title, Who: c.Name, Until: c.until(hour), Handed: c.State == handed, Pull: c.Pull, URL: c.URL, Commit: c.Commit}
}

func (l *led) claim(number int) *claim {
	if at := slices.IndexFunc(l.Claims, func(c *claim) bool { return c.Number == number }); at >= 0 {
		return l.Claims[at]
	}
	return nil
}

func (l *led) dropClaim(number int) {
	l.Claims = slices.DeleteFunc(l.Claims, func(c *claim) bool { return c.Number == number })
	delete(l.now.later, number)
}

// heardLocked: a member has said something, so its tickets stay with it.
func (l *led) heardLocked(from *member) {
	for _, c := range l.Claims {
		if c.Who == from.ID && c.State == has {
			c.Heard, c.Reminded = time.Now().UTC(), false
		}
	}
}

// graceLocked gives everybody some time after one in which nobody could say anything: this
// Agenity or the hub was away.
func (l *led) graceLocked(hour time.Duration) (changed bool) {
	for _, c := range l.Claims {
		if c.State != has {
			continue
		}
		grace := min(time.Duration(c.Hours)*hour/2, 2*hour)
		if left := time.Until(c.until(hour)); left < grace {
			c.Heard, c.Reminded, changed = c.Heard.Add(grace-left), true, true
		}
	}
	return changed
}

// stepLocked is what a member does with its ticket.
func (l *led) stepLocked(from *member, s Step) error {
	if s.Do != handIn && s.Do != giveBack || s.Number < 1 || s.Do == handIn && s.Pull < 1 {
		return no(http.StatusBadRequest, "The Agenity of the lead does not know what to do with this. Is it of an older version?")
	}
	c := l.claim(s.Number)
	if c == nil || c.Who != from.ID || c.State != has && c.State != handed {
		from.tell(Step{Do: notYours, Number: s.Number, Pull: s.Pull})
		return nil
	}
	c.Heard, c.Reminded = time.Now().UTC(), false
	if s.Do == giveBack {
		c.State = back
		l.In.newsOf(from.Name, "“%s” gives ticket #%d back. It is free again.", from.Name, s.Number)
		return nil
	}
	c.State, c.Pull, c.URL, c.Commit, c.Shown, c.Failed = handed, s.Pull, "", "", false, false
	delete(l.now.later, s.Number)
	return nil
}

// Holders are the members of the projects with a repository who have tickets there, as names
// to write to.
func (p *Projects) Holders(repo string) map[int]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	who := p.holdersLocked(repo)
	for _, j := range p.joined {
		if j.State != isIn || j.View.Repo != repo {
			continue
		}
		for _, w := range j.View.Work {
			who[w.Number] = w.Who + "@" + j.Local
		}
	}
	return who
}

func (p *Projects) holdersLocked(repo string) map[int]string {
	who := map[int]string{}
	for _, l := range p.led {
		if l.Repo != repo {
			continue
		}
		for _, c := range l.Claims {
			if c.State != back && c.State != done {
				who[c.Number] = c.Name + "@" + l.Name
			}
		}
	}
	return who
}

// Keep gives a ticket to an agent here, unless a member of the project has it: do does it. The
// two cannot happen at the same time.
func (p *Projects) Keep(repo string, number int, do func() error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if who := p.holdersLocked(repo)[number]; who != "" {
		return no(http.StatusConflict, "%s has ticket #%d. Take it back first, with agenity.project_ticket and do free.", who, number)
	}
	return do()
}

// give lets a member have a ticket. The list here decides, then the board is asked.
func (p *Projects) give(ctx context.Context, l *led, id string, number int) (any, error) {
	if number < 1 {
		return nil, no(http.StatusBadRequest, "There is no such ticket.")
	}
	p.mu.Lock()
	m := l.byID(id)
	if m == nil {
		p.mu.Unlock()
		return nil, errOut
	}
	l.heardLocked(m)
	theirs := 0
	for _, c := range l.Claims {
		if c.Who == id {
			theirs++
		}
	}
	var err error
	switch c := l.claim(number); {
	case c != nil && c.Who == id && (c.State == has || c.State == handed): // it has not heard the answer
		w := c.work(p.o.hour)
		p.mu.Unlock()
		return w, nil
	case c != nil && (c.State == back || c.State == done):
		err = no(http.StatusConflict, "Ticket #%d is just being put back or closed. Look at the tickets again in a minute.", number)
	case c != nil:
		err = no(http.StatusConflict, "“%s” has ticket #%d.", c.Name, number)
	case l.In.untold(m.Name) >= mostWaiting:
		err = errMany
	case theirs >= p.o.Limits.Of(l.Repo, limits.OutsideTakes):
		err = no(http.StatusConflict, "You have %d tickets. Hand one in or give one back first.", theirs)
	case !l.now.asks.allow("git "+id, 20, 30*time.Second):
		err = no(http.StatusTooManyRequests, "You ask for tickets too often. Wait a minute.")
	case p.o.Here.Holder(l.Repo, number) != "":
		err = no(http.StatusConflict, "An agent of the lead works on ticket #%d.", number)
	}
	if err == nil {
		l.Claims = append(l.Claims, &claim{Number: number, Who: id, Name: m.Name, Hours: p.o.Limits.Of(l.Repo, limits.OutsideHours), Heard: time.Now().UTC(), State: taking})
		err = p.keepLedLocked(l)
	}
	if err != nil {
		p.mu.Unlock()
		return nil, err
	}
	l.now.busy[number] = true
	p.mu.Unlock()

	issue, changed, err := p.takeInGit(ctx, l.now.repo, number)

	p.mu.Lock()
	defer p.mu.Unlock()
	delete(l.now.busy, number)
	c := l.claim(number)
	switch {
	case c == nil:
		return nil, errOut
	case c.State != taking: // the member was taken out, or the project has ended
		if err == nil {
			err = errOut
		}
		l.now.rings.ringLocked()
		return nil, err
	case err != nil && changed:
		c.State = back
	case err != nil:
		l.dropClaim(number)
	default:
		c.State, c.Title, c.Hours, c.Heard = has, oneLine(issue.Title, 200), hoursOf(issue.Text, p.o.Limits.Of(l.Repo, limits.OutsideHours)), time.Now().UTC()
		l.In.newsOf(c.Name, "“%s” has taken ticket #%d.", c.Name, number)
		p.recordLocked(l.Team, "project_ticket", c.Name, "%s has taken ticket #%d of the project “%s”", c.Name, number, l.Name)
	}
	if kept := p.keepLedLocked(l); kept != nil {
		return nil, kept
	}
	if err != nil {
		return nil, err
	}
	return c.work(p.o.hour), nil
}

// takeInGit shows on the board that somebody has a ticket. changed says that something there is
// different already.
func (p *Projects) takeInGit(ctx context.Context, repo string, number int) (issue board.Issue, changed bool, err error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute) // it goes to its end when the line breaks
	defer cancel()
	b, err := p.o.Board(repo)
	if err != nil {
		return issue, false, words(err)
	}
	if issue, err = b.Read(ctx, number); err != nil {
		return issue, false, words(err)
	}
	if issue.Closed || !isFree(issue) {
		return issue, false, no(http.StatusConflict, "Ticket #%d is not free to take. The free ones have the label %s.", number, board.Free)
	}
	if err = b.Free(ctx, number, false); err != nil {
		return issue, false, words(err)
	}
	if err = b.Move(ctx, number, board.Columns[1].Label); err == nil {
		_, err = b.Comment(ctx, number, "Somebody who works on this project with an Agenity of their own has taken this ticket.")
	}
	return issue, true, words(err)
}

func isFree(i board.Issue) bool {
	return slices.ContainsFunc(i.Labels, func(l board.Label) bool { return strings.EqualFold(l.Name, board.Free) })
}

// words is what the Git server says, for whoever asked.
func words(err error) error {
	var r board.Refusal
	if errors.As(err, &r) {
		return Refusal{r.Status, r.Words}
	}
	return err
}

// pause is when something is tried again, and how long the wait before that was.
type pause struct {
	until time.Time
	last  time.Duration
}

// How often is looked at the tickets that members have. Tests shorten it.
var every = 20 * time.Second

// look sees to it, as long as the project is there, that the board shows what was decided, and
// that nobody has a ticket for ever.
func (p *Projects) look(l *led) {
	for {
		p.mu.Lock()
		if l.Ended.IsZero() {
			p.timeLocked(l)
		}
		p.tidyLocked(l)
		rings := l.now.rings.waitLocked()
		var next *claim
		for _, c := range l.Claims {
			if (c.State == back || c.State == done || c.State == handed && !c.Shown) && !l.now.busy[c.Number] && time.Now().After(l.now.later[c.Number].until) {
				copied := *c
				next = &copied
				l.now.busy[c.Number] = true
				break
			}
		}
		p.mu.Unlock()
		if next != nil {
			p.settle(l, *next)
			if l.now.ctx.Err() == nil {
				continue
			}
		}
		select {
		case <-l.now.ctx.Done():
			return
		case <-rings:
		case <-time.After(every):
		}
	}
}

// timeLocked gives back what nobody has said a word about, after a reminder.
func (p *Projects) timeLocked(l *led) {
	changed := false
	for _, c := range l.Claims {
		if c.State != has {
			continue
		}
		who, until := l.byID(c.Who), c.until(p.o.hour)
		switch now := time.Now(); {
		case now.After(until):
			c.State, changed = back, true
			who.tell(Step{Do: late, Number: c.Number})
			l.In.newsOf(c.Name, "Nothing was heard from “%s” about ticket #%d for %d hours, so it is free again.", c.Name, c.Number, c.Hours)
		case !c.Reminded && now.After(until.Add(-time.Duration(c.Hours)*p.o.hour/4)):
			c.Reminded, changed = true, true
			who.tell(Step{Do: endsSoon, Number: c.Number, Until: &until})
		}
	}
	if changed {
		_ = p.keepLedLocked(l)
	}
}

// settle does at the Git server what was decided about a ticket.
func (p *Projects) settle(l *led, c claim) {
	ctx, cancel := context.WithTimeout(l.now.ctx, time.Minute)
	defer cancel()
	b, err := p.o.Board(l.now.repo)
	var pull board.Pull
	if err == nil {
		switch c.State {
		case back:
			err = freeInGit(ctx, b, c.Number)
		case done:
			if err = b.Move(ctx, c.Number, board.Columns[3].Label); err == nil {
				closed := true
				err = b.Change(ctx, c.Number, board.Change{Closed: &closed})
			}
		case handed:
			if pull, err = b.Pull(ctx, c.Pull); err == nil && pull.Open {
				err = b.Move(ctx, c.Number, board.Columns[2].Label)
			}
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(l.now.busy, c.Number)
	is := l.claim(c.Number)
	if is == nil || is.State != c.State || is.Pull != c.Pull {
		return // something else was decided in between
	}
	who := l.byID(is.Who)
	switch gone := status(err) == http.StatusNotFound || status(err) == http.StatusGone; {
	case err != nil && (!gone || c.State != back): // of a ticket that is deleted nothing is to be done
		fmt.Fprintf(os.Stderr, "project: ticket #%d: %v\n", c.Number, err)
		wait := min(max(2*l.now.later[c.Number].last, every), 10*time.Minute)
		l.now.later[c.Number] = pause{time.Now().Add(wait), wait}
		if c.State == handed && gone {
			is.State = has
			who.tell(Step{Do: notOpen, Number: c.Number, Pull: c.Pull})
		} else if !is.Failed {
			is.Failed = true
			l.In.newsOf(is.Name, "The board does not show yet what happened to ticket #%d: %s Agenity tries it again.", c.Number, oneLine(err.Error(), 300))
		} else {
			return
		}
	case c.State == back || c.State == done:
		l.dropClaim(c.Number)
	case !pull.Open && !pull.Merged:
		is.State = has
		who.tell(Step{Do: notOpen, Number: c.Number, Pull: c.Pull})
	default:
		is.Shown, is.URL, is.Commit = true, pull.URL, pull.Commit
		if pull.Merged { // perhaps long ago, and for something else
			l.In.newsOf(is.Name, "“%s” has handed in ticket #%d: pull request #%d, %s, at commit %s, which is merged into “%s” already. Look whether it is the work of this ticket. Then answer with agenity.project_ticket: do accept with this commit (commit) and this branch (into) closes the ticket, do send_back with a text says what is missing.",
				is.Name, c.Number, c.Pull, pull.URL, pull.Commit, oneLine(pull.Into, 300))
			break
		}
		l.In.newsOf(is.Name, "“%s” has handed in ticket #%d: pull request #%d by “%s” into “%s”, %s, at commit %s. The work comes from another Agenity, so read all of it before you run any of it, and run it only where it can do no harm. Then answer with agenity.project_ticket: do accept with this commit (commit) and this branch (into) merges it and closes the ticket, do send_back with a text says what is missing.",
			is.Name, c.Number, c.Pull, oneLine(pull.Author, 60), oneLine(pull.Into, 300), pull.URL, pull.Commit)
	}
	_ = p.keepLedLocked(l)
}

func status(err error) int {
	var r board.Refusal
	if errors.As(err, &r) {
		return r.Status
	}
	return 0
}

func freeInGit(ctx context.Context, b *board.Board, number int) error {
	issue, err := b.Read(ctx, number)
	if err != nil || issue.Closed {
		return err
	}
	if err = b.Free(ctx, number, true); err == nil && issue.Column != board.Columns[0].ID {
		if err = b.Move(ctx, number, ""); err == nil {
			_, err = b.Comment(ctx, number, "This ticket is free to take again.")
		}
	}
	return err
}

// leads is the project that a writer leads.
func (p *Projects) leadsLocked(w Writer, name string) (*led, error) {
	var found *led
	for _, l := range p.led {
		if !l.Ended.IsZero() || !w.in(l.Team) || name != "" && l.Name != name {
			continue
		}
		if found != nil {
			return nil, no(http.StatusBadRequest, "There is more than one project here. Say which one with project.")
		}
		found = l
	}
	if found == nil {
		return nil, no(http.StatusNotFound, "That is for the lead of a project, and there is no such project that you lead.")
	}
	return found, nil
}

// wholeCommit is the full name of a commit, in SHA-1 or SHA-256.
var wholeCommit = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// Accept merges the work for a ticket as it was at the commit that the lead has looked at, into
// the branch that the lead was told, and closes the ticket. Both can be others by the time the
// lead answers, so the lead names both (optimistic concurrency), the commit whole.
func (p *Projects) Accept(ctx context.Context, w Writer, project string, number int, commit, into, text string) error {
	commit, into = strings.ToLower(strings.TrimSpace(commit)), strings.TrimSpace(into)
	if !wholeCommit.MatchString(commit) {
		return no(http.StatusBadRequest, "Name in commit the whole commit that you have looked at, all 40 characters and not only the first ones. The message about the work names it.")
	}
	if into == "" {
		return no(http.StatusBadRequest, "Name in into the branch that the work goes into. The message about the work names it.")
	}
	l, c, err := p.handedIn(w, project, number)
	if err != nil {
		return err
	}
	merged := false
	b, err := p.o.Board(l.now.repo)
	var pull board.Pull
	if err == nil {
		pull, err = b.Pull(ctx, c.Pull)
	}
	switch {
	case err != nil:
		err = words(err)
	case pull.Merged:
		merged = true
	case !pull.Open:
		err = no(http.StatusConflict, "Pull request #%d is closed and not merged.", c.Pull)
	case strings.ToLower(pull.Commit) != commit:
		err = no(http.StatusConflict, "Pull request #%d ends with commit %s by now. Look at that one.", c.Pull, pull.Commit)
	case pull.Into != into:
		err = no(http.StatusConflict, "Pull request #%d goes into the branch “%s” by now, not into “%s”. Nothing was merged. Send it back, unless it belongs there.", c.Pull, oneLine(pull.Into, 300), oneLine(into, 300))
	default:
		err = words(b.Merge(ctx, c.Pull, pull.Commit))
		merged = err == nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(l.now.busy, number)
	is := l.claim(number)
	if is == nil || !merged {
		l.now.rings.ringLocked()
		return err
	}
	who := l.byID(is.Who)
	is.State, is.Pull, is.Failed = done, c.Pull, false
	delete(l.now.later, number)
	who.tell(Step{Do: accepted, Number: number, Pull: c.Pull})
	l.sayLocked(w, who, text)
	p.recordLocked(l.Team, "project_ticket", cmp.Or(w.Agent, "operator"), "the work of %s for ticket #%d was merged in the project “%s”", is.Name, number, l.Name)
	return p.keepLedLocked(l)
}

// handedIn is a ticket at whose work the lead looks. Nothing else happens to it until it is not
// busy any more.
func (p *Projects) handedIn(w Writer, project string, number int) (*led, claim, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	l, err := p.leadsLocked(w, project)
	if err != nil {
		return nil, claim{}, err
	}
	c := l.claim(number)
	if c == nil || c.State != handed {
		return nil, claim{}, no(http.StatusConflict, "Nobody has handed in ticket #%d.", number)
	}
	if l.now.busy[number] {
		return nil, claim{}, errBusy
	}
	l.now.busy[number] = true
	return l, *c, nil
}

var errBusy = no(http.StatusConflict, "Something happens to this ticket at this moment. Try again in a minute.")

// sayLocked is a word of the lead that goes with what it did.
func (l *led) sayLocked(w Writer, to *member, text string) {
	if to == nil || strings.TrimSpace(text) == "" {
		return
	}
	m := Message{From: l.Me, To: to.Name, By: w.Agent, Person: w.Person, Text: text, At: time.Now().UTC()}
	to.put(m)
	m.Mine = true
	l.In.add(m)
}

// SendBack says what the work for a ticket still needs.
func (p *Projects) SendBack(ctx context.Context, w Writer, project string, number int, text string) error {
	if strings.TrimSpace(text) == "" || len(text) > mostText {
		return no(http.StatusBadRequest, "Say in text what is missing, with up to %d characters.", mostText)
	}
	l, c, err := p.handedIn(w, project, number)
	if err != nil {
		return err
	}
	b, err := p.o.Board(l.now.repo)
	if err == nil {
		err = b.Remark(ctx, c.Pull, text)
	}
	if err == nil {
		err = b.Move(ctx, number, board.Columns[1].Label)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(l.now.busy, number)
	is := l.claim(number)
	if is == nil || err != nil {
		l.now.rings.ringLocked()
		return words(err)
	}
	who := l.byID(is.Who)
	is.State, is.Heard, is.Reminded, is.Shown = has, time.Now().UTC(), false, false
	if who == nil {
		is.State = back
	}
	who.tell(Step{Do: sentBack, Number: number, Pull: c.Pull})
	l.sayLocked(w, who, text)
	return p.keepLedLocked(l)
}

// Release takes a ticket back from the member who has it, so that it is free again.
func (p *Projects) Release(w Writer, project string, number int, text string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	l, err := p.leadsLocked(w, project)
	if err != nil {
		return err
	}
	c := l.claim(number)
	switch {
	case c == nil || c.State == back || c.State == done:
		return no(http.StatusConflict, "No member has ticket #%d. To let them take it, use agenity.write_ticket with free.", number)
	case l.now.busy[number]:
		return errBusy
	case len(text) > mostText:
		return no(http.StatusBadRequest, "The text can have up to %d characters.", mostText)
	}
	who := l.byID(c.Who)
	c.State = back
	who.tell(Step{Do: freed, Number: number})
	l.sayLocked(w, who, text)
	return p.keepLedLocked(l)
}
