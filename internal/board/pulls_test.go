package board

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/runtime"
)

func openAs(t *testing.T, h *boardtest.Host, token, name string) *Board {
	t.Helper()
	b, err := Open(connected(t, runtime.GitProvider{Kind: runtime.GitProviderKind(h.Kind), RepoURL: h.URL, Token: token, CommitName: name}), h.Repo())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// workOfAGuest is the way of a pull request of somebody who may not write to the repository.
// It is the same at each server, a real one too. push puts a commit into a branch of the fork
// and returns it.
func workOfAGuest(t *testing.T, lead, guest *Board, push func(from Fork, branch string) string) {
	ctx := context.Background()
	must := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	ticket, err := lead.Create(ctx, "The door creaks", "It wants oil.")
	must("create", err)
	is := func() bool {
		t.Helper()
		i, err := lead.Read(ctx, ticket.Number)
		must("read", err)
		return has(i.Labels, Column{Label: Free})
	}
	for _, want := range []bool{true, true, false, false} {
		must("free", lead.Free(ctx, ticket.Number, want))
		if is() != want {
			t.Fatalf("free is %v, want %v", !want, want)
		}
	}
	if guest.Free(ctx, ticket.Number, true) == nil && is() {
		t.Error("a guest makes a ticket free")
	}

	from, err := guest.Fork(ctx)
	must("fork", err)
	again, err := guest.Fork(ctx)
	must("fork again", err)
	if from != again || from.Own || from.Repo == "" || strings.Contains(from.Repo, "/ada/") || from.Branch == "" {
		t.Errorf("forks %+v and %+v", from, again)
	}
	if own, err := lead.Fork(ctx); err != nil || !own.Own || own.Branch != from.Branch {
		t.Errorf("the one who may write works in the repository itself: %+v, %v", own, err)
	}
	if _, err := guest.Offer(ctx, from, "not-pushed", "Oil", "x"); err == nil || !strings.Contains(err.Error(), "Is it pushed") {
		t.Errorf("a branch that is not there: %v", err)
	}
	first := push(from, "oil")
	p, err := guest.Offer(ctx, from, "oil", "Oil for the door", "Refs the ticket.\n/close")
	must("offer", err)
	if p.Number == 0 || p.Commit != first || p.Into != from.Branch || !p.Open || p.Merged || p.URL == "" || p.Author == "" {
		t.Errorf("the pull request: %+v", p)
	}
	if again, err := guest.Offer(ctx, from, "oil", "Oil for the door", "x"); err != nil || again.Number != p.Number {
		t.Errorf("the same one again: %+v, %v", again, err)
	}
	must("remark", lead.Remark(ctx, p.Number, "Less of it."))
	second := push(from, "oil")
	refused(t, lead.Merge(ctx, p.Number, first), http.StatusConflict, "other commits")
	if now, err := lead.Pull(ctx, p.Number); err != nil || now.Merged || now.Commit != second {
		t.Fatalf("after a commit that the lead has not seen: %+v, %v", now, err)
	}
	if guest.Merge(ctx, p.Number, second) == nil {
		t.Error("a guest merges")
	}
	must("merge", lead.Merge(ctx, p.Number, second))
	if now, err := lead.Pull(ctx, p.Number); err != nil || !now.Merged || now.Open {
		t.Errorf("after the merge: %+v, %v", now, err)
	}
	if _, err := lead.Pull(ctx, 9999); err == nil {
		t.Error("a pull request that is not there was read")
	}
}

func TestTheWorkOfAGuest(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Guests, h.Slow = map[string]string{"a-token-of-ben": "ben"}, 2
		h.Add(boardtest.Issue{Title: "before"})
		workOfAGuest(t, openAs(t, h, h.Token, "Ada"), openAs(t, h, "a-token-of-ben", "Ben"), func(_ Fork, branch string) string { return h.Push("ben", branch) })
		if got := h.Forks(); !slices.Equal(got, []string{"ben"}) {
			t.Errorf("forks of %v", got)
		}
	})
}

func TestAPullRequestThatCannotBeMerged(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Guests, h.Stuck = map[string]string{"a-token-of-ben": "ben"}, true
		ben := openAs(t, h, "a-token-of-ben", "Ben")
		from, err := ben.Fork(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		commit := h.Push("ben", "x")
		p, err := ben.Offer(t.Context(), from, "x", "X", "")
		if err != nil {
			t.Fatal(err)
		}
		refused(t, openAs(t, h, h.Token, "Ada").Merge(t.Context(), p.Number, commit), http.StatusConflict, "does not merge")
	})
}

// Whoever wants to merge what clashes with the newest state hears that, and what to do.
func TestAPullRequestThatClashes(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Guests, h.Clash = map[string]string{"a-token-of-ben": "ben"}, true
		ben := openAs(t, h, "a-token-of-ben", "Ben")
		from, err := ben.Fork(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		commit := h.Push("ben", "x")
		p, err := ben.Offer(t.Context(), from, "x", "X", "")
		if err != nil {
			t.Fatal(err)
		}
		lead := openAs(t, h, h.Token, "Ada")
		refused(t, lead.Merge(t.Context(), p.Number, commit), http.StatusConflict, "have changed the same lines. Asking again changes nothing. Whoever built it brings the newest state in")
		h.Clash = false
		if err := lead.Merge(t.Context(), p.Number, commit); err != nil {
			t.Errorf("when it is solved: %v", err)
		}
	})
}

func TestAPullRequestNeedsAnAccount(t *testing.T) {
	h := boardtest.New(t, "github")
	b := openAs(t, h, h.Reads, "Ada")
	b.at.keys = nil
	h.Private = false
	_, err := b.Fork(t.Context())
	refused(t, err, http.StatusUnprocessableEntity, "connect your account")
	refused(t, b.Merge(t.Context(), 1, "x"), http.StatusUnprocessableEntity, "connect your account")
	_, err = openAs(t, h, h.Reads, "Ada").Fork(t.Context())
	refused(t, err, http.StatusUnprocessableEntity, "(Ada) may not make a copy")
}

func TestHowARepositoryWantsToBeMerged(t *testing.T) {
	yes, no := true, false
	for want, r := range map[string]hubRepo{"merge": {}, "squash": {Merge: &no, Squash: &yes}, "rebase": {Merges: &no, Squash: &no}} {
		if got := r.way(); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

func TestTheWorkOfAGuestAtARealGitea(t *testing.T) {
	at, token, guest := os.Getenv("AGENITY_TEST_GITEA"), os.Getenv("AGENITY_TEST_GITEA_TOKEN"), os.Getenv("AGENITY_TEST_GITEA_GUEST")
	if at == "" {
		t.Skip("no AGENITY_TEST_GITEA; scripts/board-real-gitea.sh starts one")
	}
	as := func(token, name string) *Board {
		b, err := Open(connected(t, runtime.GitProvider{Kind: runtime.GitProviderGitea, RepoURL: at, Token: token, CommitName: name}), at+"/ada/shared")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	n := 0
	workOfAGuest(t, as(token, "Ada"), as(guest, "Ben"), func(from Fork, branch string) string {
		n++
		send := fmt.Sprintf(`{"branch":%q,"content":"b2ls","message":"Oil %d"}`, branch, n)
		if n == 1 {
			send = fmt.Sprintf(`{"new_branch":%q,"content":"b2ls","message":"Oil %d"}`, branch, n)
		}
		req, _ := http.NewRequest(http.MethodPost, at+"/api/v1/repos/ben/shared/contents/"+fmt.Sprint("oil-", n), strings.NewReader(send))
		req.Header.Set("Authorization", "token "+guest)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var said struct {
			Commit struct{ SHA string }
		}
		if err := json.NewDecoder(resp.Body).Decode(&said); err != nil || said.Commit.SHA == "" {
			t.Fatalf("push: %d %v", resp.StatusCode, err)
		}
		time.Sleep(time.Second) // it brings a pull request up to date a moment later
		return said.Commit.SHA
	})
}
