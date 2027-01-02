package github

import (
	_ "embed"

	"github.com/agenity-org/agenity/internal/steps"
)

//go:embed publish-release.sh
var publishRelease string

//go:embed take-back-release.sh
var takeBackRelease string

// What a person can have done there by a step with a key of its own (docs/adr/0059).
func init() {
	steps.Offer(func(repository string) []steps.Template {
		version := steps.Value{Name: "APP_VERSION", About: "The version", Kind: steps.Version}
		commit := steps.Value{Name: "APP_COMMIT", About: "The newest commit of the main branch whose checks are green", Kind: steps.Commit}
		key := []steps.Key{{Name: "GITHUB_TOKEN", About: "Writes releases of this repository", From: steps.Source{Kind: steps.FromGit}}}
		at := []steps.Setting{{Name: "REPOSITORY", About: "Its name at GitHub", Text: repository}}
		hosts := []string{"api.github.com"}
		return []steps.Template{
			{Title: "Publish a release at GitHub", Key: "The sign-in that Agenity has at GitHub is enough. A key of its own can do less: at GitHub under Settings, Developer settings, Fine-grained tokens, for this repository alone, with the permission “Contents: Read and write” and an end in 30 days.",
				Step: steps.Step{Name: "publish-release", Does: "Publishes the newest commit of the main branch as a release of {REPOSITORY} at GitHub.", Program: steps.Program{Text: publishRelease},
					Values: []steps.Value{version, commit}, Settings: at, Keys: key, Hosts: hosts, Place: "the releases of {REPOSITORY}", Minutes: 5}},
			{Title: "Take a release at GitHub back", Key: "The same as for publishing it.",
				Step: steps.Step{Name: "take-back-release", Does: "Makes a release of {REPOSITORY} at GitHub a draft again, so nobody outside sees it.", Program: steps.Program{Text: takeBackRelease},
					Values: []steps.Value{version}, Settings: at, Keys: key, Hosts: hosts, Place: "the releases of {REPOSITORY}", Minutes: 5, Undoes: "publish-release", Back: "Publish the draft at GitHub."}},
		}
	})
}
