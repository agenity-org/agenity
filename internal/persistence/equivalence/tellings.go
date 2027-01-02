package equivalence

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// tellings: who has yet to hear of an event is written with the event, and each hearer gets them one after the other in each repository.
func tellings(t *testing.T, log persistence.LedgerRepository, r persistence.TellingRepository) {
	ctx := context.Background()
	at := time.Date(2027, 1, 2, 9, 30, 0, 123_000_000, time.UTC)
	does := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	row := func(id, repo string, to ...string) persistence.LedgerRow {
		return persistence.LedgerRow{ID: "told-" + id, At: at, Learned: at, Project: "git.example/told/" + repo, Ticket: 3, Kind: "work.built", Who: []byte(`{"agent":"ada"}`), Data: []byte(`{"pull":5}`), Origin: "agenity", Tells: to}
	}
	first := func(what, want string) map[string]persistence.Telling {
		t.Helper()
		all, err := r.FirstTellings(ctx)
		does(err)
		var has []string
		by := map[string]persistence.Telling{}
		for _, one := range all {
			name := one.Hearer + ":" + strings.TrimPrefix(one.Event.ID, "told-")
			has, by[name] = append(has, fmt.Sprintf("%s/%d", name, one.Tries)), one
		}
		if got := strings.Join(has, " "); got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
		return by
	}
	stands := func(what, hearer string, want persistence.Told) {
		t.Helper()
		if got, err := r.Told(ctx, hearer); err != nil || got != want {
			t.Errorf("%s: %+v, %v\nand it is %+v", what, got, err, want)
		}
	}
	stands("nothing yet", "lake", persistence.Told{})
	does(log.Append(ctx, []persistence.LedgerRow{row("a", "shop", "lake", "hill"), row("b", "shop", "lake"), row("c", "mill", "lake"), row("d", "shop")}))
	does(log.Append(ctx, []persistence.LedgerRow{row("a", "shop", "lake", "hill", "dale")})) // it was there already
	by := first("the first of each hearer and repository", "lake:a/0 hill:a/0 lake:c/0")
	if one := by["lake:a"]; one.Event.Project != "git.example/told/shop" || one.Event.Ticket != 3 || one.Event.Kind != "work.built" || !one.Event.At.Equal(at) || !one.Next.IsZero() || time.Since(one.Since) > time.Hour {
		t.Errorf("what is told: %+v", one)
	}
	assertJSONEqual(t, by["lake:a"].Event.Who, []byte(`{"agent":"ada"}`), "who")
	assertJSONEqual(t, by["lake:a"].Event.Data, []byte(`{"pull":5}`), "data")

	does(r.TellingWaits(ctx, by["lake:a"].Nr, at.Add(time.Minute), "Lake is away", at))
	stands("one was not taken, and the other repository can go", "lake", persistence.Told{Waits: 3, Fault: "Lake is away", FaultAt: at})
	if one := first("it stays the first one", "lake:a/1 hill:a/0 lake:c/0")["lake:a"]; !one.Next.Equal(at.Add(time.Minute)) {
		t.Errorf("when it is tried again: %v", one.Next)
	}
	does(r.TellingArrived(ctx, by["lake:c"].Nr, at.Add(time.Second)))
	stands("when the next try is", "lake", persistence.Told{Last: at.Add(time.Second), Waits: 2, Fault: "Lake is away", FaultAt: at, Next: at.Add(time.Minute)})
	does(r.TellingArrived(ctx, by["lake:a"].Nr, at.Add(2*time.Second)))
	b := first("the next one goes after it", "hill:a/0 lake:b/0")["lake:b"]
	stands("the last one stays alone", "lake", persistence.Told{Last: at.Add(2 * time.Second), Waits: 1})

	does(r.TellingAside(ctx, b.Nr, "Lake does not take it", at.Add(3*time.Second), at))
	first("laid aside", "hill:a/0")
	stands("laid aside", "lake", persistence.Told{Last: at.Add(2 * time.Second), Aside: 1, Fault: "Lake does not take it", FaultAt: at.Add(3 * time.Second)})
	does(r.TellAgain(ctx, "lake", at.Add(time.Hour)))
	if one := first("once more", "hill:a/0 lake:b/0")["lake:b"]; !one.Since.Equal(at.Add(time.Hour)) {
		t.Errorf("it waits anew since %v", one.Since)
	}
	does(r.TellingAside(ctx, b.Nr, "no", at.Add(4*time.Second), at))
	does(log.Append(ctx, []persistence.LedgerRow{row("e", "shop", "lake"), row("f", "mill", "lake")}))
	e := first("two more", "hill:a/0 lake:e/0 lake:f/0")["lake:e"]
	does(r.TellingAside(ctx, e.Nr, "no again", at.Add(time.Hour), at.Add(time.Minute)))
	stands("an old one goes when another one is laid aside", "lake", persistence.Told{Last: at.Add(2 * time.Second), Waits: 1, Aside: 1, Fault: "no again", FaultAt: at.Add(time.Hour)})

	does(log.Append(ctx, []persistence.LedgerRow{row("g", "yard", "lake"), row("h", "yard", "lake")}))
	does(r.TellingOver(ctx, first("a third repository", "hill:a/0 lake:f/0 lake:g/0")["lake:g"].Nr, time.Now().Add(-time.Hour)))
	h := first("one is too old, and the one behind it is not", "hill:a/0 lake:f/0 lake:h/0")["lake:h"]
	does(log.Append(ctx, []persistence.LedgerRow{row("i", "yard", "lake"), row("j", "yard", "hill")}))
	does(r.TellingOver(ctx, h.Nr, time.Now().Add(time.Hour)))
	first("all of them are, and no others go with them", "hill:a/0 lake:f/0 hill:j/0")
	stands("nor what was laid aside", "lake", persistence.Told{Last: at.Add(2 * time.Second), Waits: 1, Aside: 1, Fault: "no again", FaultAt: at.Add(time.Hour)})
	does(r.EndTellings(ctx, "hill", "git.example/told/yard", false))
	does(r.EndTellings(ctx, "lake", "git.example/told/shop", false))
	first("one repository uses it no more", "hill:a/0 lake:f/0")
	does(r.EndTellings(ctx, "lake", "", false))
	stands("what was heard stays", "lake", persistence.Told{Last: at.Add(2 * time.Second)})
	does(r.EndTellings(ctx, "lake", "", true))
	does(r.EndTellings(ctx, "hill", "", true))
	stands("it is gone", "lake", persistence.Told{})
	first("and nobody waits", "")
}
