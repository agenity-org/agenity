package ledger

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// Where a ticket stands follows from what happened to it, and from nothing else.
func TestWhereATicketStands(t *testing.T) {
	type did struct {
		kind Kind
		d    Data
	}
	made := did{TicketCreated, Data{}}
	sized, named := did{TicketSized, Data{Points: 3}}, did{TicketReady, Data{}}
	works, merged := did{WorkStarted, Data{}}, did{WorkBuilt, Data{Pull: 9}}
	shut, seen := did{ProofPassed, Data{How: Closed}}, did{ProofPassed, Data{How: Seen}}
	for what, c := range map[string]struct {
		all  []did
		want string
	}{
		"nobody knows of it":                      {[]did{sized}, ""},
		"written down":                            {[]did{made}, Wishes},
		"how it is proven is missing":             {[]did{made, sized}, Wishes},
		"its size is missing":                     {[]did{made, named}, Wishes},
		"both are there":                          {[]did{made, sized, named}, Ready},
		"somebody took the proof out of the text": {[]did{made, sized, named, {TicketReady, Data{Back: true}}}, Wishes},
		"begun":                                      {[]did{made, sized, named, works}, InWork},
		"begun without all that":                     {[]did{made, works}, InWork},
		"put back":                                   {[]did{made, sized, named, works, {WorkLaidDown, Data{How: InWork}}}, Ready},
		"handed in, the old label goes after":        {[]did{made, works, {WorkSubmitted, Data{How: Uat}}, {WorkLaidDown, Data{How: InWork}}}, Unproven},
		"handed in, its pull request is open":        {[]did{made, works, {WorkSubmitted, Data{Pull: 9}}, {WorkSubmitted, Data{How: Uat}}}, InReview},
		"handed in, and offered after that":          {[]did{made, works, {WorkSubmitted, Data{How: Uat}}, {WorkSubmitted, Data{Pull: 9}}}, InReview},
		"offered, handed in and merged":              {[]did{made, works, {WorkSubmitted, Data{Pull: 9}}, {WorkSubmitted, Data{How: Uat}}, merged}, Unproven},
		"handed in, and begun again":                 {[]did{made, works, {WorkSubmitted, Data{How: Uat}}, works}, InWork},
		"closed, and begun without opening it":       {[]did{made, works, shut, works}, Unproven},
		"closed, and its label is taken away":        {[]did{made, works, shut, {WorkLaidDown, Data{How: InWork}}}, Unproven},
		"a pull request is open":                     {[]did{made, works, {WorkSubmitted, Data{Pull: 9}}}, InReview},
		"merged":                                     {[]did{made, works, merged}, Unproven},
		"merged, and its label is taken away":        {[]did{made, works, merged, {WorkLaidDown, Data{How: InWork}}}, Unproven},
		"merged, and a person has put it back":       {[]did{made, sized, named, works, merged, {WorkLaidDown, Data{How: Back}}}, Ready},
		"merged, and begun again":                    {[]did{made, works, merged, works}, InWork},
		"somebody says that it is in":                {[]did{made, works, {WorkSubmitted, Data{How: Completed}}, {WorkLaidDown, Data{How: InWork}}}, Unproven},
		"and takes that back":                        {[]did{made, sized, named, {WorkSubmitted, Data{How: Completed}}, {WorkLaidDown, Data{How: Completed}}}, Ready},
		"closed":                                     {[]did{made, works, shut}, Unproven},
		"closed and never begun":                     {[]did{made, shut}, Unproven},
		"seen":                                       {[]did{made, works, merged, seen}, Proven},
		"seen, and then closed":                      {[]did{made, works, seen, shut}, Proven},
		"closed, and then seen":                      {[]did{made, works, shut, seen}, Proven},
		"it did not work":                            {[]did{made, works, merged, {ProofFailed, Data{}}}, InWork},
		"it did not work at the second look":         {[]did{made, works, merged, seen, {ProofFailed, Data{}}, {TicketReopened, Data{}}, works}, InWork},
		"opened again":                               {[]did{made, sized, named, {WorkSubmitted, Data{How: Completed}}, seen, {TicketReopened, Data{}}}, Ready},
		"opened again while its label says it is on": {[]did{made, works, shut, {TicketReopened, Data{}}}, InWork},
		"set aside":                                  {[]did{made, sized, named, works, {TicketParked, Data{}}}, Parked},
		"set aside and taken up":                     {[]did{made, {TicketParked, Data{}}, works, {TicketParked, Data{Back: true}}}, InWork},
		"nobody wants it":                            {[]did{made, works, {TicketDropped, Data{}}}, ""},
		"nobody wants it, and it is closed":          {[]did{made, works, {TicketDropped, Data{}}, shut}, ""},
		"cut into others":                            {[]did{made, {TicketSplit, Data{Into: []int{2}}}}, ""},
	} {
		events := []Event{event("began", 0, ProofsBegan, noon.Add(-time.Hour), Data{})}
		for i, e := range c.all {
			events = append(events, event(fmt.Sprint(i), 1, e.kind, noon.Add(time.Duration(i)*time.Minute), e.d))
		}
		if is := Tickets(events)[1]; is.Place() != c.want {
			t.Errorf("%s: it stands in %q, and not in %q", what, is.Place(), c.want)
		}
		s := Fold(events, noon.Add(time.Hour))
		if len(s.Days) == 0 {
			continue
		}
		var all []Ticket
		for _, ticket := range s.Tickets {
			all = append(all, ticket)
		}
		last, sums := s.Days[len(s.Days)-1], asCharted(Sums(all))
		if sums[3] != last.Built || sums[4] != last.Proven || sums[0]+sums[1]+sums[2]+sums[3] != last.Left {
			t.Errorf("%s: the board has %+v, and the chart %+v", what, sums, last)
		}
	}
}

// A program that calls everything proven that is closed or merged is wrong from the day on which
// proofs began, and nothing that was drawn before that day changes.
func TestFromWhenOnClosingProvesNothing(t *testing.T) {
	old := []Event{
		event("1", 1, TicketCreated, noon, Data{}), event("2", 1, TicketSized, noon, Data{Points: 5}),
		event("3", 1, ProofPassed, noon.Add(day), Data{How: Closed}),
		event("4", 2, TicketCreated, noon, Data{}), event("5", 2, TicketSized, noon, Data{Points: 3}),
	}
	drawn := Fold(old, noon.Add(2*day))
	if last := drawn.Days[2]; last.Left != 3 || last.Proven != 5 || drawn.FromBefore != 5 {
		t.Fatalf("before that: %+v", last)
	}
	late := event("7", 3, ProofPassed, noon.Add(day+time.Hour), Data{How: Closed}) // closed before, and heard of after it
	late.Learned = noon.Add(4 * day)
	events := append(slices.Clone(old),
		event("6", 0, ProofsBegan, noon.Add(3*day), Data{}),
		event("8", 3, TicketCreated, noon.Add(time.Hour), Data{}), late,
		event("9", 2, ProofPassed, noon.Add(5*day), Data{How: Closed}))
	s := Fold(events, noon.Add(6*day))
	if !reflect.DeepEqual(s.Days[1].Moves, drawn.Days[1].Moves) || s.Days[2].Proven != 5 {
		t.Errorf("the past has moved: %+v", s.Days[:3])
	}
	last := s.Days[6]
	if last.Proven != 7 || last.Built != 3 || last.Left != 3 || s.FromBefore != 7 {
		t.Errorf("a ticket that was closed after it: %+v, %d from before", last, s.FromBefore)
	}
	events = append(events, event("a", 2, ProofPassed, noon.Add(6*day), Data{How: Seen}))
	if s = Fold(events, noon.Add(7*day)); s.Days[7].Left != 0 || s.Days[7].Built != 0 || s.FromBefore != 7 || s.Tickets[2].Proof != Seen {
		t.Errorf("when somebody has seen it work: %+v, %+v", s.Days[7], s.Tickets[2])
	}
}

// Whoever puts a ticket into work and gives it to somebody at once builds nothing. Whoever worked
// at it does, also when somebody else goes on.
func TestToPutATicketIntoWorkIsNoBuilding(t *testing.T) {
	type did struct {
		after time.Duration
		kind  Kind
		by    string
		data  Data
	}
	for says, c := range map[string]struct {
		all  []did
		want string
	}{
		"given a moment later":               {[]did{{0, WorkStarted, "lea", Data{}}, {time.Minute, WorkHandedOver, "", Data{To: "ada"}}}, "ada"},
		"and that one says that it begins":   {[]did{{0, WorkStarted, "lea", Data{}}, {time.Minute, WorkStarted, "ada", Data{}}}, "ada"},
		"an hour later":                      {[]did{{0, WorkStarted, "lea", Data{}}, {time.Hour, WorkHandedOver, "", Data{To: "ada"}}}, "lea ada"},
		"it had the ticket":                  {[]did{{0, WorkStarted, "lea", Data{}}, {time.Minute, WorkHandedOver, "lea", Data{To: "ada", Why: Limit}}}, "lea ada"},
		"it has handed something in":         {[]did{{0, WorkStarted, "lea", Data{}}, {time.Second, WorkSubmitted, "lea", Data{How: Uat}}, {time.Minute, WorkHandedOver, "", Data{To: "ada"}}}, "lea ada"},
		"what it used belongs to the ticket": {[]did{{0, WorkStarted, "lea", Data{}}, {time.Minute, WorkHandedOver, "", Data{To: "ada"}}, {time.Hour, TokensUsed, "lea", Data{Activity: Build}}}, "ada lea"},
		"and that one is very quick":         {[]did{{0, WorkStarted, "lea", Data{}}, {0, WorkSubmitted, "ada", Data{How: Uat}}, {time.Millisecond, WorkHandedOver, "", Data{To: "ada"}}}, "ada"},
		"nobody knows who handed it in":      {[]did{{0, WorkStarted, "lea", Data{}}, {0, WorkSubmitted, "", Data{Pull: 3}}, {time.Millisecond, WorkHandedOver, "", Data{To: "ada"}}}, "lea ada"},
		"it built it before":                 {[]did{{0, WorkStarted, "lea", Data{}}, {time.Hour, WorkSubmitted, "lea", Data{How: Uat}}, {2 * time.Hour, WorkStarted, "lea", Data{}}, {2*time.Hour + time.Minute, WorkHandedOver, "", Data{To: "ada"}}}, "lea ada"},
		"it says twice that it begins":       {[]did{{0, WorkStarted, "lea", Data{}}, {time.Minute, WorkStarted, "lea", Data{}}}, "lea"},
		"nobody gets it":                     {[]did{{0, WorkStarted, "lea", Data{}}}, "lea"},
	} {
		var events []Event
		for i, d := range c.all {
			e := event(fmt.Sprint(i), 1, d.kind, noon.Add(d.after), d.data)
			e.By = By{Agent: d.by}
			events = append(events, e, event(fmt.Sprint("other-", i), 2, WorkStarted, noon.Add(d.after), Data{}))
		}
		var who []string
		for _, w := range Builders(events, 1) {
			who = append(who, w.Agent)
		}
		if got := strings.Join(who, " "); got != c.want {
			t.Errorf("%s: built by %q, and not %q", says, got, c.want)
		}
	}
}

// Another name, another model or another program does not make another one of who built it.
func TestWhoBuiltIt(t *testing.T) {
	by := func(e Event, b By) Event {
		e.By = b
		return e
	}
	ada, ben := By{Agent: "ada", ID: "1", Model: "a-model"}, By{Agent: "ben", ID: "2"}
	events := []Event{
		by(event("1", 1, TicketCreated, noon, Data{}), By{Agent: "lea", ID: "9"}),
		by(event("2", 1, WorkStarted, noon.Add(1*time.Hour), Data{}), ada),
		by(event("3", 1, WorkHandedOver, noon.Add(2*time.Hour), Data{To: "ada", ToModel: "b-model", Why: Limit}), ada),
		by(event("4", 1, TokensUsed, noon.Add(3*time.Hour), Data{Activity: Rework}), ben),
		by(event("5", 1, TokensUsed, noon.Add(3*time.Hour), Data{Activity: Proving}), By{Agent: "eli", ID: "4"}),
		by(event("6", 1, WorkSubmitted, noon.Add(3*time.Hour), Data{Pull: 3}), By{}),
		by(event("7", 2, WorkStarted, noon.Add(4*time.Hour), Data{}), By{Agent: "eli", ID: "4"}),
		by(event("8", 1, WorkSubmitted, noon.Add(5*time.Hour), Data{How: Uat}), By{Person: true}),
	}
	who := Builders(events, 1)
	var got []string
	for _, w := range who {
		got = append(got, fmt.Sprintf("%s %s %s %v", w.Agent, w.ID, w.Model, w.Person))
	}
	if want := []string{"ada 1 a-model false", "ben 2  false", "  " + " true"}; !slices.Equal(got, want) {
		t.Errorf("who built it: %q, and not %q", got, want)
	}
	for _, c := range []struct {
		who   By
		built bool
	}{
		{ada, true}, {By{Agent: "ada", ID: "77"}, true}, {By{Agent: "somebody-new", ID: "1"}, true}, {ben, true},
		{By{Agent: "eli", ID: "4"}, false}, {By{Agent: "lea", ID: "9"}, false}, {By{Agent: "eli"}, false},
	} {
		if Built(who, c.who) != c.built {
			t.Errorf("%+v built it: %v", c.who, !c.built)
		}
	}
	if who := Builders(events[:1], 1); who != nil {
		t.Errorf("nobody has built it, and there are %+v", who)
	}
}

// The rule of the type with which the work began stays, whatever label whoever builds it, or somebody unknown, gives it later.
func TestTheRuleOfTheBeginningStays(t *testing.T) {
	ann, lea := By{Agent: "ann", ID: "1"}, By{Agent: "lea", ID: "2"}
	at := func(hour int, kind Kind, by By, d Data) Event {
		e := event(fmt.Sprint(hour), 1, kind, noon.Add(time.Duration(hour)*time.Hour), d)
		e.By = by
		return e
	}
	bug := []Event{at(0, TicketCreated, lea, Data{}), at(1, TicketTyped, lea, Data{Type: "story"}), at(2, TicketTyped, ann, Data{Type: "bug"}), at(3, WorkStarted, ann, Data{})}
	for _, c := range []struct {
		when string
		then []Event
		want string
	}{
		{"nobody changes it", nil, "bug"},
		{"whoever builds it", []Event{at(4, TicketTyped, ann, Data{Type: "spike"})}, "bug"},
		{"somebody unknown, with a label at the server", []Event{at(4, TicketTyped, By{}, Data{Type: "spike"})}, "bug"},
		{"one who does not build it", []Event{at(4, TicketTyped, lea, Data{Type: "spike"})}, "spike"},
		{"one who does not build it takes the label away, and somebody unknown gives another", []Event{at(4, TicketTyped, lea, Data{WasType: "bug"}), at(5, TicketTyped, By{}, Data{Type: "spike"})}, "bug"},
		{"the person", []Event{at(4, TicketTyped, By{Person: true}, Data{Type: "spike"})}, "spike"},
		{"one who builds a part of it later", []Event{at(4, TicketTyped, lea, Data{Type: "spike"}), at(5, TokensUsed, lea, Data{Activity: Build, Calls: 1})}, "bug"},
	} {
		if got := Began(append(slices.Clone(bug), c.then...), 1); got != c.want {
			t.Errorf("%s: it began as a %s, and not as a %s", c.when, got, c.want)
		}
	}
}

func TestAnotherChangeWentThroughIt(t *testing.T) {
	for _, c := range []struct {
		when string
		e    Event
		want bool
	}{
		{"another one is merged", event("1", 2, WorkBuilt, noon.Add(time.Hour), Data{Pull: 5}), true},
		{"a push without a ticket is green", event("1", 0, RoundGreen, noon.Add(time.Hour), Data{}), true},
		{"it is red", event("1", 0, RoundRed, noon.Add(time.Hour), Data{How: "test"}), false},
		{"it was before", event("1", 2, WorkBuilt, noon.Add(-time.Hour), Data{Pull: 5}), false},
		{"it is its own", event("1", 1, WorkBuilt, noon.Add(time.Hour), Data{Pull: 5}), false},
		{"another one is only handed in", event("1", 2, WorkSubmitted, noon.Add(time.Hour), Data{Pull: 5}), false},
	} {
		if got := Through([]Event{c.e}, 1, noon); got != c.want {
			t.Errorf("%s: %v", c.when, got)
		}
	}
}

func TestTheWayOfATicket(t *testing.T) {
	var events []Event
	add := func(kind Kind, agent string, d Data) {
		e := event(fmt.Sprintf("%02d", len(events)), 1, kind, noon.Add(time.Duration(len(events))*time.Hour), d)
		if e.By.Agent = agent; kind == ProofsBegan || kind == DeployDone {
			e.Ticket = 0
		}
		events = append(events, e)
	}
	add(ProofsBegan, "", Data{})
	add(TicketCreated, "lea", Data{})
	add(TicketReady, "lea", Data{})
	add(TicketSized, "lea", Data{Points: 5})
	add(WorkStarted, "ada", Data{})
	add(TokensUsed, "ada", Data{Activity: Build})
	add(WorkSubmitted, "ada", Data{Pull: 4})
	add(WorkSubmitted, "ada", Data{How: Uat})
	add(WorkLaidDown, "", Data{How: InWork})
	add(ReviewPassed, "ben", Data{})
	add(WorkBuilt, "", Data{Pull: 4})
	add(ProofAsked, "lea", Data{To: "eli"})
	add(ProofFailed, "eli", Data{})
	add(WorkStarted, "ada", Data{})
	add(WorkBuilt, "", Data{Pull: 5})
	add(DeployDone, "", Data{Tickets: []int{1}})
	add(ProofPassed, "eli", Data{How: Seen})
	add(ProofPassed, "eli", Data{How: Closed})
	var got []string
	for _, s := range Marks(events, 1) {
		got = append(got, strings.TrimSpace(s.Step+" "+s.By.Agent))
	}
	want := []string{"wishes lea", "ready lea", "work ada", "review ada", "read ben", "merged", "built", "returned eli", "merged", "built", "rolled_out", "proven eli"}
	if !slices.Equal(got, want) {
		t.Errorf("its way is %q, and not %q", got, want)
	}
	if way := Marks(events, 2); way != nil {
		t.Errorf("nobody knows of the other one: %+v", way)
	}
}

// Each type has a rule of its own.
func TestEachTypeHasItsRule(t *testing.T) {
	said := map[string]string{}
	for _, kind := range Types {
		says := RuleOf(kind).Says
		if Colour(kind) == "" || !strings.HasSuffix(says, ".") || said[says] != "" {
			t.Errorf("%s: %q, as %s", kind, says, said[says])
		}
		said[says] = kind
		if r := RuleOf(kind); r.Needs() == "" && r.After == 0 && !r.Goes {
			t.Errorf("a %s is proven by words alone", kind)
		}
	}
	if len(Types) != 13 || RuleOf("") != RuleOf("story") {
		t.Errorf("%d types, and without a type it is no story", len(Types))
	}
}

// The way of a ticket has only steps that the project has: where nobody merges, nobody waits for it.
func TestTheStepsAreThoseOfTheProject(t *testing.T) {
	var log []Event
	for _, now := range []struct {
		happens Event
		want    string
	}{
		{Event{Kind: TicketCreated}, "wishes ready work proven"},
		{Event{Kind: WorkBuilt}, "wishes ready work proven"}, // closed at the server, without a pull request
		{Event{Kind: WorkSubmitted, Data: Data{Pull: 3}}, "wishes ready work merged proven"},
		{Event{Kind: RoundRed}, "wishes ready work checked merged proven"},
		{Event{Kind: ReviewPassed}, "wishes ready work checked read merged proven"},
		{Event{Kind: DeployDone}, "wishes ready work checked read merged rolled_out proven"},
	} {
		if log = append(log, now.happens); strings.Join(Steps(log), " ") != now.want {
			t.Errorf("after %s it is %v and not %s", now.happens.Kind, Steps(log), now.want)
		}
	}
}

// Who is asked to look has nothing to look at any more once somebody works on the ticket again.
func TestNobodyLooksAtWhatIsBuiltAgain(t *testing.T) {
	for what, again := range map[string]Event{
		"begun": {Kind: WorkStarted}, "put back": {Kind: WorkLaidDown, Data: Data{How: Back}}, "opened": {Kind: TicketReopened}, "seen not to work": {Kind: ProofFailed},
	} {
		log := []Event{{Kind: TicketCreated}, {Kind: WorkStarted}, {Kind: WorkSubmitted, Data: Data{How: Uat}}, {Kind: ProofAsked, Data: Data{How: Person}}, again}
		for i := range log {
			log[i].ID, log[i].Ticket, log[i].At = fmt.Sprint(i), 1, noon.Add(time.Duration(i)*time.Minute)
		}
		if before := Tickets(log[:4])[1]; before.Asked != Person || before.Place() != Unproven {
			t.Fatalf("it does not wait for the person: %+v", before)
		}
		if after := Tickets(log)[1]; after.Asked != "" || after.Place() == Unproven {
			t.Errorf("%s: %q is still asked, and it lies in %s", what, after.Asked, after.Place())
		}
	}
}
