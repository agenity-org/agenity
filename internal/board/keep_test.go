package board_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/runtime"
)

// A file goes into the repository once, and never over another one, on each kind of Git server.
func TestAFileIsKeptInTheRepository(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		t.Run(kind, func(t *testing.T) {
			h := boardtest.New(t, kind)
			dir := t.TempDir()
			opens := func(token string) *board.Board {
				t.Helper()
				if err := runtime.SaveGitProviders(dir, []*runtime.GitProvider{{ID: "1", Kind: runtime.GitProviderKind(kind), RepoURL: h.URL, Token: token, CommitName: "Ada"}}); err != nil {
					t.Fatal(err)
				}
				b, err := board.Open(dir, h.Repo())
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
			b := opens(h.Token)
			keeps := func(path, content, want string) {
				t.Helper()
				at, link, err := b.Keep(t.Context(), path, []byte(content), "docs: keep it\n\nMade-by: ann")
				if err != nil || at != want || h.Files()[want] != content {
					t.Errorf("%s lies at %q, %v, want %s", path, at, err, want)
				}
				if !strings.HasPrefix(link, h.URL+"/ada/app/") || !strings.Contains(link, "blob/main/") {
					t.Errorf("its address is %q", link)
				}
			}
			keeps("docs/kept/a drawing.png", "\x89PNG\x00\xff", "docs/kept/a drawing.png")
			keeps("docs/kept/a drawing.png", "\x89PNG\x00\xff", "docs/kept/a drawing.png")
			if got := h.Commits(); len(got) != 1 || got[0] != "docs: keep it\n\nMade-by: ann" {
				t.Errorf("the same file twice is one commit, got %q", got)
			}
			keeps("docs/kept/a drawing.png", "another", "docs/kept/a drawing-2.png")
			keeps("docs/kept/a drawing.png", "a third", "docs/kept/a drawing-3.png")
			if h.Files()["docs/kept/a drawing.png"] != "\x89PNG\x00\xff" {
				t.Error("the first one was written over")
			}

			// It goes again, and what lies beside it stays.
			for range 2 { // the second time there is nothing to do
				if err := b.Remove(t.Context(), "docs/kept/a drawing-2.png", "docs: take it out"); err != nil {
					t.Error(err)
				}
			}
			if err := b.Remove(t.Context(), "docs/kept", "docs: take it out"); err != nil || len(h.Files()) != 2 || h.Files()["docs/kept/a drawing-2.png"] != "" {
				t.Errorf("after it was taken out: %v, %d files", err, len(h.Files()))
			}
			if got := h.Commits(); len(got) != 4 || got[3] != "docs: take it out" {
				t.Errorf("to take a file out is one commit, got %q", got)
			}

			// A file of Agenity itself says what holds now. The same once more is no commit.
			before := len(h.Commits())
			for _, says := range []string{"one", "two", "two"} {
				if err := b.Set(t.Context(), ".agenity/rules/x.md", []byte(says), "docs: the rules"); err != nil || h.Files()[".agenity/rules/x.md"] != says {
					t.Errorf("%s: %v, and it says %q", says, err, h.Files()[".agenity/rules/x.md"])
				}
			}
			if got := len(h.Commits()) - before; got != 2 {
				t.Errorf("%d commits, want 2", got)
			}
			if err := b.Set(t.Context(), "docs/kept", []byte("one"), "docs: the rules"); err == nil && kind != "gitlab" {
				t.Error("a file was written over a folder")
			}
			if err := b.Remove(t.Context(), ".agenity/rules/x.md", "docs: take it out"); err != nil {
				t.Error(err)
			}

			refused := func(what, words string) {
				t.Helper()
				before := len(h.Files())
				_, _, err := b.Keep(t.Context(), "docs/kept/b.md", []byte("b"), "docs: keep it")
				var said board.Refusal
				if !errors.As(err, &said) || !strings.Contains(said.Words, words) || len(h.Files()) != before {
					t.Errorf("%s: %v, want %q", what, err, words)
				}
			}
			h.Guarded = true
			refused("a branch that is protected", "takes nothing without a pull request. Ask the lead to bring it in, or keep it for yourself.")
			if err := b.Remove(t.Context(), "docs/kept/a drawing.png", "docs: take it out"); !board.NeedsPull(err) || h.Files()["docs/kept/a drawing.png"] == "" {
				t.Errorf("a file of a branch that is protected: %v", err)
			}
			h.Guarded = false
			b = opens(h.Reads)
			refused("an account that only reads", "may not write files there")
			if err := b.Remove(t.Context(), "docs/kept/a drawing.png", "docs: take it out"); err == nil || board.NeedsPull(err) {
				t.Errorf("an account that only reads: %v", err)
			}
			h.Fail(500)
			refused("a server in trouble", "has a problem at the moment")
		})
	}
}
