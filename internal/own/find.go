package own

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/migrate"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// index finds the things of a person by their words, with the search of the project's memory
// (docs/adr/0036). Its database is in memory alone, and one of its own: nothing of a person is on the
// disk in the clear, and nothing of it moves a number that anybody else sees.
type index struct {
	k     *memory.Keeper
	has   map[string]bool // the persons whose things are in it
	close func() error
}

// me is among the readers of all that a person has. An agent reads as the project in which it works.
const me = "me"

func room(person string) string { return "own/" + person }

// readers says who finds a thing: the person all of it, an agent what holds everywhere, and what is of
// its own project. This is decided before anything is counted or ranked.
func readers(t Thing) string {
	switch {
	case t.Only == Me:
		return me
	case t.Kind == Said && t.Project == "":
		return persistence.Everybody
	case t.Project == "":
		return me
	}
	return me + " " + strings.ReplaceAll(t.Project, " ", "%20")
}

func (x *index) begins() error {
	if x.k != nil {
		return nil
	}
	db, err := sqlite.Open(":memory:")
	if err != nil {
		return err
	}
	// One connection that never ends is the database. What it sorts stays in memory too.
	db.SetMaxIdleConns(1)
	_, err = db.Exec("PRAGMA temp_store = MEMORY")
	if err = errors.Join(err, migrate.Run(context.Background(), db, "sqlite")); err != nil {
		return errors.Join(err, db.Close())
	}
	x.k, x.has, x.close = memory.New(memory.Options{Store: sqlite.NewStoreFromDB(db).Memory()}), map[string]bool{}, db.Close
	return nil
}

// of has the things of this person in it when it returns.
func (x *index) of(v *vault) (*memory.Keeper, error) {
	if err := x.begins(); err != nil {
		return nil, err
	}
	if !x.has[v.person] {
		var items []memory.Item
		for _, t := range v.things {
			if t.Only != Nobody {
				items = append(items, v.item(t))
			}
		}
		for len(items) > 0 {
			n := min(len(items), 40)
			if err := x.k.Learn(context.Background(), room(v.person), items[:n]...); err != nil {
				return nil, err
			}
			items = items[n:]
		}
		x.has[v.person] = true
	}
	return x.k, nil
}

func (v *vault) item(t Thing) memory.Item {
	i := memory.Item{ID: t.ID, Kind: string(t.Kind), Text: t.Text, Changed: t.At, Readers: readers(t), Message: t.Message}
	for n, f := range t.Files {
		if f.Old {
			continue
		}
		in := memory.ItemFile{Name: f.Name}
		if memory.Readable(f.Name, f.Size) {
			if b, err := v.read(t.number + "." + strconv.Itoa(n)); err == nil && utf8.Valid(b) {
				in.Text = string(b)
			}
		}
		i.Files = append(i.Files, in)
	}
	return i
}

func (x *index) puts(v *vault, t Thing) error {
	if !x.has[v.person] {
		return nil // it comes with all others at the first question
	}
	if t.Only == Nobody {
		return x.k.Unlearn(context.Background(), room(v.person), t.ID) // it could be found before
	}
	return x.k.Learn(context.Background(), room(v.person), v.item(t))
}

func (x *index) removes(v *vault, t Thing) error {
	if !x.has[v.person] {
		return nil
	}
	return x.k.Unlearn(context.Background(), room(v.person), t.ID)
}

// drops ends the index when it had something of this person: the others come back at their next question.
func (x *index) drops(person string) error {
	if !x.has[person] {
		return nil
	}
	end := x.close
	*x = index{}
	return end()
}

// Who asks for the things of a person: the person, or an agent that works for them.
type Who struct {
	Person string
	Agent  bool
	In     string // the address of the project in which this agent works
}

func (w Who) reader() memory.Reader {
	r := memory.Reader{Project: room(w.Person), Person: me}
	if w.Agent {
		r.Person = strings.ReplaceAll(w.In, " ", "%20")
	}
	return r
}

// Sees says whether they see this thing.
func (w Who) Sees(t Thing) bool {
	if t.Only != "" {
		return t.Only == Me && !w.Agent
	}
	return !w.Agent || t.Kind == Said && t.Project == "" || t.Project != "" && t.Project == w.In
}

// Search finds the places in the things of a person that say something about the words.
func (o *Own) Search(ctx context.Context, w Who, q memory.Question) (*memory.Answer, error) {
	k, err := o.asked(w.Person)
	if k == nil {
		return &memory.Answer{Results: []memory.Hit{}}, err
	}
	a, err := k.Search(ctx, w.reader(), q)
	if err == nil {
		a.Read, a.Silent = nil, nil // they come from no server
	}
	return a, err
}

// Read opens one of them, by its address.
func (o *Own) Read(ctx context.Context, w Who, id string) (*memory.Opened, Thing, error) {
	a, err := memory.ParseAddress(id)
	if err != nil || a.Kind != memory.Own {
		return nil, Thing{}, ErrNotThere
	}
	k, err := o.asked(w.Person)
	if err != nil {
		return nil, Thing{}, err
	}
	o.mu.Lock()
	var t Thing
	if v := o.open[w.Person]; v != nil {
		t = v.things[a.Name]
	}
	o.mu.Unlock()
	if k == nil || t.ID == "" || !w.Sees(t) {
		return nil, Thing{}, ErrNotThere
	}
	is, err := k.Open(ctx, w.reader(), id)
	return is, t, err
}

// asked is the index with the things of this person, nil when they have none.
func (o *Own) asked(person string) (*memory.Keeper, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.of(person)
	if v == nil {
		return nil, err
	}
	return o.find.of(v)
}

const (
	mostLines   = 12
	mostLetters = 1200
	mostOfOne   = 240
)

// Card is what an agent reads at its start that works for a person in a project: the sentences that hold
// there, word for word, the newest first. It is the same for every program and every model.
func (o *Own) Card(w Who) (string, error) {
	all, err := o.All(w.Person)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	n, more := 0, 0
	for _, t := range all {
		if t.Kind != Said || !w.Sees(t) {
			continue
		}
		text := strings.Join(strings.Fields(t.Text), " ")
		if letters := []rune(text); len(letters) > mostOfOne {
			text = string(letters[:mostOfOne]) + " …"
		}
		where := "everywhere"
		if t.Project != "" {
			where = "in this project"
		}
		line := fmt.Sprintf("- “%s” (%s, %s)\n", text, said(t), where)
		if n == mostLines || utf8.RuneCountInString(b.String()+line) > mostLetters {
			more++
			continue
		}
		b.WriteString(line)
		n++
	}
	if more > 0 {
		fmt.Fprintf(&b, "%d more: search with where = person.\n", more)
	}
	return b.String(), nil
}

func said(t Thing) string {
	at := t.At
	if !t.Changed.IsZero() {
		at = t.Changed
	}
	return at.UTC().Format("2 January 2006")
}
