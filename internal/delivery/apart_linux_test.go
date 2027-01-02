package delivery

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// An installation where only Agenity runs in its container: what an agent has pushed gets a box of its own, or nobody runs it. See
// docs/adr/0094.
func TestNothingOfAProjectRunsBesideAgenity(t *testing.T) {
	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	t.Run("there is no box", func(t *testing.T) {
		b := newBench(t)
		b.run()
		b.push("feat/a", "a (#7)", nil)
		time.Sleep(200 * time.Millisecond) // ten looks
		is := b.rounds.Show("")
		if len(is.Rounds) != 0 {
			t.Errorf("a round has begun: %+v", is.Rounds)
		}
		const says = "No check runs: in this installation the code of a project runs only in a container of its own, and it gets none, because "
		if !strings.HasPrefix(is.Off, says) || strings.HasSuffix(is.Off, "because .") {
			t.Errorf("the page says %q", is.Off)
		}
	})
	t.Run("there is one", func(t *testing.T) {
		b := newBench(t)
		b.boxed()
		b.run()
		if one := b.ends(b.push("feat/a", "a (#7)", nil), Green); one.Where == "" || strings.Contains(one.Where, "beside Agenity") {
			t.Errorf("it ran: %q", one.Where)
		}
	})
	t.Run("whoever asks", func(t *testing.T) { // the checks, the stock of a project and the searches all begin a program here
		if out, _, err := boxed(t, t.Context(), t.TempDir(), "echo it runs", nil); !errors.Is(err, ErrNotBeside) {
			t.Errorf("%q, %v", out, err)
		}
	})
}
