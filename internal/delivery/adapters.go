package delivery

import (
	"archive/tar"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/steps"
)

// An adapter that did not come with Agenity runs in a box of its own, as a step with a key does (docs/adr/0077). The box
// reaches the hosts that the file of the connector names and no other one. It stays for a while, because a voice is asked
// for every sentence, and it is never that of another connector or of another version.

// Adapters starts them. It is a connectors.Runner.
type Adapters struct {
	Boxes  StepBoxes
	Limits limits.Reads

	mu    sync.Mutex
	pools map[string]*adapterPool // by the folder of the connector, and its hosts
	slots chan struct{}           // as many as run at once
}

const (
	adapterLasts = 40 * time.Minute // that a box is used at all: its place ends it after an hour
	mostSaid     = 33 << 20         // bytes of an answer, a little more than connectors takes
)

// adapterPool are the boxes of one connector.
type adapterPool struct {
	rest  []*adapterBox
	comes *comingBox    // the one that is on its way
	news  chan struct{} // closed when one rests again
}

type adapterBox struct {
	c     *container
	until time.Time
	goes  *time.Timer
}

type comingBox struct {
	over chan struct{}
	err  error
}

// Run is one call. Its time begins when its box is there.
func (a *Adapters) Run(ctx context.Context, c connectors.Call) (connectors.Done, error) {
	a.mu.Lock()
	if a.pools == nil {
		a.pools = map[string]*adapterPool{}
	}
	if most := a.Limits.Of("", limits.CallsAtOnce); cap(a.slots) != most { // a person has changed it: what runs already ends beside the new ones
		a.slots = make(chan struct{}, most)
	}
	slots := a.slots
	a.mu.Unlock()
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return connectors.Done{}, context.Cause(ctx)
	}
	key := strings.Join(slices.Concat([]string{c.Connector, c.Sum}, c.Reaches, []string{"abroad"}, c.Abroad), " ")
	for again := true; ; again = false {
		b, used, err := a.takes(ctx, key, c)
		if err != nil {
			return connectors.Done{}, err
		}
		d, err := b.does(ctx, c)
		if err != nil || d.Late || len(d.Refused)+len(d.Inside) > 0 { // what it did there nobody knows, so nobody else gets this box
			go b.c.close()
		} else {
			a.rests(key, b)
		}
		if again && used && errors.Is(err, errBoxGone) && ctx.Err() == nil { // its computer took it away meanwhile
			continue
		}
		return d, err
	}
}

// takes finds a box that rests, or waits for a new one. used says that it is an older one.
func (a *Adapters) takes(ctx context.Context, key string, c connectors.Call) (b *adapterBox, used bool, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for began := false; ; {
		p := a.pools[key]
		if p == nil {
			p = &adapterPool{news: make(chan struct{})}
			a.pools[key] = p
		}
		for len(p.rest) > 0 {
			b, p.rest = p.rest[len(p.rest)-1], p.rest[:len(p.rest)-1]
			if b.goes.Stop() {
				return b, !began, nil
			}
		}
		if p.comes == nil {
			p.comes, began = &comingBox{over: make(chan struct{})}, true
			go a.brings(context.WithoutCancel(ctx), key, p, c) // also when nobody waits any more: the next call needs it
		}
		comes, news := p.comes, p.news
		a.mu.Unlock()
		select {
		case <-news:
		case <-comes.over:
		case <-ctx.Done():
			err = context.Cause(ctx)
		}
		a.mu.Lock()
		if err != nil {
			return nil, false, err
		}
		select {
		case <-comes.over:
			if comes.err != nil {
				return nil, false, comes.err
			}
		default:
		}
	}
}

func (a *Adapters) brings(ctx context.Context, key string, p *adapterPool, c connectors.Call) {
	b, err := a.opens(ctx, c)
	if err == nil {
		a.rests(key, b)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p.comes.err = err
	close(p.comes.over)
	p.comes = nil
}

// rests keeps a box for the next call, until nobody has come for a while.
func (a *Adapters) rests(key string, b *adapterBox) {
	a.mu.Lock()
	defer a.mu.Unlock()
	left := time.Until(b.until)
	p := a.pools[key]
	if p == nil || left <= 0 {
		go b.c.close()
		return
	}
	b.goes = time.AfterFunc(min(left, a.Limits.Long("", limits.CallRests)), func() {
		a.mu.Lock()
		p.rest = slices.DeleteFunc(p.rest, func(o *adapterBox) bool { return o == b })
		a.mu.Unlock()
		b.c.close()
	})
	p.rest = append(p.rest, b)
	close(p.news)
	p.news = make(chan struct{})
}

// Close ends the boxes that rest.
func (a *Adapters) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.pools {
		for _, b := range p.rest {
			if b.goes.Stop() {
				go b.c.close()
			}
		}
	}
	a.pools = map[string]*adapterPool{}
}

// wayOfAdapter: a person has said yes to the hosts of a connector, so its adapter takes the way out to them. No other box does.
type wayOfAdapter struct {
	who    string
	abroad []string
}

// opens brings a box with the folder of the connector in it, and with no account.
func (a *Adapters) opens(ctx context.Context, c connectors.Call) (*adapterBox, error) {
	s := a.Boxes
	select { // what an earlier Agenity has left goes first, see StepBoxes.Do
	case <-s.Rounds.cleaned:
	case <-time.After(stepOpens):
		return nil, errors.New("Agenity still tidies up what it left the last time")
	}
	if s.Rounds.Site.Boxes == nil {
		return nil, errors.New("It runs only in a container of its own, and this Agenity cannot start one: " + lower(orNoPodman(s.Rounds.NoSite)))
	}
	job := steps.Job{ID: "adapter-" + strings.ToLower(rand.Text()[:8]), Limit: 4 * time.Minute} // its place ends it after 13 times as long and a little
	own := filepath.Join(s.Rounds.Dir, "steps", atWork+job.ID)
	defer sweep(own)
	if err := os.MkdirAll(own, 0o700); err != nil {
		return nil, err
	}
	folder := filepath.Join(own, "connector.tar.zst")
	if err := packs(folder, c.Files, c.Program); err != nil {
		return nil, err
	}
	hosts := c.Reaches
	if hosts == nil {
		hosts = []string{} // nil would be those of the checks
	}
	box, err := s.opens(ctx, job, "the adapter of "+c.Connector, hosts, a.Limits.Of("", limits.CallMemory), io.Discard, wayOfAdapter{c.Connector, c.Abroad})
	if err != nil {
		return nil, err
	}
	if err := s.equips(ctx, box, job, folder); err != nil {
		box.close()
		return nil, err
	}
	return &adapterBox{c: box, until: time.Now().Add(adapterLasts)}, nil
}

func orNoPodman(why string) string {
	if why == "" {
		return "there is no podman on this computer."
	}
	return strings.TrimRight(why, ".") + "."
}

// runsAdapter is the program of the box. Nothing of the call before is there: it can have been for another account, or for
// one that is gone. What the adapter says beside its answer is only of use when it has none, and then it takes the place
// of the answer.
const runsAdapter = `cd "$HOME" || exit 125
shopt -s dotglob nullglob
left=("$HOME"/* "$TMPDIR"/* "$XDG_CACHE_HOME"/*)
if [ "${#left[@]}" != 0 ]; then
  chmod -R u+rwX "${left[@]}" 2>/dev/null
  rm -rf -- "${left[@]}" || exit 125
fi
"$WORK/connector/$AGENITY_ADAPTER" <"$AGENITY_REQUEST" 2>"$TMPDIR/said"
code=$?
[ "$code" != 125 ] || code=1
[ "$code" = 0 ] || { echo; tail -c 2000 "$TMPDIR/said"; }
exit "$code"
`

// does is one call in this box.
func (b *adapterBox) does(ctx context.Context, c connectors.Call) (d connectors.Done, err error) {
	set := map[string][]byte{"AGENITY_ADAPTER": []byte(c.Program)}
	for name, is := range c.Env {
		set[name] = []byte(is)
	}
	where, out := b.c.where, &firstOf{left: mostSaid}
	near, end := context.WithTimeoutCause(ctx, c.Limit, errLimit)
	defer end()
	e, err := b.c.doesBy(near, nil, boxKeys, Spec{
		Run: []string{"/bin/bash", "--noprofile", "--norc", "{keep}/" + programFile}, Dir: "{box}/home",
		Env: boxEnv("{box}/home", "{box}/tmp", "{box}/cache", "HTTPS_PROXY=http://{proxy}", "https_proxy=http://{proxy}",
			"NO_PROXY=localhost,127.0.0.1,::1", "no_proxy=localhost,127.0.0.1,::1", "WORK={box}/tree"),
		Set: set, Keep: map[string][]byte{programFile: []byte(runsAdapter), "request": c.Body}, KeepAs: map[string]string{"AGENITY_REQUEST": "request"},
		Write: []string{"{box}/home", "{box}/tmp", "{box}/cache"}, Read: []string{"{box}/tree", "{box}/" + safety.Folder, "{self}"},
		Folder: "{box}", Most: int64(where.DiskMiB) << 20, Left: int64(diskLeft) << 20, Memory: int64(where.MemoryMiB) << 20,
	}, out)
	d = connectors.Done{Out: []byte(out.String()), Code: e.Code}
	d.Refused, _, _ = b.c.gate.seen()
	d.Inside = b.c.gate.led()
	switch {
	case errors.Is(err, errLimit):
		d.Late = true
		return d, nil
	case ctx.Err() != nil:
		return d, context.Cause(ctx)
	case err != nil:
		return d, fmt.Errorf("its box is gone: %w", err)
	case d.Code == 125: // it is not empty any more, so the next call gets another one
		return d, errBoxGone
	}
	if d.Code != 0 {
		d.Says = out.String()[strings.LastIndex(strings.TrimRight(out.String(), "\n"), "\n")+1:]
	}
	if e.Limit != "" {
		d.Code, d.Says = max(d.Code, 1), "It came to the limit of its box: "+e.Limit+"."
	}
	return d, nil
}

// packs writes the folder of a connector as a box takes it. Only its adapter can be started.
func packs(file string, files connectors.Files, adapter string) error {
	if err := files.Check(); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	small, err := zstd.NewWriter(f)
	if err != nil {
		return errors.Join(err, f.Close())
	}
	all, made := tar.NewWriter(small), map[string]bool{}
	var folder func(dir string) error
	folder = func(dir string) error {
		if made[dir] || dir == "." {
			return nil
		}
		made[dir] = true
		return errors.Join(folder(path.Dir(dir)), all.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: dir + "/", Mode: 0o755}))
	}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		at, mode := "tree/connector/"+p, int64(0o644)
		if p == adapter {
			mode = 0o755
		}
		err = errors.Join(err, folder(path.Dir(at)), all.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: at, Mode: mode, Size: int64(len(files[p])), ModTime: time.Unix(0, 0)}))
		if err == nil {
			_, err = all.Write(files[p])
		}
	}
	return errors.Join(err, all.Close(), small.Close(), f.Close())
}
