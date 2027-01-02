// Package languagego is what Agenity knows of projects in Go: how one begins, how it is built and tested, and what its tests and linters write.
// docs/adr/0103-how-a-project-is-built-and-tested-comes-from-connectors.md.
package languagego

import (
	"embed"
	"regexp"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

//go:embed connector.yaml
var file []byte

//go:embed all:start all:locks
var files embed.FS

const part = "go"

func init() { kits.Built.Register(file, kit) }

var kit = &kits.Kit{
	Part: part, Rank: 20,

	Projects: []string{"go.mod"},
	Packages: []string{"go.mod", "go.work"},
	IsSource: isSource,
	IsTest:   func(name string) bool { return strings.HasSuffix(name, "_test.go") },

	Files:    files,
	Tools:    []kits.Tool{{Name: "go", Version: "1.27"}},
	Commands: func(kits.Place) map[string]kits.Command { return commands },

	Hosts: []string{"dl.google.com", "proxy.golang.org", "sum.golang.org"},
	Keeps: func(folder string) []string {
		return []string{"GOMODCACHE=" + folder + "/go-mod", "GOFLAGS=-modcacherw", "GOTELEMETRY=off"}
	},
	Locks:    []string{"go.sum", "go.work.sum"},
	RunsWith: regexp.MustCompile(`(^|/)go\.(mod|sum|work|work\.sum)$`),

	Decides: []kits.Decides{
		{Files: regexp.MustCompile(`(^|/)\.golangci\.\w+$`), Newly: kits.InPlace},
		// What the function TestMain does decides about each test of its package.
		{Files: regexp.MustCompile(`_test\.go$`), Parts: mainParts, Newly: kits.InPlace},
	},

	Tests:  testsOf,
	Unread: unread,
	Shows:  func(test string) bool { return strings.HasPrefix(test, "Example") },

	Breaks: breaks,
	News:   news,
	Spares: spares,
	Single: &kits.Single{From: fromHere, Call: call, Read: read, Why: why},

	Signs:     signs,
	Summaries: summaries,
	Linters:   linters,
	Reports:   []kits.Report{{Name: "out/coverage.out", Tool: part, Read: covered}, {Name: "coverage.out", Tool: part, Read: covered}, {Name: "cover.out", Tool: part, Read: covered}},
	Functions: map[string]func([]byte) []kits.Function{".go": ofFile},
}

func isSource(name string) bool { return strings.HasSuffix(name, ".go") }

const format = `test -z "$(gofmt -l .)" || { gofmt -l . | sed 's/$/: not in the form of gofmt/'; exit 1; }`

var commands = map[string]kits.Command{
	"setup":      {Run: []string{"go mod download"}},
	"check:fast": {Run: []string{format, "go vet ./...", "go test -short ./..."}},
	"check":      {Run: []string{format, "go vet ./...", "mkdir -p out && go test -coverprofile=out/coverage.out ./..."}},
	"build":      {Run: []string{"mkdir -p out && go build -o out/ ./..."}},
}
