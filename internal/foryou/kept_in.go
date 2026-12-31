package foryou

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// The list lies in the database (docs/adr/0065), one row for each thing. All of it is in memory as well, for the page
// asks for it all the time; there is one writer, so both are the same. A change writes only the rows that are different.

// The kinds of notes besides the items, as they stand in the database.
const (
	noteOf    = "of"    // which message another one belongs to
	noteStep  = "step"  // the last step of an agent
	noteVisit = "visit" // of a person at a page
	noteFirst = "first" // a first answer
	noteOnce  = "once"  // the key of news
	noteTells = "tells" // when to tell a person
	items     = "item"
)

// writes is how long the database has for a change.
const writes = 20 * time.Second

func (l *List) loadLocked() {
	if l.known {
		return
	}
	l.known = true
	l.wrote = map[string]map[string]string{}
	if l.in != nil {
		if err := l.readLocked(); err != nil {
			fmt.Fprintf(os.Stderr, "[inbox] what waits for the person cannot be read: %v\n", err)
			l.known = false // it is tried again, and nothing is written over what is there
			return
		}
	}
	l.comesAlongLocked()
	l.owesLocked()
}

func (l *List) readLocked() error {
	ctx, cancel := context.WithTimeout(context.Background(), writes)
	defer cancel()
	rows, err := l.in.Items(ctx)
	if err != nil {
		return err
	}
	notes, err := l.in.Notes(ctx)
	if err != nil {
		return err
	}
	l.kept.Items = nil
	for _, r := range rows {
		var i Item
		if err := json.Unmarshal(r.Body, &i); err != nil {
			fmt.Fprintf(os.Stderr, "[inbox] %s cannot be read: %v\n", r.ID, err)
			continue
		}
		l.kept.Items = append(l.kept.Items, i)
		l.stands(items, r.ID, r.Body)
	}
	for _, n := range notes {
		var err error
		switch n.What {
		case noteOf:
			var to string
			if err = json.Unmarshal(n.Body, &to); err == nil {
				put(&l.kept.Of, n.ID, to)
				l.kept.Late = append(l.kept.Late, n.ID)
			}
		case noteStep:
			err = reads(&l.kept.Steps, n)
		case noteVisit:
			err = reads(&l.kept.Visits, n)
		case noteFirst:
			err = reads(&l.kept.Firsts, n)
		case noteOnce:
			err = reads(&l.kept.Once, n)
		case noteTells:
			err = reads(&l.kept.Tells, n)
		default: // of a newer Agenity
			continue
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "[inbox] the note %s %s cannot be read: %v\n", n.What, n.ID, err)
			continue
		}
		l.stands(n.What, n.ID, n.Body)
	}
	return nil
}

func reads[V any](to *map[string]V, n persistence.InboxNoteRow) error {
	var v V
	err := json.Unmarshal(n.Body, &v)
	if err == nil {
		put(to, n.ID, v)
	}
	return err
}

func put[V any](to *map[string]V, id string, v V) {
	if *to == nil {
		*to = map[string]V{}
	}
	(*to)[id] = v
}

func (l *List) stands(what, id string, body []byte) {
	if l.wrote[what] == nil {
		l.wrote[what] = map[string]string{}
	}
	l.wrote[what][id] = string(body)
}

// comesAlongLocked takes what stood in the file of before. The file is named otherwise once all of it is in the
// database: a second start finds nothing to take, and an end in the middle takes it again.
func (l *List) comesAlongLocked() {
	earlier := filepath.Join(l.dir, "for-you.json")
	b, err := os.ReadFile(earlier)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	was := l.kept
	if err == nil {
		if err = json.Unmarshal(b, &was); err == nil {
			for _, i := range l.kept.Items { // what is in the database is newer
				if at := slices.IndexFunc(was.Items, func(o Item) bool { return o.ID == i.ID }); at >= 0 {
					was.Items[at] = i
				} else {
					was.Items = append(was.Items, i)
				}
			}
			l.kept = was
			if l.saveLocked() && l.in != nil {
				err = os.Rename(earlier, earlier+".in-the-database")
			}
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[inbox] what waited for the person until now does not come along: %v\n", err)
	}
}

// saveLocked writes down what is different now, and whether it could. When it could not, it holds in memory, and the
// next change writes it too.
func (l *List) saveLocked() bool {
	if l.in == nil {
		return true
	}
	if !l.known { // the database could not be read, so nobody knows what stands there
		return false
	}
	var c persistence.InboxChange
	now := map[string]map[string]string{}
	differs := func(what, id string, v any) ([]byte, bool) {
		b, err := json.Marshal(v)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[inbox] %s cannot be noted: %v\n", id, err)
			return nil, false
		}
		if now[what] == nil {
			now[what] = map[string]string{}
		}
		now[what][id] = string(b)
		old, there := l.wrote[what][id]
		return b, !there || old != string(b)
	}
	for _, i := range l.kept.Items {
		if b, new := differs(items, i.ID, i); new {
			ended := int64(0)
			if !i.Open() {
				ended = i.Ended.UnixNano()
			}
			c.Items = append(c.Items, persistence.InboxItemRow{ID: i.ID, Person: i.Person, Project: i.Team, Kind: string(i.Kind), At: i.Asked.UnixNano(), Ended: ended, Body: b})
		}
	}
	note := func(what, id string, v any, at time.Time) {
		if b, new := differs(what, id, v); new {
			c.Notes = append(c.Notes, persistence.InboxNoteRow{What: what, ID: id, At: at.UnixNano(), Body: b})
		}
	}
	late := time.Now()
	for n, m := range l.kept.Late {
		note(noteOf, m, l.kept.Of[m], late.Add(time.Duration(n))) // they keep their order
	}
	for id, s := range l.kept.Steps {
		note(noteStep, id, s, s.At)
	}
	for id, v := range l.kept.Visits {
		note(noteVisit, id, v, v.Last)
	}
	for id, f := range l.kept.Firsts {
		note(noteFirst, id, f, f.At)
	}
	for id, at := range l.kept.Once {
		note(noteOnce, id, at, at)
	}
	for id, t := range l.kept.Tells {
		note(noteTells, id, t, time.Time{})
	}
	for what, ids := range l.wrote {
		for id := range ids {
			if _, there := now[what][id]; there {
				continue
			}
			if what == items {
				c.RemoveItems = append(c.RemoveItems, id)
			} else {
				c.RemoveNotes = append(c.RemoveNotes, persistence.InboxNoteRow{What: what, ID: id})
			}
		}
	}
	if len(c.Items)+len(c.Notes)+len(c.RemoveItems)+len(c.RemoveNotes) == 0 {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), writes)
	defer cancel()
	if err := l.in.Change(ctx, c); err != nil {
		fmt.Fprintf(os.Stderr, "[inbox] what waits for the person cannot be noted: %v\n", err)
		return false
	}
	l.wrote = now
	return true
}
