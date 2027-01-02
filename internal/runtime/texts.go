package runtime

import (
	"errors"
	"strings"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/texts"
)

// The texts that steer the work, as they hold here (docs/adr/0080). What each of them is stands in internal/texts, and what persons have
// written in internal/rules. An agent hears a changed one with its next ticket, or when it starts.

// TextFor is a text as somebody reads it in a project, or with "" in all: filled, with the limits that hold there. It is a texts.Says.
func (r *Runtime) TextFor(project string, id texts.ID, is map[string]string) string {
	return texts.Fill(r.Rules().Text(project, id), is, func(id limits.ID) string { return r.limits().Short(project, id) })
}

// TextAt is the same for who knows only the repository of a project.
func (r *Runtime) TextAt(repo string, id texts.ID, is map[string]string) string {
	return r.TextFor(r.ProjectAt(repo), id, is)
}

// PlaceOfBefore is what persons have written about the place before that was a rule. take gets it once, before any agent starts.
func (r *Runtime) PlaceOfBefore(take func(text string) error) error {
	s, err := readSetup(r.stateDir)
	if err != nil || s.About == "" {
		return err
	}
	if err := take(s.About); err != nil {
		return err
	}
	return r.changeSetup(func(s *Setup) error { s.About = ""; return nil })
}

// ProjectsSay brings the files with the texts of the projects to what the rules say, once the projects are there. A text that a person has
// written into such a file, before it was a rule or beside it, becomes one.
func (r *Runtime) ProjectsSay(take func(project, text string) error) (wrong error) {
	for _, project := range r.ProjectNames() {
		ruled := r.Rules().Text(project, texts.Project)
		if _, text, err := r.TeamText(project); ruled == "" && err == nil && !ownTeamText(text) {
			wrong = errors.Join(wrong, take(project, text))
		} else if ruled != "" {
			wrong = errors.Join(wrong, r.ProjectSays(project, ruled))
		}
	}
	return wrong
}

// ProjectOwnText is what Agenity has written for the agents of a project itself, "" when a person has.
func (r *Runtime) ProjectOwnText(project string) string {
	_, text, err := r.TeamText(project)
	if err != nil || !ownTeamText(text) {
		return ""
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), teamTextEnd))
}

// ProjectSays brings the file with the text of a project, which its agents read, to what a person has written. With "" it is the one that
// Agenity writes itself.
func (r *Runtime) ProjectSays(project, text string) error {
	_, now, err := r.TeamText(project)
	if text == "" && ownTeamText(now) || err == nil && text != "" && strings.TrimSpace(now) == strings.TrimSpace(text) {
		return nil
	}
	if err := r.SetTeamText(project, text); err != nil {
		return err
	}
	if text == "" {
		r.materializeTeamCanon(project)
	}
	return nil
}

// leads are the two ways to lead: to begin at once, or to ask the person before bigger work.
func (spec SpawnSpec) leads() texts.ID {
	if spec.asksFirst {
		return texts.LeadAsks
	}
	return texts.Lead
}

const leadMerges = "Where the project is at the Git server that Agenity runs itself, `agenity.merge` brings each one into the main branch, once its check is green."

// howToLead is the part of a lead's briefing that says how to lead, "" for all others. See docs/adr/0028.
func (spec SpawnSpec) howToLead() string {
	if spec.Goal == "" {
		return ""
	}
	merging := leadMerges
	if spec.merges != "" {
		merging = "Into the main branch " + spec.merges + " brings each one, once its check is green."
	}
	return spec.says.Of(spec.Team, spec.leads(), map[string]string{
		"goal": strings.ReplaceAll(strings.TrimSpace(spec.Goal), "\n", "\n> "), "merging": merging,
	}) + "\n\n"
}

// howTogether is what every agent reads first of all.
func (spec SpawnSpec) howTogether() string {
	is := map[string]string{
		"merging":   "`agenity.merge` brings a branch whose check is green into the main branch, where the project is at the Git server that Agenity runs itself. There nobody else merges.",
		"releasing": "What needs a key, such as a release or a new version on a server, you ask for with `agenity.step`. You never need the key, so do not look for one.",
		"asking":    "",
		"deciding":  "Nothing waits for the person here. Also their taste and what cannot be undone you decide: take your own best answer, go on, and tell it with the kind `decision`, and what it would take to turn it back. Only what needs their own hands is a `task`: a sign-in, a payment.",
	}
	if spec.asksSteps {
		is["releasing"] = strings.Replace(is["releasing"], "`. You", "`, and a person says yes. You", 1)
	}
	if spec.asksOwn {
		is["deciding"] = "Only a `question` calls the person. Ask one when nobody else can answer it: a sign-in, a payment, their taste, something that cannot be undone. Say why, give them choices, and go on with the rest. When the answer is not needed any more, `agenity.close_question` takes it back."
	}
	if spec.merges != "" {
		is["merging"] = "Into the main branch " + spec.merges + " brings your work, and you do not: say there when your branch is pushed and its check is green."
	}
	if spec.live != "" {
		is["releasing"] = "What needs a key, such as a release or a new version on a server, is for " + spec.live + " here: say there what has to go out. You never need the key, so do not look for one."
	}
	if Leads(spec.Role) {
		is["asking"] = "`agenity.ask` is for what you need of another project here, and for what they ask of yours. The answer comes by itself at the end of a turn: go on with another ticket until then."
	}
	return spec.says.Of(spec.Team, texts.Everybody, is) + "\n\n"
}
