package runtimehttp

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/auth/issuertest"
	"github.com/agenity-org/agenity/internal/rights"
)

// What holds later on: what was made or opened before counts only as far as its person could make or open it now (docs/adr/0076).

// madeLink is the answer to whoever has noted somebody or made a link for them.
type madeLink struct{ ID, Code string }

// comesBy lets somebody in with a link.
func (h *twoPeople) comesBy(code, name string) (token string, status int) {
	h.t.Helper()
	body, _ := json.Marshal(map[string]string{"code": code, "name": name})
	w := answer(h.t, h.person, "", "POST", "/api/v1/people/come-in", string(body), 0, nil)
	var is struct{ Token string }
	_ = json.Unmarshal(w.Body.Bytes(), &is)
	return is.Token, w.Code
}

// keeps lets somebody change the users, and nothing else.
func (h *twoPeople) keeps(person string) (grant string) {
	h.t.Helper()
	grant, _ = h.give(h.ada(), map[string]any{"kind": "person", "who": person, "role": h.role(h.ada(), "Keeps the users", "users.change"), "scope": "all"}, 200)
	return grant
}

// notes makes a user who has nothing yet, and their link.
func (h *twoPeople) notes(token, name string) (is madeLink) {
	h.t.Helper()
	h.sends(token, "POST", "/api/v1/people", map[string]any{"name": name, "grants": []any{}}, 201, &is)
	if is.ID == "" || is.Code == "" {
		h.t.Fatalf("there is no link for %s: %+v", name, is)
	}
	return is
}

// hearsOf is what somebody hears who asks for the words of a project and for who is in it.
func (h *twoPeople) hearsOf(token, project string) (words, people int) {
	h.t.Helper()
	return answer(h.t, h.person, token, "GET", "/api/v1/teams/"+project+"/messages", "", 0, nil).Code,
		answer(h.t, h.person, token, "GET", "/api/v1/teams/"+project+"/people", "", 0, nil).Code
}

// linkOf is how the link for somebody looks to who asks.
func (h *twoPeople) linkOf(token, person string) (there, stale bool) {
	h.t.Helper()
	var is struct {
		Links []struct {
			For   string
			Stale bool
		}
	}
	answer(h.t, h.person, token, "GET", "/api/v1/people", "", 200, &is)
	for _, l := range is.Links {
		if l.For == person {
			there, stale = true, l.Stale
		}
	}
	return there, stale
}

// ─── links ───────────────────────────────────────────────────────

// Grace may change the users and is not in the shop. Whoever she has noted gets the shop from Ada: then her link lets nobody in, and one of
// Ada does.
func TestALinkWhoseUserHasMoreThanItsMakerCouldGive(t *testing.T) {
	for name, gives := range map[string]func(h *twoPeople, paul string){
		"a role": func(h *twoPeople, paul string) { h.give(h.ada(), inShop(paul, "owns"), 200) },
		"a group with a role": func(h *twoPeople, paul string) {
			team := h.group(h.ada(), "Design")
			h.give(h.ada(), map[string]any{"kind": "group", "who": team, "role": "orders", "scope": "project", "project": "shop"}, 200)
			h.sends(h.ada(), "PATCH", accessAt+"/groups/"+team, map[string]any{"in": []string{paul}}, 200, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := ownProjects(t, "link")
			h.keeps(h.graceID)
			paul, tom := h.notes(h.grace(), "Paul"), h.notes(h.grace(), "Tom")
			for _, token := range []string{h.ada(), h.grace()} {
				if there, stale := h.linkOf(token, paul.ID); !there || stale {
					t.Errorf("before: there %v, stale %v", there, stale)
				}
			}
			gives(h, paul.ID)
			for _, token := range []string{h.ada(), h.grace()} {
				if there, stale := h.linkOf(token, paul.ID); !there || !stale {
					t.Errorf("after: there %v, stale %v", there, stale)
				}
			}
			h.sends(h.grace(), "POST", "/api/v1/people/links", map[string]any{"for": paul.ID}, 403, nil)
			if _, code := h.comesBy(paul.Code, ""); code != http.StatusGone {
				t.Errorf("with the link of Grace somebody hears %d", code)
			}
			if there, _ := h.linkOf(h.ada(), paul.ID); there {
				t.Error("the link is still there")
			}
			var of madeLink
			h.sends(h.ada(), "POST", "/api/v1/people/links", map[string]any{"for": paul.ID}, 201, &of)
			token, code := h.comesBy(of.Code, "")
			if words, _ := h.hearsOf(token, "shop"); code != 201 || words != 200 {
				t.Errorf("with the link of Ada somebody hears %d, and in the shop %d", code, words)
			}
			if _, code := h.comesBy(tom.Code, ""); code != 201 {
				t.Errorf("somebody who has nothing more than before: %d", code)
			}
		})
	}
}

// The link of the first person holds whatever its user gets afterwards, and a name that cannot be one does not use it up.
func TestALinkOfTheFirstPerson(t *testing.T) {
	h := ownProjects(t, "link")
	paul := h.notes(h.ada(), "Paul")
	h.give(h.ada(), inShop(paul.ID, "owns"), 200)
	if there, stale := h.linkOf(h.ada(), paul.ID); !there || stale {
		t.Errorf("there %v, stale %v", there, stale)
	}
	if _, code := h.comesBy(paul.Code, ""); code != 201 {
		t.Errorf("Paul hears %d", code)
	}
	var open madeLink // for somebody who says their name when they come
	h.sends(h.ada(), "POST", "/api/v1/people/links", map[string]any{}, 201, &open)
	if _, code := h.comesBy(open.Code, ""); code != http.StatusConflict {
		t.Errorf("without a name: %d", code)
	}
	if _, code := h.comesBy(open.Code, "Tom"); code != 201 {
		t.Errorf("then with a name: %d", code)
	}
}

func TestALinkOfSomebodyWhoMayChangeUsersNoMore(t *testing.T) {
	h := ownProjects(t, "link")
	grant := h.keeps(h.graceID)
	paul := h.notes(h.grace(), "Paul")
	h.sends(h.ada(), "DELETE", accessAt+"/grants/"+grant, nil, 200, nil)
	if _, stale := h.linkOf(h.ada(), paul.ID); !stale {
		t.Error("Ada does not see that Paul needs a new one")
	}
	if _, code := h.comesBy(paul.Code, ""); code == 201 {
		t.Error("it lets somebody in")
	}
	var own madeLink // everybody makes one for a browser of their own
	h.sends(h.grace(), "POST", "/api/v1/people/links", map[string]any{"for": "me"}, 201, &own)
	if _, code := h.comesBy(own.Code, ""); code != 201 {
		t.Errorf("her own browser: %d", code)
	}
}

func TestALinkOfSomebodyWhoIsOut(t *testing.T) {
	for name, out := range map[string][2]string{"blocked": {"POST", "/block"}, "removed": {"DELETE", ""}} {
		t.Run(name, func(t *testing.T) {
			h := ownProjects(t, "link")
			eve, eveID := h.third("Eve")
			h.keeps(eveID)
			paul, own := h.notes(eve, "Paul"), madeLink{}
			h.sends(eve, "POST", "/api/v1/people/links", map[string]any{"for": "me"}, 201, &own)
			h.sends(h.ada(), out[0], "/api/v1/people/"+eveID+out[1], nil, 200, nil)
			for whose, code := range map[string]string{"Paul": paul.Code, "herself": own.Code} {
				if _, status := h.comesBy(code, ""); status == 201 {
					t.Errorf("her link for %s lets somebody in", whose)
				}
			}
		})
	}
}

// ─── what is open ────────────────────────────────────────────────

// A look ends with the role that gave the right to look, and with it all that is open there.
func TestALookIsOverWithTheRole(t *testing.T) {
	h := ownProjects(t, "link")
	eve, eveID := h.third("Eve")
	grant, _ := h.give(h.ada(), map[string]any{"kind": "person", "who": eveID, "role": h.role(h.ada(), "Auditor", "project.open"), "scope": "all"}, 200)
	if words, _ := h.hearsOf(eve, "bakery"); words == 200 {
		t.Fatal("she reads it without a look")
	}
	h.sends(eve, "POST", "/api/v1/teams/bakery/open", map[string]any{"why": "a check"}, 200, nil)
	if words, _ := h.hearsOf(eve, "bakery"); words != 200 {
		t.Fatalf("with a look she hears %d", words)
	}
	h.sends(h.ada(), "DELETE", accessAt+"/grants/"+grant, nil, 200, nil)
	if words, people := h.hearsOf(eve, "bakery"); words == 200 || people == 200 {
		t.Errorf("without the role she reads it: %d, %d", words, people)
	}
	h.sends(eve, "POST", "/api/v1/teams/bakery/open", map[string]any{"why": "a check"}, 403, nil)
}

// A role gets smaller, for a person and for a group: whoever may only read has no terminal any more.
func TestATerminalEndsWithASmallerRole(t *testing.T) {
	for _, kind := range []string{"person", "group"} {
		t.Run(kind, func(t *testing.T) {
			h := ownProjects(t, "link")
			eve, eveID := h.third("Eve")
			role, who := h.role(h.ada(), "Works", "project.see", "history.read", "project.comment", "work.order"), eveID
			if kind == "group" {
				who = h.group(h.ada(), "Design", eveID)
			}
			h.give(h.ada(), map[string]any{"kind": kind, "who": who, "role": role, "scope": "project", "project": "shop"}, 200)
			terminal := h.attaches(eve, "ann")
			h.sends(h.ada(), "PATCH", accessAt+"/roles/"+role, map[string]any{"can": readsOnly}, 200, nil)
			h.closes("her terminal", terminal)
			answer(t, h.person, eve, "POST", "/api/v1/chats/ann/messages", `{"body":"go on"}`, 403, nil)
			if words, _ := h.hearsOf(eve, "shop"); words != 200 {
				t.Errorf("she reads the shop: %d", words)
			}
		})
	}
}

func TestATerminalEndsWithTheEndOfARole(t *testing.T) {
	h := ownProjects(t, "link")
	eve, eveID := h.third("Eve")
	h.give(h.ada(), map[string]any{"kind": "person", "who": eveID, "role": "orders", "scope": "project", "project": "shop", "until": time.Now().Add(3 * time.Second)}, 200)
	h.closes("her terminal", h.attaches(eve, "ann"))
	if words, _ := h.hearsOf(eve, "shop"); words == 200 {
		t.Error("she still reads the shop")
	}
}

// Blocked means on every way in: what is open ends, and each route for a person refuses.
func TestWhoIsBlockedGetsNoAnswer(t *testing.T) {
	h := ownProjects(t, "link")
	eve, eveID := h.third("Eve")
	h.give(h.ada(), inShop(eveID, "orders"), 200)
	stream, terminal := h.streams(eve), h.attaches(eve, "ann")
	h.sends(h.ada(), "POST", "/api/v1/people/"+eveID+"/block", nil, 200, nil)
	h.closes("her stream", stream)
	h.closes("her terminal", terminal)
	for route, who := range whoMay {
		r := asIn(route)
		if who != aPerson || slices.Contains([]string{"/", "/healthz"}, r.URL.Path) {
			continue
		}
		if code := answer(t, h.person, eve, r.Method, r.URL.Path, "{}", 0, nil).Code; code < 400 {
			t.Errorf("%s %s answers %d", r.Method, r.URL.Path, code)
		}
	}
}

// ─── back in ─────────────────────────────────────────────────────

// Somebody who was out before removing took everything away still has their projects. Only who could give all of it lets them back in.
func TestBackWithProjectsFromBefore(t *testing.T) {
	h := ownProjects(t, "link")
	eve, eveID := h.third("Eve")
	h.keeps(eveID)
	h.works("out, with her projects", h.person.People.TakeOut(h.graceID))
	back := "/api/v1/people/" + h.graceID + "/back"
	if why := h.sends(eve, "POST", back, nil, 403, nil); strings.Contains(why, "bakery") || why == "" {
		t.Errorf("Eve hears %q", why)
	}
	h.sends(h.grace(), "POST", back, nil, 401, nil)
	if can := h.person.rt.Rights().Of("bakery", h.graceID); can != 0 {
		t.Errorf("Grace has %q there", can)
	}
}

// After removing nothing comes back with them, so whoever may change users lets them in again.
func TestBackAfterRemoving(t *testing.T) {
	h := ownProjects(t, "link")
	eve, eveID := h.third("Eve")
	h.keeps(eveID)
	dan, danID := h.third("Dan")
	h.give(h.ada(), inShop(danID, "orders"), 200)
	h.give(h.ada(), map[string]any{"kind": "group", "who": h.group(h.ada(), "Design", danID), "role": "looks", "scope": "project", "project": "shop"}, 200)
	h.sends(h.ada(), "DELETE", "/api/v1/people/"+danID, nil, 200, nil)
	h.sends(eve, "POST", "/api/v1/people/"+danID+"/back", nil, 200, nil)
	if can := h.person.rt.Rights().Of("shop", danID); can != 0 {
		t.Errorf("he has %q again", can)
	}
	answer(t, h.person, dan, "GET", "/api/v1/people", "", 401, nil)
}

// ─── whose it is ─────────────────────────────────────────────────

// What somebody gives to a group that they are in counts for the others there, and the page can say so.
func TestWhatSomebodyGivesToTheirOwnGroup(t *testing.T) {
	h := ownProjects(t, "link")
	h.keeps(h.graceID)
	eve, eveID := h.third("Eve")
	team := h.group(h.ada(), "Design", h.graceID, eveID)
	id, _ := h.give(h.grace(), map[string]any{"kind": "group", "who": team, "role": "owns", "scope": "project", "project": "bakery"}, 200)
	var all struct {
		Grants []struct {
			ID     string
			NotFor string `json:"not_for"`
		}
	}
	answer(t, h.person, h.ada(), "GET", accessAt, "", 200, &all)
	said := false
	for _, one := range all.Grants {
		if one.NotFor != "" && (one.ID != id || one.NotFor != h.graceID) {
			t.Errorf("not for %q: %s", one.NotFor, one.ID)
		}
		said = said || one.NotFor == h.graceID
	}
	if !said {
		t.Error("nobody is told for whom it does not count")
	}
	h.sends(h.ada(), "DELETE", "/api/v1/people/"+h.graceID, map[string]any{"owners": map[string]string{"bakery": h.adaID()}}, 200, nil)
	if words, _ := h.hearsOf(eve, "bakery"); words != 200 {
		t.Errorf("Eve hears %d", words)
	}

	// An owner takes somebody out of a project: a group of their own does not bring them back.
	h = ownProjects(t, "link")
	h.keeps(h.graceID)
	dan, danID := h.third("Dan")
	h.give(h.grace(), map[string]any{"kind": "group", "who": h.group(h.grace(), "Mine", h.graceID), "role": "owns", "scope": "project", "project": "bakery"}, 200)
	h.asksToLet(h.grace(), "bakery", map[string]string{"who": danID, "may": "owns"}, 200)
	h.works("taken out", h.person.rt.Rights().LetGo("bakery", h.graceID, "", danID))
	if words, people := h.hearsOf(h.grace(), "bakery"); words == 200 || people == 200 {
		t.Errorf("Grace hears %d and %d", words, people)
	}
	if words, _ := h.hearsOf(dan, "bakery"); words != 200 {
		t.Errorf("Dan hears %d", words)
	}
}

// Grace owns the bakery. What is given in the shop she neither sees nor changes, whichever project she names.
func TestWhatIsGivenInAnotherProject(t *testing.T) {
	h := ownProjects(t, "link")
	_, eveID := h.third("Eve")
	hers, _ := h.give(h.ada(), map[string]any{"kind": "person", "who": eveID, "role": "looks", "scope": "project", "project": "shop", "until": time.Now().Add(time.Hour)}, 200)
	team := h.group(h.ada(), "Design", eveID)
	theirs, _ := h.give(h.ada(), map[string]any{"kind": "group", "who": team, "role": "looks", "scope": "project", "project": "shop"}, 200)
	book := h.person.rt.Rights()
	had := book.In("shop", eveID)
	for _, grant := range []string{hers, theirs} {
		for _, body := range []map[string]any{
			{"instead": grant, "role": "looks", "scope": "project", "project": "bakery"},
			{"instead": grant, "role": "owns", "scope": "project", "project": "bakery"},
			{"instead": grant, "kind": "person", "who": h.graceID, "role": "owns", "scope": "project", "project": "shop"},
			{"instead": grant, "kind": "person", "who": h.graceID, "role": "owns", "scope": "project", "project": "bakery"},
		} {
			sent, _ := json.Marshal(body)
			if code := answer(t, h.person, h.grace(), "POST", accessAt+"/grants", string(sent), 0, nil).Code; code < 400 {
				t.Errorf("she changes it by %s", sent)
			}
		}
		if code := answer(t, h.person, h.grace(), "DELETE", accessAt+"/grants/"+grant, "", 0, nil).Code; code < 400 {
			t.Error("she takes it back")
		}
	}
	for _, of := range []string{"kind=group&who=" + team, "kind=person&who=" + eveID} {
		if code := answer(t, h.person, h.grace(), "GET", accessAt+"/of?"+of, "", 0, nil).Code; code < 400 {
			t.Errorf("she is told %s", of)
		}
	}
	if now := book.In("shop", eveID); now != had || book.In("bakery", eveID) != 0 {
		t.Errorf("Eve had %q and has %q", had, now)
	}
}

func TestAnAgentDoesNotSayWhoMayDoWhat(t *testing.T) {
	h := ownProjects(t, "link")
	_, eveID := h.third("Eve")
	token := h.own["ann"]
	if token == "" {
		t.Fatal("there is no token of an agent")
	}
	for _, one := range []struct {
		method, path string
		body         any
	}{
		{"GET", accessAt, nil}, {"GET", accessAt + "/of?kind=person&who=" + eveID, nil},
		{"POST", accessAt + "/grants", inShop(eveID, "owns")}, {"POST", accessAt + "/groups", map[string]any{"name": "x"}},
		{"POST", accessAt + "/roles", map[string]any{"name": "x", "can": []string{"project.see"}}},
		{"POST", "/api/v1/people", map[string]any{"name": "x"}}, {"POST", "/api/v1/people/links", map[string]any{"for": eveID}},
		{"POST", "/api/v1/people/" + eveID + "/block", nil}, {"DELETE", "/api/v1/people/" + eveID, nil},
	} {
		sent, _ := json.Marshal(one.body)
		if code := answer(t, h.person, token, one.method, one.path, string(sent), 0, nil).Code; code < 400 {
			t.Errorf("%s %s: %d", one.method, one.path, code)
		}
	}
	if book := h.person.rt.Rights(); book.In("shop", eveID) != 0 || book.In("shop", "") != rights.Owns.Can() {
		t.Error("something has changed")
	}
}

// Neither the code of a link nor an address stands in a record, in an event or in the list of the users.
func TestTheRecordsNameNoCodeAndNoAddress(t *testing.T) {
	h := ownProjects(t, "link")
	h.keepsHistory()
	h.keeps(h.graceID)
	var zoe, more madeLink
	h.sends(h.ada(), "POST", "/api/v1/people", map[string]any{"name": "Zoe", "mail": "zoe@example.com", "grants": []any{map[string]any{"role": "looks", "scope": "project", "project": "shop"}}}, 201, &zoe)
	h.sends(h.ada(), "POST", "/api/v1/people/links", map[string]any{"for": zoe.ID}, 201, &more)
	secrets := []string{zoe.Code, more.Code, "zoe@example.com"}
	if slices.Contains(secrets, "") {
		t.Fatalf("there is no code: %v", secrets)
	}
	for who, token := range map[string]string{"Ada": h.ada(), "Grace": h.grace()} {
		all := strings.Join(h.recordsFor(token, "?kind=people"), "\n")
		for _, path := range []string{"/api/v1/events?limit=500", "/api/v1/audit/events"} {
			all += answer(t, h.person, token, "GET", path, "", 0, nil).Body.String()
		}
		list := answer(t, h.person, token, "GET", "/api/v1/people", "", 200, nil).Body.String()
		for i, secret := range secrets {
			if strings.Contains(all, secret) || i < 2 && strings.Contains(list, secret) {
				t.Errorf("%s reads %q", who, secret)
			}
		}
	}
}

// ─── the name of a former project ────────────────────────────────

// Ada has made Paul an owner of the shop and deletes it then. He could take the name again and read what was said there, so the link of Grace,
// who could not, lets nobody in as him. One of Ada does.
func TestALinkForTheOwnerOfAFormerProject(t *testing.T) {
	h := ownProjects(t, "link")
	h.keeps(h.graceID)
	paul := h.notes(h.grace(), "Paul")
	h.give(h.ada(), inShop(paul.ID, "owns"), 200)
	h.writes(h.ada(), "ann", "the price is seven")
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/sessions/ann?anyway=true", "", 200, nil)
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/teams/shop", "", 200, nil)
	answer(t, h.person, h.grace(), "POST", "/api/v1/teams", `{"name":"shop"}`, 409, nil)
	if there, stale := h.linkOf(h.grace(), paul.ID); !there || !stale {
		t.Errorf("there %v, stale %v", there, stale)
	}
	if why := h.sends(h.grace(), "POST", "/api/v1/people/links", map[string]any{"for": paul.ID}, 403, nil); strings.Contains(why, "shop") {
		t.Errorf("she hears of the shop: %s", why)
	}
	if _, code := h.comesBy(paul.Code, ""); code != http.StatusGone {
		t.Errorf("with the link of Grace somebody hears %d", code)
	}
	var of madeLink
	h.sends(h.ada(), "POST", "/api/v1/people/links", map[string]any{"for": paul.ID}, 201, &of)
	token, code := h.comesBy(of.Code, "")
	if code != 201 {
		t.Fatalf("with the link of Ada somebody hears %d", code)
	}
	answer(t, h.person, token, "POST", "/api/v1/teams", `{"name":"shop"}`, 201, nil)
}

// Grace has deleted her bakery. Removed and let in again she cannot take the name any more, and reads nothing of it. The first person can.
func TestTheNameOfAFormerProjectAfterRemoving(t *testing.T) {
	h := ownProjects(t, "company")
	h.writes(h.grace(), "cat", "the flour is late")
	answer(t, h.person, h.grace(), "DELETE", "/api/v1/sessions/cat?anyway=true", "", 200, nil)
	answer(t, h.person, h.grace(), "DELETE", "/api/v1/teams/bakery", "", 200, nil)
	answer(t, h.person, h.ada(), "POST", "/api/v1/teams", `{"name":"bakery"}`, 409, nil)
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/people/"+h.graceID, "", 200, nil)
	answer(t, h.person, h.ada(), "POST", "/api/v1/people/"+h.graceID+"/back", "", 200, nil)
	answer(t, h.person, h.grace(), "POST", "/api/v1/teams", `{"name":"bakery"}`, 409, nil)
	if words, _ := h.hearsOf(h.grace(), "bakery"); words < 400 {
		t.Errorf("she hears %d", words)
	}
	answer(t, h.person, h.ada(), "POST", "/api/v1/teams", `{"name":"bakery"}`, 201, nil)
}

// ─── an address of one's own ─────────────────────────────────────

// Grace gives a role to an address that is not known here, and signs in with it: it is hers, so it gives her nothing.
func TestAnAddressOfTheirOwn(t *testing.T) {
	s, _, _ := bareServer(t)
	issuer, _ := atACompany(t, s, "")
	key := issuertest.NewKey(t, "RS256", "two")
	issuer.Add(key)
	now := time.Now()
	comes := func(subject, mail string, later time.Duration) string {
		return key.Sign(t, nil, issuer.Says(subject, map[string]any{"email": mail, "iat": now.Add(later).Unix()}))
	}
	ada, grace := comes("ada", "ada@example.org", 0), comes("grace", "grace@example.org", 0)
	var is struct{ Me struct{ ID string } }
	answer(t, s, ada, "GET", "/api/v1/people", "", 200, nil)
	answer(t, s, grace, "GET", "/api/v1/people", "", 200, &is)
	var role struct{ ID string }
	answer(t, s, ada, "POST", accessAt+"/roles", `{"name":"Keeps users","can":["users.change"]}`, 201, &role)
	answer(t, s, ada, "POST", accessAt+"/grants", `{"kind":"person","who":"`+is.Me.ID+`","role":"`+role.ID+`","scope":"all"}`, 200, nil)
	gives := func(mail string, code int) {
		t.Helper()
		answer(t, s, grace, "POST", accessAt+"/grants", `{"kind":"mail","who":"`+mail+`","role":"owns","scope":"all"}`, code, nil)
	}
	gives("grace@example.org", 403)
	gives("grace.two@example.org", 200)
	answer(t, s, comes("grace", "grace.two@example.org", 10*time.Second), "GET", "/api/v1/people", "", 200, nil)
	s.rt.Rights().FromBefore(map[string][]string{"secret": nil}) // a project of the first person that begins later
	if got := s.rt.Rights().Of("secret", is.Me.ID); got != 0 {
		t.Errorf("by her own word Grace has %q there", got)
	}
}

// Whoever signs in with a connected service becomes the user who waits for their address (docs/adr/0084). So an address is a way in: Grace
// changes that of somebody who waits only while she could give them all that they have.
func TestTheAddressOfSomebodyWhoHasMore(t *testing.T) {
	h := ownProjects(t, "link")
	h.keeps(h.graceID)
	paul, at := h.notes(h.grace(), "Paul"), "/api/v1/people/"
	h.sends(h.grace(), "PATCH", at+paul.ID, map[string]any{"mail": "paul@example.org"}, 200, nil)
	h.give(h.ada(), inShop(paul.ID, "owns"), 200)
	h.sends(h.grace(), "PATCH", at+paul.ID, map[string]any{"mail": "grace.two@example.org"}, 403, nil)
	if is, _ := h.person.People.Get(paul.ID); is.Mail != "paul@example.org" {
		t.Errorf("whoever has %q is Paul now", is.Mail)
	}
	h.sends(h.grace(), "PATCH", at+paul.ID, map[string]any{"name": "Paul B."}, 200, nil)
	h.sends(h.ada(), "PATCH", at+paul.ID, map[string]any{"mail": "paul.b@example.org"}, 200, nil)
}

// ─── who comes in ────────────────────────────────────────────────

// Nobody is kept out: with the gate in front a new user has what waits for their address and their groups with the first request, a token of a
// minute later keeps it, and somebody who is let back in after they were removed comes in with the token that they have.
func TestBehindTheSignInOfACompany(t *testing.T) {
	s, _, _ := bareServer(t)
	issuer, _ := atACompany(t, s, "")
	key := issuertest.NewKey(t, "RS256", "two")
	issuer.Add(key)
	now := time.Now()
	comes := func(subject string, later time.Duration, groups ...string) string {
		return key.Sign(t, nil, issuer.Says(subject, map[string]any{"groups": groups, "iat": now.Add(later).Unix()}))
	}
	ada := comes("ada", 0, "/eng")
	var is whatIsGiven
	answer(t, s, ada, "GET", accessAt, "", 200, &is)
	s.rt.Rights().FromBefore(map[string][]string{"secret": nil})
	answer(t, s, ada, "POST", accessAt+"/grants", `{"kind":"group","who":"`+is.Groups[0].ID+`","role":"looks","scope":"all"}`, 200, nil)
	answer(t, s, ada, "POST", "/api/v1/people", `{"name":"Eve","mail":"eve@example.org","grants":[{"role":"orders","scope":"all"}]}`, 201, nil)
	var eve struct{ Me struct{ ID string } }
	answer(t, s, comes("eve", 0, "/eng"), "GET", "/api/v1/people", "", 200, &eve)
	can := func(when string, want ...string) {
		t.Helper()
		if got := s.rt.Rights().Of("secret", eve.Me.ID).Names(); !slices.Equal(got, want) {
			t.Errorf("%s she has %q, want %q", when, got, want)
		}
	}
	can("at her first request", "project.see", "history.read", "project.comment", "work.order")
	answer(t, s, comes("eve", time.Minute-30*time.Second, "/eng"), "GET", "/api/v1/people", "", 200, nil)
	can("with a newer token", "project.see", "history.read", "project.comment", "work.order")
	answer(t, s, ada, "DELETE", "/api/v1/people/"+eve.Me.ID, "", 200, nil)
	last := comes("eve", 30*time.Second, "/eng")
	if code := answer(t, s, last, "GET", "/api/v1/people", "", 0, nil).Code; code < 400 {
		t.Errorf("removed she hears %d", code)
	}
	answer(t, s, ada, "POST", "/api/v1/people/"+eve.Me.ID+"/back", "", 200, nil)
	answer(t, s, last, "GET", "/api/v1/people", "", 200, nil)
	can("back, with the token that she has", "project.see", "history.read", "project.comment")
	answer(t, s, ada, "POST", "/api/v1/people/"+eve.Me.ID+"/block", "{}", 200, nil)
	if code := answer(t, s, last, "GET", "/api/v1/people", "", 0, nil).Code; code < 400 {
		t.Errorf("blocked she hears %d", code)
	}
	answer(t, s, ada, "POST", "/api/v1/people/"+eve.Me.ID+"/back", "", 200, nil)
	answer(t, s, last, "GET", "/api/v1/people", "", 200, nil)
	can("after the block", "project.see", "history.read", "project.comment")
	answer(t, s, "", "POST", "/api/v1/people/come-in", `{"code":"abc"}`, 410, nil)
}

// Nobody is kept out: a link of somebody who could give all of it is good, for a role and a group, and after another
// one has given their user something that the maker has too.
func TestLinksThatAreGood(t *testing.T) {
	h := ownProjects(t, "link")
	h.keeps(h.graceID)
	inBakery := map[string]any{"role": "orders", "scope": "project", "project": "bakery"}
	team := h.group(h.ada(), "Bakers")
	h.give(h.grace(), map[string]any{"kind": "group", "who": team, "role": "looks", "scope": "project", "project": "bakery"}, 200)
	for name, body := range map[string]map[string]any{
		"Tom": {"name": "Tom", "grants": []any{inBakery}}, "Ute": {"name": "Ute", "groups": []string{team}}, "Uwe": {"name": "Uwe"},
	} {
		var is madeLink
		h.sends(h.grace(), "POST", "/api/v1/people", body, 201, &is)
		if name == "Uwe" {
			h.lets("shop", h.graceID, rights.Owns)
			h.give(h.ada(), inShop(is.ID, "orders"), 200) // Ada gives it, and Grace could too
			h.sends(h.grace(), "PATCH", accessAt+"/groups/"+team, map[string]any{"in": []string{is.ID}}, 200, nil)
		}
		token, code := h.comesBy(is.Code, "")
		if code != 201 {
			t.Errorf("%s hears %d", name, code)
			continue
		}
		if words, _ := h.hearsOf(token, "bakery"); words != 200 {
			t.Errorf("%s hears %d in the bakery", name, words)
		}
	}
	// Somebody who may change the users comes in by a link too, and their own links are as good.
	var zoe, more madeLink
	h.sends(h.ada(), "POST", "/api/v1/people", map[string]any{"name": "Zoe", "grants": []any{map[string]any{"role": "looks", "scope": "project", "project": "shop"}}}, 201, &zoe)
	token, code := h.comesBy(zoe.Code, "")
	if words, _ := h.hearsOf(token, "shop"); code != 201 || words != 200 {
		t.Errorf("Zoe hears %d and %d", code, words)
	}
	h.sends(token, "POST", "/api/v1/people/links", map[string]any{"for": "me"}, 201, &more)
	if _, code := h.comesBy(more.Code, ""); code != 201 {
		t.Errorf("another browser of Zoe hears %d", code)
	}
}
