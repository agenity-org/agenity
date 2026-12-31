package runtimehttp

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/keychain"
)

// AutomationSecrets is where the secrets of the automations lie. They stand in no answer, but once when one is made.
type AutomationSecrets interface {
	Set(key, value string) error
	Get(key string) (string, error)
	Delete(key string) error
}

func callSecret(id string) string { return "automation/" + id + "/call" }

// AgentKey is the name of the key with which an automation comes to its agent of others. It is made of its ID, so nobody
// can name the key of somebody else.
func AgentKey(id string) string { return "automation/" + id + "/agent" }

func (s *Server) secretOf(name string) string {
	if s.AutomationSecrets == nil {
		return ""
	}
	is, _ := s.AutomationSecrets.Get(name) // one that is not there is an error too
	return is
}

const (
	secretStart = "whsec_" // as Standard Webhooks writes one
	mostCall    = 64 << 10
	callAge     = 5 * time.Minute // how old a signed call can be
)

// keepsAgentKey stores what the page has sent as the key of the agent.
func (s *Server) keepsAgentKey(id string, sent *string) error {
	switch {
	case sent == nil || *sent == "":
		return nil
	case s.AutomationSecrets == nil:
		return errors.New("no place for a key")
	}
	return s.AutomationSecrets.Set(AgentKey(id), strings.TrimSpace(*sent))
}

var errKeyStays = errors.New("The key from before cannot be taken away now, so nothing was changed. Try again.")

// forgets takes a secret away. It is an error unless it is seen that nothing is there any more.
func (s *Server) forgets(name string) error {
	if s.AutomationSecrets == nil {
		return nil
	}
	gone := s.AutomationSecrets.Delete(name)
	if gone != nil && !errors.Is(gone, keychain.ErrNotFound) {
		fmt.Fprintf(os.Stderr, "[automations] a secret cannot be taken away: %v\n", gone)
		return errKeyStays
	}
	if _, err := s.AutomationSecrets.Get(name); !errors.Is(err, keychain.ErrNotFound) {
		return errKeyStays
	}
	return nil
}

// newCallSecret answers POST /api/v1/automations/{id}/secret: it is shown this once, and the one before opens nothing any more.
func (s *Server) newCallSecret(w http.ResponseWriter, r *http.Request) {
	e := s.automationsHere(w)
	if e == nil {
		return
	}
	s.automationKeys.Lock() // it does not become somebody else's while they get a secret for it
	defer s.automationKeys.Unlock()
	v, err := e.One(r.Context(), r.PathValue("id"), s.whoAutomates(r))
	switch {
	case err != nil:
	case !v.Mine:
		err = automations.ErrNotTheirs
	case !v.When.Call:
		err = automations.ErrNo{Words: "Nobody calls this automation from outside. Choose that first as what starts it."}
	case s.AutomationSecrets == nil:
		err = errors.New("no place for a secret")
	}
	if err != nil {
		noAutomation(w, err)
		return
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	secret := secretStart + base64.StdEncoding.EncodeToString(b)
	if err := s.AutomationSecrets.Set(callSecret(v.ID), secret); err != nil {
		noAutomation(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "automation": s.seenAutomation(v)})
}

// forStrangers is around a way on which somebody comes whom nobody knows yet. One who announces a body and does not send it
// would hold his connection, and with enough of them everybody else's. So he has s.patience for it, and an answer to a request
// with a body ends the connection: else Go waits for the rest of it first. An answer that takes long is not touched, because
// the time ends with the body.
func (s *Server) forStrangers(way http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 {
			w.Header().Set("Connection", "close")
			_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(s.patience))
		}
		way(w, r)
	}
}

// callAutomation answers POST /api/v1/automations/{id}/call. A call is signed as Standard Webhooks says it: the
// signature covers its ID, its time and its body. Whoever knows no secret learns nothing here, also not which there are.
func (s *Server) callAutomation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, mostCall))
	if errors.As(err, new(*http.MaxBytesError)) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "A call can have 64 KB."})
		return
	} else if err != nil {
		writeJSON(w, http.StatusRequestTimeout, map[string]any{"error": "This call did not come to its end."})
		return
	}
	call := r.Header.Get("webhook-id")
	if s.Automations == nil || call == "" || !signed(s.secretOf(callSecret(id)), call, r.Header.Get("webhook-timestamp"), body, r.Header.Get("webhook-signature"), time.Now()) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "The signature of this call is not right, or it is older than five minutes."})
		return
	}
	run, err := s.Automations.Called(r.Context(), id, automations.Call{Key: "call " + call, What: "Somebody outside has called and said:\n" + string(body)})
	if err != nil {
		noAutomation(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"run": run.ID, "state": run.State, "says": run.Says})
}

func signed(secret, id, at string, body []byte, signatures string, now time.Time) bool {
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, secretStart))
	seconds, wrong := strconv.ParseInt(at, 10, 64)
	if secret == "" || err != nil || wrong != nil || now.Sub(time.Unix(seconds, 0)).Abs() > callAge {
		return false
	}
	mac := hmac.New(sha256.New, key)
	fmt.Fprintf(mac, "%s.%s.%s", id, at, body)
	want := mac.Sum(nil)
	for _, one := range strings.Fields(signatures) {
		version, is, _ := strings.Cut(one, ",")
		if got, err := base64.StdEncoding.DecodeString(is); err == nil && version == "v1" && hmac.Equal(got, want) {
			return true
		}
	}
	return false
}

// ─── A2A ─────────────────────────────────────────────────────────

// An automation that is started by a call is an agent too for agents of others: they give it a task over A2A 1.0, and the
// task is a run. Its secret is the bearer token.

const a2aVersion = "1.0"

func (s *Server) opensA2A(w http.ResponseWriter, r *http.Request) (a automations.Automation, ok bool) {
	secret, given := s.secretOf(callSecret(r.PathValue("id"))), strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if s.Automations != nil && secret != "" && subtle.ConstantTimeCompare([]byte(secret), []byte(given)) == 1 {
		if a, ok = s.Automations.Calls(r.PathValue("id")); ok {
			return a, true
		}
	}
	w.Header().Set("WWW-Authenticate", "Bearer")
	http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
	return a, false
}

func (s *Server) a2aAddress(r *http.Request, id string) string {
	base := s.PublicURL
	if base == "" {
		base = "http://" + r.Host
	}
	return strings.TrimSuffix(base, "/") + "/a2a/automations/" + id
}

func (s *Server) automationCard(w http.ResponseWriter, r *http.Request) {
	a, ok := s.opensA2A(w, r)
	if !ok {
		return
	}
	about := "An automation of a software project. Give it what has happened. It looks into the project and says what it has found."
	writeJSON(w, http.StatusOK, map[string]any{
		"name": a.Name, "description": about, "version": "1", "capabilities": map[string]any{"streaming": false, "pushNotifications": false},
		"supportedInterfaces": []map[string]any{{"url": s.a2aAddress(r, a.ID), "protocolBinding": "JSONRPC", "protocolVersion": a2aVersion}},
		"defaultInputModes":   []string{"text/plain"}, "defaultOutputModes": []string{"text/plain"},
		"skills":               []map[string]any{{"id": "run", "name": a.Name, "description": about, "tags": []string{"project"}}},
		"securitySchemes":      map[string]any{"secret": map[string]any{"httpAuthSecurityScheme": map[string]any{"scheme": "Bearer"}}},
		"securityRequirements": []map[string]any{{"schemes": map[string]any{"secret": map[string]any{"list": []string{}}}}},
	})
}

type a2aError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// automationA2A answers the three calls that a task needs.
func (s *Server) automationA2A(w http.ResponseWriter, r *http.Request) {
	a, ok := s.opensA2A(w, r)
	if !ok {
		return
	}
	var q struct {
		ID     json.RawMessage
		Method string
		Params struct {
			ID      string
			Message struct {
				MessageID string
				ContextID string
				TaskID    string
				Parts     []struct {
					Text string
					Data json.RawMessage
				}
			}
			Configuration struct{ ReturnImmediately bool }
		}
	}
	says := func(result any, no *a2aError) {
		is := map[string]any{"jsonrpc": "2.0", "id": q.ID}
		if is["result"] = result; no != nil {
			delete(is, "result")
			is["error"] = no
		}
		writeJSON(w, http.StatusOK, is)
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, mostCall)).Decode(&q); err != nil {
		says(nil, &a2aError{-32700, "This is no JSON, or it has more than 64 KB."})
		return
	}
	if r.Header.Get("A2A-Version") != a2aVersion {
		says(nil, &a2aError{-32009, "Only A2A 1.0 is spoken here."})
		return
	}
	known := func(run automations.Run, err error) (map[string]any, *a2aError) {
		switch {
		case errors.Is(err, automations.ErrNone):
			return nil, &a2aError{-32001, "There is no such task."}
		case errors.As(err, new(automations.ErrNo)):
			return nil, &a2aError{-32004, err.Error()}
		case err != nil:
			return nil, &a2aError{-32603, "Agenity could not write or read it. Try again."}
		}
		return a2aTask(run), nil
	}
	switch q.Method {
	case "SendMessage":
		var words []string
		for _, p := range q.Params.Message.Parts {
			if is := cmp.Or(p.Text, string(p.Data)); is != "" {
				words = append(words, is)
			}
		}
		if q.Params.Message.MessageID == "" || len(words) == 0 {
			says(nil, &a2aError{-32602, "A message needs a messageId and words."})
			return
		}
		if q.Params.Message.TaskID != "" { // a run takes one task and ends
			_, err := s.Automations.RunOf(r.Context(), a.ID, q.Params.Message.TaskID)
			_, no := known(automations.Run{}, cmp.Or(err, error(automations.ErrNo{Words: "This task takes no second message. Send it without a taskId."})))
			says(nil, no)
			return
		}
		run, err := s.Automations.Called(r.Context(), a.ID, automations.Call{Key: "a2a " + q.Params.Message.MessageID, Talk: q.Params.Message.ContextID, What: "An agent outside has called and said:\n" + strings.Join(words, "\n")})
		if err == nil && !q.Params.Configuration.ReturnImmediately {
			run, err = s.overAtLast(r.Context(), a.ID, run)
		}
		task, no := known(run, err)
		says(map[string]any{"task": task}, no)
	case "GetTask":
		task, no := known(s.Automations.RunOf(r.Context(), a.ID, q.Params.ID))
		says(task, no)
	case "CancelTask":
		run, err := s.Automations.RunOf(r.Context(), a.ID, q.Params.ID)
		if err == nil && isOver(run) {
			says(nil, &a2aError{-32002, "This task is over already."})
			return
		}
		if err == nil {
			if err = s.Automations.Stop(r.Context(), a.ID, run.ID); err == nil {
				run, err = s.Automations.RunOf(r.Context(), a.ID, run.ID)
			}
		}
		task, no := known(run, err)
		says(task, no)
	default:
		says(nil, &a2aError{-32601, "This agent knows SendMessage, GetTask and CancelTask."})
	}
}

func isOver(r automations.Run) bool {
	return r.State == automations.Done || r.State == automations.Failed || r.State == automations.Stopped || r.State == automations.Dropped
}

// overAtLast waits until a run is over: whoever sends a message and says nothing else gets the answer and no number.
func (s *Server) overAtLast(ctx context.Context, automation string, run automations.Run) (automations.Run, error) {
	look := time.NewTicker(250 * time.Millisecond)
	defer look.Stop()
	for !isOver(run) {
		select {
		case <-ctx.Done():
			return run, ctx.Err()
		case <-look.C:
		}
		var err error
		if run, err = s.Automations.RunOf(ctx, automation, run.ID); err != nil {
			return run, err
		}
	}
	return run, nil
}

// a2aTask is a run as A2A has it.
func a2aTask(r automations.Run) map[string]any {
	state := map[automations.State]string{automations.Waits: "SUBMITTED", automations.Runs: "WORKING", automations.Said: "WORKING", automations.Done: "COMPLETED",
		automations.Failed: "FAILED", automations.Stopped: "CANCELED", automations.Dropped: "REJECTED"}[r.State]
	words := func(text string) []map[string]any { return []map[string]any{{"text": text}} }
	status := map[string]any{"state": "TASK_STATE_" + state}
	is := map[string]any{"id": r.ID, "contextId": cmp.Or(r.Talk, r.ID), "status": status}
	switch {
	case r.State == automations.Done && r.Result != nil:
		is["artifacts"] = []map[string]any{{"artifactId": "result", "name": string(r.Result.Kind), "parts": words(strings.TrimSpace(r.Result.Title + "\n\n" + r.Result.Text))}}
	case r.Says != "" && r.State != automations.Said:
		status["message"] = map[string]any{"messageId": r.ID + "-says", "role": "ROLE_AGENT", "parts": words(r.Says)}
	}
	return is
}
