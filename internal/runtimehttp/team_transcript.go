// Package runtimehttp — Team Transcript (#657/#658/#659 epic #654).
//
// Endpoints:
//
//	POST /api/v1/teams/{name}/messages        — operator/agent posts to the team channel
//	GET  /api/v1/teams/{name}/messages        — fetch recent transcript (Team Transcript UI)
//	GET  /api/v1/transcript?teams=…           — merged multi-team feed in ONE round-trip (#668)
//	GET  /api/v1/teams/{name}/ticket-mentions — per-ticket mention counts for kanban badges (#665 BE)
//
// Fan-out: each POST parses @-mentions, persists one ChannelMessage row (the
// unified transcript), then spawns one A2A message/send per recipient (the
// existing knock pattern wakes each addressed agent). The human operator sees
// every message via GET regardless of recipient. Which message stands in which
// Talk: talk_rows.go.
//
// v0.9.3+ feature additions:
//   - #662 default-route operator messages without @-mention to team lead role
//     (resolveTeamLead → scrum-master > tech-lead > orchestrator > architect >
//     shepherd > the first agent of the person > "operator" fallback). Persisted message gets
//     routed_to_default=true + default_target=@<lead> in the GET response.
//   - #663 per-team github_url for #-ticket links. Derived from any live
//     member's GitHubURL (same source the kanban widget uses). Included in
//     every GET response + per-row in the multi-team merged endpoint.
//   - #667 alert-kind stripe metadata. Messages routed via the alert_human MCP
//     tool land in Runtime.Inbox() with a "[<kind>] " prefix on body; merged
//     into the transcript with kind="alert:<kind>" so the UI can render
//     colored left-stripes (failure=red, stuck=orange, question=amber,
//     accomplishment=green). Normal sends carry kind="message".
//   - #668 merged multi-team endpoint — frontend "all" scope used to iterate
//     N team fetches; new GET /api/v1/transcript?teams=all|csv returns ONE
//     payload {teams, messages} with each row tagged by its team.
//   - #665 BE ticket-mentions map for the kanban "💬 N" badge.
package runtimehttp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/google/uuid"
)

// mentionRegex matches @-mentions: @everyone, @team-<name>, @<agent-name>.
// Agent + team names follow the chepherd convention: alphanumeric + dash/underscore.
var mentionRegex = regexp.MustCompile(`@([a-zA-Z][a-zA-Z0-9_-]*)`)

// ticketRegex matches #-tickets the way the frontend auto-links them. Used by
// the per-ticket mentions-count endpoint (#665 BE). Kept loose: a # followed
// by one or more digits, with a non-word boundary in front so "ax#3" doesn't
// match but "see #651 fixed" does.
var ticketRegex = regexp.MustCompile(`(?:^|[^A-Za-z0-9_])#([0-9]+)`)

// alertKindPrefixRegex parses the "[<kind>] " prefix the mcpserver alert_human
// handler prepends to HumanInbox body (server.go:811). Captures the kind
// token. We re-use the same kind enum the dashboard already knows about
// (accomplishment | failure | stuck | question) — anything else is exposed
// as "alert:<raw>" so the UI can still render the message with a generic
// stripe.
var alertKindPrefixRegex = regexp.MustCompile(`^\[([a-zA-Z][a-zA-Z0-9_:.-]*)\]\s+`)

// parseMentions extracts every @-handle from msg body. Returns lower-cased
// handles in source order; deduplicated.
func parseMentions(body string) []string {
	matches := mentionRegex.FindAllStringSubmatch(body, -1)
	seen := map[string]struct{}{}
	out := []string{}
	for _, m := range matches {
		name := m[1]
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

// parseTickets extracts every #<num> token from body. Returns dedupe'd numeric
// strings in source order (preserves "#651" → "651"). Used by the
// /ticket-mentions endpoint (#665 BE) so the kanban widget can show
// "💬 N" badges per card.
func parseTickets(body string) []string {
	matches := ticketRegex.FindAllStringSubmatch(body, -1)
	seen := map[string]struct{}{}
	out := []string{}
	for _, m := range matches {
		num := m[1]
		if _, dup := seen[num]; dup {
			continue
		}
		seen[num] = struct{}{}
		out = append(out, num)
	}
	return out
}

// resolveRecipients expands mentions to concrete @-handles given the team's
// member list. @everyone → all team members. @team-<name> → that team's
// members (best-effort). @<agent-name> → that agent if in team.
func resolveRecipients(mentions []string, teamMembers []string, allTeams func(string) []string) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, m := range mentions {
		switch {
		case m == "everyone":
			for _, member := range teamMembers {
				if _, dup := seen[member]; dup {
					continue
				}
				seen[member] = struct{}{}
				out = append(out, member)
			}
		case strings.HasPrefix(m, "team-") && allTeams != nil:
			for _, member := range allTeams(strings.TrimPrefix(m, "team-")) {
				if _, dup := seen[member]; dup {
					continue
				}
				seen[member] = struct{}{}
				out = append(out, member)
			}
		default:
			if _, dup := seen[m]; dup {
				continue
			}
			seen[m] = struct{}{}
			out = append(out, m)
		}
	}
	return out
}

// teamMembersOf returns the @-handles of agents on a given team —
// chepherd-managed sessions PLUS externally-registered A2A peers (#669).
// Externally-registered peers are first-class team members so @everyone
// broadcasts fan out to them via HTTP POST to /jsonrpc (vs PTY write
// for chepherd-managed sessions). See deliverToRegisteredPeer for the
// fire-and-forget HTTP path.
func (s *Server) teamMembersOf(team string) []string {
	if s.rt == nil {
		return nil
	}
	return s.rt.TeamMembers(team)
}

// registeredPeerByName looks up a registered external peer by @-handle.
// Returns nil when the name doesn't belong to an external peer (caller
// falls back to the in-process Deliverer for chepherd-managed sessions).
func (s *Server) registeredPeerByName(name string) *runtime.PeerInfo {
	if s.rt == nil || s.rt.Peers() == nil {
		return nil
	}
	p, ok := s.rt.Peers().Get(name)
	if _, isAgent := s.rt.Standing(name); !ok || isAgent { // under the name of an agent nobody gets what is for it
		return nil
	}
	return &p
}

// leadRolePriority is the canonical lead-role precedence used by
// resolveTeamLead (#662). Lower index wins.
var leadRolePriority = []string{
	"scrum-master",
	"tech-lead",
	"orchestrator",
	"architect",
	// Shepherd is functionally similar to scrum-master in chepherd's catalog
	// and is the SessionInfo.Role value scrum-master agents are assigned.
	"shepherd",
}

// rolePriorityIndex returns the canonical lead-role priority (lower = wins). All other
// roles are alike: none of them leads, a worker no more than a developer. An agent that
// another one started comes after them, whatever that one made it. It leads only with a
// role that nobody but a person gives.
func rolePriorityIndex(role string, helper bool) int {
	i := slices.Index(leadRolePriority, strings.ToLower(strings.TrimSpace(role)))
	switch {
	case helper && !runtime.Leads(runtime.Role(role)):
		return len(leadRolePriority) + 1
	case i < 0:
		return len(leadRolePriority)
	}
	return i
}

// resolveTeamLead returns the canonical lead @-handle for a team based on
// member roles (#662). Priority: scrum-master > tech-lead > orchestrator >
// architect > shepherd > "operator" fallback. When nobody leads, a message to the team
// is meant for the agent that the person started, the oldest first, and for a helper that
// one of the agents started only when there is no other. Among those a guest, whose own
// team is another one, comes after the agents of this team.
//
// Who is in the team, and as what, Runtime.AgentsIn says. When multiple agents share the
// winning role, the alphabetically-first @-handle wins. A member that does not run
// gets no message, so it is the lead only when none runs. That holds for one that ended
// with an error too, which stays in the list.
func (s *Server) resolveTeamLead(team string) string {
	if s.rt == nil {
		return "operator"
	}
	cands := s.rt.AgentsIn(team)
	if len(cands) == 0 {
		return "operator"
	}
	guest := func(a runtime.TeamAgent) bool { return a.Team != team }
	return slices.MinFunc(cands, func(a, b runtime.TeamAgent) int {
		if a.Runs != b.Runs {
			return first(a.Runs)
		}
		i, j := rolePriorityIndex(string(a.Role), a.Helper), rolePriorityIndex(string(b.Role), b.Helper)
		switch {
		case i != j:
			return cmp.Compare(i, j)
		case i >= len(leadRolePriority) && guest(a) != guest(b):
			return first(guest(b))
		case i >= len(leadRolePriority) && !a.Since.Equal(b.Since):
			return a.Since.Compare(b.Since)
		}
		return strings.Compare(a.Name, b.Name)
	}).Name
}

// first is the order of two that differ in one thing: this one comes first when it has it.
func first(has bool) int {
	if has {
		return -1
	}
	return 1
}

// resolveTeamLeadRole returns the role string that drove the lead pick (used
// by the GET response so the UI can render "↪ routed to @X (scrum-master)").
// Returns "operator" when no candidates exist.
func (s *Server) resolveTeamLeadRole(team, lead string) string {
	if s.rt == nil || lead == "" || lead == "operator" {
		return "operator"
	}
	for _, a := range s.rt.AgentsIn(team) {
		if a.Name == lead {
			return string(a.Role)
		}
	}
	return "operator"
}

// teamGitHubURL derives the repo URL for a team from any live member's
// GitHubURL (#663). Same source the kanban widget uses (SessionInfo.GitHubURL
// is set at spawn from `git config --get remote.origin.url` against the
// agent's cwd). Returns "" when no live member has a GitHubURL — caller
// renders #N as plain text in that case.
//
// Algorithm: scan rt.List() for the first agent on this team with a
// non-empty GitHubURL. We trim a trailing ".git" so the URL composes with
// "/issues/N" cleanly. We don't probe SessionStore (persisted-but-not-live)
// because the kanban widget uses live data too — staying consistent.
func (s *Server) teamGitHubURL(team string) string {
	if s.rt == nil {
		return ""
	}
	in := s.teamMembersOf(team)
	for _, info := range s.rt.List() {
		if info == nil || !slices.Contains(in, info.Name) {
			continue
		}
		u := strings.TrimSpace(info.GitHubURL)
		if u == "" {
			continue
		}
		// Normalize: trim trailing ".git" (`git@github.com:foo/bar.git` style
		// won't compose with /issues/N — but we handle the common https case
		// first; SSH normalization is a follow-up if needed).
		u = strings.TrimSuffix(u, ".git")
		return u
	}
	return ""
}

// ensureTeamChannel idempotently creates the persistent channel record
// backing a team's transcript (#655 ChannelRepository). Members are
// re-sync'd from the live team roster so newly-spawned agents auto-appear.
// Somebody writes to the team; who only reads calls teamChannel.
func ensureTeamChannel(ctx context.Context, channels persistence.ChannelRepository, rt *runtime.Runtime, team string) (*persistence.Channel, error) {
	name := "#" + team
	ch, err := channels.GetByName(ctx, name)
	if err != nil || ch == nil {
		ch = &persistence.Channel{
			ID:         uuid.NewString(),
			Name:       name,
			Kind:       "team",
			CreatedBy:  "operator",
			CreatedAt:  time.Now().UTC(),
			Visibility: "irc",
		}
		if err := channels.Save(ctx, ch); err != nil {
			return nil, err
		}
	}
	for _, m := range teamRoster(rt, team) {
		_ = channels.AddMember(ctx, &persistence.ChannelMember{
			ChannelID: ch.ID, Member: m, JoinedAt: time.Now().UTC(),
		})
	}
	return ch, nil
}

// teamRoster is the operator and who is in the team now.
func teamRoster(rt *runtime.Runtime, team string) []string {
	if rt == nil {
		return []string{"operator"}
	}
	return append([]string{"operator"}, rt.TeamMembers(team)...)
}

// teamChannel returns the channel of a team for somebody who reads, and changes nothing.
// It has no ID while nobody has written, and is nil when there is no such team.
func (s *Server) teamChannel(ctx context.Context, team string) *persistence.Channel {
	if ch, err := s.ChannelStore.GetByName(ctx, "#"+team); err == nil && ch != nil {
		return ch
	}
	if !s.isTeam(team) {
		return nil
	}
	return &persistence.Channel{Name: "#" + team}
}

// isTeam says whether there is a team of this name now.
func (s *Server) isTeam(team string) bool {
	if _, private := runtime.ItselfTalkOf(team); private {
		return true // also before anything is said there
	}
	return s.rt == nil || len(s.teamMembersOf(team)) > 0 ||
		slices.ContainsFunc(s.rt.ListTeams(), func(t *runtime.Team) bool { return t.Name == team })
}

// renameTalk keeps the Talk of a team when the team gets another name. A team that had this
// name before is no more, else the team could not get it. Its Talk makes room, and stays in
// the database.
func (s *Server) renameTalk(ctx context.Context, team, name string) {
	if s.ChannelStore == nil || name == "" || name == team {
		return
	}
	var err error
	if old, _ := s.ChannelStore.GetByName(ctx, "#"+name); old != nil {
		old.Name += "/" + old.ID // no team can have such a name, see CheckName
		err = s.ChannelStore.Save(ctx, old)
	}
	if ch, _ := s.ChannelStore.GetByName(ctx, "#"+team); ch != nil && err == nil { // else nobody has written there
		ch.Name = "#" + name
		err = s.ChannelStore.Save(ctx, ch)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[talk] what was written in the team %s does not come with its new name %s: %v\n", team, name, err)
	}
}

// postMessageRequest is the operator/agent compose payload.
type postMessageRequest struct {
	Author string `json:"author"` // optional; defaults to "operator" for human posts
	Body   string `json:"body"`
	fromPage
}

// transcriptRow is what the GET endpoint returns per row.
//
// Frontend contract (per #662/#663/#667/#668 DoD):
//   - kind ∈ {"message", "alert:question", "alert:failure", "alert:stuck",
//     "alert:accomplishment", "alert:<other>"}
//   - routed_to_default=true + default_target="@<lead>" when an operator
//     post had no explicit @-mentions and was auto-routed
//   - team_github_url is the per-row repo URL the UI uses to compose #N
//     links (carried per-row so the multi-team merged feed links to each
//     team's own repo, not just the channel's primary team)
//   - team is the team the row belongs to (set when row appears in the
//     merged multi-team feed; empty in per-team endpoints since the channel
//     already identifies the team)
//   - delivered, undelivered and failed name the recipients that it has reached, that
//     it has not reached, and that it has reached but whose work on it failed. One that is
//     in none of them is one of whom nothing is known. reached_nobody=true when it was
//     for the agents of a team and there was none.
type transcriptRow struct {
	ID              string    `json:"id"`
	Author          string    `json:"author"`
	By              string    `json:"by,omitempty"` // the name of the person, when somebody else than the reader wrote it
	Body            string    `json:"body"`
	Mentions        []string  `json:"mentions"`
	Recipients      []string  `json:"recipients"`
	CreatedAt       time.Time `json:"created_at"`
	Kind            string    `json:"kind"`
	RoutedToDefault bool      `json:"routed_to_default,omitempty"`
	DefaultTarget   string    `json:"default_target,omitempty"`
	Team            string    `json:"team,omitempty"`
	TeamGitHubURL   string    `json:"team_github_url,omitempty"`
	Delivered       []string  `json:"delivered,omitempty"`
	Undelivered     []string  `json:"undelivered,omitempty"`
	Failed          []string  `json:"failed,omitempty"`
	ReachedNobody   bool      `json:"reached_nobody,omitempty"`
	Comment         bool      `json:"comment,omitempty"` // it gives no agent work, see aComment

	person, private string // whose it is and who else reads it, see withoutWords
}

// teamMessagesHandler routes POST/GET to the team transcript endpoints.
func (s *Server) teamMessagesHandler(w http.ResponseWriter, r *http.Request) {
	// /api/v1/teams/{name}/messages
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/teams/")
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) != 2 || parts[1] != "messages" {
		http.NotFound(w, r)
		return
	}
	team := parts[0]
	if team == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "team required"})
		return
	}
	if s.ChannelStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "channel store not configured"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		s.teamTranscriptGet(w, r, s.teamChannel(r.Context(), team), team)
	case http.MethodPost:
		ch, err := ensureTeamChannel(r.Context(), s.ChannelStore, s.rt, team)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "ensure channel: " + plain(err)})
			return
		}
		s.teamTranscriptPost(w, r, ch, team)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
	}
}

// tell writes a message of the person to one agent into the transcript of its team and
// delivers it, as if it came from the page. It says whether it has arrived. private is who else reads it.
func (s *Server) tell(ctx context.Context, team, name, body, private string) (delivered bool, err error) {
	return s.tellOnce(ctx, "", team, name, body, private)
}

// tellOnce is tell for a message that has an ID already, "" when it has none.
func (s *Server) tellOnce(ctx context.Context, id, team, name, body, private string) (delivered bool, err error) {
	if s.ChannelStore == nil {
		return false, errors.New("messages are not kept here")
	}
	ch, err := ensureTeamChannel(ctx, s.ChannelStore, s.rt, team)
	if err != nil {
		return false, err
	}
	said, err := s.postTo(ctx, id, ch, team, "operator", "@"+name+" "+body, "", private)
	if err != nil {
		return false, err
	}
	return slices.Contains(said["delivered"].([]string), name), nil
}

// collectTranscriptRows returns the merged transcript for a single team.
// Shared by the per-team GET (teamTranscriptGet) and the multi-team merged
// endpoint (transcriptMultiTeamHandler #668) so both surfaces apply the
// same merge logic + tagging.
func (s *Server) collectTranscriptRows(ctx context.Context, ch *persistence.Channel, team string, tasks sent) []transcriptRow {
	if ch == nil { // no such team
		return []transcriptRow{}
	}
	// What a person and Agenity itself say to each other nobody else reads, on whatever way they ask.
	person, private := runtime.ItselfTalkOf(team)
	if private && !s.isMine(ctx, person, time.Time{}) {
		return []transcriptRow{}
	}
	teamURL := s.teamGitHubURL(team)
	lead := s.resolveTeamLead(team)
	rows := make([]transcriptRow, 0, 64)

	// 1. ChannelMessage rows (operator-initiated via POST /api/v1/teams/.../messages),
	//    and what agents told the person (see KeepAnswers).
	msgs, _ := s.ChannelStore.Messages(ctx, ch.ID, howManyRows)
	if private {
		msgs = s.onlyMine(ctx, person, msgs)
	}
	if team == "" { // the same lines, each for whoever may know of its agent
		msgs = nil
	}
	msgs = append(msgs, slices.DeleteFunc(s.answersOfNoTeam(ctx), func(m *persistence.ChannelMessage) bool { return !s.readsAlone(ctx, m) })...)
	names := s.authors(msgs)
	for _, m := range msgs {
		if m.AuthorID != "" {
			row := answerRow(m.ID, names[m.AuthorID], m.Body, m.CreatedAt)
			row.Team, row.TeamGitHubURL, row.person, row.private = team, teamURL, m.Person, m.Private
			s.withoutWords(ctx, &row)
			rows = append(rows, row)
			continue
		}
		row := transcriptRow{
			ID:            m.ID,
			Author:        m.Author,
			By:            s.notMeThen(ctx, m.Person, m.CreatedAt),
			Body:          m.Body,
			Mentions:      m.Mentions,
			Recipients:    m.Mentions, // for v1, recipients == resolved mentions; #661 will refine
			CreatedAt:     m.CreatedAt,
			Kind:          "message",
			Team:          team,
			TeamGitHubURL: teamURL,
			person:        m.Person,
			private:       m.Private,
		}
		s.withoutWords(ctx, &row)
		if m.Private == aComment {
			row.Comment, row.Recipients = true, nil
			rows = append(rows, row)
			continue
		}
		tasks.state(&row, m)
		// #662 — operator-authored row with no explicit @-mentions was
		// auto-routed to the team lead at POST time. Mirror that in the
		// GET response so the UI renders "↪ routed to @<lead>". Who it was
		// then its task says; without one it is the lead of today.
		if toLead(m) && !row.ReachedNobody {
			if to := tasks.of[m.ID]; len(to) > 0 {
				row.DefaultTarget = to[0].to
			} else if lead != "operator" {
				row.DefaultTarget = lead
			}
			if row.DefaultTarget != "" {
				row.RoutedToDefault = true
				row.Recipients = []string{row.DefaultTarget}
			}
		}
		rows = append(rows, row)
	}

	// 2. A2A TaskStore rows (agent↔agent + human↔agent comms via
	//    agenity.send_to_session / A2A message/send).
	for _, m := range tasks.own {
		if m.in(ch, team) && (team != "" && len(m.channels) > 0 || s.seesAll(ctx, append([]string{m.row.Author}, m.row.Recipients...), m.row.person, m.row.CreatedAt)) {
			m.row.Team, m.row.TeamGitHubURL = team, teamURL
			s.withoutWords(ctx, &m.row)
			rows = append(rows, m.row)
		}
	}

	// 3. HumanInbox rows from alert_human (#667) — surface escalations in the
	//    same pane with kind="alert:<kind>" so the UI can render the colored
	//    stripe. A row belongs to the team that its author had when it wrote.
	//    Without one (e.g., from non-agent callers like "runtime") it
	//    surfaces on every team's feed so whoever may know of it always sees it.
	//    What is kept stands among the rows of 1.
	if s.rt != nil {
		for _, e := range s.rt.Inbox() {
			if e.Kept || e.Team != "" && e.Team != team || e.Team == "" && !s.readsInbox(ctx, e) {
				continue
			}
			row := answerRow(e.ID, e.From, e.Body, e.At)
			row.Team, row.TeamGitHubURL, row.person, row.private = team, teamURL, e.Person, e.Private
			s.withoutWords(ctx, &row)
			rows = append(rows, row)
		}
	}

	rows = slices.DeleteFunc(rows, func(row transcriptRow) bool { return row.Kind == gone })
	// Sort newest-first by CreatedAt for consistent display.
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i].CreatedAt.After(rows[j].CreatedAt)
	})
	return rows
}

// onlyMine is all that who asks and Agenity itself have said to each other: of what stands in the Talk of this person what is
// theirs, and what stands in others because they had another ID then, or were the first person for a time.
func (s *Server) onlyMine(ctx context.Context, person string, msgs []*persistence.ChannelMessage) []*persistence.ChannelMessage {
	if s.People == nil {
		return msgs
	}
	var all []*persistence.ChannelMessage
	for _, id := range s.People.IDsOf(s.me(ctx)) {
		theirs := msgs
		if id != person {
			theirs, _ = s.ChannelStore.Messages(ctx, s.teamChannel(ctx, runtime.ItselfTeam(id)).ID, howManyRows)
		}
		for _, m := range theirs {
			if s.isMine(ctx, id, m.CreatedAt) {
				all = append(all, m)
			}
		}
	}
	return all
}

func (s *Server) teamTranscriptGet(w http.ResponseWriter, r *http.Request, ch *persistence.Channel, team string) {
	rows := s.collectTranscriptRows(r.Context(), ch, team, s.readSent(r.Context()))
	teamURL := s.teamGitHubURL(team)
	lead := s.resolveTeamLead(team)

	// also list current members so the UI can show the team roster
	id, memberNames := "", []string{}
	if ch != nil {
		id, memberNames = ch.ID, teamRoster(s.rt, team)
		members, _ := s.ChannelStore.Members(r.Context(), ch.ID)
		for _, m := range members {
			if !slices.Contains(memberNames, m.Member) {
				memberNames = append(memberNames, m.Member)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"channel": map[string]any{
			"id": id, "name": "#" + team, "members": memberNames,
		},
		"messages":        rows,
		"team":            team,
		"team_github_url": teamURL,
		"default_target":  lead,
		"default_role":    s.resolveTeamLeadRole(team, lead),
	})
}

func (s *Server) teamTranscriptPost(w http.ResponseWriter, r *http.Request, ch *persistence.Channel, team string) {
	var req postMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "decode: " + err.Error()})
		return
	}
	body := strings.TrimSpace(req.Body)
	if body == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "body required"})
		return
	}
	// Who writes is who asks, whatever the request says. A program from outside that is registered here speaks under its own
	// name: it comes with the token of the installation, which nobody has who came in later.
	author := "operator"
	if peer := s.registeredPeerByName(strings.TrimSpace(req.Author)); peer != nil && (s.People == nil || askedBy(r.Context()).first) {
		author = peer.Name
	}
	if err := s.canBe(r.Context(), req.fromPage); err != nil {
		notSaid(w, err)
		return
	}
	ctx := r.Context()
	if req.ID != "" {
		ctx = context.WithoutCancel(ctx) // as in chatWrite
	}
	resp, err := s.once(ctx, req.ID, func() (any, error) {
		if was, err := s.saidAlready(ctx, req.ID); err != nil || was != nil {
			return map[string]any{"id": req.ID}, err
		}
		return s.postTo(ctx, req.ID, ch, team, author, body, "", forEverybody)
	})
	if err != nil {
		notSaid(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, resp)
}

// postTo keeps a message in the transcript of the team, delivers it, and says whom it reached. id is that of the message, ""
// when it has none yet. only is the one agent that gets it, whoever is named in the text; "" reads that in the text. private
// is who else reads it: whoever calls this knows it.
func (s *Server) postTo(ctx context.Context, id string, ch *persistence.Channel, team, author, body, only, private string) (map[string]any, error) {
	// Parse @-mentions and resolve to concrete recipients.
	mentions := mentionsIn(body, s.agentsSeen(ctx))
	teamMembers := s.teamMembersOf(team)
	recipients := resolveRecipients(mentions, teamMembers, func(other string) []string {
		if other != team && !s.right(ctx, other).Has(rights.OrderWork) {
			return nil
		}
		return s.teamMembersOf(other)
	})
	if only != "" {
		mentions, recipients = []string{only}, []string{only}
	}

	// #662 — when the operator posts without an explicit @-mention, route to
	// the team lead so the message actually reaches an agent. The mentions
	// list stays empty on the persisted ChannelMessage (auditable: "operator
	// didn't @-anyone"); the recipients fan-out below sees the synthesized
	// lead and delivers a knock.
	routedToDefault := false
	defaultTarget := ""
	comment := author == "operator" && only == "" && s.comments(ctx, team)
	if comment {
		recipients, private = nil, aComment
	} else if (author == "operator" || author == "") && len(mentions) == 0 {
		lead := s.resolveTeamLead(team)
		if lead != "" && lead != "operator" {
			recipients = []string{lead}
			routedToDefault = true
			defaultTarget = lead
		}
	}

	// Persist the message in the channel transcript first (single source of truth).
	person := s.who(ctx)
	msg := &persistence.ChannelMessage{
		ID:        cmp.Or(id, uuid.NewString()),
		ChannelID: ch.ID,
		Author:    author,
		Person:    person,
		Private:   private,
		Body:      body,
		Mentions:  mentions,
		CreatedAt: time.Now().UTC(),
	}
	if err := s.ChannelStore.SaveMessage(ctx, msg); err != nil {
		return nil, fmt.Errorf("save message: %w", err)
	}
	// #660 — wake live-transcript SSE subscribers for this team.
	if s.transcripts != nil {
		s.transcripts.notify(team)
	}

	// Fan out to each named recipient via the A2A Deliverer — same path
	// agenity.send_to_session uses. Each delivery becomes a knock
	// marker in the recipient's PTY so the agent wakes and calls
	// agenity.get_task to fetch the body. The operator never gets a
	// knock (they see everything in the transcript UI).
	//
	// Operator-hit 2026-06-02: before this commit the loop only filtered
	// to "delivered" status but NEVER called Deliver(); agents got no
	// knock for operator messages.
	out := a2a.Message{
		Role:  "user",
		Kind:  "message",
		Parts: []a2a.Part{{Kind: "text", Text: body}},
		From:  author,
		Talk:  msg.ID,

		Person: person, Private: private,
		Place: placeIn(ctx),
	}
	delivered := []string{}
	undelivered := []string{}
	unknown := map[string]bool{}
	refused := []map[string]any{} // those who work for somebody else: why, and whether the person can take their work over
	for _, rcpt := range recipients {
		if rcpt == "operator" || rcpt == author {
			continue
		}
		if s.rt == nil {
			continue
		}
		out := out
		out.ContextID = rcpt
		if author == "operator" {
			if err := s.mayTell(ctx, team, rcpt); err != nil {
				s.became(ctx, out, a2a.TaskStateFailed)
				undelivered = append(undelivered, rcpt)
				if unknown[rcpt] = errors.Is(err, errNobody); !unknown[rcpt] {
					refused = append(refused, map[string]any{"agent": rcpt, "says": err.Error(), "take_over": errors.As(err, new(runtime.NotYours))})
				}
				continue
			}
			s.rt.PersonSaid(rcpt, person) // before it hears it: it may answer at once
		}
		// #669 — when the recipient is an externally-registered A2A peer
		// (no chepherd-managed session), deliver via HTTP POST to its
		// /jsonrpc endpoint instead of the in-process PTY Deliverer.
		// Fire-and-forget: peer ACKs separately via its own POST to the
		// team transcript endpoint, so we don't block on the response.
		if peer := s.registeredPeerByName(rcpt); peer != nil {
			if err := s.deliverToRegisteredPeer(ctx, peer, author, body); err != nil {
				fmt.Fprintf(os.Stderr, "[transcript-post] %s → %s: HTTP deliver err: %v\n", author, rcpt, err)
				s.became(ctx, out, a2a.TaskStateFailed)
				undelivered = append(undelivered, rcpt)
				continue
			}
			fmt.Fprintf(os.Stderr, "[transcript-post] %s → %s: delivered via HTTP POST %s\n", author, rcpt, peer.JSONRPCURL)
			s.became(ctx, out, a2a.TaskStateCompleted)
			delivered = append(delivered, rcpt)
			continue
		}
		if s.Deliverer == nil {
			fmt.Fprintf(os.Stderr, "[transcript-post] %s → %s: skip — s.Deliverer nil (persistence-only mode)\n", author, rcpt)
			s.became(ctx, out, a2a.TaskStateFailed)
			undelivered = append(undelivered, rcpt)
			continue
		}
		// An agent that does not run, or a name that nobody has, is an error of Deliver too,
		// and its task says so afterwards.
		if task, err := s.Deliverer.Deliver(ctx, out); err != nil || task != nil && task.Status.State == a2a.TaskStateRejected {
			fmt.Fprintf(os.Stderr, "[transcript-post] %s → %s: Deliver err: %v\n", author, rcpt, err)
			undelivered = append(undelivered, rcpt)
			continue
		}
		fmt.Fprintf(os.Stderr, "[transcript-post] %s → %s: delivered via Deliverer.Deliver\n", author, rcpt)
		delivered = append(delivered, rcpt)
	}

	resp := map[string]any{
		"id":          msg.ID,
		"author":      author,
		"body":        body,
		"mentions":    mentions,
		"recipients":  recipients,
		"delivered":   delivered,
		"undelivered": undelivered,
		"stopped":     s.stoppedOf(slices.DeleteFunc(slices.Clone(undelivered), func(name string) bool { return unknown[name] })), // why: somebody stopped them
		"created_at":  msg.CreatedAt,
	}
	if len(refused) > 0 {
		resp["refused"] = refused
	}
	if comment {
		resp["comment"] = true
	} else if len(delivered)+len(undelivered) == 0 && forAgents(msg) {
		s.became(ctx, out, a2a.TaskStateFailed)
		resp["reached_nobody"] = true
	}
	if s.transcripts != nil {
		s.transcripts.notify(team) // now its row says whom it has reached
	}
	if routedToDefault {
		resp["routed_to_default"] = true
		resp["default_target"] = defaultTarget
	}
	return resp, nil
}

// transcriptMultiTeamHandler handles GET /api/v1/transcript?teams=… (#668).
// Returns the merged transcript across N teams in ONE round-trip so the
// frontend's "all" scope doesn't have to iterate per-team fetches.
//
// Query: ?teams=all  → every team the runtime knows about
//
//	?teams=trio,scrum → just those two
//	(missing/empty teams param → all)
//
// Response shape (per DoD):
//
//	{
//	  "teams": ["trio","scrum"],
//	  "messages": [ {…, "team": "trio", …}, … ]
//	}
//
// Per-team scope (single-team queries) continues to use the existing
// /api/v1/teams/{name}/messages endpoint — this multi-team endpoint is
// strictly the merged-fetch path.
func (s *Server) transcriptMultiTeamHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if s.ChannelStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "channel store not configured"})
		return
	}

	requested := strings.TrimSpace(r.URL.Query().Get("teams"))
	var teams []string
	if requested == "" || requested == "all" {
		if s.rt != nil {
			for _, t := range s.rt.ListTeams() {
				if t != nil && t.Name != "" && s.mayRead(r.Context(), t.Name) {
					teams = append(teams, t.Name)
				}
			}
		}
	} else {
		for _, part := range strings.Split(requested, ",") {
			if name := strings.TrimSpace(part); name != "" {
				teams = append(teams, name)
			}
		}
	}
	sort.Strings(teams)

	ctx := r.Context()
	tasks := s.readSent(ctx)
	all := make([]transcriptRow, 0, 256)
	for _, team := range teams {
		all = append(all, s.collectTranscriptRows(ctx, s.teamChannel(ctx, team), team, tasks)...)
	}
	sort.SliceStable(all, func(i, j int) bool {
		return all[i].CreatedAt.After(all[j].CreatedAt)
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"teams":    teams,
		"messages": all,
	})
}

// ticketMentionsHandler returns {"<num>": <count>} for every #-ticket
// mentioned in the team's current transcript (#665 BE). The kanban widget
// polls this every 30s to render the "💬 N" badge on each card.
//
// Route: GET /api/v1/teams/{name}/ticket-mentions
func (s *Server) ticketMentionsHandler(w http.ResponseWriter, r *http.Request, team string) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if s.ChannelStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "channel store not configured"})
		return
	}
	if team == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "team required"})
		return
	}
	ctx := r.Context()
	rows := s.collectTranscriptRows(ctx, s.teamChannel(ctx, team), team, s.readSent(ctx))
	counts := map[string]int{}
	for _, row := range rows {
		// One row can mention the same ticket multiple times — count
		// distinct tickets per row (matches operator intuition: "how many
		// transcript messages reference #N").
		for _, num := range parseTickets(row.Body) {
			counts["#"+num]++
		}
	}
	writeJSON(w, http.StatusOK, counts)
}

// deliverToRegisteredPeer POSTs an A2A message/send envelope to the
// peer's /jsonrpc endpoint (#669). Fire-and-forget: we ignore the
// JSON-RPC response body since the peer ACKs its receipt via its own
// POST to /api/v1/teams/<team>/messages (per the v0.9.4 federation
// pattern). We still wait for the HTTP round-trip to complete so that
// network-level failures (unreachable host, 5xx) surface in the
// delivered/undelivered split returned to the caller.
//
// Wire format (per #669 ticket spec):
//
//	{"jsonrpc":"2.0","id":"<uuid>","method":"message/send",
//	 "params":{"role":"user","kind":"message","contextId":"<peer-name>",
//	           "parts":[{"kind":"text","text":"<body>"}],
//	           "chepherd_from":"<sender>"}}
//
// Refs #669.
func (s *Server) deliverToRegisteredPeer(ctx context.Context, peer *runtime.PeerInfo, sender, body string) error {
	if peer == nil || peer.JSONRPCURL == "" {
		return fmt.Errorf("peer JSONRPCURL empty")
	}
	envelope := map[string]any{
		"jsonrpc": "2.0",
		"id":      uuid.NewString(),
		"method":  "message/send",
		"params": map[string]any{
			"role":          "user",
			"kind":          "message",
			"contextId":     peer.Name,
			"parts":         []map[string]any{{"kind": "text", "text": body}},
			"chepherd_from": sender,
		},
	}
	payload, err := json.Marshal(envelope)
	if err != nil {
		return fmt.Errorf("marshal envelope: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, peer.JSONRPCURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: peerDeliveryTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("POST %s: %w", peer.JSONRPCURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("peer returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// peerDeliveryTimeout caps HTTP round-trips to externally-registered
// peers so a misbehaving peer can't block the transcript-post fan-out
// indefinitely. 5s is generous for healthy peers + tight enough that a
// dead peer doesn't visibly stall the operator's transcript-post.
const peerDeliveryTimeout = 5 * time.Second

// runtime import sanity (compile-time check that the import is used)
var _ = runtime.SessionInfo{}
