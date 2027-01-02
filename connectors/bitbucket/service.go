// Package bitbucket is how Bitbucket answers, for Agenity. It has no tickets any more, so the Board cannot show one of its
// repositories. What is a fact about it stands in connector.yaml beside this file.
package bitbucket

import (
	"context"
	_ "embed"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
)

//go:embed connector.yaml
var file []byte

func init() { forge.Register(file, service{}) }

type service struct{}

func (service) API(home string) string {
	if strings.HasSuffix(home, "://bitbucket.org") {
		return "https://api.bitbucket.org/2.0"
	}
	return ""
}

func (service) In(api, path string) string               { return api + "/repositories/" + forge.InPath(path) }
func (service) Repository(forge.Server) forge.Repository { return nil }

type user struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Links       struct {
		Avatar link `json:"avatar"`
	} `json:"links"`
}

type link struct {
	Name string `json:"name"`
	Href string `json:"href"`
}

// Whose has no address: Bitbucket names none that may be seen.
func (service) Whose(ctx context.Context, at forge.Server) (forge.Person, error) {
	var who user
	if err := at.AskAt(ctx, http.MethodGet, at.API+"/user", nil, &who); err != nil {
		return forge.Person{}, err
	}
	if who.Username == "" && who.DisplayName == "" {
		return forge.Person{}, forge.ErrNoUser
	}
	return forge.Person{Login: who.Username, Name: who.DisplayName}, nil
}

// workspaces are those of the person. Each repository belongs to one.
func workspaces(ctx context.Context, at forge.Server) ([]workspace, error) {
	var in struct {
		Values []workspace `json:"values"`
	}
	err := at.AskAt(ctx, http.MethodGet, at.API+"/workspaces?role=member&pagelen=100", nil, &in)
	return in.Values, err
}

type workspace struct {
	Slug  string `json:"slug"`
	Links struct {
		Avatar link `json:"avatar"`
	} `json:"links"`
}

type repo struct {
	Slug     string `json:"slug"`
	FullName string `json:"full_name"`
	Main     struct {
		Name string `json:"name"`
	} `json:"mainbranch"`
	Private bool      `json:"is_private"`
	Updated time.Time `json:"updated_on"`
	Links   struct {
		Clone []link `json:"clone"`
	} `json:"links"`
}

func (r repo) cloneURL() string {
	for _, l := range r.Links.Clone {
		if u, err := url.Parse(l.Href); err == nil && l.Name == "https" {
			u.User = nil // Bitbucket puts the name of the person there
			return u.String()
		}
	}
	return ""
}

func (service) Repositories(ctx context.Context, at forge.Server) (me forge.Identity, all []forge.Org, err error) {
	var who user
	if err := at.AskAt(ctx, http.MethodGet, at.API+"/user", nil, &who); err != nil {
		return me, nil, err
	}
	in, err := workspaces(ctx, at)
	if err != nil {
		return me, nil, err
	}
	owners := forge.OwnersWith(forge.Identity{})
	for _, w := range in {
		owners.Add(w.Slug, w.Links.Avatar.Href)
	}
	for _, w := range in {
		for next := fmt.Sprintf("%s/repositories/%s?pagelen=100", at.API, w.Slug); next != ""; {
			var page struct {
				Values []repo `json:"values"`
				Next   string `json:"next"`
			}
			if err := at.AskAt(ctx, http.MethodGet, next, nil, &page); err != nil {
				return me, nil, err
			}
			for _, r := range page.Values {
				owners.Has(w.Slug, forge.Repo{Name: r.Slug, FullName: r.FullName, DefaultBranch: r.Main.Name, Visibility: forge.Visibility(r.Private), CloneURL: r.cloneURL(), UpdatedAt: r.Updated})
			}
			// The token goes with each page.
			if next = page.Next; next != "" && !strings.HasPrefix(next, at.API+"/") {
				return me, nil, forge.ErrOtherServer
			}
		}
	}
	return forge.Identity{Login: who.Username, DisplayName: who.DisplayName, AvatarURL: who.Links.Avatar.Href}, owners.List(), nil
}

// Create makes it in the first workspace: each person has at least one.
func (service) Create(ctx context.Context, at forge.Server, name string, private bool) (forge.Repo, error) {
	in, err := workspaces(ctx, at)
	if err != nil {
		return forge.Repo{}, err
	}
	if len(in) == 0 {
		return forge.Repo{}, fmt.Errorf("%w: it names no workspace", forge.ErrNoAnswer)
	}
	var made repo
	err = at.Makes(ctx, at.API+"/repositories/"+url.PathEscape(in[0].Slug)+"/"+url.PathEscape(name), map[string]any{"scm": "git", "is_private": private}, &made)
	return forge.Repo{Name: name, FullName: made.FullName, CloneURL: made.cloneURL(), DefaultBranch: "main", Visibility: forge.Visibility(private)}, err
}
