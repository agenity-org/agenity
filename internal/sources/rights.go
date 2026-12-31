package sources

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/memory"
)

var _ memory.Rights = (*Keeper)(nil)

// waitsFor is how long a source has for the answer whether somebody may open something. No answer is no.
const waitsFor = 2 * time.Second

// Closed is the second key when no connection can be read at all: it says no to everybody.
type Closed struct{}

// May implements memory.Rights.
func (Closed) May(_ context.Context, _ string, _, names []string) ([]bool, string) {
	return make([]bool, len(names)), says[Silent]
}

// says are the sentences for a person, or for an agent that tells them. None says what there is.
var says = map[string]string{
	Silent:    "OneDrive or SharePoint did not answer, so the documents that lie there were not looked at.",
	Busy:      "Microsoft asks to wait, so the documents that lie there were not looked at. It goes on by itself.",
	Resting:   "What lies in OneDrive or SharePoint rests, so it was not looked at. The Library says why, and how it goes on.",
	SignedOut: "The sign-in at Microsoft does not count any more, so the documents that lie there were not looked at. Their person signs in again in the Library.",
}

// May implements memory.Rights. Each person is asked for with their own sign-in, and one who has no connection to a document may not open it.
func (k *Keeper) May(ctx context.Context, project string, persons, names []string) (may []bool, silent string) {
	may = make([]bool, len(names))
	all, err := k.all(ctx)
	if err != nil || len(persons) == 0 {
		return may, says[Silent]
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
					if silent = says[StateOf(err)]; silent == "" {
						silent = says[Silent]
					}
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
