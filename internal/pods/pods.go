// Package pods is the small second program (`agenity pods`) that starts agents and other
// programs as Pods on Kubernetes. It is the only part of Agenity that may create a Pod, and it
// creates them in one namespace and in one form. Agenity itself, where agents run, has no right
// in the cluster at all: it hands over orders, and this program checks who hands them over.
// See docs/adr/0008-programs-run-in-places.md.
package pods

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/places"
)

// Settings are those of whoever runs the installation. No order changes them.
type Settings struct {
	Namespace  string   // of this program, and of its Pods
	Owner      string   // the name of the installation: it knows its Pods by it
	AgentImage string   // of an order without an image
	Images     []string // that an order may name
	CPUs       int      // the most for one Pod, 0: no limit
	MemoryMiB  int
	// AskMilliCPU and AskMemoryMiB are what the cluster keeps for an agent, see Settings.size.
	// With 0 that is a quarter of its processors and all of its memory.
	AskMilliCPU  int
	AskMemoryMiB int
	Disk         string // the most for the files of one Pod
	Pods         int    // the most at the same time, 0: no limit
	PullSecrets  []string
	// SignIns is the claim of the volume with the sign-ins, one folder for each account, "" when
	// there is none. Beside are the labels of the Pod of Agenity when that volume can be on one
	// node only: then the Pods with a sign-in go to the same node.
	SignIns string
	Beside  map[string]string
	// Accounts: instead of that one volume each account has a claim of its own, which this program
	// makes, see claims.go. All Pods of the account are on one node then.
	Accounts     bool
	AccountClass string // the storage class, "" for that of the cluster
	AccountSize  string
	Keep         time.Duration // how long a Pod that ended is still there, for whoever asks why
	KeepJob      time.Duration // the same of a job, see tidy
	Late         time.Duration // how long after its time a Pod that has to go may still be there
	Say          func(format string, args ...any)
}

// Pods follows the Pods of one installation. The cluster has the truth; what is here is a copy
// that a watch keeps.
type Pods struct {
	Settings
	cluster *Cluster

	mu       sync.Mutex
	known    map[string]*entry // by the ID of the order
	starting map[string]int    // how many orders of an ID are on their way to the cluster
	changed  chan struct{}     // closed at each change, and made anew
	stopped  map[string]bool   // whom somebody stopped
	owner    object            // of the Pods: the account of this program
	synced   bool              // known has been read from the cluster
	away     func() time.Duration
}

type entry struct {
	status places.Status
	last   string    // that it wrote, see pod.last
	pod    string    // its name, "" when it is not there any more
	over   time.Time // when it was seen to be over
	goes   bool      // it has to go, and somebody looks whether it does

	account  string // the Claude account whose sign-in it works with
	unplaced string // why the scheduler finds no computer for it, in its own words
	silent   bool   // its computer did not say in time that it has ended
}

// New makes one that knows nothing yet. Run fills it.
func New(c *Cluster, s Settings) *Pods {
	s.Keep, s.KeepJob, s.Late = cmp.Or(s.Keep, 10*time.Minute), cmp.Or(s.KeepJob, time.Minute), cmp.Or(s.Late, 15*time.Second)
	if s.Say == nil {
		s.Say = func(string, ...any) {}
	}
	return &Pods{Settings: s, cluster: c, known: map[string]*entry{}, starting: map[string]int{}, stopped: map[string]bool{}, changed: make(chan struct{})}
}

func (p *Pods) path(name string) string {
	path := "/api/v1/namespaces/" + url.PathEscape(p.Namespace) + "/pods"
	if name != "" {
		path += "/" + url.PathEscape(name)
	}
	return path
}

func (p *Pods) mine() string { return labelOwner + "=" + p.Owner }

// Run follows the cluster until ctx ends.
func (p *Pods) Run(ctx context.Context) {
	go p.tidy(ctx)
	for wait := time.Second; ctx.Err() == nil; {
		version, err := p.list(ctx)
		if err == nil {
			wait = time.Second
			err = p.watch(ctx, version)
		}
		if ctx.Err() != nil || err == nil || isCode(err, http.StatusGone) {
			continue // what it knew is too old: it reads all again
		}
		p.Say("The cluster cannot be followed: %v", err)
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

func (p *Pods) list(ctx context.Context) (version string, err error) {
	if p.owner == nil { // before synced is true, and nothing starts until then
		if p.owner, err = p.cluster.itself(); err != nil {
			return "", err
		}
	}
	var all struct {
		Metadata struct {
			ResourceVersion string `json:"resourceVersion"`
		} `json:"metadata"`
		Items []pod `json:"items"`
	}
	if err := p.cluster.call(ctx, http.MethodGet, p.path(""), url.Values{"labelSelector": {p.mine()}}, nil, &all); err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	there := map[string]bool{}
	for i := range all.Items {
		there[p.takeLocked(&all.Items[i])] = true
	}
	for id, e := range p.known {
		if e.pod != "" && !there[id] {
			p.awayLocked(id)
		}
	}
	p.synced = true
	p.changedLocked()
	return all.Metadata.ResourceVersion, nil
}

// watch reads what changes. It returns nil when the cluster ends the stream, as it does now
// and then.
func (p *Pods) watch(ctx context.Context, version string) error {
	stream, err := p.cluster.open(ctx, http.MethodGet, p.path(""), url.Values{
		"labelSelector": {p.mine()}, "watch": {"true"}, "resourceVersion": {version},
		"allowWatchBookmarks": {"true"}, "timeoutSeconds": {"300"},
	}, nil)
	if err != nil {
		return err
	}
	defer stream.Close()
	for in := json.NewDecoder(stream); ; {
		var event struct {
			Type   string          `json:"type"`
			Object json.RawMessage `json:"object"`
		}
		if err := in.Decode(&event); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if event.Type == "ERROR" {
			e := &apiError{}
			_ = json.Unmarshal(event.Object, e)
			return e
		}
		var one pod
		if event.Type == "BOOKMARK" {
			continue
		} else if err := json.Unmarshal(event.Object, &one); err != nil {
			return err
		}
		p.mu.Lock()
		id := p.takeLocked(&one)
		if event.Type == "DELETED" {
			p.awayLocked(id)
		}
		p.changedLocked()
		p.mu.Unlock()
	}
}

func (p *Pods) takeLocked(one *pod) (id string) {
	s := one.status()
	e := p.known[s.ID]
	if e == nil {
		e = &entry{}
		p.known[s.ID] = e
	}
	e.pod = one.Metadata.Name
	if e.status.State.Over() { // what comes after it is only that its Pod goes
		return s.ID
	}
	e.last = cmp.Or(one.last(), e.last)
	if e.status = s; s.State.Over() {
		e.over = time.Now()
	}
	e.account, e.unplaced = one.Metadata.Labels[labelAccount], one.unplaced()
	p.waitsLocked(e.account)
	if s.State == places.Stopping && !e.goes {
		e.goes = true
		time.AfterFunc(time.Duration(one.Metadata.Grace)*time.Second+p.Late, func() { p.late(s.ID, e) })
	}
	return s.ID
}

// late: the time that a Pod had to end is over, and it is still there. Only its computer can say that
// it has ended, and that one does not answer. The cluster keeps such a Pod until the computer is back
// or somebody takes it out of the cluster, which can be never, so here it is over. Should its program
// still run there, nobody listens to it any more: Agenity lets in only the container of its last order.
func (p *Pods) late(id string, e *entry) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.known[id] != e || e.status.State != places.Stopping {
		return
	}
	e.status.State, e.status.Reason, e.over, e.silent = places.Gone, wentAway, time.Now(), true
	if p.stopped[id] {
		e.status.State, e.status.Reason = places.Stopped, ""
	}
	p.waitsLocked(e.account)
	p.changedLocked()
}

// waitsLocked says of the Pods of an account that find no computer why that is. That the computer with
// the disk of the account does not answer is known from another Pod there that cannot end: the scheduler
// speaks of a taint, and not of whose or of which.
func (p *Pods) waitsLocked(account string) {
	if account == "" {
		return
	}
	silent := false
	for _, e := range p.known {
		silent = silent || e.account == account && e.silent && e.pod != ""
	}
	for _, e := range p.known {
		if e.account == account && e.status.State == places.Waiting && e.unplaced != "" {
			e.status.Reason = noNode(e.unplaced, silent)
		}
	}
}

// awayLocked: the Pod is not there any more.
func (p *Pods) awayLocked(id string) {
	e := p.known[id]
	if e == nil {
		return
	}
	e.pod = ""
	p.waitsLocked(e.account)
	if !e.status.State.Over() {
		if e.status.State = places.Gone; p.stopped[id] {
			e.status.State = places.Stopped
		}
		e.status.Reason, e.status.Address = "", ""
		if e.status.State == places.Gone {
			e.status.Reason = "Somebody took its Pod away."
		}
	}
	if e.over.IsZero() {
		e.over = time.Now()
	}
}

func (p *Pods) changedLocked() {
	close(p.changed)
	p.changed = make(chan struct{})
}

// Alone tells this program how to find out for how long nobody has been able to ask or order anything.
func (p *Pods) Alone(away func() time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.away = away
}

// tidy removes Pods that ended a while ago, and forgets them. A job goes sooner: whoever ordered it takes it
// away at once, and when it is still there nobody will. Neither does it wait or run on when nobody has been
// there for that long: its own line went the same way, so nobody hears any more what comes out of it.
func (p *Pods) tidy(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(min(p.Keep, p.KeepJob) / 10):
		}
		var old []string
		p.mu.Lock()
		alone := p.away != nil && p.away() > p.KeepJob
		for id, e := range p.known {
			job, over := e.status.Job, !e.over.IsZero()
			if keep := time.Since(e.over); over && keep < p.Keep && !(job && e.pod != "" && keep > p.KeepJob) {
				continue
			} else if !over && (!job || !alone || e.goes) {
				continue
			}
			if e.pod != "" {
				old = append(old, e.pod)
				p.stopped[id] = true
			} else {
				delete(p.known, id)
				delete(p.stopped, id)
			}
		}
		p.mu.Unlock()
		for _, name := range old {
			if err := p.remove(ctx, name); err != nil {
				p.Say("The Pod %s is of no use any more and cannot be removed: %v", name, err)
			}
		}
	}
}

func (p *Pods) remove(ctx context.Context, name string) error {
	err := p.cluster.call(ctx, http.MethodDelete, p.path(name), nil, nil, nil)
	if isCode(err, http.StatusNotFound) {
		return nil
	}
	return err
}

// Start creates the Pod of an order. The same order again finds the Pod that is there.
func (p *Pods) Start(ctx context.Context, o places.Order) (places.Status, error) {
	form, err := p.form(o)
	if err != nil {
		return places.Status{}, err
	}
	if err := p.reserve(o.ID); err != nil {
		return places.Status{}, err
	}
	defer p.release(o.ID)
	if o.SignIn != "" && p.Accounts {
		if err := p.hasClaim(ctx, o.SignIn); err != nil {
			return places.Status{}, refused(err, "the disk for the sign-in of its account")
		}
	}
	form["metadata"].(object)["ownerReferences"] = []object{p.owner}
	var made pod
	err = p.cluster.call(ctx, http.MethodPost, p.path(""), nil, form, &made)
	if isCode(err, http.StatusConflict) {
		if err = p.cluster.call(ctx, http.MethodGet, p.path(prefix+o.ID), nil, nil, &made); err == nil && made.Metadata.Labels[labelOwner] != p.Owner {
			return places.Status{}, &places.Refusal{Code: places.Conflict, Message: "There is another Pod of this name."}
		}
	}
	if err != nil {
		return places.Status{}, refused(err, "the Pod")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if was := p.known[o.ID]; was == nil { // else the watch was faster, and knows more
		p.takeLocked(&made)
		p.changedLocked()
	}
	now := p.known[o.ID].status
	now.Keeps = p.keeps(o)
	return now, nil
}

// refused says for people why the cluster does not take something. A refusal of this program stays
// as it is.
func refused(err error, what string) error {
	var no *places.Refusal
	var e *apiError
	switch {
	case errors.As(err, &no):
		return no
	case errors.As(err, &e) && full(e.Message) != nil:
		return full(e.Message)
	case e != nil && e.Code >= 400 && e.Code < 500:
		// A right or a policy of the cluster. Its words name no secret: the values of an order are not in them.
		return &places.Refusal{Code: places.NotPossible, Message: "The cluster does not take " + what + ": " + e.Message}
	}
	return &places.Refusal{Code: places.NotReached, Message: "The cluster does not answer.", Later: true}
}

// reserve gives an order its place among the most Pods. It has it from here on, and not only
// when the cluster has taken the Pod: two orders in one moment would both see the last place
// free. One lock around all of a start would do that too, but then a cluster that is slow with
// one Pod holds up everybody. The place of the same order is its own.
func (p *Pods) reserve(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.synced {
		return &places.Refusal{Code: places.NotReached, Message: "The cluster does not answer yet.", Later: true}
	}
	others := map[string]bool{}
	for other := range p.starting {
		others[other] = true
	}
	for other, e := range p.known {
		if !e.status.State.Over() {
			others[other] = true
		}
	}
	delete(others, id)
	if p.Pods > 0 && len(others) >= p.Pods {
		return &places.Refusal{Code: places.TooMany, Later: true, Message: fmt.Sprintf("This installation runs at most %d programs on Kubernetes at the same time. There is room again when an agent ends. Whoever runs the installation can raise that number (most.pods).", p.Pods)}
	}
	p.starting[id]++
	return nil
}

// release: the order has its Pod now, which counts by itself, or it gets none.
func (p *Pods) release(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.starting[id]--; p.starting[id] == 0 {
		delete(p.starting, id)
	}
}

// State waits until a program is not as known any more, at most as long as ctx lasts.
func (p *Pods) State(ctx context.Context, id string, state places.State, reason string) (places.Status, error) {
	for {
		p.mu.Lock()
		e, synced, changed := p.known[id], p.synced, p.changed
		var now places.Status
		if e != nil {
			now = e.status
		}
		p.mu.Unlock()
		switch {
		case e == nil && synced:
			return now, places.ErrNotThere
		case e != nil && (now.State != state || now.Reason != reason):
			return now, nil
		}
		select {
		case <-ctx.Done():
			return now, ctx.Err()
		case <-changed:
		}
	}
}

// List are the programs that are not over.
func (p *Pods) List() (all []places.Status, synced bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	all = []places.Status{}
	for _, e := range p.known {
		if !e.status.State.Over() {
			all = append(all, e.status)
		}
	}
	slices.SortFunc(all, func(a, b places.Status) int { return strings.Compare(a.ID, b.ID) })
	return all, p.synced
}

// podOf is the name of the Pod of an order: one that this installation made.
func (p *Pods) podOf(id string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := p.known[id]; e != nil && e.pod != "" {
		return e.pod, nil
	}
	return "", places.ErrNotThere
}

// Stop ends a program and removes its Pod.
func (p *Pods) Stop(ctx context.Context, id string) error {
	name, err := p.podOf(id)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.stopped[id] = true
	p.mu.Unlock()
	return p.remove(ctx, name)
}

// Log is the end of what a program wrote before it failed. The state of its Pod has that, so it
// needs no right to read the logs of the namespace. It is "" while the program runs.
func (p *Pods) Log(id string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := p.known[id]; e != nil {
		return e.last, nil
	}
	return "", places.ErrNotThere
}
