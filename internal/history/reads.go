package history

import (
	"bytes"
	"cmp"
	"encoding/json"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/drive"
)

// This file makes steps of the two records that Agenity knows: the conversation that Claude Code writes, line by line, and the
// events of a program that Agenity talks with. Both end in Talk.calls, so that the same work is the same step.

// call is one use of a tool, as far as a step needs it.
type call struct {
	id, tool    string
	kind, title string // as the program itself says it, "" when it does not
	input       json.RawMessage
	paths       []string
	at          time.Time
}

// input is what the tools of the programs are given. Each has its own names for the same things.
type input struct {
	FilePath     string `json:"file_path"`
	FilePath2    string `json:"filePath"`
	Path         string `json:"path"`
	NotebookPath string `json:"notebook_path"`
	Content      string `json:"content"`
	OldString    string `json:"old_string"`
	NewString    string `json:"new_string"`
	OldString2   string `json:"oldString"`
	NewString2   string `json:"newString"`
	Edits        []struct {
		OldString string `json:"old_string"`
		NewString string `json:"new_string"`
	} `json:"edits"`
	Pattern     string          `json:"pattern"`
	Query       string          `json:"query"`
	URL         string          `json:"url"`
	Command     json.RawMessage `json:"command"` // a text, or a list of words
	Description string          `json:"description"`
	Subagent    string          `json:"subagent_type"`
	Prompt      string          `json:"prompt"`
	Name        string          `json:"name"`
	Body        string          `json:"body"`
	Kind        string          `json:"kind"`
	Number      int             `json:"number"`
	Ticket      int             `json:"ticket"`
	Title       string          `json:"title"`
	Text        string          `json:"text"`
	Message     string          `json:"message"`
	Brief       string          `json:"brief"`
	TaskID      string          `json:"taskID"`
	Todos       []struct {
		Content string `json:"content"`
		Status  string `json:"status"`
	} `json:"todos"`
}

func (i input) file() string { return cmp.Or(i.FilePath, i.FilePath2, i.NotebookPath, i.Path) }

func (i input) command() string {
	var text string
	if json.Unmarshal(i.Command, &text) == nil {
		return text
	}
	var words []string
	_ = json.Unmarshal(i.Command, &words)
	if len(words) == 3 && slices.Contains([]string{"-c", "-lc"}, words[1]) { // a shell around it
		return words[2]
	}
	return strings.Join(words, " ")
}

func (i input) changed() (added, removed int) {
	added = lines(i.Content) + lines(cmp.Or(i.NewString, i.NewString2))
	removed = lines(cmp.Or(i.OldString, i.OldString2))
	for _, e := range i.Edits {
		added, removed = added+lines(e.NewString), removed+lines(e.OldString)
	}
	return added, removed
}

// agenitys is the name of one of the tools of Agenity, "" for a tool of somebody else.
func agenitys(tool string) string {
	name := strings.TrimPrefix(tool, "mcp__agenity__")
	for _, before := range []string{"agenity.", "agenity_", "chepherd.", "chepherd_"} {
		if rest, is := strings.CutPrefix(name, before); is {
			return strings.TrimPrefix(rest, "agenity_")
		}
	}
	return ""
}

// calls takes in the use of a tool.
func (t *Talk) calls(c call) *Step {
	var in input
	ours, given := Through(agenitys(c.tool), c.input)
	_ = json.Unmarshal(given, &in)
	if ours != "" {
		return t.callsUs(ours, in, c)
	}
	s := Step{At: c.at}
	switch tool := strings.ToLower(c.tool); {
	case tool == "agent", tool == "task":
		s.Kind, s.Of, s.Title, s.More = Gave, Helper, line(cmp.Or(in.Description, c.title), inTitle), line(in.Subagent, 60)
	case tool == "todowrite", tool == "taskcreate", tool == "taskupdate", tool == "exitplanmode":
		done, now := 0, ""
		for _, todo := range in.Todos {
			if todo.Status == "completed" {
				done++
			} else if now == "" || todo.Status == "in_progress" {
				now = todo.Content
			}
		}
		if len(in.Todos) == 0 {
			return nil // it only moves a point of its own list
		}
		t.plans(c.at, now, done, len(in.Todos))
		return nil
	case strings.HasPrefix(tool, "mcp__"):
		server, name, _ := strings.Cut(strings.TrimPrefix(c.tool, "mcp__"), "__")
		s.Kind, s.Of, s.Title, s.More = Called, Tool, line(strings.ReplaceAll(cmp.Or(name, server), "_", " "), inTitle), line(server, 60)
	case c.kind == "execute", tool == "bash", tool == "shell", tool == "powershell":
		order := firstLine(cmp.Or(in.command(), c.title))
		s.Kind, s.Of, s.Title, s.More = Called, Command, line(cmp.Or(in.Description, order), inTitle), line(order, inMore)
	case c.kind == "fetch", tool == "webfetch", tool == "websearch":
		s.Kind, s.Of, s.Title = Read, Web, cmp.Or(line(in.Query, inTitle), siteOf(cmp.Or(in.URL, c.title)))
	case c.kind == "search", tool == "grep", tool == "glob":
		s.Kind, s.Of, s.Title = Read, Search, line(cmp.Or(in.Pattern, in.Query, c.title), inTitle)
		if in.Path != "" && in.Path != t.Cwd {
			s.More = t.fileIn(in.Path)
		}
	case c.kind == "edit", c.kind == "delete", c.kind == "move", slices.Contains([]string{"edit", "write", "multiedit", "notebookedit"}, tool):
		files := c.paths
		if one := in.file(); one != "" {
			files = []string{one}
		}
		s.Kind, s.Of = Made, File
		s.Added, s.Removed = in.changed()
		for i, file := range files {
			s.Title = t.fileIn(file)
			if i < len(files)-1 { // one call can change several
				t.adds(s, "")
				s.Added, s.Removed = 0, 0
			}
		}
		if len(files) == 0 {
			s.Title = line(c.title, inTitle)
		}
	case c.kind == "read", tool == "read", tool == "ls":
		file := in.file()
		if file == "" && len(c.paths) > 0 {
			file = c.paths[0]
		}
		s.Kind, s.Of, s.Title = Read, File, cmp.Or(t.fileIn(file), line(c.title, inTitle))
	case c.kind == "think":
		s.Kind, s.Title = Thought, line(c.title, inTitle)
	default:
		s.Kind, s.Of, s.Title = Called, Tool, line(strings.ReplaceAll(cmp.Or(c.tool, c.title), "_", " "), inTitle)
	}
	return t.adds(s, c.id)
}

// callsUs is the use of one of our own tools: what it means is known.
func (t *Talk) callsUs(name string, in input, c call) *Step {
	s := Step{At: c.at, Ticket: cmp.Or(in.Number, in.Ticket)}
	toPerson := strings.EqualFold(in.Name, "operator") || strings.EqualFold(in.Name, "human")
	words := line(cmp.Or(in.Body, in.Message, in.Text), inWords)
	switch {
	case name == "get_task": // the words come with the answer
		if c.id != "" {
			t.Hears = append(t.Hears[max(0, len(t.Hears)-20):], c.id+" "+in.TaskID)
		}
		return nil
	case name == "alert_human", name == "send_to_session" && toPerson:
		if s.Kind = Said; in.Kind == "question" || in.Kind == "approval" {
			s.Kind = Asked
		}
		s.Of, s.Title = Person, words
		if t.Aside {
			s.Of, s.Title, t.Owed = Hidden, "", false
		} else if s.Kind == Said {
			t.Says = words
		}
	case name == "send_to_session", name == "pass_on":
		s.Kind, s.Of, s.By, s.Title = Gave, Agent, line(in.Name, 60), words
	case name == "spawn", name == "spawn_worker":
		s.Kind, s.Of, s.By, s.Title = Gave, Agent, line(in.Name, 60), line(cmp.Or(in.Brief, in.Prompt, in.Body, in.Text), inTitle)
	case name == "write_ticket", name == "project_ticket":
		s.Kind, s.Of, s.Title = Made, Ticket, line(in.Title, inTitle)
	case name == "ticket", name == "tickets":
		s.Kind, s.Of = Read, Ticket
	case name == "search", name == "fetch", name == "related", name == "graph_explain", name == "look_back":
		s.Kind, s.Of, s.Title = Read, Known, line(cmp.Or(in.Query, in.Text), inTitle)
	case name == "merge":
		s.Kind, s.Of = Made, Merge
	case name == "learn", name == "remember":
		s.Kind, s.Of, s.Title = Made, Lesson, line(cmp.Or(in.Text, in.Title), inTitle)
	default:
		s.Kind, s.Of, s.Title = Called, Agenity, line(strings.ReplaceAll(name, "_", " "), inTitle)
	}
	if t.Aside && s.Kind != Called { // what it writes on can be what that person has said
		s.Title = ""
	}
	return t.adds(s, c.id)
}

func (t *Talk) plans(at time.Time, now string, done, all int) {
	s := Step{At: at, Kind: Thought, Of: Plan, Title: line(now, inTitle), More: strconv.Itoa(done) + "/" + strconv.Itoa(all)}
	if last := t.at(t.Last); last != nil && last.Kind == Thought && last.Of == Plan {
		last.Title, last.More = s.Title, s.More
		t.touch(last)
		return
	}
	t.adds(s, "")
}

// told is a message that has come to it. message is its ID, by which somebody knows who may read it. One for everybody that comes
// before the agent has answered one person alone does not make that answer one for everybody.
func (t *Talk) told(at time.Time, by, message, text string) {
	s := Step{At: at, Kind: Told, By: line(by, 60), Title: line(text, inWords)}
	if by == "operator" || by == "human" {
		s.Of, s.By = Person, ""
	}
	switch {
	case message != "" && t.Alone != nil && t.Alone(message):
		s.Of, s.Title, t.Aside, t.Owed = Hidden, "", true, true
	case by == "daemon" && t.Alone != nil: // Agenity can quote there what somebody has told this agent alone (a2a.AgentAlone)
		s.Title = ""
	case t.First == "":
		t.First = s.Title
	}
	t.Aside = t.Aside && (t.Owed || s.Of == Hidden)
	t.adds(s, "")
}

func (t *Talk) said(at time.Time, text string) {
	if text = line(text, inWords); text == "" {
		return
	}
	if t.Aside {
		t.Owed = false
		if last := t.at(t.Last); last == nil || last.Kind != Said || last.Of != Hidden {
			t.adds(Step{At: at, Kind: Said, Of: Hidden}, "")
		}
		return
	}
	if last := t.at(t.Last); last != nil && last.Kind == Said && last.Title == text {
		return // the end of a turn says its last words again
	}
	t.Says = text
	t.adds(Step{At: at, Kind: Said, Title: text}, "")
}

// thought joins what comes in pieces.
func (t *Talk) thought(at time.Time, text string, goesOn bool) {
	if strings.TrimSpace(text) == "" || t.Aside {
		return
	}
	if last := t.at(t.Last); goesOn && last != nil && last.Kind == Thought && last.Of == "" {
		if n := len([]rune(last.Title)); n < inTitle-1 {
			space := ""
			if strings.TrimLeft(text, " \n\t") != text || strings.HasSuffix(last.More, " ") {
				space = " "
			}
			last.More = ""
			last.Title = line(last.Title+space+text, inTitle)
			if strings.TrimRight(text, " \n\t") != text {
				last.More = " " // the next piece begins a word
			}
			t.touch(last)
		}
		return
	}
	s := t.adds(Step{At: at, Kind: Thought, Title: line(text, inTitle)}, "")
	if goesOn && strings.TrimRight(text, " \n\t") != text {
		s.More = " "
	}
}

// ─── Claude Code ─────────────────────────────────────────────────

type claudeLine struct {
	Type      string    `json:"type"`
	Subtype   string    `json:"subtype"`
	Side      bool      `json:"isSidechain"`
	Meta      bool      `json:"isMeta"`
	Summary   bool      `json:"isCompactSummary"`
	Timestamp time.Time `json:"timestamp"`
	Cwd       string    `json:"cwd"`
	Message   struct {
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	Attachment struct {
		Type   string          `json:"type"`
		Prompt json.RawMessage `json:"prompt"`
	} `json:"attachment"`
}

type claudePart struct {
	Type     string          `json:"type"`
	Text     string          `json:"text"`
	Thinking string          `json:"thinking"`
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Input    json.RawMessage `json:"input"`
	Of       string          `json:"tool_use_id"`
	Failed   bool            `json:"is_error"`
	Content  json.RawMessage `json:"content"`
}

func partsOf(content json.RawMessage) (parts []claudePart) {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return []claudePart{{Type: "text", Text: text}}
	}
	_ = json.Unmarshal(content, &parts)
	return parts
}

// textIn is what stands in the answer of a tool.
func textIn(content json.RawMessage) string {
	var all []string
	for _, p := range partsOf(content) {
		if p.Text != "" {
			all = append(all, p.Text)
		}
	}
	return strings.Join(all, "\n")
}

// Claude takes in the next line of a conversation of Claude Code. What it does not know it leaves out: another version of the
// program writes other lines, and no line is a reason to stop.
func (t *Talk) Claude(text []byte) {
	if !bytes.Contains(text, []byte(`"assistant"`)) && !bytes.Contains(text, []byte(`"user"`)) && !bytes.Contains(text, []byte(`"queued_command"`)) && !bytes.Contains(text, []byte(`"turn_duration"`)) {
		return
	}
	var l claudeLine
	if json.Unmarshal(text, &l) != nil || l.Side || l.Meta || l.Summary {
		return
	}
	if l.Cwd != "" {
		t.Cwd = l.Cwd
	}
	if !t.isOf(l.Timestamp) {
		return
	}
	switch {
	case l.Type == "assistant" && l.Message.Model == "<synthetic>": // that is what Claude Code itself says about a fault
		t.adds(Step{At: l.Timestamp, Kind: Stopped, Title: line(textIn(l.Message.Content), inTitle)}, "")
	case l.Type == "assistant":
		for _, p := range partsOf(l.Message.Content) {
			switch p.Type {
			case "text":
				t.said(l.Timestamp, p.Text)
			case "thinking":
				t.thought(l.Timestamp, p.Thinking, false)
			case "tool_use", "server_tool_use":
				t.calls(call{id: p.ID, tool: p.Name, input: p.Input, at: l.Timestamp})
			}
		}
	case l.Type == "user":
		for _, p := range partsOf(l.Message.Content) {
			if p.Type == "tool_result" {
				t.answered(p, l.Timestamp)
			} else if p.Type == "text" {
				t.typed(p.Text, l.Timestamp)
			}
		}
	case l.Type == "attachment" && l.Attachment.Type == "queued_command":
		for _, p := range partsOf(l.Attachment.Prompt) {
			t.typed(p.Text, l.Timestamp)
		}
	case l.Type == "system" && l.Subtype == "turn_duration":
		t.nothingGoesOn()
		t.Owed = false
	}
}

// answered is what came back from a tool.
func (t *Talk) answered(p claudePart, at time.Time) {
	i := slices.IndexFunc(t.Hears, func(h string) bool { return strings.HasPrefix(h, p.Of+" ") })
	if i >= 0 {
		_, message, _ := strings.Cut(t.Hears[i], " ")
		t.Hears = slices.Delete(t.Hears, i, i+1)
		var brings struct {
			Input struct {
				From  string `json:"chepherd_from"`
				From2 string `json:"from"`
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"input"`
		}
		if p.Failed || json.Unmarshal([]byte(textIn(p.Content)), &brings) != nil {
			return
		}
		var words []string
		for _, part := range brings.Input.Parts {
			words = append(words, part.Text)
		}
		t.told(at, cmp.Or(brings.Input.From, brings.Input.From2), message, strings.Join(words, "\n"))
		return
	}
	t.ends(p.Of, at, !p.Failed, firstLine(strings.TrimPrefix(textIn(p.Content), "Error: ")))
}

// typed is what came in from outside: a person in the terminal, or the mark that a message waits.
func (t *Talk) typed(text string, at time.Time) {
	text = strings.TrimSpace(text)
	switch {
	case text == "", strings.Contains(text, "agenity-knock"), strings.Contains(text, "chepherd-knock"):
	case strings.HasPrefix(text, "[Request interrupted by user"):
		t.nothingGoesOn()
		t.adds(Step{At: at, Kind: Stopped}, "")
	case strings.HasPrefix(text, "<command-name>"), strings.HasPrefix(text, "<local-command"), strings.HasPrefix(text, "<task-notification>"), strings.HasPrefix(text, "<system-reminder>"):
	default:
		t.told(at, "", "", text)
	}
}

// ─── a program that Agenity talks with ───────────────────────────

// Driven takes in the next event of a conversation with a program.
func (t *Talk) Driven(e drive.Event) {
	if !t.isOf(e.At) {
		return
	}
	switch e.Kind {
	case drive.Told:
		var d drive.ToldData
		e.Read(&d)
		if d.From == "" { // Agenity itself, in the middle of a step: that is no message, and nobody keeps it under its ID
			e.About = ""
		}
		t.told(e.At, d.From, e.About, e.Text)
	case drive.Thought:
		t.thought(e.At, e.Text, true)
	case drive.Plan:
		var d drive.PlanData
		e.Read(&d)
		done, now := 0, ""
		for _, s := range d.Steps {
			if s.State == "completed" {
				done++
			} else if now == "" || s.State == "in_progress" {
				now = s.Text
			}
		}
		if len(d.Steps) > 0 {
			t.plans(e.At, now, done, len(d.Steps))
		}
	case drive.ToolBegan:
		var d drive.ToolData
		e.Read(&d)
		name := d.Name
		if name == "" && agenitys(d.Title) != "" {
			name = d.Title
		}
		t.calls(call{id: e.About, tool: name, kind: d.Kind, title: d.Title, input: d.Input, paths: d.Paths, at: e.At})
	case drive.ToolEnded:
		var d drive.ToolData
		e.Read(&d)
		t.hearsNoMore(e.About)
		t.ends(e.About, e.At, d.OK, firstLine(e.Text))
	case drive.Asks:
		var d drive.AsksData
		e.Read(&d)
		t.adds(Step{At: e.At, Kind: Asked, Of: Tool, Title: line(cmp.Or(d.Tool.Title, d.Tool.Name, e.Text), inTitle)}, "")
	case drive.Answered:
		if last := t.at(t.Last); last != nil && last.Kind == Asked && last.Of == Tool { // Agenity has said yes at once, and nobody was asked
			if d := (drive.AnsweredData{}); json.Unmarshal(e.Data, &d) == nil && d.Why != "" {
				t.Steps = t.Steps[:len(t.Steps)-1]
			}
		}
	case drive.SaidAll:
		t.said(e.At, e.Text)
	case drive.TurnEnded:
		var d drive.EndedData
		e.Read(&d)
		t.said(e.At, e.Text)
		t.nothingGoesOn()
		t.Owed = false
		if d.Reason != drive.Done && d.Reason != drive.Broke && d.Reason != "" {
			t.adds(Step{At: e.At, Kind: Stopped, Why: d.Reason}, "")
		}
	case drive.Failed:
		t.nothingGoesOn()
		t.adds(Step{At: e.At, Kind: Stopped, Title: line(e.Text, inTitle)}, "")
	case drive.Closed:
		t.nothingGoesOn()
	}
}

func (t *Talk) hearsNoMore(id string) {
	t.Hears = slices.DeleteFunc(t.Hears, func(h string) bool { return strings.HasPrefix(h, id+" ") })
}

// Did takes in what somebody else tells of the work of an agent that is not one of ours, in words: the steps of an automation.
func (t *Talk) Did(at time.Time, what string) {
	name, rest, _ := strings.Cut(strings.TrimSpace(what), " ")
	switch name {
	case "search", "fetch", "related":
		t.adds(Step{At: at, Kind: Read, Of: Known, Title: line(rest, inTitle)}, "")
	case "tickets", "ticket":
		n, _ := strconv.Atoi(strings.Trim(path.Base(rest), "# "))
		t.adds(Step{At: at, Kind: Read, Of: Ticket, Ticket: n}, "")
	default:
		t.adds(Step{At: at, Kind: Called, Of: Tool, Title: line(what, inTitle)}, "")
	}
}

// Told and Said are the beginning and the end of such work.
func (t *Talk) WasTold(at time.Time, words string) { t.told(at, "", "", words) }
func (t *Talk) HasSaid(at time.Time, words string) { t.said(at, words) }

// HasMade is what came out of it: a ticket.
func (t *Talk) HasMade(at time.Time, ticket int, title string) {
	t.adds(Step{At: at, Kind: Made, Of: Ticket, Ticket: ticket, Title: line(title, inTitle)}, "")
}
