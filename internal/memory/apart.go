package memory

import (
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/pdf"
)

// A document comes from outside, and a few bytes of it can become as much text, memory and time as somebody wants. So this program takes
// it apart in a process of its own, which has an end for all three (docs/adr/0044, 9). Where that is reached the document counts as too large,
// and Agenity goes on. It is the same program once more, and it gets nothing but the bytes of the file.

const (
	mostMade  = 8 << 20     // bytes of text of one file: 3,000 pages
	mostRoom  = 640 << 20   // of memory. What reads PDF files takes up to 340 MB for a moment, and all with it up to 512
	whenTight = 384 << 20   // when nobody else has any more
	longerNot = time.Minute // it stays so long after its last file
	apartName = "agenity-takes-a-file-apart"
)

var mostTaken = 4 * time.Minute // for one file. A PDF gives what it has of its pages after three

func init() {
	if len(os.Args) == 1 && os.Args[0] == apartName {
		takesApart(os.Stdin, os.Stdout)
		os.Exit(0)
	}
}

// job is a file, and taken is what was found in it.
type (
	job struct {
		Name    string
		Content []byte
		Pages   scanned
		Draw    int // the page of a PDF of which only a picture is wanted

		// Who opens a PDF: a tool of the image, or one elsewhere has done it already, and there is no Content.
		By    string
		Given *given
	}
	taken struct {
		Title string
		Found packed
		Waits []int
		Why   string // that nothing was

		Picture       *image.RGBA
		Width, Height float64
	}
)

// whys are the reasons why a document is not read. Any other error is one of Agenity, and not of the document.
var whys = []error{errPassword, errBroken, errLarge, errScan, errEmpty, errNobody}

func whyNot(err error) (why string, is bool) {
	if i := slices.IndexFunc(whys, func(w error) bool { return errors.Is(err, w) }); i >= 0 {
		return whys[i].Error(), true
	}
	return "", false
}

// takesApart is that process: it ends with whoever has started it, and when a file wants more than there is.
func takesApart(in io.Reader, out io.Writer) {
	debug.SetMemoryLimit(mostRoom / 4 * 3)                          // what nobody needs any more goes before that
	_ = os.WriteFile("/proc/self/oom_score_adj", []byte("1000"), 0) // Linux takes this one first when there is no memory left
	go func() {
		has := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
		for range time.Tick(20 * time.Millisecond) {
			metrics.Read(has)
			if takes := has[0].Value.Uint64() - has[1].Value.Uint64(); takes > mostRoom || takes > whenTight && tight("/sys/fs/cgroup") {
				os.Exit(1)
			}
		}
	}()
	jobs := make(chan job)
	go func() {
		get := gob.NewDecoder(in)
		for {
			var j job
			if get.Decode(&j) != nil { // nobody waits any more
				os.Exit(0)
			}
			jobs <- j
		}
	}()
	send := gob.NewEncoder(out)
	for j := range jobs {
		if send.Encode(j.take()) != nil {
			return
		}
	}
}

// tight says whether the container is almost full. What is over then ends all that is in it.
func tight(group string) bool {
	number := func(file, key string) (n int64, err error) {
		b, err := os.ReadFile(filepath.Join(group, file))
		_, after, _ := strings.Cut("\n"+string(b), "\n"+key)
		line, _, _ := strings.Cut(after, "\n")
		if err == nil {
			n, err = strconv.ParseInt(line, 10, 64) // "max" is no limit
		}
		return n, err
	}
	most, none := number("memory.max", "")
	used, unknown := number("memory.current", "")
	files, _ := number("memory.stat", "inactive_file ") // they go when somebody needs the memory
	return none == nil && unknown == nil && most-used+files < 64<<20
}

func (j job) take() (t taken) {
	defer func() {
		if recover() != nil { // its reader did not think of such a file
			t = taken{Why: errBroken.Error()}
		}
	}()
	if j.Draw > 0 {
		tool, _ := pdf.Built.Of(j.By)
		var err error
		if t.Picture, t.Width, t.Height, err = tool.Draw(context.Background(), j.Content, j.Draw); err != nil {
			t = taken{Why: errBroken.Error()}
		}
		return t
	}
	r, err := formatOf(j.Name)(j)
	size := 0
	for _, p := range r.pieces {
		size += len(p.head) + len(p.body) + 100
	}
	if size > mostMade {
		r, err = reading{}, errLarge
	}
	t = taken{Title: r.title, Found: packs(r.pieces, r.left), Waits: r.waits}
	if err != nil {
		t.Why = err.Error()
	}
	return t
}

// aside is the process as Agenity sees it. One file has its turn after the other, so the memory of two never comes together.
var aside = struct {
	turn chan struct{}
	is   *helper
}{turn: make(chan struct{}, 1)}

type helper struct {
	cmd   *exec.Cmd
	in    io.WriteCloser
	send  *gob.Encoder
	get   *gob.Decoder
	files int
	last  time.Time
}

// apart takes a document apart. An error that whyNot does not know is one of Agenity, or nobody waits for it any more.
func apart(ctx context.Context, by PDFs, name string, content []byte, pages scanned) (reading, error) {
	j := job{Name: name, Content: content, Pages: pages}
	if isPDF(name) {
		if err := j.goesTo(ctx, by); err != nil {
			return reading{}, err
		}
	}
	t, err := j.aside(ctx)
	r := reading{title: t.Title, waits: t.Waits}
	r.pieces, r.left = t.Found.reading()
	return r, err
}

func (j job) aside(ctx context.Context) (taken, error) {
	select {
	case <-ctx.Done():
		return taken{}, ctx.Err()
	case aside.turn <- struct{}{}:
	}
	defer func() { <-aside.turn }()
	for {
		if aside.is == nil {
			h, err := starts()
			if err != nil {
				return taken{}, fmt.Errorf("what takes documents apart does not start: %w", err)
			}
			aside.is = h
		}
		h := aside.is
		h.files++
		t, err := h.take(ctx, j)
		switch h.last = time.Now(); {
		case err == nil:
			time.AfterFunc(longerNot, rests)
			if i := slices.IndexFunc(whys, func(w error) bool { return w.Error() == t.Why }); i >= 0 {
				return t, whys[i]
			}
			return t, nil
		case ctx.Err() != nil:
			h.ends()
			return taken{}, ctx.Err()
		}
		h.ends()
		if h.files == 1 || errors.Is(err, errLarge) {
			fmt.Fprintln(os.Stderr, "memory: a document takes more time or memory than one may have, so it is passed over")
			return taken{}, errLarge
		} // else it can have had too much left of those before
	}
}

func starts() (*helper, error) {
	program := "/proc/self/exe" // also when a newer one lies in its place meanwhile
	if _, err := os.Stat(program); err != nil {
		if program, err = os.Executable(); err != nil {
			return nil, err
		}
	}
	cmd := &exec.Cmd{Path: program, Args: []string{apartName}, Env: []string{}, Dir: "/"} // nothing of what Agenity knows is in it
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &helper{cmd: cmd, in: in, send: gob.NewEncoder(in), get: gob.NewDecoder(out)}, nil
}

func (h *helper) take(ctx context.Context, j job) (t taken, err error) {
	ctx, cancel := context.WithTimeoutCause(ctx, mostTaken, errLarge)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = h.cmd.Process.Kill() })
	if err = h.send.Encode(j); err == nil {
		err = h.get.Decode(&t)
	}
	if !stop() {
		return t, context.Cause(ctx)
	}
	return t, err
}

func (h *helper) ends() {
	_ = h.in.Close()
	_ = h.cmd.Process.Kill()
	_ = h.cmd.Wait() // that it was killed is no news
	if aside.is == h {
		aside.is = nil
	}
}

// rests ends the process when nobody has needed it for a while.
func rests() {
	select {
	case aside.turn <- struct{}{}:
	default:
		return
	}
	defer func() { <-aside.turn }()
	if h := aside.is; h != nil && time.Since(h.last) >= longerNot {
		h.ends()
	}
}

// unless does what takes a while and changes nothing. When nobody waits for it any more, nobody waits for its end either.
func unless[T any](ctx context.Context, do func() T) (t T, err error) {
	done := make(chan T, 1)
	go func() { done <- do() }()
	select {
	case <-ctx.Done():
		return t, ctx.Err()
	case t = <-done:
		return t, nil
	}
}

// longestBlock is how many letters of a paragraph, or of a row of a table, stand together. No text that somebody writes has more: such a one
// is cut, because rules look at each of them as a whole.
const longestBlock = 20_000

func cutLong(blocks []block) (all []block) {
	long := func(b block) bool {
		return len(b.text) > longestBlock && (!b.table || slices.ContainsFunc(strings.Split(b.text, "\n"), func(row string) bool { return len(row) > longestBlock }))
	}
	if !slices.ContainsFunc(blocks, long) {
		return blocks
	}
	for _, b := range blocks {
		for cuts := long(b); cuts && len(b.text) > longestBlock; {
			at := longestBlock
			for _, end := range []string{"\n", ". ", " "} {
				if i := strings.LastIndex(b.text[:longestBlock], end); i > longestBlock/2 {
					at = i + len(end)
					break
				}
			}
			for at > 0 && b.text[at]&0xC0 == 0x80 { // inside of a letter
				at--
			}
			one := b
			one.text = strings.TrimSpace(b.text[:at])
			all, b.text, b.depth = append(all, one), strings.TrimSpace(b.text[at:]), 0
		}
		all = append(all, b)
	}
	return all
}
