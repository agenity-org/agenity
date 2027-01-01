package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/foryou"
)

// What Agenity itself lays into the Inbox of a person (docs/adr/0065): a yes that it needs, something to look at, news.
// Whoever makes it says by a name what follows from the answer, and not with a function in the item: an answer can come
// after Agenity has begun again, and then the name still leads there.

// AfterAnswer does what follows from the answer to an item. It gets the item as it was shown, and the ID of it is the key
// against doing it twice: it is called again only when Agenity ended before it was done. An error lets the item wait
// again, and the person reads its sentence.
type AfterAnswer func(ctx context.Context, i foryou.Item) error

// ErrGoesOn is what such a function gives back when it has only begun: it says itself when it is done, with Followed.
var ErrGoesOn = errors.New("it goes on")

type afterAnswers struct {
	mu  sync.Mutex
	all map[string]AfterAnswer
}

// Puts lays something into the Inbox of i.Person ("" is the first person), of somebody who may read it where that one may not, or
// of an owner of its project where that one is not in it. See foryou.List.Put for what Key does.
func (r *Runtime) Puts(i foryou.Item) (foryou.Item, foryou.Was) {
	i.At = time.Now()
	i.ID, i.From = cmp.Or(i.ID, newMessage(i.At)), cmp.Or(i.From, Itself)
	who, only := []string{i.Person}, (*[]string)(nil)
	if persons, some := a2a.WhoReads(i.Private); some { // see only.go
		only, who = &persons, append(who, persons...)
	}
	i.Over, i.Person = cmp.Or(i.Over, foryou.ByRule), r.whoIn(i.Team, only, who...)
	if i.Kind == foryou.Approval && len(i.Choices) == 0 {
		i.Choices = foryou.YesOrNo()
	}
	i, was := r.forYou.Put(i)
	if was == foryou.New || was == foryou.Changed {
		r.wakeForPerson(i.Team)
	}
	return i, was
}

// TakesBack ends what lies there with this key: nobody needs the answer any more.
func (r *Runtime) TakesBack(key, why string) {
	for _, i := range r.forYou.TakesBack(key, why, time.Now()) {
		r.wakeForPerson(i.Team)
	}
}

// WhenSaid names what follows from the answers to items with this Does. What was answered before Agenity ended, and is not
// done yet, is done now.
func (r *Runtime) WhenSaid(does string, do AfterAnswer) {
	r.follows.mu.Lock()
	if r.follows.all == nil {
		r.follows.all = map[string]AfterAnswer{}
	}
	r.follows.all[does] = do
	r.follows.mu.Unlock()
	if left := r.forYou.Undone(does); len(left) > 0 {
		go func() {
			for _, i := range left {
				if err := r.FollowsFrom(context.Background(), i); err != nil {
					fmt.Fprintf(os.Stderr, "[inbox] what follows from the answer to %q: %v\n", i.Title, err)
				}
			}
		}()
	}
}

// FollowsFrom does what follows from an answer that is written down already.
func (r *Runtime) FollowsFrom(ctx context.Context, i foryou.Item) error {
	if i.Does == "" {
		return nil
	}
	r.follows.mu.Lock()
	do := r.follows.all[i.Does]
	r.follows.mu.Unlock()
	var err error
	if do == nil {
		err = fmt.Errorf("this Agenity does not know how to do that")
	} else {
		err = do(ctx, i)
	}
	if errors.Is(err, ErrGoesOn) {
		return nil
	}
	r.Followed(i.ID, i.Team, err)
	return err
}

// Comes notes for the person what came of the answer to an item of a project, and Followed that all is done that follows from it.
func (r *Runtime) Comes(id, project, words string) {
	r.forYou.Comes(id, words)
	r.wakeForPerson(project)
}

func (r *Runtime) Followed(id, project string, err error) {
	r.forYou.Did(id, err, time.Now())
	r.wakeForPerson(project)
}
