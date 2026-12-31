// Package neo4jd runs a Neo4j Community, unchanged and as the program of its own that it is, and keeps copies of its data
// (docs/adr/0061). This edition can be copied only while it stands still. So it is stopped once a day for as long as the copy
// takes, and Agenity follows the relations in its own database meanwhile.
package neo4jd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Settings say how.
type Settings struct {
	Start    []string // what starts it, and ends when it does
	Admin    string   // neo4j-admin
	Bolt     string   // where it answers
	Password string   // the file that has the password of its user neo4j
	Auth     string   // the file that is written for it, as it wants to have that

	Copies string        // the folder for the copies. None are made without one
	At     time.Duration // the time of the day for it, UTC
	Keeps  int           // so many
	Back   string        // the name of a copy that takes the place of what is there now. This happens once

	Say func(format string, a ...any)
}

const (
	database   = "neo4j" // the only one that this edition has for others. The other one has the password, which is given from outside
	named      = "2006-01-02T15-04-05Z"
	unfinished = ".part"
	wasBack    = "played-back" // a file in a copy
	stops      = 90 * time.Second
	longest    = time.Hour       // for a copy
	comes      = 5 * time.Minute // the most until it answers
	day        = 24 * time.Hour
)

// Server is one that runs.
type Server struct {
	Settings
	mu    sync.Mutex
	since time.Time // it is up. Zero while a copy is made
}

// Run runs it until ctx ends, or until it ends by itself: that is an error.
func (s *Server) Run(ctx context.Context) error {
	if err := s.password(); err != nil {
		return err
	}
	if s.Copies == "" {
		return s.serve(ctx, nil)
	}
	if err := s.playBack(ctx); err != nil {
		return err
	}
	for {
		have, err := s.have()
		if err != nil {
			return err
		}
		if n := len(have); n > 0 && time.Since(have[n-1]) > day+time.Hour { // it did not run at that time
			s.copies(ctx)
		}
		due := time.NewTimer(time.Until(next(time.Now(), s.At)))
		err = s.serve(ctx, due.C)
		due.Stop()
		if err != nil || ctx.Err() != nil {
			return err
		}
		s.copies(ctx)
	}
}

// next is the next time of a day after now.
func next(now time.Time, at time.Duration) time.Time {
	today := now.UTC().Truncate(day).Add(at)
	if !today.After(now) {
		return today.Add(day)
	}
	return today
}

// serve is over without an error when it was stopped: ctx ended, or a copy is due.
func (s *Server) serve(ctx context.Context, due <-chan time.Time) error {
	own, stop := context.WithCancel(ctx)
	defer stop()
	c := exec.CommandContext(own, s.Start[0], s.Start[1:]...)
	c.Env = append(os.Environ(), "NEO4J_AUTH_PATH="+s.Auth)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	c.Cancel, c.WaitDelay = func() error { return c.Process.Signal(syscall.SIGTERM) }, stops
	if err := c.Start(); err != nil {
		return fmt.Errorf("Neo4j does not start: %w", err)
	}
	s.up(time.Now())
	defer s.up(time.Time{})
	ended := make(chan error, 1)
	go func() { ended <- c.Wait() }()
	select {
	case err := <-ended:
		if ctx.Err() == nil {
			return fmt.Errorf("Neo4j ended by itself: %w", cmp.Or(err, errors.New("it gave no reason")))
		}
	case <-ctx.Done():
		<-ended
	case <-due:
		s.Say("Neo4j is stopped for the copy of the day")
		stop()
		<-ended
	}
	return nil
}

func (s *Server) up(since time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.since = since
}

// ServeHTTP says whether it is alive: it answers, or it has a reason not to.
func (s *Server) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	since := s.since
	s.mu.Unlock()
	if since.IsZero() || time.Since(since) < comes {
		return
	}
	c, err := net.DialTimeout("tcp", s.Bolt, 3*time.Second)
	if err != nil {
		http.Error(w, "Neo4j does not answer", http.StatusServiceUnavailable)
		return
	}
	c.Close()
}

// password writes it as Neo4j reads it at its first start.
func (s *Server) password() error {
	b, err := os.ReadFile(s.Password)
	if err != nil {
		return fmt.Errorf("the password for Neo4j cannot be read: %w", err)
	}
	is := strings.TrimSpace(string(b))
	if len(is) < 8 { // Neo4j refuses it, and says so with the password in it
		return errors.New("the password for Neo4j has fewer than 8 characters")
	}
	if err := os.WriteFile(s.Auth, []byte("neo4j/"+is), 0o600); err != nil {
		return fmt.Errorf("the password for Neo4j cannot be written: %w", err)
	}
	return nil
}

// have are the copies that ended, the oldest first.
func (s *Server) have() ([]time.Time, error) {
	all, err := os.ReadDir(s.Copies)
	if err != nil {
		return nil, fmt.Errorf("the folder of the copies: %w", err)
	}
	var have []time.Time
	for _, e := range all {
		if at, err := time.Parse(named, e.Name()); err == nil && e.IsDir() {
			have = append(have, at)
		}
	}
	slices.SortFunc(have, time.Time.Compare)
	return have, nil
}

// copies makes one, and takes the oldest away. Neo4j starts again also when it fails: the copies from before are still there.
func (s *Server) copies(ctx context.Context) {
	began := time.Now()
	name, err := s.copy(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.Say("no copy was made of Neo4j: %v", err)
		}
		return
	}
	s.Say("the copy %s of Neo4j was made in %s", name, time.Since(began).Round(time.Second))
	have, err := s.have()
	if err != nil {
		s.Say("%v", err)
		return
	}
	for _, old := range have[:max(0, len(have)-s.Keeps)] {
		if name := old.Format(named); name != s.Back {
			if err := os.RemoveAll(filepath.Join(s.Copies, name)); err != nil {
				s.Say("an old copy stays: %v", err)
			}
		}
	}
}

// copy makes one and says its name.
func (s *Server) copy(ctx context.Context) (name string, err error) {
	left, err := filepath.Glob(filepath.Join(s.Copies, "*"+unfinished)) // when it was cut off
	if err != nil {
		return "", err
	}
	for _, l := range left {
		if err := os.RemoveAll(l); err != nil {
			return "", err
		}
	}
	name = time.Now().UTC().Format(named)
	to := filepath.Join(s.Copies, name)
	if err := os.Mkdir(to+unfinished, 0o700); err != nil {
		return "", err
	}
	if err := s.admin(ctx, "dump", database, "--to-path="+to+unfinished); err != nil {
		return "", errors.Join(err, os.RemoveAll(to+unfinished))
	}
	return name, os.Rename(to+unfinished, to)
}

// playBack puts a copy in the place of what is there now, and makes a copy of that first.
func (s *Server) playBack(ctx context.Context) error {
	if s.Back == "" {
		return nil
	}
	if _, err := time.Parse(named, s.Back); err != nil {
		return fmt.Errorf("%q is not the name of a copy: it is like %s", s.Back, named)
	}
	from := filepath.Join(s.Copies, s.Back)
	if _, err := os.Stat(from); err != nil {
		return fmt.Errorf("the copy that is to be played back: %w", err)
	}
	was := filepath.Join(from, wasBack)
	if _, err := os.Stat(was); err == nil {
		return nil // it was, and Neo4j has gone on since
	}
	s.copies(ctx)
	if err := s.admin(ctx, "load", database, "--from-path="+from, "--overwrite-destination=true"); err != nil {
		return fmt.Errorf("the copy %s cannot be played back: %w", s.Back, err)
	}
	s.Say("the copy %s was played back", s.Back)
	return os.WriteFile(was, nil, 0o600)
}

func (s *Server) admin(ctx context.Context, args ...string) error {
	ctx, end := context.WithTimeout(ctx, longest)
	defer end()
	c := exec.CommandContext(ctx, s.Admin, append([]string{"database"}, args...)...)
	c.Cancel, c.WaitDelay = func() error { return c.Process.Signal(syscall.SIGTERM) }, 10*time.Second
	out, err := c.CombinedOutput()
	if err != nil {
		return fmt.Errorf("neo4j-admin database %s: %w: %s", args[0], err, strings.TrimSpace(string(out[max(0, len(out)-2000):])))
	}
	return nil
}
