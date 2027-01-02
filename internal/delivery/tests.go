package delivery

import (
	"cmp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// What a change does to the tests of a project (docs/adr/0049). Which tests a file has, the kit of its
// language says. Nothing of the project runs for that.

// changed is a file that is not as it is on the main branch.
type changed struct {
	name        string
	was, is     []byte
	wasID, isID string // of the objects in git
	had         bool   // the main branch has it
	has         bool   // it is there after the change
	link        bool   // it is no file after the change, and is says where it leads
	large       bool   // one of the two is too large to be read here
}

// weaker names the tests that are gone and those that are switched off. Only changed files count: in
// the others all is as it was.
func weaker(k kits.Set, files []changed) (all []Change) {
	was, is := map[string][]kits.Test{}, map[string][]kits.Test{}
	for _, f := range files {
		if f.large {
			if f.had && k.IsTest(f.name) {
				all = append(all, Change{Kind: Unread, File: f.name, Print: kits.Hashed(string(Unread), f.name, f.wasID, f.isID)})
			}
			continue
		}
		for _, one := range k.Tests(f.name, string(f.was)) {
			was[one.Name] = append(was[one.Name], one)
		}
		now := f.is
		if f.link { // no runner follows it to tests that count here
			now = nil
		} else if its := k.Source(f.name); f.has && its != nil && its.Unread != nil && its.Unread(f.name, string(f.is)) {
			now = f.was // nobody can read it. The check says so, and nothing else is to be said about it
		}
		for _, one := range k.Tests(f.name, string(now)) {
			is[one.Name] = append(is[one.Name], one)
		}
	}
	marks := func(tests []kits.Test) (n int) {
		for _, one := range tests {
			n += len(one.Off)
		}
		return n
	}
	fresh := map[string]int{} // what the tests under a new name do, and how many do the same
	for name, tests := range is {
		for _, one := range tests[min(len(was[name]), len(tests)):] {
			if len(one.Off) == 0 {
				fresh[one.Same]++
			}
		}
	}
	for name, before := range was {
		now := is[name]
		slices.SortStableFunc(before, func(a, b kits.Test) int { // of several with one name those are gone that nobody finds again
			found := func(it kits.Test) int {
				if slices.ContainsFunc(now, func(one kits.Test) bool { return one.Same == it.Same }) {
					return 0
				}
				return 1
			}
			return found(a) - found(b)
		})
		for _, one := range before[min(len(now), len(before)):] {
			if fresh[one.Same] > 0 { // it has another name now
				fresh[one.Same]--
				continue
			}
			all = append(all, Change{Kind: Removed, File: one.File, What: one.Name, Print: kits.Hashed(string(Removed), one.Name, one.Same)})
		}
		if len(now) > 0 && marks(now) > marks(before[:min(len(now), len(before))]) {
			at := slices.IndexFunc(now, func(one kits.Test) bool { return len(one.Off) > 0 })
			all = append(all, Change{Kind: SwitchedOff, File: now[at].File, What: name, Print: kits.Hashed(string(SwitchedOff), name, now[at].Same, strings.Join(now[at].Off, " "))})
		}
	}
	slices.SortFunc(all, func(a, b Change) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.File, b.File), cmp.Compare(a.What, b.What), cmp.Compare(a.Print, b.Print))
	})
	return all
}
