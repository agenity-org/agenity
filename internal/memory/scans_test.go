package memory

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/pdf/pdftest"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/pinned"
)

// eyes stand in for the reader of pictures: they say these texts, one for each page, and wait for a word before each.
type eyes struct {
	mu     sync.Mutex
	says   []string // "!" is a reader that breaks off
	opened int
	open   int
	many   int           // the most that were open at the same time
	next   chan struct{} // nil when they need not wait
}

func (e *eyes) Read(ctx context.Context, page *image.RGBA, width, height float64) (ocr.Page, error) {
	if e.next != nil {
		select {
		case <-e.next:
		case <-ctx.Done():
			return ocr.Page{}, ctx.Err()
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.says) == 0 {
		return ocr.Page{}, errors.New("nobody expects one more page")
	}
	text := e.says[0]
	e.says = e.says[1:]
	if text == "!" {
		return ocr.Page{}, errors.New("broken")
	}
	out := ocr.Page{Width: width, Height: height, Dark: strings.Count(text, "?")}
	for i, l := range strings.Split(strings.ReplaceAll(text, "?", ""), "\n") {
		left := 72.0
		for j, w := range strings.Fields(l) {
			wide := 6 * float64(utf8.RuneCountInString(w))
			out.Words = append(out.Words, pdf.Word{Text: w, Left: left, Right: left + wide, Base: 90 + 30*float64(i), Size: 12, Space: j > 0})
			left += wide + 4
		}
	}
	return out, nil
}

// goesOn lets them read one more page.
func (e *eyes) goesOn(t *testing.T) {
	t.Helper()
	select {
	case e.next <- struct{}{}:
	case <-time.After(20 * time.Second):
		t.Fatal("nobody reads")
	}
}

func (e *eyes) files(many int) ScanFiles {
	return ScanFiles{Many: func(int64) int { return many }, Who: func(string) (ocr.By, error) {
		return ocr.By{ID: "eyes", Name: "Eyes", Tool: eyesTool{e, nil}, Built: true}, nil
	}}
}

// eyesTool gives the same eyes to each reader.
type eyesTool struct {
	*eyes
	files []pinned.File
}

func (e eyesTool) Files() []pinned.File { return e.files }
func (e eyesTool) Takes() int64         { return 1 }

func (e eyesTool) Open(_ context.Context, _ string, many int) ([]ocr.Reader, func(), error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.opened++
	e.open += many
	e.many = max(e.many, e.open)
	return append(make([]ocr.Reader, 0, many), e, e)[:many], func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.open -= many
	}, nil
}

func pictures(pages int) string {
	all := make([]pdftest.Page, pages)
	for i := range all {
		all[i].Content = pdftest.Picture(0, 0, pdftest.Width, pdftest.Height-float64(i))
	}
	return string(pdftest.File("", nil, all...))
}

func photoFile(t *testing.T, shade uint8) string {
	var b bytes.Buffer
	in := image.NewGray(image.Rect(0, 0, 60, 80))
	draw.Draw(in, in.Rect, image.NewUniform(color.Gray{Y: shade}), image.Point{}, draw.Src)
	if err := png.Encode(&b, in); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// until waits for something that happens behind a test.
func until(t *testing.T, what string, is func() bool) {
	t.Helper()
	for end := time.Now().Add(7 * tookTooLong); !is(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never: " + what)
		}
	}
}

func (k *Keeper) opens(t *testing.T, id string) *Opened {
	t.Helper()
	o, err := k.Open(t.Context(), Reader{Project: shop}, id)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	return o
}

func (k *Keeper) waiting(t *testing.T) Scans {
	t.Helper()
	s, err := k.scans(t.Context(), shop, "")
	if err != nil {
		t.Fatal(err)
	}
	if s == nil {
		return Scans{}
	}
	return *s
}

// reads lets a keeper read the scans until the test calls what it gives.
func (k *Keeper) reads(t *testing.T) (ends func()) {
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		k.ReadScans(ctx, func() []string { return []string{shop} })
	}()
	return sync.OnceFunc(func() {
		stop()
		<-done
	})
}

func TestScansAreReadOneAfterTheOther(t *testing.T) {
	readsPDF(t)
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("docs: old papers", map[string]string{"docs/long.pdf": pictures(5), "docs/short.pdf": pictures(1), "copies/docs/short.pdf": pictures(1)})
		repos := map[string]*repo{shop: r}
		k := keeper(store, repos)
		e := &eyes{next: make(chan struct{}), says: []string{
			"1. Bread\n1.1 The bakery brings the bread before seven.\n1.2 The password of the till is hollyhock.",
			"2. Orders\n2.1 Orders are made by noon.",
			"2.2 Cakes are ordered two days before.?",
			"3. Prices\n3.1 The price list hangs in the shop.",
			"4. Late\n4.1 Late bread costs half.",
			"5. End\n5.1 This ends with the year.",
		}}
		k.o.Scans = e.files(1)
		ends := k.reads(t) // it is there from the beginning, as in the program
		defer ends()
		k.mustRead(t, shop)
		if s := k.waiting(t); s.Files != 2 || s.Pages != 6 || s.Waiting != 6 || !s.Here || s.Tight {
			t.Fatalf("at the beginning: %+v", s)
		}
		if o := k.opens(t, "file:docs/long.pdf"); o.Unread != "scan" || o.Scans == nil || o.Scans.Waiting != 5 || o.Scans.Files != 1 {
			t.Errorf("before anything is read: %+v", o)
		}

		e.goesOn(t) // the file with the fewest pages comes first
		until(t, "the short one is read", func() bool { return k.opens(t, "file:docs/short.pdf").Unread == "" })
		for _, id := range []string{"file:docs/short.pdf", "file:copies/docs/short.pdf"} { // the same file twice, read once
			o := k.opens(t, id)
			if !strings.Contains(o.Text, "before seven") || strings.Contains(asJSON(t, o), "hollyhock") || !strings.Contains(o.Text, credential.LeftOut) || o.Left["read"] != 1 || o.Scans.Waiting != 0 {
				t.Errorf("%s: %+v", id, o)
			}
		}
		if hits := k.ask(t, Reader{Project: shop}, "When does the bakery bring the bread?").Results; len(hits) == 0 || !strings.Contains(hits[0].ID, "docs/short.pdf@") {
			t.Errorf("a scan is found as %+v", hits)
		}

		e.goesOn(t) // a page is there as soon as it is read, and the page says how many are still to come
		until(t, "the first page of the long one", func() bool { return k.opens(t, "file:docs/long.pdf").Unread == "" })
		if o := k.opens(t, "file:docs/long.pdf"); !strings.Contains(o.Text, "by noon") || o.Left["read"] != 1 || o.Left["scans"] != 4 || o.Scans.Waiting != 4 || o.Scans.Pages != 5 {
			t.Errorf("one page of five: %+v", o)
		}
		e.goesOn(t)
		e.goesOn(t)
		until(t, "three pages of the long one", func() bool { return k.waiting(t).Waiting == 2 })
		ends() // Agenity ends in the middle
		if e.open != 0 {
			t.Errorf("%d readers are still open", e.open)
		}

		k = keeper(store, repos) // and begins again
		k.o.Scans = e.files(1)
		ends = k.reads(t)
		defer ends()
		k.mustRead(t, shop) // in which nothing is new
		if s := k.waiting(t); s.Pages != 6 || s.Waiting != 2 {
			t.Errorf("after a new start: %+v", s)
		}
		close(e.next)
		until(t, "all are read", func() bool { return k.waiting(t).Waiting == 0 })
		o := k.opens(t, "file:docs/long.pdf")
		for _, part := range []string{"by noon", "two days before", "hangs in the shop", "costs half", "with the year"} {
			if !strings.Contains(o.Text, part) {
				t.Errorf("%q is not in %q", part, o.Text)
			}
		}
		if o.Left["read"] != 5 || o.Left["dark"] != 1 || o.Left["scans"] != 0 { // at once: when none waits, the text is whole
			t.Errorf("%+v", o.Left)
		}
		ends()
		if len(e.says) != 0 || e.many != 1 {
			t.Errorf("%d pages were not read, %d readers at once", len(e.says), e.many)
		}
		all, err := store.Memory().Scans(t.Context(), shop, gitSum(t, r, "docs/short.pdf"))
		if err != nil || len(all) != 1 {
			t.Fatal(all, err)
		}
		if s, err := unpackScan(all[0].Reading); err != nil || strings.Contains(asJSON(t, s), "hollyhock") || len(s.Words) == 0 {
			t.Errorf("what is put down: %+v, %v", s, err)
		}

		r.commit("docs: away", map[string]string{"docs/long.pdf": ""})
		k.mustRead(t, shop)
		if s := k.waiting(t); s.Pages != 1 {
			t.Errorf("pages of a file that is gone: %+v", s)
		}
	})
}

func gitSum(t *testing.T, r *repo, name string) string {
	t.Helper()
	return r.git("rev-parse", "HEAD:"+name)
}

// A reader that breaks off costs one page, and not the document, and it does not come again and again.
func TestAPageThatCannotBeRead(t *testing.T) {
	readsPDF(t)
	r := newRepo(t)
	r.commit("docs: old papers", map[string]string{"docs/three.pdf": pictures(3), "docs/one.pdf": pictures(1), "docs/broken.png": "no picture", "docs/white.png": photoFile(t, 255)})
	inBoth(t, func(t *testing.T, store persistence.Store) {
		k := keeper(store, map[string]*repo{shop: r})
		// By their sums it is not known which of the files with one page comes first.
		e := &eyes{says: []string{"", "", "Orders are made by noon.", "!", "The bread is brought before seven."}}
		k.o.Scans = e.files(1)
		k.mustRead(t, shop)
		ends := k.reads(t)
		defer ends()
		until(t, "all are read", func() bool { return k.waiting(t).Waiting == 0 })
		until(t, "all is learned", func() bool { return k.opens(t, "file:docs/three.pdf").Left["read"] == 2 })
		ends()
		if o := k.opens(t, "file:docs/three.pdf"); o.Left["failed"] != 1 || !strings.Contains(o.Text, "by noon") || !strings.Contains(o.Text, "before seven") {
			t.Errorf("%+v", o)
		}
		if e.opened != 2 || len(e.says) != 0 {
			t.Errorf("readers were made ready %d times, %d pages were not read", e.opened, len(e.says))
		}
		for id, want := range map[string]string{"file:docs/one.pdf": "empty", "file:docs/white.png": "empty", "file:docs/broken.png": "broken"} {
			if o := k.opens(t, id); o.Unread != want {
				t.Errorf("%s: %q", id, o.Unread)
			}
		}
	})
}

// A picture among the documents is the page of a document, but when a text shows it, it belongs to that text.
func TestPhotosOfPages(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("docs: a letter", map[string]string{"docs/letter.PNG": photoFile(t, 200), "docs/plan.png": photoFile(t, 210), "docs/logo.jpg": "x", "web/icon.png": photoFile(t, 220),
			"docs/guide.md": "# Guide\n\nThe plan of the shop:\n\n![The plan](plan.png)\n\n<p><img alt=\"\" src=\"logo.jpg\" width=\"20\"></p>\n"})
		k := keeper(store, map[string]*repo{shop: r})
		e := &eyes{says: []string{"Dear Ada\nThe oven comes on Monday."}}
		k.o.Scans = e.files(2)
		k.mustRead(t, shop)
		if s := k.waiting(t); s.Pages != 1 {
			t.Fatalf("%+v", s)
		}
		for _, name := range []string{"plan.png", "logo.jpg"} {
			if o := k.opens(t, "file:docs/"+name); o.Unread != "figure" || o.Scans != nil {
				t.Errorf("a picture in a text: %+v", o)
			}
		}
		ids, err := k.everything(t.Context(), shop)
		if err != nil {
			t.Fatal(err)
		}
		if s, err := k.one(t.Context(), ids, []string{"file:web/icon.png"}); err != nil || s != nil {
			t.Errorf("a part of a program is a document: %+v, %v", s, err)
		}
		ends := k.reads(t)
		defer ends()
		until(t, "the letter is read", func() bool { return k.opens(t, "file:docs/letter.PNG").Unread == "" })
		if o := k.opens(t, "file:docs/letter.PNG"); !strings.Contains(o.Text, "on Monday") || o.Left["read"] != 1 {
			t.Errorf("%+v", o)
		}
		e.mu.Lock()
		e.says = []string{"The oven stands left."}
		e.mu.Unlock()
		r.commit("docs: no plan", map[string]string{"docs/guide.md": "# Guide\n\n[The letter](letter.PNG) and ![the logo](logo.jpg)"}) // to point to it is not to show it
		k.mustRead(t, shop)
		until(t, "the plan is read", func() bool { return k.opens(t, "file:docs/plan.png").Unread == "" })
		if o := k.opens(t, "file:docs/letter.PNG"); o.Unread != "" {
			t.Errorf("a letter to which a text points: %+v", o)
		}
		r.commit("docs: the plan again", map[string]string{"docs/guide.md": "# Guide\n\n![The plan](plan.png)"})
		e.mu.Lock()
		e.says = []string{"!"}
		e.mu.Unlock()
		k.mustRead(t, shop)
		if o := k.opens(t, "file:docs/plan.png"); o.Unread != "figure" {
			t.Errorf("the plan in the text again: %+v", o)
		}
	})
}

// Without what it takes, or without room, nothing is read, and the page can say why.
func TestScansWait(t *testing.T) {
	readsPDF(t)
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("docs: old papers", map[string]string{"docs/one.pdf": pictures(1), "docs/text.md": "# A text\n\nThe shop opens at eight."})
		k := keeper(store, map[string]*repo{shop: r})
		k.o.Scans.Who = func(string) (ocr.By, error) { return ocr.By{}, errors.New("it is switched off") }
		k.mustRead(t, shop)
		if s := k.waiting(t); s.Waiting != 1 || s.Here || s.Size != 0 || s.Nobody != "it is switched off" {
			t.Errorf("nobody says where the files are: %+v", s)
		}
		large := func(string) (ocr.By, error) {
			return ocr.By{ID: "large", Name: "Large eyes", Tool: eyesTool{files: []pinned.File{{Name: "a model", Size: 7}}}}, nil
		}
		k.o.Scans = ScanFiles{Dir: t.TempDir(), From: func(f pinned.File) string { return "http://127.0.0.1:1/" + f.Name }, Who: large}
		if s := k.waiting(t); s.Here || s.Size != 7 || s.By != "Large eyes" {
			t.Errorf("they can be fetched: %+v", s)
		}
		k.FetchScanFiles(t.Context(), shop)
		until(t, "it is said that they do not come", func() bool { s := k.waiting(t); return !s.Fetches && strings.Contains(s.Said, "way to the internet") })
		e := &eyes{says: []string{"Orders are made by noon."}}
		k.o.Scans = e.files(0)
		ends := k.reads(t)
		until(t, "it is said that there is no room", func() bool { return k.waiting(t).Tight })
		ends()
		if e.opened != 0 {
			t.Error("a reader was made ready without room for it")
		}
		k.o.Scans = e.files(1)
		defer k.reads(t)()
		until(t, "the page is read", func() bool { return k.waiting(t).Waiting == 0 })
		if s := k.waiting(t); s.Tight {
			t.Errorf("%+v", s)
		}
		library, err := k.Library(t.Context(), Reader{Project: shop})
		if err != nil || library.Scans == nil || library.Scans.Pages != 1 {
			t.Errorf("%+v, %v", library, err)
		}
	})
}

// right puts a text so that it ends or, from right to left, begins at this right edge.
func (s *sheet) right(right, base, size float64, text string) *sheet {
	wide := func(w string) float64 { return float64(utf8.RuneCountInString(w)) * size / 2 }
	words := strings.Fields(text)
	if !pdf.RightToLeft(text) {
		for _, w := range words {
			right -= wide(w) + size/3
		}
		return s.put(right+size/3, base, size, text)
	}
	for i, w := range words {
		s.words = append(s.words, pdf.Word{Text: w, Left: right - wide(w), Right: right, Base: base, Size: size, Space: i > 0})
		right -= wide(w) + size/3
	}
	return s
}

// What it takes to read scans comes when a person wants it, once, and then the pages are read without another word.
func TestWhatReadsScansComesOnce(t *testing.T) {
	readsPDF(t)
	sum := sha256.Sum256([]byte("a model"))
	model := []pinned.File{{Name: "model", Size: 7, Sum: hex.EncodeToString(sum[:])}}
	inBoth(t, func(t *testing.T, store persistence.Store) {
		var asked atomic.Int32
		on := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			asked.Add(1)
			<-on
			_, _ = w.Write([]byte("a model"))
		}))
		defer server.Close()
		r := newRepo(t)
		r.commit("docs: old papers", map[string]string{"docs/two.pdf": pictures(2)})
		k := keeper(store, map[string]*repo{shop: r})
		e := &eyes{says: []string{"Orders are made by noon.", "The shop opens at eight."}}
		k.o.Scans = e.files(1)
		k.o.Scans.Dir, k.o.Scans.From = t.TempDir(), func(pinned.File) string { return server.URL }
		k.o.Scans.Who = func(string) (ocr.By, error) {
			return ocr.By{ID: "eyes", Name: "Eyes", Tool: eyesTool{e, model}, Built: true}, nil
		}
		k.mustRead(t, shop)
		if err := store.Memory().PutScans(t.Context(), shop, []persistence.MemoryScan{{Sum: "of a file that is gone", Page: 1}}); err != nil {
			t.Fatal(err)
		}
		defer k.reads(t)()
		time.Sleep(50 * time.Millisecond)
		if s := k.waiting(t); s.Fetches || asked.Load() != 0 {
			t.Errorf("nobody wanted it, and it is fetched: %+v", s)
		}
		k.FetchScanFiles(t.Context(), shop)
		k.FetchScanFiles(t.Context(), shop) // a second tap
		until(t, "it is asked for", func() bool { return asked.Load() > 0 })
		if s := k.waiting(t); !s.Fetches || s.Here {
			t.Errorf("on its way: %+v", s)
		}
		time.Sleep(50 * time.Millisecond)
		close(on)
		until(t, "both pages are read, and nothing waits for a file that is gone", func() bool { s := k.waiting(t); return s.Here && s.Waiting == 0 && s.Pages == 2 })
		if n := asked.Load(); n != 1 {
			t.Errorf("fetched %d times", n)
		}
	})
}

// A page that was read has no order but that of its places. Columns of text are read one after the other, a table is not.
func TestColumnsOfAPageThatWasRead(t *testing.T) {
	left := []string{"The bakery opens at seven now, and on", "Saturday it closes at two. Who comes", "before seven gets the bread at the back,", "because the light burns there since four."}
	right := []string{"The course in March is full. In April", "there is still room for four of them. It", "costs thirty with the flour, and each", "one takes two loaves home at the end."}
	put := func(s *sheet, at, from, down float64, texts []string) {
		for i, l := range texts {
			s.put(at, from+float64(i)*down, 10, l)
		}
	}
	lay := func(s *sheet) string {
		_, blocks := layout([]pdf.Page{{Nr: 1, Width: 595, Height: 842, Words: s.words, Read: true}})
		var all []string
		for _, b := range blocks {
			all = append(all, b.text)
		}
		return strings.Join(all, "\n")
	}
	columns := &sheet{}
	put(columns, 312, 107, 14, right) // whatever comes first
	put(columns, 63, 100, 14, left)
	if got := lay(columns); strings.Contains(got, "|") || strings.Index(got, "since four") > strings.Index(got, "The course") || !strings.Contains(got, "and on Saturday it closes") {
		t.Errorf("two columns are\n%s", got)
	}
	table := &sheet{}
	put(table, 312, 100, 24, right)
	put(table, 63, 100, 24, left)
	if got := lay(table); strings.Count(got, "|") < 12 {
		t.Errorf("a table is\n%s", got)
	}
	two := &sheet{}
	for i, row := range []string{"404 Missing", "405 Refused", "", "500 Broken", "502 Unknown"} {
		if row == "" {
			two.put(63, 100+24*float64(i), 13, "The others")
			continue
		}
		number, name, _ := strings.Cut(row, " ")
		two.put(63, 100+24*float64(i), 10, number).put(200, 100+24*float64(i), 10, name)
	}
	if got := lay(two); !strings.Contains(got, "\nThe others\n") || strings.Count(got, "|---|") != 2 {
		t.Errorf("a heading between two tables:\n%s", got)
	}

	// Two columns with few lines, almost on one height, but not quite.
	near := &sheet{}
	near.put(63, 70, 10, "What is new for all who live or work in the yard or come here to buy their bread")
	put(near, 63, 100, 14.4, append(slices.Clone(left), "It is closed on Sunday, and on each", "holiday of the town, also at the back."))
	put(near, 312, 100, 14.4, right[:1])
	put(near, 312, 102.3, 14.4, append([]string{""}, right[1:]...))
	if got := lay(near); strings.Contains(got, "|") {
		t.Errorf("two short columns are\n%s", got)
	}

	// A letter: the address stands above the right column of the table, and the names below the left one.
	letter := &sheet{}
	put(letter, 312, 100, 14, []string{"To the Corner Shop at the old harbour,", "for the attention of the new owner"})
	put(letter, 63, 200, 24, left)
	put(letter, 312, 200, 24, right)
	put(letter, 63, 330, 14, []string{"With kind regards from all of us here", "at the bakery in the third yard, on", "the first day of the month of March"})
	if got := lay(letter); !strings.Contains(got, "| "+left[1]+" | "+right[1]+" |\n| "+left[2]+" | "+right[2]+" |\n") {
		t.Errorf("a letter with a table is\n%s", got)
	}

	// A number before a paragraph is the number of that paragraph. With a third cell beside it, it is a cell of its own.
	numbered := &sheet{}
	for i, row := range [][3]string{{"2.1", "Bread", "12 loaves"}, {"2.2", "Rolls", "80 pieces"}, {"2.3", "Cakes", "two"}, {"2.4", "Pretzels", "none"}} {
		for j, at := range []float64{63, 100, 312} {
			numbered.put(at, 100+24*float64(i), 10, row[j])
		}
	}
	if got := lay(numbered); !strings.Contains(got, "| 2.2 | Rolls | 80 pieces |\n| 2.3 | Cakes | two |") {
		t.Errorf("a table with numbers is\n%s", got)
	}

	// From right to left: a number is no word of a left hand, and the parts of a cell stand in their order. Below it another
	// table begins, with other columns.
	arabic := &sheet{}
	for i, row := range [][3]string{{"المادة", "النص", "العدد"}, {"1", "يولد جميع الناس أحرارا ومتساوين", "123"}, {"2", "لكل إنسان حق التمتع بجميع الحقوق والحريات في البلاد", "493"}, {"3", "لكل فرد الحق في الحياة والحرية", "57"}, {"4", "لا يجوز استرقاق أحد أو استعباده", "77"}} {
		y := 100 + 24*float64(i)
		arabic.put(90, y, 10, row[2]).right(460, y+0.4, 10, row[1]).put(530, y-0.3, 10, row[0])
		if i == 4 {
			arabic.right(270, y+0.4, 10, "ويحظر")
		}
	}
	for i, row := range [][3]string{{"المادة", "النص", "Article"}, {"12", "لا يجوز تعريض أحد لتدخل", "No one shall be subjected to arbitrary"}, {"13", "لكل فرد حق في حرية التنقل", "Everyone has the right to freedom of"}, {"14", "لكل فرد حق التماس ملجأ", "Everyone has the right to seek and"}, {"15", "لكل فرد حق التمتع بجنسية", "Everyone has the right to a nationality"}} {
		y := 230 + 24*float64(i)
		arabic.right(300, y, 10, row[2]).right(490, y+0.4, 10, row[1]).put(530, y-0.3, 10, row[0])
	}
	want := `| المادة | النص | العدد |
|---|---|---|
| 1 | يولد جميع الناس أحرارا ومتساوين | 123 |
| 2 | لكل إنسان حق التمتع بجميع الحقوق والحريات في البلاد | 493 |
| 3 | لكل فرد الحق في الحياة والحرية | 57 |
| 4 | لا يجوز استرقاق أحد أو استعباده ويحظر | 77 |
| المادة | النص | Article |
|---|---|---|
| 12 | لا يجوز تعريض أحد لتدخل | No one shall be subjected to arbitrary |
| 13 | لكل فرد حق في حرية التنقل | Everyone has the right to freedom of |
| 14 | لكل فرد حق التماس ملجأ | Everyone has the right to seek and |
| 15 | لكل فرد حق التمتع بجنسية | Everyone has the right to a nationality |`
	if got := lay(arabic); got != want {
		t.Errorf("two tables from right to left:\n%s", got)
	}
}

// Sizes that are measured differ a little, and the depth of a heading must not.
func TestSizesOfAPageThatWasRead(t *testing.T) {
	page := func(read bool, sizes ...float64) pdf.Page {
		s := &sheet{}
		for i, size := range sizes {
			text := "The bakery brings the bread to the shop before seven on each working day of it."
			if size > 12 {
				text = "Part " + string(rune('A'+i))
			}
			s.put(63, 100+float64(i)*40, size, text)
		}
		return pdf.Page{Nr: 1, Width: 595, Height: 842, Words: s.words, Read: read}
	}
	in := page(true, 12.2, 10.5, 12.9, 10.7, 17.6, 10.6)
	_, blocks := layout([]pdf.Page{page(true, 17.6, 10.5, 12.2, 10.5, 12.9, 10.7)})
	var depths []int
	for _, b := range blocks {
		depths = append(depths, b.depth)
	}
	if !slices.Equal(depths, []int{1, 0, 2, 0, 2, 0}) {
		t.Errorf("headings of nearly one size have the depths %v", depths)
	}
	before := append([]pdf.Word{}, in.Words...)
	var sizes []float64
	for _, w := range evenSizes([]pdf.Page{in})[0].Words {
		if n := len(sizes); n == 0 || math.Abs(sizes[n-1]-w.Size) > 1e-9 {
			sizes = append(sizes, w.Size)
		}
	}
	if len(sizes) != 6 || sizes[0] != sizes[2] || sizes[1] != sizes[3] || sizes[1] != sizes[5] || math.Abs(sizes[0]-12.55) > 0.1 || math.Abs(sizes[1]-10.6) > 0.1 || math.Abs(sizes[4]-17.6) > 0.1 {
		t.Errorf("%v", sizes)
	}
	if !reflect.DeepEqual(before, in.Words) {
		t.Error("what was kept was changed")
	}
	if out := evenSizes([]pdf.Page{page(false, 12.2, 10.5, 12.9)})[0].Words; out[0].Size != 12.2 {
		t.Errorf("the size of letters in the file: %v", out[0].Size)
	}
	if out := evenSizes([]pdf.Page{{Read: true, Words: []pdf.Word{{Size: 0}, {Size: 9}}}})[0].Words; len(out) != 2 {
		t.Errorf("%v", out)
	}
}
