// Package delivery is the line of a project: seven commands that stand in its repository, and the
// round that Agenity runs with them after each push of an agent (docs/adr/0030).
//
// The commands are the user's. They stand in mise.toml, run without Agenity, and what stands behind
// them is free. Agenity, the pipeline of the Git server and a person call the same ones.
package delivery

import (
	"cmp"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Names are the seven commands, in the order in which a change meets them.
var Names = []string{"setup", "check:fast", "check", "walk", "build", "deploy", "undo"}

// None is the exit code of a command that the project does not have yet. It says so in one sentence,
// and it is no pass. Only for the walk, which comes later in a project, a round goes on after it.
const None = 78

// The stacks that Agenity knows how to begin with.
const (
	Web    = "web"
	Go     = "go"
	Python = "python"
)

// Stacks are all of them.
var Stacks = []string{Web, Go, Python}

// CommandsFile is where the commands stand.
const CommandsFile = "mise.toml"

const (
	lockFile    = "mise.lock"
	hubWorkflow = ".github/workflows/agenity.yml" // GitHub, Gitea and Forgejo read it there
	labWorkflow = ".gitlab-ci.yml"
)

//go:embed all:stacks
var stacks embed.FS

// Wanted is what `agenity commands` is asked for.
type Wanted struct {
	Stack  string // "" for what the files say
	GitLab bool   // the repository lies at a GitLab

	// NoWorkflow leaves the workflow file out: the Git server lets no agent push one.
	NoWorkflow bool
}

// Written is what it did.
type Written struct {
	Files []string // that are new, or got something new
	Lacks []string // the commands that the project does not have yet
	Notes []string // what a person or an agent still has to do
}

// WriteLine writes the seven commands and the workflow file into the repository in a folder. What is
// there stays: no file is replaced, and a command that is there is left as it is. An empty project
// gets the smallest beginning of its stack too, with one test, so that there is something to check.
func WriteLine(dir string, want Wanted) (w Written, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return w, err
	}
	defer root.Close()
	p := place{root}
	stack := cmp.Or(want.Stack, p.stack())
	switch {
	case stack == "":
		return w, errors.New("nothing here says what the project is built with. Name it: web (Astro, Vite or another page on Node), go or python")
	case !slices.Contains(Stacks, stack):
		return w, fmt.Errorf("%q is not known. Agenity can begin with %s; for anything else write the commands into %s yourself", stack, strings.Join(Stacks, ", "), CommandsFile)
	}
	if p.stack() == "" {
		if err := w.begin(p, stack); err != nil {
			return w, err
		}
	}
	commands, tools := p.commands(stack)
	if err := w.commands(p, stack, commands, tools); err != nil {
		return w, err
	}
	name, text := hubWorkflow, hubText()
	if want.GitLab {
		name, text = labWorkflow, labText()
	}
	if there := p.read(name); there == "" && want.NoWorkflow {
		w.Notes = append(w.Notes, "Left out: "+name+". GitHub takes no push of an agent with a change of a workflow until the person allows it, under More, Accounts. "+
			"Nothing is missing for the checks: Agenity runs them itself after each push. When it is allowed: agenity commands --workflow")
	} else if there == "" {
		err = w.put(p, name, text)
	} else if !strings.Contains(there, "mise run check") {
		w.Notes = append(w.Notes, name+" was there already and stays as it is. It does not call the commands: let it run `mise run setup` and `mise run check`.")
	}
	return w, err
}

// put writes a file that is not there.
func (w *Written) put(p place, name, text string) error {
	if dir := path.Dir(name); dir != "." {
		if err := p.root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := p.root.WriteFile(name, []byte(text), 0o644); err != nil {
		return err
	}
	w.Files = append(w.Files, name)
	return nil
}

// begin writes the smallest beginning of a stack.
func (w *Written) begin(p place, stack string) error {
	start := "stacks/" + stack + "/start"
	return fs.WalkDir(stacks, start, func(at string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		name := strings.TrimSuffix(strings.TrimPrefix(at, start+"/"), ".tmpl")
		text, err := stacks.ReadFile(at)
		if err != nil {
			return err
		}
		if there := p.read(name); name == ".gitignore" && there != "" {
			more := missingLines(there, string(text))
			if more == "" {
				return nil
			}
			return w.put(p, name, strings.TrimRight(there, "\n")+"\n"+more)
		}
		if p.has(name) {
			return nil
		}
		return w.put(p, name, string(text))
	})
}

func missingLines(there, wanted string) (more string) {
	has := strings.Fields(there)
	for line := range strings.Lines(wanted) {
		if !slices.Contains(has, strings.TrimSpace(line)) {
			more += line
		}
	}
	return more
}

// commands writes mise.toml, or adds to the one that is there what it lacks.
func (w *Written) commands(p place, stack string, commands []command, tools []tool) error {
	there := p.read(CommandsFile)
	text := there
	if there == "" {
		text = "# The seven commands of this project. Agenity, a pipeline and you call the same ones: mise run check.\n" +
			"# What stands behind them is yours. A command that ends with " + strconv.Itoa(None) + " says that there is none yet.\n"
	}
	ownTools := !hasTable(there, "tools")
	if ownTools {
		text += "\n[tools]\n"
		for _, t := range tools {
			text += t.name + " = " + quoted(t.version) + "\n"
		}
	}
	added := false
	for _, c := range commands {
		if hasTask(there, c.name) {
			continue
		}
		text, added = text+"\n"+c.text(), true
		if c.lacks != "" {
			w.Lacks = append(w.Lacks, c.name)
		}
	}
	if added || ownTools {
		if err := w.put(p, CommandsFile, text); err != nil {
			return err
		}
	}
	if p.has(lockFile) {
		return nil
	}
	if !ownTools {
		w.Notes = append(w.Notes, "The tools in "+CommandsFile+" are yours and have no lock file yet: run `mise lock` and commit "+lockFile+".")
		return nil
	}
	lock := ""
	for _, t := range tools {
		if t.lock == "" {
			w.Notes = append(w.Notes, "The project names its own version of "+t.name+", "+t.version+": run `agenity mise lock` and commit "+lockFile+", so that everybody gets the same one.")
			return nil
		}
		some, err := stacks.ReadFile("stacks/" + t.lock + "/mise.lock.tmpl")
		if err != nil {
			return err
		}
		if lock == "" {
			lock = string(some)
		} else if _, more, found := strings.Cut(string(some), "\n[["); found && !strings.Contains(lock, "\n[["+more) {
			lock += "\n[[" + more
		}
	}
	return w.put(p, lockFile, lock)
}

// tool is a program that the commands need, and the folder with its lock file, "" for none.
type tool struct{ name, version, lock string }

var toolsOf = map[string][]tool{
	Web:    {{"node", "24", Web}},
	Go:     {{"go", "1.27", Go}},
	Python: {{"python", "3.13", Python}, {"uv", "0.11", Python}},
}

// inFiles is where a project says which version of a tool it is made for, for whoever has no mise.
var inFiles = map[string][]string{"node": {".nvmrc", ".node-version"}, "python": {".python-version"}}

var numbersOnly = regexp.MustCompile(`^v?(\d+(?:\.\d+){0,2})$`)

// names is that version, "" when it says none, or one that only its own program understands (lts/*).
func (p place) names(tool string) string {
	for _, file := range inFiles[tool] {
		if is := numbersOnly.FindStringSubmatch(strings.TrimSpace(p.read(file))); is != nil {
			return is[1]
		}
	}
	return ""
}

// command is one of the seven.
type command struct {
	name    string
	needs   bool // setup comes first
	run     []string
	sources []string // it is skipped while these are older than outputs
	outputs []string
	lacks   string // the sentence that it says in place of its work
}

var does = map[string]string{
	"setup":      "Get what the other commands need, exactly as the lock files name it",
	"check:fast": "Before each push: format, types, the near tests",
	"check":      "All checks. What is red here is not done",
	"walk":       "Use the running program as its user does",
	"build":      "Make what is deployed",
	"deploy":     "Put a build where its users are",
	"undo":       "Go back to the build before",
}

var lacking = map[string]string{
	"setup":      "This project has no setup yet: say here how to get what it needs.",
	"check:fast": "This project has no fast check yet: put the checks here that take seconds.",
	"check":      "This project has no check yet: it needs a test that fails when the program is wrong.",
	"walk":       "This project has no walk yet: a walk uses the running program as its user does.",
	"build":      "This project has no build yet: say here how to make what is deployed.",
	"deploy":     "This project is deployed nowhere yet: say here how to put a build there.",
	"undo":       "This project has no way back yet: say here how to go back to the build before.",
}

func (c command) text() string {
	name := c.name
	if strings.Contains(name, ":") {
		name = quoted(name)
	}
	text := "[tasks." + name + "]\ndescription = " + quoted(does[c.name]) + "\n"
	if c.lacks != "" {
		return text + "run = " + quoted("echo '"+c.lacks+"' >&2; exit "+strconv.Itoa(None)) + "\n"
	}
	if c.needs {
		text += "depends = [\"setup\"]\n"
	}
	if len(c.run) == 1 {
		text += "run = " + quoted(c.run[0]) + "\n"
	} else {
		text += "run = [\n"
		for _, r := range c.run {
			text += "  " + quoted(r) + ",\n"
		}
		text += "]\n"
	}
	list := func(name string, all []string) {
		if len(all) > 0 {
			for i := range all {
				all[i] = quoted(all[i])
			}
			text += name + " = [" + strings.Join(all, ", ") + "]\n"
		}
	}
	list("sources", slices.Clone(c.sources))
	list("outputs", slices.Clone(c.outputs))
	return text
}

// quoted is a string of TOML. In these commands there is no sign that Go writes in another way.
func quoted(s string) string { return strconv.Quote(s) }

func hasTable(text, name string) bool {
	return regexp.MustCompile(`(?m)^\s*\[` + regexp.QuoteMeta(name) + `(\.[^\]]*)?\]`).MatchString(text)
}

// hasTask says whether mise.toml has a command. It can also stand as one line under [tasks].
func hasTask(text, name string) bool {
	n := `("` + regexp.QuoteMeta(name) + `"|'` + regexp.QuoteMeta(name) + `'`
	if !strings.Contains(name, ":") {
		n += `|` + regexp.QuoteMeta(name)
	}
	n += `)`
	if regexp.MustCompile(`(?m)^\s*\[\s*tasks\s*\.\s*` + n + `\s*\]`).MatchString(text) {
		return true
	}
	_, under, found := strings.Cut("\n"+text, "\n[tasks]")
	if end := strings.Index(under, "\n["); end >= 0 {
		under = under[:end]
	}
	return found && regexp.MustCompile(`(?m)^\s*`+n+`\s*(\.\s*run\s*)?=`).MatchString(under)
}

// HasLine says whether the text of a mise.toml has a check. Without one there is no round.
func HasLine(text string) bool { return hasTask(text, "check") }

// ─── what is there ───────────────────────────────────────────────

type place struct{ root *os.Root }

func (p place) has(name string) bool { _, err := p.root.Stat(name); return err == nil }

func (p place) read(name string) string {
	b, err := p.root.ReadFile(name)
	if err != nil {
		return ""
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func (p place) stack() string {
	switch {
	case p.has("package.json"):
		return Web
	case p.has("go.mod"):
		return Go
	case p.has("pyproject.toml"), p.has("requirements.txt"):
		return Python
	}
	return ""
}

// runner is a file with commands that a project may have already.
type runner struct {
	call string // what goes before the name of a command
	has  func(name string) bool
	says func(name string) string // the command itself, "" where nobody read it
}

var (
	makeTarget = regexp.MustCompile(`(?m)^([A-Za-z0-9_.-]+)[ \t]*:(?:[^=]|$)`)
	justRecipe = regexp.MustCompile(`(?m)^@?([A-Za-z_][A-Za-z0-9_-]*)(?:[ \t]+[^:\n]*)?:(?:[^=]|$)`)
)

// runners are those of the project, the one that says most about its work first.
func (p place) runners() (all []runner) {
	named := func(call string, found [][]string) runner {
		has := map[string]bool{}
		for _, f := range found {
			has[f[1]] = true
		}
		return runner{call, func(name string) bool { return has[name] }, func(string) string { return "" }}
	}
	for _, name := range []string{"justfile", "Justfile", ".justfile"} {
		if text := p.read(name); text != "" {
			all = append(all, named("just ", justRecipe.FindAllStringSubmatch(text, -1)))
			break
		}
	}
	for _, name := range []string{"GNUmakefile", "makefile", "Makefile"} {
		if text := p.read(name); text != "" {
			all = append(all, named("make ", makeTarget.FindAllStringSubmatch(text, -1)))
			break
		}
	}
	if scripts := p.node().Scripts; len(scripts) > 0 {
		all = append(all, runner{"npm run ", func(name string) bool {
			return scripts[name] != "" && !strings.Contains(scripts[name], "no test specified") // npm init writes that
		}, func(name string) string { return scripts[name] }})
	}
	return all
}

// theirs are the names under which other runners have one of the seven.
var theirs = map[string][]string{
	"setup":      {"setup", "bootstrap", "deps"},
	"check:fast": {"check:fast", "check-fast", "lint"},
	"check":      {"check", "ci", "verify"},
	"walk":       {"walk", "e2e", "test:e2e", "test-e2e"},
	"build":      {"build"},
	"deploy":     {"deploy"},
	"undo":       {"undo", "rollback"},
}

// commands are the seven for this project, and the tools that they need: what its own runner has,
// then what its stack has, and a sentence for the rest.
func (p place) commands(stack string) (all []command, tools []tool) {
	usual := map[string]usually{Web: p.web(), Go: goCommands, Python: p.python()}[stack]
	tools = slices.Clone(toolsOf[stack])
	for i, t := range tools {
		if names := p.names(t.name); names != "" && names != t.version {
			tools[i] = tool{name: t.name, version: names}
		}
	}
	runners, just := p.runners(), false
	for _, name := range Names {
		c := command{name: name, needs: name != "setup" && name != "deploy" && name != "undo"}
		for _, r := range runners {
			if c.run = r.calls(name); c.run != nil {
				just = just || r.call == "just "
				break
			}
		}
		if d, ours := usual[name]; c.run == nil && ours {
			c.run, c.sources, c.outputs = d.run, d.sources, d.outputs
		}
		if c.run == nil {
			c.lacks = lacking[name]
		}
		all = append(all, c)
		all[len(all)-1].needs = c.needs && all[0].lacks == ""
	}
	if just {
		tools = append(tools, tool{"just", "1", "just"})
	}
	return all, tools
}

func (r runner) calls(name string) []string {
	if name == "setup" && r.call == "npm run " {
		return nil // npm ci comes first there, whatever a script is called
	}
	for _, n := range theirs[name] {
		if !r.has(n) {
			continue
		}
		run := []string{r.call + n}
		if says := r.says(n); name == "check" && says != "" && !strings.Contains(says, "test") && r.has("test") {
			run = append(run, r.call+"test") // `check` is there the types alone
		}
		return run
	}
	if name != "check" || !r.has("test") {
		return nil
	}
	var run []string
	for _, n := range []string{"lint", "typecheck", "types", "test"} {
		if r.has(n) {
			run = append(run, r.call+n)
		}
	}
	return run
}

// ─── what each stack has ─────────────────────────────────────────

type usually map[string]command

type nodeProject struct {
	Scripts map[string]string `json:"scripts"`
	Needs   map[string]string `json:"dependencies"`
	Dev     map[string]string `json:"devDependencies"`
}

func (p place) node() (n nodeProject) {
	_ = json.Unmarshal([]byte(p.read("package.json")), &n)
	return n
}

// web has the checks whose programs the project brings. None of them is fetched on the way.
func (p place) web() usually {
	n := p.node()
	uses := func(name string) bool { return n.Needs[name] != "" || n.Dev[name] != "" }
	const run = "npx --no -- "
	all := usually{"setup": {
		run:     []string{"npm ci --ignore-scripts --no-audit --no-fund"},
		sources: []string{"package.json", "package-lock.json"}, outputs: []string{"node_modules/.package-lock.json"},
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
	case uses("typescript") && p.has("tsconfig.json"):
		looks = append(looks, run+"tsc --noEmit")
	}
	if uses("vitest") {
		all["check:fast"] = command{run: append(slices.Clone(looks), run+"vitest run --changed origin/main --passWithNoTests")}
		all["check"] = command{run: append(slices.Clone(looks), run+"vitest run")}
	}
	switch {
	case uses("astro"):
		all["build"] = command{run: []string{run + "astro build"}}
	case uses("vite"):
		all["build"] = command{run: []string{run + "vite build"}}
	}
	return all
}

const goFormat = `test -z "$(gofmt -l .)" || { gofmt -l . | sed 's/$/: not in the form of gofmt/'; exit 1; }`

var goCommands = usually{
	"setup":      {run: []string{"go mod download"}},
	"check:fast": {run: []string{goFormat, "go vet ./...", "go test -short ./..."}},
	"check":      {run: []string{goFormat, "go vet ./...", "mkdir -p out && go test -coverprofile=out/coverage.out ./..."}},
	"build":      {run: []string{"mkdir -p out && go build -o out/ ./..."}},
}

func (p place) python() usually {
	project, required := p.read("pyproject.toml"), p.read("requirements.txt")+p.read("requirements-dev.txt")
	uses := func(name string) bool { return strings.Contains(project+required, name) }
	all, run := usually{}, "uv run --no-sync "
	switch {
	case p.has("uv.lock"):
		all["setup"] = command{run: []string{"uv sync --locked"}}
	case required != "":
		install := "uv pip install --quiet"
		for _, name := range []string{"requirements.txt", "requirements-dev.txt"} {
			if p.has(name) {
				install += " -r " + name
			}
		}
		all["setup"] = command{run: []string{"uv venv --quiet --allow-existing", install}}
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
		all["check:fast"] = command{run: append(slices.Clone(looks), run+"pytest -q -x")}
		all["check"] = command{run: append(slices.Clone(looks), run+"pytest -q")}
	}
	return all
}

// ─── the workflow files ──────────────────────────────────────────

// fetchMise is how a machine of a Git server gets mise: one file, by its checksum.
func fetchMise(indent, to string) string {
	v := miseVersion
	lines := []string{
		`case "$(uname -m)" in`,
		`  x86_64) arch=x64 sum=` + miseForPipelines["x64"] + ` ;;`,
		`  aarch64 | arm64) arch=arm64 sum=` + miseForPipelines["arm64"] + ` ;;`,
		`  *) echo "There is no mise for $(uname -m) here" >&2; exit 1 ;;`,
		`esac`,
		`curl -fsSL -o "` + to + `/mise.tar.gz" "https://github.com/jdx/mise/releases/download/v` + v + `/mise-v` + v + `-linux-$arch-musl.tar.gz"`,
		`echo "$sum  ` + to + `/mise.tar.gz" | sha256sum -c -`,
		`tar -xzf "` + to + `/mise.tar.gz" -C "` + to + `"`,
	}
	return indent + strings.Join(lines, "\n"+indent) + "\n"
}

func hubText() string {
	return `# Written by Agenity, for GitHub, Gitea and Forgejo. The work itself stands in mise.toml.
name: agenity
on:
  push: { branches: [main, 'agenity-land/**'] }
  pull_request:
  merge_group:
permissions: { contents: read }
concurrency: # a newer push ends the older round of the same pull request
  group: agenity-${{ github.head_ref || github.ref }}
  cancel-in-progress: ${{ github.event_name == 'pull_request' }}
jobs:
  round:
    # Where it runs says the variable AGENITY_RUNNER of the repository, for example ubuntu-latest.
    # Without it nothing runs here: Agenity runs the same commands by itself after each push.
    if: vars.AGENITY_RUNNER != ''
    runs-on: ${{ vars.AGENITY_RUNNER || 'agenity' }}
    timeout-minutes: 15
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1, the only foreign action
        with: { fetch-depth: 0, persist-credentials: false }
      - name: mise ` + miseVersion + `, by its checksum
        run: |
` + fetchMise("          ", "$RUNNER_TEMP") + `          echo "$RUNNER_TEMP/mise/bin" >>"$GITHUB_PATH"
          echo "MISE_TRUSTED_CONFIG_PATHS=$GITHUB_WORKSPACE" >>"$GITHUB_ENV"
      - run: mise run setup
      - run: mise run check
      - run: mise run walk || test $? -eq ` + strconv.Itoa(None) + ` # that is: the project has no walk yet, and says so
`
}

func labText() string {
	return `# Written by Agenity, for GitLab. The work itself stands in mise.toml.
# Where it runs says the variable AGENITY_RUNNER of the project: the tag of a runner. Without it
# nothing runs here: Agenity runs the same commands by itself after each push.
workflow:
  auto_cancel: { on_new_commit: interruptible }
  rules:
    - if: $AGENITY_RUNNER && $CI_PIPELINE_SOURCE == "merge_request_event"
    - if: $AGENITY_RUNNER && $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH
    - if: $AGENITY_RUNNER && $CI_COMMIT_BRANCH =~ /^agenity-land\//
round:
  tags: [$AGENITY_RUNNER]
  image: buildpack-deps:trixie-scm
  interruptible: true
  timeout: 15 minutes
  variables: { GIT_DEPTH: '0', MISE_TRUSTED_CONFIG_PATHS: $CI_PROJECT_DIR }
  before_script:
    - |
` + fetchMise("      ", "/tmp") + `      export PATH="/tmp/mise/bin:$PATH"
  script:
    - mise run setup
    - mise run check
    - mise run walk || test $? -eq ` + strconv.Itoa(None) + ` # that is: the project has no walk yet, and says so
`
}
