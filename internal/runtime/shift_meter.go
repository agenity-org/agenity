package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// How full the subscriptions are.
//
// Claude Code gives its status line, after each answer, what the service said about the limits
// of the plan. Agenity has a status line of its own there, which notes these four numbers,
// and what the conversation is worth in dollars, and nothing else. It asks nobody and opens no sign-in. The note is a link that leads nowhere, as
// the one of the conversation (notesTalk), so nobody has to open a file of an agent.
//
// All agents of a subscription read the same meter, so the newest note counts. An agent can
// write anything there. The worst that comes of it is a hand-over too early or too late.

// meter is what is known of a subscription.
type meter struct {
	Five quota `json:"five"` // the five hours
	Week quota `json:"week"`
}

func (m meter) quotas() []quota { return []quota{m.Five, m.Week} }

// used is the fuller one of the two, and when that one is fresh again.
func (m meter) used(now time.Time) (percent float64, reset time.Time, known bool) {
	for _, q := range m.quotas() {
		if used, is := q.used(now); is && (!known || used > percent) {
			percent, reset, known = used, q.Reset, true
		}
	}
	return percent, reset, known
}

// useNote is the note of one start of d, as the agent sees it: the folder, the name of the
// link in it, and what the link begins with.
type useNote struct{ dir, name, start string }

const useEnds = ".use"

func (r *Runtime) useNoteOf(d *desired, t talk, home string) useNote {
	_, dir, err := r.talkNotes(home)
	if err != nil {
		return useNote{}
	}
	return useNote{dir, d.id + useEnds, t.start}
}

// quoted is s as one word of a shell.
func quoted(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// command reads what Claude Code tells its status line, notes the limits, and shows what the
// person's own status line shows, which gets the same to read.
func (n useNote) command(theirs string) string {
	const number = `sed -n 's/.*"%s":\([0-9][0-9.]*\).*/\1/p'`
	part := func(name string) string {
		return `w=$(printf %s "$in" | tr -d ' \t\r\n' | sed -n 's/.*"` + name + `":{\([^{}]*\)}.*/\1/p'); ` +
			`note="$note,$(printf '%s\n' "$w" | ` + fmt.Sprintf(number, "used_percentage") + `),$(printf '%s\n' "$w" | ` + fmt.Sprintf(number, "resets_at") + `)"; `
	}
	note := `in=$(cat); note=$(date +%s); ` + part("five_hour") + part("seven_day") +
		`note="$note,$(printf %s "$in" | tr -d ' \t\r\n' | sed -n 's/.*"total_cost_usd":\([0-9][0-9.eE+-]*\).*/\1/p')"; ` +
		`case "$note" in *[0-9],,,,,) ;; *) umask 022; mkdir -p ` + quoted(n.dir) + ` && ln -sfn ` + n.start + `/"$note" ` + quoted(filepath.Join(n.dir, n.name)) + ` ;; esac 2>/dev/null`
	if theirs == "" {
		return note + "; exit 0"
	}
	return note + `; printf %s "$in" | sh -c ` + quoted(theirs)
}

// statusLine is the status line of an agent: what the person or the repository has, with the
// note in front. given are the settings that the agent gets as an argument, and personal is
// the folder with the person's. Claude Code takes the first that it finds, in this order.
func (r *Runtime) statusLine(spec SpawnSpec, given map[string]any, personal string) map[string]any {
	line, found := given["statusLine"].(map[string]any)
	at := begins(spec.folder, spec.Cwd)
	files := []string{filepath.Join(personal, "settings.json")}
	if spec.folder.real != "" {
		top := r.repositoryOf(at)
		if !r.sharedHome() && !inside(top, spec.folder.real) { // a container shows no more
			top = spec.folder.real
		}
		files = append([]string{filepath.Join(top, ".claude", "settings.local.json"), filepath.Join(at, ".claude", "settings.local.json"), filepath.Join(at, ".claude", "settings.json")}, files...)
	}
	for _, file := range files {
		if found {
			break
		}
		if set, _, err := r.readSettings(file); err == nil {
			line, found = set["statusLine"].(map[string]any)
		}
	}
	own := maps.Clone(line)
	if own == nil {
		own = map[string]any{}
	}
	theirs, _ := own["command"].(string)
	own["type"], own["command"] = "command", spec.use.command(theirs)
	return own
}

// readUse reads a note: when it was written, and for each of the two limits how full it is and
// when it is fresh again. One that is not there has no time.
func readUse(text string, now time.Time) (at time.Time, five, week reading, resets [2]time.Time, ok bool) {
	parts := strings.Split(text, ",")
	if len(parts) != 5 && len(parts) != 6 { // up to 0.25 without the worth, see readWorth
		return
	}
	seconds, err := strconv.ParseInt(parts[0], 10, 64)
	if at = time.Unix(seconds, 0); err != nil || at.After(now.Add(time.Minute)) {
		return
	}
	for i, one := range []*reading{&five, &week} {
		used, err := strconv.ParseFloat(parts[1+2*i], 64)
		reset, err2 := strconv.ParseInt(parts[2+2*i], 10, 64)
		until := time.Unix(reset, 0)
		if err != nil || err2 != nil || used < 0 || until.After(at.Add(latestLimit)) {
			continue
		}
		*one, resets[i], ok = reading{At: at, Used: min(used, 100)}, until, true
	}
	return
}

// readMeters takes over what the agents noted since the last time, and that a service refused
// one of them until a time. It says which agents work on which subscription, as IDs.
func (r *Runtime) readMeters(now time.Time, halts map[*SessionInfo]*Halt) (on map[string][]string) {
	type agent struct{ id, account, home, start string }
	on = map[string][]string{}
	var all []agent
	r.mu.Lock()
	for _, d := range r.desired {
		if d.state != stateRuns || d.spec.ClaudeAccount == "" {
			continue
		}
		if register.IsClaude(d.spec.AgentSlug) { // of the others the maker says it, see plans.go
			all = append(all, agent{d.id, d.spec.ClaudeAccount, d.home, d.start})
		}
		if r.worksLocked(d, now) {
			on[d.spec.ClaudeAccount] = append(on[d.spec.ClaudeAccount], d.id)
		}
	}
	r.mu.Unlock()
	type report struct {
		account    string
		at         time.Time
		five, week reading
		resets     [2]time.Time
	}
	var reports []report
	worth := map[string]float64{}
	for _, a := range all {
		dir, _, err := r.talkNotes(agentHome(a.home, r.stateDir))
		if err != nil {
			continue
		}
		to, err := r.follow(filepath.Join(dir, a.id+useEnds))
		if err != nil || a.start == "" || filepath.Base(filepath.Dir(to)) != a.start {
			continue
		}
		if usd, known := readWorth(filepath.Base(to)); known {
			worth[a.id] = usd
		}
		if at, five, week, resets, ok := readUse(filepath.Base(to), now); ok {
			reports = append(reports, report{a.account, at, five, week, resets})
		}
	}
	slices.SortFunc(reports, func(a, b report) int { return a.at.Compare(b.at) })

	r.mu.Lock()
	defer r.mu.Unlock()
	for id, usd := range worth {
		if d := r.desired[id]; d != nil {
			r.worthLocked(d, usd)
		}
	}
	for _, one := range reports {
		m := r.shifts.meterOf(one.account)
		for i, q := range []*quota{&m.Five, &m.Week} {
			if reset := one.resets[i]; !reset.IsZero() {
				q.add(one.at, []reading{one.five, one.week}[i].Used, reset, len(on[one.account]), r.shifts.rules.Look)
			}
		}
	}
	for info, h := range halts {
		if h.Kind != HaltLimit || info.ClaudeAccount == "" || !h.Until.After(now) {
			continue
		}
		m := r.shifts.meterOf(info.ClaudeAccount)
		q := &m.Five
		if h.Until.Sub(h.at) > 5*time.Hour {
			q = &m.Week
		}
		q.add(now, 100, *h.Until, len(on[info.ClaudeAccount]), r.shifts.rules.Look)
	}
	return on
}

// idleFor is how long an agent may print nothing and still count as one that works. Whoever
// waits for longer uses nothing up, and to ask it for a note would cost its whole
// conversation once more.
const idleFor = 30 * time.Minute

func (r *Runtime) worksLocked(d *desired, now time.Time) bool {
	return d.led == "" && (d.rests != nil || d.shift != nil || r.quietLocked(d, now) < idleFor)
}

// quietLocked is how long an agent that runs has printed nothing.
func (r *Runtime) quietLocked(d *desired, now time.Time) time.Duration {
	act := r.activity[r.byName[d.spec.Name]]
	if act == nil {
		return 0
	}
	act.mu.Lock()
	defer act.mu.Unlock()
	last := act.last
	if last.IsZero() {
		last = act.created
	}
	return now.Sub(last)
}

// Subscription is an account as the page shows it.
type Subscription struct {
	ClaudeAccount
	Maker  string   `json:"maker,omitempty"`      // the source, of a plan of another maker than Anthropic
	SignIn bool     `json:"sign_in,omitempty"`    // a person signs in to that, and stores no key
	Alone  bool     `json:"alone,omitempty"`      // no work goes from it to another one of its maker, see register.Plan
	Use    string   `json:"use"`                  // see ForLeads
	Five   *FullOf  `json:"five_hours,omitempty"` // not there while nobody said how full it is
	Week   *FullOf  `json:"week,omitempty"`
	Agents []string `json:"agents,omitempty"` // that work on it
	Moves  bool     `json:"moves,omitempty"`  // some of them hand over now
	Next   bool     `json:"next,omitempty"`   // it takes over from the fullest one that is in use
}

// FullOf is how full one limit is.
type FullOf struct {
	Used  float64    `json:"used"`            // per cent
	Reset *time.Time `json:"reset,omitempty"` // then it is fresh again
}

// Subscriptions are the accounts of Claude in the order of ClaudeAccounts, then the plans of
// other makers, and whether agents hand over by themselves.
func (r *Runtime) Subscriptions() (all []Subscription, handsOver bool) {
	now := time.Now()
	all = []Subscription{}
	rooms := r.rooms(now)
	for _, a := range r.ClaudeAccounts() {
		all = append(all, Subscription{ClaudeAccount: a})
	}
	for _, a := range r.planAccounts() {
		all = append(all, Subscription{ClaudeAccount: a.ClaudeAccount, Maker: a.of.ID, SignIn: SignsIn(a.of.Account), Alone: a.of.Plan.Alone})
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	// Of each who ordered work: on what of theirs is the least room, for that one hands over first.
	type fullest struct {
		on   string
		lead bool
		most float64
		goes *took // what an agent there has of those before it
	}
	most := map[Order]fullest{}
	for i := range all {
		s := &all[i]
		m := r.shifts.meterOf(s.ID)
		s.Use = r.shifts.Use[s.ID]
		for q, to := range map[*quota]**FullOf{&m.Five: &s.Five, &m.Week: &s.Week} {
			if used, known := q.used(now); known {
				*to = &FullOf{Used: used}
				if reset := q.Reset; reset.After(now) {
					(*to).Reset = &reset
				}
			}
		}
		used, _, _ := m.used(now)
		for _, d := range r.desired {
			if d.spec.ClaudeAccount == s.ID && !d.stopped && d.state != stateOff && d.led == "" {
				s.Agents = append(s.Agents, d.spec.Name)
				s.Moves = s.Moves || d.shift != nil
				by, leads := d.spec.order(), r.leadsNowLocked(d)
				if is, known := most[by]; s.Use != ForItself && (!known || used > is.most || is.on == s.ID && leads && !is.lead) {
					most[by] = fullest{s.ID, leads, used, d.took}
				}
			}
		}
		slices.Sort(s.Agents)
	}
	for by, is := range most {
		next := r.next(rooms, by, is.on, is.lead, is.goes)
		for i := range all {
			all[i].Next = all[i].Next || all[i].ID == next
		}
	}
	return all, !r.shifts.Off
}

// ─── what stays when Agenity ends ────────────────────────────────

// shiftBook is the file with what belongs to no single agent. The state of a hand-over stands
// with its agent (desired.go).
type shiftBook struct {
	Off    bool                 `json:"off,omitempty"`  // nobody hands over by itself
	Use    map[string]string    `json:"use,omitempty"`  // what a subscription is for, see ForLeads
	Told   map[string]time.Time `json:"told,omitempty"` // the reset that the person heard of already
	Took   []time.Duration      `json:"took,omitempty"` // the last hand-overs
	Meters map[string]*meter    `json:"meters,omitempty"`
	// Bad is where an agent could not start or got no answer, until it is tried again.
	Bad map[string]time.Time `json:"bad,omitempty"`
	// Barred is what Claude does not let Agenity use, since when: the organisation does not want
	// it, or it is on hold, or not paid. That does not end by itself, so Agenity itself goes there
	// only when it has no other one, until it gets an answer there or somebody signs in again.
	Barred map[string]time.Time `json:"barred,omitempty"`
	// StayHere: no agent moves into a container of its own by itself. MovesSaid is by project when the
	// person heard that they do. See moves.go.
	StayHere  bool                 `json:"stay_here,omitempty"`
	MovesSaid map[string]time.Time `json:"moves_said,omitempty"`
	// Later is who does not want to be asked above the page for a sign-in in the cluster, by the account ("" is the first
	// person). See SignInLater.
	Later map[string]string `json:"later,omitempty"`
	// Lent are the projects whose work may run on a subscription, whoever ordered it: its owner lets them.
	Lent map[string][]string `json:"lent,omitempty"`
}

func shiftBookPath(stateDir string) string { return filepath.Join(stateDir, "shifts.json") }

func readShiftBook(stateDir string) (b shiftBook, err error) {
	text, err := os.ReadFile(shiftBookPath(stateDir))
	if err == nil {
		err = json.Unmarshal(text, &b)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return b, err
}

// write puts the book in the place of the last one. The caller holds mu.
func (b shiftBook) write(stateDir string) error {
	text, err := json.Marshal(b)
	if err != nil {
		return err
	}
	path := shiftBookPath(stateDir)
	if err := os.WriteFile(path+".tmp", text, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// changeShiftBook changes the book and writes it. What cannot be written does not count.
func (r *Runtime) changeShiftBook(change func(b *shiftBook)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	defer r.shifts.says()
	was := r.shifts.shiftBook
	was.Use, was.Told, was.Took = maps.Clone(was.Use), maps.Clone(was.Told), slices.Clone(was.Took)
	was.Bad, was.Barred, was.Lent, was.Later = maps.Clone(was.Bad), maps.Clone(was.Barred), maps.Clone(was.Lent), maps.Clone(was.Later)
	change(&r.shifts.shiftBook)
	if err := r.shifts.write(r.stateDir); err != nil {
		was.Meters = r.shifts.Meters
		r.shifts.shiftBook = was
		return fmt.Errorf("%w: %w", ErrNotSaved, err)
	}
	return nil
}
