package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

func someLog(t *testing.T) ledger.Log {
	t.Helper()
	store, err := sqlite.NewStore(context.Background(), filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return ledger.Open(store.Ledger())
}

// asProgram is a stand-in for a program: it leaves its credential and its home, and waits.
func asProgram(id, more string) string {
	return "version: agenity.org/v1\nkind: program\nid: " + id + "\nname: A stand-in\nadapter: " + id + "\n" + more +
		"\ncommand: {binary: /bin/sh, args: [-c, 'printf %s \"$HOME\" > home; printf %s \"$CHEPHERD_TOKEN\" > part; mv part credential; exec cat > /dev/null']}\n"
}

// did is an event as it has to be the same for each program: without its times and its IDs.
func did(e ledger.Event) string {
	who := e.By.Agent
	if e.By.Person {
		who = "a person"
	}
	d := e.Data
	said := fmt.Sprintf("#%d %s by %s", e.Ticket, e.Kind, who)
	switch e.Kind {
	case ledger.TicketSized:
		said += fmt.Sprintf(": %d", d.Points)
	case ledger.ProofPassed, ledger.WorkLaidDown:
		said += ": " + d.How
	case ledger.TokensUsed:
		said += fmt.Sprintf(": %s %d %d %d %d", d.Activity, d.Calls, d.In, d.Cached, d.Out)
	}
	return said
}

// The same ticket, done once by an agent on Claude Code and once by one on OpenCode, leaves the
// same in the log. What each of them has used comes on another way: Claude Code writes it down
// itself, and OpenCode asks its model through Agenity.
func TestTheLogIsTheSameForEachProgram(t *testing.T) {
	for _, kind := range []string{"github", "gitea"} {
		t.Run(kind, func(t *testing.T) {
			all := map[string][]string{}
			for _, program := range []string{"claude-code", "opencode"} {
				all[program] = oneTicketDone(t, kind, program)
			}
			want := []string{
				"#0 proofs.began by ", "#0 scores.ruled by ", "#1 proof.passed by lead: closed", "#1 proof.passed by lead: seen", "#1 ticket.created by lead", "#1 ticket.ready by lead", "#1 ticket.sized by lead: 5",
				"#1 tokens by hand: build 1 1000 400 50", "#1 tokens by hand: rework 1 1000 400 50",
				"#1 work.built by ", "#1 work.laid_down by : uat", "#1 work.laid_down by : uat", "#1 work.laid_down by : work", "#1 work.laid_down by : work",
				"#1 work.started by hand", "#1 work.started by hand",
				"#1 work.submitted by hand", "#1 work.submitted by hand", "#1 work.submitted by hand",
			}
			for program, got := range all {
				if !slices.Equal(got, want) {
					t.Errorf("%s leaves\n%s\nand not\n%s", program, strings.Join(got, "\n"), strings.Join(want, "\n"))
				}
			}
		})
	}
}

func oneTicketDone(t *testing.T, kind, program string) []string {
	m, rt, base, _ := gate(t, "openai-chat", asProgram("claude-code", "speaks: [own]\nmodel: {arg: --model}"), asProgram("opencode", "speaks: [openai-chat]\nany_source: true"))
	m.answer = stream(`{"choices":[{"delta":{"content":"hello"}}]}`, `{"choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":50,"prompt_tokens_details":{"cached_tokens":400}}}`, `[DONE]`)
	h := boardtest.New(t, kind)
	h.Clock = time.Now
	connect(t, rt, h, h.Token)
	log := someLog(t)
	rt.KeepLog(log)
	m.door.Scribe = board.NewScribe(rt.StateDir(), log, rt.Holding)
	dir := inRepo(t, h.Repo()+".git")
	lead := at(t, rt, base, "lead", "tech-lead", dir)

	model := "house/big/model"
	if program == "claude-code" { // somebody is signed in, with a made-up sign-in
		model = ""
		signIn := filepath.Join(os.Getenv("HOME"), ".claude", ".credentials.json")
		if err := os.MkdirAll(filepath.Dir(signIn), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(signIn, []byte("made-up"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := rt.Spawn(runtime.SpawnSpec{Name: "hand", AgentSlug: program, Team: "crew", Role: runtime.RoleWorker, Cwd: dir, StatSheet: runtime.AgentStatSheet{ModelTier: model}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Stop("hand") })
	key := credentialIn(t, dir)
	hand := overPOST(base+"/mcp", key, "")
	answers := 0
	works := func() { // its model answers once
		t.Helper()
		answers++
		if program == "opencode" {
			if code, said := call(t, base+"/model/house/chat/completions", "Authorization", "Bearer "+key, `{"model":"big/model","stream":true,"messages":[]}`); code != http.StatusOK {
				t.Fatalf("%d %s", code, said)
			}
			return
		}
		home, err := os.ReadFile(filepath.Join(dir, "home"))
		if err != nil {
			t.Fatal(err)
		}
		_, info := rt.Get("hand")
		line, _ := json.Marshal(map[string]any{"type": "assistant", "timestamp": time.Now().UTC(), "message": map[string]any{"id": fmt.Sprint("answer-", answers), "model": "some-model",
			"usage": map[string]int{"input_tokens": 500, "cache_creation_input_tokens": 100, "cache_read_input_tokens": 400, "output_tokens": 50}}})
		talk := filepath.Join(string(home), ".claude", "projects", regexp.MustCompile(`[^a-zA-Z0-9]`).ReplaceAllString(dir, "-"), info.ClaudeUUID+".jsonl")
		if err := os.MkdirAll(filepath.Dir(talk), 0o700); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(talk, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.Write(append(line, '\n')); err != nil {
			t.Fatal(err)
		}
	}

	write := func(who agent, args map[string]any) { t.Helper(); ok(t, who, "write_ticket", args, nil) }
	write(lead, map[string]any{"title": "Oil the door", "text": "The door.", "proven_when": "it opens", "points": 5, "agent": "hand"})
	write(hand, map[string]any{"number": 1, "column": "in-progress"})
	works()
	write(hand, map[string]any{"number": 1, "column": "uat"})
	write(hand, map[string]any{"number": 1, "column": "in-progress"}) // it still creaks
	works()
	ctx := context.Background()
	b, err := board.Open(rt.StateDir(), h.Repo())
	if err != nil {
		t.Fatal(err)
	}
	h.Push("ada", "ticket-1-door")
	where, err := b.Fork(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pull, err := b.Offer(ctx, where, "ticket-1-door", "Oil", "It opens. Closes #1.")
	if err == nil {
		err = b.Merge(ctx, pull.Number, pull.Commit)
	}
	if err != nil {
		t.Fatal(err)
	}
	write(hand, map[string]any{"number": 1, "column": "uat"})
	ok(t, lead, "prove", map[string]any{"number": 1, "passed": true, "seen": "I pressed the handle on the first page and stood in the next room.", "output": "open"}, nil)

	for range 2 { // the second time adds nothing
		if err := m.door.Scribe.Read(ctx, h.Repo()); err != nil {
			t.Fatal(err)
		}
	}
	events, err := log.Read(ctx, h.Repo(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, e := range events {
		all = append(all, did(e))
	}
	slices.Sort(all)
	return all
}
