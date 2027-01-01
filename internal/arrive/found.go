package arrive

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	_ "modernc.org/sqlite" // the driver that the program has anyway
)

// What the programs of a terminal keep for a folder, on the computer where Agenity runs (docs/adr/0056, 7): their files of
// rules, their memory, and the last summary of a conversation. Nothing else is opened, and of a conversation nothing
// but that summary is kept.

const (
	mostFolders = 400
	mostTalks   = 3 // the newest of a folder in which a summary is looked for
	longestLine = 32 << 20
	mostOfTalk  = 512 << 20 // the end of one is read, and a summary stands near it
)

// lookTime is how long all of it may take. A page waits for it.
var lookTime = 12 * time.Second

// Found is one program with what it has.
type Found struct {
	Program string `json:"program"` // its name for a person
	Files   []Raw  `json:"-"`
}

// Here looks into the home of a person. is says whether a folder is a copy of the repository that it is about.
//
// Each folder is opened as a root of its own, so no link in it leads out, and only plain files are read: what lies there can have been put there
// by an agent that worked for somebody else.
func Here(home string, is func(folder string) bool) (all []Found) {
	h := &looks{home: home, is: is, known: map[string]bool{}, until: time.Now().Add(lookTime)}
	for _, one := range []struct {
		name string
		look func() []Raw
	}{{"Claude Code", h.claude}, {"Codex", h.codex}, {"OpenCode", h.openCode}} {
		if files := one.look(); len(files) > 0 {
			for i := range files {
				files[i].From = one.name
			}
			all = append(all, Found{one.name, files})
		}
	}
	return all
}

type looks struct {
	home  string
	is    func(string) bool
	known map[string]bool
	until time.Time
}

func (h *looks) ours(folder string) bool {
	if folder == "" || !time.Now().Before(h.until) {
		return false
	}
	is, seen := h.known[folder]
	if !seen {
		is = h.is(folder)
		h.known[folder] = is
	}
	return is
}

// room is a folder that is read, and nothing outside of it.
type room struct {
	*os.Root
	h *looks
}

// in opens a folder, nil when there is none.
func (h *looks) in(folder string) *room {
	r, err := os.OpenRoot(folder)
	if err != nil {
		return nil
	}
	return &room{r, h}
}

// under opens a folder within. A link is none.
func (p *room) under(name string) *room {
	if info, err := p.Lstat(name); err != nil || !info.IsDir() {
		return nil
	}
	r, err := p.OpenRoot(name)
	if err != nil {
		return nil
	}
	return &room{r, p.h}
}

var errNoFile = errors.New("this is no plain file")

// plain opens a file. It does not wait for one that is a pipe, and looks again at what it has opened: something else can have
// taken its place meanwhile.
func (p *room) plain(name string) (*os.File, os.FileInfo, error) {
	was, err := p.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !was.Mode().IsRegular() {
		return nil, nil, errNoFile
	}
	f, err := p.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	if is, err := f.Stat(); err != nil || !is.Mode().IsRegular() || !os.SameFile(was, is) {
		f.Close()
		return nil, nil, errNoFile
	}
	return f, was, nil
}

// file reads one, nothing when there is none. A link is named and not followed.
func (p *room) file(name string, everywhere bool) []Raw {
	one := Raw{Name: p.h.shown(filepath.Join(p.Name(), name)), Everywhere: everywhere}
	if info, err := p.Lstat(name); err == nil && info.Mode()&os.ModeSymlink != 0 {
		one.Why = WhyLink
		return []Raw{one}
	}
	f, info, err := p.plain(name)
	if err != nil || info.Size() > longest || info.Size() == 0 {
		if f != nil {
			f.Close()
		}
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, longest+1))
	if err != nil || len(b) > longest || !isText(b) {
		return nil
	}
	one.Changed, one.Content = info.ModTime(), b
	return []Raw{one}
}

func (h *looks) shown(at string) string {
	if rel, err := filepath.Rel(h.home, at); err == nil && !strings.HasPrefix(rel, "..") {
		return "~/" + filepath.ToSlash(rel)
	}
	return filepath.ToSlash(at)
}

// named are the names of what fits to a pattern, in their order.
func (p *room) named(pattern string) []string {
	found, _ := fs.Glob(p.FS(), pattern) // it does not look behind a link that leads out
	slices.Sort(found)
	return found
}

func (p *room) all(everywhere bool, pattern string) (all []Raw) {
	found := p.named(pattern)
	for _, name := range found[:min(len(found), 100)] {
		all = append(all, p.file(name, everywhere)...)
	}
	return all
}

// newest are the plain files of these names, the one that was written last first.
func (p *room) newest(pattern string) []string {
	at := map[string]time.Time{}
	var found []string
	for _, name := range p.named(pattern) {
		if info, err := p.Lstat(name); err == nil && info.Mode().IsRegular() {
			at[name], found = info.ModTime(), append(found, name)
		}
	}
	slices.SortFunc(found, func(a, b string) int { return cmp.Or(at[b].Compare(at[a]), strings.Compare(a, b)) })
	return found
}

func summary(program, text string, changed time.Time) []Raw {
	if text = strings.TrimSpace(text); text == "" {
		return nil
	}
	return []Raw{{Name: "The last summary of " + program + ".md", Changed: changed, Content: []byte(text)}}
}

// https://code.claude.com/docs/en/memory
//
// Two folders can share one name there: "a.b" and "a-b" are both "a-b". So each conversation is asked where it ran, and what is written for
// all of them together is taken only when all of them ran in ours.
func (h *looks) claude() (all []Raw) {
	root := h.in(filepath.Join(h.home, ".claude"))
	if root == nil {
		return nil
	}
	defer root.Close()
	type talk struct {
		last    string
		changed time.Time
	}
	var talks []talk
	ours := map[string]bool{}
	folders := root.named("projects/*")
	for _, name := range folders[:min(len(folders), mostFolders)] {
		dir := root.under(name)
		if dir == nil {
			continue
		}
		others, looked := 0, 0
		for _, its := range dir.newest("*.jsonl") {
			cwd := ""
			_, _ = dir.lines(its, false, func(line []byte) bool { // its first ones can be without
				var is struct {
					Cwd string `json:"cwd"`
				}
				if bytes.Contains(line, []byte(`"cwd"`)) && json.Unmarshal(line, &is) == nil {
					cwd = is.Cwd
				}
				return cwd == ""
			})
			if !h.ours(cwd) {
				if cwd != "" || !time.Now().Before(h.until) { // one without a place says nothing
					others++
				}
				continue
			}
			if ours[cwd] = true; looked == mostTalks {
				continue
			}
			looked++
			last := ""
			changed, _ := dir.lines(its, true, func(line []byte) bool {
				var is struct {
					Summary bool   `json:"isCompactSummary"`
					Cwd     string `json:"cwd"`
					Message struct {
						Content json.RawMessage `json:"content"`
					} `json:"message"`
				}
				if bytes.Contains(line, []byte(`"isCompactSummary"`)) && json.Unmarshal(line, &is) == nil && is.Summary && (is.Cwd == "" || h.ours(is.Cwd)) {
					last = textIn(is.Message.Content)
				}
				return true
			})
			if last != "" {
				talks, looked = append(talks, talk{last, changed}), mostTalks
			}
		}
		switch {
		case others > 0 && looked > 0:
			for _, one := range dir.named("memory/*.md") {
				all = append(all, Raw{Name: h.shown(filepath.Join(dir.Name(), one)), Why: WhyOther})
			}
		case looked > 0:
			all = append(all, dir.all(false, "memory/*.md")...)
		}
		dir.Close()
	}
	if len(ours) == 0 {
		return nil
	}
	for _, cwd := range slices.Sorted(maps.Keys(ours)) {
		if dir := h.in(cwd); dir != nil {
			all = append(all, dir.file("CLAUDE.local.md", false)...)
			all = append(all, dir.all(false, ".claude/rules/*.md")...)
			dir.Close()
		}
	}
	all = append(all, root.file("CLAUDE.md", true)...)
	all = append(all, root.all(true, "rules/*.md")...)
	if len(talks) > 0 {
		last := slices.MaxFunc(talks, func(x, y talk) int { return x.changed.Compare(y.changed) })
		all = append(all, summary("Claude Code", last.last, last.changed)...)
	}
	return all
}

func (h *looks) codex() (all []Raw) {
	root := h.in(filepath.Join(h.home, ".codex"))
	if root == nil {
		return nil
	}
	defer root.Close()
	talks := root.newest("sessions/*/*/*/rollout-*.jsonl")
	ours := false
	for _, talk := range talks[:min(len(talks), mostFolders)] {
		cwd, last := "", ""
		_, _ = root.lines(talk, false, func(line []byte) bool {
			var is struct {
				Type    string `json:"type"`
				Payload struct {
					Cwd string `json:"cwd"`
				} `json:"payload"`
			}
			if json.Unmarshal(line, &is) == nil && is.Type == "session_meta" {
				cwd = is.Payload.Cwd
			}
			return false // it is the first one
		})
		if !h.ours(cwd) {
			continue
		}
		ours = true
		changed, _ := root.lines(talk, true, func(line []byte) bool {
			var is struct {
				Type    string `json:"type"`
				Payload struct {
					Message string `json:"message"`
				} `json:"payload"`
			}
			if bytes.Contains(line, []byte(`"compacted"`)) && json.Unmarshal(line, &is) == nil && is.Type == "compacted" {
				last = is.Payload.Message
			}
			return true
		})
		if last != "" {
			all = append(all, summary("Codex", last, changed)...)
			break
		}
	}
	if !ours {
		return nil
	}
	return append(root.file("AGENTS.md", true), all...)
}

// openCode reads its database without changing it. When another version has made it in another way there is no summary.
func (h *looks) openCode() (all []Raw) {
	root := h.in(filepath.Join(h.home, ".local", "share", "opencode"))
	if root == nil {
		return nil
	}
	defer root.Close()
	info, err := root.Lstat("opencode.db")
	if err != nil {
		return nil
	}
	for _, name := range []string{"opencode.db", "opencode.db-wal", "opencode.db-shm"} { // the driver opens them by their names
		if is, err := root.Lstat(name); err == nil && !is.Mode().IsRegular() {
			return nil
		}
	}
	at := filepath.Join(root.Name(), "opencode.db")
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: at}).EscapedPath()+"?mode=ro&_pragma=busy_timeout(2000)")
	if err != nil {
		return nil
	}
	defer db.Close()
	ctx, end := context.WithDeadline(context.Background(), h.until)
	defer end()
	rows, err := db.QueryContext(ctx, `SELECT id, directory FROM session ORDER BY time_updated DESC LIMIT 400`)
	if err != nil {
		return nil
	}
	var ours []string
	for rows.Next() {
		var id, folder string
		if rows.Scan(&id, &folder) == nil && h.ours(folder) {
			ours = append(ours, id)
		}
	}
	rows.Close()
	if len(ours) == 0 {
		return nil
	}
	if its := h.in(filepath.Join(h.home, ".config", "opencode")); its != nil {
		all = its.file("AGENTS.md", true)
		its.Close()
	}
	for _, id := range ours[:min(len(ours), mostTalks)] {
		var text string
		if db.QueryRowContext(ctx, `SELECT group_concat(json_extract(p.data, '$.text'), char(10)) FROM part p JOIN message m ON m.id = p.message_id
			WHERE m.id = (SELECT id FROM message WHERE session_id = ? AND json_extract(data, '$.summary') = 1 ORDER BY time_created DESC LIMIT 1)
			AND json_extract(p.data, '$.type') = 'text'`, id).Scan(&text) == nil && text != "" {
			return append(all, summary("OpenCode", text, info.ModTime())...)
		}
	}
	return all
}

var errLate = errors.New("there is no time left")

// lines gives the lines of a file until do says that it is enough, and says when it was written. Of a very large one it can give the last part
// alone.
func (p *room) lines(name string, last bool, do func(line []byte) (goesOn bool)) (changed time.Time, err error) {
	f, info, err := p.plain(name)
	if err != nil {
		return changed, err
	}
	defer f.Close()
	changed = info.ModTime()
	partial := last && info.Size() > mostOfTalk
	if partial {
		if _, err := f.Seek(-mostOfTalk, io.SeekEnd); err != nil {
			return changed, err
		}
	}
	in := bufio.NewReaderSize(io.LimitReader(f, info.Size()), 1<<20) // what is written meanwhile waits for the next time
	var long []byte
	for {
		if !time.Now().Before(p.h.until) {
			return changed, errLate
		}
		b, err := in.ReadSlice('\n')
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			if len(long) < longestLine {
				long = append(long, b...)
			}
			continue
		case err != nil && !errors.Is(err, io.EOF):
			return changed, err
		}
		if len(long) > 0 {
			b = append(long, b...)
			long = nil
		}
		if len(b) > 0 && !partial && !do(b) || err != nil {
			return changed, nil
		}
		partial = false
	}
}

// textIn is the text of a message: a string, or parts with texts in them.
func textIn(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}
	var parts []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(content, &parts)
	all := []string{}
	for _, p := range parts {
		if p.Text != "" {
			all = append(all, p.Text)
		}
	}
	return strings.Join(all, "\n")
}
