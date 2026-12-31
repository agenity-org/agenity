package delivery

import (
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
	"sync/atomic"
	"time"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
)

// Where a round runs: in a container of its own when a place takes it, else beside Agenity behind the
// walls of box.go. docs/adr/0039-each-round-has-a-box-of-its-own.md.

// Boxes is a place that gives each round a container: the podman of this computer (places.Podman) or
// the cluster of Agenity (places.Kubernetes).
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
	Kind string // OnComputer or InCluster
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
)

// what a person reads of each kind: what does not answer, where it is and why there, and whose disk it is.
var ofKind = map[string]struct{ name, here, disk string }{
	OnComputer: {"podman", "on this computer, because podman is here", "The disk of this computer"},
	InCluster:  {"the cluster", "in the cluster, because Agenity itself runs there", "The computer of the cluster that the box was on"},
}

// Limits are how much a box may use and how many there are at once. 0 is what Agenity chooses.
type Limits struct {
	MemoryMiB int `json:"memory_mib,omitempty"`
	DiskMiB   int `json:"disk_mib,omitempty"`
	AtOnce    int `json:"at_once,omitempty"`
}

// Settings are those of the person.
type Settings struct {
	Limits
	// Hosts are those that a box reaches besides the usual ones.
	Hosts []string `json:"hosts,omitempty"`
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
	// Most is the memory of this computer, or what a cluster gives one box. MostDisk is the same for the
	// disk, where somebody says it.
	Most     int `json:"most_mib,omitempty"`
	MostDisk int `json:"most_disk_mib,omitempty"`

	waits string   // why no round can begin now
	open  []string // what the code of a round reaches here, for a person
	wall  string   // Site.Wall, where the place says it
}

// size says what a round may use, for the log.
func (w Where) size() string {
	if w.Place != InBox {
		return fmt.Sprintf("It may take %d minutes.", w.Minutes)
	}
	return fmt.Sprintf("It may use %d processors, %s of memory and %s of disk, and take %d minutes.", w.Cores, places.GB(w.MemoryMiB), places.GB(w.DiskMiB), w.Minutes)
}

const (
	leastMemory, mostMemory = 2 << 10, 8 << 10 // MB, that Agenity chooses
	inCluster               = 4 << 10          // the same there
	usualDisk               = 10 << 10
	leastDisk               = 3 << 10
	diskLeft                = 2 << 10 // MB, which the disk of the computer keeps
	mostAtOnce              = 4       // that Agenity chooses
)

// where says where the next round runs. It asks the place, so nobody calls it while mu is held.
func (r *Rounds) where(ctx context.Context) Where {
	r.mu.Lock()
	limits := r.kept.Settings.Limits
	r.mu.Unlock()
	w := Where{Place: Beside, Limits: Limits{AtOnce: 1}, Minutes: int(r.Limit / time.Minute), open: WallsHere().Open()}
	why := cmp.Or(r.NoSite, "there is no podman on this computer")
	if r.Site.Boxes != nil {
		is, err := r.Site.Facts(ctx)
		if no := (*places.Refusal)(nil); err != nil && (!errors.As(err, &no) || no.Later) {
			w.Place, w.Kind, w.waits, w.open = InBox, r.Site.Kind, err.Error(), nil
			w.Words = "The checks wait for " + ofKind[r.Site.Kind].name + ", which does not answer now."
			return w
		} else if err == nil && r.boxes.leaks.Load() {
			why = "this cluster does not keep a box from its network: it needs a network that holds a NetworkPolicy"
		} else if err != nil {
			why = lower(strings.TrimSuffix(err.Error(), "."))
		} else {
			return r.inBox(is, limits)
		}
	}
	w.Words = "The checks run beside Agenity, one after the other, because " + why + "."
	w.Ran = "It ran beside Agenity, because " + why + "."
	return w
}

func (r *Rounds) inBox(is places.Facts, limits Limits) Where {
	memory, disk, cores := min(max(is.MemoryMiB/4, leastMemory), mostMemory), usualDisk, max(is.Cores/2, 1)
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
	limits.AtOnce = cmp.Or(limits.AtOnce, atOnce())
	here := ofKind[r.Site.Kind].here
	w := Where{Place: InBox, Kind: r.Site.Kind, Limits: limits, Cores: cores, Minutes: int(r.Limit / time.Minute), Most: is.MemoryMiB, MostDisk: is.DiskMiB, wall: is.Wall,
		Words: "Each check runs in a box of its own " + here + ".", Ran: "It ran in a box of its own " + here + "."}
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
	if runtime.GOOS != "linux" { // there podman is in a computer of its own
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

// room says why no round can begin now beside so many that run, "" when one can.
func (w Where) room(running int) string {
	switch {
	case w.waits != "":
		return w.waits
	case running >= w.AtOnce && w.AtOnce == 1:
		return "Another check runs, and here they run one after the other."
	case running >= w.AtOnce:
		return fmt.Sprintf("%d checks run, and no more run at once.", running)
	case w.Place == InBox && w.Kind == OnComputer: // a cluster knows itself what is free, see comes
		// What runs may still take all that it is allowed to.
		if free, known := freeMemory(); known && free-running*w.MemoryMiB < w.MemoryMiB {
			beside := ""
			if running > 0 {
				beside = ", which the checks that run may still take"
			}
			return fmt.Sprintf("A box may use %s of memory, and %s are free on this computer%s.", places.GB(w.MemoryMiB), places.GB(free), beside)
		}
	}
	return ""
}

// ─── a box ───────────────────────────────────────────────────────

// box is where the steps of one round run.
type box interface {
	// run runs mise. The error says that the box could not be built, or why it was ended.
	run(ctx context.Context, step string, args ...string) (ending, string, error)
	// breaks writes nonsense into source files, see breakAll.
	breaks(ctx context.Context, sources []string) (int, error)
	// net is what the steps wanted of the network since the last time. known is false where nobody
	// looks.
	net() (refused, failed []string, known bool)
	close()
}

// errBoxGone is the end of a box in the middle of a step. The change can have done that.
var errBoxGone = errors.New("the box ended in the middle of it")

// waitsFor is an error that says what the round has to wait for.
type waitsFor struct{ words string }

func (w waitsFor) Error() string { return w.words }

// What the program in a container does when Agenity asks it, see container_linux.go.
const (
	boxFirst = "first" // the first process of the container
	boxTakes = "take"  // the commit, as a bundle of git
	boxStock = "stock" // the tools and packages that the main branch has fetched, see stock_linux.go
	boxPack  = "pack"  // the same, out of this box
	boxStep  = "step"  // a Spec
	boxBreak = "break" // the source files, see breakAll
	boxFree  = "free"  // how much room the disk has
	boxWall  = "wall"  // whether it reaches an address, see Site.Wall
)

// boxes are those that have a container.
type boxes struct {
	host  *line.Host
	leaks atomic.Bool // one of them has reached Site.Wall

	mu    sync.Mutex
	gates map[string]*gate // by the ID of the order
	dial  dialers          // tests change it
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
	b := &boxes{host: host, gates: map[string]*gate{}}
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
	at     places.Place
	id     string
	where  Where
	log    io.Writer
	locked bool
	wall   string // Site.Wall
	gate   *gate
	over   chan struct{} // the line that the place has handed over has ended
}

// open starts a container and waits until its first process calls. says is told what it waits for.
func (b *boxes) open(ctx context.Context, at Site, job string, w Where, hosts []string, log io.Writer, says func(string)) (*container, error) {
	id := job + "-" + strings.ToLower(rand.Text()[:8]) // the same job can come again
	c := &container{of: b, at: at, id: id, where: w, log: log, wall: cmp.Or(at.Wall, w.wall), gate: &gate{own: hosts, dialer: b.dial}, over: make(chan struct{})}
	b.mu.Lock()
	b.gates[id] = c.gate
	b.mu.Unlock()
	patience, ends := cmp.Or(at.Patience, time.Minute), 3*time.Duration(w.Minutes+1)*time.Minute
	// The pass counts once, and as long as the box can still come. close takes it back.
	door := line.Door{To: cmp.Or(at.Door, "stdio"), As: id, Token: b.host.Invite(id, patience+ends), Key: b.host.Fingerprint()}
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
		ID: id, Name: "a round of checks", Job: true, CPUs: w.Cores, MemoryMiB: w.MemoryMiB, DiskMiB: w.DiskMiB, EndsAfter: ends,
		Arguments: []string{BoxCommand, boxFirst}, Settings: map[string]string{line.Variable: door.String()},
	})
	if err != nil {
		return fail(err)
	}
	if place, is := at.Boxes.(hands); is {
		conn, err := place.Line(id)
		if err != nil {
			return fail(err)
		}
		c.over = make(chan struct{})
		go func() { defer close(c.over); _ = b.host.Serve(conn) }()
	}
	if err := b.comes(ctx, at, id, patience, began, says); err != nil {
		return fail(err)
	}
	return c, nil
}

// callsIn is how long a box that runs may take until it calls. Its first process gives up a little
// earlier and says why.
const callsIn = 2 * time.Minute

// comes waits for the call of a box. Its place says meanwhile how it stands. Nothing of the change has
// run yet, so what a cluster does to a box until then is a reason to wait and nobody's fault: it has no
// room, the image is slow or cannot be fetched, the computer goes away.
func (b *boxes) comes(ctx context.Context, at Site, id string, patience time.Duration, is places.Status, says func(string)) error {
	near, cancel := context.WithCancel(ctx)
	defer cancel()
	came := make(chan error, 1)
	go func() { _, err := b.host.Await(near, id); came <- err }()
	news, lost := make(chan places.Status), make(chan error, 1)
	go func() {
		for now := is; !now.State.Over(); {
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
	tired, words := false, ""
	for {
		switch is.State {
		case places.Waiting, places.Fetching:
			words = cmp.Or(is.Reason, map[places.State]string{places.Waiting: "The box waits for a computer.", places.Fetching: "The computer of the cluster fetches the image of the box."}[is.State])
			// Whoever stops an image that is on its way begins it anew, and it is never there.
			if tired && (is.State == places.Waiting || is.Reason != "") {
				return waitsFor{words} // the others may get what it cannot have
			}
			says(words)
		case places.Stopping: // its cluster says next why
		default:
			says("")
			if silent == nil {
				silent = time.After(min(patience, callsIn))
			}
		}
		select {
		case err := <-came:
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			return err
		case <-enough.C:
			tired = true
		case is = <-news:
			switch {
			case is.State == places.Gone:
				return waitsFor{is.Reason + " The check begins again."}
			case is.State == places.Stopped && words != "": // the longest that it may be there is over
				return waitsFor{words}
			case is.State.Over():
				return fmt.Errorf("the box did not start: %s", cmp.Or(is.Reason, string(is.State)))
			}
		case err := <-lost:
			switch {
			case ctx.Err() != nil:
				return context.Cause(ctx)
			case places.CodeOf(err) == places.NotThere:
				return waitsFor{"Somebody took the box away. The check begins again."}
			}
			return fmt.Errorf("the box did not start: %w", err)
		case <-silent:
			if at.Door == "" {
				return errors.New("the box did not start: it did not call in time")
			}
			return errors.New("the box runs and does not reach Agenity, as when a rule of the network is in the way")
		}
	}
}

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
func (r *Rounds) Serve(conn net.Conn) { _ = r.boxes.host.Serve(conn) }

// DoorPath is the one address behind Door.
const DoorPath = "/box"

func (c *container) close() {
	c.of.host.Drop(c.id)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := c.at.Stop(ctx, c.id); err != nil {
		fmt.Fprintf(os.Stderr, "delivery: a box was not removed: %v\n", err)
	}
	<-c.over
	c.of.mu.Lock()
	delete(c.of.gates, c.id)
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
	code, said, err := c.call(ctx, in, &out, verb, args...)
	if err == nil && code != 0 {
		_, err = readEnding(code, said)
		err = cmp.Or(err, fmt.Errorf("%s ended with %d", verb, code))
	}
	return out.String(), err
}

// holds tries the wall of the network, before a file of the change is in the box.
func (c *container) holds(ctx context.Context) error {
	if c.wall == "" {
		return nil
	}
	is, err := c.asks(ctx, nil, boxWall, c.wall)
	if err == nil && is != wallHolds {
		c.of.leaks.Store(true)
		return waitsFor{"This cluster does not keep a box from its network, so the check runs beside Agenity."}
	}
	return err
}

const wallHolds = "closed"

// fill hands the commit in.
func (c *container) fill(ctx context.Context, bundle, commit, main string) error {
	if err := c.holds(ctx); err != nil {
		return err
	}
	free, err := c.asks(ctx, nil, boxFree)
	if err != nil {
		return err
	}
	bytes, err := strconv.ParseInt(free, 10, 64)
	if err != nil {
		return err
	}
	if has := int(bytes>>20) - diskLeft; has < c.where.DiskMiB {
		if has < min(leastDisk, c.where.DiskMiB) {
			return waitsFor{fmt.Sprintf("%s has %s free, and a box needs at least %s.", ofKind[c.where.Kind].disk, places.GB(int(bytes>>20)), places.GB(min(leastDisk, c.where.DiskMiB)+diskLeft))}
		}
		c.where.DiskMiB = has
	}
	f, err := os.Open(bundle)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = c.asks(ctx, f, boxTakes, commit, main)
	return err
}

func (c *container) run(ctx context.Context, step string, args ...string) (ending, string, error) {
	out := &ends{to: c.log}
	spec := Spec{
		Run: append([]string{"{mise}"}, args...), Dir: "{box}/tree",
		Env: boxEnv("{box}/home", "{box}/tmp", "{box}/cache", append(miseEnv("{box}/tree", "{box}/home", "{box}/cache", "{box}/tools", c.locked),
			"HTTPS_PROXY=http://{proxy}", "HTTP_PROXY=http://{proxy}", "https_proxy=http://{proxy}", "http_proxy=http://{proxy}",
			"NO_PROXY=localhost,127.0.0.1,::1", "no_proxy=localhost,127.0.0.1,::1", "NODE_USE_ENV_PROXY=1")...),
		Write:  []string{"{box}/tree", "{box}/home", "{box}/tmp", "{box}/cache", "/tmp", "/var/tmp", "/run"}, // all of them in this box alone
		Read:   []string{"{mise}"},
		Folder: "{box}", Most: int64(c.where.DiskMiB) << 20, Left: int64(diskLeft) << 20,
	}
	if step == stepTools { // only there: the checks do not change the tools
		spec.Write = append(spec.Write, "{box}/tools")
	} else {
		spec.Read = append(spec.Read, "{box}/tools")
	}
	text, err := json.Marshal(spec)
	if err != nil {
		return ending{Code: errNoBox}, "", err
	}
	in, stays := io.Pipe() // the step runs as long as this is open
	defer stays.Close()
	go func() { _, _ = stays.Write(append(text, '\n')) }()
	defer in.Close()
	code, said, err := c.call(ctx, in, out, boxStep)
	if errors.Is(err, errBoxGone) {
		// Some places end the whole container over a limit, and with it our program, which else says it.
		switch is := c.ended(ctx); {
		case is.Memory:
			return ending{Limit: limitMemory}, out.String(), nil
		case is.Disk:
			return ending{Limit: limitDisk}, out.String(), nil
		case is.State == places.Gone: // a change that fills the disk of its computer can do that too
			err = fmt.Errorf("%w: %s", errBoxGone, is.Reason)
		}
	}
	if err != nil {
		return ending{Code: code}, out.String(), err
	}
	e, err := readEnding(code, said)
	return e, out.String(), err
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

func (c *container) net() (refused, failed []string, known bool) {
	refused, failed, bytes := c.gate.seen()
	if bytes > 1<<20 {
		_, _ = fmt.Fprintf(c.log, "[%d MB came over the network]\n", bytes>>20)
	}
	return refused, failed, true
}

// bundle writes the commit and the main branch into a file, each with its history and nothing else.
func (r *Rounds) bundle(ctx context.Context, w workplace, main string) (file, commit string, err error) {
	ctx, cancel := context.WithTimeout(ctx, gitTakes)
	defer cancel()
	commit, err = r.git(ctx, w.tree, "rev-parse", "HEAD")
	if err != nil {
		return "", "", err
	}
	file = filepath.Join(w.tmp, "commit.bundle")
	args := []string{"bundle", "create", "-q", file, "HEAD"}
	if ref := "refs/remotes/origin/" + main; r.is(ctx, w.tree, ref) {
		args = append(args, ref)
	}
	_, err = r.git(ctx, w.tree, args...)
	return file, strings.TrimSpace(commit), err
}

func (r *Rounds) is(ctx context.Context, dir, ref string) bool {
	_, err := r.git(ctx, dir, "rev-parse", "-q", "--verify", ref+"^{commit}")
	return err == nil
}
