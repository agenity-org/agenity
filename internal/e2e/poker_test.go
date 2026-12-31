package e2e

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
)

// TestTwoMakersPlayPoker runs where TestTheRealProgramsAreHeld does. Nobody does anything: ten tickets of all
// kinds stand at the Git server, and Codex and OpenCode say how big they are. Whatever the two programs send
// to their makers is looked through for the cards of anybody. Then the person says something else.
func TestTwoMakersPlayPoker(t *testing.T) {
	h, m, _ := heldPrograms(t)
	s := &shop{house: h, git: boardtest.New(t, "gitea"), own: map[string]string{}}
	s.git.Clock = time.Now
	s.does(http.MethodPost, "/git-providers", fmt.Sprintf(`{"kind":"gitea","repo_url":%q,"token":%q}`, s.git.URL, s.git.Token), nil)
	s.does(http.MethodPut, "/setup", `{"finished":true}`, nil)

	// As long as tickets are: a dozen sentences, and when it is proven.
	const about = "A guest sees which breads there are today, how many of each are left, and what they cost. They choose one, say how many, and choose a time to collect it, a quarter of an hour at a time and only while the shop is open. The baker sees the order at once, with the name and the time, and can say that it is ready. "
	kinds := []string{"story", "bug", "chore", "task", "document", "test", "spike", "debt", "pipeline", "story"}
	first, second := map[string]string{}, map[string]string{} // cards by the number of the ticket
	for i, kind := range kinds {
		s.git.Add(boardtest.Issue{Title: fmt.Sprintf("Part %d of the shop (13 points)", i+1), Labels: []string{"type/" + kind, "seen-by-grace"}, Comments: []string{"Grace says it is an 8."},
			Text: strings.Repeat(about, 4) + "\nSize: 13\n\nProven when: a guest orders a bread on their phone, and the baker sees it with its time."})
		first[fmt.Sprint(i+1)], second[fmt.Sprint(i+1)] = "3", "5"
	}
	first["4"], second["4"] = "1", "8" // these are far apart
	var packets []string
	asked := regexp.MustCompile(`in one JSON list: ([0-9, ]+)`)
	m.mu.Lock()
	m.plays = func(program, text string) string {
		packets = append(packets, text)
		cards, why := first, "ONLY-CODEX-SAYS-THIS"
		if program == "opencode" {
			cards, why = second, "ONLY-OPENCODE-SAYS-THIS"
		}
		var all []string
		for n := range strings.SplitSeq(strings.TrimSpace(asked.FindStringSubmatch(text)[1]), ", ") {
			card := cards[n]
			if strings.Contains(text, "ONCE MORE") {
				card = "5"
			}
			all = append(all, fmt.Sprintf(`{"ticket": %s, "card": %q, "because": %q, "missing": ""}`, n, card, why))
		}
		return "```json\n[" + strings.Join(all, ",\n") + "]\n```"
	}
	m.mu.Unlock()

	folder := filepath.Join(s.home, "work", "lead")
	for _, args := range [][]string{{"init", "-q", folder}, {"-C", folder, "remote", "add", "origin", s.git.Repo() + ".git"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	s.does(http.MethodPost, "/sessions", fmt.Sprintf(`{"name":"lead","agent":"sovereign-shell","team":"shop","role":"orchestrator","cwd":%q}`, folder), nil)
	s.does(http.MethodGet, "/kanban?repo="+url.QueryEscape(s.git.Repo()+".git"), "", nil) // the person opens the board

	type sheet struct {
		Yours bool
		Card  struct {
			Points  int
			Guessed bool
			Column  string
		}
		Poker *struct {
			Points int
			Cards  []struct {
				Question, Model, Card, Because string
				Round                          int
			}
		}
		Talk []struct{ Text string }
	}
	read := func(number int) (is sheet) {
		s.does(http.MethodGet, fmt.Sprintf("/teams/shop/tickets/%d", number), "", &is)
		return is
	}
	counted := func(from int) (sizes map[string]int) { // the characters that went out since then, by the program
		sizes = map[string]int{}
		for _, text := range m.asked[from:] {
			program := "codex"
			if strings.Contains(text, `"messages"`) {
				program = "opencode"
			}
			sizes[program] += len(text)
		}
		return sizes
	}
	for limit := time.Now().Add(4 * time.Minute); ; time.Sleep(200 * time.Millisecond) {
		var open []string
		for n, kind := range kinds {
			if labels := s.git.See(n + 1).Labels; !slices.Contains(labels, "points/5") {
				open = append(open, fmt.Sprintf("#%d, a %s: %q", n+1, kind, labels))
			}
		}
		if len(open) == 0 {
			break
		} else if time.Now().After(limit) {
			m.mu.Lock()
			t.Logf("the seats were asked:\n%s", strings.Join(packets, "\n=====\n"))
			m.mu.Unlock()
			t.Fatalf("these have no size: %s\n%s", strings.Join(open, "; "), s.output())
		}
	}
	for _, n := range []int{0, 2, 3, 9} { // without a sign-in nobody reads more than ten in a minute
		is := read(n + 1)
		if is.Poker == nil || is.Card.Points != 5 || is.Card.Guessed || is.Card.Column != "ready" {
			t.Errorf("#%d, a %s: %+v", n+1, kinds[n], is)
			continue
		}
		var got []string
		for _, c := range is.Poker.Cards {
			got = append(got, fmt.Sprintf("%d %s %s %s", c.Round, c.Question, c.Model, c.Card))
		}
		slices.Sort(got)
		want := 2
		if n+1 == 4 {
			want = 5
		}
		if len(got) != want || strings.Count(strings.Join(got, " "), "Codex") > 0 || !strings.Contains(strings.Join(got, " "), "GLM-5.4") || !strings.Contains(strings.Join(got, " "), "GPT") {
			t.Errorf("#%d has the cards %q", n+1, got)
		}
		if len(is.Talk) != 1 || is.Talk[0].Text != "Grace says it is an 8." {
			t.Errorf("#%d: what was said about it: %+v", n+1, is.Talk)
		}
	}

	// Whatever went out to a maker, and not only the text that we wrote.
	m.mu.Lock()
	for _, text := range m.asked {
		again := strings.Contains(text, "ONCE MORE")
		for _, no := range []string{"13 points", "Size: 13", "Grace", "grace", "an 8", "points/", "agenity_agenity", "ONLY-CODEX-SAYS-THIS", "ONLY-OPENCODE-SAYS-THIS"} {
			if strings.Contains(text, no) && !(again && strings.HasPrefix(no, "ONLY-")) {
				t.Errorf("a seat gets %q", no)
			}
		}
	}
	// Two get the tickets, both are asked once more about one of them, and a third one sits down for that.
	if len(packets) != 5 {
		t.Errorf("the makers have read %d texts of ours, of the lengths %v", len(packets), lengths(packets))
	}
	ten := counted(0)
	if ten["codex"] == 0 || ten["opencode"] == 0 || ten["codex"]+ten["opencode"] > 160_000 { // that is some 4,000 tokens for each ticket
		t.Errorf("for %d tickets the makers have read so many characters: %v", len(kinds), ten)
	}
	// What the programs name beside that is refused: TestTheRealProgramsAreHeld.
	if offered := slices.Sorted(maps.Keys(m.offered)); !slices.Equal(offered, []string{"exec", "in a script: apply_patch", "in a script: clock", "in a script: clock__curr_time",
		"in a script: list_mcp_resource_templates", "in a script: list_mcp_resources", "in a script: read_mcp_resource", "send_message_to_user_async", "wait"}) {
		t.Errorf("the programs offer them %q", offered)
	}
	before := len(m.asked)
	first["11"], second["11"] = "2", "2"
	m.mu.Unlock()

	// One alone costs more, because each program brings words of its own.
	s.git.Add(boardtest.Issue{Title: "One more", Labels: []string{"type/bug"}, Text: strings.Repeat(about, 4) + "\n\nProven when: a guest sees it."})
	s.does(http.MethodGet, "/kanban?repo="+url.QueryEscape(s.git.Repo()+".git"), "", nil)
	for limit := time.Now().Add(4 * time.Minute); !slices.Contains(s.git.See(11).Labels, "points/2"); time.Sleep(200 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("one more has no size: %q\n%s", s.git.See(11).Labels, s.output())
		}
	}
	m.mu.Lock()
	t.Logf("characters for %d tickets with one talk: %v; for one alone: %v", len(kinds), ten, counted(before))
	m.mu.Unlock()

	s.does(http.MethodPost, "/kanban/size", fmt.Sprintf(`{"repo":%q,"number":1,"points":8}`, s.git.Repo()), nil)
	if is := read(1); !is.Yours || is.Card.Points != 8 || is.Poker == nil || is.Poker.Points != 5 {
		t.Errorf("the person has said 8: %+v", is)
	}
	if is := s.git.See(1); !slices.Contains(is.Labels, "points/8") || slices.Contains(is.Labels, "points/5") {
		t.Errorf("at the Git server it has %q", is.Labels)
	}
	var runs json.RawMessage
	s.does(http.MethodGet, "/sessions", "", &runs)
	if strings.Contains(string(runs), "agenity-seat") {
		t.Errorf("a seat is in the list of agents: %s", runs)
	}
}

func lengths(all []string) (n []int) {
	for _, one := range all {
		n = append(n, len(one))
	}
	return n
}
