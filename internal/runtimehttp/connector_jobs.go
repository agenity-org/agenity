package runtimehttp

import (
	"cmp"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/memory"
)

// job is one thing that is done here, whoever does it (docs/adr/0095). The page Connectors has one line for each, in the order of connectorJobs.
// Where a kind of service does it, the job has the ID of that kind.
type job struct {
	ID string `json:"id"`
	// Now is who does a job that one tool at a time does, by project: a connector, "nobody", or "gone" when it was taken away. "" holds for
	// each project that has no choice of its own.
	Now map[string]string `json:"now,omitempty"`
	// Itself is such a job that Agenity does itself as long as nobody else was chosen, and for all projects in one way. "nobody" is Agenity then.
	Itself bool `json:"itself,omitempty"`
	// ForAll is one that is done by the same for all projects: a project can only go without it.
	ForAll bool `json:"for_all,omitempty"`
	// Of is the job that this one is a part of. It has no line of its own, and no choice for a project.
	Of string `json:"of,omitempty"`
	// Why says what is wrong with who was chosen, and AtStart that the start of this Agenity names it, so nobody can choose here.
	Why     string `json:"why,omitempty"`
	AtStart bool   `json:"at_start,omitempty"`
	// Parts are the same for a job that several tools do together (docs/adr/0101).
	Parts []jobPart `json:"parts,omitempty"`

	called string // such a job in the record of what was done
}

// The jobs that no kind of connector does. The page reads what does the first three where a project runs.
const (
	jobChecks = "checks"
	jobTests  = "tests"
)

// jobPart is what one tool at a time does of such a job, and who does it, see job.Now.
type jobPart struct {
	ID   string            `json:"id"`
	Name string            `json:"name,omitempty"` // of a language, as its connector says it
	Now  map[string]string `json:"now"`
}

// connectorJobs are the jobs. doing says who does one of them, by project; it may be nil.
func connectorJobs(stores []memory.HomeState, doing func(job string) map[string]string) []job {
	all := []job{
		{ID: connectors.Models},
		{ID: connectors.Code}, // and who is the built-in Git server: runtime.BuiltInGitChoice
		{ID: connectors.Place, called: "the agents on this computer"}, // who starts them: runtime.StartsHere
		{ID: jobChecks},
		{ID: jobTests},
		{ID: connectors.Release, called: "the program"},
		{ID: connectors.Kit, called: "the building and testing"},
		{ID: connectors.Voice},
		{ID: connectors.SignIn},
		{ID: connectors.Documents},
		{ID: connectors.Tools},
		{ID: connectors.Events},
		{ID: connectors.Agents},
		{ID: connectors.Map, called: "the map of the code"},
		{ID: connectors.Scans, called: "the reading of scans"},
		{ID: connectors.PDF, called: "the reading of PDF files"},
		{ID: connectors.Way},
		{ID: connectors.Keys, called: "the safe for secrets"},
		{ID: connectors.Meaning, ForAll: true, called: "the search by meaning"},
		{ID: connectors.MeaningModel, Of: connectors.Meaning, called: "the model of the search by meaning"},
		{ID: connectors.Relations, ForAll: true, called: "the copy of the relations"},
		{ID: connectors.Safety, called: "the search for"},
		{ID: connectors.Browser, ForAll: true, called: "the browser for tests"},
	}
	for i, one := range all {
		if doing != nil && connectors.OneDoes(one.ID) {
			all[i].Now, all[i].Itself = doing(one.ID), connectors.Itself(one.ID)
		}
		for _, home := range stores {
			if home.For == one.ID && home.State == memory.Quiet {
				all[i].Why = cmp.Or(home.Why, home.Name+" does not answer.")
			}
		}
		for _, part := range connectors.PartsOf(one.ID) {
			if job, is := connectors.JobOf(one.ID, part); is && doing != nil {
				all[i].Parts = append(all[i].Parts, jobPart{part, connectors.Here.Language(job), doing(job)})
			}
		}
	}
	return all
}
