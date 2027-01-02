package runtimehttp

import (
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/safety"
)

// job is one thing that is done here, whoever does it (docs/adr/0095). The page Connectors has one line for each, in the order of connectorJobs.
// Where a kind of service does it, the job has the ID of that kind.
type job struct {
	ID string `json:"id"`
	// Fixed is a job that comes with Agenity and that nobody can give to something else. By is what does it, and it is empty when nothing does.
	Fixed bool     `json:"fixed,omitempty"`
	By    []string `json:"by,omitempty"`
}

// The jobs that no kind of connector does. The page reads what does the first three where a project runs.
const (
	jobChecks  = "checks"
	jobTests   = "tests"
	jobRelease = "release"
)

func connectorJobs(stores []memory.HomeState) []job {
	meaning := []string{} // without a store for it a project is searched by its words alone
	for _, one := range stores {
		if one.For == memory.Meaning && one.State != memory.Quiet {
			meaning = append(meaning, one.Name)
		}
	}
	return []job{
		{ID: connectors.Models},
		{ID: connectors.Code},
		{ID: connectors.Place},
		{ID: jobChecks},
		{ID: jobTests},
		{ID: jobRelease},
		{ID: connectors.Voice},
		{ID: connectors.SignIn},
		{ID: connectors.Documents},
		{ID: connectors.Tools},
		{ID: connectors.Events},
		{ID: connectors.Agents},
		{ID: "map", Fixed: true, By: []string{"Graphify"}},
		{ID: "scans", Fixed: true, By: []string{"PP-OCRv6"}},
		{ID: "meaning", Fixed: true, By: meaning},
		{ID: "safety", Fixed: true, By: []string{safety.Libraries, safety.Leaks, safety.Code}},
		{ID: "browser", Fixed: true, By: []string{"Chromium"}},
	}
}
