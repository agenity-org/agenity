package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/roles"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/skills"
)

// keepsRules opens what persons have set about how the agents work (docs/adr/0075). It is called before any agent comes back: its
// briefing says what holds. What they had set in the roles before those were rules is taken over once.
func keepsRules(rt *runtime.Runtime, repo persistence.RuleRepository, stateDir string) (*rules.Book, error) {
	book, err := rules.Open(context.Background(), repo)
	if err != nil {
		return nil, err
	}
	own, skills, err := roles.Before(stateDir)
	if err == nil && len(own)+len(skills) > 0 {
		err = book.TakesRoles(context.Background(), own, skills)
	}
	if err == nil {
		err = roles.Taken(stateDir)
	}
	if err != nil { // the files are still there for the next time
		fmt.Fprintf(os.Stderr, "[rules] the roles from before could not be taken over: %v\n", err)
	}
	rt.KeepRules(book)
	return book, nil
}

// rulesInRepositories are the copies of them that lie in the repositories of the projects.
func rulesInRepositories(rt *runtime.Runtime, book *rules.Book, stateDir string) *rules.Files {
	return (&rules.Files{
		Book: book, Projects: rt.ProjectNames, Repo: rt.RepoOf, Crew: rt.Crew, Roles: rt.RoleColumns,
		Skills: func() map[string]string {
			names := map[string]string{}
			if store, err := skills.NewStore(stateDir); err == nil {
				all, _ := store.List(skills.ListOpts{})
				for _, one := range all {
					names[one.ID] = one.Name
				}
			}
			return names
		},
		Set: board.Sets(stateDir), Remove: board.Removes(stateDir),
		Refused: func(err error) string {
			var no board.Refusal
			switch {
			case board.NeedsPull(err):
				return "The main branch of this repository takes nothing without a pull request, so the copy is not there."
			case errors.As(err, &no) && no.Status < 500:
				return no.Words
			}
			return ""
		},
	}).Open()
}
