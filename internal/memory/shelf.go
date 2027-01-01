package memory

import (
	"cmp"
	"context"
	"path"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Shelf is what one can read in the repository of a project, the newest change first (docs/adr/0068). It knows the names, and
// what stands in them the search knows.
type Shelf struct {
	Files []Thing  `json:"files"`
	Total int      `json:"total"` // of those that fit what was asked
	Kinds []string `json:"kinds"` // that there are at all
}

const (
	shelfPage  = 60
	mostShelf  = 200
	mostListed = 20000 // files of one project whose names are gone through
)

// Shelf lists them. words are looked for in their names and titles; kind is one of the kinds, and "unread" are those that nobody
// can read here; from is how many the person has already.
func (k *Keeper) Shelf(ctx context.Context, who Reader, words, kind string, from, limit int) (*Shelf, error) {
	who.Person = "" // what lies elsewhere stands with the connection of the person, as in Library
	k, _, ids, err := k.sees(ctx, who)
	if err != nil {
		return nil, err
	}
	all, err := k.o.Store.Sources(ctx, ids, persistence.MemorySourceQuery{Kinds: fileKinds, Limit: mostListed})
	if err != nil {
		return nil, err
	}
	p, _, _ := k.of(who.Project).now()
	out := &Shelf{Files: []Thing{}, Kinds: []string{}}
	looked := strings.Fields(strings.ToLower(words))
	limit = min(cmp.Or(max(limit, 0), shelfPage), mostShelf)
	for _, s := range all {
		is := s.Kind
		if strings.HasPrefix(is, Unread) {
			is = strings.TrimSuffix(Unread, ":")
		}
		if !slices.Contains(out.Kinds, is) {
			out.Kinds = append(out.Kinds, is)
		}
		called := strings.ToLower(s.Title + " " + addressOf(s).Name)
		if kind != "" && kind != is || slices.ContainsFunc(looked, func(w string) bool { return !strings.Contains(called, w) }) {
			continue
		}
		if out.Total++; out.Total > from && len(out.Files) < limit {
			out.Files = append(out.Files, k.thing(p, s))
		}
	}
	slices.Sort(out.Kinds)
	return out, nil
}

// FilesIn are the files and folders of a project that a text names, such as a ticket, in their order.
func (k *Keeper) FilesIn(who Reader, text string, most int) (all []string) {
	p, _, _ := k.of(who.Project).now()
	for _, at := range p.pointers(Address{Kind: File, Name: "."}, short(clean(text), 20000)) { // its links are read as those of a file at the top
		if at.at.Kind == File && p.files[at.at.Name] && !slices.Contains(all, at.at.Name) && len(all) < most {
			all = append(all, at.at.Name)
		}
	}
	return all
}

// Has are those of these files that a project has.
func (k *Keeper) Has(who Reader, names ...string) []string {
	p, _, _ := k.of(who.Project).now()
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return !p.files[name] })
}

// CodeMap says where the code of a project lies: the folders of one folder with the number of files in each, and the files that
// lie in it directly. It is of the newest commit that was read, and names only.
type CodeMap struct {
	In    string     `json:"in"`    // the folder, "" for all of it
	Total int        `json:"total"` // files of code in it and below it
	Parts []CodePart `json:"parts"`
	Files []Thing    `json:"files"`
	More  int        `json:"more,omitempty"` // files here that are not in the list
}

// CodePart is a folder.
type CodePart struct {
	Folder string `json:"folder"` // from the top of the repository
	Files  int    `json:"files"`
}

// CodeMap draws it for one folder. A folder that holds nothing but another folder is gone through: "src/main/java" is one part.
func (k *Keeper) CodeMap(who Reader, in string) (*CodeMap, error) {
	p, _, commit := k.of(who.Project).now()
	if commit == "" {
		return nil, ErrNotRead
	}
	in = strings.Trim(path.Clean("/"+in), "/")
	out := &CodeMap{In: in, Parts: []CodePart{}, Files: []Thing{}}
	folders := map[string]bool{}
	for name := range p.files {
		folders[path.Dir(name)] = true
	}
	below, here := map[string][]string{}, []string{}
	for name := range p.files {
		rest := name
		if in != "" {
			var is bool
			if rest, is = strings.CutPrefix(name, in+"/"); !is {
				continue
			}
		}
		if folders[name] || !isCode(name) {
			continue
		}
		out.Total++
		if first, _, deeper := strings.Cut(rest, "/"); deeper {
			below[first] = append(below[first], name)
		} else {
			here = append(here, name)
		}
	}
	if in != "" && out.Total == 0 {
		return nil, ErrNotHere
	}
	for first, names := range below {
		folder := first
		if in != "" {
			folder = in + "/" + first
		}
		out.Parts = append(out.Parts, CodePart{Folder: onlyFolder(folder, names), Files: len(names)})
	}
	slices.SortFunc(out.Parts, func(a, b CodePart) int {
		return cmp.Or(cmp.Compare(b.Files, a.Files), strings.Compare(a.Folder, b.Folder))
	})
	slices.Sort(here)
	for _, name := range here[:min(len(here), mostShelf)] {
		out.Files = append(out.Files, k.missing(p, Address{Kind: File, Name: name}.String()))
	}
	out.More = len(here) - len(out.Files)
	return out, nil
}

// onlyFolder is the folder in which all these files lie, at least folder itself.
func onlyFolder(folder string, names []string) string {
	for {
		rest, one := strings.TrimPrefix(names[0], folder+"/"), ""
		first, _, deeper := strings.Cut(rest, "/")
		if one = folder + "/" + first; !deeper {
			return folder
		}
		for _, name := range names {
			if !strings.HasPrefix(name, one+"/") {
				return folder
			}
		}
		folder = one
	}
}
