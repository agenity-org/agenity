// Package runtimehttp — Discovery Layer HTTP endpoints (#174).
//
// Endpoints:
//
//	GET   /api/v1/discovery/{token-id}          cached tree (auto-fetch on miss)
//	POST  /api/v1/discovery/{token-id}/refresh  force re-fetch
//	GET   /api/v1/discovery/{token-id}/repos    ?q= server-side repo search
//
// The {token-id} corresponds to a saved git-provider record in chepherd
// state. We look the secret up out of LoadGitProviders (which decrypts
// the TokenCipher) so secrets never cross the API boundary again.
package runtimehttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/runtime"
)

// discoveryRouter dispatches /api/v1/discovery/{token-id}/* paths.
//
// Per #195 contract: {token-id} is the opaque vault entry ID of the
// saved git provider record (URL-safe by construction — UUID or short
// slug like "embedded"). UI MUST resolve to a vault UUID before
// calling; never pass a "provider:URL" composite (PR #185 regression).
//
// Empty token-id, ":" / "/" inside token-id, or unknown ID all return
// structured JSON 400/404 — never fall through to the global "unknown
// API path" 404.
func (s *Server) discoveryRouter(w http.ResponseWriter, r *http.Request) {
	if s.discovery == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "discovery service not initialised"})
		return
	}
	// Two URL forms supported (see DiscoveryTree.svelte):
	//
	//   PATH FORM (opaque UUID, the #195 contract):
	//     GET   /api/v1/discovery/{token-id}
	//     POST  /api/v1/discovery/{token-id}/refresh
	//     GET   /api/v1/discovery/{token-id}/repos?q=
	//
	//   QUERY FORM (composite IDs containing ':' or '/'):
	//     GET   /api/v1/discovery/?token-id=<composite>
	//     POST  /api/v1/discovery/refresh?token-id=<composite>
	//     GET   /api/v1/discovery/repos?token-id=<composite>&q=
	//
	// The query form exists because Go's http.ServeMux issues a 301
	// redirect that collapses "//" → "/" on any path containing
	// double-slashes — which mangles composite IDs like
	// "forge:https://forge.example/<org>/<repo>" before any handler can
	// run. Query parameters survive the mux's path-cleaner untouched.
	//
	// We resolve in priority order: query param ?token-id= wins if
	// present (it's the explicit composite-ID form); otherwise we
	// fall back to the path segment.
	pathTail := strings.TrimPrefix(r.URL.Path, "/api/v1/discovery/")
	action := ""
	switch {
	case pathTail == "refresh" || strings.HasSuffix(pathTail, "/refresh"):
		action = "refresh"
		pathTail = strings.TrimSuffix(pathTail, "/refresh")
		pathTail = strings.TrimPrefix(pathTail, "refresh")
	case pathTail == "repos" || strings.HasSuffix(pathTail, "/repos"):
		action = "repos"
		pathTail = strings.TrimSuffix(pathTail, "/repos")
		pathTail = strings.TrimPrefix(pathTail, "repos")
	}

	tokenID := r.URL.Query().Get("token-id")
	if tokenID == "" {
		// Path-segment form (opaque UUID). EscapedPath preserves any
		// percent-encoding the mux didn't redirect-clean away.
		rawPathTail := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v1/discovery/")
		switch action {
		case "refresh":
			rawPathTail = strings.TrimSuffix(rawPathTail, "/refresh")
		case "repos":
			rawPathTail = strings.TrimSuffix(rawPathTail, "/repos")
		}
		tokenID, _ = url.QueryUnescape(rawPathTail)
	}
	_ = pathTail // path tail kept only for action discrimination above

	// #195 — empty token-id must return 400 with structured JSON.
	if tokenID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "token-id required",
			"hint":  "pass the saved-provider's ID as the path segment",
		})
		return
	}

	// Operator walk 2026-05-28: the strict "no ':' or '/'" rejection
	// from #195 was overzealous — the existing git-providers list
	// stores IDs in composite form ("forge:https://forge.example/<org>/<repo>")
	// because the v0.8 path predates the vault-UUID design. The
	// resolveProviderToken lookup below is the authoritative check; if
	// the composite ID matches a registered provider, the call succeeds.
	// We only refuse IDs that look like attempted directory traversal
	// or are otherwise invalid AFTER the lookup fails (404).

	kind, secret, err := s.resolveProviderToken(r.Context(), tokenID)
	if refusal := (*runtime.GitRefusal)(nil); errors.As(err, &refusal) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": refusal.Words})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error":  "token not found",
			"detail": err.Error(),
		})
		return
	}
	if secret == "" && tokenID == string(runtime.GitProviderEmbedded) { // nobody has used it yet
		writeJSON(w, http.StatusOK, discovery.DiscoveryResult{Provider: kind, Orgs: []discovery.Org{}})
		return
	}
	if secret == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "saved provider has no token — re-paste it on the wizard",
		})
		return
	}

	refuse := func(err error) {
		status, words := gitHostWords(runtime.GitProviderKind(kind), tokenID, err)
		writeJSON(w, status, map[string]any{"error": words})
	}
	switch action {
	case "":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		res, err := s.discovery.Discover(context.Background(), kind, tokenID, secret)
		if err != nil {
			refuse(err)
			return
		}
		writeJSON(w, http.StatusOK, s.withoutOthers(r.Context(), tokenID, *res))
	case "refresh":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		res, err := s.discovery.Refresh(context.Background(), kind, tokenID, secret)
		if err != nil {
			refuse(err)
			return
		}
		writeJSON(w, http.StatusOK, s.withoutOthers(r.Context(), tokenID, *res))
	case "repos":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		q := r.URL.Query().Get("q")
		if _, err := s.discovery.Discover(context.Background(), kind, tokenID, secret); err != nil {
			refuse(err)
			return
		}
		repos, err := s.discovery.Search(kind, tokenID, q)
		if err != nil {
			refuse(err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"repos": s.repositoriesFor(r.Context(), tokenID, repos)})
	default:
		http.NotFound(w, r)
	}
}

// withoutOthers leaves out of what an account finds what is somebody else's. The answer itself is kept for everybody who asks.
func (s *Server) withoutOthers(ctx context.Context, account string, all discovery.DiscoveryResult) discovery.DiscoveryResult {
	all.Orgs = slices.Clone(all.Orgs)
	for i := range all.Orgs {
		all.Orgs[i].Repos = s.repositoriesFor(ctx, account, all.Orgs[i].Repos)
	}
	return all
}

// repositoriesFor are the repositories that whoever asks may hear of: all at an account of their own. The built-in Git server and
// an account of the installation are for everybody, so there it is not told what other people have in work.
func (s *Server) repositoriesFor(ctx context.Context, account string, all []discovery.Repo) []discovery.Repo {
	builtIn := account == string(runtime.GitProviderEmbedded)
	if !builtIn && !(&runtime.GitProvider{ID: account}).OfInstallation() || s.alone() {
		return all
	}
	return slices.DeleteFunc(slices.Clone(all), func(one discovery.Repo) bool {
		if _, known := s.rightAt(ctx, one.CloneURL); !known && !builtIn {
			return false
		}
		return !s.seesRepository(ctx, one.CloneURL)
	})
}

// resolveProviderToken pulls (kind, secret) for the given saved
// git-provider record. LoadGitProviders decrypts TokenCipher on load.
func (s *Server) resolveProviderToken(ctx context.Context, tokenID string) (discovery.Kind, string, error) {
	if s.rt == nil {
		return "", "", errors.New("runtime not initialised")
	}
	if tokenID == string(runtime.GitProviderEmbedded) && reachesBuiltInGitFn(s.rt) {
		address, login := s.rt.BuiltInGitAccount()
		if address != "" {
			// At its first start its account is there some seconds before it answers.
			if _, err := ensureBuiltInGitFn(s.rt.StateDir(), ""); err != nil {
				return "", "", &runtime.GitRefusal{Words: err.Error()}
			}
			host, err := discovery.For(runtime.BuiltInKind(s.rt.StateDir()), address)
			if err != nil {
				return "", "", err
			}
			s.discovery.RegisterFor(tokenID, host)
		}
		return runtime.BuiltInKind(s.rt.StateDir()), login, nil
	}
	provs, err := s.rt.GitAccountsOf(s.who(ctx))
	if err != nil {
		return "", "", err
	}
	for _, p := range provs {
		if p.ID != tokenID {
			continue
		}
		k := mapGitProviderKind(s.rt.StateDir(), p.Kind)
		if k == "" {
			return "", "", fmt.Errorf("provider kind %q has no discovery backend", p.Kind)
		}
		if p.Short != nil {
			s.discovery.RegisterFor(tokenID, appRepositories{s.rt.StateDir(), p.ID, k})
			return k, "none is needed", nil
		}
		if err := p.Fresh(s.rt.StateDir()); err != nil {
			return "", "", err
		}
		// The token goes to the host of the account. The repositories of the machine
		// have neither.
		if p.Token != "" {
			host, err := discovery.For(k, p.RepoURL)
			if err != nil {
				return "", "", err
			}
			s.discovery.RegisterFor(tokenID, host)
		}
		return k, p.APIToken(), nil
	}
	return "", "", fmt.Errorf("token-id %q not found", tokenID)
}

// mapGitProviderKind translates the existing git-provider kind names
// to discovery.Kind values.
func mapGitProviderKind(stateDir string, k runtime.GitProviderKind) discovery.Kind {
	if k == runtime.GitProviderEmbedded {
		return runtime.BuiltInKind(stateDir)
	}
	if _, there := forge.Of(k); there {
		return k
	}
	return ""
}
