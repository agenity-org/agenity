package delivery

import (
	"context"
	"fmt"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
)

func (b *bench) FetchTags(_ context.Context, _, into string) error {
	if out, err := exec.Command("git", "-C", into, "fetch", "-q", "--force", b.origin, "+refs/tags/*:refs/tags/*").CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	return nil
}

// Somebody puts a tag on a commit, with words of its own or without, and whoever writes the log hears of each: those that were
// there before the oldest first, and a new one at one of the next looks.
func TestTagsAreHeard(t *testing.T) {
	b := newBench(t)
	first := gitIn(t, b.clone, "rev-parse", "HEAD")
	gitIn(t, b.clone, "tag", "v1")
	gitIn(t, b.clone, "push", "-q", "origin", "v1")
	r := b.open()
	var (
		mu    sync.Mutex
		heard []string
		when  []time.Time
	)
	r.OnTag(func(_ context.Context, repo string, t Tag) {
		mu.Lock()
		defer mu.Unlock()
		heard, when = append(heard, t.Name+" "+t.Commit), append(when, t.At)
		if repo != b.repo {
			heard = append(heard, repo)
		}
	})
	r.look(t.Context(), b.repo)
	b.goOn()
	second := b.push("main", "Merge the door (#12)", map[string]string{"door.txt": "open"})
	gitIn(t, b.clone, "tag", "-a", "-m", "what is new in it", "v2")
	gitIn(t, b.clone, "push", "-q", "origin", "v2")
	want := []string{"v1 " + first, "v1 " + first, "v2 " + second} // the older ones once more: the log knows them
	for end := time.Now().Add(90 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		mu.Lock()
		is := slices.Clone(heard)
		mu.Unlock()
		if reflect.DeepEqual(is, want) {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("heard %v, and not %v", is, want)
		}
	}
	if since := time.Since(when[2]); since < 0 || since > time.Hour {
		t.Errorf("v2 is from %v", when[2])
	}
	b.stop()

	if is := r.Named(t.Context(), b.repo, first, second); !reflect.DeepEqual(is, ledger.Named{Tickets: []int{12}}) {
		t.Errorf("between both they name %+v", is)
	}
	for _, from := range []string{"", strings.Repeat("e", 40)} { // the first one, and after a commit that is gone
		if is := r.Named(t.Context(), b.repo, from, second); !slices.Equal(is.Tickets, []int{12, 1}) {
			t.Errorf("since %q they name %+v", from, is)
		}
	}
}

func TestTheNumbersOfMessages(t *testing.T) {
	is := numbersIn("The door opens (#7)\n\nCloses #8, and a colour is #ffffff or #123456789.\x00Merge branch 'x' into 'main'\n\nSee merge request ada/shop!31\x00wow!5")
	if want := (ledger.Named{Tickets: []int{7, 8}, Pulls: []int{31}}); !reflect.DeepEqual(is, want) {
		t.Errorf("%+v, and not %+v", is, want)
	}
}
