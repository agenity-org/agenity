package board

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/connectors/podman"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/forge/forgetest"
	"github.com/agenity-org/agenity/internal/runtime"
)

// connected is a state folder with these accounts, the oldest first.
func connected(t *testing.T, accounts ...runtime.GitProvider) (stateDir string) {
	t.Helper()
	t.Setenv("GITHUB_TOKEN", "")
	stateDir = t.TempDir()
	var list []*runtime.GitProvider
	for i, a := range accounts {
		its, _ := forge.Of(a.Kind)
		a.For = its.Mark
		a.ID, a.RegisteredAt = fmt.Sprint(i), time.Unix(int64(i), 0)
		list = append(list, &a)
	}
	if err := runtime.SaveGitProviders(stateDir, list); err != nil {
		t.Fatal(err)
	}
	return stateDir
}

func open(t *testing.T, h *boardtest.Host, token string) *Board {
	t.Helper()
	state := connected(t, runtime.GitProvider{Kind: h.Is(), RepoURL: h.URL, Token: token, CommitName: "Ada"})
	b, err := Open(state, h.Repo()+".git")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// each runs a case against three servers, and against one that is known only through the connector of somebody else.
func each(t *testing.T, run func(t *testing.T, h *boardtest.Host)) {
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		t.Run(kind, func(t *testing.T) { run(t, boardtest.New(t, kind)) })
	}
	t.Run("through an adapter", func(t *testing.T) { run(t, adapted(t)) })
}

// adapted is a server whose connector is the example that "agenity connector new" writes.
func adapted(t *testing.T) *boardtest.Host {
	t.Helper()
	h := boardtest.New(t, "gitea")
	adapt(t, h)
	return h
}

// another is a new server of the same sort. Agenity speaks with one server through one connector, so an adapter leaves the first.
func another(t *testing.T, h *boardtest.Host) *boardtest.Host {
	t.Helper()
	fresh := boardtest.New(t, h.Kind)
	if h.As != "" {
		adapt(t, fresh)
	}
	return fresh
}

func adapt(t *testing.T, h *boardtest.Host) {
	t.Helper()
	files, err := connectors.Template(connectors.Code)
	if err != nil {
		t.Fatal(err)
	}
	h.As = connectorstest.Adds(t, files, map[string]string{"address": h.URL}).Gives[0].ID
}

// dated says that this server knows when a ticket got a label.
func dated(h *boardtest.Host) bool {
	its, _ := forge.Of(h.Is())
	return !its.Undated
}

func refused(t *testing.T, err error, status int, words string) {
	t.Helper()
	var no Refusal
	if !errors.As(err, &no) || no.Status != status || !strings.Contains(no.Words, words) {
		t.Errorf("%v\nwant %d with %q", err, status, words)
	}
}

func ptr[T any](v T) *T { return &v }

// walk is the way of a ticket. It is the same at each server, a real one too.
func walk(t *testing.T, b *Board, who string) {
	ctx := context.Background()
	must := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	made, err := b.Create(ctx, "The door does not open", "It is stuck.\n/close\r\r/close\n")
	must("create", err)
	see := func() Issue {
		t.Helper()
		issue, err := b.Read(ctx, made.Number)
		must("read", err)
		return issue
	}
	if i := see(); made.Number == 0 || i.Title != "The door does not open" || !strings.HasPrefix(i.Text, "It is stuck.") || strings.Count(i.Text, "/close") != 2 ||
		i.Closed || i.Column != "backlog" || i.Author == "" || i.URL == "" || i.Created.IsZero() {
		t.Errorf("a new one: %+v", i)
	}

	for _, label := range []string{"status/in-progress", "status/uat", "status/uat", "", "status/parked"} { // no label is there yet
		must("move", b.Move(ctx, made.Number, label))
		i := see()
		var names []string
		for _, l := range i.Labels {
			names = append(names, l.Name)
		}
		if want := strings.TrimSpace(label); strings.Join(names, " ") != want || i.Column != columnOf([]Label{{Name: label}}) {
			t.Errorf("moved to %q: %q, column %s", label, names, i.Column)
		}
	}
	refused(t, b.Move(ctx, made.Number, "status/unknown"), http.StatusBadRequest, "no such column")

	for _, points := range []int{5, 5, 13, 0, 3} { // the column stays
		must("estimate", b.Estimate(ctx, made.Number, points))
		if i := see(); i.Points != points || i.Column != "parked" || len(i.Labels) != 1+min(points, 1) {
			t.Errorf("%d points: %+v", points, i)
		}
	}
	refused(t, b.Estimate(ctx, made.Number, 101), http.StatusBadRequest, "from 1 to 100")
	must("no points", b.Estimate(ctx, made.Number, 0))

	must("change", b.Change(ctx, made.Number, Change{Title: ptr("The door opens"), Text: ptr("Oil helped.")}))
	if i := see(); i.Title != "The door opens" || i.Text != "Oil helped." || i.Closed {
		t.Errorf("changed: %+v", i)
	}
	must("title alone", b.Change(ctx, made.Number, Change{Title: ptr("It opens")}))
	if i := see(); i.Title != "It opens" || i.Text != "Oil helped." {
		t.Errorf("only the title: %+v", i)
	}

	first, err := b.Comment(ctx, made.Number, "First\n/close")
	must("comment", err)
	second, err := b.Comment(ctx, made.Number, "Second")
	must("comment", err)
	i := see()
	comments, err := b.Comments(ctx, i)
	must("comments", err)
	if len(comments) != 2 || first == 0 || comments[0].ID != first || comments[1].ID != second || i.Closed || i.Comments != 2 || !strings.HasPrefix(comments[0].Text, "First") || comments[1].Text != "Second" || comments[0].Author == "" || comments[0].Created.IsZero() {
		t.Errorf("the comments: %+v of %d", comments, i.Comments)
	}

	must("assign", b.Change(ctx, made.Number, Change{Assignee: &who}))
	if i := see(); !slices.Equal(i.Assignees, []string{who}) {
		t.Errorf("given to %q", i.Assignees)
	}
	must("assign nobody", b.Change(ctx, made.Number, Change{Assignee: ptr("")}))
	if i := see(); len(i.Assignees) != 0 {
		t.Errorf("still given to %q", i.Assignees)
	}
	refused(t, b.Change(ctx, made.Number, Change{Assignee: ptr("nobody-of-this-name")}), http.StatusUnprocessableEntity, "cannot be given to “nobody-of-this-name”")

	listed := func(state string) bool {
		t.Helper()
		list, _, err := b.List(ctx, state)
		must("list", err)
		return slices.ContainsFunc(list, func(i Issue) bool { return i.Number == made.Number })
	}
	must("close", b.Change(ctx, made.Number, Change{Closed: ptr(true)}))
	if i := see(); !i.Closed || i.Ended == nil || i.Dropped || listed("") || !listed("closed") || !listed("all") {
		t.Errorf("a closed one is in the wrong list, or does not say when: %+v", i)
	}
	must("open again", b.Change(ctx, made.Number, Change{Closed: ptr(false)}))
	if i := see(); i.Closed || i.Ended != nil || !listed("open") || listed("closed") || see().Column != "parked" {
		t.Error("one that is open again is in the wrong list")
	}
	_, _, err = b.List(ctx, "some")
	refused(t, err, http.StatusBadRequest, "“open”")

	_, err = b.Read(ctx, 9999)
	refused(t, err, http.StatusNotFound, "There is no issue #9999 in this repository.")
	_, err = b.Comment(ctx, 9999, "x")
	refused(t, err, http.StatusNotFound, "There is no issue #9999")
	refused(t, b.Move(ctx, 9999, "status/uat"), http.StatusNotFound, "There is no issue #9999")
	refused(t, b.Move(ctx, 9999, ""), http.StatusNotFound, "There is no issue #9999")
}

func TestATicketGoesTheSameWayAtEachServer(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) { walk(t, open(t, h, h.Token), "grace") })
}

// A Gitea that runs, see scripts/board-real-gitea.sh.
func TestATicketGoesTheSameWayAtARealGitea(t *testing.T) {
	address, token, password := os.Getenv("AGENITY_TEST_GITEA"), os.Getenv("AGENITY_TEST_GITEA_TOKEN"), os.Getenv("AGENITY_TEST_GITEA_PASSWORD")
	if address == "" {
		t.Skip("AGENITY_TEST_GITEA names no Gitea")
	}
	of := func(user, secret, repo string) *Board {
		b, err := Open(connected(t, runtime.GitProvider{Kind: "gitea", RepoURL: address, User: user, Token: secret}), address+repo)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	b := of("", token, "/ada/app")
	walk(t, b, "ada")
	walk(t, of("ada", password, "/ada/app"), "ada") // as the built-in one is asked
	for n := range 60 {
		if _, err := b.Create(context.Background(), fmt.Sprint("Issue ", n), ""); err != nil {
			t.Fatal(err)
		}
	}
	if list, more, err := b.List(context.Background(), ""); len(list) != 62 || more || err != nil || list[0].Title != "Issue 59" {
		t.Errorf("%d issues, more %v, %v", len(list), more, err)
	}
	_, _, err := of("", token, "/ada/none").List(context.Background(), "")
	refused(t, err, http.StatusUnprocessableEntity, "may not see the issues")
	_, _, err = of("", token, "/ada/no-issues").List(context.Background(), "")
	refused(t, err, http.StatusUnprocessableEntity, "switched off on Gitea at ")
	reader := of("", os.Getenv("AGENITY_TEST_GITEA_READS"), "/ada/app")
	if _, _, err := reader.List(context.Background(), ""); err != nil {
		t.Error(err)
	}
	refused(t, reader.Move(context.Background(), 1, "status/uat"), http.StatusUnprocessableEntity, "may not change the issues of this repository. Connect one that may, with a token for “issue: read and write”")
}

// The real GitHub: AGENITY_TEST_GITHUB is the address of a repository, AGENITY_TEST_GITHUB_TOKEN may
// write its issues, AGENITY_TEST_GITHUB_USER is one to whom they can be given. It leaves a closed issue.
func TestATicketGoesTheSameWayAtTheRealGitHub(t *testing.T) {
	address := os.Getenv("AGENITY_TEST_GITHUB")
	if address == "" {
		t.Skip("AGENITY_TEST_GITHUB names no repository")
	}
	b, err := Open(connected(t, runtime.GitProvider{Kind: "github", RepoURL: "https://github.com", Token: os.Getenv("AGENITY_TEST_GITHUB_TOKEN")}), address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { // also when the walk ends early
		list, _, err := b.List(context.Background(), "")
		for _, i := range list {
			if i.Title == "It opens" || i.Title == "The door opens" || i.Title == "The door does not open" {
				err = errors.Join(err, b.Change(context.Background(), i.Number, Change{Closed: ptr(true)}))
			}
		}
		if err != nil {
			t.Error(err)
		}
	}()
	walk(t, b, os.Getenv("AGENITY_TEST_GITHUB_USER"))

	// How long its list stays behind; that is why its service has forge.Late.
	ctx := context.Background()
	made, err := b.Create(ctx, "It opens", "")
	if err == nil {
		err = b.Change(ctx, made.Number, Change{Closed: ptr(true)})
	}
	if err != nil {
		t.Fatal(err)
	}
	for began := time.Now(); ; time.Sleep(500 * time.Millisecond) {
		var said []struct{ Number int }
		err := b.at.ask(ctx, http.MethodGet, "/issues?state=closed&per_page=100", nil, &said)
		there := slices.ContainsFunc(said, func(i struct{ Number int }) bool { return i.Number == made.Number })
		if took := time.Since(began); there || err != nil || took > 30*time.Second {
			t.Logf("its list shows a closed issue after %s: %v (%v)", took.Round(time.Millisecond), there, err)
			break
		}
	}
}

// The list of a GitHub stays behind for a while. What was written here is there at once.
func TestWhatWasWrittenIsInTheList(t *testing.T) {
	h := boardtest.New(t, "github")
	b, ctx := open(t, h, h.Token), context.Background()
	old, err := b.Create(ctx, "Old", "")
	if err != nil {
		t.Fatal(err)
	}
	h.ListStands()
	made, err := b.Create(ctx, "New", "")
	if err = errors.Join(err, b.Change(ctx, old.Number, Change{Closed: ptr(true)}), b.Move(ctx, made.Number, "status/uat")); err != nil {
		t.Fatal(err)
	}
	for state, want := range map[string]string{"open": "New uat false", "closed": "Old backlog true", "all": "New uat false, Old backlog true"} {
		list, _, err := b.List(ctx, state)
		var got []string
		for _, i := range list {
			got = append(got, fmt.Sprint(i.Title, " ", i.Column, " ", i.Closed))
		}
		if strings.Join(got, ", ") != want || err != nil {
			t.Errorf("%s: %q, %v, want %q", state, got, err, want)
		}
	}
}

// Pull requests are no tickets, and more than one page is read. The newest come first.
func TestAllIssuesAreListed(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		if h.Kind == "gitea" {
			h.Largest = 30 // the server decides, whatever it is asked for
		}
		for n := range 250 {
			h.Add(boardtest.Issue{Title: fmt.Sprint("Issue ", n), Labels: []string{"bug"}})
			if n%50 == 0 && h.Kind != "gitlab" {
				h.Add(boardtest.Issue{Title: "Pull request", Pull: true})
			}
		}
		b := open(t, h, h.Token)
		list, more, err := b.List(context.Background(), "")
		if err != nil || more || len(list) != 250 || list[0].Title != "Issue 249" || list[249].Title != "Issue 0" {
			t.Fatalf("%d issues, more %v, %v", len(list), more, err)
		}
		if l := list[0].Labels; len(l) != 1 || l[0].Name != "bug" || !strings.EqualFold(l[0].Color, "00aabb") {
			t.Errorf("its labels: %+v", l)
		}
		if h.Kind != "gitlab" {
			_, err := b.Read(context.Background(), 2)
			refused(t, err, http.StatusNotFound, "#2 is a pull request")
		}
		h.Largest = map[string]int{"gitea": 50}[h.Kind]
		for n := range 251 {
			h.Add(boardtest.Issue{Title: fmt.Sprint("Later ", n)})
		}
		if list, more, err = b.List(context.Background(), ""); err != nil || !more || len(list) != 500 || list[0].Title != "Later 250" {
			t.Errorf("of 501 issues: %d, more %v, %v", len(list), more, err)
		}
	})
}

// However many are closed, the old ones that are still open are there with them.
func TestOldOpenIssuesAreListedBesideManyClosedOnes(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Add(boardtest.Issue{Title: "Old, and still open"})
		for range 501 {
			h.Add(boardtest.Issue{Title: "Done", Closed: true})
		}
		h.Add(boardtest.Issue{Title: "New"})
		list, more, err := open(t, h, h.Token).List(context.Background(), "all")
		if err != nil || !more || len(list) != 502 || list[0].Title != "New" || list[1].Title != "Done" || list[501].Title != "Old, and still open" {
			t.Errorf("%d issues, more %v, %v", len(list), more, err)
		}
	})
}

func TestTheNewestCommentsAreRead(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		i := h.Add(boardtest.Issue{Title: "A long talk"})
		for n := range 250 {
			i.Comments = append(i.Comments, fmt.Sprint("Comment ", n))
		}
		b := open(t, h, h.Token)
		issue, err := b.Read(context.Background(), 1)
		if err != nil {
			t.Fatal(err)
		}
		comments, err := b.Comments(context.Background(), issue)
		if err != nil || len(comments) < 150 || comments[len(comments)-1].Text != "Comment 249" || comments[len(comments)-2].Text != "Comment 248" {
			t.Errorf("%d comments, %v", len(comments), err)
		}
	})
}

// The label of a column can be behind many others, and written in another way.
func TestTheLabelOfAColumnIsFound(t *testing.T) {
	h := boardtest.New(t, "gitea")
	for n := range 130 {
		h.Label(fmt.Sprint("label ", n))
	}
	h.Label("Status/UAT")
	h.Add(boardtest.Issue{Title: "x"})
	if err := open(t, h, h.Token).Move(context.Background(), 1, "status/uat"); err != nil {
		t.Fatal(err)
	}
	if got := h.See(1).Labels; !slices.Equal(got, []string{"Status/UAT"}) || len(h.Labels()) != 131 {
		t.Errorf("%q of %d labels", got, len(h.Labels()))
	}
	// Those that come at once make one label.
	boards, done := []*Board{}, make(chan error)
	for range 8 {
		h.Add(boardtest.Issue{Title: "y"})
		boards = append(boards, open(t, h, h.Token))
	}
	for n, b := range boards {
		go func() { done <- b.Move(context.Background(), n+1, "status/parked") }()
	}
	for range boards {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if n := len(h.Labels()); n != 132 {
		t.Errorf("%d labels, want 132", n)
	}
}

// A refusal changes nothing, and the sentence says what the token needs.
func TestARefusalLeavesTheIssueWhereItWas(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Add(boardtest.Issue{Title: "x", Labels: []string{"status/in-progress", "bug"}})
		b := open(t, h, h.Reads)
		if list, _, err := b.List(context.Background(), ""); err != nil || len(list) != 1 || list[0].Column != "in-progress" {
			t.Fatalf("%+v %v", list, err)
		}
		words := map[forge.Kind]string{"github": "“repo”, or “Issues: read and write”", "gitlab": "“api”", "gitea": "“issue: read and write”",
			"example-git": "read and write for repositories, tickets and pull requests"}[h.Is()]
		words = fmt.Sprintf("The connected account at %s (Ada) may not change the issues of this repository. Connect one that may, with a token for %s, under Connectors.", b.Server, words)
		h.Changes()
		refused(t, b.Move(context.Background(), 1, "status/uat"), http.StatusUnprocessableEntity, words)
		if asked := h.Changes(); len(asked) != 1 || strings.HasPrefix(asked[0], "DELETE") {
			t.Errorf("a refused move went on: %q", asked) // the new label comes first
		}
		_, err := b.Create(context.Background(), "y", "")
		for what, err := range map[string]error{
			"move": b.Move(context.Background(), 1, "status/uat"), "back": b.Move(context.Background(), 1, ""), "create": err,
			"change": b.Change(context.Background(), 1, Change{Title: ptr("y")}), "comment": alone(b.Comment(context.Background(), 1, "y")),
			"assign": b.Change(context.Background(), 1, Change{Assignee: ptr("ada")}),
		} {
			t.Run(what, func(t *testing.T) { refused(t, err, http.StatusUnprocessableEntity, words) })
		}
		if i := h.See(1); i.Title != "x" || !slices.Equal(i.Labels, []string{"status/in-progress", "bug"}) || len(i.Comments) != 0 {
			t.Errorf("a refusal changed it: %+v", i)
		}
	})
}

func TestTheBoardSaysWhatHelps(t *testing.T) {
	ctx := context.Background()
	each(t, func(t *testing.T, h *boardtest.Host) {
		b := open(t, h, "an-old-token")
		at := b.Server
		if want := map[forge.Kind]string{"github": "GitHub", "gitlab": "GitLab", "gitea": "Gitea", "example-git": "Example Git"}[h.Is()] + " at 127.0.0.1:"; !strings.HasPrefix(at, want) {
			t.Errorf("the server is called %q", at)
		}
		_, _, err := b.List(ctx, "")
		refused(t, err, http.StatusUnprocessableEntity, at+" does not accept the stored token any more. Connect your account there again under Connectors.")

		b = open(t, h, h.Token)
		other, err := Open(connected(t, runtime.GitProvider{Kind: h.Is(), RepoURL: h.URL, Token: h.Token, DisplayName: "Work"}), h.URL+"/ada/other")
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = other.List(ctx, "")
		refused(t, err, http.StatusUnprocessableEntity, "The connected account at "+at+" (Work) may not see the issues of this repository. Connect one that may, with a token for ")

		for status, words := range map[int]string{
			http.StatusBadGateway:      " has a problem at the moment. Try again in a few minutes.",
			http.StatusTooManyRequests: " answers no more questions for the moment. Try again in an hour.",
		} {
			h.Fail(status)
			_, _, err := b.List(ctx, "")
			var no Refusal
			if !errors.As(err, &no) || no.Words != at+words {
				t.Errorf("at %d: %v", status, err)
			}
			h.Fail(0)
		}

		h.Off = true
		_, _, err = b.List(ctx, "")
		refused(t, err, http.StatusUnprocessableEntity, "The issues of this repository are switched off on "+at+". Switch them on there")
		_, err = b.Create(ctx, "x", "")
		refused(t, err, http.StatusUnprocessableEntity, "are switched off")
	})
}

// A public repository is read without an account, and a change needs one.
func TestAPublicRepositoryNeedsNoAccount(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Private = false
		h.Add(boardtest.Issue{Title: "x"})
		b := open(t, h, h.Token)
		b.at.keys = nil
		if list, _, err := b.List(context.Background(), ""); err != nil || len(list) != 1 {
			t.Errorf("%+v %v", list, err)
		}
		refused(t, b.Move(context.Background(), 1, "status/uat"), http.StatusUnprocessableEntity, "To change an issue, connect your account at "+b.Server)
		h.Private = true
		_, _, err := b.List(context.Background(), "")
		refused(t, err, http.StatusUnprocessableEntity, "To see the issues of this repository, connect your account at "+b.Server)
		if asked := h.Changes(); len(asked) != 0 {
			t.Errorf("without an account it asked for %q", asked)
		}
	})
}

func TestAServerThatDoesNotAnswer(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		gone := httptest.NewServer(http.NotFoundHandler())
		gone.Close()
		if h.URL = gone.URL; h.As != "" {
			adapt(t, h)
		}
		b := open(t, h, h.Token)
		_, _, err := b.List(context.Background(), "")
		refused(t, err, http.StatusBadGateway, b.Server+" does not answer. Try again in a few minutes.")
	})
}

// Of the built-in Git server Agenity knows why it does not run.
func TestTheBuiltInGitThatDoesNotRun(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "podman"), []byte("#!/bin/sh\necho 'Error: no route to host'\nexit 125\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	was := podman.Socket // Agenity is in a container itself here, where that Git server is one beside it
	podman.Socket = filepath.Join(bin, "podman.sock")
	t.Cleanup(func() { podman.Socket = was })
	if err := os.WriteFile(podman.Socket, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	state := connected(t, runtime.GitProvider{Kind: "gitea", RepoURL: "http://127.0.0.1:2", Token: "x"})
	if err := os.MkdirAll(filepath.Join(state, "embedded-gitea"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "embedded-gitea", "credentials.json"), []byte(`{"clone_url_base":"http://127.0.0.1:1","admin_pass":"made-up"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, why := runtime.EnsureEmbeddedGitea(state, "")
	if why == nil || !strings.Contains(why.Error(), "no route to host") {
		t.Fatalf("got %v", why)
	}
	for address, want := range map[string]string{
		"http://127.0.0.1:1/chepherd-admin/shop": why.Error(),
		"http://127.0.0.1:2/ada/app":             "Gitea at 127.0.0.1:2 does not answer. Try again in a few minutes.",
	} {
		b, err := Open(state, address)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = b.List(context.Background(), "")
		refused(t, err, http.StatusBadGateway, want)
	}
}

// A page of the web in the place of an answer is none either.
func TestAPageOfTheWebIsNoAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<html>")) }))
	t.Cleanup(srv.Close)
	h := boardtest.New(t, "gitea")
	h.URL = srv.URL
	_, _, err := open(t, h, h.Token).List(context.Background(), "")
	refused(t, err, http.StatusBadGateway, "does not answer")
}

// Which server it is, and which accounts it is asked with. The token of one server goes
// to no other one.
func TestWhoIsAsked(t *testing.T) {
	forgetest.Needs(t, "github", "gitlab", "bitbucket")
	state := connected(t,
		runtime.GitProvider{Kind: "github", RepoURL: "https://github.com", Token: "of-github"},
		runtime.GitProvider{Kind: "github", RepoURL: "https://github.example.com", Token: "of-the-company"},
		runtime.GitProvider{Kind: "gitlab", RepoURL: "https://gitlab.com/", Token: "of-gitlab"},
		runtime.GitProvider{Kind: "gitlab", RepoURL: "https://code.example.com/gitlab", Token: "in-a-folder"},
		runtime.GitProvider{Kind: "gitea", RepoURL: "https://git.example.com", Token: "older"},
		runtime.GitProvider{Kind: "gitlab", RepoURL: "https://git.example.com", Token: "of-another-kind"},
		runtime.GitProvider{Kind: "gitea", RepoURL: "https://git.example.com", Token: "a-password", User: "ada"},
		runtime.GitProvider{Kind: "gitea", RepoURL: "https://git.example.com"},
		runtime.GitProvider{Kind: "bitbucket", RepoURL: "https://bitbucket.org", Token: "of-bitbucket"},
	)
	if err := os.MkdirAll(filepath.Join(state, "embedded-gitea"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "embedded-gitea", "credentials.json"), []byte(`{"clone_url_base":"http://gitea.local:3000","admin_pass":"made-up"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "embedded-gitea", "logins.json"), []byte(`[{"path":"chepherd-admin/sandbox-1","id":1,"user":"agenity-sandbox-1","token":"its-own"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_TOKEN", "of-the-daemon")
	for address, want := range map[string]struct {
		server, api string
		tokens      []string
	}{
		"https://github.com/ada/app":                       {"GitHub", "https://api.github.com/repos/ada/app", []string{"of-github", "of-the-daemon"}},
		"git@github.com:ada/app.git":                       {"GitHub", "https://api.github.com/repos/ada/app", []string{"of-github", "of-the-daemon"}},
		"https://user:secret@www.github.com/ada/app.git/":  {"GitHub", "https://api.github.com/repos/ada/app", []string{"of-github", "of-the-daemon"}},
		"https://github.example.com/ada/app.git":           {"GitHub at github.example.com", "https://github.example.com/api/v3/repos/ada/app", []string{"of-the-company"}},
		"https://gitlab.com/group/team/app":                {"GitLab", "https://gitlab.com/api/v4/projects/group%2Fteam%2Fapp", []string{"of-gitlab"}},
		"https://code.example.com/gitlab/group/app":        {"GitLab at code.example.com", "https://code.example.com/gitlab/api/v4/projects/group%2Fapp", []string{"in-a-folder"}},
		"ssh://git@git.example.com/ada/app":                {"Gitea at git.example.com", "https://git.example.com/api/v1/repos/ada/app", []string{"ada:a-password", "older"}},
		"http://gitea.local:3000/chepherd-admin/sandbox-1": {"Gitea at gitea.local:3000", "http://gitea.local:3000/api/v1/repos/chepherd-admin/sandbox-1", []string{"agenity-sandbox-1:its-own"}},
		"https://codeberg.org/ada/app":                     {"Gitea at codeberg.org", "https://codeberg.org/api/v1/repos/ada/app", nil},
	} {
		b, err := Open(state, address)
		if err != nil {
			t.Errorf("%s: %v", address, err)
			continue
		}
		var tokens []string
		for _, k := range b.at.keys {
			tokens = append(tokens, k.token)
		}
		if b.Server != want.server || b.at.api != want.api || !slices.Equal(tokens, want.tokens) {
			t.Errorf("%s: %s, %s, %q\nwant %+v", address, b.Server, b.at.api, tokens, want)
		}
	}
	for address, words := range map[string]string{
		"https://bitbucket.org/ada/app":            "The Board cannot show the issues of Bitbucket. It works with repositories on GitHub, GitLab and Gitea.",
		"https://elsewhere.example.org/ada/app":    "To see the issues of this repository, connect your account at elsewhere.example.org under Connectors.",
		"https://github.com.example.org/ada/app":   "connect your account at github.com.example.org",
		"https://code.example.com/ada/app":         "connect your account at code.example.com", // not in the folder of its GitLab
		"https://github.com/ada/app/../../user":    "This is not the address of a repository on GitHub.",
		"https://gitlab.com/group/%2e%2e/%2e%2e/x": "This is not the address of a repository on GitLab.",
		"https://github.com/ada":                   "This is not the address of a repository on GitHub.",
		"":                                         "This is not the address of one.",
		"%":                                        "This is not the address of one.",
		"/home/ada/app":                            "This is not the address of one.",
	} {
		var no Refusal
		if b, err := Open(state, address); !errors.As(err, &no) || !strings.Contains(no.Words, words) || no.Status == http.StatusUnauthorized {
			t.Errorf("%s: %+v %v", address, b, err)
		}
	}
}

func TestTheWordsOfARateLimit(t *testing.T) {
	s := &server{kind: "github", name: "GitHub"}
	err := &discovery.HTTPError{Kind: s.kind, Status: http.StatusForbidden, Said: `{"message":"API rate limit exceeded for 192.0.2.1."}`}
	if no := s.words(err, http.StatusForbidden, false); no.Words != "GitHub answers no more questions for the moment. Try again in an hour." {
		t.Error(no)
	}
}

// alone is the error of what returns something more.
func alone(_ int64, err error) error { return err }
