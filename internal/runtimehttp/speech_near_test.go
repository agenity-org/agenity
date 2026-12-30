package runtimehttp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/speech"
)

// The service that listens gets the names of this person with the sound, and what was said just
// before. They stand in no address, in no log and in no answer to the page.
func TestTheNamesOfThePersonGoWithTheSound(t *testing.T) {
	var got url.Values
	says, fails := "Ask the lead of moon base", false
	log := outputOf(t)
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() != "/v1/audio/transcriptions" {
			t.Errorf("a call to %s", r.URL)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			return
		}
		got = r.MultipartForm.Value
		if fails {
			http.Error(w, "What is "+r.FormValue("prompt"), http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"text": says})
	}))
	defer source.Close()
	h := newHousehold(t)
	h.write(filepath.Join(h.state, "projects.json"), `{
		"moonbase": {"accounts": [], "address": "https://git.example.org/me/Moonbase.git", "used": "2026-12-29T10:00:00Z"},
		"tidepool": {"accounts": [], "address": "https://git.example.org/me/tidePool", "used": "2026-12-30T10:00:00Z"},
		"local": {"accounts": []}
	}`)
	h.rt.UpsertSessionInfoForTest(&runtime.SessionInfo{ID: "one", Name: "Nadezhda", Team: "tidepool"})
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	listens := func(model string) {
		t.Helper()
		h.write(filepath.Join(dir, "key"), "k\n")
		h.write(filepath.Join(dir, "voice.yaml"), "version: agenity.org/v1\nkind: provider\nid: voice\nname: Our voice\naccount: voice-key\noffers: {openai-audio: \""+source.URL+"/v1\"}\n"+
			"speech: {listen: "+model+"}\nkey_file: "+filepath.Join(dir, "key")+"\n")
		time.Sleep(1100 * time.Millisecond) // a change of the register counts after a second
	}
	door := httptest.NewServer(h.person.Handler())
	defer door.Close()
	say := func(before string) string {
		t.Helper()
		got = nil
		req, _ := http.NewRequest("POST", door.URL+"/api/v1/speech/listen?language=en", strings.NewReader(string(speech.Silence)))
		req.Header.Set("Authorization", "Bearer "+h.person.AuthToken)
		if before != "" {
			req.Header.Set("X-Said-Before", url.PathEscape(before)) // as encodeURIComponent
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = r.Body.Close() }()
		b, _ := io.ReadAll(r.Body)
		return fmt.Sprintf("%d %s", r.StatusCode, strings.TrimSpace(string(b)))
	}
	listens("whisper-small.en")
	const names = "Nadezhda, Moonbase, tidePool, Agenity."
	if answer := say(""); answer != `200 {"text":"Ask the lead of Moonbase"}` || got.Get("prompt") != names {
		t.Errorf("%s after the names %q", answer, got["prompt"])
	}
	says = "to wait until Monday."
	if answer := say("Ask the lead of Moonbase"); answer != `200 {"text":"to wait until Monday."}` || got.Get("prompt") != names+" Ask the lead of Moonbase" {
		t.Errorf("who goes on is written down with what was said before: %s after %q", answer, got["prompt"])
	}
	fails = true
	if answer := say("until Monday."); answer != `502 {"error":"Our voice does not answer."}` || got.Get("prompt") != names+" until Monday." {
		t.Errorf("it fails: %s after %q", answer, got["prompt"])
	}
	fails = false
	listens("ear")
	if answer := say("until Monday."); answer != `200 {"text":"to wait until Monday."}` || got["prompt"] != nil {
		t.Errorf("a model that is told what to do hears no names: %s after %q", answer, got["prompt"])
	}
	if lines := regexp.MustCompile(`(?m)^speech: heard 1\.0 s, -99 dB, at most -99 dB, in \d+\.\d s: (.+)$`).FindAllStringSubmatch(log(), -1); len(lines) != 4 ||
		lines[0][1] != "6 words" || lines[1][1] != "4 words" || lines[2][1] != "no answer" || lines[3][1] != "4 words" {
		t.Errorf("how long and how loud each sound was, and what became of it: %q", lines)
	}
	for _, word := range []string{"Nadezhda", "Moonbase", "tidePool", "Monday"} {
		if said := log(); strings.Contains(said, word) {
			t.Errorf("%s is in the log: %s", word, said)
		}
	}
	if err := filepath.WalkDir(h.state, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if b, _ := os.ReadFile(path); strings.Contains(string(b), "Monday") {
			t.Errorf("what was said is kept in %s", path)
		}
		return nil
	}); err != nil {
		t.Error(err)
	}
}

func TestWhatIsNearASound(t *testing.T) {
	many := []string{"Agenity"}
	for i := range 200 {
		many = append(many, fmt.Sprintf("project%d", i))
	}
	for _, c := range []struct {
		what   string
		names  []string
		before string
		want   string
	}{
		{"the likeliest stands last", []string{"Agenity", "tidePool", "Reviewer"}, "", "Reviewer, tidePool, Agenity."},
		{"each once, whatever its letters", []string{"Agenity", "OpenOva", "openova", " agenity "}, "", "OpenOva, Agenity."},
		{"no name", []string{"Agenity", "", "2026", strings.Repeat("x", 60), "two\nlines"}, "", "two lines, Agenity."},
		{"with what was said", []string{"Agenity"}, "and tell it", "Agenity. and tell it"},
	} {
		if got := near(c.names, c.before); got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
	if got := near(many, ""); len(got) > mostNames || !strings.HasSuffix(got, "project1, project0, Agenity.") {
		t.Errorf("of too many the likeliest remain: %d letters, %q", len(got), got)
	}
}

func TestWhatWasSaidJustBefore(t *testing.T) {
	for _, c := range []struct{ what, header, want string }{
		{"a sentence begins", "", ""},
		{"it goes on", "Ask%20the%20lead", "Ask the lead"},
		{"other letters", "%C3%BCber%20C%2B%2B", "über C++"},
		{"a bare plus", "C++", "C++"},
		{"no line is added", "one%0D%0Atwo", "one two"},
		{"not from a page", "100%", ""},
	} {
		r := httptest.NewRequest("POST", "/api/v1/speech/listen", nil)
		r.Header.Set("X-Said-Before", c.header)
		if got := saidBefore(r); got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
	r := httptest.NewRequest("POST", "/api/v1/speech/listen", nil)
	r.Header.Set("X-Said-Before", url.PathEscape(strings.Repeat("word ", 100)+"end"))
	if got := saidBefore(r); len(got) > mostBefore || !strings.HasPrefix(got, "word ") || !strings.HasSuffix(got, " end") {
		t.Errorf("of a long text the end counts: %q", got)
	}
}
