package equivalence

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// memory is the index of what a project knows: the same answers in the same order, nothing without
// the right to it, and nothing left of what was taken away.
func memory(t *testing.T, r persistence.MemoryRepository) {
	ctx := context.Background()
	at := time.Date(2027, 1, 10, 16, 0, 0, 123456000, time.UTC)
	source := func(address, readers string, changed time.Time, texts ...string) persistence.MemorySource {
		s := persistence.MemorySource{Address: address, Readers: readers, Kind: "text", Title: "T " + address, Version: "v1", Sum: "s", Language: "en",
			Changed: changed, Learned: at}
		for i, text := range texts {
			s.Passages = append(s.Passages, persistence.MemoryPassage{Place: fmt.Sprintf("L%d", i+1), Head: "H", Body: "The " + text, Terms: text, Size: len(strings.Fields(text))})
		}
		s.Relations = []persistence.MemoryRelation{{Kind: "refers", Place: "L1", Quote: "see the plan", Target: "file:plan.md", TargetPlace: "L3", MadeBy: "rule:link", State: "checked"}}
		return s
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	sets := func(project string, who ...string) (ids []int64) {
		t.Helper()
		all, err := r.Sets(ctx, project)
		must(err)
		for _, w := range who {
			for _, s := range all {
				if s.Who == w {
					ids = append(ids, s.ID)
				}
			}
		}
		return ids
	}
	find := func(in []int64, groups ...[]string) (places []string) {
		t.Helper()
		found, err := r.Find(ctx, in, groups, 10)
		must(err)
		for _, p := range found {
			if p.Body != "" || strings.ContainsRune(p.Terms, '\ue000') {
				t.Errorf("Find returns more than the words: %+v", p)
			}
			places = append(places, p.Place+" "+p.Terms)
		}
		return places
	}

	defer readings(t, r, source)
	defer scans(t, r, source)
	defer lessons(t, r)
	must(r.Put(ctx, "shop", []persistence.MemorySource{
		source("file:a.md", "*", at, "blue green red", "blue"),
		source("file:b.md", "ada", at.Add(time.Hour), "blue secret"),
		source("file:c.md", "ada bob", at.Add(2*time.Hour), "çay green 日本 \"or\""),
	}))
	must(r.Put(ctx, "other", []persistence.MemorySource{source("file:a.md", "*", at, "blue elsewhere")}))
	all, ada := sets("shop", "*"), sets("shop", "*", "ada", "ada bob")
	if len(all) != 1 || len(ada) != 3 {
		t.Fatalf("the sets of readers: %v %v", all, ada)
	}

	// Words, with a right and without.
	for _, c := range []struct {
		in     []int64
		groups [][]string
		want   []string
	}{
		{all, [][]string{{"blue"}}, []string{"L2 blue", "L1 blue green red"}},
		{all, [][]string{{"blue"}, {"green", "yellow"}}, []string{"L1 blue green red"}},
		{all, [][]string{{"secret"}}, nil},
		{ada, [][]string{{"secret", "red"}}, []string{"L1 blue secret", "L1 blue green red"}},
		{ada, [][]string{{"çay"}}, []string{"L1 çay green 日本 \"or\""}},
		{ada, [][]string{{"日本"}}, []string{"L1 çay green 日本 \"or\""}},
		{nil, [][]string{{"blue"}}, nil},
		{ada, nil, nil},
		{ada, [][]string{{}}, nil},
		{ada, [][]string{{`blue" OR "red`}}, nil}, // a question that wants to be a command
		{ada, [][]string{{`' | 'red`}}, []string{"L1 blue green red"}},
		{ada, [][]string{{"blue"}, {`"`, "'", "\\"}}, nil},
	} {
		if got := find(c.in, c.groups...); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Find %v in %d sets = %q, want %q", c.groups, len(c.in), got, c.want)
		}
	}

	// The statistics count for each set alone.
	words := func(in []int64, words ...string) map[string]int {
		t.Helper()
		n, err := r.Words(ctx, in, words)
		must(err)
		return n
	}
	if got := words(all, "blue", "green", "secret"); !reflect.DeepEqual(got, map[string]int{"blue": 2, "green": 1}) {
		t.Errorf("the words that everybody sees: %v", got)
	}
	if got := words(ada, "blue", "green", "secret"); !reflect.DeepEqual(got, map[string]int{"blue": 3, "green": 2, "secret": 1}) {
		t.Errorf("the words that ada sees: %v", got)
	}

	// Sources, passages and relations.
	sources, err := r.Sources(ctx, ada, persistence.MemorySourceQuery{Kinds: []string{"text"}, Limit: 2})
	must(err)
	if len(sources) != 2 || sources[0].Address != "file:c.md" || sources[1].Address != "file:b.md" || sources[1].Readers != "ada" || sources[1].Project != "shop" {
		t.Fatalf("the newest sources first: %+v", sources)
	}
	if !sources[1].Changed.Equal(at.Add(time.Hour)) || !sources[1].Learned.Equal(at) {
		t.Errorf("times come back as they were: %v %v", sources[1].Changed, sources[1].Learned)
	}
	hidden, err := r.Sources(ctx, all, persistence.MemorySourceQuery{Addresses: []string{"file:b.md"}})
	must(err)
	if len(hidden) != 0 {
		t.Errorf("a source without the right to it: %+v", hidden)
	}
	if got, err := r.Passages(ctx, all, nil, sources[1].ID); err != nil || len(got) != 0 {
		t.Errorf("its passages without the right: %+v %v", got, err)
	}
	if got, err := r.Relations(ctx, all, persistence.MemoryRelationQuery{Of: []int64{sources[1].ID}}); err != nil || len(got) != 0 {
		t.Errorf("its relations without the right: %+v %v", got, err)
	}
	passages, err := r.Passages(ctx, ada, nil, sources[1].ID)
	must(err)
	if len(passages) != 1 || passages[0].Body != "The blue secret" || passages[0].Place != "L1" || passages[0].Terms != "blue secret" {
		t.Errorf("the passages of a source: %+v", passages)
	}
	about, err := r.Relations(ctx, ada, persistence.MemoryRelationQuery{To: []string{"file:plan.md"}, Kinds: []string{"refers"}})
	must(err)
	if len(about) != 3 || about[0].From != "file:c.md" || about[0].Quote != "see the plan" || about[0].TargetPlace != "L3" {
		t.Errorf("what is said about an address, the newest first: %+v", about)
	}
	if about, err = r.Relations(ctx, all, persistence.MemoryRelationQuery{To: []string{"file:plan.md"}}); err != nil || len(about) != 1 {
		t.Errorf("the same without the right to two of them: %+v %v", about, err)
	}
	if n, err := r.Counts(ctx, ada); err != nil || !reflect.DeepEqual(n, map[string]int{"text": 3}) {
		t.Errorf("Counts = %v, %v", n, err)
	}
	if n, err := r.Counts(ctx, all); err != nil || !reflect.DeepEqual(n, map[string]int{"text": 1}) {
		t.Errorf("Counts without the right to two of them = %v, %v", n, err)
	}

	// A source that comes again takes the place of what was there, and can change its readers.
	must(r.Put(ctx, "shop", []persistence.MemorySource{source("file:b.md", "*", at.Add(3*time.Hour), "secret orange")}))
	if got := find(sets("shop", "*"), []string{"secret"}); !reflect.DeepEqual(got, []string{"L1 secret orange"}) {
		t.Errorf("after it was opened to everybody: %q", got)
	}
	if got := words(ada, "blue", "secret"); !reflect.DeepEqual(got, map[string]int{"blue": 2, "secret": 1}) {
		t.Errorf("the statistics after a change: %v", got)
	}

	// All or none.
	if err := r.Put(ctx, "shop", []persistence.MemorySource{source("file:d.md", "*", at, "violet"), source("file:e.md", "", at, "violet")}); err == nil {
		t.Error("a source without readers was taken")
	}
	if err := r.Put(ctx, "shop", []persistence.MemorySource{source("file:d.md", "*", at, "violet"), source("file:d.md", "*", at, "violet")}); err == nil {
		t.Error("the same address twice in one step was taken")
	}
	if got := find(sets("shop", "*"), []string{"violet"}); got != nil {
		t.Errorf("a step that failed has left something: %q", got)
	}

	// Gone is gone, also from the index and the statistics; a source that is not there is no error.
	must(r.Remove(ctx, "shop", []string{"file:a.md", "file:b.md", "file:c.md", "file:nobody.md"}))
	now := sets("shop", "*", "ada", "ada bob")
	for _, word := range []string{"blue", "secret", "green", "orange", "çay"} {
		if got := find(now, []string{word}); got != nil {
			t.Errorf("%q is found after its sources were removed: %q", word, got)
		}
	}
	if got := words(now, "blue", "secret", "green", "orange", "çay"); len(got) != 0 {
		t.Errorf("the statistics know words that are gone: %v", got)
	}
	left, err := r.Sets(ctx, "shop")
	must(err)
	for _, s := range left {
		if s.Passages != 0 || s.Size != 0 {
			t.Errorf("a set counts what is gone: %+v", s)
		}
	}
	if about, err = r.Relations(ctx, now, persistence.MemoryRelationQuery{To: []string{"file:plan.md"}}); err != nil || len(about) != 0 {
		t.Errorf("relations of sources that are gone: %+v %v", about, err)
	}
	if got := find(sets("other", "*"), []string{"blue"}); !reflect.DeepEqual(got, []string{"L1 blue elsewhere"}) {
		t.Errorf("another project lost something: %q", got)
	}

	// How far the places were read.
	must(r.SetOrigin(ctx, "shop", persistence.MemoryOrigin{Origin: "repository", Version: "1:abc", Learned: at}))
	must(r.SetOrigin(ctx, "shop", persistence.MemoryOrigin{Origin: "repository", Version: "1:def", Learned: at.Add(time.Hour), Said: "silent"}))
	origins, err := r.Origins(ctx, "shop")
	must(err)
	if len(origins) != 1 || origins[0].Version != "1:def" || origins[0].Said != "silent" || !origins[0].Learned.Equal(at.Add(time.Hour)) {
		t.Errorf("the origins: %+v", origins)
	}

	// More than fits into one statement.
	var many []persistence.MemorySource
	for i := range 700 {
		many = append(many, source(fmt.Sprintf("file:%d.md", i), "*", at, fmt.Sprintf("common word%d", i)))
	}
	must(r.Put(ctx, "many", many))
	if got := words(sets("many", "*"), "common", "word699"); !reflect.DeepEqual(got, map[string]int{"common": 700, "word699": 1}) {
		t.Errorf("700 sources in one step: %v", got)
	}
}

// scans wait until they are read, once for each file and project, and go when no source has the file any more.
func scans(t *testing.T, r persistence.MemoryRepository, source func(address, readers string, changed time.Time, texts ...string) persistence.MemorySource) {
	ctx := context.Background()
	put := func(project string, pages ...persistence.MemoryScan) {
		t.Helper()
		if err := r.PutScans(ctx, project, pages); err != nil {
			t.Fatal(err)
		}
	}
	is := func(what, project string, want ...persistence.MemoryScans) {
		t.Helper()
		if got, err := r.ScansOf(ctx, project); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, %v", what, got, err)
		}
	}
	is("none", "one")
	put("one", persistence.MemoryScan{Sum: "aa", Page: 2}, persistence.MemoryScan{Sum: "aa", Page: 1}, persistence.MemoryScan{Sum: "bb", Page: 1})
	put("two", persistence.MemoryScan{Sum: "aa", Page: 1, Reading: []byte("of two")})
	is("all wait", "one", persistence.MemoryScans{Sum: "aa", Pages: 2, Waiting: 2}, persistence.MemoryScans{Sum: "bb", Pages: 1, Waiting: 1})
	put("one", persistence.MemoryScan{Sum: "aa", Page: 1, Reading: []byte{0, 255}})
	put("one", persistence.MemoryScan{Sum: "aa", Page: 1}, persistence.MemoryScan{Sum: "aa", Page: 2}) // the file is looked at again
	is("one is read", "one", persistence.MemoryScans{Sum: "aa", Pages: 2, Waiting: 1}, persistence.MemoryScans{Sum: "bb", Pages: 1, Waiting: 1})
	if got, err := r.Scans(ctx, "one", "aa"); err != nil || !reflect.DeepEqual(got, []persistence.MemoryScan{{Sum: "aa", Page: 1, Reading: []byte{0, 255}}, {Sum: "aa", Page: 2}}) {
		t.Errorf("the pages of a file: %+v, %v", got, err)
	}
	put("one", persistence.MemoryScan{Sum: "aa", Page: 1, Reading: []byte("anew")})
	if got, err := r.Scans(ctx, "one", "aa"); err != nil || len(got) != 2 || string(got[0].Reading) != "anew" {
		t.Errorf("a page that is read again: %+v, %v", got, err)
	}
	s := source("file:docs/letter.pdf", "*", time.Date(2027, 1, 11, 0, 0, 0, 0, time.UTC), "a letter")
	s.Sum = "aa"
	if err := r.Put(ctx, "one", []persistence.MemorySource{s}); err != nil {
		t.Fatal(err)
	}
	if err := r.DropScans(ctx, "one"); err != nil {
		t.Fatal(err)
	}
	is("only a file that is still there", "one", persistence.MemoryScans{Sum: "aa", Pages: 2, Waiting: 1})
	is("another project", "two", persistence.MemoryScans{Sum: "aa", Pages: 1})
}

// readings are for who may see their source, are replaced with it, and go with it.
func readings(t *testing.T, r persistence.MemoryRepository, source func(address, readers string, changed time.Time, texts ...string) persistence.MemorySource) {
	ctx := context.Background()
	const project = "readings"
	put := func(readers string, reading []byte) (set, id int64) {
		t.Helper()
		s := source("file:rules.pdf", readers, time.Date(2027, 1, 11, 0, 0, 0, 0, time.UTC), "rules")
		s.Reading = reading
		if err := r.Put(ctx, project, []persistence.MemorySource{s}); err != nil {
			t.Fatal(err)
		}
		all, err := r.Sets(ctx, project)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range all {
			if s.Who == readers {
				set = s.ID
			}
		}
		found, err := r.Sources(ctx, []int64{set}, persistence.MemorySourceQuery{})
		if err != nil || len(found) != 1 {
			t.Fatalf("%+v, %v", found, err)
		}
		return set, found[0].ID
	}
	is := func(what string, want []byte, id int64, sets ...int64) {
		t.Helper()
		if got, err := r.Reading(ctx, sets, id); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, %v", what, got, err)
		}
	}
	all, id := put("*", []byte{0, 1, 255})
	is("a reading", []byte{0, 1, 255}, id, all)
	is("nobody's", nil, id)
	is("of a set that is not there", nil, id, all+1000)
	ada, id := put("ada", []byte("two"))
	is("a new one", []byte("two"), id, ada)
	is("a new one that only ada may see", nil, id, all)
	_, id = put("ada", nil)
	is("one without", nil, id, all, ada)
	_, id = put("ada", []byte("three"))
	if err := r.Remove(ctx, project, []string{"file:rules.pdf"}); err != nil {
		t.Fatal(err)
	}
	is("one that is gone", nil, id, all, ada)
}

// lessons are written anew as a whole, each in its project, and a word about one counts once for each ticket.
func lessons(t *testing.T, r persistence.MemoryRepository) {
	ctx, at := context.Background(), time.Date(2027, 1, 11, 9, 30, 0, int(250*time.Millisecond), time.UTC)
	put := func(project string, l persistence.MemoryLesson) {
		t.Helper()
		if err := r.PutLesson(ctx, project, l); err != nil {
			t.Fatal(err)
		}
	}
	old := persistence.MemoryLesson{ID: "a", State: "draft", Title: "Numbers have no gaps", Text: "Take \"them\" in one step.\n\nالأرقام", RestsOn: []string{"file:a.go@12#L1"}, By: "kim", Model: "k2", Ticket: 57, Made: at}
	young := persistence.MemoryLesson{ID: "b", State: "draft", Title: "Later", Made: at.Add(time.Minute)}
	put("one", old)
	put("one", young)
	put("two", persistence.MemoryLesson{ID: "a", Title: "of two", Made: at})
	old.State, old.File, old.Judge, old.Judged = "holds", "docs/lessons/a.md", "lead", at.Add(time.Hour)
	put("one", old)
	if got, err := r.Lessons(ctx, "one"); err != nil || !reflect.DeepEqual(got, []persistence.MemoryLesson{young, old}) {
		t.Errorf("the lessons of a project: %+v, %v", got, err)
	}
	word := func(project string, w persistence.MemoryLessonWord) {
		t.Helper()
		if err := r.PutLessonWord(ctx, project, w); err != nil {
			t.Fatal(err)
		}
	}
	w := persistence.MemoryLessonWord{Lesson: "docs/lessons/a.md", Who: "ann", Word: "helped", Ticket: 3, Why: "first", At: at}
	word("one", w)
	word("two", w)
	w.Why, w.At = "again", at.Add(time.Second)
	word("one", w)
	other := w
	other.Ticket, other.At = 4, at.Add(-time.Second)
	word("one", other)
	if got, err := r.LessonWords(ctx, "one"); err != nil || !reflect.DeepEqual(got, []persistence.MemoryLessonWord{other, w}) {
		t.Errorf("what was said about them: %+v, %v", got, err)
	}
	if got, err := r.LessonWords(ctx, "none"); err != nil || len(got) != 0 {
		t.Errorf("another project: %+v, %v", got, err)
	}
}
