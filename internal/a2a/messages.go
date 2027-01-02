package a2a

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Message is the A2A v1.0 Message envelope. Carries a role + parts
// array + identity metadata. SendMessage's handler decodes a Message,
// extracts the textual body from TextPart entries, looks up the
// target session by TaskID, and delivers via the bound Deliverer.
//
// v0.9.2 scaffold supports TextPart only; FilePart and DataPart return
// -32602 invalid params from the handler until later sub-branches
// implement file-upload + structured-data binding.
//
// Refs #208 + docs/V0.9.2-ARCHITECTURE.md §3 operation modes (PTY
// for interactive; SessionRepository-mediated for headless).
type Message struct {
	// Role distinguishes user-originated (operator or external A2A
	// caller) vs agent-emitted messages. v0.9.2 scaffold uses "user"
	// for inbound SendMessage; "agent" for the response Message
	// carried back in the Task's output artifact.
	Role string `json:"role"`

	// Parts carries the payload. Each Part has a Kind ("text" /
	// "file" / "data") + a kind-specific payload field.
	Parts []Part `json:"parts"`

	// MessageID is the caller-assigned id of this Message (UUID
	// recommended). Used for idempotency / retry detection.
	MessageID string `json:"messageId,omitempty"`

	// TaskID identifies the discrete unit of work within this
	// Message's ContextID-scoped conversation. Optional; if missing,
	// the SendMessage handler auto-generates a UUIDv7 server-side and
	// returns it in SendMessageResult.Task.ID.
	//
	// A single ContextID may host MANY tasks concurrently (per A2A v1.0
	// spec) — taskId is the per-request handle for poll/subscribe/cancel.
	TaskID string `json:"taskId,omitempty"`

	// ContextID is the long-running conversation grouping. REQUIRED
	// for SendMessage in v0.9.2 interactive mode — resolves to the
	// target chepherd session ID (the PTY-backed conversation handle).
	// Headless mode (later sub-branch) accepts taskId-only and
	// treats contextId as optional grouping.
	ContextID string `json:"contextId,omitempty"`

	// Kind discriminates Message from other Result types in JSON-RPC
	// envelopes. Always "message" for spec compliance.
	Kind string `json:"kind,omitempty"`

	// From is the sender's chepherd @-name (short session name). Set by
	// the MCP shim (send_to_session) from the caller of the tool so the
	// Deliverer can stamp the knock marker with the correct "from=<name>"
	// field. Not part of the A2A v1.0 wire spec — chepherd-internal
	// extension namespaced as chepherd_from. Persisted in InputBlob so
	// the Team Transcript can attribute messages to the real sender
	// instead of falling back to A2A role ("user"). External A2A peers
	// MUST ignore unknown fields per spec.
	// (#615 knock pattern; transcript attribution 2026-06-02)
	From string `json:"chepherd_from,omitempty"`

	// Talk is the ID of the message in the Talk of a team that this delivers to one of its
	// recipients. Only Agenity sets it: it is never read from a request.
	Talk string `json:"-"`

	// Person is the ID of the person who wrote it, "" for the first one and where no person did. As with
	// Talk, no request can say it.
	Person string `json:"-"`

	// Private says who else reads it (docs/adr/0029, 6d). As with Talk, no request can say it.
	Private string `json:"-"`

	// Place is what the person had in front of them on the page, as one line of JSON. Only a message to Agenity
	// itself has it, and the daemon writes it.
	Place string `json:"-"`

	// For are the people who wait for what comes of a message that Agenity itself writes: what the agent says to it is
	// their answer. As with Talk, no request can say it.
	For []Waiter `json:"-"`
}

// Waiter is a person who waits for what an agent does now.
type Waiter struct {
	Talk   string    `json:"talk,omitempty"`   // the message in the chat with which they have asked for it
	Person string    `json:"person,omitempty"` // by their ID, "" for the first one
	At     time.Time `json:"at,omitzero"`      // when that was written down: who it is can depend on it
}

// AgentAlone is the Talk of what Agenity itself tells one agent: to go on after a restart, how its round has ended. It stands in no
// Talk, and no person reads it, on no way: it can quote what somebody has told that agent alone. It is the word that the versions
// before have stored.
const AgentAlone = "goes-on"

// ForEverybody is the Private of a message that all who are here read. With every other one, also with "" of an earlier version, it
// can be something between a person and the agent.
const ForEverybody = "no"

// AnAnswer is the Private of an answer to what somebody was asked alone: nobody else reads a word of it.
const AnAnswer = "answer"

const onlyFor = "only:"

// OnlyFor is the Private of what these persons read and nobody else, by their IDs, "" for the first one.
func OnlyFor(persons []string) string {
	if len(persons) == 0 {
		return onlyFor + "-" // the ID of nobody
	}
	return onlyFor + strings.Join(persons, ",")
}

// WhoReads are the persons of such a mark. only is false for every other one.
func WhoReads(private string) (persons []string, only bool) {
	of, only := strings.CutPrefix(private, onlyFor)
	if !only {
		return nil, false
	}
	return strings.Split(of, ","), true
}

// SavedMessage is how a Message stands in the row of its task: with what Agenity itself
// says about it, and no caller can.
type SavedMessage struct {
	Message
	// Talk is Message.Talk. Such a task is a delivery, and no message of its own.
	Talk string `json:"chepherd_talk,omitempty"`
	// Person is Message.Person.
	Person string `json:"agenity_person,omitempty"`
	// Private is Message.Private. It is "" in a row of an earlier version.
	Private string `json:"agenity_private,omitempty"`
	// Place is Message.Place.
	Place string `json:"agenity_place,omitempty"`
	// For is Message.For.
	For []Waiter `json:"agenity_for,omitempty"`
	// Channels are the IDs of the ones in whose Talk the message stands. It is nil in a row
	// that does not say so: one of a version before, or a task that came another way.
	Channels []string `json:"chepherd_channels"`
}

// Part is one entry in Message.Parts. Discriminated by Kind.
//
// TextPart: { kind: "text", text: "..." }
// FilePart: { kind: "file", file: { name, mimeType, bytes | uri } }
// DataPart: { kind: "data", data: {...} }
type Part struct {
	Kind string          `json:"kind"`
	Text string          `json:"text,omitempty"`
	File *FilePayload    `json:"file,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

// FilePayload is the A2A FilePart payload. v0.9.2 scaffold doesn't
// process FileParts; later sub-branches decode bytes/URI.
type FilePayload struct {
	Name     string `json:"name,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	Bytes    string `json:"bytes,omitempty"` // base64
	URI      string `json:"uri,omitempty"`
}

// SendMessageParams wraps the inbound Message per A2A JSON-RPC convention.
type SendMessageParams struct {
	Message Message `json:"message"`
}

// SendMessageResult is the A2A SendMessage response. The Task object
// tracks the message's lifecycle (Submitted → Working → ...).
type SendMessageResult struct {
	Task *Task `json:"task,omitempty"`
}

// Task tracks the lifecycle of an A2A message delivery + response. A
// freshly-delivered SendMessage returns a Task in state "working";
// callers poll GetTask or subscribe via SendStreamingMessage for
// the state transition to "completed" / "failed" / "input-required".
type Task struct {
	ID        string     `json:"id"`
	ContextID string     `json:"contextId,omitempty"`
	Status    TaskStatus `json:"status"`
	History   []Message  `json:"history,omitempty"`
	Artifacts []Artifact `json:"artifacts,omitempty"`
	Kind      string     `json:"kind,omitempty"`
}

// TaskStatus is the current state + optional latest-Message snapshot.
type TaskStatus struct {
	State   TaskState `json:"state"`
	Message *Message  `json:"message,omitempty"`
	// Details carries state-specific context. v0.9.4 §15.3 (#503
	// Wave H5) populates AuthProvider+AuthMessage (+optional AuthURL)
	// when State == auth-required so SSE/push/poll consumers can
	// surface a useful operator-facing prompt without re-parsing
	// agent bytes.
	Details *TaskStatusDetails `json:"details,omitempty"`
}

// TaskStatusDetails carries state-specific structured context. Today
// it only describes the AUTH_REQUIRED chain (#503 Wave H5 / §15.3);
// future states can add fields under their own zero-value defaults.
//
// §15.3 contract surface (decided during H5 escalation 2026-05-31 vs
// the original spec's "MCP server returns OAuth challenge URL" framing):
//
//   - AuthProvider (REQUIRED when AUTH_REQUIRED): human-readable name
//     of the auth scope. For connectors that the maker of the program runs this is the
//     MCP server name (e.g. "claude.ai Files"); for third-party
//     OAuth-emitting tools it's the tool/service name.
//
//   - AuthMessage (REQUIRED when AUTH_REQUIRED): operator-facing
//     instruction. Empirically captured for claude.ai connectors as
//     "Ask the user to run /mcp and select \"<server>\" to authenticate."
//
//   - AuthURL (OPTIONAL): direct OAuth start URL when the MCP server
//     emits one (Sentry-style, GitHub-OAuth-style). EMPTY for
//     connectors of the maker that route through claude.ai's
//     own /mcp UI — that's a structural ceiling, not a code gap.
type TaskStatusDetails struct {
	AuthProvider string `json:"authProvider,omitempty"`
	AuthMessage  string `json:"authMessage,omitempty"`
	AuthURL      string `json:"authUrl,omitempty"`
}

// TaskState enumerates the A2A v1.0 task lifecycle states.
type TaskState string

const (
	TaskStateSubmitted     TaskState = "TASK_STATE_SUBMITTED"
	TaskStateWorking       TaskState = "TASK_STATE_WORKING"
	TaskStateInputRequired TaskState = "TASK_STATE_INPUT_REQUIRED"
	// #484 Wave A5 — agent emitted an OAuth challenge URL (e.g. a
	// tool needs GitHub API access and returned 401 with oauth_url).
	// Caller resolves the challenge via the §15.3 chain and resubmits
	// to transition the task back to WORKING.
	TaskStateAuthRequired TaskState = "TASK_STATE_AUTH_REQUIRED"
	TaskStateCompleted    TaskState = "TASK_STATE_COMPLETED"
	TaskStateFailed       TaskState = "TASK_STATE_FAILED"
	TaskStateCanceled     TaskState = "TASK_STATE_CANCELED"
	// #484 Wave A5 — pre-execution RBAC denial. Returned by the
	// Deliverer when a peering grant check rejects the inbound A2A
	// call before any agent execution starts. Lets SSE / webhook
	// consumers distinguish denied-before-run from failed-mid-run.
	TaskStateRejected TaskState = "TASK_STATE_REJECTED"
)

// Artifact is the agent's emitted output. v0.9.2 scaffold returns
// artifacts as text parts; later sub-branches carry file + data
// artifacts per spec.
type Artifact struct {
	ArtifactID string `json:"artifactId"`
	Name       string `json:"name,omitempty"`
	Parts      []Part `json:"parts"`
}

// Deliverer is the abstraction backing the A2A SendMessage handler.
// Implementations look up the target session and deliver the Message
// body via the appropriate transport:
//
//   - interactive mode (Runtime.A2ADeliverer): PTY write via
//     session.Write
//   - headless mode: SessionRepository-mediated async record
//     of the inbound message + task lifecycle
//
// Returns the Task that tracks the delivered message's lifecycle.
type Deliverer interface {
	Deliver(ctx context.Context, msg Message) (*Task, error)
}

// ExtractText concatenates every TextPart's Text in Message.Parts.
// Helper used by Deliverers that need a plain-text body (e.g. the
// PTY-bound interactive Deliverer). Returns the empty string + nil
// when Parts is empty.
func ExtractText(msg Message) (string, error) {
	var out string
	for i, p := range msg.Parts {
		switch p.Kind {
		case "text":
			out += p.Text
		case "file", "data":
			return "", errors.New("a2a.ExtractText: part " +
				partIndex(i) + " has unsupported Kind " + p.Kind +
				" (v0.9.2 scaffold supports TextPart only)")
		default:
			return "", errors.New("a2a.ExtractText: part " +
				partIndex(i) + " has unknown Kind " + p.Kind)
		}
	}
	return out, nil
}

func partIndex(i int) string {
	const digits = "0123456789"
	if i == 0 {
		return "0"
	}
	out := ""
	for i > 0 {
		out = string(digits[i%10]) + out
		i /= 10
	}
	return out
}
