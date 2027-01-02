package colleague

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// The client looks at each address before it is dialled, and a key is for the agent alone. Behind a proxy it would look at the
// address of that, so it takes none of the environment of Agenity.
func TestAnAgentOfOthersIsCalledThroughNoProxy(t *testing.T) {
	var (
		mu  sync.Mutex
		got []string
	)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, fmt.Sprintf("%s with %q", r.RequestURI, r.Header.Get("Authorization")))
		fmt.Fprint(w, `{"name":"what the metadata says"}`)
	}))
	defer proxy.Close()
	t.Setenv("CHEPHERD_WAY_OUT", "")
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "")

	for _, at := range []string{"http://169.254.169.254/latest", "https://169.254.169.254/latest"} {
		if _, err := Find(t.Context(), Client("", nil), at, "a-made-up-key"); err == nil || !strings.Contains(err.Error(), "belongs to the machine itself") {
			t.Errorf("%s is asked: %v", at, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) > 0 {
		t.Errorf("the proxy got %q", got)
	}
}
