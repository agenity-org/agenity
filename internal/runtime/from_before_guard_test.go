package runtime

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// gitsOfAgenity are all places where Agenity starts git, with how many there are in the file and why a setting that somebody has written
// starts no program there. Who adds one says here which folder it works in. In a folder that an agent could write, it goes through
// gitOfAnAgent first, as inItsPlace does, or it runs in the container of that agent.
var gitsOfAgenity = map[string]struct {
	n   int
	why string
}{
	"internal/apart/git.go":                 {1, "it only answers: it reads a text that it is given, in no repository, and it says where the git folder lies that is a plain one and has its settings from there"},
	"internal/runtime/git.go":               {1, "it reads a text that it is given, in no repository"},
	"internal/runtime/git_identity.go":      {3, "it only reads a value, two of them of the person and one of a text that it is given"},
	"internal/runtime/git_clone.go":         {1, "it speaks to a server for a new clone or a copy of Agenity's own, without the settings of the home"},
	"internal/runtime/mirror.go":            {1, "a copy of Agenity's own, without hooks"},
	"internal/memory/repository.go":         {1, "the same copy"},
	"internal/codemap/files.go":             {1, "a git folder of its own, made for this one look"},
	"internal/delivery/round.go":            {1, "a copy of Agenity's own, without hooks and without the settings of the home"},
	"internal/delivery/container_linux.go":  {1, "it runs in the container of a round"},
	"internal/delivery/by_hand.go":          {2, "the program in the place of an agent, where that agent runs"},
	"internal/connectors/fetch.go":          {1, "a new clone, without the settings of the home"},
	"internal/runtimehttp/server.go":        {2, "init and remote add, which start nothing, in a folder that a person names"},
	"internal/runtimehttp/local_sandbox.go": {1, "a new folder, with a home of its own"},
	"internal/safety/standin/project.go":    {2, "a project that a test makes for itself in an empty folder; only tests take this package"},
	"cmd/project_line.go":                   {2, "the program in the place of an agent, where that agent runs"},
	"cmd/git_login.go":                      {1, "the program in the place of an agent, where that agent runs"},
}

// The one that runs in an agent's folder from before is the script of changes.go, which starts git by itself.
func TestEachGitOfAgenityIsKnown(t *testing.T) {
	starts := regexp.MustCompile(`(?:exec\.Command(?:Context)?|places\.Ask)\((?:[^"\n]*, )?"git"`)
	top, found := filepath.Join("..", ".."), map[string]int{}
	for _, in := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(top, in), func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() && (e.Name() == "testdata" || e.Name() == "node_modules" || strings.HasSuffix(e.Name(), "test")) {
				return fs.SkipDir
			}
			if e.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			b, err := os.ReadFile(path)
			if n := len(starts.FindAll(b, -1)); n > 0 {
				rel, _ := filepath.Rel(top, path)
				found[filepath.ToSlash(rel)] = n
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for file, n := range found {
		if known := gitsOfAgenity[file]; known.n != n {
			t.Errorf("%s starts git in %d places, and %d are known: say in gitsOfAgenity which folder each works in and why nothing that stands there starts a program", file, n, known.n)
		}
	}
	for file := range maps.Keys(gitsOfAgenity) {
		if found[file] == 0 {
			t.Errorf("%s starts no git any more: take it out of gitsOfAgenity", file)
		}
	}
	// The script works in the folder of an agent. It has one way in, and that one goes through gitOfAnAgent.
	for _, name := range []string{"changesScript"} {
		n := 0
		all, _ := filepath.Glob("*.go")
		for _, file := range all {
			b, _ := os.ReadFile(file)
			if !strings.HasSuffix(file, "_test.go") {
				n += strings.Count(string(b), name+",")
			}
		}
		if n != 1 {
			t.Errorf("%s is started in %d places, and only inItsPlace asks gitOfAnAgent before", name, n)
		}
	}
}
