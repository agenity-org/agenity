package board

import (
	"crypto/sha1"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board/boardtest"
)

// A change that somebody can look at: it lies on a branch, the main one stays as it is, and a second time makes nothing twice.
func TestAChangeIsProposed(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		t.Run(kind, func(t *testing.T) {
			h := boardtest.New(t, kind)
			h.Put("AGENTS.md", "# Rules\n")
			b := open(t, h, h.Token)
			if text, is, err := b.Text(t.Context(), "AGENTS.md", ""); err != nil || !is || text != "# Rules\n" {
				t.Fatalf("%q, %v, %v", text, is, err)
			}
			if _, is, err := b.Text(t.Context(), "CLAUDE.md", ""); err != nil || is {
				t.Fatalf("a file that is not there: %v, %v", is, err)
			}
			rules := "# Rules\n\n- One more\n"
			files := []Laid{{"AGENTS.md", rules, "docs: rules\n\nmark-1"}, {"docs/kept/new.md", "new\n", "docs: texts\n\nmark-2"}}
			first, err := b.Propose(t.Context(), "agenity/brought-along", files, "Rules brought along", "Look at it.")
			if err != nil {
				t.Fatal(err)
			}
			if on := h.On("agenity/brought-along"); on["AGENTS.md"] != rules || on["docs/kept/new.md"] != "new\n" {
				t.Errorf("on the branch lies %q", on)
			}
			if main := h.Files(); main["AGENTS.md"] != "# Rules\n" || len(main) != 1 {
				t.Errorf("the main branch has %q", main)
			}
			h.Changes() // those of the first time
			again, err := b.Propose(t.Context(), "agenity/brought-along", files, "Rules brought along", "Look at it.")
			if err != nil || again.Number != first.Number || first.Number == 0 {
				t.Errorf("a second time: %+v, %v, and first %+v", again, err, first)
			}
			for _, did := range h.Changes() {
				if strings.Contains(did, "AGENTS.md") {
					t.Errorf("a second time writes: %s", did)
				}
			}
		})
	}
}

// What was proposed is found again: by the messages of the commits, and the pull request by its branch, in each state. One out of the
// copy of a stranger is never taken for ours, whatever its branch is called.
func TestWhatWasProposedIsFoundAgain(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		b, branch := open(t, h, h.Token), "agenity/brought-along-1"
		h.Stranger("grace", "agenity/brought-along-of-grace")
		if _, is, err := b.OpenPull(t.Context(), "agenity/brought-along-"); is || err != nil {
			t.Fatalf("that of a stranger is ours: %v, %v", is, err)
		}
		if is, err := b.HasBranch(t.Context(), branch); is || err != nil {
			t.Fatalf("a branch is there before it is made: %v, %v", is, err)
		}
		if all, err := b.Messages(t.Context(), branch); err != nil || len(all) > 0 {
			t.Fatalf("a branch that is not there: %q, %v", all, err)
		}
		made, err := b.Propose(t.Context(), branch, []Laid{{"a.md", "a\n", "docs: a\n\nmark-1"}}, "Brought", "Look at it.")
		if err != nil {
			t.Fatal(err)
		}
		if all, err := b.Messages(t.Context(), branch); err != nil || !strings.Contains(strings.Join(all, "\n"), "mark-1") {
			t.Errorf("the messages are %q, %v", all, err)
		}
		if is, err := b.HasBranch(t.Context(), branch); !is || err != nil {
			t.Errorf("the branch is there: %v, %v", is, err)
		}
		if p, is, err := b.OpenPull(t.Context(), "agenity/brought-along-"); !is || err != nil || p.Number != made.Number || p.Branch != branch {
			t.Errorf("the open one is %+v, %v, %v", p, is, err)
		}
		h.Merges(made.Number)
		h.Drops(branch)
		if p, is, err := b.OpenPull(t.Context(), "agenity/brought-along-"); is || err != nil {
			t.Errorf("it is merged, and still open: %+v, %v", p, err)
		}
		if p, is, err := b.PullOf(t.Context(), branch); !is || err != nil || p.Number != made.Number || p.Open || !p.Merged {
			t.Errorf("the merged one is %+v, %v, %v", p, is, err)
		}
		if all, err := b.Messages(t.Context(), ""); err != nil || !strings.Contains(strings.Join(all, "\n"), "mark-1") {
			t.Errorf("the messages of main are %q, %v", all, err)
		}
	})
}

func TestWhereAFileLies(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		b := open(t, h, h.Token)
		sum := func(text string) string {
			return fmt.Sprintf("%x", sha1.Sum(fmt.Appendf(nil, "blob %d\x00%s", len(text), text)))
		}
		if where, err := b.Where(t.Context(), []string{sum("# Notes\n")}); len(where) > 0 || err != nil {
			t.Fatalf("in an empty one lies %v, %v", where, err)
		}
		for i := range 230 {
			h.Put(fmt.Sprintf("src/%03d.go", i), fmt.Sprint("package a // ", i))
		}
		h.Put("z/docs/notes.md", "# Notes\n")
		where, err := b.Where(t.Context(), []string{sum("# Notes\n"), sum("# Other notes\n")})
		if err != nil || len(where) != 1 || where[sum("# Notes\n")] != "z/docs/notes.md" {
			t.Errorf("it lies at %v, %v", where, err)
		}
	})
}

func TestWhoCanReadTheRepository(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		for _, private := range []bool{true, false} {
			h.Private = private
			if is, err := open(t, h, h.Token).IsOpen(t.Context()); err != nil || is == private {
				t.Errorf("private %v, and open is %v, %v", private, is, err)
			}
		}
		h.Private = true
		if is, err := open(t, h, "none-of-theirs").IsOpen(t.Context()); err == nil {
			t.Errorf("nobody may see it, and open is %v without a word", is)
		}
	})
	for says, want := range map[string]bool{
		`{"private":true}`: false, `{"private":true,"visibility":"private"}`: false, `{"private":true,"visibility":"internal"}`: true, `{"private":true,"internal":true}`: true, `{}`: true,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(says)) }))
		if is, err := (github{&server{kind: "github", api: srv.URL, keys: []key{{token: "x"}}}}).open(t.Context()); err != nil || is != want {
			t.Errorf("%s is open: %v, %v", says, is, err)
		}
		srv.Close()
	}
}
