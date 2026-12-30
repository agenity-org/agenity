package memory

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// How long an answer takes with 5,000 documents and a million relations, and how long one step of
// reading holds the database. It runs only when somebody wants to know (AGENITY_MEMORY_SIZE=5000):
// filling the index takes minutes. The numbers stand in docs/adr/0036.
func TestTimesWithManyDocuments(t *testing.T) {
	documents, _ := strconv.Atoi(os.Getenv("AGENITY_MEMORY_SIZE"))
	if documents == 0 {
		t.Skip("AGENITY_MEMORY_SIZE=5000 measures it")
	}
	t.Run("SQLite", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "memory.db")
		store, err := sqlite.NewStore(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		many(t, store, documents)
		if f, err := os.Stat(path); err == nil {
			t.Logf("the file has %d MB", f.Size()>>20)
		}
	})
	if dsn := os.Getenv("AGENITY_TEST_POSTGRES"); dsn != "" {
		t.Run("PostgreSQL", func(t *testing.T) { many(t, inPostgres(t, dsn), documents) })
	}
}

func many(t *testing.T, store persistence.Store, documents int) {
	const each, paragraphsOf, wordsOfOne, vocabulary = 200, 12, 110, 60000
	luck := rand.New(rand.NewPCG(1, 2))
	often := rand.NewZipf(luck, 1.07, 8, vocabulary-1)
	word := func(n uint64) string { // no two are one, and none is a small word of a language
		const c, v = "bdfgklmnprtvz", "aeiou"
		s := []byte{'q'}
		for n += 65; n > 0; n /= 65 {
			s = append(s, v[n%5], c[n%65/5])
		}
		return string(s)
	}
	name := func(i int) string { return fmt.Sprintf("docs/part%d/text%d.md", i%50, i) }
	who := []string{persistence.Everybody, persistence.Everybody, persistence.Everybody, persistence.Everybody, persistence.Everybody, persistence.Everybody, persistence.Everybody, "ada", "bob", "ada bob"}
	kinds := []string{Refers, Refers, Refers, BasedOn, Changes}
	files := make([]string, documents)
	for i := range files {
		files[i] = name(i)
	}
	p := NewProject(shop, files)
	k := New(Options{Store: store.Memory()})
	k.of(shop).project = p

	var titles [][]string // of each document
	begin := time.Now()
	var steps []time.Duration
	for some := range slices.Chunk(files, atOnce) {
		var sources []persistence.MemorySource
		for range some {
			i := len(titles)
			title := []string{word(often.Uint64()), word(often.Uint64()), word(uint64(luck.IntN(vocabulary)))}
			titles = append(titles, title)
			var text strings.Builder
			fmt.Fprintf(&text, "# %s\n\n", strings.Join(title, " "))
			for range paragraphsOf {
				for n := range wordsOfOne {
					text.WriteString(word(often.Uint64()))
					text.WriteString(map[bool]string{true: ".\n", false: " "}[n%12 == 11])
				}
				text.WriteString("\n\n")
			}
			s, _ := file(p, name(i), "v", time.Date(2027, 1, 1, 0, i, 0, 0, time.UTC), text.String())
			s.Readers = who[i%len(who)]
			for n := range each {
				to := int(float64(documents) * luck.Float64() * luck.Float64() * luck.Float64()) // some are named by many
				s.Relations = append(s.Relations, persistence.MemoryRelation{Kind: kinds[n%len(kinds)], Place: s.Passages[n%len(s.Passages)].Place, Quote: "It is as the other text says, and a sentence has about so many letters.",
					Target: Address{Kind: File, Name: name(to)}.Now(), MadeBy: "rule:link", State: Checked})
			}
			sources = append(sources, s)
		}
		one := time.Now()
		if err := store.Memory().Put(t.Context(), shop, sources); err != nil {
			t.Fatal(err)
		}
		steps = append(steps, time.Since(one))
	}
	sets, err := store.Memory().Sets(t.Context(), shop)
	if err != nil {
		t.Fatal(err)
	}
	passages, words := 0, 0
	for _, s := range sets {
		passages, words = passages+s.Passages, words+s.Size
	}
	t.Logf("%d documents, %d passages, %d words, %d relations, filled in %v; a step of %d documents: middle %v, longest %v", documents, passages, words, documents*each, time.Since(begin).Round(time.Second),
		atOnce, slices.Sorted(slices.Values(steps))[len(steps)/2].Round(time.Millisecond), slices.Max(steps).Round(time.Millisecond))

	ada := Reader{shop, "ada"}
	question := func(ask func(ctx context.Context, i int) error) func(int) error {
		return func(i int) error { return ask(t.Context(), i) }
	}
	search := func(words func(i int) string) func(int) error {
		return question(func(ctx context.Context, i int) error {
			_, err := k.Search(ctx, ada, Question{Words: words(i)})
			return err
		})
	}
	found := 0
	for _, c := range []struct {
		name string
		do   func(i int) error
	}{
		{"a question for a document", question(func(ctx context.Context, i int) error {
			at := luck.IntN(documents)
			a, err := k.Search(ctx, ada, Question{Words: strings.Join(titles[at], " ")})
			if err == nil && slices.Contains(names(a.Results), "file:"+name(at)) || who[at%len(who)] == "bob" {
				found++
			}
			return err
		})},
		{"six words of any kind", search(func(int) string {
			var all []string
			for range 6 {
				all = append(all, word(often.Uint64()))
			}
			return strings.Join(all, " ")
		})},
		{"four of the most frequent words", search(func(i int) string { return word(uint64(i%5)) + " " + word(uint64(5+i%7)) + " " + word(uint64(i%3+13)) + " " + word(uint64(i%11+17)) })},
		{"words that stand nowhere", search(func(i int) string { return fmt.Sprintf("xylo%dphon refund%d", i, i) })},
		{"what is about a file", question(func(ctx context.Context, i int) error {
			_, err := k.Search(ctx, ada, Question{About: []string{name(i)}})
			return err
		})},
		{"how a thing belongs to the rest", question(func(ctx context.Context, i int) error {
			_, err := k.Related(ctx, ada, name(i), nil, 0)
			return err
		})},
		{"the page Library", question(func(ctx context.Context, i int) error { _, err := k.Library(ctx, ada); return err })},
	} {
		const times = 200
		took := make([]time.Duration, times)
		for i := range took {
			begin := time.Now()
			if err := c.do(i); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			took[i] = time.Since(begin)
		}
		slices.Sort(took)
		ms := func(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d.Microseconds())/1000) }
		t.Logf("%-34s middle %9s   95th of 100 %9s   longest %9s", c.name, ms(took[times/2]), ms(took[times*95/100]), ms(took[times-1]))
		if took[times*95/100] > 300*time.Millisecond {
			t.Errorf("%s: 95 of 100 take up to %v, and a view has 300 ms", c.name, took[times*95/100])
		}
	}
	t.Logf("%d of 200 documents are found by their title, or hidden from who asks", found)
	if found < 190 {
		t.Errorf("only %d of 200 documents are found by the words of their title", found)
	}
}
