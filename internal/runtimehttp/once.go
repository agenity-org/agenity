package runtimehttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// A page that has heard no answer sends a message again, and nobody hears it twice (docs/adr/0034). The page gives each
// message an ID, a UUID that it makes itself, and the message is kept under that ID. So a second one is known also after a
// restart of the daemon, and nothing else has to be remembered.

// fromPage is what a page says of a message beside its words.
type fromPage struct {
	ID string // "" from a page or a program that makes none
	By string // whom the page takes for the one who writes, as GET /api/v1/people has them, "" when it does not say
}

// other is for the page: somebody else has signed in in the same browser since this was written, and it is not sent in
// their name. It asks who that is.
var other = refused{http.StatusConflict, "Somebody else has signed in here since this was written."}

// canBe says why a message cannot be taken like this, nil when it can.
func (s *Server) canBe(ctx context.Context, p fromPage) error {
	if p.ID != "" && uuid.Validate(p.ID) != nil {
		return refused{http.StatusBadRequest, "The message has an ID that Agenity cannot read."}
	}
	if p.By != "" && s.People != nil && p.By != s.me(ctx) && !slices.Contains(s.People.IDsOf(s.me(ctx)), p.By) {
		return other
	}
	return nil
}

// notSaid is what the page reads when a message was not taken.
func notSaid(w http.ResponseWriter, err error) {
	if no := (refused{}); errors.As(err, &no) {
		writeJSON(w, no.status, map[string]any{"error": no.why, "other": no == other})
		return
	}
	fmt.Fprintf(os.Stderr, "[chat] a message: %v\n", err)
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.Says("The message could not be kept.", err)})
}

// once does something with a message a single time. Who sends the same one while it is on its way gets the same answer.
func (s *Server) once(ctx context.Context, id string, do func() (any, error)) (any, error) {
	if id == "" {
		return do()
	}
	got, err, _ := s.onWay.Do(s.who(ctx)+"\n"+id, do)
	return got, err
}

// saidAlready is the message with this ID, nil when there is none yet.
func (s *Server) saidAlready(ctx context.Context, id string) (*persistence.ChannelMessage, error) {
	if id == "" || s.ChannelStore == nil {
		return nil, nil
	}
	was, err := s.ChannelStore.Message(ctx, id)
	if err != nil || was == nil {
		return nil, err
	}
	if was.AuthorID != "" || !s.isMine(ctx, was.Person, was.CreatedAt) { // they do not hear whose it is
		return nil, refused{http.StatusConflict, "This message cannot be sent. Copy its words and write it again."}
	}
	return was, nil
}

// beginOnce is beginAgent for a page that may ask again. req.Said is the ID of the message that the new one hears first.
func (s *Server) beginOnce(ctx context.Context, req beginAgent) (*runtime.SessionInfo, error) {
	if err := s.canBe(ctx, fromPage{ID: req.Said}); err != nil {
		return nil, badAgent{err}
	}
	if req.Said != "" {
		ctx = context.WithoutCancel(ctx) // an agent that has begun hears what it is there for, also when the page has gone
	}
	got, err := s.once(ctx, req.Said, func() (any, error) {
		was, err := s.saidAlready(ctx, req.Said)
		if no := (refused{}); errors.As(err, &no) {
			return nil, badAgent{no}
		}
		if err != nil {
			return nil, err
		}
		if was != nil && len(was.Mentions) == 1 {
			if _, is := s.rt.Get(was.Mentions[0]); is != nil {
				return is, nil
			}
			return nil, badAgent{errors.New("This work had begun already, and its agent is gone. Send it again to begin anew.")}
		}
		return s.beginAgent(ctx, req)
	})
	info, _ := got.(*runtime.SessionInfo)
	return info, err
}
