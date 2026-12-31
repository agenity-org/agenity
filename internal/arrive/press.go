package arrive

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// What the person took when they pressed "Begin", and how each of it is found again (docs/adr/0056, 4 and 15). What is ticked later is
// not part of it, and what is there already is known by its mark and never by how alike two texts are.

// Taken is a thing as it was at that press.
type Taken struct {
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
	Text string `json:"text"`
	Way  Way    `json:"way"`
}

// Press notes what is ticked now. seen are the things that stood ticked on the page that was pressed, nil when it did not say so: what
// was ticked at another place meanwhile, and what nobody has seen, waits for the next time.
func (a *Arrival) Press(seen []string, keep bool) {
	a.Taking, a.Keep = []Taken{}, keep
	for _, t := range a.Things {
		if t.Take && !t.Became && t.Way != NoWay && (seen == nil || slices.Contains(seen, t.ID)) {
			a.Taking = append(a.Taking, Taken{t.ID, t.Kind, t.Text, t.Way})
			if words := ID(t.Text); !slices.Contains(a.Tried[t.ID], words) {
				if a.Tried == nil {
					a.Tried = map[string][]string{}
				}
				a.Tried[t.ID] = append(a.Tried[t.ID], words)
			}
		}
	}
}

// Goes are those of them that go one way and have not come there.
func (a *Arrival) Goes(ways ...Way) (all []Taken) {
	for _, t := range a.Taking {
		if is := a.Thing(t.ID); slices.Contains(ways, t.Way) && (is == nil || !is.Became) {
			all = append(all, t)
		}
	}
	return all
}

// Drops takes one back that nobody may keep.
func (a *Arrival) Drops(t Taken) {
	a.Taking = slices.DeleteFunc(a.Taking, func(is Taken) bool { return is.ID == t.ID })
	if is := a.Thing(t.ID); is != nil {
		is.Take, is.Set = false, true
	}
}

// Arrives notes that some of them have their place. ticket is the one that a task became, else 0.
func (a *Arrival) Arrives(ticket int, some ...Taken) {
	for _, one := range some {
		if t := a.Thing(one.ID); t != nil {
			t.Kind, t.Text, t.Way, t.Take, t.Became = one.Kind, one.Text, one.Way, true, true
			t.Why, t.Than = "", ""
			if ticket > 0 {
				t.Ticket, t.Closed = ticket, false
			}
		}
	}
}

// markOf is the mark of a thing. It is of the project and the words that are published: the same at each try, and also when a second person
// brings the same words.
func (a *Arrival) markOf(id string) string {
	return "agenity-brought:" + sumOf(strings.ToLower(a.Repo), id)[:16]
}

// MarkOf is what stands beside a thing where it was brought to: its mark, and which bringing it was. A machine finds it again by that, and it
// says neither who brought it nor where it stood.
func (a *Arrival) MarkOf(t Taken) string {
	return a.markOf(ID(t.Text)) + " of " + sumOf("bringing", a.Key)[:12]
}

// Has says whether a text, of a ticket or of a commit, has the mark of a thing. Words that the person has corrected are looked for as they were in the
// notes and at each try too.
func (a *Arrival) Has(text string, t Taken) bool {
	return slices.ContainsFunc(append([]string{ID(t.Text), t.ID}, a.Tried[t.ID]...), func(id string) bool { return strings.Contains(text, a.markOf(id)) })
}

// Finds notes the tickets that an earlier try has made and nobody heard of. The thing has its place then. When the person has taken it out since, or
// changed it, the ticket is noted beside it: they can close it or correct it.
func (a *Arrival) Finds(tickets []Ticket) {
	for _, id := range slices.Sorted(maps.Keys(a.Tried)) {
		t := a.Thing(id)
		if t != nil && t.Became {
			continue
		}
		at := slices.IndexFunc(tickets, func(is Ticket) bool { return a.Has(is.Text, Taken{ID: id}) })
		if at < 0 {
			continue
		}
		number, same := tickets[at].Number, t != nil && t.Take && t.Way == ToTicket
		if !slices.Contains(a.Became.Tickets, number) {
			a.Became.Tickets = append(a.Became.Tickets, number)
		}
		if same {
			a.Arrives(number, Taken{t.ID, t.Kind, t.Text, t.Way})
			same = strings.Contains(tickets[at].Text, a.markOf(ID(t.Text)))
		}
		if !same && !slices.Contains(a.Became.Beside, number) {
			a.Became.Beside = append(a.Became.Beside, number)
		}
	}
}

// Ends is the end of a beginning. All that was not taken is forgotten but for the sum of its words, so that it does not come up again with the
// next notes, unless the person keeps the draft or has ticked something since they pressed.
func (a *Arrival) Ends(now time.Time) {
	a.Taking, a.Tried, a.Begun, a.State = nil, nil, now, Begun
	for i := range a.Things { // the lead hears where it stands, also when nobody remembers the notes any more
		if t := &a.Things[i]; !t.Became {
			if at := a.liesIn(*t); at != "" && !slices.Contains(RuleFiles, at) { // those it reads anyway
				t.Way, t.Take, t.Became, t.Lies = Stays, true, true, at
			}
		}
	}
	if slices.ContainsFunc(a.Things, func(t Thing) bool { return t.Take && !t.Became && t.Way != NoWay }) {
		a.State = Look
		for i := range a.Things {
			t := &a.Things[i]
			t.New = t.Take && !t.Became
		}
		return
	}
	for i := range a.Files {
		a.Files[i].Held = nil // nobody needs it any more
	}
	if a.Past == nil {
		a.Past = map[string]Kind{}
	}
	stays := []Thing{}
	for _, t := range a.Things {
		if !t.Became {
			a.Past[t.ID] = t.Kind
			continue
		}
		t.In, t.Under, t.New = nil, "", false // where it stood is gone too
		stays = append(stays, t)
	}
	if a.Keep {
		return
	}
	a.Things, a.Files = stays, []File{}
	a.Left, a.Loose, a.Asks, a.Answers = nil, nil, nil, nil
}

// way is where a thing goes.
func (a *Arrival) way(t Thing) Way {
	switch t.Kind {
	case Always:
		return ToPerson
	case Stood:
		return ToLead
	case Order:
		return NoWay
	}
	switch {
	case a.Public && (t.Names || t.Kind == Fact):
		return Inside
	case isRule(t.Kind):
		return ToPull
	}
	return ToTicket // also what is done by the notes, and the person says that it is not
}

// published is a text of the notes as it stands where others read it: a sign that calls somebody calls nobody, and no sign hides what
// comes behind it.
func published(text string) string {
	return strings.NewReplacer("@", "@\u200b", "<!--", "<! --").Replace(oneLine(text))
}
