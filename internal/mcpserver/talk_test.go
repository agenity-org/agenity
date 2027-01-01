package mcpserver

import (
	"net/http"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// Nobody hands over a conversation but an agent, and nobody gets one of another agent: there is no way to name it. What an agent hands over
// that Agenity does not speak with is refused, so that its credential writes nothing on the disk.
func TestTheDoorForConversations(t *testing.T) {
	rt := newRuntime(t)
	s := New(rt)
	s.SetAuthToken("the-token-of-the-person")
	base := serve(t, s)
	alice, _ := startIn(t, rt, "alice", runtime.RoleWorker)
	for _, c := range []struct {
		what, method, query, token string
		want                       int
	}{
		{"nothing is shown", http.MethodPut, "?id=ses_0123456789abcdef", "", http.StatusUnauthorized},
		{"nothing is shown", http.MethodGet, "", "", http.StatusUnauthorized},
		{"the person has no conversation there", http.MethodGet, "", "the-token-of-the-person", http.StatusUnauthorized},
		{"and hands none over", http.MethodPut, "?id=ses_0123456789abcdef", "the-token-of-the-person", http.StatusUnauthorized},
		{"she has none", http.MethodGet, "", alice, http.StatusNotFound},
		{"she asks for one by its name", http.MethodGet, "?id=ses_0123456789abcdef", alice, http.StatusNotFound},
		{"it is no name of a conversation", http.MethodPut, "?id=../../ses_0123456789abcdef", alice, http.StatusForbidden},
		{"it has no name", http.MethodPut, "", alice, http.StatusForbidden},
		{"Agenity does not speak with her", http.MethodPut, "?id=ses_0123456789abcdef", alice, http.StatusServiceUnavailable},
		{"another way", http.MethodPost, "", alice, http.StatusMethodNotAllowed},
	} {
		req, err := http.NewRequest(c.method, base+runtime.TalkPath+c.query, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%s: %s%s answers %d, want %d", c.what, c.method, c.query, resp.StatusCode, c.want)
		}
	}
}
