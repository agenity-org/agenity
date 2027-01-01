package rights

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// holds is all that a book has, as a text: two books with the same text let everybody do the same.
func (b *Book) holds() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var all []string
	note := func(what ...string) { all = append(all, strings.Join(what, " ")) }
	for id, one := range b.access.roles {
		note("role", id, one.Name, fmt.Sprint(one.Can))
	}
	for id, one := range b.access.groups {
		note("group", id, one.Source, one.Name, "has", one.persons())
	}
	for id, one := range b.access.grants {
		note("grant", id, one.Kind, one.Who, one.Role, one.Scope, one.Project, "by", one.By, fmt.Sprint(one.Until.Unix()))
	}
	for who, made := range b.access.signIns {
		note("sign-in", who, fmt.Sprint(made.UnixMilli()))
	}
	for project, in := range b.in {
		for _, one := range in {
			note("in", project, one.Person, one.Mail, string(one.May), "by", one.By)
		}
	}
	for project, looks := range b.looks {
		for _, one := range looks {
			if time.Now().Before(one.Until) {
				note("look", project, one.Person)
			}
		}
	}
	slices.Sort(all)
	return strings.Join(all, "\n")
}

// What was taken away while the database could not be written is written with the next change, or by itself a minute later: then a start
// reads what holds here, and each change stands in the history once.
func TestWhatCouldNotBeWrittenDownIsWrittenLater(t *testing.T) {
	type house struct {
		*Book
		role, grant, group string
		now                time.Time
	}
	in := []string{"shop"}
	for name, one := range map[string]struct {
		not  func(h house) error // what cannot be written down
		next func(h house) error
		gone string // who has nothing in the shop from then on
	}{
		"a role is taken back, and then it ends": {
			func(h house) error { return second(h.TakesBack(h.grant, "ada", in)) },
			func(h house) error { return second(h.EndRole(h.role, "", "", in)) }, "eve",
		},
		"a role is taken back, and another one gets it": {
			func(h house) error { return second(h.TakesBack(h.grant, "ada", in)) },
			func(h house) error {
				return third(h.Gives(Grant{Kind: ToPerson, Who: "max", Role: h.role, Scope: ForProject, Project: "shop", By: "ada"}, "", in))
			}, "eve",
		},
		"a role has an end": {
			func(h house) error { time.Sleep(time.Hour); synctest.Wait(); return ErrNotKept },
			func(h house) error { return second(h.EndRole(h.role, "", "", in)) }, "eve",
		},
		"somebody leaves a group": {
			func(h house) error { return third(h.ChangeGroup(h.group, nil, nil, []string{"bob"}, "ada", in)) },
			func(h house) error {
				name := "Engineers"
				return third(h.ChangeGroup(h.group, &name, []string{"max"}, nil, "ada", in))
			}, "bob",
		},
		"a sign-in names a new group": {
			func(h house) error { return second(h.SignedIn("bob", "", []string{"new"}, h.now)) },
			func(h house) error { return second(h.SignedIn("max", "", []string{"new"}, h.now)) }, "",
		},
		"a sign-in names a group no more": {
			func(h house) error { return second(h.SignedIn("carl", "", nil, h.now.Add(time.Minute))) },
			func(h house) error { return second(h.SignedIn("carl", "", []string{"all"}, h.now.Add(2*time.Minute))) }, "",
		},
		"somebody leaves a project": {
			func(h house) error { return h.LetGo("shop", "zoe", "", "ada") },
			func(h house) error { return h.Begins("site", "ada") }, "zoe",
		},
		"somebody leaves Agenity while they look into a project": {
			func(h house) error {
				return second(h.Leaves("carl", "", false, in, noHeir, func() error { return nil }))
			},
			func(h house) error { return h.Begins("site", "ada") }, "carl",
		},
	} {
		for _, when := range []string{"with the next change", "by itself"} {
			t.Run(name+" "+when, func(t *testing.T) {
				d := onDisk(t)
				synctest.Test(t, func(t *testing.T) {
					h := house{Book: aBook(t, d), now: time.Now()}
					ok(t, h.Begins("shop", "ada"))
					ok(t, h.Let("shop", Who{Person: "zoe", May: Orders, By: "ada"}))
					h.role, h.group = aRole(t, h.Book, "Reader", reader), aGroup(t, h.Book, "Eng", "bob")
					_, is, err := h.Gives(Grant{Kind: ToPerson, Who: "eve", Role: h.role, Scope: ForProject, Project: "shop", Until: h.now.Add(time.Hour), By: "ada"}, "", in)
					ok(t, err)
					h.grant = is.ID
					ok(t, third(h.Gives(Grant{Kind: ToGroup, Who: h.group, Role: string(Orders), Scope: ForProject, Project: "shop", By: "ada"}, "", in)))
					ok(t, second(h.SignedIn("carl", "", []string{"all"}, h.now)))
					ok(t, third(h.Gives(Grant{Kind: ToPerson, Who: "carl", Role: aRole(t, h.Book, "Auditor", OpenProject), Scope: ForAll}, "", in)))
					ok(t, second(h.Look("shop", "carl", "a check")))

					d.broken.Store(true)
					if err := one.not(h); !errors.Is(err, ErrNotKept) {
						t.Fatalf("it was written down all the same: %v", err)
					}
					d.broken.Store(false)
					if when == "by itself" {
						time.Sleep(againIn + time.Second)
						synctest.Wait()
					} else {
						ok(t, one.next(h))
					}
					if h.unwritten != nil {
						t.Error("something is still not written down")
					}
					now, later := h.holds(), aBook(t, d).holds()
					if now != later {
						t.Errorf("here holds\n%s\nand a start reads\n%s", now, later)
					}
					if one.gone != "" && h.Of("shop", one.gone) != 0 {
						t.Errorf("%s has %q", one.gone, h.Of("shop", one.gone))
					}
					all, err := h.Changes("shop")
					ok(t, err)
					n := 0
					for _, c := range all {
						if c.Person == one.gone && c.Now == None {
							n++
						}
					}
					if want := map[string]int{"eve": 1, "zoe": 1}[one.gone]; n != want {
						t.Errorf("that %s has less stands in the history %d times, want %d: %+v", one.gone, n, want, all)
					}
				})
			})
		}
	}
}

// Nobody can tell whether a write went through whose answer is an error. What was refused then does not hold, and a start after the next
// change does not read it.
func TestAWriteThatMayHaveGoneThrough(t *testing.T) {
	b := twoProjects(t)
	d := b.repo.(*disk)
	role := aRole(t, b, "Auditor", OpenProject)
	for name, one := range map[string]func() error{
		"a role is given": func() error {
			return third(b.Gives(Grant{Kind: ToPerson, Who: "eve", Role: role, Scope: ForAll}, "", both))
		},
		"somebody is let in":          func() error { return b.Let("shop", Who{Person: "eve", May: Owns, By: "ada"}) },
		"a project begins":            func() error { return b.Begins("new", "eve") },
		"a project gets another name": func() error { return b.Renamed("shop", "store") },
	} {
		t.Run(name, func(t *testing.T) {
			before := b.holds()
			d.answers = errDisk
			if err := one(); !errors.Is(err, errDisk) || errors.Is(err, ErrNotKept) {
				t.Fatalf("it says %v", err)
			}
			d.answers = nil
			if now := b.holds(); now != before {
				t.Errorf("it holds: %s", now)
			}
			ok(t, second(b.MakeGroup(name, nil, "")))
			if now, later := b.holds(), aBook(t, d).holds(); now != later {
				t.Errorf("here holds\n%s\nand a start reads\n%s", now, later)
			}
		})
	}
}

// As long as it cannot be written down it is tried again, and another name of a project waits for it.
func TestUntilItIsWrittenDown(t *testing.T) {
	d := onDisk(t)
	synctest.Test(t, func(t *testing.T) {
		b := aBook(t, d)
		ok(t, b.Begins("shop", "ada"))
		ok(t, b.Let("shop", Who{Person: "bob", May: Orders}))
		d.broken.Store(true)
		if err := b.LetGo("shop", "bob", "", "ada"); !errors.Is(err, ErrNotKept) {
			t.Fatal(err)
		}
		time.Sleep(3 * againIn)
		synctest.Wait()
		if err := b.Renamed("shop", "store"); !errors.Is(err, errDisk) || !b.Known("shop") || b.Known("store") {
			t.Errorf("the project has another name: %v", err)
		}
		d.broken.Store(false)
		ok(t, b.Renamed("shop", "store"))
		is(t, b, "store", "ada owns")
		if now, later := b.holds(), aBook(t, d).holds(); now != later {
			t.Errorf("here holds\n%s\nand a start reads\n%s", now, later)
		}
	})
}

// Whatever happens in whatever order while the database fails now and then, or answers that it has failed although it has not: after the next
// write that works a start reads what holds here.
func TestWhateverFailsAStartReadsWhatHolds(t *testing.T) {
	people := []string{"", "ada", "bob", "carl", "dan", "eve"}
	rounds, steps, failed := 60, 40, 0
	for seed := range rounds {
		r := rand.New(rand.NewPCG(uint64(seed), 7))
		d := onDisk(t)
		b := aBook(t, d)
		live, at := []string{}, time.Now().UTC().Truncate(time.Second)
		var said []string
		one := func(all []string) string {
			if len(all) == 0 {
				return "none"
			}
			return all[r.IntN(len(all))]
		}
		grant := func() string {
			all := b.Grants(live)
			if len(all) == 0 {
				return ""
			}
			return all[r.IntN(len(all))].ID
		}
		role := func() string {
			all := b.Roles()
			return all[r.IntN(len(all))].ID
		}
		group := func() string {
			all := b.Groups()
			if len(all) == 0 {
				return ""
			}
			return all[r.IntN(len(all))].ID
		}
		until := func() (at time.Time) {
			if r.IntN(3) == 0 {
				at = time.Now().Add(time.Duration(1+r.IntN(5)) * time.Hour)
			}
			return at
		}
		gives := func(instead string) error {
			is := Grant{Role: role(), Scope: ForAll, By: "", Until: until()}
			if r.IntN(2) == 0 {
				is.Scope, is.Project = ForProject, one(live)
			}
			switch r.IntN(3) {
			case 0:
				is.Kind, is.Who = ToPerson, one(people[1:])
			case 1:
				is.Kind, is.Who = ToMail, one(people[1:])+"@example.org"
			default:
				is.Kind, is.Who = ToGroup, group()
			}
			return third(b.Gives(is, instead, live))
		}
		acts := []struct {
			name string
			do   func() error
		}{
			{"begins", func() error {
				name := one([]string{"shop", "site", "hat", "pan"})
				if slices.Contains(live, name) {
					return nil
				}
				err := b.Begins(name, one(people))
				if err == nil {
					live = append(live, name)
				}
				return err
			}},
			{"ends", func() error {
				name := one(live)
				if name == "none" || len(live) < 2 {
					return nil
				}
				live = slices.DeleteFunc(live, func(is string) bool { return is == name })
				return b.Ends(name, "")
			}},
			{"renamed", func() error {
				was, now := one(live), one([]string{"shop", "site", "hat", "pan", "cup"})
				if was == "none" || slices.Contains(live, now) {
					return nil
				}
				err := b.Renamed(was, now)
				if err == nil {
					live[slices.Index(live, was)] = now
				}
				return err
			}},
			{"let", func() error {
				if len(live) == 0 {
					return nil
				}
				return b.Let(one(live), Who{Person: one(people), May: Set(one([]string{"owns", "orders", "looks"})), By: ""})
			}},
			{"let go", func() error { return b.LetGo(one(live), one(people), "", "") }},
			{"gives", func() error { return gives("") }},
			{"changes", func() error { return gives(grant()) }},
			{"takes back", func() error { return second(b.TakesBack(grant(), "", live)) }},
			{"makes a role", func() error {
				return second(b.MakeRole(fmt.Sprint("role ", r.IntN(4)), SeeProject|ReadHistory|[]Can{0, OpenProject, ChangeUsers}[r.IntN(3)], ""))
			}},
			{"changes a role", func() error {
				can, name := SeeProject|[]Can{0, ReadHistory, OpenProject}[r.IntN(3)], fmt.Sprint("role ", r.IntN(4))
				return second(b.ChangeRole(role(), &name, &can, "", live))
			}},
			{"ends a role", func() error { return second(b.EndRole(role(), one([]string{"", "looks", "orders"}), "", live)) }},
			{"makes a group", func() error { return second(b.MakeGroup(fmt.Sprint("Group ", r.IntN(3)), []string{one(people)}, "")) }},
			{"changes a group", func() error {
				name := fmt.Sprint("Group ", r.IntN(4))
				return third(b.ChangeGroup(group(), &name, []string{one(people)}, []string{one(people)}, "", live))
			}},
			{"ends a group", func() error { return second(b.EndGroup(group(), "")) }},
			{"signs in", func() error {
				at = at.Add(time.Duration(r.IntN(3)-1) * time.Second)
				return second(b.SignedIn(one(people), "", [][]string{nil, {"/a"}, {"/a", "/b"}, {"/b", "/B"}}[r.IntN(4)], at))
			}},
			{"comes", func() error { who := one(people[1:]); return second(b.Came(who, who+"@example.org")) }},
			{"becomes", func() error { return b.Becomes(one(people[1:]), one(people)) }},
			{"leaves", func() error {
				return second(b.Leaves(one(people[1:]), "", r.IntN(2) == 0, live, func(string) string { return "" }, func() error { return nil }))
			}},
			{"looks", func() error { return second(b.Look(one(live), one(people), "a check")) }},
			{"forgets", func() error { return second(b.Forgets(one(people[1:])+"@example.org", "")) }},
			{"before", func() error { return b.FromBefore(map[string][]string{one([]string{"shop", "site"}): {"bob", "eve"}}) }},
		}
		for range steps {
			broken := r.IntN(4) == 0
			d.broken.Store(broken)
			if d.answers = nil; !broken && r.IntN(4) == 0 {
				d.answers = errDisk
			}
			act := acts[r.IntN(len(acts))]
			err := act.do()
			said = append(said, fmt.Sprintf("%s (broken %v, answers %v): %v", act.name, broken, d.answers != nil, err))
			if r.IntN(5) != 0 {
				continue
			}
			d.broken.Store(false)
			d.answers = nil
			b.change.Lock()
			if b.unwritten != nil {
				failed++
			}
			err = b.catchesUp()
			b.change.Unlock()
			if err != nil {
				t.Fatalf("seed %d: with a disk that works it cannot be written down: %v\n%s", seed, err, strings.Join(said, "\n"))
			}
			again, err := Open(t.Context(), d)
			if err != nil {
				t.Fatalf("seed %d: it does not start: %v\n%s", seed, err, strings.Join(said, "\n"))
			}
			if now, later := b.holds(), again.holds(); now != later {
				t.Fatalf("seed %d: here holds\n%s\nand a start reads\n%s\nafter\n%s", seed, now, later, strings.Join(said, "\n"))
			}
		}
	}
	if failed < rounds {
		t.Errorf("the test is wrong: only %d times was something not written down", failed)
	}
}
