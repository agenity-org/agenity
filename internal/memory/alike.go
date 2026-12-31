package memory

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/persistence"
)

// What speaks of the same (docs/adr/0044, 5): a passage here and one there that share several words which few other
// texts of the project have, and texts that are the same for the most part. It is counted when somebody asks, and it
// is no relation: no text says it. Whole texts are not compared: a long one has a bit of everything.

// Alike is another text that shares much with one.
type Alike struct {
	Thing          // with the place of the passage there
	Here  string   `json:"here"`           // the place in the one that was asked for
	Words []string `json:"words"`          // that both have and few others, as they are written
	Same  int      `json:"same,omitempty"` // paragraphs that are the same, when these are most of them
	Of    int      `json:"of,omitempty"`   // paragraphs of the one that was asked for
}

const (
	mostAlike = 3
	rareWords = 200 // that are looked for
	fewShared = 4   // words that two passages have to share
	rareIn    = 8   // passages, or this part of all of them when that is more: so many have a word that is rare
	rareAt    = 0.005
)

// alike finds the texts that share the most with a source, without those that it is linked with already.
func (k *Keeper) alike(ctx context.Context, sets []persistence.MemorySet, p Project, s persistence.MemorySource, linked map[string]bool) ([]Alike, error) {
	var ids []int64
	total := 0
	for _, set := range sets {
		ids, total = append(ids, set.ID), total+set.Passages
	}
	passages, err := k.o.Store.Passages(ctx, ids, nil, s.ID)
	if err != nil || len(passages) == 0 {
		return nil, err
	}
	shown, terms := map[string]string{}, make([]map[string]bool, len(passages)) // how a word is written, and those of each passage
	in := map[string]int{}
	for i, passage := range passages {
		terms[i] = map[string]bool{}
		end := 0
		for _, t := range tokens(passage.Body, s.Language) {
			if t.from < end {
				continue // a piece of a name: the name is one word
			}
			end = t.to
			word := passage.Body[t.from:t.to]
			if terms[i][t.term] || utf8.RuneCountInString(word) < 5 || !strings.ContainsFunc(word, unicode.IsLetter) || stops(fold(word), s.Language) {
				continue
			}
			terms[i][t.term] = true
			in[t.term]++
			if is := shown[t.term]; is == "" || unicode.IsUpper([]rune(is)[0]) { // as it stands in the middle of a sentence
				shown[t.term] = word
			}
		}
	}
	type rare struct {
		term string
		idf  float64
	}
	var words []rare
	all := make([]string, 0, len(in))
	for t := range in {
		all = append(all, t)
	}
	slices.Sort(all)
	for some := range slices.Chunk(all, 500) {
		has, err := k.o.Store.Words(ctx, ids, some)
		if err != nil {
			return nil, err
		}
		for _, t := range some {
			if others := has[t] - in[t]; others > 0 && float64(others) <= max(rareIn, rareAt*float64(total)) {
				words = append(words, rare{t, math.Log(float64(total) / float64(has[t]))})
			}
		}
	}
	slices.SortFunc(words, func(a, b rare) int { return cmp.Or(cmp.Compare(b.idf, a.idf), cmp.Compare(a.term, b.term)) })
	words = words[:min(len(words), rareWords)]
	if len(words) < fewShared {
		return nil, nil
	}
	weights, group := map[string]float64{}, make([]string, len(words))
	for i, w := range words {
		weights[w.term], group[i] = w.idf, w.term
	}
	found, err := k.o.Store.Find(ctx, ids, [][]string{group}, 2000)
	if err != nil {
		return nil, err
	}
	type other struct {
		source      int64
		words       []string
		score       float64
		here, there string
	}
	by := map[int64]*other{}
	for _, passage := range found {
		if passage.Source == s.ID {
			continue
		}
		var has []string
		for t := range strings.FieldsSeq(passage.Terms) {
			if weights[t] > 0 && !slices.Contains(has, t) {
				has = append(has, t)
			}
		}
		for i := range passages {
			var together []string
			score := 0.0
			for _, t := range has {
				if terms[i][t] {
					together, score = append(together, t), score+weights[t]
				}
			}
			if o := by[passage.Source]; len(together) >= fewShared && (o == nil || score > o.score) {
				by[passage.Source] = &other{passage.Source, together, score, passages[i].Place, passage.Place}
			}
		}
	}
	var ranked []*other
	for _, o := range by {
		ranked = append(ranked, o)
	}
	slices.SortFunc(ranked, func(a, b *other) int { return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.source, b.source)) })
	ranked = ranked[:min(len(ranked), 4*mostAlike)]
	if len(ranked) == 0 {
		return nil, nil
	}
	of := make([]int64, len(ranked))
	for i, o := range ranked {
		of[i] = o.source
	}
	sources, err := k.o.Store.Sources(ctx, ids, persistence.MemorySourceQuery{IDs: of, Kinds: []string{Text, Decision, Lesson, Rule, Ticket}})
	if err != nil {
		return nil, err
	}
	mine := sentencesOf(passages)
	var out []Alike
	for _, o := range ranked {
		i := slices.IndexFunc(sources, func(s persistence.MemorySource) bool { return s.ID == o.source })
		if i < 0 || len(out) == mostAlike {
			continue
		}
		theirs, err := k.o.Store.Passages(ctx, ids, nil, o.source)
		if err != nil {
			return nil, err
		}
		a := Alike{Thing: k.thing(p, sources[i])}
		at := addressOf(sources[i])
		at.Place = o.there
		a.ID, a.Link = at.String(), k.link(p, sources[i], o.there)
		at = addressOf(s)
		at.Place = o.here
		a.Here = at.String()
		if n := both(mine, sentencesOf(theirs)); len(mine) > 2 && 2*n > len(mine) {
			a.Same, a.Of = n, len(mine)
		} else if linked[sources[i].Address] {
			continue // the lines say more
		}
		slices.SortFunc(o.words, func(a, b string) int { return cmp.Or(cmp.Compare(weights[b], weights[a]), cmp.Compare(a, b)) })
		for _, t := range o.words[:min(len(o.words), 5)] {
			a.Words = append(a.Words, shown[t])
		}
		out = append(out, a)
	}
	return out, nil
}

// sentencesOf are the paragraphs of a text, each once, without its number: that changes when another one comes before it.
func sentencesOf(passages []persistence.MemoryPassage) map[string]bool {
	all := map[string]bool{}
	for _, p := range passages {
		for _, para := range strings.Split(p.Body, "\n\n") {
			if m, is := markOf(para, false); is && m.rest != "" {
				para = m.rest
			}
			if para = strings.ToLower(oneSpace(plain(para))); utf8.RuneCountInString(para) > 20 {
				all[para] = true
			}
		}
	}
	return all
}

func both(a, b map[string]bool) (n int) {
	for text := range a {
		if b[text] {
			n++
		}
	}
	return n
}
