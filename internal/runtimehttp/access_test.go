package runtimehttp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/auth/issuertest"
	"github.com/agenity-org/agenity/internal/rights"
)

// What a role gives somebody, what it does not, and who says so (docs/adr/0076).

// whatIsGiven is what somebody sees of all that is given.
type whatIsGiven struct {
	Can         []string
	Permissions []rights.Permission
	Roles       []struct {
		ID, Name, By string
		Can          []string
		BuiltIn      bool `json:"built_in"`
		Has          int
	}
	Groups []struct {
		ID, Name, Source, By string
		Members              []struct{ Person string }
		Count                int
		Away                 bool
	}
	Grants []struct {
		ID, Kind, Who, Role, Scope, Project, By string
		Until                                   time.Time
	}
	Projects []struct {
		Name string
		Can  []string
	}
	Elsewhere map[string]int
}

func (h *twoPeople) given(token string) (is whatIsGiven) {
	h.t.Helper()
	answer(h.t, h.person, token, "GET", accessAt, "", 200, &is)
	return is
}

// sends sends something and returns why it is refused.
func (h *twoPeople) sends(token, method, path string, body any, code int, into any) (why string) {
	h.t.Helper()
	sent, err := json.Marshal(body)
	if err != nil {
		h.t.Fatal(err)
	}
	w := answer(h.t, h.person, token, method, path, string(sent), code, into)
	var is struct{ Error string }
	_ = json.Unmarshal(w.Body.Bytes(), &is)
	return is.Error
}

func (h *twoPeople) role(token, name string, can ...string) (id string) {
	h.t.Helper()
	var is struct{ ID string }
	h.sends(token, "POST", accessAt+"/roles", map[string]any{"name": name, "can": can}, 201, &is)
	return is.ID
}

// third comes in by a link.
func (h *twoPeople) third(name string) (token, id string) {
	h.t.Helper()
	var link struct{ Code string }
	h.sends(h.ada(), "POST", "/api/v1/people/links", map[string]any{}, 201, &link)
	var in struct{ Token, ID string }
	h.sends("", "POST", "/api/v1/people/come-in", map[string]any{"code": link.Code, "name": name}, 201, &in)
	return in.Token, in.ID
}

var readsOnly = []string{"project.see", "history.read"}

func TestRolesOfOnesOwn(t *testing.T) {
	h := ownProjects(t, "link")
	h.keepsHistory()
	is := h.given(h.ada())
	if len(is.Roles) != 3 || !is.Roles[0].BuiltIn || is.Roles[0].Name != "Owner" || is.Roles[2].Name != "Viewer" || len(is.Permissions) != 10 || !slices.Contains(is.Can, "users.change") {
		t.Errorf("what there is before anybody has made something: %+v", is)
	}
	id := h.role(h.ada(), "Reader", readsOnly...)
	var changed struct {
		Name string
		Can  []string
	}
	h.sends(h.ada(), "PATCH", accessAt+"/roles/"+id, map[string]any{"name": "Guest", "can": append(readsOnly, "project.comment")}, 200, &changed)
	if changed.Name != "Guest" || len(changed.Can) != 3 {
		t.Errorf("the role is %+v now", changed)
	}
	if is := h.given(h.grace()); len(is.Roles) != 4 || is.Roles[3].Name != "Guest" || is.Roles[3].By != "Ada" || len(is.Can) != 0 {
		t.Errorf("Grace sees of the roles %+v", is.Roles)
	}
	for what, one := range map[string]struct {
		method, at string
		body       any
		code       int
	}{
		"a built-in role":    {"PATCH", "/roles/owns", map[string]any{"can": readsOnly}, 409},
		"a role that is not": {"PATCH", "/roles/r-none", map[string]any{"can": readsOnly}, 404},
		"an unknown right":   {"PATCH", "/roles/" + id, map[string]any{"can": []string{"project.fly"}}, 400},
		"the whole machine":  {"POST", "/roles", map[string]any{"name": "a", "can": []string{"machine.see"}}, 400},
		"nothing":            {"POST", "/roles", nil, 400},
	} {
		if why := h.sends(h.ada(), one.method, accessAt+one.at, one.body, one.code, nil); why == "" {
			t.Errorf("%s: nobody says why not", what)
		}
	}
	// Whoever may not change users makes, changes and removes none.
	for _, one := range [][2]string{{"POST", "/roles"}, {"PATCH", "/roles/" + id}, {"DELETE", "/roles/" + id}} {
		h.sends(h.grace(), one[0], accessAt+one[1], map[string]any{"name": "mine", "can": readsOnly}, 403, nil)
	}
	h.sends(h.ada(), "DELETE", accessAt+"/roles/"+id, nil, 200, nil)
	if is := h.given(h.ada()); len(is.Roles) != 3 {
		t.Errorf("the role is still there: %+v", is.Roles)
	}
	all := strings.Join(h.recordsFor(h.ada(), "?kind=people"), "\n")
	for _, line := range []string{"has made the role Reader: see the project and read what its agents say and do", "has renamed the role Reader to Guest, it can also comment", "has removed the role Guest"} {
		if !strings.Contains(all, line) {
			t.Errorf("the records do not say %q:\n%s", line, all)
		}
	}
}

// What a role gives somebody in the installation opens what asks for that permission, and nothing that is the first person's.
func TestARoleForTheInstallation(t *testing.T) {
	h := ownProjects(t, "link")
	book := h.person.rt.Rights()
	h.keepsHistory()
	id := h.role(h.ada(), "Runs it", "installation.change")
	gives := rights.Grant{Kind: rights.ToPerson, Who: h.graceID, Role: id, Scope: rights.ForAll}
	settings := func(code int) {
		t.Helper()
		answer(t, h.person, h.grace(), "GET", "/api/v1/records/storage", "", code, nil)
	}
	settings(403)
	_, now, err := book.Gives(gives, "", []string{"shop", "bakery"})
	if err != nil {
		t.Fatal(err)
	}
	settings(200)
	if is := h.given(h.grace()); !slices.Equal(is.Can, []string{"installation.change"}) || len(is.Grants) != 2 {
		t.Errorf("Grace sees %+v of what she has", is)
	}
	h.sends(h.grace(), "POST", accessAt+"/roles", map[string]any{"name": "a", "can": readsOnly}, 403, nil)
	answer(t, h.person, h.grace(), "GET", "/api/v1/teams/shop/people", "", 404, nil)
	answer(t, h.person, h.grace(), "DELETE", "/api/v1/people/"+h.adaID(), "", 403, nil)
	if _, err := book.TakesBack(now.ID, "", []string{"shop", "bakery"}); err != nil {
		t.Fatal(err)
	}
	settings(403)
}

// In a project somebody with a role of their own is seen with it, and gives no more than they have.
func TestARoleInAProject(t *testing.T) {
	h := ownProjects(t, "link")
	book := h.person.rt.Rights()
	id := h.role(h.ada(), "Lets people in", "project.see", "people.change")
	is := rights.Grant{Kind: rights.ToPerson, Who: h.graceID, Role: id, Scope: rights.ForProject, Project: "shop"}
	if _, _, err := book.Gives(is, "", []string{"shop", "bakery"}); err != nil {
		t.Fatal(err)
	}
	var seen struct {
		Can    []string
		People []struct {
			Name, May string
			Can       []string
			Also      []struct{ Role string }
		}
	}
	answer(t, h.person, h.grace(), "GET", "/api/v1/teams/shop/people", "", 200, &seen)
	if len(seen.Can) != 2 || len(seen.People) != 2 || seen.People[1].Name != "Grace" || seen.People[1].May != "" || len(seen.People[1].Can) != 2 || len(seen.People[1].Also) != 1 || seen.People[1].Also[0].Role != "Lets people in" {
		t.Errorf("what Grace sees of the people: %+v", seen)
	}
	let := func(who, may string, code int) string {
		t.Helper()
		return h.sends(h.grace(), "POST", "/api/v1/teams/shop/people", map[string]string{"who": who, "may": may}, code, nil)
	}
	_, third := h.third("Eve")
	for _, may := range []string{"looks", "orders", "owns"} {
		if why := let(third, may, 403); !strings.Contains(why, "What you lack: ") || !strings.Contains(why, "in shop") {
			t.Errorf("why Grace lets nobody in who can do more than she: %q", why)
		}
		let(h.graceID, may, 403)
	}
	if got := fmt.Sprint(book.In("shop", h.graceID).Names(), book.In("shop", third).Names()); got != "[project.see people.change] []" {
		t.Errorf("they have %s", got)
	}
}

// give gives a role by the page.
func (h *twoPeople) give(token string, body map[string]any, code int) (id, why string) {
	h.t.Helper()
	var is struct{ ID string }
	why = h.sends(token, "POST", accessAt+"/grants", body, code, &is)
	return is.ID, why
}

func inShop(who, role string) map[string]any {
	return map[string]any{"kind": "person", "who": who, "role": role, "scope": "project", "project": "shop"}
}

func TestAPersonIsGivenARole(t *testing.T) {
	h := ownProjects(t, "link")
	h.keepsHistory()
	book := h.person.rt.Rights()
	eve, eveID := h.third("Eve")
	sees := func(code int) {
		t.Helper()
		answer(t, h.person, eve, "GET", "/api/v1/teams/shop/people", "", code, nil)
	}
	sees(404)
	id := h.role(h.ada(), "Reader", readsOnly...)

	is := inShop(eveID, id)
	is["until"] = time.Now().Add(48 * time.Hour)
	first, _ := h.give(h.ada(), is, 200)
	sees(200)
	if seen := h.given(eve); len(seen.Grants) != 2 || len(seen.Projects) != 1 || seen.Projects[0].Name != "shop" || len(seen.Projects[0].Can) != 2 || seen.Grants[1].By != "Ada" || seen.Grants[1].Until.IsZero() {
		t.Errorf("Eve sees of what she was given %+v", seen)
	}
	if seen := h.given(h.grace()); len(seen.Grants) != 1 || seen.Roles[3].Has != 0 || len(seen.Elsewhere) != 0 {
		t.Errorf("Grace, who is not in the shop, sees %+v of it", seen)
	}
	h.give(h.ada(), is, 409)   // once is enough
	h.give(eve, is, 403)       // she may not
	h.give(h.grace(), is, 404) // and Grace sees no such project
	h.give(h.ada(), inShop("p-none", id), 404)
	h.give(h.ada(), inShop("", id), 404)
	h.give(h.ada(), inShop(eveID, "r-none"), 404)
	h.give(h.ada(), map[string]any{"kind": "mail", "who": "eve@example.org", "role": id, "scope": "project", "project": "shop"}, 409) // nobody signs in with an address here
	if _, why := h.give(h.ada(), map[string]any{"kind": "person", "who": eveID, "role": id, "scope": "project", "project": "shop", "until": time.Now().Add(-time.Hour)}, 400); !strings.Contains(why, "in the past") {
		t.Errorf("why an end that was: %q", why)
	}

	// Another role in its place, without an end: that is one of the rows of the project.
	is = inShop("", "orders")
	is["instead"] = first
	second, _ := h.give(h.ada(), is, 200)
	if book.Set("shop", eveID) != rights.Orders {
		t.Errorf("Eve has %s in the shop", book.In("shop", eveID))
	}
	// She makes less of it herself, and not more.
	is["instead"], is["role"] = second, "owns"
	if _, why := h.give(eve, is, 403); why != rights.ErrSelf.Error() {
		t.Errorf("why she makes nobody of herself who owns it: %q", why)
	}
	is["role"] = "looks"
	third, _ := h.give(eve, is, 200)
	h.sends(h.grace(), "DELETE", accessAt+"/grants/"+third, nil, 404, nil) // as one that is not
	h.sends(h.ada(), "DELETE", accessAt+"/grants/"+third, nil, 200, nil)
	h.sends(h.ada(), "DELETE", accessAt+"/grants/"+third, nil, 404, nil)
	sees(404)

	all := strings.Join(h.recordsFor(h.ada(), "?kind=people"), "\n")
	for _, line := range []string{"has given Eve the role Reader in the project shop until ", "has changed the role of Eve in the project shop: Builder, before it was Reader until ",
		"has changed the role of Eve in the project shop: Viewer, before it was Builder", "has taken the role Viewer in the project shop from Eve"} {
		if !strings.Contains(all, line) {
			t.Errorf("the records do not say %q:\n%s", line, all)
		}
	}
	if all := strings.Join(h.recordsFor(h.grace(), ""), "\n"); strings.Contains(all, "shop") {
		t.Errorf("Grace reads of the shop:\n%s", all)
	}
	said := strings.Join(h.lines(eve), "\n")
	for _, line := range []string{"Ada has let you into the project shop", "You can order work there", "You are not in the project shop any more."} {
		if !strings.Contains(said, line) {
			t.Errorf("Eve does not hear %q:\n%s", line, said)
		}
	}
}

// A role for everything opens every project, also one that begins later, and only whoever has all of them gives it.
func TestARoleForEverything(t *testing.T) {
	h := ownProjects(t, "link")
	book := h.person.rt.Rights()
	eve, eveID := h.third("Eve")
	all := map[string]any{"kind": "person", "who": eveID, "role": "looks", "scope": "all"}
	h.give(h.grace(), all, 403)
	if _, why := h.give(h.ada(), all, 403); !strings.Contains(why, "in bakery") && !strings.Contains(why, "a project that you are not in") {
		t.Errorf("why Ada does not open the bakery of Grace to Eve: %q", why)
	}
	if book.In("shop", eveID) != 0 {
		t.Error("Eve is in the shop, and nobody has let her in")
	}
	h.give(h.grace(), map[string]any{"kind": "person", "who": h.adaID(), "role": "owns", "scope": "project", "project": "bakery"}, 200)
	id, _ := h.give(h.ada(), all, 200)
	for _, project := range []string{"shop", "bakery"} {
		answer(t, h.person, eve, "GET", "/api/v1/teams/"+project+"/people", "", 200, nil)
	}
	if err := book.Begins("garden", h.graceID); err != nil {
		t.Fatal(err)
	}
	if !book.In("garden", eveID).Has(rights.Reading) || book.In("never", eveID) != 0 {
		t.Errorf("Eve has %s in a project that begins later and %s in none", book.In("garden", eveID), book.In("never", eveID))
	}
	var seen struct{ People []struct{ Name string } }
	answer(t, h.person, h.grace(), "GET", "/api/v1/teams/bakery/people", "", 200, &seen)
	if len(seen.People) != 3 {
		t.Errorf("Grace sees in the bakery %+v, and not everybody who is in it", seen.People)
	}
	h.sends(h.grace(), "DELETE", accessAt+"/grants/"+id, nil, 404, nil) // it is not hers to know
	h.sends(eve, "DELETE", accessAt+"/grants/"+id, nil, 200, nil)       // everybody can leave
	answer(t, h.person, eve, "GET", "/api/v1/teams/shop/people", "", 404, nil)
}

// ─── block and remove ────────────────────────────────────────────

// streams opens the stream of all that happens. The channel closes when it ends.
func (h *twoPeople) streams(token string) chan struct{} {
	h.t.Helper()
	door := httptest.NewServer(h.person.Handler())
	h.t.Cleanup(door.Close)
	resp, err := http.Get(door.URL + "/api/v1/events/stream?token=" + token)
	h.works("the stream", err)
	h.t.Cleanup(func() { _ = resp.Body.Close() })
	ends := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		close(ends)
	}()
	return ends
}

func (h *twoPeople) closes(what string, is chan struct{}) {
	h.t.Helper()
	select {
	case <-is:
	case <-time.After(30 * time.Second):
		h.t.Errorf("%s goes on", what)
	}
}

func TestSomebodyIsBlocked(t *testing.T) {
	h := ownProjects(t, "link")
	h.keepsHistory()
	h.give(h.ada(), inShop(h.graceID, "looks"), 200)
	eve, eveID := h.third("Eve")
	at := "/api/v1/people/" + h.graceID
	h.sends(eve, "POST", at+"/block", nil, 403, nil)
	h.sends(h.ada(), "POST", "/api/v1/people/"+h.adaID()+"/block", nil, 409, nil)
	h.sends(h.ada(), "POST", "/api/v1/people/p-none/block", nil, 404, nil)
	stream := h.streams(h.grace())

	why := h.sends(h.ada(), "POST", at+"/block", nil, 409, nil)
	if !strings.Contains(why, "only owner of bakery") {
		t.Errorf("why nobody can block her yet: %q", why)
	}
	h.sends(h.ada(), "POST", at+"/block", map[string]any{"until": time.Now().Add(-time.Hour), "owners": map[string]string{"bakery": eveID}}, 409, nil)
	if got := h.projects(h.grace()); got["bakery"] != "owns" {
		t.Errorf("something has changed after a refusal: %v", got)
	}
	select {
	case <-stream:
		t.Error("what she has open ended after a refusal")
	default:
	}

	h.sends(h.ada(), "POST", at+"/block", map[string]any{"owners": map[string]string{"bakery": eveID}}, 200, nil)
	h.closes("her stream", stream)
	var said struct {
		Error       string
		Out, Closed bool
	}
	answer(t, h.person, h.grace(), "GET", "/api/v1/people", "", 403, &said)
	if !said.Out || !said.Closed || !strings.Contains(said.Error, "You are blocked") {
		t.Errorf("her browser hears %+v", said)
	}
	if got := h.projects(eve); got["bakery"] != "owns" {
		t.Errorf("Eve has %v", got)
	}
	if all := strings.Join(h.lines(eve), "\n"); !strings.Contains(all, "has let you into the project bakery") {
		t.Errorf("Eve hears %s", all)
	}
	h.give(h.ada(), inShop(h.graceID, "orders"), 404) // to somebody who is not here nothing is given

	h.sends(h.grace(), "POST", at+"/back", nil, 403, nil)
	h.sends(eve, "POST", at+"/back", nil, 403, nil)
	h.sends(h.ada(), "POST", at+"/back", nil, 200, nil)
	if got := h.projects(h.grace()); got["bakery"] != "owns" || got["shop"] != "looks" {
		t.Errorf("she is back with %v", got)
	}
	// Who owns the bakery is a line of the bakery, which Ada is not in.
	all := strings.Join(append(h.recordsFor(h.ada(), "?kind=people"), h.recordsFor(eve, "?kind=people")...), "\n")
	for _, line := range []string{"has blocked Grace", "has let Grace in again, who was blocked", "has given Eve the role Owner in the project bakery"} {
		if !strings.Contains(all, line) {
			t.Errorf("the records do not say %q:\n%s", line, all)
		}
	}
}

// A block with an end is over by itself, and the same browser is in again.
func TestABlockWithAnEnd(t *testing.T) {
	h := ownProjects(t, "link")
	h.keepsHistory()
	eve, eveID := h.third("Eve")
	at := "/api/v1/people/" + eveID
	h.sends(h.ada(), "POST", at+"/block", map[string]any{"until": time.Now().Add(time.Hour)}, 200, nil)
	why := h.sends(eve, "GET", "/api/v1/people", nil, 403, nil)
	if !strings.Contains(why, "until ") {
		t.Errorf("until when: %q", why)
	}
	var is struct {
		People []struct {
			ID           string
			Out, Blocked bool
			Until        time.Time
		}
	}
	answer(t, h.person, h.ada(), "GET", "/api/v1/people", "", 200, &is)
	if one := is.People[2]; one.ID != eveID || !one.Out || !one.Blocked || one.Until.IsZero() {
		t.Errorf("the page shows %+v", one)
	}
	h.person.People.ComesBack(h.person.AreBack)
	h.sends(h.ada(), "POST", at+"/block", map[string]any{"until": time.Now().Add(time.Second)}, 200, nil)
	for end := time.Now().Add(30 * time.Second); !h.person.People.IsHere(eveID); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the block goes on")
		}
	}
	answer(t, h.person, eve, "GET", "/api/v1/people", "", 200, nil)
	for end := time.Now().Add(30 * time.Second); !strings.Contains(strings.Join(h.recordsFor(h.ada(), "?kind=people"), "\n"), "The block of Eve is over"); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("nobody notes that it is over")
		}
	}
}

func TestSomebodyIsRemoved(t *testing.T) {
	h := ownProjects(t, "link")
	h.keepsHistory()
	h.give(h.ada(), inShop(h.graceID, "looks"), 200)
	eve, eveID := h.third("Eve")
	keeps := h.role(h.ada(), "Keeps the users", "users.change")
	h.give(h.ada(), map[string]any{"kind": "person", "who": eveID, "role": keeps, "scope": "all"}, 200)
	at, stream := "/api/v1/people/"+h.graceID, h.streams(h.grace())

	// Eve may change users, and has the bakery neither to see nor to give.
	why := h.sends(eve, "DELETE", at, nil, 409, nil)
	if strings.Contains(why, "bakery") || !strings.Contains(why, "a project that you are not in") {
		t.Errorf("Eve hears %q", why)
	}
	h.sends(eve, "DELETE", at, map[string]any{"owners": map[string]string{"bakery": h.adaID()}}, 403, nil)
	h.sends(eve, "DELETE", "/api/v1/people/"+eveID, nil, 409, nil)
	h.sends(eve, "DELETE", "/api/v1/people/"+h.adaID(), nil, 409, nil)
	h.sends(h.ada(), "DELETE", at, map[string]any{"owners": map[string]string{"bakery": h.graceID}}, 404, nil)

	h.sends(h.ada(), "DELETE", at, map[string]any{"owners": map[string]string{"bakery": h.adaID()}}, 200, nil)
	h.closes("her stream", stream)
	answer(t, h.person, h.grace(), "GET", "/api/v1/people", "", 401, nil)
	if got := h.projects(h.ada()); got["bakery"] != "owns" {
		t.Errorf("Ada has %v", got)
	}
	if got := h.person.rt.Rights().Of("shop", h.graceID); got != 0 {
		t.Errorf("she keeps %q", got)
	}
	for _, one := range h.given(h.ada()).Grants {
		if one.Who == h.graceID {
			t.Errorf("she keeps %+v", one)
		}
	}
	if all := strings.Join(h.recordsFor(h.ada(), "?kind=people"), "\n"); !strings.Contains(all, "has taken Grace out") {
		t.Errorf("the records say %s", all)
	}

	// Whoever may change users can let somebody go who owns nothing alone.
	dan, danID := h.third("Dan")
	h.sends(eve, "DELETE", "/api/v1/people/"+danID, nil, 200, nil)
	answer(t, h.person, dan, "GET", "/api/v1/people", "", 401, nil)
}

// ─── groups ──────────────────────────────────────────────────────

func (h *twoPeople) group(token, name string, members ...string) (id string) {
	h.t.Helper()
	var is struct{ ID string }
	h.sends(token, "POST", accessAt+"/groups", map[string]any{"name": name, "members": members}, 201, &is)
	return is.ID
}

func TestAGroupHasARole(t *testing.T) {
	h := ownProjects(t, "link")
	h.keepsHistory()
	eve, eveID := h.third("Eve")
	id := h.group(h.ada(), "Design", eveID)
	gives := map[string]any{"kind": "group", "who": id, "role": "orders", "scope": "project", "project": "shop"}
	h.give(h.ada(), gives, 200)
	book := h.person.rt.Rights()
	if can := book.In("shop", eveID); can != rights.Orders.Can() {
		t.Errorf("Eve has %q", can)
	}
	if got := strings.Join(h.lines(eve), "\n"); !strings.Contains(got, "Ada has let you into the project shop") {
		t.Errorf("Eve hears %s", got)
	}

	// Who is in it sees the group and what it has, and not who else is in it. Grace sees nothing of it.
	is := h.given(eve)
	if len(is.Groups) != 1 || is.Groups[0].Name != "Design" || is.Groups[0].Count != 1 || len(is.Groups[0].Members) != 0 || !slices.ContainsFunc(is.Grants, func(one struct {
		ID, Kind, Who, Role, Scope, Project, By string
		Until                                   time.Time
	}) bool {
		return one.Kind == "group" && one.Who == id
	}) {
		t.Errorf("Eve sees %+v and %+v", is.Groups, is.Grants)
	}
	if is := h.given(h.grace()); len(is.Groups) != 0 {
		t.Errorf("Grace sees %+v", is.Groups)
	}
	if is := h.given(h.ada()); len(is.Groups) != 1 || len(is.Groups[0].Members) != 1 || is.Groups[0].Members[0].Person != eveID || is.Groups[0].Source != "here" || is.Groups[0].By != "Ada" {
		t.Errorf("Ada sees %+v", is.Groups)
	}

	// Only whoever may change the users changes it, and puts nobody in who would get more than they have themselves.
	for _, one := range [][2]string{{"POST", "/groups"}, {"PATCH", "/groups/" + id}, {"DELETE", "/groups/" + id}} {
		h.sends(h.grace(), one[0], accessAt+one[1], map[string]any{"name": "Mine", "in": []string{h.graceID}}, 403, nil)
	}
	keeps := h.role(h.ada(), "Keeps the users", "users.change")
	h.give(h.ada(), map[string]any{"kind": "person", "who": h.graceID, "role": keeps, "scope": "all"}, 200)
	why := h.sends(h.grace(), "PATCH", accessAt+"/groups/"+id, map[string]any{"in": []string{h.graceID}}, 403, nil)
	if strings.Contains(why, "shop") || !strings.Contains(why, "You can only give what you have yourself") {
		t.Errorf("Grace hears %q", why)
	}
	h.sends(h.ada(), "PATCH", accessAt+"/groups/"+id, map[string]any{"in": []string{"p-none"}}, 404, nil)
	h.sends(h.ada(), "POST", accessAt+"/groups", map[string]any{"name": "design"}, 400, nil)

	h.sends(h.ada(), "PATCH", accessAt+"/groups/"+id, map[string]any{"name": "Designers", "in": []string{h.graceID}}, 200, nil)
	if can := book.In("shop", h.graceID); can != rights.Orders.Can() {
		t.Errorf("Grace has %q", can)
	}

	// Out of the group, and what she had open of the project is closed.
	stream := h.attaches(h.grace(), "ann")
	h.sends(h.ada(), "PATCH", accessAt+"/groups/"+id, map[string]any{"out": []string{h.graceID}}, 200, nil)
	h.closes("her terminal", stream)
	if can := book.In("shop", h.graceID); can != 0 {
		t.Errorf("Grace still has %q", can)
	}
	stream = h.attaches(eve, "ann")
	h.sends(h.ada(), "DELETE", accessAt+"/groups/"+id, nil, 200, nil)
	h.closes("Eve's terminal", stream)
	if can := book.In("shop", eveID); can != 0 {
		t.Errorf("Eve still has %q", can)
	}
	all := strings.Join(h.recordsFor(h.ada(), "?kind=people"), "\n")
	for _, line := range []string{"has made the group Design with Eve", "has given the group Design the role Builder in the project shop",
		"has renamed the group Design to Designers, and has put Grace into the group Designers", "has taken Grace out of the group Designers", "has removed the group Designers"} {
		if !strings.Contains(all, line) {
			t.Errorf("the records do not say %q:\n%s", line, all)
		}
	}
}

// attaches opens the terminal of an agent. The channel closes when that ends.
func (h *twoPeople) attaches(token, agent string) chan struct{} {
	h.t.Helper()
	door := httptest.NewServer(h.person.Handler())
	h.t.Cleanup(door.Close)
	socket, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(door.URL, "http")+"/api/v1/sessions/"+agent+"/attach?token="+token, nil)
	h.works("the terminal", err)
	_ = resp.Body.Close()
	h.t.Cleanup(func() { _ = socket.Close() })
	ends := make(chan struct{})
	go func() {
		for {
			if _, _, err := socket.ReadMessage(); err != nil {
				close(ends)
				return
			}
		}
	}()
	return ends
}

// What the sign-in of a company says about groups counts, and nothing that anybody else says.
func TestTheGroupsOfASignIn(t *testing.T) {
	s, _, _ := bareServer(t)
	issuer, _ := atACompany(t, s, "")
	key := issuertest.NewKey(t, "RS256", "two")
	issuer.Add(key)
	now := time.Now()
	comes := func(subject string, later time.Duration, groups ...string) string {
		says := map[string]any{"iat": now.Add(later).Unix()}
		if groups != nil {
			says["groups"] = groups
		}
		return key.Sign(t, nil, issuer.Says(subject, says))
	}
	sees := func(token string) (is whatIsGiven) {
		answer(t, s, token, "GET", accessAt, "", 200, &is)
		return is
	}
	ada := comes("ada", 0, "/all")
	sees(ada) // whoever comes first is the first person
	first := comes("grace", 0, "/all", "/eng")
	if is := sees(first); len(is.Groups) != 2 || is.Groups[1].Name != "/eng" || is.Groups[1].Source != "sign-in" {
		t.Fatalf("Grace is in %+v", is.Groups)
	}
	is := sees(ada)
	if len(is.Groups) != 2 || is.Groups[0].Count != 2 {
		t.Fatalf("there is %+v", is.Groups)
	}
	eng := is.Groups[1].ID
	for _, one := range [][3]string{{"PATCH", "/groups/" + eng, `{"name":"Mine"}`}, {"DELETE", "/groups/" + eng, ""}} {
		answer(t, s, ada, one[0], accessAt+one[1], one[2], 409, nil)
	}
	var role struct{ ID string }
	answer(t, s, ada, "POST", accessAt+"/roles", `{"name":"Runs it","can":["installation.change"]}`, 201, &role)
	answer(t, s, ada, "POST", accessAt+"/grants", `{"kind":"group","who":"`+eng+`","role":"`+role.ID+`","scope":"all"}`, 200, nil)
	if can := sees(first).Can; !slices.Equal(can, []string{"installation.change"}) {
		t.Errorf("by her group she can %v", can)
	}

	// Another header, and a sign-in that somebody else has signed, say nothing.
	for _, header := range []string{"X-Forwarded-Groups", "X-Auth-Request-Groups", "Groups"} {
		r := httptest.NewRequest("GET", accessAt, nil)
		r.Header.Set("Authorization", "Bearer "+comes("eve", 0))
		r.Header.Set(header, "/eng")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 200 || strings.Contains(w.Body.String(), "/eng") {
			t.Errorf("%s: %d %s", header, w.Code, w.Body)
		}
	}
	strange := issuertest.NewKey(t, "RS256", "two")
	answer(t, s, strange.Sign(t, nil, issuer.Says("eve", map[string]any{"groups": []string{"/eng"}})), "GET", accessAt, "", 401, nil)

	// The next sign-in says that she is not in it any more. The one of before changes that no more.
	if is := sees(comes("grace", 10*time.Second, "/all")); len(is.Can) != 0 || len(is.Groups) != 1 {
		t.Errorf("she still can %v in %+v", is.Can, is.Groups)
	}
	if can := sees(first).Can; len(can) != 0 {
		t.Errorf("with the sign-in of before she can %v", can)
	}
	if is := sees(comes("grace", 20*time.Second)); len(is.Groups) != 0 {
		t.Errorf("it says nothing of groups, and she is in %+v", is.Groups)
	}
}

// ─── a new user ──────────────────────────────────────────────────

// whatComes is what somebody has by all that is given to them.
type whatComes struct {
	Can      []string
	Projects []struct {
		Name string
		Can  []string
	}
	Others  int
	Devices []struct {
		What  string
		Phone bool
	}
}

func (h *twoPeople) of(token, kind, who string, code int) (is whatComes) {
	h.t.Helper()
	answer(h.t, h.person, token, "GET", accessAt+"/of?kind="+kind+"&who="+who, "", code, &is)
	return is
}

// A new user finds all that was given to them when they come in, and until then nobody has any of it.
func TestANewUser(t *testing.T) {
	h := ownProjects(t, "link")
	h.keepsHistory()
	keeps := h.role(h.ada(), "Keeps the users", "users.change")
	h.give(h.ada(), map[string]any{"kind": "person", "who": h.graceID, "role": keeps, "scope": "all"}, 200)
	design := h.group(h.ada(), "Design")
	h.give(h.ada(), map[string]any{"kind": "group", "who": design, "role": "looks", "scope": "project", "project": "shop"}, 200)
	book := h.person.rt.Rights()
	type link struct{ ID, Code, Link string }
	in := func(role, project string) map[string]any {
		return map[string]any{"role": role, "scope": "project", "project": project}
	}
	comes := func(code string) (token string, status int) {
		w := answer(t, h.person, "", "POST", "/api/v1/people/come-in", `{"code":"`+code+`"}`, 0, nil)
		var is struct{ Token string }
		_ = json.Unmarshal(w.Body.Bytes(), &is)
		return is.Token, w.Code
	}

	// Nobody who may not change the users makes one, and nobody gives what they have not. Nothing of a refused one stays.
	eve, _ := h.third("Eve")
	h.sends(eve, "POST", "/api/v1/people", map[string]any{"name": "Zoe"}, 403, nil)
	before := len(h.person.People.List())
	for _, one := range []map[string]any{
		{"name": "Zoe", "grants": []any{in("looks", "bakery"), in("looks", "shop")}},
		{"name": "Zoe", "groups": []string{design}},
		{"name": "Zoe", "grants": []any{map[string]any{"role": "looks", "scope": "all"}}},
	} {
		if why := h.sends(h.grace(), "POST", "/api/v1/people", one, 403, nil); strings.Contains(why, "shop") {
			t.Errorf("Grace hears %q", why)
		}
	}
	h.sends(h.grace(), "POST", "/api/v1/people", map[string]any{"name": "Ada"}, 409, nil)
	h.sends(h.grace(), "POST", "/api/v1/people", map[string]any{"name": "Zoe", "mail": "no address"}, 409, nil)
	if now := len(h.person.People.List()); now != before || len(h.person.People.Links()) != 0 {
		t.Errorf("there are %d users and the links %+v", now, h.person.People.Links())
	}

	// Ada makes one, who is in the list and has nothing yet.
	var zoe link
	h.sends(h.ada(), "POST", "/api/v1/people", map[string]any{"name": "Zoe", "mail": "zoe@example.com", "groups": []string{design},
		"grants": []any{in("orders", "shop"), map[string]any{"role": keeps, "scope": "all"}}}, 201, &zoe)
	if book.In("shop", zoe.ID) != 0 || book.Here(zoe.ID) != 0 {
		t.Errorf("before she is here she has %q and %q", book.In("shop", zoe.ID), book.Here(zoe.ID))
	}
	if is := h.of(h.ada(), "person", zoe.ID, 200); !slices.Equal(is.Can, []string{"users.change"}) || len(is.Projects) != 1 || is.Projects[0].Name != "shop" || len(is.Devices) != 0 {
		t.Errorf("what comes of it is %+v", is)
	}
	// Grace may change users. What is in the shop she is not told, and being Zoe would give it to her.
	if is := h.of(h.grace(), "person", zoe.ID, 200); len(is.Projects) != 0 || is.Others != 1 {
		t.Errorf("Grace is told %+v", is)
	}
	h.of(eve, "person", zoe.ID, 403)
	h.of(eve, "group", design, 403)
	if why := h.sends(h.grace(), "POST", "/api/v1/people/links", map[string]any{"for": zoe.ID}, 403, nil); strings.Contains(why, "shop") {
		t.Errorf("Grace hears %q", why)
	}
	h.sends(eve, "POST", "/api/v1/people/links", map[string]any{"for": zoe.ID}, 403, nil)
	h.sends(h.grace(), "POST", "/api/v1/people/links", map[string]any{"for": h.adaID()}, 403, nil)
	h.sends(h.ada(), "POST", "/api/v1/people/"+zoe.ID+"/block", nil, 409, nil)

	// With the first of her links somebody is her, and the other one lets nobody in.
	var other link
	h.sends(h.ada(), "POST", "/api/v1/people/links", map[string]any{"for": zoe.ID}, 201, &other)
	token, status := comes(zoe.Code)
	if status != 201 {
		t.Fatalf("she does not come in: %d", status)
	}
	if _, status := comes(other.Code); status == 201 {
		t.Error("the other link makes somebody else her")
	}
	if can := book.In("shop", zoe.ID); can != rights.Orders.Can() {
		t.Errorf("now she has %q", can)
	}
	if is := h.of(token, "person", zoe.ID, 200); len(is.Devices) != 1 || len(is.Projects) != 1 {
		t.Errorf("she is told %+v", is)
	}
	h.of(token, "group", design, 200)

	// Grace makes one with what she has to give, and only as long as he has nothing else she makes another link for him.
	var max link
	h.sends(h.grace(), "POST", "/api/v1/people", map[string]any{"name": "Max", "grants": []any{in("looks", "bakery")}}, 201, &max)
	h.sends(h.grace(), "POST", "/api/v1/people/links", map[string]any{"for": max.ID}, 201, nil)
	h.sends(h.grace(), "PATCH", "/api/v1/people/"+max.ID, map[string]any{"name": "Maxim", "mail": "max@example.com"}, 200, nil)
	h.sends(h.grace(), "PATCH", "/api/v1/people/"+h.adaID(), map[string]any{"name": "Nobody"}, 409, nil)
	h.sends(eve, "PATCH", "/api/v1/people/"+max.ID, map[string]any{"name": "Nobody"}, 403, nil)
	h.sends(h.grace(), "DELETE", "/api/v1/people/"+max.ID, nil, 200, nil)
	if _, status := comes(max.Code); status == 201 {
		t.Error("his link lets him in, and he is removed")
	}
	if who := book.Of("bakery", max.ID); who != 0 || h.person.People.NameOf(max.ID) == "Maxim" {
		t.Errorf("something of him stays: %q", who)
	}

	all := strings.Join(h.recordsFor(h.ada(), "?kind=people"), "\n")
	for _, line := range []string{"has given Zoe the role Builder in the project shop", "has made a user of Zoe, with the role Keeps the users", "a place in the group Design", "has given Max the name Maxim"} {
		if !strings.Contains(all, line) {
			t.Errorf("the records do not say %q:\n%s", line, all)
		}
	}
	if strings.Contains(all, "@example.com") {
		t.Errorf("the records hold an address:\n%s", all)
	}
}

// Where a company signs in there is no link: what somebody gets waits for their address.
func TestANewUserOfACompany(t *testing.T) {
	h := ownProjects(t, "company")
	h.keepsHistory()
	h.sends(h.ada(), "POST", "/api/v1/people", map[string]any{"mail": "zoe@example.com"}, 400, nil)
	h.sends(h.ada(), "POST", "/api/v1/people", map[string]any{"mail": "zoe", "grants": []any{map[string]any{"role": "looks", "scope": "all"}}}, 400, nil)
	var is struct{ ID, Code string }
	h.sends(h.ada(), "POST", "/api/v1/people", map[string]any{"mail": "Zoe@example.com", "grants": []any{map[string]any{"role": "looks", "scope": "project", "project": "shop"}}}, 201, &is)
	if is.ID != "zoe@example.com" || is.Code != "" {
		t.Errorf("it answers %+v", is)
	}
	if got := h.of(h.ada(), "mail", is.ID, 200); len(got.Projects) != 1 {
		t.Errorf("what will come of it is %+v", got)
	}
	h.sends(h.grace(), "DELETE", accessAt+"/mail/"+is.ID, nil, 403, nil)
	h.sends(h.ada(), "DELETE", accessAt+"/mail/"+is.ID, nil, 200, nil)
	h.sends(h.ada(), "DELETE", accessAt+"/mail/"+is.ID, nil, 404, nil)
	if slices.ContainsFunc(h.given(h.ada()).Grants, func(one struct {
		ID, Kind, Who, Role, Scope, Project, By string
		Until                                   time.Time
	}) bool {
		return one.Kind == "mail"
	}) {
		t.Error("something still waits for her")
	}
	all := strings.Join(h.recordsFor(h.ada(), "?kind=people"), "\n")
	if strings.Contains(strings.ToLower(all), "zoe@") || !strings.Contains(all, "has given somebody who has not signed in yet the role Viewer in the project shop") {
		t.Errorf("the records say %s", all)
	}
}
