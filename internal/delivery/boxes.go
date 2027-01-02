package delivery

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
)

// Where a round runs: in a container of its own when a place takes it, else beside Agenity behind the
// walls of box.go. docs/adr/0039-each-round-has-a-box-of-its-own.md.

// Boxes is a place that gives each round a container: one of this computer (places.Jobs), the
// cluster of Agenity or one in a building of its own (places.Starter).
type Boxes interface {
	places.Place
	// Facts are what the place has and can limit. The error is a *places.Refusal: with Later the
	// place only does not answer now, and else a round cannot have a container there.
	Facts(ctx context.Context) (places.Facts, error)
	// Sweep removes what an earlier Agenity has left.
	Sweep(ctx context.Context) error
}

// hands is a place whose containers call nobody: it hands over their line itself.
type hands interface {
	Line(id string) (net.Conn, error)
}

// Site is such a place as a person knows it.
type Site struct {
	Boxes
	Kind string // OnComputer, InCluster or InBuilding
	// ID and Name are those of a cluster that a person can choose, "" for the place that is Agenity's own.
	ID, Name string
	// Door is where a box there calls its Agenity: a WebSocket (Rounds.Door answers it). "" where the
	// place hands over the line.
	Door string
	// Wall is an address that no box there may reach, and an open door for whoever can. "" where a
	// container has no network at all. What a cluster does not hold back, it says to nobody.
	Wall string
	// Patience is how long a box may wait for a computer, or for an image that cannot be fetched, until
	// another round has its turn. 0 is a minute.
	Patience time.Duration
}

// The kinds of Site.
const (
	OnComputer = "computer" // that of Agenity
	InCluster  = "cluster"  // that of Agenity
	InBuilding = "building" // a cluster somewhere else, which calls Agenity (docs/adr/0045)
)

// reads is what a person reads of a Site: where it is and why there, why there is no box yet, which
// computer has too little of something, and what helps when it does not answer, when no box starts, when
// that computer has no room on its disk or in its memory, when a box breaks, and when a box needs more than
// the most there.
type reads struct{ here, noBox, computer, help, start, disk, memory, box, most string }

func (s Site) reads() reads {
	switch s.Kind {
	case OnComputer:
		by := s.by()
		return reads{
			here: "on this computer, because " + by.Name + " is here", noBox: by.Name + " is here, but it has started no box yet", computer: "this computer",
			help: by.Help, start: by.Help, disk: helpDisk, memory: helpMemory, box: helpBox, most: helpRaise,
		}
	case InCluster:
		return reads{
			here: "in the cluster, because Agenity itself runs there", noBox: "no box has started in the cluster yet", computer: "the computer of the cluster that the box is on",
			help: helpCluster, start: helpCluster, disk: helpNode, memory: helpNode, box: helpBoxThere, most: mostHere(),
		}
	case InBuilding: // it has a name
		return reads{
			here: "in the cluster " + s.Name + ", because you chose it", computer: "the computer of the cluster " + s.Name + " that the box is on",
			help: helpBuilding, start: helpNoStart, disk: helpNode, memory: helpNode, box: helpBoxThere, most: mostThere(),
		}
	}
	return reads{}
}

// by is what starts the boxes on this computer, as a person knows it.
func (s Site) by() places.Words {
	if here, is := s.Boxes.(places.Jobs); is {
		return here.Says()
	}
	return places.Words{Name: "what starts containers"}
}

// Cluster is one somewhere else that calls this Agenity. A person can choose it for the checks.
type Cluster struct {
	Site // without Boxes until it has called for the first time
	// Here says that its line stands. Since is when it stood last, zero when it has never called.
	Here  bool
	Since time.Time
}

// away says why no round can begin there now, nothing when its line stands.
func (c Cluster) away() waitsFor {
	switch {
	case c.Boxes == nil || c.Since.IsZero() && !c.Here:
		return waitsFor{words: "The cluster " + c.Name + " has not called yet.", help: helpNotCalled}
	case !c.Here:
		return waitsFor{words: "The cluster " + c.Name + " has not called for " + inWords(max(time.Since(c.Since), time.Second)) + ".", help: helpBuilding}
	}
	return waitsFor{}
}

// chosen is where the person wants the rounds: the cluster that they have chosen, and else the place
// that is Agenity's own. why says that no round can begin in the chosen one now. It is never another one
// in its stead: the code of the projects goes where the person said, or it waits.
func (r *Rounds) chosen() (at Site, why waitsFor) {
	r.mu.Lock()
	id, name := r.kept.Settings.At, r.kept.AtName
	r.mu.Unlock()
	if id == "" {
		return r.Site, waitsFor{}
	}
	if one, is := r.cluster(id); is {
		return one.Site, one.away()
	}
	return Site{ID: id, Name: name, Kind: InBuilding}, waitsFor{words: "The cluster " + name + ", which you chose for the checks, is not connected any more.", help: helpChoose}
}

func (r *Rounds) cluster(id string) (Cluster, bool) {
	if r.Clusters != nil {
		for _, one := range r.Clusters() {
			if one.ID == id {
				return one, true
			}
		}
	}
	return Cluster{}, false
}

// Limits are how much a box may use and how many there are at once. 0 is what Agenity chooses.
type Limits struct {
	MemoryMiB int `json:"memory_mib,omitempty"`
	DiskMiB   int `json:"disk_mib,omitempty"`
	AtOnce    int `json:"at_once,omitempty"`
	// Tries are how many of what agents try run at once, beside the checks (try.go).
	Tries int `json:"tries,omitempty"`
}

// Settings are those of the person.
type Settings struct {
	// At is the ID of the cluster that is to run the checks. "" is the place that Agenity proposes, its own.
	At string `json:"at,omitempty"`
	Limits
	// Cores are how many processors a box has, 0 for what Agenity chooses.
	Cores int `json:"cores,omitempty"`
	// Minutes are how long a round may take, 0 for the usual time.
	Minutes int `json:"minutes,omitempty"`
	// Hosts are those that each box reaches besides the usual ones, and HostsOf those that only the
	// boxes of one project reach, by the address of its repository.
	Hosts   []string            `json:"hosts,omitempty"`
	HostsOf map[string][]string `json:"hosts_of,omitempty"`
}

// The kinds of Where.
const (
	InBox  = "box"    // a container of its own
	Beside = "beside" // beside Agenity, behind the walls of box.go
)

// Where is where rounds run now, and why there.
type Where struct {
	Place string `json:"place"`
	Words string `json:"words"`          // one sentence with the reason, for a person
	Ran   string `json:"ran,omitempty"`  // the same of a round that is over
	Kind  string `json:"kind,omitempty"` // of its Site
	Cores int    `json:"cores,omitempty"`
	Limits
	Minutes int `json:"minutes"`
	// Help is what a person can do while no check can begin. The page shows it where the place is chosen.
	Help string `json:"help,omitempty"`
	// Most is the memory of this computer, or what a cluster gives one box. MostDisk is the same for the
	// disk, where somebody says it.
	Most     int `json:"most_mib,omitempty"`
	MostDisk int `json:"most_disk_mib,omitempty"`
	// MostCores is the same for the processors.
	MostCores int `json:"most_cores,omitempty"`

	limit time.Duration // Minutes
	site  Site          // where the boxes are, nothing beside Agenity
	waits waitsFor      // why no round can begin now
	open  []string      // what the code of a round reaches here, for a person
	wall  string        // Site.Wall, where the place says it
	why   string        // after "because", why there are no boxes
	// whole: a box with less disk than the settings say was not enough for this round, so it waits for
	// one that has all of it. wanted is what the settings say, where a box has got less.
	whole  bool
	wanted int
	passed map[string]int // the least of each limit within which a check of this project has passed
	// For a step (steps.go): what people call the box, and whether it reaches only the hosts that are named.
	called string
	only   bool
	abroad []string // those of its hosts that are never in the network here
	who    string   // the connector for which it calls them, "" for a box that is for none
}

// within is what a round had of each limit: MB of memory and of disk, and seconds.
func (w Where) within() map[string]int {
	all := map[string]int{limitTime: int(w.limit / time.Second)}
	if w.Place == InBox {
		all[limitMemory], all[limitDisk] = w.MemoryMiB, w.DiskMiB
	}
	return all
}

// hits is what came out of a round that came to a limit that a person can raise. Where a check of this
// project has passed with no more than that, the change needs too much. Else the box can be too small for
// the project, and Agenity has chosen its size by the size of this computer.
func (w Where) hits(step, limit string, had int, words string) did {
	d := did{state: Red, step: step, words: capital(words) + ".", first: words, limit: limit, most: had, help: helpRaise}
	if most := map[string]int{limitMemory: w.Most, limitDisk: w.MostDisk}[limit]; most > 0 && had >= most && w.Kind != "" {
		d.help = w.site.reads().most
	}
	if passed := w.passed[limit]; passed == 0 || passed > had {
		d.state, d.first = Broke, ""
		d.words = capital(words) + ". No check of this project has passed within that yet, so nobody knows whether this change needs too much or the project needs more."
	}
	return d
}

// size says what a round may use, for the log.
func (w Where) size() string {
	if w.Place != InBox {
		return fmt.Sprintf("It may take %d minutes.", w.Minutes)
	}
	return fmt.Sprintf("It may use %d processors, %s of memory and %s of disk, and take %d minutes.", w.Cores, places.GB(w.MemoryMiB), places.GB(w.DiskMiB), w.Minutes)
}

var usualDisk = 10 << 10 // MB. Tests with real boxes take less

const (
	leastMemory, mostMemory = 2 << 10, 8 << 10 // MB, that Agenity chooses
	inCluster               = 4 << 10          // the same there
	leastDisk               = 3 << 10
	diskLeft                = 2 << 10 // MB, which the disk of the computer keeps
	mostAtOnce              = 4       // that Agenity chooses
)

// where says where the next round runs. It asks the place, so nobody calls it while mu is held.
func (r *Rounds) where(ctx context.Context) Where {
	r.mu.Lock()
	limits, boxed, lasts := r.kept.Settings.Limits, r.kept.Boxed, r.lasts()
	cores := r.kept.Settings.Cores
	noBox := ""
	if !boxed && time.Since(r.noBoxAt) < noBoxHolds {
		noBox = r.noBox
	}
	r.mu.Unlock()

	w := Where{Place: Beside, Limits: Limits{AtOnce: 1}, Minutes: int(lasts / time.Minute), limit: lasts, open: r.walls().Open()}
	at, away := r.chosen()
	waits := func(what waitsFor) Where {
		w.Place, w.Kind, w.site, w.waits, w.open = InBox, at.Kind, at, what, nil
		w.Words, w.Help = "The checks wait. "+what.words, strings.Replace(what.help, " under Connectors.", ".", 1)
		return w
	}
	if away.words != "" {
		return waits(away)
	}
	why := cmp.Or(r.NoSite, noEngine)
	if at.Boxes != nil {
		its := at.reads()
		is, err := at.facts(ctx)
		no, later := (*places.Refusal)(nil), false
		if errors.As(err, &no) {
			// Where boxes have worked, their engine comes back: this Agenity only began before it. And what
			// must not run beside Agenity waits also for the image to be built anew.
			later = no.Later || at.ID != "" || boxed && (no.Code == places.NotReached || r.wayOut())
		}
		leaks := err == nil && r.boxes.leaking(at)
		if err != nil && (no == nil || later) {
			help := its.help
			if no != nil && no.Code == places.NotPossible { // its words say what helps
				help = helpGoesOn
			}
			return waits(waitsFor{words: err.Error(), help: help})
		} else if leaks && at.ID != "" {
			return waits(noWallAt(at))
		} else if leaks {
			why = "this cluster does not keep a box from its network: it needs a network that holds a NetworkPolicy"
		} else if err != nil {
			why = lower(strings.TrimSuffix(err.Error(), "."))
		} else if noBox != "" && at.ID == "" && !r.wayOut() {
			why = its.noBox + ": " + noBox
		} else {
			in := r.inBox(at, is, limits)
			in.Minutes, in.limit = w.Minutes, w.limit
			if cores > 0 { // what was set for another place can be more than there is here
				in.Cores = min(cores, in.MostCores)
			}
			return in
		}
	}
	w.Words = "The checks run beside Agenity, one after the other, because " + why + "."
	w.Ran, w.why = "It ran beside Agenity, because "+why+".", why
	return w
}

// answersIn is how long a cluster somewhere else may take to say what it has. A line that somebody has cut
// is noticed later than that, and all other rounds wait meanwhile.
const answersIn = 10 * time.Second

func (s Site) facts(ctx context.Context) (places.Facts, error) {
	if s.ID == "" {
		return s.Facts(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, answersIn)
	defer cancel()
	return s.Facts(ctx)
}

// noWallAt is why no code of a change goes to a cluster that a person has chosen.
func noWallAt(at Site) waitsFor {
	return waitsFor{words: "The cluster " + at.Name + " does not keep a box from its network, so no check runs there.", help: helpWall}
}

// noBoxHolds is how long nobody tries a box again where none has ever started. Where one has, the rounds
// wait for the next one, and so they do in a cluster that a person has chosen.
const noBoxHolds = time.Hour

// foreign: the boxes are in a computer of its own, as on a Mac. Tests change it.
var foreign = runtime.GOOS != "linux"

func (r *Rounds) inBox(at Site, is places.Facts, limits Limits) Where {
	memory, disk, cores := min(max(is.MemoryMiB/4, leastMemory), mostMemory), usualDisk, max(is.Cores/2, 1)
	limits.Tries = cmp.Or(limits.Tries, mostAtOnce) // what has no room waits, see tryRoom
	atOnce := func() int { return min(max(is.MemoryMiB/2/limits.MemoryMiB, 1), mostAtOnce) }
	if is.Each { // it is what one box can have, and what all have together the cluster says at each
		memory, cores, atOnce = inCluster, max(is.Cores, 1), func() int { return 2 }
	}
	if is.MemoryMiB > 0 {
		memory = min(memory, is.MemoryMiB)
	}
	if is.DiskMiB > 0 {
		disk = min(disk, is.DiskMiB)
	}
	limits.MemoryMiB, limits.DiskMiB = cmp.Or(limits.MemoryMiB, memory), cmp.Or(limits.DiskMiB, disk)
	if is.MemoryMiB > 0 { // what was set for another place can be more than there is here
		limits.MemoryMiB = min(limits.MemoryMiB, is.MemoryMiB)
	}
	if is.DiskMiB > 0 {
		limits.DiskMiB = min(limits.DiskMiB, is.DiskMiB)
	}
	limits.AtOnce = cmp.Or(limits.AtOnce, atOnce())
	here := at.reads().here
	w := Where{Place: InBox, Kind: at.Kind, site: at, Limits: limits, Cores: cores, MostCores: max(is.Cores, 1), Most: is.MemoryMiB, MostDisk: is.DiskMiB, wall: is.Wall,
		Words: "Each check runs in a box of its own " + here + ".", Ran: "It ran in a box of its own " + here + "."}
	if at.ID != "" { // it stands at the ticket too, where others read it
		w.Ran = "It ran in a box of its own in the cluster " + at.Name + ", which was chosen for the checks."
	}
	if foreign && at.Kind == OnComputer {
		by := at.by().Name
		w.Words = "Each check runs in a box of its own, in the Linux computer that " + by + " keeps on this one. It has " + places.GB(is.MemoryMiB) +
			" of memory. How much of that is free nobody sees from here, so no check waits for it"
		if more := at.by().More; more != "" {
			w.Words += "; " + more + " gives it more"
		}
		w.Words += "."
		w.Ran = "It ran in a box of its own, in the Linux computer that " + by + " keeps on this one."
	}
	for _, what := range is.NotLimited {
		w.open = append(w.open, map[string]string{"cpu": "how much of the processor a check uses", "memory": "how much memory a check uses", "pids": "how many processes a check starts"}[what])
	}
	return w
}

func lower(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// freeMemory is what this computer can give now without taking it from anybody, false where nobody
// says it.
var freeMemory = func() (mib int, known bool) {
	if runtime.GOOS != "linux" { // there the boxes are in a computer of its own
		return 0, false
	}
	text, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	for line := range strings.Lines(string(text)) {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "MemAvailable:" {
			n, err := strconv.Atoi(f[1])
			return n >> 10, err == nil
		}
	}
	return 0, false
}

// room says why no round can begin now beside so many that run, nothing when one can. tries are the other
// boxes in which something runs: they have their memory too.
func (w Where) room(running int, tries ...int) waitsFor {
	switch {
	case w.waits.words != "":
		return w.waits
	case running >= w.AtOnce && w.AtOnce == 1:
		return waitsFor{words: "Another check runs, and here they run one after the other."}
	case running >= w.AtOnce:
		return waitsFor{words: fmt.Sprintf("%d checks run, and no more run at once.", running)}
	case w.Place == InBox && w.Kind == OnComputer: // a cluster knows itself what is free, see comes
		// What runs may still take all that it is allowed to.
		for _, n := range tries {
			running += n
		}
		if free, known := freeMemory(); known && free-running*w.MemoryMiB < w.MemoryMiB {
			beside, help := "", helpMemory
			if running > 0 {
				beside, help = ", which the checks that run may still take", ""
			}
			return waitsFor{words: fmt.Sprintf("A box may use %s of memory, and %s are free on this computer%s.", places.GB(w.MemoryMiB), places.GB(free), beside), help: help}
		}
	}
	return waitsFor{}
}

// ─── a box ───────────────────────────────────────────────────────

// box is where the steps of one round run.
type box interface {
	// run runs the program that runs the commands of a project. The error says that the box could not be built, or why it was ended.
	run(ctx context.Context, step string, args ...string) (ending, string, error)
	// breaks writes nonsense into source files, see breakAll.
	breaks(ctx context.Context, sources []string) (int, error)
	// reads has the beginning of each of these files that is there, by its name below the files of the commit.
	reads(ctx context.Context, names []string) (map[string][]byte, error)
	// lays writes files into its tree, or takes them away, see layAll.
	lays(ctx context.Context, files []laid) error
	// net is what the steps wanted of the network since the last time, as far as somebody looks.
	net() (refused, failed []string)
	close()
}

// errBoxGone is the end of a box in the middle of a step. The change can have done that.
var errBoxGone = errors.New("the box ended in the middle of it")

// waitsFor is an error that says what the round has to wait for, and what helps. Without help it is
// something that ends by itself: other checks, and each of them has its time.
type waitsFor struct{ words, help string }

func (w waitsFor) Error() string { return w.words }

// What the program in a container does when Agenity asks it, see container_linux.go.
const (
	boxFirst = "first" // the first process of the container
	boxTakes = "take"  // the commit, as a bundle of git
	boxStock = "stock" // the tools and packages that the main branch has fetched, see stock_linux.go
	boxPack  = "pack"  // the same, out of this box, or the folders and files that are named
	boxStep  = "step"  // a Spec
	boxBreak = "break" // the source files, see breakAll
	boxLay   = "lay"   // files, see layAll
	boxFree  = "free"  // how much room the disk has
	boxWall  = "wall"  // whether it reaches an address, see Site.Wall
	boxKind  = "kind"  // for which kind of processor its programs are, see stock.go
	boxKeeps = "keep"  // a file for a step of our own, see try_box.go
	boxKeys  = "keys"  // a Spec with keys: what an older image does not know runs nothing there
	boxReach = "reach" // a host, for a program of a step
)

// boxes are those that have a container.
type boxes struct {
	host *line.Host

	mu    sync.Mutex
	gates map[string]*gate     // by the ID of the order
	disk  map[string]int       // MB that each may still write, by the same
	leaks map[string]time.Time // by the ID of the Site: when a box there reached Site.Wall
	dial  dialers              // tests change it
	// frees ends a box that only waits for its agent, and is false when there is none: whoever works needs its disk.
	frees func() bool
}

// triesWall is after how long somebody looks again whether a cluster that a person has chosen keeps a box
// from its network: whoever runs it can have given it another network. Tests change it.
var triesWall = 10 * time.Minute

// leaking says whether a box there reaches what it must not reach. Agenity's own cluster is tried once.
func (b *boxes) leaking(at Site) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	when, is := b.leaks[at.ID]
	return is && (at.ID == "" || time.Since(when) < triesWall)
}

func newBoxes() (*boxes, error) {
	_, key, err := ed25519.GenerateKey(rand.Reader) // a box does not outlive this Agenity, so its key need not either
	if err != nil {
		return nil, err
	}
	host, err := line.NewHost(key)
	if err != nil {
		return nil, err
	}
	host.Most = 256
	b := &boxes{host: host, gates: map[string]*gate{}, disk: map[string]int{}, leaks: map[string]time.Time{}}
	go host.ServeHome(b)
	return b, nil
}

// ServeHTTP is all that a box can ask Agenity for: the way to a few hosts. The lines of the agents
// end elsewhere, so the tools of Agenity are not at the other end of this one at all.
func (b *boxes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id, _ := line.Caller(r.Context())
	b.mu.Lock()
	its := b.gates[id]
	b.mu.Unlock()
	if its == nil {
		http.Error(w, "This box is not open.", http.StatusForbidden)
		return
	}
	its.ServeHTTP(w, r)
}

// container is a box on a computer.
type container struct {
	of     *boxes
	at     Site
	id     string
	where  Where
	kits   kits.Set // of the project for which it is
	log    io.Writer
	locked bool
	wall   string // Site.Wall
	gate   *gate
	over   chan struct{} // the line that the place has handed over has ended
	// processor is the kind for which its programs are, as Go calls it.
	processor string
	browser   browser
}

// asksPlace is how often somebody looks whether the place still answers, while a box does not come.
var asksPlace = 30 * time.Second

// open starts a container and waits until its first process calls. A place can take minutes for that,
// when its disk is slow or it copies an image. So nobody counts to some number: it goes on until the
// container ends, the place does not answer any more, or ctx ends. says is told what a box in a cluster
// waits for.
func (b *boxes) open(ctx context.Context, at Site, job string, w Where, k kits.Set, hosts []string, log io.Writer, says func(waitsFor)) (*container, error) {
	id := job + "-" + strings.ToLower(rand.Text()[:8]) // the same job can come again
	c := &container{of: b, at: at, id: id, where: w, kits: k, log: log, wall: cmp.Or(at.Wall, w.wall), over: make(chan struct{}),
		gate: &gate{usual: k.Hosts(), own: hosts, abroad: w.abroad, who: w.who, only: w.only, dialer: b.dial}}
	b.mu.Lock()
	b.gates[id] = c.gate
	b.mu.Unlock()
	patience, ends := cmp.Or(at.Patience, time.Minute), (2*mostFetches+1)*time.Duration(w.Minutes+1)*time.Minute
	lasts := patience + ends
	if end, is := ctx.Deadline(); is {
		lasts = time.Until(end)
	}
	// The pass counts once, and as long as the box can still come. close takes it back.
	door := line.Door{To: cmp.Or(at.Door, "stdio"), As: id, Token: b.host.Invite(id, lasts), Key: b.host.Fingerprint()}
	fail := func(err error) (*container, error) {
		said, _ := at.Log(context.WithoutCancel(ctx), id)
		c.close()
		if said = strings.TrimSpace(said); said != "" {
			err = fmt.Errorf("%w: %s", err, said[max(0, len(said)-500):])
		}
		return nil, err
	}
	close(c.over) // until there is one
	began, err := at.Start(ctx, places.Order{
		ID: id, Name: cmp.Or(w.called, "a round of checks"), Job: true, CPUs: w.Cores, MemoryMiB: w.MemoryMiB, DiskMiB: w.DiskMiB, EndsAfter: ends,
		Arguments: []string{BoxCommand, boxFirst}, Settings: map[string]string{line.Variable: door.String()},
	})
	if err != nil {
		return fail(err)
	}
	if place, is := at.Boxes.(hands); is {
		conn, no := place.Line(id)
		if no != nil {
			return fail(no)
		}
		c.over = make(chan struct{})
		go func() { defer close(c.over); _ = b.host.Serve(onceItSpeaks(conn)) }()
		err = b.calls(ctx, at, id, c.over)
	} else {
		err = b.comes(ctx, at, id, patience, began, says)
	}
	if ctx.Err() != nil {
		if err = context.Cause(ctx); errors.Is(err, errLimit) {
			err = fmt.Errorf("%w within %s", errNoStart, inWords(lasts))
		}
	}
	if err != nil {
		return fail(err)
	}
	return c, nil
}

// errNoStart: the place did not bring the box about. Nothing of the change has run then.
var errNoStart = errors.New("the box did not start")

// onceItSpeaks is the line of a container that waits for its first word before anybody asks for one. The
// other side has a few seconds for its handshake (internal/line), and they begin when it is there: what
// its engine needs to start it does not count.
func onceItSpeaks(conn net.Conn) net.Conn {
	from := bufio.NewReader(conn)
	_, _ = from.Peek(1) // what went wrong the next one who reads finds too
	return begun{conn, from}
}

// begun is a connection of which something may have been read already.
type begun struct {
	net.Conn
	from *bufio.Reader
}

func (b begun) Read(p []byte) (int, error) { return b.from.Read(p) }

// calls waits for the call of a box whose line the place has handed over. over is the end of that line.
func (b *boxes) calls(ctx context.Context, at Site, id string, over <-chan struct{}) error {
	near, cancel := context.WithCancel(ctx)
	defer cancel()
	came := make(chan error, 1)
	go func() { _, err := b.host.Await(near, id); came <- err }()
	silent := make(chan error, 1)
	go func() {
		for {
			select {
			case <-near.Done():
				return
			case <-time.After(asksPlace):
			}
			if _, err := at.Facts(near); err != nil && near.Err() == nil {
				silent <- err
				return
			}
		}
	}()
	select {
	case err := <-came:
		return err
	case <-over: // it ended before it came
		knowsItsEnd(near, at, id)
		return errNoStart
	case err := <-silent:
		return waitsFor{words: err.Error(), help: at.reads().help}
	}
}

// knowsItsEnd waits until the place knows that a box has ended. Its line ends a moment earlier, and what it said
// last, which is why it did not start, can still be on the way then.
func knowsItsEnd(ctx context.Context, at Site, id string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for is := (places.Status{}); !is.State.Over(); {
		var err error
		if is, err = at.State(ctx, id, is); err != nil {
			return
		}
	}
}

// callsIn is how long a box that runs may take until it calls. Its first process gives up a little
// earlier and says why.
const callsIn = 2 * time.Minute

// comes waits for the call of a box in a cluster. Its place says meanwhile how it stands. Nothing of the
// change has run yet, so what a cluster does to a box until then is a reason to wait and nobody's fault:
// it has no room, the image is slow or cannot be fetched, the computer goes away.
func (b *boxes) comes(ctx context.Context, at Site, id string, patience time.Duration, is places.Status, says func(waitsFor)) error {
	near, cancel := context.WithCancel(ctx)
	defer cancel()
	came := make(chan error, 1)
	go func() { _, err := b.host.Await(near, id); came <- err }()
	news, lost := make(chan places.Status), make(chan error, 1)
	go func() {
		for now := (places.Status{}); !now.State.Over(); { // it can be over before anybody asks
			var err error
			if now, err = at.State(near, id, now); err != nil {
				lost <- err
				return
			}
			select {
			case news <- now:
			case <-near.Done():
			}
		}
	}()
	enough := time.NewTimer(patience)
	defer enough.Stop()
	var silent <-chan time.Time
	tired, wait := false, waitsFor{}
	for {
		switch is.State {
		case places.Waiting, places.Fetching:
			// What the cluster gives a reason for does not end by itself, and the reason says what helps.
			wait = waitsFor{words: is.Reason, help: helpGoesOn}
			if is.Reason == "" {
				wait = waitsFor{words: map[places.State]string{places.Waiting: "The box waits for a computer.", places.Fetching: "The computer of the cluster fetches the image of the box."}[is.State]}
			} else if is.State == places.Fetching {
				wait.help = helpImage
			}
			// Whoever stops an image that is on its way begins it anew, and it is never there.
			if tired && (is.State == places.Waiting || is.Reason != "") {
				return wait // the others may get what it cannot have
			}
			says(wait)
		case places.Stopping: // its cluster says next why
		default:
			says(waitsFor{})
			if silent == nil {
				silent = time.After(callsIn)
			}
		}
		select {
		case err := <-came:
			return err
		case <-enough.C:
			tired = true
		case is = <-news:
			switch {
			case is.State == places.Gone:
				return waitsFor{words: is.Reason + " The check begins again."}
			case is.State == places.Stopped && wait.words != "": // the longest that it may be there is over
				return wait
			case is.State.Over():
				return fmt.Errorf("%w: %s", errNoStart, cmp.Or(is.Reason, string(is.State)))
			}
		case err := <-lost:
			if places.CodeOf(err) == places.NotThere && ctx.Err() == nil {
				return waitsFor{words: "Somebody took the box away. The check begins again."}
			}
			return fmt.Errorf("%w: %w", errNoStart, err)
		case <-silent:
			if at.lost(ctx) {
				return waitsFor{words: "The line to the cluster " + at.Name + " broke. The check begins again.", help: at.reads().help}
			}
			return fmt.Errorf("%w: it runs and does not reach Agenity, as when a rule of the network is in the way", errNoStart)
		}
	}
}

// lost says that the line of a cluster somewhere else is down. With it end the lines of the boxes there,
// and that is no fault of theirs.
func (s Site) lost(ctx context.Context) bool {
	if s.ID == "" {
		return false
	}
	_, err := s.facts(ctx)
	return places.CodeOf(err) == places.NotReached
}

// asksAgain is after how long a place that does not answer is asked again to remove a box. Tests change it.
var asksAgain = 5 * time.Second

// stopsLater removes a box in a place that does not answer just now. It does not go on for long: a cluster
// somewhere else removes by itself what it has when nobody has called for a minute (pods.Alone), and what
// an earlier Agenity has left goes before the first box of the next one (Sweep).
func (s Site) stopsLater(id string, pause time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for err := error(nil); ; {
		select {
		case <-ctx.Done():
			fmt.Fprintf(os.Stderr, "delivery: a box was not removed: %v\n", err)
			return
		case <-time.After(pause):
		}
		if err = s.Stop(ctx, id); places.CodeOf(err) != places.NotReached {
			return
		}
	}
}

// errNoLine: see lost.
var errNoLine = errors.New("the line to its cluster broke")

// Door is where the boxes of a cluster call. It is for a port of its own: the code of a change can
// call there too, so nothing else is behind it.
func (r *Rounds) Door() http.Handler {
	mux := http.NewServeMux()
	if r.boxes != nil {
		mux.Handle("GET "+DoorPath, r.boxes.host)
	}
	return mux
}

// Serve takes the line of a box that somebody has passed on (line.Post), as Door takes one that called.
func (r *Rounds) Serve(conn net.Conn) {
	if r.boxes == nil {
		_ = conn.Close()
		return
	}
	_ = r.boxes.host.Serve(conn)
}

// DoorPath is the one address behind Door.
const DoorPath = "/box"

func (c *container) close() {
	c.of.host.Drop(c.id)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := c.at.Stop(ctx, c.id); places.CodeOf(err) == places.NotReached {
		go c.at.stopsLater(c.id, asksAgain)
	} else if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: a box was not removed: %v\n", err)
	}
	<-c.over
	c.of.mu.Lock()
	delete(c.of.gates, c.id)
	delete(c.of.disk, c.id)
	c.of.mu.Unlock()
}

// call runs one of our own programs in the box. said is what it says itself when it did not end
// with 0.
func (c *container) call(ctx context.Context, in io.Reader, out io.Writer, verb string, args ...string) (code int, said string, err error) {
	err = c.of.host.Run(ctx, c.id, line.Command{Argv: append([]string{"/proc/self/exe", BoxCommand, verb}, args...)}, in, out)
	var failed *line.Failed
	switch {
	case ctx.Err() != nil:
		return errNoBox, "", context.Cause(ctx)
	case errors.As(err, &failed):
		return failed.Code, failed.Said, nil
	case err != nil:
		return errNoBox, "", fmt.Errorf("%w (%v)", errBoxGone, err)
	}
	return 0, "", nil
}

// ended is what the place says of a box that is gone, the zero Status when it says nothing.
func (c *container) ended(ctx context.Context) places.Status {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var is places.Status
	for !is.State.Over() {
		now, err := c.at.State(ctx, c.id, is)
		if err != nil {
			return places.Status{}
		}
		is = now
	}
	return is
}

// asks is call for the verbs that answer something, or do something that has to work.
func (c *container) asks(ctx context.Context, in io.Reader, verb string, args ...string) (string, error) {
	var out strings.Builder
	return c.asksTo(ctx, in, &out, verb, args...)
}

func (c *container) asksTo(ctx context.Context, in io.Reader, out io.Writer, verb string, args ...string) (string, error) {
	code, said, err := c.call(ctx, in, out, verb, args...)
	if err == nil && code != 0 {
		_, err = readEnding(code, said)
		err = cmp.Or(err, fmt.Errorf("%s ended with %d", verb, code))
	}
	text := ""
	if answer, is := out.(*strings.Builder); is {
		text = answer.String()
	}
	return text, err
}

// holds tries the wall of the network, before a file of the change is in the box.
func (c *container) holds(ctx context.Context) error {
	if c.wall == "" {
		return nil
	}
	is, err := c.asks(ctx, nil, boxWall, c.wall)
	if err != nil || is == wallHolds {
		return err
	}
	c.of.mu.Lock()
	c.of.leaks[c.at.ID] = time.Now()
	c.of.mu.Unlock()
	if c.at.ID != "" {
		return noWallAt(c.at)
	}
	return waitsFor{words: "This cluster does not keep a box from its network, so the check runs beside Agenity."}
}

const wallHolds = "closed"

// free is how many MB the disk has free.
func (c *container) free(ctx context.Context) (mib int, err error) {
	free, err := c.asks(ctx, nil, boxFree)
	if err != nil {
		return 0, err
	}
	bytes, err := strconv.ParseInt(free, 10, 64)
	return int(bytes >> 20), err
}

// settles looks whether this box may take files of a change at all: its network has a wall, and the disk has room.
func (c *container) settles(ctx context.Context) error {
	if err := c.holds(ctx); err != nil {
		return err
	}
	for {
		free, err := c.free(ctx)
		if err != nil {
			return err
		}
		if err = c.reserves(free); err == nil || c.of.frees == nil || !c.of.frees() {
			return err
		}
	}
}

// fill hands the commit in.
func (c *container) fill(ctx context.Context, bundle, commit, main string) error {
	if err := c.settles(ctx); err != nil {
		return err
	}
	f, err := os.Open(bundle)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = c.asks(ctx, f, boxTakes, commit, main)
	return err
}

// reserves takes what this box may write out of what the disk has free. All boxes lie on one disk, and
// those that run may take what they were promised. What they have written of it counts twice then: it is
// not known here, and a round that waits a little longer is better than a full disk.
func (c *container) reserves(free int) error {
	c.of.mu.Lock()
	defer c.of.mu.Unlock()
	its, others := c.at.reads(), 0
	if c.where.Kind == OnComputer { // a cluster keeps for each box what it may write
		for _, mib := range c.of.disk {
			others += mib
		}
	}
	least, needs := min(leastDisk, c.where.DiskMiB), "a box needs at least %s"
	if c.where.whole {
		least, needs = c.where.DiskMiB, "this check needs a box that may write %s, because less was not enough"
	}
	has := free - diskLeft - others
	if has < least {
		wait := waitsFor{words: "The disk of " + its.computer + " has " + places.GB(free) + " free", help: its.disk}
		if others > 0 { // it will have more when they are over
			wait.words, wait.help = wait.words+", the checks that run may take up to "+places.GB(others), ""
		}
		wait.words += fmt.Sprintf(", and "+needs+". %s more stay free for all else.", places.GB(least), places.GB(diskLeft))
		return wait
	}
	if has < c.where.DiskMiB {
		c.where.wanted, c.where.DiskMiB = c.where.DiskMiB, has
		_, _ = fmt.Fprintf(c.log, "[no more than %s of disk are free for it now]\n", places.GB(has))
	}
	c.of.disk[c.id] = c.where.DiskMiB
	return nil
}

// promises notes how much this box may still write.
func (c *container) promises(mib int) {
	c.of.mu.Lock()
	defer c.of.mu.Unlock()
	c.of.disk[c.id] = mib
}

func (c *container) run(ctx context.Context, step string, args ...string) (ending, string, error) {
	out := &ends{to: c.log}
	spec := c.round(append([]string{c.kits.Starts.Stands()}, args...), "{box}/tree", step == stepTools)
	c.browser.goesInto(&spec, step)
	e, err := c.endsIn(ctx, nil, spec, out)
	return e, out.String(), err
}

// round is a step that runs code of the project, with the network of a box and in the folders of the project alone.
func (c *container) round(run []string, dir string, tools bool) Spec {
	env, read := c.kits.Keeps("{box}/cache"), []string(nil)
	if starts := c.kits.Starts; starts != nil {
		env = append(env, starts.Env(kits.Folders{Tree: "{box}/tree", Home: "{box}/home", Cache: "{box}/cache", Tools: "{box}/tools", Locked: c.locked})...)
		read = append(read, starts.Stands())
	}
	spec := Spec{
		Run: run, Dir: dir,
		Env: boxEnv("{box}/home", "{box}/tmp", "{box}/cache", append(env,
			"HTTPS_PROXY=http://{proxy}", "HTTP_PROXY=http://{proxy}", "https_proxy=http://{proxy}", "http_proxy=http://{proxy}",
			"NO_PROXY=localhost,127.0.0.1,::1", "no_proxy=localhost,127.0.0.1,::1", "NODE_USE_ENV_PROXY=1")...),
		Write:  []string{"{box}/tree", "{box}/home", "{box}/tmp", "{box}/cache", "/tmp", "/var/tmp", "/run"}, // all of them in this box alone
		Read:   read,
		Folder: "{box}", Most: int64(c.where.DiskMiB) << 20, Left: int64(diskLeft) << 20, Memory: int64(c.where.MemoryMiB) << 20,
	}
	if tools { // only there: the checks do not change the tools
		spec.Write = append(spec.Write, "{box}/tools")
	} else {
		spec.Read = append(spec.Read, "{box}/tools")
	}
	return spec
}

// endsIn is doesUntil, and asks the place how a box ended that is gone.
func (c *container) endsIn(ctx context.Context, enough <-chan struct{}, spec Spec, out io.Writer) (ending, error) {
	e, err := c.doesUntil(ctx, enough, spec, out)
	if errors.Is(err, errBoxGone) && !errors.Is(err, errNoLine) {
		// Some places end the whole container over a limit, and with it our program, which else says it.
		switch is := c.ended(ctx); {
		case is.Memory:
			return ending{Limit: limitMemory}, nil
		case is.Disk:
			return ending{Limit: limitDisk}, nil
		case is.State == places.Gone: // a change that fills the disk of its computer can do that too
			err = fmt.Errorf("%w: %s", errBoxGone, is.Reason)
		}
	}
	return e, err
}

func (c *container) breaks(ctx context.Context, sources []string) (int, error) {
	text, err := json.Marshal(sources)
	if err != nil {
		return 0, err
	}
	n, err := c.asks(ctx, strings.NewReader(string(text)), boxBreak)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(n)
}

func (c *container) lays(ctx context.Context, files []laid) error {
	text, err := json.Marshal(files)
	if err != nil {
		return err
	}
	_, err = c.asks(ctx, bytes.NewReader(text), boxLay)
	return err
}

func (c *container) net() (refused, failed []string) {
	refused, failed, came := c.gate.seen()
	if came > 1<<20 {
		_, _ = fmt.Fprintf(c.log, "[%d MB came over the network]\n", came>>20)
	}
	return refused, failed
}

// errTooMuch: the commits have more than a box may write.
var errTooMuch = errors.New("the commits of this branch and of the main one take too much")

// bundle writes the commit and the main branch into a file, each with its history and nothing else. The
// history can have what the newest commit has no more, so it has a limit of its own.
func (r *Rounds) bundle(ctx context.Context, w workplace, main string, most int) (file, commit string, err error) {
	ctx, cancel := context.WithTimeout(ctx, gitTakes)
	defer cancel()
	commit, err = r.git(ctx, w.tree, "rev-parse", "HEAD")
	if err != nil {
		return "", "", err
	}
	file = filepath.Join(w.tmp, "commit.bundle")
	args := []string{"bundle", "create", "-q", "-", "HEAD"}
	if ref := "refs/remotes/origin/" + main; r.is(ctx, w.tree, ref) {
		args = append(args, ref)
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", "", err
	}
	to := &upTo{to: f, left: int64(most) << 20}
	if err = errors.Join(r.gitTo(ctx, w.tree, to, args...), f.Close()); to.left < 0 {
		err = errTooMuch
	}
	return file, strings.TrimSpace(commit), err
}

func (r *Rounds) is(ctx context.Context, dir, ref string) bool {
	_, err := r.git(ctx, dir, "rev-parse", "-q", "--verify", ref+"^{commit}")
	return err == nil
}
