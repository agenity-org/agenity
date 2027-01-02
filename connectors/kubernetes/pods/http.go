package pods

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
)

// Audience is who the token of Agenity's service account has to be made for. A token of the
// same account that somebody took for the cluster itself opens nothing here.
const Audience = "agenity-pods"

// Handler takes orders from one service account, or over the line that this program opened (OverLine).
type Handler struct {
	Pods *Pods
	// From is the account of Agenity: system:serviceaccount:<namespace>:<name>.
	From string
	// Door is where the Pods of this cluster reach this program, for example ws://10.0.0.7:9092, when it
	// passes their lines on (line.Post).
	Door string
	// Wall is an address of this program that answers every Pod but those of a round, see places.Facts.
	Wall string
	// Version of this program, and the sum of the token that it was installed with (line.Sum), for an Agenity
	// that is somewhere else.
	Version, Token string
}

const longest = 4 * time.Minute // that a question about a state waits for a change

// allowed says whether the caller has a token of that account, made for this program.
func (h *Handler) allowed(r *http.Request) (bool, error) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || h.From == "" {
		return false, nil
	}
	who, err := h.Pods.cluster.WhoIs(r.Context(), token, Audience)
	return err == nil && who == h.From, err
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" {
		_, synced := h.Pods.List()
		if !synced {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		return
	}
	if r.URL.Path == "/keys" && r.Method == http.MethodGet { // they are public
		keys, err := h.Pods.cluster.Keys(r.Context())
		if err != nil {
			h.Pods.Say("The public keys of the cluster cannot be read: %v", err)
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/jwk-set+json")
		_, _ = w.Write(keys)
		return
	}
	switch ok, err := h.allowed(r); {
	case err != nil:
		h.Pods.Say("Nobody can be let in: %v", err)
		refuse(w, &places.Refusal{Code: places.NotReached, Message: "The cluster does not answer.", Later: true})
		return
	case !ok:
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	h.take(w, r)
}

// OverLine takes orders without a token of the cluster. It is for line.Post only: what comes in there
// comes from the holder of Agenity's key, which this program was told when it was installed. An
// Agenity elsewhere has no token of this cluster, and shall have none. Never serve it at a port.
func (h *Handler) OverLine() http.Handler { return http.HandlerFunc(h.take) }

func (h *Handler) take(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/v1/most" && r.Method == http.MethodGet {
		is := h.Pods.most()
		is.Wall, is.Version, is.Door = h.Wall, h.Version, h.Token
		h.answer(w, is, nil)
		return
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/v1/pods")
	id, what, _ := strings.Cut(strings.TrimPrefix(rest, "/"), "/")
	switch {
	case !ok:
		refuse(w, places.ErrNotThere)
	case id == "" && r.Method == http.MethodPost:
		var o places.Order
		in := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		in.DisallowUnknownFields()
		if in.Decode(&o) != nil { // not why: it can have a value of the order in it
			refuse(w, &places.Refusal{Code: places.BadOrder, Message: "This is no order."})
			return
		}
		if pass := o.Settings[line.Variable]; pass != "" && h.Door != "" {
			o.Settings[line.Variable] = line.Through(pass, h.Door)
		}
		s, err := h.Pods.Start(r.Context(), o)
		h.answer(w, s, err)
	case id == "" && r.Method == http.MethodGet:
		all, synced := h.Pods.List()
		if !synced {
			refuse(w, &places.Refusal{Code: places.NotReached, Message: "The cluster does not answer yet.", Later: true})
			return
		}
		h.answer(w, all, nil)
	case what == "log" && r.Method == http.MethodGet:
		log, err := h.Pods.Log(id)
		if err != nil {
			h.answer(w, nil, err)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, log)
	case what == "" && r.Method == http.MethodGet:
		ctx, cancel := context.WithTimeout(r.Context(), longest)
		defer cancel()
		s, err := h.Pods.State(ctx, id, places.State(r.URL.Query().Get("state")), r.URL.Query().Get("reason"))
		if errors.Is(err, context.DeadlineExceeded) {
			err = nil // nothing new, and the caller asks again
		}
		h.answer(w, s, err)
	case what == "" && r.Method == http.MethodDelete:
		h.answer(w, struct{}{}, h.Pods.Stop(r.Context(), id))
	default:
		refuse(w, places.ErrNotThere)
	}
}

func (h *Handler) answer(w http.ResponseWriter, v any, err error) {
	var no *places.Refusal
	switch {
	case errors.As(err, &no):
		refuse(w, no)
	case errors.Is(err, context.Canceled): // whoever asked does not wait for the answer any more
	case err != nil:
		h.Pods.Say("The cluster: %v", err)
		refuse(w, &places.Refusal{Code: places.NotReached, Message: "The cluster does not answer.", Later: true})
	default:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
}

func refuse(w http.ResponseWriter, no *places.Refusal) {
	status := http.StatusBadRequest
	switch {
	case no.Code == places.NotThere:
		status = http.StatusNotFound
	case places.IsFull(no):
		status = http.StatusTooManyRequests
	case no.Later:
		status = http.StatusServiceUnavailable
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(no)
}
