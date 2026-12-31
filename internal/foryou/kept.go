package foryou

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
// in <state>/to-look-at/<id of the message>/<number>. What is kept for the person lies in
// <state>/kept-for-me/<id>, with its own names under files/ and with about.json, so that whoever reads
// that folder later needs nothing else.

// File is one that came with something to look at.
type File struct {
	Name string `json:"name"` // with its folders, as it lies at the agent
	Size int64  `json:"size"`
}

const (
	shownIn = "to-look-at"
	mineIn  = "kept-for-me"
	about   = "about.json"
)

// Mine is something that a person has kept for themselves.
type Mine struct {
	ID     string    `json:"id"`
	Person string    `json:"person,omitempty"` // who has kept it, "" for the first person. Nobody else sees it
	Text   string    `json:"text"`
	From   string    `json:"from"` // the agent that showed it
	Team   string    `json:"team,omitempty"`
	Ticket int       `json:"ticket,omitempty"`
	Repo   string    `json:"repo,omitempty"`
	At     time.Time `json:"at"`
	Kept   time.Time `json:"kept"`
	Files  []File    `json:"files"` // as they are called under files/
}

// Folder is where the files of something to look at lie.
func (l *List) Folder(id string) string {
	return filepath.Join(filepath.Dir(l.path), shownIn, local(id))
}

// MineAt is where all that lies which the person has kept for themselves.
func (l *List) MineAt() string { return filepath.Join(filepath.Dir(l.path), mineIn) }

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

// KeepForMe copies something to look at to what is the person's own. A second time it changes nothing.
func (l *List) KeepForMe(i Item, now time.Time) error {
	to := filepath.Join(l.MineAt(), local(i.ID))
	if _, err := os.Stat(filepath.Join(to, about)); err == nil {
		return nil
	}
	is := Mine{ID: i.ID, Person: i.Person, Text: i.Text, From: i.From, Team: i.Team, Ticket: i.Ticket, Repo: i.Repo, At: i.At, Kept: now.UTC(), Files: []File{}}
	part := to + ".part" // so that a half one is never taken for a whole
	if err := errors.Join(os.RemoveAll(part), os.MkdirAll(part, 0o700)); err != nil {
		return err
	}
	defer os.RemoveAll(part)
	for n, name := range Names(i.Files) {
		if err := l.copies(i, n, filepath.Join(part, "files", filepath.FromSlash(name))); err != nil {
			return err
		}
		is.Files = append(is.Files, File{name, i.Files[n].Size})
	}
	text, err := json.MarshalIndent(is, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(part, about), append(text, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(part, to)
}

func (l *List) copies(i Item, n int, to string) error {
	from, err := l.Shown(i, n)
	if err != nil {
		return err
	}
	defer from.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, from)
	return errors.Join(err, out.Close())
}

// Mine is all that the person has kept for themselves, the newest first.
func (l *List) Mine() []Mine {
	all := []Mine{}
	entries, _ := os.ReadDir(l.MineAt())
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(l.MineAt(), e.Name(), about))
		var is Mine
		if strings.HasSuffix(e.Name(), ".part") || errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err == nil {
			err = json.Unmarshal(b, &is)
		}
		if err != nil || is.ID != e.Name() {
			fmt.Fprintf(os.Stderr, "[for-you] what was kept as %s cannot be read: %v\n", e.Name(), err)
			continue
		}
		all = append(all, is)
	}
	slices.SortFunc(all, func(a, b Mine) int { return b.Kept.Compare(a.Kept) })
	return all
}

// MyFile opens a file of what the person has kept, and says how it is called.
func (l *List) MyFile(id string, n int) (*os.File, string, error) {
	for _, m := range l.Mine() {
		if m.ID == id && n >= 0 && n < len(m.Files) && filepath.IsLocal(m.Files[n].Name) {
			f, err := os.Open(filepath.Join(l.MineAt(), id, "files", filepath.FromSlash(m.Files[n].Name)))
			return f, m.Files[n].Name, err
		}
	}
	return nil, "", fs.ErrNotExist
}

// DropMine takes something away that the person had kept.
func (l *List) DropMine(id string) error { return os.RemoveAll(filepath.Join(l.MineAt(), local(id))) }

// Sweep removes the files of messages that the list does not have any more. One that is just being
// copied has no message yet.
func (l *List) Sweep(now time.Time) {
	in := filepath.Join(filepath.Dir(l.path), shownIn)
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
