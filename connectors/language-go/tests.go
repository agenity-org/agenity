package languagego

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// Which tests a file has, and whether it can be read at all. It is read with the parser of Go itself.

var named = regexp.MustCompile(`^(Test|Fuzz|Example)($|[^a-z])`)

// parsed is a file as the parser of Go reads it, nil when it cannot.
func parsed(text string) (*token.FileSet, *ast.File) {
	set := token.NewFileSet()
	f, err := parser.ParseFile(set, "", text, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, nil
	}
	return set, f
}

// reads says whether `go test` takes a file at all: its name, its folder and its build tags decide.
func reads(name, text string) bool {
	for _, folder := range strings.Split(path.Dir(name), "/") {
		if folder == "testdata" || folder != "." && strings.HasPrefix(folder, ".") || strings.HasPrefix(folder, "_") {
			return false
		}
	}
	on := build.Default
	on.CgoEnabled = true
	on.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(text)), nil }
	is, err := on.MatchFile("", path.Base(name))
	return is && err == nil
}

func testsOf(name, text string) (all []kits.Test) {
	set, f := parsed(text)
	if f == nil {
		return nil // the check says no to such a file
	}
	takes := reads(name, text)
	for _, fn := range functionsOf(f) {
		if fn.Recv != nil || !named.MatchString(fn.Name.Name) || fn.Name.Name == "TestMain" { // that one decides about all others, see mainParts
			continue
		}
		one := kits.Test{File: name, Name: fn.Name.Name, Same: kits.Hashed(text[set.Position(fn.Body.Pos()).Offset:set.Position(fn.Body.End()).Offset])}
		if !takes {
			one.Off = append(one.Off, "go test does not read this file")
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, is := n.(*ast.CallExpr)
			if !is {
				return true
			}
			if s, is := call.Fun.(*ast.SelectorExpr); is && slices.Contains([]string{"Skip", "Skipf", "SkipNow"}, s.Sel.Name) {
				one.Off = append(one.Off, "t."+s.Sel.Name)
			}
			return true
		})
		all = append(all, one)
	}
	return all
}

// functionsOf are those of a file of Go that have a body.
func functionsOf(f *ast.File) (all []*ast.FuncDecl) {
	for _, d := range f.Decls {
		if fn, is := d.(*ast.FuncDecl); is && fn.Body != nil {
			all = append(all, fn)
		}
	}
	return all
}

func mainParts(text string, _ kits.Work) map[string]string {
	set, f := parsed(text)
	if f == nil {
		return nil
	}
	for _, fn := range functionsOf(f) {
		if fn.Recv == nil && fn.Name.Name == "TestMain" {
			return map[string]string{"TestMain": text[set.Position(fn.Pos()).Offset:set.Position(fn.End()).Offset]}
		}
	}
	return nil
}

// unread: go test takes the file, and nobody can read it. The check says so, and nothing else is to be said about it.
func unread(name, text string) bool {
	_, f := parsed(text)
	return f == nil && reads(name, text)
}
