package cmd

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/buildings"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/safety"
)

// openRounds opens the rounds of the projects. It is nil when they are switched off or their state
// cannot be read; the agents work without them then. clusters are those somewhere else that a person can
// choose for them. tools and more are the addresses of Agenity here, the first of them that of its tools.
func openRounds(rt *runtime.Runtime, tell func(agent, text string) error, clusters *buildings.Buildings, stateDir, tools string, more ...string) *delivery.Rounds {
	if os.Getenv("CHEPHERD_ROUNDS") == "off" { // AGENITY_ROUNDS
		return nil
	}
	self, err := os.Executable()
	if err != nil {
		self = os.Args[0]
	}
	dir := filepath.Join(stateDir, "rounds")
	site, noBox := siteOfBoxes(rt, tools)
	r, err := delivery.New(delivery.Options{
		Limits: rt.LimitAt, MayAsk: rt.MayAskAt, Texts: rt.TextAt,
		Site: site, NoSite: noBox, Clusters: func() []delivery.Cluster { return clustersForBoxes(clusters) },
		Dir: dir, Self: []string{self}, Kits: rt.KitsAt, Launchers: dir,
		Server: board.Rounds{StateDir: stateDir}, Agents: roundAgents{rt, tell}, Hands: roundHands{rt}, Git: roundGit{rt}, Log: roundLog{rt}, Desk: brakeDesk{rt, tell}, Testers: roundTesters{rt}, Safety: searchIn(rt, filepath.Join(stateDir, "safety")),
		Browsers: &browsers.Kept{Dir: filepath.Join(stateDir, "browsers")}, BrowsersBy: rt.BrowsersAt,
		Ports: func() []int {
			return portsHere(append([]string{tools, rt.BuiltInGit(), boxListen()}, more...)...)
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: Agenity checks no work of its agents: %v\n", err)
		return nil
	}
	if site.Door != "" {
		door, err := net.Listen("tcp", boxListen())
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: no box of a check can call Agenity, so all of them wait: %v\n", err)
			return r
		}
		go func() { _ = (&http.Server{Handler: r.Door(), ReadHeaderTimeout: 10 * time.Second}).Serve(door) }()
	}
	return r
}

// searchIn looks the changes through for what is not safe (docs/adr/0046), with the tools that are chosen for it (docs/adr/0101). Their programs
// and what they know of libraries are fetched when they are needed, unless the installation brings them: AGENITY_SAFE_PROGRAMS is a folder with
// the files of the programs as their connectors name them, and AGENITY_SAFE_DATA an address with the lists of what is known.
func searchIn(rt *runtime.Runtime, dir string) *safety.Search {
	return &safety.Search{
		Limits: rt.LimitAt,
		By:     rt.WhoLooks,
		Home: &safety.Home{
			Programs: &safety.Programs{Dir: filepath.Join(dir, "programs"), From: os.Getenv("CHEPHERD_SAFE_PROGRAMS")},
			Known:    filepath.Join(dir, "known"), From: os.Getenv("CHEPHERD_SAFE_DATA"),
		},
	}
}

// boxWaits is how long a box waits for a computer of a cluster: one that adds computers takes minutes.
const boxWaits = 15 * time.Minute

// clustersForBoxes are those somewhere else that call this Agenity. Their boxes find it at the program that
// started them, which passes their line on.
func clustersForBoxes(all *buildings.Buildings) (known []delivery.Cluster) {
	for _, one := range all.List() {
		c := delivery.Cluster{Site: delivery.Site{ID: one.ID, Name: one.Name, Kind: delivery.InBuilding, Door: buildings.ForBoxes, Patience: boxWaits}, Here: one.State == buildings.Here}
		if at, is := all.Place(one.ID); is {
			c.Boxes, c.Since = at, one.Since
		}
		known = append(known, c)
	}
	return known
}

// boxListen is where the boxes of a cluster call, "" when no port is open for them. It is a port of
// its own: code of an agent can call there too.
func boxListen() string { return os.Getenv("CHEPHERD_BOX_LISTEN") } // AGENITY_BOX_LISTEN

// siteOfBoxes is where each round gets a container of its own. It has no Boxes where nothing can, and
// why follows then after "because". tools is where Agenity's own tools listen, which no box may reach.
func siteOfBoxes(rt interface {
	Boxes() (places.Jobs, *places.Starter, string)
}, tools string) (at delivery.Site, why string) {
	here, cluster, why := rt.Boxes()
	if here != nil {
		return delivery.Site{Kind: delivery.OnComputer, Boxes: here}, ""
	} else if cluster == nil {
		return at, why
	}
	own := os.Getenv("CHEPHERD_POD_IP") // AGENITY_POD_IP
	_, port, err := net.SplitHostPort(boxListen())
	_, wall, _ := net.SplitHostPort(tools)
	if err != nil || net.ParseIP(own) == nil {
		return at, "the Helm chart of this installation is from before Agenity had boxes"
	}
	// By its address: a box asks nobody for a name, and does not outlive this Pod.
	return delivery.Site{Kind: delivery.InCluster, Boxes: cluster, Door: "ws://" + net.JoinHostPort(own, port) + delivery.DoorPath,
		Wall: net.JoinHostPort(own, wall), Patience: boxWaits}, ""
}

// portsHere are the ports of those addresses that are on this computer: "127.0.0.1:9090", ":8080"
// or "http://localhost:3000".
func portsHere(addresses ...string) (ports []int) {
	for _, address := range addresses {
		if u, err := url.Parse(address); err == nil && u.Host != "" {
			if ip := net.ParseIP(u.Hostname()); u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
				continue
			}
			address = u.Host
		}
		if _, port, err := net.SplitHostPort(address); err == nil {
			if n, err := strconv.Atoi(port); err == nil && n > 0 && !slices.Contains(ports, n) {
				ports = append(ports, n)
			}
		}
	}
	return ports
}

// noFile is asked for where nothing runs the commands of a project: Git knows none of that name.
const noFile = ".git/none"

// roundAgents are the agents of this Agenity for the rounds.
type roundAgents struct {
	rt   *runtime.Runtime
	tell func(agent, text string) error
}

func (a roundAgents) Repos() []string { return a.rt.ReposInWork() }

func (a roundAgents) Pushed(ctx context.Context, repo, branch, commit string) (delivery.Pusher, bool, error) {
	name, line, err := a.rt.WhoPushed(ctx, repo, branch, commit, cmp.Or(a.rt.KitsAt(repo).CommandsFile(), noFile))
	return delivery.Pusher{Agent: name, ID: a.rt.By(name).ID, Line: line}, name != "", err
}

func (a roundAgents) Tickets(agent, repo string) []int { return a.rt.TicketsIn(agent, repo) }
func (a roundAgents) Lead(agent string) string         { return a.rt.LeadOf(agent) }
func (a roundAgents) ComesBack(agent, repo string, ticket int, said string, second bool) bool {
	return a.rt.SentBack(agent, runtime.Ticket{Repo: repo, Number: ticket}, said, false, second)
}
func (a roundAgents) Tell(agent, text string) error { return a.tell(agent, text) }
func (a roundAgents) Contained() bool               { return a.rt.SomeAreContained() }
func (a roundAgents) AllContained() bool            { return a.rt.AgentsAreContained() }

// Person is a quiet line in the talk with the team: Agenity itself says it, and no agent.
func (a roundAgents) Person(agent, text string) {
	a.rt.HumanInbox(cmp.Or(a.rt.LeadOf(agent), agent), "[shift] "+text)
}

// roundTesters are the agents that write the test of a ticket before somebody else builds it (docs/adr/0072).
type roundTesters struct{ rt *runtime.Runtime }

func (a roundTesters) WhoTests(builder, repo string, ticket int, not []string) (string, bool) {
	return a.rt.WhoTests(builder, runtime.Ticket{Repo: repo, Number: ticket}, not)
}
func (a roundTesters) WritesTest(name, repo string, ticket int) bool {
	return a.rt.WritesTest(name, runtime.Ticket{Repo: repo, Number: ticket})
}
func (a roundTesters) HowTest(name, repo string, ticket int) (works, over bool) {
	return a.rt.HowTest(name, runtime.Ticket{Repo: repo, Number: ticket})
}
func (a roundTesters) EndsTest(name, repo string, ticket int) {
	a.rt.EndsTest(name, runtime.Ticket{Repo: repo, Number: ticket})
}
func (a roundTesters) TestIsThere(name, repo string, ticket int) bool {
	return a.rt.TestIsThere(name, runtime.Ticket{Repo: repo, Number: ticket})
}

// roundHands brings what an agent has in its folder, for a try (docs/adr/0052).
type roundHands struct{ rt *runtime.Runtime }

func (h roundHands) HandsIn(ctx context.Context, agent string, known []string, most int, out io.Writer) (delivery.Handed, error) {
	is, err := h.rt.HandsIn(ctx, agent, known, most, out)
	return delivery.Handed(is), err
}
func (h roundHands) Known(agent string) string       { return h.rt.By(agent).ID }
func (h roundHands) Goes(id string) (string, string) { return h.rt.GoesOn(id) }
func (h roundHands) Used(agent string, ticket int, took time.Duration, how string) {
	h.rt.UsedBox(agent, ticket, took, how)
}

type roundGit struct{ rt *runtime.Runtime }

func (g roundGit) Heads(ctx context.Context, repo string) (map[string]string, string, error) {
	return g.rt.BranchesOf(ctx, repo)
}

func (g roundGit) Fetch(ctx context.Context, repo, into string, branches ...string) error {
	return g.rt.FetchBranches(ctx, repo, into, branches...)
}

func (g roundGit) FetchTags(ctx context.Context, repo, into string) error {
	return g.rt.FetchTags(ctx, repo, into)
}

// roundLog writes how a round ended to the events of the runtime, with its words, and to the one
// log of the project, without them. A round that Agenity could not run says nothing about the work.
type roundLog struct{ rt *runtime.Runtime }

func (l roundLog) Event(e delivery.Event) {
	switch e.Kind {
	case delivery.Line:
		l.rt.PutThere(e.Repo, e.Ticket, "")
		return
	case delivery.Measured:
		l.rt.Measured(e.Repo, e.Measures)
		return
	}
	meta := map[string]any{"repo": e.Repo}
	for k, v := range e.Facts {
		meta[k] = v
	}
	if e.Ticket > 0 {
		meta["ticket"] = e.Ticket
	}
	l.rt.RecordEvent(runtime.Event{Kind: e.Kind, Actor: e.Agent, Body: e.Words, Meta: meta})
	if e.Facts["for_step"] == true { // nobody has pushed anything for that ticket: the main branch is looked at once more
		e.Ticket = 0
	}
	commit, _ := e.Facts["commit"].(string)
	walked := e.Facts["walked"] == true
	switch e.Kind {
	case string(ledger.ReviewPassed), string(ledger.ReviewReturned):
		by := e.Agent
		if person, _ := e.Facts["person"].(bool); person {
			by = ""
		}
		l.rt.WasRead(e.Repo, e.Ticket, by, commit, e.Kind == string(ledger.ReviewPassed), e.Words)
	case "round." + delivery.Green:
		l.rt.Checked(e.Agent, e.Repo, e.Ticket, commit, "", walked)
	case "round." + delivery.Red:
		step, _ := e.Facts["step"].(string)
		l.rt.Checked(e.Agent, e.Repo, e.Ticket, commit, cmp.Or(step, "check"), walked)
	}
}
