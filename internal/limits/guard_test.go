package limits

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
)

// Every number with a name in the program has its place: it steers the work and is a limit that a person can change, or it is technical
// and stands in technical.tsv with its value. A number of its own in the code is red here (docs/adr/0080).
//
//	TECHNICAL=write go test ./internal/limits -run EveryNumber
//
// writes the list anew, with what the comments in the code say of each new one.
func TestEveryNumberHasItsPlace(t *testing.T) {
	found := numbers(t, "../..")
	if len(found) < 300 { // else this looks at the wrong folder and is always green
		t.Fatalf("only %d numbers were found", len(found))
	}
	known := map[string]Number{}
	for _, one := range Technical() {
		if one.What == "" {
			t.Errorf("%s %s: what it is stands nowhere", one.Where, one.Name)
		}
		known[one.Where+" "+one.Name] = one
	}
	if os.Getenv("TECHNICAL") == "write" {
		write(t, found, known)
		return
	}
	var add, change, gone []string
	for _, key := range slices.Sorted(maps.Keys(found)) {
		one, was := found[key], known[key]
		if delete(known, key); was.Name == "" {
			add = append(add, one.line())
		} else if was.Value != one.Value {
			change = append(change, was.line()+"   it is "+one.Value+" now")
		}
	}
	for _, one := range known {
		if its := strings.Split(one.Where, "/"); its[0] == "connectors" {
			if _, err := os.Stat(filepath.Join("../..", its[0], its[1])); err != nil {
				continue // a connector can be taken away with its folder
			}
		}
		gone = append(gone, one.line())
	}
	if len(add) > 0 {
		t.Errorf("%d numbers have no place. What steers the work (how often, how many, how long, how much) belongs into the register, internal/limits/register.go: "+
			"there a person sees it under Rules and can change it, and the code reads it where it counts. What is only technical gets its line in "+
			"internal/limits/technical.tsv:\n%s", len(add), strings.Join(add, "\n"))
	}
	if len(change) > 0 {
		t.Errorf("internal/limits/technical.tsv says something else than the code:\n%s", strings.Join(change, "\n"))
	}
	if len(gone) > 0 {
		t.Errorf("these are in the code no more, and go from internal/limits/technical.tsv:\n%s", strings.Join(slices.Sorted(slices.Values(gone)), "\n"))
	}
}

// Every limit is read by the program: one that nothing reads would be a number on the page that changes nothing.
func TestEveryLimitIsRead(t *testing.T) {
	names, read := map[string]bool{}, map[string]bool{}
	for _, file := range parsed(t, token.NewFileSet(), ".")["."] {
		ast.Inspect(file, func(n ast.Node) bool {
			if v, is := n.(*ast.ValueSpec); is {
				if of, is := v.Type.(*ast.Ident); is && of.Name == "ID" {
					names[v.Names[0].Name] = true
				}
			}
			return true
		})
	}
	if len(names) != len(Register) {
		t.Fatalf("%d names for %d limits", len(names), len(Register))
	}
	for _, files := range parsed(t, token.NewFileSet(), "../..") {
		for _, file := range files {
			ast.Inspect(file, func(n ast.Node) bool {
				if s, is := n.(*ast.SelectorExpr); is {
					if of, is := s.X.(*ast.Ident); is && of.Name == "limits" {
						read[s.Sel.Name] = true
					}
				}
				return true
			})
		}
	}
	for name := range names {
		if !read[name] {
			t.Errorf("nothing reads limits.%s", name)
		}
	}
}

// The guard finds what it is for, and leaves alone what is no number of its own.
func TestTheGuardSeesANumber(t *testing.T) {
	dir := t.TempDir()
	code := `package work

import "time"

// mostTries is how often it is tried.
const mostTries = 3

const (
	first = iota
	second
)

const (
	waits = 90 * time.Second // for an answer
	big   = 64 << 10
	both  = 2*mostTries + 1
	name  = "three"
	same  = other.Number
)

var pace = struct{ Look time.Duration }{Look: 2 * time.Minute}

var level = map[string]int{"read": 1}

func (w *worker) goes() {
	const inVain = 4
	most, none, text := 7, 0, "7"
}
`
	if err := os.MkdirAll(filepath.Join(dir, "internal/work"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "internal/work/work.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, one := range numbers(t, dir) {
		got = append(got, one.line())
	}
	slices.Sort(got)
	want := []string{
		"internal/work\tbig\t64 KiB\tbig",
		"internal/work\tboth\t7\tboth",
		"internal/work\tlevel\tmap[string]int{\"read\": 1}\tlevel",
		"internal/work\tmostTries\t3\thow often it is tried",
		"internal/work\tpace\tstruct{ Look time.Duration }{Look: 2 * time.Minute}\tpace",
		"internal/work\twaits\t90 s\tfor an answer",
		"internal/work\tworker.goes.inVain\t4\tin vain",
		"internal/work\tworker.goes.most\t7\tmost",
	}
	if !slices.Equal(got, want) {
		t.Errorf("found:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func (n Number) line() string { return strings.Join([]string{n.Where, n.Name, n.Value, n.What}, "\t") }

func write(t *testing.T, found, known map[string]Number) {
	t.Helper()
	var all strings.Builder
	for _, line := range strings.SplitAfter(technical, "\n") {
		if strings.HasPrefix(line, "#") {
			all.WriteString(line)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(found)) {
		one := found[key]
		one.What = cmp.Or(known[key].What, one.What)
		all.WriteString(one.line() + "\n")
	}
	if err := os.WriteFile("technical.tsv", []byte(all.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// ─── reading the code ────────────────────────────────────────────

// parsed are the files of the program below a folder, by their package. What only tests use is no part of it.
func parsed(t *testing.T, set *token.FileSet, root string) map[string][]*ast.File {
	t.Helper()
	all := map[string][]*ast.File{}
	read := func(at string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(root, at)
		switch {
		case err != nil:
			return err
		case d.IsDir() && at != root && (strings.Contains(d.Name(), "test") || strings.HasPrefix(d.Name(), "standin") || d.Name() == "e2e" || rel == "internal/limits"):
			return fs.SkipDir
		case d.IsDir() || !strings.HasSuffix(at, ".go") || strings.HasSuffix(at, "_test.go"):
			return nil
		}
		file, err := parser.ParseFile(set, at, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err == nil {
			all[path.Dir(filepath.ToSlash(rel))] = append(all[path.Dir(filepath.ToSlash(rel))], file)
		}
		return err
	}
	tops := []string{filepath.Join(root, "internal"), filepath.Join(root, "cmd"), filepath.Join(root, "connectors")}
	if root == "." {
		tops = []string{root}
	}
	for _, top := range tops {
		if _, err := os.Stat(top); err != nil {
			continue
		}
		if err := filepath.WalkDir(top, read); err != nil {
			t.Fatal(err)
		}
	}
	return all
}

// named is a name that gets a value somewhere in the code.
type named struct {
	name  string // with the function that it is in
	value ast.Expr
	what  string
	own   bool // of the package: others count with it
}

// numbers are those with a name below a folder, by where they are and how they are called.
func numbers(t *testing.T, root string) map[string]Number {
	t.Helper()
	found, set := map[string]Number{}, token.NewFileSet()
	for where, files := range parsed(t, set, root) {
		var all []named
		for _, file := range files {
			all = append(all, namesIn(file)...)
		}
		c := counts{known: map[string]ast.Expr{}, asked: map[string]bool{}}
		for _, one := range all {
			if one.own {
				c.known[one.name] = one.value
			}
		}
		for _, one := range all {
			value := c.says(set, one)
			if value == "" {
				continue
			}
			is := Number{where, one.name, value, one.what}
			for n := 2; ; n++ { // one for each system can have the same name
				if was, there := found[where+" "+is.Name]; !there || was.Value == is.Value {
					break
				}
				is.Name = fmt.Sprint(one.name, " ", n)
			}
			if was := found[where+" "+is.Name]; was.Name == "" {
				found[where+" "+is.Name] = is
			}
		}
	}
	return found
}

func namesIn(file *ast.File) (all []named) {
	for _, d := range file.Decls {
		in := ""
		if f, is := d.(*ast.FuncDecl); is {
			if in = f.Name.Name + "."; f.Recv != nil && len(f.Recv.List) == 1 {
				in = receiver(f.Recv.List[0].Type) + in
			}
		}
		ast.Inspect(d, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.GenDecl:
				if (n.Tok == token.CONST || n.Tok == token.VAR) && !enumerates(n) {
					for _, spec := range n.Specs {
						v := spec.(*ast.ValueSpec)
						for i, name := range v.Names {
							if i < len(v.Values) && (in == "" || n.Tok == token.CONST || !trivial(v.Values[i])) {
								all = append(all, named{in + name.Name, v.Values[i], whatIs(name.Name, n, v), in == ""})
							}
						}
					}
				}
				return false
			case *ast.AssignStmt:
				if n.Tok == token.DEFINE && len(n.Lhs) == len(n.Rhs) {
					for i, name := range n.Lhs {
						if id, is := name.(*ast.Ident); is && !trivial(n.Rhs[i]) {
							all = append(all, named{in + id.Name, n.Rhs[i], words(id.Name), false})
						}
					}
				}
			}
			return true
		})
	}
	return all
}

func receiver(of ast.Expr) string {
	if star, is := of.(*ast.StarExpr); is {
		of = star.X
	}
	if id, is := of.(*ast.Ident); is {
		return id.Name + "."
	}
	return ""
}

// enumerates says that these are a list of names, which go.
func enumerates(d *ast.GenDecl) (does bool) {
	ast.Inspect(d, func(n ast.Node) bool {
		if id, is := n.(*ast.Ident); is && id.Name == "iota" {
			does = true
		}
		return !does
	})
	return does
}

// trivial is what a variable in a function begins with, and no number that somebody has chosen: nothing, one, none yet, or what is counted
// there.
func trivial(e ast.Expr) bool {
	plain := true
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit:
			plain = plain && n.Kind != token.CHAR && n.Kind != token.STRING
		case nil, *ast.BinaryExpr, *ast.ParenExpr, *ast.UnaryExpr:
		case *ast.SelectorExpr:
			of, is := n.X.(*ast.Ident)
			plain = plain && is && of.Name == "time"
			return false
		default:
			plain = false
		}
		return plain
	})
	if !plain || !hasNumber(e) {
		return true
	}
	if u, is := e.(*ast.UnaryExpr); is {
		e = u.X
	}
	l, is := e.(*ast.BasicLit)
	return is && slices.Contains([]string{"0", "1", "0.0", "1.0"}, l.Value)
}

func hasNumber(e ast.Expr) (has bool) {
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit:
			has = has || n.Kind == token.INT || n.Kind == token.FLOAT
		case *ast.FuncLit, *ast.IndexExpr, *ast.ArrayType:
			return false
		case *ast.CallExpr: // what is made of it is not the number, but int64(3) is
			of, is := n.Fun.(*ast.Ident)
			if sel, its := n.Fun.(*ast.SelectorExpr); its {
				of, is = sel.Sel, sel.Sel.Name == "Duration"
			}
			return is && (numeric[of.Name] || of.Name == "Duration")
		}
		return !has
	})
	return has
}

var numeric = map[string]bool{"int": true, "int8": true, "int16": true, "int32": true, "int64": true, "uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true, "byte": true, "float32": true, "float64": true}

// whatIs is what the code says of a name.
func whatIs(name string, d *ast.GenDecl, v *ast.ValueSpec) string {
	says := v.Comment.Text()
	if says == "" {
		says = v.Doc.Text()
	}
	if says == "" && len(d.Specs) == 1 {
		says = d.Doc.Text()
	}
	says = strings.Join(strings.Fields(says), " ")
	if end := regexp.MustCompile(`[.:;] `).FindStringIndex(says); end != nil {
		says = says[:end[0]]
	}
	for _, is := range []string{" is ", " are ", " "} {
		says = strings.TrimPrefix(says, name+is)
	}
	if says = strings.Trim(says, ".:;, "); len(says) < 4 {
		return words(name)
	}
	return says
}

func words(name string) string {
	var w strings.Builder
	for i, r := range name {
		if unicode.IsUpper(r) && i > 0 {
			w.WriteByte(' ')
		}
		w.WriteRune(unicode.ToLower(r))
	}
	return w.String()
}

// ─── what comes out ──────────────────────────────────────────────

// counts works out the numbers of a package.
type counts struct {
	known map[string]ast.Expr
	asked map[string]bool // now, so that nothing asks for itself
}

// says is a number as a person reads it, "" for what is none.
func (c counts) says(set *token.FileSet, of named) string {
	if !hasNumber(of.value) {
		return ""
	}
	if v, kind := c.is(of.value); v != nil {
		return inWords(v, kind, of.value)
	}
	var text bytes.Buffer
	if err := printer.Fprint(&text, set, of.value); err != nil {
		return ""
	}
	all := strings.Join(strings.Fields(text.String()), " ")
	if r := []rune(all); len(r) > shown { // a list: where it begins, and a sign that changes with the rest of it
		all = fmt.Sprintf("%s… %x", string(r[:shown]), sha256.Sum256([]byte(all)))[:len(string(r[:shown]))+len("… ")+8]
	}
	return all
}

// shown is how much of a list stands in technical.tsv.
const shown = 120

func (c counts) is(e ast.Expr) (v constant.Value, isTime bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind == token.INT || e.Kind == token.FLOAT {
			return constant.MakeFromLiteral(e.Value, e.Kind, 0), false
		}
	case *ast.ParenExpr:
		return c.is(e.X)
	case *ast.Ident:
		if at := c.known[e.Name]; at != nil && !c.asked[e.Name] {
			c.asked[e.Name] = true
			defer delete(c.asked, e.Name)
			return c.is(at)
		}
	case *ast.SelectorExpr:
		if of, is := e.X.(*ast.Ident); is && of.Name == "time" {
			if d, is := map[string]time.Duration{"Nanosecond": 1, "Microsecond": time.Microsecond, "Millisecond": time.Millisecond, "Second": time.Second, "Minute": time.Minute, "Hour": time.Hour}[e.Sel.Name]; is {
				return constant.MakeInt64(int64(d)), true
			}
		}
	case *ast.CallExpr:
		if len(e.Args) == 1 && hasNumber(e) {
			v, isTime = c.is(e.Args[0])
			if sel, is := e.Fun.(*ast.SelectorExpr); is && sel.Sel.Name == "Duration" {
				isTime = true
			}
			return v, isTime
		}
	case *ast.UnaryExpr:
		if v, isTime = c.is(e.X); v != nil && e.Op == token.SUB {
			return constant.UnaryOp(e.Op, v, 0), isTime
		}
	case *ast.BinaryExpr:
		x, one := c.is(e.X)
		y, two := c.is(e.Y)
		if x == nil || y == nil {
			return nil, false
		}
		switch op := e.Op; op {
		case token.SHL, token.SHR:
			if by, exact := constant.Uint64Val(constant.ToInt(y)); exact {
				return constant.Shift(constant.ToInt(x), op, uint(by)), one
			}
		case token.ADD, token.SUB, token.MUL, token.QUO:
			if op == token.QUO && x.Kind() == constant.Int && y.Kind() == constant.Int {
				op = token.QUO_ASSIGN // whole numbers
			}
			return constant.BinaryOp(x, op, y), (one || two) && !(e.Op == token.QUO && one && two)
		}
	}
	return nil, false
}

func inWords(v constant.Value, isTime bool, from ast.Expr) string {
	n, whole := constant.Int64Val(constant.ToInt(v))
	switch {
	case isTime && whole:
		for _, u := range []struct {
			of   time.Duration
			name string
		}{{24 * time.Hour, "d"}, {time.Hour, "h"}, {time.Minute, "min"}, {time.Second, "s"}, {time.Millisecond, "ms"}, {time.Microsecond, "µs"}} {
			if d := time.Duration(n); d != 0 && d%u.of == 0 && (u.name != "d" || d >= 2*u.of) {
				return fmt.Sprint(int64(d/u.of), " ", u.name)
			}
		}
	case whole && shifts(from):
		for _, u := range []struct {
			by   int
			name string
		}{{30, "GiB"}, {20, "MiB"}, {10, "KiB"}} {
			if n != 0 && n%(1<<u.by) == 0 {
				return fmt.Sprint(n>>u.by, " ", u.name)
			}
		}
	}
	if whole {
		return strconv.FormatInt(n, 10)
	}
	f, _ := constant.Float64Val(v)
	return strconv.FormatFloat(f, 'g', -1, 64)
}

func shifts(e ast.Expr) (does bool) {
	ast.Inspect(e, func(n ast.Node) bool {
		b, is := n.(*ast.BinaryExpr)
		does = does || is && b.Op == token.SHL
		return !does
	})
	return does
}
