// Package agentcatalog says which command an agent of a type is. The types are the programs of
// internal/register. A file of the older form (/etc/openova/sandbox-agents.json, or the one
// that CHEPHERD_AGENTS_PATH names) still adds types and replaces them.
package agentcatalog

import (
	"encoding/json"
	"errors"
	"os"
	"sort"
	"sync"

	"github.com/agenity-org/agenity/internal/register"
)

// ErrUnknownAgent is returned by Lookup when the slug is not present
// in either the builtin table or the override file.
var ErrUnknownAgent = errors.New("agentcatalog: unknown agent slug")

// defaultOverridePath is where the optional JSON override is read
// from. Operators can re-point it via CHEPHERD_AGENTS_PATH.
const defaultOverridePath = "/etc/openova/sandbox-agents.json"

// Agent is one row in the catalogue — the canonical record of how to
// spawn a particular agent slug.
type Agent struct {
	// Slug is the wire-level identifier. Must match the FE catalogue.
	Slug string `json:"slug"`
	// Binary is the absolute path inside the pty-server / agent-bundle
	// image. The B1 agent-bundle image installs the canonical binaries
	// under /usr/local/bin/<slug>.
	Binary string `json:"binary"`
	// DefaultArgs is appended verbatim after Binary; ExtraArgs from the
	// caller are appended after these.
	DefaultArgs []string `json:"defaultArgs,omitempty"`
	// DefaultCwd is the child's working directory. "" = inherit
	// pty-server's CWD (typically /workspace per the StatefulSet).
	DefaultCwd string `json:"defaultCwd,omitempty"`
	// RequiredEnv lists environment variables whose ABSENCE returns a
	// clean 400 at create() time — a fail-fast guard against the
	// black-screen pattern when the controller hasn't wired the agent's
	// required gateway / API-key env yet.
	RequiredEnv []string `json:"requiredEnv,omitempty"`
	// Notes is free-form; surfaced in /healthz/agents (future) and
	// useful for code-reviewers.
	Notes string `json:"notes,omitempty"`
	// SubmitSequence is the byte sequence written to the PTY after a
	// message body to submit it (e.g. claude-code et al. interpret
	// CR (0x0d) as submit). Empty defaults to []byte{0x0d}. Flavor-
	// specific override lets multi-line / Ctrl+Enter modes plumb a
	// different sequence (per architect 2026-05-29 scope-lock).
	// Refs #208.
	SubmitSequence []byte `json:"submitSequence,omitempty"`
}

// EffectiveSubmitSequence returns the flavor's SubmitSequence, or the
// canonical CR default when empty. Callers use this rather than
// referencing SubmitSequence directly so the default stays centralized.
func (a Agent) EffectiveSubmitSequence() []byte {
	if len(a.SubmitSequence) == 0 {
		return []byte{0x0d}
	}
	return a.SubmitSequence
}

var (
	tableMu       sync.Mutex
	overrides     []Agent
	overrideRead  bool
	overridesFrom string // the file they are from
	// overridePathOverride lets tests point at a temp file without
	// touching the real /etc/openova path. Empty = use env var or
	// default.
	overridePathOverride string
)

// setOverridePath is a test seam. Production callers leave this empty.
func setOverridePath(path string) {
	tableMu.Lock()
	defer tableMu.Unlock()
	overridePathOverride = path
	overrideRead = false
}

// reset is a test seam — drops the cache so the next Lookup re-reads.
func reset() {
	tableMu.Lock()
	defer tableMu.Unlock()
	overrideRead = false
}

// overridePath returns the effective override file path: explicit test
// override > CHEPHERD_AGENTS_PATH env > defaultOverridePath.
func overridePath() string {
	if overridePathOverride != "" {
		return overridePathOverride
	}
	if p := os.Getenv("CHEPHERD_AGENTS_PATH"); p != "" {
		return p
	}
	return defaultOverridePath
}

// load is the table of now: what the register says, and above it the file of the older form.
func load() map[string]Agent {
	programs := register.Current().Programs
	out := make(map[string]Agent, len(programs)+2)
	for _, p := range programs {
		out[p.ID] = Agent{Slug: p.ID, Binary: p.Command.Binary, DefaultArgs: p.Command.Args, DefaultCwd: "/workspace", RequiredEnv: p.Needs, Notes: p.About}
	}
	tableMu.Lock()
	defer tableMu.Unlock()
	if from := overridePath(); !overrideRead || from != overridesFrom {
		overrides, _ = loadOverride(from)
		overrideRead, overridesFrom = true, from
	}
	for _, a := range overrides {
		if a.Slug != "" && a.Binary != "" {
			out[a.Slug] = a
		}
	}
	return out
}

// loadOverride attempts to read + parse the override file. Returns
// (nil, false) on any error or missing file — those cases simply fall
// back to the builtin table.
func loadOverride(path string) ([]Agent, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var rows []Agent
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, false
	}
	return rows, true
}

// Lookup returns the catalogue entry for slug, or ErrUnknownAgent.
func Lookup(slug string) (Agent, error) {
	table := load()
	if a, ok := table[slug]; ok {
		return a, nil
	}
	return Agent{}, ErrUnknownAgent
}

// AllSlugs returns the catalogue keyset, sorted lexicographically.
// Surfaced in the invalid-agent 400 detail string so operators know
// what they should have asked for.
func AllSlugs() []string {
	table := load()
	out := make([]string, 0, len(table))
	for slug := range table {
		out = append(out, slug)
	}
	sort.Strings(out)
	return out
}

// Resolve builds the exec argv + final env slice for spawning the
// agent. The returned argv is [Binary, DefaultArgs..., extraArgs...].
// The returned env is os.Environ() with the entries from envOverride
// applied on top (later wins on key collision).
//
// session.New owns the actual exec.Command call; Resolve is just the
// data-shaping step.
func (a Agent) Resolve(extraArgs []string, envOverride map[string]string) ([]string, []string) {
	argv := make([]string, 0, 1+len(a.DefaultArgs)+len(extraArgs))
	// Resolve the binary path. The Builtin table uses /usr/local/bin/<cli>
	// per openova's StatefulSet convention; chepherd's local installs may
	// have the agent in /usr/bin or ~/.local/bin instead. Fall back to
	// exec.LookPath using the binary's basename when the configured path
	// doesn't exist — keeps openova's Sandbox compat AND lets chepherd
	// work on any laptop without env-var-tuning.
	bin := a.Binary
	if _, err := os.Stat(bin); err != nil {
		base := bin
		if idx := lastSlash(bin); idx >= 0 {
			base = bin[idx+1:]
		}
		if found, err := execLookPath(base); err == nil {
			bin = found
		}
	}
	argv = append(argv, bin)
	argv = append(argv, a.DefaultArgs...)
	argv = append(argv, extraArgs...)

	base := os.Environ()
	if len(envOverride) == 0 {
		return argv, base
	}
	// Apply override on top: keys present in envOverride replace
	// matching keys in base; new keys are appended in sorted order so
	// the result is deterministic for tests.
	idx := make(map[string]int, len(base))
	for i, kv := range base {
		eq := indexByte(kv, '=')
		if eq <= 0 {
			continue
		}
		idx[kv[:eq]] = i
	}
	overrideKeys := make([]string, 0, len(envOverride))
	for k := range envOverride {
		overrideKeys = append(overrideKeys, k)
	}
	sort.Strings(overrideKeys)
	out := make([]string, len(base), len(base)+len(envOverride))
	copy(out, base)
	for _, k := range overrideKeys {
		v := envOverride[k]
		if i, ok := idx[k]; ok {
			out[i] = k + "=" + v
		} else {
			out = append(out, k+"="+v)
		}
	}
	return argv, out
}

// lastSlash returns the index of the last '/' in s, or -1.
func lastSlash(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '/' {
			return i
		}
	}
	return -1
}

// execLookPath wraps exec.LookPath via a var so tests can stub.
var execLookPath = func(name string) (string, error) {
	return execLookPathReal(name)
}

// indexByte is a tiny stdlib-free helper to avoid pulling strings just
// for the equals split.
func indexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}
