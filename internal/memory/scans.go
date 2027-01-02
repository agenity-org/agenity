package memory

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/pinned"
	"github.com/agenity-org/agenity/internal/trouble"
)

// Pages that are a picture: a scan, a photo of a page (docs/adr/0044, 8). To read one takes seconds, so nobody waits for
// it. Who reads a file notes such pages, and they are read behind everything else, the file with the fewest first. Each is
// put down as soon as it is read, and the file is learned again with what is there.

// scan is a page that was read from its picture.
type scan struct {
	Width  float64    `json:"width"`
	Height float64    `json:"height"`
	Words  []pdf.Word `json:"words,omitempty"`
	Dark   int        `json:"dark,omitempty"`   // lines that nobody could make out
	Failed bool       `json:"failed,omitempty"` // the page could not be drawn, or not read at all
}

// scanned are the pages of a file that were read from their pictures, by their number.
type scanned map[int]scan

func (s scan) page(nr int) pdf.Page {
	return pdf.Page{Nr: nr, Width: s.Width, Height: s.Height, Words: s.Words, Read: true}
}

func (s scan) pack() ([]byte, error) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	err := errors.Join(json.NewEncoder(z).Encode(s), z.Close())
	return b.Bytes(), err
}

func unpackScan(content []byte) (s scan, err error) {
	z, err := gzip.NewReader(bytes.NewReader(content))
	if err != nil {
		return s, err
	}
	return s, json.NewDecoder(z).Decode(&s)
}

// guarded leaves out the lines that give a password or a key away. That is done before a page is put down.
func (s scan) guarded() scan {
	var lines [][]pdf.Word
	for i, w := range s.Words {
		if i == 0 || w.Base != s.Words[i-1].Base || w.Turn != s.Words[i-1].Turn {
			lines = append(lines, nil)
		}
		lines[len(lines)-1] = append(lines[len(lines)-1], w)
	}
	texts := make([]string, len(lines))
	for i, l := range lines {
		for _, w := range l {
			if w.Space && texts[i] != "" {
				texts[i] += " "
			}
			texts[i] += w.Text
		}
	}
	if len(lines) == 0 {
		return s
	}
	s.Words = nil
	for i, now := range strings.Split(credential.Without(strings.Join(texts, "\n")), "\n") {
		l := lines[i]
		if now != texts[i] {
			one := l[0]
			for _, w := range l {
				one.Left, one.Right = min(one.Left, w.Left), max(one.Right, w.Right)
			}
			one.Text = now
			l = []pdf.Word{one}
		}
		s.Words = append(s.Words, l...)
	}
	return s
}

// photo is a picture of one page.
func photo(pages scanned) (reading, error) {
	s, is := pages[1]
	switch {
	case !is:
		return reading{waits: []int{1}}, errScan
	case s.Failed:
		return reading{}, errBroken
	case len(s.Words) == 0:
		return reading{}, errEmpty
	}
	title, blocks := layout([]pdf.Page{s.page(1)})
	for i := range blocks {
		blocks[i].page = 0 // it is one of a book, and nobody says which
	}
	r := reading{title: title, pieces: assemble(blocks), left: left{"read": 1}}
	if s.Dark > 0 {
		r.left["dark"] = s.Dark
	}
	return r, nil
}

// ScanFiles are what it takes to read a scan: who does it, and the files of that tool, which are no part of the program.
type ScanFiles struct {
	Who  func(project string) (ocr.By, error) // who reads the scans of a project. nil is the tool that is part of the image, for all of them
	Dir  string                               // where files lie. "" is nowhere, and then only a tool without files reads
	From func(pinned.File) string             // the address of one that is not there
	Many func(takes int64) int                // how many pages are read at the same time now, when each takes so many bytes: 0 is no room
}

func (f ScanFiles) who(project string) (ocr.By, error) {
	if f.Who == nil {
		return connectors.Here.Scanner("")
	}
	return f.Who(project)
}

func (f ScanFiles) are(by ocr.By) bool {
	files := by.Tool.Files()
	return len(files) == 0 || f.Dir != "" && pinned.Here(files, f.Dir)
}

func (f ScanFiles) canCome(by ocr.By) bool { return !f.are(by) && f.Dir != "" && f.From != nil }

func (f ScanFiles) many(by ocr.By) int {
	if f.Many == nil {
		return 1
	}
	return f.Many(by.Tool.Takes())
}

// fetches are the files on their way, by the connector that needs them.
type fetches struct {
	mu sync.Mutex
	of map[string]*fetching
}

type fetching struct {
	runs bool
	came int64
	said string
}

// Scans says how far the pages that are pictures are read, of a file or of a project.
type Scans struct {
	Files   int    `json:"files,omitempty"` // that have pages which wait
	Pages   int    `json:"pages"`
	Waiting int    `json:"waiting"`          // of them
	By      string `json:"by,omitempty"`     // who reads them
	Nobody  string `json:"nobody,omitempty"` // why nobody does
	Here    bool   `json:"here"`             // the files are here that it takes to read them
	Tight   bool   `json:"tight,omitempty"`  // there is no room in the memory for a reader now
	Size    int64  `json:"size,omitempty"`   // else, how much there is to fetch, in bytes
	Fetches bool   `json:"fetches,omitempty"`
	Came    int64  `json:"came,omitempty"`
	Said    string `json:"said,omitempty"` // why they could not be fetched
}

// scans are nil when the project has no such pages, or this file, when a sum is given.
func (k *Keeper) scans(ctx context.Context, project, sum string) (*Scans, error) {
	all, err := k.o.Store.ScansOf(ctx, project)
	if err != nil {
		return nil, err
	}
	by, none := k.o.Scans.who(project)
	out := &Scans{By: by.Name}
	if none != nil {
		out.Nobody = none.Error()
	} else {
		out.Here = k.o.Scans.are(by)
	}
	for _, s := range all {
		if sum != "" && s.Sum != sum {
			continue
		}
		out.Pages += s.Pages
		if out.Waiting += s.Waiting; s.Waiting > 0 {
			out.Files++
		}
	}
	if out.Pages == 0 {
		return nil, nil
	}
	k.mu.Lock()
	out.Tight = out.Here && k.tight
	k.mu.Unlock()
	if none == nil && k.o.Scans.canCome(by) {
		out.Size = pinned.Size(by.Tool.Files())
		k.fetch.mu.Lock()
		defer k.fetch.mu.Unlock()
		if f := k.fetch.of[by.ID]; f != nil {
			out.Fetches, out.Came, out.Said = f.runs, f.came, f.said
		}
	}
	return out, nil
}

// FetchScanFiles brings what it takes to read the scans of a project, because a person wants it. It does not wait.
func (k *Keeper) FetchScanFiles(ctx context.Context, project string) {
	by, err := k.o.Scans.who(project)
	if err != nil || !k.o.Scans.canCome(by) {
		return
	}
	all := &k.fetch
	all.mu.Lock()
	defer all.mu.Unlock()
	if f := all.of[by.ID]; f != nil && f.runs {
		return
	}
	if all.of == nil {
		all.of = map[string]*fetching{}
	}
	f := &fetching{runs: true}
	all.of[by.ID] = f
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), longestFetch)
		defer cancel()
		err := pinned.Fetch(ctx, by.Tool.Files(), k.o.Scans.Dir, k.o.Scans.From, func(n int64) {
			all.mu.Lock()
			defer all.mu.Unlock()
			f.came = n
		})
		all.mu.Lock()
		defer all.mu.Unlock()
		if f.runs = false; err != nil {
			f.said = trouble.Says("It could not be fetched. Is there a way to the internet where Agenity runs?", err)
			fmt.Fprintf(os.Stderr, "memory: what it takes to read scans could not be fetched: %v\n", err)
			return
		}
		k.scansCame()
	}()
}

const longestFetch = 30 * time.Minute

// scansCame wakes who reads the scans.
func (k *Keeper) scansCame() {
	select {
	case k.wake <- struct{}{}:
	default:
	}
}

// pagesOf are the pages of a file that were read from their pictures.
func (k *Keeper) pagesOf(ctx context.Context, project, sum string) (scanned, error) {
	all, err := k.o.Store.Scans(ctx, project, sum)
	if err != nil {
		return nil, err
	}
	pages := scanned{}
	for _, p := range all {
		if p.Reading == nil {
			continue
		}
		s, err := unpackScan(p.Reading)
		if err != nil {
			s = scan{Failed: true}
		}
		pages[p.Page] = s
	}
	return pages, nil
}

// learn is the source of a file. The pages of it that wait to be read are noted before anybody knows of the file, so that
// none is forgotten when Agenity ends in between. now are pages that were read a moment ago and are not put down yet.
func (k *Keeper) learn(ctx context.Context, by PDFs, project string, p Project, f entry, version string, changed time.Time, content []byte, now scanned) (s persistence.MemorySource, is bool, err error) {
	var pages scanned
	if slow(f.name) {
		if pages, err = k.pagesOf(ctx, project, f.sum); err != nil {
			return s, false, err
		}
		maps.Copy(pages, now)
	}
	s, waits, is, err := file(ctx, by, p, f.name, version, changed, content, pages)
	if err != nil {
		return s, false, err
	}
	s.Sum = f.sum
	if len(waits) > 0 {
		all := make([]persistence.MemoryScan, len(waits))
		for i, nr := range waits {
			all[i] = persistence.MemoryScan{Sum: f.sum, Page: nr}
		}
		if err := k.o.Store.PutScans(ctx, project, all); err != nil {
			return s, false, err
		}
	}
	return s, is, nil
}

// learnAgain brings the sources with this sum up to date with the pages that were read since, and with those of now.
func (k *Keeper) learnAgain(ctx context.Context, by PDFs, project, sum string, content []byte, now scanned) error {
	n := k.of(project)
	n.reading.Lock()
	defer n.reading.Unlock()
	of, err := k.withSum(ctx, project, sum)
	if err != nil {
		return err
	}
	p, _, _ := n.now()
	var all []persistence.MemorySource
	for _, was := range of {
		a := addressOf(was)
		s, is, err := k.learn(ctx, by, project, p, entry{name: a.Name, sum: sum}, was.Version, was.Changed, content, now)
		if err != nil {
			return err
		}
		if s.Kind == Unread+Nobody { // what is there of it stays, and its pages wait
			return errNobody
		}
		if is {
			all = append(all, s)
		}
	}
	return k.o.Store.Put(ctx, project, all)
}

// withSum are the files with this sum: the same one can lie in several places.
func (k *Keeper) withSum(ctx context.Context, project, sum string) ([]persistence.MemorySource, error) {
	ids, err := k.everything(ctx, project)
	if err != nil {
		return nil, err
	}
	all, err := k.o.Store.Sources(ctx, ids, persistence.MemorySourceQuery{Kinds: fileKinds})
	return slices.DeleteFunc(all, func(s persistence.MemorySource) bool { return s.Sum != sum || addressOf(s).Kind != File }), err
}

// toRead is a file with pages that wait, and who reads them.
type toRead struct {
	project, sum string
	by           ocr.By
}

func (r toRead) file() string { return r.project + " " + r.sum + " " + r.by.ID }

// ReadScans reads the pages that are pictures until ctx ends.
func (k *Keeper) ReadScans(ctx context.Context, projects func() []string) {
	later := map[string]bool{} // files that could not be read now, and by their ID connectors that do not answer
	for ctx.Err() == nil {
		many, next := 0, k.nextScan(ctx, projects(), later)
		if next.sum != "" {
			many = k.o.Scans.many(next.by)
		}
		k.mu.Lock()
		k.tight = next.sum != "" && many < 1
		k.mu.Unlock()
		if many < 1 {
			select {
			case <-ctx.Done():
			case <-k.wake:
			case <-time.After(eachTime):
				clear(later)
			}
			continue
		}
		if err := k.readScans(ctx, projects, many, next, later); err != nil && ctx.Err() == nil && !errors.Is(err, errNobody) {
			fmt.Fprintf(os.Stderr, "memory: scans could not be read: %v\n", err)
		}
	}
}

// nextScan is the file with the fewest pages that wait, among those that somebody can read now.
func (k *Keeper) nextScan(ctx context.Context, projects []string, but map[string]bool) (next toRead) {
	fewest := 0
	for _, of := range projects {
		if _, dir, _ := k.of(of).now(); dir == "" { // it is not read yet since Agenity started
			continue
		}
		by, err := k.o.Scans.who(of)
		if err != nil || but[by.ID] || !k.o.Scans.are(by) {
			continue
		}
		all, err := k.o.Store.ScansOf(ctx, of)
		if err != nil {
			fmt.Fprintf(os.Stderr, "memory: %v\n", err)
			continue
		}
		for _, s := range all {
			if one := (toRead{of, s.Sum, by}); s.Waiting > 0 && !but[one.file()] && (fewest == 0 || s.Waiting < fewest) {
				next, fewest = one, s.Waiting
			}
		}
	}
	return next
}

// readScans makes the readers ready, and reads one file after the other, as long as the same tool has any. Then the readers go, and
// give back the memory that they take. Those of a tool elsewhere take none, and are made ready for each file with what is set up then.
func (k *Keeper) readScans(ctx context.Context, projects func() []string, many int, next toRead, later map[string]bool) error {
	id, stays := next.by.ID, next.by.Built
	readers, closing, err := next.by.Tool.Open(ctx, k.o.Scans.Dir, many)
	if err != nil {
		later[next.file()] = true
		return err
	}
	defer closing()
	for next.sum != "" && next.by.ID == id && ctx.Err() == nil {
		whole, err := k.readScan(ctx, readers, next.project, next.sum)
		if err != nil {
			later[next.file()] = true
			later[id] = errors.Is(err, ocr.ErrLater)
			return err
		}
		if !whole || !stays { // a reader broke off in the middle, and nobody knows what it still knows
			return nil
		}
		next = k.nextScan(ctx, projects(), later)
	}
	return nil
}

// readScan reads the pages of one file that wait. whole is false when a reader is of no use any more.
func (k *Keeper) readScan(ctx context.Context, readers []ocr.Reader, project, sum string) (whole bool, err error) {
	of, err := k.withSum(ctx, project, sum)
	if err != nil {
		return true, err
	}
	if len(of) == 0 { // nobody has it any more
		return true, k.o.Store.DropScans(ctx, project)
	}
	_, dir, _ := k.of(project).now()
	var content []byte
	if err := (repository{dir}).read(ctx, []string{sum}, func(_ int, b []byte) { content = b }); err != nil {
		return true, err
	}
	if content == nil {
		return true, fmt.Errorf("%s is not in the copy of its repository", of[0].Address)
	}
	all, err := k.o.Store.Scans(ctx, project, sum)
	if err != nil {
		return true, err
	}
	var todo []int
	for _, p := range all {
		if p.Reading == nil {
			todo = append(todo, p.Page)
		}
	}

	// Whoever reads stands behind the agents, so it must hold nothing for which others wait. There is one program for PDF
	// files and one store: pages are drawn, and what was read is put down, on this side.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	pages, results, gone := make(chan drawing), make(chan result), make(chan struct{})
	var reading, both sync.WaitGroup
	for _, r := range readers {
		reading.Add(1)
		both.Go(func() {
			defer reading.Done()
			behindAgents() // this thread, and it ends with this function
			for p := range pages {
				is := seen(ctx, r, p)
				if ctx.Err() != nil {
					return
				}
				if results <- is; is.broke {
					return
				}
			}
		})
	}
	both.Go(func() {
		defer close(pages)
		for _, nr := range todo {
			p, err := drawn(ctx, k.pdfs(project), content, isPhoto(addressOf(of[0]).Name), nr)
			if ctx.Err() != nil {
				return
			}
			if errors.Is(err, errNobody) {
				results <- result{nr: nr, waits: err}
				return
			}
			if err != nil { // else it would come again and again
				results <- result{nr: nr, page: scan{Failed: true}}
				continue
			}
			select {
			case pages <- p:
			case <-gone:
				return
			}
		}
	})
	go func() {
		reading.Wait()
		close(gone)
	}()
	go func() {
		both.Wait()
		close(results)
	}()
	whole = true
	done, by := 0, k.pdfs(project).once()
	var learned time.Time
	var took time.Duration
	for r := range results {
		whole = whole && !r.broke
		if err != nil {
			continue
		}
		if err = r.waits; err != nil {
			stop()
			continue
		}
		// It is learned at once, unless the file is so large that this would take more than a tenth of the time. That comes
		// before it is put down: when no page waits any more, the text is whole.
		page := r.page.guarded()
		if done++; done == len(todo) || time.Since(learned) > 10*took {
			begin := time.Now()
			err = k.learnAgain(ctx, by, project, sum, content, scanned{r.nr: page})
			learned = time.Now()
			took = learned.Sub(begin)
		}
		var b []byte
		if err == nil {
			b, err = page.pack()
		}
		if err == nil {
			err = k.o.Store.PutScans(ctx, project, []persistence.MemoryScan{{Sum: sum, Page: r.nr, Reading: b}})
		}
		if err != nil {
			stop()
		}
	}
	return whole, errors.Join(err, ctx.Err())
}

// result is what became of a page.
type result struct {
	nr    int
	page  scan
	broke bool  // the reader broke off in the middle of it
	waits error // nobody has read it, and it is not put down
}

// drawing is the picture of a page, and how large the page is.
type drawing struct {
	nr            int
	picture       *image.RGBA
	width, height float64
}

func drawn(ctx context.Context, by PDFs, content []byte, isPhoto bool, nr int) (p drawing, err error) {
	p.nr = nr
	if isPhoto {
		p.picture, p.width, p.height, err = ocr.Decode(content)
		return p, err
	}
	tool, err := by.now()
	if err != nil {
		return p, errNobody
	}
	if tool.Built {
		t, err := job{Content: content, Draw: nr, By: tool.ID}.aside(ctx)
		p.picture, p.width, p.height = t.Picture, t.Width, t.Height
		return p, err
	}
	p.picture, p.width, p.height, err = tool.Tool.Draw(ctx, content, nr)
	if err != nil && ctx.Err() == nil && !errors.Is(err, pdf.ErrBroken) {
		err = noAnswer(err)
	}
	return p, err
}

// seen reads a page. When the reader breaks off, the page counts as one that cannot be read, else it would come again and again.
func seen(ctx context.Context, r ocr.Reader, p drawing) result {
	is, err := r.Read(ctx, p.picture, p.width, p.height)
	if errors.Is(err, ocr.ErrLater) {
		return result{nr: p.nr, waits: err}
	}
	if err != nil {
		if ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "memory: a page could not be read: %v\n", err)
		}
		return result{nr: p.nr, page: scan{Failed: true}, broke: true}
	}
	return result{nr: p.nr, page: scan{Width: is.Width, Height: is.Height, Words: is.Words, Dark: is.Dark}}
}
