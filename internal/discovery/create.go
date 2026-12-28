package discovery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// ErrNameTaken is the answer of a git host that has a repository of this name already.
var ErrNameTaken = errors.New("there is a repository of this name already")

// Create makes a repository for the person of an account, with a first commit in it: a
// clone of an empty one has no branch to work on. address is that of the account.
func Create(ctx context.Context, kind Kind, address, token, name string, private bool) (Repo, error) {
	api := API(kind, address)
	if api == "" {
		return Repo{}, fmt.Errorf("%w: %s at %s", ErrUnknownProvider, kind, address)
	}
	repo, err := create(ctx, kind, api, token, name, private)
	if kind == KindGitea || kind == KindGitLab {
		repo.CloneURL = cloneAt(Home(kind, address), repo.CloneURL, repo.FullName)
	}
	return repo, err
}

func create(ctx context.Context, kind Kind, api, token, name string, private bool) (Repo, error) {
	var at string
	var ask any
	var made struct {
		Name     string `json:"name"`
		FullName string `json:"full_name"`           // GitHub, Gitea, Bitbucket
		Path     string `json:"path_with_namespace"` // GitLab
		CloneURL string `json:"clone_url"`           // GitHub, Gitea
		HTTP     string `json:"http_url_to_repo"`    // GitLab
		Links    struct {
			Clone []struct{ Name, Href string } `json:"clone"`
		} `json:"links"` // Bitbucket
	}
	switch kind {
	case KindGitHub:
		at, ask = "/user/repos", map[string]any{"name": name, "private": private, "auto_init": true}
	case KindGitea:
		at, ask = "/user/repos", map[string]any{"name": name, "private": private, "auto_init": true, "default_branch": "main"}
	case KindGitLab:
		visibility := "public"
		if private {
			visibility = "private"
		}
		at, ask = "/projects", map[string]any{"name": name, "path": name, "visibility": visibility, "initialize_with_readme": true}
	case KindBitbucket:
		// A repository belongs to a workspace there, and each person has at least one.
		var in struct{ Values []struct{ Slug string } }
		if err := Ask(ctx, kind, http.MethodGet, api+"/workspaces?role=member&pagelen=100", token, nil, &in); err != nil {
			return Repo{}, err
		}
		if len(in.Values) == 0 {
			return Repo{}, fmt.Errorf("%w: it names no workspace", ErrNoAnswer)
		}
		at = "/repositories/" + url.PathEscape(in.Values[0].Slug) + "/" + url.PathEscape(name)
		ask = map[string]any{"scm": "git", "is_private": private}
	}
	body, err := json.Marshal(ask)
	if err != nil {
		return Repo{}, err
	}
	err = Ask(ctx, kind, http.MethodPost, api+at, token, bytes.NewReader(body), &made)
	var refused *HTTPError
	if errors.As(err, &refused) && (refused.Status == http.StatusConflict || refused.Status == http.StatusUnprocessableEntity || refused.Status == http.StatusBadRequest) {
		if said := strings.ToLower(refused.Said); refused.Status == http.StatusConflict || strings.Contains(said, "already") {
			return Repo{}, fmt.Errorf("%w: %w", ErrNameTaken, err)
		}
	}
	if err != nil {
		return Repo{}, err
	}
	repo := Repo{Name: name, FullName: made.FullName, CloneURL: made.CloneURL, DefaultBranch: "main", Visibility: "public"}
	if made.Path != "" {
		repo.FullName, repo.CloneURL = made.Path, made.HTTP
	}
	for _, l := range made.Links.Clone {
		if u, err := url.Parse(l.Href); err == nil && l.Name == "https" {
			u.User = nil // Bitbucket puts the name of the person there
			repo.CloneURL = u.String()
		}
	}
	if private {
		repo.Visibility = "private"
	}
	if repo.CloneURL == "" {
		return Repo{}, fmt.Errorf("%w: it names no address for the new repository", ErrNoAnswer)
	}
	return repo, nil
}
