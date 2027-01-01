package runtime

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
)

// Before claude-code takes a message it may ask about the folder, the bypass
// mode, tool servers and more. In a container the note of
// buildClaudeOnboardingStub answers most of that. Where a question still comes, the code here reads the screen
// first and presses Enter only when the option it wants is marked: the versions
// differ in the order of the options, their words and which one is marked.

// firstQuestion is one of the questions: words that stand on its screen, and the
// option that Agenity chooses, or nil when it does not know the question.
type firstQuestion struct {
	asks string
	want *regexp.Regexp
	// closes says that each option changes a setting of the person, and that Escape
	// closes the question and changes none. want then only tells the question from others.
	closes bool
}

func (q *firstQuestion) wants(option string) bool {
	return q.want != nil && q.want.MatchString(option)
}

var firstQuestions = []firstQuestion{
	{asks: "Yes, I trust this", want: regexp.MustCompile(`^Yes, I trust this (folder|repository)`)},
	{asks: "Bypass Permissions mode", want: regexp.MustCompile(`^Yes, I accept`)},
	{asks: "New MCP server found in this project", want: regexp.MustCompile(`^Use this and all future`)},
	{asks: "Do you want to use this API key", want: regexp.MustCompile(`^No \(recommended\)`)},
	{asks: "Select login method", want: regexp.MustCompile(`^Claude account with subscription`)},
	{asks: "Choose the text style", want: regexp.MustCompile(`^(Auto|Dark mode)`)}, // the one it has marked itself
	{asks: "terminal setup?", want: regexp.MustCompile(`^No, maybe later`)},        // "Yes" changes the settings of the person's editor
	// A person has chosen the model of the agent. This one asks whether to take a newer one.
	{asks: "session. Continue with", want: regexp.MustCompile(`^Keep `)},
	// How long a conversation may get before claude-code sums it up. While it is open the
	// agent does nothing.
	{asks: "Autocompact now defaults to", want: regexp.MustCompile(`^Keep `), closes: true},
}

// gatewayKey is the answer when the key is for a keylessGateway: after "No"
// claude-code sends the person's sign-in there. In all other cases it stays "No":
// Anthropic takes money for each use of such a key, and a server for which there is
// a token must not get another key beside it.
var gatewayKey = firstQuestion{asks: "Do you want to use this API key", want: regexp.MustCompile(`^Yes`)}

// terminal is what the code here needs of a session.
type terminal interface {
	RingSnapshot() []byte
	Rows() int
	Inject([]byte) (int, error)
	LastOperatorWrite() time.Time
	Done() <-chan struct{}
}

// Only tests change these, see QuickForTests.
var (
	lookEvery = lasts(500 * time.Millisecond)
	// After a message: how often it looks whether that still stands in the input.
	enterPause = lasts(time.Second)
)

const (
	enterLooks = 20
	redrawTime = 3 * time.Second
	// After longStart without a change on the way to the prompt it looks only every
	// lookLater: a person may take hours to answer.
	longStart = time.Minute
	lookLater = 2 * time.Second
)

// answering has the sessions whose start is under way.
var answering sync.Map

type underWay struct {
	sync.Mutex        // two that answer at a time would press keys for each other
	over       bool   // somebody has answered
	gateway    bool   // the agent may use its ANTHROPIC_API_KEY
	words      string // of another program: what it shows when it takes messages
	asks       string // what it shows before when it waits for Enter, see register.Program.Asks
	// begins is closed when the program of the agent starts, after what comes before it in the
	// same terminal. It is nil when nothing does.
	begins <-chan struct{}
}

// AnswerFirstQuestions answers what claude-code asks at its start, and waits for the words
// of another program. It returns true
// when the program takes messages, and false when the session has ended before. No
// clock ends it: a start can be slow, and a question that Agenity cannot answer
// is left to a person.
func AnswerFirstQuestions(sess *session.Session) bool {
	v, _ := answering.LoadOrStore(sess, new(underWay))
	return v.(*underWay).answers(sess)
}

// answers is the same for a start that was under way when somebody looked. It can be over since: a message
// waits for those before it.
func (one *underWay) answers(sess *session.Session) bool {
	one.Lock()
	defer one.Unlock()
	if one.over {
		select {
		case <-sess.Done():
			return false
		default:
			return true
		}
	}
	defer func() {
		one.over = true
		sess.Starting(false)
		answering.Delete(sess)
	}()
	if one.begins != nil {
		select {
		case <-one.begins:
		case <-sess.Done():
			return false
		}
	}
	if one.words != "" {
		return waitForWords(sess, one.words, one.asks, longestLoad)
	}
	if !answerFirstQuestions(sess, sess.ID, one.gateway) {
		return false
	}
	fmt.Fprintf(os.Stderr, "[agenity-first-questions] %s: nothing is asked any more\n", sess.ID)
	return true
}

// longestLoad is how long a message waits for the words of a program. Another version may have
// other ones, and then the message is typed all the same.
const longestLoad = 45 * time.Second

// readyWords is what a program shows when it takes messages for this model. The end of a long
// name may not fit on its screen.
func readyWords(p register.Program, s modelSource) string {
	name := []rune(s.shownModel())
	return strings.ReplaceAll(p.Ready, "{model}", string(name[:min(len(name), 20)]))
}

// waitForWords returns true when the words stand on a line of the screen, or after most, and
// false when the session has ended. The spaces between them do not count. While asks stands
// there it presses Enter, again when that did nothing: a program may not listen at once.
func waitForWords(t terminal, words, asks string, most time.Duration) bool {
	words, asks = squeeze(words), squeeze(asks)
	var pressed time.Time
	for end := time.Now().Add(most); ; {
		lines := screen(t.RingSnapshot(), t.Rows())
		shows := func(what string) bool {
			return slices.ContainsFunc(lines, func(line string) bool { return strings.Contains(squeeze(line), what) })
		}
		if shows(words) || time.Now().After(end) {
			return true
		}
		if asks != "" && time.Since(pressed) > redrawTime && shows(asks) {
			_, _ = t.Inject([]byte("\r"))
			pressed = time.Now()
		}
		select {
		case <-t.Done():
			return false
		case <-time.After(lookEvery.is() / 2):
		}
	}
}

// afterStart calls send at once, or while the start of claude-code is under way
// when that is over: the Enter of a message would answer a question that nobody
// read. Nothing is sent to an agent that ends before; then it calls lost, which may be nil,
// and Shutdown waits for that. Only what is sent at once has an error to return, and what
// comes while Agenity ends. text is what send types, or a part that only it has.
// Each message is sent when those that came before it were, not right behind an Enter,
// and not into something that a person has begun; see typeWhenFree.
// waits says that it was not sent yet.
func (r *Runtime) afterStart(sess *session.Session, text string, send func() error, lost func()) (waits bool, err error) {
	before, done := sess.Turn()
	v, starting := answering.Load(sess)
	if !starting {
		select {
		case <-before:
			if typed, err := typeIfFree(r.typist(sess), send); typed {
				done()
				return false, err
			}
		default: // another one is being typed
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopping {
		done()
		return false, errors.New("Agenity is being stopped, and the agent does not take messages yet")
	}
	r.starts.Add(1)
	go func() {
		defer r.starts.Done()
		<-before
		var since time.Time
		sent := (!starting || sayWhenSlow(func() bool { return v.(*underWay).answers(sess) }, func() {
			r.messageWaits(sess, "it has not finished its start; when its terminal shows a question, answer that")
		})) && r.typeWhenFree(sess, text, func() error { since = time.Now(); return send() }) == nil
		done()
		if !sent {
			fmt.Fprintf(os.Stderr, "[agenity-first-questions] %s: the agent has ended before it took messages; one for it was not sent\n", sess.ID)
			if lost != nil {
				lost()
			}
			return
		}
		if starting && v.(*underWay).words == "" && enterAgain(sess, text, since) {
			fmt.Fprintf(os.Stderr, "[agenity-first-questions] %s: a message may still stand in the input of claude-code; look at the terminal of this agent, and press Enter there if it does\n", sess.ID)
		}
	}()
	return true, nil
}

// sayWhenSlow calls say once when done has not returned after sayWaits.
func sayWhenSlow(done func() bool, say func()) bool {
	defer time.AfterFunc(sayWaits, say).Stop()
	return done()
}

// wait is how long something waits. Tests make it shorter while others may still read it.
type wait struct{ atomic.Int64 }

func lasts(d time.Duration) *wait {
	w := &wait{}
	w.Store(int64(d))
	return w
}

func (w *wait) is() time.Duration { return time.Duration(w.Load()) }

// enterAgain presses Enter while text still stands in the input of claude-code. As
// long as it is busy with its start it takes a text and the Enter behind it for
// one, and that Enter only makes a new line. It presses nothing when the input
// has another text, or when a question is open, and stops when a person has typed
// after since: what stands there may be theirs, or they stopped the agent. It says
// whether the text may still stand there at the end.
func enterAgain(t terminal, text string, since time.Time) (stays bool) {
	for looks := 0; ; looks++ {
		select {
		case <-t.Done():
			return false
		case <-time.After(enterPause.is()):
		}
		stands, seen := inInput(t, text)
		if t.LastOperatorWrite().After(since) { // asked after the look, which takes time
			return false
		}
		if looks == enterLooks {
			return stands || !seen
		}
		if stands { // if not, it was sent, or is not drawn yet
			_, _ = t.Inject([]byte("\r"))
		}
	}
}

func answerFirstQuestions(t terminal, name string, gateway bool) (ready bool) {
	before, handled, changed, said := "", "", time.Now(), false
	for every := lookEvery.is(); ; {
		select {
		case <-t.Done():
			return false
		case <-time.After(every):
		}
		q, options, marked, ready := look(t)
		if ready {
			return true
		}
		if gateway && q != nil && q.asks == gatewayKey.asks {
			q = &gatewayKey
		}
		now := ""
		if q != nil {
			now = fmt.Sprint(q.asks, options, marked)
		}
		drawn := now == before // else it may still be drawing
		if !drawn {
			before, changed = now, time.Now()
		}
		every = lookEvery.is()
		if time.Since(changed) > longStart {
			every = lookLater
			if q == nil && !said {
				said = true
				fmt.Fprintf(os.Stderr, "[agenity-first-questions] %s: claude-code has shown neither a question nor its prompt for a minute; Agenity goes on looking\n", name)
			}
		}
		if q == nil {
			handled = ""
			continue
		}
		// Once for each question: while it is slow to go away, a second Enter would
		// answer the next one unread.
		if !drawn || handled == q.asks {
			continue
		}
		handled = q.asks
		if len(options) == 0 {
			_, _ = t.Inject([]byte("\r")) // it asks for just that
			continue
		}
		if q.closes {
			_, _ = t.Inject([]byte("\x1b"))
			fmt.Fprintf(os.Stderr, "[agenity-first-questions] %s: %q closed, which changes no setting\n", name, q.asks)
			continue
		}
		if answer, ok := choose(t, q); ok {
			fmt.Fprintf(os.Stderr, "[agenity-first-questions] %s: %q answered with %q\n", name, q.asks, answer)
		} else {
			fmt.Fprintf(os.Stderr, "[agenity-first-questions] %s: claude-code asks something that Agenity could not answer. No option was chosen: open the terminal of this agent and answer there. The options are %q\n", name, options)
		}
	}
}

// choose marks the option that q wants and presses Enter when the screen shows
// that it is marked. It presses Enter in no other case, and nothing at all when
// there is no such option.
func choose(t terminal, q *firstQuestion) (answer string, ok bool) {
	open, options, marked, _ := look(t)
	for range options {
		if open == nil || open.asks != q.asks || !slices.ContainsFunc(options, q.wants) {
			return "", false
		}
		if q.wants(options[marked]) {
			_, err := t.Inject([]byte("\r"))
			return options[marked], err == nil
		}
		if _, err := t.Inject([]byte("\x1b[B")); err != nil {
			return "", false
		}
		was, end := marked, time.Now().Add(redrawTime)
		for open == nil || marked == was {
			if time.Now().After(end) {
				return "", false
			}
			time.Sleep(lookEvery.is() / 5)
			open, options, marked, _ = look(t)
		}
	}
	return "", false
}

// look returns the question that is open on the screen of t, its options and
// which of them is marked, or whether claude-code takes messages. Without options
// it is a page that asks for Enter only.
func look(t terminal) (q *firstQuestion, options []string, marked int, ready bool) {
	lines := screen(t.RingSnapshot(), t.Rows())
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	at := len(lines) - 1
	for at >= 0 && !strings.HasPrefix(lines[at], "❯") {
		at--
	}
	// Below the last mark: the end of the options, or the line that claude-code
	// shows under its input. Then the question above it is one of the past, or a
	// text of the conversation.
	below := strings.Join(lines[max(at, 0):], " ")
	if strings.Contains(below, "bypass permissions on") || at > 0 && isRule(lines[at-1]) && at+1 < len(lines) && isRule(lines[at+1]) {
		return nil, nil, 0, true
	}
	if at < 0 {
		if len(lines) > 0 && strings.Contains(strings.ToLower(lines[len(lines)-1]), "enter to continue") {
			return &firstQuestion{asks: strings.Join(lines, "\n")}, nil, 0, false
		}
		return nil, nil, 0, false
	}
	from, to := at, at+1
	for from > 0 && isText(lines[from-1]) {
		from--
	}
	for to < len(lines) && isText(lines[to]) {
		to++
	}
	if to-from < 2 {
		return nil, nil, 0, false // an input line, not options
	}
	for _, line := range lines[from:to] {
		options = append(options, optionStart.ReplaceAllString(line, ""))
	}
	// The words of another question can stand above it: in the conversation from before, or in
	// what a tool has printed. The one that is open stands right above its options.
	q, last := &firstQuestion{asks: strings.Join(options, "\n")}, -1
	text := strings.Join(lines[:to], " ")
	for i := range firstQuestions {
		if n := strings.LastIndex(text, firstQuestions[i].asks); n > last && slices.ContainsFunc(options, firstQuestions[i].wants) {
			q, last = &firstQuestions[i], n
		}
	}
	return q, options, at - from, false
}

// inInput says whether text stands in the input of claude-code, and whether that is
// seen at all: a text of many lines scrolls in it. The input is what follows the
// last mark, between two rules. It breaks lines where it likes, and a long text
// stands there as "[Pasted text #1]".
func inInput(t terminal, text string) (stands, seen bool) {
	lines := screen(t.RingSnapshot(), t.Rows())
	at := len(lines) - 1
	for at > 0 && !strings.HasPrefix(lines[at], "❯") {
		at--
	}
	if at < 1 || !isRule(lines[at-1]) {
		return false, false
	}
	end := slices.IndexFunc(lines[at:], isRule)
	if end < 0 {
		return false, false
	}
	in, begin := squeeze(lines[at:at+end]...), squeeze(text)
	return strings.Contains(in, begin[:min(len(begin), 40)]) || len(text) > 500 && strings.Contains(in, "[Pastedtext#"), true
}

func isRule(line string) bool { return strings.HasPrefix(line, "─") }
func isText(line string) bool { return line != "" && !isRule(line) }

// optionStart is what may stand before the words of an option: "❯", "1.", "✔".
var optionStart = regexp.MustCompile(`^❯?\s*(\d+\.)?\s*(✔\s*)?`)

// escape is one control code of a terminal at the beginning of a text.
var escape = regexp.MustCompile(`^\x1b(?:\[([0-?]*)[ -/]*([@-~])|\][^\x07\x1b]*(?:\x07|\x1b\\)|[()].|[^\[\]()])`)

// widest is more columns than any terminal has: an agent can print any number.
const widest = 2000

// screen returns the lines that a terminal with so many rows shows after raw,
// without colours and without the spaces around them. claude-code draws only what
// changes: a letter that is already in its place is not printed again. So the text
// must be put where it belongs before anybody can read it. The codes are the ones
// that claude-code, OpenCode and Codex use. Codex keeps its input at the bottom and lets
// only the lines above it roll.
func screen(raw []byte, rows int) []string {
	last := max(rows, 1) - 1
	lines, row, col := make([][]rune, last+1), 0, 0
	top, bottom := 0, last // the lines that roll
	for text := string(raw); text != ""; {
		if text[0] == 0x1b {
			m := escape.FindStringSubmatch(text)
			if m == nil {
				break // the rest of the code is not there yet
			}
			text = text[len(m[0]):]
			if m[1] == "?1049" && m[2] == "h" { // a program that takes the whole screen begins with an empty one
				lines, row, col, top, bottom = make([][]rune, last+1), 0, 0, 0, last
				continue
			}
			if m[0] == "\x1bM" { // up by one line; at the top the others go down
				if row == top {
					copy(lines[top+1:bottom+1], lines[top:bottom])
					lines[top] = nil
				} else {
					row = max(row-1, 0)
				}
				continue
			}
			first, second, two := strings.Cut(m[1], ";")
			n, err := strconv.Atoi(first)
			if m[2] == "r" {
				to, _ := strconv.Atoi(second)
				if top, bottom = max(n, 1)-1, min(to, last+1)-1; to == 0 || top >= bottom {
					top, bottom = 0, last
				}
				row, col = 0, 0
				continue
			}
			if err != nil && m[1] != "" || two && m[2] != "H" {
				continue // a mode, or a colour: nothing moves
			}
			by := min(max(n, 1), widest)
			switch m[2] {
			case "A":
				row = max(row-by, 0)
			case "B":
				row = min(row+by, last)
			case "C":
				col = min(col+by, widest)
			case "D":
				col = max(col-by, 0)
			case "G":
				col = by - 1
			case "H":
				to, _ := strconv.Atoi(second)
				row, col = min(by-1, last), min(max(to, 1), widest)-1
			case "J": // all from here on, or everything
				if n == 0 {
					lines[row] = lines[row][:min(col, len(lines[row]))]
					clear(lines[row+1:])
				} else if n == 2 {
					clear(lines)
				}
			case "K": // the line from here on, or all of it
				if n == 0 {
					lines[row] = lines[row][:min(col, len(lines[row]))]
				} else if n == 2 {
					lines[row] = nil
				}
			}
			continue
		}
		c, size := utf8.DecodeRuneInString(text)
		text = text[size:]
		switch {
		case c == '\r':
			col = 0
		case c == '\n' && row == bottom:
			copy(lines[top:bottom], lines[top+1:bottom+1])
			lines[bottom] = nil
		case c == '\n':
			row = min(row+1, last)
		case c >= ' ' && col < widest:
			for len(lines[row]) <= col {
				lines[row] = append(lines[row], ' ')
			}
			lines[row][col] = c
			col++
		}
	}
	shown := make([]string, len(lines))
	for i, line := range lines {
		shown[i] = strings.TrimSpace(string(line))
	}
	return shown
}
