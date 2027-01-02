package runtimehttp

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// DefaultReconnectAfter is how long a terminal or a stream of the page stays open.
//
// A sign-in gate in front of Agenity looks at a connection when it opens, and never
// again. So Agenity ends each one after a while, and the page opens it anew: the gate
// is asked again, and a person who may still come in notices nothing. A quarter of an
// hour is a usual life of an access token, after which a program has to renew it.
const DefaultReconnectAfter = 15 * time.Minute

func (s *Server) reconnectAfter() time.Duration {
	if s.ReconnectAfter > 0 {
		return s.ReconnectAfter
	}
	return DefaultReconnectAfter
}

// endOf says when a stream ends. A reader who stopped reading does not hold it longer.
func (s *Server) endOf(stream http.ResponseWriter) *time.Timer {
	limit := s.reconnectAfter()
	_ = http.NewResponseController(stream).SetWriteDeadline(time.Now().Add(limit + min(limit, 10*time.Second)))
	return time.NewTimer(limit)
}

// handleAttach connects a terminal in a browser, or a program, with the terminal of an
// agent: the last output first, then what follows, and back what is typed.
//
// The page says in ?run= and ?from= how much of the output of this run it has, and goes
// on from there. It also gets messages in text frames: {"type":"from","run":R,"at":N,"open":M}
// says that the output after it begins at byte N of the run R, and that the connection is
// open for at most M milliseconds; {"type":"size","rows":N,"cols":N} that the terminal has
// this size for the output after it; {"type":"again"} that the time is over and no output
// follows. Then the page closes the connection itself, so that all that was typed has
// arrived before it connects anew. A client that does not say ?from= gets a Close frame.
//
// An agent has one terminal with one size, whoever looks at it. Whoever asked last has the
// one that fits, and all others draw it in that size too: lines made for a wide terminal
// lie over each other in a narrow one.
//
// With looks, whoever connects sees the output and types nothing. So it is with Agenity itself: the
// daemon types to it, and says each time on whose word (docs/adr/0019). A key has no such mark, so
// what is typed there could be done on the word of whoever has spoken last.
func (s *Server) handleAttach(w http.ResponseWriter, r *http.Request, sess *session.Session, looks bool) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	sub, _, err := sess.Subscribe(1) // it only says that there is output
	if err != nil {
		_ = conn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseInternalServerErr, err.Error()))
		return
	}
	defer sess.Unsubscribe(sub)

	limit := s.reconnectAfter()
	// What was typed may be on its way: behind much output on a slow line, or while the
	// network is gone. Whoever connects again before it arrived would lose it.
	open := limit + min(limit, time.Minute)
	// Nothing makes it longer, also no client that stops reading and still types.
	end := time.Now().Add(open)
	_ = conn.SetWriteDeadline(end)
	over := time.NewTimer(limit)
	defer over.Stop()

	next, known := int64(-1), false
	if r.URL.Query().Get("run") == sess.ID {
		if n, err := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64); err == nil {
			next = n
		}
	}
	isPage := r.URL.Query().Has("from")
	var rows, cols uint16 // as this page knows them
	send := func() error {
		parts, at := sess.PartsSince(next)
		if isPage && (!known || at != next) {
			if err := conn.WriteJSON(map[string]any{"type": "from", "run": sess.ID, "at": at, "open": open.Milliseconds()}); err != nil {
				return err
			}
		}
		next, known = at, true
		for _, part := range parts {
			if isPage && (part.Rows != rows || part.Cols != cols) {
				rows, cols = part.Rows, part.Cols
				if err := conn.WriteJSON(map[string]any{"type": "size", "rows": rows, "cols": cols}); err != nil {
					return err
				}
			}
			if len(part.Output) == 0 {
				continue
			}
			if err := conn.WriteMessage(websocket.BinaryMessage, part.Output); err != nil {
				return err
			}
			next += int64(len(part.Output))
		}
		return nil
	}

	gone := make(chan struct{})
	go func() {
		defer close(gone)
		typeInto(sess, conn, looks, func(keys []byte) error {
			if err := isOverNow(r.Context()); err != nil {
				return err
			}
			return s.rt.TypesTo(sess, s.who(r.Context()), keys)
		})
	}()
	for {
		if send() != nil {
			return
		}
		select {
		case <-gone:
			return
		case <-sub.Ch:
		case <-sub.Resized:
		case <-sub.Done:
			_ = send() // the last words of the agent
			return
		case <-over.C:
			if isPage {
				_ = conn.WriteJSON(map[string]any{"type": "again"})
			} else {
				_ = conn.WriteMessage(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseGoingAway, "open for "+limit.String()+"; connect again"))
			}
			select {
			case <-gone:
			case <-time.After(time.Until(end)):
			}
			return
		}
	}
}

// typeInto gives the agent what comes over the connection, until that ends.
// Binary frames are raw stdin bytes. Text frames carry a tiny JSON
// control protocol; today only {"type":"resize","rows":N,"cols":N}
// is honored — the page of whoever uses the terminal sends one, so the
// PTY child gets a SIGWINCH and the size that fits there. types takes the keys.
// With looks only the size counts.
func typeInto(sess *session.Session, conn *websocket.Conn, looks bool, types func([]byte) error) {
	for {
		mt, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if mt == websocket.TextMessage {
			var ctrl struct {
				Type       string `json:"type"`
				Rows, Cols uint16
			}
			if json.Unmarshal(msg, &ctrl) == nil && ctrl.Type == "resize" && ctrl.Rows > 0 && ctrl.Cols > 0 {
				_ = sess.Resize(ctrl.Rows, ctrl.Cols)
				continue
			}
			// Unknown text frame — fall through to PTY stdin so legacy
			// clients sending plain text still work.
		}
		if looks {
			continue
		}
		if err := types(msg); err != nil {
			return
		}
	}
}
