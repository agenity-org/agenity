package delivery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/texts"
)

// Whoever leads hears once in a sprint when much of it goes into work that is done again, and where. Where it is most of all, no new
// ticket begins until a ticket that builds that place anew is proven, or the person lets it go on (docs/adr/0081).
//
// Patterns: a bulkhead. The place is shut off and everything beside it goes on. Its door is an admission check: it looks at a ticket
// before anybody has begun with it, and the breaker of circle.go at one that has had red rounds. So no ticket is held by both, and
// none twice for the same reason.

// repeatsLook is how often somebody looks at that in each project.
const repeatsLook = 2 * time.Minute

// shutPlace is a file or a folder where no new ticket begins.
type shutPlace struct {
	Since time.Time `json:"since"`
	Anew  int       `json:"anew"`           // the ticket that builds it anew
	Again int64     `json:"again"`          // tokens that were used there for something that was done again,
	All   int64     `json:"all"`            // of so many
	By    []int     `json:"by"`             // the tickets of which that was
	Held  []int     `json:"held,omitempty"` // those that somebody wanted to begin since then
}

// Shut is one of them for others.
type Shut struct {
	Repo  string    `json:"-"`
	Place string    `json:"place"`
	Since time.Time `json:"since"`
	Anew  int       `json:"anew"`  // the ticket that builds it anew
	Share int       `json:"share"` // of 100 tokens there, so many went into something that was done again,
	By    []int     `json:"by"`    // at these tickets
	Lead  string    `json:"-"`     // who leads the work there, for the Desk
}

func (one *shutPlace) as(repo, place string) Shut {
	return Shut{Repo: repo, Place: place, Since: one.Since, Anew: one.Anew, Share: spot{again: one.Again, all: one.All}.share(), By: slices.Clone(one.By)}
}

// Shut are the places of a repository where nothing new begins now.
func (r *Rounds) Shut(repo string) []Shut {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := []Shut{}
	if p := r.kept.Projects[repo]; p != nil {
		for _, place := range slices.Sorted(maps.Keys(p.Shut)) {
			all = append(all, p.Shut[place].as(repo, place))
		}
	}
	return all
}

// spot is a place with what was used there.
type spot struct {
	place      string
	again, all int64
	by         []int
}

// share is that of 100. Just over a number is never said as that number.
func (s spot) share() int { return int((100*s.again + s.all - 1) / max(s.all, 1)) }

// repeats looks at the projects whose turn it is.
func (r *Rounds) repeats(ctx context.Context) {
	if r.Work == nil {
		return
	}
	for _, repo := range r.Agents.Repos() {
		key := "again " + repo
		r.mu.Lock()
		waits := time.Now().Before(r.waits[key])
		if !waits {
			r.waits[key] = time.Now().Add(repeatsLook)
		}
		r.mu.Unlock()
		if waits || ctx.Err() != nil {
			continue
		}
		if err := r.repeatsOf(ctx, repo); err != nil && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "delivery: nobody can say yet where work is done again in %s: %v\n", repo, err)
		}
	}
}

func (r *Rounds) repeatsOf(ctx context.Context, repo string) error {
	now := time.Now()
	is, err := r.Work.Repeats(ctx, repo, now)
	if err != nil {
		return err
	}
	r.mu.Lock()
	p := r.projectLocked(repo)
	main, head, told, before := p.Main, p.Heads[p.Main], p.Told, r.weighed[repo]
	over := map[string]string{}
	for place, one := range p.Shut {
		if is.Proven[one.Anew] {
			over[place] = fmt.Sprintf("ticket #%d is proven, so it is built anew", one.Anew)
		} else if is.Aside[one.Anew] {
			over[place] = fmt.Sprintf("the person has put ticket #%d aside, which was to build it anew", one.Anew)
		}
	}
	r.mu.Unlock()
	for _, place := range slices.Sorted(maps.Keys(over)) {
		if err := r.Opens(repo, place, over[place]); err != nil && !errors.Is(err, ErrOpen) {
			return err
		}
	}
	lead := r.leadIn(repo)
	tells := is.Much && !told.Equal(is.Begin) && lead != ""
	if !is.Judged || head == "" || !tells && is.Again == before {
		return nil
	}
	spots, err := r.dearest(ctx, repo, main, head, now, is.Used)
	if err != nil {
		return err
	}
	var shut []Shut
	var fault error
	for _, s := range spots {
		one, err := r.shuts(ctx, repo, s, now)
		if fault = errors.Join(fault, err); one.Anew > 0 {
			one.Lead = lead
			shut = append(shut, one)
		}
	}
	r.mu.Lock()
	if fault == nil {
		r.weighed[repo] = is.Again
	}
	if tells {
		r.projectLocked(repo).Told = is.Begin
		if err := r.keepLocked(); err != nil { // nobody would know that it was said
			tells, fault = false, errors.Join(fault, err)
		}
	}
	r.mu.Unlock()
	for _, one := range shut {
		if r.Desk != nil {
			r.Desk.Shuts(one)
		}
	}
	if lead != "" && (tells || len(shut) > 0) {
		text := ""
		if tells {
			text = r.toldAgain(repo, is.Share, spots, is.Dearest)
		}
		if err := r.Agents.Tell(lead, strings.TrimSpace(text+"\n"+r.toldShut(repo, shut))); err != nil {
			fmt.Fprintf(os.Stderr, "delivery: %s does not hear what is done again in %s: %v\n", lead, repo, err)
		}
	}
	return fault
}

// leadIn leads the work in a repository: the lead of whoever has pushed there last, or that one where nobody does.
func (r *Rounds) leadIn(repo string) string {
	agent := ""
	r.mu.Lock()
	for _, one := range r.kept.Rounds {
		if one.Repo == repo {
			agent = one.Agent
		}
	}
	r.mu.Unlock()
	if agent == "" {
		return ""
	}
	return cmp.Or(r.Agents.Lead(agent), agent)
}

// shuts shuts a place when too much was done again there, and returns that when it is new. It makes the ticket that opens it again first: a
// place is never shut without one. One ticket alone shuts nothing: that is what the breaker is for.
func (r *Rounds) shuts(ctx context.Context, repo string, s spot, now time.Time) (is Shut, err error) {
	if 100*s.again <= int64(r.Limits.Of(repo, limits.AgainStop))*s.all || len(s.by) < 2 {
		return is, nil
	}
	r.mu.Lock()
	known := slices.ContainsFunc(slices.Collect(maps.Keys(r.projectLocked(repo).Shut)), func(place string) bool { return covers(place, s.place) || covers(s.place, place) })
	r.mu.Unlock()
	if known {
		return is, nil
	}
	title, text := anewTicket(s, r.Limits.Says(repo, limits.AgainDays))
	number, err := r.Server.Ticket(ctx, repo, title, text, "task", 3)
	if number == 0 {
		return is, fmt.Errorf("the ticket that builds %s anew could not be made: %w", s.place, err)
	}
	r.Log.Event(Event{Kind: Line, Repo: repo, Ticket: number})
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.projectLocked(repo)
	if p.Shut == nil {
		p.Shut = map[string]*shutPlace{}
	}
	one := &shutPlace{Since: now, Anew: number, Again: s.again, All: s.all, By: s.by}
	p.Shut[s.place] = one
	return one.as(repo, s.place), r.keepLocked()
}

// ErrOpen: nothing holds new work up there.
var ErrOpen = errors.New("New tickets begin there already.")

// Opens lets new tickets begin at a place again. What was done again there until now does not shut it once more.
func (r *Rounds) Opens(repo, place, why string) error {
	days := r.againDays(repo)
	r.mu.Lock()
	p := r.projectLocked(repo)
	was := p.Shut[place]
	if was == nil {
		r.mu.Unlock()
		return ErrOpen
	}
	now := time.Now()
	delete(p.Shut, place)
	if p.Opened == nil {
		p.Opened = map[string]time.Time{}
	}
	maps.DeleteFunc(p.Opened, func(_ string, at time.Time) bool { return now.Sub(at) > 2*days })
	p.Opened[place] = now
	if err := r.keepLocked(); err != nil {
		p.Shut[place] = was
		delete(p.Opened, place)
		r.mu.Unlock()
		return errors.New("This could not be written to the disk, so it does not count. Say it again.")
	}
	r.mu.Unlock()
	if r.Desk != nil {
		r.Desk.Opens(repo, place, capital(why)+".")
	}
	text := fmt.Sprintf("New tickets begin at %s again: %s.", place, why)
	if len(was.Held) > 0 {
		text += " These waited for it: " + numbered(was.Held) + ". Give them out now, where they are still wanted."
	}
	if lead := r.leadIn(repo); lead != "" {
		if err := r.Agents.Tell(lead, text); err != nil {
			fmt.Fprintf(os.Stderr, "delivery: %s does not hear that new tickets begin at %s again: %v\n", lead, place, err)
		}
	}
	return nil
}

// againDays is how old work may be so that its repair belongs to it.
func (r *Rounds) againDays(repo string) time.Duration { return r.Limits.Long(repo, limits.AgainDays) }

// MayBegin says why nobody begins with a ticket now, "" when nothing speaks against it, and at which places nothing new begins, for whoever
// gives out a ticket that names none of them. text is all that the ticket says, and 0 a ticket that is not there yet.
func (r *Rounds) MayBegin(repo string, ticket int, text string) (no, hint string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.projectLocked(repo)
	if len(p.Shut) == 0 {
		return "", ""
	}
	for _, one := range p.Shut {
		if one.Anew == ticket {
			return "", ""
		}
	}
	var all []string
	named := namesIn(text)
	for _, place := range slices.Sorted(maps.Keys(p.Shut)) {
		one := p.Shut[place]
		all = append(all, fmt.Sprintf("%s (#%d)", place, one.Anew))
		if no != "" || !slices.ContainsFunc(named, func(name string) bool { return means(name, place) }) {
			continue
		}
		what := "This ticket"
		if ticket > 0 {
			what = fmt.Sprintf("Ticket #%d", ticket)
			if !slices.Contains(one.Held, ticket) {
				one.Held = append(one.Held, ticket)
				_ = r.keepLocked()
			}
		}
		no = fmt.Sprintf("%s is about %s, and nothing new begins there: %d of 100 tokens at that place went into work that was done again (%s). Ticket #%d builds it anew and goes first. "+
			"When that one is proven whoever leads hears it, and the person can let work begin there earlier, in their Inbox.", what, place, one.as(repo, place).Share, numbered(one.By), one.Anew)
	}
	return no, fmt.Sprintf("Nothing new begins at %s before it is built anew. If this ticket changes something there, take it back and let it wait.", inOneLine(all))
}

// ─── where it is ─────────────────────────────────────────────────

// dearest are the places where the most tokens went into something that was done again, the dearest first. What a ticket has used counts
// at the files that it changed, by their lines; tests, texts and what a program writes only where it changed nothing else. A place is
// the folder, or the file where it is only one of them.
func (r *Rounds) dearest(ctx context.Context, repo, main, head string, now time.Time, used func(from time.Time) map[int]ledger.UsedAt) ([]spot, error) {
	since := now.Add(-r.againDays(repo))
	files, err := r.filesOf(ctx, repo, main, head, since)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	opened := maps.Clone(r.projectLocked(repo).Opened)
	r.mu.Unlock()
	known := map[time.Time]map[int]ledger.UsedAt{}
	usedAt := func(file string, ticket int) ledger.UsedAt {
		from := since
		for place, at := range opened {
			if covers(place, file) && at.After(from) {
				from = at
			}
		}
		if known[from] == nil {
			known[from] = used(from)
		}
		return known[from][ticket]
	}
	single, folders, red := map[string]*spot{}, map[string]*spot{}, map[string][]string{} // the last one: the files of a folder with something done again
	adds := func(to map[string]*spot, place string, ticket int, again, all int64) {
		s := to[place]
		if s == nil {
			s = &spot{place: place}
			to[place] = s
		}
		s.again, s.all = s.again+again, s.all+all
		if again > 0 && !slices.Contains(s.by, ticket) {
			s.by = append(s.by, ticket)
		}
	}
	for _, ticket := range slices.Sorted(maps.Keys(files)) {
		lines := int64(0)
		for _, n := range files[ticket] {
			lines += n
		}
		for _, file := range slices.Sorted(maps.Keys(files[ticket])) {
			is, n, folder := usedAt(file, ticket), files[ticket][file], path.Dir(file)
			again, all := is.Again*n/lines, is.All*n/lines
			if adds(single, file, ticket, again, all); folder != "." {
				adds(folders, folder, ticket, again, all)
			}
			if again > 0 && !slices.Contains(red[folder], file) {
				red[folder] = append(red[folder], file)
			}
		}
	}
	var spots []spot
	for folder, of := range red {
		if folder == "." || len(of) == 1 {
			for _, file := range of {
				spots = append(spots, *single[file])
			}
			continue
		}
		spots = append(spots, *folders[folder])
	}
	slices.SortFunc(spots, func(a, b spot) int { return cmp.Or(cmp.Compare(b.again, a.again), cmp.Compare(a.place, b.place)) })
	return spots[:min(len(spots), r.Limits.Of(repo, limits.AgainPlaces))], nil
}

// filesOf are the files that each ticket has changed since then, with how many lines: what has come to the main branch, and the newest
// push of each one that has not.
func (r *Rounds) filesOf(ctx context.Context, repo, main, head string, since time.Time) (map[int]map[string]int64, error) {
	ctx, end := context.WithTimeout(ctx, gitTakes)
	defer end()
	mirror := r.mirrorOf(repo)
	if !r.is(ctx, mirror, head) {
		if err := r.fetch(ctx, mirror, &Round{Repo: repo, Branch: main, Commit: head}, main); err != nil {
			return nil, err
		}
	}
	known, err := r.Work.Worked(ctx, repo)
	if err != nil {
		return nil, err
	}
	made, err := r.madeFor(ctx, mirror, repo, head, since.Add(-r.againDays(repo)), known)
	if err != nil {
		return nil, err
	}
	all := map[int]map[string]int64{}
	counts := func(ticket int, said string) {
		if all[ticket] == nil {
			all[ticket] = map[string]int64{}
		}
		for line := range strings.Lines(said) {
			if f := strings.SplitN(strings.TrimRight(line, "\n"), "\t", 3); len(f) == 3 && !strings.HasPrefix(f[2], `"`) { // what git writes in quotes has a name that no ticket names
				more, _ := strconv.ParseInt(f[0], 10, 64) // "-" for what is no text
				less, _ := strconv.ParseInt(f[1], 10, 64)
				all[ticket][f[2]] += max(more+less, 1)
			}
		}
	}
	const each = "commit "
	said, err := r.git(ctx, mirror, "-c", "core.quotePath=false", "log", "-n", "5000", "--since="+since.Format(time.RFC3339), "--no-merges", "--no-renames", "--numstat", "--format="+each+"%H", head)
	if err != nil {
		return nil, err
	}
	for one := range strings.SplitSeq("\n"+said, "\n"+each) {
		commit, rest, _ := strings.Cut(one, "\n")
		if c := made[strings.TrimSpace(commit)]; c != nil && len(c.tickets) > 0 {
			counts(c.tickets[0], rest)
		}
	}
	newest := map[int]string{}
	r.mu.Lock()
	for _, one := range r.kept.Rounds {
		if n := one.Ticket(); one.Repo == repo && n > 0 && !one.ForStep && one.Asked.After(since) {
			newest[n] = one.Commit
		}
	}
	r.mu.Unlock()
	for n, commit := range newest {
		if made[commit] == nil && r.is(ctx, mirror, commit) {
			if said, err := r.git(ctx, mirror, "-c", "core.quotePath=false", "diff", "--no-renames", "--numstat", head+"..."+commit, "--"); err == nil { // not when it has nothing to do with the main branch
				counts(n, said)
			}
		}
	}
	for n, files := range all {
		aside := func(name string, _ int64) bool {
			return nobodyWrites.MatchString(name) || prose.MatchString(name) || r.kits(repo).IsTest(name)
		}
		own := maps.Clone(files)
		if maps.DeleteFunc(own, aside); len(own) > 0 {
			all[n] = own
		}
		if len(all[n]) == 0 {
			delete(all, n)
		}
	}
	return all, nil
}

// covers says whether a file or folder is a place, or lies in it.
func covers(place, name string) bool { return name == place || strings.HasPrefix(name, place+"/") }

// means says whether a name in a text means a place or something in it, also where the text begins in the middle of its path.
func means(name, place string) bool {
	if covers(place, name) {
		return true
	}
	for ; strings.Contains(name, "/"); name = path.Dir(name) {
		if strings.HasSuffix(place, "/"+name) {
			return true
		}
	}
	return false
}

// named is what a text can mean by a file or a folder.
var named = regexp.MustCompile(`[\pL\pN_.@+/-]+`)

// namesIn are those of a text. A single word is none: “web” can be anything, and “web/” or “web/app.js” is a place.
func namesIn(text string) (all []string) {
	for _, name := range named.FindAllString(text, -1) {
		name = strings.TrimRight(strings.TrimPrefix(name, "./"), ".-")
		if strings.ContainsAny(name, "/.") && strings.Trim(name, "/") != "" {
			all = append(all, strings.Trim(name, "/"))
		}
	}
	return all
}

// ─── words ───────────────────────────────────────────────────────

func numbered(tickets []int) string {
	var all []string
	for _, n := range tickets {
		all = append(all, "#"+strconv.Itoa(n))
	}
	return inOneLine(all)
}

// toldAgain is what the lead hears once in a sprint. dearest are the tickets, for where nobody knows the places.
func (r *Rounds) toldAgain(repo string, share int, spots []spot, dearest []ledger.Anew) string {
	where := "The dearest tickets:"
	if len(spots) > 0 {
		where = fmt.Sprintf("Most of that in the last %s was here:", r.Limits.Says(repo, limits.AgainDays))
		for _, s := range spots {
			where += fmt.Sprintf("\n- %s: %s tokens, %d of 100 there, at %s", s.place, inShort(s.again), s.share(), numbered(s.by))
		}
	} else {
		for _, a := range dearest[:min(len(dearest), r.Limits.Of(repo, limits.AgainPlaces))] {
			where += fmt.Sprintf("\n- #%d: %s tokens", a.Ticket, inShort(a.Cost()))
		}
	}
	return r.Texts.Of(repo, texts.Again, map[string]string{"share": strconv.Itoa(share), "where": where})
}

// toldShut is what it hears of the places where nothing new begins from now on.
func (r *Rounds) toldShut(repo string, all []Shut) string {
	text := ""
	for _, s := range all {
		text += "\n" + r.Texts.Of(repo, texts.Shut, map[string]string{"place": s.Place, "share": strconv.Itoa(s.Share), "tickets": numbered(s.By), "anew": strconv.Itoa(s.Anew)})
	}
	return text
}

// anewTicket is the ticket that builds a place anew. What the place is called others have chosen, so it stands as code in the text.
func anewTicket(s spot, days string) (title, text string) {
	return cutAt(seen("Build "+s.place+" anew"), 120), fmt.Sprintf("**Why:** %d of 100 tokens that were used at `%s` in the last %s went into work that was done again: %s. One more repair there is not worth it. Until this ticket is proven, no new one begins there.\n\n"+
		"**What:** Read what came back in these tickets, and find what they have in common. Build this place so that it cannot come back: one piece after the other, each with its own push, and with a test for each case that came back. What people use stays as it is.\n\n"+
		"**Proven when:** each case that came back in %s works where people use it, a check holds each of them, and the old way is gone.\n",
		s.share(), code(shown(s.place)), days, numbered(s.by), numbered(s.by))
}

// inShort is a number of tokens as somebody says it: 3.2 million, 850 thousand.
func inShort(n int64) string {
	switch {
	case n >= 999_500:
		return strings.TrimSuffix(strconv.FormatFloat(float64(n)/1e6, 'f', 1, 64), ".0") + " million"
	case n >= 1000:
		return strconv.FormatInt((n+500)/1000, 10) + " thousand"
	}
	return strconv.FormatInt(n, 10)
}
