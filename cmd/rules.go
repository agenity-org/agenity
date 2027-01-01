package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/roles"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/skills"
	"github.com/agenity-org/agenity/internal/texts"
)

// keepsRules opens what persons have set about how the agents work (docs/adr/0075). It is called before any agent comes back: its
// briefing says what holds. What they had set in the roles before those were rules is taken over once.
func keepsRules(rt *runtime.Runtime, repo persistence.RuleRepository, stateDir string) (*rules.Book, error) {
	book, err := rules.Open(context.Background(), repo)
	if err != nil {
		return nil, err
	}
	own, with, err := roles.Before(stateDir)
	if err == nil && len(own)+len(with) > 0 {
		err = book.TakesRoles(context.Background(), own, with)
	}
	if err == nil {
		err = roles.Taken(stateDir)
	}
	if err != nil { // the files are still there for the next time
		fmt.Fprintf(os.Stderr, "[rules] the roles from before could not be taken over: %v\n", err)
	}
	made, instead, err := skills.Before(stateDir)
	if err == nil && len(made)+len(instead) > 0 {
		err = book.TakesSkills(context.Background(), made, instead)
	}
	if err == nil {
		err = skills.Taken(stateDir)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[rules] the skills from before could not be taken over: %v\n", err)
	}
	rt.KeepRules(book)
	if err := rt.LimitsOfBefore(func(set map[limits.ID]int) error { return book.TakesLimits(context.Background(), "", set) }); err != nil {
		fmt.Fprintf(os.Stderr, "[rules] the limits from before could not be taken over: %v\n", err) // they are still there for the next time
	}
	if err := rt.PlaceOfBefore(func(text string) error { return book.TakesText(context.Background(), "", texts.Place, text) }); err != nil {
		fmt.Fprintf(os.Stderr, "[rules] the text about the place could not be taken over: %v\n", err)
	}
	return book, nil
}

// textsOfProjects brings the texts of the projects to the files that their agents read. It is called when the projects are there.
func textsOfProjects(rt *runtime.Runtime, book *rules.Book) {
	err := rt.ProjectsSay(func(project, text string) error {
		return book.TakesText(context.Background(), project, texts.Project, text)
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[rules] not each project has its text as the rules say: %v\n", err)
	}
}

// limitsOfRounds lets the rounds know when a person has changed a limit, and takes over the one that was set there before.
func limitsOfRounds(rounds *delivery.Rounds, book *rules.Book) {
	err := rounds.OldTime(func(minutes int) error {
		return book.TakesLimits(context.Background(), "", map[limits.ID]int{limits.CheckTime: minutes})
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[rules] how long a check may take could not be taken over: %v\n", err)
	}
	book.Tells(func(string) { rounds.LimitsChanged() })
}

// rulesInRepositories are the copies of them that lie in the repositories of the projects.
func rulesInRepositories(rt *runtime.Runtime, book *rules.Book, stateDir string) *rules.Files {
	return (&rules.Files{
		Book: book, Projects: rt.ProjectNames, Repo: rt.RepoOf, Crew: rt.Crew, Roles: rt.RoleColumns,
		Skills: func() map[string]string {
			names := map[string]string{}
			for _, one := range book.Skills() {
				names[one.ID] = one.Name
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
