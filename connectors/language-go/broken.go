package languagego

import (
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// A program that is broken on purpose, for the tests that are new (docs/adr/0049, 4). All of it still builds: whatever a test asks of it ends with a
// fault, and in a second try it does nothing and says nothing.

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

func Always() { panic("` + kits.BrokenWords + `") }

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

func breaks(p kits.Program) []kits.Broken {
	files := map[string]string{}
	for name, text := range p.Texts {
		if !isSource(name) || !p.Product(name) && !p.Tests[name] {
			continue
		}
		dir, module := moduleOf(p.Texts, name)
		if module == "" {
			continue
		}
		now := breakGoFile(text, module+"/"+goPart, p.Tests[name])
		if now == "" {
			continue
		}
		files[name] = now
		files[path.Join(dir, goPart, goPart+".go")] = brokenGo
	}
	return []kits.Broken{{Files: files, Env: brokenAs + "=" + loudly}, {Files: files, Env: brokenAs + "=" + quietly}}
}

// comesIn is a text that comes in at a place, over so many bytes of what stands there.
type comesIn struct {
	at, over int
	text     string
}

// breakGoFile is "" when nothing in a file can be broken.
func breakGoFile(text, part string, ofTests bool) string {
	set, f := parsed(text)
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
			if fn.Recv == nil && named.MatchString(fn.Name.Name) {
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

// news are the names of the constants, the types and their fields that a change brings or changes. No
// function has them, so nothing here breaks them.
func news(was, is string) map[string]bool {
	before, all := names(was), map[string]bool{}
	for name, says := range names(is) {
		if old, had := before[name]; !had || old != says {
			all[name] = true
		}
	}
	return all
}

func names(text string) map[string]string {
	all := map[string]string{}
	set, f := parsed(text)
	if f == nil {
		return all
	}
	says := func(n ast.Node) string {
		return kits.Hashed(text[set.Position(n.Pos()).Offset:set.Position(n.End()).Offset])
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

// mentions says whether a test names one of these.
func mentions(text, test string, names map[string]bool) (does bool) {
	if len(names) == 0 {
		return false
	}
	_, f := parsed(text)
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

// spares: nothing breaks a constant, a type or a field that the change brings, so a test that names one of them can stay green.
func spares(p kits.Program, news map[string]bool) func(one kits.Test) bool {
	return func(one kits.Test) bool { return mentions(p.Texts[one.File], one.Name, news) }
}
