package runtimehttp

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

// employs starts an agent for this person, as their page does. Ada is "", the first one.
func (h *twoPeople) employs(person, name, team, role string) {
	h.t.Helper()
	if person != "" && person != h.graceID {
		h.t.Fatal("employs takes the person, not what they signed in with: that changes while a test runs")
	}
	h.starts(person, team, name, map[string]any{"roles": []string{role}})
	if !h.apart { // otherwise starts has done it
		h.itsOwn(name)
	}
}

func (h *twoPeople) caller(name string) runtime.Caller {
	h.t.Helper()
	_, info := h.rt.Get(name)
	if info == nil {
		h.t.Fatalf("there is no %s", name)
	}
	return runtime.Caller{ID: info.AgentID, Name: name}
}

// reads lets an agent read all that was written to it, as it does before it answers, and gives what it read with it.
func (h *twoPeople) reads(name string) (all string) {
	h.t.Helper()
	_, unread := h.rt.WorksForTest(name)
	for _, id := range unread {
		said, refused := h.call(name, "get_task", map[string]any{"taskID": id})
		if refused {
			h.t.Fatalf("%s cannot read %s: %s", name, id, said)
		}
		all += said + h.card
	}
	return all
}

func (h *twoPeople) mineOf(token string) (texts []string, shared []string) {
	h.t.Helper()
	var got struct {
		Things []aThing
		Shared []string
	}
	answer(h.t, h.person, token, "GET", "/api/v1/mine", "", 200, &got)
	for _, t := range got.Things {
		texts = append(texts, t.Text)
	}
	slices.Sort(texts)
	return texts, got.Shared
}

// What somebody says to an agent is noted as theirs, whoever the agent works for. Nobody else finds it on any way, and only
// the agents know it that work for them alone.
func TestWhatIsNotedIsTheirsWhoSaidIt(t *testing.T) {
	for _, how := range []string{"link", "company"} {
		t.Run(how, func(t *testing.T) {
			h := theTwo(t, how)
			h.apart = true // until Ada lets Grace in
			h.can.Store(true)
			h.gives()
			h.employs("", "ann", "shop", "tech-lead")
			h.employs("", "bob", "shop", "backend-developer")
			h.employs(h.graceID, "cat", "bakery", "tech-lead")
			h.employs("", "eli", "cafe", "tech-lead")
			const adas, graces = "Amounts without cents in all my projects, please.", "No sugar in all my projects!"
			notes := func(agent, quote, want string) {
				t.Helper()
				got, err := h.rt.Remember(h.caller(agent), quote)
				if got.Text != want || (err == nil) != (want != "") {
					t.Errorf("%s notes %q as %q, %v", agent, quote, got.Text, err)
				}
			}
			cards := func(when string, want map[string]string) {
				t.Helper()
				for name, words := range want {
					card := h.rt.CardFor(h.caller(name))
					if words == "" && card != "" || !strings.Contains(card, words) {
						t.Errorf("%s: %s reads %q, want %q", when, name, card, words)
					}
				}
			}
			h.writes(h.ada(), "ann", adas)
			h.reads("ann")
			notes("ann", adas, adas)
			h.writes(h.grace(), "cat", graces)
			h.reads("cat")
			notes("cat", graces, graces)
			cards("each with their own", map[string]string{"ann": "without cents", "bob": "without cents", "eli": "without cents", "cat": "No sugar"})
			for token, want := range map[string]string{h.ada(): adas, h.grace(): graces} {
				if got, shared := h.mineOf(token); !slices.Equal(got, []string{want}) || len(shared) > 0 {
					t.Errorf("under Mine stand %q, shared are %q", got, shared)
				}
			}

			h.lets("shop", h.graceID, rights.Orders)
			// Grace, on every way: under the message, by a search, by its address, to change, to forget, to take along.
			all, err := h.rt.Own().All("")
			if err != nil || len(all) != 1 {
				t.Fatalf("%+v, %v", all, err)
			}
			id := all[0].ID
			under := func(token string) (n int) {
				var got struct{ Messages []chatRow }
				answer(t, h.person, token, "GET", "/api/v1/chats/ann/messages", "", 200, &got)
				for _, m := range got.Messages {
					n += len(m.Noted)
				}
				return n
			}
			if a, g := under(h.ada()), under(h.grace()); a != 1 || g != 0 {
				t.Errorf("under the message of Ada stand %d for her and %d for Grace", a, g)
			}
			found := answer(t, h.person, h.grace(), "GET", "/api/v1/mine/search?q="+url.QueryEscape("cents"), "", 200, nil).Body.String()
			never := answer(t, h.person, h.grace(), "GET", "/api/v1/mine/search?q="+url.QueryEscape("zqxxx"), "", 200, nil).Body.String()
			if strings.ReplaceAll(found, "cents", "zqxxx") != never {
				t.Errorf("a search of Grace knows more than nothing: %s and %s", found, never)
			}
			answer(t, h.person, h.grace(), "GET", "/api/v1/mine/open?id="+url.QueryEscape("own:"+id), "", 404, nil)
			answer(t, h.person, h.grace(), "PATCH", "/api/v1/mine/"+id, `{"text":"With cents."}`, 404, nil)
			answer(t, h.person, h.grace(), "DELETE", "/api/v1/mine/"+id, "", 404, nil)
			answer(t, h.person, h.grace(), "DELETE", "/api/v1/mine?sure=all", "", 200, nil)
			if got, _ := h.mineOf(h.ada()); !slices.Equal(got, []string{adas}) {
				t.Errorf("Grace has forgotten all of hers, and Ada has %q", got)
			}
			answer(t, h.person, h.grace(), "PUT", "/api/v1/mine/off-the-record", `{"off":true}`, 200, nil)
			h.writes(h.grace(), "cat", "No salt in all my projects.")
			h.writes(h.ada(), "ann", "No garlic in all my projects.")
			if with := h.reads("cat"); !strings.Contains(with, "taken back all") {
				t.Errorf("Grace has forgotten all, and cat reads %q", with)
			}
			if with := h.reads("ann"); !strings.Contains(with, "Somebody else takes part") {
				t.Errorf("Grace was let into the shop, and ann reads %q", with)
			}
			notes("cat", "No salt in all my projects.", "")
			notes("ann", "No garlic in all my projects.", "No garlic in all my projects.")
			answer(t, h.person, h.grace(), "PUT", "/api/v1/mine/off-the-record", `{"off":false}`, 200, nil)
			cards("after that", map[string]string{"cat": "", "eli": "No garlic", "ann": ""})

			// Grace is in the cafe too: both read that project, so nothing of Ada alone goes on there.
			h.lets("cafe", h.graceID, rights.Orders)
			h.writes(h.grace(), "eli", "Olives in all my projects. Tea at five.")
			if with := h.reads("eli"); !strings.Contains(with, "Somebody else takes part") || strings.Contains(with, "garlic") {
				t.Errorf("Grace takes part in the cafe, and eli reads %q", with)
			}
			cards("Grace takes part in the cafe", map[string]string{"eli": "", "ann": "", "cat": ""})
			notes("eli", "Olives in all my projects.", "Olives in all my projects.")
			// It would hold for all who take part.
			if got, err := h.rt.Remember(h.caller("eli"), "Tea at five."); err == nil || !strings.Contains(err.Error(), "several people take part") {
				t.Errorf("eli notes a rule for the cafe as %q, %v", got.Text, err)
			}
			answer(t, h.person, h.grace(), "PUT", "/api/v1/mine/off-the-record", `{"off":true}`, 200, nil)
			h.writes(h.grace(), "eli", "No pepper in all my projects.")
			h.reads("eli")
			notes("eli", "No pepper in all my projects.", "") // she said it off the record, and Ada, for whom eli works, says nothing
			answer(t, h.person, h.grace(), "PUT", "/api/v1/mine/off-the-record", `{"off":false}`, 200, nil)
			if said, refused := h.call("eli", "search", map[string]any{"query": "garlic", "where": "person"}); !refused || strings.Contains(said, "garlic") {
				t.Errorf("an agent in a project of several finds %s", said)
			}
			if got, shared := h.mineOf(h.ada()); len(got) != 2 || !slices.Equal(shared, []string{"cafe", "shop"}) {
				t.Errorf("Ada has %q, and shares %q", got, shared)
			}
			if got, shared := h.mineOf(h.grace()); !slices.Equal(got, []string{"Olives in all my projects."}) || len(shared) > 0 {
				t.Errorf("Grace has %q, and shares %q", got, shared)
			}
			h.employs(h.graceID, "dora", "shop", "qa-engineer")
			cards("dora works in the shop", map[string]string{"dora": "", "ann": "", "bob": "Somebody else takes part", "cat": "Olives"})

			// Agenity itself knows of each one what is theirs, and of nobody when an agent writes to it.
			itself := runtime.Caller{Name: runtime.Itself}
			as := func(text, want, not string) {
				t.Helper()
				h.hears(text)
				_, info := h.rt.Get(runtime.Itself)
				itself.ID = info.AgentID
				if card := h.rt.CardFor(itself); !strings.Contains(card, want) || strings.Contains(card, not) || want == "" && card != "" {
					t.Errorf("Agenity reads, after %q: %q", text, card)
				}
				h.ends("Good.")
			}
			h.writes(h.ada(), runtime.Itself, "one of Ada")
			as("one of Ada", "No garlic", "Olives")
			h.writes(h.grace(), runtime.Itself, "one of Grace")
			as("one of Grace", "Olives", "garlic")
			h.aboveAll.writes("ann", runtime.Itself, "one of ann")
			as("one of ann", "", "garlic")

			// Somebody who is out: no agent goes by what they have said, and it is there when they come back.
			answer(t, h.person, h.ada(), "DELETE", "/api/v1/people/"+h.graceID, `{"owners":{"bakery":"`+h.adaID()+`"}}`, 200, nil) // she alone owns the bakery
			if _, err := h.rt.WorksFor(h.caller("cat")); err == nil {
				t.Error("an agent goes on with what somebody wanted who is out")
			}
			if hers, err := h.rt.Own().All(h.graceID); len(hers) != 1 || err != nil {
				t.Errorf("what Grace had is %+v, %v", hers, err)
			}
			if _, shared := h.mineOf(h.ada()); len(shared) > 0 {
				t.Errorf("with nobody else here Ada shares %q", shared)
			}
		})
	}
}
