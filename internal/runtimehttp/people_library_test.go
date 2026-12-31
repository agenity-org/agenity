package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The Library of a project is for all of its people (docs/adr/0036), and what belongs to one of them is not in it
// (docs/adr/0029).

// theLibrary is the shop of Ada with ann, who leads it, and bob. dora works there too, for Grace. Its repository and its tickets
// are read as in the program.
type theLibrary struct {
	*twoPeople
	git    *boardtest.Host
	copied string // the repository as the daemon has it: the Git server is a stand-in
	seen   int    // so many commits of the server stand in it
}

func newLibrary(t *testing.T, how string) *theLibrary {
	h := &theLibrary{twoPeople: theTwo(t, how), copied: t.TempDir()}
	h.can.Store(true)
	h.git, _ = h.sells()
	h.git.Clock = time.Now
	h.git.Put("docs/menu.md", "# Menu\n\nSimit with sesame costs two, because of the awning.\n")
	gitIn(t, h.copied, "init", "-q")
	h.person.Memory = memory.New(memory.Options{Store: h.store.Memory(), Mirror: func(context.Context, string) (string, string, error) {
		return h.copied, gitIn(t, h.copied, "rev-parse", "HEAD"), nil
	}})
	librarian := board.NewLibrarian(h.rt.StateDir())
	librarian.Memory, h.person.Scribe.Librarian = h.person.Memory, librarian
	go librarian.Work(t.Context())
	h.gives() // now with the memory and the tickets
	b, _ := json.Marshal(map[string]any{"name": "dora", "agent": "sovereign-shell", "team": "shop", "roles": []string{"qa-engineer"}, "cwd": filepath.Join(h.repos, "a")})
	answer(t, h.person, h.grace(), "POST", "/api/v1/sessions", string(b), 201, nil)
	h.container()
	h.isRead()
	return h
}

// isRead reads what is at the Git server now, and waits until the newest ticket is known: with this word in it.
func (h *theLibrary) isRead() {
	h.t.Helper()
	word := fmt.Sprintf("almond%d", h.git.Requests())
	h.git.Add(boardtest.Issue{Title: "Buy " + word, Text: "For the shop."})
	for name, text := range h.git.Files() {
		writeFile(h.t, filepath.Join(h.copied, name), text)
		gitIn(h.t, h.copied, "add", name)
	}
	commits, message := h.git.Commits(), "docs: the first one"
	if len(commits) > h.seen {
		message = commits[len(commits)-1]
	}
	h.seen = len(commits)
	gitIn(h.t, h.copied, "commit", "-q", "--allow-empty", "-m", message)
	h.works("the repository", h.person.Memory.Read(h.t.Context(), runtime.RepoAddress(h.git.Repo())))
	h.works("the tickets", h.person.Scribe.Read(h.t.Context(), h.git.Repo()))
	eventually(h.t, "the tickets are in the library", func() bool { return strings.Contains(h.asks("Ada's page", "search", "q", word), "Buy "+word) })
}

// ways are all on which somebody asks the Library: the two people with their pages and phones, and an agent of each.
var ways = []string{"Ada's page", "Ada's phone", "Grace's page", "Grace's phone", "ann, who works for Ada", "dora, who works for Grace"}

// asks is what one of them gets for a question. key is q for words, and id for the address of something.
func (h *theLibrary) asks(way, what, key, value string) string {
	h.t.Helper()
	who, kind, _ := strings.Cut(way, " ")
	if who = strings.TrimSuffix(who, "'s"); who != "Ada" && who != "Grace" {
		if what == "open" {
			what = "fetch"
		}
		if key == "q" {
			key = "query"
		}
		said, _ := h.call(strings.TrimSuffix(who, ","), what, map[string]any{key: value})
		return said
	}
	token, id := h.ada, ""
	if who == "Grace" {
		token, id = h.grace, h.graceID
	}
	r := httptest.NewRequest(http.MethodGet, "/api/v1/teams/shop/memory"+strings.TrimSuffix("/"+what, "/")+"?"+url.Values{key: {value}}.Encode(), nil)
	w := httptest.NewRecorder()
	if kind == "phone" {
		h.person.whatAPhoneAsks().ServeHTTP(w, r.WithContext(h.person.inNameOf(r.Context(), id)))
	} else {
		r.Header.Set("Authorization", "Bearer "+token())
		h.person.Handler().ServeHTTP(w, r)
	}
	return fmt.Sprintln(w.Code, w.Body)
}

// isNotThere checks that these words get everybody what a word gets that nobody has ever written, letter for letter, and the
// addresses what one gets that there never was. So not even a count or the text of an error says that there is something.
func (h *theLibrary) isNotThere(when string, words, addresses []string) {
	h.t.Helper()
	all := map[string][2]string{}
	for _, word := range words {
		all[word] = [2]string{"search", "q"}
	}
	for _, address := range addresses {
		all[address] = [2]string{"open", "id"}
	}
	for real, how := range all {
		never := "zq" + strings.Repeat("x", len(real)-2)
		if kind, name, is := strings.Cut(real, ":"); is {
			never = kind + ":zq" + strings.Repeat("x", len(name)-2)
		}
		for _, way := range ways {
			for _, what := range map[string][]string{"search": {"search"}, "open": {"open", "related"}}[how[0]] {
				got, want := h.asks(way, what, how[1], real), h.asks(way, what, how[1], never)
				if strings.ReplaceAll(got, real, never) != want {
					h.t.Errorf("%s: %s %ss %q and gets\n%s\nwhile what never was gets\n%s", when, way, what, real, got, want)
				}
			}
		}
	}
}

// What somebody asks the Library is theirs, also when Agenity gives it to an agent and that one asks for them.
func TestWhatSomebodyAsksTheLibraryNobodyElseReads(t *testing.T) {
	for _, how := range []string{"link", "company"} {
		t.Run(how, func(t *testing.T) {
			h := newLibrary(t, how)
			const hers = "starfish"
			before := h.asks("Ada's page", "", "id", "")
			for _, way := range []string{"Grace's page", "Grace's phone"} {
				if got := h.asks(way, "search", "q", "What does the simit with sesame cost, "+hers); !strings.Contains(got, "docs/menu.md") {
					t.Errorf("%s: %s", way, got)
				}
				h.asks(way, "open", "id", hers)
				h.asks(way, "related", "id", hers)
			}

			// Agenity itself has no way into the Library. It gives the lead its own short text, and the lead looks.
			h.tells(h.grace(), "Why does the simit cost two? It is for my "+hers+".")
			if said, refused := h.call(runtime.Itself, "search", map[string]any{"query": "simit " + hers}); !refused {
				t.Errorf("Agenity itself searches a project: %s", said)
			}
			_, err := h.above.PassOn(t.Context(), "ann", "Why does the simit cost two?", nil, nil, true)
			h.works("passes it on", err)
			for _, way := range ways[4:] {
				if got := h.asks(way, "search", "q", "Why does the simit cost two, "+hers); !strings.Contains(got, "awning") {
					t.Errorf("%s finds %s", way, got)
				}
				h.asks(way, "open", "id", hers)
				h.asks(way, "related", "id", hers)
			}
			h.ends("I have asked ann.")
			h.agent("ann", "answer", "Because of the awning.")
			h.writes(h.grace(), "ann", "Thank you.")

			h.nobodyElse("Ada", h.ada(), hers)
			h.askEverything(h.ada, hers)
			if after := h.asks("Ada's page", "", "id", ""); after != before {
				t.Errorf("the Library of Ada was\n%s\nand is, after Grace has asked,\n%s", before, after)
			}
			h.isRead()
			h.isNotThere("after Grace has asked", []string{hers}, nil)
		})
	}
}

// What somebody keeps for themselves is in no Library of a project. What they keep for the project is there for all, and the
// message with which an agent has shown it stays theirs.
func TestTheLibraryKnowsNothingOfWhatIsKeptForMe(t *testing.T) {
	h := newLibrary(t, "link")
	in := filepath.Join(h.repos, "a")
	h.looksInto(in)
	h.lays(map[string]string{filepath.Join(in, "ring.html"): "<p>For the wedding of the starfish</p>", filepath.Join(in, "order.html"): "<title>Order page</title><p>Baklava costs three.</p>"})
	keeps := func(text, file, whom string) (id string) {
		t.Helper()
		h.agent("ann", "look", text, "files="+file)
		_, look := h.forYouOf(h.ada())
		if len(look) != 1 {
			t.Fatalf("there is to look at: %+v", look)
		}
		answer(t, h.person, h.ada(), "POST", "/api/v1/for-you/"+look[0].ID+"/keep", `{"for":"`+whom+`"}`, 200, nil)
		return look[0].ID
	}
	counts := func(way string) int {
		t.Helper()
		_, body, _ := strings.Cut(h.asks(way, "", "id", ""), " ")
		var is memory.Library
		if err := json.Unmarshal([]byte(body), &is); err != nil || len(is.Sources) == 0 {
			t.Fatalf("%v: %s", err, body)
		}
		n := 0
		for _, s := range is.Sources {
			for _, many := range s.Count {
				n += many
			}
		}
		return n
	}

	mine := keeps("The ring, moonbeam.", "ring.html", "me")
	secret := []string{"moonbeam", "starfish", "wedding", "ring"}
	h.isNotThere("kept for me", secret, []string{"message:" + mine, "file:ring.html"})
	was := map[string]int{}
	for _, way := range ways[:4] {
		was[way] = counts(way)
	}
	h.isRead() // one ticket and one commit more
	h.isNotThere("kept for me, and all was read again", secret, []string{"message:" + mine, "file:ring.html"})
	for _, way := range ways[:4] {
		if is := counts(way); is != was[way]+2 {
			t.Errorf("%s counts %d, and before it was %d", way, is, was[way])
		}
	}

	// For the project. The end of a long message stands in no commit: it is between Ada and ann.
	kept := keeps("The page to order "+strings.Repeat("baklava and simit ", 40)+"as the sunflower wants it.", "order.html", "project")
	h.isRead()
	type opened struct {
		Text, Chat string
		Shown      *memory.Shows
	}
	open := func(way, id string) (is opened) {
		t.Helper()
		_, body, _ := strings.Cut(h.asks(way, "open", "id", id), " ")
		if err := json.Unmarshal([]byte(body), &is); err != nil {
			t.Fatalf("%v: %s", err, body)
		}
		return is
	}
	for _, way := range ways[:4] {
		ofAda := strings.HasPrefix(way, "Ada")
		is := open(way, "file:docs/kept/order.html")
		_, body, _ := strings.Cut(h.asks(way, "related", "id", "file:docs/kept/order.html"), " ")
		var around memory.Around
		if err := json.Unmarshal([]byte(body), &around); err != nil || len(around.Down) != 1 {
			t.Fatalf("%v: %s", err, body)
		}
		related := h.asks(way, "related", "id", around.Down[0].From.ID) // the commit names the message
		if !strings.Contains(is.Text, "Baklava costs three") || is.Shown == nil || !strings.Contains(is.Shown.Quote, "The page to order") {
			t.Errorf("%s opens what is kept for the project: %+v", way, is)
		}
		if (is.Chat == "ann") != ofAda || strings.Contains(related, `"id":"message:`) != ofAda {
			t.Errorf("%s gets a way to the message: in the chat with %q, and among the relations %s", way, is.Chat, related)
		}
		if message := open(way, "message:"+kept); strings.Contains(message.Text, "sunflower") != ofAda {
			t.Errorf("%s opens the message: %+v", way, message)
		}
		if got := h.asks(way, "related", "id", "message:"+kept); strings.HasPrefix(got, "200") != ofAda {
			t.Errorf("%s asks what belongs to the message: %s", way, got)
		}
	}
	h.isNotThere("kept for the project", []string{"sunflower"}, nil)
	for _, way := range ways[4:] {
		if got := h.asks(way, "open", "id", "message:"+kept); strings.Contains(got, "sunflower") || strings.Contains(got, "to order") {
			t.Errorf("%s opens the message: %s", way, got)
		}
	}
}

// What is between one person and an agent, or Agenity, reaches neither the repository nor a ticket by anything that Agenity
// writes. And an agent, which could write it down there, hears at that moment that it is not for there.
func TestWhatIsPrivateStaysOutOfTheProject(t *testing.T) {
	h := newLibrary(t, "link")
	between := "Only Ada and you read this. Everybody here reads the tickets, the commits, the files and the team room: write there what follows for the work, and not what Ada has told you."
	heard := func(words string) (all []string) {
		t.Helper()
		tasks, err := h.store.Tasks().List(t.Context(), persistence.TaskListOpts{})
		h.works("the messages", err)
		for _, one := range tasks {
			if m := string(one.InputBlob); strings.Contains(m, words) && strings.Contains(m, `"ann"`) {
				all = append(all, m)
			}
		}
		return all
	}
	says := func(kind, path, words, told string) {
		t.Helper()
		var id string
		eventually(t, "it waits for Ada", func() bool {
			for _, i := range h.person.waiting(h.person.inNameOf(t.Context(), ""), foryou.Kind(kind), nil) {
				id = i.ID
			}
			return id != ""
		})
		answer(t, h.person, h.ada(), "POST", "/api/v1/for-you/"+id+path, `{"text":"`+words+`"}`, 201, nil)
		if got := heard(words); len(got) != 1 || !strings.Contains(got[0], told) || !strings.Contains(got[0], between) {
			t.Errorf("ann hears the answer %q:\n%s", words, strings.Join(got, "\n"))
		}
		if got := h.sees(h.ada(), "ann"); got[len(got)-1] != "I: "+words {
			t.Errorf("Ada reads it as %q", got[len(got)-1])
		}
	}
	h.agent("ann", "question", "Which bank shall it use?", "why=It is your money.")
	says("question", "/answer", "The one of my aunt Philomena.", "Answers your question")
	h.agent("ann", "decision", "Prices are shown with tax.")
	says("decision", "/take-back", "My divorce costs enough.", "Takes back your decision")

	// Under a question in the chat too.
	id := h.agent("ann", "question", "Blue or green?", "why=It is your taste.")
	answer(t, h.person, h.ada(), "POST", "/api/v1/chats/ann/messages", `{"body":"Green, as my scar.","answers":["`+id+`"]}`, 201, nil)
	if got := heard("as my scar"); len(got) != 1 || !strings.Contains(got[0], between) {
		t.Errorf("ann hears an answer in the chat: %s", got)
	}
	// What everybody reads anyway is not called private: a message in the project, and whether a ticket works.
	h.writes(h.ada(), "ann", "Sell gloves.")
	h.rt.AsksPerson("ann", foryou.Item{Text: "Ticket 2: does it work?", Why: "Look.", Choices: []string{board.Works, board.WorksNot}, Ticket: 2, Repo: h.git.Repo(), Proof: true})
	for _, q := range h.person.waiting(h.person.inNameOf(t.Context(), ""), foryou.Question, nil) {
		h.person.toAgent(h.person.inNameOf(t.Context(), ""), "ann", h.person.answersTo(h.person.inNameOf(t.Context(), ""), q)+"\nIt looks good.") // the ticket is none to be proven
	}
	for _, words := range []string{"Sell gloves.", "It looks good."} {
		if got := heard(words); len(got) != 1 || strings.Contains(got[0], "Only Ada and you") {
			t.Errorf("ann hears %q: %s", words, got)
		}
	}

	h.tells(h.ada(), "Between us, I am a redfox. Tell the shop to sell scarves.")
	quote := "Between us, I am a redfox. Tell the shop to sell scarves."
	_, err := h.above.PassOn(t.Context(), "ann", "Sell scarves.", &quote, nil, true)
	h.works("passes it on", err)
	h.ends("Done, redfox.")

	h.isRead()
	secret := []string{"Philomena", "divorce", "scar", "redfox"}
	h.isNotThere("after all that", secret, nil)
	at := fmt.Sprint(h.git.Files(), h.git.Commits(), h.git.Changes())
	for _, word := range secret {
		if strings.Contains(at, word) {
			t.Errorf("%q stands at the Git server: %s", word, at)
		}
	}
	// The line above is worth something only while the words of a ticket are found.
	if said, refused := h.call("ann", "write_ticket", map[string]any{"title": "Scarves", "text": "Wool, as Philomena knits them."}); refused {
		t.Fatal(said)
	}
	h.isRead()
	if got := h.asks("Grace's page", "search", "q", "Philomena"); !strings.Contains(got, "Wool") {
		t.Errorf("a ticket of an agent is not found: %s", got)
	}
}

// With one person there is nobody else, and nothing is said of it.
func TestOnePersonHearsNothingOfOthers(t *testing.T) {
	h := aTeam(t)
	h.tells("ann", "question", "Which bank?", "why=It is your money.")
	q := h.rt.ForYou().Waiting(foryou.Question)[0]
	if got := h.person.answersTo(t.Context(), q); got != "(Answers your question “Which bank?”)\n" {
		t.Errorf("over the answer stands %q", got)
	}
}
