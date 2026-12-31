package drive

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// What a program says, in our words. Some of it only OpenCode has a word for; those begin with its name.
const (
	childUpdates      = "opencode/child-session-updates"
	childUpdate       = "opencode/session/child_update"
	compactOfOpenCode = "opencode/compaction"
)

// mostSaid is how much of an answer is kept beside the log, as the last words of a turn.
const mostSaid = 128 << 10

// place names a line of the program. It is the same when the line is read again.
func (t *talk) place() string { return fmt.Sprintf("%s:%d", t.st.Store, t.expect-1) }

func (t *talk) hears(m message) {
	has := len(m.ID) > 0 && !bytes.Equal(m.ID, []byte("null"))
	switch {
	case m.Method != "" && has:
		t.wants(m)
	case m.Method == "session/update":
		var u updated
		if fits(m.Params, &u) && (u.Session == "" || u.Session == t.st.Session) {
			t.updates(u.Update)
		}
	case m.Method == childUpdate:
		t.helps(m.Params)
	case m.Method != "": // news that we know nothing of
	case has:
		t.isAnswered(m)
	}
}

// isAnswered takes the answer to a call of ours. A second one to the same call finds that nobody
// waits for it.
func (t *talk) isAnswered(m message) {
	var id string
	if json.Unmarshal(m.ID, &id) != nil {
		return
	}
	delete(t.tolds, id)
	what, of, _ := strings.Cut(id, ":")
	switch what {
	case initID:
		if t.st.Stage == stageAsked {
			t.canDo(m)
		}
	case openID:
		if t.st.Stage == stageOpening {
			t.isOpen(m)
		}
	case "turn":
		t.turnOver(of, m)
	case "steer":
		t.joined(of, m)
	case "runs":
		var is struct {
			Outcome string `json:"outcome"`
		}
		if m.Error == nil && fits(m.Result, &is) && is.Outcome == "promptRequired" && t.st.Turn != nil && t.st.Turn.Own {
			t.endTurn(Done)
		}
	case "set":
		if said := t.asked[id]; said != nil {
			delete(t.asked, id)
			var err error
			if m.Error != nil {
				err = errors.New(clean(m.Error.Message))
			}
			said <- err
		}
	}
}

func (t *talk) updates(u update) {
	if t.replay != nil && u.Kind != "user_message_chunk" {
		t.userSaid()
	}
	switch u.Kind {
	case "agent_message_chunk":
		t.piece(Said, u)
	case "agent_thought_chunk":
		t.piece(Thought, u)
	case "user_message_chunk":
		if r := t.replay; r != nil {
			if u.Message != r.user.id || u.Message == "" {
				t.userSaid()
			}
			r.user.id = u.Message
			r.user.text += blockText(u.Content)
		}
	case "tool_call", "tool_call_update":
		t.calling(u)
	case "plan":
		t.plans(u)
	case "usage_update":
		t.context.Context, t.context.Room, t.context.USD = u.Used, u.Size, u.Cost.Amount
	case "session_info_update":
		t.infos(u.Meta)
	}
}

// userSaid looks whether a message that is said again is one of those of which we do not know
// whether the program got them.
func (t *talk) userSaid() {
	r := t.replay
	text := r.user.text
	r.user.id, r.user.text = "", ""
	on := t.st.Turn
	if text != "" && (on != nil && (on.Text == text || slices.ContainsFunc(on.Joined, func(j joined) bool { return j.Text == text })) ||
		slices.ContainsFunc(t.st.Queue, func(w waiting) bool { return w.Joins && w.Text == text })) {
		r.users = append(r.users, text)
	}
}

// begins makes sure that a turn runs: something came that belongs to one. The program begins one by itself when
// work that it put aside is done.
func (t *talk) begins() {
	if t.st.Turn == nil && t.replay == nil {
		t.beginTurn(&turn{Message: Message{ID: "own:" + t.place()}, Own: true})
	}
	if t.limited {
		t.limited = false
		t.add(Limit, "free:"+t.place(), "", "", LimitData{Over: true})
	}
}

// piece is a piece of a text. A text only grows, so what is new is what goes beyond its end.
func (t *talk) piece(kind string, u update) {
	text, id := blockText(u.Content), clean(u.Message)
	if text == "" {
		return
	}
	if t.replay != nil {
		t.replay.answered = len(t.replay.users)
	}
	named := id
	if id == "" {
		if t.replay != nil {
			return // nobody can tell which one it is
		}
		if t.open == "" || !strings.HasPrefix(t.open, kind) {
			t.nameless++
			t.open = fmt.Sprintf("%s-%s-%d", kind, t.place(), t.nameless)
		}
		id = t.open
	} else {
		t.open = ""
	}
	key := kind + ":" + id
	at := t.have[key]
	if r := t.replay; r != nil {
		from := r.have[key]
		r.have[key] += int64(len(text))
		if r.have[key] <= at {
			return
		}
		skip := int(max(at-from, 0))
		for skip < len(text) && !utf8.RuneStart(text[skip]) {
			skip++
		}
		text = text[skip:]
		if text == "" {
			return
		}
	} else {
		t.begins()
		t.st.Turn.writes(kind == Said, named, at == 0)
	}
	t.have[key] = at + int64(len(text))
	if kind == Said {
		if t.said.about != id {
			t.said.about, t.said.text = id, ""
		}
		if t.said.text += text; len(t.said.text) > mostSaid {
			t.said.text = strings.ToValidUTF8(t.said.text[len(t.said.text)-mostSaid:], "")
		}
	}
	for len(text) > 0 {
		if n := len(t.events) - 1; n >= 0 && t.events[n].Kind == kind && t.events[n].About == id && len(t.events[n].Text)+len(text) <= longestPieces {
			t.events[n].Text += text
			return
		}
		part := text
		if len(part) > longestPieces {
			end := longestPieces
			for !utf8.RuneStart(part[end]) {
				end--
			}
			part = part[:end]
		}
		t.add(kind, fmt.Sprintf("%s:%d", key, at), id, part, nil)
		text, at = text[len(part):], at+int64(len(part))
	}
}

// calling is what the program says of a call of a tool.
func (t *talk) calling(u update) {
	id := clean(u.Call)
	if id == "" {
		return
	}
	if t.st.Open == nil {
		t.st.Open = map[string]opencl{}
	}
	open, calls := t.st.Open, t.calls
	if t.replay != nil {
		open, calls = t.replay.open, t.replay.calls
		t.replay.answered = len(t.replay.users)
	}
	c, is := open[id]
	if !is {
		k := calls[id]
		if u.Kind == "tool_call" || k == 0 {
			k++
		} else {
			return // more about one that is over
		}
		calls[id] = k
		if t.replay != nil {
			k = t.st.nth(id, k)
		}
		t.calls[id] = max(t.calls[id], k)
		c = opencl{About: aboutCall(id, k)}
	}
	t.begins()
	t.open, t.said.about, t.said.text = "", "", ""
	c.Tool = c.Tool.with(u.tool())
	over := u.Status == "completed" || u.Status == "failed" || u.Status == "cancelled"
	if !c.Began && (over || u.Status == "in_progress") {
		if !t.began[c.About] {
			t.began[c.About] = true
			t.add(ToolBegan, "tool:"+c.About+":began", c.About, "", c.Tool)
		}
		c.Began, c.Tool.Input = true, nil // the log has it
	}
	if !over {
		if c.Began {
			c.Tool.Input = nil
		}
		open[id] = c
		if t.replay == nil {
			t.st.Turn.calls(!is, false)
		}
		return
	}
	text, size := outputText(u.Content)
	delete(open, id)
	if t.replay == nil {
		t.st.Turn.calls(!is, len(open) == 0)
	}
	t.endCall(id, c, u.Status == "completed", text, size)
}

func (t *talk) endCall(id string, c opencl, ok bool, text string, size int) {
	if now, is := t.st.Open[id]; is && now.About == c.About {
		delete(t.st.Open, id)
	}
	if t.ended[c.About] {
		return
	}
	t.ended[c.About] = true
	if !t.began[c.About] {
		t.began[c.About] = true
		t.add(ToolBegan, "tool:"+c.About+":began", c.About, "", c.Tool)
	}
	c.Tool.OK, c.Tool.Input, c.Tool.Size = ok, nil, 0
	if size > len(text) {
		c.Tool.Size = size
	}
	t.add(ToolEnded, "tool:"+c.About+":ended", c.About, text, c.Tool)
}

func (t *talk) plans(u update) {
	if t.replay != nil {
		return
	}
	var p PlanData
	for _, e := range u.Entries {
		p.Steps = append(p.Steps, Step{Text: shorten(clean(e.Content), mostField), State: clean(e.Status)})
	}
	t.begins()
	t.st.Turn.calls(true, false)
	t.add(Plan, "plan:"+t.place(), "", "", p)
}

// infos are the words of OpenCode for what ACP has none.
func (t *talk) infos(meta map[string]json.RawMessage) {
	if t.replay != nil {
		return
	}
	if raw, is := meta[retryOfOpenCode]; is && !t.limited {
		var r *retrying
		if fits(raw, &r) && r != nil { // it tries again and again, and that is one limit
			t.limited = true
			t.add(Limit, "limit:"+t.place(), "", shorten(clean(r.Error.Message), mostField), LimitData{Until: r.At, Status: r.Error.Status})
		}
	}
	if raw, is := meta[compactOfOpenCode]; is {
		var c struct {
			Status  string `json:"status"`
			Message string `json:"messageId"`
		}
		if fits(raw, &c) && c.Status == "completed" {
			t.add(Compacted, "compacted:"+clean(c.Message), clean(c.Message), "", nil)
		}
	}
}

// helps is what the program says of a helper that it has started.
func (t *talk) helps(raw json.RawMessage) {
	var h struct {
		ID     string `json:"childSessionId"`
		Parent string `json:"parentSessionId"`
		Title  string `json:"title"`
		Type   string `json:"type"`
		Status string `json:"status"`
	}
	if !fits(raw, &h) || h.ID == "" || h.Type != "status" || t.replay != nil {
		return
	}
	d := HelperData{Parent: clean(h.Parent), Title: clean(h.Title), State: clean(h.Status)}
	works := h.Status == "created" || h.Status == "running"
	was := slices.Contains(t.st.Helpers, h.ID)
	switch {
	case works && !was:
		t.st.Helpers, t.st.Wakes = append(t.st.Helpers, clean(h.ID)), time.Time{}
	case !works && was:
		t.st.Helpers = slices.DeleteFunc(slices.Clone(t.st.Helpers), func(id string) bool { return id == h.ID })
		if len(t.st.Helpers) == 0 && t.st.Turn == nil {
			t.st.Wakes = time.Now().Add(wakesWithin)
		}
	default:
		return
	}
	d.Left = len(t.st.Helpers)
	t.add(Helper, "helper:"+t.place(), clean(h.ID), "", d)
}

// ─── what a program wants to know ────────────────────────────────

func (t *talk) wants(m message) {
	if m.Method != askingFor {
		t.tell(replyTo(m.ID), refuse(m.ID, clean(m.Method)))
		return
	}
	var p permission
	_ = fits(m.Params, &p)
	key := t.st.Run + ":" + string(m.ID)
	if slices.ContainsFunc(t.st.Asks, func(a openAsk) bool { return a.Key == key }) {
		return // it says it twice
	}
	d := AsksData{Tool: p.Tool.tool(), Call: clean(p.Tool.Call)}
	for _, o := range p.Options {
		d.Options = append(d.Options, Option{ID: o.ID, Name: clean(o.Name), Kind: clean(o.Kind)})
	}
	t.add(Asks, "asks:"+key, d.Call, d.Tool.Title, d)
	t.st.Asks = append(t.st.Asks, openAsk{Key: key, ID: m.ID, Options: d.Options})
	if t.spec.Rule != nil {
		if a, ok := t.spec.Rule(d); ok {
			_ = t.answers(key, a)
		}
	}
}

// answers gives the program the answer to its question.
func (t *talk) answers(key string, a Answer) error {
	i := slices.IndexFunc(t.st.Asks, func(o openAsk) bool { return o.Key == key })
	if i < 0 {
		return errors.New("that question is not open any more")
	}
	ask := t.st.Asks[i]
	if a.Option != "" && !slices.ContainsFunc(ask.Options, func(o Option) bool { return o.ID == a.Option }) {
		return fmt.Errorf("it does not offer %q", a.Option)
	}
	t.isAnsweredBy(i, a)
	r := sentReply{ID: replyTo(ask.ID), Line: answerTo(ask.ID, a.Option)}
	t.st.Replies = append(t.st.Replies, r)
	t.tell(r.ID, r.Line)
	return nil
}

func (t *talk) isAnsweredBy(i int, a Answer) {
	key := t.st.Asks[i].Key
	t.st.Asks, t.changed = slices.Delete(slices.Clone(t.st.Asks), i, i+1), true
	t.add(Answered, "answered:"+key, key, "", AnsweredData{Option: a.Option, By: a.By, Why: a.Why})
}

// answeredAlone is what the carrier did while there was no Agenity.
func (t *talk) answeredAlone(a allowed) {
	key := a.Run + ":" + string(a.ID)
	if i := slices.IndexFunc(t.st.Asks, func(o openAsk) bool { return o.Key == key }); i >= 0 {
		t.isAnsweredBy(i, Answer{Option: a.Option, By: "rule", Why: "Agenity was away"})
	}
}

// AllowOnce answers yes for this one time, where the program offers that. It asks again the next
// time, so the log knows each act.
func AllowOnce(d AsksData, why string) (Answer, bool) {
	for _, kind := range []string{allowOnce, "allow_always"} {
		for _, o := range d.Options {
			if o.Kind == kind {
				return Answer{Option: o.ID, By: "rule", Why: why}, true
			}
		}
	}
	return Answer{}, false
}
