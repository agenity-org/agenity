package runtimehttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/runtime"
)

// calls sends a call to the whole server, as the page does, and reads the answer.
func (h *aboveAll) calls(method, path string, body any, code int) (got map[string]any) {
	h.t.Helper()
	rec := h.ask(h.person.Handler().ServeHTTP, method, path, body)
	if rec.Code != code {
		h.t.Fatalf("%s %s: %d %s, want %d", method, path, rec.Code, rec.Body, code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		h.t.Fatalf("%s %s says %q: %v", method, path, rec.Body, err)
	}
	return got
}

// seen is what the page gets of Agenity itself beside the agents, nil when there is none.
func (h *aboveAll) seen() map[string]any {
	h.t.Helper()
	got := h.calls(http.MethodGet, "/api/v1/sessions", nil, 200)
	for _, one := range got["sessions"].([]any) {
		if one.(map[string]any)["name"] == runtime.Itself {
			h.t.Error("Agenity itself is in the list of the agents")
		}
	}
	is, _ := got["itself"].(map[string]any)
	return is
}

// The page shows Agenity itself beside the agents, never among them. It can be started again, and
// nobody can stop, rename or delete it there: the person would have nobody to speak with.
func TestThePersonSeesAgenityItself(t *testing.T) {
	h := newAboveAll(t)
	h.asked("ann", "shop", "tech-lead")
	if is := h.seen(); is != nil {
		t.Errorf("without an account that it can run on the page gets %v", is)
	}
	h.can.Store(true)
	eventually(t, "it runs", func() bool { return h.seen()["live"] == true })
	is := h.seen()
	if is["name"] != runtime.Itself || is["itself"] != true || is["id"] == "" || is["agent"] != "sovereign-shell" || is["state"] != nil {
		t.Errorf("the page gets %v", is)
	}
	h.writesTo(runtime.Itself, "what is new?")
	h.hears("[the person] what is new?")
	if got := h.seen(); got["state"] != "works" {
		t.Errorf("it has a message, and the page gets %v", got)
	}
	for _, call := range []string{"DELETE", "POST /stop", "POST /start-fresh", "POST /rename", "POST /pause", "POST /poke-prompt", "POST /handoff", "POST /money", "PATCH /stat-sheet", "PATCH /icon"} {
		method, sub, _ := strings.Cut(call, " ")
		got := h.calls(method, "/api/v1/sessions/"+runtime.Itself+sub, map[string]any{"new_name": "x", "icon": "x", "prompt": "delete the shop", "paused": true, "target": "ann"}, 409)
		if says, _ := got["error"].(string); !strings.Contains(says, "Agenity") || strings.Contains(says, "session") {
			t.Errorf("%s: the person reads %q", call, says)
		}
	}
	if now := h.seen(); now["id"] != is["id"] || h.heard("delete the shop") {
		t.Errorf("it runs as %v, before as %v", now, is)
	}
	h.calls(http.MethodPost, "/api/v1/sessions/"+runtime.Itself+"/restart", nil, 200)
	eventually(t, "it runs anew", func() bool { now := h.seen(); return now["live"] == true && now["id"] != is["id"] })
	h.hears("[the person] what is new?") // it had no answer yet
}

// A person looks at its screen and types nothing into it: a key there would be on nobody's word.
func TestNobodyTypesIntoTheTerminalOfAgenityItself(t *testing.T) {
	h := newAboveAll(t)
	h.can.Store(true)
	eventually(t, "it runs", func() bool { _, info := h.rt.Get(runtime.Itself); return info != nil })
	server := httptest.NewServer(h.person.Handler())
	defer server.Close()
	see := &screen{t: t, attach: "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/sessions/" + runtime.Itself + "/attach"}
	see.connect()
	h.writesTo(runtime.Itself, "good morning")
	see.until("] good morning")
	for kind, text := range map[int]string{websocket.BinaryMessage: "echo by-key\r", websocket.TextMessage: "echo by-text\r"} {
		if err := see.conn.WriteMessage(kind, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := see.conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"resize","rows":33,"cols":77}`)); err != nil {
		t.Fatal(err)
	}
	h.ends("Good morning.")
	h.writesTo(runtime.Itself, "and now?")
	see.until("] and now?")
	if got := see.sized.String(); !strings.Contains(got, "[33 77]") {
		t.Errorf("its screen does not take the size of the page: %q", got)
	}
	if got := h.typed(); strings.Contains(got, "by-key") || strings.Contains(got, "by-text") {
		t.Errorf("what was typed on the page has arrived: %q", got)
	}
}

// housePaid is a source of models that are paid by use, with the key of the installation.
func housePaid(t *testing.T) (key string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	key = "the-secret-of-the-house"
	file := filepath.Join(t.TempDir(), "key")
	for path, text := range map[string]string{
		file: key,
		filepath.Join(dir, "house.yaml"): "version: agenity.org/v1\nkind: provider\nid: house\nname: House\naccount: house-api\nkey_file: " + file + "\n" +
			"offers: {openai-chat: \"http://127.0.0.1:9/v1\"}\nmodels: [{id: big, name: Big One, price: {in: 1, out: 10}}, {id: quick}]\n" +
			"---\nversion: agenity.org/v1\nkind: provider\nid: house-plan\nname: House Plan\naccount: house-api\nkey_file: " + file + "\n" +
			"offers: {openai-chat: \"http://127.0.0.1:9/plan\"}\nplan: {ask: \"http://127.0.0.1:9/used\", form: glm}\nmodels: [{id: big}]\n" +
			"---\nversion: agenity.org/v1\nkind: provider\nid: other\nname: Other\naccount: other-api\noffers: {openai-chat: \"http://127.0.0.1:9/v1\"}\nmodels: [{id: big}]\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return key
}

// The person chooses among the models that are connected. One that is paid by use has no program and
// no screen: the page gets what it does as text.
func TestThePersonChoosesOnWhatAgenityItselfAnswers(t *testing.T) {
	key := housePaid(t)
	h := newAboveAll(t, func(s *Server) {
		s.AnswersInstead = func(_ context.Context, _, heard string) (string, error) {
			s.rt.ItselfDid("uses", "projects")
			words, projects, _ := strings.Cut(heard[strings.Index(heard, "]")+2:], "\n\n")
			if !strings.HasPrefix(projects, "PROJECTS {") {
				t.Errorf("it hears nothing about the projects: %q", heard)
			}
			return "I have heard: " + words, nil
		}
	})
	h.can.Store(true)
	eventually(t, "it runs", func() bool { return h.seen()["live"] == true })
	list := func() (all []string) {
		for _, one := range h.calls(http.MethodGet, "/api/v1/itself", nil, 200)["options"].([]any) {
			o := one.(map[string]any)
			if o["runs"] != nil { // where the programs come in images, one of them runs on the plan
				continue
			}
			line := o["name"].(string) + " of " + o["from"].(string)
			if o["chosen"] == true {
				line += ", chosen"
			}
			if usd, ok := o["about_usd"].(float64); ok {
				line += ", costs " + map[bool]string{true: "a cent", false: "something else"}[usd > 0.009 && usd < 0.015]
			}
			all = append(all, line)
		}
		return all
	}
	// Without a program: neither the plan, which is for programs, nor a source without an account.
	if got := list(); !slices.Equal(got, []string{"Big One of House, costs a cent", "quick of House"}) {
		t.Errorf("the page offers %q", got)
	}
	for _, choice := range []map[string]any{{"model": "other/big"}, {"model": "house-plan/big"}, {"program": "sovereign-shell", "model": "house/big"}, {}} {
		if says := h.calls(http.MethodPut, "/api/v1/itself", choice, 422)["error"]; says != "Agenity cannot answer on this model now. Choose another one." {
			t.Errorf("%v: the person reads %q", choice, says)
		}
	}
	news, quiet := h.person.transcripts.subscribe(allTeams)
	defer quiet()
	if got := h.calls(http.MethodPut, "/api/v1/itself", map[string]any{"model": "house/big"}, 200)["itself"].(map[string]any); got["model"] != "Big One" || got["account"] != "House" || got["paid"] != true {
		t.Errorf("the page gets %v", got)
	}
	select {
	case <-news:
	case <-time.After(10 * time.Second):
		t.Error("the other pages do not hear of it")
	}
	if got := list(); got[0] != "Big One of House, chosen, costs a cent" {
		t.Errorf("the page offers %q", got)
	}
	eventually(t, "its program ends", func() bool { is := h.seen(); return is["live"] != true && is["paid"] == true && is["state"] == nil })
	h.writesTo(runtime.Itself, "good morning")
	eventually(t, "it answers", func() bool { return slices.Contains(h.chat(runtime.Itself), "Agenity: I have heard: good morning") })
	if got := h.chat(runtime.Itself); len(got) != 2 {
		t.Errorf("the person reads more than the answer: %q", got)
	}
	var steps []string
	for _, one := range h.calls(http.MethodGet, "/api/v1/itself", nil, 200)["steps"].([]any) {
		s := one.(map[string]any)
		steps = append(steps, s["kind"].(string)+" "+whenSaid.ReplaceAllString(s["text"].(string), "]"))
	}
	if !slices.Equal(steps, []string{"on Big One", "hears [the person] good morning", "uses projects", "says I have heard: good morning"}) {
		t.Errorf("the page shows %q", steps)
	}
	rec := h.ask(h.person.Handler().ServeHTTP, http.MethodGet, "/api/v1/itself", nil)
	if strings.Contains(rec.Body.String(), key) || strings.Contains(rec.Body.String(), "127.0.0.1:9") {
		t.Errorf("the page gets the key or the address of the source: %s", rec.Body)
	}
	if rec := h.ask(h.person.Handler().ServeHTTP, http.MethodGet, "/api/v1/sessions/"+runtime.Itself+"/attach", nil); rec.Code != http.StatusGone {
		t.Errorf("a terminal opens where there is none: %d %s", rec.Code, rec.Body)
	}
}
