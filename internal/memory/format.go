package memory

import (
	"path"
	"regexp"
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
	unreadKinds = []string{Unread + "picture", Unread + "pdf" /* before they were read */, Unread + "slides", Unread + "older", Unread + "password", Unread + "broken", Unread + "large"}
	fileKinds   = append([]string{Text, Decision, Lesson, Rule}, unreadKinds...)

	notReadYet = map[string]string{
		".pptx": "slides", ".ppt": "slides", ".odp": "slides", ".doc": "older", ".xls": "older", ".rtf": "older", ".odt": "older", ".ods": "older",
		".png": "picture", ".jpg": "picture", ".jpeg": "picture", ".gif": "picture", ".webp": "picture", ".tif": "picture", ".tiff": "picture", ".heic": "picture", ".bmp": "picture",
	}
	ofTests = regexp.MustCompile(`(?i)(^|/)(test|tests|testdata|__tests__|spec|specs|fixtures?|e2e|snapshots?|__snapshots__)/`)
)

// left counts what a document has and its reader does not give: "changes" that nobody has accepted, "hidden" texts,
// "comments", "pictures", "sheets", "rows", and of a PDF "scans", which are pages that are a picture, and "pages" for which
// there was no time. "scanned" are pages whose text a scanner has read: they are given, and letters in them can be wrong.
type left map[string]int

// reading is what a reader finds in a file.
type reading struct {
	title  string
	pieces []piece
	left   left
}

// formatOf is the reader of a document by the ending of its name, nil for a text file.
func formatOf(name string) func([]byte) (reading, error) {
	switch strings.ToLower(path.Ext(name)) {
	case ".docx", ".docm", ".dotx":
		return word
	case ".xlsx", ".xlsm":
		return sheets
	case ".pdf":
		return paged
	case ".html", ".htm", ".xhtml":
		return func(content []byte) (reading, error) {
			title, pieces := webpage(clean(string(content)))
			return reading{title: title, pieces: pieces}, nil
		}
	}
	return nil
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

// read takes a file apart, by what it is. text is all of it as somebody reads it.
func read(name string, content []byte) (r reading, text string, err error) {
	if format := formatOf(name); format != nil {
		if r, err = format(content); err != nil {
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
