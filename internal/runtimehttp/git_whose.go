package runtimehttp

import (
	"errors"
	"net/http"

	"github.com/agenity-org/agenity/internal/runtime"
)

// gitLeft is a Git account of somebody whom the first person takes out. Keep is what Agenity proposes: their own account
// goes with them, the App of an organization stays, and then it is the first person's.
type gitLeft struct {
	runtime.GitAccountUse
	Keep bool `json:"keep"`
}

const (
	gitStays = "keep"
	gitGoes  = "away"
)

func (s *Server) gitOf(person string) ([]gitLeft, error) {
	all := []gitLeft{}
	if person == s.People.First() { // they never leave
		return all, nil
	}
	uses, err := runtime.UseOfGitAccounts(s.rt.StateDir(), person)
	for _, use := range uses {
		all = append(all, gitLeft{use, use.Organization})
	}
	return all, err
}

// gitOfPerson says what somebody has connected and which projects live from it. The page asks before it takes them out.
func (s *Server) gitOfPerson(w http.ResponseWriter, r *http.Request) {
	if s.People == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": errPeopleOff.Error()})
		return
	}
	all, err := s.gitOf(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": all})
}

// leavesGit settles the Git accounts of somebody who is out, as the first person has said, or else as Agenity proposes. It
// has to come before PersonLeft, which makes the projects forget the accounts that are still theirs.
func (s *Server) leavesGit(person string, said map[string]string) error {
	if s.rt == nil {
		return nil
	}
	all, err := s.gitOf(person)
	for _, one := range all {
		stays := one.Keep
		if word := said[one.ID]; word != "" {
			stays = word == gitStays
		}
		if stays {
			err = errors.Join(err, s.rt.GitStays(one.ID, person))
		} else {
			err = errors.Join(err, s.disconnectGit(one.ID, person))
		}
	}
	return errors.Join(err, runtime.ForgetCommitName(s.rt.StateDir(), person))
}

// disconnectGit takes an account of a person out.
func (s *Server) disconnectGit(id, person string) error {
	if err := s.rt.DisconnectGit(id, person); err != nil {
		return err
	}
	s.discovery.Forget(id)
	return nil
}
