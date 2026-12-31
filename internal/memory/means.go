package memory

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Passages that mean what somebody asks and have other words, or another language (docs/adr/0061). The words find what has
// them, and that is as before. What is near in its meaning lifts a hit, or stands in a list of its own, Answer.Meant. It is
// never an answer for itself: something is always the nearest, also when no text says anything of it.

// Model says what texts mean, each as a row of numbers with the length 1. Two that mean nearly the same have nearly the same ones.
type Model interface {
	// Name has its version: the numbers of two models cannot be compared. When it is another one than before, all is read again.
	Name(ctx context.Context) (string, error)
	Of(ctx context.Context, texts []string) ([][]float32, error) // nil for a text that says nothing
}

// errNoModel is why there is no meaning although its store answers.
var errNoModel = errors.New("no model")

// Near is a question to a store for the meaning.
type Near struct {
	Index   string // under which it keeps what it was given
	Project string
	Like    []float32
	Kinds   []string // of sources
	Seen    Seen
	Limit   int
}

// Nearest is a passage, and how near it is: 1 is the same.
type Nearest struct {
	Source, Passage int64
	How             float64
}

// Meanings finds the passages that are the nearest, the best first. It looks at all that Seen has and leaves none out to be
// faster, so what this reader may not have changes nothing in the answer.
type Meanings interface {
	Near(ctx context.Context, q Near) ([]Nearest, error)
}

// MeaningHome keeps the numbers of the passages. An index that it does not have is an error there.
type MeaningHome interface {
	Home
	Meanings
}

// Means are the numbers of a passage.
type Means struct {
	Passage int64
	Like    []float32
}

// Meaning is what such a store is for, in HomeState.For and in Answer.Silent.
const Meaning = "meaning"

const (
	mostMeanings = 60   // passages that a store is asked for
	nearly       = 0.2  // less is chance
	mostMeant    = 8000 // letters of a passage that are compared. Of a longer one it is the beginning
	beside       = 2    // passages in Answer.Meant when the words have an answer
	instead      = 3    // and when they have none
	keepsAsking  = 3    // questions about rights that are left for what comes after
	meant        = 1.0  // what the nearest passage gets for it, against 1 for the best words (the exams gave the best with it)
)

const (
	meaningWaits = 5 * time.Second  // for what a question means
	meaningTakes = 20               // sources that are given to the model for one portion
	meaningStep  = 10 * time.Minute // and how long that may take: a model without a graphics card reads some ten texts in a second
)

// meantKinds are the sources whose sentences are compared. Code has none, and a commit is one line that its pull request has too.
var meantKinds = []string{Text, Decision, Lesson, Rule, Ticket, Change}

// meansNow counts up when a passage is given to the model in another way than before. Then all are read again.
const meansNow = "1"

// readsMeaning adds the numbers of each passage of a source.
func readsMeaning(ctx context.Context, k *Keeper, s persistence.MemorySource, set int64, h *Held) error {
	h.Kind = s.Kind
	if !slices.Contains(meantKinds, s.Kind) {
		return nil
	}
	passages, err := raw(k.o.Store).Passages(ctx, []int64{set}, nil, s.ID)
	if err != nil || len(passages) == 0 {
		return err
	}
	texts := make([]string, len(passages))
	for i, p := range passages {
		texts[i] = short(p.Head+"\n"+p.Body, mostMeant)
	}
	all, err := k.o.Model.Of(ctx, texts)
	if err != nil {
		return fmt.Errorf("%w: %w", errNoModel, err)
	}
	for i, like := range all {
		if like != nil {
			h.Means = append(h.Means, Means{passages[i].ID, like})
		}
	}
	return nil
}

// near are the passages that mean what somebody asks, and that this reader may have. Without a store for it, and when that
// does not answer, there are none.
func (k *Keeper) near(ctx context.Context, ids []int64, project, words string, kinds []string, answer *Answer) ([]Nearest, error) {
	if k.meaning == nil || len(ids) == 0 {
		return nil, nil
	}
	of := meantKinds
	if len(kinds) > 0 {
		if of = slices.DeleteFunc(slices.Clone(kinds), func(s string) bool { return !slices.Contains(meantKinds, s) }); len(of) == 0 {
			return nil, nil
		}
	}
	index, why, is := k.ready(ctx, k.meaning, project)
	if !is {
		if why != "" {
			answer.Silent = append(answer.Silent, Silent{Meaning, why})
		}
		return nil, nil
	}
	soon, end := context.WithTimeout(ctx, meaningWaits)
	like, err := k.o.Model.Of(soon, []string{words})
	end()
	var all []Nearest
	if err != nil {
		err = fmt.Errorf("%w: %w", errNoModel, err)
	} else if like[0] != nil {
		all, err = k.nearest(ctx, Near{Index: index, Project: project, Like: like[0], Kinds: of, Seen: Seen{Sets: ids}, Limit: mostMeanings})
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, err
		}
		answer.Silent = append(answer.Silent, Silent{Meaning, k.meaning.fails(err)})
		return nil, nil
	}
	return all, nil
}

func (k *Keeper) nearest(ctx context.Context, q Near) ([]Nearest, error) {
	home := k.meaning.Home.(MeaningHome)
	ask := func() ([]Nearest, error) {
		all, err := home.Near(ctx, q)
		return slices.DeleteFunc(all, func(n Nearest) bool { return n.How < nearly }), err
	}
	if g, gated := k.o.Store.(*gate); gated {
		seen, err := g.settled(ctx, keepsAsking, func(possible Seen) (sources []int64, err error) {
			q.Seen = possible
			all, err := ask()
			for _, n := range all {
				sources = append(sources, n.Source)
			}
			return sources, err
		})
		if err != nil {
			return nil, err
		}
		q.Seen = seen
	}
	return ask()
}

// lift gives what the words have found more when it is near in its meaning too.
func lift(near []Nearest, ranked []*found) {
	if len(near) == 0 || len(ranked) == 0 {
		return
	}
	most, how := meant*ranked[0].score/near[0].How, map[int64]float64{}
	for _, n := range near {
		how[n.Passage] = n.How
	}
	for _, f := range ranked {
		best := 0.0
		for i := range f.passages {
			s := &f.passages[i]
			best = max(best, how[s.ID])
			s.score += most * how[s.ID]
			s.words += most * how[s.ID]
		}
		f.score += most * best
		slices.SortStableFunc(f.passages, func(a, b scored) int {
			return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.ID, b.ID))
		})
	}
	slices.SortStableFunc(ranked, func(a, b *found) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(b.source, a.source))
	})
}

// meantBy are the sources of the nearest passages, the best first.
func meantBy(near []Nearest) (all []*found) {
	by := map[int64]*found{}
	for _, n := range near {
		f := by[n.Source]
		if f == nil {
			f = &found{source: n.Source}
			by[n.Source], all = f, append(all, f)
		}
		f.passages = append(f.passages, scored{MemoryPassage: persistence.MemoryPassage{ID: n.Passage, Source: n.Source}, score: n.How, words: n.How})
	}
	return all
}

// besides fills Answer.Meant with the passages that no other list has.
func (k *Keeper) besides(ctx context.Context, ids []int64, p Project, near []Nearest, words []asked, answer *Answer) error {
	most, has := beside, map[string]bool{}
	if len(answer.Results) == 0 {
		most = instead
	}
	for _, h := range slices.Concat(answer.Results, answer.Near) {
		has[h.ID] = true
	}
	all := meantBy(near)
	hits, err := k.show(ctx, ids, p, all, words, min(len(all), most+len(has)))
	if err != nil {
		return err
	}
	for _, h := range hits {
		if !has[h.ID] && most > 0 {
			has[h.ID], most = true, most-1
			answer.Meant = append(answer.Meant, h)
		}
	}
	return nil
}
