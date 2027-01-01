package runtime

import (
	"fmt"
	"maps"
	"os"
	"slices"
)

// The projects that a person wants at the top of the page (docs/adr/0064). They go with the person and not with the
// browser, so that a phone and a computer show the same ones.

const (
	mostStars   = 50  // nobody has more projects than these at the top, and a mistake in the page shall not fill the disk
	longestStar = 200 // runes of one name
)

// StarsOf are the names of the projects that this person wants at the top, in their order. nil: they have never chosen any.
func (r *Runtime) StarsOf(person string) []string { return r.Setup().StarsOf[person] }

// KeepStars keeps them. With none of them the top is empty, which is a choice too.
func (r *Runtime) KeepStars(person string, names []string) error {
	kept := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" || len([]rune(name)) > longestStar {
			return SetupRefusal("That is not the name of a project.")
		}
		if !slices.Contains(kept, name) {
			kept = append(kept, name)
		}
	}
	if len(kept) > mostStars {
		return SetupRefusal(fmt.Sprintf("More than %d projects do not fit at the top of the page.", mostStars))
	}
	return r.changeStars(func(of map[string][]string) { of[person] = kept })
}

// starsGoTo gives them to the same person under another ID, see IsNow and WasFirst. Those that they have there already come first.
func (r *Runtime) starsGoTo(was, is string) {
	if _, chose := r.Setup().StarsOf[was]; !chose {
		return
	}
	r.starsChanged(func(of map[string][]string) {
		all := slices.Clone(of[is])
		for _, project := range of[was] {
			if len(all) < mostStars && !slices.Contains(all, project) {
				all = append(all, project)
			}
		}
		of[is] = all
		delete(of, was)
	})
}

// starsEnd forgets those of somebody who was taken out.
func (r *Runtime) starsEnd(person string) {
	if _, chose := r.Setup().StarsOf[person]; chose {
		r.starsChanged(func(of map[string][]string) { delete(of, person) })
	}
}

func (r *Runtime) starsChanged(change func(map[string][]string)) {
	if err := r.changeStars(change); err != nil {
		fmt.Fprintf(os.Stderr, "[people] which projects a person wants at the top cannot be written down: %v\n", err)
	}
}

func (r *Runtime) changeStars(change func(map[string][]string)) error {
	return r.changeSetup(func(s *Setup) error {
		of := maps.Clone(s.StarsOf)
		if of == nil {
			of = map[string][]string{}
		}
		change(of)
		s.StarsOf = of
		return nil
	})
}
