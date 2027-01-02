package memory

import (
	"cmp"
	"context"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Document is the kind of address of a document that lies elsewhere, at a service that somebody has connected (docs/adr/0050). Its name begins with the
// kind of that place, internal/sources makes and reads it.
const Document = "document"

// Elsewhere is such a document, as it was fetched.
type Elsewhere struct {
	Name    string // in its address
	File    string // as it is called where it lies
	Sum     string
	Link    string // where a person opens it
	Changed time.Time
	Readers []string // the persons who have it by their own connection. Nobody else finds it.
	Content []byte
	Why     string // why it was not fetched, as Fetched says it
}

// DocumentAddress is where a document is found.
func DocumentAddress(name string) string { return Address{Kind: Document, Name: name}.Now() }

// ReadingRules is another one when documents are read in another way than before. Then all have to be read again.
func ReadingRules() string { return rulesNow }

// Fetched says up to which size a document is worth to be fetched, or why nobody can read it here: then its name is all that is known.
func Fetched(file string, size int64) (most int64, why string) {
	most = int64(mostOf(file))
	switch why = notReadYet[strings.ToLower(path.Ext(file))]; {
	case why != "":
	case slices.Contains(photos, strings.ToLower(path.Ext(file))): // the pages of what lies elsewhere are not read from their pictures yet
		why = "scan"
	case !Readable(file, 0):
		why = "other"
	case size > most:
		why = "large"
	}
	return most, why
}

// Fetched is the same for a document of a project. With Nobody it is worth nothing now, and can be later.
func (k *Keeper) Fetched(project, file string, size int64) (most int64, why string) {
	if most, why = Fetched(file, size); why == "" && isPDF(file) {
		if _, err := k.pdfs(project).now(); err != nil {
			why = Nobody
		}
	}
	return most, why
}

// Bring takes documents, each in place of what was there of it. ErrNobody says that one of them is known only by its name for now.
func (k *Keeper) Bring(ctx context.Context, project string, documents ...Elsewhere) error {
	p, _, _ := k.of(project).now()
	p.Address = cmp.Or(p.Address, project)
	var sources []persistence.MemorySource
	var waits error
	for _, d := range documents {
		s, err := documentSource(ctx, k.pdfs(project), p, d)
		if err != nil {
			return err
		}
		if s.Kind == Unread+Nobody {
			waits = ErrNobody
		}
		sources = append(sources, s)
	}
	return cmp.Or(k.o.Store.Put(ctx, project, sources), waits)
}

// TakeAway takes documents away, with all that was read of them.
func (k *Keeper) TakeAway(ctx context.Context, project string, names ...string) error {
	addresses := make([]string, len(names))
	for i, n := range names {
		addresses[i] = DocumentAddress(n)
	}
	return k.o.Store.Remove(ctx, project, addresses)
}

func documentSource(ctx context.Context, by PDFs, p Project, d Elsewhere) (s persistence.MemorySource, err error) {
	readers := slices.Clone(d.Readers)
	slices.Sort(readers)
	who := strings.Join(slices.Compact(readers), " ") // "" is a set in which nobody is
	name, a := clean(d.File), Address{Kind: Document, Name: d.Name, Version: d.Sum}
	var r reading
	var text string
	if d.Why == "" {
		if r, text, err = read(ctx, by, name, d.Content, nil); err != nil { // its pages that are pictures are counted and not read
			why, is := whyNot(err)
			if !is {
				return s, err
			}
			d.Why = why
		}
	}
	if len(r.pieces) == 0 { // nobody can read it, or there is nothing in it: it has a name
		s = source(p, a, cmp.Or(Unread+d.Why, Text), name, d.Link, name, []piece{{body: name}}, d.Changed, time.Now(), who)
		if d.Why == "" {
			s.Kind = Text
		}
		s.Sum = d.Sum
		return s, nil
	}
	if s, err = unless(ctx, func() persistence.MemorySource {
		return source(p, a, Text, cmp.Or(r.title, strings.TrimSuffix(name, path.Ext(name))), d.Link, text, r.pieces, d.Changed, time.Now(), who)
	}); err != nil {
		return s, err
	}
	s.Sum = d.Sum
	// It is opened from here, and not fetched a second time.
	if packed, err := pack(withoutSecrets(r.pieces), r.left); err == nil {
		s.Reading = packed
	}
	return s, nil
}

// document fills in what is shown of one that somebody opens.
func (k *Keeper) document(ctx context.Context, ids []int64, s persistence.MemorySource, o *Opened, changed []changing) error {
	if why, unread := strings.CutPrefix(s.Kind, Unread); unread {
		o.Unread, o.Text = why, k.whyUnread(s.Project, why)
		return nil
	}
	content, err := k.o.Store.Reading(ctx, ids, s.ID)
	if err != nil {
		return err
	}
	if content == nil {
		o.Text = "There is nothing to read in this document."
		return nil
	}
	r, err := unpack(content)
	if err != nil {
		return err
	}
	o.Left = r.left
	o.paragraphs(r.pieces)
	o.by(changed)
	return nil
}
