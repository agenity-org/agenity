package history

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

var at = time.Date(2027, 1, 10, 16, 0, 0, 0, time.UTC)

// inShort is a talk as one text, a step in each line.
func inShort(t *Talk) string {
	var b strings.Builder
	for _, s := range t.Steps {
		fmt.Fprintf(&b, "%s", s.Kind)
		for _, w := range []string{s.Of, s.By, s.Title, s.More, s.Why} {
			if w != "" {
				b.WriteString("|" + w)
			}
		}
		if s.Ticket > 0 {
			fmt.Fprintf(&b, "|#%d", s.Ticket)
		}
		if s.Count > 1 {
			fmt.Fprintf(&b, "|x%d", s.Count)
		}
		if s.Added+s.Removed > 0 {
			fmt.Fprintf(&b, "|+%d-%d", s.Added, s.Removed)
		}
		switch {
		case s.On:
			b.WriteString("|on")
		case s.OK != nil && *s.OK:
			b.WriteString("|ok")
		case s.OK != nil:
			b.WriteString("|not ok")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func claude(t *testing.T, lines string) *Talk {
	t.Helper()
	talk := &Talk{}
	n := 0
	for l := range strings.Lines(lines) {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		n++
		l = strings.Replace(l, "{", fmt.Sprintf(`{"cwd":"/work/shop","timestamp":%q,`, at.Add(time.Duration(n)*time.Second).Format(time.RFC3339Nano)), 1)
		if !json.Valid([]byte(l)) {
			t.Fatalf("this line is no JSON: %s", l)
		}
		talk.Claude([]byte(l))
	}
	return talk
}

func tool(id, name, input string) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":%q,"name":%q,"input":%s}]}}`, id, name, input) + "\n"
}

func result(id, text string, failed bool) string {
	return fmt.Sprintf(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":%q,"is_error":%v,"content":%q}]}}`, id, failed, text) + "\n"
}

// A conversation of Claude Code becomes steps in a few words.
func TestStepsOfClaudeCode(t *testing.T) {
	task := `{"task":{},"input":{"chepherd_from":"operator","parts":[{"kind":"text","text":"Do ticket 7.\n\nWith care."}]}}`
	got := claude(t, `{"type":"user","message":{"content":"[agenity-knock] 1 task waits. Call agenity.get_task with 42"}}
`+tool("1", "mcp__agenity__agenity_get_task", `{"taskID":"42"}`)+result("1", task, false)+
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"First the tests."},{"type":"text","text":"I look at the basket."}]}}
`+tool("2", "mcp__agenity__agenity_ticket", `{"number":7}`)+result("2", "{}", false)+
		tool("3", "Read", `{"file_path":"/work/shop/src/basket.go"}`)+result("3", "x", false)+
		tool("4", "Read", `{"file_path":"/work/shop/src/order.go"}`)+result("4", "x", false)+
		tool("5", "Grep", `{"pattern":"func Total"}`)+result("5", "x", false)+
		tool("6", "Edit", `{"file_path":"/work/shop/src/basket.go","old_string":"a\nb","new_string":"a\nb\nc"}`)+result("6", "ok", false)+
		tool("7", "Edit", `{"file_path":"/work/shop/src/basket.go","old_string":"x","new_string":"y"}`)+result("7", "ok", false)+
		tool("8", "Bash", `{"command":"cd /work/shop && go test ./...","description":"Run the tests"}`)+result("8", "Error: Exit code 1\nFAIL", true)+
		tool("9", "WebFetch", `{"url":"https://pay.example.org/docs?key=abc"}`)+
		tool("10", "TodoWrite", `{"todos":[{"content":"Look","status":"completed"},{"content":"Repair","status":"in_progress"}]}`)+
		tool("11", "mcp__agenity__agenity_send_to_session", `{"name":"bob","body":"Please review it."}`)+
		tool("12", "mcp__agenity__agenity_send_to_session", `{"name":"operator","kind":"question","body":"Shall I merge?"}`)+
		tool("13", "mcp__browser__open_page", `{}`)+
		`{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":"a helper speaks"}]}}
{"type":"user","isMeta":true,"message":{"content":"<system-reminder>x</system-reminder>"}}
{"type":"assistant","message":{"content":[{"type":"text","text":"The basket is right now."}]}}
{"type":"system","subtype":"turn_duration","durationMs":5}
{"type":"user","message":{"content":"[Request interrupted by user]"}}
{"type":"assistant","message":{"model":"<synthetic>","content":[{"type":"text","text":"You have hit your limit"}]}}`)
	want := `told|person|Do ticket 7. With care.
thought|First the tests.
said|I look at the basket.
read|ticket|#7|ok
read|file|src/basket.go|x2|ok
read|search|func Total|ok
made|file|src/basket.go|x2|+4-3|ok
called|command|Run the tests|cd /work/shop && go test ./...|Exit code 1|not ok
read|web|pay.example.org/docs
thought|plan|Repair|1/2
gave|agent|bob|Please review it.
asked|person|Shall I merge?
called|tool|open page|browser
said|The basket is right now.
stopped
stopped|You have hit your limit
`
	if is := inShort(got); is != want {
		t.Errorf("the steps:\n%s\nand not\n%s", is, want)
	}
	if got.First != "Do ticket 7. With care." || got.Says != "The basket is right now." {
		t.Errorf("first and last words: %q, %q", got.First, got.Says)
	}
	if len(got.Made) != 1 || got.Made[0].Count != 2 || got.Made[0].Added != 4 {
		t.Errorf("what it has made: %+v", got.Made)
	}
	if len(got.Called) != 2 || got.Called[0].Title != "go test" || got.Called[0].Failed != 1 {
		t.Errorf("what it has called: %+v", got.Called)
	}
}

// The same work of a program that Agenity talks with is the same steps.
func TestStepsOfDrivenPrograms(t *testing.T) {
	talk := &Talk{Cwd: "/work/shop"}
	of := func(kind, about, text string, data any) {
		e := drive.Event{Kind: kind, About: about, Text: text, At: at}
		if data != nil {
			e.Data, _ = json.Marshal(data)
		}
		talk.Driven(e)
	}
	of(drive.Told, "m1", "Do ticket 7.", drive.ToldData{From: "operator"})
	of(drive.Thought, "", "First the", nil)
	of(drive.Thought, "", " tests. ", nil)
	of(drive.Thought, "", "Then the rest", nil)
	of(drive.ToolBegan, "c1", "", drive.ToolData{Kind: "read", Title: "Read basket.go", Paths: []string{"/work/shop/src/basket.go"}})
	of(drive.ToolEnded, "c1", "x", drive.ToolData{OK: true})
	of(drive.ToolBegan, "c2", "", drive.ToolData{Kind: "edit", Title: "Edit", Paths: []string{"/work/shop/a.go", "/work/shop/b.go"}, Input: []byte(`{"oldString":"a","newString":"b\nc"}`)})
	of(drive.ToolEnded, "c2", "x", drive.ToolData{OK: true})
	of(drive.ToolBegan, "c3", "", drive.ToolData{Kind: "execute", Title: "bash", Input: []byte(`{"command":["bash","-lc","npm test"]}`)})
	of(drive.ToolEnded, "c3", "2 tests failed\nmore", drive.ToolData{OK: false})
	of(drive.ToolBegan, "c4", "", drive.ToolData{Kind: "other", Name: "agenity_ticket", Input: []byte(`{"number":7}`)})
	of(drive.Plan, "", "", drive.PlanData{Steps: []drive.Step{{Text: "Look", State: "completed"}, {Text: "Repair", State: "pending"}}})
	of(drive.TurnEnded, "", "It is done.", drive.EndedData{Reason: drive.Done})
	of(drive.Failed, "", "The model does not answer.", nil)
	want := `told|person|Do ticket 7.
thought|First the tests. Then the rest
read|file|src/basket.go|ok
made|file|a.go|+2-1
made|file|b.go|ok
called|command|npm test|npm test|2 tests failed|not ok
read|ticket|#7
thought|plan|Repair|1/2
said|It is done.
stopped|The model does not answer.
`
	if is := inShort(talk); is != want {
		t.Errorf("the steps:\n%s\nand not\n%s", is, want)
	}
}

// A tool that stands behind the door is the same work as one at hand (docs/adr/0093).
func TestAStepThroughTheDoorIsTheSame(t *testing.T) {
	for input, want := range map[string]string{
		`{"tool":"ticket","arguments":{"number":7}}`:                                                  "read|ticket|#7|on\n",
		`{"tool":"agenity.ticket","arguments":"{\"number\":7}"}`:                                      "read|ticket|#7|on\n",
		`{"tool":"agenity_agenity_send_to_session","arguments":{"name":"bob","body":"Please look."}}`: "gave|agent|bob|Please look.|on\n",
	} {
		if is := inShort(claude(t, tool("1", "mcp__agenity__agenity_more_tools", input))); is != want {
			t.Errorf("%s: %q, want %q", input, is, want)
		}
	}
	for input, want := range map[string]string{ // only who uses a tool reaches it
		`{"tool":"ticket"}`:                                    Door,
		`{"tool":"ticket","arguments":"seven"}`:                Door,
		`{"tool":"more_tools","arguments":{"tool":"step"}}`:    Door,
		`{"tool":"mcp__agenity__agenity_step","arguments":{}}`: "step",
		`{"arguments":{}}`:                                     Door,
		`[]`:                                                   Door,
	} {
		if is, _ := Through(Door, []byte(input)); is != want {
			t.Errorf("%s is a call of %s, want %s", input, is, want)
		}
	}
	if is, args := Through("step", []byte(`{"tool":"merge","arguments":{}}`)); is != "step" || string(args) != `{"tool":"merge","arguments":{}}` {
		t.Errorf("another tool is taken for the door: %s %s", is, args)
	}
}

// What a person wrote to an agent alone, and what it answered, stands in no step.
func TestWordsForOnePersonStayOut(t *testing.T) {
	talk := &Talk{Alone: func(message string) bool { return message == "m1" }}
	for _, e := range []drive.Event{
		{Kind: drive.Told, About: "m1", Text: "between us", Data: []byte(`{"from":"operator"}`)},
		{Kind: drive.Thought, Text: "a secret plan"},
		{Kind: drive.SaidAll, Text: "a secret answer"},
		{Kind: drive.Told, About: "m2", Text: "for everybody", Data: []byte(`{"from":"operator"}`)},
		{Kind: drive.SaidAll, Text: "an answer"},
	} {
		talk.Driven(e)
	}
	if got, want := inShort(talk), "told|hidden\nsaid|hidden\ntold|person|for everybody\nsaid|an answer\n"; got != want {
		t.Errorf("%s, not %s", got, want)
	}
	if talk.First != "for everybody" || talk.Says != "an answer" {
		t.Errorf("%q, %q", talk.First, talk.Says)
	}
}

// A message for everybody that comes before the answer does not open the answer.
func TestAnAnswerToOnePersonStaysTheirs(t *testing.T) {
	alone := func(message string) bool { return message == "m1" }
	between := drive.Event{Kind: drive.Told, About: "m1", Text: "between us", Data: []byte(`{"from":"operator"}`)}
	bob := func(id string) drive.Event {
		return drive.Event{Kind: drive.Told, About: id, Text: "the tests are green", Data: []byte(`{"from":"bob"}`)}
	}
	says := func(text string) drive.Event { return drive.Event{Kind: drive.SaidAll, Text: text} }
	over := drive.Event{Kind: drive.TurnEnded, Data: []byte(`{"reason":"done"}`)}
	call := func(tool, input string) drive.Event {
		return drive.Event{Kind: drive.ToolBegan, About: tool, Data: []byte(`{"name":"mcp__agenity__agenity_` + tool + `","input":` + input + `}`)}
	}
	for name, c := range map[string]struct {
		all  []drive.Event
		want string
	}{
		"a colleague comes between": {[]drive.Event{between, bob("m2"), says("a secret answer"), bob("m3"), says("thanks")},
			"told|hidden\ntold|bob|the tests are green\nsaid|hidden\ntold|bob|the tests are green\nsaid|thanks\n"},
		"its turn is over without an answer": {[]drive.Event{between, over, bob("m2"), says("thanks")},
			"told|hidden\ntold|bob|the tests are green\nsaid|thanks\n"},
		"what it writes on": {[]drive.Event{between, call("send_to_session", `{"name":"bob","body":"a secret"}`), call("write_ticket", `{"title":"a secret"}`), call("send_to_session", `{"name":"operator","body":"a secret"}`)},
			"told|hidden\ngave|agent|bob|on\nmade|ticket|on\nsaid|hidden|on\n"},
		"Agenity itself, in the middle and after a start": {[]drive.Event{between, {Kind: drive.Told, About: "x1", Text: "Go on."}, {Kind: drive.Closed}, {Kind: drive.Told, About: "x2", Text: "They wrote: a secret", Data: []byte(`{"from":"daemon"}`)}, says("a secret answer")},
			"told|hidden\ntold|Go on.\ntold|daemon\nsaid|hidden\n"},
	} {
		talk := &Talk{Alone: alone}
		for _, e := range c.all {
			talk.Driven(e)
		}
		if got := inShort(talk); got != c.want {
			t.Errorf("%s:\n%s\nand not\n%s", name, got, c.want)
		}
	}
}

// A key in a command or an answer is in no step.
func TestNoKeyInAStep(t *testing.T) {
	secret := "ghp_" + strings.Repeat("a1B2", 9)
	got := claude(t, tool("1", "Bash", `{"command":"curl -H 'Authorization: Bearer `+secret+`' https://api.example.org"}`)+
		`{"type":"assistant","message":{"content":[{"type":"text","text":"The key is `+secret+`"}]}}`)
	if text := inShort(got); strings.Contains(text, "a1B2a1B2") || len(got.Steps) != 2 {
		t.Errorf("a step has the key: %s", text)
	}
}

// However long an agent works, its row stays small. What it has made and what it was told stay.
func TestALongTalkStaysSmall(t *testing.T) {
	talk := &Talk{}
	for i := range 20_000 {
		talk.adds(Step{At: at.Add(time.Duration(i) * time.Second), Kind: Read, Of: Search, Title: fmt.Sprintf("a word %d in many files %x", i, i*7919)}, "")
		if i%100 == 0 {
			talk.adds(Step{At: at, Kind: Made, Of: File, Title: fmt.Sprintf("src/%d.go", i)}, "")
		}
	}
	made := 0
	for _, s := range talk.Steps {
		if s.Kind == Made {
			made++
		}
	}
	steps, things, _ := talk.Counts()
	if len(talk.Steps) > mostSteps || made != 200 || steps != 20_200 || things != 200 {
		t.Errorf("%d steps stand there, %d of them made something, and it is %d and %d in all", len(talk.Steps), made, steps, things)
	}
	packed, err := talk.packs()
	if err != nil || len(packed) > 130_000 {
		t.Errorf("a row has %d bytes, %v", len(packed), err)
	}
	t.Logf("%d steps are %d bytes", len(talk.Steps), len(packed))
	again, err := unpacks(packed)
	if err != nil || inShort(again) != inShort(talk) || again.Last != talk.Last {
		t.Errorf("a talk that comes back is another one: %v", err)
	}
	before := again.Rev()
	again.adds(Step{At: at, Kind: Said, Title: "x"}, "")
	if changed := again.Since(before); len(changed) != 1 || changed[0].N != talk.Last+1 {
		t.Errorf("what was changed since: %+v", changed)
	}
}

func book(t *testing.T) (Book, persistence.Store) {
	t.Helper()
	store, err := sqlite.NewStore(context.Background(), filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return Book{store.History()}, store
}

func TestFindsAnAgentThatIsGone(t *testing.T) {
	b, _ := book(t)
	ctx := context.Background()
	for i := range 7 {
		talk := claude(t, tool("1", "Write", fmt.Sprintf(`{"file_path":"/work/shop/f%d.go","content":"a"}`, i)))
		p := Past{ID: fmt.Sprint("id", i), Team: "shop", Kind: Works, Name: fmt.Sprint("ada", i), Began: at, Ended: at.Add(time.Duration(i/2) * time.Minute)}
		p.HasTickets(3, i+10, 3)
		if err := b.Keep(ctx, p, talk, map[string]int{"n": i}); err != nil {
			t.Fatal(err)
		}
	}
	var names []string
	for before := ""; ; {
		all, next, err := b.Find(ctx, Ask{Before: before, Limit: 3})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range all {
			names = append(names, p.Name)
		}
		if before = next; next == "" {
			break
		}
	}
	if got := strings.Join(names, " "); got != "ada6 ada5 ada4 ada3 ada2 ada1 ada0" {
		t.Errorf("page by page: %s", got)
	}
	for words, want := range map[string]int{"ADA3": 1, "f4.go": 1, "#12": 1, "ada #3": 7, "nobody": 0} {
		if all, _, _ := b.Find(ctx, Ask{Words: words}); len(all) != want {
			t.Errorf("%q finds %d and not %d", words, len(all), want)
		}
	}
	mark := map[string]int{}
	p, talk, err := b.One(ctx, "id5", &mark)
	if err != nil || p.Name != "ada5" || len(p.Tickets) != 2 || len(talk.Steps) != 1 || mark["n"] != 5 {
		t.Errorf("one of them: %+v %+v %v %v", p, talk, mark, err)
	}
	if _, _, err := b.Find(ctx, Ask{Before: "nonsense"}); err != ErrPlace {
		t.Errorf("a place that is none: %v", err)
	}
}

func TestRecordsAreOneList(t *testing.T) {
	b, store := book(t)
	ctx := context.Background()
	event := func(id, project, kind, who, data string, ticket int, after time.Duration) persistence.LedgerRow {
		return persistence.LedgerRow{ID: id, At: at.Add(after), Learned: at, Project: project, Ticket: ticket, Kind: kind, Who: []byte(who), Data: []byte(data)}
	}
	if err := store.Ledger().Append(ctx, []persistence.LedgerRow{
		event("e1", "shop.git", "ticket.sized", `{"agent":"Ada"}`, `{"points":5}`, 7, 0),
		event("e2", "shop.git", "ticket.dropped", `{"person":true}`, `{}`, 8, 2*time.Minute),
		event("e3", "shop.git", "tokens", `{"agent":"Ada"}`, `{"activity":"build"}`, 7, 3*time.Minute),
		event("e4", "secret.git", "ticket.created", `{"agent":"Eve"}`, `{}`, 1, 4*time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	for i, a := range []Act{
		{Team: "shop", Kind: OfAgents, Who: ByPerson("m"), Does: "has stopped Bob", At: at.Add(time.Minute)},
		{Kind: OfSettings, Who: ByPerson(""), Does: "has changed the speech", At: at.Add(5 * time.Minute)},
		{Team: "secret", Kind: OfAgents, Who: ByAgent("Eve"), Does: "has started Mallory", At: at.Add(6 * time.Minute)},
		{Team: "shop", Kind: OfAgents, Does: "has started Bob again", At: at.Add(-time.Minute)},
	} {
		a.ID = fmt.Sprint("a", i)
		if err := b.Note(ctx, map[string]string{ByPerson("m"): "Maria"}[a.Who], a); err != nil {
			t.Fatal(err)
		}
	}
	shop := []Place{{"shop", "shop.git", map[int]string{7: "Basket", 8: "Coupon"}}}
	outside := func(context.Context, time.Time, time.Time, int) ([]Act, error) {
		return []Act{{ID: "o1", At: at.Add(90 * time.Second), Kind: FromOutside, Who: ByAgent("far"), Does: "has called Ada"}}, nil
	}
	for what, one := range map[string]struct {
		a    AskRecords
		want string
	}{
		"of a project":                       {AskRecords{}, "e2 a0 e1 a3"},
		"with what belongs to none":          {AskRecords{Common: true}, "a1 e2 a0 e1 a3"},
		"with the calls from outside":        {AskRecords{Outside: outside}, "e2 o1 a0 e1 a3"},
		"by the words of a sentence":         {AskRecords{Words: "points"}, "e1"},
		"by the title of a ticket":           {AskRecords{Words: "coup"}, "e2"},
		"by the number of a ticket":          {AskRecords{Words: "#7"}, "e1"},
		"by a person":                        {AskRecords{Words: "maria bob"}, "a0"},
		"of people":                          {AskRecords{Who: People}, "e2 a0"},
		"of agents":                          {AskRecords{Who: Agents}, "e1"},
		"of Agenity itself":                  {AskRecords{Who: Itself}, "a3"},
		"of one agent":                       {AskRecords{Who: ByAgent("Ada")}, "e1"},
		"of one person":                      {AskRecords{Who: ByPerson("m")}, "a0"},
		"of the only person, with the works": {AskRecords{Who: ByPerson(""), Only: true}, "e2"},
		"of a kind":                          {AskRecords{Kind: OfAgents}, "a0 a3"},
		"since a time":                       {AskRecords{Since: at.Add(time.Minute)}, "e2 a0"},
	} {
		one.a.Places = shop
		for _, size := range []int{0, 1, 2} {
			var ids []string
			for a := one.a; ; {
				a.Limit = size
				all, next, err := b.Records(ctx, a)
				if err != nil {
					t.Fatal(what, err)
				}
				for _, r := range all {
					ids = append(ids, r.ID)
				}
				if a.Before = next; next == "" {
					break
				}
			}
			if got := strings.Join(ids, " "); got != one.want {
				t.Errorf("%s, %d at once: %q, not %q", what, size, got, one.want)
			}
		}
	}

	var out strings.Builder
	name := func(who string) string {
		return strings.NewReplacer(ByPerson("m"), "=Maria", ByAgent(""), "").Replace(who)
	}
	if err := b.TakeOut(ctx, &out, AskRecords{Places: shop}, name); err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSpace(out.String()), "\n"); len(lines) != 5 || lines[2] != "2027-01-10T16:01:00Z,'=Maria,person,has stopped Bob,,,shop,agents" ||
		lines[3] != "2027-01-10T16:00:00Z,Ada,agent,has sized it with 5 points,7,Basket,shop,work" {
		t.Errorf("the table:\n%s", out.String())
	}
}
