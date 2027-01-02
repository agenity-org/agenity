package forge

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
)

// What the services have in common in how one reads them.

const (
	MostIssues   = 500 // of a list
	MostPages    = 12  // of a list; a server of a careful person gives 50 issues at once
	MostComments = 200
	mostRead     = 100 // pages of a list of which all is needed
)

// Pages reads one page of a list after the other. A page with fewer than size is the last one. size is 0 where the server
// may give fewer than it was asked for: there it is one with fewer than the page before. get also says how many there were
// on the page.
func Pages(size int, get func(page int) (found []Issue, all int, err error)) (list []Issue, more bool, err error) {
	seen := map[int]bool{}
	for page, before := 1, size; page <= MostPages; page++ {
		found, all, err := get(page)
		if err != nil {
			return nil, false, err
		}
		for _, issue := range found {
			if !seen[issue.Number] { // a new one can have pushed it to the next page
				seen[issue.Number] = true
				list = append(list, issue)
			}
		}
		if len(list) > MostIssues {
			return list[:MostIssues], true, nil
		}
		if all == 0 || all < before {
			return list, false, nil
		}
		before = all
	}
	return list, true, nil
}

// Every reads the pages of a list until its end, or until enough of it says so. size is as for Pages.
func Every[T any](size int, get func(page int) ([]T, error), enough func([]T) bool) (list []T, err error) {
	for page, before := 1, size; page <= mostRead; page++ {
		some, err := get(page)
		if err != nil {
			return nil, err
		}
		list = append(list, some...)
		if len(some) == 0 || len(some) < before || enough != nil && enough(some) {
			break
		}
		before = len(some)
	}
	return list, nil
}

// After is the part of a query that asks for what is newer, "" for all.
func After(name string, since time.Time) string {
	if since.IsZero() {
		return ""
	}
	return "&" + name + "=" + url.QueryEscape(since.UTC().Format(time.RFC3339))
}

// InPath is a path as a part of an address.
func InPath(path string) string {
	parts := strings.Split(path, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

// Content is a file as they all give it.
type Content struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

// Bytes is what it says.
func (f Content) Bytes() ([]byte, error) {
	if f.Encoding != "" && f.Encoding != "base64" {
		return nil, fmt.Errorf("the server gives the file as %q", f.Encoding) // one does that from 1 MB on
	}
	return base64.StdEncoding.DecodeString(strings.ReplaceAll(f.Content, "\n", ""))
}

func base64Of(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }

// CloneAt is the address of a repository at the server of an account. named is what the server says. One that has two
// addresses names the one in its settings, and a login is only for the other one, which the person typed.
func (s Server) CloneAt(named, fullName string) string {
	at, err := url.Parse(s.Home)
	said, err2 := url.Parse(named)
	if err != nil || err2 != nil || at.Host == "" || named == "" || fullName == "" || strings.EqualFold(at.Scheme+"://"+at.Host, said.Scheme+"://"+said.Host) {
		return named
	}
	return strings.TrimRight(s.Home, "/") + "/" + fullName + ".git"
}

// Owners puts repositories to those whom they belong to. me comes first when it has a name, and the others follow by their names.
type Owners struct {
	me  string
	all map[string]*Org
}

// OwnersWith begins with a person, or with nobody.
func OwnersWith(me Identity) Owners {
	o := Owners{me.Login, map[string]*Org{}}
	if me.Login != "" {
		o.Add(me.Login, me.AvatarURL)
	}
	return o
}

// Add is an owner that may have no repository.
func (o Owners) Add(name, picture string) {
	o.all[name] = &Org{Name: name, AvatarURL: picture, Repos: []Repo{}}
}

// Has gives a repository to its owner.
func (o Owners) Has(name string, r Repo) {
	if o.all[name] == nil {
		o.Add(name, "")
	}
	o.all[name].Repos = append(o.all[name].Repos, r)
}

// List is them in their order.
func (o Owners) List() []Org {
	var list []Org
	for _, one := range o.all {
		list = append(list, *one)
	}
	slices.SortFunc(list, func(a, b Org) int {
		if (a.Name == o.me) != (b.Name == o.me) {
			if a.Name == o.me {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return list
}
