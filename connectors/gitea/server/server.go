// Package server is the Gitea that comes with Agenity: for whoever has no Git server of their own it runs beside Agenity, which makes the
// projects there and keeps the login of its administrator. Where agents run in containers of this computer it is a container too
// (container.go), and elsewhere the program of the image (program.go). Each of the two lays out its folder in a way of its own.
package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/gitserver"
	"github.com/agenity-org/agenity/internal/places"
)

// Kind is how it answers: connectors/gitea.
const Kind forge.Kind = "gitea"

// Server is the Gitea of one Agenity.
type Server struct {
	in gitserver.In

	mu     sync.Mutex // can be held for minutes: whoever needs the server waits for the one start
	cached *Login     // of the container, since it has answered
	run    *child     // the program while Agenity runs it
	pause  time.Duration

	// loginsMu guards the list of the logins and what is made of it at the server, one repository at a time. Who needs mu too takes that
	// one first.
	loginsMu sync.Mutex
}

// New is that of this Agenity. Nothing starts yet.
func New(in gitserver.In) *Server { return &Server{in: in, pause: FirstPause} }

func (s *Server) Kind() forge.Kind { return Kind }

// Here wants the program where no agent is in a container. A container shares the network of the agents, so Agenity has to be there too. A
// network that the person chose for the agents (CHEPHERD_CONTAINER_NETWORK) says nothing about that.
func (s *Server) Here(alone bool) bool {
	if alone {
		return Program() != ""
	}
	return besideAgents()
}

func (s *Server) Admin() gitserver.Admin {
	info, err := s.Load()
	if err != nil || info.AdminPass == "" {
		return gitserver.Admin{}
	}
	return gitserver.Admin{Address: info.CloneURLBase, User: info.AdminUser, Password: info.AdminPass}
}

func (s *Server) Runs() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.ensure()
	return err
}

// ensure starts it where it does not run. mu is held.
func (s *Server) ensure() (info *Login, err error) {
	if program := Program(); program != "" {
		info, err = s.ensureProgram(program)
	} else {
		info, err = s.ensureContainer()
	}
	return info, s.in.Went(err)
}

func (s *Server) Make(name string) (address string, made bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	info, err := s.Load()
	if err != nil {
		return "", false, err
	}
	if made, err = info.MakeRepository(name); made { // also where a project had this name before: its login is not for this one
		ctx, cancel := context.WithTimeout(context.Background(), oneLogin)
		defer cancel()
		_, err = s.MakeLogin(ctx, strings.ToLower(info.AdminUser+"/"+name))
	}
	return info.CloneURLForRepo(name), made, err
}

func (s *Server) Login(path string, itself bool) (user, token string, err error) {
	which := func(p Project) (string, string) {
		if itself {
			return p.Itself, p.ItselfToken
		}
		return p.User, p.Token
	}
	all, err := s.Projects()
	if err != nil {
		return "", "", err
	}
	if i := slices.IndexFunc(all, func(p Project) bool { return p.Path == path }); i >= 0 {
		if user, token := which(all[i]); token != "" {
			return user, token, nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), oneLogin)
	defer cancel()
	p, err := s.MakeLogin(ctx, path)
	if saidStatus(err, http.StatusNotFound) {
		return "", "", gitserver.ErrNone
	}
	user, token = which(p)
	return user, token, err
}

func (s *Server) Repositories(ctx context.Context) (names []string, err error) {
	all, err := asAdmin{ctx, s}.repositories()
	for _, one := range all {
		names = append(names, one.FullName)
	}
	return names, err
}

// Ours are both, since the container and the program have another one.
func (s *Server) Ours(owner string) bool { return owner == Owner || owner == AdminUser }

func (s *Server) Settle(ctx context.Context, logins bool) error {
	if logins {
		return s.settleProjects(ctx)
	}
	return s.settle(ctx)
}

// Before is in the folder of the container alone: a program is that of the image, and came with no earlier one.
func (s *Server) Before() (version, folder string) {
	if kept := s.kept(); onDisk(kept) {
		return s.writtenBy(), s.in.Outside(kept)
	}
	return "", ""
}

func (s *Server) Ends() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop()
}

// Rests removes its container, and no other one that has the same name.
func (s *Server) Rests() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop()
	if !besideAgents() || !containerExists() || !s.isOurs() {
		return nil
	}
	s.cached = nil
	if said := removeContainer(); containerExists() {
		return errors.New(said)
	}
	return nil
}

func besideAgents() bool { _, is := places.Beside(); return is }

// Process is that of the program, 0 while it does not run. Only tests look at it.
func (s *Server) Process() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return 0
	}
	return s.run.cmd.Process.Pid
}

// isOwn says that Agenity runs the server at an address itself. Whoever has its address from the file with the login of the
// administrator has said it. It answers with files of its own folder then, which no agent can read (docs/adr/0043).
func (s *Server) isOwn(address string) {
	discovery.Own(address, s.in.State, func(ctx context.Context) (path, text string, err error) {
		name, text := "agenity-"+strings.ToLower(rand.Text()), rand.Text()
		if Program() != "" {
			err = showsFile(s.Dir(), name, text)
		} else {
			err = showsInContainer(ctx, name, text)
		}
		return "/assets/" + name, text, err
	})
}

func onDisk(path string) bool { _, err := os.Lstat(path); return err == nil }

// writeWhole writes a file with a login in it: whole or not at all, also when the power fails.
func writeWhole(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

var colours = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]|[\x00-\x09\x0b-\x1f]")

// lastLine is the last line with text that a program printed.
func lastLine(said string) string {
	lines := strings.Split(colours.ReplaceAllString(said, ""), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return fmt.Sprintf("%.200s", line)
		}
	}
	return ""
}

// inFolder is an error without the path, which would say to a person where Agenity keeps what belongs to it.
func inFolder(err error) error {
	var at *os.PathError
	if errors.As(err, &at) {
		return fmt.Errorf("%s: %w", at.Op, at.Err)
	}
	return err
}
