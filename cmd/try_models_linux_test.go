package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Each model gets an agent of its own, one after the other, and each is taken away. Its first word to
// the person counts. A word of Agenity itself is the reason why there is none.
func TestEachModelIsTried(t *testing.T) {
	says := map[string]string{
		"house/big":     `{"messages":[{"by_person":true,"body":"This is only a check"},{"body":"READY,\n all is well"}]}`,
		"house/refused": `{"messages":[{"body":"The key of House is refused.","kind":"shift"}]}`,
		"house/older":   `{"messages":[{"body":"[shift] The key of House is refused."}]}`,
		"house/silent":  `{"messages":[]}`,
	}
	var mu sync.Mutex
	model, did := map[string]string{}, []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		name := strings.Split(strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/api/v1/sessions"), "/api/v1/chats"), "/")
		switch r.Method {
		case http.MethodPost:
			var a struct {
				Name, Agent, Team string
				Sheet             struct {
					Model string  `json:"model_tier"`
					USD   float64 `json:"token_budget_usd"`
				} `json:"stat_sheet"`
			}
			if err := json.NewDecoder(r.Body).Decode(&a); err != nil || a.Agent != "opencode" || a.Team != a.Name || a.Sheet.USD != 0.3 {
				t.Errorf("%+v, %v", a, err)
			}
			did = append(did, "starts "+a.Name)
			if model[a.Name] = a.Sheet.Model; a.Sheet.Model == "house/unknown" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"House has no model unknown."}`))
			}
		case http.MethodDelete:
			did = append(did, "ends "+name[1])
		default:
			_, _ = w.Write([]byte(says[model[name[1]]]))
		}
	}))
	defer srv.Close()
	var out bytes.Buffer
	err := askModels(t.Context(), &out, srv.URL, []string{"house/big", "house/refused", "house/older", "house/silent", "house/unknown"}, 100*time.Millisecond, 5*time.Millisecond)
	if err == nil || err.Error() != "4 of 5 models do not answer" {
		t.Errorf("it ends with %v", err)
	}
	const want = "OK   house/big after 0 s: READY, all is well\nNO   house/refused: The key of House is refused.\nNO   house/older: The key of House is refused.\n" +
		"NO   house/silent: no answer in 0 s\nNO   house/unknown: House has no model unknown.\n"
	if out.String() != want {
		t.Errorf("it says %s", &out)
	}
	var all []string
	for _, n := range []string{"1", "2", "3", "4", "5"} {
		all = append(all, "starts try-"+n, "ends try-"+n)
	}
	if !slices.Equal(did, all) {
		t.Errorf("it did %v", did)
	}
	out.Reset()
	if err := askModels(t.Context(), &out, srv.URL, []string{"house/big"}, time.Second, 5*time.Millisecond); err != nil {
		t.Error(err)
	}
}

// It starts a real Agenity of its own, says what that says, and leaves nothing behind.
func TestAnAgenityOfItsOwnIsTried(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("TMPDIR", folder)
	t.Setenv(asAgenity, "1")
	t.Setenv("GORACE", "log_path="+folder+"/race") // under -race a race in that Agenity stays there as a file
	var out bytes.Buffer
	err := tryModels(t.Context(), &out, os.Args[0], []string{"nobody/nothing"}, time.Second)
	if err == nil || err.Error() != "1 of 1 models do not answer" || !regexp.MustCompile(`^NO   nobody/nothing: .+\n----`).Match(out.Bytes()) || !strings.Contains(out.String(), "---- the last lines of Agenity\n") {
		t.Errorf("it ends with %v and says %s", err, &out)
	}
	if left, _ := os.ReadDir(folder); len(left) > 0 {
		t.Errorf("it leaves %v", left)
	}

	out.Reset()
	began := time.Now()
	if err := tryModels(t.Context(), &out, "/bin/false", []string{"nobody/nothing"}, time.Second); err == nil || err.Error() != "Agenity does not start" || time.Since(began) > 20*time.Second {
		t.Errorf("one that ends at once: %v after %s", err, time.Since(began))
	}
}
