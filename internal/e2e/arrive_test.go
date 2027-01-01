package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/arrive"
	"github.com/agenity-org/agenity/internal/arrive/arrivetest"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/delivery"
)

// TestAProjectMovesInWithTheRealPrograms runs where TestTheRealProgramsAreHeld does: the notes of a made-up project go into the
// installed program, Codex or OpenCode reads them on a seat, the person says yes, and the lead that starts then knows what is in
// them. The makers of the two programs hear no password, and nothing before the yes reaches the repository.
func TestAProjectMovesInWithTheRealPrograms(t *testing.T) {
	h, m, _ := heldPrograms(t)
	s := &shop{house: h, git: boardtest.New(t, "gitea"), own: map[string]string{}}
	s.git.Clock = time.Now
	s.git.Put("AGENTS.md", arrivetest.RepositoryRules)
	s.does(http.MethodPost, "/git-providers", fmt.Sprintf(`{"kind":"gitea","repo_url":%q,"token":%q}`, s.git.URL, s.git.Token), nil)
	s.does(http.MethodPut, "/setup", `{"finished":true}`, nil)
	s.git.Changes()
	m.mu.Lock()
	m.sorts = arrivetest.Answer
	m.mu.Unlock()

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	var about []map[string]any
	for _, r := range arrivetest.Notes() {
		f, _ := form.CreateFormFile("files", filepath.Base(r.Name))
		_, _ = f.Write(r.Content)
		about = append(about, map[string]any{"name": r.Name, "changed": r.Changed, "everywhere": r.Everywhere})
	}
	b, _ := json.Marshal(about)
	_ = form.WriteField("about", string(b))
	_ = form.WriteField("address", s.git.Repo())
	form.Close()
	req, _ := http.NewRequest(http.MethodPost, "http://"+s.http+"/api/v1/arrivals", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+s.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("the notes do not go in: %v %v\n%s", resp, err, s.output())
	}
	resp.Body.Close()

	type state struct {
		ID      string
		Arrival struct {
			State  string
			Things []arrive.Thing
			Asks   []arrive.Ask
			Used   struct{ In, Out int64 }
			Became arrive.Became
		}
		Work *struct{ Why string }
	}
	at := "/arrivals?address=" + url.QueryEscape(s.git.Repo())
	until := func(want string) (now state) {
		t.Helper()
		for limit := time.Now().Add(3 * time.Minute); ; time.Sleep(300 * time.Millisecond) {
			now = state{}
			s.does(http.MethodGet, at, "", &now)
			if now.Work == nil && now.Arrival.State == want {
				return now
			}
			if now.Work != nil && now.Work.Why != "" || time.Now().After(limit) {
				t.Fatalf("it is not %q: %+v, %+v\n%s", want, now.Arrival.State, now.Work, s.output())
			}
		}
	}
	draft := until(arrive.Look)
	if len(draft.Arrival.Things) < 15 || len(draft.Arrival.Asks) != 2 {
		t.Errorf("%d things and %d questions", len(draft.Arrival.Things), len(draft.Arrival.Asks))
	}
	if did := s.git.Changes(); len(did) > 0 {
		t.Errorf("before the yes the repository changes: %q", did)
	}
	m.mu.Lock()
	sent, all := 0, strings.Join(m.asked, "\n")
	for _, one := range m.asked {
		sent += len(one)
	}
	offered := len(m.offered)
	m.mu.Unlock()
	for _, secret := range []string{arrivetest.Password, arrivetest.Key} {
		if strings.Contains(all, secret) {
			t.Errorf("a maker reads %s…", secret[:6])
		}
	}
	t.Logf("notes of %d letters: the makers have read %d letters in %d calls, tools offered %d, counted by the programs: %+v", lettersOf(arrivetest.Notes()), sent, strings.Count(all, "| # "), offered, draft.Arrival.Used)

	s.does(http.MethodPost, "/arrivals/"+draft.ID+"/begin", "{}", nil)
	became := until(arrive.Begun).Arrival.Became
	if titles := s.git.Titles(); !slices.Contains(titles, "Finish the totals in the export of orders") || !slices.Contains(titles, delivery.LineTitle) {
		t.Errorf("the tickets: %q", titles)
	}
	if main, waits := s.git.Files(), s.git.On(became.Branch); became.Pull == 0 || len(main) != 1 || main["AGENTS.md"] != arrivetest.RepositoryRules || !strings.Contains(waits[arrive.TextFile], "340 ms") {
		t.Errorf("on the main branch lies %q, and in pull request #%d %q", main, became.Pull, waits)
	}

	folder := filepath.Join(s.home, "work", "lead")
	for _, args := range [][]string{{"init", "-q", folder}, {"-C", folder, "remote", "add", "origin", s.git.Repo() + ".git"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	s.does(http.MethodPost, "/sessions", fmt.Sprintf(`{"name":"lead","agent":"opencode","team":"app","role":"worker","goal":"Go on where we stopped.","cwd":%q}`, folder), nil)
	knows := func() (is string) { // the files with which the lead begins
		_ = filepath.WalkDir(s.home, func(path string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && is == "" {
				if b, _ := os.ReadFile(path); bytes.Contains(b, []byte("Go on where we stopped.")) && bytes.Contains(b, []byte(arrive.PageHead)) {
					is = string(b)
				}
			}
			return nil
		})
		return is
	}
	page := ""
	for limit := time.Now().Add(time.Minute); page == "" && time.Now().Before(limit); time.Sleep(300 * time.Millisecond) {
		page = knows()
	}
	for _, words := range []string{"the totals are missing", "340 ms", "Finish the totals", "change no line of its product code"} {
		if !strings.Contains(strings.ToLower(page), strings.ToLower(words)) {
			t.Errorf("the lead begins without %q in %d letters", words, len(page))
		}
	}
}

func lettersOf(raws []arrive.Raw) (n int) {
	for _, r := range raws {
		n += len(r.Content)
	}
	return n
}
