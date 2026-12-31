package delivery

import (
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strings"
)

// A program that is broken on purpose, for the tests that are new (docs/adr/0049, 4). All of it still
// builds: whatever a test asks of it ends with a fault, and in a second try it does nothing and says
// nothing. So a test that notices neither notices nothing at all. In each function here all are the files of
// one language after the change, by their names, and what comes back are those that are different then.

const brokenWords = "broken by Agenity on purpose"

// product says whether a source file belongs to the program itself, and not to its tests or its tools.
func product(name string) bool {
	return stackOf(name) != "" && !isTest(name) && !helps.MatchString(name) && !notOurs.MatchString(name) && !ofTools.MatchString(name)
}

var ofTools = regexp.MustCompile(`(^|/)(setup|noxfile|tasks|sitecustomize|usercustomize)\.py$|(^|/)[\w.-]*([sS]etup|[sS]etupTests|setupFiles)[\w.-]*\.[cm]?[jt]sx?$`)

// ─── Go ──────────────────────────────────────────────────────────

// brokenGo is the package that says to the others whether they are broken now: from the first test on that
// begins, so nothing that a program prepares before it is. A program that the tests start is broken from
// its beginning: it gets the variable.
const brokenGo = `// Package agenitybroken is here for a moment: Agenity looks whether the new tests notice anything.
package agenitybroken

import (
	"os"
	"sync"
	"sync/atomic"
)

const now = "AGENITY_BROKEN_NOW"

var (
	vars []func()
	once sync.Once
	is   atomic.Bool
)

func Begin() {
	if os.Getenv("` + brokenAs + `") == "" {
		return
	}
	once.Do(func() {
		_ = os.Setenv(now, "1")
		is.Store(true)
		for _, one := range vars {
			one()
		}
	})
}

func On() bool { return is.Load() || os.Getenv(now) != "" }

func Breaks() {
	if os.Getenv("` + brokenAs + `") != "` + quietly + `" {
		Always()
	}
}

func Always() { panic("` + brokenWords + `") }

func Has(one func()) { vars = append(vars, one) }

func Zero[T any](p *T) { var none T; *p = none }
`

const (
	brokenAs = "AGENITY_BROKEN" // the variable that says how
	loudly   = "loud"
	quietly  = "quiet"
	goPart   = "agenitybroken" // the name of that package, and of its folder in each module
)

var moduleLine = regexp.MustCompile(`(?m)^\s*module\s+"?([^\s"]+)`)

// moduleOf is the folder of the module of a Go file and its name, "" where there is none.
func moduleOf(all map[string]string, name string) (dir, module string) {
	for dir = path.Dir(name); ; dir = path.Dir(dir) {
		if m := moduleLine.FindStringSubmatch(all[path.Join(dir, "go.mod")]); m != nil {
			return dir, m[1]
		}
		if dir == "." {
			return "", ""
		}
	}
}

func breakGo(all map[string]string, tests map[string]bool) map[string]string {
	broken := map[string]string{}
	for name, text := range all {
		if stackOf(name) != Go || !product(name) && !tests[name] {
			continue
		}
		dir, module := moduleOf(all, name)
		if module == "" {
			continue
		}
		now := breakGoFile(text, module+"/"+goPart, tests[name])
		if now == "" {
			continue
		}
		broken[name] = now
		broken[path.Join(dir, goPart, goPart+".go")] = brokenGo
	}
	return broken
}

// comesIn is a text that comes in at a place, over so many bytes of what stands there.
type comesIn struct {
	at, over int
	text     string
}

// breakGoFile is "" when nothing in a file can be broken.
func breakGoFile(text, part string, ofTests bool) string {
	set, f := goFile(text)
	if f == nil {
		return ""
	}
	at := func(p token.Pos) int { return set.Position(p).Offset }
	testing := ""
	for _, one := range f.Imports {
		if one.Path.Value == `"testing"` {
			testing = "testing"
			if one.Name != nil {
				testing = one.Name.Name
			}
		}
	}
	if !ofTests && testing != "" { // it helps the tests
		return ""
	}
	var all []comesIn
	begins := func(kind *ast.FuncType, body *ast.BlockStmt) {
		if kind.Params == nil || len(kind.Params.List) != 1 || len(kind.Params.List[0].Names) > 1 || body == nil {
			return
		}
		one := kind.Params.List[0]
		star, is := one.Type.(*ast.StarExpr)
		if !is {
			return
		}
		of, is := star.X.(*ast.SelectorExpr)
		if from, named := of, is; !named || !isIdent(from.X, testing) || of.Sel.Name != "T" && of.Sel.Name != "F" {
			return
		}
		name := "agenityT"
		switch {
		case len(one.Names) == 0:
			all = append(all, comesIn{at(one.Type.Pos()), 0, name + " "})
		case one.Names[0].Name == "_":
			all = append(all, comesIn{at(one.Names[0].Pos()), len("_"), name})
		default:
			name = one.Names[0].Name
		}
		all = append(all, comesIn{at(body.Lbrace) + 1, 0, fmt.Sprintf(" %s.Begin(); defer func() { if agenityR := recover(); agenityR != nil { %s.Fatalf(\"%%v\", agenityR) } }();", goPart, name)})
	}
	var vars []string
	for _, decl := range f.Decls {
		if gen, is := decl.(*ast.GenDecl); is && gen.Tok == token.VAR && !ofTests {
			for _, spec := range gen.Specs {
				for _, name := range spec.(*ast.ValueSpec).Names {
					if name.Name != "_" {
						vars = append(vars, fmt.Sprintf("%s.Zero(&%s)", goPart, name.Name))
					}
				}
			}
		}
		fn, is := decl.(*ast.FuncDecl)
		if !is || fn.Body == nil {
			continue
		}
		if ofTests {
			if fn.Recv == nil && goTest.MatchString(fn.Name.Name) {
				begins(fn.Type, fn.Body)
			}
			continue
		}
		does := fmt.Sprintf(" if %s.On() { %s.Always() };", goPart, goPart)
		if ends, fits := returnsNothing(text, at, fn); fits {
			does = fmt.Sprintf(" if %s.On() { %s.Breaks(); %s };", goPart, goPart, ends)
		}
		all = append(all, comesIn{at(fn.Body.Lbrace) + 1, 0, does})
	}
	if ofTests {
		ast.Inspect(f, func(n ast.Node) bool {
			if fn, is := n.(*ast.FuncLit); is {
				begins(fn.Type, fn.Body)
			}
			return true
		})
	}
	if len(all)+len(vars) == 0 {
		return ""
	}
	all = append(all, comesIn{at(f.Name.End()), 0, fmt.Sprintf("; import %s %q", goPart, part)})
	slices.SortStableFunc(all, func(a, b comesIn) int { return b.at - a.at })
	for _, one := range all {
		text = text[:one.at] + one.text + text[one.at+one.over:]
	}
	if len(vars) > 0 {
		text += fmt.Sprintf("\nfunc init() { %s.Has(func() { %s }) }\n", goPart, strings.Join(vars, "; "))
	}
	return text
}

func isIdent(e ast.Expr, name string) bool {
	is, ok := e.(*ast.Ident)
	return ok && name != "" && is.Name == name
}

// returnsNothing is the line with which a function ends at once with nothing in its hands. It is not
// there for the few that have a parameter with the name of a type that they give back.
func returnsNothing(text string, at func(token.Pos) int, fn *ast.FuncDecl) (string, bool) {
	if fn.Type.Results == nil || len(fn.Type.Results.List) == 0 || len(fn.Type.Results.List[0].Names) > 0 {
		return "return", true
	}
	taken := map[string]bool{}
	for _, list := range []*ast.FieldList{fn.Recv, fn.Type.Params} {
		if list != nil {
			for _, field := range list.List {
				for _, name := range field.Names {
					taken[name.Name] = true
				}
			}
		}
	}
	var all []string
	for _, one := range fn.Type.Results.List {
		fits := true
		ast.Inspect(one.Type, func(n ast.Node) bool {
			if name, is := n.(*ast.Ident); is && taken[name.Name] {
				fits = false
			}
			return fits
		})
		if !fits || taken["new"] {
			return "", false
		}
		all = append(all, "*new("+text[at(one.Type.Pos()):at(one.Type.End())]+")")
	}
	return "return " + strings.Join(all, ", "), true
}

// goNews are the names of the constants, the types and their fields that a change brings or changes. No
// function has them, so nothing here breaks them.
func goNews(was, is string) map[string]bool {
	before, news := goNamed(was), map[string]bool{}
	for name, says := range goNamed(is) {
		if old, had := before[name]; !had || old != says {
			news[name] = true
		}
	}
	return news
}

func goNamed(text string) map[string]string {
	all := map[string]string{}
	set, f := goFile(text)
	if f == nil {
		return all
	}
	says := func(n ast.Node) string {
		return hashed(text[set.Position(n.Pos()).Offset:set.Position(n.End()).Offset])
	}
	for _, decl := range f.Decls {
		gen, is := decl.(*ast.GenDecl)
		if !is || gen.Tok != token.CONST && gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			switch spec := spec.(type) {
			case *ast.ValueSpec:
				for _, name := range spec.Names {
					all[name.Name] = says(gen) // one of them can count on from the one above
				}
			case *ast.TypeSpec:
				all[spec.Name.Name] = says(spec)
				if its, is := spec.Type.(*ast.StructType); is {
					for _, field := range its.Fields.List {
						for _, name := range field.Names {
							all[name.Name] = says(field)
						}
					}
				}
			}
		}
	}
	return all
}

// goMentions says whether a test names one of these.
func goMentions(text, test string, names map[string]bool) (does bool) {
	if len(names) == 0 {
		return false
	}
	_, f := goFile(text)
	if f == nil {
		return false
	}
	for _, fn := range functionsOf(f) {
		if fn.Name.Name == test {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if name, is := n.(*ast.Ident); is && names[name.Name] {
					does = true
				}
				return !does
			})
		}
	}
	return does
}

// ─── Python ──────────────────────────────────────────────────────

// brokenPython stands in the place of each module. Its fault is none that a test expects: whoever waits
// for any Exception does not get it. It says that it was loaded, see madeOf.
const brokenPython = `"""` + brokenWords + `"""


class AgenityBroken(BaseException):
    pass


def _breaks(*args, **more):
    raise AgenityBroken("` + brokenWords + `")


class _Nothing:
    __call__ = __iter__ = __next__ = __len__ = __bool__ = __contains__ = __getitem__ = _breaks
    __enter__ = __aenter__ = __await__ = __aiter__ = __int__ = __float__ = __index__ = _breaks
    __eq__ = __ne__ = __str__ = __format__ = __lt__ = __le__ = __gt__ = __ge__ = __add__ = __radd__ = _breaks

    __hash__ = object.__hash__

    def __mro_entries__(self, bases):
        return (object,)

    def __getattr__(self, name):
        return __getattr__(name)


def __getattr__(name):
    if name.startswith("__") and name.endswith("__"):
        raise AttributeError(name)
    return _Nothing()


print("` + pythonLoaded + `" + __name__, flush=True)
`

const pythonLoaded = brokenWords + ": "

func breakPython(all map[string]string) map[string]string {
	broken := map[string]string{}
	for name, text := range all {
		if stackOf(name) == Python && product(name) && strings.TrimSpace(maskPython(text)) != "" {
			broken[name] = brokenPython
		}
	}
	return broken
}

// ─── TypeScript and JavaScript ───────────────────────────────────

const (
	loudWeb = "const agenityBreaks = () => { throw new Error('" + brokenWords + "') };\n" +
		"const agenityBroken = () => new Proxy(function () {}, { apply: agenityBreaks, construct: agenityBreaks, get: agenityBreaks, set: agenityBreaks, has: agenityBreaks, ownKeys: agenityBreaks });\n"
	loudCommon = loudWeb + "module.exports = new Proxy(function () {}, { apply: agenityBreaks, construct: agenityBreaks,\n" +
		"  get: (of, name) => (typeof name === 'symbol' || name === '__esModule' || name === 'then' || name === 'prototype' ? of[name] : agenityBroken()) });\n"
	quietCommon = "module.exports = new Proxy(function () {}, { get: (of, name) => (typeof name === 'symbol' || name === '__esModule' || name === 'then' || name === 'prototype' ? of[name] : function () {}) });\n"
)

// brokenParts are the files that are a part of a page, loud and quiet.
var brokenParts = map[string][2]string{
	".svelte": {"<script>\n\tthrow new Error('" + brokenWords + "');\n</script>\n", "\n"},
	".vue":    {"<script setup>\nthrow new Error('" + brokenWords + "')\n</script>\n<template><i></i></template>\n", "<template><i></i></template>\n"},
	".astro":  {"---\nthrow new Error('" + brokenWords + "');\n---\n", "\n"},
}

var configText = regexp.MustCompile(`(^|/)(package\.json|[\w.-]+\.config\.\w+|vitest\.workspace\.\w+)$`)

func breakWeb(all map[string]string, how string) map[string]string {
	settings := ""
	for name, text := range all {
		if configText.MatchString(name) {
			settings += text + "\n"
		}
	}
	broken := map[string]string{}
	for name, text := range all {
		stem := strings.TrimSuffix(path.Base(name), path.Ext(name))
		if stackOf(name) != Web || !product(name) || configText.MatchString(name) ||
			stem != "index" && regexp.MustCompile(`/`+regexp.QuoteMeta(stem)+`(\.\w+)?['"\s]`).MatchString(settings) { // the runner itself needs it
			continue
		}
		if parts, is := brokenParts[path.Ext(name)]; is {
			broken[name] = parts[0]
			if how == quietly {
				broken[name] = parts[1]
			}
			continue
		}
		broken[name] = brokenWeb(text, how)
	}
	return broken
}

var (
	exported   = regexp.MustCompile(`(?:^|[^\w$.])export\s+(default\s+)?(?:(async\s+)?(function)\s*\*?\s*([\w$]+)?|(?:abstract\s+)?(class)(?:\s+([\w$]+))?|(const|let|var)\s+(?:enum\s+)?|(enum)\s+([\w$]+))`)
	defaults   = regexp.MustCompile(`(?:^|[^\w$.])export\s+default\b`)
	exportList = regexp.MustCompile(`(?:^|[^\w$.])(export\s*(?:\{([^}]*)\}|\*(?:\s*as\s+[\w$]+)?))\s*(from\s*['"])?`)
	exportType = regexp.MustCompile(`^type\s+[\w$]|^$`)
	isCallable = regexp.MustCompile(`^[^=;]*(?:=>[^=;]*)?=\s*(?:async\s*)?(?:function\b|class\b|\([^)]*\)\s*(?::[^=;]+)?=>|[\w$]+\s*=>|<)`)
	common     = regexp.MustCompile(`(?:^|[^\w$.])(?:module\s*\.\s*exports|exports\s*\.\s*[\w$]+\s*=)`)
	oneWord    = regexp.MustCompile(`^[\w$]+`)
)

// brokenWeb is a module with the same names as this one, none of which works any more.
func brokenWeb(text, how string) string {
	masked := maskWeb(text)
	names, order, kept := map[string]bool{}, []string(nil), "" // whether each is a function
	add := func(name string, callable bool) {
		if _, is := names[name]; !is && name != "" {
			order = append(order, name)
			names[name] = callable
		}
	}
	for _, m := range exported.FindAllStringSubmatchIndex(masked, -1) {
		part := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return masked[m[2*i]:m[2*i+1]]
		}
		switch {
		case part(1) != "":
			if part(3)+part(5) != "" {
				add("default", true)
			}
		case part(3) != "":
			add(part(4), true)
		case part(5) != "":
			add(part(6), true)
		case part(8) != "":
			add(part(9), false)
		default:
			rest := masked[m[1]:]
			if rest != "" && (rest[0] == '{' || rest[0] == '[') {
				for one := range strings.SplitSeq(strings.Trim(rest[:closes(rest, 0)], "{}[] \n"), ",") {
					if _, as, is := strings.Cut(one, ":"); is {
						one = as
					}
					add(oneWord.FindString(strings.TrimLeft(one, ". \t\n")), false)
				}
				continue
			}
			name := oneWord.FindString(rest)
			add(name, isCallable.MatchString(rest[len(name):min(len(rest), len(name)+2000)]))
		}
	}
	if defaults.MatchString(masked) {
		add("default", false)
	}
	for _, m := range exportList.FindAllStringSubmatchIndex(masked, -1) {
		if m[6] >= 0 { // it hands on what another module has, and that one is broken itself
			quote := masked[m[7]-1 : m[7]]
			if end := strings.Index(masked[m[7]:], quote); end >= 0 {
				kept += text[m[2]:m[7]+end+1] + ";\n"
			}
			continue
		}
		if m[4] < 0 {
			continue
		}
		for one := range strings.SplitSeq(masked[m[4]:m[5]], ",") {
			if one = strings.TrimSpace(one); exportType.MatchString(one) {
				continue
			}
			if at := strings.LastIndex(one, " as "); at >= 0 {
				one = strings.TrimSpace(one[at+4:])
			}
			add(oneWord.FindString(one), regexp.MustCompile(`(?:function\s*\*?|class)\s+`+regexp.QuoteMeta(oneWord.FindString(one))+`\b`).MatchString(masked))
		}
	}
	if len(order) == 0 && kept == "" {
		switch {
		case !common.MatchString(masked):
			return "export {};\n"
		case how == quietly:
			return quietCommon
		}
		return loudCommon
	}
	made := kept
	if how != quietly {
		made = loudWeb + kept
	}
	for _, name := range order {
		is := "agenityBroken()"
		if how == quietly {
			is = map[bool]string{true: "function () {}", false: "undefined"}[names[name]]
		}
		if name == "default" {
			made += "const agenityDefault = " + is + ";\nexport default agenityDefault;\n"
		} else {
			made += "export const " + name + " = " + is + ";\n"
		}
	}
	return made
}
