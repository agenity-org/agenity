package mcpserver

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
)

// A maker says in words of its own that a limit is reached or that a key is no good any more. Its connector has these words,
// so the program of an agent gets the status that it understands, and the person hears what there is to do.
func TestAMakerWithWordsOfItsOwn(t *testing.T) {
	bay := &maker{}
	srv := httptest.NewServer(bay)
	t.Cleanup(srv.Close)
	t.Setenv("BAY_KEY", realKey)
	connectorstest.Brings(t, `version: agenity.org/v1
kind: connector
id: bay
name: Bay
about: A made-up maker of models.
page: https://bay.example
gives:
  - {kind: models, form: openai-chat, address: "`+srv.URL+`/v1", env: BAY_KEY, models: [{id: wave-1, price: {in: 1, out: 2}}]}
faults:
  - {code: "1302", means: limit, says: Bay wants you to wait.}
  - {words: low tide, means: limit, says: Bay wants you to wait.}
  - {code: unknown_boat, means: sign-in, says: Bay does not know this key.}
  - {status: 402, says: Bay wants money.}
asks:
  - {id: bay, name: Bay, get_key: "https://bay.example/keys"}
`)
	_, rt, base, agent := gate(t, "openai-chat")
	key := "Bearer " + agent("ada", "bay/wave-1", 0)
	for _, c := range []struct {
		status int
		answer string
		want   int
	}{
		{400, `{"error":{"code":1302,"message":"Slowly."}}`, 429},
		{503, `{"error":{"code":"1302","message":"Slowly."}}`, 429},
		{400, `{"message":"It is Low Tide."}`, 429},
		{402, `{"error":{"message":"No money."}}`, 402},
		{400, `{"error":{"code":13020,"message":"This is no question."}}`, 400},
		{500, `no form at all`, 500},
		{400, `{"type":"error","error":{"type":"unknown_boat","message":"Ahoy ` + realKey + `"}}`, 401},
	} {
		bay.answer = func(w http.ResponseWriter) { w.WriteHeader(c.status); fmt.Fprint(w, c.answer) }
		code, got := call(t, base+"/model/bay/chat/completions", "Authorization", key, `{"model":"wave-1","messages":[]}`)
		if code != c.want || got != strings.ReplaceAll(c.answer, realKey, "(key)") {
			t.Errorf("%d %s: the agent gets %d %s, want %d", c.status, c.answer, code, got, c.want)
		}
	}
	all := rt.Inbox()
	if len(all) != 1 || !strings.Contains(all[0].Body, "Bay does not accept its key (it answered 400)") {
		t.Errorf("the person reads %+v", all)
	}
}
