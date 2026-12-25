package runtime

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// claude is the input of claude-code as it was measured with 2.1.357 and 2.1.185: what
// it draws, and what it does with Ctrl+S, Enter and Backspace.
type claude struct {
	text, stash string
	page        string        // the last line of a page that is open instead of the input
	hint        string        // stands in grey in the empty input
	older       bool          // 2.1.185
	draws       time.Duration // so long after a key the screen shows it
	shown       string
	at          time.Time // when a key came that is not drawn yet
	typed, last time.Time // when a person typed, and when Enter was pressed
	sent        []string
	shell       []string // what ran as a command
	lost        string   // came right behind an Enter
	intoPage    string
	next        string        // what the person types as soon as their keys go through again
	keys        chan struct{} // as Session.Hold; a mutex would stop the clock of the test
	done        chan struct{}
}

func (c *claude) runs() *claude { c.keys = make(chan struct{}, 1); return c }

func (c *claude) draw() string {
	rule := strings.Repeat("─", 60)
	lines := []string{"❯ hello", "", "● I see."}
	for _, m := range c.sent {
		lines = append(lines, "❯ "+m)
	}
	lines = append(lines, "✻ Worked for 0s", rule)
	switch {
	case c.page != "":
		lines = append(lines, "Which colour?", "❯ 1. Red", "2. Green", c.page)
	default:
		mark, text := "❯ ", c.text
		if after, ok := strings.CutPrefix(text, "!"); ok {
			mark, text = "! ", after
		} else if text == "" {
			text = c.hint
		}
		foot := "⏵⏵ bypass permissions on (shift+tab to cycle) · esc to interrupt"
		if c.stash != "" {
			foot += "   draft stashed"
		}
		lines = append(lines, mark+strings.ReplaceAll(text, "\n", "\r\n  "), rule, foot)
	}
	return "\x1b[H" + strings.Join(lines, "\x1b[K\r\n") + strings.Repeat("\r\n\x1b[K", 24-len(lines)-strings.Count(c.text, "\n"))
}

func (c *claude) RingSnapshot() []byte {
	if time.Since(c.at) >= c.draws {
		c.shown = c.draw()
	}
	return []byte(c.shown)
}

func (c *claude) key(b string) {
	c.RingSnapshot() // what was to be seen until now
	if time.Since(c.last) < 100*time.Millisecond {
		c.lost += b
	}
	c.at = time.Now()
	if c.page != "" {
		c.intoPage += b
		return
	}
	command := strings.HasPrefix(c.stash, "/") || strings.HasPrefix(c.stash, "!")
	switch b {
	case putAway:
		switch {
		case c.text == "":
			c.text, c.stash = c.stash, ""
		case c.older && strings.HasPrefix(c.text, "!"):
			c.text, c.stash = "!", c.text[1:]
		default:
			c.text, c.stash = "", c.text
		}
	case "\x7f":
		c.text = c.text[:max(0, len(c.text)-1)]
	case "\r":
		c.last = time.Now()
		if strings.HasPrefix(c.text, "!") {
			c.shell = append(c.shell, c.text)
		} else if c.text != "" {
			c.sent = append(c.sent, c.text)
		}
		c.text = ""
		if !command {
			c.text, c.stash = c.stash, ""
		}
	default:
		c.text += b
	}
}

// person does something at the terminal as soon as that goes through.
func (c *claude) person(does func()) {
	c.keys <- struct{}{}
	does()
	<-c.keys
}

func (c *claude) types(keys string) { c.typed = time.Now(); c.key(keys) }

func (c *claude) Inject(b []byte) (int, error) { c.key(string(b)); return len(b), nil }
func (c *claude) Rows() int                    { return 24 }
func (c *claude) Done() <-chan struct{}        { return c.done }
func (c *claude) Hold() func() {
	c.keys <- struct{}{}
	return func() {
		if len(c.sent) > 0 && c.next != "" {
			c.types(c.next)
			c.next = ""
		}
		<-c.keys
	}
}
func (c *claude) LastOperatorWrite() time.Time { return c.typed }
func (c *claude) LastEnter() time.Time         { return c.last }
func (c *claude) AfterEnter()                  { time.Sleep(120 * time.Millisecond) }

const words = "[agenity-knock taskID=7 from=w0]"

// give types a message as Agenity does, and says how long that took.
func (c *claude) give(t *testing.T, waits func()) time.Duration {
	t.Helper()
	began := time.Now()
	err := typeWhenFree(c, words, func() error {
		_, _ = c.Inject([]byte(words))
		time.Sleep(120 * time.Millisecond)
		_, _ = c.Inject([]byte("\r"))
		return nil
	}, waits)
	if err != nil {
		t.Errorf("the message was not typed: %v", err)
	}
	return time.Since(began)
}

func TestAMessageAndTheHalfLineOfAPerson(t *testing.T) {
	for _, c := range []struct {
		what, text, after string
		older             bool
	}{
		{"nothing", "", "", false},
		{"half a line", "please look at ", "please look at ", false},
		{"a command", "/model ", "/model ", false},
		{"for a shell", "!ls", "!ls", false},
		{"two lines", "one\ntwo", "one\ntwo", false},
		{"half a line, older", "please look at ", "please look at ", true},
		{"for a shell, older", "!ls", "ls", true},
	} {
		for _, draws := range []time.Duration{0, 80 * time.Millisecond, 700 * time.Millisecond, 1500 * time.Millisecond} {
			t.Run(c.what+", draws after "+draws.String(), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					p := (&claude{older: c.older, draws: draws, next: "x"}).runs()
					if c.text != "" {
						p.types(c.text)
					}
					p.give(t, nil)
					time.Sleep(time.Second)
					if !slices.Equal(p.sent, []string{words}) || p.shell != nil {
						t.Errorf("the agent got %q, and a shell %q; it has to get the message alone", p.sent, p.shell)
					}
					if p.text != c.after+"x" || p.lost != "" {
						t.Errorf("in the input stands %q, want %q; lost %q", p.text, c.after+"x", p.lost)
					}
				})
			})
		}
	}
}

func TestAMessageWaitsWhileAPersonTypes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := (&claude{draws: 80 * time.Millisecond}).runs()
		p.types("a")
		go func() {
			for range 10 {
				time.Sleep(2 * time.Second)
				p.person(func() { p.types("b") })
			}
		}()
		if took := p.give(t, nil); took < 20*time.Second+personPause || took > 20*time.Second+3*personPause {
			t.Errorf("it was typed after %s", took)
		}
		if want := "a" + strings.Repeat("b", 10); p.text != want || !slices.Equal(p.sent, []string{words}) {
			t.Errorf("in the input stands %q, want %q; the agent got %q", p.text, want, p.sent)
		}
	})
}

func TestAMessageIsNotTheAnswerToAQuestion(t *testing.T) {
	for _, line := range []string{"↑/↓ to navigate · enter to select · esc to cancel", "↓ to navigate · ↑ to switch tabs · esc to go back", "Showing detailed transcript · ctrl+o to toggle"} {
		synctest.Test(t, func(t *testing.T) {
			p, said := (&claude{page: line}).runs(), 0
			go func() {
				time.Sleep(time.Hour)
				p.person(func() { p.page = "" }) // the answer
			}()
			took := p.give(t, func() { said++ })
			if p.intoPage != "" || !slices.Equal(p.sent, []string{words}) || took < time.Hour || took > time.Hour+lookLater+time.Second {
				t.Errorf("%s: after %s the question got %q, the agent %q", line, took, p.intoPage, p.sent)
			}
			if said != 1 {
				t.Errorf("%s: it was said %d times that a message waits", line, said)
			}
		})
	}
}

// An Enter key held down holds a message back for as long, and no longer.
func TestAMessageComesWhenTheEnterKeyIsLetGo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := (&claude{draws: 80 * time.Millisecond}).runs()
		p.types("\r")
		go func() {
			for range 300 {
				time.Sleep(33 * time.Millisecond)
				p.person(func() { p.types("\r") })
			}
		}()
		if took := p.give(t, nil); took < 9*time.Second || took > 12*time.Second || !slices.Equal(p.sent, []string{words}) {
			t.Errorf("after %s the agent got %q", took, p.sent)
		}
	})
}

// claude-code keeps one text only: a second one would take the place of the first.
func TestATextThatAPersonHasPutAwayStays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := (&claude{stash: "the first"}).runs()
		p.types("the second")
		go func() {
			time.Sleep(time.Hour)
			p.person(func() { p.types("\r") })
		}()
		if took := p.give(t, nil); took < time.Hour {
			t.Errorf("it was typed after %s", took)
		}
		time.Sleep(time.Second)
		if p.text != "the first" || !slices.Equal(p.sent, []string{"the second", words}) {
			t.Errorf("in the input stands %q, the agent got %q", p.text, p.sent)
		}
	})
}

func TestAHintInGreyIsNoTextOfAPerson(t *testing.T) {
	for hint, limit := range map[string]time.Duration{"Press up to edit queued messages": 500 * time.Millisecond, "write the tests for it": 3 * time.Second} {
		synctest.Test(t, func(t *testing.T) {
			p := (&claude{hint: hint}).runs()
			if took := p.give(t, nil); took > limit || !slices.Equal(p.sent, []string{words}) {
				t.Errorf("%q: after %s the agent got %q", hint, took, p.sent)
			}
		})
	}
}

// The last line of Qwen Code while it works looks like that of a page of claude-code.
func TestAnAgentOfAnotherKindGetsItAtOnce(t *testing.T) {
	r, sess := &Runtime{info: map[string]*SessionInfo{}}, &session.Session{ID: "q-1"}
	if _, is := r.typist(sess).(unread); is {
		t.Error("the screen of an agent that is not in the list yet is not read")
	}
	for slug, want := range map[string]bool{"qwen-code": true, "sovereign-shell": true, "claude-code": false, "": false} {
		r.info["q-1"] = &SessionInfo{AgentSlug: slug}
		if _, is := r.typist(sess).(unread); is != want {
			t.Errorf("%q: %v, want %v", slug, is, want)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		p := (&claude{page: "Enter to steer · Ctrl+Q to queue"}).runs()
		err := typeWhenFree(unread{p}, words, func() error { _, err := p.Inject([]byte(words)); return err }, nil)
		if err != nil || p.intoPage != words {
			t.Errorf("it got %q, %v", p.intoPage, err)
		}
	})
}

func TestAMessageForAnAgentThatEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := (&claude{page: "esc to cancel", done: make(chan struct{})}).runs()
		go func() {
			time.Sleep(time.Minute)
			close(p.done)
		}()
		if err := typeWhenFree(p, words, func() error { t.Error("it was typed"); return nil }, nil); err == nil {
			t.Error("nobody hears that it was not typed")
		}
	})
}
