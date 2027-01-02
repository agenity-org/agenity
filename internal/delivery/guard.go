package delivery

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/safety"
)

// The guard of the judge (docs/adr/0049): what a change does to the tests and to what decides about the
// check. It is compared before the box of a round opens, by Agenity and with nothing of the change.

const stepTests = "tests"

// entry is one of the tree of a commit.
type entry struct{ mode, id string }

const (
	aLink    = "120000"
	aProgram = "100755"
	aStock   = "160000" // a repository within this one
)

// entries are all that a commit has.
func (r *Rounds) entries(ctx context.Context, dir, commit string) (map[string]entry, error) {
	out, err := r.git(ctx, dir, "ls-tree", "-r", "-z", "--full-tree", commit)
	if err != nil {
		return nil, err
	}
	all := map[string]entry{}
	for line := range strings.SplitSeq(out, "\x00") {
		about, name, is := strings.Cut(line, "\t")
		if fields := strings.Fields(about); is && len(fields) == 3 && fields[0] != aStock {
			all[name] = entry{fields[0], fields[2]}
		}
	}
	return all, nil
}

const (
	mostOfOne = 2 << 20 // of a file that is read here
	mostOfAll = 64 << 20
)

// texts are the contents of these objects. One that is too large is not there.
func (r *Rounds) texts(ctx context.Context, dir string, ids []string) (map[string][]byte, error) {
	to := &contents{all: map[string][]byte{}, left: mostOfAll}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) == 0 {
		return to.all, nil
	}
	return to.all, r.gitFrom(ctx, dir, strings.NewReader(strings.Join(ids, "\n")+"\n"), to, "cat-file", "--batch")
}

// contents takes what `git cat-file --batch` writes: "id type size", the content, and an empty line.
type contents struct {
	all  map[string][]byte
	left int // so much more is kept
	line []byte
	id   string
	size int // of this one, and how much of it is still to come
}

func (c *contents) Write(b []byte) (int, error) {
	all := len(b)
	for len(b) > 0 {
		if c.size > 0 {
			n := min(c.size, len(b))
			if kept, is := c.all[c.id]; is {
				c.all[c.id] = append(kept, b[:n]...)
			}
			c.size, b = c.size-n, b[n:]
			continue
		}
		end := bytes.IndexByte(b, '\n')
		if end < 0 {
			c.line = append(c.line, b...)
			break
		}
		fields := strings.Fields(string(append(c.line, b[:end]...)))
		c.line, b = c.line[:0], b[end+1:]
		if len(fields) != 3 { // the empty line behind a content
			continue
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil {
			return 0, fmt.Errorf("nobody knows how large %s is: %w", fields[0], err)
		}
		if c.id, c.size = fields[0], size; size <= mostOfOne && size <= c.left {
			c.left -= size
			c.all[c.id] = make([]byte, 0, size)
		}
	}
	return all, nil
}

// compared is the difference between the main branch and what it would be after the change.
type compared struct {
	files   []changed
	changes []Change
	was, is map[string]entry
	tests   []newTest // the new ones and those that are different
}

// compares says what the change of a round does to its judge. words are for what could not be compared.
func (r *Rounds) compares(ctx context.Context, k kits.Set, tree string, job *Round, good string) (found compared, words string, err error) {
	ctx, cancel := context.WithTimeout(ctx, gitTakes)
	defer cancel()
	base := job.Onto
	if base == "" { // it is the main branch. A push that was not good does not hide what it did
		for _, one := range []string{good, job.From} {
			if one != "" && base == "" {
				if _, err := r.git(ctx, tree, "cat-file", "-e", one+"^{commit}"); err == nil {
					base = one
				}
			}
		}
		if base == "" && cmp.Or(good, job.From) != "" {
			return found, "What this does to the tests was not looked at: the commit before it is gone.", ctx.Err()
		} else if base == "" { // the first one there is
			return found, "", nil
		}
	}
	was, err := r.entries(ctx, tree, base)
	if err != nil {
		return found, "", err
	}
	is, err := r.entries(ctx, tree, "HEAD")
	if err != nil {
		return found, "", err
	}
	var ids []string
	for _, name := range slices.Sorted(maps.Keys(both(was, is))) {
		if was[name] == is[name] || k.Language(name) == "" && ruleOf(k, name) == nil {
			continue
		}
		f := changed{name: name, had: was[name].id != "", has: is[name].id != "", link: is[name].mode == aLink, wasID: was[name].id, isID: is[name].id}
		found.files = append(found.files, f)
		if k.IsTest(name) || ruleOf(k, name) != nil {
			ids = append(ids, f.wasID, f.isID)
		}
	}
	ids = slices.DeleteFunc(ids, func(id string) bool { return id == "" })
	texts, err := r.texts(ctx, tree, ids)
	if err != nil {
		return found, "", err
	}
	var look []changed
	for i := range found.files {
		f := &found.files[i]
		if !k.IsTest(f.name) && ruleOf(k, f.name) == nil {
			continue
		}
		var had, has bool
		f.was, had = texts[f.wasID]
		f.is, has = texts[f.isID]
		f.large = f.had && !had || f.has && !has
		look = append(look, *f)
	}
	found.changes, found.tests, found.was, found.is = weaker(k, look), newTests(k, look), was, is

	// What decides is asked of the project as it is on the main branch: without a check it has no judge.
	its := kits.Work{Folders: map[string]bool{".": true}}
	for name := range was {
		for at := path.Dir(name); !its.Folders[at]; at = path.Dir(at) {
			its.Folders[at] = true
		}
	}
	read := func(name string) (all []string) {
		var ids []string
		for _, of := range []map[string]entry{was, is} {
			if one := of[name]; one.id != "" && one.mode != aLink {
				ids = append(ids, one.id)
			}
		}
		texts, fault := r.texts(ctx, tree, ids)
		err = errors.Join(err, fault)
		for _, id := range slices.Compact(ids) {
			all = append(all, string(texts[id]))
		}
		return all
	}
	if commands := was[k.CommandsFile()].id; commands != "" {
		text, fault := r.texts(ctx, tree, []string{commands})
		err = errors.Join(err, fault)
		its.Begins = k.Starts.Begins(string(text[commands]))
	}
	if slices.Contains(its.Begins, stepCheck) {
		its.Says = comesTo(k, its.Begins, slices.Sorted(maps.Keys(both(was, is))), read)
		found.changes = append(found.changes, judged(k, look, its)...)
	}
	return found, "", err
}

func both(a, b map[string]entry) map[string]entry {
	all := maps.Clone(a)
	maps.Copy(all, b)
	return all
}

// ─── what comes of it ────────────────────────────────────────────

// with is what came out of a round, when these changes have no yes. A good one is not good then, and one
// that is red anyway names them too: so who has pushed hears all at once.
func (d did) with(all, needs []Change) did {
	if d.all = all; len(needs) == 0 || d.state != Green && d.state != Red {
		return d
	}
	d.changes = needs
	if d.state == Red {
		return d
	}
	d.state, d.step, d.within = Red, stepTests, nil
	d.first = needs[0].String()
	if n := len(needs) - 1; n > 0 {
		d.first += fmt.Sprintf(", and %d more", n)
	}
	d.words = "The check says yes, but this changes what says it, and nobody else has said yes to that: " + d.first + "."
	return d
}

// MarshalJSON says it in words too, for the page.
func (c Change) MarshalJSON() ([]byte, error) {
	type same Change
	return json.Marshal(struct {
		same
		Says string `json:"says"`
	}{same(c), c.String()})
}

// String is for a person, without a dot.
func (c Change) String() string {
	file, what := seen(c.File), cutAt(seen(c.What), 80)
	switch c.Kind {
	case Rewritten:
		if what != "" {
			file = fmt.Sprintf("the test %q of %s", what, file)
		}
		return file + " was written before the code, and says something else now"
	case Removed:
		if what == "" {
			return file + " is gone, and a test needs it"
		}
		return fmt.Sprintf("the test %q of %s is gone", what, file)
	case SwitchedOff:
		return fmt.Sprintf("the test %q of %s does not run any more", what, file)
	case NeverRed:
		return fmt.Sprintf("the test %q of %s was never red, not even with a broken program", what, file)
	case Unnoticed:
		return fmt.Sprintf("no new test of %s is red without the change, so none notices it", file)
	case Unread:
		return fmt.Sprintf("the tests in %s cannot be read, because it is larger than %d MB", file, mostOfOne>>20)
	}
	switch {
	case c.File == safety.AsideFile:
		return fmt.Sprintf("a finding is set aside: %q", what)
	case what == "":
		return file + " decides what is checked, and it is different"
	}
	return fmt.Sprintf("%q in %s decides what is checked, and it is different", what, file)
}
