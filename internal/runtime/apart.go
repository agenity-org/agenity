package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/apart"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/register"
)

// Only Agenity runs in the container of Agenity (docs/adr/0094).
//
// A start has one way: a container of its own, from an engine on a computer and as a Pod in a cluster. Who has chosen something else
// before, a person or what is stored of an agent, is not asked: the place is no choice any more (Setup.MayRunIn). A way that
// nobody has thought of ends where the process would begin, in Spawn and in the spawner behind it. Only who runs the installation can let
// agents run beside Agenity (apart.Only).

// apart is whether an agent without a place of its own does not start here. Where this computer gives each one a container, they all have one.
func (r *Runtime) apart() bool { return apart.Only() && r.sharedHome() }

// anew is whether what lies here from before counts for nothing, see apart.Anew.
func (r *Runtime) anew() bool { return apart.Anew() && r.sharedHome() }

const besideNone = "No agent runs in the container of Agenity itself: each has one of its own"

// hasItsOwn is whether an agent runs in a container of its own, and not beside Agenity.
func (r *Runtime) hasItsOwn(spec SpawnSpec) bool {
	return !spec.itself && (spec.Where != "" && spec.Where != here || !r.sharedHome())
}

// besideNobody is why a program does not start there.
func (r *Runtime) besideNobody(slug string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.besideNobodyLocked(slug)
}

func (r *Runtime) besideNobodyLocked(slug string) string {
	if why := r.givesNoneLocked(); why != "" {
		return "Each agent gets a container of its own, and it gets none here: " + why
	}
	if program, known := register.Current().Program(slug); known && !runsElsewhere(program) {
		return noneElsewhere(program)
	}
	return besideNone
}

// noneElsewhere is the same for a program that no other container takes either.
func noneElsewhere(p register.Program) string {
	return cmp.Or(p.Name, p.ID) + " cannot run in a container of its own yet, and no agent runs in that of Agenity itself"
}

// givesNoneLocked is why no agent at all gets a container here, and what to do. "" where the cluster of this installation gives each one.
func (r *Runtime) givesNoneLocked() string {
	for _, p := range r.far.places {
		if p.Brought && !p.Stranger {
			return ""
		}
	}
	if places.InCluster() {
		if off := clusterOff(); off != "" {
			return off + " is switched off on the page Connectors. Switch it on there"
		}
		return "this installation may start none in its cluster. Whoever runs it allows that in the Helm chart" + places.OwnCluster().At(places.OwnCluster().Switch)
	}
	if bare, is := r.containerRuntime.(*BareExecRuntime); is && bare.Why != "" {
		return bare.Why
	}
	return noEngine(places.Engines())
}

func (r *Runtime) notBeside(spec SpawnSpec) *CouldRead {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.notBesideLocked(spec)
}

func (r *Runtime) notBesideLocked(spec SpawnSpec) *CouldRead {
	if spec.Where != "" && spec.Where != here || spec.itself || !r.apart() {
		return nil
	}
	return &CouldRead{Apart: r.besideNobodyLocked(spec.AgentSlug)}
}

// besideSays is for the log, at the start of Agenity: what whoever runs the installation has set, and what it means. "" where each agent has a
// container of its own.
func besideSays(cr ContainerRuntime) string {
	if apart.Only() || cr.Name() != "bare" {
		return ""
	}
	return "AGENITY_AGENTS_BESIDE is set. " + besideMeans
}

const besideMeans = "Agents and the checks of a project can run beside Agenity, without a container of their own. They share its memory, and can read and change what it keeps, its sign-ins among it."

// NotBeside is nil where an agent on this program may start at a place. It is for who wants to lay a folder for it first, and says also
// why no other place takes one now.
func (r *Runtime) NotBeside(slug, where string) error {
	no := r.notBeside(SpawnSpec{AgentSlug: slug, Where: where})
	if no == nil {
		return nil
	}
	if program, _ := register.Current().Program(slug); where != here && runsElsewhere(program) {
		for _, p := range r.Choices(Order{}).Places {
			if p.ID != here && p.Missing != "" {
				no.Apart += ". " + cmp.Or(p.Name, p.ID) + " takes none now: " + strings.TrimSuffix(p.Missing, ".")
				break
			}
		}
	}
	return no
}

// ─── who ran there before ────────────────────────────────────────

const (
	outAgain = 5 * time.Minute // its agent does not work meanwhile, so sooner than triedAgain
	outNote  = "It did not run when it got a container of its own, so it wrote no note. What is certain stands in the ticket, in the commits and in the folder."
	outSoon  = "Each agent has a container of its own, and it gets one now"
)

// cannotGoOut is why an agent that ran there has no container of its own yet. With a staysError its work cannot go along as it is.
func (r *Runtime) cannotGoOut(d *desired) (cluster string, err error) {
	r.mu.Lock()
	spec, name, none := d.spec, d.spec.Name, r.givesNoneLocked()
	r.mu.Unlock()
	if none != "" {
		return "", staysError{errors.New(none), "Your agents do not run. Each has a container of its own, and it gets none here: " + none + ". Nothing of them is lost."}
	}
	if program, _ := register.Current().Program(spec.AgentSlug); !runsElsewhere(program) {
		return "", staysError{error: errors.New(noneElsewhere(program))}
	}
	cluster, full := r.clusterPlace()
	if cluster == "" || full != "" {
		return "", notNowError{errors.New(cmp.Or(full, "No cluster that belongs to this installation takes agents now"))}
	}
	if _, err := r.specThere(spec, name, cluster); err != nil {
		return "", err
	}
	if _, why := r.cannotMove(name); why != "" {
		return "", staysError{error: errors.New(why)}
	}
	return cluster, nil
}

// movesOut is movesByItself where none runs beside Agenity. Those that did before that was so do not run, so nobody waits for
// a good moment, and all go at once, each with its work and what it knows.
func (r *Runtime) movesOut(now time.Time) {
	r.mu.Lock()
	var all []*desired
	tries := r.Limit("", limits.MoveFails)
	for _, d := range r.desired {
		waits := (d.state == stateQueued || d.state == stateWaiting) && d.shift == nil && d.led == "" && (d.took == nil || d.took.From == "") && !r.pausedLocked(d)
		if waits && d.spec.Where == "" && !d.spec.itself && !r.stopping && (d.behind == "" || d.moves.Failed < tries && !d.moves.Later.After(now)) {
			all = append(all, d)
		}
	}
	r.mu.Unlock()
	for _, d := range all {
		cluster, err := r.cannotGoOut(d)
		says := ""
		r.mu.Lock()
		if r.desired[d.id] != d || d.shift != nil || d.state != stateQueued && d.state != stateWaiting {
			r.mu.Unlock()
			continue // a person was quicker
		}
		if err != nil {
			says = r.staysOutLocked(d, err, now)
		} else {
			d.goesOutLocked(cluster, now)
		}
		_ = r.saveLocked(d)
		r.mu.Unlock()
		if says != "" {
			r.tellPerson(d, says)
		}
	}
}

func (d *desired) goesOutLocked(cluster string, now time.Time) {
	if d.behind == "" { // what was tried before that was so does not count
		d.moves.Failed = 0
	}
	d.behind, d.lastError, d.output, d.rests = outSoon, outSoon, "", nil
	d.shift = &shift{To: &wanted{Onto: d.runsOnto(), Where: cluster, ByItself: true, Stood: true}, Note: outNote, Made: true, Begin: true, Asked: now}
}

// staysOutLocked is countsLocked for such an agent: it does not run, and it is tried again. It returns what the person reads once for
// each reason that does not go away by itself.
func (r *Runtime) staysOutLocked(d *desired, err error, now time.Time) string {
	why, known := strings.TrimSuffix(err.Error(), "."), d.behind != ""
	says := fmt.Sprintf("%s does not run. Each agent has a container of its own, and it has none yet: %s", d.spec.Name, why)
	if lies := d.spec.Cwd; lies != "" {
		says += ". Nothing of it is lost: its files are in " + lies
	}
	if d.behind != says {
		fmt.Fprintf(os.Stderr, "[agenity-moves] %s has no container yet: %s\n", d.spec.Name, visible(why))
	}
	d.behind, d.lastError, d.output, d.moves.Later = says, says, "", now.Add(outAgain)
	later, first := notNowError{}, staysError{}
	switch {
	case errors.As(err, &later):
		return ""
	case errors.As(err, &first):
	default:
		if !known {
			d.moves.Failed = 0
		}
		if d.moves.Failed++; d.moves.Failed < r.Limit("", limits.MoveFails) {
			return ""
		}
	}
	told := d.moves.Said == why || first.all != "" && slices.ContainsFunc(r.everybodyLocked(), func(o *desired) bool { return o.moves.Said == why })
	if d.moves.Said = why; told {
		return ""
	} else if first.all != "" {
		return first.all
	}
	says += "."
	if program, _ := register.Current().Program(d.spec.AgentSlug); runsElsewhere(program) {
		says += ` "Start" tries it again. With "Start fresh" it begins there without them.`
	}
	return says
}

// startsOut is the word of a person that such an agent starts. It goes as movesOut lets it go. One that is to begin anew goes without what
// it had, and that stays where it is: then info is nil, and the usual start goes on.
func (r *Runtime) startsOut(d *desired, goesOn bool) (*SessionInfo, error) {
	if !goesOn {
		return nil, r.beginsOut(d)
	}
	cluster, err := r.cannotGoOut(d)
	now := time.Now()
	defer r.wakeShifts()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.desired[d.id] != d {
		return nil, fmt.Errorf("unknown agent %q", d.spec.Name)
	}
	if err != nil {
		_ = r.staysOutLocked(d, err, now)
		_ = r.saveLocked(d)
		return nil, &CouldRead{Apart: d.behind}
	}
	if d.stopped || d.state == stateOff { // as in StartNow
		d.work.Cut, d.work.Turn = nil, time.Time{}
	}
	d.stopped, d.state, d.attempts, d.stops, d.tries, d.moves.Failed = false, stateWaiting, 0, 0, 0, 0
	if d.shift == nil || !d.shift.To.moves() {
		d.goesOutLocked(cluster, now)
	}
	return r.shownLocked(d.infoLocked()), r.saveLocked(d)
}

func (r *Runtime) beginsOut(d *desired) error {
	r.mu.Lock()
	spec, name := d.spec, d.spec.Name
	r.mu.Unlock()
	where := r.PlaceFor(spec.AgentSlug)
	if where == "" {
		return r.NotBeside(spec.AgentSlug, "")
	}
	next, err := r.specThere(spec, name, where)
	if err != nil {
		return err
	}
	if next.AgentArgs = nil; next.ClaudeAccount == hostAccount {
		next.ClaudeAccount = ""
	}
	r.mu.Lock()
	if r.desired[d.id] != d {
		r.mu.Unlock()
		return fmt.Errorf("unknown agent %q", name)
	}
	d.spec, d.argsLost, d.shift, d.behind = next, false, nil, ""
	err = r.saveLocked(d)
	if err != nil {
		d.spec = spec
	}
	r.mu.Unlock()
	if err == nil && spec.Cwd != "" {
		r.tellPerson(d, fmt.Sprintf("%s begins anew in a container of its own. What it had before did not go along. It is where it was, in %s.", name, spec.Cwd))
	}
	return err
}

// beginsWithoutLocked is what the person reads before they let such an agent begin anew, "" for every other one.
func (r *Runtime) beginsWithoutLocked(d *desired) string {
	if d.spec.Where != "" || d.spec.itself || !r.apart() {
		return ""
	}
	return "It gets a container of its own. Its files do not go along: they stay in " + cmp.Or(d.spec.Cwd, "its folder") + "."
}
