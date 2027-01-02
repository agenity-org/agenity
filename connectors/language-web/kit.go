// Package languageweb is what Agenity knows of projects in TypeScript and JavaScript: how one begins, how it is built and tested with npm, and what
// its test programs and linters write. docs/adr/0103-how-a-project-is-built-and-tested-comes-from-connectors.md.
package languageweb

import (
	"embed"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

//go:embed connector.yaml
var file []byte

//go:embed all:start all:locks
var files embed.FS

const part = "web"

func init() { kits.Built.Register(file, kit) }

var kit = &kits.Kit{
	Part: part, Says: "web (Astro, Vite or another page on Node)", Rank: 10,

	Projects: []string{"package.json"},
	Packages: []string{"package.json"},
	IsSource: isSource,
	IsTest:   regexp.MustCompile(`\.(test|spec)\.[cm]?[jt]sx?$|(^|/)__tests__/.*\.[cm]?[jt]sx?$`).MatchString,
	OfTests:  regexp.MustCompile(`\.snap$`),
	OfTools:  regexp.MustCompile(`(^|/)[\w.-]*([sS]etup|[sS]etupTests|setupFiles)[\w.-]*\.[cm]?[jt]sx?$`),
	More:     regexp.MustCompile(`_test\.(js|ts)$|\.cy\.[cm]?[jt]sx?$`),

	Files:    files,
	Tools:    []kits.Tool{{Name: "node", Version: "24", Named: []string{".nvmrc", ".node-version"}}},
	Commands: commands,
	Runner:   &kits.Runner{Call: "npm run ", Files: []string{"package.json"}, Named: scripts, Not: []string{"setup"}}, // npm ci comes first there, whatever a script is called

	Hosts: []string{"nodejs.org", "registry.npmjs.org"},
	Keeps: func(folder string) []string {
		return []string{"npm_config_cache=" + folder + "/npm", "npm_config_update_notifier=false"}
	},
	Locks:    []string{"package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml"},
	RunsWith: regexp.MustCompile(`(^|/)(package(-lock)?\.json|npm-shrinkwrap\.json|pnpm-(lock|workspace)\.yaml|yarn\.lock|bun\.lockb?)$|\.config\.\w+$`),

	Decides: []kits.Decides{
		{Files: regexp.MustCompile(`(^|/)package\.json$`), Parts: packageParts},
		// The runners of tests, the lint, the types.
		{Files: regexp.MustCompile(`(^|/)((vitest|jest|playwright|cypress|karma|eslint|prettier|\.prettierrc|stylelint)\.config\.\w+|vitest\.workspace\.\w+|\.(eslintrc|prettierrc|mocharc|stylelintrc)(\.\w+)*|\.(eslint|prettier)ignore|biome\.jsonc?|tsconfig[\w.-]*\.json|\.npmrc)$`), Newly: kits.InPlace},
		{Files: regexp.MustCompile(`(^|/)vite\.config\.\w+$`), Parts: whereItTests, Newly: kits.InPlace},
	},
	Reaches: []kits.Reach{
		{Files: regexp.MustCompile(`^package\.json$`), Of: calledScripts, Again: true}, // more of its scripts can be named later
		{Files: regexp.MustCompile(`^(vitest|vite|jest|playwright)\.config\.\w+$`)},    // they can name a file which runs before each test
	},

	Tests: testsOf,

	Breaks: breaks,
	Needs:  settings,
	Spares: spares,
	Single: &kits.Single{From: fromHere, Call: call, Read: read, Why: why},

	Signs:     signs,
	Summaries: summaries,
	Linters:   linters,
	Reports:   []kits.Report{{Name: "coverage/coverage-final.json", Tool: "istanbul", Read: istanbul}},
	Functions: map[string]func([]byte) []kits.Function{
		".js": ofFile, ".jsx": ofFile, ".mjs": ofFile, ".cjs": ofFile, ".ts": ofFile, ".tsx": ofFile, ".mts": ofFile, ".cts": ofFile,
		".svelte": ofPage, ".vue": ofPage, ".astro": ofPage,
	},
}

var source = regexp.MustCompile(`\.([cm]?[jt]sx?|svelte|vue|astro)$`)

func isSource(name string) bool { return source.MatchString(name) && !strings.HasSuffix(name, ".d.ts") }

type project struct {
	Scripts map[string]string `json:"scripts"`
	Needs   map[string]string `json:"dependencies"`
	Dev     map[string]string `json:"devDependencies"`
}

func projectIn(text string) (n project) {
	_ = json.Unmarshal([]byte(text), &n)
	return n
}

func scripts(text string) map[string]string {
	all := map[string]string{}
	for name, says := range projectIn(text).Scripts {
		if says != "" && !strings.Contains(says, "no test specified") { // npm init writes that
			all[name] = says
		}
	}
	return all
}

// commands are the checks whose programs the project brings. None of them is fetched on the way.
func commands(p kits.Place) map[string]kits.Command {
	n := projectIn(p.Read("package.json"))
	uses := func(name string) bool { return n.Needs[name] != "" || n.Dev[name] != "" }
	const run = "npx --no -- "
	all := map[string]kits.Command{"setup": {
		Run:     []string{"npm ci --ignore-scripts --no-audit --no-fund"},
		Sources: []string{"package.json", "package-lock.json"}, Outputs: []string{"node_modules/.package-lock.json"},
	}}
	var looks []string
	if uses("prettier") {
		looks = append(looks, run+"prettier --check .")
	}
	if uses("eslint") {
		looks = append(looks, run+"eslint .")
	}
	switch {
	case uses("astro") && uses("@astrojs/check"):
		looks = append(looks, run+"astro check")
	case uses("typescript") && p.Has("tsconfig.json"):
		looks = append(looks, run+"tsc --noEmit")
	}
	if uses("vitest") {
		all["check:fast"] = kits.Command{Run: append(slices.Clone(looks), run+"vitest run --changed origin/main --passWithNoTests")}
		all["check"] = kits.Command{Run: append(slices.Clone(looks), run+"vitest run")}
	}
	switch {
	case uses("astro"):
		all["build"] = kits.Command{Run: []string{run + "astro build"}}
	case uses("vite"):
		all["build"] = kits.Command{Run: []string{run + "vite build"}}
	}
	return all
}
