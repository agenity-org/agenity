package runtimehttp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/artifacts"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

// A project belongs to people (docs/adr/0062): some own it, some order work in it, some look and comment. That is asked here,
// in front of every route and at no other place: routes.Handle puts inProject before what a route does, so none can be added
// without it. A route has a line in inWhich, which reads from the call what it is about, or one in namesNone, which says why
// it is about no project. One without a line answers nobody.
//
// What several projects stand in, a list, a stream, a search, asks sees and seesAgent for each row.

// what a call is about.
type what int

const (
	inOne        what = iota + 1 // the right in it
	begins                       // a project that may be new: whoever begins it owns it
	fresh                        // a name that a project is to have
	overAgent                    // the least right in all projects that it is in
	atRepository                 // the best right in the projects that work on it
	eachOwn                      // the route gives each only the rows for which they have it
	here                         // the right in the installation
)

// aim is one thing that a call is about, and the permission that somebody needs there.
type aim struct {
	what  what
	name  string
	needs rights.Can
	said  string // how the call names it, where that is not its name: whoever may not learns no other word
	works bool   // the words of whoever asks give an agent work, see runtime.GivesWork
	why   string // what somebody reads who may not, where that is not said anyway, or who sees no such project
}

func ofProject(name string, needs rights.Can) aim {
	return aim{what: inOne, name: name, needs: needs}
}
func overOne(name string, needs rights.Can) aim {
	return aim{what: overAgent, name: name, needs: needs}
}
func worker(name string) aim {
	return aim{what: overAgent, name: name, needs: rights.OrderWork, works: true}
}
func repository(address string, needs rights.Can) aim {
	return aim{what: atRepository, name: address, needs: needs}
}

// ownRows is for a route that gives each only what they may see.
func ownRows(needs rights.Can) aim { return aim{what: eachOwn, needs: needs} }

// inAll is about the installation. why is what somebody reads who may not.
func inAll(needs rights.Can, why string) aim { return aim{what: here, needs: needs, why: why} }

const wholeMachine = "This looks at the whole machine, so it is closed while several people use this Agenity."
const forAll = "This counts for all projects, and you may not change it. Ask the person whose Agenity this is."

// aCall is what somebody asks for, as inWhich reads it.
type aCall struct {
	*http.Request
	s     *Server
	looks bool // they may look at the terminal and not write into it
	wrong *no
}

// mostRead is how much of a call is read before the route has it.
const mostRead = 8 << 20

// body reads what was sent, and leaves it for the route. into has the names that the route reads.
func (c *aCall) body(into any) {
	b, err := io.ReadAll(io.LimitReader(c.Request.Body, mostRead+1))
	c.Request.Body = io.NopCloser(bytes.NewReader(b))
	switch {
	case err != nil:
		c.wrong = &no{http.StatusBadRequest, map[string]any{"error": "This cannot be read."}}
	case len(b) > mostRead:
		c.wrong = &no{http.StatusRequestEntityTooLarge, map[string]any{"error": "This is too long."}}
	case len(bytes.TrimSpace(b)) == 0:
		return
	default:
		// As the route does it: the first value, and nothing of what comes behind it.
		if err := json.NewDecoder(bytes.NewReader(b)).Decode(into); err != nil {
			c.wrong = &no{http.StatusBadRequest, map[string]any{"error": "This cannot be read: " + err.Error()}}
		}
	}
}

// under is what follows an address, as the routes take it apart that answer for all below it.
func (c *aCall) under(at string) (name, rest string) {
	name, rest, _ = strings.Cut(strings.TrimPrefix(c.URL.Path, at), "/")
	return name, rest
}

func (c *aCall) reads() bool { return c.Method == http.MethodGet || c.Method == http.MethodHead }

// inPath is for a route with {name} in it that is about that project.
func inPath(needs rights.Can) func(*aCall) []aim {
	return func(c *aCall) []aim { return []aim{ofProject(c.PathValue("name"), needs)} }
}

func agentInPath(needs rights.Can) func(*aCall) []aim {
	return func(c *aCall) []aim { return []aim{overOne(c.PathValue("name"), needs)} }
}

// asked is about the thing that the address names behind the ?, when it names one, and else about what each may see.
func asked(key string, of func(string, rights.Can) aim, needs rights.Can) func(*aCall) []aim {
	return func(c *aCall) []aim {
		if name := c.URL.Query().Get(key); name != "" {
			return []aim{of(name, needs)}
		}
		return []aim{ownRows(rights.SeeProject)}
	}
}

func always(one aim) func(*aCall) []aim { return func(*aCall) []aim { return []aim{one} } }

// changes lets everybody read, and the first person change.
func changes(c *aCall) []aim {
	if c.reads() {
		return []aim{ownRows(rights.SeeProject)}
	}
	return []aim{inAll(rights.ChangeInstallation, forAll)}
}

var each = always(ownRows(rights.SeeProject))
var eachRead = always(ownRows(rights.ReadHistory))
var whole = always(inAll(rights.SeeMachine, wholeMachine))
var keepsUsers = always(inAll(rights.ChangeUsers, onlyWho))

// inWhich says for a route which project, agent or repository a call names, and what somebody needs there.
var inWhich map[string]func(*aCall) []aim

// namesNone are the routes that are about no project, and why.
var namesNone = map[string]string{
	"GET /api/v1/people":                  "who is here",
	"PATCH /api/v1/people/me":             "who asks",
	"DELETE /api/v1/people/browsers/{id}": "who asks",
	"POST /api/v1/people/sign-out":        "who asks",
	"POST /api/v1/people/links":           "who is here",
	"DELETE /api/v1/people/links/{id}":    "who is here",
	"GET " + signInAt + "/about":          "how people sign in here",
	"POST " + signInAt + "/join":          "who asks",
	"POST " + signInAt + "/try":           "how people sign in here",
	"POST " + signInAt + "/use":           "how people sign in here",
	"PUT " + signInAt:                     "how people sign in here",
	"DELETE " + signInAt:                  "how people sign in here",
	"POST " + signInAt + "/push":          "how people sign in here",
	"DELETE " + signInAt + "/push":        "how people sign in here",
	"GET /api/v1/itself":                  "how Agenity speaks with who asks",
	"PUT /api/v1/itself":                  "how Agenity speaks with who asks",
	"GET /api/v1/me":                      "what who asks wants at the top of the page: their own words, also about a project that there is not",
	"PUT /api/v1/me":                      "what who asks wants at the top of the page: no answer says whether there is such a project",
	"/api/v1/prompts/":                    "texts of the program",
	"/api/v1/runtime/global-md":           "a text of the program",
	"/api/v1/agent-types":                 "the programs that there are",
	"/api/v1/repo-address":                "whether an address can be reached, before there is a project",
	"POST /api/v1/repositories":           "a new repository, on which no project works yet",
	"POST /api/v1/git-accounts/sign-in":   "an account of who asks",
	"GET /api/v1/git-apps":                "the accounts of who asks",
	"POST /api/v1/git-apps":               "an account of who asks",
	"PATCH /api/v1/git-apps":              "an account of who asks",
	"POST /api/v1/git-apps/look":          "the accounts of who asks",
	"GET /api/v1/people/{id}/git":         "who is here",
	"POST /api/v1/sources/sign-in":        "the documents that who asks has connected",
	"POST /api/v1/sources/code":           "the documents that who asks has connected",
	"GET /api/v1/sources/code":            "the documents that who asks has connected",
	"POST /api/v1/sources/services":       "the documents that who asks has connected",
	"GET /api/v1/sources/{id}/drives":     "the documents that who asks has connected",
	"GET /api/v1/sources/{id}/folders":    "the documents that who asks has connected",
	"POST /api/v1/sources/{id}/read":      "the documents that who asks has connected",
	"DELETE /api/v1/sources/{id}":         "the documents that who asks has connected",
	"/api/v1/git-providers":               "the accounts of who asks",
	"/api/v1/git-providers/":              "the accounts of who asks",
	"GET /api/v1/setup":                   "how this Agenity is set up",
	"POST /api/v1/setup/models":           "a key of who asks",
	"DELETE /api/v1/setup/models/{id}":    "a key of who asks",
	"GET /api/v1/speech":                  "whether there is a way to speak",
	"POST /api/v1/speech/say":             "a voice reads a text that is sent",
	"POST /api/v1/speech/begin":           "it is made ready",
	"GET /api/v1/speech/files/{sum}":      "a voice, by its sum",
	"GET /api/v1/voice":                   "the voice with which everybody here speaks",
	"POST /api/v1/voice/connect":          "who asks speaks with Agenity, see seesAgent for what that tells them",
	"/api/v1/vault":                       "the keys of who asks",
	"/api/v1/vault/":                      "a key of who asks",
	"/api/v1/vault/providers":             "the providers that there are",
	"GET /api/v1/skill-fit":               "how well models do",
	"POST /api/v1/skill-fit/measure":      "the same, with what who asks has connected",
	"GET /api/v1/clusters":                "where checks run",
	"POST /api/v1/clusters":               "where checks run",
	"POST /api/v1/clusters/{id}/again":    "where checks run",
	"DELETE /api/v1/clusters/{id}":        "where checks run",
	"/api/v1/peers/register":              "another Agenity",
	"/api/v1/peers/":                      "another Agenity",
	"/api/v1/claude-logins":               "a subscription of who asks",
	"/api/v1/claude-logins/":              "a subscription of who asks",
	"GET /api/v1/phones":                  "the phones of who asks",
	"POST /api/v1/phones":                 "the phones of who asks",
	"DELETE /api/v1/phones/{id}":          "the phones of who asks",
	"GET /api/v1/phone":                   "the phone that asks",
	"PUT /api/v1/phone":                   "the phone that asks",
	"POST /api/v1/here":                   "which conversation who asks has open: no answer says whether there is such an agent",
	"GET /api/v1/kept":                    "what who asks has kept for themselves",
	"GET /api/v1/kept/{id}/files/{n}":     "what who asks has kept for themselves",
	"DELETE /api/v1/kept/{id}":            "what who asks has kept for themselves",
	"GET /api/v1/mine":                    "what who asks has said",
	"GET /api/v1/mine/search":             "what who asks has said",
	"GET /api/v1/mine/open":               "what who asks has said",
	"GET /api/v1/mine/along":              "what who asks has said",
	"PUT /api/v1/mine/off-the-record":     "what who asks has said",
	"DELETE /api/v1/mine/{id}":            "what who asks has said",
	"DELETE /api/v1/mine":                 "what who asks has said",
	"POST /api/v1/projects/look":          "an invitation of another Agenity, before there is a project here",
	"/api/v1/runners/register":            "a program of this Agenity itself",
	"/api/v1/jwt/mint":                    "a program of this Agenity itself",
	"/api/v1/federation/jwt":              "a program of this Agenity itself",
	"/webrtc/offer":                       "a program of this Agenity itself",
	"/webrtc/ice":                         "a program of this Agenity itself",

	"GET /api/v1/connectors":                  "the services that there are, and the accounts as /api/v1/vault names them",
	"GET /api/v1/connectors/{id}/picture":     "a picture of a service",
	"GET /api/v1/connectors/jobs/git-server":  "which Git server runs beside Agenity",
	"GET /api/v1/connectors/jobs/place":       "what starts containers on this computer",
	"GET /api/v1/connectors/{id}/uses":        "what works with a service: names only of what who asks sees, see usesOf",
	"POST /api/v1/connectors/{id}/account":    "an account of who asks; an address for everybody is asked for there",
	"POST /api/v1/connectors/{id}/there":      "where who asks would sign in for an account of theirs. One that is used for everybody is only for who may change this Agenity, which is asked there",
	"POST /api/v1/connectors/{id}/sign-in":    "an account of who asks, as with a key, and for everybody as .../there. The host where they sign in is reached for that account alone, see connectors.Item.Calls and Hosts",
	"POST /api/v1/connectors/{id}/ask-again":  "a yes of a project that ends: who may is asked there, and who does not see it hears the same as for none",
	"POST /api/v1/connectors/{id}/tell-again": "what a service did not take, of each project that uses it: only for who may change this Agenity, which is asked there",

	// The draft is theirs alone. What asks the Git server about its repository, or writes there, has a line in inWhich.
	"PATCH /api/v1/arrivals/{id}":                     "what who asks brings along",
	"DELETE /api/v1/arrivals/{id}":                    "what who asks brings along",
	"GET /api/v1/arrivals/{id}/files/{n}":             "what who asks brings along",
	"GET /api/v1/arrivals/{id}/files/{n}/held/{line}": "what who asks brings along",

	"DELETE /api/v1/sources/{id}/places/{place}":      "a folder that who asks has connected",
	"POST /api/v1/sources/{id}/places/{place}/answer": "a folder that who asks has connected",
}

func init() { // the readers ask the server, which asks the table: as a variable that would be a circle
	inWhich = map[string]func(*aCall) []aim{
		"/api/v1/sessions": func(c *aCall) []aim {
			if c.reads() {
				return []aim{ownRows(rights.SeeProject)}
			}
			return newAgent(c)
		},
		"/api/v1/sessions/":                         ofAgent,
		"GET /api/v1/sessions/{name}/changes":       agentInPath(rights.ReadHistory),
		"GET /api/v1/sessions/{name}/files":         agentInPath(rights.ReadHistory),
		"POST /api/v1/sessions/{name}/take-over":    agentInPath(rights.OrderWork),
		"/api/v1/audit/events":                      whole,
		"/api/v1/claude-sessions":                   whole,
		"/api/v1/folders/recent":                    whole,
		"/api/v1/folders/git-info":                  whole,
		"/api/v1/folders/git-setup":                 whole,
		"/api/v1/folders/trusted":                   each, // see runtime.MayTrust
		"/api/v1/teams/saved":                       whole,
		"/api/v1/runners":                           whole,
		"/api/v1/agents":                            whole,
		"/api/v1/agents/":                           whole,
		"/api/v1/grants":                            whole,
		"/api/v1/grants/":                           whole,
		"/api/v1/teams":                             newProjectOr,
		"/api/v1/teams/":                            ofTeam,
		"GET /api/v1/teams/{name}/tickets/{number}": inPath(rights.SeeProject),
		"GET /api/v1/teams/{name}/board":            inPath(rights.SeeProject),
		"POST /api/v1/teams/{name}/pause":           inPath(rights.OrderWork),
		"GET /api/v1/teams/{name}/tickets/{number}/pictures/{proof}": inPath(rights.SeeProject),
		"GET /api/v1/teams/{name}/people":                            inPath(rights.SeeProject),
		"POST /api/v1/teams/{name}/people":                           letIn,
		"DELETE /api/v1/teams/{name}/people":                         letGo,
		"POST /api/v1/teams/{name}/open":                             always(inAll(rights.OpenProject, "You may not look into a project that you are not in. Ask whoever owns it.")),
		"/api/v1/transcript": func(c *aCall) (all []aim) {
			if teams := c.URL.Query().Get("teams"); teams != "" && teams != "all" {
				for _, name := range strings.Split(teams, ",") {
					if name = strings.TrimSpace(name); name != "" {
						all = append(all, ofProject(name, rights.ReadHistory))
					}
				}
				if len(all) > 0 {
					return all
				}
			}
			return []aim{ownRows(rights.SeeProject)}
		},
		"GET /api/v1/chats":                  eachRead,
		"GET /api/v1/chats/{name}/messages":  agentInPath(rights.ReadHistory),
		"POST /api/v1/chats/{name}/messages": func(c *aCall) []aim { return []aim{worker(c.PathValue("name"))} },
		"POST /api/v1/chats/{name}/read":     agentInPath(rights.ReadHistory),
		"/api/v1/memberships":                ofMembership,
		"/api/v1/reviews/": func(c *aCall) []aim {
			name, _ := c.under("/api/v1/reviews/")
			return []aim{overOne(name, rights.ReadHistory)}
		},
		"/api/v1/workspaces":    each,
		"/api/v1/workspaces/":   each,
		"/api/v1/events":        eachRead,
		"/api/v1/events/stream": eachRead,
		"/api/v1/templates":     changes,
		"/api/v1/templates/": func(c *aCall) []aim {
			if _, rest := c.under("/api/v1/templates/"); rest == "apply" {
				return []aim{inAll(rights.SeeMachine, wholeMachine)}
			}
			return changes(c)
		},
		"PUT /api/v1/setup": always(inAll(rights.ChangeInstallation, forAll)),
		"PUT /api/v1/voice": always(inAll(rights.ChangeInstallation, "Everybody here speaks with this voice, and you may not change it. Ask the person whose Agenity this is.")),

		"GET " + accessAt:                     each, // accessOf leaves out what somebody may not know
		"POST " + accessAt + "/roles":         keepsUsers,
		"PATCH " + accessAt + "/roles/{id}":   keepsUsers,
		"DELETE " + accessAt + "/roles/{id}":  keepsUsers,
		"POST " + accessAt + "/grants":        ofGiving,
		"DELETE " + accessAt + "/grants/{id}": ofTaking,
		"POST " + accessAt + "/groups":        keepsUsers,
		"PATCH " + accessAt + "/groups/{id}":  keepsUsers,
		"DELETE " + accessAt + "/groups/{id}": keepsUsers,
		"GET " + accessAt + "/of":             each, // comesOf asks who may know it
		"DELETE " + accessAt + "/mail/{mail}": keepsUsers,
		"POST /api/v1/people":                 keepsUsers,
		"PATCH /api/v1/people/{id}":           keepsUsers,
		"DELETE /api/v1/people/{id}":          keepsUsers,
		"POST /api/v1/people/{id}/block":      keepsUsers,
		"POST /api/v1/people/{id}/back":       keepsUsers,
		"GET /api/v1/repositories":            each,
		"/api/v1/discovery/":                  each,
		"/api/v1/kanban":                      asked("repo", repository, rights.SeeProject),
		"/api/v1/kanban/move": func(c *aCall) []aim {
			var a struct{ Repo string }
			c.body(&a)
			return []aim{repository(a.Repo, rights.OrderWork)}
		},
		"POST /api/v1/kanban/size": func(c *aCall) []aim {
			var a struct{ Repo string }
			c.body(&a)
			return []aim{repository(a.Repo, rights.OrderWork)}
		},
		"POST " + needsAt: func(c *aCall) []aim {
			var a struct{ Repo string }
			c.body(&a)
			return []aim{repository(a.Repo, rights.OrderWork)}
		},
		"POST " + hasReadAt: func(c *aCall) []aim {
			var a struct{ Repo string }
			c.body(&a)
			return []aim{repository(a.Repo, rights.OrderWork)}
		},
		"POST /api/v1/kanban/epic": func(c *aCall) []aim {
			var a struct{ Repo string }
			c.body(&a)
			return []aim{repository(a.Repo, rights.OrderWork)}
		},
		"POST /api/v1/kanban/epics": func(c *aCall) []aim {
			var a struct{ Repo string }
			c.body(&a)
			return []aim{repository(a.Repo, rights.OrderWork)}
		},
		"POST /api/v1/kanban/tickets": func(c *aCall) []aim {
			var a struct{ Repo string }
			c.body(&a)
			return []aim{repository(a.Repo, rights.OrderWork)}
		},
		"GET /api/v1/register":            asked("team", ofProject, rights.SeeProject),
		"/api/v1/claude-accounts":         asked("team", ofProject, rights.SeeProject),
		"/api/v1/claude-accounts/":        asked("team", ofProject, rights.SeeProject),
		"POST /api/v1/speech/listen":      each, // see namesToSay
		"GET " + whoDoesWhatAt:            asked("project", ofProject, rights.SeeProject),
		"PUT " + whoDoesWhatAt:            aRuleOf,
		"POST " + whoDoesWhatAt + "/back": aRuleOf,
		"PUT " + costlyAt:                 aRuleOf,
		"GET " + limitsAt:                 asked("project", ofProject, rights.SeeProject),
		"GET " + technicalAt:              each, // they are in the code, which everybody can read
		"PUT " + limitsAt:                 aRuleOf,
		"POST " + limitsAt + "/back":      aRuleOf,
		"GET " + textsAt:                  asked("project", ofProject, rights.SeeProject),
		"PUT " + textsAt:                  aRuleOf,
		"POST " + textsAt + "/back":       aRuleOf,
		"GET " + keysAt:                   asked("project", ofProject, rights.SeeProject),
		"PUT /api/v1/skill-fit":           changes,
		"GET /api/v1/skills":              each,
		"POST " + libraryAt:               changes,
		"PUT " + libraryAt:                changes,
		"POST " + libraryAt + "/back":     changes,
		"POST " + libraryAt + "/remove":   changes,
		"GET /api/v1/roles":               each,
		"GET /api/v1/roles/{id}":          each,
		"GET " + rolesAt:                  asked("project", ofProject, rights.SeeProject),
		"PUT " + rolesAt:                  aRuleOf,
		"POST " + rolesAt + "/back":       aRuleOf,
		"POST " + rolesAt:                 changes,
		"POST " + rolesAt + "/remove":     changes,
		"PUT " + lifeAt:                   changes,
		"/api/v1/canon":                   changes,
		"/api/v1/canon/history":           changes,
		"/api/v1/canon/rollback":          changes,
		"GET /api/v1/economy":             each,
		"GET /api/v1/rounds":              asked("repo", repository, rights.SeeProject),
		"GET /api/v1/rounds/{id}/log":     ofRound(rights.SeeProject),
		"POST /api/v1/rounds/{id}/again":  ofRound(rights.OrderWork),
		"POST /api/v1/rounds/{id}/allow":  ofRound(rights.OrderWork),
		"PUT /api/v1/rounds/settings":     changes,

		// The steps with a key are of a repository, as its rounds (docs/adr/0059). Whose key it is, and that only whoever has
		// accepted a step says yes to it, the routes and internal/steps ask as well.
		"GET /api/v1/steps":                   asked("repo", repository, rights.SeeProject),
		"GET /api/v1/steps/file":              asked("repo", repository, rights.SeeProject),
		"POST /api/v1/steps":                  ordersAt,
		"POST /api/v1/steps/drop":             ordersAt,
		"POST /api/v1/steps/allow":            ordersAt,
		"POST " + stepStarts:                  ordersAt,
		"POST " + stepStands:                  ordersAt,
		"POST /api/v1/steps/keys":             ordersAt, // the key is of who asks, and it is stored for a step there
		"POST /api/v1/steps/run":              ordersAt,
		"GET /api/v1/steps/runs/{id}":         ofStepRun(rights.SeeProject),
		"GET /api/v1/steps/runs/{id}/log":     ofStepRun(rights.SeeProject),
		"POST /api/v1/steps/runs/{id}/{what}": ofStepRun(rights.OrderWork),
		"/api/v1/peers":                       each,
		"/api/v1/tasks":                       asked("to", overOne, rights.ReadHistory),
		"/api/v1/tasks/":                      eachRead,

		"GET /api/v1/asks": asked("project", ofProject, rights.SeeProject),

		// What an automation has said stands in the list, as in the history. On what one runs only its owner decides, see
		// internal/automations.
		"GET /api/v1/automations": func(c *aCall) []aim {
			q := c.URL.Query()
			switch {
			case q.Get("team") != "":
				return []aim{ofProject(q.Get("team"), rights.ReadHistory)}
			case q.Get("repo") != "":
				return []aim{repository(q.Get("repo"), rights.ReadHistory)}
			}
			return []aim{ownRows(rights.ReadHistory)}
		},
		"POST /api/v1/automations":     inWhichItRuns,
		"GET /api/v1/automations/{id}": ofAutomation(rights.ReadHistory),
		"PUT /api/v1/automations/{id}": func(c *aCall) []aim {
			return append(ofAutomation(rights.OrderWork)(c), inWhichItRuns(c)...)
		},
		"DELETE /api/v1/automations/{id}":               ofAutomation(rights.OrderWork),
		"POST /api/v1/automations/{id}/on":              ofAutomation(rights.OrderWork),
		"POST /api/v1/automations/{id}/off":             ofAutomation(rights.OrderWork),
		"POST /api/v1/automations/{id}/run":             ofAutomation(rights.OrderWork),
		"POST /api/v1/automations/{id}/runs/{run}/stop": ofAutomation(rights.OrderWork),
		"POST /api/v1/automations/{id}/secret":          ofAutomation(rights.OrderWork),

		"GET /api/v1/history":                    ofPast,
		"GET /api/v1/history/{id}":               eachRead,
		"GET /api/v1/history/{id}/raw":           eachRead,
		"GET /api/v1/steps/stream":               ofPast,
		"GET /api/v1/records":                    ofPast,
		"GET /api/v1/records/export":             ofPast,
		"GET /api/v1/records/storage":            always(inAll(rights.ChangeInstallation, "Only the person whose Agenity this is sees that. It counts over all projects.")),
		"POST /api/v1/sessions/{name}/interrupt": agentInPath(rights.OrderWork),

		"GET /api/v1/sources":              asked("team", ofProject, rights.SeeProject),
		"PUT /api/v1/sources/registration": always(inAll(rights.ChangeInstallation, forAll)),
		"POST /api/v1/sources/{id}/places": func(c *aCall) []aim { // what is read there only whoever connects it finds
			var a struct{ Team string }
			c.body(&a)
			return []aim{ofProject(a.Team, rights.ReadHistory)}
		},

		// The notes that somebody brings along are theirs; the tickets, the rules and the pull request are the repository's.
		"GET /api/v1/arrivals":             broughtFrom(rights.OrderWork),
		"POST /api/v1/arrivals":            broughtFrom(rights.OrderWork),
		"GET /api/v1/arrivals/along":       broughtFrom(rights.SeeProject),
		"POST /api/v1/arrivals/{id}/sort":  ofBrought,
		"POST /api/v1/arrivals/{id}/begin": ofBrought,

		"GET /api/v1/home":     asked("project", ofProject, rights.SeeProject),
		"GET /api/v1/progress": asked("project", ofProject, rights.SeeProject),
		"POST /api/v1/home/visit": func(c *aCall) []aim {
			var a struct{ Project *string }
			if c.body(&a); a.Project != nil && *a.Project != "" {
				return []aim{ofProject(*a.Project, rights.SeeProject)}
			}
			return []aim{ownRows(rights.SeeProject)}
		},
		"GET /api/v1/crew":               each,
		"GET /api/v1/inbox":              each,
		"GET /api/v1/inbox/{id}":         ofItem(rights.SeeProject, false),
		"POST /api/v1/inbox/{id}/answer": ofItem(rights.OrderWork, true),
		"POST /api/v1/inbox/{id}/say":    ofItem(rights.OrderWork, true),
		"POST /api/v1/inbox/{id}/read":   ofItem(rights.SeeProject, false),
		"POST /api/v1/inbox/{id}/later":  ofItem(rights.SeeProject, false),
		"GET /api/v1/inbox/tells":        always(ownRows(rights.SeeProject)), // of which kinds they want to hear, and of no project
		"PUT /api/v1/inbox/tells":        always(ownRows(rights.SeeProject)),

		"GET /api/v1/for-you":                 each,
		"POST /api/v1/for-you/{id}/answer":    ofItem(rights.OrderWork, true),
		"POST /api/v1/for-you/{id}/take-back": ofItem(rights.OrderWork, true),
		"GET /api/v1/for-you/{id}/files/{n}":  ofItem(rights.SeeProject, false),
		"POST /api/v1/for-you/{id}/keep": func(c *aCall) []aim {
			var a struct{ For string }
			if c.body(&a); a.For == "project" {
				return ofItem(rights.OrderWork, false)(c)
			}
			return ofItem(rights.SeeProject, false)(c)
		},
		"GET /api/v1/loose":                                 always(ownRows(rights.SeeProject)),
		"POST /api/v1/loose":                                toProject,
		"POST /api/v1/loose/{id}/back":                      always(ownRows(rights.SeeProject)), // out of a project only who may order work there
		"GET /api/v1/artifacts":                             ofArtifacts,
		"GET /api/v1/artifacts/{id}":                        ofArtifact(seeing),
		"GET /api/v1/artifacts/{id}/versions/{n}/files/{k}": ofArtifact(seeing),
		"GET /api/v1/artifacts/{id}/versions/{n}/picture":   ofArtifact(seeing),
		"POST /api/v1/artifacts/{id}/keep":                  ofArtifact(keeping),
		"POST /api/v1/artifacts/{id}/current":               ofArtifact(ordering),
		"POST /api/v1/artifacts/{id}/raise":                 ofArtifact(raising),
		"DELETE /api/v1/artifacts/{id}":                     ofArtifact(func(c *aCall, a artifacts.Artifact) rights.Can { return c.s.removes(c.Context(), a) }),

		"POST /api/v1/mine":       ofNote,
		"PATCH /api/v1/mine/{id}": ofNote,

		"GET /api/v1/projects": each,
		"POST /api/v1/projects": func(c *aCall) []aim {
			var a projectAsk
			c.body(&a)
			return []aim{ofProject(a.Team, rights.ChangeProject), repository(a.Repo, rights.ChangeProject)}
		},
		"PATCH /api/v1/projects/{id}": func(c *aCall) []aim {
			var a projectAsk
			c.body(&a)
			all := []aim{c.s.shared(c.PathValue("id"), rights.ChangeProject)}
			if a.Team != "" {
				all = append(all, ofProject(a.Team, rights.ChangeProject))
			}
			return all
		},
		"DELETE /api/v1/projects/{id}":               ofShared(rights.ChangeProject),
		"POST /api/v1/projects/{id}/invitations":     ofShared(rights.ChangePeople),
		"DELETE /api/v1/projects/{id}/members/{who}": ofShared(rights.ChangePeople),
		"POST /api/v1/projects/{id}/wishes/{number}": ofShared(rights.OrderWork),
		"POST /api/v1/projects/join": func(c *aCall) []aim {
			var a projectAsk
			c.body(&a)
			return []aim{ofProject(a.Team, rights.ChangeProject)}
		},
		"POST /api/v1/projects/messages": func(c *aCall) []aim {
			var a projectAsk
			c.body(&a)
			_, local, _ := strings.Cut(a.To, "@")
			return []aim{c.s.shared(local, rights.OrderWork)}
		},
		"POST /api/v1/projects/free": func(c *aCall) []aim {
			var a projectAsk
			c.body(&a)
			return []aim{c.s.shared(a.Project, rights.OrderWork)}
		},
	}
	// The line of a phone names the parts of a project one by one.
	for _, part := range phoneReads {
		inWhich["GET /api/v1/teams/{name}/"+part] = ofTeam
	}
	// A connector is for everybody here.
	for _, route := range []string{"PUT /api/v1/connectors/{id}", "PUT /api/v1/connectors/jobs/{job}", "DELETE /api/v1/connectors/{id}", "POST /api/v1/connectors/{id}/try",
		"POST /api/v1/connectors/read", "POST /api/v1/connectors/trial", "POST /api/v1/connectors"} {
		inWhich[route] = always(inAll(rights.ChangeInstallation, forAll))
	}
	inWhich["GET /api/v1/teams"], inWhich["GET /api/v1/events/stream"] = each, eachRead
}

// newProjectOr is the list of the projects, or a new one.
func newProjectOr(c *aCall) []aim {
	if c.reads() {
		return []aim{ownRows(rights.SeeProject)}
	}
	var a struct{ Name, CanonPath string }
	c.body(&a)
	all := []aim{{what: begins, name: a.Name, needs: rights.OrderWork}}
	if a.CanonPath != "" {
		all = append(all, inAll(rights.UseMachine, "Only the person whose Agenity this is can name a file of this computer."))
	}
	return all
}

// newAgent is about the project in which an agent is to start. The repository and the folder are asked where they are known
// for certain, see runtime.Spawn.
func newAgent(c *aCall) []aim {
	var a beginAgent
	c.body(&a)
	all := []aim{{what: begins, name: a.Team, needs: rights.OrderWork}}
	if a.Beside != "" {
		all = append(all, overOne(a.Beside, rights.OrderWork))
	}
	if a.ProviderID == "" && a.CloneURL == "" && a.Beside == "" && a.Cwd != "" || a.ResumeUUID != "" || len(a.AgentArgs) > 0 {
		all = append(all, inAll(rights.UseMachine, "Only the person whose Agenity this is can start an agent in a folder of this computer. Choose a repository."))
	}
	return all
}

// ofAgent is all below the address of one agent.
func ofAgent(c *aCall) []aim {
	name, sub := c.under("/api/v1/sessions/")
	switch {
	case name == "_cleanup-orphans":
		return []aim{inAll(rights.SeeMachine, wholeMachine)}
	case name == runtime.Itself:
		return []aim{ownRows(rights.SeeProject)} // see itselfByName
	case sub == "attach":
		// Whoever writes into a terminal gives it work.
		if may, known := c.s.rightOver(c.Context(), name); known && may.Has(rights.OrderWork) && c.s.rt.GivesWork(name, c.s.who(c.Context())) == nil {
			return []aim{worker(name)}
		}
		c.looks = true
		return []aim{overOne(name, rights.ReadHistory)}
	case c.reads():
		return []aim{overOne(name, rights.ReadHistory)}
	case sub == "handoff": // the other one goes on with the conversation
		var a struct{ Target string }
		c.body(&a)
		return []aim{worker(name), worker(a.Target)}
	case slices.Contains([]string{"start", "start-fresh", "restart", "continue", "poke-prompt", "money", "stat-sheet"}, sub):
		return []aim{worker(name)}
	}
	return []aim{overOne(name, rights.OrderWork)}
}

// ofTeam is all below the address of one project.
func ofTeam(c *aCall) []aim {
	name, sub := c.under("/api/v1/teams/")
	switch {
	case sub == "resurrect":
		return []aim{inAll(rights.SeeMachine, wholeMachine), ofProject(name, rights.ChangeProject)}
	case c.reads() && slices.Contains([]string{"messages", "stream", "memory", "memory/search", "memory/open", "memory/related", "memory/ways", "memory/files", "memory/code", "found"}, sub), sub == "memory/read":
		return []aim{ofProject(name, rights.ReadHistory)}
	case c.reads():
		return []aim{ofProject(name, rights.SeeProject)}
	case sub == "messages": // a comment is written into the talk of the project
		return []aim{ofProject(name, rights.CommentProject)}
	case sub == "" && c.Method == http.MethodPatch:
		var a struct {
			NewName string `json:"new_name"`
		}
		c.body(&a)
		all := []aim{ofProject(name, rights.ChangeProject)}
		if a.NewName != "" && a.NewName != name {
			all = append(all, aim{what: fresh, name: a.NewName, needs: rights.ChangeProject})
		}
		return all
	case sub == "":
		return []aim{ofProject(name, rights.ChangeProject)}
	}
	return []aim{ofProject(name, rights.OrderWork)}
}

func ofMembership(c *aCall) []aim {
	if c.reads() {
		return []aim{ownRows(rights.SeeProject)}
	}
	if c.Method == http.MethodDelete {
		return []aim{ofProject(c.URL.Query().Get("team"), rights.OrderWork)}
	}
	var a struct{ Agent, Team string }
	c.body(&a)
	return []aim{worker(a.Agent), {what: begins, name: a.Team, needs: rights.OrderWork}}
}

// letIn is for who lets somebody in or gives them another right. The first person also passes on what is owned by somebody else.
func letIn(c *aCall) []aim {
	if c.s.who(c.Context()) == "" {
		return []aim{inAll(rights.OpenProject, "")}
	}
	return []aim{ofProject(c.PathValue("name"), rights.ChangePeople)}
}

// letGo is the same. Everybody may leave.
func letGo(c *aCall) []aim {
	if who := c.URL.Query().Get("who"); who != "" && who == c.s.me(c.Context()) {
		return []aim{ofProject(c.PathValue("name"), rights.SeeProject)}
	}
	return letIn(c)
}

// ofItem is about something that an agent has put before a person.
func ofItem(needs rights.Can, works bool) func(*aCall) []aim {
	return func(c *aCall) []aim {
		i, known := c.s.oneFor(c.Context(), c.PathValue("id"))
		if !known {
			return []aim{ownRows(rights.SeeProject)} // the route says that there is nothing
		}
		all := []aim{{what: inOne, name: i.Team, said: i.ID, needs: needs}}
		if name := c.s.rt.NameNow(i.By); name != "" && name != runtime.Itself {
			all = append(all, aim{what: overAgent, name: name, said: i.ID, needs: needs, works: works})
		}
		return all
	}
}

func ofNote(c *aCall) []aim {
	var a struct{ Team string }
	if c.body(&a); a.Team != "" {
		return []aim{ofProject(a.Team, rights.SeeProject)}
	}
	return []aim{ownRows(rights.SeeProject)}
}

func ofRound(needs rights.Can) func(*aCall) []aim {
	return func(c *aCall) []aim {
		is := aim{what: atRepository, said: c.PathValue("id"), needs: needs}
		if c.s.Rounds != nil {
			all := c.s.Rounds.Show("").Rounds
			if i := slices.IndexFunc(all, func(one checks.Round) bool { return one.ID == is.said }); i >= 0 {
				is.name = all[i].Repo
			}
		}
		return []aim{is}
	}
}

// ordersAt is for a route that names its repository in the body.
func ordersAt(c *aCall) []aim {
	var a struct{ Repo string }
	c.body(&a)
	return []aim{repository(a.Repo, rights.OrderWork)}
}

// ofStepRun is about the repository of the step that ran.
func ofStepRun(needs rights.Can) func(*aCall) []aim {
	return func(c *aCall) []aim {
		is := aim{what: atRepository, said: c.PathValue("id"), needs: needs}
		if c.s.Steps != nil {
			if r, there := c.s.Steps.RunOf(is.said); there {
				is.name = r.Repo
			}
		}
		return []aim{is}
	}
}

// ofAutomation is about the repository on which an automation works: it belongs to all who work there, whatever project began it.
func ofAutomation(needs rights.Can) func(*aCall) []aim {
	return func(c *aCall) []aim {
		is := aim{what: atRepository, said: c.PathValue("id"), needs: needs}
		if c.s.Automations != nil {
			is.name = c.s.Automations.ProjectOf(is.said)
		}
		return []aim{is}
	}
}

// inWhichItRuns is about the project that the description of an automation names. One without any gets an answer of the route.
func inWhichItRuns(c *aCall) []aim {
	var a struct{ Team, Project string }
	switch c.body(&a); {
	case a.Team != "":
		return []aim{ofProject(a.Team, rights.OrderWork)}
	case a.Project != "":
		return []aim{repository(a.Project, rights.OrderWork)}
	}
	return []aim{ownRows(rights.OrderWork)}
}

const beginFirst = "You are in no project that works in this repository. Begin one there first, then bring what you have."

// broughtFrom is about the repository that the page names behind the ?, for which somebody brings notes along.
func broughtFrom(needs rights.Can) func(*aCall) []aim {
	return func(c *aCall) []aim {
		q := c.URL.Query()
		repo := c.s.aboutRepo(q.Get("account"), q.Get("address"), q.Get("name"))
		if repo == "" {
			return []aim{ownRows(rights.SeeProject)} // the route asks which one it is
		}
		return []aim{{what: atRepository, name: repo, needs: needs, why: beginFirst}}
	}
}

// ofBrought is about the repository of a draft. One that whoever asks does not have gets its answer from the route.
func ofBrought(c *aCall) []aim {
	repo, err := c.s.repoOfArrival(c.s.who(c.Context()), c.PathValue("id"))
	switch {
	case err != nil:
		c.wrong = &no{http.StatusInternalServerError, map[string]any{"error": plain(err)}}
	case repo != "":
		return []aim{{what: atRepository, name: repo, needs: rights.OrderWork, why: beginFirst}}
	}
	return []aim{ownRows(rights.SeeProject)}
}

func ofShared(needs rights.Can) func(*aCall) []aim {
	return func(c *aCall) []aim { return []aim{c.s.shared(c.PathValue("id"), needs)} }
}

// teamOfShared is the project here that works on one which it shares with another Agenity (internal/project), known by its ID or
// its name here. One that there is not has the name that no project has.
func (s *Server) teamOfShared(which string) string {
	if s.Projects != nil && which != "" {
		for _, one := range s.Projects.List() {
			if one.ID == which || one.Local == which || one.Name == which {
				return one.Team
			}
		}
	}
	return noProject
}

// shared is about the project here of one that is shared.
func (s *Server) shared(which string, needs rights.Can) aim {
	return aim{what: inOne, name: s.teamOfShared(which), said: which, needs: needs}
}

// noProject is no name that a project can have, see runtime.CheckName. The first person gets what the route says to it.
const noProject = "/"

// ─── who may what ────────────────────────────────────────────────

// right is what whoever asks may do in a project.
func (s *Server) right(ctx context.Context, name string) rights.Can {
	if by := s.asker(ctx); by.Agent != "" {
		return s.rt.RightIn(name, by)
	}
	if person, private := runtime.ItselfTalkOf(name); private {
		if s.isMine(ctx, person, time.Time{}) {
			return rights.InProject
		}
		return 0
	}
	who := s.who(ctx)
	if s.rt != nil {
		if book := s.rt.Rights(); book != nil && askedBy(ctx).later {
			return book.In(name, who)
		} else if book != nil {
			return book.Of(name, who)
		}
	}
	if who == "" {
		return rights.InProject
	}
	return 0
}

// rightHere is what whoever asks may do in the installation: the first person runs it, and others have what a role gives them for
// everything. What is on the machine is of all projects, so nobody looks at that while several people use this Agenity.
func (s *Server) rightHere(ctx context.Context) (may rights.Can) {
	who := s.who(ctx)
	if s.rt != nil && s.rt.Rights() != nil {
		may = s.rt.Rights().Here(who)
	} else if who == "" {
		may = rights.Givable & rights.InInstallation
	}
	if s.alone() {
		may |= rights.SeeMachine
	}
	return may
}

// mayRead says whether whoever asks may read what the agents of a project say and do.
func (s *Server) mayRead(ctx context.Context, name string) bool {
	return s.right(ctx, name).Has(rights.ReadHistory)
}

// sees says whether whoever asks may know of a project.
func (s *Server) sees(ctx context.Context, name string) bool {
	return s.right(ctx, name).Has(rights.SeeProject)
}

// rightOver is what whoever asks may do with an agent, one of another Agenity included. known is false when there is none.
func (s *Server) rightOver(ctx context.Context, name string) (may rights.Can, known bool) {
	if name == runtime.Itself {
		return rights.InProject, true // each has a conversation of their own with it
	}
	if may, known := s.rt.RightOver(name, s.asker(ctx)); known {
		return may, true
	}
	if peer := s.registeredPeerByName(name); peer != nil {
		return s.right(ctx, peer.Team), true
	}
	return 0, false
}

// seesAgent says whether whoever asks may know of an agent. One that is gone is known to the first person alone: nobody can say
// any more in which project it was.
func (s *Server) seesAgent(ctx context.Context, name string) bool {
	may, known := s.rightOver(ctx, name)
	return known && may.Has(rights.SeeProject) || !known && s.who(ctx) == ""
}

// rightWhere is what whoever asks may do with an agent in its own project, whatever it does as a guest in others.
func (s *Server) rightWhere(ctx context.Context, name string, is runtime.Standing) rights.Can {
	if is.Team != "" && is.Team != "default" {
		return s.right(ctx, is.Team)
	}
	may, _ := s.rightOver(ctx, name)
	return may
}

// isTold says whether whoever asks may know of a line that stands in no project. agent is whom it is about or from, by the name
// that it had then. A line about none is for the person whom it names, and else for the first one, as all that is about the
// machine.
func (s *Server) isTold(ctx context.Context, agent, person string, at time.Time) bool {
	if agent != "" && agent != runtime.Itself {
		if may, known := s.rt.RightThen(agent, s.asker(ctx), at); known {
			return may.Has(rights.ReadHistory)
		}
		if peer := s.registeredPeerByName(agent); peer != nil {
			return s.sees(ctx, peer.Team)
		}
	}
	return s.isMine(ctx, person, at)
}

// readsInbox is isTold for what stands in the inbox.
func (s *Server) readsInbox(ctx context.Context, e runtime.HumanInboxEntry) bool {
	if e.Team != "" {
		return s.mayRead(ctx, e.Team)
	}
	return s.isTold(ctx, cmp.Or(e.By, e.About, e.From), e.Person, e.At)
}

// readsAlone is isTold for a message with an agent that is in no project.
func (s *Server) readsAlone(ctx context.Context, m *persistence.ChannelMessage) bool {
	with := m.AuthorID
	if with == "" && len(m.Mentions) > 0 {
		with = m.Mentions[0]
	}
	return s.isTold(ctx, with, m.Person, m.CreatedAt)
}

// readsTasks returns what says whether whoever asks reads a message between two. The message keeps in whose Talk it was said, and
// whoever reads that one reads it: the names of the two can be those of others by now. One that says none is of whoever knows
// both.
func (s *Server) readsTasks(ctx context.Context) func(t *persistence.Task) bool {
	reads := map[string]bool{} // by the ID of the channel
	inTalk := func(id string) bool {
		if may, done := reads[id]; done {
			return may
		}
		ch, err := s.ChannelStore.Get(ctx, id)
		if err != nil || ch == nil { // nobody can say whose it is
			return s.alone()
		}
		name := strings.TrimPrefix(ch.Name, "#")
		reads[id] = s.mayRead(ctx, name)
		_, private := runtime.ItselfTalkOf(name)
		if was, _, over := strings.Cut(name, "/"); over && !private { // it made room for another one of that name, see renameTalk
			reads[id] = s.right(ctx, was).Has(rights.ChangePeople)
		}
		return reads[id]
	}
	return func(t *persistence.Task) bool {
		if s.rt == nil {
			return true
		}
		var is a2a.SavedMessage
		if json.Unmarshal(t.InputBlob, &is) != nil {
			return s.isTold(ctx, "", "", t.CreatedAt)
		}
		if len(is.Channels) > 0 && s.ChannelStore != nil {
			return slices.ContainsFunc(is.Channels, inTalk)
		}
		return s.seesAll(ctx, []string{is.From, is.ContextID}, is.Person, t.CreatedAt)
	}
}

// seesAll says whether whoever asks may know of all the agents among these names. When none of them is known any more it is isTold.
func (s *Server) seesAll(ctx context.Context, names []string, person string, at time.Time) bool {
	sees := false
	for _, name := range names {
		if name == "" || name == runtime.Itself || runtime.IsPerson(name) {
			continue
		}
		may, known := s.rt.RightThen(name, s.asker(ctx), at)
		if known && !may.Has(rights.ReadHistory) {
			return false
		}
		sees = sees || known
	}
	return sees || s.isTold(ctx, "", person, at)
}

// seesEvent says whether an event is in a project of whoever asks, or about an agent there. What its Meta names is what it is
// about: with "team", "project" or "repo" a project, with "name", "agent", "target", "source" or "names" the agents.
func (s *Server) seesEvent(ctx context.Context, e runtime.Event) bool {
	text := func(key string) string { is, _ := e.Meta[key].(string); return is }
	if team := text("team"); team != "" {
		return s.sees(ctx, team)
	}
	if shared := text("project"); shared != "" {
		if team := s.teamOfShared(shared); team != noProject {
			return s.sees(ctx, team)
		}
	}
	if repo := text("repo"); repo != "" {
		return s.seesRepository(ctx, repo)
	}
	var agents []string
	for _, key := range []string{"name", "agent", "target", "source"} {
		if name := text(key); name != "" {
			agents = append(agents, name)
		}
	}
	names, _ := e.Meta["names"].([]string)
	agents = append(agents, names...)
	if e.Actor != "runtime" && e.Actor != "person" {
		agents = append(agents, e.Actor)
	}
	return s.seesAll(ctx, agents, e.Person, e.At)
}

// theirProjects answers GET /api/v1/teams: the projects of whoever asks, and who is in each with which right. The first person
// also sees the names of the others and who owns them: they pass one on when its owner leaves.
func (s *Server) theirProjects(ctx context.Context) map[string]any {
	type one struct {
		Name string     `json:"name"`
		May  rights.Set `json:"may"`
		Can  rights.Can `json:"can"` // May is none for whoever has a role in another way
		You  bool       `json:"you,omitempty"`
	}
	type project struct {
		May    rights.Set `json:"may"`
		Can    rights.Can `json:"can"`
		People []one      `json:"people"`
	}
	type others struct {
		Name   string   `json:"name"`
		Owners []string `json:"owners"`
		PassOn bool     `json:"pass_on,omitempty"` // none of them uses this Agenity any more
	}
	teams := slices.DeleteFunc(s.rt.ListTeams(), func(t *runtime.Team) bool { return !s.sees(ctx, t.Name) })
	is := map[string]any{"teams": teams}
	book := s.rt.Rights()
	if book == nil || s.alone() {
		return is
	}
	theirs, elsewhere, opens := map[string]project{}, []others{}, s.rightHere(ctx).Has(rights.OpenProject)
	for _, name := range s.rt.AllProjects() {
		if name == "default" {
			continue
		}
		if can := s.right(ctx, name); can.Has(rights.SeeProject) {
			p := project{May: book.Set(name, s.who(ctx)), Can: can, People: []one{}}
			for _, who := range book.People(name) {
				if who.Mail == "" && s.isHere(who.Person) {
					p.People = append(p.People, one{s.nameOf(who.Person), who.May, who.Can, who.Person == s.who(ctx)})
				}
			}
			theirs[name] = p
		} else if opens {
			p := others{Name: name, Owners: []string{}, PassOn: s.who(ctx) == "" && s.nobodysNow(name)}
			for _, id := range book.Owners(name) {
				p.Owners = append(p.Owners, s.nameOf(id))
			}
			elsewhere = append(elsewhere, p)
		}
	}
	is["rights"] = theirs
	if opens {
		is["elsewhere"] = elsewhere
	}
	return is
}

// isHere says whether somebody uses this Agenity now, "" is the first person.
func (s *Server) isHere(id string) bool { return slices.Contains(s.everybody(), id) }

// errNobody is for an agent that somebody may know nothing about, and for one that there is not.
var errNobody = errors.New("There is no agent of this name in a project that you are in.")

// mayTell says why an agent gets no message that whoever asks writes in the talk of a project, or nil. In that talk a guest of the
// project is one of it, else its right is the least in all in which it is.
func (s *Server) mayTell(ctx context.Context, team, name string) error {
	if name == runtime.Itself || s.rt == nil {
		return nil
	}
	may, known := s.rightOver(ctx, name)
	if team != "" && team != "default" && slices.Contains(s.teamMembersOf(team), name) {
		may, known = s.right(ctx, team), true
	}
	from := askedBy(ctx).agent
	switch {
	case !known && s.alone():
		return nil // whoever delivers it says that there is none
	case !known || !may.Has(rights.SeeProject):
		return errNobody
	case !may.Has(rights.OrderWork) && from != "":
		return errors.New("Somebody who reads in the project of " + from + " orders no work in that of " + name + ", so nothing goes from one to the other.")
	case !may.Has(rights.OrderWork):
		return errors.New("You look at the project of " + name + " and comment. It gets work from those who order work in it.")
	case from != "":
		return s.rt.PassesOnTo(from, name)
	}
	return s.rt.GivesWork(name, s.who(ctx))
}

// comments says whether what whoever asks writes to a project gives nobody work: they look at it and comment.
func (s *Server) comments(ctx context.Context, team string) bool {
	return team != "" && team != "default" && !s.right(ctx, team).Has(rights.OrderWork)
}

// agentsSeen are the names of all agents that whoever asks may know.
func (s *Server) agentsSeen(ctx context.Context) []string {
	return slices.DeleteFunc(s.allAgents(), func(name string) bool { return !s.seesAgent(ctx, name) })
}

// rightAt is what whoever asks may do with a repository, see runtime.RightAt.
func (s *Server) rightAt(ctx context.Context, address string) (may rights.Can, known bool) {
	may, known, _ = s.rt.RightAt(address, s.asker(ctx))
	return may, known
}

// seesRepository says whether whoever asks may see what happens in a repository.
func (s *Server) seesRepository(ctx context.Context, address string) bool {
	may, _ := s.rightAt(ctx, address)
	return may.Has(rights.SeeProject)
}

// alone says whether one person uses this Agenity, so that there is nobody from whom something is kept.
func (s *Server) alone() bool { return s.People == nil || s.People.Alone() }

// ─── the check ───────────────────────────────────────────────────

// no is why somebody does not get what they ask for.
type no struct {
	status int
	says   map[string]any
}

func (n *no) write(w http.ResponseWriter) { writeJSON(w, n.status, n.says) }

// noSuch is the same for a project that somebody is not in and for one that there is not: nobody learns which it is.
func noSuch(name string) *no {
	return &no{http.StatusNotFound, map[string]any{"error": fmt.Sprintf("There is nothing with the name %q in a project that you are in.", name)}}
}

// strangersMay are the calls with which a stranger writes something all the same though they only read here (internal/rights/let_in.go): what
// they have read, where they are, their own way to sign in. No other sees any of it, and no agent. Every other call that changes something is
// refused in front of its route, whatever the route asks for itself, so a new one is closed to them until it stands here. What takes something
// away is asked as it is for everybody: their own things they can always take with them.
var strangersMay = map[string]bool{
	"PUT /api/v1/me":                 true,
	"PUT /api/v1/phone":              true,
	"POST /api/v1/here":              true,
	"POST /api/v1/home/visit":        true,
	"POST /api/v1/chats/{name}/read": true,
	"POST /api/v1/inbox/{id}/read":   true,
	"POST /api/v1/inbox/{id}/later":  true,
	"POST /api/v1/people/sign-out":   true,
}

// onlyReads says why a stranger may not call this, or nil.
func (s *Server) onlyReads(route string, c *aCall) *no {
	if c.reads() || c.Method == http.MethodDelete || strangersMay[route] || s.rt == nil || !s.startsNothing(c.Context()) {
		return nil
	}
	return &no{http.StatusForbidden, map[string]any{"error": rights.ErrNotLetIn.Error()}}
}

// inProject lets a route answer when whoever asks has the right that it needs, and ends what is still open when they lose it: a
// stream, a terminal.
func (s *Server) inProject(route string, do http.Handler) http.Handler {
	if whoMay[route] == anybody {
		return do
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := &aCall{Request: r, s: s}
		if why := s.onlyReads(route, c); why != nil {
			why.write(w)
			return
		}
		if _, none := namesNone[route]; none || s.rt == nil {
			do.ServeHTTP(w, r)
			return
		}
		var all []aim
		if reads := inWhich[route]; reads != nil {
			all = reads(c)
		}
		if len(all) == 0 && c.wrong == nil {
			fmt.Fprintf(os.Stderr, "error: nobody has written down in which project %s is\n", route)
			c.wrong = &no{http.StatusForbidden, map[string]any{"error": "Nobody may call this address."}}
		}
		if c.wrong != nil {
			c.wrong.write(w)
			return
		}
		for _, one := range all {
			if why := s.may(r.Context(), one); why != nil {
				why.write(w)
				return
			}
		}
		s.notesPlace(r.Context(), all)
		if c.looks {
			r = r.WithContext(context.WithValue(r.Context(), looksKey{}, true))
		}
		book := s.rt.Rights()
		if book == nil || !c.reads() { // what somebody does is done now, also when it takes their own right away
			do.ServeHTTP(w, r)
			return
		}
		for i := range all { // an agent can get another name while somebody looks at it
			if all[i].what == overAgent && all[i].name != runtime.Itself {
				all[i].name = s.rt.IDNow(all[i].name)
			}
		}
		over, stop := book.While(context.WithoutCancel(r.Context()), func() bool {
			return !slices.ContainsFunc(all, func(one aim) bool { return s.isOver(r.Context(), one) })
		})
		defer stop()
		untilOver(w, r, over, do.ServeHTTP)
	})
}

// isOver says whether somebody may not have open any more what they could open. What is gone ends by itself.
func (s *Server) isOver(ctx context.Context, one aim) bool {
	switch one.what {
	case here:
		return !s.rightHere(ctx).Has(one.needs)
	case inOne:
		return !s.right(ctx, one.name).Has(one.needs)
	case overAgent:
		may, known := s.rightOver(ctx, one.name)
		return known && (!may.Has(one.needs) || one.works && errors.As(s.rt.GivesWork(s.rt.NameNow(one.name), s.who(ctx)), new(runtime.NotYours)))
	case atRepository:
		may, known := s.rightAt(ctx, one.name)
		return known && !may.Has(one.needs)
	}
	return false
}

// may says why whoever asks does not get this, or nil. A stranger who only reads here hears that, and who can change it.
func (s *Server) may(ctx context.Context, one aim) *no {
	why := s.mayNot(ctx, one)
	if why != nil && why.status == http.StatusForbidden && one.what != here && one.needs&^rights.Reading != 0 && s.startsNothing(ctx) {
		return &no{http.StatusForbidden, map[string]any{"error": rights.ErrNotLetIn.Error()}}
	}
	return why
}

func (s *Server) startsNothing(ctx context.Context) bool {
	book := s.rt.Rights()
	return book != nil && book.StartsNothing(s.who(ctx))
}

func (s *Server) mayNot(ctx context.Context, one aim) *no {
	first := s.who(ctx) == ""
	switch one.what {
	case eachOwn:
		return nil
	case here:
		if !s.rightHere(ctx).Has(one.needs) {
			return &no{http.StatusForbidden, map[string]any{"error": one.why}}
		}
		return nil
	case begins, fresh:
		return s.mayBegin(ctx, one)
	case inOne:
		may := s.right(ctx, one.name)
		_, private := runtime.ItselfTalkOf(one.name)
		return s.enough(one, may, s.rightHere(ctx).Has(rights.OpenProject) && !private && s.rt.Exists(one.name), one.name)
	case overAgent:
		may, known := s.rightOver(ctx, one.name)
		if !known && first {
			return nil // the route says that there is none
		}
		if why := s.enough(one, may, known && s.rightHere(ctx).Has(rights.OpenProject), s.teamNow(one.name)); why != nil {
			return why
		}
		if one.works {
			if err := s.rt.GivesWork(one.name, s.who(ctx)); err != nil {
				return notYours(err)
			}
		}
		return nil
	case atRepository:
		may, known := s.rightAt(ctx, one.name)
		if !known && first {
			return nil
		}
		if one.why != "" && !may.Has(rights.SeeProject) {
			return &no{http.StatusNotFound, map[string]any{"error": one.why}}
		}
		return s.enough(one, may, false, "")
	}
	return noSuch(cmp.Or(one.said, one.name))
}

func (s *Server) mayBegin(ctx context.Context, one aim) *no {
	book, who := s.rt.Rights(), s.who(ctx)
	if book == nil {
		return nil
	}
	if one.what == begins && book.StartsNothing(who) {
		return &no{http.StatusForbidden, map[string]any{"error": rights.ErrNotLetIn.Error()}}
	}
	exists := s.rt.Exists(one.name)
	switch {
	case one.name == "" || one.name == "default":
		if who != "" {
			return &no{http.StatusBadRequest, map[string]any{"error": "Say in which project it works."}}
		}
		return nil
	case one.what == begins && exists && book.Of(one.name, who).Has(rights.OrderWork):
		return nil
	case one.what == begins && exists:
		if may := book.Of(one.name, who); may.Has(rights.SeeProject) {
			return s.enough(ofProject(one.name, rights.OrderWork), may, false, one.name)
		}
		return &no{http.StatusConflict, map[string]any{"error": rights.ErrTaken.Error()}}
	}
	if err := book.Free(one.name, who); err != nil {
		return &no{http.StatusConflict, map[string]any{"error": err.Error()}}
	}
	return nil
}

// enough compares what somebody may with what they need. mayOpen is for whoever can look into a project of others.
func (s *Server) enough(one aim, may rights.Can, mayOpen bool, in string) *no {
	switch {
	case may.Has(one.needs):
		return nil
	case !may.Has(rights.SeeProject) && mayOpen:
		return &no{http.StatusForbidden, map[string]any{"error": "You are not in this project. You can look into it, and those who own it see that.", "look": in}}
	case !may.Has(rights.SeeProject):
		return noSuch(cmp.Or(one.said, one.name))
	}
	owners := "who owns this project"
	if book := s.rt.Rights(); book != nil && in != "" {
		var names []string
		for _, id := range book.Owners(in) {
			names = append(names, s.nameOf(id))
		}
		if names = slices.DeleteFunc(names, func(name string) bool { return name == "" }); len(names) > 0 {
			owners = strings.Join(names, " or ")
		}
	}
	says := "To do that in this project, ask " + owners + "."
	switch {
	case one.needs.Has(rights.ChangeProject) || one.needs.Has(rights.ChangePeople):
		says = "Only " + owners + " can do that."
	case one.needs == rights.OrderWork && may.Has(rights.CommentProject):
		says = "You look at this project and comment. To order work in it, ask " + owners + "."
	}
	return &no{http.StatusForbidden, map[string]any{"error": says}}
}

// notYours is for somebody whose words would give an agent work that runs on what somebody else has connected.
func notYours(err error) *no {
	says := map[string]any{"error": err.Error()}
	if is := (runtime.NotYours{}); errors.As(err, &is) {
		says["take_over"], says["who"] = is.Agent, is.Who
	}
	return &no{http.StatusConflict, says}
}

// teamNow is the project of an agent.
func (s *Server) teamNow(name string) string {
	is, _ := s.rt.Standing(cmp.Or(s.rt.NameNow(name), name))
	return is.Team
}

type looksKey struct{}

// onlyLooks says that whoever has opened a terminal may not write into it.
func onlyLooks(ctx context.Context) bool { is, _ := ctx.Value(looksKey{}).(bool); return is }
