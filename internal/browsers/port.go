package browsers

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/agenity-org/agenity/internal/builtin"
)

// Tool has the browsers that the tests of projects drive (docs/adr/0104). It only says which files they are: Agenity fetches and keeps them,
// takes them away again, and lays them into the box of a round, whoever the tool is.
type Tool interface {
	// Files are the parts of its browser in a version, for a Linux with such a processor (amd64 or arm64).
	Files(ctx context.Context, reads Reads, version, processor string) ([]File, error)
}

// Reads gets a text or a package of at most 64 MB, for a tool that has to look there which files they are. Only the addresses that its
// connector names are open to it.
type Reads func(ctx context.Context, address string) ([]byte, error)

// File is a part of a browser, packed as a zip.
type File struct {
	Folder string   `json:"folder"`           // into which it is unpacked, as the tests look for it
	From   []string `json:"from"`             // the same file at several addresses
	SHA256 string   `json:"sha256,omitempty"` // "" where nobody knows it, and then each address begins with https
}

// Built are the tools that are part of Agenity.
var Built builtin.Tools[Tool]

// Known is what the connector of a tool says about it.
type Known struct {
	Has string `yaml:"has" json:"has"` // the browser that it brings, such as Chromium
	// Version is where a project says which one it needs.
	Version []Names `yaml:"version" json:"version"`
	// From is where its files lie. Nothing is fetched from anywhere else, also when one of these addresses sends on to another.
	From []string `yaml:"from" json:"from"`
	// Sets are the variables that the tests get. {folder} is where the browser lies.
	Sets map[string]string `yaml:"sets" json:"sets,omitempty"`
	// Lacks are the words by which tests say what they miss.
	Lacks Lacks `yaml:"lacks" json:"lacks"`
	// Others are browsers that tests can want and that it does not bring, each with the words by which they say so.
	Others map[string]Words `yaml:"others" json:"others,omitempty"`
	// Libraries is the command that installs the libraries of the system that its browser needs.
	Libraries string `yaml:"libraries" json:"libraries,omitempty"`
}

// Names are files that name the version, and how they do it.
type Names struct {
	Files []string `yaml:"files" json:"files"` // without a folder: they can lie in each
	Words Words    `yaml:"words" json:"words"` // the version is its one group
}

// Lacks are words of tests, beside those that every browser on Linux has.
type Lacks struct {
	Browser   Words `yaml:"browser" json:"browser,omitempty"`
	Libraries Words `yaml:"libraries" json:"libraries,omitempty"`
	Display   Words `yaml:"display" json:"display,omitempty"`
}

// Words is a regular expression of Go. It takes a time that grows with the text alone, whoever wrote it.
type Words string

func (w Words) In(text string) bool {
	is, err := regexp.Compile(string(w))
	return err == nil && w != "" && is.MatchString(text)
}

// By is who has the browsers.
type By struct {
	ID   string `json:"id"`   // of its connector
	Name string `json:"name"` // that a person reads
	// Mark is another one for each connector with this ID, "" for one that comes with Agenity.
	Mark  string `json:"mark,omitempty"`
	Known `json:"known"`
	Tool  Tool `json:"-"`
}

// Called is its browser in a version, as people and agents read it.
func (b By) Called(version string) string { return b.Has + " for " + b.Name + " " + version }

// Env are the variables for tests whose browser lies in this folder.
func (b By) Env(folder string) (env []string) {
	for name, is := range b.Sets {
		env = append(env, name+"="+strings.ReplaceAll(is, "{folder}", folder))
	}
	slices.Sort(env)
	return env
}

// Choice is who has the browsers for the tests of a project.
type Choice struct {
	By By `json:"by"`
	// Why says why nobody has them, as the end of a sentence. It is empty when By does.
	Why string `json:"why,omitempty"`
	// Others could have them too. The tests of a project can be made for one of these.
	Others []By `json:"others,omitempty"`
}

// Wants is the tool for which the tests of a project are made, and the version that it names. why says why nobody has its browser here, as
// the end of a sentence. names looks into the files of the project.
func (c Choice) Wants(names func(Known) string) (by By, version, why string) {
	if c.Why == "" {
		if version = names(c.By.Known); version != "" {
			return c.By, version, ""
		}
	}
	for _, by := range c.Others {
		if version = names(by.Known); version != "" {
			if c.Why == "" {
				return by, version, c.By.Name + " was chosen for the browsers, and the project needs one of " + by.Name
			}
			return by, version, c.Why
		}
	}
	return By{}, "", ""
}

// ─── which version ───────────────────────────────────────────────

var aVersion = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]{0,39}$`)

// Patterns are the files that name the version, as patterns for git.
func (k Known) Patterns() (all []string) {
	for _, one := range k.Version {
		for _, name := range one.Files {
			all = append(all, ":(glob)**/"+name)
		}
	}
	return all
}

// Wanted is the version that a file of a project names, "" for none.
func (k Known) Wanted(name string, text []byte) string {
	for _, one := range k.Version {
		if !slices.Contains(one.Files, path.Base(name)) {
			continue
		}
		words, err := regexp.Compile(string(one.Words))
		if err != nil {
			continue
		}
		if is := words.FindSubmatch(text); len(is) == 2 && aVersion.Match(is[1]) {
			return string(is[1])
		}
	}
	return ""
}

// Near is the version that such a file at the top of a folder names, or one in a folder right below it, "" for none. It
// is for a quick look into what somebody else writes, and runs nothing there.
func (k Known) Near(folder string) string {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return ""
	}
	defer root.Close()
	folders := []string{"."}
	all, _ := fs.ReadDir(root.FS(), ".")
	for _, one := range all {
		if one.IsDir() && one.Name() != "node_modules" {
			folders = append(folders, one.Name())
		}
	}
	for _, folder := range folders {
		for _, pattern := range k.Patterns() {
			name := path.Join(folder, path.Base(pattern))
			file, err := root.OpenFile(name, os.O_RDONLY|unix.O_NONBLOCK, 0) // a pipe that has this name holds up nobody
			if err != nil {
				continue
			}
			var text []byte
			if is, err := file.Stat(); err == nil && is.Mode().IsRegular() {
				text, _ = io.ReadAll(io.LimitReader(file, mostPackage))
			}
			_ = file.Close()
			if version := k.Wanted(name, text); version != "" {
				return version
			}
		}
	}
	return ""
}
