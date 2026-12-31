package memory

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Relations over several steps (docs/adr/0061): which rules touch this contract, through which suppliers. They are followed in
// memory, by numbers. A sentence is read from the database afterwards, for whoever asks.

// The sorts of a name. What a document names it by a rule, and the rule says which sort it is.
const (
	Company = "company"
	Law     = "law"
	Number  = "number" // of a contract, an order, an invoice
)

// Sorts are all of them.
var Sorts = []string{Company, Law, Number}

// Walk is a question. Addresses are without version and place, and a pull request is called as its ticket.
type Walk struct {
	Project string
	From    string
	Through End // something on the way, neither its begin nor its end. None when it is empty
	To      End
	Kinds   []string // of relations. That a document has a name is always one of them
	Steps   int      // at most. A thing and its name are one, so it is no step from one to the other
	Limit   int
	Seen    Seen
}

// End is what a way leads to, by one of these.
type End struct {
	Kinds []string // of sources, as kindFor says it
	Sort  string   // of a name, as one of the relations to it says it
	At    []string // addresses
}

func (e End) none() bool { return len(e.Kinds) == 0 && e.Sort == "" && len(e.At) == 0 }

// Seen is what may be used for the answer: what these sets see and these sources, but none of Not. It is part of the question, so
// that nothing else has a part in the answer, not even in how the ways are ordered.
type Seen struct {
	Sets []int64
	May  []int64
	Not  []int64
}

func (s Seen) uses(source int64) bool { return !slices.Contains(s.Not, source) }

// Trail is one of the shortest ways to an end: its relations in their order. There is one for each end and each thing on the way.
type Trail struct {
	Through string // an address, "" when none was asked for
	To      string
	Way     []int64
}

// MostThrough are the things on the way that are looked at: the nearest, and of them those that are named least. A company that
// stands in every contract says little.
const MostThrough = 50

// rulesOf are the titles of documents that tell somebody what to do. They are rules as much as AGENTS.md is one.
var rulesOf = regexp.MustCompile(`(?i)\b(?:act|law|directive|regulations?|polic(?:y|ies)|guidelines?|codes? of (?:conduct|practice)|rules|rulebook|bylaws|charter|requirements|standards?|\p{L}*gesetz|\p{L}*verordnung|\p{L}*richtlinien?|\p{L}*ordnung|\p{L}*satzung|\p{L}*vorschrift(?:en)?|\p{L}*politika(?:sı)?|kanunu?|yönetmeli(?:k|ği)|yönerge(?:si)?)(?:\P{L}|$)|(?:^|\P{L})(?:ال)?(?:قانون|لائحة|نظام|سياسة|ضوابط|تعليمات)(?:\P{L}|$)`)

// toldIn are texts that speak of a rule, and are none.
var toldIn = regexp.MustCompile(`(?i)^\s*(?:minutes|notes?|reports?|letter|summary|comments?|review|protokoll|bericht|notiz(?:en)?|brief|rapor|محضر|تقرير)\b`)

// kindFor is what a source is at the end of a way.
func kindFor(address, kind, title string) string {
	if kind == Text && !strings.HasPrefix(address, Ticket+":") && rulesOf.MatchString(title) && !toldIn.MatchString(title) {
		return Rule
	}
	return kind
}

// lawKey is how calledIn writes the name of a law.
var lawKey = regexp.MustCompile(`^(?:eu \d+/\d+|tr \d+|.+ (?:act|code|law) \d{4}|\p{Arabic}+ \d+/\d{4})$`)

// byCompany is the rule that finds the name of a company.
const byCompany = "rule:company"

// sortFor is what a relation says that its end is.
func sortFor(target, madeBy string) string {
	a, _ := ParseAddress(target)
	switch {
	case a.Kind != Name:
	case madeBy == byCompany:
		return Company
	case strings.HasPrefix(a.Name, "no. "):
		return Number
	case lawKey.MatchString(a.Name):
		return Law
	}
	return ""
}

// onWay is an address as it is called on a way. The numbers of tickets and pull requests are one row at most servers.
func (p Project) onWay(address string) string {
	if n, is := strings.CutPrefix(address, Change+":"); is && !p.apart {
		return Ticket + ":" + n
	}
	return address
}

// own follows the relations of Agenity's own database (mesh.go).
type own struct {
	store   persistence.MemoryRepository // without a gate: Walk.Seen says what may be used
	project func(address string) Project
	meshes  *meshes
}

// Ways has the nearest end first, then what is named least on the way.
func (o own) Ways(ctx context.Context, w Walk) ([]Trail, error) {
	m, err := o.meshes.now(ctx, o.store, o.project(w.Project), w.Project)
	if err != nil {
		return nil, err
	}
	from, is := m.number[w.From]
	if !is {
		return nil, nil
	}
	w.Kinds = slices.DeleteFunc(slices.Clone(w.Kinds), func(kind string) bool { return kind == Called })
	k := m.walker(w)
	to := k.ends(w.To)
	var trails []Trail
	if w.Through.none() {
		for _, e := range k.goes(from, nil, w.Steps, w.Limit, to) {
			trails = append(trails, Trail{To: k.things[e.thing], Way: e.way})
		}
		return trails[:min(len(trails), w.Limit)], nil
	}
	type start struct {
		reached
		named int
	}
	var through []start
	for _, t := range k.goes(from, nil, w.Steps-1, MostThrough, k.ends(w.Through)) {
		through = append(through, start{t, k.named(t.thing)})
	}
	slices.SortStableFunc(through, func(a, b start) int {
		return cmp.Or(cmp.Compare(a.steps, b.steps), cmp.Compare(a.named, b.named), strings.Compare(k.things[a.thing], k.things[b.thing]))
	})
	type ranked struct {
		Trail
		steps, named int
	}
	var all []ranked
	most, found := w.Steps, make([]int, w.Steps+1) // so many ends by the steps to them. What is further than enough of them is not looked for
	for _, t := range through[:min(len(through), MostThrough)] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, e := range k.goes(t.thing, t.past, most-t.steps, w.Limit, to) {
			found[t.steps+e.steps]++
			all = append(all, ranked{Trail{k.things[t.thing], k.things[e.thing], slices.Concat(t.way, e.way)}, t.steps + e.steps, t.named})
		}
		for n, steps := 0, 0; steps < most; steps++ {
			if n += found[steps]; n >= w.Limit {
				most = steps
			}
		}
	}
	slices.SortStableFunc(all, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(a.steps, b.steps), cmp.Compare(a.named, b.named), strings.Compare(a.Through, b.Through), strings.Compare(a.To, b.To))
	})
	for _, r := range all[:min(len(all), w.Limit)] {
		trails = append(trails, r.Trail)
	}
	return trails, nil
}
