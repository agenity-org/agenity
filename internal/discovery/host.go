package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// HTTPError is the refusal of a git host.
type HTTPError struct {
	Kind   Kind
	Status int
	Path   string // of the request
	Said   string // the beginning of the answer, for the log
}

func (e *HTTPError) Error() string {
	text := fmt.Sprintf("%s %d on %s", e.Kind, e.Status, e.Path)
	if e.Said != "" {
		text += ": " + e.Said
	}
	return text
}

var (
	// ErrOtherServer is an answer that leads to another server.
	ErrOtherServer = errors.New("the answer leads to another server")
	// ErrNoAnswer is an answer that is not that of a git host: a web page, for example.
	ErrNoAnswer = errors.New("this is not the answer of a git host")
)

// NewClient makes the client for the requests to a git host. They carry a token, so
// it follows no answer that leads to another server.
func NewClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second, Transport: plainWay, CheckRedirect: func(next *http.Request, before []*http.Request) error {
		from, to := before[0].URL, next.URL
		same := from.Scheme == to.Scheme && from.Host == to.Host || from.Scheme == "http" && to.Scheme == "https" && from.Hostname() == to.Hostname()
		if !same || len(before) >= 10 {
			return ErrOtherServer
		}
		return nil
	}}
}

// Home is the address of a git host without the repository that an account of an
// earlier version may have there. A GitLab or a Gitea can live in a folder of its server.
func Home(kind Kind, address string) string {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	if kind == KindGitHub || kind == KindBitbucket || host == "gitlab.com" {
		return u.Scheme + "://" + host
	}
	return u.Scheme + "://" + strings.ToLower(u.Host) + strings.TrimRight(u.EscapedPath(), "/")
}

// cloneAt is the address of a repository at the server of an account. home is the address
// of that server, named is what the server says. A Gitea or a GitLab that has two
// addresses names the one in its settings, and a login is only for the other one, which
// the person typed.
func cloneAt(home, named, fullName string) string {
	at, err := url.Parse(home)
	said, err2 := url.Parse(named)
	if err != nil || err2 != nil || named == "" || fullName == "" || strings.EqualFold(at.Scheme+"://"+at.Host, said.Scheme+"://"+said.Host) {
		return named
	}
	return strings.TrimRight(home, "/") + "/" + fullName + ".git"
}

// API is where the host of an account answers. A token goes nowhere else. It is
// empty where there is no such host.
func API(kind Kind, address string) string {
	home := Home(kind, address)
	switch {
	case home == "":
	case kind == KindGitHub && strings.HasSuffix(home, "://github.com"):
		return "https://api.github.com"
	case kind == KindGitHub && strings.HasSuffix(home, ".ghe.com"): // GitHub runs it for one company
		return strings.Replace(home, "://", "://api.", 1)
	case kind == KindGitHub:
		return home + "/api/v3"
	case kind == KindGitLab:
		return home + "/api/v4"
	case kind == KindGitea:
		return home + "/api/v1"
	case kind == KindBitbucket && strings.HasSuffix(home, "://bitbucket.org"):
		return "https://api.bitbucket.org/2.0"
	}
	return ""
}

// For is the provider that lists the repositories of one account at its own host.
func For(kind Kind, address string) (DiscoveryProvider, error) {
	api := API(kind, address)
	switch {
	case api == "":
	case kind == KindGitHub:
		return &GitHubProvider{BaseURL: api, Client: NewClient()}, nil
	case kind == KindGitLab:
		return &GitLabProvider{BaseURL: Home(kind, address), Client: NewClient()}, nil
	case kind == KindGitea:
		return &GiteaProvider{BaseURL: Home(kind, address), Client: NewClient()}, nil
	case kind == KindBitbucket:
		return &BitbucketProvider{BaseURL: api, Client: NewClient()}, nil
	}
	return nil, fmt.Errorf("%w: %s at %s", ErrUnknownProvider, kind, address)
}

// Ask sends a request to the host of an account, in the name of the account when
// there is a token, and reads the answer into out.
func Ask(ctx context.Context, kind Kind, method, address, token string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	switch {
	case token == "":
	case (kind == KindBitbucket || kind == KindGitea) && strings.Contains(token, ":"): // a name and a password
		req.Header.Set("Authorization", "Basic "+basicAuthEncode(token))
	case kind == KindGitea:
		req.Header.Set("Authorization", "token "+token)
	default:
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", "application/json")
	if kind == KindGitHub {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	was := before(kind, req, token)
	resp, err := NewClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	was.or(resp)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		said, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		text := strings.TrimSpace(string(said))
		if token != "" {
			text = strings.ReplaceAll(text, token, "…")
		}
		return &HTTPError{kind, resp.StatusCode, req.URL.Path, text}
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out); err != nil {
		return fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	return nil
}
