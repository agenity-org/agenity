package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/quality"
	"github.com/agenity-org/agenity/internal/safety"
)

// The main branch of a project is looked through too: when it has moved, and once a day, because news comes about a library that nobody has
// touched. That holds up nobody's change. It is counted in the log, and what is bad becomes a ticket, one for each library, each file
// with secrets and each rule. It happens when no round waits, and gives way to one. docs/adr/0046-each-change-is-looked-through.md.

// watched is how the main branch was when somebody looked at it last.
type watched struct {
	Commit string    `json:"commit"`
	Files  string    `json:"files"` // git's name of all its files together
	At     time.Time `json:"at"`
	Rules  string    `json:"rules"`         // of the search
	Stood  bool      `json:"stood"`         // a round had been green by then, so there were tickets
	More   bool      `json:"more"`          // not all older commits were looked at yet
	Fails  int       `json:"fails"`         // in a row
	Gaps   int       `json:"gaps"`          // in a row that could not look for all, or not with the data of today
	Seen   string    `json:"day,omitempty"` // of the data
}

// watchAgain is how soon somebody looks at a main branch again when it did not work.
const watchAgain = 15 * time.Minute

func searchRules() string {
	return quality.Version + " " + safety.RulesVersion() + " " + safety.VersionOf(safety.Libraries) + " " + safety.VersionOf(safety.Leaks) + " " + safety.VersionOf(safety.Code)
}

// dueWatch says whether the main branch of a project has to be looked at. One that has not moved is after so long.
func (p *project) dueWatch(now time.Time, watches time.Duration) bool {
	head := p.Heads[p.Main]
	if !p.Seen || p.Main == "" || head == "" {
		return false
	}
	w := p.Watched
	switch {
	case w == nil:
		return true
	case w.Fails > 0:
		return now.Sub(w.At) > watchAgain<<min(w.Fails-1, 6)
	case w.Commit != head, w.Rules != searchRules(), w.More, p.Stands && !w.Stood:
		return true
	case w.Gaps > 0:
		return now.Sub(w.At) > watchAgain<<min(w.Gaps-1, 6) // each look stands in the log
	}
	return now.Sub(w.At) > watches
}

// nextWatch returns what looks at the main branch of a project, nil when there is nothing to do. The caller holds nothing.
func (r *Rounds) nextWatch(ctx context.Context) (run func()) {
	if r.Safety == nil || r.off(r.now(ctx)) != "" { // without walls nothing runs here
		return nil
	}
	repos := r.Agents.Repos()
	r.mu.Lock()
	at := slices.IndexFunc(repos, func(repo string) bool {
		return r.projectLocked(repo).dueWatch(time.Now(), r.Limits.Long(repo, limits.MainAgain))
	})
	if at < 0 || len(r.stock)+len(r.running) > 0 {
		r.mu.Unlock()
		return nil
	}
	repo := repos[at]
	p := *r.projectLocked(repo)
	p.Heads = maps.Clone(p.Heads)
	own, stop := context.WithCancelCause(ctx)
	r.stock[watchOf+repo] = stop
	r.mu.Unlock()
	return func() {
		defer stop(nil)
		is, err := r.watch(own, repo, p)
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.stock, watchOf+repo)
		if own.Err() != nil { // a round has gone first, or Agenity ends
			return
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "delivery: the main branch of %s could not be looked at: %v\n", repo, err)
			is = watched{Commit: p.Heads[p.Main], Fails: 1}
			if p.Watched != nil {
				is.Fails += p.Watched.Fails
			}
		}
		is.At, is.Rules = time.Now(), searchRules()
		r.projectLocked(repo).Watched = &is
		_ = r.keepLocked()
	}
}

// watchOf stands before the repository in Rounds.stock: a search gives way as the making of a stock does.
const watchOf = "watch "

// watch looks at the main branch of a project.
func (r *Rounds) watch(ctx context.Context, repo string, p project) (is watched, err error) {
	job := &Round{ID: "watch", Repo: repo, Branch: p.Main, Commit: p.Heads[p.Main]}
	mirror := r.mirrorOf(repo)
	own := filepath.Join(r.folderOf(repo), atWork+job.ID)
	sweep(own)
	defer sweep(own)
	if err := os.MkdirAll(own, 0o700); err != nil {
		return is, err
	}
	if !r.is(ctx, mirror, job.Commit) {
		if err := r.fetch(ctx, mirror, job, p.Main); err != nil {
			return is, err
		}
		if !r.is(ctx, mirror, job.Commit) { // it has moved again
			return is, errors.New("it has another commit by now")
		}
	}
	files, err := r.git(ctx, mirror, "rev-parse", job.Commit+"^{tree}")
	if err != nil {
		return is, err
	}
	files = strings.TrimSpace(files)
	ask := safety.Ask{Repo: r.repoIn(mirror), Tree: job.Commit, History: true, Fresh: true, Memory: r.memoryOf(repo), Jobs: 2}
	if p.Watched != nil && r.is(ctx, mirror, p.Watched.Commit) {
		ask.Base = p.Watched.Commit
	}
	look, err := r.Safety.Prepare(ctx, ask, own)
	if err != nil {
		return is, err
	}
	if !look.Idle() {
		if err := r.lookFor(ctx, job, look, own); err != nil {
			return is, err
		}
	}
	result := look.Judge()
	if ctx.Err() != nil {
		return is, context.Cause(ctx)
	}
	is = watched{Commit: job.Commit, Files: files, Stood: p.Stands, More: !result.WholeHistory, Seen: result.Day}
	gaps := result.Older
	for program, why := range result.Gaps {
		if why == safety.Nothing {
			continue
		}
		gaps = true
		if err := result.Errs[program]; err != nil {
			fmt.Fprintf(os.Stderr, "delivery: nobody has looked for %s in %s: %v\n", looksFor[program], repo, err)
		}
	}
	if gaps {
		is.Gaps = 1
		if p.Watched != nil {
			is.Gaps += p.Watched.Gaps
		}
	}
	r.mu.Lock()
	for _, program := range []string{safety.Libraries, safety.Leaks, safety.Code} {
		if result.Gaps[program] == "" {
			job.searched = append(job.searched, program)
		}
	}
	r.searchedLocked(repo, job.searched)
	r.mu.Unlock()
	if is.More { // the next piece of the history comes at once, and then all of it is told
		return is, nil
	}
	r.Log.Event(Event{Kind: Measured, Repo: repo, Measures: append(securityOf(result, job.Commit, "", true), r.ofMain(ctx, r.repoIn(mirror), p, job.Commit, files)...)})
	if p.Stands { // Agenity checks what is pushed there, so its Board is one that Agenity may write to
		r.tickets(ctx, repo, job.Commit, &result)
	}
	return is, r.keepFound(repo, Found{Commit: job.Commit, At: time.Now(), Day: result.Day, Gaps: result.Gaps, Findings: result.Findings})
}

// lookFor runs the programs of a search that belongs to no round: in a box without a file of the project's own work, or beside Agenity.
func (r *Rounds) lookFor(ctx context.Context, job *Round, look *safety.Job, own string) error {
	where := r.findPlace(ctx)
	if why := where.room(0); why.words != "" {
		return why
	}
	ctx, end := context.WithTimeoutCause(ctx, 2*safeTakes+2*cmp.Or(r.Safety.Patience, 2*time.Minute), errLimit)
	defer end()
	if where.Place != InBox {
		look.Look(ctx, besideUs{r, own})
		return nil
	}
	if err := r.sweeps(ctx, where.site); err != nil {
		return err
	}
	c, err := r.boxes.open(ctx, where.site, job.ID, where, nil, &ends{to: discard{}}, func(waitsFor) {})
	if err != nil {
		return err
	}
	defer c.close()
	free, err := c.asks(ctx, nil, boxFree)
	if err != nil {
		return err
	}
	if bytes, err := strconv.ParseInt(free, 10, 64); err != nil {
		return err
	} else if err := c.reserves(int(bytes >> 20)); err != nil {
		return err
	}
	if c.processor, err = c.asks(ctx, nil, boxKind); err != nil {
		return err
	}
	look.Look(ctx, inContainerOf{c})
	return nil
}

type discard struct{}

func (discard) Write(b []byte) (int, error) { return len(b), nil }

func (r *Rounds) searchedLocked(repo string, programs []string) {
	for _, program := range programs {
		p := r.projectLocked(repo)
		if p.Searched == nil {
			p.Searched = map[string]string{}
		}
		p.Searched[program] = safety.VersionOf(program)
	}
}

// ─── what was found ──────────────────────────────────────────────

// Found is what the last look at the main branch of a project has found.
type Found struct {
	Commit string    `json:"commit"`
	At     time.Time `json:"at"`
	Day    string    `json:"day,omitempty"` // of what was known of libraries
	// Gaps say what nobody has looked for, and why: by the program, with the words of ledger.Whys.
	Gaps map[string]string `json:"gaps,omitempty"`
	// Findings are all of them, the worst first. No secret is in them. Those with Until are set aside, and Ticket is the one that Agenity has
	// made for it.
	Findings []safety.Finding `json:"findings"`
}

func (r *Rounds) foundFile(repo string) string { return filepath.Join(r.folderOf(repo), "found.json") }

// Found is what was found in the main branch of a project, false when nobody has looked yet.
func (r *Rounds) Found(repo string) (is Found, there bool) {
	text, err := os.ReadFile(r.foundFile(repo))
	return is, err == nil && json.Unmarshal(text, &is) == nil
}

func (r *Rounds) keepFound(repo string, is Found) error {
	if is.Findings == nil {
		is.Findings = []safety.Finding{}
	}
	text, err := json.Marshal(is)
	if err == nil {
		if err = os.WriteFile(r.foundFile(repo)+".tmp", text, 0o600); err == nil {
			err = os.Rename(r.foundFile(repo)+".tmp", r.foundFile(repo))
		}
	}
	return err
}

// ─── a ticket for what is old ────────────────────────────────────

// knownTicket is one that Agenity has made for something that is not safe.
type knownTicket struct {
	Number int      `json:"number"`
	Rules  []string `json:"rules"`          // what is known by now, see Finding.Rule
	Gone   string   `json:"gone,omitempty"` // it was gone at this commit
	Past   bool     `json:"past,omitempty"` // the files have the secret no more, and older commits have it
}

// about is what a finding has its ticket for, "" for one that is only counted.
func about(f safety.Finding) string {
	switch {
	case f.Until != "":
		return ""
	case f.Kind == safety.Library && f.Level != safety.Low:
		return f.Kind + " " + strings.ToLower(f.Library)
	case f.Kind == safety.Secret:
		return f.Kind + " " + f.File
	case f.Kind == safety.Insecure && f.Level == safety.High:
		return f.Kind + " " + f.Rule
	}
	return ""
}

// tickets makes one for each thing that is bad enough and has none, and says at the others what has changed. It puts their numbers into
// the findings.
func (r *Rounds) tickets(ctx context.Context, repo, commit string, result *safety.Result) {
	r.mu.Lock()
	known := map[string]knownTicket{}
	for key, one := range r.projectLocked(repo).Unsafe {
		known[key] = *one
	}
	r.mu.Unlock()
	keep := func(key string, one knownTicket) {
		known[key] = one
		r.mu.Lock()
		defer r.mu.Unlock()
		p := r.projectLocked(repo)
		if p.Unsafe == nil {
			p.Unsafe = map[string]*knownTicket{}
		}
		p.Unsafe[key] = &one
		_ = r.keepLocked()
	}
	comment := func(number int, text string) bool {
		if err := r.Server.Comment(ctx, repo, number, text); err != nil {
			fmt.Fprintf(os.Stderr, "delivery: ticket #%d does not say what has changed: %v\n", number, err)
			return false
		}
		return true
	}
	groups, order := map[string][]safety.Finding{}, []string{} // the worst first, as the findings are
	for _, f := range result.Findings {
		if key := about(f); key != "" {
			if groups[key] == nil {
				order = append(order, key)
			}
			groups[key] = append(groups[key], f)
		}
	}
	// First what is gone: it makes room.
	open, most := 0, r.Limits.Of(repo, limits.MainOpen)
	for _, key := range slices.Sorted(maps.Keys(known)) {
		one, kind := known[key], key[:strings.IndexByte(key, ' ')]
		program := map[string]string{safety.Library: safety.Libraries, safety.Secret: safety.Leaks, safety.Insecure: safety.Code}[kind]
		if groups[key] != nil || one.Gone != "" || result.Gaps[program] != "" && result.Gaps[program] != safety.Nothing {
			if one.Gone == "" {
				open++
			}
			continue
		}
		aside := ""
		for _, f := range result.Findings {
			if f.Until != "" && slices.Contains(one.Rules, f.Rule) && (kind != safety.Library || strings.EqualFold(kind+" "+f.Library, key)) {
				aside = f.Until
			}
		}
		text := fmt.Sprintf("**Agenity: gone.** The main branch at %s does not have it any more. Whoever looks after this ticket can close it.", commit)
		if aside != "" {
			text = fmt.Sprintf("**Agenity: set aside.** A line in `%s` sets it aside until %s. After that day it counts again.", safety.AsideFile, aside)
		}
		if comment(one.Number, text) {
			one.Gone = commit
			keep(key, one)
		}
	}
	var made []int
	for _, key := range order {
		all := groups[key]
		var rules []string
		for _, f := range all {
			rules = append(rules, f.Rule)
		}
		slices.Sort(rules)
		rules = slices.Compact(rules)
		one, there := known[key]
		switch news := slices.DeleteFunc(slices.Clone(rules), func(rule string) bool { return slices.Contains(one.Rules, rule) }); {
		case there && one.Gone != "":
			if comment(one.Number, fmt.Sprintf("**Agenity: it is there again,** in the main branch at %s.\n\n%s", commit, listed(all))) {
				one.Gone, one.Rules = "", rules
				open++
				keep(key, one)
			}
		case there && len(news) > 0 && all[0].Kind == safety.Library:
			if comment(one.Number, "**Agenity: more is known of it now.**\n\n"+listed(slices.DeleteFunc(slices.Clone(all), func(f safety.Finding) bool { return !slices.Contains(news, f.Rule) }))) {
				one.Rules = append(one.Rules, news...)
				keep(key, one)
			}
		case there && !one.Past && past(all):
			if comment(one.Number, fmt.Sprintf("**Agenity: out of the files.** The main branch at %s does not have it any more, and an older commit has it still, for whoever reads the repository. "+
				"Once the old one is worth nothing where it comes from, a line sets it aside, in `%s`:\n\n```\n%s<why>\n```\n", commit, safety.AsideFile, strings.ReplaceAll(shown(all[0].AsideFor(time.Now())), "`", "'"))) {
				one.Past = true
				keep(key, one)
			}
		case !there && open < most:
			title, text, points := ticketFor(all)
			number, err := r.Server.Ticket(ctx, repo, title, text, ledger.TypeSecurity, points)
			if err != nil {
				fmt.Fprintf(os.Stderr, "delivery: a ticket for something that is not safe: %v\n", err)
			}
			if number == 0 { // the server does not answer; the next look tries it again
				return
			}
			r.Log.Event(Event{Kind: Line, Repo: repo, Ticket: number})
			one, there = knownTicket{Number: number, Rules: rules, Past: past(all)}, true
			keep(key, one)
			made = append(made, number)
			open++
		}
		if !there {
			continue
		}
		for i := range result.Findings {
			if about(result.Findings[i]) == key {
				result.Findings[i].Ticket = one.Number
			}
		}
	}
	r.saysTickets(repo, made)
}

// past says that all of them stand in older commits alone.
func past(all []safety.Finding) bool {
	return !slices.ContainsFunc(all, func(f safety.Finding) bool { return f.Commit == "" })
}

// saysTickets tells the lead once of new tickets, so that somebody plans them.
func (r *Rounds) saysTickets(repo string, made []int) {
	if len(made) == 0 {
		return
	}
	agent := ""
	r.mu.Lock()
	for _, one := range r.kept.Rounds {
		if one.Repo == repo {
			agent = one.Agent
		}
	}
	r.mu.Unlock()
	lead := cmp.Or(r.Agents.Lead(agent), agent)
	if lead == "" {
		return
	}
	var names []string
	for _, number := range made {
		names = append(names, "#"+strconv.Itoa(number))
	}
	text := fmt.Sprintf("Agenity has looked through the main branch of %s and made %s of the type security for what is not safe there: %s. It was there before the last change, so nobody's push is held up for it. "+
		"Plan them with the rest of the work, the first one first. You hear of these once.", repo, map[bool]string{true: "a ticket", false: strconv.Itoa(len(made)) + " tickets"}[len(made) == 1], inOneLine(names))
	if err := r.Agents.Tell(lead, text); err != nil {
		fmt.Fprintf(os.Stderr, "delivery: nobody hears of the tickets %s: %v\n", inOneLine(names), err)
	}
}

// listed are the findings of a ticket. What a file or a library is called others have chosen, so it stands as code there.
func listed(all []safety.Finding) string {
	const most = 20
	var text strings.Builder
	for i, f := range all {
		if i == most {
			_, _ = fmt.Fprintf(&text, "- and %d more\n", len(all)-most)
			break
		}
		_, _ = fmt.Fprintf(&text, "- `%s` (%s): `%s`\n", code(shown(f.At())), f.Level, code(shown(f.Words)))
	}
	return text.String()
}

// ticketFor is the ticket for findings that belong together, the worst one first.
func ticketFor(all []safety.Finding) (title, text string, points int) {
	f := all[0]
	var what, repair, proven string
	switch f.Kind {
	case safety.Library:
		repair = "There is no version without it yet. Look whether the project can do without this library, or set it aside with a reason, see below."
		fixed := safety.Newest(all)
		if fixed != "" {
			repair = fmt.Sprintf("Take `%s` %s or newer, and run the check.", code(f.Library), code(fixed))
		} else if f.Evil() {
			repair = f.Repair
		}
		title, points = fmt.Sprintf("%s has %s", f.Library, amount(len(all), "a known vulnerability", "known vulnerabilities")), 1
		what, proven = fmt.Sprintf("The project uses `%s` in the version %s.", code(f.Library), code(f.Version)), "Agenity finds none of these in the main branch any more, and the check of the project is green."
	case safety.Secret:
		title, points = fmt.Sprintf("Take %s out of %s", amount(len(all), "a secret", "secrets"), f.File), 2
		what, repair = "Whoever can read the repository can read it. The secret itself stands nowhere in this ticket.", f.Repair
		proven = "Agenity finds none in this file any more, and the old one is worth nothing where it comes from."
		if f.Commit != "" {
			title = fmt.Sprintf("A secret stands in an older commit of %s", f.File)
			repair = "Make a new one where it comes from, so that this one is worth nothing any more. Then set it aside, see below: it stays in the history."
			proven = "the old one is worth nothing any more, and a line in `" + safety.AsideFile + "` says so."
		}
	default:
		title, points = fmt.Sprintf("Insecure code in %s: %s", amount(len(all), "one place", "places"), strings.TrimSuffix(f.Words, ".")), 3
		what, repair, proven = f.Words, f.Repair, "Agenity finds none of these places in the main branch any more, and a test shows that the value of a stranger does no harm there."
	}
	return cutAt(seen(title), 120), fmt.Sprintf(`**Why:** Agenity has looked through the main branch and found something that is not safe. It was there before anybody's last change, so it holds up nobody. %s

**What it found:**

%s
**What repairs it:** %s

**Proven when:** %s

**If it is wrong,** or nobody can reach it: put a line into `+"`%s`"+`, in a change of its own, with a day and the reason. Somebody else says yes to that change:

`+"```"+`
%s<why>
`+"```"+`
`, what, listed(all), repair, proven, safety.AsideFile, strings.ReplaceAll(shown(f.AsideFor(time.Now())), "`", "'")), points
}

// amount is "one of them" or "7 of them".
func amount(n int, one, more string) string {
	if n == 1 {
		return one
	}
	return strconv.Itoa(n) + " " + more
}
