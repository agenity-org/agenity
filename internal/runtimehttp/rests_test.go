package runtimehttp

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// paysByUse gives the household agents whose calls cost money, on a source that may cost $3 a day.
func (h *talkers) paysByUse() (starts func(name, team string, most float64), calls func(name string, usd float64) error) {
	h.t.Helper()
	dir := h.t.TempDir()
	for name, text := range map[string]string{
		"coder.yaml": "version: agenity.org/v1\nkind: program\nid: coder\nname: Coder\nadapter: opencode\nspeaks: [openai-chat]\nany_source: true\ncommand: {binary: /bin/cat}\nmodel: {env: CODER_MODEL}\n",
		"key":        "k",
		"house.yaml": "version: agenity.org/v1\nkind: provider\nid: house\nname: Open models\naccount: house-api\nenv: HOUSE_KEY\noffers: {openai-chat: \"https://models.example.com/v1\"}\nkey_file: " + filepath.Join(dir, "key") + "\nusd_per_day: 3\nmodels: [{id: big, price: {in: 1, out: 1}}]\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			h.t.Fatal(err)
		}
	}
	h.t.Setenv("CHEPHERD_REGISTER_DIR", dir) // the daemon runs already: it finds all of it at once
	ids := map[string]string{}
	starts = func(name, team string, most float64) {
		h.t.Helper()
		info, _, err := h.rt.Spawn(runtime.SpawnSpec{Name: name, AgentSlug: "coder", Team: team, Cwd: filepath.Join(h.repos, "a"), StatSheet: runtime.AgentStatSheet{ModelTier: "house/big", TokenBudgetUSD: most}})
		if err != nil {
			h.t.Fatal(err)
		}
		ids[name] = info.AgentID
	}
	calls = func(name string, usd float64) error {
		h.t.Helper()
		call, err := h.rt.ModelFor(runtime.Caller{ID: ids[name], Name: name}, "house")
		if err == nil {
			h.rt.CountModel(call, runtime.Spent{Out: int64(usd * 1e6)})
		}
		return err
	}
	return starts, calls
}

// listed is an agent as every page gets it.
func (h *talkers) listed(name string) (one struct {
	Halt *runtime.Halt
	Rest *alone
}) {
	h.t.Helper()
	for _, s := range h.person.listSessionsMerged(h.t.Context()) {
		if s["name"] == name {
			text, _ := json.Marshal(s)
			if err := json.Unmarshal(text, &one); err != nil {
				h.t.Fatal(err)
			}
		}
	}
	return one
}

// The day of a source is used up while the screen of its agent moves, because its program prints the refusal. Home, the list
// of the agents and Agenity itself say the same about it, and nothing about the other project, whose agent has a source
// of its own.
func TestOnlyOneProjectRests(t *testing.T) {
	h := newTalkers(t)
	starts, calls := h.paysByUse()
	starts("ada", "shop", 0)
	h.asked("bob", "blog", "tech-lead")
	h.person.steps = func() map[string]bool { return map[string]bool{"ada": true, "bob": true} }

	if err := calls("ada", 2); err != nil {
		t.Fatal(err)
	}
	if got := h.home(h.firstPage(), "?project=shop"); got.AtWork != 1 || len(got.Rest) != 0 || got.AllRest {
		t.Errorf("with a dollar left: %d at work, %+v", got.AtWork, got.Rest)
	}
	if err := calls("ada", 1); err != nil {
		t.Fatal(err)
	}
	shop, blog, all := h.home(h.firstPage(), "?project=shop"), h.home(h.firstPage(), "?project=blog"), h.home(h.firstPage(), "")
	if len(shop.Rest) != 1 || !shop.AllRest || shop.AtWork != 0 || !strings.Contains(shop.Says, "its agent rests until ") {
		t.Fatalf("the shop: %q, %d at work, %+v", shop.Says, shop.AtWork, shop.Rest)
	}
	is := shop.Rest[0]
	next := time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	if is.Who != "ada" || is.Team != "shop" || is.Why != isResting || is.Halt != runtime.HaltDay || is.Of != "Open models" || is.Most != 3 || is.Until == nil || !is.Until.Equal(next) {
		t.Errorf("it rests: %+v", is)
	}
	if len(blog.Rest) != 0 || blog.AllRest || blog.AtWork != 1 {
		t.Errorf("the blog: %d at work, %+v", blog.AtWork, blog.Rest)
	}
	if all.AtWork != 1 || len(all.Rest) != 1 || all.AllRest {
		t.Errorf("all projects: %d at work, %+v", all.AtWork, all.Rest)
	}
	for _, p := range all.Projects {
		if p.AllRest != (p.Name == "shop") {
			t.Errorf("%s rests: %v", p.Name, p.AllRest)
		}
	}
	if one := h.listed("ada"); one.Rest == nil || one.Rest.Why != is.Why || one.Rest.Halt != is.Halt || one.Rest.Of != is.Of || !one.Rest.Until.Equal(*is.Until) {
		t.Errorf("the list says %+v", one.Rest)
	}
	if one := h.listed("bob"); one.Rest != nil || one.Halt != nil {
		t.Errorf("bob rests: %+v", one)
	}
	if text, _ := json.Marshal(h.person.itsProjects(h.person.inNameOf(t.Context(), ""), itsLook{reports: 3, report: 100, goal: 100, when: ago})); !strings.Contains(string(text), "all that Open models may cost in a day is used up. It goes on by itself then: ") {
		t.Errorf("Agenity itself knows %s", text)
	}
	if h.person.isBusy("ada") {
		t.Error("a question to it gets an answer at once, as if it were at work")
	}
}

// A message to an agent that has used its money is kept, and rings nobody. A person gives it more, and all of it is over
// without a second step: nothing says any more that it rests, and the agent has the message.
func TestMoreMoneyEndsTheRest(t *testing.T) {
	h := newTalkers(t)
	starts, calls := h.paysByUse()
	starts("ada", "shop", 1)
	if err := calls("ada", 1); err != nil {
		t.Fatal(err)
	}
	if calls("ada", 1) == nil {
		t.Fatal("the gate passes a call on")
	}
	got := h.home(h.firstPage(), "?project=shop")
	if len(got.Rest) != 1 || got.Rest[0].Why != isHalted || got.Rest[0].Halt != runtime.HaltMoney || got.Rest[0].Of != "ada" || got.Rest[0].Until != nil || !strings.HasSuffix(got.Says, "its agent rests.") {
		t.Fatalf("%q, %+v", got.Says, got.Rest)
	}
	chats := http.NewServeMux()
	h.person.chatRoutes(chats)
	rec := h.ask(chats.ServeHTTP, http.MethodPost, "/api/v1/chats/ada/messages", map[string]any{"body": "How far are you?"})
	var said struct {
		ID     string
		Missed bool
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &said); err != nil || rec.Code != http.StatusCreated || said.Missed {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if all := h.rt.Unread("ada"); len(all) != 1 {
		t.Errorf("it has not read %q", all)
	}
	for _, c := range h.person.chatList(t.Context()) {
		if c.Unread != 0 || c.State == "works" {
			t.Errorf("the chats say %+v", c)
		}
	}
	info := func() *runtime.SessionInfo { _, is := h.rt.Get("ada"); return is }
	rec = h.ask(func(w http.ResponseWriter, r *http.Request) { h.person.giveMoney(w, r, info()) }, http.MethodPost, "/api/v1/sessions/ada/money", map[string]any{"usd": 5})
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if got := h.home(h.firstPage(), "?project=shop"); len(got.Rest) != 0 || got.AllRest || strings.Contains(got.Says, "rest") {
		t.Errorf("%q, %+v", got.Says, got.Rest)
	}
	if one := h.listed("ada"); one.Rest != nil || one.Halt != nil {
		t.Errorf("the list says %+v", one)
	}
	if err := calls("ada", 1); err != nil {
		t.Errorf("the gate says %v", err)
	}
	if len(h.rt.Unread("ada")) == 0 {
		t.Error("the message is gone before the agent has read it")
	}
}
