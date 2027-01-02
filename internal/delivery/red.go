package delivery

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/kits"
)

// Has anybody seen the new tests of a push red (docs/adr/0049, 4)? They run without the change, and then
// with a program that is broken on purpose. One that says yes even then notices nothing. How a program in
// a language is broken, and how a few of its tests run by their names, the kit of that language says.

// newTest is a new test, or one that is different.
type newTest struct {
	kits.Test
	stack string
	isNew bool // the main branch has none of its name
	// spared: a green one is no sign here, because nothing breaks what it looks at. Nobody has seen it red
	// then, and nobody says that it cannot be.
	spared bool
}

// newTests are the tests that changed files have and the main branch does not have like this. One that has
// only moved, or has another name, is none.
func newTests(k kits.Set, files []changed) (all []newTest) {
	had, named := map[string]int{}, map[string]bool{}
	key := func(one kits.Test) string { return k.Language(one.File) + " " + one.Same }
	for _, f := range files {
		for _, one := range k.Tests(f.name, string(f.was)) {
			had[key(one)]++
			named[k.Language(f.name)+" "+one.Name] = true
		}
	}
	var left []newTest
	for _, f := range files {
		if !f.has || f.link || f.large {
			continue
		}
		before := k.Tests(f.name, string(f.was))
		for _, one := range k.Tests(f.name, string(f.is)) {
			if had[key(one)] > 0 && slices.ContainsFunc(before, func(old kits.Test) bool { return old.Name == one.Name && old.Same == one.Same }) {
				had[key(one)]--
				continue
			}
			left = append(left, newTest{Test: one, stack: k.Language(f.name), isNew: !named[k.Language(f.name)+" "+one.Name]})
		}
	}
	for _, one := range left {
		its := k.For(one.stack)
		switch {
		case had[key(one.Test)] > 0:
			had[key(one.Test)]--
		case len(one.Off) > 0: // it does not run at all, and whoever switched it off is asked for that
		case its != nil && its.Shows != nil && its.Shows(one.Name):
		default:
			all = append(all, one)
		}
	}
	return all
}

// breaking is one way to break a program: these files are different, and the tests get this in their
// surroundings.
type breaking struct {
	files []laid
	env   string
}

// proof is what a round needs for that. It is read before anything of the change runs.
type proof struct {
	kits    kits.Set
	all     []*newTest
	before  []laid          // what the change did, but for the tests and what runs them, as the main branch has it
	changed map[string]bool // the languages of the program in which it did something
	after   []laid          // the files of before and of broken as the change has them
	broken  map[string][]breaking
	names   map[string][]string // the files of broken
	texts   map[string]string   // the sources and the settings of the runners, after the change
	check   func() string       // all that the check of the project comes to
}

// product says whether a source file belongs to the program itself, and not to its tests or its tools.
func product(k kits.Set, name string) bool {
	return k.Language(name) != "" && !k.IsTest(name) && !k.Helps(name) && !notOurs.MatchString(name) && !k.OfTools(name)
}

// ofRunner says whether a file belongs to the tests and to what runs them, and not to the program.
func ofRunner(k kits.Set, name string) bool {
	rule := ruleOf(k, name)
	return k.IsTest(name) || k.Helps(name) || k.RunsWith(name) || rule != nil && rule != &scripts
}

func (r *Rounds) proves(ctx context.Context, k kits.Set, tree string, c compared) (p proof, err error) {
	p.kits = k
	if len(c.tests) == 0 {
		return p, nil
	}
	ctx, cancel := context.WithTimeout(ctx, gitTakes)
	defer cancel()
	has := map[string]bool{}
	for i := range c.tests {
		p.all = append(p.all, &c.tests[i])
		has[c.tests[i].stack] = true
	}
	var ids, back []string
	for _, name := range slices.Sorted(maps.Keys(both(c.was, c.is))) {
		was, is := c.was[name], c.is[name]
		if was != is && !ofRunner(k, name) && was.mode != aStock && is.mode != aStock {
			back = append(back, name)
			ids = append(ids, was.id, is.id)
		} else if is.mode != aStock && (has[k.Language(name)] || k.RunsWith(name) || k.Needs(name) || ruleOf(k, name) != nil) {
			ids = append(ids, is.id)
		}
	}
	texts, err := r.texts(ctx, tree, slices.DeleteFunc(ids, func(id string) bool { return id == "" }))
	if err != nil {
		return p, err
	}
	p.texts, p.changed = map[string]string{}, map[string]bool{}
	unread := map[string]bool{} // the languages of which a part stays whole, because it is too large to be read here
	for name, e := range c.is {
		if text, is := texts[e.id]; is && e.mode != aLink {
			p.texts[name] = string(text)
		} else if !is && product(k, name) {
			unread[k.Language(name)] = true
		}
	}

	whole := true
	news := map[string]map[string]bool{}
	for _, name := range back {
		was, is := c.was[name], c.is[name]
		before, had := texts[was.id]
		after, has := texts[is.id]
		if had != (was.id != "") || has != (is.id != "") { // it is too large to be read here
			whole = whole && k.Language(name) == ""
			continue
		}
		p.before = append(p.before, laid{name, was.mode, before})
		p.after = append(p.after, laid{name, is.mode, after})
		if product(k, name) {
			p.changed[k.Language(name)] = true
		}
		if its := k.Source(name); its != nil && its.News != nil {
			if news[its.Part] == nil {
				news[its.Part] = map[string]bool{}
			}
			maps.Copy(news[its.Part], its.News(string(before), string(after)))
		}
	}
	if !whole {
		p.before, p.changed = nil, map[string]bool{}
	}

	tests, kept := map[string]bool{}, map[string]bool{}
	for _, f := range p.after {
		kept[f.Name] = true
	}
	for _, one := range p.all {
		tests[one.File] = true
	}
	program := p.program()
	program.Tests = tests
	spares := map[string]func(one kits.Test) bool{}
	for _, one := range p.all {
		its := k.For(one.stack)
		if its != nil && its.Spares != nil && spares[one.stack] == nil {
			spares[one.stack] = its.Spares(program, news[one.stack])
		}
		one.spared = unread[one.stack] || spares[one.stack] != nil && spares[one.stack](one.Test)
	}
	p.broken, p.names = map[string][]breaking{}, map[string][]string{}
	for _, its := range k.Kits {
		if !has[its.Part] || its.Breaks == nil {
			continue
		}
		for _, way := range its.Breaks(program) {
			one := breaking{env: way.Env}
			for _, name := range slices.Sorted(maps.Keys(way.Files)) {
				is := c.is[name]
				one.files = append(one.files, laid{name, cmp.Or(is.mode, "100644"), []byte(way.Files[name])})
				if !slices.Contains(p.names[its.Part], name) {
					p.names[its.Part] = append(p.names[its.Part], name)
				}
				if !kept[name] {
					kept[name] = true
					p.after = append(p.after, laid{name, is.mode, texts[is.id]})
				}
			}
			if slices.ContainsFunc(one.files, func(f laid) bool { return product(k, f.Name) }) {
				p.broken[its.Part] = append(p.broken[its.Part], one)
			}
		}
	}
	p.check = sync.OnceValue(func() string {
		if k.Starts == nil {
			return ""
		}
		read := func(name string) []string { return []string{p.texts[name]} }
		return comesTo(k, k.Starts.Begins(p.texts[k.Starts.File]), slices.Sorted(maps.Keys(p.texts)), read)
	})
	return p, nil
}

func (p proof) program() kits.Program {
	return kits.Program{Texts: p.texts, Product: func(name string) bool { return product(p.kits, name) }}
}

// colour of a test in one run.
type colour = kits.Colour

const (
	nobodyKnows = kits.NobodyKnows
	isGreen     = kits.Green
	isRed       = kits.Red
)

type calling = func(ctx context.Context, step, title string, args ...string) (ending, string, error)

// seenRed runs them. words are for those that nobody has seen red, and of which nobody knows why.
func (p proof) seenRed(ctx context.Context, b box, limit time.Duration, run calling) (found []Change, words string) {
	outer := ctx
	ctx, end := context.WithTimeout(ctx, limit/3)
	defer end()
	saw := map[*newTest][]colour{} // without the change, and in each way in which the program was broken
	look := func(stack, title string, lays []laid, env string, tests []*newTest) error {
		over := map[string]bool{}
		for _, f := range lays {
			over[f.Name] = true
		}
		rest := slices.DeleteFunc(slices.Clone(p.after), func(f laid) bool { return over[f.Name] })
		if err := b.lays(ctx, append(rest, lays...)); err != nil {
			return err
		}
		is := p.ask(ctx, stack, env, tests, limit/3, func(args []string) (ending, string, error) { return run(ctx, stepTests, title, args...) })
		for _, one := range tests {
			saw[one] = append(saw[one], is[one])
		}
		return nil
	}
	var err error
	for _, stack := range p.stacks() {
		tests := p.of(stack)
		if len(tests) == 0 || err != nil {
			continue
		}
		var none, never []Change
		all, notGreen := len(tests), func(one *newTest) bool { return len(saw[one]) == 0 || saw[one][len(saw[one])-1] != isGreen }
		if len(p.before) > 0 {
			err = look(stack, "the new tests, without the change", p.before, "", tests)
			if p.changed[stack] && slices.ContainsFunc(tests, func(one *newTest) bool { return one.isNew }) && !slices.ContainsFunc(tests, notGreen) {
				none = append(none, unnoticed(tests))
			}
			tests = slices.DeleteFunc(tests, func(one *newTest) bool { return slices.Contains(saw[one], isRed) })
		}
		for _, way := range p.broken[stack] {
			if len(tests) == 0 || err != nil {
				break
			}
			err = look(stack, "the new tests, with a program that is broken on purpose", way.files, way.env, tests)
			tests = slices.DeleteFunc(tests, notGreen)
		}
		if len(p.broken[stack]) > 0 && err == nil {
			for _, one := range tests {
				if !one.spared {
					never = append(never, Change{Kind: NeverRed, File: one.File, What: one.Name, Print: kits.Hashed(string(NeverRed), one.Name, one.Same)})
				}
			}
		}
		if len(never) == all { // the same is not said in two ways
			none = nil
		}
		found = slices.Concat(found, none, never)
	}
	if no := b.lays(outer, p.after); err == nil {
		err = no
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: the new tests could not all be tried: %v\n", err)
	}
	var open []*newTest
	for _, one := range p.all {
		if !slices.Contains(saw[one], isRed) && !slices.ContainsFunc(found, func(c Change) bool { return c.Kind == NeverRed && c.File == one.File && c.What == one.Name }) {
			open = append(open, one)
		}
	}
	if len(open) > 0 {
		words = fmt.Sprintf("Nobody has seen the new test %q of %s red", cutAt(seen(open[0].Name), 80), seen(open[0].File))
		if n := len(open) - 1; n > 0 {
			words += fmt.Sprintf(", nor %d more", n)
		}
		words += "."
	}
	return found, words
}

func unnoticed(tests []*newTest) Change {
	parts := []string{string(Unnoticed)}
	for _, one := range tests {
		parts = append(parts, one.Name+" "+one.Same)
	}
	slices.Sort(parts[1:])
	return Change{Kind: Unnoticed, File: tests[0].File, Print: kits.Hashed(parts...)}
}

// ─── the runners ─────────────────────────────────────────────────

// stacks are the languages whose turn comes, one after another.
func (p proof) stacks() (all []string) {
	for _, one := range p.kits.Kits {
		if one.Tests != nil {
			all = append(all, one.Part)
		}
	}
	return all
}

// of are the tests of one language.
// ask runs tests, and says of each what came out. When a fault in one of them has ended the whole program,
// those that did not come to their turn run again, as long as there is time and there are fewer each time.
func (p proof) ask(ctx context.Context, stack, env string, tests []*newTest, limit time.Duration, run func(args []string) (ending, string, error)) map[*newTest]colour {
	is, in := map[*newTest]colour{}, map[string][]*newTest{}
	its, starts := p.kits.For(stack), p.kits.Starts
	if its == nil || its.Single == nil || starts == nil {
		return is
	}
	program := p.program()
	for _, one := range tests {
		dir := kits.Above(one.File, func(dir string) bool { return its.Single.From(program, dir) })
		in[dir] = append(in[dir], one)
	}
	for _, dir := range slices.Sorted(maps.Keys(in)) {
		left := in[dir]
		for len(left) > 0 {
			asked := kits.Asked{Program: program, Dir: dir, Seconds: int(limit.Seconds()), Check: p.check, Broken: p.names[stack]}
			for _, one := range left {
				asked.Ones = append(asked.Ones, one.Test)
			}
			args := its.Single.Call(asked)
			if args == nil {
				break
			}
			if env != "" {
				args = append([]string{"env", env}, args...)
			}
			e, said, err := run(starts.Exec(dir, args...))
			if err != nil || e.Limit != "" || ctx.Err() != nil {
				return is
			}
			heard := its.Single.Read(asked, said)
			for i, one := range heard.Colours {
				is[left[i]] = one
			}
			for _, i := range heard.Spared {
				left[i].spared = true
			}
			rest := left[:0:0]
			for i, one := range left {
				if _, has := heard.Colours[i]; !has {
					rest = append(rest, one)
				}
			}
			if left = rest; !heard.Ended || len(heard.Colours) == 0 {
				break
			}
		}
	}
	return is
}
