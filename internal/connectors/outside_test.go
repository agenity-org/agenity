package connectors

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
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
)

// What somebody else makes, or what could be exchanged for another product, is a connector (docs/PLUGINS.md, "What is not a
// connector"). This test reads the code of the daemon and finds by itself each program that it starts and each address outside that
// it knows. One that has no line in testdata/outside.tsv is red, and so is a line for one that is gone. What lies in
// connectors/<id>/ is always right.
//
// It does not see what a program does that it starts, or which libraries are built in. Where a whole package is made for one
// product, a person adds the line "made for <product>", and it holds as long as the code there says that name.

// stillToMove is how many lines are "to move". It only falls: with each tool that became a connector, write the new number here.
const stillToMove = 59

const ourModule = "github.com/agenity-org/agenity/"

// notOfTheDaemon is no code of the daemon: tests and what only they use, what is built from others, and texts of licences.
var notOfTheDaemon = regexp.MustCompile(`(^|/)(testdata|target|licences|standin|equivalence|[a-z]*test)$`)

// starts are the functions that start or look for a program, and which argument names it.
var starts = map[string]int{"os/exec.Command": 0, "os/exec.CommandContext": 1, "os/exec.LookPath": 0, "os.StartProcess": 0,
	"syscall.Exec": 0, "syscall.ForkExec": 0, "syscall.StartProcess": 0, "golang.org/x/sys/unix.Exec": 0}

var (
	hosts = `((?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z])(?::\d+)?((?:/[\w.@+~-]+)*)`
	// withScheme is an address in a text, and hostAlone a text that is nothing but the name of a host or of an image.
	withScheme = regexp.MustCompile(`(?i)(?:://(?:[^\s/@"'<>]*@)?|\b(?:stuns?|turns?):)` + hosts)
	hostAlone  = regexp.MustCompile(`^\*?\.?` + hosts + `/?(?:[:@]\S*)?$`)
	ending     = regexp.MustCompile(`\.(com|org|io|dev|net|ai|app|cloud|co|cn|eu|us|de)$`) // of a host that stands alone: else each name of a file is one
	// ofMany are hosts at which the works of many lie. There the owner and the name belong to the address.
	ofMany = regexp.MustCompile(`^((raw\.)?github(usercontent)?\.com|huggingface\.co|(docker|ghcr|gcr|quay)\.io|storage\.googleapis\.com)$`)
	// noPlaceOutside are made-up hosts, our own ones, and names that only look like an address.
	noPlaceOutside = regexp.MustCompile(`(^|\.)example(\.(com|org|net))?$|\.(invalid|test|local|localhost|svc)$|^www\.w3\.org$|(^|\.)json-schema\.org$|(^|\.)kubernetes\.io$|^(agenity|chepherd)\.org$`)
	ours           = regexp.MustCompile(`^(github\.com|ghcr\.io)/(agenity-org|example)(/|$)`) // and the one of an example
)

// seen is one thing of somebody else: what it is, and the package, the folder or the file where it stands.
type seen struct{ what, where string }

// source is a piece of code that says what a variable, a field or an argument is.
type source struct {
	e         ast.Expr
	where, in string // the package, and the function there
	nth       int    // which of its values, when it is a call. -1: a function gives back all that this one gives
	first     bool   // the first one in it is meant
}

// argument is one of a function, and rest the one that takes all that are left.
type argument struct {
	fn   types.Object
	nth  int
	rest bool
}

// daemon is the code of the daemon, and what was found in it. The types are those of its own packages only: what comes from others
// has none, and nothing here needs them.
type daemon struct {
	root   string
	fset   *token.FileSet
	info   *types.Info
	pkgs   map[string]*types.Package
	files  map[string][]*ast.File
	gets   map[types.Object][]source // what a variable or a field can be
	gives  map[types.Object][]source // what a function gives back
	calls  map[types.Object][]source
	takes  map[types.Object]argument
	named  map[string][]types.Object // the functions of types, by their name
	starts map[types.Object]int      // variables that hold one of the functions in starts
	found  map[seen]string           // and where one of them stands
}

func (d *daemon) Import(name string) (*types.Package, error) {
	if dir, own := strings.CutPrefix(name, ourModule); own && d.read(dir) != nil {
		return d.pkgs[dir], nil
	}
	if d.pkgs[name] == nil {
		d.pkgs[name] = types.NewPackage(name, path.Base(name))
		d.pkgs[name].MarkComplete()
	}
	return d.pkgs[name], nil
}

// read reads the package in a folder, for every kind of computer at once.
func (d *daemon) read(dir string) *types.Package {
	if d.pkgs[dir] != nil {
		return d.pkgs[dir]
	}
	names, _ := filepath.Glob(filepath.Join(d.root, filepath.FromSlash(dir), "*.go"))
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		if f, err := parser.ParseFile(d.fset, name, nil, parser.SkipObjectResolution); err == nil { // else nothing builds
			d.files[dir] = append(d.files[dir], f)
		}
	}
	if len(d.files[dir]) == 0 {
		return nil
	}
	known := types.Config{Importer: d, Error: func(error) {}, FakeImportC: true, DisableUnusedImportCheck: true}
	d.pkgs[dir], _ = known.Check(ourModule+dir, d.fset, d.files[dir], d.info)
	return d.pkgs[dir]
}

// object is what a name means, and nil for what comes from others.
func (d *daemon) object(e ast.Expr) types.Object {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		return cmp.Or(origin(d.info.Uses[e]), origin(d.info.Defs[e]))
	case *ast.SelectorExpr:
		return origin(d.info.Uses[e.Sel])
	case *ast.IndexExpr:
		return d.object(e.X)
	}
	return nil
}

func origin(o types.Object) types.Object {
	switch o := o.(type) {
	case *types.Var:
		return o.Origin()
	case *types.Func:
		return o.Origin()
	}
	return o
}

// other is a name from a package of others, such as "os/exec.Command".
func (d *daemon) other(e ast.Expr) string {
	if s, ok := ast.Unparen(e).(*ast.SelectorExpr); ok {
		if x, ok := s.X.(*ast.Ident); ok {
			if p, ok := d.info.Uses[x].(*types.PkgName); ok {
				return p.Imported().Path() + "." + s.Sel.Name
			}
		}
	}
	return ""
}

// nameOf is the function that a piece of code belongs to.
func nameOf(decl ast.Decl) string {
	fn, ok := decl.(*ast.FuncDecl)
	if !ok {
		return "the package"
	}
	if fn.Recv != nil && len(fn.Recv.List) == 1 {
		return strings.Trim(types.ExprString(fn.Recv.List[0].Type), "*") + "." + fn.Name.Name
	}
	return fn.Name.Name
}

// learn notes what each name of a package gets, and who calls whom.
func (d *daemon) learn(dir string) {
	for _, f := range d.files[dir] {
		for _, decl := range f.Decls {
			in := nameOf(decl)
			if fn, ok := decl.(*ast.FuncDecl); ok {
				o := d.object(fn.Name)
				if d.function(o, fn.Type, fn.Body, dir, in); fn.Recv != nil {
					d.named[fn.Name.Name] = append(d.named[fn.Name.Name], o)
				}
			}
			gets := func(to, e ast.Expr, nth int) {
				o := d.object(to)
				if o == nil || e == nil {
					return
				}
				if lit, ok := ast.Unparen(e).(*ast.FuncLit); ok {
					d.function(o, lit.Type, lit.Body, dir, in)
					return
				}
				if n, ok := starts[d.other(e)]; ok {
					d.starts[o] = n
				}
				d.gets[o] = append(d.gets[o], source{e: e, where: dir, in: in, nth: nth})
			}
			all := func(to, from []ast.Expr) {
				for i := range to {
					if len(from) == len(to) {
						gets(to[i], from[i], 0)
					} else if len(from) == 1 {
						gets(to[i], from[0], i)
					}
				}
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.AssignStmt:
					all(n.Lhs, n.Rhs)
				case *ast.ValueSpec:
					var to []ast.Expr
					for _, name := range n.Names {
						to = append(to, name)
					}
					all(to, n.Values)
				case *ast.RangeStmt: // for _, name := range []string{"one", "another"}
					if list, ok := ast.Unparen(n.X).(*ast.CompositeLit); ok && n.Value != nil {
						for _, e := range list.Elts {
							gets(n.Value, e, 0)
						}
					}
				case *ast.CompositeLit:
					var its *types.Struct
					if t := d.info.Types[n].Type; t != nil {
						if p, ok := t.Underlying().(*types.Pointer); ok {
							t = p.Elem()
						}
						its, _ = t.Underlying().(*types.Struct)
					}
					for i, e := range n.Elts {
						if kv, ok := e.(*ast.KeyValueExpr); ok && its != nil {
							gets(kv.Key, kv.Value, 0)
						} else if its != nil && i < its.NumFields() {
							o := origin(its.Field(i))
							d.gets[o] = append(d.gets[o], source{e: e, where: dir, in: in})
						} else if ok && d.other(n.Type) == "os/exec.Cmd" && types.ExprString(kv.Key) == "Path" {
							d.program(source{e: kv.Value, where: dir, in: in})
						}
					}
				case *ast.CallExpr:
					if o := d.object(n.Fun); o != nil {
						d.calls[o] = append(d.calls[o], source{e: n, where: dir, in: in})
					}
				}
				return true
			})
		}
	}
}

// function notes the arguments of a function and what it gives back.
func (d *daemon) function(o types.Object, t *ast.FuncType, body *ast.BlockStmt, dir, in string) {
	if o == nil || body == nil {
		return
	}
	n := 0
	for _, f := range t.Params.List {
		_, rest := f.Type.(*ast.Ellipsis)
		for _, name := range f.Names {
			p := d.object(name)
			d.takes[p] = argument{o, n, rest}
			n++
		}
		n += min(1, max(0, 1-len(f.Names)))
	}
	ast.Inspect(body, func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			for i, e := range x.Results {
				if len(x.Results) == 1 {
					i = -1 // it can be a call that gives all of them
				}
				d.gives[o] = append(d.gives[o], source{e: e, where: dir, in: in, nth: i})
			}
		}
		return true
	})
}

// itself is the program of Agenity, which starts itself again for many things. It stands in a list of values like somebody's.
var itself = source{in: "Agenity"}

var itsNames = regexp.MustCompile(`^(agenity|chepherd|exe)$`) // the last one is /proc/self/exe

// found says whether there is more in a list than what was looked at before.
func found(all []source) bool {
	return slices.ContainsFunc(all, func(s source) bool { return s.e != nil || s == itself })
}

// program adds what is started: its name where the code says it, and else the place, because only the running program knows.
func (d *daemon) program(s source) {
	all := d.values(s, map[source]bool{})
	if !found(all) {
		all = []source{s}
	}
	for _, s := range all {
		if s.e == nil {
			continue
		}
		what := "program of " + types.ExprString(s.e) + " in " + s.in
		if name, known := d.text(s.e); known {
			if name = strings.Trim(path.Base(name), "{}"); itsNames.MatchString(name) {
				continue
			}
			what = "program " + name
		}
		d.add(what, s.where, s.e.Pos())
	}
}

func (d *daemon) text(e ast.Expr) (string, bool) {
	if v := d.info.Types[e].Value; v != nil && v.Kind() == constant.String {
		return constant.StringVal(v), true
	}
	if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING { // beside something of others
		s, err := strconv.Unquote(lit.Value)
		return s, err == nil
	}
	return "", false
}

// values follows an expression back to where its text stands, or to where nobody can follow it any more. An empty source in the
// answer stands for what was looked at before.
func (d *daemon) values(s source, been map[source]bool) (all []source) {
	s.e = ast.Unparen(s.e)
	if text, known := d.text(s.e); known {
		if text == "" {
			return nil
		}
		return []source{s}
	}
	if been[s] {
		return []source{{}}
	}
	been[s] = true
	also := func(e ast.Expr, first bool) []source {
		return d.values(source{e: e, where: s.where, in: s.in, first: first}, been)
	}
	switch e := s.e.(type) {
	case *ast.CompositeLit:
		if !s.first {
			break
		}
		if len(e.Elts) == 0 {
			return nil
		}
		return also(e.Elts[0], false)
	case *ast.IndexExpr:
		if at := d.info.Types[e.Index].Value; !s.first && at != nil && at.ExactString() == "0" {
			return also(e.X, true)
		}
	case *ast.SliceExpr:
		if s.first && e.Low == nil {
			return also(e.X, true)
		}
	case *ast.CallExpr:
		switch name := cmp.Or(d.other(e.Fun), types.ExprString(e.Fun)); {
		case name == "make":
			return nil
		case name == "append" || name == "slices.Concat":
			for i, a := range e.Args { // the first one that has something in it
				if all := also(a, i == 0 || name != "append" || e.Ellipsis.IsValid()); len(all) > 0 {
					return all
				}
			}
			return nil
		case name == "cmp.Or":
			for _, a := range e.Args {
				all = append(all, also(a, s.first)...)
			}
			return all
		case name == "os.Executable":
			return []source{itself}
		case name == "path/filepath.Join": // the name of the file is the last part
			if last := e.Args[len(e.Args)-1]; len(e.Args) > 1 {
				if _, known := d.text(last); known {
					return also(last, false)
				}
			}
		case name == "slices.Clone" || name == "slices.Delete" || name == "slices.DeleteFunc" || name == "path/filepath.Base" || name == "os/exec.LookPath",
			len(e.Args) == 1 && d.info.Types[e.Fun].IsType():
			return also(e.Args[0], s.first)
		}
		if all := d.results(d.object(e.Fun), s, been); len(all) > 0 {
			return all
		}
	case *ast.Ident, *ast.SelectorExpr:
		if types.ExprString(e) == "nil" {
			return nil
		}
		if all := d.given(d.object(e), s, been); len(all) > 0 {
			return all
		}
	}
	return []source{s}
}

// given follows what a variable, a field or an argument gets.
func (d *daemon) given(o types.Object, s source, been map[source]bool) (all []source) {
	if its, is := d.takes[o]; is {
		for _, c := range d.calls[its.fn] {
			if call := c.e.(*ast.CallExpr); its.nth < len(call.Args) {
				first := s.first && (!its.rest || call.Ellipsis.IsValid())
				all = append(all, d.values(source{e: call.Args[its.nth], where: c.where, in: c.in, first: first}, been)...)
			}
		}
	}
	var more []ast.Expr // what comes behind it: only when it can begin with nothing in it
	empty := false
	for _, from := range d.gets[o] {
		if call, ok := from.e.(*ast.CallExpr); ok && len(call.Args) > 1 && types.ExprString(call.Fun) == "append" && d.object(call.Args[0]) == o {
			if more == nil {
				more = call.Args[1:]
				s.where, s.in = from.where, from.in
			}
			continue
		}
		from.first = s.first
		its := d.values(from, been)
		all, empty = append(all, its...), empty || len(its) == 0
	}
	if s.first && (empty || len(all) == 0) && more != nil {
		all = append(all, d.values(source{e: more[0], where: s.where, in: s.in}, been)...)
	}
	return all
}

// results follows what a function gives back. Of an interface these are the functions of all types that have what it asks for.
func (d *daemon) results(o types.Object, s source, been map[source]bool) (all []source) {
	fns := []types.Object{o}
	if fn, ok := o.(*types.Func); ok && fn.Signature().Recv() != nil && types.IsInterface(fn.Signature().Recv().Type()) {
		fns = nil
		its := fn.Signature().Recv().Type().Underlying().(*types.Interface)
		for _, o := range d.named[fn.Name()] {
			if of := o.(*types.Func).Signature().Recv().Type(); types.Implements(of, its) || types.Implements(types.NewPointer(of), its) {
				fns = append(fns, o)
			}
		}
	}
	for _, o := range fns {
		for _, from := range d.gives[o] {
			if from.nth >= 0 && from.nth != s.nth {
				continue
			}
			if from.first = s.first; from.nth >= 0 {
				from.nth = 0
			} else {
				from.nth = s.nth
			}
			all = append(all, d.values(from, been)...)
		}
	}
	return all
}

func (d *daemon) add(what, where string, at token.Pos) {
	p := d.fset.Position(at)
	d.note(what, where, p.Filename, p.Line)
}

func (d *daemon) note(what, where, file string, line int) {
	if top, _, _ := strings.Cut(where, "/"); where != "connectors" && top != "cmd" && top != "internal" && where != path.Base(file) {
		return // it was read because the daemon uses it, and is a connector
	}
	if rel, err := filepath.Rel(d.root, file); err == nil {
		file = filepath.ToSlash(rel)
	}
	if one := (seen{what, where}); d.found[one] == "" {
		d.found[one] = fmt.Sprintf("%s:%d", file, line)
	}
}

// addresses are those in a text.
func addresses(text string) (all []string) {
	found := withScheme.FindAllStringSubmatch(text, -1)
	if at := hostAlone.FindStringSubmatch(text); at != nil && ending.MatchString(at[1]) {
		found = append(found, at)
	}
	for _, at := range found {
		host, rest := strings.ToLower(at[1]), strings.TrimRight(at[2], ".")
		if noPlaceOutside.MatchString(host) {
			continue
		}
		if ofMany.MatchString(host) && rest != "" {
			parts := strings.Split(rest, "/")
			host += strings.Join(parts[:min(3, len(parts))], "/")
		}
		if !ours.MatchString(host) {
			all = append(all, "address "+host)
		}
	}
	return all
}

// look finds the programs and the addresses in the code of a package.
func (d *daemon) look(dir string) {
	for _, f := range d.files[dir] {
		for _, decl := range f.Decls {
			in := nameOf(decl)
			ast.Inspect(decl, func(n ast.Node) bool {
				e, is := n.(ast.Expr)
				if _, imports := n.(*ast.ImportSpec); imports || !is {
					return !imports
				}
				if call, ok := e.(*ast.CallExpr); ok {
					at, starting := starts[d.other(call.Fun)]
					if o := d.object(call.Fun); !starting && o != nil {
						at, starting = d.starts[o]
					}
					if starting && at < len(call.Args) {
						d.program(source{e: call.Args[at], where: dir, in: in})
					}
					return true
				}
				_, operation := e.(*ast.BinaryExpr)
				_, literal := e.(*ast.BasicLit)
				if text, known := d.text(e); known && (operation || literal) {
					for _, what := range addresses(text) {
						d.add(what, dir, e.Pos())
					}
					return false
				}
				return true
			})
		}
	}
}

var (
	comments   = regexp.MustCompile(`(?m)^\s*(#|//).*$`)
	givesMoney = regexp.MustCompile(`"(url|funding)": *("[^"]*"|\[[^\]]*\])`) // the pages of makers, where one can thank them
	goesOn     = regexp.MustCompile(`\\\n`)
	isBuiltOf  = regexp.MustCompile(`(?m)^FROM +(?:--\S+ +)?(\S+)(?: +AS +(\S+))?`)
	installs   = regexp.MustCompile(`\b(npm|pip[0-9.]*|apt-get|microdnf|dnf|apk)((?: +-\S+)*) +(?:install|add)\b([^&|;\n]*)`)
	itsVersion = regexp.MustCompile(`(.)(@|==|\[).*$`)
	kindAndID  = regexp.MustCompile(`(?m)^kind: *(\w+)\nid: *([\w-]+)`)
	miseTool   = regexp.MustCompile(`(?m)^\[\[tools\.([^\]]+)\]\]`)
)

// shipped finds what stands in a file that is no Go: a part of the program, or what its image is built from.
func (d *daemon) shipped(name, where string) error {
	b, err := os.ReadFile(filepath.Join(d.root, filepath.FromSlash(name)))
	if err != nil {
		return err
	}
	text := comments.ReplaceAllString(string(b), "")
	if strings.HasPrefix(path.Base(name), "package-lock") {
		text = givesMoney.ReplaceAllStringFunc(text, func(s string) string { return strings.Repeat("\n", strings.Count(s, "\n")) })
	}
	with := text // each at its line
	add := func(what string) {
		_, it, _ := strings.Cut(what, " ")
		before, _, _ := strings.Cut(with, it)
		d.note(what, where, filepath.Join(d.root, filepath.FromSlash(name)), 1+strings.Count(before, "\n"))
	}
	for _, what := range addresses(text) {
		add(what)
	}
	for _, at := range kindAndID.FindAllStringSubmatch(text, -1) {
		add(at[1] + " " + at[2])
	}
	for _, at := range miseTool.FindAllStringSubmatch(text, -1) {
		add("tool " + strings.Trim(at[1], `"`))
	}
	if !strings.Contains(path.Base(name), "ontainerfile") && !strings.HasPrefix(path.Base(name), "Dockerfile") {
		return nil
	}
	text = goesOn.ReplaceAllString(regexp.MustCompile(`\n+`).ReplaceAllString(text, "\n"), " ")
	stage := map[string]bool{"scratch": true}
	for _, at := range isBuiltOf.FindAllStringSubmatch(text, -1) {
		if name, _, _ := strings.Cut(at[1], "@"); !stage[name] && !strings.Contains(name, "$") {
			if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
				name = name[:i]
			}
			add("image " + name)
		}
		stage[at[2]] = true
	}
	for _, at := range installs.FindAllStringSubmatch(text, -1) {
		from := map[string]string{"npm": "npm", "pip": "pip"}[strings.TrimRight(at[1], "0123456789.")]
		for _, one := range strings.Fields(at[3]) {
			if one = strings.Trim(one, `"'`); !strings.HasPrefix(one, "-") {
				add(cmp.Or(from, "package") + " " + itsVersion.ReplaceAllString(one, "$1"))
			}
		}
	}
	return nil
}

// outside finds everything of somebody else in the code of the daemon.
func outside(root string, builds ...string) (*daemon, error) {
	d := &daemon{root: root, fset: token.NewFileSet(), info: &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}},
		pkgs: map[string]*types.Package{}, files: map[string][]*ast.File{}, gets: map[types.Object][]source{}, gives: map[types.Object][]source{}, calls: map[types.Object][]source{},
		takes: map[types.Object]argument{}, named: map[string][]types.Object{}, starts: map[types.Object]int{}, found: map[seen]string{}}
	var dirs []string
	for _, top := range []string{"cmd", "internal", "connectors"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if e.IsDir() {
				if top == "connectors" && rel != top || notOfTheDaemon.MatchString(rel) || rel == "internal/safety/rules" { // rules name many addresses, and have a line of their own
					return fs.SkipDir
				}
				dirs = append(dirs, rel)
				return nil
			}
			if path.Ext(rel) == ".go" || path.Ext(rel) == ".svg" || strings.HasPrefix(path.Base(rel), "LICENSE") {
				return nil
			}
			return d.shipped(rel, path.Dir(rel))
		})
		if err != nil {
			return nil, err
		}
	}
	for _, name := range builds {
		if err := d.shipped(name, name); err != nil {
			return nil, err
		}
	}
	for _, dir := range dirs {
		d.read(dir)
	}
	read := slices.Sorted(maps.Keys(d.files))
	for _, dir := range read {
		d.learn(dir)
	}
	for _, dir := range read {
		d.look(dir)
	}
	return d, nil
}

// listed is a line of testdata/outside.tsv. With a comma its first part names several things that do one job.
type listed struct{ what, where, job, is, why string }

func lines(t *testing.T, text string) (all []listed) {
	for n, line := range slices.Collect(strings.Lines(text)) {
		if line = strings.TrimRight(line, "\r\n"); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p := append(strings.Split(line, "\t"), "")
		if len(p) < 5 || len(p) > 6 {
			t.Errorf("testdata/outside.tsv:%d has %d parts and not what, where, job, is, why", n+1, len(p)-1)
			continue
		}
		all = append(all, listed{p[0], p[1], p[2], p[3], p[4]})
	}
	return all
}

// saysItsName looks whether the code at a place still names a product.
func saysItsName(root, where, name string) (found bool) {
	_ = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(where)), func(p string, e fs.DirEntry, err error) error {
		if err != nil || found || e.IsDir() || strings.HasSuffix(p, "_test.go") {
			return err
		}
		b, err := os.ReadFile(p)
		found = strings.Contains(strings.ToLower(string(b)), strings.ToLower(name))
		return err
	})
	return found
}

func TestEveryToolOfSomebodyElseIsAConnectorOrHasItsLine(t *testing.T) {
	if gone := os.Getenv("WITHOUT_PROVIDERS"); gone != "" { // scripts/without-providers.sh
		t.Skip("the list is about the whole program, and these are taken away: " + gone)
	}
	root := filepath.Join("..", "..")
	d, err := outside(root, "Containerfile", "Dockerfile.agent")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.found) < 50 { // else this looks at the wrong folder and is always green
		t.Fatalf("only %d were found", len(d.found))
	}
	b, err := os.ReadFile("testdata/outside.tsv")
	if err != nil {
		t.Fatal(err)
	}
	toMove, known := 0, map[seen]bool{}
	for _, l := range lines(t, string(b)) {
		switch l.is {
		case "to move":
			toMove++
		case "connector", "part of the system":
		case "stays":
			if len(l.why) < 20 {
				t.Errorf("testdata/outside.tsv: %s in %s stays without a reason", l.what, l.where)
			}
		default:
			t.Errorf(`testdata/outside.tsv: %s in %s is %q. It is "connector", "to move", "part of the system" or "stays" with a reason`, l.what, l.where, l.is)
		}
		if l.job == "" {
			t.Errorf("testdata/outside.tsv: say which job %s in %s does", l.what, l.where)
		}
		kind, names, _ := strings.Cut(l.what, " ")
		if kind == "made" {
			if product := strings.TrimPrefix(names, "for "); !saysItsName(root, l.where, product) {
				t.Errorf("testdata/outside.tsv: nothing in %s says %s any more. Take the line out", l.where, product)
			}
			continue
		}
		each := strings.Split(names, ", ")
		if strings.HasPrefix(names, "of ") { // a place, and its code can have a comma
			each = []string{names}
		}
		if len(each) > 1 && l.is != "part of the system" {
			t.Errorf("testdata/outside.tsv: give each of %q a line of its own. Only parts of the system can share one", names)
		}
		for _, name := range each {
			one := seen{kind + " " + name, l.where}
			if d.found[one] == "" {
				t.Errorf("testdata/outside.tsv: %s in %s is not there any more. Take the line out", one.what, one.where)
			} else if known[one] {
				t.Errorf("testdata/outside.tsv: %s in %s has two lines", one.what, one.where)
			}
			known[one] = true
		}
	}
	for _, one := range slices.SortedFunc(maps.Keys(d.found), func(a, b seen) int { return cmp.Or(strings.Compare(a.where, b.where), strings.Compare(a.what, b.what)) }) {
		if !known[one] {
			t.Errorf("%s: %q in %s is of somebody else and no connector. Make it one in connectors/<id>/; only what the system or Agenity itself cannot do without gets a line in testdata/outside.tsv, with its job and the reason",
				d.found[one], one.what, one.where)
		}
	}
	switch {
	case toMove > stillToMove:
		t.Errorf("testdata/outside.tsv has %d lines to move, and %d is the most. A new tool is a connector from its first day", toMove, stillToMove)
	case toMove < stillToMove:
		t.Errorf("only %d lines are still to move. Write that number into stillToMove, so that it does not rise again", toMove)
	}
}

// The test itself can be wrong, so it has one.
func TestToolsOfSomebodyElseAreFound(t *testing.T) {
	root := t.TempDir()
	for file, text := range map[string]string{
		"cmd/a.go": `package cmd

import (
	"context"
	"os"
	run "os/exec"

	"github.com/agenity-org/agenity/internal/b"
)

const named = "named"

// run.Command("comment") and https://comment.dale.com are no finds.
func a(ctx context.Context) {
	run.Command("plain", "x")
	run.CommandContext(ctx, "/usr/bin/"+named)
	run.Command(os.Args[1])
	b.Helper("helped", "x")
	b.Long("longer")
	_ = b.Box{Run: []string{"boxed", "x"}}
	for _, one := range []string{"first", "second"} {
		run.LookPath(one)
	}
	look := run.LookPath
	look("looked")
	local := func(name string) { run.Command(name) }
	local("local")
	_ = run.Cmd{Path: "path"}
}
`,
		"cmd/a_test.go": "package cmd\n\nimport \"os/exec\"\n\nvar x = exec.Command(\"tested\")\n",
		"internal/b/b.go": `package b

import (
	"os"
	"os/exec"
)

const (
	version = "1.2"
	from    = "https://github.com/somebody/tool/releases/v" + version + "/"
	made    = "https://service.example.com"
	picture = "docker.io/maker/thing:" + version
	file    = "start.sh"
)

var servers = []string{"stun:stun.dale.com:3478", "files.dale.com", ".dale.io", "https://agenity.org/v1"}

type Box struct{ Run []string }

type tool struct{ bin string }

func (t tool) name() string {
	if t.bin != "" {
		return t.bin
	}
	return "usual"
}

func Helper(name string, args ...string) { start(append([]string{name}, args...)...) }

func start(command ...string) { exec.Command(command[0], command[1:]...) }

func (b Box) start() { exec.Command(b.Run[0], b.Run[1:]...) }

func (t tool) start() { exec.Command(t.name()) }

func Long(program string) {
	command := make([]string, 0, 9)
	command = append(command, program)
	command = append(command, "no-program")
	if program == "" {
		command = []string{"podman"}
	}
	exec.Command(command[0], command[1:]...)
	itself, _ := os.Executable()
	exec.Command(itself)
}

func two() (string, string) { return "one", "other" }

func both() {
	_, it := two()
	exec.Command(it)
}
`,
		"internal/b/btest/b.go":       "package btest\n\nconst x = \"https://tested.dale.com\"\n",
		"internal/b/shipped/all.yaml": "# https://comment.dale.com\nversion: x\nkind: program\nid: coder\npage: https://coder.dale.com/x\n",
		"internal/b/go/mise.lock":     "[[tools.\"npm:pretty\"]]\n[tools.x.\"platforms\"]\n",
		"connectors/dale/service.go":  "package dale\n\nconst x = \"https://dale.com\"\n",
		"connectors/embed.go":         "package connectors\n",
		"Containerfile": "FROM node:22 AS web\nFROM docker.io/maker/base@sha256:00\nFROM web\n# RUN npm install comment\n" +
			"RUN microdnf -y install --nodocs \\\n  git \\\n# a word\n  tar && npm install -g @maker/tool@1.2 && pip3.12 install 'map[sql]==1'\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d, err := outside(root, "Containerfile")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"cmd": {"program boxed", "program first", "program helped", "program local", "program longer", "program looked", "program named", "program of os.Args[1] in a", "program path", "program plain", "program second"},
		"internal/b": {"address dale.io", "address docker.io/maker/thing", "address files.dale.com", "address github.com/somebody/tool", "address stun.dale.com",
			"program of t.bin in tool.name", "program other", "program podman", "program usual"},
		"internal/b/shipped": {"address coder.dale.com", "program coder"},
		"internal/b/go":      {"tool npm:pretty"},
		"Containerfile":      {"image docker.io/maker/base", "image node", "npm @maker/tool", "package git", "package tar", "pip map"},
	}
	got := map[string][]string{}
	for one := range d.found {
		got[one.where] = append(got[one.where], one.what)
	}
	for where := range got {
		slices.Sort(got[where])
	}
	for _, where := range slices.Sorted(maps.Keys(got)) {
		if !slices.Equal(got[where], want[where]) {
			t.Errorf("in %s\n found %q\n  want %q", where, got[where], want[where])
		}
	}
	if len(got) != len(want) {
		t.Errorf("found in %d places, want %d", len(got), len(want))
	}
	if at := d.found[seen{"program plain", "cmd"}]; at != "cmd/a.go:15" {
		t.Errorf("the place is %q", at)
	}
}
