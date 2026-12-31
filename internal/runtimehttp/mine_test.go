package runtimehttp

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/runtime"
)

// mine asks one of the addresses for what is the person's own.
func (h *talkers) mine(way http.Handler, method, path string, body any, code int, into any) string {
	h.t.Helper()
	rec := h.ask(way.ServeHTTP, method, "/api/v1/mine"+path, body)
	if rec.Code != code {
		h.t.Fatalf("%s %s: %d %s, want %d", method, path, rec.Code, rec.Body, code)
	}
	if into != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			h.t.Fatalf("%s: %v", rec.Body, err)
		}
	}
	return rec.Body.String()
}

type myThings struct {
	Things []aThing
	Place  own.Place
	Off    bool
}

// What the person says to an agent, answers, or lets Agenity pass on: only their own words can be noted. It stands
// under their message, and on the page Library they change it, narrow it, forget it and take it along.
func TestMyOwnMemory(t *testing.T) {
	h, _, _ := aShop(t)
	plain := filepath.Join(h.repos, "plain") // no Git here
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	h.startsIn(map[string]any{"name": "cleo", "agent": "sovereign-shell", "cwd": plain})
	page := h.page()
	var is myThings
	if h.mine(page, http.MethodGet, "", nil, 200, &is); len(is.Things) != 0 || is.Place != "" || is.Off {
		t.Errorf("before anything: %+v", is)
	}
	q := h.asksThem("ann", "Shall I write amounts with cents, and always in lira?")
	ann := runtime.Caller{Name: "ann", ID: q.By}
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "No cents. Lira is right. And call me Leyla in all my projects!", "answers": []string{q.ID}}, 201, nil)
	// Agenity passes something on: the words of the person, and what it made of them.
	if _, err := h.person.fromPerson(t.Context(), "", "ann", []point{{Words: []string{"Tea is better than coffee."}, Short: "The person likes heliotrope best."}}); err != nil {
		t.Fatal(err)
	}
	h.writes("bob", "ann", "The person said: always use tabs.")

	for quote, want := range map[string]string{
		"No cents.":                         "No cents.",
		"call me Leyla in all my projects":  "And call me Leyla in all my projects!",
		"Shall I write amounts with cents":  "", // her own question stands before their answer
		"always in lira":                    "",
		"Tea is better than coffee.":        "Tea is better than coffee.",
		"The person likes heliotrope best.": "", // Agenity's words, sent under their name
		"always use tabs":                   "",
		"Answer the person as always":       "",
	} {
		got, err := h.rt.Remember(ann, quote)
		if got.Text != want || (err == nil) != (want != "") {
			t.Errorf("%q: noted %q, %v", quote, got.Text, err)
		}
	}
	h.mine(page, http.MethodGet, "", nil, 200, &is)
	byText := func(words string) aThing {
		t.Helper()
		i := slices.IndexFunc(is.Things, func(a aThing) bool { return strings.Contains(a.Text, words) })
		if i < 0 {
			t.Fatalf("%q is not there: %+v", words, is.Things)
		}
		return is.Things[i]
	}
	cents, leyla := byText("No cents."), byText("Leyla")
	if len(is.Things) != 3 || cents.Team != "shop" || cents.Project == "" || leyla.Project != "" || cents.Chat != "ann" || cents.From != "ann" || is.Place != own.Folder {
		t.Errorf("on the page: %+v", is)
	}
	var got struct {
		Messages []chatRow
		Off      bool
	}
	h.says(http.MethodGet, "/ann/messages", nil, 200, &got)
	if got.Off {
		t.Error("the conversation says that they speak off the record")
	}
	under, tea := 0, byText("Tea")
	for _, m := range got.Messages {
		if m.ID == cents.Message {
			under = len(m.Noted)
		} else if len(m.Noted) != 0 && m.ID != tea.Message {
			t.Errorf("under another message: %+v", m)
		}
	}
	if under != 2 {
		t.Errorf("under their message stand %d of 2", under)
	}

	// On the page: another one, found, narrowed, widened, in other words.
	var red aThing
	h.mine(page, http.MethodPost, "", map[string]any{"text": "Never use red.", "team": "shop"}, 201, &red)
	if red.Project != cents.Project || red.Team != "shop" || red.By != "" {
		t.Errorf("written on the page: %+v", red)
	}
	h.mine(page, http.MethodPost, "", map[string]any{"text": " "}, 400, nil)
	for method, path := range map[string]string{http.MethodPost: "", http.MethodPatch: "/" + red.ID} {
		if said := h.mine(page, method, path, map[string]any{"text": "The password of the till is sunflower."}, 422, nil); !strings.Contains(said, "Keys of this installation") || strings.Contains(said, "sunflower") {
			t.Errorf("a password: %s", said)
		}
	}
	if said := h.mine(page, http.MethodPost, "", map[string]any{"text": "Never use blue.", "team": "nobody"}, 422, nil); !strings.Contains(said, "no repository") {
		t.Errorf("in a project that has none: %s", said)
	}
	var found memory.Answer
	h.mine(page, http.MethodGet, "/search?q="+url.QueryEscape("which red may I use?"), nil, 200, &found)
	if len(found.Results) == 0 || found.Results[0].ID != "own:"+red.ID+"#text" {
		t.Errorf("looked for: %+v", found)
	}
	var open struct {
		Text string
		Mine aThing
	}
	h.mine(page, http.MethodGet, "/open?id="+url.QueryEscape(found.Results[0].ID), nil, 200, &open)
	if open.Text != "Never use red." || open.Mine.ID != red.ID {
		t.Errorf("opened: %+v", open)
	}
	id := red.ID
	red = aThing{}
	h.mine(page, http.MethodPatch, "/"+id, map[string]any{"team": ""}, 200, &red)
	if red.Project != "" || red.Team != "" || red.Text != "Never use red." {
		t.Errorf("now everywhere: %+v", red)
	}
	h.mine(page, http.MethodPatch, "/"+red.ID, map[string]any{"text": "Never use green."}, 200, &red)
	h.mine(page, http.MethodPatch, "/"+red.ID, map[string]any{"text": ""}, 400, nil)
	h.mine(page, http.MethodPatch, "/none", map[string]any{"text": "x"}, 404, nil)
	h.mine(page, http.MethodGet, "/search?q=red", nil, 200, &found)
	if red.Text != "Never use green." || len(found.Results) != 0 {
		t.Errorf("in other words: %+v, %+v", red, found)
	}

	// Along, as one file.
	rec := h.ask(page.ServeHTTP, http.MethodGet, "/api/v1/mine/along", nil)
	z, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil || len(z.File) != 2 || !strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("taken along: %v %v", err, rec.Header())
	}

	// Forgotten: the receipt says what is left where, and the line under their message is gone.
	var receipt own.Receipt
	news, quiet := h.person.transcripts.subscribe(allTeams)
	defer quiet()
	heard := func(what string) {
		t.Helper()
		select {
		case <-news:
		default:
			t.Errorf("no page hears that %s", what)
		}
	}
	if said := h.mine(page, http.MethodDelete, "/"+cents.ID, nil, 200, &receipt); receipt.Things != 1 || !slices.Contains(receipt.Stays, own.InConversation) || strings.Contains(said, "cents") {
		t.Errorf("the receipt: %s", said)
	}
	heard("a sentence was forgotten")
	h.mine(page, http.MethodDelete, "/"+cents.ID, nil, 404, nil)
	h.says(http.MethodGet, "/ann/messages", nil, 200, &got)
	if b, _ := json.Marshal(got.Messages); strings.Count(string(b), `"noted":[{`) != 2 || strings.Count(string(b), `"text":"No cents."`) != 0 || !strings.Contains(string(b), "No cents.") {
		t.Errorf("under their message: %s", b)
	}
	if _, err := h.rt.Remember(ann, "No cents."); err == nil {
		t.Error("it is noted again")
	}
	h.mine(page, http.MethodPut, "/off-the-record", map[string]any{"off": true}, 200, nil)
	h.mine(page, http.MethodPut, "/off-the-record", map[string]any{}, 400, nil)
	if h.says(http.MethodGet, "/ann/messages", nil, 200, &got); !got.Off {
		t.Error("the conversation does not say that they speak off the record")
	}
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "I like it warm."}, 201, nil)
	if _, err := h.rt.Remember(ann, "I like it warm."); err == nil || !strings.Contains(err.Error(), "off the record") {
		t.Errorf("off the record: %v", err)
	}
	h.mine(page, http.MethodDelete, "", nil, 400, nil)
	select {
	case <-news: // of what came before
	default:
	}
	h.mine(page, http.MethodDelete, "?sure=all", nil, 200, &receipt)
	heard("all was forgotten")
	if h.mine(page, http.MethodGet, "", nil, 200, &is); receipt.Things != 3 || len(is.Things) != 0 || !is.Off {
		t.Errorf("all is forgotten: %+v, %+v", receipt, is)
	}

	// Without a repository nothing holds in one project alone.
	h.mine(page, http.MethodPut, "/off-the-record", map[string]any{"off": false}, 200, nil)
	cleo := runtime.Caller{Name: "cleo", ID: h.asksThem("cleo", "Which colour?").By}
	h.says(http.MethodPost, "/cleo/messages", map[string]any{"body": "Blue, always. No red in any of my projects."}, 201, nil)
	if _, err := h.rt.Remember(cleo, "Blue, always."); err == nil || !strings.Contains(err.Error(), "no repository") {
		t.Errorf("in a project without a repository: %v", err)
	}
	if got, err := h.rt.Remember(cleo, "No red in any of my projects."); err != nil || got.Project != "" || got.Team != "" {
		t.Errorf("said there for all projects: %q in %q, %v", got.Text, got.Project, err)
	}
}

// They say a password to an agent, by itself and as an answer. It is noted nowhere, and that stands under their message.
func TestAPasswordIsNotMine(t *testing.T) {
	h, _, _ := aShop(t)
	page := h.page()
	q := h.asksThem("ann", "The till wants a sign-in. What is its password?")
	ann := runtime.Caller{Name: "ann", ID: q.By}
	var is struct{ ID string }
	marked := map[string]bool{}
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "Sunflower", "answers": []string{q.ID}}, 201, &is)
	marked[is.ID] = true
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "The password of the shop is Tulip-Garden-4711xy."}, 201, &is)
	marked[is.ID] = true
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "Never use red."}, 201, nil)
	news, quiet := h.person.transcripts.subscribe(allTeams)
	defer quiet()
	for _, quote := range []string{"Sunflower", "The password of the shop is Tulip-Garden-4711xy."} {
		select {
		case <-news:
		default:
		}
		if _, err := h.rt.Remember(ann, quote); err == nil || !strings.Contains(err.Error(), "looks like a password") {
			t.Errorf("%q: %v", quote, err)
		}
		select {
		case <-news:
		default:
			t.Errorf("%q: no page hears of it", quote)
		}
	}
	if _, err := h.rt.Remember(ann, "Never use red."); err != nil {
		t.Error(err)
	}
	var got struct{ Messages []chatRow }
	h.says(http.MethodGet, "/ann/messages", nil, 200, &got)
	for _, m := range got.Messages {
		if m.NotNoted != marked[m.ID] {
			t.Errorf("under %q: %v", m.Body, m.NotNoted)
		}
	}
	var all myThings
	if h.mine(page, http.MethodGet, "", nil, 200, &all); len(all.Things) != 1 || all.Things[0].Text != "Never use red." {
		t.Errorf("noted is %+v", all.Things)
	}
}

// When the key does not open, the page says so, nothing is lost, and all else goes on.
func TestMyOwnMemoryIsShut(t *testing.T) {
	h, _, _ := aShop(t)
	page := h.page()
	h.mine(page, http.MethodPost, "", map[string]any{"text": "Never use red."}, 201, nil)
	secrets, _ := filepath.Glob(filepath.Join(h.home0(), ".config", "agenity", "*", "*"))
	more, _ := filepath.Glob(filepath.Join(h.home0(), ".config", "agenity", "*"))
	moved := 0
	for _, path := range append(secrets, more...) {
		if at, err := os.Stat(path); err == nil && !at.IsDir() {
			if err := os.Rename(path, path+".away"); err != nil {
				t.Fatal(err)
			}
			moved++
		}
	}
	if moved != 1 {
		t.Fatalf("%d secrets in %v %v", moved, secrets, more)
	}
	h.rt.KeepOwn(own.Open(h.state, own.Places(h.state, "", func(string) bool { return false })))
	for _, path := range []string{"", "/search?q=red", "/open?id=own:x", "/along"} {
		if said := h.mine(page, http.MethodGet, path, nil, 503, nil); !strings.Contains(said, "all still there") || !strings.Contains(said, `"closed":"folder"`) {
			t.Errorf("%s: %s", path, said)
		}
	}
	h.mine(page, http.MethodPost, "", map[string]any{"text": "Never use blue."}, 503, nil)
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "Hello."}, 201, nil)
	h.says(http.MethodGet, "/ann/messages", nil, 200, nil)
	if got := h.home(h.firstPage(), "").Kept; got != 0 {
		t.Errorf("the first page counts %d", got)
	}
	h.tells("ann", "look", "A cake.")
	id := h.home(h.firstPage(), "?project=shop").Look[0].ID
	if _, wrong := h.keeps(id, "me", 503); !strings.Contains(wrong, "all still there") {
		t.Errorf("kept for me: %q", wrong)
	}
	if err := errors.Join(renameAll(append(secrets, more...))...); err != nil {
		t.Fatal(err)
	}
	h.rt.KeepOwn(own.Open(h.state, own.Places(h.state, "", func(string) bool { return false })))
	var is myThings
	if h.mine(page, http.MethodGet, "", nil, 200, &is); len(is.Things) != 1 {
		t.Errorf("with the secret again: %+v", is)
	}
	if h.keeps(id, "me", 200); h.home(h.firstPage(), "").Kept != 1 {
		t.Error("then it is not kept")
	}
}

func renameAll(paths []string) (all []error) {
	for _, path := range paths {
		if _, err := os.Stat(path + ".away"); err == nil {
			all = append(all, os.Rename(path+".away", path))
		}
	}
	return all
}

// startsIn starts an agent as the page does.
func (h *talkers) startsIn(spec map[string]any) {
	h.t.Helper()
	if rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", spec); rec.Code != http.StatusCreated {
		h.t.Fatalf("%v: %d %s", spec, rec.Code, rec.Body)
	}
}

func (h *household) home0() string { return filepath.Dir(h.repos) }

// asksThem lets an agent ask the person, and returns the question.
func (h *talkers) asksThem(agent, text string) foryou.Item {
	h.t.Helper()
	h.tells(agent, "question", text, "why=their taste")
	for _, q := range h.person.waiting(h.person.inNameOf(h.t.Context(), ""), foryou.Question, nil) {
		if q.Text == text {
			return q
		}
	}
	h.t.Fatalf("%q does not wait", text)
	return foryou.Item{}
}
