package board

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// At the built-in Git server the account of a project may write, and with that it may put a status of any
// name at a commit, and merge. So the main branch takes a pull request from Agenity alone there, and before
// that Agenity looks who wrote "Agenity: check" (docs/adr/0049). At a server that belongs to somebody else
// none of this happens.

// judge is the repository as Agenity itself sees it, with a login that no agent has. It is nil at a server
// that Agenity does not run.
func (b *Board) judge() *Board {
	if b.at.judge.token == "" {
		return nil
	}
	s := *b.at
	if s.writes = []key{s.judge}; len(s.keys) > 0 { // else lacks says why this project has no login now
		s.keys = s.writes
	}
	return &Board{Server: b.Server, at: &s, issues: gitea{github{&s}}}
}

// noJudge says why Agenity itself can do nothing at the built-in Git server now, "" when it can, and at another server.
func (b *Board) noJudge() string {
	if b.at.ours && b.at.judge.token == "" {
		return b.at.lacks
	}
	return ""
}

// Merges says whether Agenity merges here for agents, though maybe not at this moment.
func (b *Board) Merges() bool { return b.at.ours }

// rule is that of a branch, as far as the judge needs it. https://gitea.com/swagger.v1.json, BranchProtection
type rule struct {
	Whitelist bool     `json:"enable_merge_whitelist"`
	Mergers   []string `json:"merge_whitelist_usernames"`
	Checks    bool     `json:"enable_status_check"`
	Contexts  []string `json:"status_check_contexts"`
}

// Guard gives the main branch of a repository the rule that keeps agents from merging what is not good:
// only Agenity merges, and, where a round was green once, only what "Agenity: check" has found good. A rule
// that is there stays, and gets what it lacks of that. Nothing of it is taken away but an account that
// agents have. It does nothing at a server that Agenity does not run.
func (r Rounds) Guard(ctx context.Context, repo, main string, green bool) error {
	b, err := Open(r.StateDir, repo)
	if err != nil || main == "" {
		return err
	}
	if no := b.noJudge(); no != "" { // it is tried again
		return Refusal{http.StatusUnprocessableEntity, no}
	}
	theirs := b.at.keys
	if b = b.judge(); b == nil {
		return nil
	}
	var branch struct {
		Closed bool   `json:"protected"`
		By     string `json:"effective_branch_protection_name"`
	}
	err = b.at.ask(ctx, http.MethodGet, "/branches/"+url.PathEscape(main), nil, &branch)
	if status(err) == http.StatusNotFound { // nothing was pushed there yet
		return nil
	} else if err != nil {
		return err
	}
	if !branch.Closed {
		if !green {
			return nil
		}
		// Pushing to it stays as it is: agents of today do that where nobody has closed it.
		return b.at.ask(ctx, http.MethodPost, "/branch_protections", map[string]any{"rule_name": main, "enable_push": true,
			"enable_merge_whitelist": true, "merge_whitelist_usernames": []string{b.at.judge.user}, "enable_status_check": true, "status_check_contexts": []string{StatusName}}, nil)
	}
	var is rule
	at := "/branch_protections/" + url.PathEscape(cmp.Or(branch.By, main))
	if err := b.at.ask(ctx, http.MethodGet, at, nil, &is); err != nil {
		return err
	}
	lacks := map[string]any{}
	mergers := slices.DeleteFunc(slices.Clone(is.Mergers), func(name string) bool {
		return !is.Whitelist || slices.ContainsFunc(theirs, func(k key) bool { return strings.EqualFold(k.user, name) })
	})
	if !slices.ContainsFunc(mergers, func(name string) bool { return strings.EqualFold(name, b.at.judge.user) }) {
		mergers = append(mergers, b.at.judge.user)
	}
	if !is.Whitelist || !slices.Equal(mergers, is.Mergers) {
		lacks["enable_merge_whitelist"], lacks["merge_whitelist_usernames"] = true, mergers
	}
	if green && !(is.Checks && slices.Contains(is.Contexts, StatusName)) {
		if !is.Checks {
			is.Contexts = nil
		}
		lacks["enable_status_check"], lacks["status_check_contexts"] = true, append(is.Contexts, StatusName)
	}
	if len(lacks) == 0 {
		return nil
	}
	return b.at.ask(ctx, http.MethodPatch, at, lacks, nil)
}

// commitMark is a status at a commit.
type commitMark struct {
	ID      int64   `json:"id"` // a later one has a higher number
	State   string  `json:"status"`
	Name    string  `json:"context"`
	Words   string  `json:"description"`
	Creator hubUser `json:"creator"`
}

// good says why a commit may not go into the main branch, nil when it may: where that asks for
// "Agenity: check", the newest one that Agenity itself has written has to be green. What somebody else has
// written there under this name counts for nothing, whether it says yes or no, and Agenity says its own
// word again after it. It looks at the main branch whatever a pull request goes into: who opened that can
// point it at another branch at any time. b is a judge.
func (b *Board) good(ctx context.Context, number int, commit string) error {
	var its hubRepo
	if err := b.at.ask(ctx, http.MethodGet, "", nil, &its); err != nil {
		return b.explainPull(err, "merge there")
	}
	var main rule
	if err := b.at.ask(ctx, http.MethodGet, "/branches/"+url.PathEscape(its.Branch), nil, &main); status(err) == http.StatusNotFound {
		return nil // there is none yet
	} else if err != nil {
		return b.explainPull(err, "merge there")
	}
	if !main.Checks || !slices.Contains(main.Contexts, StatusName) {
		return nil
	}
	var newest, own commitMark
	for page := 1; page <= mostPages; page++ {
		var some []commitMark
		if err := b.at.ask(ctx, http.MethodGet, fmt.Sprintf("/commits/%s/statuses?limit=50&page=%d", commit, page), nil, &some); err != nil && status(err) != http.StatusNotFound {
			return b.explainPull(err, "see the checks there")
		}
		if len(some) == 0 {
			break
		}
		for _, one := range some {
			if one.Name != StatusName {
				continue
			}
			if one.ID > newest.ID {
				newest = one
			}
			if one.ID > own.ID && strings.EqualFold(one.Creator.Login, b.at.judge.user) {
				own = one
			}
		}
	}
	if own.ID != 0 && own.ID != newest.ID {
		if err := b.at.ask(ctx, http.MethodPost, "/statuses/"+commit, map[string]any{"state": own.State, "context": StatusName, "description": own.Words}, nil); err != nil {
			return b.explainPull(err, "say there again what came out of the check")
		}
	}
	about := fmt.Sprintf("Agenity does not merge pull request #%d now: ", number)
	switch own.State {
	case "success":
		return nil
	case "":
		about += fmt.Sprintf("it has not checked its newest commit %.8s. Each push of an agent is checked by itself; when none is under way, push once more, an empty commit is enough.", commit)
		if newest.ID != 0 {
			about += fmt.Sprintf(" What %s has written there as “%s” counts for nothing.", newest.Creator.Login, StatusName)
		}
	case "pending":
		about += "its check is not over yet. Whoever pushed it hears how it ends. Ask again after that."
	case "failure":
		about += "its check is red. " + own.Words
	default:
		about += "nobody knows yet whether it is good. " + own.Words
	}
	return Refusal{http.StatusConflict, strings.TrimSpace(about)}
}
