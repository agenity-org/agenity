package safety

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/safety/standin"
)

func namesIn(t *testing.T, d *Data, kind string, of ...string) (all []string) {
	t.Helper()
	var b bytes.Buffer
	n, err := d.Records(kind, of, &b)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		all = append(all, strings.TrimSuffix(f.Name, ".json"))
		from, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		if text, err := io.ReadAll(from); err != nil || !json.Valid(text) {
			t.Errorf("%s: %v: %q", f.Name, err, text)
		}
	}
	if n != len(all) {
		t.Errorf("it says %d records, and there are %d", n, len(all))
	}
	return all
}

// Each search gets the records of its own libraries, whatever way their names are written, and no others.
func TestTheRecordsOfALibrary(t *testing.T) {
	d := madeUp(t)
	day, none, err := d.Wants(t.Context(), []string{"npm", "PyPI", "Hex"}, false)
	if err == nil || !slices.Equal(none, []string{"Hex"}) || day.IsZero() {
		t.Errorf("%v, without %q, %v", day, none, err)
	}
	if got := namesIn(t, d, "npm", "lodash", "nobody-knows-it"); !same(got, []string{"GHSA-aaaa-aaaa-0001", "GHSA-aaaa-aaaa-0002"}) {
		t.Errorf("of lodash: %q", got)
	}
	if got := namesIn(t, d, "PyPI", "jinja2", "JINJA2"); !same(got, []string{"GHSA-aaaa-aaaa-0007"}) {
		t.Errorf("of jinja2: %q", got)
	}
	if got := namesIn(t, d, "npm"); len(got) != 0 {
		t.Errorf("of none: %q", got)
	}
}

// A copy is there at once, says its day, and is renewed beside. One that nobody can renew stays, and its day with it.
func TestACopySaysItsDay(t *testing.T) {
	var asked, whole atomic.Int32
	down := atomic.Bool{}
	body := standin.Zip(t, map[string]any{"id": "GHSA-1", "affected": []any{map[string]any{"package": map[string]string{"ecosystem": "npm", "name": "a"}}}})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if down.Load() {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		if r.Header.Get("If-None-Match") == `"x"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		whole.Add(1)
		w.Header().Set("ETag", `"x"`)
		_, _ = w.Write(body)
	}))
	defer server.Close()
	now := atomic.Int64{}
	now.Store(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).Unix())
	d := &Data{Dir: t.TempDir(), From: server.URL, Now: func() time.Time { return time.Unix(now.Load(), 0) }}
	wants := func(want string) {
		t.Helper()
		for range 200 { // it is renewed beside
			day, none, _ := d.Wants(t.Context(), []string{"npm"}, false)
			if len(none) > 0 {
				t.Fatal("there is no copy")
			}
			if day.UTC().Format(time.DateOnly) == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("the copy does not get the day %s", want)
	}
	wants("2026-12-01")
	now.Add(2 * 3600)
	if wants("2026-12-01"); asked.Load() != 1 {
		t.Errorf("the server was asked %d times on one day", asked.Load())
	}
	now.Add(24 * 3600)
	if wants("2026-12-02"); whole.Load() != 1 {
		t.Errorf("a copy that is still the newest was fetched %d times", whole.Load())
	}
	d.mu.Lock()
	d.gets = nil // the pause between two tries
	d.mu.Unlock()
	down.Store(true)
	now.Add(5 * 24 * 3600)
	was := asked.Load()
	day, none, err := d.Wants(t.Context(), []string{"npm"}, false)
	if len(none) > 0 || err != nil || day.UTC().Format(time.DateOnly) != "2026-12-02" {
		t.Errorf("without its server: %v %q %v", day, none, err)
	}
	for range 200 {
		if asked.Load() > was {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if asked.Load() == was {
		t.Error("nobody has asked for a newer one")
	}
	if got := namesIn(t, d, "npm", "a"); len(got) != 1 {
		t.Errorf("the copy is gone: %q", got)
	}
}

// What did not come whole, or is no such file, takes the place of nothing.
// A release page sends on to a signed address. Where that does not answer, the log says the host and the reason.
func TestASignedAddressStandsInNoError(t *testing.T) {
	gone := httptest.NewServer(nil)
	gone.Close()
	host := strings.TrimPrefix(gone.URL, "http://")
	for what, to := range map[string]string{
		"nobody answers there": gone.URL + "/a/file?sp=r&sig=a-signature&jwt=a-token",
		"it is no address":     "http://[" + host + "/a/file?sp=r&sig=a-signature&jwt=a-token",
	} {
		page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", to)
			w.WriteHeader(http.StatusFound)
		}))
		t.Cleanup(page.Close)
		_, _, err := (&Data{Dir: t.TempDir(), From: page.URL}).Wants(t.Context(), []string{"npm"}, true)
		if err == nil {
			t.Fatalf("%s: it was fetched", what)
		}
		if said := err.Error(); strings.Contains(said, "sig") || strings.Contains(said, "a-token") || !strings.Contains(said, "127.0.0.1:") {
			t.Errorf("%s: it says %q", what, said)
		}
		if what == "nobody answers there" && (!strings.Contains(err.Error(), "osv.dev: "+host+": ") || !strings.Contains(err.Error(), "refused") || !errors.Is(err, syscall.ECONNREFUSED)) {
			t.Errorf("it does not say the host and the reason: %v", err)
		}
	}
}

func TestABrokenCopyIsNone(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<html>sign in</html>")) }))
	defer server.Close()
	d := &Data{Dir: t.TempDir(), From: server.URL}
	if _, none, err := d.Wants(t.Context(), []string{"npm"}, false); len(none) != 1 || err == nil {
		t.Errorf("it counts as a copy: %q %v", none, err)
	}
	if left, _ := os.ReadDir(d.folder("npm")); len(left) > 0 {
		t.Errorf("it left %v", left)
	}
}
