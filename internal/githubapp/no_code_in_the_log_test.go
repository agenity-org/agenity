package githubapp_test

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/githubapp"
)

// For an hour the code gives the key of the App to whoever has it. A proxy that repeats the address in its answer, in
// whatever form, does not bring it into the log.
func TestTheCodeIsInNoError(t *testing.T) {
	const code = "a180b1a3+263c81bc6441d7b990bae27d4c10679"
	forms := map[string]string{
		"as it is": code, "quoted for an address": strings.ReplaceAll(code, "+", "%2B"), "in capitals": strings.ToUpper(code),
		"in base64": base64.StdEncoding.EncodeToString([]byte(code)), "in hex": hex.EncodeToString([]byte(code)),
	}
	for name, form := range forms {
		for _, status := range []int{502, 404, 403, 429, 200} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = fmt.Fprintf(w, "no answer for /app-manifests/%s/conversions", form)
			}))
			_, err := githubapp.Make(t.Context(), srv.URL, code)
			srv.Close()
			if err == nil || strings.Contains(err.Error(), form) {
				t.Errorf("%s, %d: %v", name, status, err)
			} else if status != 200 && !strings.Contains(err.Error(), fmt.Sprint(status)) {
				t.Errorf("%s: it does not say %d: %v", name, status, err)
			}
		}
	}
}
