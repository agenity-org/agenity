package runtime

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// An agent in a container of its own begins its new conversation there, and its files are as it left them, also those in no commit. The next
// Agenity goes on with the new conversation. When that cannot begin, the agent goes on in the one that it has, and knows what it knew.
func TestInItsContainerAnAgentBeginsAnew(t *testing.T) {
	for _, full := range []bool{false, true} {
		t.Run(map[bool]string{false: "it begins", true: "it cannot"}[full], func(t *testing.T) {
			m := newMovers(t)
			m.ahead = talksFor + time.Minute // the person who types here has gone by then
			m.works("ada", m.clones("ada"))
			m.r.mu.Lock()
			d := m.r.wantedLocked("ada")
			m.r.mu.Unlock()
			repo := m.r.repoOf(d)
			ok(t, m.r.GiveTicket("ada", Ticket{repo, 7}))
			m.says("ada", "remember pear", "noted")
			m.signsIn(m.r, "work", "max")
			m.looks("it has moved", m.settled("ada", "kubernetes"))
			m.container("ada", half)
			before := m.one("ada")
			if before.about.Ticket.Number != 7 || !slices.Equal(before.tickets, []Ticket{{repo, 7}}) {
				t.Fatalf("after the move its conversation is about %+v, and its tickets are %+v", before.about, before.tickets)
			}

			if full {
				write(t, filepath.Join(m.bin, "full"), "")
			}
			ok(t, m.r.GiveTicket("ada", Ticket{repo, 12}))
			m.r.HandedIn("ada", 7, false)
			m.looks("it is about to begin", func() bool { return m.one("ada").about.Ticket.Number == 12 })
			ahead := m.ahead
			m.ahead = 0 // its program has a minute to prove itself
			m.looks("its program has its page", func() bool {
				now := m.one("ada")
				return now.took.Told && now.far != nil && now.far.Begun && full == (now.took.Anew.Stays != "")
			})
			m.ahead = ahead
			m.looks("it works", m.settled("ada", "kubernetes"))
			now := m.one("ada")
			if now.id != before.id || full != (now.conversation == before.conversation) {
				t.Errorf("it was %s with the conversation %s and is %s with %s", before.id, before.conversation, now.id, now.conversation)
			}
			knows := "ada knows [plum]"
			if full {
				knows = "ada knows [pear plum]"
				if m.chat("It could not begin anew for ticket 12: ") != 1 {
					t.Errorf("the person has read %q", m.heard())
				}
			}
			m.says("ada", "remember plum", "noted")
			m.says("ada", "what do you know", knows)
			if got := m.container("ada", `grep -rl 'this conversation is about that one alone' "$HOME/.claude/projects" | wc -l`); strings.TrimSpace(got) != "1" {
				t.Errorf("its page is in %s conversations", got)
			}
			if got := m.container("ada", halfSays); got != halfIs {
				t.Errorf("its files are %s", got)
			}

			ok(t, os.RemoveAll(filepath.Join(m.bin, "full")))
			m.r.Shutdown(5 * time.Second)
			m.starts(true)
			m.looks("it runs again", m.settled("ada", "kubernetes"))
			m.says("ada", "what do you know", knows)
			if got := m.one("ada"); got.id != now.id || got.about.Ticket.Number != 12 {
				t.Errorf("the next Agenity goes on with %s about %+v", got.id, got.about)
			}
			if got := m.container("ada", halfSays); !strings.HasPrefix(got, halfIs) {
				t.Errorf("then its files are %s", got)
			}
		})
	}
}
