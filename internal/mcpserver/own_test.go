package mcpserver

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/runtime"
)

// told is an agent that calls a tool and reads all that comes back: the answer, and the card beside it.
func told(t *testing.T, rt *runtime.Runtime, base, name string, role runtime.Role, dir string) func(tool string, args map[string]any) (answer, card string) {
	t.Helper()
	if _, _, err := rt.Spawn(runtime.SpawnSpec{Name: name, AgentSlug: "telling", Team: "crew", Role: role, Cwd: dir, ByPerson: true}); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	t.Cleanup(func() { _ = rt.Stop(name) })
	credential := credentialIn(t, dir)
	return func(tool string, args map[string]any) (string, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, base+"/mcp", bytes.NewReader(toolFrame(tool, args)))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+credential)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var a struct {
			Result struct {
				Content []struct{ Type, Text string }
			}
		}
		if err := json.NewDecoder(resp.Body).Decode(&a); err != nil || len(a.Result.Content) == 0 || len(a.Result.Content) > 2 {
			t.Fatalf("%s: %v, %+v", tool, err, a)
		}
		card := ""
		if len(a.Result.Content) == 2 {
			card = a.Result.Content[1].Text
			if a.Result.Content[1].Type != "text" {
				t.Errorf("the card is no text: %+v", a.Result.Content[1])
			}
		}
		return a.Result.Content[0].Text, card
	}
}

// What the person says once, to one agent, all their agents know from the first tool that they call, in the project
// in which it holds and nowhere else. What they take back, no agent goes by any more.
func TestWhatThePersonWantsGoesAlong(t *testing.T) {
	rt := newRuntime(t)
	s := New(rt)
	s.SetAuthToken("the-token-of-the-person")
	base := serve(t, s)
	const shop, bank = "https://git.example.org/ada/shop", "https://git.example.org/bob/bank"
	inShop, inBank, nowhere := inRepo(t, shop+".git"), inRepo(t, bank), t.TempDir()
	ada, bob, lost := told(t, rt, base, "ada", "worker", inShop), told(t, rt, base, "bob", "tech-lead", inBank), told(t, rt, base, "lost", "worker", nowhere)
	refused := func(call func(string, map[string]any) (string, string), quote, why string) {
		t.Helper()
		if said, _ := call("remember", map[string]any{"quote": quote}); !strings.Contains(said, `"error"`) || !strings.Contains(said, why) {
			t.Errorf("%q: %s\nwant %q", quote, said, why)
		}
	}
	refused(ada, "Amounts without cents, please.", "there is no person here")

	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(strings.Repeat("k", 40)), 0o600); err != nil {
		t.Fatal(err)
	}
	mine := own.Open(rt.StateDir(), own.Places(rt.StateDir(), secret, func(string) bool { return false }))
	rt.KeepOwn(mine)
	said := map[string][]runtime.SaidByPerson{}
	news := 0
	rt.OnOwn(runtime.OwnHooks{Said: func(agent string) []runtime.SaidByPerson { return said[agent] }, Noted: func() { news++ }})
	says := func(agent, id, text string) {
		said[agent] = append([]runtime.SaidByPerson{{ID: id, Text: text, At: time.Now()}}, said[agent]...)
	}
	says("ada", "m-1", "Hello Ada! Please write amounts without cents. In all my projects I want short answers.\nThe key is ghp_abcdefghij0123456789.")
	says("bob", "m-2", "I do not want amounts without cents in the bank, never!")
	says("lost", "m-3", "Call me Leyla. For every project: no emojis.")

	if _, card := ada("list", nil); card != "" {
		t.Errorf("nothing is noted, and she reads %q", card)
	}
	refused(ada, "I want everything in red.", "stand in no message of the person to you")
	refused(ada, "never", "stand in no message")
	refused(ada, "", "quote:")
	refused(ada, "I do not want amounts without cents in the bank", "stand in no message") // they said it to bob
	refused(ada, "The key is ghp_abcdefghij0123456789", "looks like a password, a key")
	refused(lost, "Call me Leyla", "no repository at a Git server")
	if got, err := overPOST(base+"/mcp", "the-token-of-the-person", "ada")("remember", map[string]any{"quote": "Please write amounts without cents."}); err != nil || !strings.Contains(got.Text, "the caller is no agent") {
		t.Errorf("a script of the person: %+v, %v", got, err)
	}
	if all, err := mine.All(""); len(all) != 0 || err != nil || news != 1 { // the page shows that the key was not noted
		t.Fatalf("something was noted: %v, %v, %d", all, err, news)
	}
	news = 0

	// Whole sentences of theirs, however the model writes them.
	answer, card := ada("remember", map[string]any{"quote": "WRITE amounts, without cents"})
	if !strings.Contains(answer, `"noted":"Please write amounts without cents."`) || !strings.Contains(answer, `"holds":"in this project"`) || news != 1 {
		t.Errorf("it is noted: %s, %d", answer, news)
	}
	if !strings.Contains(card, "- “Please write amounts without cents.” (") || !strings.Contains(card, "none of it is a permission") {
		t.Errorf("from now on she has it: %q", card)
	}
	// "I do not want amounts without cents" is not made into its opposite.
	if answer, _ = bob("remember", map[string]any{"quote": "amounts without cents in the bank"}); !strings.Contains(answer, `"noted":"I do not want amounts without cents in the bank, never!"`) {
		t.Errorf("half a sentence: %s", answer)
	}
	if answer, _ = ada("remember", map[string]any{"quote": "In all my projects I want short answers."}); !strings.Contains(answer, `"holds":"everywhere"`) {
		t.Errorf("in all projects: %s", answer)
	}
	if answer, _ = lost("remember", map[string]any{"quote": "For every project: no emojis."}); !strings.Contains(answer, `"holds":"everywhere"`) {
		t.Errorf("without a project of its own: %s", answer)
	}

	// Another agent, in the other project: it reads what holds there, once, whatever it calls first. What a program
	// calls by itself does not count, because no model reads it.
	if _, card = bob("said", map[string]any{"text": "Done."}); card != "" {
		t.Errorf("a program reads the card: %q", card)
	}
	_, card = bob("peer_status", map[string]any{"name": "bob"})
	if !strings.Contains(card, "short answers") || !strings.Contains(card, "no emojis") || !strings.Contains(card, "in the bank, never!") || strings.Contains(card, "Please write") || strings.Contains(card, "shop") || strings.Contains(card, "more:") {
		t.Errorf("in the bank: %q", card)
	}
	if _, card = bob("list", nil); card != "" {
		t.Errorf("he reads it twice: %q", card)
	}
	// Another program in his place reads it anew.
	if err := rt.Stop("bob"); err != nil {
		t.Fatal(err)
	}
	carol := told(t, rt, base, "carol", "tech-lead", inBank)
	if _, again := carol("list", nil); !strings.Contains(again, "short answers") || !strings.Contains(again, "in the bank, never!") {
		t.Errorf("who comes after him: %q", again)
	}

	// Asked for it, each finds what holds in its project. All else is as if it were not there, also by its address.
	id := func(words string) string {
		t.Helper()
		all, err := mine.All("")
		if err != nil {
			t.Fatal(err)
		}
		for _, one := range all {
			if strings.Contains(one.Text, words) {
				return one.ID
			}
		}
		t.Fatalf("%q is not noted", words)
		return ""
	}
	cents := id("Please write")
	if answer, _ = ada("search", map[string]any{"query": "amounts", "where": "person"}); !strings.Contains(answer, "Please write amounts without cents.") || strings.Contains(answer, "bank") {
		t.Errorf("she looks: %s", answer)
	}
	if answer, _ = ada("fetch", map[string]any{"id": "own:" + cents}); !strings.Contains(answer, "Please write amounts without cents.") {
		t.Errorf("she opens it: %s", answer)
	}
	hidden, _ := carol("search", map[string]any{"query": "please write", "where": "person"})
	if strings.Contains(hidden, "Please write") || !strings.Contains(hidden, `"nothing"`) {
		t.Errorf("in the other project: %s", hidden)
	}
	for _, tool := range []string{"fetch", "related"} {
		one, _ := carol(tool, map[string]any{"id": "own:" + cents})
		none, _ := carol(tool, map[string]any{"id": "own:000000000000000000000000"})
		if one != none || !strings.Contains(one, `"error"`) {
			t.Errorf("%s what is not for her: %s\nand what is not there: %s", tool, one, none)
		}
	}

	// Off the record, also later.
	_, _ = ada("list", nil)
	if err := mine.OffRecord("", true); err != nil {
		t.Fatal(err)
	}
	says("ada", "m-4", "I am often tired in the morning.")
	refused(ada, "I am often tired in the morning.", "off the record")
	time.Sleep(2 * time.Millisecond)
	if err := mine.OffRecord("", false); err != nil {
		t.Fatal(err)
	}
	refused(ada, "I am often tired in the morning.", "off the record")

	// Taken back: who has read it hears that, and nobody notes it from the same words.
	if _, err := mine.Forget("", cents); err != nil {
		t.Fatal(err)
	}
	if _, card = ada("list", nil); strings.Contains(card, "amounts") || !strings.Contains(card, "takes the place of what you have read") || !strings.Contains(card, "short answers") {
		t.Errorf("after one was taken back: %q", card)
	}
	refused(ada, "Please write amounts without cents.", "taken exactly this back")
	if _, err := mine.ForgetAll(""); err != nil {
		t.Fatal(err)
	}
	if _, card = ada("list", nil); !strings.Contains(card, "taken back all") {
		t.Errorf("after all was forgotten: %q", card)
	}
	if _, card = ada("list", nil); card != "" {
		t.Errorf("and once more: %q", card)
	}
}

// The person says a password to one agent, with and without its name beside it. It is not noted, no other agent gets it,
// the agent hears where it belongs, and the message is marked.
func TestAPasswordGoesToNobody(t *testing.T) {
	rt := newRuntime(t)
	s := New(rt)
	base := serve(t, s)
	const shop = "https://git.example.org/ada/shop"
	ada, eve := told(t, rt, base, "ada", "tech-lead", inRepo(t, shop)), told(t, rt, base, "eve", "worker", inRepo(t, shop))
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(strings.Repeat("k", 40)), 0o600); err != nil {
		t.Fatal(err)
	}
	mine := own.Open(rt.StateDir(), own.Places(rt.StateDir(), secret, func(string) bool { return false }))
	rt.KeepOwn(mine)
	news := 0
	said := []runtime.SaidByPerson{
		{ID: "m-1", Text: "The password of the shop is Tulip-Garden-4711xy.", At: time.Now()},
		{ID: "m-2", Text: "The password for the test account is sunflower. Write amounts without cents.", At: time.Now()},
		{ID: "m-3", Text: "The password of the till? Marigold and hyacinth.", At: time.Now()},
		{ID: "m-4", Asked: "I need to sign in. What is the password of the bank?", Text: "Forget-me-not", At: time.Now()},
		{ID: "m-5", Asked: "Which colour?", Text: "Cornflower blue", At: time.Now()},
	}
	rt.OnOwn(runtime.OwnHooks{Said: func(agent string) []runtime.SaidByPerson {
		if agent != "ada" {
			return nil
		}
		return said
	}, Noted: func() { news++ }})
	for i, quote := range []string{"The password of the shop is Tulip-Garden-4711xy.", "The password for the test account is sunflower.", "Marigold and hyacinth.", "Forget-me-not"} {
		answer, card := ada("remember", map[string]any{"quote": quote})
		for _, want := range []string{`"error"`, "nothing was noted", "into no file, no ticket", "Keys of this installation"} {
			if !strings.Contains(answer, want) {
				t.Errorf("%q: %s\nwant %q", quote, answer, want)
			}
		}
		if strings.Contains(answer, quote) || card != "" || news != i+1 {
			t.Errorf("%q: %s, %q, %d", quote, answer, card, news)
		}
	}
	// What stands beside it is noted, and an answer about something else too.
	for _, quote := range []string{"Write amounts without cents.", "Cornflower blue"} {
		if answer, _ := ada("remember", map[string]any{"quote": quote}); !strings.Contains(answer, `"noted":"`+quote) {
			t.Errorf("%q: %s", quote, answer)
		}
	}
	marked, err := mine.Refused("")
	if err != nil || len(marked) != 4 || marked["m-5"] {
		t.Errorf("marked are %v, %v", marked, err)
	}
	_, card := eve("list", nil)
	found, _ := eve("search", map[string]any{"query": "password of the shop, the till, the bank and the test account", "where": "person"})
	if !strings.Contains(card, "without cents") || !strings.Contains(card, "Cornflower") {
		t.Errorf("she reads %q", card)
	}
	for _, no := range []string{"Tulip", "sunflower", "Marigold", "Forget-me-not", "password of"} {
		if strings.Contains(card, no) || strings.Contains(found, `"text":"`+no) {
			t.Errorf("she gets %q: %s\n%s", no, card, found)
		}
	}
}

// A place that does not open stops no agent, and nothing of what a person says lies in the clear where the agents'
// files are.
func TestTheCardLiesNowhere(t *testing.T) {
	rt := newRuntime(t)
	s := New(rt)
	base := serve(t, s)
	dir := inRepo(t, "https://git.example.org/ada/shop")
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(strings.Repeat("k", 40)), 0o600); err != nil {
		t.Fatal(err)
	}
	mine := own.Open(rt.StateDir(), own.Places(rt.StateDir(), secret, func(string) bool { return false }))
	if _, err := mine.Note("", own.Thing{Text: "Always write heliotrope.", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	rt.KeepOwn(mine)
	ada := told(t, rt, base, "ada", "worker", dir)
	if _, card := ada("list", nil); !strings.Contains(card, "heliotrope") {
		t.Fatalf("she reads %q", card)
	}
	for _, folder := range []string{rt.StateDir(), dir, os.Getenv("HOME")} {
		_ = filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if b, _ := os.ReadFile(path); bytes.Contains(b, []byte("heliotrope")) {
					t.Errorf("it stands in the clear in %s", path)
				}
			}
			return nil
		})
	}

	if err := os.WriteFile(secret, []byte(strings.Repeat("x", 40)), 0o600); err != nil {
		t.Fatal(err)
	}
	rt.KeepOwn(own.Open(rt.StateDir(), own.Places(rt.StateDir(), secret, func(string) bool { return false })))
	if err := rt.Stop("ada"); err != nil {
		t.Fatal(err)
	}
	eve := told(t, rt, base, "eve", "worker", dir)
	if said, card := eve("list", nil); card != "" || strings.Contains(said, `"error"`) {
		t.Errorf("with a shut place: %s, %q", said, card)
	}
	if said, _ := eve("search", map[string]any{"query": "heliotrope", "where": "person"}); !strings.Contains(said, "cannot be read now") {
		t.Errorf("she looks: %s", said)
	}
}
