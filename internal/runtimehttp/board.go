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
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/runtime"
)

// boardRefusal is a sentence for a person about the Board.
type boardRefusal struct {
	status int
	words  string
}

func (e boardRefusal) Error() string { return e.words }

// boardKey is a token that may see a repository.
type boardKey struct{ token, account string }

// boardRepo is the repository of a Board: where GitHub answers for it, and the
// tokens to ask with, the newest account first.
type boardRepo struct {
	api  string // https://api.github.com/repos/owner/name
	keys []boardKey
}

const whereAccounts = "when you start an agent, under “Where's the code?”"

func (s *Server) boardRepo(address string) (boardRepo, error) {
	address = runtime.WithoutUser(strings.TrimSpace(address))
	if name, found := strings.CutPrefix(address, "git@github.com:"); found {
		address = "https://github.com/" + name
	}
	u, err := url.Parse(address)
	if err != nil {
		u = &url.URL{}
	}
	parts := strings.Split(strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git"), "/")
	server := runtime.GitServer(address)
	atGitHub := server == "https://github.com" || server == "http://github.com"
	if atGitHub {
		server = "https://github.com"
	}
	var keys []boardKey
	providers, err := runtime.LoadGitProviders(s.rt.StateDir())
	if err != nil {
		return boardRepo{}, err
	}
	slices.SortStableFunc(providers, func(a, b *runtime.GitProvider) int { return b.RegisteredAt.Compare(a.RegisteredAt) })
	for _, p := range providers {
		if p.Kind == runtime.GitProviderGitHub && p.Token != "" && runtime.GitServer(p.RepoURL) == server {
			keys = append(keys, boardKey{p.Token, cmp.Or(p.CommitName, p.DisplayName)})
		}
	}
	if !atGitHub && len(keys) == 0 || len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return boardRepo{}, boardRefusal{http.StatusBadRequest, "The Board shows the issues of repositories on GitHub. This one is somewhere else."}
	}
	if token := os.Getenv("GITHUB_TOKEN"); atGitHub && token != "" {
		keys = append(keys, boardKey{token: token})
	}
	return boardRepo{discovery.API(discovery.KindGitHub, server) + "/repos/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]), keys}, nil
}

// ask sends a request with one token after the other until GitHub accepts it. A
// public repository can be read without a token.
func (b boardRepo) ask(ctx context.Context, method, path string, body, out any) error {
	keys := b.keys
	if method == http.MethodGet {
		keys = append(slices.Clone(keys), boardKey{})
	}
	var refused error
	for _, key := range keys {
		var send io.Reader
		if body != nil {
			text, err := json.Marshal(body)
			if err != nil {
				return err
			}
			send = bytes.NewReader(text)
		}
		err := discovery.Ask(ctx, discovery.KindGitHub, method, b.api+path, key.token, send, out)
		var said *discovery.HTTPError
		if err == nil || !errors.As(err, &said) || !slices.Contains([]int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusTooManyRequests}, said.Status) {
			return err
		}
		refused = cmp.Or(refused, err)
	}
	return refused
}

// words says for a person why GitHub did not do it, and what helps. GitHub's own
// answer goes to the log. The status is never 401: at that the page asks a person to
// sign in to Agenity again.
func (b boardRepo) words(err error, change bool) boardRefusal {
	fmt.Fprintf(os.Stderr, "runtimehttp: Board %s: %v\n", b.api, err)
	var refusal boardRefusal
	var said *discovery.HTTPError
	switch {
	case errors.As(err, &refusal):
		return refusal
	case b.api == "":
		return boardRefusal{http.StatusInternalServerError, "The connected accounts could not be read. The log says why."}
	case !errors.As(err, &said):
		return boardRefusal{http.StatusBadGateway, "GitHub does not answer. Try again in a few minutes."}
	case said.Status == http.StatusGone:
		return boardRefusal{http.StatusUnprocessableEntity, "The issues of this repository are switched off on GitHub, so there is nothing to show."}
	case said.Status >= 500:
		return boardRefusal{http.StatusBadGateway, "GitHub has a problem at the moment. Try again in a few minutes."}
	case said.Status == http.StatusTooManyRequests:
		return boardRefusal{http.StatusUnprocessableEntity, "GitHub answers no more questions for the moment. Try again in an hour."}
	case len(b.keys) == 0 && change:
		return boardRefusal{http.StatusUnprocessableEntity, "To move an issue, connect your GitHub account " + whereAccounts + "."}
	case len(b.keys) == 0:
		return boardRefusal{http.StatusUnprocessableEntity, "To see the issues of this repository, connect your GitHub account " + whereAccounts + "."}
	}
	account := "The connected GitHub account"
	if name := b.keys[0].account; name != "" {
		account += " (" + name + ")"
	}
	switch {
	case said.Status == http.StatusUnauthorized:
		return boardRefusal{http.StatusUnprocessableEntity, "GitHub does not accept the stored token any more. Connect your GitHub account again " + whereAccounts + "."}
	case change:
		return boardRefusal{http.StatusUnprocessableEntity, account + " may not change the issues of this repository. Connect one that may, " + whereAccounts + "."}
	}
	return boardRefusal{http.StatusUnprocessableEntity, account + " may not see the issues of this repository. Connect one that may, " + whereAccounts + "."}
}

// kanbanIssues answers GET /api/v1/kanban?repo=<address>&state=open with the issues of
// a repository on GitHub.
func (s *Server) kanbanIssues(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	address := r.URL.Query().Get("repo")
	if address == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "repo required"})
		return
	}
	repo, err := s.boardRepo(address)
	issues := []any{}
	if err == nil {
		ask := url.Values{"state": {cmp.Or(r.URL.Query().Get("state"), "open")}, "per_page": {"100"}}
		err = repo.ask(r.Context(), http.MethodGet, "/issues?"+ask.Encode(), nil, &issues)
	}
	if err != nil {
		refusal := repo.words(err, false)
		writeJSON(w, refusal.status, map[string]any{"error": refusal.words})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"issues": issues})
}

// kanbanMove gives an issue on GitHub another status label.
// POST /api/v1/kanban/move  body: {repo, issue_number, status_label, remove_labels}
func (s *Server) kanbanMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Repo         string   `json:"repo"`
		IssueNumber  int      `json:"issue_number"`
		StatusLabel  string   `json:"status_label"`  // "" = backlog (no status label)
		RemoveLabels []string `json:"remove_labels"` // existing status labels to strip
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	repo, err := s.boardRepo(req.Repo)
	labels := fmt.Sprintf("/issues/%d/labels", req.IssueNumber)
	// The new label first: when GitHub refuses it, the issue keeps the old one.
	if err == nil && req.StatusLabel != "" {
		err = repo.ask(r.Context(), http.MethodPost, labels, map[string]any{"labels": []string{req.StatusLabel}}, nil)
	}
	for _, label := range req.RemoveLabels {
		if err != nil {
			break
		}
		if label == req.StatusLabel {
			continue
		}
		err = repo.ask(r.Context(), http.MethodDelete, labels+"/"+url.PathEscape(label), nil, nil)
		var said *discovery.HTTPError
		if errors.As(err, &said) && said.Status == http.StatusNotFound {
			err = nil // the issue does not have it
		}
	}
	if err == nil && len(repo.keys) == 0 {
		err = &discovery.HTTPError{Kind: discovery.KindGitHub, Status: http.StatusUnauthorized, Path: labels}
	}
	if err != nil {
		refusal := repo.words(err, true)
		writeJSON(w, refusal.status, map[string]any{"error": refusal.words})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
