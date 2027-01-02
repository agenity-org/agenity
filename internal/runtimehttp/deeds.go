package runtimehttp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Whatever a person changes comes over a route, so it is written into the records here, for all routes in one place
// (docs/adr/0069): a route that has answered well has done it. What agents change is in runtime.recordsEvent, what happens to
// the tickets in the ledger. A test asks for each route that changes something whether it stands in one of the two lists.

// deed is what somebody has done with a request.
type deed struct {
	kind string
	// says is the sentence without its subject. {x} is a value of the address, else of the body, and {it} what named gives.
	// A field with a secret is never one of them.
	says string
	// other is said when one of the values is not there.
	other string
	named func(s *Server, r *http.Request, of func(string) string) string
	first bool // {it} is asked before it is done: afterwards it is gone
	raw   bool // it is a deed also when it is a GET
}

// deeds are by method and address. {agent} is an agent and {team} a project; these two are looked up.
var deeds = map[string]deed{
	"POST /api/v1/sessions":                     {kind: history.OfAgents, says: "has started the agent {name}", other: "has started an agent"},
	"DELETE /api/v1/sessions/{agent}":           {kind: history.OfAgents, says: "has removed the agent {agent}"},
	"POST /api/v1/sessions/{agent}/stop":        {kind: history.OfAgents, says: "has stopped {agent}"},
	"POST /api/v1/sessions/{agent}/start":       {kind: history.OfAgents, says: "has started {agent} again"},
	"POST /api/v1/sessions/{agent}/start-fresh": {kind: history.OfAgents, says: "has let {agent} begin anew"},
	"POST /api/v1/sessions/{agent}/restart":     {kind: history.OfAgents, says: "has started {agent} again"},
	"POST /api/v1/sessions/{agent}/interrupt":   {kind: history.OfAgents, says: "has interrupted {agent}"},
	"POST /api/v1/sessions/{agent}/pause": {kind: history.OfAgents, says: "has {it} {agent}", named: func(_ *Server, _ *http.Request, of func(string) string) string {
		return either(of("paused") == "true", "paused", "woken up")
	}},
	"POST /api/v1/sessions/{agent}/rename":      {kind: history.OfAgents, says: "has renamed {agent} to {new_name}"},
	"POST /api/v1/sessions/{agent}/handoff":     {kind: history.OfAgents, says: "has given the work of {agent} to {target}"},
	"POST /api/v1/sessions/{agent}/money":       {kind: history.OfAgents, says: "has let {agent} use up to ${usd}"},
	"POST /api/v1/sessions/{agent}/poke-prompt": {kind: history.OfAgents, says: "has told {agent} its task again"},
	"PATCH /api/v1/sessions/{agent}/stat-sheet": {kind: history.OfAgents, says: "has changed the settings of {agent}"},
	"POST /api/v1/sessions/{agent}/take-over":   {kind: history.OfAgents, says: "has taken over {agent}: it works on their word now"},
	"POST /api/v1/sessions/{agent}/continue":    {kind: history.OfAgents, says: "has let {agent} go on with another program, model or subscription"},
	"POST /api/v1/sessions/_cleanup-orphans":    {kind: history.OfAgents, says: "has cleaned up after agents that are gone"},
	"POST /api/v1/agents":                       {kind: history.OfAgents, says: "has written down the agent {name}", other: "has written down an agent"},
	"PATCH /api/v1/agents/{it}":                 {kind: history.OfAgents, says: "has changed the agent {it}"},
	"DELETE /api/v1/agents/{it}":                {kind: history.OfAgents, says: "has removed the agent {it}"},
	"POST /api/v1/memberships":                  {kind: history.OfAgents, says: "has put {agent} into the project {team}", other: "has put an agent into a project"},
	"DELETE /api/v1/memberships":                {kind: history.OfAgents, says: "has taken an agent out of a project"},
	"POST /api/v1/templates/{it}/apply":         {kind: history.OfAgents, says: "has started the team of the template {it}"},
	"POST /api/v1/teams/{team}/resurrect":       {kind: history.OfAgents, says: "has started the agents of {team} again"},
	"POST /api/v1/teams":                        {kind: history.OfSettings, says: "has made the project {name}"},
	"DELETE /api/v1/teams/{team}":               {kind: history.OfSettings, says: "has removed the project {team}"},
	"PATCH /api/v1/teams/{team}":                {kind: history.OfSettings, says: "has changed the project {team}"},
	"PUT /api/v1/teams/{team}/canon":            {kind: history.OfSettings, says: "has changed what all agents of {team} are told"},
	"POST /api/v1/teams/{team}/people":          {kind: history.OfPeople, says: "has decided: {it} in the project {team}", other: "has decided who is in the project", named: theRight},
	"DELETE /api/v1/teams/{team}/people":        {kind: history.OfPeople, says: "has taken {it} out of the project {team}", other: "has taken back that somebody was asked into the project", named: theOne},
	"POST /api/v1/teams/{team}/open":            {kind: history.OfPeople, says: "looks into the project {team} for an hour, in which they are not"},
	"POST /api/v1/teams/{team}/pause": {kind: history.OfSettings, says: "has {it} the project {team}", named: func(_ *Server, _ *http.Request, of func(string) string) string {
		return either(of("paused") == "true", "paused", "let go on")
	}},
	"POST /api/v1/teams/{team}/memory/lesson":   {kind: history.OfAnswers, says: "has judged a lesson: {word}", other: "has judged a lesson"},
	"POST /api/v1/for-you/{item}/answer":        {kind: history.OfAnswers, says: "has answered {it}", other: "has answered a question", named: whatWasAsked},
	"POST /api/v1/for-you/{item}/take-back":     {kind: history.OfAnswers, says: "has taken an answer back"},
	"POST /api/v1/inbox/{item}/answer":          {kind: history.OfAnswers, says: "has answered {it}", other: "has answered a question", named: whatWasAsked},
	"POST /api/v1/artifacts/{artifact}/keep":    {kind: history.OfAnswers, says: "has kept “{it}” for the project", other: "has said where something stays that an agent has made", named: theArtifact},
	"POST /api/v1/artifacts/{artifact}/current": {kind: history.OfAnswers, says: "has said which version of “{it}” counts", other: "has said which version of something counts that an agent has made", named: theArtifact},
	"POST /api/v1/artifacts/{artifact}/raise":   {kind: history.OfAnswers, says: "has {it}", named: theRaise},
	"POST /api/v1/loose": {kind: history.OfAnswers, says: "has {it}", named: func(_ *Server, _ *http.Request, of func(string) string) string {
		switch {
		case of("project") != "":
			return "put into this project what lay in none"
		case of("away") == "true":
			return "put away what lay in no project"
		}
		return "given to a person what lay in no project"
	}},
	"POST /api/v1/loose/{id}/back":               {kind: history.OfAnswers, says: "has taken back how they had sorted what lay in no project"},
	"POST /api/v1/kanban/epic":                   {kind: history.OfWork, says: "has moved a ticket into another epic"},
	"POST /api/v1/kanban/epics":                  {kind: history.OfWork, says: "has written down the epic {name}", other: "has changed an epic"},
	"DELETE /api/v1/artifacts/{artifact}":        {kind: history.OfAnswers, says: "has thrown out “{it}”", other: "has thrown out something that an agent has made", named: theArtifact, first: true},
	"POST /api/v1/projects/{it}/wishes/{number}": {kind: history.OfAnswers, says: "has decided who takes ticket #{number}"},
	"POST /api/v1/rounds/{it}/allow":             {kind: history.OfAnswers, says: "has allowed a check round"},
	"POST /api/v1/rounds/{it}/again":             {kind: history.OfAnswers, says: "has started a check round again"},
	"PUT /api/v1/rounds/settings":                {kind: history.OfSettings, says: "has changed the settings of the checks"},
	"POST /api/v1/steps":                         {kind: history.OfSettings, says: "has read and accepted the step {name}, which gets a key"},
	"POST /api/v1/steps/drop":                    {kind: history.OfSettings, says: "has taken the step {name} away"},
	"POST /api/v1/steps/allow":                   {kind: history.OfSettings, says: "has changed who may ask for the step {name}"},
	"POST " + stepStarts:                         {kind: history.OfSettings, says: "has changed who may ask for the step {name}"},
	"POST " + stepStands:                         {kind: history.OfSettings, says: "has said yes from now on to the step {name}"},
	"POST /api/v1/steps/keys":                    {kind: history.OfSettings, says: "has stored a key for steps"},
	"POST /api/v1/steps/run":                     {kind: history.OfAnswers, says: "has run the step {name}"},
	"POST /api/v1/steps/runs/{id}/{what}": {kind: history.OfAnswers, says: "has {it}", named: func(s *Server, r *http.Request, of func(string) string) string {
		step := "a step with a key"
		if s.Steps != nil {
			if is, there := s.Steps.RunOf(r.PathValue("id")); there {
				step = "the step " + is.Step
			}
		}
		return either(of("what") == "stop", "stopped "+step, "said yes to "+step+" from now on, within limits")
	}},
	"PATCH /api/v1/people/me":                               {kind: history.OfPeople, says: "goes by the name {name} now", other: "has changed their name"},
	"POST " + accessAt + "/roles":                           {kind: history.OfPeople, says: "has made a role"}, // these say more by hasDone
	"PATCH " + accessAt + "/roles/{it}":                     {kind: history.OfPeople, says: "has changed a role"},
	"DELETE " + accessAt + "/roles/{it}":                    {kind: history.OfPeople, says: "has removed a role"},
	"POST " + accessAt + "/grants":                          {kind: history.OfPeople, says: "has given somebody a role"},
	"DELETE " + accessAt + "/grants/{it}":                   {kind: history.OfPeople, says: "has taken a role from somebody"},
	"POST " + accessAt + "/groups":                          {kind: history.OfPeople, says: "has made a group"},
	"PATCH " + accessAt + "/groups/{it}":                    {kind: history.OfPeople, says: "has changed a group"},
	"DELETE " + accessAt + "/groups/{it}":                   {kind: history.OfPeople, says: "has removed a group"},
	"DELETE " + accessAt + "/mail/{it}":                     {kind: history.OfPeople, says: "has taken back what waited for somebody"},
	"POST /api/v1/people":                                   {kind: history.OfPeople, says: "has made a user"},
	"PATCH /api/v1/people/{person}":                         {kind: history.OfPeople, says: "has changed a user"},
	"POST /api/v1/people/links":                             {kind: history.OfPeople, says: "has made a link to come in"},
	"DELETE /api/v1/people/links/{it}":                      {kind: history.OfPeople, says: "has taken a link to come in back"},
	"DELETE /api/v1/people/{person}":                        {kind: history.OfPeople, says: "has taken {it} out", other: "has taken somebody out", named: thePerson, first: true},
	"POST /api/v1/people/{person}/block":                    {kind: history.OfPeople, says: "has blocked somebody"}, // these two say more by hasDone
	"POST /api/v1/people/{person}/back":                     {kind: history.OfPeople, says: "has let somebody in again"},
	"POST /api/v1/grants":                                   {kind: history.OfPeople, says: "has let agents of others in"},
	"DELETE /api/v1/grants/{it}":                            {kind: history.OfPeople, says: "has shut agents of others out"},
	"POST /api/v1/peers/register":                           {kind: history.OfPeople, says: "has connected the agent {name} of others", other: "has connected an agent of others"},
	"DELETE /api/v1/peers/{it}":                             {kind: history.OfPeople, says: "has disconnected the agent {it} of others"},
	"POST /api/v1/projects":                                 {kind: history.OfPeople, says: "has opened a project to other Agenities"},
	"PATCH /api/v1/projects/{it}":                           {kind: history.OfPeople, says: "has changed a project that is shared with other Agenities"},
	"DELETE /api/v1/projects/{it}":                          {kind: history.OfPeople, says: "has left a project that was shared with other Agenities"},
	"POST /api/v1/projects/{it}/invitations":                {kind: history.OfPeople, says: "has invited another Agenity"},
	"DELETE /api/v1/projects/{it}/members/{who}":            {kind: history.OfPeople, says: "has taken another Agenity out of a project"},
	"POST /api/v1/projects/join":                            {kind: history.OfPeople, says: "has joined a project of another Agenity"},
	"POST /api/v1/projects/free":                            {kind: history.OfWork, says: "has given back a ticket of a shared project"},
	"POST /api/v1/automations":                              {kind: history.OfAutomations, says: "has made the automation {name}", other: "has made an automation"},
	"PUT /api/v1/automations/{automation}":                  {kind: history.OfAutomations, says: "has changed the automation {it}", other: "has changed an automation", named: theAutomation},
	"DELETE /api/v1/automations/{automation}":               {kind: history.OfAutomations, says: "has removed the automation {it}", other: "has removed an automation", named: theAutomation, first: true},
	"POST /api/v1/automations/{automation}/on":              {kind: history.OfAutomations, says: "has switched the automation {it} on", other: "has switched an automation on", named: theAutomation},
	"POST /api/v1/automations/{automation}/off":             {kind: history.OfAutomations, says: "has switched the automation {it} off", other: "has switched an automation off", named: theAutomation},
	"POST /api/v1/automations/{automation}/run":             {kind: history.OfAutomations, says: "has started the automation {it}", other: "has started an automation", named: theAutomation},
	"POST /api/v1/automations/{automation}/secret":          {kind: history.OfAutomations, says: "has made a new secret to call the automation {it}", other: "has made a new secret to call an automation", named: theAutomation},
	"POST /api/v1/automations/{automation}/runs/{run}/stop": {kind: history.OfAutomations, says: "has stopped a run of the automation {it}", other: "has stopped a run of an automation", named: theAutomation},

	"PUT /api/v1/itself":                          {kind: history.OfSettings, says: "has changed how Agenity itself works"},
	"PUT /api/v1/setup":                           {kind: history.OfSettings, says: "has changed the setup"},
	"POST /api/v1/setup/models":                   {kind: history.OfSettings, says: "has added models"},
	"DELETE /api/v1/setup/models/{it}":            {kind: history.OfSettings, says: "has removed the models of {it}"},
	"PUT /api/v1/prompts/{it}":                    {kind: history.OfSettings, says: "has changed what the role {it} is told"},
	"DELETE /api/v1/prompts/{it}":                 {kind: history.OfSettings, says: "has set back what the role {it} is told"},
	"POST /api/v1/prompts/{it}/fork":              {kind: history.OfSettings, says: "has copied the role {it}"},
	"PUT /api/v1/runtime/global-md":               {kind: history.OfSettings, says: "has changed what all agents are told"},
	"PUT /api/v1/canon":                           {kind: history.OfSettings, says: "has changed what all agents are told"},
	"POST /api/v1/canon/rollback":                 {kind: history.OfSettings, says: "has set back what all agents are told"},
	"POST " + rolesAt:                             {kind: history.OfSettings, says: "has made the role {it}", named: newRoleSays},
	"PUT " + rolesAt:                              {kind: history.OfSettings, says: "has changed the role {it}", named: roleSaysChange, first: true},
	"PUT " + lifeAt:                               {kind: history.OfSettings, says: "has changed the life of a skill: {it}", named: lifeSays, first: true},
	"POST " + rolesAt + "/back":                   {kind: history.OfSettings, says: "{it}", named: roleSaysBack, first: true},
	"POST " + rolesAt + "/remove":                 {kind: history.OfSettings, says: "has removed the role {it}", named: roleSaysGone, first: true},
	"POST " + libraryAt:                           {kind: history.OfSettings, says: "has made the skill {it}", named: newSkillSays},
	"PUT " + libraryAt:                            {kind: history.OfSettings, says: "has changed the skill {it}", named: skillSaysChange, first: true},
	"POST " + libraryAt + "/remove":               {kind: history.OfSettings, says: "has removed the skill {it}", named: skillSaysGone, first: true},
	"POST " + libraryAt + "/back":                 {kind: history.OfSettings, says: "{it}", named: skillSaysBack, first: true},
	"PUT /api/v1/connectors/{id}":                 {kind: history.OfSettings, says: "{it}", named: connectorSwitched, first: true},
	"PUT /api/v1/connectors/jobs/{job}":           {kind: history.OfSettings, says: "{it}", named: jobGiven, first: true},
	"DELETE /api/v1/connectors/{id}":              {kind: history.OfSettings, says: "has taken the connector {it} away", named: (*Server).connectorName, first: true},
	"POST /api/v1/connectors/{id}/account":        {kind: history.OfSettings, says: "has connected an account of {it}", named: (*Server).connectorName},
	"POST " + signInAt + "/try":                   {kind: history.OfSettings, says: "has begun to try a sign-in service"},
	"POST " + signInAt + "/use":                   {kind: history.OfSettings, says: "has put a sign-in service into use"},
	"PUT " + signInAt:                             {kind: history.OfSettings, says: "has changed who may come in by the sign-in service"},
	"DELETE " + signInAt:                          {kind: history.OfSettings, says: "has taken the sign-in service away"},
	"POST " + signInAt + "/push":                  {kind: history.OfSettings, says: "has made a new key with which the sign-in service sends its users"},
	"DELETE " + signInAt + "/push":                {kind: history.OfSettings, says: "has taken away the key with which the sign-in service sends its users"},
	"POST /api/v1/connectors/{id}/ask-again":      {kind: history.OfSettings, says: "wants to be asked again before {it}", named: toolIn},
	"POST /api/v1/connectors/{id}/tell-again":     {kind: history.OfSettings, says: "has sent {it} once more what it had not taken", named: (*Server).connectorName},
	"POST /api/v1/connectors":                     {kind: history.OfSettings, says: "has added the connector {it}", other: "has added a connector", named: connectorBrought, first: true},
	"PUT /api/v1/skill-fit":                       {kind: history.OfSettings, says: "has changed which skills go to whom"},
	"PUT " + whoDoesWhatAt:                        {kind: history.OfSettings, says: "has changed who does what: {it}", named: theCell, first: true},
	"PUT " + costlyAt:                             {kind: history.OfSettings, says: "has changed what is read a second time {it}", named: theList},
	"POST " + needsAt:                             {kind: history.OfWork, says: "has said of ticket {it}", named: theNeed},
	"POST " + whoDoesWhatAt + "/back":             {kind: history.OfSettings, says: "has set back {it}", named: theCellBack, first: true},
	"PUT " + limitsAt:                             {kind: history.OfSettings, says: "has changed the limit {it}", named: limitSaysChange, first: true},
	"POST " + limitsAt + "/back":                  {kind: history.OfSettings, says: "has set back {it}", named: limitSaysBack, first: true},
	"PUT " + textsAt:                              {kind: history.OfSettings, says: "has changed the text {it}", named: textSaysChange, first: true},
	"POST " + textsAt + "/back":                   {kind: history.OfSettings, says: "has set back {it}", named: textSaysBack, first: true},
	"POST /api/v1/git-providers":                  {kind: history.OfSettings, says: "has connected a Git account"},
	"PATCH /api/v1/git-providers/{it}":            {kind: history.OfSettings, says: "has changed a Git account"},
	"PUT /api/v1/git-providers/{it}":              {kind: history.OfSettings, says: "has changed a Git account"},
	"DELETE /api/v1/git-providers/{it}":           {kind: history.OfSettings, says: "has disconnected a Git account"},
	"POST /api/v1/git-accounts/sign-in":           {kind: history.OfSettings, says: "has signed in to a Git account"},
	"POST /api/v1/git-apps":                       {kind: history.OfSettings, says: "has connected an app of the Git server"},
	"PATCH /api/v1/git-apps":                      {kind: history.OfSettings, says: "has changed an app of the Git server"},
	"POST /api/v1/repositories":                   {kind: history.OfSettings, says: "has made the repository {name}", other: "has made a repository"},
	"POST /api/v1/folders/trusted":                {kind: history.OfSettings, says: "trusts the settings in a folder"},
	"POST /api/v1/folders/git-setup":              {kind: history.OfSettings, says: "has made a folder a repository"},
	"POST /api/v1/clusters":                       {kind: history.OfSettings, says: "has added the place {name}", other: "has added a place where work can run"},
	"POST /api/v1/clusters/{it}/again":            {kind: history.OfSettings, says: "has connected a place where work can run again"},
	"DELETE /api/v1/clusters/{it}":                {kind: history.OfSettings, says: "has removed a place where work can run"},
	"POST /api/v1/vault":                          {kind: history.OfSettings, says: "has stored a key"},
	"DELETE /api/v1/vault/{it}":                   {kind: history.OfSettings, says: "has removed a key"},
	"PATCH /api/v1/claude-accounts":               {kind: history.OfSettings, says: "has changed when agents hand over"},
	"PATCH /api/v1/claude-accounts/{it}":          {kind: history.OfSettings, says: "has changed a subscription"},
	"DELETE /api/v1/claude-accounts/{it}":         {kind: history.OfSettings, says: "has removed a subscription"},
	"POST /api/v1/claude-accounts/{it}/hand-over": {kind: history.OfAgents, says: "has let the agents on a subscription hand over"},
	"POST /api/v1/claude-logins":                  {kind: history.OfSettings, says: "has begun to sign in to a subscription"},
	"PUT /api/v1/voice":                           {kind: history.OfSettings, says: "has chosen another voice"},
	"POST /api/v1/arrivals/{id}/begin":            {kind: history.OfSettings, says: "has let the notes that they brought along for {it} become tickets and a pull request", other: "has let the notes that they brought along become tickets and a pull request", named: theBrought},
	"PUT /api/v1/sources/registration":            {kind: history.OfSettings, says: "has changed where documents can come from"},

	"GET /api/v1/history/{past}/raw": {kind: history.OfRaw, says: "has taken out the whole record of {it}", other: "has taken out the whole record of an agent", named: thePast, raw: true},
	"GET /api/v1/records/export":     {kind: history.OfRaw, says: "has taken out the records", raw: true},
}

// notDeeds are the other routes that take something in, each with the reason why it is no record.
var notDeeds = map[string]string{
	"/": "the page", "/v0.9.2/": "the page", "/healthz": "the page", "/a2a/": "only cards", "/jsonrpc": "it is gone",
	"/.well-known/agent-card.json": "only a card", "/.well-known/agent-card": "only a card", "/.well-known/jwks.json": "only a list", "/api/v1/templates": "only a list",
	"/webrtc/offer": "a line, and what comes over it is written there", "/webrtc/ice": "the same", "/api/v1/runners": "only a list", "/api/v1/runners/register": "a program",
	"/api/v1/jwt/mint": "a program", "/api/v1/federation/jwt": "a program", "POST " + comeInAt: "whoever comes in is nobody yet; that there is one more is in the list of people",
	"/scim/": "a program, and what it says of somebody is written down there", "POST " + signInAt + "/begin": "only the way to the service", "POST " + signInAt + "/session": "the keeper of the sign-in writes down who has signed in",
	"POST " + signInAt + "/join": "only the way to the service; that they are joined the keeper of the sign-in writes down",
	"PUT /api/v1/me":             "the projects at the top of their own page", "DELETE /api/v1/people/browsers/{id}": "their own browsers", "POST /api/v1/people/sign-out": "their own browsers",
	"POST /api/v1/arrivals": "their own notes", "PATCH /api/v1/arrivals/{id}": "their own notes", "DELETE /api/v1/arrivals/{id}": "their own notes", "POST /api/v1/arrivals/{id}/sort": "their own notes",
	"POST /api/v1/sources/sign-in": "their own documents", "POST /api/v1/sources/code": "their own documents", "POST /api/v1/sources/services": "their own documents", "POST /api/v1/sources/{id}/places": "their own documents",
	"DELETE /api/v1/sources/{id}/places/{place}": "their own documents", "POST /api/v1/sources/{id}/places/{place}/answer": "their own documents",
	"POST /api/v1/sources/{id}/read": "their own documents", "DELETE /api/v1/sources/{id}": "their own documents",
	"/api/v1/audit/events": "only a list", "PUT /api/v1/inbox/tells": "how they are told themselves", "POST /api/v1/here": "only a mark",
	"POST /api/v1/inbox/{id}/read": "only a mark", "POST /api/v1/inbox/{id}/later": "only a mark", "POST /api/v1/inbox/{id}/say": "it stands in the chat and in the steps of the agent",
	"/api/v1/claude-sessions": "only a list", "/api/v1/folders/recent": "only a list", "/api/v1/folders/git-info": "only a look", "/api/v1/teams/saved": "only a list", "/api/v1/transcript": "only a list",
	"POST /api/v1/chats/{name}/messages": "it stands in the chat and in the steps of the agent", "POST /api/v1/chats/{name}/read": "only a mark",
	"/api/v1/reviews/": "only a list", "/api/v1/workspaces": "a name for a view", "/api/v1/workspaces/": "a name for a view", "/api/v1/events": "programs that tell of themselves", "/api/v1/events/stream": "only a list",
	"/api/v1/repo-address": "only a look", "POST /api/v1/git-apps/look": "only a look",
	"/api/v1/kanban": "only a list", "/api/v1/kanban/move": "it stands in the ledger", "POST /api/v1/kanban/size": "it stands in the ledger",
	"POST /api/v1/kanban/tickets": "it stands in the ledger", "POST " + hasReadAt: "it stands in the ledger",
	"POST /api/v1/speech/listen": "their own voice", "POST /api/v1/speech/say": "their own voice", "POST /api/v1/speech/begin": "their own voice", "POST /api/v1/voice/connect": "a line",
	"POST /api/v1/connectors/{id}/try": "only a look", "POST /api/v1/connectors/read": "only a look", "POST /api/v1/connectors/trial": "only a look", "POST /api/v1/connectors/{id}/there": "only a look",
	"POST /api/v1/connectors/{id}/sign-in": "only the way to the service; what came of it is written down when they are back",
	"/api/v1/vault/providers":              "only a list", "/api/v1/agent-types": "only a list", "POST /api/v1/skill-fit/measure": "only a look",
	"/api/v1/canon/history": "only a list", "/api/v1/peers": "only a list", "/api/v1/tasks": "only a list", "/api/v1/tasks/": "work of agents, in their steps", "/api/v1/discovery/": "only a look",
	"/api/v1/claude-logins/": "steps of a sign-in that has begun", "POST /api/v1/phones": "their own phones", "DELETE /api/v1/phones/{id}": "their own phones",
	"POST /api/v1/home/visit": "only a mark", "POST /api/v1/for-you/{id}/keep": "their own notes", "DELETE /api/v1/kept/{id}": "their own notes",
	"POST /api/v1/mine": "what they have said for themselves", "PUT /api/v1/mine/off-the-record": "the same", "PATCH /api/v1/mine/{id}": "the same", "DELETE /api/v1/mine/{id}": "the same", "DELETE /api/v1/mine": "the same",
	"POST /api/v1/projects/look": "only a look", "POST /api/v1/projects/messages": "it stands in the chat",
	"POST /api/v1/automations/{id}/call": "a program of others, and its run stands in the history", "POST /a2a/automations/{id}": "the same",
}

func either[T any](is bool, a, b T) T {
	if is {
		return a
	}
	return b
}

func thePerson(s *Server, r *http.Request, of func(string) string) string {
	return s.nameOf(of("person"))
}

// theOne is a person of a project. Whoever was asked in by an address has no name yet, and the address is in no record.
func theOne(s *Server, r *http.Request, of func(string) string) string {
	id := cmp.Or(of("who"), r.URL.Query().Get("who"))
	if id != "" && id == s.me(r.Context()) {
		return "themselves"
	}
	return s.nameOf(id)
}

// theRight is what a person may do there from now on: "Grace orders work".
func theRight(s *Server, r *http.Request, of func(string) string) string {
	may := mays[rights.Set(of("may"))]
	if of("who") == "" || may == "" {
		return ""
	}
	return s.nameOf(of("who")) + " " + may
}

func theAutomation(s *Server, r *http.Request, of func(string) string) string {
	if s.Automations == nil {
		return ""
	}
	v, err := s.Automations.One(r.Context(), of("automation"), s.whoAutomates(r))
	if err != nil {
		return ""
	}
	return v.Name
}

// theRaise says how far it is that everybody here gets it.
func theRaise(s *Server, r *http.Request, of func(string) string) string {
	what := "something that an agent has made"
	if title := theArtifact(s, r, of); title != "" {
		what = "“" + title + "”"
	}
	switch of("yes") {
	case "true":
		return "given " + what + " to everybody"
	case "false":
		return "said no to giving " + what + " to everybody"
	}
	return "asked to give " + what + " to everybody"
}

// whatWasAsked says what kind of thing it was and from which agent. Its words are for the one who was asked, and are in no record.
func whatWasAsked(s *Server, r *http.Request, of func(string) string) string {
	is, mine := s.oneFor(r.Context(), of("item"))
	from := s.asItIsNow(is).From
	if !mine || from == "" {
		return ""
	}
	switch is.Kind {
	case foryou.Approval:
		return from + ", who needed an approval"
	case foryou.Task:
		return from + ", who needed something done"
	}
	return "a question of " + from
}

// theArtifact is its title, "" as long as only one person sees it.
func theArtifact(s *Server, r *http.Request, of func(string) string) string {
	f, err := s.artifact(r.Context(), of("artifact"))
	if err != nil || f.is.Level == artifacts.Mine || f.is.Waits() {
		return ""
	}
	return f.is.Title
}

func thePast(s *Server, r *http.Request, of func(string) string) string {
	is, _, err := s.rt.PastOf(r.Context(), of("past"))
	if err != nil || is == nil {
		return ""
	}
	return is.Name
}

// deedsOf finds the deed of a request.
var deedsOf = func() *http.ServeMux {
	mux := http.NewServeMux()
	for route := range deeds {
		mux.HandleFunc(route, func(http.ResponseWriter, *http.Request) {})
	}
	return mux
}()

// mostLooked is how much of a body is looked at for the name of something.
const mostLooked = 64 << 10

// writesDown lets next answer, and writes into the records what the person has changed with that.
func (s *Server) writesDown(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, route := deedsOf.Handler(r)
		d, is := deeds[route]
		if !is || s.rt == nil || r.Method == http.MethodGet != d.raw || s.rt.Book() == nil {
			next(w, r)
			return
		}
		of := s.valuesOf(route, r, strings.Contains(d.says, "{"))
		it := ""
		if d.named != nil && d.first {
			it = d.named(s, r, of)
		}
		team := of("team")
		switch route {
		case "POST /api/v1/teams":
			team = of("name")
		case "PATCH /api/v1/teams/{team}":
			team = cmp.Or(of("new_name"), team) // all that is written of it has gone there
		}
		at, done := &runtime.Place{}, new(string) // the check of the rights fills in the place, before anything is gone
		ctx, ok := context.WithValue(context.WithValue(r.Context(), placeKey{}, at), doneKey{}, done), &withStatus{ResponseWriter: w}
		r = r.WithContext(ctx)
		next(ok, r)
		if ok.status >= 300 {
			return
		}
		if d.named != nil && !d.first {
			it = d.named(s, r, of)
		}
		if route == "POST /api/v1/sessions" {
			*at = s.rt.PlaceOf(of("name"))
		}
		if team != "" && team != at.Team {
			at.Team, at.Project, at.Also = team, "", nil
		}
		s.rt.Keeps(s.nameOf(s.me(ctx)), history.Act{Kind: d.kind, Who: history.ByPerson(s.who(ctx)), Team: at.Team, Project: at.Project, Agent: at.ID, Also: at.Also,
			Does: cmp.Or(*done, d.sentence(func(name string) string {
				if name == "it" && d.named != nil { // no request says it in its place
					return it
				}
				return of(name)
			}))})
	}
}

type doneKey struct{}

// hasDone is for a route that knows better than the request what somebody has done with it: from what, to what.
func hasDone(ctx context.Context, says string) {
	if done, asks := ctx.Value(doneKey{}).(*string); asks {
		*done = says
	}
}

type placeKey struct{}

// isAbout says in which project it is what the request of this context does. Nobody hears it but whoever writes that down.
func isAbout(ctx context.Context, is runtime.Place) {
	if at, asks := ctx.Value(placeKey{}).(*runtime.Place); asks {
		*at = is
	}
}

// notesPlace takes that from what the request needs a right for, see inWhich. No route says it a second time.
func (s *Server) notesPlace(ctx context.Context, all []aim) {
	if ctx.Value(placeKey{}) == nil {
		return
	}
	is := runtime.Place{}
	for _, one := range all {
		_, private := runtime.ItselfTalkOf(one.name)
		switch {
		case private, one.name == "", one.name == noProject:
		case one.what == overAgent && is.ID == "":
			is = s.rt.PlaceOf(cmp.Or(s.rt.NameNow(one.name), one.name))
		case (one.what == inOne || one.what == begins) && is.Team == "":
			is.Team = one.name
		case one.what == atRepository && is.Project == "":
			if is.Project = runtime.RepoAddress(one.name); is.Team == "" {
				is.Team = s.rt.ProjectOf(is.Project, s.who(ctx))
			}
		}
	}
	isAbout(ctx, is)
}

// sentence puts the values in.
func (d deed) sentence(of func(string) string) string {
	var says strings.Builder
	rest := d.says
	for {
		before, after, more := strings.Cut(rest, "{")
		says.WriteString(before)
		if !more {
			return says.String()
		}
		name, behind, _ := strings.Cut(after, "}")
		v := of(name)
		if v == "" && d.other != "" {
			return d.other
		}
		says.WriteString(v)
		rest = behind
	}
}

// valuesOf gives the values of the address and those of the body, by their names in small letters. The body can still be read.
func (s *Server) valuesOf(route string, r *http.Request, body bool) func(string) string {
	values := map[string]string{}
	if body && r.Body != nil && r.Method != http.MethodGet {
		begin, _ := io.ReadAll(io.LimitReader(r.Body, mostLooked))
		r.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(begin), r.Body), r.Body}
		all := map[string]any{}
		if json.Unmarshal(begin, &all) == nil {
			for name, v := range all {
				switch v.(type) {
				case string, float64, bool:
					values[strings.ToLower(name)] = fmt.Sprint(v)
				case []any: // also when there is none in it, it was said
					values[strings.ToLower(name)] = fmt.Sprintln(v.([]any)...)
				}
			}
		}
	}
	_, at, _ := strings.Cut(route, " ")
	path := strings.Split(r.URL.Path, "/")
	for i, part := range strings.Split(at, "/") {
		if name, is := strings.CutPrefix(part, "{"); is && i < len(path) {
			values[strings.TrimSuffix(name, "}")] = path[i]
		}
	}
	return func(name string) string { return values[name] }
}

// withStatus notes how a route has answered.
type withStatus struct {
	http.ResponseWriter
	status int
}

func (a *withStatus) WriteHeader(status int) {
	if a.status == 0 {
		a.status = status
	}
	a.ResponseWriter.WriteHeader(status)
}

func (a *withStatus) Unwrap() http.ResponseWriter { return a.ResponseWriter }

func (a *withStatus) Flush() { _ = http.NewResponseController(a.ResponseWriter).Flush() }

// placesOf are the projects whose records somebody reads. all says that they are all there are.
func (s *Server) placesOf(ctx context.Context, team string) (places []history.Place, all bool) {
	teams := s.teamsToRead(ctx, team)
	if all = teams == nil; all {
		teams = s.rt.AllProjects()
	}
	seen := map[string]bool{}
	add := func(team, project string) {
		if !all && !s.mayRead(ctx, team) {
			return
		}
		if may, works := s.rightAt(ctx, project); works && !may.Has(rights.ReadHistory) {
			project = "" // its log is of others now
		}
		if at := team + "\n" + project; !seen[at] && (project != "" || !seen[team]) {
			seen[at], seen[team] = true, true
			places = append(places, history.Place{Team: team, Project: project, Titles: s.Scribe.Titles(project)})
			if project != "" {
				seen["\n"+project] = true // the log of a repository is read once
			}
		}
	}
	for _, t := range teams {
		repo, _, _ := s.repoOf(t) // one that cannot be read now has at least the records of its agents
		add(t, runtime.RepoAddress(repo))
	}
	past, _ := s.rt.Book().Store.PlacesOfPast(ctx)
	for _, p := range past { // projects whose agents are all gone, or that are gone themselves
		if (all || slices.Contains(teams, p.Team)) && !seen["\n"+p.Project] {
			add(p.Team, p.Project)
		}
	}
	return places, all
}
