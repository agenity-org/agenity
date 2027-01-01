package runtime

import (
	"cmp"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/rules"
)

// A ticket is proven when somebody who did not build it has seen it work (docs/adr/0035). Here is
// what that needs of the agents: that the lead is told what waits for it, and the picture that an
// agent shows.

// LacksProof is said to a lead: tickets are in, and nobody was asked to look whether they work.
const LacksProof = "proof"

// KeepProofs says which tickets of a repository are in, and nobody was asked to look at.
func (r *Runtime) KeepProofs(unproven func(repo string) []int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.unproven = unproven
}

// LacksSize is said to a lead: tickets came back, because nobody could say how big they are.
const LacksSize = "size"

// KeepSizes says which tickets of a repository nobody could size.
func (r *Runtime) KeepSizes(unsized func(repo string) []int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.unsized = unsized
}

// LacksReview is said to a lead: a sprint kept less than it promised, or something came back.
const LacksReview = "review"

// Reviews says which sprints of a repository nobody has looked back at, by a number of each, and what the one who leads is asked.
type Reviews func(repo string) (sprints []int, asks string)

// KeepReviews says who knows that.
func (r *Runtime) KeepReviews(is Reviews) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.toReview = is
}

// waitForLead are the tickets that wait for something that d has to do: only the one hears it who leads, and
// has nobody above that makes tickets. new are those that it was not told of yet.
func (r *Runtime) waitForLead(d *desired, is Standing, those func(repo string) []int, told []int) (all, new []int) {
	r.mu.Lock()
	first := r.whoMakesTicketsLocked(d) == nil
	r.mu.Unlock()
	if those == nil || !first || !makesTickets(is) {
		return nil, nil
	}
	repo := r.repoOf(d)
	if repo == "" {
		return nil, nil
	}
	all = those(repo)
	for _, n := range all {
		if !slices.Contains(told, n) {
			new = append(new, n)
		}
	}
	return all, new
}

const mostTicketsNamed = 20 // tickets in one sentence

func named(numbers []int) string {
	var all []string
	for _, n := range numbers[:min(len(numbers), mostTicketsNamed)] {
		all = append(all, fmt.Sprintf("#%d", n))
	}
	if more := len(numbers) - len(all); more > 0 {
		all = append(all, fmt.Sprintf("%d others", more))
	}
	if last := len(all) - 1; last > 0 {
		return strings.Join(all[:last], ", ") + " and " + all[last]
	}
	return strings.Join(all, ", ")
}

func saysUnsized(numbers []int) string {
	came, their := "Ticket "+named(numbers)+" came back: nobody could say how big it is.", "Its newest comment says"
	if len(numbers) > 1 {
		came, their = "Tickets "+named(numbers)+" came back: nobody could say how big they are.", "The newest comment of each says"
	}
	return came + " " + their + " what is missing. Say that in the text of the ticket, or cut it into several, with agenity.write_ticket; then it is asked again by itself."
}

func saysUnproven(numbers []int) string {
	are, them := "Ticket "+named(numbers)+" is in, and nobody has seen it work: it does not count as done.", "it"
	if len(numbers) > 1 {
		are, them = "Tickets "+named(numbers)+" are in, and nobody has seen them work: they do not count as done.", "each of them"
	}
	return are + " Ask somebody who did not build " + them + " to look, with agenity.prove (number, by, why): a helper, or the person (by \"operator\") where nobody else can see it."
}

// mostOfAPicture is 8 MiB.
const mostOfAPicture = 8 << 20

// PictureOf reads a picture that an agent has in its folder.
func (r *Runtime) PictureOf(by Caller, path string) ([]byte, error) {
	r.mu.Lock()
	info := (*SessionInfo)(nil)
	if d := r.desired[by.ID]; d != nil {
		info = copyOf(r.info[r.byName[d.spec.Name]])
	}
	r.mu.Unlock()
	switch {
	case info == nil:
		return nil, fmt.Errorf("there is no such agent any more")
	case info.Where != "":
		return nil, fmt.Errorf("you work on another computer, and a picture from there does not come here. Give a link, or what the program printed (output)")
	}
	root := r.workplace(info)
	at := inFolder(path, info.Cwd, root)
	if root == "" || !filepath.IsLocal(at) {
		return nil, fmt.Errorf("the picture %q is not in your folder. Put it there first", path)
	}
	b, err := r.readUpTo(filepath.Join(root, at), mostOfAPicture)
	if err != nil {
		return nil, fmt.Errorf("the picture %q cannot be read: is it there, and smaller than %d MB?", path, mostOfAPicture>>20)
	}
	if !IsPicture(b) {
		return nil, fmt.Errorf("%q is no picture. It has to be a PNG, a JPEG, a GIF or a WebP", path)
	}
	return b, nil
}

// IsPicture says whether a browser shows this as a picture that can do nothing else.
func IsPicture(b []byte) bool {
	return slices.Contains([]string{"image/png", "image/jpeg", "image/gif", "image/webp"}, http.DetectContentType(b))
}

// NotBuilders are the agents of a team that work in a repository and did not build a ticket.
func (r *Runtime) NotBuilders(teams []string, repo string, who []ledger.By) (names []string) {
	r.mu.Lock()
	var all []*desired
	for _, d := range r.desired {
		is, _ := r.standingLocked(d.spec.Name)
		if slices.Contains(teams, is.Team) && d.state == stateRuns && !d.stopped && !d.spec.itself && !ledger.Built(who, byOf(d)) {
			all = append(all, d)
		}
	}
	r.mu.Unlock()
	for _, d := range all {
		if r.repoOf(d) == repo {
			names = append(names, d.spec.Name)
		}
	}
	slices.Sort(names)
	return names
}

// ─── somebody is always asked (docs/adr/0057) ────────────────────

// letsPass is how long whoever has to ask about a ticket, or to look at it, can do nothing before Agenity goes on without them.
func (r *Runtime) letsPass(d *desired) time.Duration {
	return r.limits().Long(d.spec.Team, limits.ProofWaits)
}

// doesNothingLocked says whether d has done nothing for so long at that moment, or can do nothing now. One that is about to start can. The
// caller holds mu.
func (r *Runtime) doesNothingLocked(d *desired, now time.Time) bool {
	id := r.byName[d.spec.Name]
	switch act := r.activity[id]; {
	case !d.stopped && (d.state == stateQueued || d.state == stateStarting):
		return false
	case r.cannotLocked(d), act == nil, r.sessions[id] == nil:
		return true
	default:
		_, _, _, idle := act.snapshot()
		return idle+time.Until(now).Seconds() >= r.letsPass(d).Seconds()
	}
}

// cannotLocked says whether d does not run, or cannot go on now. The caller holds mu.
func (r *Runtime) cannotLocked(d *desired) bool {
	return d.stopped || r.pausedLocked(d) || d.state != stateRuns || d.halt != nil || d.rests != nil || r.spentLocked(d) != nil || r.usedUpLocked(d) != nil
}

// LetPass is who has to ask whether the tickets of a repository work: the one who leads, else one who speaks with the person
// itself, "" when nobody is there. let says whether its chance is over to ask about this one, see method.Let, and idle whether it
// has done nothing for as long as letsPass says, in which the ticket has waited too.
func (r *Runtime) LetPass(repo string, number int, since, now time.Time) (who string, let, idle bool) {
	r.mu.Lock()
	leads, others := []*desired{}, []*desired{}
	for _, d := range r.desired {
		is, _ := r.standingLocked(d.spec.Name)
		if is.Team == "" || is.Role == RoleShepherd || d.spec.itself || d.spec.trial != "" || d.led != "" || r.whoMakesTicketsLocked(d) != nil {
			continue
		}
		if makesTickets(is) {
			leads = append(leads, d)
		} else {
			others = append(others, d)
		}
	}
	r.mu.Unlock()
	elsewhere := func(d *desired) bool { return r.repoOf(d) != repo }
	all := slices.DeleteFunc(leads, elsewhere)
	if len(all) == 0 {
		all = slices.DeleteFunc(others, elsewhere)
	}
	if len(all) == 0 {
		return "", false, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	rank := func(d *desired) int {
		is, _ := r.standingLocked(d.spec.Name)
		return map[bool]int{true: 4}[is.Off] + map[bool]int{true: 2}[d.stopped] + map[bool]int{false: 1}[is.Leads()]
	}
	slices.SortFunc(all, func(a, b *desired) int {
		return cmp.Or(rank(a)-rank(b), strings.Compare(a.spec.Name, b.spec.Name))
	})
	idle = now.Sub(since) >= r.letsPass(all[0])
	for _, d := range all {
		let = let || d.method != nil && slices.Contains(d.method.Let, number)
		idle = idle && r.doesNothingLocked(d, now)
	}
	return all[0].spec.Name, let, idle
}

// StillLooks says whether an agent that was asked since then to look whether a ticket works can be waited for.
func (r *Runtime) StillLooks(who ledger.By, since, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[who.ID]
	if who.ID == "" {
		d = r.wantedLocked(who.Agent)
	}
	return d != nil && !d.stopped && d.state != stateOff && (now.Sub(since) < r.letsPass(d) || !r.doesNothingLocked(d, now))
}

// WhoCanLook are the agents that can look now whether a ticket works, in the name of the one who leads: they did not build it and can
// go on. First come those whose work it is by the rules, and of them those that have no ticket of their own there.
func (r *Runtime) WhoCanLook(lead, repo string, who []ledger.By) []string {
	is, _ := r.Standing(lead)
	names := r.NotBuilders(is.Teams, repo, who)
	r.mu.Lock()
	names = slices.DeleteFunc(names, func(name string) bool {
		d := r.wantedLocked(name)
		is, _ := r.standingLocked(name)
		return d == nil || name == lead || is.Role == RoleShepherd || d.spec.trial != "" || d.led != "" || r.cannotLocked(d)
	})
	slices.SortStableFunc(names, func(a, b string) int {
		return min(len(r.wantedLocked(a).tickets), 1) - min(len(r.wantedLocked(b).tickets), 1)
	})
	r.mu.Unlock()
	return r.DoersFirst(is.Team, rules.LookAtIt, names)
}

// NamedFile says whether an agent has this file in its folder, and how it is called from there. Where an agent works on
// another computer nobody can look, and what it has named counts.
func (r *Runtime) NamedFile(agent, path string) (name string, is bool) {
	r.mu.Lock()
	info := copyOf(r.info[r.byName[agent]])
	r.mu.Unlock()
	if info == nil {
		return "", false
	}
	root := r.workplace(info)
	name = inFolder(path, info.Cwd, root)
	if name = filepath.Clean(name); !filepath.IsLocal(name) || strings.HasPrefix(name, ".git/") {
		return "", false
	}
	if info.Where != "" || root == "" {
		return name, true
	}
	folder, err := os.OpenRoot(root)
	if err != nil {
		return "", false
	}
	defer folder.Close()
	f, err := folder.Stat(name)
	return name, err == nil && f.Mode().IsRegular()
}

// inFolder is a path within one of these homes: an agent can see its folder under another path than the one here.
func inFolder(path string, homes ...string) string {
	if filepath.IsAbs(path) {
		for _, home := range homes {
			if rel, err := filepath.Rel(home, path); err == nil && filepath.IsLocal(rel) {
				return rel
			}
		}
	}
	return path
}

// Repairs is who gets a ticket back that does not work: whoever has it, else the last one who built
// it and is still there. not is the one who says so.
func (r *Runtime) Repairs(who []ledger.By, holder, not string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := []string{holder}
	for _, b := range slices.Backward(who) {
		if d := r.desired[b.ID]; b.ID != "" && d != nil {
			all = append(all, d.spec.Name) // as it is called now
		} else if b.ID == "" {
			all = append(all, b.Agent)
		}
	}
	for _, name := range all {
		if is, runs := r.standingLocked(name); name != "" && name != not && runs && !is.Off {
			return name
		}
	}
	return ""
}
