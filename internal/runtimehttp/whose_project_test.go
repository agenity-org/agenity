package runtimehttp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/asks"
	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/project"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

// ─── each route has a line ───────────────────────────────────────

// methodsOf are the ways to call a route: the one that it names, or all when it answers for each.
func methodsOf(route string) (methods []string, path string) {
	if method, path, one := strings.Cut(route, " "); one {
		return []string{method}, path
	}
	return []string{"GET", "POST", "PUT", "PATCH", "DELETE"}, route
}

// ofSomething are the addresses below which something stands that is in a project.
var ofSomething = regexp.MustCompile(`^/api/v1/(teams|sessions|chats|for-you|memberships|rounds|workspaces|tasks|inbox|events|reviews|home|crew|economy|register|kanban|transcript|automations|asks|history|records|steps)(/|$)|^/api/v1/projects/\{`)

// This walks the list of the router, that of a phone too. It is red for a route of which nobody has written down in which
// project it is and what somebody needs there, so none can be forgotten.
func TestEveryRouteSaysInWhichProjectItIs(t *testing.T) {
	s, _, _ := bareServer(t)
	_, grace := onAPC(t, s)("Grace")
	s.Dashboard, s.JWKSBody = fstest.MapFS{"app/index.html": {Data: []byte("page")}}, []byte(`{"keys":[]}`)
	all := slices.Concat(s.routes().all, s.whatAPhoneAsks().all)
	sent, _ := json.Marshal(theThings{project: "some", agent: "one", repo: "https://git.example/a/b"}.body())
	for _, route := range all {
		reads, why := inWhich[route], namesNone[route]
		methods, path := methodsOf(route)
		switch {
		case whoMay[route] == anybody:
			if reads != nil || why != "" {
				t.Errorf("%q asks nobody who they are, and has a line about a project", route)
			}
			continue
		case reads != nil && why != "":
			t.Errorf("%q is about a project and about none", route)
		case why != "" && ofSomething.MatchString(path):
			t.Errorf("%q is about something in a project: it cannot be in namesNone", route)
		case why == "" && reads == nil:
			t.Errorf("nobody has said in which project %q is and what somebody needs there: write it into inWhich, or into namesNone when it is about none (whose_project.go)", route)
		}
		if reads == nil {
			continue
		}
		for _, method := range methods {
			at := inBraces.ReplaceAllString(path, "some")
			if strings.HasSuffix(at, "/") {
				at += "some"
			}
			for _, who := range []string{"", grace} {
				r := httptest.NewRequest(method, at, bytes.NewReader(sent))
				for _, key := range inBraces.FindAllString(path, -1) {
					r.SetPathValue(strings.Trim(key, "{}"), "some")
				}
				c := &aCall{Request: r.WithContext(s.inNameOf(r.Context(), who)), s: s}
				aims := reads(c)
				if len(aims) == 0 || c.wrong != nil {
					t.Errorf("%s %s says nothing about what it is: %+v", method, route, c.wrong)
				}
				named := false
				for _, one := range aims {
					scope := rights.InProject
					if one.what == here {
						scope = rights.InInstallation
					}
					if !scope.Has(one.needs) {
						t.Errorf("%s %s asks for %s of %d, which is nothing that one can have there", method, route, one.needs, one.what)
					}
					named = named || one.what == here || one.name == "some"
				}
				if strings.Contains(path, "/{name}") && !named {
					t.Errorf("%s %s does not ask about what its address names: %+v", method, route, aims)
				}
			}
		}
	}
	for _, table := range [][]string{keys(inWhich), keys(namesNone)} {
		for _, route := range table {
			if !slices.Contains(all, route) {
				t.Errorf("there is a line for %q, and there is no such route", route)
			}
		}
	}
	// And one without a line answers nobody.
	w := httptest.NewRecorder()
	routes := &routes{ServeMux: http.NewServeMux(), s: s}
	routes.HandleFunc("GET /api/v1/new", func(http.ResponseWriter, *http.Request) { t.Error("it has answered") })
	routes.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/new", nil))
	if w.Code != http.StatusForbidden {
		t.Errorf("a route without a line: %d %s", w.Code, w.Body)
	}
}

func keys[V any](of map[string]V) (all []string) {
	for key := range of {
		all = append(all, key)
	}
	slices.Sort(all)
	return all
}

// ─── somebody who is not in the project ──────────────────────────

// theThings are what a call can name.
type theThings struct{ project, agent, repo, item, round, task, shared, automation, made, past string }

// body has each name under which a route reads something from what is sent.
func (a theThings) body() map[string]any {
	return map[string]any{"team": a.project, "project": a.project, "repo": a.repo, "agent": a.agent, "target": a.agent, "beside": a.agent,
		"to": "x@" + a.project, "for": "project", "body": "hello", "text": "hello", "why": "because", "new_name": "another"}
}

// query is the same behind the ?.
func (a theThings) query() string {
	return url.Values{"team": {a.project}, "teams": {a.project}, "project": {a.project}, "to": {a.agent}, "repo": {a.repo}, "address": {a.repo}, "agent": {a.agent}, "name": {a.agent}, "q": {"moonstone"}}.Encode()
}

// sentCall is what a call asks for.
type sentCall struct{ method, path, body string }

func (c sentCall) String() string { return c.method + " " + c.path + " " + c.body }

// below are the words that a route which answers for all below an address compares the rest with. They are read from the source.
func below(t *testing.T, functions ...string) (all []string) {
	t.Helper()
	all = []string{"", "nothing"}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, function := range functions {
			_, from, is := strings.Cut(string(b), ") "+function+"(w http.ResponseWriter")
			if !is {
				continue
			}
			is2 := regexp.MustCompile(`"([a-z][a-z-]*)"`)
			from, _, _ = strings.Cut(from, "\n}\n")
			for _, line := range strings.Split(from, "\n") {
				if strings.Contains(line, "sub ==") || strings.Contains(line, "case \"") {
					for _, word := range is2.FindAllStringSubmatch(line, -1) {
						all = append(all, word[1])
					}
				}
			}
		}
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// calls are all ways to ask a route about these things.
func (a theThings) calls(t *testing.T, route string) (all []sentCall) {
	t.Helper()
	methods, path := methodsOf(route)
	for part, is := range map[string]string{"/teams/{name}": "/teams/" + a.project, "/sessions/{name}": "/sessions/" + a.agent, "/chats/{name}": "/chats/" + a.agent,
		"/for-you/{id}": "/for-you/" + a.item, "/inbox/{id}": "/inbox/" + a.item, "/rounds/{id}": "/rounds/" + a.round, "/projects/{id}": "/projects/" + a.shared, "/automations/{id}": "/automations/" + a.automation, "/artifacts/{id}": "/artifacts/" + a.made, "/history/{id}": "/history/" + a.past, "/{number}": "/1"} {
		path = strings.Replace(path, part, is, 1)
	}
	path = inBraces.ReplaceAllString(path, "1")
	paths := []string{path}
	if name, prefix := strings.CutSuffix(path, "/"); prefix {
		paths = nil
		switch strings.TrimPrefix(name, "/api/v1/") {
		case "teams":
			for _, sub := range slices.Concat(below(t, "teamByName"), []string{"memory", "memory/search", "memory/open", "memory/related", "memory/files", "memory/code", "memory/read"}) {
				paths = append(paths, strings.TrimSuffix(name+"/"+a.project+"/"+sub, "/"))
			}
		case "sessions":
			for _, sub := range slices.Concat(below(t, "sessionByName"), []string{"start", "start-fresh", "continue"}) {
				paths = append(paths, strings.TrimSuffix(name+"/"+a.agent+"/"+sub, "/"))
			}
		case "tasks":
			paths = append(paths, name+"/"+a.task)
		case "events":
			paths = append(paths, name+"/1", name+"/"+a.item)
		default:
			paths = append(paths, name+"/"+a.agent, name+"/"+a.project, name+"/"+a.project+"/apply")
		}
	}
	sent, _ := json.Marshal(a.body())
	for _, path := range paths {
		for _, method := range methods {
			c := sentCall{method: method, path: path}
			if method == "POST" || method == "PUT" || method == "PATCH" {
				c.body = string(sent)
			}
			all = append(all, c)
			if c.path += "?" + a.query(); method == "GET" || method == "DELETE" {
				all = append(all, c)
			}
		}
	}
	return all
}

// apartment is an Agenity in which each of two people has a project of their own.
type apartment struct {
	*twoPeople
	git    *boardtest.Host
	page   http.Handler
	phone  *routes
	hers   theThings // of Ada
	graces theThings
	nobody theThings // there is nothing of these names
}

// ofAda are words that stand in what Ada's project says, does and plans.
var ofAda = regexp.MustCompile(`(?i)\b(coppermine|starfish|bluebell|moonstone|quicksilver|amberlight|opalring|velvetbag|foxglove|ivorykey|saffron|jaderoom|larkspur|driftwood|gemstar)\b`)

// ofGrace are words that only those read who may look into the project of Grace. That it is there and who owns it, the first
// person knows.
var ofGrace = regexp.MustCompile(`(?i)\b(sunflower|rosewater|thistledown|marigold|cloudberry|toadflax)\b`)

type theirRounds struct {
	someRounds
	repo string
}

func (r theirRounds) Show(repo string) checks.Shown {
	all := r.someRounds.Show(r.repo)
	if repo != "" && runtime.RepoAddress(repo) != runtime.RepoAddress(r.repo) {
		all.Rounds = nil
	}
	return all
}

func livesApart(t *testing.T, how string) *apartment {
	t.Helper()
	h := &apartment{twoPeople: theTwo(t, how), git: boardtest.New(t, "github")}
	h.apart = true
	h.can.Store(true)
	in := filepath.Join(h.repos, "a")
	h.talkers.git(in, "init", "-q")
	h.talkers.git(in, "remote", "add", "origin", h.git.Repo()+".git")
	const garden = "https://git.example/grace/none"
	h.talkers.git(filepath.Join(h.repos, "b"), "init", "-q")
	h.talkers.git(filepath.Join(h.repos, "b"), "remote", "add", "origin", garden)
	h.connects(h.git)
	h.gives()
	h.keepsHistory()
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.Holding)
	h.person.Rounds = theirRounds{someRounds{t.TempDir()}, h.git.Repo()}
	h.git.Add(boardtest.Issue{Title: "Sell the quicksilver", Text: "in bags", Labels: []string{"points/5", "type/story"}})
	h.starts("", "coppermine", "starfish", map[string]any{"roles": []string{"tech-lead"}, "goal": "Dig for moonstone"})
	h.starts("", "coppermine", "bluebell", map[string]any{"roles": []string{"backend-developer"}})
	h.starts(h.graceID, "greenhouse", "sunflower", map[string]any{"roles": []string{"tech-lead"}, "goal": "Grow rosewater", "cwd": filepath.Join(h.repos, "b")})
	h.starts("", "jaderoom", "larkspur", map[string]any{"roles": []string{"tech-lead"}})
	h.page, h.phone = h.person.Handler(), h.person.whatAPhoneAsks()

	h.hers = theThings{project: "coppermine", agent: "starfish", repo: h.git.Repo(), round: "r1"}
	h.graces = theThings{project: "greenhouse", agent: "sunflower", repo: garden, round: "r7"}
	h.nobody = theThings{project: "nosuchplace", agent: "nosuchone", repo: "https://git.example/no/such", item: "nosuchitem", round: "r9", task: "nosuchtask", shared: "nosuchshare", automation: "nosuchautomation", made: "art-0193f5e2-0000-7000-8000-000000000000", past: "nosuchpast"}
	h.hers.past, h.graces.past = h.idOf("starfish"), h.idOf("sunflower")
	var err error
	h.person.Automations, err = automations.New(t.Context(), automations.Options{Store: h.store.Automations(), Here: quick{}})
	h.works("automations", err)
	h.hers.automation = h.automation("", h.hers.repo, "Count the gemstar")
	h.graces.automation = h.automation(h.graceID, garden, "Water the toadflax")
	h.rt.Asks().Offers("coppermine", "We dig for driftwood", time.Now())
	_, _ = h.rt.Asks().Add(asks.Ask{From: "coppermine", To: "jaderoom", What: "Send the driftwood", At: time.Now()})
	if h.person.Projects, err = project.New(project.Options{Dir: t.TempDir(), Here: nobody{}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.person.Projects.Close)
	h.hers.shared, err = h.person.Projects.Create("saffron", h.git.Repo(), "coppermine", "ada", true)
	h.works("a shared project", err)
	h.hers.item = h.agent("starfish", "question", "Which opalring shall it be?", "why=It is dear.", "choices=red|blue")
	h.graces.item = h.agent("sunflower", "question", "Is the thistledown dry?", "why=It rains.", "choices=yes|no")
	h.hers.made = h.gave(h.hers, "", "velvetbag", "opalring")
	h.graces.made = h.gave(h.graces, h.graceID, "cloudberry", "marigold")
	for _, is := range []struct {
		token  string
		of     theThings
		other  string
		words  string
		mirror string
	}{{h.ada(), h.hers, "bluebell", "amberlight", "foxglove"}, {h.grace(), h.graces, "", "marigold", "cloudberry"}} {
		answer(t, h.person, is.token, "POST", "/api/v1/teams/"+is.of.project+"/messages", `{"body":"Mind the `+is.words+`"}`, 201, nil)
		answer(t, h.person, is.token, "PUT", "/api/v1/teams/"+is.of.project+"/canon", `{"body":"We love `+is.mirror+`"}`, 200, nil)
		if is.other != "" {
			h.talkers.writes(is.of.agent, is.other, "Bring the velvetbag")
		}
	}
	h.rt.HumanInbox("starfish", "The ivorykey is lost.")
	var tasks struct{ Tasks []struct{ ID string } }
	answer(t, h.person, h.ada(), "GET", "/api/v1/tasks", "", 200, &tasks)
	if len(tasks.Tasks) == 0 {
		t.Fatal("no message between the agents of Ada is known")
	}
	h.hers.task = tasks.Tasks[0].ID
	h.rt.StepsUntilNow(t.Context())
	h.rt.RecordsWritten()
	return h
}

// automation makes one that is started by a call.
func (h *apartment) automation(person, repo, name string) string {
	h.t.Helper()
	v, err := h.person.Automations.Make(h.t.Context(), automations.Automation{Project: runtime.RepoAddress(repo), Name: name, Does: "Look.", When: automations.When{Call: true}, Active: true}, automations.Who{Person: person})
	h.works(name, err)
	return v.ID
}

// gave lets an agent make something in its project.
func (h *apartment) gave(of theThings, person, called, says string) string {
	h.t.Helper()
	a, _, err := h.rt.Artifacts().Add(h.t.Context(), artifacts.New{Team: of.project, Person: person, From: of.agent, Program: "codex", How: artifacts.ByTool, Title: "The " + called, Says: "With " + says,
		Files: []artifacts.Incoming{{Name: called + ".md", Content: []byte("# The " + called + "\n\nThere is " + says + " in it.\n")}}})
	h.works(called, err)
	return a.ID
}

// asks makes a call as somebody, on the page or on the line of a phone. A stream is read for a moment.
func (h *apartment) asks(token, person string, phone bool, c sentCall) (code int, body string) {
	h.t.Helper()
	ctx, end := context.WithTimeout(h.t.Context(), 10*time.Second)
	if strings.Contains(c.path, "stream") {
		ctx, end = context.WithTimeout(h.t.Context(), 200*time.Millisecond)
	}
	defer end()
	w, r := httptest.NewRecorder(), httptest.NewRequest(c.method, c.path, strings.NewReader(c.body)).WithContext(ctx)
	if phone {
		h.phone.ServeHTTP(w, r.WithContext(h.person.inNameOf(ctx, person)))
	} else {
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-Agenity-Page", "1")
		h.page.ServeHTTP(w, r)
	}
	return w.Code, w.Body.String()
}

// asItIs is what Ada sees of her project, or Grace of hers.
func (h *apartment) asItIs(token, person string, of theThings) string {
	h.t.Helper()
	all := ""
	for _, path := range []string{"/teams", "/memberships", "/teams/" + of.project + "/people", "/teams/" + of.project + "/messages", "/teams/" + of.project + "/canon", "/chats/" + of.agent + "/messages", "/for-you", "/inbox", "/tasks", "/artifacts", "/artifacts/" + of.made} {
		code, body := h.asks(token, person, false, sentCall{"GET", "/api/v1" + path, ""})
		all += fmt.Sprintln(path, code, body)
	}
	for _, name := range h.person.agentsSeen(h.person.inNameOf(h.t.Context(), person)) {
		if _, info := h.rt.Get(name); info != nil && name != runtime.Itself {
			all += fmt.Sprintln(name, info.Team, info.Roles, info.Icon, info.Paused, info.Exited)
		}
	}
	return all
}

// unlike is where an answer about something of another person differs from one about something that never was, "" when nowhere.
func unlike(real, never theThings, got, want string) string {
	for _, pair := range [][2]string{{real.project, never.project}, {real.agent, never.agent}, {real.repo, never.repo}, {real.item, never.item}, {real.round, never.round}, {real.task, never.task}, {real.shared, never.shared}, {real.automation, never.automation}, {real.past, never.past}} {
		if pair[0] != "" {
			got = strings.ReplaceAll(got, pair[0], pair[1])
			got = strings.ReplaceAll(got, url.QueryEscape(pair[0]), url.QueryEscape(pair[1]))
		}
	}
	return differs(moments.ReplaceAllString(got, ""), moments.ReplaceAllString(want, ""))
}

// differs is where two texts begin to be different, "" when nowhere.
func differs(got, want string) string {
	for i := range max(len(got), len(want)) {
		if i >= len(got) || i >= len(want) || got[i] != want[i] {
			from := max(0, i-60)
			return fmt.Sprintf("%.200q and not %.200q", got[min(from, len(got)):], want[min(from, len(want)):])
		}
	}
	return ""
}

// moments are what is another number at each call.
var moments = regexp.MustCompile(`\d{4}-\d\d-\d\dT[0-9:.]+(Z|[+-]\d\d:\d\d)|"[a-z_]*(idle|age|uptime|seconds|hours)[a-z_]*":[0-9.e-]+`)

// withoutLines is text without the lines in which part stands.
func withoutLines(text, part string) string {
	return strings.Join(slices.DeleteFunc(strings.Split(text, "\n"), func(line string) bool { return strings.Contains(line, part) }), "\n")
}

// Whoever is not in a project gets for everything in it the answer that they get for something that never was, on every route,
// whatever they call and send. And nothing has changed there afterwards.
func TestAProjectOfOthersIsNotThere(t *testing.T) {
	for _, how := range []string{"link", "company"} {
		t.Run(how, func(t *testing.T) {
			h := livesApart(t, how)
			before := h.asItIs(h.ada(), "", h.hers)
			grace, n := h.grace(), 0
			for _, phone := range []bool{false, true} {
				all := h.person.routes().all
				if phone {
					all = h.phone.all
				}
				for _, route := range all {
					if whoMay[route] == anybody || inWhich[route] == nil {
						continue
					}
					real, never := h.hers.calls(t, route), h.nobody.calls(t, route)
					for i, c := range real {
						if (route == "/api/v1/teams" || route == "/api/v1/sessions") && c.method != "GET" {
							continue // see TestTheNameOfAProjectIsTaken
						}
						n++
						want, says := h.asks(grace, h.graceID, phone, never[i])
						code, got := h.asks(grace, h.graceID, phone, c)
						if strings.HasSuffix(route, "/read-all") {
							want, says = h.asks(grace, h.graceID, phone, never[i]) // now nothing is new for the other call either
						}
						if strings.HasSuffix(route, "/records/export") { // each call is a record itself, which the next one has too
							got, says = withoutLines(got, "taken out the records"), withoutLines(says, "taken out the records")
						}
						if how := unlike(h.hers, h.nobody, got, says); code != want || how != "" {
							t.Errorf("%s (phone: %v): %d, and %d for what never was: %s", c, phone, code, want, how)
						}
					}
				}
			}
			if n < 300 {
				t.Errorf("only %d calls", n)
			}
			after := strings.Split(h.asItIs(h.ada(), "", h.hers), "\n")
			for i, was := range strings.Split(before, "\n") {
				if how := differs(after[min(i, len(after)-1)], was); how != "" {
					t.Errorf("something has changed in the project of Ada, %.60s is now %s", was, how)
				}
			}
		})
	}
}

// An ask between the projects of two people: each of them knows it, and of the other side no more than that.
func TestAnAskBetweenProjectsOfTwoPeople(t *testing.T) {
	h, now := livesApart(t, "link"), time.Now()
	h.works("the tickets", h.person.Scribe.Read(t.Context(), h.git.Repo()))
	list := h.rt.Asks()
	add := func(from, to, what string, ticket int) asks.Ask {
		is, _ := list.Add(asks.Ask{From: from, To: to, What: what, Meanwhile: "We go on with " + from, Ticket: ticket, Repo: h.git.Repo(), At: now})
		return is
	}
	one := add("coppermine", "greenhouse", "Send ten pots", 1)
	two := add("greenhouse", "jaderoom", "Send the soil", 3)
	three := add("jaderoom", "coppermine", "Send the shovel", 1)
	if _, err := list.Takes(one.ID, "greenhouse", asks.Take{By: "sunflowers-id", Ticket: 7, Repo: h.graces.repo, Till: now.Add(time.Hour)}, now); err != nil {
		t.Fatal(err)
	}
	type answered struct {
		Open    []askRow
		Circles [][]string
		Offers  []anOffer
		For     []waitedFor
		Short   *waitsInShort
	}
	reads := func(token, query string) (got answered, rows map[string]askRow) {
		t.Helper()
		answer(t, h.person, token, "GET", "/api/v1/asks"+query, "", 200, &got)
		rows = map[string]askRow{}
		for _, a := range got.Open {
			rows[a.ID] = a
		}
		return got, rows
	}
	got, rows := reads(h.grace(), "")
	if a := rows[one.ID]; a.What != "Send ten pots" || a.From != "coppermine" || a.Work != 7 || a.Lead != "sunflower" {
		t.Errorf("Grace does not see what is asked of her project: %+v", a)
	} else if a.Ticket != 0 || a.Repo != "" || a.Title != "" || a.Meanwhile != "" {
		t.Errorf("Grace sees what the project of Ada does: %+v", a)
	}
	if a := rows[two.ID]; a.Ticket != 3 || a.Meanwhile == "" || a.Lead != "" {
		t.Errorf("of what her own project asks Grace sees %+v", a)
	}
	if len(rows) != 2 || len(got.Circles) != 1 || len(got.Circles[0]) != 2 || slices.Contains(got.Circles[0], three.ID) || len(got.Offers) != 0 || len(got.For) != 2 || got.Short == nil || got.Short.Open != 1 || got.Short.OfUs != 1 {
		t.Errorf("Grace sees %+v", got)
	}
	got, rows = reads(h.ada(), "?project=coppermine")
	if a := rows[one.ID]; a.State != asks.Taken || a.Till.IsZero() || a.Title != "Sell the quicksilver" || a.Ticket != 1 {
		t.Errorf("Ada does not see what became of her ask: %+v", a)
	} else if a.Work != 0 || a.WorkRepo != "" || a.Lead != "" || a.TookBy != "" {
		t.Errorf("Ada sees what the project of Grace does: %+v", a)
	}
	if len(got.Circles) != 1 || len(got.Circles[0]) != 3 {
		t.Errorf("Ada is in two of the three, and sees the circle %v", got.Circles)
	}
	var first struct{ Waits *waitsInShort }
	if answer(t, h.person, h.grace(), "GET", "/api/v1/home", "", 200, &first); first.Waits == nil || first.Waits.Open != 1 {
		t.Errorf("on the first page of Grace stands %+v", first.Waits)
	}

	sees := func(p string) bool { return p == "shop" }
	never := func(string) bool { return false }
	if a := askSeen(askRow{Ask: asks.Ask{From: "shop", To: "bank", With: "ask-3", Read: []string{"shop", "club"}, Told: []asks.Told{{By: "x"}}}}, sees, never); a.With != "" || !slices.Equal(a.Read, []string{"shop"}) || a.Told != nil {
		t.Errorf("others who ask the same are named: %+v", a)
	}
}

// Two people in one project: whoever looks reads what its automations say, and whoever orders work stops them. A list for all
// projects has those of one's own.
func TestTheAutomationsOfAProject(t *testing.T) {
	h := livesApart(t, "link")
	list := func(token string) (names []string) {
		t.Helper()
		var all answersAll
		answer(t, h.person, token, "GET", "/api/v1/automations", "", 200, &all)
		for _, a := range all.Automations {
			names = append(names, a.Name)
		}
		return names
	}
	if ada, grace := list(h.ada()), list(h.grace()); !slices.Equal(ada, []string{"Count the gemstar"}) || !slices.Equal(grace, []string{"Water the toadflax"}) {
		t.Errorf("Ada sees %q, and Grace %q", ada, grace)
	}
	does := func(token, method, path, body string, code int) {
		t.Helper()
		answer(t, h.person, token, method, "/api/v1/automations"+path, body, code, nil)
	}
	its, wanted := "/"+h.hers.automation, `{"team": "coppermine", "name": "Mine", "does": "Look.", "when": {"call": true}, "active": true}`
	lets := func(may string) {
		t.Helper()
		h.asksToLet(h.ada(), "coppermine", map[string]string{"who": h.graceID, "may": may}, 200)
	}
	does(h.grace(), "GET", its, "", 404)
	does(h.grace(), "POST", "", wanted, 404)
	lets("looks")
	does(h.grace(), "GET", its, "", 200)
	does(h.grace(), "POST", its+"/off", "", 403)
	does(h.grace(), "POST", "", wanted, 403)
	lets("orders")
	does(h.grace(), "POST", its+"/on", "", 403) // it runs on what is Ada's
	does(h.grace(), "POST", its+"/secret", "", 403)
	does(h.grace(), "POST", its+"/off", "", 200)
	does(h.grace(), "DELETE", its, "", 403)
	does(h.grace(), "POST", "", wanted, 200)
	does(h.grace(), "PUT", "/"+h.graces.automation, strings.Replace(wanted, "coppermine", "jaderoom", 1), 404)
	lets("owns")
	does(h.grace(), "DELETE", its, "", 200)
}

// No list, no search, no stream and nothing that somebody has of their own says anything of a project that they are not in.
func TestNothingTellsOfAProjectOfOthers(t *testing.T) {
	h := livesApart(t, "company")
	h.rt.RecordEvent(runtime.Event{Kind: "ticket_moved", Actor: "starfish", Body: "starfish has moved the moonstone", Meta: map[string]any{"team": "coppermine"}})
	for who, is := range map[string]struct {
		token  string
		person string
		mine   theThings
		words  *regexp.Regexp
	}{"Grace": {h.grace(), h.graceID, h.graces, ofAda}, "Ada, the first person": {h.ada(), "", h.hers, ofGrace}} {
		seen := 0
		for _, phone := range []bool{false, true} {
			all := h.person.routes().all
			if phone {
				all = h.phone.all
			}
			for _, route := range all {
				if whoMay[route] == anybody || strings.HasSuffix(route, "/voice") {
					continue
				}
				for _, of := range []theThings{is.mine, h.nobody} {
					for _, c := range of.calls(t, route) {
						if c.method != "GET" {
							continue
						}
						code, got := h.asks(is.token, is.person, phone, c)
						if code == http.StatusOK {
							seen++
						}
						if words := is.words.FindAllString(got, -1); len(words) > 0 {
							t.Errorf("%s asks %s (phone: %v) and reads %q in\n  %.600s", who, c, phone, slices.Compact(words), got)
						}
					}
				}
			}
		}
		if seen < 60 {
			t.Errorf("%s: only %d answers", who, seen)
		}
	}
	// The question itself is right: who is in the project finds the words.
	for who, is := range map[string]struct {
		token, person string
		mine          theThings
		words         string
	}{"Ada": {h.ada(), "", h.hers, "coppermine|starfish|bluebell|moonstone|quicksilver|amberlight|opalring|velvetbag|foxglove|ivorykey|saffron|jaderoom|larkspur|driftwood|gemstar"}, "Grace": {h.grace(), h.graceID, h.graces, "sunflower|rosewater|thistledown|marigold|cloudberry|toadflax"}} {
		all := ""
		for _, route := range h.person.routes().all {
			if inWhich[route] != nil {
				for _, c := range is.mine.calls(t, route) {
					if c.method == "GET" {
						_, got := h.asks(is.token, is.person, false, c)
						all += got
					}
				}
			}
		}
		for _, word := range strings.Split(is.words, "|") {
			if !strings.Contains(all, word) {
				t.Errorf("%s does not find %q in the own project, so this test shows nothing for it", who, word)
			}
		}
	}
}
