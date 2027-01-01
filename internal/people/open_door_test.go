package people

import "testing"

// Who is here only because a sign-in service knows them, and whom somebody here has added or given a link.
func TestWhoIsHereByTheOpenDoor(t *testing.T) {
	dir := t.TempDir()
	p := open(t, dir, "")
	if p.ByOpenDoor("p-unknown") || p.ByOpenDoor("") {
		t.Error("without a sign-in service there is an open door")
	}
	_, link := letIn(t, p, "Grace")
	if err := p.Uses(at); err != nil {
		t.Fatal(err)
	}
	must := func(id string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	added := func(name string) string {
		t.Helper()
		one, err := p.Prepare(name, name+"@example.org")
		if err != nil {
			t.Fatal(err)
		}
		return one.ID
	}
	open := map[string]bool{
		"":          false, // the first person
		"p-unknown": true,
		link:        false,
		must(p.Comes(there("eve"), Door{Anybody: true})): true,
		sends(t, p, "", asSent("waits")).Person.ID:       true,
		added("boss"): false,
	}
	sends(t, p, "", asSent("came"))
	open[must(p.Comes(there("came"), Door{}))] = true
	added("both") // somebody here has added them, and the service sends them too
	sends(t, p, "", asSent("both"))
	open[must(p.Comes(there("both"), Door{}))] = false

	for when, p := range map[string]*People{"now": p, "after a restart": reopen(t, dir, "")} {
		if when != "now" {
			if err := p.Uses(at); err != nil {
				t.Fatal(err)
			}
		}
		for id, want := range open {
			if got := p.ByOpenDoor(id); got != want {
				who, _ := p.Get(id)
				t.Errorf("%s: %q (%s): %v, want %v", when, id, who.Name, got, want)
			}
		}
	}
}
