package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/foryou"
)

// What a program asks for that only a person may allow (docs/adr/0065) lies in their Inbox as an approval. The program stands still
// in that call until they have said it, and then does exactly what it has asked for.

const asksOverACP = "acp"

// asksFor is what the yes is given to.
type asksFor struct {
	Conversation drive.Conversation `json:"conversation"`
	Request      string             `json:"request"`
	Yes          string             `json:"yes"` // the option that allows it this once
	No           string             `json:"no"`
}

// asks is whether only a person may allow it. Nobody is asked about an agent in a container of its own: that is its limit.
func (o *spoke) asks(t drive.ToolData) bool { return !o.apart && drive.ForPerson(t, o.dir) }

func (o *spoke) rules(q drive.AsksData) (drive.Answer, bool) {
	if o.asks(q.Tool) {
		return drive.Answer{}, false
	}
	return drive.AllowOnce(q, inItsBox)
}

func (o *spoke) asksPerson(e drive.Event) {
	var q drive.AsksData
	e.Read(&q)
	yes, can := drive.AllowOnce(q, "")
	if !o.asks(q.Tool) || !can {
		return
	}
	is := asksFor{Conversation: o.conv, Request: strings.TrimPrefix(e.ID, "asks:"), Yes: yes.Option}
	for _, one := range q.Options {
		if one.Kind == "reject_once" {
			is.No = one.ID
		}
	}
	exactly, _ := json.Marshal(is)
	name := o.r.NameNow(o.by.ID)
	at, _ := o.r.Standing(name)
	what := strings.Join(q.Tool.Paths, "\n")
	o.r.Puts(foryou.Item{Kind: foryou.Approval, Person: o.r.forWhom(name), Team: at.Team, By: o.by.ID, From: name, Over: foryou.ByAsking, Private: o.r.PrivateOf(name),
		Key: is.key(), Does: asksOverACP, Exactly: exactly,
		Title: "May " + name + " delete something outside of its own folder?",
		Text:  "It stands still until you have said it.",
		Facts: []foryou.Fact{
			{Name: "What it does", Text: cmp.Or(q.Tool.Title, "It deletes.")},
			{Name: "It reaches", Text: cmp.Or(what, "The program does not say what.")},
			{Name: "The way back", Text: "Agenity knows of none: only in its own folder the history of the project keeps what is deleted."},
		},
		Choices: []string{"Yes, delete it", "No"}})
}

func (f asksFor) key() string { return asksOverACP + "/" + string(f.Conversation) + "/" + f.Request }

// waitsNoMore ends what this program has asked for: request is one of them, and "" all.
func (o *spoke) waitsNoMore(request string) {
	key := asksFor{Conversation: o.conv, Request: request}.key()
	for _, i := range o.r.forYou.All(func(i foryou.Item) bool {
		return i.Open() && i.Does == asksOverACP && (i.Key == key || request == "" && strings.HasPrefix(i.Key, key))
	}) {
		o.r.TakesBack(i.Key, "The program does not wait for it any more.")
	}
}

// answersProgram gives a program what the person has said to its approval.
func (r *Runtime) answersProgram(ctx context.Context, i foryou.Item) error {
	return r.givesProgram(ctx, i, cmp.Or(r.NameOfPerson(i.Person), "the person"), "their answer in the Inbox", i.Agreed())
}

// allowsInItsOwn says yes to what an Agenity before this one has asked about an agent that has a container of its own.
func (r *Runtime) allowsInItsOwn(ctx context.Context) {
	for _, i := range r.forYou.All(func(i foryou.Item) bool { return i.Open() && i.Does == asksOverACP }) {
		r.mu.Lock()
		d := r.desired[i.By]
		own := d != nil && r.hasItsOwn(d.spec)
		r.mu.Unlock()
		if !own {
			continue
		}
		if _, ended := r.forYou.End(i.ID, foryou.Gone, "You are not asked this any more: its own container is the limit of what it deletes.", time.Now()); !ended {
			continue
		}
		if r.givesProgram(ctx, i, "rule", inItsBox, true) != nil { // its conversation is not open again yet
			r.forYou.Again(i.ID)
			continue
		}
		r.wakeForPerson(i.Team)
	}
}

func (r *Runtime) givesProgram(ctx context.Context, i foryou.Item, by, why string, yes bool) error {
	var is asksFor
	if err := json.Unmarshal(i.Exactly, &is); err != nil {
		return err
	}
	r.spoken.mu.Lock()
	acp := r.spoken.acp
	r.spoken.mu.Unlock()
	if acp == nil {
		return drive.ErrNoneSuch
	}
	a := drive.Answer{Option: is.No, By: by, Why: why}
	if yes {
		a.Option = is.Yes
	}
	if err := acp.Answer(ctx, is.Conversation, is.Request, a); errors.Is(err, drive.ErrNoneSuch) || errors.Is(err, drive.ErrClosed) {
		return errors.New("The program is not there at the moment, so nothing was done.")
	} else if err != nil {
		return errors.New("The program does not wait for this any more, so nothing was done.")
	}
	return nil
}
