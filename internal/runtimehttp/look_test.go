package runtimehttp

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/runtime"
)

func (h *talkers) keeps(id, whom string, code int) (item foryou.Item, wrong string) {
	h.t.Helper()
	rec := h.ask(h.page().ServeHTTP, http.MethodPost, "/api/v1/for-you/"+id+"/keep", map[string]any{"for": whom})
	var got struct {
		Item  foryou.Item
		Error string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != code {
		h.t.Errorf("keep it for %s: %d %s, want %d", whom, rec.Code, rec.Body, code)
	}
	return got.Item, got.Error
}

func (h *talkers) lays(files map[string]string) {
	h.t.Helper()
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			h.t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			h.t.Fatal(err)
		}
	}
}

// looksInto lets the stand-in for podman run a command in the container of an agent: in this folder.
func (h *talkers) looksInto(dir string) {
	h.t.Helper()
	podman, err := exec.LookPath("podman")
	if err != nil {
		h.t.Fatal(err)
	}
	is, err := os.ReadFile(podman)
	if err != nil {
		h.t.Fatal(err)
	}
	first, rest, _ := strings.Cut(string(is), "\n")
	// An agent may be starting it at this moment, and a file that is open for writing cannot be started ("text file busy"). So a new file takes its
	// place, and nobody forks while that one is open: a child would hold it open too.
	next := podman + ".next"
	syscall.ForkLock.RLock()
	err = os.WriteFile(next, []byte(first+"\nif [ \"$1\" = exec ]; then cd '"+dir+"' && shift 3 && exec \"$@\"; fi\n"+rest), 0o700)
	syscall.ForkLock.RUnlock()
	if err == nil {
		err = os.Rename(next, podman)
	}
	if err != nil {
		h.t.Fatal(err)
	}
}

// What an agent shows stays as it was shown, whatever the agent does with its files, and it goes where
// the person says: into the repository with who made it, to what is their own, or nowhere. So it is where there is no
// library, and so was what waits since before there was one. See TestItWaitsForWhoeverAskedForIt for the others.
func TestWhatAnAgentShowsIsKept(t *testing.T) {
	h, git, _ := aShopIn(t, false)
	in, outside := filepath.Join(h.repos, "a"), t.TempDir()
	h.looksInto(in)
	h.lays(map[string]string{
		filepath.Join(in, "design/new/order.html"):   "<h1>Order</h1><img src=img/cake.png>",
		filepath.Join(in, "design/new/img/cake.png"): "\x89PNG\r\n\x00\xff",
		filepath.Join(outside, "key"):                "secret",
	})
	if err := os.Symlink(outside, filepath.Join(in, "away")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "key"), filepath.Join(in, "key")); err != nil {
		t.Fatal(err)
	}
	look := func() []foryou.Item { t.Helper(); return h.home(h.firstPage(), "?project=shop").Look }

	// Only what lies in its folder, and nothing goes out when nothing of it is there.
	said, refused := h.call("ann", "send_to_session", map[string]any{"name": "operator", "kind": "look", "body": "The new order page.",
		"files": []string{"nothing.png", "../b", filepath.Join(outside, "key"), "away/key", "key", ".git/config", "design"}})
	if !refused || !strings.Contains(said, "Nothing was sent") || strings.Count(said, "there is no such file in your folder") != 7 || len(look()) != 0 {
		t.Errorf("files that are not there: %v %s", refused, said)
	}
	got := h.tells("ann", "look", "The new **order page** for small phones.", "ticket=2", "files=design/new/order.html\n"+filepath.Join(in, "design/new/img/cake.png")+"\nnothing.png")
	if note, _ := got["note"].(string); !strings.Contains(note, "nothing.png: there is no such file in your folder") {
		t.Errorf("it does not hear what did not go along: %v", got)
	}
	shown := look()
	if len(shown) != 1 || !slices.Equal(shown[0].Files, []foryou.File{{Name: "design/new/order.html", Size: 36}, {Name: "design/new/img/cake.png", Size: 8}}) {
		t.Fatalf("on the first page: %+v", shown)
	}
	h.waits("something to look at", "0 1")
	if _, by := h.list(); by["ann"].Calls != nil {
		t.Errorf("it calls: %+v", by["ann"].Calls)
	}

	// The agent goes on with its files.
	h.lays(map[string]string{filepath.Join(in, "design/new/order.html"): "<script>steal()</script>"})
	if err := os.Remove(filepath.Join(in, "design/new/img/cake.png")); err != nil {
		t.Fatal(err)
	}
	id := shown[0].ID
	for name, way := range map[string]http.Handler{"page": h.page(), "phone": h.phone()} {
		rec := h.ask(way.ServeHTTP, http.MethodGet, "/api/v1/for-you/"+id+"/files/0", nil)
		if rec.Code != 200 || rec.Body.String() != "<h1>Order</h1><img src=img/cake.png>" {
			t.Errorf("the %s shows %d %q", name, rec.Code, rec.Body)
		}
		if head := rec.Header(); head.Get("Content-Type") != "application/octet-stream" || head.Get("X-Content-Type-Options") != "nosniff" ||
			head.Get("Content-Security-Policy") != "sandbox; default-src 'none'" || !strings.HasPrefix(head.Get("Content-Disposition"), "attachment") {
			t.Errorf("a browser could run it: %v", head)
		}
	}
	for _, none := range []string{id + "/files/2", id + "/files/-1", id + "/files/x", "none/files/0", "..%2F..%2Fx/files/0"} {
		if rec := h.ask(h.page().ServeHTTP, http.MethodGet, "/api/v1/for-you/"+none, nil); rec.Code != 404 {
			t.Errorf("%s: %d", none, rec.Code)
		}
	}

	// A repository that takes nothing: the person reads why, and it still waits.
	git.Guarded = true
	if _, wrong := h.keeps(id, "project", 422); !strings.Contains(wrong, "takes nothing without a pull request") {
		t.Errorf("a branch that is protected: %q", wrong)
	}
	h.keeps(id, "everybody", 400)
	h.waits("when it could not be kept", "0 1")
	git.Guarded = false

	item, _ := h.keeps(id, "project", 200)
	files := git.Files()
	if files["docs/kept/the-new-order-page-for-small-phones/order.html"] != "<h1>Order</h1><img src=img/cake.png>" || files["docs/kept/the-new-order-page-for-small-phones/img/cake.png"] != "\x89PNG\r\n\x00\xff" || len(files) != 2 {
		t.Errorf("in the repository: %q", files)
	}
	if item.How != foryou.Kept || item.Where != "docs/kept/the-new-order-page-for-small-phones/order.html" || !strings.HasPrefix(item.Link, git.Repo()+"/") {
		t.Errorf("the person reads: %+v", item)
	}
	for _, message := range git.Commits() {
		if !strings.HasPrefix(message, "docs: keep the-new-order-page") || !strings.Contains(message, "\nMade-by: ann\nTicket: #2\n") {
			t.Errorf("who made it: %q", message)
		}
	}
	h.waits("when it is kept", "0 0")
	h.keeps(id, "project", 200) // pressed twice
	if _, wrong := h.keeps(id, "me", 409); wrong != "This is kept for the project already." || len(git.Commits()) != 2 {
		t.Errorf("on the second device: %q, %d commits", wrong, len(git.Commits()))
	}

	// For themselves: it lies with its names, and with where it is from.
	h.tells("ann", "look", "A cake.", "files=design/new/order.html")
	mine := look()[0]
	item, _ = h.keeps(mine.ID, "me", 200)
	if item.How != foryou.KeptForMe || item.Where != "" {
		t.Errorf("kept for themselves: %+v", item)
	}
	h.keeps(mine.ID, "me", 200) // pressed twice
	var kept struct{ Kept []own.Thing }
	rec := h.ask(h.page().ServeHTTP, http.MethodGet, "/api/v1/kept", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &kept); err != nil || len(kept.Kept) != 1 || kept.Kept[0].Text != "A cake." || kept.Kept[0].From != "ann" || kept.Kept[0].Team != "shop" || kept.Kept[0].Noted.IsZero() ||
		kept.Kept[0].Message != mine.ID || kept.Kept[0].By != mine.By || kept.Kept[0].Project != runtime.RepoAddress(git.Repo()) || !slices.Equal(kept.Kept[0].Files, []own.File{{Name: "order.html", Size: 24}}) {
		t.Errorf("what they have kept: %v %s", err, rec.Body)
	}
	if got := h.home(h.firstPage(), "").Kept; got != 1 {
		t.Errorf("the first page counts %d", got)
	}
	address := "/api/v1/kept/" + mine.ID
	if rec := h.ask(h.page().ServeHTTP, http.MethodGet, address+"/files/0", nil); rec.Code != 200 || rec.Body.String() != "<script>steal()</script>" || rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec.Header().Get("Content-Security-Policy") != "sandbox; default-src 'none'" || rec.Header().Get("Content-Length") != "24" {
		t.Errorf("the file: %d %q %v", rec.Code, rec.Body, rec.Header())
	}
	if _, err := os.Stat(h.rt.ForYou().Folder(mine.ID)); err != nil {
		t.Errorf("what was shown: %v", err)
	}
	if rec := h.ask(h.page().ServeHTTP, http.MethodDelete, address, nil); rec.Code != 200 || h.home(h.firstPage(), "").Kept != 0 {
		t.Errorf("taken away: %d %s", rec.Code, rec.Body)
	}
	for _, gone := range []string{address + "/files/0", "/api/v1/for-you/" + mine.ID + "/files/0"} {
		if rec := h.ask(h.page().ServeHTTP, http.MethodGet, gone, nil); rec.Code != 404 {
			t.Errorf("after that %s: %d", gone, rec.Code)
		}
	}
	if _, err := os.Stat(h.rt.ForYou().Folder(mine.ID)); err == nil {
		t.Error("the copy from which it was kept still lies there in the clear")
	}

	// With a password in it nothing is kept, for nobody, and it still waits. They read where it stands, and not what it is.
	was := len(git.Commits())
	h.lays(map[string]string{filepath.Join(in, "design/new/sign-in.md"): "# Signing in\n\nThe password of the shop is Tulip-Garden-4711xy.\n"})
	h.tells("ann", "look", "How to sign in.", "files=design/new/order.html\ndesign/new/sign-in.md")
	h.tells("ann", "look", "It is done.\nPassword: sunflower")
	for _, it := range look() {
		where := "in the message"
		if len(it.Files) > 0 {
			where = "in sign-in.md"
		}
		for _, whom := range []string{"project", "me"} {
			if _, wrong := h.keeps(it.ID, whom, 422); !strings.Contains(wrong, "This was not kept: something "+where) || !strings.Contains(wrong, "Ask ann to take it out") || strings.Contains(wrong, "4711") {
				t.Errorf("%s, for %s: %q", it.Text, whom, wrong)
			}
		}
		h.keeps(it.ID, "nobody", 200)
	}
	if len(git.Commits()) != was || h.home(h.firstPage(), "").Kept != 0 {
		t.Error("a password was kept")
	}

	// Words alone, and no.
	h.tells("ann", "look", "How we name things: short words, no numbers.")
	h.keeps(look()[0].ID, "project", 200)
	if text := git.Files()["docs/kept/how-we-name-things-short-words-no.md"]; !strings.HasPrefix(text, "How we name things: short words, no numbers.\n\n*ann, ") {
		t.Errorf("the text: %q in %v", text, git.Files())
	}
	before := len(git.Commits())
	h.tells("ann", "look", "A green one.")
	h.keeps(look()[0].ID, "nobody", 200)
	if h.waits("after no", "0 0"); len(git.Commits()) != before {
		t.Error("what is not kept went into the repository")
	}
}

// A project without a repository has no place for it, and the person hears that and can still keep it.
func TestAProjectWithoutARepositoryKeepsNothing(t *testing.T) {
	h := aTeam(t)
	h.tells("ann", "look", "A plan.")
	id := h.rt.ForYou().Waiting(foryou.Look)[0].ID
	if _, wrong := h.keeps(id, "project", 422); !strings.Contains(wrong, "no repository at a Git server yet") {
		t.Errorf("it says %q", wrong)
	}
	h.waits("after that", "0 1")
	h.keeps(id, "me", 200)
	h.waits("kept for them", "0 0")
	if q := h.tells("ann", "question", "Which bank?", "why=Yours.")["question"].(string); q != "" {
		h.keeps(q, "me", 404) // a question is nothing to keep
	}
}
