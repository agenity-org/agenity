package mcpserver

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/runtime"
)

// What an agent sends the person (docs/adr/0031). It names the kind, and here is the rule: who may
// ask the person, what a question has to say, and that the same one is there only once.

// toPerson is such a message. Models forget a field or write it in another form, and that breaks nothing.
type toPerson struct {
	Body, Kind, Why, Meanwhile string
	Title, Form, Due           string
	Choices                    choices
	Files                      paths
	Ticket                     number
	Number                     amount
	Facts                      facts
}

// kindsText is what an agent reads about the kinds, and personFields how it fills them in.
const kindsText = "decision (you made it for them, also about their taste, money, people outside or what cannot be undone: say what it would take to turn it back), task (what only a person can do with their own hands: sign in, pay, sign, give a file that only they have), question and approval (only where they are asked here; else it goes to them as your decision, and the reply says so. In a question say why, and give choices. In an approval say in facts exactly what it does, whom or what it reaches, and the way back. When the reply says that it waits, do nothing of it before their yes, which counts once and for exactly that), answer (to what they asked or wanted), look (something to look at or to keep, with its files), finished (a piece is done and checked), problem (you solve it yourselves), progress (goes to the team room, and not to them). What asks them calls them, so nothing else is a question, approval or task."

func personFields(more map[string]any) map[string]any {
	kinds := []string{}
	for _, k := range foryou.Kinds {
		kinds = append(kinds, string(k))
	}
	how := []string{}
	for _, f := range foryou.Forms {
		how = append(how, string(f))
	}
	for name, field := range map[string]any{
		"title":     map[string]any{"type": "string", "description": "the message in one short line, as it stands in their list"},
		"form":      map[string]any{"type": "string", "enum": how, "description": "of a question or a task: how they answer. one or many of choices, a number, a date, a file from them, or text. Without it: one when there are choices, else text"},
		"number":    map[string]any{"type": "object", "description": "of the form number: what it starts with, and its limits", "properties": map[string]any{"is": map[string]any{"type": "number"}, "step": map[string]any{"type": "number"}, "from": map[string]any{"type": "number"}, "to": map[string]any{"type": "number"}, "unit": map[string]any{"type": "string"}}},
		"due":       map[string]any{"type": "string", "description": "only when there is a real day by which it is needed: 2027-01-08"},
		"facts":     map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string"}, "text": map[string]any{"type": "string"}}}, "description": "of an approval, needed: what they have to know before they say yes, such as {name: What it does, text: ...}, {name: It reaches, text: ...}, {name: The way back, text: ...}"},
		"kind":      map[string]any{"type": "string", "enum": kinds, "description": "what the message is for the person. Needed for every message to them"},
		"why":       map[string]any{"type": "string", "description": "of a question or a task: why neither you nor the tickets nor the files of the project can answer or do it"},
		"choices":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "of a question: two to four short answers to choose from, the one that you would take first. Of an approval: the yes in words that say what it does, and the no"},
		"meanwhile": map[string]any{"type": "string", "description": "of a question: what goes on until the answer is there"},
		"files":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "of look: the paths in your folder of what there is to look at, such as a picture, a web page with its styles and pictures, or Markdown. The person sees them, and can keep them for the project or for themselves"},
		"ticket":    map[string]any{"type": "integer", "description": "the number of the ticket that it is about. A question ends by itself when that is closed"},
	} {
		more[name] = field
	}
	return more
}

// unwrapped is a list that a model has put into a text: "[\"a\", \"b\"]".
func unwrapped(b []byte) []byte {
	var text string
	var list []any
	if json.Unmarshal(b, &text) == nil && json.Unmarshal([]byte(text), &list) == nil && list != nil {
		return []byte(text)
	}
	return b
}

// choices are given as a list, and some models write one text.
type choices []string

var betweenChoices = regexp.MustCompile(`\s*(?:\n|\||;| / )\s*`)

func (c *choices) UnmarshalJSON(b []byte) error {
	b = unwrapped(b)
	var list []any
	var text string
	if json.Unmarshal(b, &list) == nil {
		for _, one := range list {
			switch one := one.(type) {
			case map[string]any: // {"label": "blue"}
				for _, key := range []string{"label", "text", "title", "name", "value"} {
					if s, is := one[key].(string); is {
						*c = append(*c, s)
						break
					}
				}
			case string:
				*c = append(*c, one)
			case nil:
			default:
				*c = append(*c, fmt.Sprint(one))
			}
		}
	} else if json.Unmarshal(b, &text) == nil {
		*c = betweenChoices.Split(text, -1)
	}
	all := (*c)[:0]
	for _, one := range *c {
		if one = short(strings.TrimSpace(one), 160); one != "" && !slices.Contains(all, one) && len(all) < 6 {
			all = append(all, one)
		}
	}
	if *c = all; len(all) < 2 { // one is none to choose from
		*c = nil
	}
	return nil
}

// paths are given as a list, and some models write one text or {"path": "a.png"}.
type paths []string

func (p *paths) UnmarshalJSON(b []byte) error {
	b = unwrapped(b)
	var list []any
	var text string
	if json.Unmarshal(b, &text) == nil {
		for _, one := range strings.Split(text, "\n") {
			list = append(list, one)
		}
	} else if json.Unmarshal(b, &list) != nil { // one alone
		var one any
		_ = json.Unmarshal(b, &one)
		list = []any{one}
	}
	for _, one := range list {
		if is, folded := one.(map[string]any); folded {
			one = cmp.Or(is["path"], is["file"], is["name"])
		}
		if s, is := one.(string); is {
			if s = strings.TrimSpace(s); s != "" && !slices.Contains(*p, s) {
				*p = append(*p, s)
			}
		}
	}
	return nil
}

// number is given as 12, "12" or "#12".
type number int

func (n *number) UnmarshalJSON(b []byte) error {
	is, err := strconv.Atoi(strings.TrimLeft(strings.Trim(string(b), `" `), "#"))
	if err == nil && is > 0 {
		*n = number(is)
	}
	return nil
}

// amount is an object, and some models give only the number.
type amount struct{ *foryou.Number }

func (a *amount) UnmarshalJSON(b []byte) error {
	var n foryou.Number
	var text string
	if json.Unmarshal(b, &text) != nil { // else they have put it into a text
		text = string(b)
	}
	if text = strings.TrimSpace(text); text == "null" {
		return nil
	} else if is, err := strconv.ParseFloat(text, 64); err == nil {
		n.Is = is
	} else if json.Unmarshal([]byte(text), &n) != nil {
		return nil
	}
	a.Number = &n
	return nil
}

// facts are a list of names and texts. Some models write {"It reaches": "..."}, or "It reaches: ...".
type facts []foryou.Fact

const mostFacts = 12

func (f *facts) UnmarshalJSON(b []byte) error {
	b = unwrapped(b)
	add := func(name, text string) {
		if name, text = short(strings.TrimSpace(name), 80), short(strings.TrimSpace(text), 1000); text != "" && len(*f) < mostFacts {
			*f = append(*f, foryou.Fact{Name: name, Text: text})
		}
	}
	line := func(text string) {
		if name, rest, is := strings.Cut(text, ": "); is && len(name) < 60 {
			add(name, rest)
		} else {
			add("", text)
		}
	}
	named := func(all map[string]any) {
		if text, is := all["text"]; is {
			name, _ := all["name"].(string)
			add(name, fmt.Sprint(text))
			return
		}
		for _, name := range slices.Sorted(maps.Keys(all)) {
			add(name, fmt.Sprint(all[name]))
		}
	}
	var is any
	_ = json.Unmarshal(b, &is)
	list, many := is.([]any)
	if !many {
		list = []any{is}
	}
	for _, one := range list {
		switch one := one.(type) {
		case map[string]any:
			named(one)
		case string:
			for _, text := range strings.Split(one, "\n") {
				line(text)
			}
		}
	}
	return nil
}

// day reads by when an answer is needed. A day is over at its end; what is no day is none.
func day(text string) time.Time {
	text = strings.TrimSpace(text)
	if at, err := time.Parse(time.RFC3339, text); err == nil {
		return at
	}
	if at, err := time.ParseInLocation(time.DateOnly, text, time.Local); err == nil {
		return at.AddDate(0, 0, 1).Add(-time.Second)
	}
	return time.Time{}
}

func short(text string, most int) string {
	if letters := []rune(text); len(letters) > most {
		return string(letters[:most]) + " …"
	}
	return text
}

// noReason are the questions that came without a reason, and approvals without what they do, by who asked them.
type noReason struct {
	mu   sync.Mutex
	last map[string]string
}

// again is whether this one came without a reason before.
func (n *noReason) again(from, text string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.last[from] == text {
		delete(n.last, from)
		return true
	}
	if n.last == nil {
		n.last = map[string]string{}
	}
	n.last[from] = text
	return false
}

// tellsPerson brings a message of the agent from to the person, on the way that its kind has.
func (s *Server) tellsPerson(from string, a toPerson) (any, *rpcErr) {
	body := strings.TrimRight(a.Body, "\r\n")
	kind, named := foryou.KindOf(a.Kind)
	item := foryou.Item{Title: short(strings.Join(strings.Fields(a.Title), " "), 140), Text: body, Why: strings.TrimSpace(a.Why), Choices: a.Choices, Meanwhile: strings.TrimSpace(a.Meanwhile), Ticket: int(a.Ticket),
		Form: foryou.FormFrom(a.Form), Number: a.Number.Number, Facts: a.Facts, Due: day(a.Due)}
	if no := s.notDone(from, kind, item.Ticket, body); no != nil {
		return nil, no
	}
	if !named { // where it stands Agenity decides by what it knows, see foryou.Goes
		if lead := s.rt.LeadFor(from); lead != "" && runtime.IsQuestion(body) && !s.rt.OwesPerson(from) {
			return s.asksLead(from, lead, item)
		}
		s.rt.HumanInbox(from, body)
		note := "It is in the chat with you. "
		if runtime.IsQuestion(body) && !s.rt.AgentAsks(from, foryou.Question) {
			note += nobodyAsked + " "
		}
		return map[string]any{"ok": true, "routed": "operator-inbox", "note": note + "Without kind only its words say whether the person has to do something. Say with kind what it is for them, the next time: " + kindsText}, nil
	}
	if me, known := s.rt.Standing(from); known && (item.Ticket > 0 || kind == foryou.Look) {
		item.Repo = s.rt.TicketRepo(me)
	}
	switch kind {
	case foryou.Approval: // also of a helper: no lead can say yes for the person
		return s.asksPerson(from, kind, item)
	case foryou.Task:
		if lead := s.rt.LeadFor(from); lead != "" {
			return s.asksLead(from, lead, item)
		}
		return s.asksPerson(from, kind, item)
	case foryou.Question:
		if lead := s.rt.LeadFor(from); lead == "" {
			return s.asksPerson(from, kind, item)
		} else if !s.rt.OwesPerson(from) {
			return s.asksLead(from, lead, item)
		}
		// The person has written to this helper, and it asks back in that conversation.
		kind = foryou.Answer
	}
	note := ""
	if len(a.Files) > 0 && kind != foryou.Look {
		note = "The files did not go along: only look has some."
	} else if len(a.Files) > 0 {
		shown, not, err := s.rt.Shows(context.Background(), from, body, item.Ticket, a.Files)
		if err != nil {
			return nil, &rpcErr{Code: -32000, Message: err.Error()}
		}
		if len(shown.Files) == 0 && shown.Artifact == nil {
			return nil, &rpcErr{Code: -32602, Message: "Nothing was sent, because none of the files could be shown. Give paths of files in your folder.\n" + strings.Join(not, "\n")}
		}
		if item.ID, item.Files, item.Artifact = shown.ID, shown.Files, shown.Artifact; len(not) > 0 {
			note = "Not all files went along:\n" + strings.Join(not, "\n")
		}
		if shown.Kind != "" { // they have said already where this one stays, and are not asked again
			kind = shown.Kind
		}
	}
	if kind == foryou.Decision {
		item = asOne(item, "")
	}
	item = s.rt.TellsPerson(from, kind, item)
	switch kind {
	case foryou.Progress:
		return map[string]any{"ok": true, "routed": "team", "note": "It stands in the team room and as your last step on the first page. The person got no message."}, nil
	case foryou.Decision:
		return map[string]any{"ok": true, "routed": "operator-inbox", "decision": item.ID, "note": "It holds. When the person takes it back, you get a message."}, nil
	}
	said := map[string]any{"ok": true, "routed": "operator-inbox"}
	if note != "" {
		said["note"] = note
	}
	return said, nil
}

// nobodyAsked is what an agent reads that wanted to ask where nobody is asked.
const nobodyAsked = "The person is not asked here, so nothing waits: take your own best answer, within what you may, and go on."

// decides makes a decision of what an agent wanted to ask (docs/adr/0098): the first of its choices is the one that it would take.
func (s *Server) decides(from string, q foryou.Item) (any, *rpcErr) {
	own := "I take my own best answer and go on: "
	if len(q.Choices) > 0 {
		own = "I go on with “" + q.Choices[0] + "”: "
	}
	d := s.rt.TellsPerson(from, foryou.Decision, asOne(foryou.Item{Title: q.Title, Text: q.Text, Facts: q.Facts, Ticket: q.Ticket, Repo: q.Repo}, own))
	return map[string]any{"ok": true, "routed": "operator-inbox", "decision": d.ID, "note": nobodyAsked + " They read it as your decision, and you get a message when they take it back."}, nil
}

// asOne puts all of a decision into its text, because Home and the chat show only that. What the agent does itself comes first: a line that
// begins with the question would read as if somebody had to answer it.
func asOne(d foryou.Item, own string) foryou.Item {
	parts := []string{d.Text}
	if d.Title != "" {
		parts = []string{d.Title, d.Text}
	}
	for _, f := range d.Facts {
		parts = append(parts, f.Name+": "+f.Text)
	}
	for i, p := range parts {
		if last, _ := utf8.DecodeLastRuneInString(p); len(parts) > 1 && !unicode.IsPunct(last) {
			parts[i] += "."
		}
	}
	d.Title, d.Facts, d.Text = "", nil, own+strings.Join(parts, "\n\n")
	return d
}

func (s *Server) asksPerson(from string, kind foryou.Kind, q foryou.Item) (any, *rpcErr) {
	if !s.rt.AgentAsks(from, kind) {
		return s.decides(from, q)
	}
	q.Kind = kind
	switch {
	case kind == foryou.Approval:
		if len(q.Facts) == 0 && !s.noReason.again(from, q.Text) { // the second time it goes as it is: a yes that nobody is asked for would be worse
			return nil, &rpcErr{Code: -32602, Message: "Nothing was sent: before the person says yes they have to know what they say yes to. Give facts: what it does, whom or what it reaches (which people, how much money, what is deleted), with what, and the way back."}
		}
	case q.Why == "":
		if s.noReason.again(from, q.Text) { // so that nothing is lost with a model that never says it
			s.rt.ChatOnly(from, q.Text)
			return map[string]any{"ok": true, "routed": "operator-inbox", "note": "Without why it is no question that calls the person. It only stands in the chat with you, so decide it yourself and go on."}, nil
		}
		return nil, &rpcErr{Code: -32602, Message: "Nothing was sent: a question to the person needs why, the reason why nobody else can answer it, such as money, a sign-in, their taste, or something that cannot be undone. What the tickets, the goal or the files of the project say, look up. What is yours to decide, decide, and tell it with the kind decision."}
	}
	q, was := s.rt.AsksPerson(from, q)
	switch was {
	case foryou.Known:
		return map[string]any{"ok": true, "answered": q.Said, "note": fmt.Sprintf("The person has answered this %s ago: “%s”. It was not sent again. When yours is another question, ask it in other words.", span(time.Since(q.Ended)), q.Said)}, nil
	case foryou.Same:
		return map[string]any{"ok": true, "question": q.ID, "note": fmt.Sprintf("This question waits for the person already, since %s: “%s”. It was not sent again. The answer comes as a message to %s. Go on with what needs no answer.", span(time.Since(q.At)), short(q.Text, 200), cmp.Or(s.rt.NameNow(q.By), q.From))}, nil
	}
	if kind == foryou.Approval {
		return map[string]any{"ok": true, "question": q.ID, "note": "It waits for the person. Do nothing of it before their yes comes as a message to you. That counts once, and for exactly what you have written here: when something of it changes, ask again. Go on with what needs no answer. When nobody needs it any more, end it with agenity.close_question."}, nil
	}
	return map[string]any{"ok": true, "question": q.ID, "note": "It waits for the person, and the answer comes as a message to you. Go on with what needs no answer. When nobody needs it any more, or you have found it, end it with agenity.close_question. When a message of the person does not answer it, ask it once more in the same words."}, nil
}

// asksLead gives the question of a helper to its lead, who answers it or asks the person.
func (s *Server) asksLead(from, lead string, q foryou.Item) (any, *rpcErr) {
	if s.deliverer == nil {
		return s.asksPerson(from, cmp.Or(q.Kind, foryou.Question), q)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s has a question for the person. A helper does not ask them, its lead does:\n\n%s\n", from, strings.TrimSpace(q.Title+"\n"+q.Text))
	if q.Why != "" {
		fmt.Fprintf(&b, "\nWhy it believes that only the person can answer it: %s\n", q.Why)
	}
	if len(q.Choices) > 0 {
		fmt.Fprintf(&b, "\nIt would choose from: %s\n", strings.Join(q.Choices, " / "))
	}
	if q.Ticket > 0 {
		fmt.Fprintf(&b, "\nIt is about ticket #%d.\n", q.Ticket)
	}
	last := "Only when nobody but the person can answer it, ask them yourself: agenity.send_to_session to operator, kind question, with why."
	if !s.rt.AgentAsks(lead, foryou.Question) {
		last = "The person is not asked here, so decide it yourself. Only what needs their own hands is a task for them: agenity.send_to_session to operator, kind task, with why."
	}
	fmt.Fprintf(&b, "\nLook first whether the goal, the tickets, the files or what the person said before answer it, or whether it is yours to decide. Then answer %s with agenity.send_to_session. %s", from, last)
	if _, err := s.deliverer.Deliver(context.Background(), a2a.Message{Role: "user", Kind: "message", ContextID: lead, From: from, Parts: []a2a.Part{{Kind: "text", Text: b.String()}}}); err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	return map[string]any{"ok": true, "routed": "lead", "to": lead, "note": "Your question went to " + lead + ", who answers it or asks the person. The answer comes as a message to you. Go on with what needs no answer."}, nil
}

// closesQuestion ends one that nobody needs an answer to any more.
func (s *Server) closesQuestion(w who, args json.RawMessage) (any, *rpcErr) {
	var a struct{ ID, Why string }
	_ = json.Unmarshal(args, &a)
	q, err := s.rt.AnswerFound(w.Caller, strings.TrimSpace(a.ID), a.Why)
	if err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	return map[string]any{"ok": true, "question": q.ID, "note": "The person is not asked any more: “" + short(q.Text, 200) + "”"}, nil
}

// span is how long something is, as somebody says it.
func span(d time.Duration) string {
	switch {
	case d < 2*time.Minute:
		return "a minute"
	case d < 2*time.Hour:
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}
