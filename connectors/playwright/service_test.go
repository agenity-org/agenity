package playwright

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/agenity-org/agenity/internal/browsers"
)

// said is what connector.yaml says, as Agenity has it.
func said(t *testing.T) browsers.By {
	t.Helper()
	var is struct {
		ID, Name string
		Gives    []browsers.Known
	}
	if err := yaml.Unmarshal(file, &is); err != nil || len(is.Gives) != 1 {
		t.Fatalf("%v, %d", err, len(is.Gives))
	}
	return browsers.By{ID: is.ID, Name: is.Name, Known: is.Gives[0], Tool: usual}
}

// How a lock file names it, of each program that writes one.
func TestTheVersionOfALockFile(t *testing.T) {
	npm := func(at string) string {
		return `{"lockfileVersion":3,"packages":{"":{"name":"a"},"` + at + `":{"version":"1.62.1"},"node_modules/playwright-core-extra":{"version":"9.9.9"}}}`
	}
	by := said(t)
	for _, c := range []struct{ name, text, want string }{
		{"package-lock.json", npm("node_modules/playwright-core"), "1.62.1"},
		{"page/package-lock.json", npm("node_modules/playwright/node_modules/playwright-core"), "1.62.1"},
		{"npm-shrinkwrap.json", npm("node_modules/playwright-core"), "1.62.1"},
		{"package-lock.json", npm("node_modules/puppeteer-core"), ""},
		{"package-lock.json", strings.Replace(npm("node_modules/playwright-core"), "1.62.1", "../../x", 1), ""},
		{"package-lock.json", "{ playwright-core\"", ""},
		{"pnpm-lock.yaml", "packages:\n  playwright-core@1.62.1:\n    resolution: {}\n", "1.62.1"},
		{"yarn.lock", "playwright-core@1.62.1:\n  version \"1.62.1\"\n", "1.62.1"},
		{"yarn.lock", "\"playwright-core@npm:1.62.1\":\n  version: 1.62.1\n", "1.62.1"},
		{"bun.lock", `"playwright-core": ["playwright-core@1.62.1", "", {}, "sha512-"],`, "1.62.1"},
		{"yarn.lock", "not-playwright-core-at-all@1.62.1:\n", ""},
	} {
		if got := by.Wanted(c.name, []byte(c.text)); got != c.want {
			t.Errorf("%s %q: %q", c.name, c.text, got)
		}
	}
}

// What was fetched before this was a connector stays where it is, and is fetched no second time.
func TestTheFolderIsThatOfBefore(t *testing.T) {
	by, k := said(t), &browsers.Kept{Dir: "/state/browsers"}
	if got, _ := k.Folder(by, "1.62.1", "amd64"); got != "/state/browsers/playwright-1.62.1-amd64" {
		t.Errorf("it is %q", got)
	}
	if got := strings.Join(by.Env("/b"), " "); got != "PLAYWRIGHT_BROWSERS_PATH=/b PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1" {
		t.Errorf("the tests get %q", got)
	}
	if got := by.Called("1.62.1"); got != "Chromium for Playwright 1.62.1" {
		t.Errorf("people read %q", got)
	}
}

// What Playwright writes when it misses something.
func TestWhatPlaywrightWrites(t *testing.T) {
	by := said(t)
	for text, want := range map[string]string{
		"browserType.launch: Executable doesn't exist at /x/chromium-77/chrome-linux64/chrome":      "browser",
		"Please run the following command:\n    npx playwright install":                             "browser",
		"browserType.launch: Executable doesn't exist at /home/x/ms-playwright/firefox-5/firefox/f": "browser Firefox",
		"browserType.launch: Executable doesn't exist at /home/x/ms-playwright/webkit-2200/pw.sh":   "browser WebKit",
		"Host system is missing dependencies to run browsers.":                                      "libraries",
		"Looks like you launched a headed browser without having a XServer running.":                "display",
		"Error: expect(received).toBe(expected)":                                                    "",
	} {
		var all []string
		for _, one := range []struct {
			name  string
			words browsers.Words
		}{{"browser", by.Lacks.Browser}, {"libraries", by.Lacks.Libraries}, {"display", by.Lacks.Display}, {"Firefox", by.Others["Firefox"]}, {"WebKit", by.Others["WebKit"]}} {
			if one.words.In(text) {
				all = append(all, one.name)
			}
		}
		if got := strings.Join(all, " "); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// program is what stands in the program of Playwright about addresses, and older how it stood in earlier versions.
const program = `
  "chromium": {
    "<unknown>": void 0,
    "ubuntu22.04-x64": cftUrl("linux64/chrome-linux64.zip"),
    "ubuntu22.04-arm64": cftUrl("linux-arm64/chrome-linux-arm64.zip"),
  },
  "chromium-headless-shell": {
    "ubuntu22.04-x64": cftUrl("linux64/chrome-headless-shell-linux64.zip"),
    "ubuntu22.04-arm64": cftUrl("linux-arm64/chrome-headless-shell-linux-arm64.zip"),
  },
  "chromium-tip-of-tree": {
    "ubuntu22.04-x64": "builds/chromium-tip-of-tree/%s/chromium-tip-of-tree-linux.zip",
  },
  "firefox": { "ubuntu22.04-x64": "builds/firefox/%s/firefox-ubuntu-22.04.zip" },
  "ffmpeg": {
    "ubuntu22.04-x64": "builds/ffmpeg/%s/ffmpeg-linux.zip",
    "ubuntu22.04-arm64": "builds/ffmpeg/%s/ffmpeg-linux-arm64.zip",
  },
`

const older = `'chromium': { 'ubuntu22.04-x64': 'builds/chromium/%s/chromium-linux.zip', 'ubuntu22.04-arm64': 'builds/chromium/%s/chromium-linux-arm64.zip' },
'chromium-headless-shell': { 'ubuntu22.04-x64': 'builds/chromium/%s/chromium-headless-shell-linux.zip', 'ubuntu22.04-arm64': 'builds/chromium/%s/chromium-headless-shell-linux-arm64.zip' },
'chromium-tip-of-tree': { 'ubuntu22.04-x64': 'builds/chromium-tip-of-tree/%s/chromium-tip-of-tree-linux.zip' },
'ffmpeg': { 'ubuntu22.04-x64': 'builds/ffmpeg/%s/ffmpeg-linux.zip', 'ubuntu22.04-arm64': 'builds/ffmpeg/%s/ffmpeg-linux-arm64.zip' },`

// packed is the package of Playwright, with a program.
func packed(js string) []byte {
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	files := tar.NewWriter(z)
	for _, file := range [][2]string{
		{"package/browsers.json", `{"browsers":[{"name":"chromium","revision":"77","browserVersion":"150.0.1.2"},{"name":"chromium-headless-shell","revision":"77","browserVersion":"150.0.1.2"},` +
			`{"name":"firefox","revision":"5","browserVersion":"1"},{"name":"ffmpeg","revision":"9","revisionOverrides":{"mac12":"1"}}]}`},
		{"package/lib/registry.js", js},
	} {
		name, text := file[0], file[1]
		_ = files.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(text))})
		_, _ = files.Write([]byte(text))
	}
	_, _ = files.Close(), z.Close()
	return out.Bytes()
}

// registry stands in for that of npm: it has Playwright in each version with this program, and its sum is that of another one.
func registry(js, summed string) browsers.Reads {
	return func(_ context.Context, address string) ([]byte, error) {
		name, is := strings.CutPrefix(address, "https://registry.npmjs.org/playwright-core/")
		switch {
		case !is:
			return nil, errors.New("somebody asks for " + address)
		case strings.HasPrefix(name, "-/playwright-core-") && filepath.Ext(name) == ".tgz":
			return packed(js), nil
		}
		sum := sha512.Sum512(packed(summed))
		return json.Marshal(map[string]any{"version": name, "dist": map[string]string{"integrity": "sha512-" + base64.StdEncoding.EncodeToString(sum[:])}})
	}
}

// The files are those that Playwright would fetch itself, in the folders where it looks for them, and each lies below an address of the
// connector.
func TestTheFilesOfAVersion(t *testing.T) {
	const google, builds = "https://storage.googleapis.com/chrome-for-testing-public/150.0.1.2/", "https://playwright.download.prss.microsoft.com/dbazure/download/playwright/builds/"
	by := said(t)
	for name, c := range map[string]struct{ js, processor, want string }{
		"now, amd64":   {program, "amd64", "chromium-77 " + google + "linux64/chrome-linux64.zip chromium_headless_shell-77 " + google + "linux64/chrome-headless-shell-linux64.zip ffmpeg-9 " + builds + "ffmpeg/9/ffmpeg-linux.zip"},
		"now, arm64":   {program, "arm64", "chromium-77 " + google + "linux-arm64/chrome-linux-arm64.zip chromium_headless_shell-77 " + google + "linux-arm64/chrome-headless-shell-linux-arm64.zip ffmpeg-9 " + builds + "ffmpeg/9/ffmpeg-linux-arm64.zip"},
		"older, amd64": {older, "amd64", "chromium-77 " + builds + "chromium/77/chromium-linux.zip chromium_headless_shell-77 " + builds + "chromium/77/chromium-headless-shell-linux.zip ffmpeg-9 " + builds + "ffmpeg/9/ffmpeg-linux.zip"},
		"older, arm64": {older, "arm64", "chromium-77 " + builds + "chromium/77/chromium-linux-arm64.zip chromium_headless_shell-77 " + builds + "chromium/77/chromium-headless-shell-linux-arm64.zip ffmpeg-9 " + builds + "ffmpeg/9/ffmpeg-linux-arm64.zip"},
	} {
		all, err := by.Tool.Files(t.Context(), registry(c.js, c.js), "1.62.1", c.processor)
		if err == nil {
			err = by.Usable(all)
		}
		var got []string
		for _, one := range all {
			if len(one.From) != 2 || !strings.HasPrefix(one.From[1], "https://cdn.playwright.dev/") {
				t.Errorf("%s: %q", name, one.From)
			}
			got = append(got, one.Folder, one.From[0])
		}
		if err != nil || strings.Join(got, " ") != c.want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestWhatIsNoPlaywright(t *testing.T) {
	by := said(t)
	for name, c := range map[string]struct {
		reads                    browsers.Reads
		version, processor, says string
	}{
		"another package than the registry says": {registry(program+" // and more", program), "1.62.1", "amd64", "its sum is another one"},
		"a way to write it that nobody knows":    {registry("nothing", "nothing"), "1.62.1", "amd64", "does not say in a way that Agenity knows where its chromium lies"},
		"no version":                             {registry(program, program), "latest", "amd64", "is no version of Playwright"},
		"half a version":                         {registry(program, program), "1", "amd64", "is no version of Playwright"},
		"another processor":                      {registry(program, program), "1.62.1", "riscv64", "no Chromium for the processor"},
		"no sum":                                 {func(context.Context, string) ([]byte, error) { return []byte("{}"), nil }, "1.62.1", "amd64", "gives no sum"},
		"nobody answers":                         {func(context.Context, string) ([]byte, error) { return nil, fmt.Errorf("no answer") }, "1.62.1", "amd64", "no answer"},
	} {
		if all, err := by.Tool.Files(t.Context(), c.reads, c.version, c.processor); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v %v", name, all, err)
		}
	}
}
