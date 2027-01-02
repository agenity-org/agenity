package runtimehttp

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/signedin"
	"github.com/agenity-org/agenity/internal/signin"
	"github.com/agenity-org/agenity/internal/trouble"
)

// Who asks is known before any route does something, and whoMay says of each route who may call it
// (docs/adr/0029). A route without a line there answers nobody.

type access int

const (
	// anybody needs no sign-in: the route shows nothing of anybody's, or asks for a proof of its own.
	anybody access = iota + 1
	// aPerson is everybody who is signed in. What they may in a project is asked behind this, see whose_project.go.
	// What belongs to one person alone the route looks up itself, by askedBy.
	aPerson
	// theFirst is the person whose Agenity it is: they alone say who comes in.
	theFirst
)

// whoMay has a line for every route of Handler, as it is given to the mux.
var whoMay = map[string]access{
	"/":                    anybody, // the page and its files; an address below /api is no page, see mayCall
	"/healthz":             anybody,
	"/v0.9.2/":             anybody, // an old address of the page
	"/a2a/":                anybody, // cards of the agents: names, no words
	"/jsonrpc":             anybody, // says that it is gone, as the next two
	a2a.AgentCardPath:      anybody,
	a2a.AgentCardAliasPath: anybody,
	a2a.JWKSPath:           anybody, // public keys
	"GET " + gitSignInBack: anybody, // the Git server sends the browser, which shows the cookie of the one that began
	"GET " + gitAppMade:    anybody, // so does the Git service
	"GET " + gitAppSeen:    anybody, // it only leads to the page
	"POST " + comeInAt:     anybody, // asks for the code of a link
	"GET " + signInAt:      anybody, // the name on a button
	"GET " + signin.Back:   anybody, // asks for a cookie of the browser that began, and for what the service has signed
	// The first says only where to go. The second asks for a cookie that the way back has set a moment ago.
	"POST " + signInAt + "/begin":   anybody,
	"POST " + signInAt + "/session": anybody,
	"GET " + signInAt + "/about":    aPerson, // each what they may know
	"POST " + signInAt + "/join":    aPerson,
	"POST " + signInAt + "/try":     theFirst,
	"POST " + signInAt + "/use":     theFirst,
	"PUT " + signInAt:               theFirst,
	"DELETE " + signInAt:            theFirst,
	"POST " + signInAt + "/push":    theFirst,
	"DELETE " + signInAt + "/push":  theFirst,
	"/scim/":                        anybody, // each address below asks for the key of the sign-in service, see scim.go
	"/webrtc/offer":                 theFirst,
	"/webrtc/ice":                   theFirst,
	"/api/v1/runners":               aPerson,
	"/api/v1/jwt/mint":              theFirst,
	"/api/v1/federation/jwt":        theFirst,
	// A runner is a program that this Agenity starts with its own token. It speaks for no person, and for any agent.
	"/api/v1/runners/register": theFirst,

	"GET /api/v1/people": aPerson,

	"GET " + accessAt:                     aPerson, // each what they may know
	"POST " + accessAt + "/roles":         aPerson, // whoever may change users, see inWhich
	"PATCH " + accessAt + "/roles/{id}":   aPerson,
	"DELETE " + accessAt + "/roles/{id}":  aPerson,
	"POST " + accessAt + "/grants":        aPerson, // whoever may say who is in the project, or change users
	"DELETE " + accessAt + "/grants/{id}": aPerson,
	"POST " + accessAt + "/groups":        aPerson, // whoever may change users, see inWhich
	"PATCH " + accessAt + "/groups/{id}":  aPerson,
	"DELETE " + accessAt + "/groups/{id}": aPerson,

	"GET " + accessAt + "/of":             aPerson, // for themselves, or whoever may change users
	"DELETE " + accessAt + "/mail/{mail}": aPerson,

	"PATCH /api/v1/people/me":   aPerson,
	"POST /api/v1/people":       aPerson, // whoever may change users, see inWhich
	"PATCH /api/v1/people/{id}": aPerson,

	"DELETE /api/v1/people/browsers/{id}": aPerson, // only their own
	"POST /api/v1/people/sign-out":        aPerson,
	"POST /api/v1/people/links":           aPerson, // see mayLink
	"DELETE /api/v1/people/links/{id}":    aPerson,
	"DELETE /api/v1/people/{id}":          aPerson, // whoever may change users, see inWhich
	"POST /api/v1/people/{id}/block":      aPerson,
	"POST /api/v1/people/{id}/back":       aPerson,
	"GET /api/v1/people/{id}/git":         theFirst,

	// Documents that lie elsewhere (docs/adr/0050): each only for their own connections.
	"GET /api/v1/sources":                             aPerson,
	"PUT /api/v1/sources/registration":                theFirst, // others would sign in at whatever it names
	"POST /api/v1/sources/sign-in":                    aPerson,
	"POST /api/v1/sources/code":                       aPerson,
	"GET /api/v1/sources/code":                        aPerson,
	"POST /api/v1/sources/services":                   aPerson, // with their own account there
	"GET /api/v1/sources/{id}/drives":                 aPerson,
	"GET /api/v1/sources/{id}/folders":                aPerson,
	"POST /api/v1/sources/{id}/places":                aPerson,
	"DELETE /api/v1/sources/{id}/places/{place}":      aPerson,
	"POST /api/v1/sources/{id}/places/{place}/answer": aPerson,
	"POST /api/v1/sources/{id}/read":                  aPerson,
	"DELETE /api/v1/sources/{id}":                     aPerson,
	"GET " + sourcesBack:                              anybody, // the cookie says who began it, and the state that it is the same sign-in

	// The Inbox, see inbox.go: each only for what is for them.
	"GET /api/v1/inbox":              aPerson,
	"GET /api/v1/inbox/{id}":         aPerson,
	"POST /api/v1/inbox/{id}/answer": aPerson,
	"POST /api/v1/inbox/{id}/say":    aPerson,
	"POST /api/v1/inbox/{id}/read":   aPerson,
	"POST /api/v1/inbox/{id}/later":  aPerson,
	"GET /api/v1/inbox/tells":        aPerson,
	"PUT /api/v1/inbox/tells":        aPerson,
	"POST /api/v1/here":              aPerson,
	// What agents did, and who has changed what (docs/adr/0069). Whether somebody may read it of a project says inWhich.
	"GET /api/v1/history":                    aPerson,
	"GET /api/v1/history/{id}":               aPerson,
	"GET /api/v1/history/{id}/raw":           aPerson,
	"GET /api/v1/steps/stream":               aPerson,
	"GET /api/v1/records":                    aPerson,
	"GET /api/v1/records/export":             aPerson,
	"GET /api/v1/records/storage":            aPerson,
	"POST /api/v1/sessions/{name}/interrupt": aPerson,

	"/api/v1/sessions":                                           aPerson,
	"/api/v1/sessions/":                                          aPerson,
	"GET /api/v1/sessions/{name}/changes":                        aPerson,
	"GET /api/v1/sessions/{name}/files":                          aPerson,
	"/api/v1/audit/events":                                       aPerson,
	"/api/v1/claude-sessions":                                    aPerson,
	"/api/v1/folders/recent":                                     aPerson,
	"/api/v1/folders/trusted":                                    aPerson,
	"/api/v1/folders/git-info":                                   aPerson,
	"/api/v1/folders/git-setup":                                  aPerson,
	"/api/v1/teams":                                              aPerson,
	"/api/v1/teams/":                                             aPerson,
	"/api/v1/teams/saved":                                        aPerson,
	"GET /api/v1/teams/{name}/tickets/{number}":                  aPerson,
	"GET /api/v1/teams/{name}/board":                             aPerson,
	"POST /api/v1/teams/{name}/pause":                            aPerson,
	"GET /api/v1/teams/{name}/people":                            aPerson,
	"POST /api/v1/teams/{name}/people":                           aPerson,
	"DELETE /api/v1/teams/{name}/people":                         aPerson,
	"POST /api/v1/teams/{name}/open":                             aPerson,
	"POST /api/v1/sessions/{name}/take-over":                     aPerson,
	"GET /api/v1/teams/{name}/tickets/{number}/pictures/{proof}": aPerson,
	"/api/v1/transcript":                                         aPerson,
	"GET /api/v1/chats":                                          aPerson,
	"GET /api/v1/chats/{name}/messages":                          aPerson,
	"POST /api/v1/chats/{name}/messages":                         aPerson,
	"POST /api/v1/chats/{name}/read":                             aPerson,
	"GET /api/v1/itself":                                         aPerson,
	"PUT /api/v1/itself":                                         aPerson,
	"GET /api/v1/me":                                             aPerson,
	"PUT /api/v1/me":                                             aPerson,
	"/api/v1/memberships":                                        aPerson,
	"/api/v1/reviews/":                                           aPerson,
	"/api/v1/workspaces":                                         aPerson,
	"/api/v1/workspaces/":                                        aPerson,
	"/api/v1/events":                                             aPerson,
	"/api/v1/events/stream":                                      aPerson,
	"/api/v1/templates":                                          aPerson,
	"/api/v1/templates/":                                         aPerson,
	"/api/v1/prompts/":                                           aPerson,
	"/api/v1/runtime/global-md":                                  aPerson,
	"/api/v1/git-providers":                                      aPerson,
	"/api/v1/git-providers/":                                     aPerson,
	"/api/v1/repo-address":                                       aPerson,
	"GET /api/v1/setup":                                          aPerson,
	"PUT /api/v1/setup":                                          aPerson,
	"POST /api/v1/setup/models":                                  aPerson,
	"DELETE /api/v1/setup/models/{id}":                           aPerson,
	"GET /api/v1/repositories":                                   aPerson,
	"POST /api/v1/repositories":                                  aPerson,
	"POST /api/v1/git-accounts/sign-in":                          aPerson,
	"GET /api/v1/git-apps":                                       aPerson,
	"POST /api/v1/git-apps":                                      aPerson,
	"PATCH /api/v1/git-apps":                                     aPerson,
	"POST /api/v1/git-apps/look":                                 aPerson,
	"/api/v1/kanban":                                             aPerson,
	"/api/v1/kanban/move":                                        aPerson,
	"POST /api/v1/kanban/size":                                   aPerson,
	"POST /api/v1/kanban/epic":                                   aPerson,
	"POST /api/v1/kanban/epics":                                  aPerson,
	"POST /api/v1/kanban/tickets":                                aPerson,
	"GET /api/v1/register":                                       aPerson,
	"GET /api/v1/speech":                                         aPerson,
	"POST /api/v1/speech/listen":                                 aPerson,
	"POST /api/v1/speech/say":                                    aPerson,
	"POST /api/v1/speech/begin":                                  aPerson,
	"GET /api/v1/speech/files/{sum}":                             aPerson,
	"GET /api/v1/voice":                                          aPerson,
	"PUT /api/v1/voice":                                          aPerson,
	"POST /api/v1/voice/connect":                                 aPerson,
	"/api/v1/vault":                                              aPerson,
	"/api/v1/vault/":                                             aPerson,
	"/api/v1/vault/providers":                                    aPerson,
	"/api/v1/agents":                                             aPerson,
	"/api/v1/agents/":                                            aPerson,
	"/api/v1/agent-types":                                        aPerson,
	"/api/v1/grants":                                             aPerson,
	"/api/v1/grants/":                                            aPerson,
	"GET " + whoDoesWhatAt:                                       aPerson,
	"PUT " + whoDoesWhatAt:                                       aPerson,
	"POST " + whoDoesWhatAt + "/back":                            aPerson,
	"GET " + limitsAt:                                            aPerson,
	"GET " + technicalAt:                                         aPerson,
	"PUT " + limitsAt:                                            aPerson,
	"POST " + limitsAt + "/back":                                 aPerson,
	"GET " + textsAt:                                             aPerson,
	"PUT " + textsAt:                                             aPerson,
	"POST " + textsAt + "/back":                                  aPerson,
	"GET " + keysAt:                                              aPerson,
	"GET /api/v1/connectors":                                     aPerson, // docs/adr/0077; what holds for everybody: inWhich
	"GET /api/v1/connectors/{id}/picture":                        aPerson,
	"GET /api/v1/connectors/{id}/uses":                           aPerson,
	"POST /api/v1/connectors/{id}/try":                           aPerson,
	"POST /api/v1/connectors/{id}/account":                       aPerson,
	"PUT /api/v1/connectors/{id}":                                aPerson,
	"PUT /api/v1/connectors/jobs/{job}":                          aPerson,
	"GET /api/v1/connectors/jobs/git-server":                     aPerson,
	"GET /api/v1/connectors/jobs/place":                          aPerson,
	"DELETE /api/v1/connectors/{id}":                             aPerson,
	"POST /api/v1/connectors/{id}/ask-again":                     aPerson,
	"POST /api/v1/connectors/{id}/tell-again":                    aPerson,
	"POST /api/v1/connectors/read":                               aPerson,
	"POST /api/v1/connectors/trial":                              aPerson,
	"POST /api/v1/connectors":                                    aPerson,
	"POST /api/v1/connectors/{id}/there":                         aPerson, // docs/adr/0090
	"POST /api/v1/connectors/{id}/sign-in":                       aPerson,
	"GET " + signedin.Back:                                       anybody, // the cookie says who began it, and the state that it is the same sign-in
	"GET " + signedin.Document:                                   anybody, // what Agenity is, without anything of anybody
	"PUT " + costlyAt:                                            aPerson,
	"POST " + needsAt:                                            aPerson,
	"POST " + hasReadAt:                                          aPerson,
	"GET /api/v1/skill-fit":                                      aPerson,
	"PUT /api/v1/skill-fit":                                      aPerson,
	"POST /api/v1/skill-fit/measure":                             aPerson,
	"GET /api/v1/skills":                                         aPerson,
	"POST " + libraryAt:                                          aPerson,
	"PUT " + libraryAt:                                           aPerson,
	"POST " + libraryAt + "/back":                                aPerson,
	"POST " + libraryAt + "/remove":                              aPerson,
	"GET /api/v1/roles":                                          aPerson,
	"GET /api/v1/roles/{id}":                                     aPerson,
	"GET " + rolesAt:                                             aPerson,
	"PUT " + rolesAt:                                             aPerson,
	"POST " + rolesAt:                                            aPerson,
	"POST " + rolesAt + "/back":                                  aPerson,
	"PUT " + lifeAt:                                              aPerson,
	"POST " + rolesAt + "/remove":                                aPerson,
	"GET /api/v1/economy":                                        aPerson,
	"GET /api/v1/rounds":                                         aPerson,
	"GET /api/v1/rounds/{id}/log":                                aPerson,
	"POST /api/v1/rounds/{id}/again":                             aPerson,
	"POST /api/v1/rounds/{id}/allow":                             aPerson,
	"PUT /api/v1/rounds/settings":                                aPerson,
	// Who may say yes, and whose key it is, the routes look up themselves (steps.go).
	"GET /api/v1/steps":                   aPerson,
	"POST /api/v1/steps":                  aPerson,
	"POST /api/v1/steps/drop":             aPerson,
	"POST /api/v1/steps/allow":            aPerson,
	"POST " + stepStarts:                  aPerson,
	"POST " + stepStands:                  aPerson,
	"POST /api/v1/steps/keys":             aPerson,
	"POST /api/v1/steps/run":              aPerson,
	"GET /api/v1/steps/file":              aPerson,
	"GET /api/v1/steps/runs/{id}":         aPerson,
	"GET /api/v1/steps/runs/{id}/log":     aPerson,
	"POST /api/v1/steps/runs/{id}/{what}": aPerson,
	"GET /api/v1/clusters":                aPerson,
	"POST /api/v1/clusters":               theFirst, // the code of every project can go there
	"POST /api/v1/clusters/{id}/again":    theFirst,
	"DELETE /api/v1/clusters/{id}":        theFirst,
	"GET " + BuildingPath:                 anybody, // asks for a key that Agenity knows, see internal/buildings
	"GET " + BuildingPath + "/{file}":     anybody, // the chart for such a cluster, with no secret in it
	"/api/v1/canon":                       aPerson,
	"/api/v1/canon/history":               aPerson,
	"/api/v1/canon/rollback":              aPerson,
	"/api/v1/peers":                       aPerson,
	"/api/v1/peers/register":              theFirst, // whoever is registered under a name gets what is written to it
	"/api/v1/peers/":                      theFirst,
	"/api/v1/tasks":                       aPerson,
	"/api/v1/tasks/":                      aPerson,
	"/api/v1/discovery/":                  aPerson,
	"/api/v1/claude-accounts":             aPerson,
	"/api/v1/claude-accounts/":            aPerson,
	"/api/v1/claude-logins":               aPerson,
	"/api/v1/claude-logins/":              aPerson,
	"GET /api/v1/phones":                  aPerson,
	"POST /api/v1/phones":                 aPerson,
	"DELETE /api/v1/phones/{id}":          aPerson,

	// What they give and take is that of whoever asks, see for_you.go.
	"GET /api/v1/home":                    aPerson,
	"POST /api/v1/home/visit":             aPerson,
	"GET /api/v1/crew":                    aPerson,
	"GET /api/v1/progress":                aPerson,
	"GET /api/v1/for-you":                 aPerson,
	"GET /api/v1/asks":                    aPerson,
	"POST /api/v1/for-you/{id}/answer":    aPerson,
	"POST /api/v1/for-you/{id}/take-back": aPerson,
	"POST /api/v1/for-you/{id}/keep":      aPerson,
	"GET /api/v1/for-you/{id}/files/{n}":  aPerson,
	"GET /api/v1/kept":                    aPerson,
	"GET /api/v1/kept/{id}/files/{n}":     aPerson,
	"DELETE /api/v1/kept/{id}":            aPerson,
	// What waits for one person, and what is theirs, artifacts.go tells apart.
	"GET /api/v1/loose":                                 aPerson,
	"POST /api/v1/loose":                                aPerson,
	"POST /api/v1/loose/{id}/back":                      aPerson,
	"GET /api/v1/artifacts":                             aPerson,
	"GET /api/v1/artifacts/{id}":                        aPerson,
	"GET /api/v1/artifacts/{id}/versions/{n}/files/{k}": aPerson,
	"GET /api/v1/artifacts/{id}/versions/{n}/picture":   aPerson,
	"POST /api/v1/artifacts/{id}/keep":                  aPerson,
	"POST /api/v1/artifacts/{id}/current":               aPerson,
	"POST /api/v1/artifacts/{id}/raise":                 aPerson,
	"DELETE /api/v1/artifacts/{id}":                     aPerson,

	// The same, see mine.go: nobody reads, counts or changes what somebody else has said for themselves.
	"GET /api/v1/mine":                aPerson,
	"GET /api/v1/mine/search":         aPerson,
	"GET /api/v1/mine/open":           aPerson,
	"GET /api/v1/mine/along":          aPerson,
	"POST /api/v1/mine":               aPerson,
	"PUT /api/v1/mine/off-the-record": aPerson,
	"PATCH /api/v1/mine/{id}":         aPerson,
	"DELETE /api/v1/mine/{id}":        aPerson,
	"DELETE /api/v1/mine":             aPerson,

	// The same, see arrive.go: what somebody brings along is theirs until they say yes to it.
	"GET /api/v1/arrivals":                            aPerson,
	"POST /api/v1/arrivals":                           aPerson,
	"GET /api/v1/arrivals/along":                      aPerson,
	"PATCH /api/v1/arrivals/{id}":                     aPerson,
	"DELETE /api/v1/arrivals/{id}":                    aPerson,
	"POST /api/v1/arrivals/{id}/sort":                 aPerson,
	"POST /api/v1/arrivals/{id}/begin":                aPerson,
	"GET /api/v1/arrivals/{id}/files/{n}":             aPerson,
	"GET /api/v1/arrivals/{id}/files/{n}/held/{line}": aPerson,

	"GET /api/v1/projects":                       aPerson,
	"POST /api/v1/projects":                      aPerson,
	"PATCH /api/v1/projects/{id}":                aPerson,
	"DELETE /api/v1/projects/{id}":               aPerson,
	"POST /api/v1/projects/{id}/invitations":     aPerson,
	"DELETE /api/v1/projects/{id}/members/{who}": aPerson,
	"POST /api/v1/projects/{id}/wishes/{number}": aPerson,
	"POST /api/v1/projects/look":                 aPerson,
	"POST /api/v1/projects/join":                 aPerson,
	"POST /api/v1/projects/messages":             aPerson,
	"POST /api/v1/projects/free":                 aPerson,

	"GET /api/v1/automations":                               aPerson, // whose an automation is, is asked in internal/automations
	"POST /api/v1/automations":                              aPerson,
	"GET /api/v1/automations/{id}":                          aPerson,
	"PUT /api/v1/automations/{id}":                          aPerson,
	"DELETE /api/v1/automations/{id}":                       aPerson,
	"POST /api/v1/automations/{id}/on":                      aPerson,
	"POST /api/v1/automations/{id}/off":                     aPerson,
	"POST /api/v1/automations/{id}/run":                     aPerson,
	"POST /api/v1/automations/{id}/runs/{run}/stop":         aPerson,
	"POST /api/v1/automations/{id}/secret":                  aPerson,
	"POST /api/v1/automations/{id}/call":                    anybody, // asks for a signature with the secret of this automation
	"GET /a2a/automations/{id}/.well-known/agent-card.json": anybody, // these two ask for that secret
	"POST /a2a/automations/{id}":                            anybody,
}

// router is what a route is given to: the mux, or in Handler one that writes down which there are.
type router interface {
	Handle(route string, do http.Handler)
	HandleFunc(route string, do func(http.ResponseWriter, *http.Request))
}

type routes struct {
	*http.ServeMux
	s   *Server
	all []string
}

// Handle puts the question of the project in front of every route.
func (m *routes) Handle(route string, do http.Handler) {
	m.all = append(m.all, route)
	m.ServeMux.Handle(route, m.s.inProject(route, do))
}

func (m *routes) HandleFunc(route string, do func(http.ResponseWriter, *http.Request)) {
	m.Handle(route, http.HandlerFunc(do))
}

// mayCall is who may call what r asks for. 0 is nobody.
func mayCall(mux *http.ServeMux, r *http.Request) access {
	_, route := mux.Handler(r)
	if (route == "" || route == "/") && strings.HasPrefix(r.URL.Path, "/api") {
		return aPerson // there is no such address, and nobody else learns that
	}
	if route == "" {
		return anybody
	}
	return whoMay[route]
}

// ─── who it is ───────────────────────────────────────────────────

type askedByKey struct{}

// visitor is who asks. Without a list of people there is one person, and its ID is "".
type visitor struct {
	people.Visit
	first bool
	later bool   // it happens on their word and not before their eyes: what they have opened to look at does not count
	agent string // the name of the agent that asks. Then it is nobody, and the right is that of runtime.Asker
}

// askedBy is who asks. Nobody is somebody whom nothing belongs to.
func askedBy(ctx context.Context) visitor {
	if is, ok := ctx.Value(askedByKey{}).(visitor); ok {
		return is
	}
	return visitor{Visit: people.Visit{Person: noPerson}}
}

// noPerson is the ID of no person.
const noPerson = "-"

func (s *Server) as(ctx context.Context, v people.Visit) context.Context {
	return context.WithValue(ctx, askedByKey{}, visitor{Visit: v, first: s.People == nil || v.Person == s.People.First()})
}

// person makes the visit of a person that is known by its ID, "" for the first one.
func (s *Server) person(id string) (people.Visit, error) {
	if s.People == nil {
		if id != "" {
			return people.Visit{}, people.ErrNobody
		}
		return people.Visit{}, nil
	}
	return s.People.Visit(id)
}

// refused is why somebody does not come in.
type refused struct {
	status int
	why    string
}

func (no refused) Error() string { return no.why }

// comes finds out who asks, by what they show.
func (s *Server) comes(r *http.Request) (people.Visit, error) {
	if s.Company != nil {
		return s.comesFromCompany(r)
	}
	if s.AuthToken == "" {
		return s.person("")
	}
	shows := shownToken(r)
	if shows == "" {
		// As JSON: the page reads every answer that way.
		return people.Visit{}, refused{http.StatusUnauthorized, "missing Bearer token"}
	}
	if constantTimeEqualString(shows, s.AuthToken) {
		return s.person("")
	}
	if s.SignIn != nil {
		if err := s.goesOnThere(shows); err != nil {
			return people.Visit{}, err
		}
	}
	if s.People != nil {
		if v, ok := s.People.BySession(shows); ok {
			return v, nil
		}
		if err := s.People.NotNow(shows); err != nil {
			return people.Visit{}, err
		}
	}
	return people.Visit{}, refused{http.StatusUnauthorized, "invalid Bearer token"}
}

// shownToken is the sign-in token, or that of a session. A WebSocket and a stream of the page can send no
// header, so theirs is in the address.
func shownToken(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") && h != "Bearer " {
		return strings.TrimPrefix(h, "Bearer ")
	}
	if h := r.Header.Get("X-Chepherd-Token"); h != "" {
		return h
	}
	if c, _ := r.Cookie("chepherd_token"); c != nil && c.Value != "" {
		return c.Value
	}
	return r.URL.Query().Get("token")
}

// comesFromCompany takes the token of the company's sign-in, which the gate in front passes on, and nothing else: no
// other header, no cookie and nothing in the address says who somebody is.
func (s *Server) comesFromCompany(r *http.Request) (people.Visit, error) {
	all := r.Header.Values("Authorization")
	if len(all) != 1 || !strings.HasPrefix(all[0], "Bearer ") {
		return people.Visit{}, refused{http.StatusUnauthorized, "You are not signed in, or the gate in front of Agenity does not pass the sign-in on."}
	}
	is, err := s.Company.Validate(r.Context(), strings.TrimPrefix(all[0], "Bearer "))
	if errors.Is(err, auth.ErrIssuerAway) {
		return people.Visit{}, refused{http.StatusServiceUnavailable, "The sign-in service of your company does not answer, so Agenity cannot check who you are. Try again in a minute."}
	}
	if err != nil {
		s.notTaken.say(err)
		return people.Visit{}, refused{http.StatusUnauthorized, "Your sign-in does not count here (any more). Load the page again."}
	}
	if s.People == nil {
		return people.Visit{}, refused{http.StatusServiceUnavailable, "Agenity does not know its people. " + trouble.InTheLog}
	}
	v, err := s.People.BySignIn(people.SignIn{Issuer: is.Issuer, Subject: is.Subject, Name: is.Extra["name"], Mail: is.Extra["mail"], MailIsTheirs: is.Extra["mail_is_theirs"] != "", Made: is.Made}, s.usedBefore)
	if err != nil && !errors.Is(err, people.ErrOut) && !errors.Is(err, people.ErrNoFirst) {
		fmt.Fprintf(os.Stderr, "[people] somebody who signed in cannot be written down: %v\n", err)
		return people.Visit{}, refused{http.StatusServiceUnavailable, trouble.Says("Agenity cannot write down who you are now.", err)}
	}
	if err == nil && is.Extra["mail_is_theirs"] != "" {
		err = s.came(v, is.Extra["mail"])
	}
	if err == nil {
		s.inGroups(v, "", is)
	}
	return v, err
}

// usedBefore says whether there is something here that belongs to a person: a project, an agent, a subscription or a key, a
// phone, a word to Agenity itself, a finished setup. What the installation brings, and an agent that watches the others and that
// the program starts by itself, belong to nobody.
func (s *Server) usedBefore() bool {
	if s.Phones != nil && len(s.Phones.List()) > 0 || s.Vault != nil && len(s.Vault.List()) > 0 {
		return true
	}
	if s.rt == nil {
		return false
	}
	runs, waits := s.rt.Agents()
	return s.rt.Setup().Finished || s.rt.SomebodysSubscription() || len(s.rt.ListTeams()) > 0 ||
		slices.ContainsFunc(append(runs, waits...), func(is *runtime.SessionInfo) bool { return is.Role != runtime.RoleShepherd }) ||
		s.ChannelStore != nil && len(s.chatRows(s.inNameOf(context.Background(), ""), runtime.Itself, runtime.Itself)) > 0
}

// NobodyFirst is what the start says when the installation has to name the first person, "" when it has not.
func (s *Server) NobodyFirst() string {
	if s.Company == nil || s.People == nil || !s.People.NoFirst() || !s.usedBefore() {
		return ""
	}
	return people.ErrNoFirst.Error()
}

// notTaken writes into the log why a sign-in was refused, each reason once a minute.
type notTaken struct {
	mu   sync.Mutex
	told map[string]time.Time
}

func (n *notTaken) say(err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.told == nil || len(n.told) > 100 {
		n.told = map[string]time.Time{}
	}
	if why := err.Error(); time.Since(n.told[why]) > time.Minute {
		n.told[why] = time.Now()
		fmt.Fprintf(os.Stderr, "[sign-in] refused: %s\n", why)
	}
}

// authMiddleware is in front of all routes. It lets through whom whoMay names for this one, and says to the
// routes who it is (askedBy).
func (s *Server) authMiddleware(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		may := mayCall(mux, r)
		if may == anybody {
			mux.ServeHTTP(w, r)
			return
		}
		v, err := s.comes(r)
		if no := (refused{}); errors.As(err, &no) {
			writeJSON(w, no.status, map[string]any{"error": no.why})
			return
		} else if err != nil {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "out": errors.Is(err, people.ErrOut), "closed": true})
			return
		}
		ctx := s.as(r.Context(), v)
		switch {
		case may == 0:
			fmt.Fprintf(os.Stderr, "error: nobody has written down who may call %s\n", r.URL.Path)
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Nobody may call this address."})
			return
		case may == theFirst && !askedBy(ctx).first:
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Only the person whose Agenity this is can do that."})
			return
		}
		if s.SignIn != nil { // what stays open is asked about at the service, as what is asked anew is
			defer s.SignIn.Watches(v.Session)()
		}
		untilOver(w, r.WithContext(ctx), v.Over, s.writesDown(mux.ServeHTTP))
	})
}

// untilOver lets do answer for as long as the person may be here. When that is over, everything ends that is still open: a
// terminal, a stream, an answer that takes long.
func untilOver(w http.ResponseWriter, r *http.Request, over context.Context, do http.HandlerFunc) {
	if over == nil {
		do(w, r)
		return
	}
	ctx, cancel := context.WithCancel(context.WithValue(r.Context(), oversKey{}, append(slices.Clip(oversOf(r.Context())), over)))
	defer cancel()
	open := &openAnswer{ResponseWriter: w}
	stop := context.AfterFunc(over, func() {
		cancel()
		open.end()
	})
	defer stop()
	do(open, r.WithContext(ctx))
}

type oversKey struct{}

func oversOf(ctx context.Context) []context.Context {
	all, _ := ctx.Value(oversKey{}).([]context.Context)
	return all
}

// isOverNow is why what somebody has open has ended, nil while it goes on. The connection is closed a moment after the end, and
// what still comes over it in that moment does not count any more.
func isOverNow(ctx context.Context) error {
	for _, over := range oversOf(ctx) {
		if err := over.Err(); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// openAnswer is an answer that somebody else can end.
type openAnswer struct {
	http.ResponseWriter
	mu    sync.Mutex
	conn  net.Conn // of a WebSocket
	ended bool
}

func (o *openAnswer) Unwrap() http.ResponseWriter { return o.ResponseWriter }

func (o *openAnswer) Flush() { _ = http.NewResponseController(o.ResponseWriter).Flush() }

func (o *openAnswer) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffer, err := http.NewResponseController(o.ResponseWriter).Hijack()
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.conn = conn; o.ended && conn != nil {
		_ = conn.Close()
	}
	return conn, buffer, err
}

func (o *openAnswer) end() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.ended = true; o.conn != nil {
		_ = o.conn.Close()
		return
	}
	at := http.NewResponseController(o.ResponseWriter)
	_, _ = at.SetReadDeadline(time.Unix(1, 0)), at.SetWriteDeadline(time.Unix(1, 0))
}

// oldAddresses answers under /api-v08/ what is under /api/: an old page asks there.
func oldAddresses(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rest, old := strings.CutPrefix(r.URL.Path, "/api-v08/"); old {
			again := r.Clone(r.Context())
			again.URL.Path, again.URL.RawPath = "/api/"+rest, ""
			again.RequestURI = again.URL.RequestURI()
			r = again
		}
		next.ServeHTTP(w, r)
	})
}

// asPhone lets a phone ask in the name of the person whose it is, and of nobody else.
func (s *Server) asPhone(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		is, known := s.Phones.Asking(r.Context())
		if !known {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Agenity does not know this phone (any more)."})
			return
		}
		v, err := s.person(s.ownerOf(people.Phone, is.ID))
		if err != nil {
			if !errors.Is(err, people.ErrOut) {
				err = people.ErrOut
			}
			writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error()})
			return
		}
		until, ends := s.phonesUntil(v.Person)
		if ends && !time.Now().Before(until) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": s.whyItWaits(v.Person)})
			return
		}
		if ends { // what the phone has open now ends then too
			var stop context.CancelFunc
			v.Over, stop = context.WithDeadline(cmp.Or(v.Over, context.Background()), until)
			defer stop()
		}
		untilOver(w, r.WithContext(s.as(r.Context(), v)), v.Over, s.writesDown(next.ServeHTTP))
	})
}

// A phone has a key of its own and no sign-in of the company, so Agenity does not learn from it that the company has shut
// somebody out. It counts for a while after the last sign-in of its person that was checked (docs/adr/0029, 10).

// phonesUntil is until when the phones of a person count. ends is false where no company says who comes in, and for who has a way in of
// their own. Whoever came by a service that is not the one of now has no way in, and none by a phone.
func (s *Server) phonesUntil(id string) (until time.Time, ends bool) {
	if s.People == nil {
		return time.Time{}, false
	}
	if s.Company == nil {
		switch s.People.ComesBy(id) {
		case people.OwnWay:
			return time.Time{}, false
		case people.NoWay:
			return time.Time{}, true
		}
	}
	one, _ := s.People.Get(id)
	return one.Checked.Add(s.phoneLasts()), true
}

// whyItWaits says on a phone why it does not count now, and what helps.
func (s *Server) whyItWaits(id string) string {
	if s.Company == nil && s.People.ComesBy(id) == people.NoWay {
		return "The sign-in service with which you came in is not connected here any more, so this phone waits. Ask the person who runs this Agenity for a new way in. Then the phone goes on by itself."
	}
	if one, _ := s.People.Get(id); s.Company == nil && one.Checked.IsZero() {
		return "The sign-in service has ended your last sign-in, so this phone waits. Open the page of Agenity once in a browser and sign in there. Then the phone goes on by itself."
	}
	return s.openThePage()
}

// phoneLasts is a weekend and a day as shipped (limits.PhoneLasts): whoever does not open the page each day keeps their phone, and
// somebody who was dismissed is not in for a week.
func (s *Server) phoneLasts() time.Duration {
	return cmp.Or(s.PhoneLasts, limits.Reads(s.rt.Limit).Long("", limits.PhoneLasts))
}

func (s *Server) openThePage() string {
	long := "a day"
	if days := int(s.phoneLasts() / (24 * time.Hour)); days > 1 {
		long = fmt.Sprintf("%d days", days)
	}
	with := either(s.SignIn == nil, "your company", "the sign-in service")
	return "You have not signed in with " + with + " for " + long + ", so this phone waits. Open the page of Agenity once in a browser and sign in there. Then the phone goes on by itself."
}

// ownerOf is whose it is, "" where there is one person.
func (s *Server) ownerOf(what, which string) string {
	if s.People == nil {
		return ""
	}
	return s.People.OwnerOf(what, which)
}

// me is the ID of who asks, "" where there is one person.
func (s *Server) me(ctx context.Context) string {
	if s.People == nil {
		return ""
	}
	return askedBy(ctx).Person
}

// who is the same as it is written down in the runtime and the database: "" is the first person.
func (s *Server) who(ctx context.Context) string {
	if is := askedBy(ctx); s.People != nil && !is.first {
		return is.Person
	}
	return ""
}

// inNameOf is for what happens on the word of a person after they have asked. person is as who gives it.
func (s *Server) inNameOf(ctx context.Context, person string) context.Context {
	first := person == ""
	if first && s.People != nil {
		person = s.People.First()
	}
	return context.WithValue(ctx, askedByKey{}, visitor{Visit: people.Visit{Person: person}, first: first, later: true})
}

// asAgent is for what an agent asks. It is none of the people for whom it works: nothing that is for one of them alone is for it.
func (s *Server) asAgent(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, askedByKey{}, visitor{Visit: people.Visit{Person: noPerson}, later: true, agent: name})
}

// asker is who asks, for the runtime.
func (s *Server) asker(ctx context.Context) runtime.Asker {
	is := askedBy(ctx)
	return runtime.Asker{Person: s.who(ctx), Looks: !is.later, Agent: is.agent}
}

// whose is ownerOf, as who gives it.
func (s *Server) whose(what, which string) string {
	if id := s.ownerOf(what, which); s.People != nil && id != s.People.First() {
		return id
	}
	return ""
}

// record notes something that a person did.
func (s *Server) record(ctx context.Context, e runtime.Event) {
	by := s.doer(ctx)
	e.Actor, e.Person = by.Actor, by.Person
	s.rt.RecordEvent(e)
}

// doer is who asks, for what they do to an agent.
func (s *Server) doer(ctx context.Context) runtime.Doer {
	return runtime.Doer{Actor: "operator", Person: s.me(ctx)}
}

// eventFor is an event as this person sees it. ok is false when it is for somebody else, or in a project that they are not in.
func (s *Server) eventFor(ctx context.Context, e runtime.Event) (_ runtime.Event, ok bool) {
	if e.Kind == "connect" {
		return e, s.isMine(ctx, e.Person, e.At)
	}
	if !s.seesEvent(ctx, e) {
		return e, false
	}
	if e.Person != "" {
		e.By = s.notMeThen(ctx, e.Person, e.At)
	}
	return e, s.isAmong(ctx, e.Private, e.At)
}

// mine says whether something belongs to who asks.
func (s *Server) mine(ctx context.Context, what, which string) bool {
	return s.ownerOf(what, which) == s.me(ctx)
}

// nameOf is how the others see a person, "" where there is one.
func (s *Server) nameOf(id string) string {
	if s.People == nil {
		return ""
	}
	return s.People.NameOf(id)
}

// notMe is the name of a person when it is somebody else than who asks.
func (s *Server) notMe(ctx context.Context, id string) string {
	return s.notMeThen(ctx, id, time.Time{})
}

// notMeThen is the same for something that was written down at a time, see people.WhoIs.
func (s *Server) notMeThen(ctx context.Context, id string, at time.Time) string {
	if s.People == nil {
		return ""
	}
	if id = s.People.WhoIs(id, at); id == s.who(ctx) {
		return ""
	}
	return s.People.NameOf(id)
}

// isMine says whether something that was written down at a time as that of a person is that of who asks.
func (s *Server) isMine(ctx context.Context, id string, at time.Time) bool {
	return s.whoIs(id, at) == s.who(ctx)
}

// whoIs is people.WhoIs, also where nobody but the first person is known.
func (s *Server) whoIs(id string, at time.Time) string {
	if s.People == nil {
		return id
	}
	return s.People.WhoIs(id, at)
}

// wrote is who changes something, as it is written down there: a name when there are several people.
func (s *Server) wrote(ctx context.Context) string {
	if s.People == nil || !s.People.Several() {
		return "operator"
	}
	return s.People.NameOf(s.me(ctx))
}
