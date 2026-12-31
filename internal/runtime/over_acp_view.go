package runtime

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// view is the terminal of an agent that Agenity talks with: it shows the conversation, and a line
// that a person types there is a message to the agent.
type view struct {
	session.Program // of the carrier: its number, its signals, its end
	said            func(person, text string, private bool)
	stops           func()
	private         func(person string) bool   // whether what they type now is for the agent alone, nil when it never is
	name            func(person string) string // when there are several

	mu    sync.Mutex
	some  *sync.Cond
	out   []byte
	over  bool
	about string // the text that is being shown
	mid   bool   // the cursor stands behind a text
	held  string // what came while somebody types, and is no whole line yet
	first []byte // what came before the conversation

	person string       // who types now
	lines  []*typedLine // one of each person who does
	says   []typedLine  // messages that are on their way, the oldest first
	takes  bool         // somebody brings them
}

// typedLine is what one person types. The terminal is open to all who are here, but a line is of who has begun it.
type typedLine struct {
	person  string
	typed   []rune
	keys    []byte // the beginning of a sign or of a key
	paste   bool
	private bool // the agent waited for an answer of them alone while they typed. It can take the question back meanwhile
}

const (
	lastShown = 300 // events of the conversation that stand there after a start
	mostFirst = 8 << 10

	quietly = "\x1b[2m"
	normal  = "\x1b[0m"
	loudly  = "\x1b[1m"
	prompt  = "\r\x1b[2K› "

	// saysPastes lets the terminal of whoever looks say where something pasted begins and ends. Without it each line of that comes as one
	// that somebody has typed and sent off. It is said again now and then: who opens the terminal later sees only what it has shown last.
	saysPastes = "\x1b[?2004h"
)

func newView(t session.Program, said func(person, text string, private bool), stops func()) *view {
	v := &view{Program: t, said: said, stops: stops, out: []byte(saysPastes)}
	v.some = sync.NewCond(&v.mu)
	return v
}

// Resize is for the terminal of the carrier, and what that says has no lines.
func (v *view) Resize(rows, cols uint16) error { return nil }

func (v *view) Read(b []byte) (int, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for len(v.out) == 0 && !v.over {
		v.some.Wait()
	}
	if len(v.out) == 0 {
		return 0, io.EOF
	}
	n := copy(b, v.out)
	v.out = v.out[n:]
	return n, nil
}

func (v *view) ends() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.over = true
	v.some.Broadcast()
}

// shows prints what stands in the terminal before the conversation, such as git while it clones.
func (v *view) shows(b []byte) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if room := mostFirst - len(v.first); room > 0 {
		v.first = append(v.first, b[:min(room, len(b))]...)
	}
	v.out = append(v.out, b...)
	v.some.Broadcast()
}

func (v *view) shown() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return string(v.first)
}

// tells prints an event.
func (v *view) tells(e drive.Event) {
	v.mu.Lock()
	defer v.mu.Unlock()
	switch e.Kind {
	case drive.Told:
		var d drive.ToldData
		e.Read(&d)
		text := e.Text
		if d.Says != "" {
			text = d.Says
		}
		who := d.From
		if who == "" || who == "daemon" {
			who = "Agenity"
		}
		v.block(saysPastes + loudly + "› " + safe(who) + normal + "  " + indent(safe(text)))
	case drive.Said, drive.Thought:
		if v.about != e.Kind+e.About {
			v.fresh()
			v.about = e.Kind + e.About
		}
		text := safe(e.Text)
		if e.Kind == drive.Thought {
			text = quietly + text + normal
		}
		v.put(text)
		v.mid = !strings.HasSuffix(e.Text, "\n")
	case drive.ToolBegan:
		var d drive.ToolData
		e.Read(&d)
		what := d.Title
		if what == "" {
			what = d.Name
		}
		v.block(quietly + "• " + shortLine(safe(what), 200) + normal)
	case drive.ToolEnded:
		var d drive.ToolData
		e.Read(&d)
		if !d.OK {
			why := "  did not work"
			if e.Text != "" {
				why += ": " + shortLine(safe(e.Text), 200)
			}
			v.block(quietly + why + normal)
		}
	case drive.Plan:
		var d drive.PlanData
		e.Read(&d)
		var b strings.Builder
		b.WriteString(quietly + "Plan:")
		for _, s := range d.Steps {
			mark := map[string]string{"completed": "x", "in_progress": ">"}[s.State]
			if mark == "" {
				mark = " "
			}
			b.WriteString("\n  [" + mark + "] " + shortLine(safe(s.Text), 200))
		}
		v.block(b.String() + normal)
	case drive.Limit:
		var d drive.LimitData
		e.Read(&d)
		if d.Over {
			v.block(quietly + "The model answers again." + normal)
		} else {
			v.block("The model gives no answer now: " + shortLine(safe(e.Text), 300))
		}
	case drive.Failed, drive.Noted, drive.NotTaken, drive.TakenBack:
		v.block(safe(e.Text))
	case drive.Compacted:
		v.block(quietly + "It has made its conversation shorter." + normal)
	case drive.TurnEnded:
		var d drive.EndedData
		e.Read(&d)
		switch d.Reason {
		case drive.Cancelled:
			v.block(quietly + "Stopped." + normal)
		case drive.Cut:
			v.block(quietly + "The program ended here." + normal)
		}
		v.fresh()
	case drive.Opened:
		var d drive.OpenedData
		e.Read(&d)
		if d.Again {
			v.block(quietly + "Agenity is back. The agent has gone on meanwhile." + normal)
			return
		}
		v.block(fmt.Sprintf("%s%s %s takes messages. Write one here, or in the chat. Esc stops what it does.%s", quietly, safe(e.Who.Program), safe(e.Who.Version), normal))
	}
}

// block is a line of its own, or some.
func (v *view) block(text string) {
	v.fresh()
	v.put(text + "\n")
}

// fresh begins a new line. The caller holds mu.
func (v *view) fresh() {
	if v.mid {
		v.put("\n")
	}
	v.mid, v.about = false, ""
}

// put prints a text above what somebody types. The caller holds mu.
func (v *view) put(text string) {
	types := v.types()
	if !types && v.held == "" {
		v.write(text)
		return
	}
	v.held += text
	at := strings.LastIndexByte(v.held, '\n') + 1
	if !types {
		at = len(v.held)
	}
	whole := v.held[:at]
	v.held = v.held[at:]
	if whole != "" {
		v.write("\r\x1b[2K" + whole)
	}
	v.input()
}

func (v *view) types() bool {
	return slices.ContainsFunc(v.lines, func(l *typedLine) bool { return len(l.typed) > 0 })
}

func (v *view) write(text string) {
	v.out = append(v.out, strings.ReplaceAll(text, "\n", "\r\n")...)
	v.some.Broadcast()
}

// input shows the end of what somebody types, or of what each of several does.
func (v *view) input() {
	var all []string
	for _, l := range v.lines {
		if len(l.typed) == 0 {
			continue
		}
		text := strings.ReplaceAll(string(l.typed[max(len(l.typed)-60, 0):]), "\n", "⏎")
		if len(v.lines) > 1 && v.name != nil {
			text = safe(v.name(l.person)) + ": " + text
		}
		all = append(all, text)
	}
	if len(all) > 0 {
		v.write(prompt + strings.Join(all, "  › "))
	}
}

// Write takes the keys of a person, see TypesTo.
func (v *view) Write(p []byte) (int, error) {
	v.mu.Lock()
	person := v.person
	i := slices.IndexFunc(v.lines, func(l *typedLine) bool { return l.person == person })
	if i < 0 {
		i, v.lines = len(v.lines), append(v.lines, &typedLine{person: person})
	}
	l, was := v.lines[i], v.types()
	stops := v.keysOf(l, append(l.keys, p...))
	if len(l.typed) == 0 && len(l.keys) == 0 && !l.paste {
		v.lines = slices.Delete(v.lines, i, i+1)
	}
	if v.types() {
		v.input()
	} else if was {
		v.write("\r\x1b[2K")
		held := v.held
		v.held = ""
		v.put(held)
	}
	brings := len(v.says) > 0 && !v.takes
	v.takes = v.takes || brings
	v.mu.Unlock()
	if stops && v.stops != nil {
		go v.stops()
	}
	if brings {
		go v.brings()
	}
	return len(p), nil
}

// isTypedBy says whose the next keys are.
func (v *view) isTypedBy(person string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.person = person
}

// brings says one message after the other, in the order in which they were sent off.
func (v *view) brings() {
	for {
		v.mu.Lock()
		if len(v.says) == 0 {
			v.takes = false
			v.mu.Unlock()
			return
		}
		one := v.says[0]
		v.says = v.says[1:]
		v.mu.Unlock()
		if v.said != nil {
			v.said(one.person, string(one.typed), one.private)
		}
	}
}

// adds puts something into a line. The caller holds mu.
func (v *view) adds(l *typedLine, text ...rune) {
	if len(l.typed) == 0 {
		l.private = false
		if v.mid && !v.types() {
			v.write("\n")
			v.mid = false
		}
	}
	if !l.private && v.private != nil && len(l.typed) == 0 {
		l.private = v.private(l.person)
	}
	l.typed = append(l.typed, text...)
}

// keysOf does what the keys of a person say. The caller holds mu.
func (v *view) keysOf(l *typedLine, keys []byte) (stops bool) {
	l.keys = nil
	for len(keys) > 0 {
		c := keys[0]
		switch {
		case l.paste:
			end := strings.Index(string(keys), "\x1b[201~")
			if end < 0 {
				if len(keys) < 6 || !strings.Contains("\x1b[201~", string(keys[len(keys)-1:])) {
					v.adds(l, []rune(keysText(keys))...)
				} else {
					l.keys = keys // the end can be cut in two
				}
				return stops
			}
			v.adds(l, []rune(keysText(keys[:end]))...)
			l.paste, keys = false, keys[end+6:]
			continue
		case c == 0x1b && len(keys) == 1: // the key itself; what belongs to another one comes with it
			stops = true
		case c == 0x1b && keys[1] == '[':
			end := 2
			for end < len(keys) && (keys[end] < 0x40 || keys[end] > 0x7e) {
				end++
			}
			if end == len(keys) {
				l.keys = keys
				return stops
			}
			l.paste = string(keys[:end+1]) == "\x1b[200~"
			keys = keys[end+1:]
			continue
		case c == 0x1b:
			keys = keys[min(3, len(keys)):]
			continue
		case c == '\r' && goesOn(keys[1:]): // somebody pastes, and the terminal does not say so: nobody types on in the same moment
			l.typed = append(l.typed, '\n')
			if keys[1] == '\n' {
				keys = keys[1:]
			}
		case c == '\r':
			if text := strings.TrimSpace(string(l.typed)); text != "" {
				v.says = append(v.says, typedLine{person: l.person, typed: []rune(text), private: l.private || v.private != nil && v.private(l.person)})
			}
			l.typed = nil
		case c == '\n':
			l.typed = append(l.typed, '\n')
		case c == 0x7f || c == 0x08:
			l.typed = l.typed[:max(len(l.typed)-1, 0)]
		case c == 0x15:
			l.typed = nil
		case c == 0x03:
			stops = stops || len(l.typed) == 0
			l.typed = nil
		case c >= 0x20:
			if !utf8.FullRune(keys) {
				l.keys = keys
				return stops
			}
			r, n := utf8.DecodeRune(keys)
			v.adds(l, r)
			keys = keys[n:]
			continue
		}
		keys = keys[1:]
	}
	return stops
}

// goesOn is whether text comes behind the end of a line.
func goesOn(keys []byte) bool {
	return bytes.ContainsFunc(keys, func(r rune) bool { return r > ' ' && r != 0x7f })
}

func keysText(b []byte) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ToValidUTF8(string(b), ""), "\r\n", "\n"), "\r", "\n")
}

// safe takes out what a terminal would do instead of show: an agent repeats what it has read.
func safe(text string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' && r != '\t' || r >= 0x7f && r < 0xa0 {
			return -1
		}
		return r
	}, text)
}

func indent(text string) string { return strings.ReplaceAll(strings.TrimSpace(text), "\n", "\n   ") }

func shortLine(text string, most int) string {
	text = strings.Join(strings.Fields(text), " ")
	if all := []rune(text); len(all) > most {
		return string(all[:most]) + " …"
	}
	return text
}
