package runtime

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/codemap"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/steps"
	"github.com/agenity-org/agenity/internal/stores"
)

// MapTool is the tool that draws the map of the code for the agents of a project (docs/adr/0096). The error says why nobody does, and an
// agent goes on without a map then.
func (r *Runtime) MapTool(project string) (codemap.Drawer, error) {
	return connectors.Here.Mapper(r.Rules().DoneBy(connectors.Map, project))
}

// PDFTool is who reads the PDF files of a project, and ScanTool who reads its pages that are a picture (docs/adr/0099).
func (r *Runtime) PDFTool(project string) (pdf.Reader, error) {
	return connectors.Here.PDFs(r.Rules().DoneBy(connectors.PDF, project))
}

func (r *Runtime) ScanTool(project string) (ocr.By, error) {
	return connectors.Here.Scanner(r.Rules().DoneBy(connectors.Scans, project))
}

// Browsers is who has the browsers for the tests of a project, and BrowsersAt the same for a repository (docs/adr/0104). One does it for all
// projects, and for a project it can be nobody.
func (r *Runtime) Browsers(project string) browsers.Choice {
	return connectors.Here.Browsers(r.Rules().DoneBy(connectors.Browser, project))
}

func (r *Runtime) BrowsersAt(repo string) browsers.Choice {
	return connectors.Here.Browsers(r.chosenAt(repo)(connectors.Browser))
}

// BrowsersPath is where an agent asks who has them for its project, at the tool server.
const BrowsersPath = "/browsers"

// Stores are who helps the memory of the projects now (docs/adr/0100). One does it for all projects, and for a project it can be nobody.
func (r *Runtime) Stores() stores.Now {
	rules := r.Rules()
	now := connectors.Here.Stores(rules.DoneBy(connectors.Meaning, ""), rules.DoneBy(connectors.MeaningModel, ""), rules.DoneBy(connectors.Relations, ""))
	now.WithoutMeaning, now.WithoutRelations = r.goesWithout(rules.Chosen(connectors.Meaning)), r.goesWithout(rules.Chosen(connectors.Relations))
	return now
}

// folderAt is where an agent works. To ask its folder takes a program, and the memory wants to know it every moment.
type folderAt struct {
	noted, repo string
	until       time.Time
}

// goesWithout are the repositories of the projects for which somebody has chosen nobody. The memory knows a project by its repository.
func (r *Runtime) goesWithout(chosen map[string]string) (out stores.Without) {
	maps.DeleteFunc(chosen, func(project, by string) bool { return project == "" || by != builtin.Nobody })
	if len(chosen) == 0 {
		return out
	}
	r.mu.Lock()
	in := r.inProjectsLocked()
	r.mu.Unlock()
	r.where.Lock()
	defer r.where.Unlock()
	if r.where.of == nil {
		r.where.of = map[string]folderAt{}
	}
	maps.DeleteFunc(r.where.of, func(_ string, at folderAt) bool { return time.Now().After(at.until) })
	works := func(project string) (at []string) {
		for _, d := range in[project] {
			r.mu.Lock()
			noted := ""
			if d.repo != nil {
				noted = *d.repo
			}
			r.mu.Unlock()
			is, known := r.where.of[d.id]
			if !known || is.noted != noted {
				repo, _ := r.whichRepo(d)
				is = folderAt{noted, repo, time.Now().Add(15 * time.Second)}
				r.where.of[d.id] = is
			}
			at = append(at, RepoAddress(noted), RepoAddress(is.repo)) // the noted one also while its folder cannot be asked
		}
		return slices.DeleteFunc(at, func(address string) bool { return address == "" })
	}
	for project := range chosen {
		at := works(project)
		out.Projects, out.Unknown = append(out.Projects, at...), out.Unknown || len(at) == 0
	}
	if out.Unknown {
		for project := range in {
			if _, is := chosen[project]; !is {
				out.Others = append(out.Others, works(project)...)
			}
		}
	}
	slices.Sort(out.Projects)
	slices.Sort(out.Others)
	out.Projects, out.Others = slices.Compact(out.Projects), slices.Compact(out.Others)
	return out
}

// WhoLooks is who looks for a part of what is not safe in a repository (docs/adr/0101). It is a safety.Search.By.
func (r *Runtime) WhoLooks(repo, part string) (safety.Doer, error) {
	job, _ := connectors.JobOf(connectors.Safety, part)
	return connectors.Here.Searcher(part, r.chosenAt(repo)(job))
}

// StepTools are the programs that connectors bring for the steps of a project (docs/adr/0101). It is a steps.Options.Tools.
func (r *Runtime) StepTools(repo string) []steps.Tool {
	return connectors.Here.ReleaseTools(r.chosenAt(repo))
}

// StepTool is one of them, to be fetched. It is a delivery.StepBoxes.Tool.
func (r *Runtime) StepTool(repo, name string) (safety.Program, error) {
	return connectors.Here.ReleaseProgram(name, r.chosenAt(repo)(connectors.Release+"/"+name))
}

// StepTemplates are the steps that they propose for this project.
func (r *Runtime) StepTemplates(repo string) []steps.Template {
	return connectors.Here.ReleaseSteps(repo, r.chosenAt(repo))
}

// KitsAt is how the project of a repository is built and tested (docs/adr/0103). It is a delivery.Options.Kits.
func (r *Runtime) KitsAt(repo string) kits.Set { return connectors.Here.Kits(r.chosenAt(repo)) }

// KitsPath is where the program `agenity commands` asks for them in the place of an agent, at the tool server.
const KitsPath = "/kits"

// KitsFor is how the project of an agent is built and tested.
func (r *Runtime) KitsFor(by Caller) kits.Set {
	is, _ := r.Standing(by.Name)
	return r.kitsOf(is.Team)
}

func (r *Runtime) kitsOf(project string) kits.Set {
	return connectors.Here.Kits(func(job string) string { return r.Rules().DoneBy(job, project) })
}

// chosenAt is who was chosen for a job in the project of a repository.
func (r *Runtime) chosenAt(repo string) func(job string) string {
	return func(job string) string { return r.Rules().DoneBy(job, r.choosesAt(job, repo)) }
}

// choosesAt is the project of a repository, "" as long as no project has a choice of its own for this job.
func (r *Runtime) choosesAt(job, repo string) string {
	for project := range r.Rules().Chosen(job) {
		if project != "" {
			return r.ProjectAt(repo)
		}
	}
	return ""
}

// olderSwitches are those of an agent that an earlier version has saved.
type olderSwitches struct {
	NoGraphify bool `json:"no_graphify,omitempty"`
}

// changesScriptHere is changes.sh, with the folders that the tools of connectors leave in a repository. Each is letters, digits and . _ -
// alone, see connectors.MapGift.
func changesScriptHere() string {
	return strings.Replace(changesScript, "@LEFT@", strings.Join(connectors.Here.Leaves(), " "), 1)
}
