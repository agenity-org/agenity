// Package quality counts what can be counted of the quality of a commit: from its files, and from what its own check has written. No agent
// tells it, and no part of it is an opinion. docs/adr/0046-each-change-is-looked-through.md.
package quality

import (
	"bufio"
	"bytes"
	"context"
	"hash/maphash"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/safety"
)

// Tool is the name of this counter, and Version changes when it counts in another way: numbers of two versions are not one course.
const (
	Tool    = "agenity"
	Version = "1"
)

// Limit is from how many ways through a function on it counts as complex: one, and one more for each if, loop, case, catch, "and" and "or".
const Limit = 15

// alike is how many lines in a row have to stand somewhere else too, so that they count as doubled.
const alike = 10

const (
	mostText = 1 << 20   // bytes of a file. A longer one was written by a program
	mostAll  = 256 << 20 // and of all together
)

// Source is what the files of a commit say. Tests are in Lines alone.
type Source struct {
	Lines int // that say something, in all files with code

	Functions, Complex, Most int // those over Limit, and the ways through the longest one
	NewComplex               int // so many of them were not over it before the change

	Counted, Doubled, NewDoubled int // lines
}

// Added are the lines that a change has brought: by the file, from and to, counted from 1.
type Added map[string][][2]int

// Has says whether a line is one of them.
func (a Added) Has(file string, line int) bool {
	return slices.ContainsFunc(a[file], func(s [2]int) bool { return s[0] <= line && line <= s[1] })
}

// AddedIn reads them from git. A file that was only moved has none.
func AddedIn(ctx context.Context, repo safety.Repo, base, tree string) (Added, error) {
	from, to := io.Pipe()
	go func() {
		_ = to.CloseWithError(repo.Git(ctx, nil, to, "-c", "core.quotepath=false", "diff-tree", "-r", "-p", "-U0", "-M", "--no-color", "--no-ext-diff", "--no-textconv", base, tree))
	}()
	defer from.Close()
	added, file := Added{}, ""
	for lines := bufio.NewReaderSize(from, 1<<16); ; {
		line, err := lines.ReadSlice('\n')
		for err == bufio.ErrBufferFull { // no line of git is so long
			line = nil
			_, err = lines.ReadSlice('\n')
		}
		if err == io.EOF {
			return added, nil
		} else if err != nil {
			return nil, err
		}
		if name, is := bytes.CutPrefix(line, []byte("+++ ")); is {
			file = strings.TrimPrefix(strings.TrimRight(string(name), "\t\n"), "b/")
		}
		at := hunk.FindSubmatch(line)
		if at == nil {
			continue
		}
		gone, first, came := count(at[1]), count(at[2]), count(at[3])
		if came > 0 {
			added[file] = append(added[file], [2]int{first, first + came - 1})
		}
		for range gone + came { // what stands in the file is no word of git
			for long := bufio.ErrBufferFull; long == bufio.ErrBufferFull; {
				_, long = lines.ReadSlice('\n')
			}
		}
	}
}

var hunk = regexp.MustCompile(`^@@ -\d+((?:,\d+)?) \+(\d+)((?:,\d+)?) @@`)

// count is a number of a hunk. One that is not written is 1.
func count(text []byte) int {
	n, err := strconv.Atoi(strings.TrimPrefix(string(text), ","))
	if err != nil {
		return 1
	}
	return n
}

// languages are the files whose lines count as code.
var languages = strings.Fields(".ts .tsx .mts .cts .js .jsx .mjs .cjs .astro .svelte .vue .go .py .rs .java .kt .kts .swift .c .h .cc .cpp .hpp .cs .rb .php .ex .exs .scala .dart .lua .zig .hs .ml .sh")

func isCode(name string) bool {
	return slices.Contains(languages, path.Ext(name)) && safety.IsOurs(name)
}

// function is one of them, with the ways through it.
type function struct {
	name string
	ways int
}

// functionsOf finds the functions of a file. known is false for a language that nobody here can read.
func functionsOf(name string, text []byte) (all []function, known bool) {
	switch path.Ext(name) {
	case ".go":
		return ofGo(text), true
	case ".py":
		return ofPython(string(text)), true
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts":
		return ofScript(string(text)), true
	case ".svelte", ".vue", ".astro":
		return ofScript(scriptsIn(string(text))), true
	}
	return nil, false
}

// Count reads the files of a commit. base is the one before the change, "" for none, and added are the lines of the change.
func Count(ctx context.Context, repo safety.Repo, base, tree string, added Added) (s Source, err error) {
	now, err := repo.List(ctx, tree)
	if err != nil {
		return s, err
	}
	names := map[string][]string{} // by the blob: the same file can lie in two places
	var blobs []string
	left := int64(mostAll)
	for _, f := range now {
		if !isCode(f.Path) || f.Size > mostText || f.Size > left {
			continue
		}
		left -= f.Size
		if names[f.Blob] == nil {
			blobs = append(blobs, f.Blob)
		}
		names[f.Blob] = append(names[f.Blob], f.Path)
	}
	before, wasComplex, err := changed(ctx, repo, base, now)
	if err != nil {
		return s, err
	}
	var twins twins
	err = repo.Read(ctx, blobs, mostText, func(blob string, text []byte) error {
		if bytes.IndexByte(text[:min(len(text), 8000)], 0) >= 0 || written(text) {
			return ctx.Err()
		}
		for _, name := range names[blob] {
			lines, sums := linesOf(name, text)
			s.Lines += lines
			if safety.IsTest(name) {
				continue
			}
			twins.add(name, sums)
			functions, _ := functionsOf(name, text)
			for _, f := range functions {
				s.Functions++
				s.Most = max(s.Most, f.ways)
				if f.ways > Limit {
					s.Complex++
					if before[name] && !wasComplex[f.name] {
						s.NewComplex++
					}
				}
			}
		}
		return ctx.Err()
	})
	s.Counted, s.Doubled, s.NewDoubled = twins.count(added)
	return s, err
}

// changed are the files that are not as they were at base, and the names of the functions that were complex in them.
func changed(ctx context.Context, repo safety.Repo, base string, now []safety.File) (files, wasComplex map[string]bool, err error) {
	files, wasComplex = map[string]bool{}, map[string]bool{}
	if base == "" {
		return files, wasComplex, nil
	}
	was, err := repo.List(ctx, base)
	if err != nil {
		return nil, nil, err
	}
	has, old := map[string]bool{}, map[string]string{}
	for _, f := range now {
		has[f.Blob+" "+f.Path] = true
	}
	same := map[string]bool{}
	for _, f := range was {
		if has[f.Blob+" "+f.Path] {
			same[f.Path] = true
		} else if isCode(f.Path) && f.Size <= mostText {
			old[f.Blob] = f.Path
		}
	}
	for _, f := range now {
		files[f.Path] = !same[f.Path]
	}
	var blobs []string
	for blob := range old {
		blobs = append(blobs, blob)
	}
	err = repo.Read(ctx, blobs, mostText, func(blob string, text []byte) error {
		functions, _ := functionsOf(old[blob], text)
		for _, f := range functions {
			if f.ways > Limit {
				wasComplex[f.name] = true
			}
		}
		return ctx.Err()
	})
	return files, wasComplex, err
}

// written says that a program has written the file, as Go and many others mark it in the first lines.
func written(text []byte) bool { return byProgram.Match(text[:min(len(text), 2000)]) }

var byProgram = regexp.MustCompile(`(?m)^\W{0,6}\s?(Code generated .* DO NOT EDIT|@generated\b)`)

// ─── lines ───────────────────────────────────────────────────────

var sums = maphash.MakeSeed()

// line is one that says something, by its sum.
type line struct {
	sum uint64
	at  int // counted from 1
}

// linesOf counts the lines that say something, and has the sums of those that can be doubled: no comment, no import, no closing bracket.
func linesOf(name string, text []byte) (n int, all []line) {
	at, hash := 0, "//"
	switch path.Ext(name) {
	case ".py", ".rb", ".sh", ".ex", ".exs":
		hash = "#"
	case ".lua", ".hs":
		hash = "--"
	}
	for l := range bytes.Lines(text) {
		at++
		l = bytes.TrimSpace(l)
		if len(l) == 0 {
			continue
		}
		n++
		if bytes.HasPrefix(l, []byte(hash)) || bytes.HasPrefix(l, []byte("/*")) || bytes.HasPrefix(l, []byte("* ")) || imports.Match(l) || !bytes.ContainsFunc(l, isWord) {
			continue
		}
		var sum maphash.Hash
		sum.SetSeed(sums)
		for _, word := range bytes.Fields(l) {
			_, _ = sum.Write(word)
		}
		all = append(all, line{sum.Sum64(), at})
	}
	return n, all
}

var imports = regexp.MustCompile(`^(import\b|from \S+ import\b|use |using |#include\b|package |export \* from|\} from ['"]|(\w+ )?"[\w./@-]+"$)`)

func isWord(r rune) bool {
	return r == '_' || '0' <= r && r <= '9' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || r > 127
}

// twins finds the lines that stand somewhere else too.
type twins struct {
	names []string
	files [][]line
}

func (t *twins) add(name string, all []line) {
	t.names, t.files = append(t.names, name), append(t.files, all)
}

func (t *twins) count(added Added) (all, doubled, isNew int) {
	type place struct{ file, line int }
	apart := func(a, b place) bool { return a.file != b.file || b.line-a.line >= alike || a.line-b.line >= alike }
	ends := map[uint64][2]place{} // the first and the last place of some lines
	each := func(do func(sum uint64, here place)) {
		for f, lines := range t.files {
			for i := 0; i+alike <= len(lines); i++ {
				sum := uint64(14695981039346656037)
				for _, l := range lines[i : i+alike] {
					sum = (sum ^ l.sum) * 1099511628211
					sum ^= sum >> 32
				}
				do(sum, place{f, i})
			}
		}
	}
	each(func(sum uint64, here place) {
		if at, is := ends[sum]; is {
			ends[sum] = [2]place{at[0], here}
		} else {
			ends[sum] = [2]place{here, here}
		}
	})
	twice := make([][]bool, len(t.files))
	for f, lines := range t.files {
		all += len(lines)
		twice[f] = make([]bool, len(lines))
	}
	each(func(sum uint64, here place) {
		if at := ends[sum]; apart(at[0], here) || apart(at[1], here) {
			for i := range alike {
				twice[here.file][here.line+i] = true
			}
		}
	})
	for f, lines := range t.files {
		for i, is := range twice[f] {
			if !is {
				continue
			}
			doubled++
			if added.Has(t.names[f], lines[i].at) {
				isNew++
			}
		}
	}
	return all, doubled, isNew
}
