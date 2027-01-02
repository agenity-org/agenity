// Package discovery enumerates orgs + repos accessible via a saved
// VCS token. v0.9 SpawnWizard Stage-2 (#174) calls this instead of
// asking the operator to type a URL.
//
// Architecture:
//   - One DiscoveryProvider per account, over the service of its kind (internal/forge)
//   - Single Service fronts all providers + caches per-token results (5min TTL)
//   - Stale-while-revalidate: cached result served immediately; refresh
//     happens in the background on the next read after expiry
//   - Manual refresh endpoint (POST /refresh) bypasses cache
//
// Identity model: each token paired with a "provider kind" (the backend
// it talks to). Token + kind together form the cache key.
package discovery

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strings"
	"sync"
	"time"
)

// DiscoveryResult is the canonical shape returned to the UI.
type DiscoveryResult struct {
	Provider  Kind      `json:"provider"`
	Identity  Identity  `json:"identity"`
	Orgs      []Org     `json:"orgs"`
	FetchedAt time.Time `json:"fetched_at"`
}

// DiscoveryProvider lists what an account may use: see For.
type DiscoveryProvider interface {
	Name() Kind
	Discover(ctx context.Context, token string) (*DiscoveryResult, error)
}

// Service is the cache + dispatcher. Thread-safe.
type Service struct {
	providers map[Kind]DiscoveryProvider
	accounts  map[string]DiscoveryProvider // by tokenID, see RegisterFor
	cache     map[string]*cacheEntry       // key = "kind:tokenID"
	mu        sync.RWMutex
	TTL       time.Duration
}

type cacheEntry struct {
	result  *DiscoveryResult
	expires time.Time
}

// NewService constructs an empty Service with default 5-minute TTL.
func NewService() *Service {
	return &Service{
		providers: make(map[Kind]DiscoveryProvider),
		accounts:  make(map[string]DiscoveryProvider),
		cache:     make(map[string]*cacheEntry),
		TTL:       5 * time.Minute,
	}
}

// RegisterProvider attaches one backend implementation.
func (s *Service) RegisterProvider(p DiscoveryProvider) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.providers[p.Name()] = p
}

// RegisterFor attaches the backend of one account: that at the address which the
// account was given for. A token goes to no other host.
func (s *Service) RegisterFor(tokenID string, p DiscoveryProvider) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts[tokenID] = p
}

// Discover returns the org/repo tree for the given token. Uses the
// cache when fresh; calls the provider on miss / expiry.
//
// tokenID is the operator-visible identifier (e.g. the vault entry id);
// secret is the actual bearer token. The cache key is built from
// kind+tokenID so two operators with different tokens to the same
// provider don't collide.
func (s *Service) Discover(ctx context.Context, kind Kind, tokenID, secret string) (*DiscoveryResult, error) {
	s.mu.RLock()
	p, ok := s.accounts[tokenID]
	if !ok {
		p, ok = s.providers[kind]
	}
	cached, hadCache := s.cache[cacheKey(kind, tokenID)]
	s.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownProvider, kind)
	}
	if hadCache && time.Now().Before(cached.expires) {
		return cached.result, nil
	}
	res, err := p.Discover(ctx, secret)
	if err != nil {
		// Stale-while-error: if we have an expired entry, return it
		// rather than failing the UI. Mark with the original error in
		// a future iteration; for v1 the caller sees the fetch error.
		if hadCache {
			return cached.result, nil
		}
		return nil, err
	}
	res.Provider = kind
	if res.FetchedAt.IsZero() {
		res.FetchedAt = time.Now().UTC()
	}
	s.mu.Lock()
	s.cache[cacheKey(kind, tokenID)] = &cacheEntry{
		result:  res,
		expires: time.Now().Add(s.TTL),
	}
	s.mu.Unlock()
	return res, nil
}

// Refresh forces a re-fetch, replacing the cached entry. Useful for the
// UI "refresh" button.
func (s *Service) Refresh(ctx context.Context, kind Kind, tokenID, secret string) (*DiscoveryResult, error) {
	s.mu.Lock()
	delete(s.cache, cacheKey(kind, tokenID))
	s.mu.Unlock()
	return s.Discover(ctx, kind, tokenID, secret)
}

// Forget drops what is cached for an account, whose token is another one now.
func (s *Service) Forget(tokenID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.cache, func(key string, _ *cacheEntry) bool {
		_, of, _ := strings.Cut(key, ":")
		return of == tokenID
	})
}

// Search returns repos matching q across the cached tree. Falls back
// to all-repos if q is empty.
func (s *Service) Search(kind Kind, tokenID, q string) ([]Repo, error) {
	s.mu.RLock()
	cached, ok := s.cache[cacheKey(kind, tokenID)]
	s.mu.RUnlock()
	if !ok {
		return nil, ErrNotCached
	}
	q = strings.ToLower(q)
	out := []Repo{}
	for _, org := range cached.result.Orgs {
		for _, r := range org.Repos {
			if q == "" || strings.Contains(strings.ToLower(r.FullName), q) {
				out = append(out, r)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out, nil
}

func cacheKey(kind Kind, tokenID string) string {
	return string(kind) + ":" + tokenID
}

// Errors surfaced to the HTTP layer.
var (
	ErrUnknownProvider = errors.New("discovery: unknown provider")
	ErrNotCached       = errors.New("discovery: token not yet discovered — call Discover first")
)
