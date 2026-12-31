package drive

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	var all []byte
	var want []string
	for i := range 200 {
		text := strings.Repeat(string(rune('a'+i%26)), i*3)
		all = append(all, lineFrame(int64(i), []byte("L"+text))...)
		want = append(want, fmt.Sprintf("line %d L%s true", i, text))
		if i%3 == 0 {
			all = append(all, "somebody else speaks\r\n"...)
		}
		if i%5 == 0 {
			all = append(all, frame("took", "run", fmt.Sprint(i))...)
			want = append(want, fmt.Sprintf("took run %d", i))
		}
	}
	for round := range 50 {
		var got []string
		var other bytes.Buffer
		s := &split{other: func(b []byte) { other.Write(b) }, frame: func(verb string, rest []byte) {
			if verb == "line" {
				n, text, ok := readLine(rest)
				got = append(got, fmt.Sprintf("line %d %s %t", n, text, ok))
				return
			}
			got = append(got, verb+" "+string(rest))
		}}
		for rest := all; len(rest) > 0; {
			n := min(1+rand.IntN(1+round*20), len(rest))
			_, _ = s.Write(bytes.Clone(rest[:n]))
			rest = rest[n:]
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("round %d: %d messages of %d", round, len(got), len(want))
		}
		if n := strings.Count(other.String(), "somebody else speaks"); n != 67 {
			t.Fatalf("round %d: the other text came %d times", round, n)
		}
	}
}

func TestReadLineSeesHarm(t *testing.T) {
	whole := bytes.TrimPrefix(lineFrame(7, []byte(`L{"a":1}`)), []byte("\x1eline "))
	whole = whole[:len(whole)-1]
	if _, _, ok := readLine(whole); !ok {
		t.Fatal("a whole line")
	}
	for i := range whole {
		harmed := bytes.Clone(whole)
		harmed[i] ^= 1
		if n, text, ok := readLine(harmed); ok && (n != 7 || string(text) != `L{"a":1}`) && i > 1 {
			t.Errorf("byte %d: %d %s", i, n, text)
		}
	}
}

func TestStore(t *testing.T) {
	change(t, &partSize, 100)
	dir := t.TempDir()
	s, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	add := func(s *store, from, to int) {
		for i := from; i <= to; i++ {
			if err := s.add(lineOut, fmt.Appendf(nil, "line %d", i)); err != nil {
				t.Fatal(err)
			}
		}
	}
	reads := func(s *store, from, first, last int64) {
		t.Helper()
		in := &lines{s: s}
		defer in.close()
		in.seek(from)
		for n := first; n <= last; n++ {
			got, text, err := in.read()
			if err != nil || got != n || string(text) != fmt.Sprintf("Lline %d", n) {
				t.Fatalf("from %d: %d %q %v, not %d", from, got, text, err, n)
			}
		}
	}
	add(s, 1, 100)
	reads(s, 1, 1, 100)
	reads(s, 57, 57, 100)
	id := s.id
	s.keeps(60)
	files, _ := filepath.Glob(filepath.Join(dir, "*"+partEnd))
	if len(files) > 7 {
		t.Errorf("%d files for 40 lines", len(files))
	}
	first := s.parts[0].first
	if first > 61 || first < 45 {
		t.Errorf("the oldest line is %d", first)
	}
	reads(s, 1, first, 100) // who asks for what is gone gets what is there
	// It ends in the middle of a line.
	_, _ = s.file.WriteString("Lhalf")
	s.close()
	if s, err = openStore(dir); err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if s.id != id || s.newest() != 100 {
		t.Errorf("after a start: %s %d", s.id, s.newest())
	}
	add(s, 101, 130)
	reads(s, 90, 90, 130)
}
