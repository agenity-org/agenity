package runtime

import (
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// Who carries the roles, what each one costs, and what a lead has back when a helper is gone.
func TestTheRolesAndTheCostOfAProject(t *testing.T) {
	r := planHouse(t)
	lead := someLead(t, r)
	if _, err := startsOne(t, r, lead, "keeper", "house/big"); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	d := r.wantedLocked("keeper")
	d.spec.Carries = []string{"finance-manager", "scrum-master"}
	id := d.id
	r.mu.Unlock()
	has := func(name, role string) bool {
		for _, one := range r.Carried()[name] {
			if one == role {
				return true
			}
		}
		return false
	}
	if !has("keeper", "finance-manager") || has("lead", "finance-manager") || has("lead", "scrum-master") || !has("lead", "tech-lead") || !has("lead", "qa-engineer") {
		t.Errorf("who has which role: %v", r.Carried())
	}
	if text := rolesText(r.asItIs(SpawnSpec{Name: "lead", AgentSlug: "coder"})); strings.Contains(text, "Finance Manager") || !strings.Contains(text, "**Tech Lead**") {
		t.Errorf("the lead reads about its roles:\n%s", text)
	}

	r.CountModel(ModelCall{Model: register.Model{ID: "big", Price: &register.Price{In: 5, Out: 50}}, agent: id, above: []string{lead.ID}}, Spent{In: 1_000_000, Out: 100_000})
	r.mu.Lock()
	r.worthLocked(d, 1.5)  // its first note
	r.worthLocked(d, 2)    // and the next one
	r.worthLocked(d, 0.25) // a new conversation begins at nothing
	r.mu.Unlock()
	e := r.Economy(Everybody(), nil)
	if len(e.Agents) != 2 {
		t.Fatalf("%+v", e.Agents)
	}
	if one := e.Agents[0]; one.Name != "keeper" || one.USD != 10 || one.Worth != 2.25 || one.Model != "house/big" || len(one.Roles) != 2 {
		t.Errorf("the helper: %+v", one)
	}
	if one := e.Agents[1]; one.Name != "lead" || one.Below != 10 || one.USD != 0 {
		t.Errorf("the lead: %+v", one)
	}
	if e := r.Economy(Reach{known: map[string]bool{"keeper": true}}, nil); len(e.Agents) != 1 {
		t.Errorf("an agent of another project hears what others cost: %+v", e.Agents)
	}

	if err := r.Stop("keeper"); err != nil {
		t.Fatal(err)
	}
	if !has("lead", "finance-manager") {
		t.Error("the role is lost with its agent")
	}
}

func TestHowLongASubscriptionLasts(t *testing.T) {
	r := &Runtime{}
	r.shifts.rules = usualShiftRules
	now := time.Unix(1_800_000_000, 0)
	q := quota{Reset: now.Add(4 * time.Hour), Seen: []reading{{now.Add(-10 * time.Minute), 40, 1}, {now, 60, 1}}}
	full := func(used float64) *FullOf { return &FullOf{Used: used, Reset: &q.Reset} }
	if left := r.leftOf(now, q, full(60), 1); left.Lasts < 15 || left.Lasts > 21 {
		t.Errorf("40 per cent at 2 in a minute: %+v", left)
	}
	q.Seen[0].Used = 59
	if left := r.leftOf(now, q, full(60), 1); left.Lasts != 0 && time.Duration(left.Lasts)*time.Minute > 4*time.Hour {
		t.Errorf("it says how long it lasts beyond its reset: %+v", left)
	}
	if left := r.leftOf(now, q, nil, 1); left != nil {
		t.Errorf("nobody knows how full it is: %+v", left)
	}
	if usd, known := readWorth("1800000000,23.5,1738425600,41,1738857600,1.25"); !known || usd != 1.25 {
		t.Errorf("the worth of a conversation: %v %v", usd, known)
	}
	for _, note := range []string{"1,2,3,4,5", "1,2,3,4,5,", "1,2,3,4,5,-1", "1,2,3,4,5,NaN", "1,2,3,4,5,1e999"} {
		if _, known := readWorth(note); known {
			t.Errorf("%q has a worth", note)
		}
	}
}

// What is left of a week when the next one begins is lost.
func TestTheWeekThatEndsFirstIsUsedFirst(t *testing.T) {
	h := newShiftHouse(t)
	signedIn(t, h.state, "late")
	signedIn(t, h.state, "soon")
	signedIn(t, h.state, "tight")
	now := time.Now()
	for name, m := range map[string]meter{
		"late":  {Week: quota{Reset: now.Add(5 * 24 * time.Hour), Seen: []reading{{now, 5, 1}}}},
		"soon":  {Week: quota{Reset: now.Add(24 * time.Hour), Seen: []reading{{now, 50, 1}}}},
		"tight": {Week: quota{Reset: now.Add(2 * time.Hour), Seen: []reading{{now, 85, 1}}}},
	} {
		h.r.mu.Lock()
		*h.r.shifts.meterOf(name) = m
		h.r.mu.Unlock()
	}
	var got []string
	for _, s := range h.r.rooms(now) {
		got = append(got, s.id)
	}
	if all := strings.Join(got, " "); !strings.HasPrefix(all, "soon late ") || !strings.HasSuffix(all, " tight") {
		t.Errorf("the order is %s", all)
	}
}
