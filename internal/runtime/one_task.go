package runtime

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// An agent for one task is a seat (seat.go) that has tools: those that read what one project knows, and the
// one with which it says what came out (docs/adr/0060). It is held as every seat is, so it has no file, no
// shell and no web, also when what it reads tells it to use them. It runs on what belongs to one person: no
// subscription that somebody has lent to a project takes it. When it is gone, nothing of it is left here.

// taskName is how their names begin. They take no place from those who play poker.
const taskName = seatName + "run-"

// taskTools are the tools that it has, each for the one project of its task.
var taskTools = []string{"search", "fetch", "related", "tickets", "ticket", "report"}

// OneTask is what it is there for.
type OneTask struct {
	Person   string // whose it is, "" for the first person
	Repo     string // the project that it reads
	Choice   Choice // on what it runs. Without one Agenity takes the subscription with the most room
	Account  string // "" for any that fits
	Briefing string
	USD      float64  // so much may it cost, where it is paid by use
	Kinds    []string // of what it can say, beside "nothing"
	Report   func(Reported) error
	Did      func(what string)
}

// Reported is what came out.
type Reported struct {
	Kind, Title, Text string
	Choices           []string
}

// NoRoom is why nothing can take a task now. Later something can.
type NoRoom struct{ words string }

func (e NoRoom) Error() string { return e.words }

// AtWork is an agent that is there for its task.
type AtWork struct {
	*Sitting
	id, home string // home is its folder under agents
}

// Tools are those that a seat has, none for one that is only asked.
func (s Standing) Tools() []string {
	if s.task == nil {
		return nil
	}
	return taskTools
}

// Says are the kinds of what one with a task can say.
func (s Standing) Says() []string {
	if s.task == nil {
		return nil
	}
	return s.task.Kinds
}

// TaskModel is a program with a model that can take such a task.
type TaskModel struct {
	Choice
	Name string `json:"name"` // of the model
	Runs string `json:"runs"` // the name of the program
	From string `json:"from"`
	Paid bool   `json:"paid,omitempty"` // by use, and not with a subscription
}

// TaskModels are those that this person has.
func (r *Runtime) TaskModels(person string) []TaskModel {
	all := []TaskModel{}
	for _, s := range r.Choices(Order{Person: person}).speakersAnd(true) {
		all = append(all, TaskModel{Choice: s.Choice, Name: s.Name, Runs: s.Runs, From: s.From, Paid: s.paid})
	}
	return all
}

// seatFor is where the agent for a task can sit.
func (r *Runtime) seatFor(t OneTask, now time.Time) (Seat, error) {
	by := Order{Person: t.Person}
	if t.Choice == (Choice{}) {
		if all := r.seatsUpTo(by, now, 100); len(all) > 0 {
			return all[0], nil
		}
		return Seat{}, NoRoom{"no subscription of its owner has room now"}
	}
	all := r.Choices(by).speakersAnd(true)
	at := slices.IndexFunc(all, func(o ItselfOption) bool { return o.Choice == t.Choice })
	if at < 0 || register.IsClaude(t.Choice.Program) && !r.claudeCallsTools() {
		return Seat{}, fmt.Errorf("%s with the model %s is not here for its owner. Choose another one", t.Choice.Program, t.Choice.Model)
	}
	seat := Seat{Program: t.Choice.Program, Model: t.Choice.Model, Name: all[at].Name, Maker: makerOf(t.Choice), Account: t.Account, by: by}
	if all[at].paid {
		return seat, nil
	}
	for _, s := range r.forOrder(r.rooms(now), by) {
		named := s.id == t.Account
		if s.maker != seat.Maker || t.Account != "" && !named || !s.works || s.closed || s.barred || !named && (!s.allows(false) || s.alone && !s.first) {
			continue
		}
		seat.Account = s.id
		return seat, nil
	}
	return Seat{}, NoRoom{fmt.Sprintf("no subscription of its owner for %s has room now", seat.Name)}
}

// BeginTask starts one. It has heard nothing yet, see Sitting.Ask.
func (r *Runtime) BeginTask(t OneTask) (*AtWork, error) {
	seat, err := r.seatFor(t, time.Now())
	if err != nil {
		return nil, err
	}
	return r.TaskOn(seat, t)
}

// TaskOn starts one at this place.
func (r *Runtime) TaskOn(seat Seat, t OneTask) (*AtWork, error) {
	one := &seated{briefing: t.Briefing, by: seat.by, said: make(chan saidThere, 1), task: &t}
	s, err := r.sitDown(taskName, seat, one, t.USD)
	if errors.Is(err, ErrBusy) {
		return nil, NoRoom{"the ones before it are still on their way out"}
	} else if err != nil {
		return nil, err
	}
	a := &AtWork{Sitting: s}
	r.mu.Lock()
	if d := r.wantedLocked(s.name); d != nil {
		a.id, a.home = d.id, d.home
	}
	r.mu.Unlock()
	return a, nil
}

// On says on what it runs.
func (a *AtWork) On() string {
	p, _ := register.Current().Program(a.Program)
	return cmp.Or(p.Name, a.Program) + " with " + a.Name
}

// Used is what it has used until now: tokens, with those that a cache had, and money where it is paid by use.
func (a *AtWork) Used() (tokens int64, usd float64) {
	r := a.r
	r.mu.Lock()
	d, home := r.desired[a.id], ""
	if info := r.info[a.session]; info != nil && register.Adapter(a.Program) == register.Codex {
		home = info.claudeHome
	}
	if d != nil {
		usd = d.spent.USD + d.spent.Place
	}
	r.mu.Unlock()
	if d != nil {
		r.hearsUse(d)
	}
	if home != "" {
		tokens = codexUsed(home)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return max(tokens, a.used.In+a.used.Out), usd
}

// codexUsed is what the conversation in such a folder has used. Codex writes the sum into its file after
// each answer of the model, and tells it nowhere else.
func codexUsed(home string) (tokens int64) {
	files, _ := filepath.Glob(filepath.Join(home, codexSigns.folder, "sessions", "*", "*", "*", "rollout-*.jsonl"))
	if len(files) == 0 {
		return 0
	}
	f, err := os.Open(slices.Max(files)) // their names begin with the time
	if err != nil {
		return 0
	}
	defer f.Close()
	for lines := bufio.NewReader(f); ; {
		b, err := lines.ReadBytes('\n')
		if err != nil {
			return tokens
		}
		if !bytes.Contains(b, []byte(`"token_count"`)) {
			continue
		}
		var line struct {
			Payload struct {
				Type string `json:"type"`
				Info *struct {
					Total struct {
						All int64 `json:"total_tokens"`
					} `json:"total_token_usage"`
				} `json:"info"`
			} `json:"payload"`
		}
		if json.Unmarshal(b, &line) == nil && line.Payload.Type == "token_count" && line.Payload.Info != nil {
			tokens = max(tokens, line.Payload.Info.Total.All)
		}
	}
}

// End lets it go with all that it had: its conversation, its settings and its home.
func (a *AtWork) End() {
	r := a.r
	r.mu.Lock()
	var is SessionInfo
	if info := r.info[a.session]; info != nil {
		is = *info
	}
	r.mu.Unlock()
	talk := ""
	if is.ClaudeUUID != "" {
		talk = r.talkOf(&is)
	}
	a.Sitting.End()
	if r.sits(a.name) || a.home == "" || !strings.HasPrefix(a.home, taskName) {
		return // its container may run still, and then it is the next one with this name that puts it in order
	}
	if talk != "" { // for Claude it lies with the account
		if in, name, err := r.within(talk); err == nil {
			_ = in.Remove(name)
			_ = in.Close()
		}
	}
	for _, at := range []string{"agents", "sessions"} { // links in it are removed, and not what they lead to
		if err := os.RemoveAll(filepath.Join(r.stateDir, at, a.home)); err != nil {
			fmt.Fprintf(os.Stderr, "[agenity] something of %s is left: %v\n", a.name, err)
		}
	}
}

// taskOf is what the caller is there for, nil for everybody else.
func (r *Runtime) taskOf(by Caller) *OneTask {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[by.ID]; d != nil && d.spec.seat != nil {
		return d.spec.seat.task
	}
	return nil
}

// Reports takes what one with a task says that came out. An error is for the agent.
func (r *Runtime) Reports(by Caller, is Reported) error {
	t := r.taskOf(by)
	if t == nil {
		return errors.New("only an agent that is there for one task reports in this way")
	}
	return t.Report(is)
}

// DoesInTask notes a step of one with a task. Of all others it is nothing.
func (r *Runtime) DoesInTask(by Caller, what string) {
	if t := r.taskOf(by); t != nil && t.Did != nil {
		t.Did(what)
	}
}
