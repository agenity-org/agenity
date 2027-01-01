package cmd

import (
	"context"
	"errors"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// keepsRules opens what persons have set about how the agents work (docs/adr/0075). It is called before any agent comes back: its
// briefing says what holds.
func keepsRules(rt *runtime.Runtime, repo persistence.RuleRepository) (*rules.Book, error) {
	book, err := rules.Open(context.Background(), repo)
	if err != nil {
		return nil, err
	}
	rt.KeepRules(book)
	return book, nil
}

// rulesInRepositories are the copies of them that lie in the repositories of the projects.
func rulesInRepositories(rt *runtime.Runtime, book *rules.Book, stateDir string) *rules.Files {
	return (&rules.Files{
		Book: book, Projects: rt.ProjectNames, Repo: rt.RepoOf, Crew: rt.Crew, Roles: rt.RoleColumns,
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
