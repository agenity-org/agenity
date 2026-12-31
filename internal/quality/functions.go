package quality

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"
)

// ofGo has the functions of a Go file, counted as gocyclo does it: one that stands in another one belongs to that.
func ofGo(text []byte) (all []function) {
	file, _ := parser.ParseFile(token.NewFileSet(), "", text, parser.SkipObjectResolution)
	if file == nil {
		return nil
	}
	for _, d := range file.Decls {
		f, is := d.(*ast.FuncDecl)
		if !is || f.Body == nil {
			continue
		}
		one := function{f.Name.Name, 1}
		if f.Recv != nil && len(f.Recv.List) > 0 {
			of := f.Recv.List[0].Type
			if star, is := of.(*ast.StarExpr); is {
				of = star.X
			}
			if name, is := of.(*ast.Ident); is {
				one.name = name.Name + "." + one.name
			}
		}
		ast.Inspect(f.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
				one.ways++
			case *ast.CaseClause:
				if n.List != nil {
					one.ways++
				}
			case *ast.CommClause:
				if n.Comm != nil {
					one.ways++
				}
			case *ast.BinaryExpr:
				if n.Op == token.LAND || n.Op == token.LOR {
					one.ways++
				}
			}
			return true
		})
		all = append(all, one)
	}
	return all
}

// ─── Python ──────────────────────────────────────────────────────

var (
	pythonDef  = regexp.MustCompile(`^(?:async\s+)?def\s+(\w+)`)
	pythonWays = regexp.MustCompile(`\b(if|elif|for|while|except|and|or)\b`)
	pythonCase = regexp.MustCompile(`^case\s+[^_=\s].*:`)
)

// ofPython has the functions of a Python file. A def in another one counts by itself.
func ofPython(text string) (all []function) {
	type open struct{ deep, at int }
	var in []open
	depth := 0 // of brackets: a line in them begins no statement
	for l := range strings.Lines(withoutText(text)) {
		says := strings.TrimSpace(l)
		if says == "" {
			continue
		}
		if depth == 0 {
			deep := len(l) - len(strings.TrimLeft(l, " \t"))
			for len(in) > 0 && in[len(in)-1].deep >= deep {
				in = in[:len(in)-1]
			}
			if def := pythonDef.FindStringSubmatch(says); def != nil {
				all = append(all, function{def[1], 1})
				in = append(in, open{deep, len(all) - 1})
			}
		}
		if len(in) > 0 {
			one := &all[in[len(in)-1].at]
			one.ways += len(pythonWays.FindAllString(says, -1))
			if depth == 0 && pythonCase.MatchString(says) {
				one.ways++
			}
		}
		depth = max(0, depth+strings.Count(says, "(")+strings.Count(says, "[")+strings.Count(says, "{")-strings.Count(says, ")")-strings.Count(says, "]")-strings.Count(says, "}"))
	}
	return all
}

// withoutText takes the comments and strings out of a Python file, and joins the lines that a string or a slash holds together.
func withoutText(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case c == '#':
			for i < len(text) && text[i] != '\n' {
				i++
			}
		case c == '"' || c == '\'':
			end := text[i : i+1]
			if long := strings.Repeat(end, 3); strings.HasPrefix(text[i:], long) {
				end = long
			}
			for i += len(end); i < len(text); i++ {
				if strings.HasPrefix(text[i:], end) {
					i += len(end)
					break
				}
				slash := text[i] == '\\' && i+1 < len(text)
				if slash {
					i++
				}
				if text[i] == '\n' && len(end) == 1 && !slash { // it has no end
					break
				}
			}
			out.WriteByte('.')
		case strings.HasPrefix(text[i:], "\\\n"):
			i += 2
		default:
			out.WriteByte(c)
			i++
		}
	}
	return out.String()
}

// ─── JavaScript and TypeScript ───────────────────────────────────

var aScript = regexp.MustCompile(`(?is)<script\b[^>]*>(.*?)</script\s*>`)

// scriptsIn has the scripts of a page alone.
func scriptsIn(text string) string {
	var out strings.Builder
	if rest, is := strings.CutPrefix(text, "---\n"); is { // Astro
		front, _, _ := strings.Cut(rest, "\n---")
		out.WriteString(front + "\n;\n")
	}
	for _, one := range aScript.FindAllStringSubmatch(text, -1) {
		out.WriteString(one[1] + "\n;\n")
	}
	return out.String()
}

// scope is an open bracket.
type scope struct {
	kind byte   // '(', '[', '{', or '$' for a value in a template string
	of   int    // the function that it is the body of, -1 for none
	head string // of '(': the word before it
	ret  *scope // the parameters that were closed in here last, with what they return still open
}

// before are words after which a slash begins an expression, and not a division.
var before = strings.Fields("return typeof case in of delete void throw new else do instanceof await yield")

// blocks are words whose brackets are followed by a block and not by the body of a function.
var blocks = strings.Fields("if for while switch with catch await")

// ofScript has the functions of a JavaScript or TypeScript file, each by itself as eslint counts them. One without a body in curly brackets
// belongs to that around it.
func ofScript(text string) (all []function) {
	s := &script{text: text, open: []scope{{kind: '{', of: -1}}}
	for s.i < len(text) {
		s.step()
	}
	return s.all
}

type script struct {
	text string
	i    int
	open []scope
	all  []function

	last   string // the token before: a word, or a sign
	closed *scope // the brackets that have just been closed, when they are the token before
	named  string // what gets the next value: "name" in "const name = ..." and "name: ..."
}

func (s *script) top() *scope { return &s.open[len(s.open)-1] }

// way is one more through the function that is open.
func (s *script) way() {
	for _, one := range slices.Backward(s.open) {
		if one.of >= 0 {
			s.all[one.of].ways++
			return
		}
	}
}

func (s *script) next(n int) byte {
	if s.i+n < len(s.text) {
		return s.text[s.i+n]
	}
	return 0
}

func (s *script) step() {
	c := s.text[s.i]
	switch {
	case c == ' ' || c == '\t' || c == '\r' || c == '\n':
		s.i++
		return
	case c == '/' && s.next(1) == '/':
		s.skipTo("\n")
		return
	case c == '/' && s.next(1) == '*':
		s.skipTo("*/")
		return
	case c == '"' || c == '\'':
		s.quoted(c)
		s.is("text")
		return
	case c == '`':
		s.i++
		s.template()
		return
	case c == '/' && s.begins():
		s.pattern()
		s.is("text")
		return
	case isWord(rune(c)) || c == '$':
		from := s.i
		for s.i < len(s.text) && (isWord(rune(s.text[s.i])) || s.text[s.i] == '$' || s.text[s.i] >= 128) {
			s.i++
		}
		s.word(s.text[from:s.i])
		return
	}
	s.sign(c)
}

func (s *script) is(token string) { s.last, s.closed = token, nil }

func (s *script) skipTo(end string) {
	if n := strings.Index(s.text[s.i+1:], end); n >= 0 {
		s.i += 1 + n + len(end)
	} else {
		s.i = len(s.text)
	}
}

// quoted goes over a string. One that does not end in its line is an apostrophe in the text of a page.
func (s *script) quoted(end byte) {
	for j := s.i + 1; j < len(s.text) && s.text[j] != '\n'; j++ {
		if s.text[j] == '\\' {
			j++
		} else if s.text[j] == end {
			s.i = j + 1
			return
		}
	}
	s.i++
}

// template goes over a template string up to its end or a value in it.
func (s *script) template() {
	for ; s.i < len(s.text); s.i++ {
		switch {
		case s.text[s.i] == '\\':
			s.i++
		case s.text[s.i] == '`':
			s.i++
			s.is("text")
			return
		case s.text[s.i] == '$' && s.next(1) == '{':
			s.i += 2
			s.open = append(s.open, scope{kind: '$', of: -1})
			s.is("{")
			return
		}
	}
}

// begins says that an expression begins here, so that a slash is no division.
func (s *script) begins() bool {
	return s.last == "" || strings.Contains("(,=:[!&|?{};+-*%~^", s.last) || s.last == "=>" || slices.Contains(before, s.last) || s.closed != nil && slices.Contains(blocks, s.closed.head)
}

func (s *script) pattern() {
	in := false
	for j := s.i + 1; j < len(s.text) && s.text[j] != '\n'; j++ {
		switch c := s.text[j]; {
		case c == '\\':
			j++
		case c == '[':
			in = true
		case c == ']':
			in = false
		case c == '/' && !in:
			s.i = j + 1
			return
		}
	}
	s.i++
}

func (s *script) word(word string) {
	key := s.last == "." || s.last == "?."
	if !key {
		rest := strings.TrimLeft(s.text[s.i:min(len(s.text), s.i+80)], " \t")
		key = strings.HasPrefix(rest, ":") && word != "case" || strings.HasPrefix(rest, "?:")
	}
	next := strings.TrimLeft(s.text[s.i:min(len(s.text), s.i+80)], " \t\r\n")
	switch word { // in the text of a page they are words like others
	case "if", "while", "for", "catch":
		if !key && (strings.HasPrefix(next, "(") || word == "for" && strings.HasPrefix(next, "await") || word == "catch" && strings.HasPrefix(next, "{")) {
			s.way()
		}
	case "case":
		line := s.text[strings.LastIndexByte(s.text[:s.i], '\n')+1 : s.i-len(word)]
		if !key && (strings.TrimSpace(line) == "" || strings.Contains("{};:", s.last)) {
			s.way()
		}
	}
	s.last, s.closed = word, nil
}

func (s *script) sign(c byte) {
	two := s.text[s.i:min(len(s.text), s.i+2)]
	switch {
	case two == "=>":
		s.i += 2
		s.is("=>")
		return
	case two == "&&" || two == "||" || two == "??":
		s.way()
		s.i += 2
		s.is("&")
		return
	case two == "==" || two == "!=" || two == "<=" || two == ">=":
		for s.i += 2; s.i < len(s.text) && s.text[s.i] == '='; s.i++ {
		}
		s.is("=")
		return
	case two == "?." && (s.next(2) < '0' || s.next(2) > '9'):
		s.i += 2
		s.is("?.")
		return
	case c == '?':
		rest := strings.TrimLeft(s.text[s.i+1:min(len(s.text), s.i+20)], " ")
		if rest != "" && !strings.ContainsRune(":),;=", rune(rest[0])) { // "name?: type" is no question
			s.way()
		}
	case c == '=' || c == ':':
		if c == ':' && s.closed != nil {
			s.top().ret = s.closed
		} else if s.top().kind == '{' && s.last != "" && (isWord(rune(s.last[0])) || s.last[0] == '$') && !slices.Contains(before, s.last) {
			s.named = s.last
		}
		if c == '=' {
			s.top().ret = nil
		}
	case c == ';':
		s.top().ret, s.named = nil, ""
	}
	s.i++
	switch c {
	case '(', '[':
		if c == '(' && s.closed == nil && s.last != "function" && s.last != "" && isWord(rune(s.last[0])) && !slices.Contains(blocks, s.last) && !slices.Contains(before, s.last) {
			s.named = cmp.Or(s.named, s.last) // a call, which can be given a function
		}
		s.open = append(s.open, scope{kind: c, of: -1, head: s.last})
	case '{':
		s.curly()
		return
	case ')', ']', '}':
		s.closes(c)
		return
	}
	s.is(string(c))
}

// curly opens a block, an object or the body of a function.
func (s *script) curly() {
	one, params := scope{kind: '{', of: -1}, s.closed
	if s.last == "" {
		s.last = ";"
	}
	if params == nil && !slices.Contains(before, s.last) && (s.last == ">" || s.last == "]" || s.last == "}" || s.last == "text" || isWord(rune(s.last[0]))) { // "name(): Promise<void> {"
		params = s.top().ret
	}
	if s.last == "=>" || params != nil && params.kind == '(' && !slices.Contains(blocks, params.head) {
		if s.last != "=>" && params.head != "function" && params.head != "" && isWord(rune(params.head[0])) {
			s.named = params.head
		}
		s.all = append(s.all, function{s.named, 1})
		one.of, s.named = len(s.all)-1, ""
		s.top().ret = nil
	}
	s.open = append(s.open, one)
	s.is("{")
}

func (s *script) closes(c byte) {
	kind := map[byte]byte{')': '(', ']': '[', '}': '{'}[c]
	at := len(s.open) - 1
	for at > 0 && s.open[at].kind != kind && (c != '}' || s.open[at].kind != '$') {
		if c != '}' { // it closes nothing
			s.is(string(c))
			return
		}
		at--
	}
	if at == 0 {
		s.is(string(c))
		return
	}
	one := s.open[at]
	s.open = s.open[:at]
	s.is(string(c))
	if one.kind == '$' {
		s.template()
	} else if c == ')' {
		s.closed = &one
	}
}
