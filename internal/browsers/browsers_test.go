package browsers_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/browsers/browserstest"
)

// A browser comes in the version that the project names, lies where the tests look, and is fetched once for all who ask.
func TestABrowserIsFetchedOnce(t *testing.T) {
	s := browserstest.New(t)
	k, by := s.Kept(t.TempDir()), s.By()
	if _, here := k.Folder(by, "1.62.1", "amd64"); here {
		t.Error("it is there before it was fetched")
	}
	all := make(chan error, 5)
	for range cap(all) {
		go func() { _, err := k.Get(t.Context(), by, "1.62.1", "amd64"); all <- err }()
	}
	for range cap(all) {
		if err := <-all; err != nil {
			t.Fatal(err)
		}
	}
	folder, here := k.Folder(by, "1.62.1", "amd64")
	if !here || s.Asked.Load() != browserstest.Asks {
		t.Errorf("here %v, asked %d times", here, s.Asked.Load())
	}
	found := glob(t, filepath.Join(folder, "*", "*-linux", "program"))
	for _, at := range found {
		if is, err := os.Stat(at); err != nil || is.Mode().Perm() != 0o555 {
			t.Errorf("%s: %v %v", at, is.Mode(), err)
		}
	}
	if marks := glob(t, filepath.Join(folder, "*", "INSTALLATION_COMPLETE")); len(found) != 3 || len(marks) != 3 || !slices.Contains(found, filepath.Join(folder, browserstest.Program)) {
		t.Errorf("the programs %q, and %d marks", found, len(marks))
	}

	// What nobody has wanted for long goes when another one comes.
	old := time.Now().Add(-31 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(folder, "INSTALLATION_COMPLETE"), old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Get(t.Context(), by, "1.62.2", "amd64"); err != nil {
		t.Fatal(err)
	}
	if _, here := k.Folder(by, "1.62.1", "amd64"); here {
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

// Each tool has folders of its own, and a connector of somebody else never gets those of another one with the same ID.
func TestTheFolderOfATool(t *testing.T) {
	k := &browsers.Kept{Dir: "/state/browsers"}
	for want, by := range map[string]browsers.By{
		"/state/browsers/heron-1.62.1-arm64":          {ID: "heron"},
		"/state/browsers/heron.0123abcd-1.62.1-arm64": {ID: "heron", Mark: "0123abcd"},
	} {
		if got, here := k.Folder(by, "1.62.1", "arm64"); got != want || here {
			t.Errorf("%+v: %q %v", by, got, here)
		}
	}
}

// A quick look into the folder of an agent finds the one of the project, and hangs on nothing.
func TestNear(t *testing.T) {
	known := browserstest.Known("https://files.example.com/")
	for name, c := range map[string]struct{ at, want string }{
		"at the top": {browserstest.LockFile, "1.62.1"}, "in a folder": {"page/" + browserstest.LockFile, "1.62.1"}, "another file": {"heron.json", ""},
	} {
		dir := t.TempDir()
		if err := errors.Join(os.MkdirAll(filepath.Dir(filepath.Join(dir, c.at)), 0o755), os.WriteFile(filepath.Join(dir, c.at), []byte(browserstest.Lock("1.62.1")), 0o600), syscall.Mkfifo(filepath.Join(dir, "nest.yaml"), 0o600)); err != nil {
			t.Fatal(err)
		}
		if got := known.Near(dir); got != c.want {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := known.Near(filepath.Join(t.TempDir(), "none")); got != "" {
		t.Errorf("no folder: %q", got)
	}
	for text, want := range map[string]string{browserstest.Lock("1.62.1-beta.2"): "1.62.1-beta.2", browserstest.Lock("../../x"): "", browserstest.Lock("-rf"): "", "heron\n": "", browserstest.Lock(strings.Repeat("1", 41)): ""} {
		if got := known.Wanted("a/b/"+browserstest.LockFile, []byte(text)); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// The tool that was chosen has the browsers. Where it has none for a project, somebody hears why, and a project that drives no browser hears
// nothing at all.
func TestWhoHasTheBrowser(t *testing.T) {
	heron := browsers.By{ID: "heron", Name: "Heron", Known: browserstest.Known("https://files.example.com/")}
	crane := browsers.By{ID: "crane", Name: "Crane", Known: browsers.Known{Has: "Merlin", Version: []browsers.Names{{Files: []string{"crane.lock"}, Words: "^(.+)$"}}}}
	for name, c := range map[string]struct {
		choice browsers.Choice
		names  string // of whom the project has a file
		want   string
	}{
		"the chosen one":                       {browsers.Choice{By: heron, Others: []browsers.By{crane}}, "Heron", "Heron 1.2 "},
		"another one is chosen":                {browsers.Choice{By: crane, Others: []browsers.By{heron}}, "Heron", "Heron 1.2 Crane was chosen for the browsers, and the project needs one of Heron"},
		"it is switched off":                   {browsers.Choice{Why: "it is switched off", Others: []browsers.By{crane, heron}}, "Heron", "Heron 1.2 it is switched off"},
		"it is off, and nobody wants one":      {browsers.Choice{Why: "it is switched off", Others: []browsers.By{crane, heron}}, "", "  "},
		"it is there, and nobody wants one":    {browsers.Choice{By: heron}, "", "  "},
		"nothing is set up, and nobody can it": {browsers.Choice{Why: "nothing is set up for it"}, "Heron", "  "},
	} {
		by, version, why := c.choice.Wants(func(k browsers.Known) string {
			if c.names == "Heron" && k.Has == heron.Has {
				return "1.2"
			}
			return ""
		})
		if got := by.Name + " " + version + " " + why; got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if got := strings.Join(heron.Env("/b"), " "); got != "HERON_BROWSERS=/b HERON_FETCHES=no" {
		t.Errorf("the tests get %q", got)
	}
}

// What is not whole, not what was meant, or lies elsewhere is not taken, and nothing of it stays.
func TestWhatIsNotTaken(t *testing.T) {
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(browserstest.Zipped("kestrel-linux/program"))
	}))
	defer elsewhere.Close()
	isZip := func(r *http.Request) bool { return r.URL.Path == "/kestrel-77.zip" }
	gives := func(text []byte, most int, sum string) func(w http.ResponseWriter, r *http.Request) bool {
		return func(w http.ResponseWriter, r *http.Request) bool {
			if isZip(r) {
				if sum != "" {
					w.Header().Set("X-Store-Hash", "md5="+sum)
				}
				w.Header().Set("Content-Length", fmt.Sprint(len(text)))
				_, _ = w.Write(text[:most])
			}
			return isZip(r)
		}
	}
	right, other, outside := browserstest.Zipped("kestrel-linux/program"), browserstest.Zipped("kestrel-linux/other"), browserstest.Zipped("../../program")
	for name, c := range map[string]struct {
		plain bool // its files have sums then
		spoil func(w http.ResponseWriter, r *http.Request) bool
		says  string
	}{
		"half of it":                        {false, gives(right, len(right)/2, ""), "unexpected EOF"},
		"another file than its store says":  {false, gives(other, len(other), "AAAAAAAAAAAAAAAAAAAAAA=="), "its sum is another one than its server says"},
		"another file than its tool says":   {true, gives(other, len(other), ""), "its sum is another one than was said"},
		"with a file outside of its folder": {false, gives(outside, len(outside), ""), "outside of its folder"},
		"from somewhere else": {false, func(w http.ResponseWriter, r *http.Request) bool {
			if isZip(r) {
				http.Redirect(w, r, elsewhere.URL+"/kestrel-77.zip", http.StatusFound)
			}
			return isZip(r)
		}, "where nothing is fetched from"},
		"nothing": {false, func(w http.ResponseWriter, r *http.Request) bool {
			if isZip(r) {
				http.Error(w, "", http.StatusBadGateway)
			}
			return isZip(r)
		}, "502 Bad Gateway"},
	} {
		t.Run(name, func(t *testing.T) {
			s := browserstest.New(t)
			if c.plain {
				s = browserstest.Plain(t)
			}
			s.Spoil = c.spoil
			k := s.Kept(t.TempDir())
			_, err := k.Get(t.Context(), s.By(), "1.62.1", "amd64")
			if err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("%v", err)
			}
			if left := slices.Concat(glob(t, filepath.Join(k.Dir, "*")), glob(t, filepath.Join(k.Dir, ".fetching-*"))); len(left) != 0 {
				t.Errorf("it left %v", left)
			}
			// The next one does not ask at once again.
			before := s.Asked.Load()
			if _, err := k.Get(t.Context(), s.By(), "1.62.1", "amd64"); err == nil || s.Asked.Load() != before {
				t.Errorf("%v, asked %d times more", err, s.Asked.Load()-before)
			}
		})
	}
}

// Where the first address of a file does not answer, the next one is asked.
func TestTheSecondAddress(t *testing.T) {
	s := browserstest.New(t)
	s.From = []string{s.URL + "/none/"}
	if folder, err := s.Kept(t.TempDir()).Get(t.Context(), s.By(), "1.62.1", "amd64"); err != nil {
		t.Error(err)
	} else if _, err := os.Stat(filepath.Join(folder, browserstest.Program)); err != nil {
		t.Error(err)
	}
}

// says is a tool that names these files.
type says []browsers.File

func (s says) Files(context.Context, browsers.Reads, string, string) ([]browsers.File, error) {
	return s, nil
}

// A tool says which files they are, and decides nothing else: neither where else Agenity goes, nor where on the disk they come.
func TestWhatAToolCannotName(t *testing.T) {
	sum, at := strings.Repeat("0a", 32), "https://files.example.com/kestrel/1.zip"
	by := browsers.By{ID: "heron", Name: "Heron", Known: browserstest.Known("https://files.example.com/kestrel/")}
	by.From = append(by.From, "http://files.example.com/")
	for name, c := range map[string]struct {
		files []browsers.File
		want  string
	}{
		"right":                 {[]browsers.File{{Folder: "a", From: []string{at}}, {Folder: "b", From: []string{at, "http://files.example.com/1"}, SHA256: sum}}, ""},
		"no file":               {nil, "Heron names 0 files"},
		"too many":              {make([]browsers.File, 21), "Heron names 21 files"},
		"a folder above":        {[]browsers.File{{Folder: "..", From: []string{at}}}, "no name of a folder"},
		"a folder below":        {[]browsers.File{{Folder: "a/b", From: []string{at}}}, "no name of a folder"},
		"the mark":              {[]browsers.File{{Folder: "INSTALLATION_COMPLETE", From: []string{at}}}, "no name of a folder"},
		"twice":                 {[]browsers.File{{Folder: "a", From: []string{at}}, {Folder: "a", From: []string{at}}}, "twice"},
		"no address":            {[]browsers.File{{Folder: "a"}}, "where its a lies"},
		"somewhere else":        {[]browsers.File{{Folder: "a", From: []string{"https://files.example.com/other/1.zip"}}}, "does not name that place"},
		"somewhere else by ..":  {[]browsers.File{{Folder: "a", From: []string{"https://files.example.com/kestrel/../other/1.zip"}}}, "does not name that place"},
		"another server":        {[]browsers.File{{Folder: "a", From: []string{"https://files.example.com.other.example/kestrel/1.zip"}}}, "does not name that place"},
		"no https and no sum":   {[]browsers.File{{Folder: "a", From: []string{"http://files.example.com/1"}}}, "gives no sum"},
		"a sum that is none":    {[]browsers.File{{Folder: "a", From: []string{at}, SHA256: "0a"}}, "a sum for its a that is none"},
		"nobody says the files": {nil, "nobody says which files"},
	} {
		with, k := by, browsers.Kept{Dir: t.TempDir()}
		if with.Tool = says(c.files); name == "nobody says the files" {
			with.Tool = nil
		} else if err := with.Usable(c.files); (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if c.want == "" {
			continue
		}
		if _, err := k.Get(t.Context(), with, "1", "amd64"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: fetched with %v", name, err)
		}
	}
}

// Where the disk has no room, nothing is fetched and nothing is written. What nobody has wanted since yesterday goes before that.
func TestTheDiskHasNoRoom(t *testing.T) {
	s := browserstest.New(t)
	k, by := s.Kept(t.TempDir()), s.By()
	free := int64(1<<30) + 100
	k.Free = func(string) (int64, error) { return free, nil }
	var fetched atomic.Int64
	s.Spoil = func(_ http.ResponseWriter, r *http.Request) bool {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, ".zip") {
			fetched.Add(1)
		}
		return false
	}
	want := func(when, version string, room bool) {
		t.Helper()
		before := fetched.Load()
		_, err := k.Get(t.Context(), by, version, "amd64")
		no := (*browsers.NoRoom)(nil)
		if room != (err == nil) || !room && (!errors.As(err, &no) || !strings.Contains(err.Error(), "the disk has 1.0 GB free") || fetched.Load() != before) {
			t.Errorf("%s: %v, and %d were fetched", when, err, fetched.Load()-before)
		}
		if left := glob(t, filepath.Join(k.Dir, ".*")); len(left) != 0 {
			t.Errorf("%s: it left %v", when, left)
		}
	}
	want("too little", "1.62.1", false)
	free = 2 << 30
	want("enough", "1.62.2", true)
	old, _ := k.Folder(by, "1.62.2", "amd64")
	k.Free = func(string) (int64, error) {
		if _, err := os.Stat(old); err == nil {
			return 1<<30 + 100, nil
		}
		return 2 << 30, nil
	}
	want("the other one was wanted just now", "1.62.3", false)
	if _, here := k.Folder(by, "1.62.2", "amd64"); !here {
		t.Fatal("it took away what somebody works with")
	}
	yesterday := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(filepath.Join(old, "INSTALLATION_COMPLETE"), yesterday, yesterday); err != nil {
		t.Fatal(err)
	}
	want("nobody has wanted the other one since yesterday", "1.62.4", true)

	// The server says no size beforehand: then it is known once the file is here.
	s.Spoil = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == http.MethodHead {
			http.Error(w, "", http.StatusMethodNotAllowed)
		}
		return r.Method == http.MethodHead
	}
	k.Free = func(string) (int64, error) { return 1<<30 + 10, nil }
	if _, err := k.Get(t.Context(), by, "1.62.5", "amd64"); !errors.As(err, new(*browsers.NoRoom)) {
		t.Errorf("no size beforehand: %v", err)
	}
	if left := glob(t, filepath.Join(k.Dir, "[.]*")); len(left) != 0 {
		t.Errorf("it left %v", left)
	}

	// Two at once: there is room for one of them.
	k.Free = func(string) (int64, error) { return 0, nil }
	no := (*browsers.NoRoom)(nil)
	s.Spoil = nil
	if _, err := k.Get(t.Context(), by, "1.62.7", "amd64"); !errors.As(err, &no) || no.Needs == 0 {
		t.Fatal(err)
	}
	room := 1<<30 + no.Needs*3/2
	k.Free = func(string) (int64, error) { return room, nil }
	begun, goes, first := make(chan struct{}, 9), make(chan struct{}), make(chan error, 1)
	s.Spoil = func(_ http.ResponseWriter, r *http.Request) bool {
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "films") {
			begun <- struct{}{}
			<-goes
		}
		return false
	}
	go func() { _, err := k.Get(t.Context(), by, "1.62.8", "amd64"); first <- err }()
	select {
	case <-begun:
	case err := <-first:
		t.Fatalf("the first at once did not begin: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := k.Get(ctx, by, "1.62.9", "amd64")
	close(goes)
	if !errors.As(err, &no) {
		t.Errorf("the second at once: %v", err)
	}
	if err := <-first; err != nil {
		t.Errorf("the first at once: %v", err)
	}
	if _, err := k.Get(t.Context(), by, "1.62.10", "amd64"); err != nil {
		t.Errorf("the first is over: %v", err)
	}

	// What somebody left who was ended in the middle goes with the next one.
	k.Free = nil
	s.Spoil = nil
	half := filepath.Join(k.Dir, ".fetching-1")
	if err := errors.Join(os.Mkdir(half, 0o755), os.Chtimes(half, yesterday, yesterday)); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Get(t.Context(), by, "1.62.6", "amd64"); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(half); err == nil {
		t.Error("the half one is still there")
	}
}

// Who waits no longer goes, and it is fetched to its end for the next one.
func TestNobodyWaitsForEver(t *testing.T) {
	s := browserstest.New(t)
	goes := make(chan struct{})
	s.Spoil = func(_ http.ResponseWriter, r *http.Request) bool {
		if strings.Contains(r.URL.Path, "films") {
			<-goes
		}
		return false
	}
	k, by := s.Kept(t.TempDir()), s.By()
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := k.Get(ctx, by, "1.62.1", "amd64"); err == nil || err.Error() != "it is still being fetched" {
		t.Errorf("%v", err)
	}
	close(goes)
	if _, err := k.Get(t.Context(), by, "1.62.1", "amd64"); err != nil {
		t.Error(err)
	}
	if n := s.Asked.Load(); n != browserstest.Asks {
		t.Errorf("asked %d times", n)
	}
	for _, bad := range []string{"", "../../etc", "1.62.1/../x", "-rf", "1 2"} {
		if _, err := k.Get(t.Context(), by, bad, "amd64"); err == nil {
			t.Errorf("%q is a version", bad)
		}
	}
	if _, err := k.Get(t.Context(), by, "1.62.1", "riscv64"); err == nil {
		t.Error("there is one for each processor")
	}
}
