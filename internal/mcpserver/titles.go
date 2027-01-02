package mcpserver

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/foryou"
)

// What a ticket is called, and when it is called done (docs/adr/0093, 7 and 8).

// sameTitle is whether two say the same, in whatever case, with whatever spaces, and with a full stop or without.
func sameTitle(a, b string) bool {
	plain := func(s string) string { return strings.TrimRight(strings.Join(strings.Fields(s), " "), ".") }
	return strings.EqualFold(plain(a), plain(b))
}

// titleFits says why an agent cannot give a ticket this title, nil when it can. number is that ticket, 0 for a new one, and proven is how it
// is proven. A title says what will be there, and a project has one open ticket of each.
func titleFits(ctx context.Context, b *board.Board, number int, title, proven string) *rpcErr {
	nothing, second := "nothing was made", "So no second one was made: change that one, or say in the title what is different here."
	if number > 0 {
		nothing, second = "Nothing was changed", "Nothing was changed: say in the title what is different here."
	}
	if proven != "" && sameTitle(title, proven) || strings.HasPrefix(strings.ToLower(strings.TrimLeft(title, "* \t\"“")), "proven when") {
		return &rpcErr{Code: -32602, Message: "That title says how the ticket is proven, so " + nothing + ": a title says what will be there, in a few words (“Total of a basket”), and how that is proven stands in proven_when."}
	}
	open, _, err := b.List(ctx, "open")
	if err != nil {
		return notNow(err)
	}
	if at := slices.IndexFunc(open, func(i board.Issue) bool { return i.Number != number && sameTitle(i.Title, title) }); at >= 0 {
		return &rpcErr{Code: -32602, Message: fmt.Sprintf("Ticket #%d of this project is open and has this title. %s", open[at].Number, second)}
	}
	return nil
}

// oneByOne lets one after the other look whether something is there and then make it, for each project by itself. A model asks for several tickets in one breath.
type oneByOne struct {
	mu sync.Mutex
	of map[string]*sync.Mutex
}

// turn waits until it is the turn of somebody, and ends ends it.
func (o *oneByOne) turn(of string) (ends func()) {
	o.mu.Lock()
	if o.of == nil {
		o.of = map[string]*sync.Mutex{}
	}
	if o.of[of] == nil {
		o.of[of] = &sync.Mutex{}
	}
	one := o.of[of]
	o.mu.Unlock()
	one.Lock()
	return one.Unlock
}

// notDone is what one who leads hears before a person hears from it that its work is finished, or has an answer of it while nothing goes on
// any more: which tickets are not proven. The log says that, and not its words. It hears it once, and then they go as they are.
func (s *Server) notDone(from string, kind foryou.Kind, ticket int, body string) *rpcErr {
	switch kind {
	case foryou.Finished:
		me, known := s.rt.Standing(from)
		if !known || !me.Leads() || s.Scribe == nil {
			return nil
		}
		_, left, _ := s.Scribe.NotDone(s.rt.TicketRepo(me), ticket)
		if left == "" || s.saidDone.again(fmt.Sprint(from, " ", ticket), left) {
			return nil
		}
		how := "So not all of it is done. If you mean one ticket, give its number in ticket. Else go on with the rest, have it looked at with agenity.prove, or drop what nobody wants. If the rest is no part of what the person asked for"
		if ticket > 0 {
			how = "So it is not finished: go on with it, or have it looked at with agenity.prove. If the person is to hear this all the same"
		}
		return &rpcErr{Code: -32602, Message: fmt.Sprintf("Nothing was sent: %s. %s, send this once more as it is.", left, how)}
	case foryou.Answer, "":
		if left := s.rt.NotDoneYet(from, body); left != "" {
			return &rpcErr{Code: -32602, Message: "Nothing was sent: nothing goes on in this project any more, and " + left + ". If you tell the person that all is done, that is not so. Say what is right, or send this once more as it is."}
		}
	}
	return nil
}
