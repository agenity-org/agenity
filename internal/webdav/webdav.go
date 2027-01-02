// Package webdav reads folders and files at a server that speaks WebDAV (RFC 4918), and changes nothing there.
//
// It goes to the one address that it was given. Of what an answer names only the path counts, and only below that address: no answer
// leads anywhere else, and with it no account.
package webdav

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Server is the way to the folder at an address.
type Server struct {
	Address string
	Key     string       // "user:password" or a token, "" for none
	Client  *http.Client // it has to follow nobody to another address, and to give up at some time
}

// Entry is a file or a folder.
type Entry struct {
	// Path is where it lies below the address, with a "/" in front. That of a folder ends with one too, and "/" is the address itself.
	Path    string
	Folder  bool
	Tag     string // another one when the content is, "" when the server gives none
	Size    int64
	Changed time.Time
}

// Name is what it is called.
func (e Entry) Name() string { return path.Base(e.Path) }

// In is the folder in which it lies.
func (e Entry) In() string {
	in := path.Dir(strings.TrimSuffix(e.Path, "/"))
	return strings.TrimSuffix(in, "/") + "/"
}

// Status is an answer that is not the one that was asked for.
type Status struct {
	Code  int
	After time.Duration // how long it asks to wait, 0 when it does not say
}

func (s Status) Error() string { return fmt.Sprintf("it answers with %d", s.Code) }

var (
	// ErrWords says that an answer is no whole listing. Nobody knows then what lies there.
	ErrWords = errors.New("it answers something that is no listing of a folder")
	// ErrFile says that what was taken for a folder is a file.
	ErrFile = errors.New("that is a file, and no folder")
	// ErrPath says that somebody names a place that no path leads to.
	ErrPath = errors.New("that is no path")
	// ErrLarge says that a file is longer than it may be.
	ErrLarge = errors.New("the file is too large")
)

const (
	mostAnswer  = 64 << 20 // bytes of one listing
	mostEntry   = 64 << 10 // bytes of one file or folder in it, with what stands before it
	mostDepth   = 32       // elements in elements: a listing has six
	mostEntries = 100_000  // in one folder
	mostPath    = 2000     // bytes: the Library finds a folder by it, and an index of a database takes no longer one
)

// Fits says whether p is a path as Entry has it.
func Fits(p string) bool {
	if p == "/" {
		return true
	}
	if !strings.HasPrefix(p, "/") || len(p) > mostPath || !utf8.ValidString(p) || strings.ContainsFunc(p, unicode.IsControl) {
		return false
	}
	for part := range strings.SplitSeq(strings.Trim(p, "/"), "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return !strings.HasPrefix(p, "//") && !strings.HasSuffix(p, "//")
}

func (s Server) at(p string) (*url.URL, error) {
	u, err := url.Parse(s.Address)
	if err != nil || !Fits(p) {
		return nil, ErrPath
	}
	u.Path, u.RawPath = strings.TrimSuffix(u.Path, "/")+p, ""
	return u, nil
}

func (s Server) asks(ctx context.Context, method, p string, header http.Header, body io.Reader) (*http.Response, error) {
	u, err := s.at(p)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, ErrPath
	}
	for name, is := range header {
		r.Header[name] = is
	}
	if user, password, is := strings.Cut(s.Key, ":"); is {
		r.SetBasicAuth(user, password)
	} else if s.Key != "" {
		r.Header.Set("Authorization", "Bearer "+s.Key)
	}
	a, err := s.Client.Do(r)
	if err != nil { // the error of the client has the address in it
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var why interface { // the way there can know better why, see internal/places
			error
			ForPerson() string
		}
		if errors.As(err, &why) {
			return nil, why
		}
		return nil, errors.New("it does not answer")
	}
	return a, nil
}

func refused(a *http.Response) error {
	s := Status{Code: a.StatusCode}
	if in, err := strconv.Atoi(a.Header.Get("Retry-After")); err == nil && in > 0 {
		s.After = time.Duration(min(in, 24*3600)) * time.Second
	} else if at, err := http.ParseTime(a.Header.Get("Retry-After")); err == nil {
		s.After = min(max(time.Until(at), 0), 24*time.Hour)
	}
	return s
}

const question = `<?xml version="1.0" encoding="utf-8"?>` +
	`<propfind xmlns="DAV:"><prop><resourcetype/><getetag/><getcontentlength/><getlastmodified/></prop></propfind>`

type response struct {
	Href   string `xml:"DAV: href"`
	Status string `xml:"DAV: status"` // of the whole, when there are no properties
	Props  []struct {
		Status string `xml:"DAV: status"`
		Prop   struct {
			Type struct {
				Folder *struct{} `xml:"DAV: collection"`
			} `xml:"DAV: resourcetype"`
			Tag     string `xml:"DAV: getetag"`
			Size    string `xml:"DAV: getcontentlength"`
			Changed string `xml:"DAV: getlastmodified"`
		} `xml:"DAV: prop"`
	} `xml:"DAV: propstat"`
}

// code is the number in the line of a status, 0 when there is none.
func code(line string) int {
	_, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
	number, _, _ := strings.Cut(rest, " ")
	n, _ := strconv.Atoi(number)
	return n
}

func (r response) entry(p string) Entry {
	e := Entry{Path: p}
	for _, some := range r.Props {
		if c := code(some.Status); c != 0 && c/100 != 2 {
			continue
		}
		e.Folder = e.Folder || some.Prop.Type.Folder != nil
		if some.Prop.Tag != "" {
			e.Tag = some.Prop.Tag
		}
		if n, err := strconv.ParseInt(strings.TrimSpace(some.Prop.Size), 10, 64); err == nil && n > 0 {
			e.Size = n
		}
		if at, err := http.ParseTime(strings.TrimSpace(some.Prop.Changed)); err == nil {
			e.Changed = at
		}
	}
	if e.Folder && p != "/" {
		e.Path += "/"
	}
	return e
}

// shallow are the elements of an answer as long as they do not lie too deep in each other.
type shallow struct {
	*xml.Decoder
	deep int
}

func (s *shallow) Token() (xml.Token, error) {
	t, err := s.RawToken()
	switch t.(type) {
	case xml.StartElement:
		if s.deep++; s.deep > mostDepth {
			return nil, ErrWords
		}
	case xml.EndElement:
		s.deep--
	}
	return t, err
}

// List is what lies in a folder, without what lies deeper.
func (s Server) List(ctx context.Context, folder string) (all []Entry, err error) {
	err = s.Each(ctx, folder, func(e Entry) error {
		all = append(all, e)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return all, nil
}

// Each hands over what lies in a folder one by one, without what lies deeper, and ends with the first error of take. An answer that breaks
// off, or that does not have the folder itself in it, is an error and not an empty folder: whoever follows a folder takes what is not in
// it for gone. So nothing of it counts before the end.
//
// Of the answer there is never more here than one entry, and that one has an end too.
func (s Server) Each(ctx context.Context, folder string, take func(Entry) error) error {
	a, err := s.asks(ctx, "PROPFIND", folder, http.Header{"Depth": {"1"}, "Content-Type": {"application/xml; charset=utf-8"}}, strings.NewReader(question))
	if err != nil {
		return err
	}
	defer a.Body.Close()
	if a.StatusCode != http.StatusMultiStatus {
		return refused(a)
	}
	u, err := s.at(folder)
	if err != nil {
		return err
	}
	top := strings.TrimSuffix(u.Path, "/") // as the server names it
	in := strings.TrimSuffix(folder, "/") + "/"
	itself, whole, many := false, false, 0
	entry := &io.LimitedReader{R: io.LimitReader(a.Body, mostAnswer), N: mostEntry}
	words := xml.NewTokenDecoder(&shallow{Decoder: xml.NewDecoder(entry)})
	for !whole {
		token, err := words.Token()
		if err != nil {
			return ErrWords
		}
		if end, is := token.(xml.EndElement); is && end.Name.Local == "multistatus" {
			whole = true
		}
		begins, is := token.(xml.StartElement)
		if !is || begins.Name.Space != "DAV:" || begins.Name.Local != "response" {
			continue
		}
		var r response
		if words.DecodeElement(&r, &begins) != nil {
			return ErrWords
		}
		entry.N = mostEntry
		at, err := url.Parse(strings.TrimSpace(r.Href))
		if err != nil {
			return ErrWords
		}
		name, below := strings.CutPrefix(strings.TrimSuffix(at.Path, "/"), top+"/")
		state := code(r.Status)
		switch {
		case strings.TrimSuffix(at.Path, "/") == top:
			if state != 0 && state/100 != 2 {
				return Status{Code: state}
			}
			if itself = true; !r.entry(folder).Folder {
				return ErrFile
			}
		case state == http.StatusNotFound || state == http.StatusForbidden || state == http.StatusUnauthorized || state == http.StatusGone:
			// this one alone is not there for us
		case state != 0 && state/100 != 2:
			return Status{Code: state}
		case !below || strings.Contains(name, "/") || strings.Contains(strings.ToLower(at.EscapedPath()), "%2f") || !Fits(in+name):
			// it lies elsewhere, or no path leads to it
		default:
			if many++; many > mostEntries {
				return Status{Code: http.StatusInsufficientStorage}
			}
			if err := take(r.entry(in + name)); err != nil {
				return err
			}
		}
	}
	if !itself {
		return ErrWords
	}
	return nil
}

// Opens asks whether a file can be read at this moment, without reading it. The error is a Status when it cannot.
func (s Server) Opens(ctx context.Context, file string) error {
	a, err := s.asks(ctx, http.MethodHead, file, nil, nil)
	if err != nil {
		return err
	}
	defer a.Body.Close()
	if a.StatusCode != http.StatusOK {
		return refused(a)
	}
	return nil
}

// Read is the content of a file. It ends with ErrLarge when it is longer than most.
func (s Server) Read(ctx context.Context, file string, most int64) ([]byte, error) {
	a, err := s.asks(ctx, http.MethodGet, file, nil, nil)
	if err != nil {
		return nil, err
	}
	defer a.Body.Close()
	if a.StatusCode != http.StatusOK {
		return nil, refused(a)
	}
	all, err := io.ReadAll(io.LimitReader(a.Body, most+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("it breaks off")
	}
	if int64(len(all)) > most {
		return nil, ErrLarge
	}
	return all, nil
}
