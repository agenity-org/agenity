package runtime

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/drive/drivetest"
)

// How much an agent has read when it begins with its second and its fifth ticket: its program gives its model all of its conversation at each step.
// At each ticket it says 4000 words, about 35,000 characters, and each page here is as long as one may be. docs/adr/0071 has the numbers.
func TestWhatANextTicketReadsAgain(t *testing.T) {
	h := newSpokenHouse(t)
	h.page = func(string, Ticket, string) string { return strings.Repeat("A page. ", 2000) }
	h.bob()
	in := func(words string) (told, all int, is bool) { // in the conversation in which this was said, and before it
		files, _ := filepath.Glob(filepath.Join(h.program, "bob", "*.kept"))
		for _, f := range files {
			told, all = 0, 0
			for _, k := range drivetest.KeptBy(f) {
				if k.Kind == "user" && strings.Contains(k.Text, words) {
					return told, all, true
				}
				if all += utf8.RuneCountInString(k.Text); k.Kind == "user" {
					told += utf8.RuneCountInString(k.Text)
				}
			}
		}
		return 0, 0, false
	}
	reads := map[int]int{}
	for n := 1; n <= 5; n++ {
		ok(t, h.r.GiveTicket("bob", Ticket{Repo: thePage, Number: n}))
		words := fmt.Sprintf("Ticket #%d is yours", n)
		id := h.says("lead", "bob", words+".\nquickly 4000", false)
		until(t, "it has its ticket", func() bool { h.r.lookAtShifts(time.Now()); _, _, is := in(words); return is })
		told, all, _ := in(words)
		reads[n] = all
		t.Logf("before ticket %d: %d characters in its conversation, %d of them what it was told", n, all, told)
		h.ended(h.open("bob"), id)
		until(t, "it has nothing to do", func() bool { d := h.wanted("bob"); return d.work.Turn.IsZero() && len(d.work.Unread) == 0 })
		until(t, "its conversation works", func() bool {
			h.r.lookAtShifts(time.Now().Add(2 * time.Minute))
			d := h.wanted("bob")
			return d.took == nil || d.took.Worked
		})
		h.r.HandedIn("bob", n, false)
	}
	for _, n := range []int{2, 5} {
		if reads[n] > 2*mostPage {
			t.Errorf("at ticket %d it reads %d characters again", n, reads[n])
		}
	}
}
