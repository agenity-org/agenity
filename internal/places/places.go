// Package places starts programs somewhere else: agents, and what else Agenity needs a computer
// for, such as a program that listens and speaks. Each place is an adapter behind one interface.
// How an agent then talks with its Agenity is no matter of the place: see internal/line.
package places

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"time"
)

// Level is how much of what runs in a place its owner can see.
type Level string

const (
	// Standard: the owner of the computer can read what runs there.
	Standard Level = "standard"
	// Sealed: on computers that were checked, and the owner has no way in.
	Sealed Level = "sealed"
	// EncryptedMemory: the processor keeps the memory from the owner too.
	EncryptedMemory Level = "encrypted-memory"
)

var levels = []Level{Standard, Sealed, EncryptedMemory}

// Covers says whether l keeps at least as much from the owner as need.
func (l Level) Covers(need Level) bool {
	has, wants := slices.Index(levels, l), slices.Index(levels, need.or())
	return wants >= 0 && has >= wants
}

func (l Level) or() Level {
	if l == "" {
		return Standard
	}
	return l
}

// Order is a program that somebody wants to run.
type Order struct {
	// ID names the order. The same ID twice is one program.
	ID string `json:"id"`
	// Name is what people call it.
	Name string `json:"name,omitempty"`
	// Image is empty for an agent: the place knows the image of agents.
	Image     string `json:"image,omitempty"`
	Processor string `json:"processor,omitempty"` // amd64, arm64, or any
	CPUs      int    `json:"cpus"`
	MemoryMiB int    `json:"memory_mib"`
	// CardMemoryMiB is what a graphics card has to have, 0 for none.
	CardMemoryMiB int `json:"card_memory_mib,omitempty"`
	// Stays: until somebody stops it. Else it has EndsAfter.
	Stays     bool          `json:"stays,omitempty"`
	EndsAfter time.Duration `json:"ends_after,omitempty"`
	// Level is what the place has to keep from the owner of the computer. An order that no
	// computer can fulfil is refused, and never put on a weaker one.
	Level Level `json:"level,omitempty"`
	// Internet: the program reaches other computers. An agent needs that to call home.
	Internet bool `json:"internet,omitempty"`
	// Port is where the program takes requests, 0 when it takes none. Ready is a path that
	// answers when it can.
	Port  int    `json:"port,omitempty"`
	Ready string `json:"ready,omitempty"`
	// Arguments take the place of those of the image. Settings are its environment.
	Arguments []string          `json:"arguments,omitempty"`
	Settings  map[string]string `json:"settings,omitempty"`
	// SignIn is the account whose folder with the sign-in the program gets, at SignInAt. Only a
	// place that has these folders itself takes it. It is the name of a folder and no secret.
	SignIn string `json:"sign_in,omitempty"`
	// Job: it begins, ends by itself and has a result, as a round of checks does. It has the image
	// of agents and nothing else of an agent. A place that does not know jobs refuses it.
	Job bool `json:"job,omitempty"`
	// DiskMiB is how much a job may write.
	DiskMiB int `json:"disk_mib,omitempty"`
}

// Facts are what a place has for jobs, and what it can limit.
type Facts struct {
	Cores     int `json:"cores"`
	MemoryMiB int `json:"memory_mib"`
	DiskMiB   int `json:"disk_mib,omitempty"` // 0: nobody says it
	// Each: these are the most for one job, and the place itself finds the room for it. Else they are
	// all that the computer has.
	Each bool `json:"each,omitempty"`
	// NotLimited are the limits that it cannot set: cpu, memory, pids.
	NotLimited []string `json:"not_limited,omitempty"`
	// Wall is an address there that no job may reach, and that answers whoever can. A place that is not
	// beside Agenity says it, because nobody else knows it.
	Wall string `json:"wall,omitempty"`
	// Version of the program that says all this, for a place where it is not Agenity itself.
	Version string `json:"version,omitempty"`
	// Door is the sum of the token with which that program was installed (line.Sum).
	Door  string `json:"door,omitempty"`
	image string // by its content
}

// SignInAt is where a program finds the folder of Order.SignIn.
const SignInAt = "/run/claude-login"

// State is where a program is.
type State string

const (
	Waiting  State = "waiting"  // for a computer
	Fetching State = "fetching" // its image
	Starting State = "starting"
	Ready    State = "ready"
	Stopping State = "stopping"
	Ended    State = "ended"   // by itself
	Stopped  State = "stopped" // by us, or because its time or the credit is used up
	Gone     State = "gone"    // its computer went away with it
	Failed   State = "failed"
)

// Over says that nothing of the program runs any more, and nothing comes after it.
func (s State) Over() bool { return s == Ended || s == Stopped || s == Gone || s == Failed }

// Status is a program as its place knows it.
type Status struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	State    State  `json:"state"`
	Reason   string `json:"reason,omitempty"` // for people
	ExitCode *int   `json:"exit_code,omitempty"`
	Memory   bool   `json:"memory,omitempty"` // it ended because it had used up its memory
	Disk     bool   `json:"disk,omitempty"`   // it ended because it had written more than it may
	Job      bool   `json:"job,omitempty"`    // see Order.Job
	// Runs is how often it was begun. Where a computer goes away, the program begins anew on
	// another one, and what was on the first one is gone.
	Runs int `json:"runs,omitempty"`
	// Keeps says for people what the place keeps for the program and what it gets at most. Only
	// the answer to its order has it.
	Keeps string `json:"keeps,omitempty"`
	// Address is where the program takes requests, when it has a port. It can be there before the
	// program is ready.
	Address string `json:"address,omitempty"`
	// WithAccount: the place leads to Address only who shows the account there, as a bearer token.
	WithAccount bool `json:"with_account,omitempty"`
}

// same: somebody who knows a knows b.
func (a Status) same(b Status) bool {
	return a.State == b.State && a.Reason == b.Reason && a.Runs == b.Runs && a.Address == b.Address
}

// Place is where programs run. All its methods can be called at the same time.
type Place interface {
	// Start takes an order and does not wait until the program runs. The error is a *Refusal
	// when the place says no.
	Start(ctx context.Context, o Order) (Status, error)
	// State returns once the program is not (any more) as known, or ctx ends.
	State(ctx context.Context, id string, known Status) (Status, error)
	// Stop ends a program. One that is not there is no error.
	Stop(ctx context.Context, id string) error
	// List are the programs that this Agenity has there.
	List(ctx context.Context) ([]Status, error)
	// Log is the end of what a program has written, as far as the place tells. On Kubernetes it
	// is there once the program failed.
	Log(ctx context.Context, id string) (string, error)
	// Cost is what the program of an order costs in an hour, in US dollars.
	Cost(o Order) float64
	// Offers is an error when this order cannot be taken now, whatever it is about.
	Offers(ctx context.Context, o Order) error
}

// Refusal is why a place does not take an order, or does not do something else.
type Refusal struct {
	Code    string `json:"error"`
	Message string `json:"message"` // a sentence for people
	Field   string `json:"field,omitempty"`
	// Later: the same can work after a while.
	Later bool `json:"later,omitempty"`
	// Status is that of HTTP when the place has no word of its own for it.
	Status int `json:"-"`
}

func (r *Refusal) Error() string { return r.Message }

// The codes that Agenity itself does something about. A place has more of them.
const (
	Off         = "programs_off"         // the place takes nothing (yet)
	NoInternet  = "no_internet"          // programs there reach nobody, so an agent cannot call home
	NoLevel     = "level_not_offered"    // no computer keeps enough from its owner
	NotThere    = "not_found"            //
	BadOrder    = "bad_order"            //
	NoAccount   = "invalid_api_key"      // the key is missing or not valid (any more)
	NoCredit    = "insufficient_credit"  //
	NotReached  = "not_reached"          // the place does not answer
	NotAllowed  = "image_not_allowed"    // the place starts only the images of its settings
	NotPossible = "not_possible"         // the installation has not what this place needs
	Conflict    = "idempotency_conflict" // another order had this ID
	TooMany     = "too_many"             // programs, by the settings of this installation
	NoRoom      = "no_room"              // the share of the cluster is used up
	NoRegistry  = "registry_unavailable" // the image could not be looked up
	NoBilling   = "billing_unavailable"  // the credit could not be held
)

// CodeOf is the code of a refusal, "" for another error.
func CodeOf(err error) string {
	var r *Refusal
	if errors.As(err, &r) {
		return r.Code
	}
	return ""
}

// IsFull says whether a place takes nothing more until something there ends.
func IsFull(err error) bool { return slices.Contains([]string{NoRoom, TooMany}, CodeOf(err)) }

// ErrNotThere: the place does not know the program (any more).
var ErrNotThere = &Refusal{Code: NotThere, Message: "There is no such program."}

// check finds what no place can take.
func (o Order) check() error {
	bad := func(field, message string) error { return &Refusal{Code: BadOrder, Message: message, Field: field} }
	switch {
	case !validID.MatchString(o.ID):
		return bad("id", "The order has no usable ID.")
	case o.CPUs < 1:
		return bad("cpus", "A program needs at least one processor.")
	case o.MemoryMiB < 128:
		return bad("memory_mib", "A program needs at least 128 MB of memory.")
	case o.Stays == (o.EndsAfter > 0):
		return bad("stays", "A program stays, or it has a time after which it ends.")
	case o.SignIn != "" && !IsSignIn(o.SignIn):
		return bad("sign_in", "This is no account.")
	case o.Job && (o.Stays || o.SignIn != "" || o.Port > 0 || o.Image != "" || o.DiskMiB < 1):
		return bad("job", "A job ends by itself, may write so much and no more, and has no port, no sign-in and no image of its own.")
	case !slices.Contains(levels, o.Level.or()):
		return bad("level", fmt.Sprintf("Nobody knows the level %q.", o.Level))
	}
	return nil
}

// Check is check for the program that takes orders for a place.
func (o Order) Check() error { return o.check() }

// validID: a part of a host name, so that it can be the name of a Pod.
var validID = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,48}[a-z0-9])?$`)

// IsSignIn says whether an account can be named in an order: it becomes a part of a path.
func IsSignIn(account string) bool { return validID.MatchString(account) }

// lastOf reads the last bytes of a log.
func lastOf(r io.Reader, most int) (string, error) {
	b, err := io.ReadAll(io.LimitReader(r, 4<<20))
	return string(b[max(0, len(b)-most):]), err
}
