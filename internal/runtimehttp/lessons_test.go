package runtimehttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/lessons"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// A person sees on the page what agents have learned, says of a draft that it is right and of a lesson that it is wrong,
// and takes that back. Their phone reads it and changes nothing.
func TestAPersonJudgesLessons(t *testing.T) {
	s, _, _ := bareServer(t)
	const shop = "https://git.example.org/ada/shop"
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "remote", "add", "origin", shop)
	commit := func(message string) {
		gitIn(t, dir, "add", "-A")
		gitIn(t, dir, "commit", "-q", "-m", message)
	}
	writeFile(t, filepath.Join(dir, "billing", "invoice.go"), "package billing\n\nfunc Next() int { return last + 1 }\n")
	commit("feat: invoices")
	if _, _, err := s.rt.Spawn(runtime.SpawnSpec{Name: "lead of shop", AgentSlug: "sovereign-shell", Team: "shop", Role: "tech-lead", Cwd: dir, ByPerson: true}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.rt.Stop("lead of shop") })
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s.Memory = memory.New(memory.Options{Store: store.Memory(), Mirror: func(context.Context, string) (string, string, error) {
		return dir, gitIn(t, dir, "rev-parse", "HEAD"), nil
	}})
	guarded := false
	s.Lessons = lessons.New(lessons.Options{Store: store.Memory(), Memory: s.Memory, NeedsPull: board.NeedsPull,
		Put: func(_ context.Context, _, path string, content []byte, message string) (string, error) {
			if guarded {
				return "", board.Refusal{Status: http.StatusForbidden, Words: "Your account may not write files there."}
			}
			writeFile(t, filepath.Join(dir, path), string(content))
			commit(message)
			return path, s.Memory.Read(t.Context(), shop)
		},
		Remove: func(_ context.Context, _, path, message string) error {
			if err := os.Remove(filepath.Join(dir, path)); err != nil {
				return err
			}
			commit(message)
			return s.Memory.Read(t.Context(), shop)
		}})
	if err := s.Memory.Read(t.Context(), shop); err != nil {
		t.Fatal(err)
	}
	draft, _, err := s.Lessons.Learn(t.Context(), shop, lessons.By{By: ledger.By{Agent: "kim"}, Ticket: 57}, "Invoice numbers must have no gaps", "Take the number in the same transaction.", []string{"billing/invoice.go#L3"})
	if err != nil {
		t.Fatal(err)
	}

	var is struct {
		Error   string
		Lessons []lessons.Lesson
		Said    lessons.Outcome
	}
	get := func(path string) string {
		t.Helper()
		rec := call(t, s, http.MethodGet, "/api/v1/teams/shop/memory"+path, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	says := func(body string, want int) {
		t.Helper()
		is.Error, is.Lessons, is.Said = "", nil, lessons.Outcome{}
		rec := call(t, s, http.MethodPost, "/api/v1/teams/shop/memory/lesson", body)
		if err := json.Unmarshal(rec.Body.Bytes(), &is); err != nil || rec.Code != want {
			t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	if err := json.Unmarshal([]byte(get("")), &is); err != nil || len(is.Lessons) != 1 || is.Lessons[0].ID != draft.ID || is.Lessons[0].State != lessons.Draft || is.Lessons[0].By != "kim" {
		t.Fatalf("what waits: %+v, %v", is, err)
	}

	for _, body := range []string{"", "{}", `{"word":"right"}`, `{"id":"` + draft.ID + `"}`, `{"id":"` + draft.ID + `","word":"given"}`} {
		says(body, http.StatusBadRequest)
	}
	guarded = true
	if says(`{"id":"`+draft.ID+`","word":"right"}`, http.StatusForbidden); is.Error != "Your account may not write files there." {
		t.Errorf("the server refuses it: %+v", is)
	}
	guarded = false
	says(`{"id":"`+draft.ID+`","word":"right"}`, http.StatusOK)
	if is.Said.State != lessons.Holds || len(is.Lessons) != 1 || is.Lessons[0].State != lessons.Holds || !is.Lessons[0].Person {
		t.Fatalf("right: %+v", is)
	}
	if says(`{"id":"`+draft.ID+`","word":"right"}`, http.StatusConflict); is.Error != "Somebody has decided about this meanwhile." {
		t.Errorf("twice: %+v", is)
	}
	id := is.Said.ID
	if err := json.Unmarshal([]byte(get("")), &is); err != nil {
		t.Fatal(err)
	}
	id = is.Lessons[0].ID
	if _, err := s.Lessons.Report(t.Context(), shop, lessons.By{By: ledger.By{Agent: "bo"}}, id, lessons.Wrong, "a hole is allowed"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/search?q=gaps+in+invoice+numbers", "/open?id=docs/lessons/invoice-numbers-must-have-no-gaps.md"} {
		if said := get(path); !strings.Contains(said, `"doubt":"Bo says wrong: a hole is allowed"`) {
			t.Errorf("%s says nothing of the doubt: %s", path, said)
		}
	}
	says(`{"id":"`+id+`","word":"wrong"}`, http.StatusOK)
	if is.Said.State != lessons.Gone || is.Said.ID == "" || len(is.Lessons) != 0 {
		t.Fatalf("wrong: %+v", is)
	}
	says(`{"id":"`+id+`","word":"wrong"}`, http.StatusConflict)

	s.Phones = phonesOf(t, "")
	h := aPhoneOf(s)
	for _, method := range []string{"GET", "POST", "PUT"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/api/v1/teams/shop/memory/lesson", strings.NewReader(`{"id":"`+draft.ID+`","word":"right"}`)))
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("a phone judges: %s %d", method, rec.Code)
		}
	}
	says(`{"id":"`+draft.ID+`","word":"right"}`, http.StatusOK) // what was taken away comes back
	if is.Said.State != lessons.Holds || len(is.Lessons) != 1 || is.Lessons[0].By != "kim" {
		t.Errorf("back: %+v", is)
	}
	if rec := call(t, s, http.MethodGet, "/api/v1/teams/shop/memory/lesson", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("a GET: %d", rec.Code)
	}
}
