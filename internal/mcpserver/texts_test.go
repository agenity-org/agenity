package mcpserver

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/catalog"
	"github.com/agenity-org/agenity/internal/prompts"
	"github.com/agenity-org/agenity/internal/roles"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/skills"
	"github.com/agenity-org/agenity/internal/templateregistry"
)

// No text sends an agent to a tool that its role does not have. A tool that a text
// names has to be in the table for that role, or the text is wrong.
func TestNoTextNamesAToolThatItsReaderLacks(t *testing.T) {
	var bare []string // names that are no ordinary word
	for tool := range rights {
		if strings.Contains(tool, "_") {
			bare = append(bare, tool)
		}
	}
	mention := regexp.MustCompile(`(?:agenity|chepherd)[._]([a-z]+(?:_[a-z]+)*)|\b(` + strings.Join(bare, "|") + `)\b`)
	seen := 0
	reads := func(where string, role runtime.Role, text string) {
		t.Helper()
		for _, m := range mention.FindAllStringSubmatch(text, -1) {
			tool := m[1] + m[2]
			right, is := rights[tool]
			if !is {
				continue // TestAgentTextsNameOnlyRealTools looks for these
			}
			seen++
			if right.person || right.only != nil && !slices.Contains(right.only, runtime.KindOf(role)) {
				t.Errorf("%s: a %s reads of %s and may not use it", where, role, tool)
			}
		}
	}
	root := filepath.Join("..", "..")
	file := func(role runtime.Role, name string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		reads(name, role, string(b))
	}

	// Everybody gets the briefing and the messages about others.
	for _, name := range []string{"agent_briefing.go", "shared_home.go", "team_events.go", "a2a_deliverer.go", "a2a_reknock.go", "agent_card.go", "peer_status.go", "knock/knock.go"} {
		file(runtime.RoleWorker, filepath.Join("internal/runtime", name))
	}
	// These are for shepherds.
	file(runtime.RoleShepherd, "internal/runtime/bootstrap.go")
	file(runtime.RoleShepherd, "cmd/run.go")
	reads("the prompt of a shepherd", runtime.RoleShepherd, prompts.ScrumMaster)
	reads("the prompt of the others", runtime.RoleWorker, prompts.Worker)

	teams, err := catalog.LoadAll(filepath.Join(root, "catalog"))
	if err != nil || len(teams) < 8 {
		t.Fatalf("%d templates, %v", len(teams), err)
	}
	for _, team := range teams {
		for _, m := range team.Members {
			reads(team.Name+": "+m.Name, runtime.Role(m.Role), m.Prompt+m.BriefOverride)
		}
	}

	// The wizard: a role with its skills, as they are usual for it and in each template.
	allRoles, err := roles.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	allSkills, err := skills.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	templates, err := templateregistry.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	with := func(where, role string, has []string) {
		t.Helper()
		for _, id := range has {
			skill, err := allSkills.Get(id)
			if err != nil || skill == nil {
				t.Fatalf("%s: no skill %q: %v", where, id, err)
			}
			reads(where+" with the skill "+id, runtime.Role(role), strings.Join(append(skill.DefaultTools, skill.PromptOverride), "\n"))
		}
	}
	list, err := allRoles.List()
	if err != nil || len(list) < 12 {
		t.Fatalf("%d roles, %v", len(list), err)
	}
	for _, role := range list {
		reads("the role "+role.ID, runtime.Role(role.ID), role.PrimaryPrompt)
		with("the role "+role.ID, role.ID, role.DefaultSkills)
	}
	shapes, err := templates.List(templateregistry.ListOpts{})
	if err != nil || len(shapes) < 9 {
		t.Fatalf("%d shapes, %v", len(shapes), err)
	}
	for _, shape := range shapes {
		for _, slot := range shape.Slots {
			with(shape.ID+": "+slot.Label, slot.RoleID, slot.OwnedSkills)
		}
	}
	if seen < 100 {
		t.Errorf("only %d tools are named, so something was not read", seen)
	}
}

// A call has to arrive within a time, from an agent and from a stranger, who gets an
// answer all the same.
func TestACallThatDoesNotArrive(t *testing.T) {
	rt := newRuntime(t)
	s := New(rt)
	s.bodyTime = 200 * time.Millisecond
	base := serve(t, s)
	credential := start(t, rt, "alice", runtime.RoleWorker)
	for _, way := range []string{"/mcp", "/mcp/rpc"} {
		began := time.Now()
		_, answer := halfCall(t, base+way, credential, "{}")
		if resp, err := http.ReadResponse(answer, nil); err != nil || resp.StatusCode != http.StatusRequestTimeout {
			t.Errorf("%s: %+v, %v", way, resp, err)
		}
		if took := time.Since(began); took > 10*time.Second {
			t.Errorf("%s: after %s", way, took)
		}

		c, err := net.Dial("tcp", strings.TrimPrefix(base, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(20 * time.Second))
		if _, err := c.Write([]byte("POST " + way + " HTTP/1.1\r\nHost: x\r\nContent-Length: 9\r\n\r\n{")); err != nil {
			t.Fatal(err)
		}
		b := make([]byte, 64)
		n, err := c.Read(b)
		if err != nil || !strings.Contains(string(b[:n]), " 401 ") {
			t.Errorf("%s: a stranger gets %q, %v", way, b[:n], err)
		}
	}
	// What arrives in time is answered as before.
	if got, err := overPOST(base+"/mcp", credential, "")("list", nil); err != nil || got.IsError {
		t.Errorf("%+v, %v", got, err)
	}

	// The same on a connection that stays open: it ends when a call does not arrive, and
	// not when there is none.
	ws := strings.Replace(base, "http://", "ws://", 1) + "/mcp/ws"
	call := overWS(t, ws, credential, "")
	for range 3 {
		if got, err := call("list", nil); err != nil || got.IsError {
			t.Fatalf("%+v, %v", got, err)
		}
		time.Sleep(2 * s.bodyTime)
	}
	c, _, err := websocket.DefaultDialer.Dial(ws+"?token="+credential, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	head := []byte{0x81, 0x80 | 100, 0, 0, 0, 0, '{'} // a text of 100 bytes, and the first of them
	if _, err := c.NetConn().Write(head); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	_ = c.SetReadDeadline(began.Add(20 * time.Second))
	if _, b, err := c.ReadMessage(); err == nil || time.Since(began) > 10*time.Second {
		t.Errorf("the connection is still there after %s: %s, %v", time.Since(began), b, err)
	}
}
