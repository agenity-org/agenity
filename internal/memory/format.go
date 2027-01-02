package memory

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"
)

// What a file is, and who reads it (docs/adr/0036, 0044). What nobody can read is known by its name and by why, so
// that nobody takes "I find nothing" for "it is not there".

const (
	longestText = 1e6  // bytes of a text file
	longestPage = 4e6  // of a web page, which has its pictures in it
	longestBook = 32e6 // of a document
)

// Unread begins the kind of a source that nobody can read, and behind it stands why.
const Unread = "unread:"

// The kinds of files that are not read, by their endings, and what a document itself says against it.
var (
	unreadKinds = []string{Unread + "scan", Unread + "empty", Unread + "figure", Unread + "picture", Unread + "pdf" /* before they were read */, Unread + "slides", Unread + "older", Unread + "password", Unread + "broken", Unread + "large", Unread + Nobody}
	fileKinds   = append([]string{Text, Decision, Lesson, Rule}, unreadKinds...)

	notReadYet = map[string]string{
		".pptx": "slides", ".ppt": "slides", ".odp": "slides", ".doc": "older", ".xls": "older", ".rtf": "older", ".odt": "older", ".ods": "older",
		".gif": "picture", ".webp": "picture", ".tif": "picture", ".tiff": "picture", ".heic": "picture", ".bmp": "picture",
	}
	ofTests = regexp.MustCompile(`(?i)(^|/)(test|tests|testdata|__tests__|spec|specs|fixtures?|e2e|snapshots?|__snapshots__)/`)
)

// left counts what a document has and its reader does not give: "changes" that nobody has accepted, "hidden" texts,
// "comments", "pictures", "sheets", "rows", and of a PDF "scans", which are pages that are a picture and not read yet, and
// "pages" for which there was no time. "scanned" are pages whose text a scanner has read, "read" those that Agenity has read
// from their picture: they are given, and letters in them can be wrong. "dark" are lines on them that nobody could make out,
// and "failed" are pages that could not be read at all.
type left map[string]int

// reading is what a reader finds in a file.
type reading struct {
	title  string
	pieces []piece
	left   left
	waits  []int // pages that are a picture and wait to be read
}

// format reads the file of a job.
type format func(job) (reading, error)

// formatOf is the reader of a document by the ending of its name, nil for a text file.
func formatOf(name string) format {
	alone := func(read func([]byte) (reading, error)) format {
		return func(j job) (reading, error) { return read(j.Content) }
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".docx", ".docm", ".dotx":
		return alone(word)
	case ".xlsx", ".xlsm":
		return alone(sheets)
	case ".pdf":
		return func(j job) (reading, error) { return paged(j.opens(), j.Content, j.Pages) }
	case ".html", ".htm", ".xhtml":
		return alone(func(content []byte) (reading, error) {
			title, pieces := webpage(clean(string(content)))
			return reading{title: title, pieces: pieces}, nil
		})
	}
	if isPhoto(name) {
		return func(j job) (reading, error) { return photo(j.Pages) }
	}
	return nil
}

// photos are the kinds of pictures that can be the page of a document.
var photos = []string{".png", ".jpg", ".jpeg"}

// isPhoto says whether a file is the picture of a page. Elsewhere than among the documents it is a part of a program.
func isPhoto(name string) bool {
	return slices.Contains(photos, strings.ToLower(path.Ext(name))) && documents.MatchString(name)
}

func isDocument(name string) bool { return formatOf(name) != nil && !isPage(name) }

// unreadable says by the name of a file why nobody can read it here, "" when that cannot be said by the name.
func unreadable(name string) string {
	if ofTests.MatchString(name) {
		return ""
	}
	why := notReadYet[strings.ToLower(path.Ext(name))]
	if why == "picture" && !documents.MatchString(name) { // elsewhere it is a part of a program
		return ""
	}
	return why
}

// mostOf is how many bytes of a file are read.
func mostOf(name string) int {
	switch {
	case isPage(name):
		return longestPage
	case isDocument(name):
		return longestBook
	}
	return longestText
}

// read takes a file apart, by what it is. text is all of it as somebody reads it. Of an error whyNot says whether it is one of the file.
func read(ctx context.Context, by PDFs, name string, content []byte, pages scanned) (r reading, text string, err error) {
	if formatOf(name) != nil {
		if r, err = apart(ctx, by, name, content, pages); err != nil {
			return r, "", err
		}
		return r, wholeOf(r.pieces), nil
	}
	text = clean(string(content))
	if strings.TrimSpace(text) == "" {
		return r, "", nil
	}
	r.title, r.pieces = markdown(text)
	return r, text, nil
}
