package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
)

// What the person wrote to an agent whose program ends at once is not lost. They read why it
// ended, and the first program that stays hears it, once: also after another try that ended,
// and when Agenity was started anew meanwhile.
func TestWhatThePersonWroteIsHeardByTheProgramThatStays(t *testing.T) {
	for _, by := range []string{"the person", "the next Agenity"} {
		t.Run("started by "+by, func(t *testing.T) {
			p := newPlace(t)
			fault := filepath.Join(p.bin, "lead.ends")
			write(t, fault, "\x1b[31mNo room is left on this disk\x1b[0m\r\n")
			daemon := func() (*Runtime, *A2ADeliverer) {
				r := p.daemon()
				r.pace.pauses = []time.Duration{time.Hour}
				d := NewA2ADeliverer(r)
				d.SetTaskStore(p.store.Tasks(), "daemon")
				r.OnStartedAgain(d.SendMissed)
				loop(t, r)
				return r, d
			}
			r, d := daemon()
			writes := func(text string) string {
				t.Helper()
				task, _ := d.Deliver(context.Background(), a2a.Message{ContextID: "lead", From: "operator", Parts: []a2a.Part{{Kind: "text", Text: text}}})
				if task == nil {
					t.Fatalf("nobody knows of %q", text)
				}
				return task.ID
			}
			state := func(id string) string {
				row, err := p.store.Tasks().Get(context.Background(), id)
				if err != nil {
					t.Fatal(err)
				}
				return row.State
			}
			heard := func(id string) (n int) {
				for _, line := range p.heard("lead") {
					if strings.Contains(line, id) {
						n++
					}
				}
				return n
			}
			ended := func(id string) {
				t.Helper()
				until(t, "the person reads why, and that it did not get there", func() bool {
					why, since := r.Ended("lead")
					return strings.HasPrefix(why, "Its program ended soon after it was started. It said: “No room is left on this disk”") && !since.IsZero() && state(id) == string(a2a.TaskStateFailed)
				})
			}
			start := func() {
				t.Helper()
				if _, err := r.Start("lead"); err != nil {
					t.Fatalf("it cannot be started again: %v", err)
				}
			}

			if _, _, err := r.Spawn(SpawnSpec{Name: "lead", AgentSlug: "claude-code", Cwd: p.folder}); err != nil {
				t.Fatal(err)
			}
			wish := writes("Make a page")
			ended(wish)
			start()
			ended(wish)
			if err := os.Remove(fault); err != nil {
				t.Fatal(err)
			}
			if by == "the person" {
				start()
			} else {
				r.Shutdown(10 * time.Second)
				r, d = daemon()
			}
			until(t, "it hears the wish", func() bool { return heard(wish) > 0 })
			if why, _ := r.Ended("lead"); why != "" || state(wish) != string(a2a.TaskStateWorking) {
				t.Errorf("it runs, and the person reads %q; the wish is %s", why, state(wish))
			}

			// Whoever stops an agent knows that it hears nothing meanwhile.
			if err := r.StopAndKeep(Doer{Actor: "operator"}, "lead"); err != nil {
				t.Fatal(err)
			}
			stopped := writes("while it was stopped")
			if why, since := r.Ended("lead"); why != "" || !since.IsZero() {
				t.Errorf("a person stopped it, and reads %q, since %v", why, since)
			}
			start()
			last := writes("And now?")
			until(t, "it hears the last word", func() bool { return heard(last) > 0 })
			if heard(wish) != 1 || heard(stopped) != 0 {
				t.Errorf("it heard the wish %d times, and %d times what was written while it was stopped: %q", heard(wish), heard(stopped), p.heard("lead"))
			}
		})
	}
}

// The person reads what the program said in the words that Agenity itself has for it, and
// nothing of what stood on its screen once it took messages.
func TestWhyAProgramEnded(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	for says, want := range map[string]string{
		"Not logged in · Please run /login":                         "Claude does not accept the account \"ann@example.org\" any more. Sign in to it again under your picture, My subscriptions.",
		"You've hit your weekly limit · resets Monday":              "On the account \"ann@example.org\" there is no room left.",
		"This organization has been disabled.":                      "Claude does not let it use the account \"ann@example.org\" now. Another one can be connected under your picture, My subscriptions.",
		"error: unknown option '--fast'":                            "Its program ended soon after it was started. It said: “error: unknown option '--fast'”",
		"\x1b[2J":                                                   "Its program ended soon after it was started.",
		"The login page at /login is done\r\nbypass permissions on": "Its program ended soon after it was started.",
	} {
		name := strings.ToLower(strings.Map(func(c rune) rune {
			if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
				return c
			}
			return -1
		}, says))
		write(t, filepath.Join(p.bin, name+".ends"), says+"\r\n")
		if _, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", Cwd: p.folder, ClaudeTokenID: "work"}); err != nil {
			t.Fatal(err)
		}
		is := ""
		until(t, name+" has ended", func() bool { is, _ = r.Ended(name); return is != "" })
		if is != want {
			t.Errorf("after %q the person reads\n  %s\nwant\n  %s", says, is, want)
		}
	}
	p.start(r, SpawnSpec{Name: "left"})
	types(t, r, "left", "/exit") // without an error: then it is a stopped one
	until(t, "left is stopped, and the person reads why", func() bool {
		why, since := r.Ended("left")
		return r.IsStopped("left") && why == "Its program ended soon after it was started." && !since.IsZero()
	})
}
