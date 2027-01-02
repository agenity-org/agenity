package runtimehttp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

type aLibrary struct {
	Artifacts []anArtifact
	Next      string
	Kinds     []artifacts.Kind
	Programs  []program
	Total     int
}

func (l aLibrary) titles() (all []string) {
	for _, a := range l.Artifacts {
		all = append(all, a.Title)
	}
	return all
}

type anOpenOne struct {
	Artifact anArtifact
	Versions []artifacts.Version
	Used     []used
	May      struct {
		Raise             string
		Me, Order, Remove bool
	}
}

func (h *twoPeople) library(token, query string) (got aLibrary) {
	h.t.Helper()
	answer(h.t, h.person, token, "GET", "/api/v1/artifacts?"+query, "", 200, &got)
	return got
}

func (h *twoPeople) opens(token, id string) (got anOpenOne) {
	h.t.Helper()
	answer(h.t, h.person, token, "GET", "/api/v1/artifacts/"+id, "", 200, &got)
	return got
}

// presses sends what one of them presses, and gives the thing as it is then.
func (h *twoPeople) presses(token, id, what, body string, code int) (is anArtifact, wrong string) {
	h.t.Helper()
	var got struct {
		Artifact anArtifact
		Error    string
	}
	answer(h.t, h.person, token, "POST", "/api/v1/artifacts/"+id+"/"+what, body, code, &got)
	return got.Artifact, got.Error
}

// isNone checks that this one gets for the thing on every way letter for letter what they get for one that never was.
func (h *twoPeople) isNone(who, token, id string) {
	h.t.Helper()
	const never = "art-0193f5e2-0000-7000-8000-000000000000"
	for _, way := range []string{"GET ", "GET /versions/1/files/0", "GET /versions/1/picture", `POST /keep {"for":"project"}`, `POST /keep {"for":"me"}`, `POST /keep {"for":"nobody"}`, `POST /current {"version":1}`, `POST /raise {"to":"org"}`, `POST /raise {"to":"org","yes":true}`, "DELETE "} {
		method, rest, _ := strings.Cut(way, " ")
		path, body, _ := strings.Cut(rest, " ")
		var got [2]string
		for i, of := range []string{id, never} {
			is := answer(h.t, h.person, token, method, "/api/v1/artifacts/"+of+path, body, 0, nil)
			got[i] = fmt.Sprint(is.Code, is.Body)
		}
		if got[0] != got[1] || !strings.HasPrefix(got[0], "404") {
			h.t.Errorf("%s gets for %s %s, and for what never was %s", who, way, got[0], got[1])
		}
	}
}

func aPainting(t *testing.T, wide int) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, wide, 400))); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

const ofSales = "<!doctype html><html><head><title>Sales in November</title></head><body><h1>Sales</h1><p>The three shops sold more than in October, %s.</p><script>steal()</script></body></html>"

// makes lets an agent make something out of files that lie in its folder now.
func (h *twoPeople) makes(agent string, m runtime.Made, files map[string]string) artifacts.Artifact {
	h.t.Helper()
	there := map[string]string{}
	for name, content := range files {
		there[filepath.Join(h.repos, "a", name)] = content
	}
	h.lays(there)
	a, _, not, err := h.rt.Makes(h.t.Context(), agent, m)
	if err != nil || len(not) > 0 {
		h.t.Fatalf("%s makes %v: %v, %q", agent, m.Files, err, not)
	}
	return a
}

// aLibraryOfTwo is the shop of Ada with ann, in which dora works for Grace. Their files lie in one folder.
func aLibraryOfTwo(t *testing.T) *theLibrary {
	t.Helper()
	h := newLibrary(t, "link")
	h.looksInto(filepath.Join(h.repos, "a"))
	return h
}

// What an agent makes lies in the Library of its project, with its versions. Everybody in the project sees it there, takes
// its files along and says which version counts, and whoever had it made throws it out. A browser runs nothing of it.
func TestWhatAgentsMakeLiesInTheLibrary(t *testing.T) {
	h := aLibraryOfTwo(t)
	news, stop := h.person.library.subscribe(allTeams)
	defer stop()
	report := h.makes("ann", runtime.Made{Files: []string{"sales.html"}, Ticket: 2, Says: "As you wanted it."}, map[string]string{"sales.html": fmt.Sprintf(ofSales, "the small one the most")})
	select {
	case <-news:
	default:
		t.Error("no page hears that there is something new")
	}
	h.makes("ann", runtime.Made{Files: []string{"sales.html"}, Replaces: report.ID}, map[string]string{"sales.html": fmt.Sprintf(ofSales, "the big one the least")})
	h.makes("dora", runtime.Made{Files: []string{"shops.png"}, Title: "The three shops"}, map[string]string{"shops.png": aPainting(t, 1200)})
	h.makes("dora", runtime.Made{Files: []string{"prices.csv"}, Title: "Prices"}, map[string]string{"prices.csv": "cake,price\nsimit,2\nbaklava,3\n"})

	for who, token := range map[string]string{"Ada": h.ada(), "Grace": h.grace()} {
		all := h.library(token, "level=project&team=shop")
		same(t, who+" sees", all.titles(), "Prices", "The three shops", "Sales in November")
		if all.Total != 3 || all.Next != "" || !slices.Equal(all.Kinds, []artifacts.Kind{artifacts.Page, artifacts.Picture, artifacts.Table}) || len(all.Programs) != 1 || all.Programs[0].Name == "" {
			t.Errorf("%s: %+v", who, all)
		}
		if p := all.Artifacts[0]; len(p.Look.Rows) != 3 || p.Agent != "dora" || p.Stays != "" || p.Asked {
			t.Errorf("a tile: %+v", p)
		}
	}
	for query, want := range map[string]string{
		"level=project&team=shop&kind=picture": "The three shops", "level=project&team=shop&q=NOVEMBER": "Sales in November", "ticket=2&team=shop": "Sales in November",
		"team=shop&agent=" + report.By: "Sales in November", "level=project&team=other": "", "level=org": "", "level=me": "", "q=%25": "",
	} {
		if got := h.library(h.ada(), query); strings.Join(got.titles(), "|") != want {
			t.Errorf("%s: %q, want %q", query, got.titles(), want)
		}
	}
	// By a kind there are fewer, and the choice of the kinds stays.
	if few := h.library(h.ada(), "team=shop&kind=picture"); few.Total != 1 || len(few.Kinds) != 3 {
		t.Errorf("of one kind: %+v", few)
	}
	// Page by page, each one once.
	var seen []string
	for next, n := "", 0; n < 4; n++ {
		page := h.library(h.ada(), "team=shop&limit=1&before="+next)
		if seen = append(seen, page.titles()...); page.Next == "" {
			break
		}
		next = page.Next
	}
	same(t, "page by page", seen, "Prices", "The three shops", "Sales in November")

	is := h.opens(h.grace(), report.ID)
	if is.Artifact.Version != 2 || len(is.Versions) != 2 || is.Versions[0].N != 2 || is.Versions[1].Says != "As you wanted it." || is.Versions[0].Path != "sales.html" || is.May.Raise != "asks" ||
		!slices.Contains(is.Used, used{Kind: "ticket", Team: "shop", Number: 2}) {
		t.Errorf("opened: %+v", is)
	}
	address := "/api/v1/artifacts/" + report.ID
	for n, want := range map[int]string{1: "the small one the most", 2: "the big one the least"} {
		file := answer(t, h.person, h.grace(), "GET", fmt.Sprintf("%s/versions/%d/files/0", address, n), "", 200, nil)
		if head := file.Header(); !strings.Contains(file.Body.String(), want) || head.Get("Content-Type") != "application/octet-stream" || head.Get("X-Content-Type-Options") != "nosniff" ||
			head.Get("Content-Security-Policy") != "sandbox; default-src 'none'" || !strings.HasPrefix(head.Get("Content-Disposition"), "attachment") {
			t.Errorf("version %d: %v %s", n, head, file.Body)
		}
	}
	for _, none := range []string{"/versions/3/files/0", "/versions/1/files/1", "/versions/1/files/-1", "/versions/1/files/x", "/versions/x/files/0", "/versions/1/picture", "/versions/9/picture"} {
		answer(t, h.person, h.ada(), "GET", address+none, "", 404, nil)
	}
	picture := h.library(h.ada(), "team=shop&kind=picture").Artifacts[0]
	small := answer(t, h.person, h.ada(), "GET", "/api/v1/artifacts/"+picture.ID+"/versions/1/picture", "", 200, nil)
	if of, kind, err := image.DecodeConfig(small.Body); !picture.Look.Picture || err != nil || kind != "png" || of.Width > 640 || small.Header().Get("Content-Type") != "image/png" || small.Header().Get("Content-Security-Policy") != "sandbox; default-src 'none'" {
		t.Errorf("the small picture: %v %v %v %v", of, kind, err, small.Header())
	}

	if one, _ := h.presses(h.grace(), report.ID, "current", `{"version":1}`, 200); one.Version != 1 || one.Last != 2 {
		t.Errorf("another version counts: %+v", one)
	}
	h.presses(h.grace(), report.ID, "current", `{"version":7}`, 404)
	h.presses(h.grace(), report.ID, "keep", `{"for":"everybody"}`, 400)
	answer(t, h.person, h.grace(), "DELETE", address, "", 403, nil) // it was made for Ada
	answer(t, h.person, h.ada(), "DELETE", address, "", 200, nil)
	h.isNone("Ada", h.ada(), report.ID)
	same(t, "what is left", h.library(h.ada(), "team=shop").titles(), "Prices", "The three shops")
}

// What a person has asked for waits until they say where it shall stay. Until then nobody else learns that it is there. They
// say it once, at the thing or at the message about it. For the project it goes into the repository, and for everybody only the first person says yes.
func TestItWaitsForWhoeverAskedForIt(t *testing.T) {
	h := aLibraryOfTwo(t)
	shows := func(agent, token, says string) (item foryou.Item) {
		t.Helper()
		h.agent(agent, "look", says, "files="+map[string]string{"ann": "ring.html", "dora": "moon.html"}[agent], "ticket=2")
		if _, look := h.forYouOf(token); len(look) == 1 && look[0].Artifact != nil {
			return look[0]
		}
		_, look := h.forYouOf(token)
		t.Fatalf("%s shows nothing that waits: %+v", agent, look)
		return item
	}
	h.lays(map[string]string{filepath.Join(h.repos, "a", "ring.html"): fmt.Sprintf(ofSales, "with a starfish")})
	item := shows("ann", h.ada(), "The ring page.")
	id := item.Artifact.ID
	if is := h.opens(h.ada(), id); is.Artifact.Stays != "" || !is.Artifact.Asked || is.May.Raise != "" || !slices.ContainsFunc(is.Used, func(u used) bool { return u.Kind == "message" && u.ID == item.ID && u.With == "ann" }) {
		t.Errorf("it waits for Ada: %+v", is)
	}
	h.isNone("Grace", h.grace(), id)
	if got := h.library(h.grace(), "team=shop"); got.Total != 0 || len(got.Artifacts)+len(got.Kinds)+len(got.Programs) != 0 {
		t.Errorf("Grace sees what waits for Ada: %+v", got)
	}

	// Shown once more it is a new version, and Ada is asked once.
	h.lays(map[string]string{filepath.Join(h.repos, "a", "ring.html"): fmt.Sprintf(ofSales, "with a starfish and pearls")})
	if again := shows("ann", h.ada(), "Now with pearls."); again.Artifact.ID != id || again.Artifact.Version != 2 {
		t.Errorf("shown again: %+v", again.Artifact)
	}
	h.presses(h.ada(), id, "raise", `{"to":"org"}`, 409)

	kept, wrong := h.presses(h.ada(), id, "keep", `{"for":"project"}`, 200)
	if kept.Stays != string(artifacts.Project) || kept.Where != "docs/kept/ring.html" || kept.Link == "" || !strings.Contains(h.git.Files()["docs/kept/ring.html"], "pearls") {
		t.Errorf("kept for the project: %+v %s %q", kept, wrong, h.git.Files())
	}
	if message := h.git.Commits()[len(h.git.Commits())-1]; !strings.Contains(message, "“Now with pearls.”\n\nMade-by: ann\nTicket: #2\nShown-in: msg-") {
		t.Errorf("the commit: %s", message)
	}
	if _, look := h.forYouOf(h.ada()); len(look) != 0 {
		t.Errorf("Ada is asked twice: %+v", look)
	}
	if is := h.opens(h.grace(), id); len(is.Versions) != 2 || !slices.ContainsFunc(is.Used, func(u used) bool { return u.Kind == "repository" && u.Where == "docs/kept/ring.html" }) || slices.ContainsFunc(is.Used, func(u used) bool { return u.Kind == "message" }) {
		t.Errorf("Grace opens it then: %+v", is)
	}

	if _, wrong := h.presses(h.grace(), id, "keep", `{"for":"me"}`, 409); !strings.Contains(wrong, "belongs to the project") || h.opens(h.grace(), id).May.Me || !h.opens(h.ada(), id).May.Me {
		t.Errorf("Grace takes away from everybody what was made for Ada: %q", wrong)
	}

	// For everybody. Grace asks for it, and Ada gives it.
	if asks, _ := h.presses(h.grace(), id, "raise", `{"to":"org"}`, 200); asks.Level != artifacts.Project || asks.Wants == nil || asks.Wants.By != "" {
		t.Errorf("Grace asks: %+v", asks)
	}
	h.presses(h.grace(), id, "raise", `{"to":"org","yes":true}`, 403)
	h.presses(h.grace(), id, "raise", `{"to":"moon"}`, 400)
	if wants := h.library(h.ada(), "wants=org"); len(wants.Artifacts) != 1 || wants.Artifacts[0].Wants.By != "Grace" {
		t.Errorf("Ada reads who asks: %+v", wants.Artifacts)
	}
	if no, _ := h.presses(h.ada(), id, "raise", `{"yes":false}`, 200); no.Wants != nil || no.Level != artifacts.Project {
		t.Errorf("Ada says no: %+v", no)
	}
	if yes, _ := h.presses(h.ada(), id, "raise", `{"version":2}`, 200); yes.Level != artifacts.Organization {
		t.Errorf("Ada gives it to everybody: %+v", yes)
	}
	same(t, "for everybody", h.library(h.grace(), "level=org&team=other").titles(), "Sales in November")

	// For herself.
	h.lays(map[string]string{filepath.Join(h.repos, "a", "moon.html"): strings.ReplaceAll(fmt.Sprintf(ofSales, "with a moonbeam"), "Sales", "Moon")})
	hers := shows("dora", h.grace(), "For the moon.").Artifact.ID
	if is, _ := h.presses(h.grace(), hers, "keep", `{"for":"me"}`, 200); is.Level != artifacts.Mine || is.ID != hers {
		t.Errorf("Grace has it for herself: %+v", is)
	}
	if _, look := h.forYouOf(h.grace()); len(look) != 0 {
		t.Errorf("Grace is asked twice: %+v", look)
	}
	h.isNone("Ada", h.ada(), hers)
	h.nobodyElse("Ada", h.ada(), "moonbeam", hers)
	same(t, "of Grace", h.library(h.grace(), "level=me").titles(), "Moon in November")
	same(t, "of Ada", h.library(h.ada(), "level=me").titles())
	h.agent("dora", "look", "Once more.", "files=moon.html")
	h.lays(map[string]string{filepath.Join(h.repos, "a", "moon.html"): strings.ReplaceAll(fmt.Sprintf(ofSales, "with two moonbeams"), "Sales", "Moon")})
	h.agent("dora", "look", "Two of them.", "files=moon.html")
	if _, look := h.forYouOf(h.grace()); len(look) != 0 {
		t.Errorf("Grace has said where it stays, and is asked again: %+v", look)
	}
	is := h.opens(h.grace(), hers)
	if len(is.Versions) != 2 || is.Artifact.Version != 2 || is.May.Raise != "" {
		t.Errorf("Grace opens hers: %+v", is)
	}
	for n, want := range map[int]string{1: "with a moonbeam", 2: "with two moonbeams"} {
		if file := answer(t, h.person, h.grace(), "GET", fmt.Sprintf("/api/v1/artifacts/%s/versions/%d/files/0", hers, n), "", 200, nil); !strings.Contains(file.Body.String(), want) {
			t.Errorf("her version %d: %s", n, file.Body)
		}
	}
	if first, _ := h.presses(h.grace(), hers, "current", `{"version":1}`, 200); first.Version != 1 {
		t.Errorf("her first version counts: %+v", first)
	}
	h.presses(h.grace(), hers, "keep", `{"for":"project"}`, 409)
	h.presses(h.grace(), hers, "raise", `{}`, 409)
	answer(t, h.person, h.grace(), "DELETE", "/api/v1/artifacts/"+hers, "", 200, nil)
	h.isNone("Grace", h.grace(), hers)

	// Not at all.
	h.lays(map[string]string{filepath.Join(h.repos, "a", "moon.html"): strings.ReplaceAll(fmt.Sprintf(ofSales, "with a comet"), "Sales", "Comet")})
	never := shows("dora", h.grace(), "A comet.")
	answer(t, h.person, h.grace(), "POST", "/api/v1/for-you/"+never.ID+"/keep", `{"for":"nobody"}`, 200, nil)
	h.isNone("Grace", h.grace(), never.Artifact.ID)
}

// Without a repository at a Git server the Library is the place of the project, and nobody is told to keep it for themselves.
func TestAProjectWithoutAGitServerKeepsItInTheLibrary(t *testing.T) {
	h := aLibraryOfTwo(t)
	a, _, err := h.rt.Artifacts().Add(t.Context(), artifacts.New{Team: "shop", From: "ann", Program: "codex", How: artifacts.ByTool, Title: "Opening hours", Asked: true,
		Files: []artifacts.Incoming{{Name: "hours.md", Content: []byte("# Opening hours\n\nFrom seven to six.\n")}}})
	if err != nil {
		t.Fatal(err)
	}
	before := len(h.git.Commits())
	h.isNone("Grace", h.grace(), a.ID)
	if kept, wrong := h.presses(h.ada(), a.ID, "keep", `{"for":"project"}`, 200); kept.Stays != string(artifacts.Project) || kept.Where != "" || len(h.git.Commits()) != before {
		t.Errorf("kept without a repository: %+v %s", kept, wrong)
	}
	if is := h.opens(h.grace(), a.ID); is.Artifact.Title != "Opening hours" {
		t.Errorf("Grace sees %+v", is)
	}
	// It is there already: whoever wants it in the repository hears why it is not.
	if _, wrong := h.presses(h.ada(), a.ID, "keep", `{"for":"project"}`, 422); !strings.Contains(wrong, "It stays here") {
		t.Errorf("once more: %q", wrong)
	}
}

// What somebody has kept before there was a library stands beside the rest, as its first version.
func TestWhatWasKeptBeforeIsThere(t *testing.T) {
	h := aLibraryOfTwo(t)
	if err := h.rt.Own().Keep("", own.Thing{ID: "msg-1", Text: "A cake.\nWith cream.", Team: "shop", From: "ann", Ticket: 3, Files: []own.File{{Name: "cake.png"}, {Name: "cream.txt"}}}, [][]byte{[]byte(aPainting(t, 900)), []byte("cream")}); err != nil {
		t.Fatal(err)
	}
	all := h.library(h.ada(), "level=me")
	if len(all.Artifacts) != 1 || all.Total != 1 {
		t.Fatalf("Ada has %+v", all)
	}
	if a := all.Artifacts[0]; a.Title != "A cake." || a.Kind != artifacts.Picture || !a.Look.Picture || a.Version != 1 || a.Ticket != 3 {
		t.Errorf("a tile: %+v", a)
	}
	if is := h.opens(h.ada(), "msg-1"); len(is.Versions) != 1 || len(is.Versions[0].Files) != 2 {
		t.Errorf("opened: %+v", is)
	}
	if file := answer(t, h.person, h.ada(), "GET", "/api/v1/artifacts/msg-1/versions/1/files/1", "", 200, nil); file.Body.String() != "cream" {
		t.Errorf("its second file: %q", file.Body)
	}
	answer(t, h.person, h.ada(), "GET", "/api/v1/artifacts/msg-1/versions/1/picture", "", 200, nil)
	h.isNone("Grace", h.grace(), "msg-1")
}

// Without a database there is no library, and the page hears that.
func TestWithoutALibrary(t *testing.T) {
	h := newTalkersIn(t, false)
	var got struct{ Error string }
	rec := h.ask(h.page().ServeHTTP, http.MethodGet, "/api/v1/artifacts", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusServiceUnavailable || got.Error == "" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// What is made in a project is only there for whoever is in it, and whoever is does with it what they may do in that project.
// It goes along when the project gets another name. What was given to everybody says nothing of a project of others.
func TestWhatIsMadeStaysInItsProject(t *testing.T) {
	h := ownProjects(t, "link")
	gitIn(t, filepath.Join(h.repos, "a"), "init", "-q")
	h.starts(h.graceID, "bakery", "eve", map[string]any{})
	h.looksInto(filepath.Join(h.repos, "a"))
	sales := func(words string) map[string]string {
		return map[string]string{"walrus.html": fmt.Sprintf(ofSales, words)}
	}
	id := h.makes("ann", runtime.Made{Files: []string{"walrus.html"}, Ticket: 2, Says: "Drawn for the ostrich."}, sales("in the shop")).ID
	path := "/api/v1/artifacts/" + id
	may := func(token, id string) string {
		is := h.opens(token, id).May
		return fmt.Sprintf("%q %v %v", is.Raise, is.Order, is.Remove)
	}
	refuses := func(who, token, id string, ways ...string) {
		t.Helper()
		for _, way := range ways {
			method, rest, _ := strings.Cut(way, " ")
			at, body, _ := strings.Cut(rest, " ")
			answer(t, h.person, token, method, "/api/v1/artifacts/"+id+at, body, 403, nil)
		}
		if h.opens(token, id).Artifact.Version == 0 {
			t.Errorf("%s does not see it any more", who)
		}
	}
	hasNone := func(who, token string, queries ...string) {
		t.Helper()
		for _, query := range queries {
			if got := h.library(token, query); got.Total != 0 || len(got.Artifacts)+len(got.Kinds)+len(got.Programs) != 0 {
				t.Errorf("%s gets for %q: %+v", who, query, got)
			}
		}
	}

	// Grace is not in the shop.
	h.isNone("Grace", h.grace(), id)
	hasNone("Grace", h.grace(), "", "level=project", "level=org", "level=me", "wants=org", "ticket=2", "q=sales")
	if of, never := h.asksTeam(h.grace(), "shop"), h.asksTeam(h.grace(), "nowhere"); strings.ReplaceAll(of, "shop", "nowhere") != never || !strings.HasPrefix(never, "404") {
		t.Errorf("for the shop she gets %s, and for what never was %s", of, never)
	}

	// Who looks sees it and takes it along. Who orders work changes it, and takes out what was made for them.
	h.lets("shop", h.graceID, rights.Looks)
	same(t, "Grace looks", h.library(h.grace(), "team=shop").titles(), "Sales in November")
	same(t, "Grace looks at all", h.library(h.grace(), "").titles(), "Sales in November")
	answer(t, h.person, h.grace(), "GET", path+"/versions/1/files/0", "", 200, nil)
	if got := may(h.grace(), id); got != `"" false false` {
		t.Errorf("Grace, who looks, may %s", got)
	}
	refuses("Grace", h.grace(), id, `POST /current {"version":1}`, `POST /keep {"for":"project"}`, `POST /keep {"for":"nobody"}`, `POST /raise {"to":"org"}`, `POST /raise {"to":"org","yes":true}`, "DELETE ")
	h.lets("shop", h.graceID, rights.Orders)
	h.presses(h.grace(), id, "current", `{"version":1}`, 200)
	if got := may(h.grace(), id); got != `"asks" true false` {
		t.Errorf("Grace, who orders work, may %s", got)
	}
	refuses("Grace", h.grace(), id, `POST /keep {"for":"nobody"}`, `POST /raise {"to":"org","yes":false}`, "DELETE ")

	// Ada is the first person, and not in the bakery. She only sees what somebody wants to give to everybody.
	h.lays(map[string]string{filepath.Join(h.repos, "a", "rolls.html"): strings.ReplaceAll(fmt.Sprintf(ofSales, "with a pelican"), "Sales", "Rolls")})
	rolls, _, _, err := h.rt.Makes(t.Context(), "eve", runtime.Made{Files: []string{"rolls.html"}, Ticket: 9, Says: "For the pelican."})
	h.works("the rolls", err)
	h.isNone("Ada", h.ada(), rolls.ID)
	hasNone("Ada", h.ada(), "wants=org", "q=rolls", "level=org")
	if got := may(h.grace(), rolls.ID); got != `"asks" true true` {
		t.Errorf("Grace may with her own %s", got)
	}
	h.presses(h.grace(), rolls.ID, "raise", `{"to":"org"}`, 200)
	same(t, "somebody wants to give", h.library(h.ada(), "wants=org").titles(), "Rolls in November")
	if got := may(h.ada(), rolls.ID); got != `"gives" false false` {
		t.Errorf("Ada may with what Grace wants to give %s", got)
	}
	refuses("Ada", h.ada(), rolls.ID, `POST /current {"version":1}`, `POST /keep {"for":"project"}`, "DELETE ")
	if no := answer(t, h.person, h.ada(), "POST", "/api/v1/artifacts/"+rolls.ID+"/raise", `{"yes":false}`, 200, nil).Body.String(); !strings.Contains(no, `"gone":true`) {
		t.Errorf("Ada says no, and gets %s", no)
	}
	h.isNone("Ada", h.ada(), rolls.ID)
	h.presses(h.grace(), rolls.ID, "raise", `{"to":"org"}`, 200)
	h.presses(h.ada(), rolls.ID, "raise", `{"yes":true,"version":1}`, 200)
	for _, at := range []string{"/api/v1/artifacts?level=org", "/api/v1/artifacts/" + rolls.ID} {
		if hers, adas := answer(t, h.person, h.grace(), "GET", at, "", 200, nil).Body.String(), answer(t, h.person, h.ada(), "GET", at, "", 200, nil).Body.String(); !strings.Contains(hers, "bakery") ||
			!strings.Contains(adas, "Rolls in November") || strings.Contains(adas, "bakery") || strings.Contains(adas, "eve\"") || strings.Contains(adas, `:9`) || strings.Contains(adas, "For the pelican") {
			t.Errorf("%s says to Ada %s\nand to Grace %s", at, adas, hers)
		}
	}
	answer(t, h.person, h.ada(), "GET", "/api/v1/artifacts/"+rolls.ID+"/versions/1/files/0", "", 200, nil)
	if got := may(h.ada(), rolls.ID); got != `"" true true` {
		t.Errorf("Ada may with what is for everybody %s", got)
	}
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/artifacts/"+rolls.ID, "", 200, nil)
	h.isNone("Grace", h.grace(), rolls.ID)

	// Another name for the project.
	h.starts(h.graceID, "shop", "dora", map[string]any{})
	h.lays(map[string]string{filepath.Join(h.repos, "a", "moon.html"): strings.ReplaceAll(fmt.Sprintf(ofSales, "with a moonbeam"), "Sales", "Moon")})
	h.agent("dora", "look", "For the moon.", "files=moon.html")
	answer(t, h.person, h.ada(), "PATCH", "/api/v1/teams/shop", `{"new_name":"hats"}`, 200, nil)
	same(t, "under its new name, for Ada", h.library(h.ada(), "team=hats").titles(), "Sales in November")
	same(t, "and for Grace", h.library(h.grace(), "team=hats").titles(), "Moon in November", "Sales in November")

	// Grace is let go. What waited for her word stays with the project, and Ada says where it goes.
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/teams/hats/people?who="+h.graceID, "", 200, nil)
	h.isNone("Grace", h.grace(), id)
	hasNone("Grace", h.grace(), "")
	same(t, "after Grace has gone", h.library(h.ada(), "team=hats").titles(), "Moon in November", "Sales in November")
}

// The phone shows what was made in the projects of its person, with what lies in it, and for all else what it says of something
// that never was. Whether somebody has connected documents to a project is heard by nobody outside of it (docs/adr/0089).
func TestWhatIsMadeOnAPhone(t *testing.T) {
	h := ownProjects(t, "link")
	gitIn(t, filepath.Join(h.repos, "a"), "init", "-q")
	h.looksInto(filepath.Join(h.repos, "a"))
	id := h.makes("ann", runtime.Made{Files: []string{"counter.png", "flour.csv"}, Ticket: 2}, map[string]string{"counter.png": aPainting(t, 600), "flour.csv": "Mill,Price\nHill mill,24\n"}).ID
	sees := func(person string) {
		t.Helper()
		for _, query := range []string{"", "?team=shop", "?level=project&team=shop&kind=picture"} {
			if got := h.onPhone(person, "/artifacts"+query, 200); !strings.Contains(got, `"id":"`+id+`"`) {
				t.Errorf("%q gives %.300s", query, got)
			}
		}
		for part, has := range map[string]string{"": `"flour.csv"`, "/versions/1/picture": "PNG", "/versions/1/files/0": "PNG", "/versions/1/files/1": "Hill mill,24"} {
			if got := h.onPhone(person, "/artifacts/"+id+part, 200); !strings.Contains(got, has) {
				t.Errorf("%q gives %.200q", part, got)
			}
		}
	}
	sees("")

	// Grace is not in the shop.
	const never = "art-0193f5e2-0000-7000-8000-000000000000"
	for _, part := range []string{"", "/versions/1/picture", "/versions/1/files/0", "/versions/1/files/1"} {
		if of := h.onPhone(h.graceID, "/artifacts/"+id+part, 404); of != h.onPhone(h.graceID, "/artifacts/"+never+part, 404) {
			t.Errorf("%q is told apart from what never was: %s", part, of)
		}
	}
	for _, query := range []string{"", "?level=project", "?level=org", "?level=me", "?q=counter", "?ticket=2"} {
		if got := h.onPhone(h.graceID, "/artifacts"+query, 200); !strings.Contains(got, `"total":0`) || strings.Contains(got, id) || strings.Contains(got, "picture") {
			t.Errorf("%q tells her %s", query, got)
		}
	}
	h.onPhone(h.graceID, "/artifacts?team=shop", 404)
	h.onPhone(h.graceID, "/sources?team=shop", 404)
	h.onPhone(h.graceID, "/sources?team=bakery", 503) // nothing can be connected here

	h.lets("shop", h.graceID, rights.Looks)
	sees(h.graceID)
}

func (h *twoPeople) asksTeam(token, team string) string {
	h.t.Helper()
	is := answer(h.t, h.person, token, "GET", "/api/v1/artifacts?team="+team, "", 0, nil)
	return fmt.Sprint(is.Code, is.Body)
}

// The owner says yes to the version that they have seen. What comes later goes to everybody only with a yes of its own, and until then nobody
// outside the project reads that there is more than the one that they have.
func TestTheYesToEverybodyIsForWhatWasSeen(t *testing.T) {
	h := aLibraryOfTwo(t)
	puts := func(words string) artifacts.Artifact {
		h.lays(map[string]string{filepath.Join(h.repos, "a", "prices.html"): fmt.Sprintf(ofSales, words)})
		a, _, _, err := h.rt.Makes(t.Context(), "ann", runtime.Made{Files: []string{"prices.html"}})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	id := puts("with a starfish").ID
	h.presses(h.grace(), id, "raise", `{"to":"org"}`, 200)
	seen := h.opens(h.ada(), id).Artifact.Version
	puts("with the salaries")
	if _, wrong := h.presses(h.ada(), id, "raise", fmt.Sprintf(`{"yes":true,"version":%d}`, seen), 409); !strings.Contains(wrong, "another version") {
		t.Errorf("a yes to what she has not seen: %q", wrong)
	}
	if yes, _ := h.presses(h.ada(), id, "raise", `{"yes":true,"version":2}`, 200); yes.Level != artifacts.Organization || yes.Version != 2 || yes.Wants != nil {
		t.Fatalf("her yes: %+v", yes)
	}
	if later := puts("with the plans of the company"); later.ID != id || later.Version != 2 || later.Last != 3 {
		t.Fatalf("a later one: %+v", later)
	}
	is := h.opens(h.ada(), id)
	if is.Artifact.Version != 2 || is.Artifact.Wants == nil || is.Artifact.Wants.Version != 3 || is.May.Raise != "gives" || len(is.Versions) != 3 {
		t.Errorf("Ada is asked about the later one: %+v", is)
	}
	h.presses(h.ada(), id, "raise", `{"yes":true,"version":2}`, 409)
	if no, _ := h.presses(h.ada(), id, "raise", `{"yes":false}`, 200); no.Version != 2 || no.Wants != nil || no.Level != artifacts.Organization {
		t.Errorf("her no: %+v", no)
	}
	// Somebody of the project wants it all the same, and does not give it themselves.
	if asks, _ := h.presses(h.grace(), id, "current", `{"version":3}`, 200); asks.Version != 2 || asks.Wants == nil || asks.Wants.Version != 3 {
		t.Errorf("Grace asks: %+v", asks)
	}
	if yes, _ := h.presses(h.ada(), id, "raise", `{"yes":true,"version":3}`, 200); yes.Version != 3 || yes.Wants != nil {
		t.Errorf("then everybody has the third: %+v", yes)
	}
}
