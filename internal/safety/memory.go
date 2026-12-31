package safety

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
	"time"
)

// Memory is what is remembered of the files of a project: what the rules said of a file stays true as long as neither the file nor
// a rule changes. So each round looks only at what is new in it. It lies in one file beside the commits, and no line of the project and no secret is in it.
type Memory struct {
	File string

	mu  sync.Mutex
	was *remembered
	new bool // it has changed since it was written
}

type remembered struct {
	Leaks string             `json:"leaks"` // the version of the program with its rules
	Code  string             `json:"code"`  // the version of our rules and of the program
	Files map[string]*looked `json:"files"` // by the blob and the name
	Locks map[string]*locked `json:"locks"`
}

// looked is what is known of a file. A nil list says that nobody has looked, an empty one that there is nothing.
type looked struct {
	Day   int     `json:"d"` // when somebody asked for it last, in days since 1970
	Leaks *[]spot `json:"s,omitempty"`
	Code  *[]spot `json:"c,omitempty"`
}

// spot is a finding in a file.
type spot struct {
	Rule  string `json:"r"`
	Line  int    `json:"l"`
	Sum   string `json:"t"` // of its rule and its lines, see lines.of
	Level string `json:"v"`
}

// locked is what is known of a lock file by the data of a day.
type locked struct {
	Day       string   `json:"day"`
	Used      int      `json:"d"`
	Libraries []string `json:"libraries,omitempty"` // with their versions
	Found     []fault  `json:"found,omitempty"`
}

const forgets = 30 // days after which nobody has asked for a file any more

func today(now time.Time) int { return int(now.Unix() / 86400) }

// open reads it. The caller holds mu.
func (m *Memory) open() *remembered {
	if m.was != nil {
		return m.was
	}
	m.was = &remembered{}
	if text, err := os.ReadFile(m.File); err == nil {
		if err := json.Unmarshal(text, m.was); err != nil { // then all is looked at again
			fmt.Fprintf(os.Stderr, "safety: %s: %v\n", m.File, err)
			m.was = &remembered{}
		}
	}
	leaks, code := VersionOf(Leaks), RulesVersion()+" "+VersionOf(Code)
	if m.was.Files == nil {
		m.was.Files = map[string]*looked{}
	}
	if m.was.Locks == nil {
		m.was.Locks = map[string]*locked{}
	}
	for _, one := range m.was.Files {
		if m.was.Leaks != leaks {
			one.Leaks = nil
		}
		if m.was.Code != code {
			one.Code = nil
		}
	}
	m.was.Leaks, m.was.Code = leaks, code
	return m.was
}

// knows says whether all was looked at that is looked at in this file.
func (m *Memory) knows(f File) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	is := m.open().Files[f.key()]
	return is != nil && is.Leaks != nil && (is.Code != nil || !isCode(f.Path) || f.Commit != "")
}

// spots are those that a program has found in a file, and false when it has not looked there.
func (m *Memory) spots(f File, program string) ([]spot, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	is := m.open().Files[f.key()]
	if is == nil {
		return nil, false
	}
	found := is.Leaks
	if program == Code {
		found = is.Code
	}
	if now := today(time.Now()); is.Day != now {
		is.Day, m.new = now, true
	}
	if found == nil {
		return nil, false
	}
	return *found, true
}

func (m *Memory) learns(f File, program string, found []spot) {
	m.mu.Lock()
	defer m.mu.Unlock()
	was := m.open()
	is := was.Files[f.key()]
	if is == nil {
		is = &looked{}
		was.Files[f.key()] = is
	}
	if found == nil {
		found = []spot{}
	}
	slices.SortFunc(found, func(a, b spot) int { return a.Line - b.Line })
	if program == Code {
		is.Code = &found
	} else {
		is.Leaks = &found
	}
	is.Day, m.new = today(time.Now()), true
}

// locks puts at each lock file what is known of it by the data of that day.
func (m *Memory) locks(all map[string]*lock, day string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	was := m.open()
	for key, one := range all {
		if is := was.Locks[key]; is != nil && is.Day == day && day != "" {
			one.is = is
		}
	}
}

func (m *Memory) learnsLock(l *lock) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l.is.Used = today(time.Now())
	m.open().Locks[l.key()], m.new = l.is, true
}

// keep writes it to the disk, without what nobody has asked for in a long time.
func (m *Memory) keep(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.new {
		return
	}
	was := m.open()
	for key, one := range was.Files {
		if today(now)-one.Day > forgets {
			delete(was.Files, key)
		}
	}
	for key, one := range was.Locks {
		if today(now)-one.Used > forgets {
			delete(was.Locks, key)
		}
	}
	text, err := json.Marshal(was)
	if err == nil {
		err = wholly(m.File, 0o600, func(to io.Writer) error { _, err := to.Write(text); return err })
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "safety: what was looked at is not kept: %v\n", err)
		return
	}
	m.new = false
}
