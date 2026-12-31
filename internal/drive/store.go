package drive

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"
)

// store keeps the lines of a program until the log of Agenity has them. It is a row of files, each
// named after the number of its first line, so that a whole one can be deleted.
type store struct {
	dir string
	id  string

	mu      sync.Mutex
	changed *sync.Cond
	parts   []part // the oldest first; the last one is written to
	file    *os.File
	last    int64 // the number of the newest line
	kept    int64 // the log has all up to here
	closed  bool
}

type part struct {
	first int64
	size  int64
}

// Tests make them smaller.
var (
	partSize  int64 = 8 << 20
	mostStore int64 = 1 << 30 // that wait for the log. Then the program has to wait
)

const (
	partEnd  = ".lines"
	nameFile = "store" // the ID of the store
)

func openStore(dir string) (*store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &store{dir: dir}
	s.changed = sync.NewCond(&s.mu)
	id, err := os.ReadFile(filepath.Join(dir, nameFile))
	if s.id = strings.TrimSpace(string(id)); errors.Is(err, os.ErrNotExist) || err == nil && s.id == "" {
		s.id = uuid.NewString()
		err = os.WriteFile(filepath.Join(dir, nameFile), []byte(s.id), 0o600)
	}
	if err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*"+partEnd))
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	for _, f := range files {
		var p part
		if _, err := fmt.Sscanf(filepath.Base(f), "%d"+partEnd, &p.first); err != nil {
			continue
		}
		s.parts = append(s.parts, p)
	}
	if len(s.parts) == 0 {
		return s, s.nextPart()
	}
	// The last one tells the newest number. A line without an end was never whole.
	newest := &s.parts[len(s.parts)-1]
	text, err := os.ReadFile(s.path(newest.first))
	if err != nil {
		return nil, err
	}
	whole := text[:bytes.LastIndexByte(text, '\n')+1]
	s.last = newest.first - 1 + int64(bytes.Count(whole, []byte{'\n'}))
	newest.size = int64(len(whole))
	if s.file, err = os.OpenFile(s.path(newest.first), os.O_WRONLY, 0o600); err != nil {
		return nil, err
	}
	if err = s.file.Truncate(newest.size); err == nil {
		_, err = s.file.Seek(0, io.SeekEnd)
	}
	for i := range s.parts[:len(s.parts)-1] {
		if info, err := os.Stat(s.path(s.parts[i].first)); err == nil {
			s.parts[i].size = info.Size()
		}
	}
	return s, err
}

func (s *store) path(first int64) string {
	return filepath.Join(s.dir, fmt.Sprintf("%016d%s", first, partEnd))
}

func (s *store) nextPart() error {
	f, err := os.OpenFile(s.path(s.last+1), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if s.file != nil {
		_ = s.file.Close()
	}
	s.file, s.parts = f, append(s.parts, part{first: s.last + 1})
	return nil
}

// add stores a line. It waits while too many are there that the log does not have.
func (s *store) add(kind byte, text []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for !s.closed && s.sizeLocked() > mostStore {
		s.changed.Wait()
	}
	if s.closed {
		return os.ErrClosed
	}
	now := &s.parts[len(s.parts)-1]
	if now.size >= partSize {
		if err := s.nextPart(); err != nil {
			return err
		}
		now = &s.parts[len(s.parts)-1]
	}
	line := make([]byte, 0, len(text)+2)
	line = append(append(append(line, kind), text...), '\n')
	if _, err := s.file.Write(line); err != nil {
		_ = s.file.Truncate(now.size) // a half line would take the number of the next one
		_, _ = s.file.Seek(now.size, io.SeekStart)
		return err
	}
	now.size += int64(len(line))
	s.last++
	s.changed.Broadcast()
	return nil
}

func (s *store) sizeLocked() (all int64) {
	for _, p := range s.parts {
		all += p.size
	}
	return all
}

// keeps notes that the log has all lines up to n.
func (s *store) keeps(n int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kept = max(s.kept, min(n, s.last))
	for len(s.parts) > 1 && s.parts[1].first <= s.kept+1 {
		_ = os.Remove(s.path(s.parts[0].first))
		s.parts = s.parts[1:]
	}
	s.changed.Broadcast()
}

func (s *store) newest() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

func (s *store) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	_ = s.file.Close()
	s.changed.Broadcast()
}

// lines reads a store from a place on. Only one goroutine may use it.
type lines struct {
	s    *store
	next int64
	file *os.File
	in   *bufio.Reader
	part int64 // the first number of the file that is open
	at   int64 // the number of the line that in gives next
}

func (l *lines) seek(n int64) {
	l.close()
	l.next = n
}

func (l *lines) close() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}

// read gives the next line, which has to be there. A line that the store does not have any more is
// left out: the log has it.
func (l *lines) read() (n int64, text []byte, err error) {
	l.s.mu.Lock()
	var in part
	oldest := l.s.parts[0].first
	for _, p := range l.s.parts {
		if p.first <= max(l.next, oldest) {
			in = p
		}
	}
	l.s.mu.Unlock()
	if l.next < oldest {
		l.close()
		l.next = oldest
	}
	if l.file == nil || l.part != in.first || l.at > l.next {
		l.close()
		if l.file, err = os.Open(l.s.path(in.first)); err != nil {
			return 0, nil, err
		}
		l.in, l.part, l.at = bufio.NewReaderSize(l.file, 64<<10), in.first, in.first
	}
	for {
		line, err := l.in.ReadBytes('\n')
		if err != nil {
			l.close()
			return 0, nil, err
		}
		l.at++
		if l.at-1 == l.next {
			l.next++
			return l.at - 1, line[:len(line)-1], nil
		}
	}
}
