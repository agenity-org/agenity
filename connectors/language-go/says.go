package languagego

import (
	"bufio"
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// What the programs of Go write: errors, numbers, findings and the lines that ran.

var signs = []kits.Sign{
	// gofmt, as the command of Agenity writes it
	{Is: regexp.MustCompile(`^(\S+\.go: not in the form of gofmt)$`)},
	// go test: --- FAIL: TestA (0.00s), and below it a_test.go:3: ...
	{Is: regexp.MustCompile(`^\s*--- FAIL: (\S+)`), Next: regexp.MustCompile(`^\s+(\w\S*_test\.go:\d+: .+)$`), Within: 40,
		Put: func(is, next []string) string { return is[1] + ": " + next[1] }},
	{Is: regexp.MustCompile(`^(panic: .+)$`)},
	// go build, go vet: ./a.go:3:5: ...
	{Is: regexp.MustCompile(`^(?:vet: )?((?:\./)?\w\S*\.go:\d+(?::\d+)?: .+)$`)},
}

var summaries = []kits.Summary{
	{Tool: part, Line: regexp.MustCompile(`^\s*--- (PASS|FAIL|SKIP): \S+ \([\d.]+s\)$`), Reads: one},
	{Tool: part, Line: regexp.MustCompile(`^\{.*"Action":"(pass|fail|skip)".*"Test":"`), Reads: one},
	{Tool: "gotestsum", Line: regexp.MustCompile(`^DONE (?:\d+ runs, )?(\d+ tests?.*) in [\d.]+s$`), Reads: func(found []string, r *kits.Ran) bool {
		had := r.Skipped
		r.Counts(found[1])
		r.Run = max(0, r.Run-(r.Skipped-had)) // those that were skipped are in its number
		return true
	}},
}

func one(found []string, r *kits.Ran) bool {
	r.Add(strings.ToLower(found[1]), 1)
	return true
}

var linters = []kits.Linter{
	{Tool: "golangci-lint", Files: regexp.MustCompile(`(^|/)\.golangci\.\w+$`), Called: regexp.MustCompile(`\bgolangci-lint run\b`), Last: regexp.MustCompile(`^(\d+) issues[:.]$`)},
	{Tool: "go-vet", Called: regexp.MustCompile(`\bgo vet\b`), Last: regexp.MustCompile(`^(?:vet: )?\S+\.go:\d+:\d+: (\D)`), Near: true},
}

var goBlock = regexp.MustCompile(`^(.+):(\d+)\.\d+,(\d+)\.\d+ \d+ (\d+)$`)

func covered(text []byte, ran kits.LineRan) {
	for lines := bufio.NewScanner(bytes.NewReader(text)); lines.Scan(); {
		if one := goBlock.FindStringSubmatch(lines.Text()); one != nil {
			from, _ := strconv.Atoi(one[2])
			to, _ := strconv.Atoi(one[3])
			ran(one[1], from, to, one[4] != "0")
		}
	}
}

// ofFile has the functions of a Go file, counted as gocyclo does it: one that stands in another one belongs to that.
func ofFile(text []byte) (all []kits.Function) {
	file, _ := parser.ParseFile(token.NewFileSet(), "", text, parser.SkipObjectResolution)
	if file == nil {
		return nil
	}
	for _, d := range file.Decls {
		f, is := d.(*ast.FuncDecl)
		if !is || f.Body == nil {
			continue
		}
		one := kits.Function{Name: f.Name.Name, Ways: 1}
		if f.Recv != nil && len(f.Recv.List) > 0 {
			of := f.Recv.List[0].Type
			if star, is := of.(*ast.StarExpr); is {
				of = star.X
			}
			if name, is := of.(*ast.Ident); is {
				one.Name = name.Name + "." + one.Name
			}
		}
		ast.Inspect(f.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
				one.Ways++
			case *ast.CaseClause:
				if n.List != nil {
					one.Ways++
				}
			case *ast.CommClause:
				if n.Comm != nil {
					one.Ways++
				}
			case *ast.BinaryExpr:
				if n.Op == token.LAND || n.Op == token.LOR {
					one.Ways++
				}
			}
			return true
		})
		all = append(all, one)
	}
	return all
}
