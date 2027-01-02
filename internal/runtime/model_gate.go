package runtime

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/register"
)

// The way of an agent to its model goes through the daemon (mcpserver/model_gate.go passes
// the calls on). The agent shows its own credential there, so the key of the account never
// reaches it, and what it uses is counted and ends at its limit.

// ErrSpent is why an agent gets no answer of a model any more: its money, or that of an agent
// above it, is used up.
var ErrSpent = errors.New("the money is used up")

// Spent is what an agent has used, in tokens and in US dollars. In includes Cached and Written,
// and USD includes Place.
type Spent struct {
	Calls   int64   `json:"calls"`
	In      int64   `json:"in"`
	Cached  int64   `json:"cached"`
	Out     int64   `json:"out"`
	USD     float64 `json:"usd"`
	Guessed int64   `json:"guessed,omitempty"` // calls whose answer did not say how much it was
	NoPrice int64   `json:"no_price,omitempty"`
	Written int64   `json:"written,omitempty"` // what the maker put into its cache and takes more for
	Place   float64 `json:"place,omitempty"`   // its computer, when that is another one
	Worth   float64 `json:"worth,omitempty"`   // of what it used on a subscription, see AgentCost
}

func (s Spent) plus(o Spent) Spent {
	return Spent{s.Calls + o.Calls, s.In + o.In, s.Cached + o.Cached, s.Out + o.Out, s.USD + o.USD, s.Guessed + o.Guessed, s.NoPrice + o.NoPrice, s.Written + o.Written, s.Place + o.Place, s.Worth + o.Worth}
}

// ModelCall is the way of one call to the maker of a model.
type ModelCall struct {
	Address string // what the path of the call is added to
	Via     string // the interface, see register.Fits
	Key     string
	Model   register.Model
	source  string // the ID of its provider
	agent   string
	above   []string // the agents above it. They pay for the call, also when the agent is gone at its end
}

// Means is the status of an answer that is no good one, as every program understands it: a maker can say that a limit is
// reached, or that the key is no good any more, in a way of its own, and its connector tells which one.
func (c ModelCall) Means(status int, answer []byte) int {
	p, _ := register.Current().Provider(c.source)
	return cmp.Or(asStatus[p.Means(status, string(answer), codesIn(answer)...)], status)
}

var asStatus = map[string]int{register.MeansLimit: http.StatusTooManyRequests, register.MeansSignIn: http.StatusUnauthorized}

// codesIn are the codes and the kinds of a fault in an answer: each form has them at the top or under error.
func codesIn(answer []byte) (all []string) {
	type fault struct{ Code, Type, Status json.RawMessage }
	var a struct {
		fault
		Error json.RawMessage
	}
	if json.Unmarshal(answer, &a) != nil {
		return nil
	}
	var in fault
	_ = json.Unmarshal(a.Error, &in)
	for _, one := range []json.RawMessage{in.Code, in.Type, in.Status, a.Code, a.Type, a.Status} {
		if s := strings.Trim(string(one), `"`); s != "" {
			all = append(all, s)
		}
	}
	return all
}

// inItsWords is why an agent got no answer, as the maker of its model explains it in its connector.
func (r *Runtime) inItsWords(agent string, f drive.FailedData, text string) drive.FailedData {
	r.mu.Lock()
	source := ""
	if d := r.desired[agent]; d != nil {
		source = sourceNow(d)
	}
	r.mu.Unlock()
	p, _ := register.Current().Provider(source)
	switch means := p.Means(f.Status, text); means {
	case register.MeansLimit:
		f.Class, f.Status = drive.OfLimit, asStatus[means]
	case register.MeansSignIn:
		f.Class, f.Status = drive.OfSignIn, asStatus[means]
	}
	return f
}

// ModelFor is the way for a call of an agent to a source of models. It gets the one that it
// was started with and no other: what an agent costs is decided when it starts.
func (r *Runtime) ModelFor(by Caller, provider string) (ModelCall, error) {
	r.mu.Lock()
	d := r.desired[by.ID]
	if by.ID == "" || d == nil {
		r.mu.Unlock()
		return ModelCall{}, fmt.Errorf("there is no agent %q any more", by.Name)
	}
	r.planGoesOnLocked(d)
	program, choice, picked, order, above, err := d.spec.AgentSlug, d.runsOn, d.spec.ClaudeTokenID, d.spec.order(), d.above(), r.spentLocked(d)
	r.mu.Unlock()
	if err != nil {
		return ModelCall{}, r.isRefused(by, err)
	}
	p, _ := register.Current().Program(program)
	s, ok := sourceOf(p, choice)
	if !ok || s.provider.ID != provider {
		return ModelCall{}, fmt.Errorf("%q was started with the model %q and with no other", by.Name, choice)
	}
	key := r.gateKey(s, picked, order)
	if key == "" {
		return ModelCall{}, r.noKey(order, fmt.Errorf("%w for %s any more", ErrNoKey, s.provider.Name))
	}
	if err := r.today.spent(s.provider, r.perDay(s.provider)); err != nil {
		return ModelCall{}, r.isRefused(by, err)
	}
	_, address := s.kit()
	return ModelCall{Address: address, Via: s.via, Key: key, Model: s.model, source: provider, agent: by.ID, above: above}, nil
}

// gateKey is the key that the daemon has for a source: a stored one, else that of its own
// variables when an agent would get it too.
func (r *Runtime) gateKey(s modelSource, picked string, by Order) string {
	if key := r.keyFor(s.provider.Account, picked, by, s.to()); key != "" {
		return key
	}
	return r.keyInVariable(s)
}

// gated says whether an agent reaches its model through the daemon. Not so with a program
// that knows only the maker's own address, and with a key that came with the start and that
// the daemon does not have.
func (r *Runtime) gated(p register.Program, s modelSource, spec SpawnSpec) bool {
	return p.AnySource && r.gateKey(s, spec.ClaudeTokenID, spec.order()) != ""
}

// spentLocked is an ErrSpent when d or an agent above it has used its money, else nil. The caller holds mu.
func (r *Runtime) spentLocked(d *desired) *noMoney {
	for _, id := range append([]string{d.id}, d.above()...) {
		if a := r.desired[id]; a != nil {
			most, used := a.spec.StatSheet.TokenBudgetUSD, a.spent.USD+a.below.USD
			if most > 0 && used >= most {
				return &noMoney{Halt{Kind: HaltMoney, Of: a.spec.Name, Most: most}, fmt.Sprintf("%q and its helpers have used $%.2f of $%.2f. A person can give it more on the page", a.spec.Name, used, most)}
			}
		}
	}
	return nil
}

// above are the IDs of the agents above d, the one that started it first.
func (d *desired) above() []string {
	if d.spec.startedBy == "" {
		return nil
	}
	return append([]string{d.spec.startedBy}, d.spec.further...)
}

// CountModel adds a call to what its agent and those above it have used.
func (r *Runtime) CountModel(c ModelCall, used Spent) {
	used.Calls = 1
	if p := c.Model.Price; p != nil {
		now, p := time.Now(), p.For(used.In)
		used.USD = p.Of(used.In, used.Cached, used.Out, now) + p.More(used.Written, now)
	} else {
		used.NoPrice = 1
	}
	r.today.add(c.source, used.USD)
	r.mu.Lock()
	defer r.mu.Unlock()
	var rows []*desired
	if d := r.desired[c.agent]; d != nil {
		d.spent, d.answered, d.last, d.refusedMoney = d.spent.plus(used), true, time.Now().UTC(), false
		r.usesLocked(d, c.Model.ID, ledger.Tokens{Calls: 1, In: used.In, Cached: used.Cached, Out: used.Out})
		rows = append(rows, d)
	}
	for _, id := range c.above {
		a := r.desired[id]
		for a != nil && a.led != "" { // the money is that of the next lead by now
			a = r.desired[a.led]
		}
		if a != nil && !slices.Contains(rows, a) {
			a.below = a.below.plus(used)
			rows = append(rows, a)
		}
	}
	_ = r.changeLocked(changed{agents: rows}) // what is not saved is saved with the next change
}

// KeyRefused tells the person that a source does not take its key any more: the programs of the
// agents say it only in their own terminals, and then stand still. Once an hour is enough.
func (r *Runtime) KeyRefused(c ModelCall, status int) {
	p, ok := register.Current().Provider(c.source)
	r.mu.Lock()
	id := c.agent
	if len(c.above) > 0 { // the person talks with the first one
		id = c.above[len(c.above)-1]
	}
	d := r.desired[id]
	if !ok || d == nil || time.Since(r.refused[c.source]) < time.Hour {
		r.mu.Unlock()
		return
	}
	if r.refused == nil {
		r.refused = map[string]time.Time{}
	}
	r.refused[c.source] = time.Now()
	r.mu.Unlock()
	r.tellPerson(d, fmt.Sprintf("%s does not accept its key (it answered %d), so agents on its models cannot go on. Put a new key under Accounts, or ask whoever set up this Agenity to renew it. Then write to the agent again.", p.Name, status))
}

// gateURL is where an agent reaches the way to its model: beside the tools of Agenity.
func (r *Runtime) gateURL() string { return r.atTools("/model") }

// atTools is an address at the tool server, as an agent reaches it.
func (r *Runtime) atTools(where string) string {
	tools := cmp.Or(os.Getenv("CHEPHERD_AGENT_MCP_URL"), os.Getenv("CHEPHERD_MCP_URL"), r.deriveAgentMCPURL())
	u, err := url.Parse(tools)
	if err != nil {
		return ""
	}
	u.Scheme = strings.Replace(u.Scheme, "ws", "http", 1)
	return (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: where}).String()
}
