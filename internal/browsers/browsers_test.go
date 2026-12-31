package browsers_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/browsers/browserstest"
)

// How a lock file names it, of each program that writes one.
func TestWanted(t *testing.T) {
	npm := func(at string) string {
		return `{"lockfileVersion":3,"packages":{"":{"name":"a"},"` + at + `":{"version":"1.62.1"},"node_modules/playwright-core-extra":{"version":"9.9.9"}}}`
	}
	for _, c := range []struct{ name, text, want string }{
		{"package-lock.json", npm("node_modules/playwright-core"), "1.62.1"},
		{"page/package-lock.json", npm("node_modules/playwright/node_modules/playwright-core"), "1.62.1"},
		{"package-lock.json", npm("node_modules/puppeteer-core"), ""},
		{"package-lock.json", strings.Replace(npm("node_modules/playwright-core"), "1.62.1", "../../x", 1), ""},
		{"package-lock.json", "{ playwright-core\"", ""},
		{"pnpm-lock.yaml", "packages:\n  playwright-core@1.62.1:\n    resolution: {}\n", "1.62.1"},
		{"yarn.lock", "playwright-core@1.62.1:\n  version \"1.62.1\"\n", "1.62.1"},
		{"yarn.lock", "\"playwright-core@npm:1.62.1\":\n  version: 1.62.1\n", "1.62.1"},
		{"bun.lock", `"playwright-core": ["playwright-core@1.62.1", "", {}, "sha512-"],`, "1.62.1"},
		{"yarn.lock", "not-playwright-core-at-all@1.62.1:\n", ""},
	} {
		if got := browsers.Wanted(c.name, []byte(c.text)); got != c.want {
			t.Errorf("%s %q: %q", c.name, c.text, got)
		}
	}
}

func kept(t *testing.T, s *browserstest.Store) *browsers.Kept {
	return &browsers.Kept{Dir: t.TempDir(), From: s.Sources()}
}

// The browser comes in the version that Playwright of the lock file names, lies where that one looks, and is fetched
// once for all who ask.
func TestChromiumOfPlaywright(t *testing.T) {
	s := browserstest.New(t)
	k := kept(t, s)
	if _, here := k.Folder("1.62.1", "amd64"); here {
		t.Error("it is there before it was fetched")
	}
	all := make(chan error, 5)
	for range cap(all) {
		go func() { _, err := k.Playwright(t.Context(), "1.62.1", "amd64"); all <- err }()
	}
	for range cap(all) {
		if err := <-all; err != nil {
			t.Fatal(err)
		}
	}
	folder, here := k.Folder("1.62.1", "amd64")
	if !here || s.Asked.Load() != 5 {
		t.Errorf("here %v, asked %d times", here, s.Asked.Load())
	}
	found := 0
	for _, pattern := range []string{"chromium-77/chrome-linux*/program", "chromium_headless_shell-77/chrome-headless-shell-linux*/program", "ffmpeg-9/ffmpeg-linux*/program"} {
		for _, at := range glob(t, filepath.Join(folder, pattern)) {
			if is, err := os.Stat(at); err != nil || is.Mode().Perm() != 0o555 {
				t.Errorf("%s: %v %v", at, is.Mode(), err)
			}
			found++
		}
	}
	if marks := glob(t, filepath.Join(folder, "*", "INSTALLATION_COMPLETE")); found != 3 || len(marks) != 3 {
		t.Errorf("%d programs, %d marks", found, len(marks))
	}

	// What nobody has wanted for long goes when another one comes.
	old := time.Now().Add(-31 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(folder, "INSTALLATION_COMPLETE"), old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Playwright(t.Context(), "1.62.2", "amd64"); err != nil {
		t.Fatal(err)
	}
	if _, here := k.Folder("1.62.1", "amd64"); here {
		t.Error("what nobody wants stays for ever")
	}
}

func glob(t *testing.T, pattern string) []string {
	t.Helper()
	all, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// How the addresses stood in older versions.
func TestAddressesOfOlderVersions(t *testing.T) {
	s := browserstest.New(t)
	s.JS = `'chromium': { 'ubuntu22.04-x64': 'builds/chromium/%s/chromium-linux.zip', 'ubuntu22.04-arm64': 'builds/chromium/%s/chromium-linux-arm64.zip' },
'chromium-headless-shell': { 'ubuntu22.04-x64': 'builds/chromium/%s/chromium-headless-shell-linux.zip', 'ubuntu22.04-arm64': 'builds/chromium/%s/chromium-headless-shell-linux-arm64.zip' },
'chromium-tip-of-tree': { 'ubuntu22.04-x64': 'builds/chromium-tip-of-tree/%s/chromium-tip-of-tree-linux.zip' },
'ffmpeg': { 'ubuntu22.04-x64': 'builds/ffmpeg/%s/ffmpeg-linux.zip', 'ubuntu22.04-arm64': 'builds/ffmpeg/%s/ffmpeg-linux-arm64.zip' },`
	for place, want := range map[string]string{
		"ubuntu22.04-x64":   "[{chromium-77 [builds builds/chromium/77/chromium-linux.zip]} {chromium_headless_shell-77 [builds builds/chromium/77/chromium-headless-shell-linux.zip]} {ffmpeg-9 [builds builds/ffmpeg/9/ffmpeg-linux.zip]}]",
		"ubuntu22.04-arm64": "[{chromium-77 [builds builds/chromium/77/chromium-linux-arm64.zip]} {chromium_headless_shell-77 [builds builds/chromium/77/chromium-headless-shell-linux-arm64.zip]} {ffmpeg-9 [builds builds/ffmpeg/9/ffmpeg-linux-arm64.zip]}]",
	} {
		if all, err := browsers.PartsOf(browserstest.Packed(s.JS), place); err != nil || fmt.Sprint(all) != want {
			t.Errorf("%s: %v %v", place, all, err)
		}
	}
	if _, err := kept(t, s).Playwright(t.Context(), "1.50.1", "amd64"); err != nil {
		t.Error(err)
	}
}

// What is not whole, not what was meant, or lies elsewhere is not taken, and nothing of it stays.
func TestWhatIsNotTaken(t *testing.T) {
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(browserstest.Zipped("chrome-linux64/program"))
	}))
	defer elsewhere.Close()
	isZip := func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/chrome-linux") }
	for name, c := range map[string]struct {
		spoil func(w http.ResponseWriter, r *http.Request) bool
		says  string
	}{
		"another package than the registry says": {func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, ".tgz") {
				_, _ = w.Write(browserstest.Packed(browserstest.Program + " // and more"))
				return true
			}
			return false
		}, "its sum is another one"},
		"half of it": {func(w http.ResponseWriter, r *http.Request) bool {
			if isZip(r) {
				text := browserstest.Zipped("chrome-linux64/program")
				w.Header().Set("Content-Length", fmt.Sprint(len(text)))
				_, _ = w.Write(text[:len(text)/2])
				return true
			}
			return false
		}, "unexpected EOF"},
		"another file than its store says": {func(w http.ResponseWriter, r *http.Request) bool {
			if isZip(r) {
				text := browserstest.Zipped("chrome-linux64/other")
				w.Header().Set("X-Goog-Hash", "md5=AAAAAAAAAAAAAAAAAAAAAA==")
				w.Header().Set("Content-Length", fmt.Sprint(len(text)))
				_, _ = w.Write(text)
				return true
			}
			return false
		}, "its sum is another one than its server says"},
		"from somewhere else": {func(w http.ResponseWriter, r *http.Request) bool {
			if isZip(r) {
				http.Redirect(w, r, elsewhere.URL+"/chrome-linux64.zip", http.StatusFound)
				return true
			}
			return false
		}, "where nothing is fetched from"},
		"with a file outside of its folder": {func(w http.ResponseWriter, r *http.Request) bool {
			if isZip(r) {
				text := browserstest.Zipped("../../program")
				w.Header().Set("Content-Length", fmt.Sprint(len(text)))
				_, _ = w.Write(text)
				return true
			}
			return false
		}, "outside of its folder"},
		"nothing": {func(w http.ResponseWriter, r *http.Request) bool {
			if isZip(r) {
				http.Error(w, "", http.StatusBadGateway)
			}
			return isZip(r)
		}, "502 Bad Gateway"},
	} {
		t.Run(name, func(t *testing.T) {
			s := browserstest.New(t)
			s.Spoil = c.spoil
			k := kept(t, s)
			_, err := k.Playwright(t.Context(), "1.62.1", "amd64")
			if err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("%v", err)
			}
			if left := glob(t, filepath.Join(k.Dir, "*")); len(left) != 0 {
				t.Errorf("it left %v", left)
			}
			if left := glob(t, filepath.Join(k.Dir, ".fetching-*")); len(left) != 0 {
				t.Errorf("it left %v", left)
			}
			// The next one does not ask at once again.
			before := s.Asked.Load()
			if _, err := k.Playwright(t.Context(), "1.62.1", "amd64"); err == nil || s.Asked.Load() != before {
				t.Errorf("%v, asked %d times more", err, s.Asked.Load()-before)
			}
		})
	}
}

// Who waits no longer goes, and it is fetched to its end for the next one.
func TestNobodyWaitsForEver(t *testing.T) {
	s := browserstest.New(t)
	goes := make(chan struct{})
	s.Spoil = func(_ http.ResponseWriter, r *http.Request) bool {
		if strings.Contains(r.URL.Path, "ffmpeg") {
			<-goes
		}
		return false
	}
	k := kept(t, s)
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := k.Playwright(ctx, "1.62.1", "amd64"); err == nil || err.Error() != "it is still being fetched" {
		t.Errorf("%v", err)
	}
	close(goes)
	if _, err := k.Playwright(t.Context(), "1.62.1", "amd64"); err != nil {
		t.Error(err)
	}
	if n := s.Asked.Load(); n != 5 {
		t.Errorf("asked %d times", n)
	}
	for _, bad := range []string{"", "1", "../../etc", "1.62.1/../x", "latest"} {
		if _, err := k.Playwright(t.Context(), bad, "amd64"); err == nil {
			t.Errorf("%q is a version", bad)
		}
	}
}
