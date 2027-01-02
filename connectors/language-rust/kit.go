// Package languagerust reads what the programs of Rust write, and knows the files of its packages. Nobody begins a project with it, and its tests do
// not run one by one: cargo does all of that for a project that has its commands. docs/adr/0103-how-a-project-is-built-and-tested-comes-from-connectors.md.
package languagerust

import (
	_ "embed"
	"regexp"

	"github.com/agenity-org/agenity/internal/kits"
)

//go:embed connector.yaml
var file []byte

func init() {
	kits.Built.Register(file, &kits.Kit{
		Part: "rust", Rank: 40,
		Packages: []string{"Cargo.toml"},
		Hosts:    []string{"static.rust-lang.org", "index.crates.io", "static.crates.io"},
		More:     regexp.MustCompile(`_test\.rs$`),
		Signs: []kits.Sign{
			{Is: regexp.MustCompile(`^(error\[E\d+\]: .+)$`), Next: regexp.MustCompile(`^\s+--> (\S+:\d+:\d+)`), Within: 3,
				Put: func(is, next []string) string { return next[1] + ": " + is[1] }},
		},
		Summaries: []kits.Summary{{Tool: "cargo", Line: regexp.MustCompile(`^test result: \w+\. (.*)$`)}},
		Linters: []kits.Linter{
			{Tool: "clippy", Files: regexp.MustCompile(`(^|/)clippy\.toml$`), Called: regexp.MustCompile(`\bcargo clippy\b`), Last: regexp.MustCompile(`generated (\d+) warnings?\b`)},
		},
	})
}
