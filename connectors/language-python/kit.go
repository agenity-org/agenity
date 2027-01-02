// Package languagepython is what Agenity knows of projects in Python: how one begins, how it is built and tested with uv, and what its test programs
// and linters write. docs/adr/0103-how-a-project-is-built-and-tested-comes-from-connectors.md.
package languagepython

import (
	"embed"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

//go:embed connector.yaml
var file []byte

//go:embed all:start all:locks
var files embed.FS

func init() { kits.Built.Register(file, kit) }

var kit = &kits.Kit{
	Part: "python", Rank: 30,

	Projects: []string{"pyproject.toml", "requirements.txt"},
	Packages: []string{"pyproject.toml", "setup.py", "requirements.txt"},
	IsSource: isSource,
	IsTest:   regexp.MustCompile(`(^|/)(test_[^/]*|[^/]*_test)\.py$`).MatchString,
	OfTests:  regexp.MustCompile(`(^|/)conftest\.py$`),
	OfTools:  regexp.MustCompile(`(^|/)(setup|noxfile|tasks|sitecustomize|usercustomize)\.py$`),

	Files:    files,
	Tools:    []kits.Tool{{Name: "python", Version: "3.13", Named: []string{".python-version"}}, {Name: "uv", Version: "0.11"}},
	Commands: commands,

	Hosts:    []string{"pypi.org", "files.pythonhosted.org"},
	Keeps:    func(string) []string { return []string{"UV_PYTHON_DOWNLOADS=never"} },
	Locks:    []string{"requirements.txt"},
	RunsWith: regexp.MustCompile(`(^|/)(uv\.lock|poetry\.lock|Pipfile(\.lock)?|requirements[\w.-]*\.(txt|in)|setup\.py)$`),

	Decides: []kits.Decides{
		{Files: regexp.MustCompile(`(^|/)pyproject\.toml$`), Parts: settingParts, Newly: kits.InPlace},
		{Files: regexp.MustCompile(`(^|/)(pytest\.ini|\.pytest\.ini|tox\.ini|setup\.cfg|\.?ruff\.toml|\.?mypy\.ini|\.flake8|\.pylintrc|\.coveragerc|noxfile\.py)$`), Newly: kits.InPlace},
		{Files: regexp.MustCompile(`(^|/)(conftest|sitecustomize|usercustomize)\.py$`), Parts: hookParts, Newly: kits.InPlace},
	},

	Tests: testsOf,

	Breaks: breaks,
	Single: &kits.Single{From: fromHere, Call: call, Read: read},

	Signs:     signs,
	Summaries: summaries,
	Linters:   linters,
	Reports:   []kits.Report{{Name: "coverage.xml", Tool: "cobertura", Read: kits.Cobertura}, {Name: "coverage.json", Tool: "coverage.py", Read: covered}},
	Functions: map[string]func([]byte) []kits.Function{".py": func(text []byte) []kits.Function { return ofPython(string(text)) }},
}

func isSource(name string) bool { return strings.HasSuffix(name, ".py") }

func commands(p kits.Place) map[string]kits.Command {
	project, required := p.Read("pyproject.toml"), p.Read("requirements.txt")+p.Read("requirements-dev.txt")
	uses := func(name string) bool { return strings.Contains(project+required, name) }
	all, run := map[string]kits.Command{}, "uv run --no-sync "
	switch {
	case p.Has("uv.lock"):
		all["setup"] = kits.Command{Run: []string{"uv sync --locked"}}
	case required != "":
		install := "uv pip install --quiet"
		for _, name := range []string{"requirements.txt", "requirements-dev.txt"} {
			if p.Has(name) {
				install += " -r " + name
			}
		}
		all["setup"] = kits.Command{Run: []string{"uv venv --quiet --allow-existing", install}}
		run += "--no-project "
	}
	var looks []string
	if uses("ruff") {
		looks = append(looks, run+"ruff format --check .", run+"ruff check .")
	}
	if uses("mypy") {
		looks = append(looks, run+"mypy .")
	}
	if uses("pytest") {
		all["check:fast"] = kits.Command{Run: append(slices.Clone(looks), run+"pytest -q -x")}
		all["check"] = kits.Command{Run: append(slices.Clone(looks), run+"pytest -q")}
	}
	return all
}
