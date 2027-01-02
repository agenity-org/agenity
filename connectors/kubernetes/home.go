package kubernetes

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/agenity-org/agenity/connectors/kubernetes/pods"
	"github.com/agenity-org/agenity/internal/line"
)

// callsHome is this program in a cluster whose Agenity is somewhere else. It calls, so no port is open
// to the outside: it takes its orders over that line, and passes on the lines of the Pods beside it.
// docs/adr/0045-a-cluster-of-your-own-calls-its-agenity.md
func (c *starter) callsHome(ctx context.Context, cluster *pods.Cluster, p *pods.Pods) error {
	door, err := line.TakeDoor()
	if err != nil {
		return err
	}
	here, wall, err := addressHere(ctx, c.here, c.listen)
	if err != nil {
		return err
	}
	// First the key is kept, then it is shown: the token of the door counts once.
	key, err := cluster.Key(ctx, c.settings.Namespace, c.key)
	if err != nil {
		return err
	}
	post := &line.Post{
		Door: door, Key: key, Dial: c.Dial(door, key), Say: log.Printf,
		Orders: (&pods.Handler{Pods: p, Door: here, Wall: wall, Version: c.Version(), Token: line.Sum(door.Token)}).OverLine(),
	}
	p.Alone(post.Away)
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	ended := make(chan error, 3)
	for at, handler := range map[string]http.Handler{c.pass: passes(post), c.listen: health(p, post)} {
		s := &http.Server{Addr: at, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
		defer context.AfterFunc(ctx, func() { _ = s.Close() })()
		go func() { ended <- s.ListenAndServe() }()
	}
	go func() { ended <- post.Run(ctx) }()
	log.Printf("Agenity is at %s, and starts its Pods in %s. They call at %s", line.Address(door.To), c.settings.Namespace, here)
	if err := <-ended; ctx.Err() == nil {
		return err
	}
	return nil
}

// passes is where the Pods beside this program call: an agent at one door, the box of a round at the
// other. Who they are says their own line, at the other end of it.
func passes(post *line.Post) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /"+doorOfAgents, post.ServePost(doorOfAgents))
	mux.Handle("GET /"+doorOfBoxes, post.ServePost(doorOfBoxes))
	return mux
}

// The doors of an Agenity for what a cluster somewhere else passes on.
const (
	doorOfAgents = "line"
	doorOfBoxes  = "box"
)

// health says how this program is. It is ready when its line stands, so that whoever installs it sees
// that. It takes no orders.
func health(p *pods.Pods, post *line.Post) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {})
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, _ *http.Request) {
		_, synced := p.List()
		is, why := post.Stands()
		switch {
		case !synced:
			http.Error(w, "The cluster does not answer yet.", http.StatusServiceUnavailable)
		case !is:
			http.Error(w, why, http.StatusServiceUnavailable)
		default:
			_, _ = io.WriteString(w, "The line to Agenity stands.\n")
		}
	})
	return mux
}

// addressHere is where the Pods of this cluster reach this program, by its number: the box of a round
// asks nobody for a name. wall is the port of health at the same number, which no box may reach.
func addressHere(ctx context.Context, here, listen string) (door, wall string, err error) {
	at, err := url.Parse(here)
	if err != nil || at.Scheme != "ws" || at.Port() == "" {
		return "", "", fmt.Errorf("--here is %q and has to be ws://<service>:<port>", here)
	}
	_, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", "", fmt.Errorf("--listen: %w", err)
	}
	var numbers []string
	for try := range 10 { // a new Service has its name a little later
		if numbers, err = net.DefaultResolver.LookupHost(ctx, at.Hostname()); err == nil && len(numbers) > 0 {
			return "ws://" + net.JoinHostPort(numbers[0], at.Port()), net.JoinHostPort(numbers[0], port), nil
		}
		select {
		case <-ctx.Done():
			return "", "", ctx.Err()
		case <-time.After(time.Duration(try+1) * 200 * time.Millisecond):
		}
	}
	return "", "", errors.Join(fmt.Errorf("nobody knows %s in this cluster", at.Hostname()), err)
}
