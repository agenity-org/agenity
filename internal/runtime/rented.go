package runtime

import (
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/register"
)

// rented starts programs on computers that a person rents at a connector, with a graphics card. Never
// an agent: docs/adr/0008-programs-run-in-places.md. Each minute costs, so what is ordered here
// is also stopped here: with the choice, with the daemon, and what a daemon that crashed has
// left behind by the next one.
type rented struct{ r *Runtime }

const (
	rentedPort  = 8080
	rentedPause = 2 * time.Second // between two questions about a program, growing
	stopTime    = 8 * time.Second // the daemon waits so long at its end
)

// at is where a program is ordered, with the account of now. A program is stopped with the account
// that ordered it, also when the person has taken that one out of Agenity.
func (rented) at(o register.ProgramOrder) (*connectors.Computers, error) {
	at, err := connectors.Here.Place(o.At, o.On, o.From, true)
	if err != nil {
		return nil, err
	}
	if r, is := at.Place.(*places.Remote); is {
		r.Pause = rentedPause
	}
	return at, nil
}

func (g rented) missing(_ string, o register.ProgramOrder) string { return g.answers(o).why }

// key is the account with which a program is ordered, "" without one.
func (g rented) key(o register.ProgramOrder) string {
	return g.r.KeyOf(o.Account, connectors.Here.ToPlace(o.At, o.On, o.From))
}

// answers says whether one can order there now. The answer counts for a while.
func (g rented) answers(o register.ProgramOrder) voiceAnswer {
	return g.r.askedOnce(o.At+"\n"+o.From+"\nprograms\n"+g.key(o), func(ctx context.Context) (a voiceAnswer) {
		at, err := g.at(o)
		if err == nil {
			_, err = at.List(ctx) // without a key it says whether it is there
		}
		if err != nil {
			a.why, a.key = err.Error(), places.CodeOf(err) == places.NoAccount
		}
		return a
	})
}

// name is that of a program in the person's workspace, where other Agenities may have some too,
// on other computers in a folder of the same name. So its last part is made up once and kept.
func (g rented) name(program string) (string, error) {
	g.r.voice.rentMu.Lock()
	defer g.r.voice.rentMu.Unlock()
	path := filepath.Join(g.r.stateDir, "programs", "rented-as")
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(b) == 0 {
		b = []byte(strings.ToLower(rand.Text()[:8]))
		if err = os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
			err = os.WriteFile(path, b, 0o600)
		}
	}
	if err != nil { // without it nobody would find the program again
		return "", err
	}
	return "agenity-" + program + "-" + strings.TrimSpace(string(b)), nil
}

// clear stops what is left of a program.
func (g rented) clear(ctx context.Context, at places.Place, name string) error {
	all, err := at.List(ctx)
	if err != nil {
		return err
	}
	for _, p := range all {
		if p.Name == name && !p.State.Over() && p.State != places.Stopping {
			err = errors.Join(err, at.Stop(ctx, p.ID))
		}
	}
	return err
}

// leftovers stops what an earlier daemon has left of a program that nobody wants now.
func (g rented) leftovers(ctx context.Context, program string, o register.ProgramOrder) {
	if g.key(o) == "" {
		return
	}
	at, wrong := g.at(o)
	if name, err := g.name(program); err == nil && wrong == nil {
		_ = g.clear(ctx, at, name) // the next start of the daemon tries again
	}
}

func (g rented) start(ctx context.Context, program string, o register.ProgramOrder) (*RunningProgram, error) {
	at, err := g.at(o)
	if err != nil {
		return nil, err
	}
	name, err := g.name(program)
	if err != nil {
		return nil, err
	}
	if err := g.clear(ctx, at, name); err != nil {
		return nil, err
	}
	order := places.Order{
		ID: program + "-" + strings.ToLower(rand.Text()[:12]), Name: name, Image: o.Image, Processor: "amd64", CPUs: o.Cores,
		MemoryMiB: o.MemoryMiB, CardMemoryMiB: o.CardMemoryMiB, Stays: true, Internet: o.FetchesMiB > 0,
		Port: rentedPort, Ready: o.Ready, Settings: o.Env,
	}
	say := strings.NewReplacer("{host}", "0.0.0.0", "{port}", strconv.Itoa(rentedPort), "{cores}", strconv.Itoa(o.Cores))
	for _, a := range o.Args {
		order.Arguments = append(order.Arguments, say.Replace(a))
	}
	now, err := at.Start(ctx, order)
	if err != nil { // it may have been taken all the same: the answer got lost, or nobody waits for it
		ctx, cancel := context.WithTimeout(context.Background(), stopTime)
		defer cancel()
		_ = g.clear(ctx, at, name)
		return nil, err
	}

	id := now.ID // the watcher below writes now
	var mu sync.Mutex
	is := func() places.Status { mu.Lock(); defer mu.Unlock(); return now }
	where := func() (string, string) {
		address, account, _ := at.Reach(is()) // the watcher has looked at what is wrong
		return strings.TrimRight(address, "/"), account
	}
	why, ended := "", make(chan struct{})
	watch, quit := context.WithCancel(context.Background())
	go func() {
		defer close(ended)
		for !is().State.Over() {
			_, _, err := at.Reach(is())
			next := places.Status{}
			if err == nil {
				next, err = at.State(watch, id, is())
			}
			if err != nil {
				why = strings.TrimRight(err.Error(), ".") + "."
				return
			}
			mu.Lock()
			now = next
			mu.Unlock()
		}
		if why = is().Reason; why == "" {
			why = at.Name + " has ended its program."
		}
	}()
	return &RunningProgram{
		// The place says where the program answers, and that can be once it runs.
		At: where, Ended: ended,
		Why:   func() string { <-ended; return why },
		Waits: func() string { return rentedWords(at.Name, is()) },
		Stop: sync.OnceFunc(func() {
			ctx, cancel := context.WithTimeout(context.Background(), stopTime)
			defer cancel()
			for pause := 200 * time.Millisecond; at.Stop(ctx, id) != nil && ctx.Err() == nil; pause *= 2 {
				select {
				case <-time.After(pause):
				case <-ctx.Done():
				}
			}
			quit()
			<-ended
		}),
	}, nil
}

// rentedWords says what a program waits for, "" when it is ready.
func rentedWords(at string, s places.Status) string {
	switch s.State {
	case places.Ready:
		return ""
	case places.Fetching:
		return "A computer at " + at + " fetches the program. That takes some minutes."
	case places.Starting:
		return "It has a computer at " + at + ". It fetches its models there and starts."
	default:
		return strings.TrimSpace("It waits for a computer with a graphics card at " + at + ". " + s.Reason)
	}
}
