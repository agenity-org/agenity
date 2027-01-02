package memory

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/persistence"
)

// Item is a source that is given and not read: one of the things of a person (docs/adr/0042).
type Item struct {
	ID      string
	Kind    string // what it is for the person
	Text    string
	Changed time.Time
	Readers string // as persistence.MemorySource has them
	Message string // the ID of the message in which it was shown
	Files   []ItemFile
}

// ItemFile is one that belongs to it. Its text is "" when nobody can read it.
type ItemFile struct{ Name, Text string }

// ItemAddress is where an item is found.
func ItemAddress(id string) string { return Address{Kind: Own, Name: id}.Now() }

// Learn takes items, each in place of what was there of it.
func (k *Keeper) Learn(ctx context.Context, project string, items ...Item) error {
	var sources []persistence.MemorySource
	for _, i := range items {
		s, err := itemSource(ctx, i)
		if err != nil {
			return err
		}
		sources = append(sources, s)
	}
	return k.o.Store.Put(ctx, project, sources)
}

// Unlearn takes items away.
func (k *Keeper) Unlearn(ctx context.Context, project string, ids ...string) error {
	addresses := make([]string, len(ids))
	for i, id := range ids {
		addresses[i] = ItemAddress(id)
	}
	return k.o.Store.Remove(ctx, project, addresses)
}

func isPage(name string) bool { return slices.Contains(pageEndings, strings.ToLower(path.Ext(name))) }

// Readable says whether this can read a file of an item.
func Readable(name string, size int64) bool {
	return size <= int64(mostOf(name)) && (formatOf(name) != nil || slices.Contains(textEndings, strings.ToLower(path.Ext(name))))
}

// HasSecret says whether a file that somebody wants to keep gives a secret away, as far as it can be read. When nobody could look, it has one.
func HasSecret(ctx context.Context, by PDFs, name string, content []byte) bool {
	if !Readable(name, int64(len(content))) {
		return false
	}
	r, text, err := read(ctx, by, name, content, nil)
	if _, its := whyNot(err); err != nil && !its {
		return true
	}
	if formatOf(name) == nil {
		return credential.Written(text)
	}
	return err == nil && (credential.Written(r.title) || slices.ContainsFunc(r.pieces, func(p piece) bool { return credential.Written(p.head) || credential.Written(p.body) }))
}

// TextOf is a file as text that one can read line by line: a text as it is, a document with its headings. is says whether
// it has one at all.
func TextOf(ctx context.Context, by PDFs, name string, content []byte) (text string, is bool) {
	if formatOf(name) == nil {
		return clean(string(content)), utf8.Valid(content) && !bytes.Contains(content, []byte{0})
	}
	if len(content) > mostOf(name) {
		return "", false
	}
	r, _, err := read(ctx, by, name, content, nil)
	if err != nil {
		return "", false
	}
	var b strings.Builder
	head := ""
	for _, p := range r.pieces {
		if p.head != head {
			head = p.head
			b.WriteString("## " + strings.Join(strings.Fields(head), " ") + "\n\n")
		}
		b.WriteString(p.body + "\n\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n", true
}

func itemSource(ctx context.Context, i Item) (s persistence.MemorySource, err error) {
	text := strings.TrimSpace(clean(i.Text))
	whole, called, named := []string{text}, "", ""
	_, pieces := markdown(text)
	for n := range pieces {
		pieces[n].place, pieces[n].line = "text", 0
	}
	for n, f := range i.Files {
		name := clean(f.Name)
		r, in, err := read(ctx, nil, name, []byte(f.Text), nil)
		if _, its := whyNot(err); err != nil && !its { // one that is broken is found by its name
			return s, err
		}
		parts := r.pieces
		called, named = cmp.Or(called, r.title), cmp.Or(named, name)
		whole = append(whole, name, in)
		if len(parts) == 0 { // nobody can read it, but it has a name
			parts = []piece{{body: name}}
		}
		for _, p := range parts {
			p.place, p.line = strings.TrimSuffix(fmt.Sprintf("file-%d.%s", n+1, p.place), "."), 0
			p.head = strings.Trim(name+" › "+p.head, " ›")
			pieces = append(pieces, p)
		}
	}
	first, _, _ := strings.Cut(text, "\n")
	s = source(Project{}, Address{Kind: Own, Name: i.ID}, i.Kind, cmp.Or(called, first, named, i.ID), "", strings.Join(whole, "\n\n"), pieces, i.Changed, time.Now(), i.Readers)
	// What it names lies in a project, and this index has none.
	s.Relations = nil
	if i.Message != "" {
		s.Relations = []persistence.MemoryRelation{{Kind: Shown, Quote: short(plain(first), mostQuote), Target: Address{Kind: Message, Name: i.Message}.Now(), MadeBy: "agenity", State: Checked}}
	}
	return s, nil
}
