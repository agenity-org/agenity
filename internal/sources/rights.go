package sources

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence"
)

var _ memory.Rights = (*Keeper)(nil)

// waitsFor is how long a source has for the answer whether somebody may open something. No answer is no.
const waitsFor = 2 * time.Second

// Closed is the second key when no connection can be read at all: it says no to everybody.
type Closed struct{}

// May implements memory.Rights.
func (Closed) May(_ context.Context, _ string, _, names []string) ([]bool, string) {
	return make([]bool, len(names)), unknown
}

// unknown is said when nobody can tell where a document lies.
const unknown = "The documents that lie elsewhere were not looked at: Agenity cannot read now who may open them."

// says are the sentences for a person, or for an agent that tells them, with the name of the service in front. None says what there is.
var says = map[string]string{
	Silent:    " did not answer, so the documents that lie there were not looked at.",
	Busy:      " asks to wait, so the documents that lie there were not looked at. It goes on by itself.",
	Resting:   " rests, so the documents that lie there were not looked at. The Library says why, and how it goes on.",
	SignedOut: " does not take the sign-in any more, so the documents that lie there were not looked at. Their person signs in again under Connectors.",
	NoAccount: " opens with no account now, so the documents that lie there were not looked at. Their person gives a new one under Connectors.",
	Off:       " is switched off, so the documents that lie there were not looked at.",
}

func (k *Keeper) silence(c *Connection, state string) string {
	name := c.Account.Name
	if c.Kind != Given {
		name, _ = k.here(c.Kind, c.Ask.Sites)
	}
	return name + cmp.Or(says[state], says[Silent])
}

// locates fills in where files lie, for a source that knows them by nothing else. What is not in the table of this person has no place, and they
// may not open it.
func (k *Keeper) locates(ctx context.Context, c *Connection, refs []Ref) error {
	if c.Kind != Given {
		return nil
	}
	ids := make([]string, len(refs))
	for i, r := range refs {
		ids[i] = r.ID
	}
	all, err := k.o.Store.Found(ctx, c.ID, ids...)
	if err != nil {
		return err
	}
	for i, r := range refs {
		if at := slices.IndexFunc(all, func(one persistence.SourceItem) bool { return one.ID == r.ID }); at >= 0 {
			refs[i].In, refs[i].Name = all[at].Parent, all[at].Name
		}
	}
	return nil
}

// May implements memory.Rights. Each person is asked for with their own sign-in, and one who has no connection to a document may not open it.
func (k *Keeper) May(ctx context.Context, project string, persons, names []string) (may []bool, silent string) {
	may = make([]bool, len(names))
	all, err := k.all(ctx)
	if err != nil || len(persons) == 0 {
		return may, unknown
	}
	ctx, cancel := context.WithTimeout(ctx, waitsFor)
	defer cancel()
	var mu sync.Mutex
	var asking sync.WaitGroup
	yes := make([][]bool, len(persons)) // of each person
	for n, person := range persons {
		yes[n] = make([]bool, len(names))
		for _, c := range all {
			if now, here := k.o.Owners.Whose(c.ID); !here || now != person {
				continue
			}
			var refs []Ref
			var of []int
			for i, name := range names {
				if kind, r := parts(name); kind == c.Kind && slices.ContainsFunc(c.Places, func(p *Place) bool { return p.Project == project && p.Drive == r.Drive }) {
					refs, of = append(refs, r), append(of, i)
				}
			}
			files := k.of(c).files
			if len(refs) == 0 || files == nil {
				continue
			}
			asking.Go(func() {
				if k.locates(ctx, c, refs) != nil {
					mu.Lock()
					defer mu.Unlock()
					silent = unknown
					return
				}
				var is []bool
				var err error
				if c.State == SignedOut {
					err = &Trouble{State: SignedOut}
				} else {
					is, err = files.MayRead(ctx, refs)
				}
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					silent = k.silence(c, StateOf(err))
					return
				}
				for j, i := range of {
					if j < len(is) && is[j] {
						yes[n][i] = true
					}
				}
			})
		}
	}
	asking.Wait()
	for i := range names {
		may[i] = !slices.ContainsFunc(yes, func(y []bool) bool { return !y[i] })
	}
	return may, silent
}
