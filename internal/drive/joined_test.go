package drive

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/drive/drivetest"
)

// given is one time that a program was given a message.
type given struct {
	began bool   // a turn began with it, else it was put into one
	read  bool   // a call of the model has taken it in that turn
	said  int    // so many answers with words have begun in that turn since
	after int    // so much the program has said in it since the model has read that
	calls int    // so many calls of tools have ended in it since
	ended string // how that turn ended, "" when the program died in it
}

// isAgain is whether the model is told that it may know the message.
func isAgain(text string) bool {
	return strings.HasPrefix(text, "[agenity") && strings.Contains(text, ": You may have had this message before.")
}

func nameOf(text string) string {
	if isAgain(text) {
		_, text, _ = strings.Cut(text, "\n")
	}
	first, _, _ := strings.Cut(text, "\n")
	return strings.TrimPrefix(first, "message ")
}

func givings(kept []drivetest.Kept) map[string][]*given {
	all, by := map[string][]*given{}, map[string]*given{}
	var turn []*given         // the messages of the one that runs
	late := map[string]bool{} // what the model has got in it that was put into an earlier one
	puts := func(k drivetest.Kept, g given) {
		turn, by[k.ID] = append(turn, &g), &g
		all[nameOf(k.Text)] = append(all[nameOf(k.Text)], &g)
	}
	for _, k := range kept {
		switch {
		case k.Kind == "user" && k.Over == "late":
			late[k.Text] = true
		case k.Kind == "user" && k.Over == "began":
			turn = nil
			puts(k, given{began: true, read: true})
		case k.Kind == "put":
			puts(k, given{read: late[k.Text]}) // it has the same words already
		case k.Kind == "user":
			by[k.ID].read = true
		case k.Kind == "said", k.Kind == "thought", k.Kind == "tool":
			for _, g := range turn {
				if k.Kind == "said" {
					g.said++
				}
				if k.Kind == "tool" && k.Over != "" {
					g.calls++
				}
				if g.read {
					g.after++
				}
			}
		case k.Kind == "ended":
			for _, g := range turn {
				g.ended = k.Over
			}
			turn, late = nil, map[string]bool{}
		}
	}
	return all
}

// answered says whether the program has shown that its model knew the message.
func (g *given) answered() bool {
	switch g.ended {
	case "":
		return g.after > 0
	case "end_turn":
		return g.said > 1 || g.calls > 0 && g.after > 0
	default: // the first one can come from a call of the model that began before
		return g.said > 1
	}
}

// heard checks that no message was lost, and that none was answered twice.
func (r *rig) heard(kept []drivetest.Kept, all []Event) {
	r.Helper()
	is, notTaken := givings(kept), texts(all, NotTaken)
	for _, e := range only(all, Told) {
		times := is[e.About]
		if len(times) == 0 {
			if notTaken[e.About] == "" { // else the log says so
				r.Errorf("the program never got %s\n%s%s", e.About, r.lifeOf(e.About, all), around(all, kept, e.About, e.About))
			}
			continue
		}
		if last := times[len(times)-1]; !last.read && notTaken[e.About] == "" {
			r.Errorf("%s is lost: it came into a turn that ended (%q) before the model had read it\n%s%s", e.About, last.ended, r.lifeOf(e.About, all), around(all, kept, e.About, e.About))
		}
		for i, g := range times[:len(times)-1] {
			if g.began || g.answered() {
				r.Errorf("%s was given %d times, and the time %d was enough: %+v\n%s", e.About, len(times), i+1, *g, around(all, kept, e.About, e.About))
			}
		}
	}
	for name := range is {
		if !slices.ContainsFunc(all, func(e Event) bool { return e.Kind == Told && e.About == name }) {
			r.Errorf("the program got %q, and nobody has written that", name)
		}
	}
}

// lifeOf is all that the log says of a message, where the conversation stands at the end, and what in the files of the program
// cannot be read.
func (r *rig) lifeOf(id string, all []Event) string {
	var b strings.Builder
	fmt.Fprintf(&b, "all about %s:\n", id)
	for _, e := range all {
		if e.About == id || e.Turn == id {
			fmt.Fprintf(&b, "%4d %-11s id=%-30s turn=%-10s %.80q %.120s\n", e.N, e.Kind, e.ID, e.Turn, e.Text, e.Data)
		}
	}
	if one, err := r.log.Get(context.Background(), string(r.id)); err == nil && one != nil {
		fmt.Fprintf(&b, "at the end: %s\n", one.State)
	}
	files, _ := filepath.Glob(filepath.Join(r.dir, "*.kept"))
	for _, f := range files {
		text, _ := os.ReadFile(f)
		for i, line := range strings.Split(string(text), "\n") {
			if line != "" && !json.Valid([]byte(line)) {
				fmt.Fprintf(&b, "line %d of %s cannot be read: %q\n", i+1, filepath.Base(f), line)
			}
		}
	}
	return b.String()
}

func (r *rig) kept() (all []drivetest.Kept) {
	r.Helper()
	files, _ := filepath.Glob(filepath.Join(r.dir, "*.kept"))
	files = slices.DeleteFunc(files, func(f string) bool { return len(drivetest.KeptBy(f)) <= 1 }) // it died as soon as it had begun that one
	if len(files) != 1 {
		r.Fatalf("the program began %d conversations", len(files))
	}
	return drivetest.KeptBy(files[0])
}

// What comes into a turn is read by the next call of the model. When the turn ends before one, the message
// gets a turn of its own. And when it ends after one, it does not.
func TestATurnEndsWithAMessageInIt(t *testing.T) {
	other := func(kind string) func(first, e Event) bool {
		return func(first, e Event) bool { return e.Kind == kind && e.About != first.About }
	}
	same := func(first, e Event) bool { return e.Kind == first.Kind && e.About == first.About }
	for name, c := range map[string]struct {
		does  string // the first message
		until string // the kind of event after which the second one comes
		stop  func(first, e Event) bool
		again bool
		end   string
	}{
		"in the text that ran":                       {"say 4000", Said, same, true, Cancelled},
		"in the next text":                           {"say 800/say 4000", Said, other(Said), false, Cancelled},
		"after a call of the same answer":            {"say 800/tool and-c1/still", Said, other(ToolEnded), true, Cancelled},
		"after a call of the next one, nobody knows": {"say 800/tool c1/still", Said, other(ToolEnded), true, Cancelled},
		"in the text after a call":                   {"say 800/tool c1/say 4000", Said, other(Said), false, Cancelled},
		"in the text after two calls":                {"say 800/tool c1/tool and-c2/say 4000", Said, other(Said), false, Cancelled},
		"in what it had begun without a word":        {"slowly 4000", TurnBegan, other(Said), true, Cancelled},
		"in what it had begun after a call":          {"tool c1/slowly 4000", ToolEnded, other(Said), true, Cancelled},
		"it had thought, and speaks":                 {"think 800/say 4000", Thought, other(Said), true, Cancelled},
		"it had thought, thinks on, and speaks":      {"think 800/think 3/say 4000", Thought, other(Said), true, Cancelled},
		"it thinks again, or still":                  {"say 800/think 4000", Said, other(Thought), true, Cancelled},
		"it thinks again, and speaks":                {"say 800/think 3/say 4000", Said, other(Said), false, Cancelled},
		"it thinks after a call":                     {"say 800/tool c1/think 4000", Said, other(Thought), false, Cancelled},
		"it has looked for the last time":            {"last 30", Said, nil, true, Done},
		"it looks, and ends":                         {"slowly 2000", TurnBegan, nil, false, Done},
		"no answer comes":                            {"say 2000/broke insufficient balance", Said, nil, true, Broke},
		"no answer comes to the next one":            {"say 2000/say 3/broke insufficient balance", Said, nil, false, Broke},
		"it dies in the text that ran":               {"say 2000/die", Said, nil, true, Cut},
		"it dies when it has read it":                {"say 2000/mute", Said, nil, true, Cut},
		"it dies after the next text":                {"say 2000/say 3/die", Said, nil, false, Cut},
		"it dies after the next call":                {"say 2000/tool c1/die", Said, nil, false, Cut},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, nil)
			r.tell("m1", strings.Split(c.does, "/")...)
			first := r.until("the moment for the second message", is(c.until, ""))
			r.tell("m2", "say 4")
			if c.stop != nil {
				in := r.until("that it is in the turn", is(SteeredNow, "m2"))
				r.until("the moment to stop", func(e Event) bool { return e.N > in.N && c.stop(first, e) })
				if err := r.acp.Cancel(context.Background(), r.id); err != nil {
					t.Fatal(err)
				}
			}
			if got := r.ended("m1"); got != c.end {
				t.Errorf("the first turn ended with %q, not %q", got, c.end)
			}
			r.quiet()
			all := r.all()
			if n := len(only(all, SteeredNow)); n != 1 {
				t.Fatalf("it did not go into the turn:\n%s", show(all))
			}
			own := slices.DeleteFunc(only(all, TurnEnded), func(e Event) bool { return e.About != "m2" })
			switch {
			case c.again && len(own) == 0:
				t.Errorf("nobody answers the second message:\n%s", show(all))
			case c.again && own[0].Text != "wörd0 wörd1 wörd2 wörd3 ":
				t.Errorf("the answer to it is %q", own[0].Text)
			case !c.again && len(own) > 0:
				t.Errorf("it was given again:\n%s", show(all))
			}
			for _, k := range r.kept() {
				if k.Over == "began" && nameOf(k.Text) == "m2" && !isAgain(k.Text) {
					t.Errorf("nobody tells the model that it may know the message: %q", k.Text)
				}
			}
			r.same()
		})
	}
}

// Two that came into a turn keep their order.
func TestATurnEndsWithTwoMessagesInIt(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "say 4000")
	r.until("the first words", is(Said, ""))
	r.tell("m2", "say 4")
	r.tell("m3", "say 5")
	r.until("that both are in the turn", is(SteeredNow, "m3"))
	if err := r.acp.Cancel(context.Background(), r.id); err != nil {
		t.Fatal(err)
	}
	r.ended("m2")
	r.quiet()
	r.same()
	var order []string
	for _, k := range r.kept() {
		if k.Kind == "put" || k.Over == "began" {
			order = append(order, nameOf(k.Text))
		}
	}
	if want := []string{"m1", "m2", "m3", "m2", "m3"}; !slices.Equal(order, want) {
		t.Errorf("the program got %v, not %v", order, want)
	}
}

// The first of two has got its answer, but that had begun, without a word yet, when the second one came.
func TestAMessageComesBeforeTheAnswerToAnother(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "say 1500", "slowly 4000")
	r.until("the first words", is(Said, ""))
	r.tell("m2", "say 4")
	last := r.until("the last words", func(e Event) bool { return e.Kind == Said && strings.Contains(e.Text, "wörd1499 ") })
	r.tell("m3", "say 5")
	in := r.until("that it is in the turn too", is(SteeredNow, "m3"))
	r.until("the next answer", func(e Event) bool {
		if e.Kind == Said && e.About != last.About && e.N < in.N {
			t.Skip("the third message came too late on this computer")
		}
		return e.Kind == Said && e.N > in.N
	})
	if err := r.acp.Cancel(context.Background(), r.id); err != nil {
		t.Fatal(err)
	}
	r.ended("m1")
	r.quiet()
	r.same()
	for name, want := range map[string]int{"m2": 1, "m3": 2} {
		if got := len(givings(r.kept())[name]); got != want {
			t.Errorf("the program got %s %d times, not %d\n%s", name, got, want, show(r.all()))
		}
	}
}

// A message is offered to a turn that is just ending, and then to the next one.
func TestAMessageIsOfferedTwice(t *testing.T) {
	change(t, &callPatience, 3*time.Second)
	r := newRig(t, nil)
	r.tell("m1", "say 2000", "ends 300ms")
	r.until("the first words", is(Said, ""))
	r.tell("m2", "say 1", "wait 700ms")
	r.until("that it is in the turn", is(SteeredNow, "m2"))
	r.until("the end of the words", func(e Event) bool { return e.Kind == Said && strings.Contains(e.Text, "wörd1999 ") })
	time.Sleep(150 * time.Millisecond) // the program has ended the turn, and says that later
	r.tell("m3", "say 5")
	r.ended("m1")
	r.quiet()
	r.same()
	if noted := only(r.all(), Noted); len(noted) > 0 {
		t.Errorf("the program was started again:\n%s", show(r.all()))
	}
}

// An agent goes back into its terminal. What it never read goes with it, and what it works on does not.
func TestWhatItHasNotReadIsTakenBack(t *testing.T) {
	r := newRig(t, nil)
	r.tell("m1", "say 4000")
	r.until("the first words", is(Said, ""))
	r.tell("m2", "say 4")
	r.until("that it is in the turn", is(SteeredNow, "m2"))
	r.goes(false)
	for n, want := range [][]string{{"m2"}, nil} { // and only once
		all, cut, err := NewACP(r.log).TakeBack(t.Context(), r.id)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, m := range all {
			ids = append(ids, m.ID)
		}
		if !slices.Equal(ids, want) {
			t.Errorf("the %d. time it is %v, not %v", n+1, ids, want)
		}
		if first := n == 0; cut != first {
			t.Errorf("the %d. time it was cut off in its work: %v", n+1, cut)
		}
	}
}
