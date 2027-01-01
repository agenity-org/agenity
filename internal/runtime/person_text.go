package runtime

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
)

// A message is typed into the terminal in which a person types too. Behind the half
// line of a person it would be sent with it, or lost behind a command, and in a
// question of claude-code it would be the answer. So the code here reads the screen
// first. claude-code itself puts the text of a person away and takes it back.

const (
	// personPause is how long a person has not typed before their text is put away.
	personPause = 3 * time.Second
	// drawTime is what claude-code needs until the input is empty after an Enter.
	drawTime = 300 * time.Millisecond
	// sayWaits is when a message that cannot be typed becomes an event. From then on it
	// looks only every lookLater: a person may take hours.
	sayWaits = time.Minute
	// putAway puts the text in the input away, and brings it back when the input is empty.
	putAway = "\x13" // Ctrl+S
)

// typist is what typing beside a person needs of a session.
type typist interface {
	terminal
	Hold() (release func())
	AfterEnter()
	LastEnter() time.Time
}

// unread is an agent of another kind. What its screen says is not known, and could be
// taken for a question. So it gets everything at once.
type unread struct{ typist }

func (unread) RingSnapshot() []byte { return nil }

func (r *Runtime) typist(sess *session.Session) typist {
	r.mu.Lock()
	defer r.mu.Unlock()
	if info := r.info[sess.ID]; info != nil && info.AgentSlug != "" && !register.IsClaude(info.AgentSlug) {
		return unread{sess}
	}
	return sess
}

// inputLine is what the screen of claude-code says about its input.
type inputLine struct {
	seen bool   // the input is on the screen
	text string // what stands in it, without spaces: a person's, or a hint in grey
	away bool   // a text of the person is put away
	over string // what stands above it, without spaces: the conversation
	asks bool   // instead of the input there is a question, a menu or a page that waits for a key
}

// waitsForKey is the last line of all that claude-code shows instead of its input.
var waitsForKey = regexp.MustCompile(`(?i)\b(esc|enter|space|ctrl\+\w) to |↑/↓ to `)

func readInput(t terminal) (in inputLine) {
	lines := screen(t.RingSnapshot(), t.Rows())
	from, to, ok := inputBox(lines)
	if !ok {
		lines = slices.DeleteFunc(lines, func(l string) bool { return l == "" })
		for _, l := range lines[max(0, len(lines)-3):] {
			in.asks = in.asks || waitsForKey.MatchString(l) && !strings.Contains(l, "esc to interrupt")
		}
		return in
	}
	in.seen = true
	in.over = squeeze(lines[:from]...)
	in.text = strings.TrimLeft(squeeze(lines[from:to]...), "❯")
	if strings.HasPrefix(in.text, "Pressuptoeditqueuedmessages") {
		in.text = ""
	}
	in.away = strings.Contains(squeeze(lines[to:]...), "stashed")
	return in
}

// squeeze returns the lines as one text without spaces: claude-code breaks lines where it likes.
func squeeze(lines ...string) string {
	return strings.Join(strings.Fields(strings.Join(lines, " ")), "")
}

// inputBox says which lines are the input of claude-code. It stands between the last
// two rules, and begins with a mark: "!" when it is for a shell.
func inputBox(lines []string) (from, to int, ok bool) {
	var rules []int
	for i, l := range lines {
		if isRule(l) {
			rules = append(rules, i)
		}
	}
	if len(rules) < 2 {
		return 0, 0, false
	}
	from, to = rules[len(rules)-2]+1, rules[len(rules)-1]
	return from, to, from < to && (strings.HasPrefix(lines[from], "❯") || strings.HasPrefix(lines[from], "!"))
}

// typeIfFree calls send, which types a message, when nothing of a person is in its way.
// typed says whether it did. The keys of a person wait meanwhile.
func typeIfFree(t typist, send func() error) (typed bool, err error) {
	release := t.Hold()
	defer release()
	in, last, pause := readInput(t), t.LastOperatorWrite(), personPause
	if !t.LastEnter().Before(last) {
		pause = drawTime
	} // else a busy machine may not have drawn the last keys yet
	if in.asks || in.seen && (in.text != "" || time.Since(last) < pause) {
		return false, nil
	}
	return true, between(t, send)
}

// between calls send with a moment before and after it: claude-code takes an Enter and
// what comes right behind it for one pasted text.
func between(t typist, send func() error) error {
	t.AfterEnter()
	defer t.AfterEnter()
	return send()
}

// typeBeside does the same, and puts the text of a person away for it once they have
// not typed for a moment. It says false while they type, or a question is open.
// message is what send types, or a part that only it has.
func typeBeside(t typist, message string, send func() error) (typed bool, err error) {
	if typed, err = typeIfFree(t, send); typed {
		return typed, err
	}
	release := t.Hold()
	defer release()
	// claude-code keeps only one text: with one put away, a second one has to stay.
	in := readInput(t)
	if !in.seen || in.text == "" || in.away || time.Since(t.LastOperatorWrite()) < personPause {
		return false, nil
	}
	if _, err = t.Inject([]byte(putAway)); err != nil {
		return true, err
	}
	// A hint in grey stays: there was no text of a person. Older versions leave the
	// mark for a shell, and the message would be a command for it.
	away := false
	for end := time.Now().Add(2 * time.Second); !away && time.Now().Before(end); {
		time.Sleep(drawTime / 3)
		switch readInput(t).text {
		case "":
			away = true
		case "!":
			_, _ = t.Inject([]byte("\x7f"))
		}
	}
	if err = between(t, send); err == nil && away && !broughtBack(t, in.text, message) {
		fmt.Fprintf(os.Stderr, "[agenity-messages] a text that somebody had begun to type may be put away in claude-code; Ctrl+S in the empty input brings it back\n")
	}
	return true, err
}

// broughtBack waits until text stands in the input again. claude-code brings it back
// when the message is sent, but not when it begins with "/" or "!"; an older one brings
// it back without that "!".
func broughtBack(t typist, text, message string) bool {
	if text == "!" {
		return true
	}
	message = squeeze(message)
	message = message[:min(len(message), 40)]
	pressed, empty, began := false, 0, time.Now()
	for ; time.Since(began) < 8*time.Second; time.Sleep(drawTime / 3) {
		switch in := readInput(t); {
		case in.text == text, "!"+in.text == text:
			return true
		case !in.seen || in.text != "" || !strings.Contains(in.over, message) && time.Since(began) < 5*time.Second:
			// It has not taken the message yet, or not drawn that. The key would put
			// the text away that comes back a moment later.
			empty = 0
		case !pressed:
			if empty++; empty == 3 {
				_, _ = t.Inject([]byte(putAway))
				pressed = true
			}
		}
	}
	return false
}

// typeWhenFree types a message as soon as that can be done beside a person. It returns
// an error when the agent ends before. waits is called once when it takes long.
func typeWhenFree(t typist, message string, send func() error, waits func()) error {
	for began, every := time.Now(), lookEvery.is(); ; {
		if typed, err := typeBeside(t, message, send); typed {
			return err
		}
		if every == lookEvery.is() && time.Since(began) > sayWaits {
			every = lookLater
			if waits != nil {
				waits()
			}
		}
		select {
		case <-t.Done():
			return session.ErrClosed
		case <-time.After(every):
		}
	}
}

func (r *Runtime) typeWhenFree(sess *session.Session, message string, send func() error) error {
	return typeWhenFree(r.typist(sess), message, send, func() {
		r.messageWaits(sess, "in its terminal a question or a menu is open, or somebody has begun to type")
	})
}

// messageWaits makes an event of it that a message cannot be typed for long.
func (r *Runtime) messageWaits(sess *session.Session, why string) {
	name := sess.ID
	r.mu.Lock()
	if info := r.info[sess.ID]; info != nil {
		name = info.Name
	}
	r.mu.Unlock()
	r.RecordEvent(Event{Kind: "message_waits", Actor: "runtime", Body: fmt.Sprintf("a message for %q waits: %s", name, why), Meta: map[string]any{"name": name}})
}
