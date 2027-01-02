package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/runtime/agentpatterns"
	"github.com/agenity-org/agenity/internal/runtime/knock"
)

// A2ADeliverer implements a2a.Deliverer by routing A2A SendMessage
// payloads into a target chepherd session's PTY (interactive mode).
//
// A2A spec binding for chepherd interactive mode:
//
//   - msg.ContextID = the chepherd session — either the long-form
//     session ID (e.g. "shepherd-1780057429428571338" as returned by
//     /api/v1/sessions) OR the short @-name ("shepherd"). Resolution
//     order is byID first, byName as fallback (cf.
//     Runtime.GetByContextID). REQUIRED — caller must provide one.
//     The "accepts either" shape was locked after PR #216's walk
//     surfaced the byName-only limitation as a -32603 error envelope.
//   - msg.TaskID = per-Message discrete unit of work. Optional; if
//     empty, server auto-generates a UUIDv7. Multiple in-flight tasks
//     CAN share a ContextID per A2A v1.0 spec.
//
// For each Deliver call:
//
//  1. Resolves the target session via Runtime.Get(msg.ContextID).
//  2. Extracts plain text from msg.Parts via a2a.ExtractText (errors
//     out on FilePart/DataPart until later sub-branches add support).
//  3. Writes the text into the session's PTY.
//  4. Writes the flavor-specific submit sequence
//     (agentcatalog.Agent.EffectiveSubmitSequence()) — defaults to CR
//     (0x0d) when the flavor doesn't override.
//  5. Returns an a2a.Task with state="working" so the A2A caller can
//     poll GetTask / SubscribeToTask for completion.
//
// For headless mode (no PTY, SessionRepository-mediated async)
// a sibling Deliverer (NOT this struct) is used; the chepherd-headless
// API constructs it from the same persistence.Store. See
// docs/V0.9.2-ARCHITECTURE.md §3 operation modes.
//
// Refs #208 #225 row A4 (persistence wiring).
type A2ADeliverer struct {
	rt        *Runtime
	broker    brokerPublisher            // #225 row A3 — set via SetBroker; nil disables publishing
	taskStore persistence.TaskRepository // #225 row A4 — set via SetTaskStore; nil disables persistence
	runnerSID string                     // #225 row A4 — chepherd-instance ID stamped on persisted Task rows
	onMessage func(ctx context.Context, from, to string) []string

	// #484 Wave A5 — pre-execution RBAC grant check. When non-nil,
	// every Deliver call invokes this before persisting/working;
	// allowed=false → Task is returned in TaskStateRejected with the
	// supplied reason + persisted + published (so SSE/webhook
	// consumers see the denial visibly). nil = no check (back-compat
	// for tests + intra-org deployments where every caller is
	// already trusted).
	grantCheck GrantCheckFn

	// #79 re-knock watchdog — observes whether a delivered task's
	// recipient actually called agenity.get_task. The MCP server
	// records each successfully-served get_task via MarkTaskFetched;
	// the watchdog (started per non-claude Deliver) re-injects the
	// knock if get_task is still unseen after the delay. fetched is
	// the shared set of taskIDs whose get_task has been served.
	// Guarded by fetchedMu. nil-safe: zero-value map is lazily
	// created on first use.
	fetchedMu sync.Mutex
	fetched   map[string]struct{}
}

// GrantCheckFn is the pre-execution RBAC seam injected via
// SetGrantCheck. Inputs: caller SID (typically the calling agent's
// session ID, derived from JWT sub claim or from the local-auth
// subject), target SID (the agent being called). Returns
// allowed=false + a human-readable reason to trigger a REJECTED
// Task. allowed=true skips REJECTED and lets Deliver proceed as
// normal.
type GrantCheckFn func(callerSID, targetSID string) (allowed bool, reason string)

// SetGrantCheck wires the pre-execution RBAC check (#484 Wave A5).
// nil clears any previously-set check. Same seam shape as
// runtimehttp.Server.GrantCheck — production cmd/run.go can wire
// both fields to the same PersistenceGrantCheck.
func (d *A2ADeliverer) SetGrantCheck(fn GrantCheckFn) { d.grantCheck = fn }

// NewA2ADeliverer wraps a Runtime as an a2a.Deliverer.
func NewA2ADeliverer(rt *Runtime) *A2ADeliverer {
	return &A2ADeliverer{rt: rt}
}

// SetTaskStore wires the TaskRepository so each Deliver call persists
// the issued Task row. nil disables persistence (back-compat for tests
// + pre-A4 deployments). runnerSID is stamped on every row so multi-
// runner queries can scope by origin.
//
// Refs #225 row A4.
func (d *A2ADeliverer) SetTaskStore(store persistence.TaskRepository, runnerSID string) {
	d.taskStore = store
	d.runnerSID = runnerSID
}

// OnMessage says what to call before a message is stored, with who wrote it and who gets
// it. It returns the IDs of the channels in whose Talk the message stands, nil when it
// cannot tell. It is not called for one that was written in a Talk.
func (d *A2ADeliverer) OnMessage(call func(ctx context.Context, from, to string) []string) {
	d.onMessage = call
}

// Deliver routes msg into the target session's PTY and returns the
// tracking Task.
func (d *A2ADeliverer) Deliver(ctx context.Context, msg a2a.Message) (*a2a.Task, error) {
	if msg.ContextID == "" {
		return nil, errors.New("A2ADeliverer: msg.ContextID required (chepherd session ID)")
	}
	// #484 Wave A5 — pre-execution RBAC check. Fires BEFORE session
	// lookup so we don't leak "session exists" info to a denied
	// caller. Caller SID comes from msg.Metadata when an A2A peer
	// included it; absent metadata is the intra-runner case where
	// no cross-agent grant is needed (and so a nil grantCheck or a
	// trivially-allowing one matches the right behavior).
	if d.grantCheck != nil {
		callerSID := callerSIDFromMessage(msg)
		if allowed, reason := d.grantCheck(callerSID, msg.ContextID); !allowed {
			rejected := d.rejectedTask(msg, reason)
			d.persistTask(ctx, msg, rejected, "message/send")
			if d.broker != nil {
				d.broker.Publish(rejected.ID, a2a.StreamEvent{
					Type: "done",
					Task: rejected,
				})
			}
			return rejected, nil
		}
	}
	if err := d.rt.marks(&msg); err != nil {
		return d.failedTask(msg, err.Error()), err
	}
	msg.For = d.rt.stillWait(msg.ContextID, msg.For)
	if msg.ContextID == Itself && d.rt.HasItself() {
		return d.toItself(ctx, msg)
	}
	if name := d.rt.willBegin(msg.ContextID, msg.From); name != "" && d.taskStore != nil {
		if text, err := a2a.ExtractText(msg); err == nil && text != "" {
			msg.ContextID = name // its session is another one by then
			task := d.workingTask(msg)
			msg.TaskID = task.ID
			d.persistTask(ctx, msg, task, "message/send") // before the row of the agent names it
			if d.rt.keepsForNew(name, msg.From, task.ID) {
				task.Status.Message = statusText(d.rt.waitsText(name))
				return task, nil
			}
		}
	}
	// Accept ContextID as EITHER the session ID OR the @-name (#217).
	// Runtime.GetByContextID tries r.info[ContextID] first (full ID),
	// then r.byName[ContextID] (short name). Pre-#217 this was a
	// byName-only Get which made /api/v1/sessions-returned IDs error
	// out with -32603 even though those IDs are the canonical chepherd
	// session handle.
	sess, info := d.rt.GetByContextID(msg.ContextID)
	if why := d.rt.leaves(info); info == nil || sess == nil || why != nil {
		why = cmp.Or(why, d.rt.WhyNot(msg.ContextID))
		failed := d.failedTask(msg, cmp.Or(why, errors.New("target session not found")).Error())
		d.persistTask(ctx, msg, failed, "message/send")
		if why != nil {
			return failed, why
		}
		return failed, fmt.Errorf("a2a.SendMessage: target session %q not found", msg.ContextID)
	}
	// Validate message has extractable text before persisting the task.
	if _, err := a2a.ExtractText(msg); err != nil {
		failed := d.failedTask(msg, err.Error())
		d.persistTask(ctx, msg, failed, "message/send")
		return failed, err
	}
	task := d.workingTask(msg)
	isThere := d.rt.comes(info.AgentID)
	defer isThere()
	// #225 row A4 — persist the Task row so GetTask/ListTasks see it.
	// The task row MUST be persisted before the knock marker reaches
	// the agent's PTY, otherwise agenity.get_task races with the
	// row write and returns -32001 not-found.
	d.persistTask(ctx, msg, task, "message/send")
	// The name can belong to the next lead by now. What was stored before that step it hears
	// of from TakeOver, and what was stored after it comes to it here. Or the agent runs in a
	// new program since. The message is noted for the one that gets it.
	if now, is := d.rt.GetByContextID(msg.ContextID); now != nil && is != nil {
		sess, info = now, is
	}
	if why := d.rt.leaves(info); why != nil {
		msg.TaskID = task.ID
		failed := d.failedTask(msg, why.Error())
		d.persistTask(ctx, msg, failed, "message/send")
		return failed, why
	}
	if msg.From != "" && msg.From != "daemon" {
		d.rt.getsMessage(info.ID, msg.From, task.ID)
	}

	if text, _ := a2a.ExtractText(msg); text != "" { // it gets all of it, when Agenity talks with it (docs/adr/0041)
		over, err := d.rt.says(info.ID, task.ID, msg, text)
		if err != nil {
			msg.TaskID = task.ID
			failed := d.failedTask(msg, err.Error())
			d.persistTask(ctx, msg, failed, "message/send")
			return failed, err
		}
		if over {
			return task, nil
		}
	}
	isThere() // the knock tells it only which one that is

	// #615 knock pattern — write the [agenity-knock] marker line then
	// the agent's submit sequence so claude-code processes the marker as
	// a user message. The marker text carries taskID + from so the agent
	// calls agenity.get_task(taskID) to fetch the full message body.
	//
	// The "no submit sequence" note in knock.go was aspirational for a
	// future output-injection path (runner R4 PTY ownership). In the
	// current PTY stdin path both the daemon and the runner write to
	// stdin — the submit sequence is required or the marker sits idle
	// in claude-code's input box forever.
	//
	// from= falls back to "daemon" when the caller identity is unknown.
	from := msg.From
	if from == "" {
		from = "daemon"
	}
	if from != "daemon" {
		if why := d.rt.holdsBack(task.ID); why != "" {
			task.Status.Message = statusText(restsText + why + ".")
			return task, nil
		}
	}
	// Tell comes with the message and not before: a supervising agent that came
	// back begins its rounds then, and they may not type into an open question.
	send := func() error {
		sess.Tell()
		if err := d.injectKnock(sess, info.AgentSlug, task.ID, from, msg.For...); err != nil {
			return err
		}
		d.rt.waitsNoMore(info.AgentID, task.ID)
		// #79 — re-knock watchdog for non-claude CLIs. opencode/gemini-cli/
		// qwen-code intermittently swallow a knock without calling get_task:
		// observed live 2026-06-21 (opencode on a small free model) — 5 knocks delivered, only
		// the first produced a get_task → the model emitted a malformed
		// tool-call (invalid_request_error, NOT retried by opencode's AI SDK
		// since 400s are non-retryable) OR stacked the markers in the TUI input
		// box mid-turn and stalled, leaving the task in "working" forever. A
		// daemon-side re-knock recovers it: if get_task is still unseen after
		// the delay AND the task is still "working", re-inject the marker once
		// (bounded by CHEPHERD_REKNOCK_MAX). claude-code follows the bare marker
		// reliably (it has the briefing pattern-detector), so it's excluded.
		if info.AgentSlug != "" && !register.IsClaude(info.AgentSlug) {
			go d.reKnockWatch(sess, info.AgentSlug, task.ID, from, info.ClaudeAccount, msg.For...)
		}
		return nil
	}
	waits, err := d.rt.afterStart(sess, task.ID, send, func() { d.neverSent(msg, task.ID) })
	if err != nil {
		msg.TaskID = task.ID // else there are two of this message, and one stays at work for ever
		failed := d.failedTask(msg, err.Error())
		d.persistTask(ctx, msg, failed, "message/send")
		return failed, err
	}
	if waits { // only the sender hears it: by the time somebody reads the stored task it may be typed
		task.Status.Message = statusText(waitsText)
	}
	return task, nil
}

// waitsText is what the sender of a message hears that is not typed yet.
const waitsText = "The message is accepted and waits: the agent is starting, a question is open in its terminal, or somebody is typing there. It gets the message by itself as soon as that is over. Do not send it again."

// restsText is what they hear when the agent cannot go on for want of money (used_up.go). The reason follows.
const restsText = "The message is accepted and waits: the agent gets no answer of its model now. It gets the message by itself as soon as that is over. Do not send it again. The reason: "

func statusText(text string) *a2a.Message {
	return &a2a.Message{Role: "agent", Kind: "message", Parts: []a2a.Part{{Kind: "text", Text: text}}}
}

// neverSent stores that a message did not get to its agent, which ended while it started.
// Deliver had returned by then, and has told nobody.
func (d *A2ADeliverer) neverSent(msg a2a.Message, taskID string) {
	if d.taskStore == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const why = "the agent has ended before it took messages"
	_, _, err := a2a.EndTask(ctx, d.taskStore, taskID, a2a.TaskStateFailed, why, func(rec *persistence.Task) {
		msg.TaskID = taskID
		rec.OutputBlob, _ = json.Marshal(d.failedTask(msg, why))
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[a2a] that the message %s was not sent could not be stored: %v\n", taskID, err)
	}
}

// injectKnock writes the knock marker + submit sequence into the
// recipient session's PTY. Factored out of Deliver so the #79 re-knock
// watchdog can replay the exact same injection. Non-claude flavors get
// the inline ACTION-REQUIRED directive appended (they don't reliably act
// on the bare marker); claude-code gets the bare marker (its briefing
// pattern-detector handles it).
func (d *A2ADeliverer) injectKnock(sess interface{ Inject([]byte) (int, error) }, agentSlug, taskID, from string, waits ...a2a.Waiter) error {
	marker := knock.FormatKnockFor(agentSlug, taskID, from)
	// Strip the trailing \n from the Marker wire format before PTY
	// injection. The \n is correct for log/pipe contexts but toxic for
	// TUI PTY injection: it triggers claude-code's multi-line textarea
	// mode, after which \r no longer submits (it inserts a newline
	// instead). In PTY mode the submit sequence (\r) handles the
	// line-end; no preceding \n is needed.
	markerForPTY := strings.TrimRight(marker, "\n")
	// Non-claude CLIs (gemini-cli/qwen-code/opencode) don't reliably act on the
	// bare marker from the briefing alone — gemini-2.5-flash sees the marker and
	// explores/reasons with its builtins instead of calling the MCP get_task.
	// Append an explicit, inline directive so the model calls get_task FIRST.
	// claude-code keeps the exact bare marker (it follows the briefing already).
	if agentSlug != "" && !register.IsClaude(agentSlug) && from == "daemon" { // nobody has that name
		answer := "Nobody waits for an answer."
		if len(waits) > 0 {
			answer = d.rt.WhoWaits(waits) + " " + TellThem
		}
		markerForPTY += fmt.Sprintf(" — ACTION REQUIRED: immediately call the agenity.get_task tool with taskID \"%s\" to read what Agenity tells you, then do what it says. Do this now as your first tool call; do not read files, list directories, or plan first. %s", taskID, answer)
	} else if agentSlug != "" && !register.IsClaude(agentSlug) && from == Itself { // it says in the message when it waits for an answer
		markerForPTY += fmt.Sprintf(" — ACTION REQUIRED: immediately call the agenity.get_task tool with taskID \"%s\" to read what Agenity tells you, then do what it says. Do this now as your first tool call; do not read files, list directories, or plan first. Answer it only when the message asks you to.", taskID)
	} else if agentSlug != "" && !register.IsClaude(agentSlug) {
		markerForPTY += fmt.Sprintf(" — ACTION REQUIRED: immediately call the agenity.get_task tool with taskID \"%s\" to read this message, then reply by calling agenity.send_to_session to \"%s\". Do this now as your first tool call; do not read files, list directories, or plan first.", taskID, from)
	}
	if _, err := sess.Inject([]byte(markerForPTY)); err != nil {
		return fmt.Errorf("PTY knock write: %w", err)
	}
	// Give the TUI 120ms to render the marker into the input box before
	// sending the submit sequence. Without this gap, the TUI may process
	// the marker+CR as a single burst and enter multi-line mode instead
	// of submitting. Pattern mirrors PokePrompt's established 120ms gap.
	time.Sleep(120 * time.Millisecond)
	// Submit sequence — CR for claude-code; Inject (not Write) so
	// lastOperatorWrite is not bumped (this is a system injection).
	submitSeq := d.submitSequenceFor(agentSlug)
	if _, err := sess.Inject(submitSeq); err != nil {
		return fmt.Errorf("PTY knock submit: %w", err)
	}
	return nil
}

// taskCompleter returns the callback pumpPTYToBroker invokes once
// per task when the silence window elapses (response complete). The
// callback reads the Task row, appends a Message{role:"agent"} with
// the agent's accumulated response, flips State to completed, and
// Save()s. nil when taskStore is unset (tests).
//
// #379 P0 receive-loop fix.
// callerSIDFromMessage extracts the caller's SID from the A2A
// Message envelope. v0.9.4 keeps the chepherd Message struct
// metadata-free; cross-org callers will surface their identity via
// the §15.2 JWT sub claim threaded through the JSON-RPC HTTP layer
// in a follow-up Wave. Today this returns the empty string so the
// grantCheck closure sees a consistent "intra-runner" signal.
func callerSIDFromMessage(_ a2a.Message) string { return "" }

// makeDecideStateFn returns the per-slug decideState closure
// pumpPTYToBrokerWithState uses to translate response bytes into the
// post-silence Task state. Same agentpatterns lookup as the
// completer (symmetric) so the SSE event's state field matches the
// persisted record. AUTH_REQUIRED wins over INPUT_REQUIRED when
// both fire — the user has to satisfy auth before clarifying
// questions become answerable.
func makeDecideStateFn(agentSlug string) decideStateFn {
	flavor := agentpatterns.ByAgentSlug(register.Adapter(agentSlug))
	return func(buf []byte) a2a.TaskState {
		if flavor.IsAuthRequired(buf).Match {
			return a2a.TaskStateAuthRequired
		}
		if flavor.IsInputRequired(buf).Match {
			return a2a.TaskStateInputRequired
		}
		return a2a.TaskStateCompleted
	}
}

func (d *A2ADeliverer) taskCompleter(agentSlug string) func(taskID, response string) {
	if d.taskStore == nil {
		return nil
	}
	flavor := agentpatterns.ByAgentSlug(register.Adapter(agentSlug))
	return func(taskID, response string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		rec, err := d.taskStore.Get(ctx, taskID)
		if err != nil || rec == nil {
			return // not persisted (shouldn't happen — Deliver persists first)
		}
		// Terminal states already final — don't re-write.
		if a2a.IsTerminal(a2a.TaskState(rec.State)) {
			return
		}
		agentMsg := a2a.Message{
			Role: "agent",
			Kind: "message",
			Parts: []a2a.Part{
				{Kind: "text", Text: stripANSI(response)},
			},
		}
		// OutputBlob shape per a2a.decodeTask: {artifacts, history,
		// statusDetails}. Preserve any prior history + details that
		// were written.
		var out struct {
			Artifacts     []a2a.Artifact         `json:"artifacts,omitempty"`
			History       []a2a.Message          `json:"history,omitempty"`
			StatusDetails *a2a.TaskStatusDetails `json:"statusDetails,omitempty"`
		}
		if len(rec.OutputBlob) > 0 {
			_ = json.Unmarshal(rec.OutputBlob, &out)
		}
		out.History = append(out.History, agentMsg)
		// #484 Wave A5 + #503 Wave H5 — decide the post-silence
		// state via the per-flavor pattern-match library. Order:
		// AUTH_REQUIRED > INPUT_REQUIRED > COMPLETED. AUTH wins
		// over INPUT when both fire because an OAuth challenge is
		// the stronger signal — the user needs to satisfy the auth
		// before clarifying questions become answerable.
		nextState := a2a.TaskStateCompleted
		responseBytes := []byte(response)
		if flavor.IsAuthRequired(responseBytes).Match {
			nextState = a2a.TaskStateAuthRequired
			// #503 Wave H5 — surface AUTH_REQUIRED details via
			// the OutputBlob so SSE/push/poll consumers can render
			// the operator prompt without re-parsing agent bytes.
			if ch := flavor.ExtractAuthChallenge(responseBytes); ch != nil {
				out.StatusDetails = &a2a.TaskStatusDetails{
					AuthProvider: ch.Provider,
					AuthMessage:  ch.Message,
					AuthURL:      ch.URL,
				}
			}
		} else if flavor.IsInputRequired(responseBytes).Match {
			nextState = a2a.TaskStateInputRequired
		}
		blob, _ := json.Marshal(out)
		rec.OutputBlob = blob
		if err := a2a.TransitionTask(rec, nextState, "silence-finalize via "+agentSlug); err != nil {
			// Illegal transition — log via UpdatedAt+state-unchanged.
			// Falls back to whatever state was already persisted.
			return
		}
		_ = d.taskStore.Save(ctx, rec)
	}
}

// persistTask serialises Message + Task and writes to TaskRepository.
// Error is swallowed: the Task return path is already committed to
// the caller; failure to persist is a downstream observability gap,
// not a delivery failure.
//
// Refs #225 row A4.
func (d *A2ADeliverer) persistTask(ctx context.Context, msg a2a.Message, task *a2a.Task, method string) {
	if d.taskStore == nil {
		return
	}
	ctx = context.WithoutCancel(ctx) // who has sent it may be gone by now, and the agent gets it all the same
	saved := a2a.SavedMessage{Message: msg, Talk: msg.Talk, Person: msg.Person, Private: msg.Private, Place: msg.Place, For: msg.For}
	if d.onMessage != nil && msg.Talk == "" {
		saved.Channels = d.onMessage(ctx, msg.From, msg.ContextID)
	}
	inputBlob, _ := json.Marshal(saved)
	outputBlob, _ := json.Marshal(task)
	now := time.Now().UTC()
	rec := &persistence.Task{
		ID:         task.ID,
		RunnerSID:  d.runnerSID,
		State:      string(task.Status.State),
		Method:     method,
		InputBlob:  inputBlob,
		OutputBlob: outputBlob,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	_ = d.taskStore.Save(ctx, rec)
}

// Talked are the newest messages to and from agents, the oldest first; see WorkHooks.
func (d *A2ADeliverer) Talked() (all []SentMessage) {
	if d.taskStore == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := d.taskStore.List(ctx, persistence.TaskListOpts{RunnerSID: d.runnerSID, Newest: true, Limit: mostRead})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[a2a] the messages of the agents cannot be read: %v\n", err)
	}
	for _, row := range slices.Backward(rows) {
		if one, err := d.sent(row); err == nil {
			all = append(all, one)
		}
	}
	return all
}

// Message is the one with this ID; see WorkHooks.
func (d *A2ADeliverer) Message(id string) (SentMessage, error) {
	if d.taskStore == nil {
		return SentMessage{}, errors.New("no message is kept")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	row, err := d.taskStore.Get(ctx, id)
	if err != nil {
		return SentMessage{}, err
	}
	return d.sent(row)
}

func (d *A2ADeliverer) sent(row *persistence.Task) (SentMessage, error) {
	var msg a2a.SavedMessage
	if err := json.Unmarshal(row.InputBlob, &msg); err != nil {
		return SentMessage{}, err
	}
	text, _ := a2a.ExtractText(msg.Message)
	one := SentMessage{ID: row.ID, From: cmp.Or(msg.From, "daemon"), To: msg.ContextID, Text: text, At: row.CreatedAt, Talk: msg.Talk, Private: msg.Private,
		Failed: row.State == string(a2a.TaskStateFailed) || row.State == string(a2a.TaskStateRejected)}
	if IsPerson(msg.From) {
		one.Person = d.rt.WhoIsPerson(msg.Person, row.CreatedAt)
	}
	return one, nil
}

// TellToGoOn gives an agent a message of Agenity itself; see WorkHooks. It stands in no Talk, as
// if it carried a line that is there already: the person reads one line of their own, and never this one.
func (d *A2ADeliverer) TellToGoOn(name, text string) error { return d.TellWaiting(name, text, nil) }

// TellWaiting is TellToGoOn with something for which these people wait: what the agent says to it goes to them, as the answer to their message.
func (d *A2ADeliverer) TellWaiting(name, text string, waits []a2a.Waiter) error {
	_, err := d.Deliver(context.Background(), a2a.Message{Role: "user", Kind: "message", ContextID: name, Talk: a2a.AgentAlone, For: waits, Parts: []a2a.Part{{Kind: "text", Text: text}}})
	return err
}

// TellOnce is TellToGoOn with a message that has an ID already: a program that Agenity speaks with takes it once into one conversation.
func (d *A2ADeliverer) TellOnce(name, id, text string) error {
	_, err := d.Deliver(context.Background(), a2a.Message{Role: "user", Kind: "message", ContextID: name, TaskID: id, Talk: a2a.AgentAlone, Parts: []a2a.Part{{Kind: "text", Text: text}}})
	return err
}

// SentSince finds what an agent got since a time, the oldest first; see Runtime.OnSent.
func (d *A2ADeliverer) SentSince(name string, since time.Time) (all []SentMessage) {
	if d.taskStore == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := d.taskStore.List(ctx, persistence.TaskListOpts{RunnerSID: d.runnerSID, Newest: true, Limit: 200})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[a2a] the messages for %s cannot be read: %v\n", name, err)
	}
	for _, row := range rows {
		var msg a2a.Message
		if row.CreatedAt.Before(since) || row.State == string(a2a.TaskStateFailed) || row.State == string(a2a.TaskStateRejected) ||
			json.Unmarshal(row.InputBlob, &msg) != nil || msg.ContextID != name {
			continue
		}
		all = append(all, SentMessage{ID: row.ID, From: cmp.Or(msg.From, "daemon")})
	}
	slices.Reverse(all)
	return all
}

// SendMissed gives an agent what the person wrote to it since a time and it never got, the
// oldest first; see Runtime.OnStartedAgain. Each stays the message that it was, so it stands
// in the chat once, and one that was sent is not sent again.
func (d *A2ADeliverer) SendMissed(name string, since time.Time) {
	if d.taskStore == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := d.taskStore.List(ctx, persistence.TaskListOpts{RunnerSID: d.runnerSID, State: string(a2a.TaskStateFailed), Newest: true, Limit: 200})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[a2a] what %s has missed cannot be read: %v\n", name, err)
	}
	for _, row := range slices.Backward(rows) {
		var saved a2a.SavedMessage
		var was a2a.Task
		if row.CreatedAt.Before(since) || json.Unmarshal(row.InputBlob, &saved) != nil || saved.ContextID != name || !IsPerson(saved.From) ||
			json.Unmarshal(row.OutputBlob, &was) != nil || was.Status.State != a2a.TaskStateFailed { // else it got there, and the work on it failed
			continue
		}
		msg := saved.Message
		msg.TaskID, msg.Talk, msg.Person, msg.Private = row.ID, saved.Talk, d.rt.WhoIsPerson(saved.Person, row.CreatedAt), saved.Private
		if _, err := d.Deliver(ctx, msg); err != nil {
			fmt.Fprintf(os.Stderr, "[a2a] %s has missed a message again: %v\n", name, err)
			return
		}
	}
}

// Again brings a message to its agent that has its row already.
func (d *A2ADeliverer) Again(message string) error {
	if d.taskStore == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	row, err := d.taskStore.Get(ctx, message)
	if err != nil || row == nil {
		return fmt.Errorf("the message %s is not there: %w", message, err)
	}
	var saved a2a.SavedMessage
	if err := json.Unmarshal(row.InputBlob, &saved); err != nil {
		return err
	}
	msg := saved.Message
	msg.TaskID, msg.Talk, msg.Person, msg.Private = row.ID, saved.Talk, d.rt.WhoIsPerson(saved.Person, row.CreatedAt), saved.Private
	msg.For = saved.For
	_, err = d.Deliver(ctx, msg)
	return err
}

// submitSequenceFor returns the flavor's submit byte sequence; falls
// back to the default CR when the catalog lookup fails (e.g. an agent
// slug introduced after the catalog was loaded).
func (d *A2ADeliverer) submitSequenceFor(slug string) []byte {
	agent, err := agentcatalog.Lookup(slug)
	if err != nil {
		return []byte{0x0d}
	}
	return agent.EffectiveSubmitSequence()
}

// taskIDOrGenerate returns the caller-provided TaskID, or a fresh
// UUIDv7 when missing. UUIDv7 is time-ordered which helps downstream
// sorting + cursor pagination in TaskRepository (later sub-branch).
func taskIDOrGenerate(taskID string) string {
	if taskID != "" {
		return taskID
	}
	id, err := uuid.NewV7()
	if err != nil {
		// uuid.NewV7 only fails when crypto/rand is broken; fall back
		// to V4 which uses the same RNG and is also UUID-format-valid.
		id = uuid.New()
	}
	return id.String()
}

func (d *A2ADeliverer) workingTask(msg a2a.Message) *a2a.Task {
	return &a2a.Task{
		ID:        taskIDOrGenerate(msg.TaskID),
		ContextID: msg.ContextID,
		Kind:      "task",
		Status: a2a.TaskStatus{
			State: a2a.TaskStateWorking,
		},
	}
}

func (d *A2ADeliverer) failedTask(msg a2a.Message, reason string) *a2a.Task {
	return &a2a.Task{
		ID:        taskIDOrGenerate(msg.TaskID),
		ContextID: msg.ContextID,
		Kind:      "task",
		Status: a2a.TaskStatus{
			State:   a2a.TaskStateFailed,
			Message: statusText(reason),
		},
	}
}

// rejectedTask constructs a Task in TaskStateRejected — the
// pre-execution RBAC-denial state per #484 Wave A5. Distinct from
// failedTask in that REJECTED is a denial BEFORE any agent
// execution started; FAILED is for runtime errors mid-execution.
// SSE / webhook consumers use the difference to surface
// "rejected by policy" vs "agent crashed" appropriately.
func (d *A2ADeliverer) rejectedTask(msg a2a.Message, reason string) *a2a.Task {
	return &a2a.Task{
		ID:        taskIDOrGenerate(msg.TaskID),
		ContextID: msg.ContextID,
		Kind:      "task",
		Status: a2a.TaskStatus{
			State:   a2a.TaskStateRejected,
			Message: statusText(reason),
		},
	}
}

var _ a2a.Deliverer = (*A2ADeliverer)(nil)
