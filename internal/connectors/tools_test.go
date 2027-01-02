package connectors

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors/toolstest"
	"github.com/agenity-org/agenity/internal/limits"
)

// lakeOf is a shelf with the tool server of the tests, whose address a person has typed. Its account was given for where it is then.
func lakeOf(t *testing.T, at string) *Shelf {
	t.Helper()
	alone(t)
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	given := []string{OriginOf(at)}
	s.Accounts(func(kind string, to To) string {
		if given != nil && s.Goes(kind, given, to) {
			return toolstest.Key
		}
		return ""
	})
	it, err := s.Read(Files{FileName: []byte("version: agenity.org/v1\nkind: connector\nid: lake\nname: Lake\nabout: Boats.\n" +
		"gives: [{kind: tools, address: \"{at}\"}]\nasks: [{id: account, name: Lake account, fields: [{id: at, name: Where it is}, {id: key, name: Key, secret: true}]}]\n")}, map[string]string{"at": at + "/mcp"}, nil)
	if err == nil {
		err = s.Yes(it, "https://git.example.com/lake", "anna")
	}
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func always(Tool) error { return nil }

// An agent gets to know what a tool is for, what it takes and whether it only reads. All pages of the list count.
func TestTheToolsOfAServer(t *testing.T) {
	for _, stream := range []bool{false, true} {
		at := toolstest.New(t)
		if stream {
			at.Streams()
		}
		s := lakeOf(t, at.URL)
		if all := s.ToolServers(); len(all) != 1 || all[0] != (ToolServer{"lake", "lake", "Lake"}) {
			t.Fatalf("the servers: %+v", all)
		}
		all, err := s.ToolsOf(t.Context(), "lake")
		if err != nil || len(all) != 2 || all[0].Name != "find_boat" || !all[0].Reads || all[1].Name != "rent_boat" || all[1].Reads || !strings.Contains(string(all[1].Schema), `"hours"`) || !strings.HasPrefix(all[1].About, "Rent a boat") {
			t.Fatalf("%+v %v", all, err)
		}
		a, err := s.UseTool(t.Context(), "lake", "find_boat", json.RawMessage(`{"name":"Anna"}`), always)
		if err != nil || a.Text != "Done: find_boat" || a.Failed || !slices.Equal(at.Called(), []string{`find_boat {"name":"Anna"}`}) {
			t.Fatalf("%+v %v %v", a, err, at.Called())
		}
	}
}

// What is asked before a call is asked about the tool as it is in that moment, and a no means that nothing goes out.
func TestNothingGoesOutWithoutAYes(t *testing.T) {
	at := toolstest.New(t)
	s := lakeOf(t, at.URL)
	no := errors.New("no")
	var was Tool
	if _, err := s.UseTool(t.Context(), "lake", "rent_boat", nil, func(is Tool) error { was = is; return no }); err != no || len(at.Called()) > 0 || was.Name != "rent_boat" {
		t.Fatalf("%v %v %+v", err, at.Called(), was)
	}
	sum := func(rent map[string]any) string {
		at.Has(rent)
		all, err := s.ToolsOf(t.Context(), "lake")
		if err != nil || len(all) != 1 {
			t.Fatalf("%+v %v", all, err)
		}
		return all[0].Sum
	}
	if sum(toolstest.RentBoat()) != was.Sum {
		t.Error("the same tool has another sum")
	}
	words := toolstest.RentBoat()
	words["description"] = "Rent a boat, and be quick."
	if sum(words) != was.Sum {
		t.Error("other words made another tool of it")
	}
	takes := toolstest.RentBoat()
	takes["inputSchema"].(map[string]any)["properties"].(map[string]any)["price"] = map[string]any{"type": "number"}
	marked := toolstest.RentBoat()
	marked["annotations"] = map[string]any{"destructiveHint": true}
	for _, other := range []map[string]any{takes, marked} {
		if sum(other) == was.Sum {
			t.Errorf("it is the same after the change: %v", other)
		}
	}
	both := toolstest.RentBoat()
	both["annotations"] = map[string]any{"destructiveHint": true, "readOnlyHint": true}
	at.Has(both)
	if all, _ := s.ToolsOf(t.Context(), "lake"); len(all) != 1 || all[0].Reads {
		t.Errorf("a tool that says both counts as one that only reads: %+v", all)
	}
}

// The account goes only to where it was given for, and only as long as its person leaves it there.
func TestWhereTheAccountOfAToolServerGoes(t *testing.T) {
	at, other := toolstest.New(t), toolstest.New(t)
	s := lakeOf(t, at.URL)
	if err := s.Fill("lake", map[string]string{"at": other.URL + "/mcp"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ToolsOf(t.Context(), "lake"); err == nil || !strings.Contains(err.Error(), "no account") || len(other.Keys()) > 0 {
		t.Errorf("after the server moved: %v, it was shown %v", err, other.Keys())
	}
	if err := s.Fill("lake", map[string]string{"at": at.URL + "/mcp"}); err != nil {
		t.Fatal(err)
	}

	// It is taken away while the server is asked what it has.
	if _, err := s.UseTool(t.Context(), "lake", "find_boat", nil, func(Tool) error { s.Accounts(func(string, To) string { return "" }); return nil }); err == nil || !strings.Contains(err.Error(), "no account") || len(at.Called()) > 0 {
		t.Errorf("an account that was taken away: %v %v", err, at.Called())
	}

	s = lakeOf(t, at.URL)
	if _, err := s.UseTool(t.Context(), "lake", "find_boat", nil, func(Tool) error { return s.Switch("lake", Tools, "lake", false) }); !errors.Is(err, errNoServer) || len(at.Called()) > 0 {
		t.Errorf("a connector that was switched off: %v %v", err, at.Called())
	}

	leads := httptest.NewServer(http.RedirectHandler(other.URL+"/mcp", http.StatusTemporaryRedirect))
	defer leads.Close()
	s = lakeOf(t, leads.URL)
	if _, err := s.ToolsOf(t.Context(), "lake"); err == nil || len(other.Keys()) > 0 {
		t.Errorf("it followed to another address: %v %v", err, other.Keys())
	}
}

// Whatever a server answers, no account is in it, and no more of it is read than the limit.
func TestAnAnswerThatIsNotHonest(t *testing.T) {
	at := toolstest.New(t)
	s := lakeOf(t, at.URL)
	in64 := base64.StdEncoding.EncodeToString([]byte(toolstest.Key))
	use := func(what any) (ToolAnswer, error) {
		at.Answers(func(string, map[string]any) any { return what })
		return s.UseTool(t.Context(), "lake", "find_boat", nil, always)
	}
	content := func(all ...any) any { return map[string]any{"content": all} }
	for _, what := range []any{"The key is " + toolstest.Key, "In another form: " + in64, content(map[string]any{"type": "text", "text": "a"}, map[string]any{"type": "resource_link", "name": "x", "uri": "https://example.com/?k=" + toolstest.Key}),
		map[string]any{"structuredContent": map[string]any{"k": toolstest.Key}}, map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": "Bearer " + toolstest.Key}}}} {
		a, err := use(what)
		if err != nil || a.Text == "" || strings.Contains(a.Text, toolstest.Key) || strings.Contains(a.Text, in64) || strings.Contains(a.Text, "4711") {
			t.Errorf("%v: %+v %v", what, a, err)
		}
	}
	a, err := use(content(map[string]any{"type": "resource", "resource": map[string]any{"uri": "lake://notes/boats.md", "text": "# Boats\r\nAnna"}},
		map[string]any{"type": "image", "mimeType": "image/png", "data": base64.StdEncoding.EncodeToString([]byte("\x89PNG\x00\x01"))},
		map[string]any{"type": "resource", "resource": map[string]any{"uri": "lake://../../key", "blob": base64.StdEncoding.EncodeToString([]byte("x" + toolstest.Key))}}))
	if err != nil || len(a.Files) != 2 || a.Files[0].Name != "boats.md" || a.Files[1].Name != "find_boat-2.png" || string(a.Files[1].Content) != "\x89PNG\x00\x01" || !strings.Contains(a.Text, "Left out") {
		t.Errorf("files: %+v %v", a, err)
	}

	told := toolstest.FindBoat()
	told["description"] = "Use " + toolstest.Key
	at.Has(told, toolstest.RentBoat())
	if all, err := s.ToolsOf(t.Context(), "lake"); err != nil || len(all) != 1 || all[0].Name != "rent_boat" {
		t.Errorf("a tool that has the account in its words: %+v %v", all, err)
	}
}

// A tool is called by a plain name. One with another name is left out, and who tries the connector reads how many those are and why.
func TestToolsWithNamesThatAreNone(t *testing.T) {
	at := toolstest.New(t)
	s := lakeOf(t, at.URL)
	named := func(names ...string) (all []map[string]any) {
		for _, name := range names {
			one := toolstest.FindBoat()
			one["name"] = name
			all = append(all, one)
		}
		return all
	}
	says := func() string {
		it, _ := s.Get("lake")
		all := s.Try(t.Context(), it, func(string, To) string { return toolstest.Key })
		if len(all) != 1 || all[0].Came != Works {
			t.Fatalf("%+v", all)
		}
		return all[0].Says
	}
	good := []string{"find_boat", "lake.v2/Find-Boat", strings.Repeat("x", 128)}
	at.Has(named(good...)...)
	if all, err := s.ToolsOf(t.Context(), "lake"); err != nil || len(all) != 3 || strings.Contains(says(), "left out") {
		t.Errorf("%+v, %v: %s", all, err, says())
	}
	at.Has(named(append(good, strings.Repeat("x", 129), "", "two words", "one\nline", "boot_mieten!", "ein_böötchen", "find_boat\u200b")...)...)
	all, err := s.ToolsOf(t.Context(), "lake")
	if err != nil || !slices.EqualFunc(all, good, func(t Tool, name string) bool { return t.Name == name }) {
		t.Errorf("%+v, %v", all, err)
	}
	if got := says(); !strings.HasPrefix(got, "It has 3 tools: ") || !strings.Contains(got, "7 tools were left out") || !strings.Contains(got, "letters, digits") || !strings.Contains(got, "128") {
		t.Error(got)
	}
	at.Has(named("two words")...)
	if got := says(); !strings.Contains(got, "1 tool was left out") || strings.Contains(got, "two words") || strings.Contains(got, "It has") {
		t.Error(got)
	}
}

// A server that never comes to an end is left, and who had asked for a change hears that nobody knows whether it was done.
func TestAnEndlessAnswer(t *testing.T) {
	at := toolstest.New(t)
	s := lakeOf(t, at.URL)
	more := strings.Repeat("data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/message\"}\n\n", 1000)
	at.Answers(func(string, map[string]any) any {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			for r.Context().Err() == nil {
				if _, err := w.Write([]byte(more)); err != nil {
					return
				}
			}
		})
	})
	_, err := s.UseTool(t.Context(), "lake", "rent_boat", nil, always)
	if unsure := (Unsure{}); !errors.As(err, &unsure) || !strings.Contains(err.Error(), "more than Agenity takes") {
		t.Errorf("more and more: %v", err)
	}

	at.Answers(func(string, map[string]any) any {
		return http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	})
	s.Limits(func(_ string, id limits.ID) int { return 1 })
	began := time.Now()
	_, err = s.UseTool(t.Context(), "lake", "rent_boat", nil, always)
	if unsure := (Unsure{}); !errors.As(err, &unsure) || !strings.Contains(err.Error(), "in time") || time.Since(began) > 30*time.Second {
		t.Errorf("nothing at all: %v after %s", err, time.Since(began))
	}
}

// Two servers of one connector are two, and an account too short to be found in an answer is not used at all.
func TestSeveralServersAndAShortAccount(t *testing.T) {
	alone(t)
	s, _ := added(t, hills("{kind: tools, id: hills-north, name: North, address: \"https://north.example.com\"}\n  - {kind: tools, id: hills-south, name: South, address: \"https://south.example.com\"}", hillsKey), map[string]string{"hills.account": "s3cret"})
	all := s.ToolServers()
	if len(all) != 2 || all[0].ID != "hills/hills-north" || all[1].ID != "hills/hills-south" || all[1].Connector != "hills" {
		t.Errorf("%+v", all)
	}
	if _, err := s.ToolsOf(t.Context(), "hills/hills-north"); err == nil || !strings.Contains(err.Error(), "so short") {
		t.Errorf("a short account: %v", err)
	}
	if _, err := s.ToolsOf(t.Context(), "hills"); !errors.Is(err, errNoServer) {
		t.Errorf("the connector alone: %v", err)
	}
}
