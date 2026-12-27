package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/register"
)

// ErrNoKey is why an agent does not start: nobody stored a key for the models it is to use.
var ErrNoKey = errors.New("no key is stored")

// modelSource is where the models of one agent come from: a provider of the register, one of
// its models, and the variable that has its key.
type modelSource struct {
	provider register.Provider
	model    register.Model
	via      string // the interface, see register.Fits
	env      string
}

// sourceOf reads the choice "provider/model" for a program. ok is false when it names no
// provider of the register that the program can use with a key: then the program has to know
// what the choice means.
func sourceOf(p register.Program, choice string) (s modelSource, ok bool) {
	id, model, _ := strings.Cut(strings.TrimSpace(choice), "/")
	s.provider, ok = register.Current().Provider(id)
	if !ok || model == "" {
		return s, false
	}
	if s.via = register.Fits(p, s.provider); s.via == "" || s.via == register.Own {
		return s, false
	}
	s.model = register.Model{ID: model}
	if i := slices.IndexFunc(s.provider.Models, func(m register.Model) bool { return m.ID == model }); i >= 0 {
		s.model = s.provider.Models[i]
	}
	s.env = cmp.Or(s.provider.Env, "AGENITY_MODEL_KEY")
	return s, true
}

// lowLimit says that the model takes so few tokens in a minute that the usual instructions
// and tools of a coding program would use them up. Its agents get short instructions and
// only the tools to talk with others.
func (s modelSource) lowLimit() bool {
	n := s.model.Limits.TokensPerMinute
	return n > 0 && n < 100_000
}

// keyFor is the stored key of an agent for a kind of account: the picked one when it is of
// that kind, else the newest.
func (r *Runtime) keyFor(kind, picked string) string {
	if r.vault == nil {
		return ""
	}
	all := r.vault.ListByProvider(kind) // the newest is last
	i := slices.IndexFunc(all, func(c VaultCredMeta) bool { return c.ID == picked })
	if i < 0 {
		i = len(all) - 1
	}
	if i < 0 {
		return ""
	}
	key, _ := r.vault.GetValue(all[i].ID)
	return strings.TrimSpace(key)
}

// modelKeys are the variables with the keys of an agent. One whose model is chosen gets the
// key for that model and no other.
func (r *Runtime) modelKeys(p register.Program, spec SpawnSpec) ([]string, error) {
	s, ok := sourceOf(p, r.modelOf(p, spec))
	if !ok {
		return r.agentAuthEnv(spec), nil
	}
	if key := r.keyFor(s.provider.Account, spec.ClaudeTokenID); key != "" && !p.AnySource {
		return []string{s.env + "=" + key}, nil
	}
	if r.gated(p, s, spec) {
		return nil, nil // it shows its own credential, see model_gate.go
	}
	if slices.ContainsFunc(spec.Env, func(kv string) bool { return strings.HasPrefix(kv, s.env+"=") }) || inherits(s.env, nil, !r.sharedHome()) && os.Getenv(s.env) != "" {
		return nil, nil // it comes with the start, or from the daemon's own variables
	}
	return nil, fmt.Errorf("%w for %s, whose model %s was chosen. Add one under Accounts", ErrNoKey, s.provider.Name, s.model.ID)
}

// withoutOtherKeys takes the keys of the other makers out of env: whoever starts an agent
// gives it all that is stored.
func (s modelSource) withoutOtherKeys(env []string, gated bool) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return (gated || name != s.env) && slices.ContainsFunc(register.Current().Providers, func(p register.Provider) bool {
			_, own := p.Offers[register.Own]
			return !own && p.Env == name || name == s.env
		})
	})
}

// modelOf is the choice of a model that counts for an agent: its own, else for a program that
// takes it from a variable what is in that variable, else the model of a source whose key the
// daemon has.
func (r *Runtime) modelOf(p register.Program, spec SpawnSpec) string {
	if p.Model.Env == "" {
		return strings.TrimSpace(spec.StatSheet.ModelTier)
	}
	return opencodeModelFromEnv(spec, !r.sharedHome())
}

// kit is the package with which OpenCode speaks to a source, and the address for it.
func (s modelSource) kit() (kit, address string) {
	kit, address = "@ai-sdk/openai-compatible", s.provider.Offers[s.via]
	switch s.via {
	case register.Anthropic:
		kit, address = "@ai-sdk/anthropic", strings.TrimRight(address, "/")+"/v1"
	case register.Gemini:
		kit, address = "@ai-sdk/google", strings.TrimRight(address, "/")+"/v1beta"
	}
	return kit, address
}

// shownModel is the name that a person sees for the model.
func (s modelSource) shownModel() string { return cmp.Or(s.model.Name, s.model.ID) }

// openCodeProvider is the entry of a source in the settings of OpenCode. gate is the address
// of the way through the daemon, "" for an agent that has the key itself.
func (s modelSource) openCodeProvider(gate string) map[string]any {
	kit, address := s.kit()
	key := s.env
	if gate != "" {
		address, key = gate+"/"+s.provider.ID, "CHEPHERD_TOKEN"
	}
	model := map[string]any{"name": s.shownModel()}
	if s.lowLimit() {
		// OpenCode asks for the longest answer that a model can give, and some makers count
		// that against the limit of the minute before a word is written.
		model["limit"] = map[string]any{"context": cmp.Or(s.model.Context, opencodeContextWindow), "output": opencodeMaxOutputTokens}
	} else if s.model.Context > 0 && s.model.Answer > 0 {
		model["limit"] = map[string]any{"context": s.model.Context, "output": s.model.Answer}
	}
	return map[string]any{s.provider.ID: map[string]any{
		"npm":     kit,
		"name":    s.provider.Name,
		"options": map[string]any{"baseURL": address, "apiKey": "{env:" + key + "}"},
		"models":  map[string]any{s.model.ID: model},
	}}
}
