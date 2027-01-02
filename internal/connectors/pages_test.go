package connectors

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/pdf"
)

// Two tools with a form of their own, for two jobs, in one folder: an adapter, and no line in the program.
func TestPagesAreReadThroughAnAdapter(t *testing.T) {
	alone(t)
	f := hills("{kind: pdf}\n  - {kind: scans, letters: [Latin]}", adapted)
	f["run"] = []byte(`#!/bin/bash
printf 'Content-Type: application/json\n\n'
asked=$(cat)
case "$AGENITY_KIND$PATH_INFO" in
pdf/read) grep -q '"file":"JVBERi' <<< "$asked" && printf '{"title":"The lease","count":9,"pages":[{"width":300,"height":200,"words":[{"text":"for %s","left":40,"right":120,"base":100,"size":24,"laid":true}]}]}' "$AGENITY_ACCOUNT" ;;
scans/read) grep -q '"picture":"/9j/' <<< "$asked" && printf '{"width":400,"height":300,"dark":1,"words":[{"text":"read","left":1,"right":30,"base":40,"size":9},{"text":"able","left":30,"right":60,"base":40,"size":9,"joined":true}]}' ;;
esac
`)
	s, _ := added(t, f, map[string]string{"hills.account": "s3cret"})
	s.Boxes(&stage{t: t})

	by, err := s.PDFs("hills")
	if err != nil || by.ID != "hills" || by.Name != "Hills" || by.Built {
		t.Fatalf("%+v %v", by, err)
	}
	var pages []pdf.Page
	title, n, err := by.Tool.Read(t.Context(), aPDF(), func(p pdf.Page) { pages = append(pages, p) })
	if err != nil || title != "The lease" || n != 9 || len(pages) != 1 || pages[0].Nr != 1 || len(pages[0].Words) != 1 || pages[0].Words[0].Text != "for s3cret" || !pages[0].Words[0].Space || !pages[0].Words[0].Laid {
		t.Errorf("%q %d %+v %v", title, n, pages, err)
	}

	eyes, err := s.Scanner("hills")
	if err != nil || eyes.Name != "Hills" || eyes.Built || len(eyes.Tool.Files()) != 0 {
		t.Fatalf("%+v %v", eyes, err)
	}
	readers, closing, err := eyes.Tool.Open(t.Context(), "", 2)
	if err != nil || len(readers) != 2 {
		t.Fatalf("%d %v", len(readers), err)
	}
	defer closing()
	page, err := readers[1].Read(t.Context(), image.NewRGBA(image.Rect(0, 0, 40, 30)), 400, 300)
	if err != nil || page.Dark != 1 || len(page.Words) != 2 || page.Words[1].Space || page.Width != 400 {
		t.Errorf("%+v %v", page, err)
	}
}

// What a tool elsewhere answers comes from outside. A file that it cannot read is said to be so, and one that does not answer says
// nothing about the file.
func TestWhatAReaderOfPagesAnswers(t *testing.T) {
	alone(t)
	status, answer := 0, ""
	at := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer at.Close()
	s, _ := added(t, hills("{kind: pdf, address: \""+at.URL+"\"}\n  - {kind: scans, address: \""+at.URL+"\"}", ""), nil)
	by, err := s.PDFs("hills")
	if err != nil {
		t.Fatal(err)
	}
	eyes, err := s.Scanner("hills")
	if err != nil {
		t.Fatal(err)
	}
	readers, _, _ := eyes.Tool.Open(t.Context(), "", 1)
	const page = `{"width":100,"height":100,"words":[]}`
	for name, c := range map[string]struct {
		status        int
		answer        string
		broken, later bool // for a file; for a page
	}{
		"it answers":                {200, `{"pages":[` + page + `],"words":[]}`, false, false},
		"it cannot read this":       {422, `{}`, true, false},
		"its key is no good":        {401, `{}`, false, true},
		"it is away":                {503, `{}`, false, true},
		"it says something else":    {200, `hello`, true, false},
		"a word is far off":         {200, `{"pages":[{"width":100,"height":100,"words":[{"text":"a","right":1e300,"size":9}]}],"words":[{"text":"a","right":1e300,"size":9}]}`, true, false},
		"a word has no size":        {200, `{"pages":[{"width":100,"height":100,"words":[{"text":"a","right":5}]}],"words":[{"text":"a","right":5}]}`, true, false},
		"it says that it is broken": {200, `{"why":"broken","unreadable":true}`, true, false},
	} {
		status, answer = c.status, c.answer
		_, _, err := by.Tool.Read(t.Context(), aPDF(), func(pdf.Page) {})
		if errors.Is(err, pdf.ErrBroken) != c.broken || (err == nil) != (name == "it answers") {
			t.Errorf("%s: a file: %v", name, err)
		}
		_, err = readers[0].Read(t.Context(), image.NewRGBA(image.Rect(0, 0, 9, 9)), 100, 100)
		if errors.Is(err, ocr.ErrLater) != c.later || (err == nil) != (name == "it answers") {
			t.Errorf("%s: a page: %v", name, err)
		}
	}
	status, answer = 200, `{"why":"password"}`
	if _, _, err := by.Tool.Read(t.Context(), aPDF(), func(pdf.Page) {}); !errors.Is(err, pdf.ErrPassword) {
		t.Errorf("a file with a password: %v", err)
	}
	if _, _, _, err := by.Tool.Draw(t.Context(), aPDF(), 1); !errors.Is(err, pdf.ErrBroken) {
		t.Errorf("no picture: %v", err)
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 30, 20)), nil); err != nil {
		t.Fatal(err)
	}
	away := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"picture": b.Bytes(), "width": 300, "height": 200})
	}))
	defer away.Close()
	s, _ = added(t, hills("{kind: pdf, address: \""+away.URL+"\"}", ""), nil)
	by, err = s.PDFs("hills")
	if err != nil {
		t.Fatal(err)
	}
	if picture, w, h, err := by.Tool.Draw(t.Context(), aPDF(), 1); err != nil || picture.Rect.Dx() != 30 || w != 300 || h != 200 {
		t.Errorf("%g x %g, %v", w, h, err)
	}
}

// Nobody reads them where that is switched off or was taken away, and that is one sentence.
func TestNobodyReadsPages(t *testing.T) {
	alone(t)
	s, _ := added(t, hills("{kind: pdf, address: \"https://hills.example.com\"}", ""), nil)
	for chosen, want := range map[string]string{builtin.Nobody: "it is switched off", "moor": "what was chosen for it is not there any more"} {
		if _, err := s.PDFs(chosen); err == nil || err.Error() != want {
			t.Errorf("PDF files with %q: %v", chosen, err)
		}
		if _, err := s.Scanner(chosen); err == nil || err.Error() != want {
			t.Errorf("pages with %q: %v", chosen, err)
		}
	}
	if _, err := s.Read(hills("{kind: scans, form: image}", ""), nil, nil); err == nil || !strings.Contains(err.Error(), "image") {
		t.Errorf("a tool of a person is no part of Agenity: %v", err)
	}
	if _, err := s.Read(hills("{kind: scans, address: \"https://hills.example.com\", letters: [\"\"]}", ""), nil, nil); err == nil || !strings.Contains(err.Error(), "letters") {
		t.Errorf("an alphabet without a name: %v", err)
	}
}
