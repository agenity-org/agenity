package runtime

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/history"
)

// This file owns what a Claude Code has said to its end, and to whom. Its hook hands over only the last words of a turn, so all others are
// read in the file of its conversation (docs/adr/0041, "Claude Code, which stays in its terminal"). Nothing in here touches the file or
// the runtime: lines go in, and answers come out. claude_reads.go brings the lines.

// claudeTalk is what the conversation has said so far about who waits for an answer.
type claudeTalk struct {
	// fromPerson is whether a person has written that message to this agent, and whether they ask something in it.
	fromPerson func(message string) (is, asks bool)

	asks   []string            // the messages of people that the model has read, and that wait for an answer
	had    []string            // those that the last words of the turn were for
	helped map[string][]string // for which messages a helper works, by the call that began it
	open   *claudeWords        // the newest words
	first  bool                // the model has neither said nor done anything since it has read the newest message
	asked  bool                // a question stands in the newest message
	meant  bool                // one answer beside a call was given since then
	over   bool                // the turn is at its end, or somebody has stopped it
	worked time.Time           // it called a tool then, apart from telling a person something
	last   string              // the last words that the hook has brought before they stood in the file
	ahead  time.Duration       // how far the clock of these times is ahead of ours
}

// claudeWords are what the model has said in one message.
type claudeWords struct {
	id, message string // of the line, and of the message of the model that it belongs to
	text        string
	at          time.Time
	calls       bool // a call of a tool stands behind them
	first       bool
	given       bool
}

// saidThen is an answer that the conversation has.
type saidThen struct {
	Said
	at time.Time
}

type claudeLine struct {
	Type        string    `json:"type"`
	Subtype     string    `json:"subtype"`
	UUID        string    `json:"uuid"`
	Timestamp   time.Time `json:"timestamp"`
	IsSidechain bool      `json:"isSidechain"` // a helper inside of it
	IsMeta      bool      `json:"isMeta"`      // Claude Code itself
	Message     struct {
		ID      string          `json:"id"`
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	Attachment struct {
		Type   string          `json:"type"`
		Prompt json.RawMessage `json:"prompt"`
	} `json:"attachment"`
}

type claudePart struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// partsOf reads what stands in a message: a text, or a list of parts.
func partsOf(content json.RawMessage) (parts []claudePart) {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return []claudePart{{Type: "text", Text: text}}
	}
	_ = json.Unmarshal(content, &parts)
	return parts
}

// reads takes the next line and returns the answers that are at their end with it.
func (t *claudeTalk) reads(line []byte) []saidThen {
	if !bytes.Contains(line, []byte(`"assistant"`)) && !bytes.Contains(line, []byte(`"user"`)) && !bytes.Contains(line, []byte(`"queued_command"`)) && !bytes.Contains(line, []byte(`"turn_duration"`)) {
		return nil
	}
	var l claudeLine
	if json.Unmarshal(line, &l) != nil || l.IsSidechain || l.IsMeta {
		return nil
	}
	switch {
	case l.Type == "assistant" && l.Message.Model != "<synthetic>": // that is what Claude Code itself says about a fault
		return t.says(l)
	case l.Type == "user":
		var found []saidThen
		for _, p := range partsOf(l.Message.Content) {
			if p.Type == "text" { // else a tool has answered
				found = append(found, t.hears(p.Text, l.Timestamp)...)
			}
		}
		return found
	case l.Type == "attachment" && l.Attachment.Type == "queued_command": // it goes into the turn
		var found []saidThen
		for _, p := range partsOf(l.Attachment.Prompt) {
			found = append(found, t.hears(p.Text, l.Timestamp)...)
		}
		return found
	case l.Type == "system" && l.Subtype == "turn_duration": // and the hook that says so has not reached us
		found := t.ends("")
		for i := range found {
			found[i].GoesOn = len(t.helped) > 0
		}
		t.over = len(t.helped) == 0
		return found
	}
	return nil
}

// says takes what the model has said and called.
func (t *claudeTalk) says(l claudeLine) (found []saidThen) {
	t.over = false
	for _, p := range partsOf(l.Message.Content) {
		switch {
		case p.Type == "text" && strings.TrimSpace(p.Text) != "":
			if t.open != nil && t.open.message == l.Message.ID && !t.open.calls {
				t.open.text += "\n\n" + p.Text
				continue
			}
			found = append(found, t.ends("")...)
			t.open = &claudeWords{id: l.UUID, message: l.Message.ID, text: p.Text, at: l.Timestamp, first: t.first}
			t.first = false
			t.open.given, t.last = strings.TrimSpace(p.Text) == t.last, "" // the hook has brought them already
		case p.Type == "tool_use":
			found = append(found, t.calls(p, l.Timestamp)...)
		}
	}
	return found
}

func (t *claudeTalk) calls(p claudePart, at time.Time) (found []saidThen) {
	var in struct{ TaskID, Name, Kind string }
	ours, given := history.Through(history.Named(p.Name), p.Input)
	_ = json.Unmarshal(given, &in)
	is := func(tool string) bool { return ours == tool }
	switch {
	case is("get_task"):
		persons, asks := t.fromPerson(in.TaskID)
		found = t.beside(persons)
		if t.first = persons; persons {
			if t.meant, t.asked = false, asks; !slices.Contains(t.asks, in.TaskID) {
				t.asks = append(slices.Clone(t.asks), in.TaskID)
			}
		}
		return found
	case is("alert_human"), is("send_to_session") && IsPerson(in.Name): // they have it with that
		if in.Kind != string(foryou.Progress) {
			t.asks, t.meant = nil, false
		}
		t.first, t.open = false, nil
		return nil
	case is("send_to_session"):
	case p.Name == "Agent", p.Name == "Task":
		if t.helped == nil {
			t.helped = map[string][]string{}
		}
		t.helped[p.ID] = alsoWith(t.asks, t.had)
		fallthrough
	default:
		t.worked = at
	}
	found, t.first = t.beside(false), false
	return found
}

// beside takes a call of a tool behind the newest words. next is whether it reads the message of a person with it.
func (t *claudeTalk) beside(next bool) []saidThen {
	w := t.open
	if w == nil || w.calls {
		return nil
	}
	w.calls = true
	if w.given || t.meant || len(t.asks) == 0 || !isAnswer(w.text, w.first || next || t.asked) {
		return nil
	}
	t.meant = true
	return t.gives(w, t.asks, "") // who waits, waits on
}

// hears takes what comes to the model from outside.
func (t *claudeTalk) hears(text string, at time.Time) []saidThen {
	text = strings.TrimSpace(text)
	switch {
	case strings.HasPrefix(text, "[Request interrupted by user"):
		if t.over = true; t.open != nil && t.open.calls {
			return nil
		}
		waits := t.asks // who has less than the whole answer has the next one too
		found := t.ends("\n\n[It was stopped here.]")
		t.asks = waits
		return found
	case strings.HasPrefix(text, "<task-notification>"):
		found := t.ends("")
		for call, who := range t.helped {
			if strings.Contains(text, "<tool-use-id>"+call+"</tool-use-id>") {
				t.asks = alsoWith(t.asks, who)
				t.worked = at
				delete(t.helped, call)
			}
		}
		return found
	}
	return t.ends("")
}

// ends notes that nothing comes behind the newest words any more. They are an answer when no call stands behind them.
func (t *claudeTalk) ends(note string) []saidThen {
	w := t.open
	if t.open = nil; w == nil || w.calls {
		return nil
	}
	who := t.asks
	t.had, t.asks, t.meant = alsoWith(t.asks, t.had), nil, false
	if w.given {
		return nil
	}
	return t.gives(w, who, note)
}

func (t *claudeTalk) gives(w *claudeWords, to []string, note string) []saidThen {
	w.given = true
	return []saidThen{{Said: Said{Text: strings.TrimSpace(w.text) + note, ID: w.id, To: to, GoesOn: true}, at: w.at}}
}

// has is whether the last words of a turn stand in the file by now. Without any words it is the call before.
func (t *claudeTalk) has(words string) bool {
	return t.open != nil && !t.open.calls && strings.TrimSpace(t.open.text) == strings.TrimSpace(words)
}

// lastWords are the answer with which a turn ends, as the hook says it: with its ID and for whom it is, when the file has it. The words
// before the last call are the answer when none came behind it.
func (t *claudeTalk) lastWords(words string) Said {
	last := Said{Text: words, To: t.asks}
	switch w := t.open; {
	case t.has(words):
		last.ID = w.id
	case strings.TrimSpace(words) != "":
		t.last = strings.TrimSpace(words)
	case w != nil && !w.given && isAnswer(w.text, true):
		last.Text, last.ID = w.text, w.id
	}
	t.had, t.asks, t.meant, t.open = alsoWith(t.asks, t.had), nil, false, nil
	return last
}

// alsoWith is one list of messages with what another one has more.
func alsoWith(all, more []string) []string {
	all = slices.Clone(all)
	for _, id := range more {
		if !slices.Contains(all, id) {
			all = append(all, id)
		}
	}
	return all
}

// ─── an answer or a remark ───────────────────────────────────────

// longerThanARemark is how many letters of words beside a call say more than what goes on in the work.
const longerThanARemark = 280

// justSounds are words that say nothing by themselves.
const justSounds = `(?:ok(?:ay)?|good|great|perfect|right|all right|alright|sure|of course|now|next|first|then|so|and|well|done|understood|got it|found it|nice|excellent|interesting|hm+|thanks|thank you|will do|on it|also|finally|meanwhile)`

var (
	// saysNext finds a sentence with which the model says what it does next, or that somebody has written.
	saysNext = regexp.MustCompile(`(?i)^(?:` + justSounds + `[,.!:;–—-]*\s+)*(?:` +
		`let me|let us|let's|let’s|lets|i'll|i’ll|i will|i'm going|i’m going|i am going|i'm now|i’m now|i am now|i need to|i have to|i should|i want to|i can now|` +
		`i (?:now |just |also )?(?:start|begin|go on|continue|look|check|read|run|fix|change|add|write|open|try|take|let|hand|ask|send|give|launch)\b|we need to|we should|time to|` +
		`(?:now|next|then)[,:]? (?:for|the|to|on|with)(?:\s+\S+){1,2}$|next step|next up|going to|on to|moving on|back to|` +
		`(?:starting|checking|running|reading|looking|searching|fixing|adding|updating|writing|testing|verifying|trying|building|creating|opening|committing|pushing|installing|cleaning)\b|` +
		`(?:a|the|another|there is a|there's a|i see a|i got a|i have a) (?:new |next )?(?:message|knock)\b|(?:the|a) (?:user|operator|person) (?:has |just |now )*(?:sent|wrote|written|asks|asked|wants)\b|good (?:question|point|idea)|i need \w+ more|to (?:answer|do|find|see|understand|check) \S.*\b(?:i need|i have to|i'll|i’ll|i will|let me)\b)`)
	onlySounds = regexp.MustCompile(`(?i)^(?:` + justSounds + `[\s,.!:;…–—-]*)+$`)
	// aSentence ends with a sign and a space behind it, so that "server.go" and "1.5" stay whole.
	aSentence  = regexp.MustCompile(`[^.!?:\n]*(?:[.!?:]+(?:[^\s.!?:][^.!?:\n]*)?)*(?:\s+|$)`)
	inAShape   = regexp.MustCompile(`(?m)^\s*(?:[-*•]\s|\d+[.)]\s|\||#{1,6}\s|` + "```" + `)`)
	anyLetter  = regexp.MustCompile(`[\p{L}\p{N}]`)
	betweenTwo = regexp.MustCompile(`\n\s*\n`)
)

// isAnswer is whether words beside a call are for the person who waits. close is whether they can hardly be about anything else: they are the
// first after their message, or the last before that of the next person, or a question waits.
func isAnswer(words string, close bool) bool {
	says, parts := "", 0
	for _, part := range betweenTwo.Split(strings.TrimSpace(words), -1) {
		rest := withoutNext(part)
		if anyLetter.MatchString(rest) {
			parts++
		}
		says += rest + "\n"
	}
	if says = strings.TrimSpace(says); !anyLetter.MatchString(says) {
		return false
	}
	return close || parts > 1 || inAShape.MatchString(says) || utf8.RuneCountInString(says) >= longerThanARemark
}

// withoutNext leaves out the sentences that only say what comes next. One that ends with a colon belongs to the call behind it, when nothing
// else does.
func withoutNext(part string) string {
	var rest strings.Builder
	all := slices.DeleteFunc(aSentence.FindAllString(part, -1), func(s string) bool { return strings.TrimSpace(s) == "" })
	for i, s := range all {
		s = strings.TrimSpace(s)
		bare := strings.Trim(s, "*_`>#- ")
		if !saysNext.MatchString(bare) && !onlySounds.MatchString(bare) && (i < len(all)-1 || !strings.HasSuffix(bare, ":")) {
			rest.WriteString(s + " ")
		}
	}
	return strings.TrimSpace(rest.String())
}
