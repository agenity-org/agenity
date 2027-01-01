package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/limits"
)

// A browser can be the person of this test (web/tests/limits-program.spec.ts): personAt names a file that says where the program is, and
// the test goes on when that person has changed the limit, and ends when the file is gone.
const personAt = "AGENITY_TEST_PERSON_AT"

// A person says that two red checks in a row are enough, and the next ticket stands still after the second one. As shipped it takes three.
func TestTheNextTicketGoesByTheLimitOfAPerson(t *testing.T) {
	if testing.Short() {
		t.Skip("it starts the program")
	}
	p := newPair(t, map[string]string{
		"tasks/setup": "true\n", "tasks/check": "test ! -e broken\n",
		delivery.CommandsFile: "[tasks.setup]\nrun = \"sh tasks/setup\"\n[tasks.check]\nrun = \"sh tasks/check\"\n",
	})
	allowed := func() int {
		var is struct {
			Limits []struct {
				ID string
				Is int
			}
		}
		if err := json.Unmarshal([]byte(p.get("/api/v1/rules/limits?project=crew")), &is); err != nil {
			t.Fatal(err)
		}
		for _, one := range is.Limits {
			if one.ID == string(limits.RedChecks) {
				return one.Is
			}
		}
		t.Fatal("there is no such limit")
		return 0
	}
	at := filepath.Join(p.clone(), ".agenity/work/ann")
	gives := func(title string) (number int) {
		t.Helper()
		var made struct{ Number int }
		if err := json.Unmarshal([]byte(p.says("write_ticket", map[string]any{"title": title, "type": "chore", "proven_when": "nothing is broken", "agent": "ann", "points": 1, "text": "Nothing is broken."})), &made); err != nil {
			t.Fatal(err)
		}
		p.git.git("-C", at, "switch", "-q", "-c", fmt.Sprintf("try-%d", made.Number), "origin/main")
		return made.Number
	}
	// red pushes something that its check refuses, and is how its round ended.
	red := func(number, try int) (is delivery.Round) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(at, "broken"), fmt.Appendf(nil, "%d\n", try), 0o600); err != nil {
			t.Fatal(err)
		}
		p.git.git("-C", at, "add", "broken")
		p.git.git("-C", at, "commit", "-q", "-m", fmt.Sprintf("Try it, for #%d", number))
		p.git.git("-C", at, "push", "-q", "origin", "HEAD")
		commit := p.git.git("-C", at, "rev-parse", "HEAD")
		p.until(fmt.Sprintf("check %d of ticket #%d is red", try, number), func() bool {
			i := slices.IndexFunc(p.rounds(), func(one delivery.Round) bool { return one.Commit == commit && one.State == delivery.Red })
			if i >= 0 {
				is = p.rounds()[i]
			}
			return i >= 0
		})
		return is
	}

	if is := allowed(); is != 3 {
		t.Fatalf("as shipped %d may be red", is)
	}
	one := gives("The first one")
	for try := range 2 {
		if is := red(one, try+1); is.Stop != "" {
			t.Fatalf("check %d of 3, and it stands still: %+v", try+1, is)
		}
	}

	if file := os.Getenv(personAt); file == "" {
		if code := p.ask(http.MethodPut, "http://"+p.http+"/api/v1/rules/limits", `{"project":"crew","limit":"red-checks","value":2}`, p.token); code != http.StatusOK {
			t.Fatalf("the person is refused: %d", code)
		}
	} else {
		if err := os.WriteFile(file+".new", []byte(p.http+" "+p.token), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(file+".new", file); err != nil {
			t.Fatal(err)
		}
		defer func() {
			for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
				if _, err := os.Stat(file); err != nil {
					return
				}
			}
		}()
	}
	p.until("the person has said two", func() bool { return allowed() == 2 })

	two := gives("The next one")
	if is := red(two, 1); is.Stop != "" {
		t.Errorf("it stands still after the first one: %+v", is)
	}
	if is := red(two, 2); is.Stop != "here" || is.Reds != 2 {
		t.Errorf("it goes on after the second one: %+v", is)
	}
	p.until("the lead hears it", func() bool {
		return p.heard("lead", fmt.Sprintf("2 rounds in a row were red for ticket #%d", two)) != ""
	})
	if p.heard("lead", fmt.Sprintf("red for ticket #%d", one)) != "" {
		t.Error("the first one stands still too, and it was not pushed again")
	}
	t.Logf("ticket #%d went on after two red checks, and ticket #%d stands still", one, two)
}
