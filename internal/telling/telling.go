// Package telling tells connected services what happens in the projects that use them (docs/adr/0086). Who has yet to hear of an event is
// written in the same step as the event itself, see ledger.Telling. From there each service hears each event at least once, in the order
// of its project: the next one goes when the one before it was taken, or is laid aside. So nothing is lost when this program ends in the
// middle, and a service knows one that comes twice by its ID.
package telling

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence"
)

const (
	firstWait = 30 * time.Second    // after the first time that a service does not take one, twice as long after each other one
	longWait  = time.Hour           // and never longer
	looks     = time.Minute         // how often it is looked whether somebody works in a project again
	keepsOff  = 30 * 24 * time.Hour // so long one that did not arrive can be sent again
)

// Shelf is where the services are.
type Shelf interface {
	Hearers() []connectors.Hearer
	Hear(ctx context.Context, hearer string, what connectors.Event) error
	TellsFor() time.Duration
}

// Teller tells.
type Teller struct {
	Store persistence.TellingRepository
	Shelf Shelf
	// Project is the one that has a repository, "" while nobody works there.
	Project func(repo string) string
	// Uses says whether a project uses a connector. It is asked before each call.
	Uses func(project, connector string) bool
	// Home is the address at which people open this Agenity, "" when it does not know it.
	Home string

	wait  func(tries int) time.Duration // nil: later. For the tests
	once  sync.Once
	wakes chan struct{}
	mu    sync.Mutex
	busy  map[string]bool // the services that hear something now
}

func (t *Teller) init() {
	t.once.Do(func() {
		t.wakes, t.busy, t.wait = make(chan struct{}, 1), map[string]bool{}, cmpOr(t.wait, later)
	})
}

func cmpOr(one, other func(int) time.Duration) func(int) time.Duration {
	if one != nil {
		return one
	}
	return other
}

// later is how long one waits that was not taken so often: twice as long each time, and by chance up to half of it less, so that not all
// of them come at the same moment when a service is back.
func later(tries int) time.Duration {
	long := min(firstWait<<min(tries, 10), longWait)
	return long - rand.N(long/2)
}

// News lets it look at once. It does not wait.
func (t *Teller) News() {
	t.init()
	select {
	case t.wakes <- struct{}{}:
	default:
	}
}

// Run tells until ctx ends. What is on its way then is told again by the next one.
func (t *Teller) Run(ctx context.Context) {
	t.init()
	var all sync.WaitGroup
	defer all.Wait()
	for {
		next := time.NewTimer(t.round(ctx, &all))
		select {
		case <-ctx.Done():
			next.Stop()
			return
		case <-t.wakes:
			next.Stop()
		case <-next.C:
		}
	}
}

// round begins all that can go now, each service for itself: one that hangs holds up no other one. It says when to look again.
func (t *Teller) round(ctx context.Context, all *sync.WaitGroup) time.Duration {
	waits, err := t.Store.FirstTellings(ctx)
	if err != nil {
		if ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "[telling] not read: %v\n", err)
		}
		return looks
	}
	now, next, due := time.Now(), looks, map[string][]persistence.Telling{}
	for _, one := range waits {
		if left := one.Next.Sub(now); left > 0 {
			next = min(next, left)
		} else {
			due[one.Hearer] = append(due[one.Hearer], one)
		}
	}
	on := map[string]connectors.Hearer{}
	for _, h := range t.Shelf.Hearers() {
		on[h.ID] = h
	}
	for hearer, its := range due {
		t.mu.Lock()
		if t.busy[hearer] {
			t.mu.Unlock()
			continue // it looks again when that is over
		}
		t.busy[hearer] = true
		t.mu.Unlock()
		all.Go(func() {
			moved := false
			for _, one := range its {
				if ctx.Err() != nil {
					break
				}
				moved = t.tells(ctx, on[hearer], one) || moved
			}
			t.mu.Lock()
			delete(t.busy, hearer)
			t.mu.Unlock()
			if moved {
				t.News()
			}
		})
	}
	return next
}

// tells tells one event, and says whether something is another way now than it was. to is empty when its service is not there.
func (t *Teller) tells(ctx context.Context, to connectors.Hearer, one persistence.Telling) (moved bool) {
	old := time.Since(one.Since) > t.Shelf.TellsFor()
	project := t.Project(one.Event.Project)
	var err error
	switch {
	case to.ID != "" && project != "" && !t.Uses(project, to.Connector):
		err = t.Store.EndTellings(ctx, one.Hearer, one.Event.Project, false)
	case to.ID == "" || to.Off || project == "":
		// It is switched off, or nobody works in the project now. Both can be over soon: what is too old by then is no news for anybody,
		// and all the others wait.
		if !old {
			return false
		}
		err = t.Store.TellingOver(ctx, one.Nr, time.Now().Add(-t.Shelf.TellsFor()))
	default:
		err = t.calls(ctx, to, project, one, old)
	}
	if err != nil {
		if ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "[telling] not written: %v\n", err)
		}
		return false
	}
	return true
}

func (t *Teller) calls(ctx context.Context, to connectors.Hearer, project string, one persistence.Telling, old bool) error {
	says, err := t.event(project, one.Event)
	if err == nil {
		err = t.Shelf.Hear(ctx, to.ID, says)
	}
	now := time.Now()
	switch {
	case ctx.Err() != nil:
		return ctx.Err() // nobody knows whether it was taken, so it is told again
	case err == nil:
		return t.Store.TellingArrived(ctx, one.Nr, now)
	case old, connectors.Refused(err):
		return t.Store.TellingAside(ctx, one.Nr, err.Error(), now, now.Add(-keepsOff))
	}
	return t.Store.TellingWaits(ctx, one.Nr, now.Add(t.wait(one.Tries)), err.Error(), now)
}

// Again lets a service hear what it has not taken.
func (t *Teller) Again(ctx context.Context, hearer string) error {
	if err := t.Store.TellAgain(ctx, hearer, time.Now()); err != nil {
		return err
	}
	t.News()
	return nil
}

// Gone forgets all about a service.
func (t *Teller) Gone(ctx context.Context, hearer string) error {
	return t.Store.EndTellings(ctx, hearer, "", true)
}

// Stands is how it stands with a service.
func (t *Teller) Stands(ctx context.Context, hearer string) (persistence.Told, error) {
	return t.Store.Told(ctx, hearer)
}

// event is what a service hears: what happened, where and when, and where a person reads more. No text that somebody wrote stands in
// it, and no other project.
func (t *Teller) event(project string, e persistence.LedgerRow) (connectors.Event, error) {
	says, err := says(e)
	if err != nil {
		return connectors.Event{}, err
	}
	is := connectors.Event{ID: e.ID, Kind: e.Kind, Project: project, Ticket: e.Ticket, At: e.At, Says: says}
	if t.Home != "" {
		is.Link = strings.TrimRight(t.Home, "/") + "/app/?project=" + url.QueryEscape(project) + "#/"
		if e.Ticket > 0 {
			is.Link += "ticket/" + strconv.Itoa(e.Ticket)
		}
	}
	return is, nil
}

// says is the sentence of an event.
func says(e persistence.LedgerRow) (string, error) {
	var by ledger.By
	var d ledger.Data
	if err := cmp.Or(json.Unmarshal(e.Who, &by), json.Unmarshal(e.Data, &d)); err != nil {
		return "", fmt.Errorf("an event of the log cannot be read: %w", err)
	}
	kind := ledger.Kind(e.Kind)
	who := "The project"
	switch {
	case by.Agent != "":
		who = by.Agent
	case by.Person:
		who = "A person"
	case kind == ledger.RoundGreen || kind == ledger.RoundRed:
		who = "A change"
	case e.Ticket > 0:
		who = "Somebody"
	}
	d.Project = "" // the name of another one is not for who uses this one
	does := history.Says(kind, d)
	switch kind {
	case ledger.StepAsked:
		does = "has asked for a step that needs a key"
	case ledger.StepAnswered:
		does = "has the answer for a step that needs a key: " + map[bool]string{true: "no", false: "yes"}[d.How == "no"]
	case ledger.StepBegan:
		does = "has begun a step that needs a key"
	case ledger.StepOver:
		does = "has come to the end of a step that needs a key: " + cmp.Or(d.How, "unknown")
	case ledger.EpicDone:
		does = "has proven every ticket of the epic " + strconv.FormatInt(d.Nr, 10)
	}
	if does == "" {
		return "", fmt.Errorf("there is no sentence for %q", e.Kind)
	}
	if e.Ticket > 0 {
		return fmt.Sprintf("Ticket %d: %s %s.", e.Ticket, who, does), nil
	}
	return who + " " + does + ".", nil
}

// Hears says who hears of a kind of event, for ledger.Telling.
func Hears(shelf interface{ HearersOf(kind string) []string }) ledger.Hearers {
	told := ledger.Told()
	return func(kind ledger.Kind) []string {
		if !slices.Contains(told, string(kind)) {
			return nil
		}
		return shelf.HearersOf(string(kind))
	}
}
