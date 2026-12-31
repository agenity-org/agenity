package runtime

import (
	"fmt"
	"io"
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
	said            func(text string)
	stops           func()

	mu    sync.Mutex
	some  *sync.Cond
	out   []byte
	over  bool
	about string // the text that is being shown
	mid   bool   // the cursor stands behind a text
	held  string // what came while somebody types, and is no whole line yet
	first []byte // what came before the conversation

	typed []rune
	keys  []byte // the beginning of a sign or of a key
	paste bool
}

const (
	lastShown = 300 // events of the conversation that stand there after a start
	mostFirst = 8 << 10

	quietly = "\x1b[2m"
	normal  = "\x1b[0m"
	loudly  = "\x1b[1m"
	prompt  = "\r\x1b[2K› "
)

func newView(t session.Program, said func(string), stops func()) *view {
	v := &view{Program: t, said: said, stops: stops}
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
		v.block(loudly + "› " + safe(who) + normal + "  " + indent(safe(text)))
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
	case drive.Failed, drive.Noted, drive.NotTaken:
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
	if len(v.typed) == 0 && v.held == "" {
		v.write(text)
		return
	}
	v.held += text
	at := strings.LastIndexByte(v.held, '\n') + 1
	if len(v.typed) == 0 {
		at = len(v.held)
	}
	whole := v.held[:at]
	v.held = v.held[at:]
	if whole != "" {
		v.write("\r\x1b[2K" + whole)
	}
	v.input()
}

func (v *view) write(text string) {
	v.out = append(v.out, strings.ReplaceAll(text, "\n", "\r\n")...)
	v.some.Broadcast()
}

// input shows the end of what somebody types.
func (v *view) input() {
	if len(v.typed) == 0 {
		return
	}
	text := v.typed[max(len(v.typed)-60, 0):]
	v.write(prompt + strings.ReplaceAll(string(text), "\n", "⏎"))
}

// Write takes the keys of a person.
func (v *view) Write(p []byte) (int, error) {
	v.mu.Lock()
	var says []string
	stops := false
	was := len(v.typed)
	keys := append(v.keys, p...)
	v.keys = nil
	begin := func() {
		if len(v.typed) == 0 && v.mid {
			v.write("\n")
			v.mid = false
		}
	}
	for len(keys) > 0 {
		c := keys[0]
		switch {
		case v.paste:
			end := strings.Index(string(keys), "\x1b[201~")
			if end < 0 {
				if len(keys) < 6 || !strings.Contains("\x1b[201~", string(keys[len(keys)-1:])) {
					begin()
					v.typed = append(v.typed, []rune(keysText(keys))...)
				} else {
					v.keys = keys // the end can be cut in two
				}
				keys = nil
				continue
			}
			begin()
			v.typed = append(v.typed, []rune(keysText(keys[:end]))...)
			v.paste, keys = false, keys[end+6:]
			continue
		case c == 0x1b && len(keys) == 1: // the key itself; what belongs to another one comes with it
			stops = true
		case c == 0x1b && keys[1] == '[':
			end := 2
			for end < len(keys) && (keys[end] < 0x40 || keys[end] > 0x7e) {
				end++
			}
			if end == len(keys) {
				v.keys, keys = keys, nil
				continue
			}
			v.paste = string(keys[:end+1]) == "\x1b[200~"
			keys = keys[end+1:]
			continue
		case c == 0x1b:
			keys = keys[min(3, len(keys)):]
			continue
		case c == '\r':
			if text := strings.TrimSpace(string(v.typed)); text != "" {
				says = append(says, text)
			}
			v.typed = nil
		case c == '\n':
			v.typed = append(v.typed, '\n')
		case c == 0x7f || c == 0x08:
			v.typed = v.typed[:max(len(v.typed)-1, 0)]
		case c == 0x15:
			v.typed = nil
		case c == 0x03:
			stops = stops || len(v.typed) == 0
			v.typed = nil
		case c >= 0x20:
			if !utf8.FullRune(keys) {
				v.keys, keys = keys, nil
				continue
			}
			r, n := utf8.DecodeRune(keys)
			begin()
			v.typed, keys = append(v.typed, r), keys[n:]
			continue
		}
		keys = keys[1:]
	}
	if len(v.typed) > 0 {
		v.input()
	} else if was > 0 {
		v.write("\r\x1b[2K")
		held := v.held
		v.held = ""
		v.put(held)
	}
	v.mu.Unlock()
	if stops && v.stops != nil {
		go v.stops()
	}
	for _, text := range says {
		if v.said != nil {
			go v.said(text)
		}
	}
	return len(p), nil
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
