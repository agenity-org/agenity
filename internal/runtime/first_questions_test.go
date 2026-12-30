package runtime

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
)

const down, enter, person = "\x1b[B", "\r", "a person"

// step is a key and what claude-code printed after it. The first one of a
// recording has no key; "50 rows" stands for another size of the terminal.
type step [2]string

// recorded returns recordings of real claude-code in a terminal of 24 rows and 80
// columns, one after the other: of the second one and the next ones without the
// first step, because the one before ends with the same question.
func recorded(t *testing.T, version string, names ...string) (steps []step) {
	t.Helper()
	var all map[string][]step
	if err := json.Unmarshal([]byte(mustRead(t, "testdata/claude_first_questions.json")), &all); err != nil {
		t.Fatal(err)
	}
	for i, name := range names {
		s := all[version+" "+name]
		if len(s) == 0 {
			t.Fatalf("there is no recording %s %s", version, name)
		}
		steps = append(steps, s[min(i, 1):]...)
	}
	return steps
}

// replay is a terminal that prints what was recorded, each time for the key that
// was pressed then. At any other key nothing happens. After Enter the next screen
// takes a moment, and one more before it hears a key. After a minute a person
// answers, if the recording has that, and after two the agent ends. It starts to
// print after the time slow.
type replay struct {
	slow    time.Duration
	steps   []step
	shown   string
	rows    int
	pressed []string
	start   time.Time
	due     time.Time     // when the next screen is drawn
	hears   time.Time     // from when on it hears keys
	typed   time.Duration // when a person types something, counted from the start
	gateway bool          // the agent has the address of one
	done    chan struct{}
}

func (r *replay) next() {
	r.shown += r.steps[0][1]
	r.steps = r.steps[1:]
	if len(r.steps) == 0 {
		return
	}
	if rows, ok := map[string]int{"50 rows": 50, "20 rows": 20, "12 rows": 12}[r.steps[0][0]]; ok {
		r.rows = rows
		r.next()
	}
}

func (r *replay) RingSnapshot() []byte {
	if time.Since(r.start) < r.slow {
		return nil
	}
	if len(r.steps) > 0 && r.steps[0][0] == person && time.Since(r.start) > time.Minute {
		r.next()
	}
	if !r.due.IsZero() && !time.Now().Before(r.due) {
		r.hears, r.due = r.due.Add(lookEvery/2), time.Time{}
		r.next()
	}
	return []byte(r.shown)
}

func (r *replay) Inject(b []byte) (int, error) {
	r.pressed = append(r.pressed, string(b))
	if len(r.steps) == 0 || r.steps[0][0] != string(b) || time.Now().Before(r.hears) || !r.due.IsZero() {
		return len(b), nil
	}
	if string(b) == enter {
		r.due = time.Now().Add(lookEvery * 9 / 10)
	} else {
		r.next()
	}
	return len(b), nil
}

func (r *replay) LastOperatorWrite() time.Time {
	if r.typed == 0 || time.Since(r.start) < r.typed {
		return time.Time{}
	}
	return r.start.Add(r.typed)
}

func (r *replay) Rows() int             { return r.rows }
func (r *replay) Done() <-chan struct{} { return r.done }

// Each question of both versions gets the answer that is wanted, whatever is
// marked at first, and Enter is pressed only when that answer is marked.
func TestFirstQuestionsAreReadBeforeTheyAreAnswered(t *testing.T) {
	for _, c := range []struct {
		version    string
		recordings []string
		before     int // so many keys were pressed before by a person
		want       []string
		ready      bool // the recording ends where claude-code takes messages
	}{
		// "No, exit" is first and marked in the newer one, last in the older one.
		{"2.1.357", []string{"folder-yes", "bypass"}, 0, []string{down, enter, down, enter}, true},
		{"2.1.185", []string{"folder-yes", "bypass"}, 0, []string{enter, down, enter}, true},
		{"2.1.357", []string{"folder-home"}, 0, []string{down, enter}, false},
		{"2.1.185", []string{"folder-home"}, 0, []string{enter}, false},
		{"2.1.357", []string{"folder"}, 1, []string{enter}, false},
		{"2.1.185", []string{"folder"}, 1, []string{down, enter}, false},
		{"2.1.357", []string{"folder-and-tool-server", "tool-server"}, 0, []string{down, enter, down, down, enter}, false},
		{"2.1.185", []string{"folder-and-tool-server", "tool-server"}, 0, []string{enter, down, enter}, false},
		{"2.1.357", []string{"api-key"}, 0, []string{enter}, false},
		{"2.1.185", []string{"api-key"}, 0, []string{enter}, false},
		{"2.1.357", []string{"sign-in"}, 0, []string{enter, enter}, false},
		{"2.1.185", []string{"sign-in"}, 0, []string{enter, enter}, false},
		// A person opens the terminal in the dashboard, which gives it another size.
		{"2.1.357", []string{"folder-grows"}, 0, []string{down, enter}, false},
		{"2.1.185", []string{"folder-grows"}, 0, []string{enter}, false},
		{"2.1.357", []string{"folder-shrinks"}, 1, []string{enter}, false},
		{"2.1.185", []string{"folder-shrinks"}, 1, []string{down, enter}, false},
		// So small that the question does not fit, with the older one still below it.
		{"2.1.357", []string{"bypass-shrinks"}, 0, []string{down, enter}, false},
		{"2.1.185", []string{"bypass-shrinks"}, 0, []string{down, enter}, false},
		// Not one of the questions: a person chooses.
		{"2.1.357", []string{"two-tool-servers"}, 0, nil, false},
		{"2.1.185", []string{"two-tool-servers"}, 0, nil, false},
		// From the colours to the prompt, as after a sign-in. "Yes" is marked where the
		// older one offers to change the settings of the person's editor.
		{"2.1.357", []string{"first-run"}, 0, []string{enter, enter, down, enter, down, enter}, true},
		{"2.1.185", []string{"first-run"}, 0, []string{enter, enter, down, enter, enter, down, enter}, true},
		// Settings of the person. For a screen reader it draws neither a mark nor rules.
		{"2.1.357", []string{"ready-full-screen"}, 0, nil, true},
		{"2.1.185", []string{"ready-full-screen"}, 0, nil, true},
		{"2.1.357", []string{"ready-screen-reader"}, 0, nil, true},
		{"2.1.185", []string{"ready-screen-reader"}, 0, nil, true},
		{"2.1.357", []string{"ready"}, 0, nil, true},
		{"2.1.185", []string{"ready"}, 0, nil, true},
	} {
		t.Run(c.version+" "+strings.Join(c.recordings, ", "), func(t *testing.T) {
			r := &replay{steps: recorded(t, c.version, c.recordings...), rows: 24}
			for range c.before + 1 {
				r.next()
			}
			took, ready := answer(t, r)
			if !slices.Equal(r.pressed, c.want) {
				t.Errorf("pressed %q, want %q", r.pressed, c.want)
			}
			if ready != c.ready || ready && took > 15*time.Second {
				t.Errorf("after %s it says that claude-code takes messages: %v, want %v", took, ready, c.ready)
			}
		})
	}
}

// With "No" claude-code sends the person's sign-in to the gateway: the key is for
// that address.
func TestTheKeyForAGatewayIsTaken(t *testing.T) {
	for _, version := range []string{"2.1.357", "2.1.185"} {
		r := &replay{steps: recorded(t, version, "api-key"), rows: 24, gateway: true}
		r.next()
		if _, ready := answer(t, r); !ready || !slices.Equal(r.pressed, []string{down, enter}) {
			t.Errorf("%s: pressed %q, ready %v", version, r.pressed, ready)
		}
	}
}

// answer runs answerFirstQuestions on r, in a time of its own.
func answer(t *testing.T, r *replay) (took time.Duration, ready bool) {
	synctest.Test(t, func(t *testing.T) {
		r.start, r.done = time.Now(), make(chan struct{})
		time.AfterFunc(r.slow+2*time.Minute, func() { close(r.done) })
		ready = answerFirstQuestions(r, t.Name(), r.gateway)
		took = time.Since(r.start)
	})
	return took, ready
}

// On half a CPU or a cold disk the first question comes late. After 12 s without
// one it used to say that nothing is asked any more, and the shepherd's message
// pressed Enter on "No, exit".
func TestASlowStartIsNotTheEnd(t *testing.T) {
	for _, slow := range []time.Duration{14 * time.Second, time.Hour} {
		r := &replay{steps: recorded(t, "2.1.357", "folder-yes", "bypass"), rows: 24, slow: slow}
		r.next()
		took, ready := answer(t, r)
		if want := []string{down, enter, down, enter}; !ready || !slices.Equal(r.pressed, want) {
			t.Errorf("a start of %s: ready %v after %s, pressed %q, want %q", slow, ready, took, r.pressed, want)
		}
	}
}

// The line under the input also says other things for a while.
func TestReadyWithAnotherLineUnderTheInput(t *testing.T) {
	for _, version := range []string{"2.1.357", "2.1.185"} {
		shown := recorded(t, version, "ready")[0][1]
		without := strings.ReplaceAll(shown, "permissions", "")
		if without == shown {
			t.Fatal("the recording has no such line")
		}
		r := &replay{steps: []step{{"", without}}, rows: 24}
		r.next()
		if _, ready := answer(t, r); !ready || len(r.pressed) > 0 {
			t.Errorf("%s: ready %v, pressed %q", version, ready, r.pressed)
		}
	}
}

// While claude-code is busy with its start it takes a message and its Enter for one
// text. That stood in the input until the next message came.
func TestAMessageInTheInputGetsAnotherEnter(t *testing.T) {
	const knock = "01a2a6a7-7b95-7edc-816f-b80cf7237469"
	for _, version := range []string{"2.1.357", "2.1.185"} {
		knocked, long, folder := recorded(t, version, "typed-with-enter"), recorded(t, version, "typed-long"), recorded(t, version, "folder-yes")
		always := slices.Repeat([]string{enter}, 20)
		for name, c := range map[string]struct {
			steps []step
			shown int // so many of them, before it looks
			text  string
			want  []string
			slow  time.Duration
			typed time.Duration
			stays bool // it is said that the text may still stand there
		}{
			"it stands there":     {knocked, 2, knock, []string{enter}, 0, 0, false},
			"a long one":          {long, 2, long[1][0], []string{enter}, 0, 0, false},
			"drawn late":          {knocked, 2, knock, []string{enter}, 5 * time.Second, 0, false},
			"it was sent":         {knocked, 3, knock, nil, 0, 0, false},
			"another text":        {knocked, 2, "01a2a6a7-7b95-7edc-816f-000000000002", nil, 0, 0, false},
			"another one, pasted": {long, 2, knock, nil, 0, 0, false},
			"a question is open":  {folder[:1], 1, "Yes, I trust this folder", nil, 0, 0, true},
			"it cannot be sent":   {knocked[:2], 2, knock, always, 0, 0, true},
			"the agent has ended": {nil, 0, knock, nil, 0, 0, false},
			"a person types":      {knocked[:2], 2, knock, []string{enter, enter}, 0, 2500 * time.Millisecond, false},
			"a person has typed":  {knocked, 2, knock, []string{enter}, 0, -time.Second, false},
		} {
			t.Run(version+" "+name, func(t *testing.T) {
				r, stays := &replay{steps: c.steps, rows: 24, slow: c.slow, typed: c.typed}, false
				synctest.Test(t, func(t *testing.T) {
					r.start, r.done = time.Now(), make(chan struct{})
					if c.shown == 0 {
						close(r.done)
					}
					for range c.shown {
						r.next()
					}
					stays = enterAgain(r, c.text, r.start)
				})
				if !slices.Equal(r.pressed, c.want) || stays != c.stays {
					t.Errorf("pressed %q, want %q; it may still stand there: %v, want %v", r.pressed, c.want, stays, c.stays)
				}
			})
		}
	}
}

// Where the option cannot be marked, Enter is not pressed: it would end the agent
// here. When a person has answered, the next question is answered again.
func TestNoEnterWhenTheAnswerIsNotMarked(t *testing.T) {
	folder, bypass := recorded(t, "2.1.357", "folder-yes"), recorded(t, "2.1.357", "bypass")
	r := &replay{steps: append([]step{folder[0], {person, folder[1][1] + folder[2][1]}}, bypass[1:]...), rows: 24}
	r.next()
	took, ready := answer(t, r)
	if want := []string{down, down, enter}; !ready || !slices.Equal(r.pressed, want) {
		t.Errorf("ready %v, pressed %q, want %q", ready, r.pressed, want)
	}
	if took < time.Minute || took > 90*time.Second {
		t.Errorf("it took %s, want a little more than the minute of the person", took)
	}
}

// A screen that Agenity does not know gets no key at all.
func TestNoEnterOnAnUnknownScreen(t *testing.T) {
	for _, shown := range []string{
		"❯\r\nsome text\r\n",
		"❯ No, exit\r\n  Yes, delete it\r\n",
		"Yes, I trust this folder\r\n\r\n❯ No, exit\r\n  Yes, delete it\r\n",
		"❯ Yes, I trust this folder\r\n",
		"Do you want to use this API key?\r\n\r\n❯ No, exit\r\n  Yes\r\n",
	} {
		r := &replay{steps: []step{{"", shown}}, rows: 24}
		r.next()
		if _, ready := answer(t, r); ready || len(r.pressed) > 0 {
			t.Errorf("%q: ready %v, pressed %q", shown, ready, r.pressed)
		}
	}
}

// An agent that goes on with a conversation shows it above its prompt, with the
// words of a question that was open once. That gets no key.
func TestAnOldQuestionIsNotAnswered(t *testing.T) {
	for _, version := range []string{"2.1.357", "2.1.185"} {
		for _, name := range []string{"folder-yes", "bypass", "two-tool-servers"} {
			old := screen([]byte(recorded(t, version, name)[0][1]), 24)
			for len(old) > 0 && old[len(old)-1] == "" {
				old = old[:len(old)-1]
			}
			rule := strings.Repeat("─", 80)
			shown := strings.Join(old, "\r\n") + "\r\n\r\n" + rule + "\r\n❯ \r\n" + rule + "\r\n"
			if q, _, _, ready := look(&replay{shown: strings.Join(old, "\r\n"), rows: 60}); q == nil || ready {
				t.Fatalf("%s %s: without a prompt below it is no open question, so this test proves nothing", version, name)
			}
			for _, under := range []string{"  ⏵⏵ bypass permissions on (shift+tab to cycle)", "  ? for shortcuts"} {
				r := &replay{steps: []step{{"", shown + under}}, rows: 60}
				r.next()
				if _, ready := answer(t, r); !ready || len(r.pressed) > 0 {
					t.Errorf("%s %s above %q: ready %v, pressed %q", version, name, under, ready, r.pressed)
				}
			}
		}
	}
}

// Whether to go on from a summary, or at all, is for a person: the first answer to
// the one sends the whole conversation to the model. The words are those of the
// program; the frame around them is made up.
func TestTheQuestionsAboutAConversationAreForAPerson(t *testing.T) {
	above := "❯ New MCP server found in this project: x\r\n\r\n● Use this and all future ones? Yes, I trust this folder.\r\n\r\n"
	for _, asks := range []string{
		"This session is 1d 6h old and 180k tokens.\r\n\r\n❯ 1. Resume from summary (recommended)\r\n  2. Resume full session as-is\r\n  3. Don't ask me again\r\n",
		"This session is 1d 6h old and 180k tokens.\r\n\r\n❯ 1. Resume from summary (instant, recommended)\r\n  2. Resume full session as-is\r\n  3. Don't ask me again\r\n",
		"Resume this conversation?\r\n\r\n❯ 1. Yes\r\n  2. No\r\n",
	} {
		for _, below := range []string{"", "\r\nEnter to confirm · Esc to cancel\r\n"} {
			r := &replay{steps: []step{{"", above + asks + below}}, rows: 24}
			r.next()
			if _, ready := answer(t, r); ready || len(r.pressed) > 0 {
				t.Errorf("%q: ready %v, pressed %q", asks+below, ready, r.pressed)
			}
		}
	}
}

// Each answer to the question about the size of a conversation changes what a person has
// saved for their models. Closing it changes nothing, so that is what Agenity does, once and
// whatever is marked. The words are those of the program; the frame around them is made up.
func TestTheSizeOfAConversationStaysAsThePersonHasIt(t *testing.T) {
	const asks = "Autocompact now defaults to 400k tokens\r\n\r\n" +
		"Auto will now compact near 400k tokens instead of 1M. Quality should stay the same\r\n" +
		"for most tasks at lower usage and cost, especially on long sessions.\r\n\r\n"
	for _, options := range []string{
		"❯ 1. Apply (all models)\r\n  2. Apply (Sonnet 5.6 only)\r\n  3. Keep 1M\r\n",
		"  1. Apply (all models)\r\n  2. Apply (Sonnet 5.6 only)\r\n❯ 3. Keep 1M\r\n",
		"❯ Apply (all models)\r\n  Keep current settings\r\n",
	} {
		rule := strings.Repeat("─", 80)
		closed := "\x1b[?1049h\x1b[2J\x1b[H" + rule + "\r\n❯ \r\n" + rule + "\r\n  ⏵⏵ bypass permissions on (shift+tab to cycle)"
		r := &replay{steps: []step{{"", asks + options + "\r\nEsc to cancel\r\n"}, {"\x1b", closed}}, rows: 24}
		r.next()
		took, ready := answer(t, r)
		if !ready || !slices.Equal(r.pressed, []string{"\x1b"}) || took > 5*time.Second {
			t.Errorf("%q: ready %v after %s, pressed %q", options, ready, took, r.pressed)
		}
		// It does not listen: no second key, which another question could take.
		r = &replay{steps: []step{{"", asks + options}}, rows: 24}
		r.next()
		if _, ready := answer(t, r); ready || !slices.Equal(r.pressed, []string{"\x1b"}) {
			t.Errorf("%q does not go away: ready %v, pressed %q", options, ready, r.pressed)
		}
	}
}

// An agent goes on with the model that a person has given it, also when there is a newer one.
func TestAnAgentKeepsItsModel(t *testing.T) {
	const asks = "You’re resuming an Opus 4.7 session. Continue with Opus 5.6?\r\n\r\n"
	for _, c := range []struct {
		options string
		want    []string
	}{
		{"❯ 1. Continue with Opus 5.6\r\n  2. Keep Opus 4.7\r\n", []string{down, enter}},
		{"❯ 1. Keep Opus 4.7\r\n  2. Continue with Opus 5.6\r\n", []string{enter}},
	} {
		steps := []step{{"", asks + c.options}}
		if len(c.want) == 2 {
			steps = append(steps, step{down, "\x1b[2A\r  1.\x1b[1B\r❯ 2.\x1b[1B\r"})
		}
		r := &replay{steps: steps, rows: 24}
		r.next()
		if _, _ = answer(t, r); !slices.Equal(r.pressed, c.want) {
			t.Errorf("%q: pressed %q, want %q", c.options, r.pressed, c.want)
		}
	}
}

// The words of another question can stand above the one that is open, in the conversation from before
// or in what a tool has printed. The one right above the options is answered.
func TestTheQuestionThatIsOpenStandsAboveItsOptions(t *testing.T) {
	const size, model = "Autocompact now defaults to 400k tokens\r\n\r\n", "You’re resuming an Opus 4.7 session. Continue with Opus 5.6?\r\n\r\n"
	for _, c := range []struct{ shows, want string }{
		{"● The browser will not become available in this session. Continue without it.\r\n\r\n" + size + "❯ 1. Apply (all models)\r\n  2. Keep 1M\r\n", "\x1b"},
		{model + size + "  1. Apply (all models)\r\n❯ 2. Keep 1M\r\n", "\x1b"},
		{size + model + "❯ 1. Keep Opus 4.7\r\n  2. Continue with Opus 5.6\r\n", enter},
	} {
		r := &replay{steps: []step{{"", c.shows}}, rows: 24}
		r.next()
		if _, _ = answer(t, r); !slices.Equal(r.pressed, []string{c.want}) {
			t.Errorf("%q: pressed %q, want %q", c.shows, r.pressed, c.want)
		}
	}
}

// In another size claude-code draws everything again, from the top of the screen.
func TestScreenTakesAnotherSize(t *testing.T) {
	for _, version := range []string{"2.1.357", "2.1.185"} {
		for _, name := range []string{"folder-grows", "folder-shrinks", "bypass-shrinks"} {
			r := &replay{steps: recorded(t, version, name), rows: 24}
			for len(r.steps) > 0 {
				r.next()
			}
			lines, marks := screen([]byte(r.shown), r.rows), 0
			if name == "folder-grows" && lines[2] != "Trust this folder?" && lines[2] != "Accessing workspace:" {
				t.Errorf("%s %s: the third line is %q, not the question", version, name, lines[2])
			}
			for _, line := range lines {
				if strings.HasPrefix(line, "❯") {
					marks++
				}
			}
			if marks != 1 {
				t.Errorf("%s %s: %d marks are on the screen, want one", version, name, marks)
			}
		}
	}
}

// An agent can print what it likes, and a browser can send any size.
// Codex 0.180.0 at its start: it clears the screen, rolls it down, and writes its first lines
// into the part above its input.
func TestScreenOfCodex(t *testing.T) {
	raw := "\x1b[1;1H>_ OpenAI Codex\x1b[3;1H› Ask Codex to do anything\x1b[1;1H\x1b[J\x1b[1;6r\x1b[1;1H\x1bM\x1bM\x1b[r" +
		"\x1b[1;4r\x1b[1;1H\r\n\x1b[K\r\n\x1b[K >_ OpenAI Codex\r\n\x1b[K /work\r\n\x1b[K  permissions: YOLO mode\x1b[r" +
		"\x1b[5;1H› Ask Codex to do anything"
	want := []string{"", ">_ OpenAI Codex", "/work", "permissions: YOLO mode", "› Ask Codex to do anything", ""}
	if got := screen([]byte(raw), 6); !slices.Equal(got, want) {
		t.Errorf("the first screen: %q", got)
	}
	raw += "\x1b[1;4r\x1b[4;1H\r\nMy answer\x1b[r"
	want = []string{">_ OpenAI Codex", "/work", "permissions: YOLO mode", "My answer", "› Ask Codex to do anything", ""}
	if got := screen([]byte(raw), 6); !slices.Equal(got, want) {
		t.Errorf("after an answer: %q", got)
	}
	for _, rows := range []int{0, 1, 2} {
		if got := screen([]byte(raw+"\x1b[9;3r\x1bM\n\x1b[J\x1b[0;0r\n"), rows); len(got) != max(rows, 1) {
			t.Errorf("%d rows: %q", rows, got)
		}
	}
}

func TestScreenTakesAnything(t *testing.T) {
	for _, raw := range []string{"", "\x1b", "\x1b]0;x", "\x1b[9223372036854775807Bx", "\x1b[9223372036854775807Gx\x1b[9223372036854775807Cx",
		"\x1b[9223372036854775807Hx\x1b[9223372036854775807Ax", "\x1b[99999999999999999999Gx", "\x1b[-1Gx", "\n\n\n\xffx", "x\x1b[5G\x1b[K\x1b[2K\x1b[1K"} {
		for _, rows := range []int{-1, 0, 1, 24} {
			if got := len(screen([]byte(raw), rows)); got != max(rows, 1) {
				t.Errorf("%q in %d rows gives %d lines", raw, rows, got)
			}
		}
	}
}

// The dashboard and the shepherd's loop both ask for the answers of one agent. In
// a real terminal it gets one Enter, and both know when it is ready.
func TestOneAnswersForASession(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"folder", "ready"} {
		write(t, filepath.Join(dir, name), recorded(t, "2.1.185", name)[0][1])
	}
	s, err := session.New("one", session.Spec{Cwd: dir, Command: []string{"/bin/sh", "-c",
		"stty raw -echo min 0 time 50; cat folder; cat > keys; cat ready; sleep 60"}}) // notes the keys until none comes for 5 s
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if !AnswerFirstQuestions(s) {
				t.Error("it says that the agent has ended")
			}
		})
	}
	wg.Wait()
	if _, kept := answering.Load(s); kept {
		t.Error("the session is still noted as one that starts")
	}
	if got := mustRead(t, filepath.Join(dir, "keys")); got != enter {
		t.Errorf("the agent got %q, want one Enter", got)
	}
}

// A program that asks nothing takes messages when its words are there: neither colours nor
// movements between the letters count. Without them the message comes all the same.
func TestAMessageWaitsForTheWordsOfAProgram(t *testing.T) {
	p := &loads{done: make(chan struct{})}
	words := readyWords(register.Program{Ready: "Build · {model}"}, modelSource{model: register.Model{ID: "flash", Name: "Big Flash with a very long name"}})
	if words != "Build · Big Flash with a ver" {
		t.Errorf("it waits for %q", words)
	}
	// What OpenCode 2.6.7 shows: first another model, then only the letters that differ.
	p.print("\x1b[1;1Hsh$ Build · Big Flash with a very long name\x1b[?1049h\x1b[2;3HAsk anything…\x1b[5;3HBu\x1b[31mild\x1b[0m · Big Pickle OpenCode")
	got := make(chan bool, 1)
	go func() { got <- waitForWords(p, words, "", time.Minute) }()
	select {
	case <-got:
		t.Fatal("it did not wait")
	case <-time.After(400 * time.Millisecond):
	}
	p.print("\x1b[5;15HFlash with a very long name")
	if !<-got {
		t.Error("it says that the program has ended")
	}
	begun := time.Now()
	if !waitForWords(&loads{done: make(chan struct{})}, "Build ·", "", 300*time.Millisecond) || time.Since(begun) > 5*time.Second {
		t.Error("a program with other words never gets a message")
	}
	ended := make(chan struct{})
	close(ended)
	if waitForWords(&loads{done: ended}, "Build ·", "", time.Minute) {
		t.Error("a program that has ended takes messages")
	}
}

type loads struct {
	mu   sync.Mutex
	out  []byte
	done chan struct{}
}

func (l *loads) print(s string) { l.mu.Lock(); l.out = append(l.out, s...); l.mu.Unlock() }
func (l *loads) RingSnapshot() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]byte(nil), l.out...)
}
func (l *loads) Rows() int                    { return 40 }
func (l *loads) Inject(b []byte) (int, error) { return len(b), nil }
func (l *loads) LastOperatorWrite() time.Time { return time.Time{} }
func (l *loads) Done() <-chan struct{}        { return l.done }
