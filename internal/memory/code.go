package memory

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"math"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// CodeFile is one of a repository that has words of a text.
type CodeFile struct {
	Name  string
	Lines int
}

// ErrNotRead says that nobody has read the repository of a project yet.
var ErrNotRead = errors.New("the repository was not read yet")

const mostCodeWords = 12 // of a text that are looked for

// Code finds the files of the newest commit that have most words of a text, the best first. It is no index:
// it is asked a few times a day, when somebody has to say how big a ticket is.
func (k *Keeper) Code(ctx context.Context, project, text string, most int) ([]CodeFile, error) {
	p, dir, commit := k.of(project).now()
	if commit == "" {
		return nil, ErrNotRead
	}
	from, all := repository{dir}, len(p.files)
	type weighed struct {
		name  string
		score float64
		has   int
	}
	found := map[string]*weighed{}
	for _, word := range codeWords(text) {
		// -c counts lines, -F takes the word as it is. With 1 git says that it has found nothing.
		out, err := from.git(ctx, nil, "grep", "-I", "-i", "-F", "-c", "-z", "-e", word, commit, "--")
		if exit := (*exec.ExitError)(nil); err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
			return nil, err
		}
		in := map[string]bool{}
		for line := range bytes.SplitSeq(out, []byte("\n")) {
			name, _, is := strings.Cut(string(line), "\x00")
			if name = strings.TrimPrefix(name, commit+":"); is && isCode(name) {
				in[name] = true
			}
		}
		rare := math.Log(1 + float64(all)/float64(1+len(in)))
		for name := range in {
			w := found[name]
			if w == nil {
				w = &weighed{name: name}
				found[name] = w
			}
			w.has++
			if w.score += rare; strings.Contains(strings.ToLower(path.Base(name)), strings.ToLower(word)) {
				w.score += rare
			}
		}
	}
	var best []*weighed
	for _, w := range found {
		if w.has > 1 { // one word alone says nothing
			best = append(best, w)
		}
	}
	slices.SortFunc(best, func(a, b *weighed) int { return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(a.name, b.name)) })
	best = best[:min(len(best), most)]
	files, objects := make([]CodeFile, len(best)), make([]string, len(best))
	for i, w := range best {
		files[i].Name, objects[i] = w.name, commit+":"+w.name
	}
	err := from.read(ctx, objects, func(i int, text []byte) { files[i].Lines = bytes.Count(text, []byte("\n")) })
	return files, err
}

// Named says whether something in the code of the newest commit is called by one of these names: a file, or words in
// one. What the copy does not have can have come a minute ago, so it is brought up to date before the answer is no.
func (k *Keeper) Named(ctx context.Context, project string, names []string) (bool, error) {
	_, dir, commit := k.of(project).now()
	if commit != "" {
		if is, err := (repository{dir}).named(ctx, commit, names); is || err != nil {
			return is, err
		}
	}
	dir, newest, err := k.o.Mirror(ctx, project)
	if err != nil || newest == "" || newest == commit {
		return false, err
	}
	return repository{dir}.named(ctx, newest, names)
}

func (r repository) named(ctx context.Context, commit string, names []string) (bool, error) {
	files, err := r.files(ctx, commit)
	if err != nil {
		return false, err
	}
	for _, f := range files {
		if isCode(f.name) && slices.ContainsFunc(names, func(n string) bool { return f.name == n || strings.HasSuffix(f.name, "/"+n) }) {
			return true, nil
		}
	}
	args := []string{"grep", "-I", "-F", "-l", "-z"}
	for _, n := range names {
		args = append(args, "-e", n)
	}
	out, err := r.git(ctx, nil, append(args, commit, "--")...)
	if exit := (*exec.ExitError)(nil); err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return false, err
	}
	for name := range strings.SplitSeq(string(out), "\x00") {
		if name = strings.TrimPrefix(name, commit+":"); name != "" && isCode(name) {
			return true, nil
		}
	}
	return false, nil
}

// codeWords are the words of a text that can stand in code: names first, then long ones.
func codeWords(text string) (all []string) {
	is := map[string]bool{}
	for _, a := range wordsOf(text) {
		word := a.shown
		if key := strings.ToLower(word); utf8.RuneCountInString(word) > 3 && !is[key] {
			is[key] = true
			all = append(all, word)
		}
	}
	name := func(word string) int { // write_ticket, writeTicket
		if strings.Contains(word, "_") || strings.ToLower(word[1:]) != word[1:] && strings.ToUpper(word) != word {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(all, func(a, b string) int { return cmp.Or(name(a)-name(b), len(b)-len(a)) })
	return all[:min(len(all), mostCodeWords)]
}

// isCode leaves out texts, and what a program has written.
func isCode(name string) bool {
	if _, text := isText(name); text || notOurs.MatchString(name) {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".txt", ".lock", ".sum", ".svg", ".snap", ".map", ".csv", ".golden":
		return false
	}
	return !strings.HasSuffix(name, "-lock.json") && !strings.HasSuffix(name, "-lock.yaml")
}

// Changed is how much the commits of the main branch changed that name a ticket: files, and lines that came
// and went. It is all 0 when none does.
func (k *Keeper) Changed(ctx context.Context, project string, ticket int) (files, added, removed int, err error) {
	_, dir, commit := k.of(project).now()
	if commit == "" {
		return 0, 0, 0, ErrNotRead
	}
	out, err := repository{dir}.git(ctx, nil, "log", "--no-merges", "--no-renames", "--numstat", "--format=", "--max-count=50", "-E", "--grep=#"+strconv.Itoa(ticket)+"($|[^0-9])", commit, "--")
	if err != nil {
		return 0, 0, 0, err
	}
	in := map[string]bool{}
	for line := range strings.SplitSeq(string(out), "\n") {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		more, _ := strconv.Atoi(parts[0]) // "-" for what is no text
		less, _ := strconv.Atoi(parts[1])
		in[parts[2]] = true
		added, removed = added+more, removed+less
	}
	return len(in), added, removed, nil
}
