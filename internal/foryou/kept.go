package foryou

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// The files that agents show the person, and what the person has kept for themselves (docs/adr/0031).
// The files are copied when they are shown: the folder of an agent changes, and goes with it. They lie
// in <state>/to-look-at/<id of the message>/<number>. What is kept for the person is theirs alone, see
// internal/own.

// File is one that came with something to look at.
type File struct {
	Name string `json:"name"` // with its folders, as it lies at the agent
	Size int64  `json:"size"`
}

// Artifact is the version of a thing in the library of artifacts (docs/adr/0068).
type Artifact struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
}

const shownIn = "to-look-at"

// Folder is where the files of something to look at lie.
func (l *List) Folder(id string) string {
	return filepath.Join(l.dir, shownIn, local(id))
}

// local lets no ID lead out of the folder.
func local(id string) string {
	if id == "" || id != filepath.Base(id) || strings.HasPrefix(id, ".") {
		return "none"
	}
	return id
}

// Shown opens a file of something to look at.
func (l *List) Shown(i Item, n int) (*os.File, error) {
	if n < 0 || n >= len(i.Files) {
		return nil, fs.ErrNotExist
	}
	return os.Open(filepath.Join(l.Folder(i.ID), strconv.Itoa(n)))
}

// Drops takes the files away of something that was shown, before their time is over.
func (l *List) Drops(id string) error { return os.RemoveAll(l.Folder(id)) }

// Follows lets what still waits about something in the Library show this version of it: they say where the newest one stays.
func (l *List) Follows(files []File, is Artifact) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	changed := false
	for i := range l.kept.Items {
		if o := &l.kept.Items[i]; o.Open() && o.Artifact != nil && o.Artifact.ID == is.ID && o.Artifact.Version != is.Version {
			o.Files, o.Artifact, changed = files, &is, true
		}
	}
	if changed {
		l.saveLocked()
	}
}

// Lies notes where something was kept, in words for the person, and an address when it has one.
func (l *List) Lies(id, where, link string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if i := l.atLocked(id); i >= 0 {
		l.kept.Items[i].Where, l.kept.Items[i].Link = where, link
		l.saveLocked()
	}
}

// Sweep removes the files of messages that the list does not have any more. One that is just being
// copied has no message yet.
func (l *List) Sweep(now time.Time) {
	in := filepath.Join(l.dir, shownIn)
	entries, _ := os.ReadDir(in)
	for _, e := range entries {
		if _, there := l.One(e.Name()); there {
			continue
		}
		if is, err := e.Info(); err == nil && now.Sub(is.ModTime()) > time.Hour {
			_ = os.RemoveAll(filepath.Join(in, e.Name()))
		}
	}
}

// Names are the files as they are kept, without the folders that all of them share: safe in every
// folder and address, each one once.
func Names(files []File) []string {
	all := make([][]string, 0, len(files))
	for n, f := range files {
		var parts []string
		for _, p := range strings.Split(path.Clean("/"+filepath.ToSlash(f.Name)), "/") {
			if p = plainName(p); p != "" {
				parts = append(parts, p)
			}
		}
		if len(parts) == 0 {
			parts = []string{"file-" + strconv.Itoa(n+1)}
		}
		all = append(all, parts)
	}
	for len(all) > 0 && !slices.ContainsFunc(all, func(p []string) bool { return len(p) < 2 || p[0] != all[0][0] }) {
		for i := range all {
			all[i] = all[i][1:]
		}
	}
	names, had := []string{}, map[string]bool{}
	for _, parts := range all {
		name := strings.Join(parts, "/")
		for n := 2; had[strings.ToLower(name)]; n++ {
			name = Numbered(strings.Join(parts, "/"), n)
		}
		had[strings.ToLower(name)] = true
		names = append(names, name)
	}
	return names
}

// Numbered is a name for one more file with the same: drawing-2.png.
func Numbered(name string, n int) string {
	end := path.Ext(name)
	return strings.TrimSuffix(name, end) + "-" + strconv.Itoa(n) + end
}

// plainName leaves letters, digits and what no system and no address takes for something else.
func plainName(name string) string {
	name = strings.Map(func(c rune) rune {
		switch {
		case unicode.IsLetter(c), unicode.IsNumber(c), unicode.IsMark(c), c == '.', c == '_', c == '-':
			return c
		case unicode.IsControl(c), c == '\'', c == '"':
			return -1
		}
		return '-'
	}, name)
	if letters := []rune(name); len(letters) > 80 {
		end := path.Ext(name)
		if len([]rune(end)) > 12 {
			end = ""
		}
		name = string(letters[:80-len([]rune(end))]) + end
	}
	return strings.Trim(strings.TrimLeft(name, ".-"), " ")
}

// Called is a short name for something that has only words.
func Called(text string) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsNumber(c) && !unicode.IsMark(c) })
	if name := plainName(strings.Join(words[:min(len(words), 7)], "-")); name != "" {
		return name
	}
	return "note"
}
