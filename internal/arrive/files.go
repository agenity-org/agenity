package arrive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/memory"
)

// What somebody brings: files, folders and archives. All of it comes from outside, so there are limits, and what
// can hold a sign-in is not even opened (docs/adr/0056, 6).

const (
	MostFiles = 400
	MostBytes = 24 << 20 // of all that is given at once, unpacked
	mostText  = 2 << 20  // of all texts that are sorted
	longest   = 1 << 20  // of one text
)

// Why a file was left out.
const (
	WhySecret  = "secret"  // it is one that holds a sign-in or a key
	WhyNoText  = "no-text" // a picture, a program
	WhyLarge   = "large"
	WhyMany    = "many"
	WhyBroken  = "broken"
	WhyEmpty   = "empty"
	WhyTalk    = "talk"    // a whole conversation
	WhySkipped = "skipped" // of a program or of the system, and no note
	WhyLink    = "link"    // it leads somewhere else, and is not followed
	WhyOther   = "other"   // another project writes into it too
)

// Raw is a file as it came.
type Raw struct {
	Name       string
	From       string // see File
	Everywhere bool
	Changed    time.Time
	Content    []byte
	Why        string // it was not opened, and why
}

var (
	holdsSecrets = regexp.MustCompile(`(?i)(^|/)(\.env(\..+)?|\.?credentials?(\.json|\.ya?ml|\.toml)?|auth\.json|\.netrc|\.pgpass|\.npmrc|\.pypirc|\.git-credentials|kubeconfig|id_(rsa|dsa|ecdsa|ed25519)(\.pub)?|secrets?\.(json|ya?ml|toml|txt|env)|.*\.(pem|key|p12|pfx|jks|keystore|kdbx|asc|gpg))$|(^|/)(\.ssh|\.gnupg|\.aws|\.kube)/`)
	noNote       = regexp.MustCompile(`(^|/)(node_modules|\.git|\.venv|__MACOSX|dist|build|target)/|(^|/)(\.DS_Store|\.gitignore|package-lock\.json)$`)
	aTalk        = regexp.MustCompile(`(?i)\.jsonl$`)
	anArchive    = regexp.MustCompile(`(?i)\.(zip|tar|tgz|tar\.gz)$`)
	aProgram     = regexp.MustCompile(`(?i)\.(go|js|mjs|ts|tsx|jsx|svelte|vue|css|py|rb|rs|java|kt|swift|c|h|cc|cpp|sh|sql|lock|map|svg)$`)
)

// TakeIn reads what was given, PDF files with who reads them for this project: archives are unpacked, documents become text, and a line that gives a secret away is left out.
func TakeIn(ctx context.Context, by memory.PDFs, all []Raw) (files []File, left []LeftOut) {
	unpacked, bytesLeft := []Raw{}, int64(MostBytes)
	no := func(name, why string) {
		if len(left) < 10*MostFiles {
			left = append(left, LeftOut{ShownName(name), why})
		}
	}
	for _, r := range all {
		r.Name = tidy(r.Name)
		if !anArchive.MatchString(r.Name) {
			if bytesLeft -= int64(len(r.Content)); bytesLeft < 0 {
				no(r.Name, WhyLarge)
				continue
			}
			unpacked = append(unpacked, r)
			continue
		}
		inside, err := unpack(r, &bytesLeft)
		unpacked = append(unpacked, inside...)
		if errors.Is(err, errLarge) {
			no(r.Name, WhyLarge)
		} else if err != nil {
			no(r.Name, WhyBroken)
		}
	}
	text, taken := 0, map[string]bool{}
	for _, r := range unpacked {
		switch {
		case r.Name == "" || strings.HasSuffix(r.Name, "/"):
			continue
		case r.Why != "":
			no(r.Name, r.Why)
			continue
		case holdsSecrets.MatchString(r.Name):
			no(r.Name, WhySecret)
			continue
		case noNote.MatchString(r.Name):
			continue // nobody misses it, and there can be thousands
		case aTalk.MatchString(r.Name):
			no(r.Name, WhyTalk)
			continue
		case aProgram.MatchString(r.Name):
			no(r.Name, WhySkipped)
			continue
		case len(files) == MostFiles:
			no(r.Name, WhyMany)
			continue
		}
		words, is := memory.TextOf(ctx, by, r.Name, r.Content)
		switch {
		case !is:
			no(r.Name, WhyNoText)
			continue
		case strings.TrimSpace(words) == "":
			no(r.Name, WhyEmpty)
			continue
		case len(words) > longest || text+len(words) > mostText:
			no(r.Name, WhyLarge)
			continue
		}
		text += len(words)
		f := File{Name: r.Name, From: cmp.Or(r.From, Given), Everywhere: r.Everywhere, Changed: r.Changed.UTC()}
		f.Sums = sumsOf(r.Content)
		f.holdsBack(words)
		called := f.Name
		for n := 2; taken[f.Name]; n++ { // two with one name are two
			f.Name = fmt.Sprintf("%s (%d)", called, n)
		}
		taken[f.Name] = true
		files = append(files, f)
	}
	return files, left
}

// sumsOf are the names that Git gives to a file with this content, also where it writes other ends of lines on a computer with Windows.
func sumsOf(content []byte) (all []string) {
	for _, c := range [][]byte{content, bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))} {
		h := sha1.New() // that is how Git counts
		fmt.Fprintf(h, "blob %d\x00", len(c))
		h.Write(c)
		if sum := hex.EncodeToString(h.Sum(nil)); !slices.Contains(all, sum) {
			all = append(all, sum)
		}
	}
	return all
}

// nameHeld stands in place of a name that could give a secret away.
const nameHeld = "A file whose name is held back"

// ShownName is the name of a file as it is shown and sent on.
func ShownName(name string) string {
	if credential.CouldName(name) {
		return nameHeld
	}
	return name
}

// holdsBack takes the text in without the lines that could hold a secret, and looks at the name in the same way.
func (f *File) holdsBack(text string) {
	lines := strings.Split(text, "\n")
	f.Held, f.Lines = map[int]string{}, len(lines)
	if name := ShownName(f.Name); name != f.Name {
		f.Held[0], f.Name, f.Out = f.Name, name, append(f.Out, 0)
	}
	for _, n := range credential.Held(text) {
		f.Held[n], lines[n-1] = strings.TrimRight(lines[n-1], "\r"), credential.LeftOut
		f.Out = append(f.Out, n)
	}
	f.Text = strings.Join(lines, "\n")
}

// HeldFrom are the lines that are held back from one to another, as far as they stand below each other: what comes behind a gap is another piece, and nobody
// has shown it.
func (f *File) HeldFrom(from, to int) (all []int) {
	for _, line := range f.Out {
		if n := len(all); n > 0 && line != all[n-1]+1 {
			break
		}
		if _, is := f.Held[line]; is && line >= from && line <= max(from, to) {
			all = append(all, line)
		}
	}
	return all
}

// letsIn puts one line back as it was, 0 is the name.
func (f *File) letsIn(line int) (text string, is bool) {
	if text, is = f.Held[line]; !is {
		return "", false
	}
	if line == 0 {
		f.Name = text
	} else if lines := strings.Split(f.Text, "\n"); line <= len(lines) {
		lines[line-1] = text
		f.Text = strings.Join(lines, "\n")
	}
	delete(f.Held, line)
	f.Out = slices.DeleteFunc(f.Out, func(n int) bool { return n == line })
	return text, true
}

// tidy is a name as it is shown: with its folders, and never one that leads out of them.
func tidy(name string) string {
	name = strings.ToValidUTF8(strings.ReplaceAll(name, "\\", "/"), "")
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, name)
	folder := strings.HasSuffix(name, "/")
	name = strings.TrimPrefix(path.Clean("/"+name), "/")
	if folder && name != "" {
		name += "/"
	}
	return name
}

var errLarge = errors.New("there is more in it than is read")

func unpack(r Raw, left *int64) (all []Raw, err error) {
	add := func(name string, changed time.Time, in io.Reader) error {
		if name = tidy(name); name == "" || strings.HasSuffix(name, "/") || noNote.MatchString(name) {
			return nil
		}
		if len(all) > 10*MostFiles {
			return errLarge
		}
		one := Raw{Name: name, From: r.From, Everywhere: r.Everywhere, Changed: changed}
		if !holdsSecrets.MatchString(name) && !aTalk.MatchString(name) && !aProgram.MatchString(name) { // the others are only named
			content, err := io.ReadAll(io.LimitReader(in, *left+1))
			if err != nil {
				return err
			}
			if *left -= int64(len(content)); *left < 0 {
				*left = 0
				return errLarge
			}
			one.Content = content
		}
		all = append(all, one)
		return nil
	}
	if strings.HasSuffix(strings.ToLower(r.Name), ".zip") {
		z, err := zip.NewReader(bytes.NewReader(r.Content), int64(len(r.Content)))
		if err != nil {
			return nil, err
		}
		for _, f := range z.File {
			if !f.Mode().IsRegular() {
				continue
			}
			in, err := f.Open()
			if err != nil {
				return all, err
			}
			err = add(f.Name, f.Modified, in)
			in.Close()
			if err != nil {
				return all, err
			}
		}
		return all, nil
	}
	var in io.Reader = bytes.NewReader(r.Content)
	if !strings.HasSuffix(strings.ToLower(r.Name), ".tar") {
		if in, err = gzip.NewReader(in); err != nil {
			return nil, err
		}
	}
	for t := tar.NewReader(in); ; {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return all, nil
		} else if err != nil {
			return all, err
		}
		if h.Typeflag == tar.TypeReg {
			if err := add(h.Name, h.ModTime, t); err != nil {
				return all, err
			}
		}
	}
}

// RuleFiles are where a repository tells agents how to work, in the order in which one is chosen for more rules.
var RuleFiles = []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md", ".github/copilot-instructions.md", ".cursorrules"}

// IsRuleFile says whether a name is one of those that hold rules for an agent.
func IsRuleFile(name string) bool {
	return slices.Contains(RuleFiles, name) || slices.Contains(RuleFiles, path.Base(name))
}

func isText(content []byte) bool {
	return utf8.Valid(content) && !bytes.Contains(content, []byte{0})
}
