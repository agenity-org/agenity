package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/register"
)

// ErrNoKey is why an agent does not start: nobody stored a key for the models it is to use.
var ErrNoKey = errors.New("no key is stored")

// ErrNoModel is why an agent does not start: what was chosen names no source of models.
var ErrNoModel = errors.New("there is no model")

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

// ofInstallation is the ID of the key that the installation brings for a kind of account, or
// of the Git account of one of its Git servers.
func ofInstallation(kind string) string { return "installation:" + kind }

// KeyOfInstallation reads the key_file of the source for a kind of account, for where it is about to go. The file can come
// later than the register, and get another key at any time.
func KeyOfInstallation(kind string, to connectors.To) string {
	if !connectors.Here.Goes(kind, nil, to) {
		return ""
	}
	for _, p := range register.Current().Providers {
		if p.Account != kind || p.KeyFile == "" {
			continue
		}
		b, err := os.ReadFile(p.KeyFile)
		if key := strings.TrimSpace(string(b)); key != "" {
			return key
		}
		fmt.Fprintf(os.Stderr, "[agenity-register] %s: no key in %s (%v)\n", p.ID, p.KeyFile, err)
	}
	return ""
}

// keyInVariable is the key for a source among the daemon's own variables, "" when an agent would not get it either.
// Those are of the installation, so a source that somebody has added gets none.
func (r *Runtime) keyInVariable(s modelSource) string {
	if s.provider.OfPerson || !inherits(s.env, nil, !r.sharedHome()) {
		return ""
	}
	return strings.TrimSpace(os.Getenv(s.env))
}

// KeyOf is the key that is stored for a kind of account and was given for there, "" when there is none. It is for what the
// installation has once for everybody: a voice, and a place where computers are rented. So it is none of somebody whom nobody here has let in
// (any more).
func (r *Runtime) KeyOf(kind string, to connectors.To) string {
	var ids []string
	if r.vault != nil {
		book := r.rights.Load()
		for _, c := range r.vault.ListByProvider(kind) {
			if owner, _ := r.ownerOf(c.ID); book == nil || !book.StartsNothing(owner) {
				ids = append(ids, c.ID)
			}
		}
	}
	return r.newestOf(kind, ids, to)
}

// newestOf is the key of the newest of these accounts that goes there, else the one of the installation.
func (r *Runtime) newestOf(kind string, ids []string, to connectors.To) string {
	for _, id := range slices.Backward(ids) {
		if key := r.keyOf(kind, id, to); key != "" {
			return key
		}
	}
	return KeyOfInstallation(kind, to)
}

// keyOf is the key of one account, "" when it was not given for there.
func (r *Runtime) keyOf(kind, id string, to connectors.To) string {
	if r.vault == nil || id == ofInstallation(kind) {
		return KeyOfInstallation(kind, to)
	}
	key, _ := r.vault.GetValue(id, to)
	return strings.TrimSpace(key)
}

// keysFor are the stored keys on which work may run: those of the person who ordered it, the newest last.
func (r *Runtime) keysFor(kind string, by Order) (ids []string) {
	if r.vault == nil {
		return nil
	}
	for _, c := range r.vault.ListByProvider(kind) {
		if r.MayRunOn(c.ID, by) {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// keyFor is the key of an agent for a kind of account: the picked one when it is of that kind and its
// work may run on it, else the newest of those that are for this work, else the one of the installation.
func (r *Runtime) keyFor(kind, picked string, by Order, to connectors.To) string {
	if picked == ofInstallation(kind) {
		return KeyOfInstallation(kind, to)
	}
	all := r.keysFor(kind, by)
	if slices.Contains(all, picked) {
		all = append(all, picked)
	}
	return r.newestOf(kind, all, to)
}

// modelKeys are the variables with the keys of an agent. One whose model is chosen gets the
// key for that model and no other.
func (r *Runtime) modelKeys(p register.Program, spec SpawnSpec) ([]string, error) {
	s, ok := sourceOf(p, r.modelOf(p, spec))
	switch {
	case ok:
	case !p.AnySource:
		return r.agentAuthEnv(spec), nil
	case spec.runsOn != "" && spec.startedBy != "":
		return nil, fmt.Errorf("%w %q for %s here. agenity.choices names those that there are: source/model, for example deepseek/deepseek-flash", ErrNoModel, spec.runsOn, p.Name)
	default: // a person started it, and it has a sign-in of its own or none. It gets no stored key: nobody would count what it does with it
		return nil, nil
	}
	if key := r.keyFor(s.provider.Account, spec.ClaudeTokenID, spec.order(), s.to()); key != "" && !p.AnySource {
		return []string{s.env + "=" + key}, nil
	}
	if r.gated(p, s, spec) {
		return nil, nil // it shows its own credential, see model_gate.go
	}
	if slices.ContainsFunc(spec.Env, func(kv string) bool { return strings.HasPrefix(kv, s.env+"=") }) || r.keyInVariable(s) != "" {
		return nil, nil // it comes with the start, or from the daemon's own variables
	}
	return nil, r.noKey(spec.order(), fmt.Errorf("%w for %s, whose model %s was chosen", ErrNoKey, s.provider.Name, s.shownModel()))
}

// noKey says who has to add one.
func (r *Runtime) noKey(by Order, err error) error {
	if who := r.NameOfPerson(by.Person); who != "" {
		if r.mayOrder(by) && !r.onTheirs(by) {
			return fmt.Errorf("%w. Everybody who orders work in this project can have ordered this, so it gets no key of a single person. One of them takes it over, and it goes on with theirs", err)
		}
		return fmt.Errorf("%w. %s ordered this work, so it needs a key of theirs. %s adds one under Accounts, or somebody else who orders work here takes it over", err, who, who)
	}
	return fmt.Errorf("%w. Add one under Accounts", err)
}

// withoutOtherKeys takes the keys of the sources of models out of env, also those that are
// stored under a name of their own: whoever starts an agent gives it all that is stored. Only
// the key of its own source stays, when it has to have that itself.
func (r *Runtime) withoutOtherKeys(s modelSource, env []string, gated bool) []string {
	names, kinds := map[string]bool{}, map[string]bool{}
	for _, p := range register.Current().Providers {
		if _, own := p.Offers[register.Own]; own {
			continue
		}
		names[p.Env], kinds[p.Account] = true, true
	}
	isKey := func(value string) bool {
		for kind := range kinds {
			if r.vault.IsOneOf(kind, value) {
				return true
			}
		}
		return false
	}
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		name, value, _ := strings.Cut(kv, "=")
		if name == s.env {
			return gated
		}
		value = strings.TrimSpace(value)
		return names[name] || value != "" && r.vault != nil && isKey(value)
	})
}

// modelOf is the choice of a model that counts for an agent: its own, else for a program that
// takes it from a variable what is in that variable, else the model of a source whose key the
// daemon has.
func (r *Runtime) modelOf(p register.Program, spec SpawnSpec) string {
	if spec.runsOn != "" {
		return spec.runsOn
	}
	if p.Model.Env == "" {
		return strings.TrimSpace(spec.StatSheet.ModelTier)
	}
	return opencodeModelFromEnv(spec, !r.sharedHome())
}

// firstModel is the model of an agent for which nobody chose one, when its program takes any
// source: the first one of the register with a key for this work. "" when there is none.
func (r *Runtime) firstModel(p register.Program, by Order) string {
	if !p.AnySource {
		return ""
	}
	for _, s := range register.Current().Providers {
		if via := register.Fits(p, s); via != "" && via != register.Own && len(s.Models) > 0 && r.keyFor(s.Account, "", by, modelSource{provider: s, via: via}.to()) != "" {
			return s.ID + "/" + s.Models[0].ID
		}
	}
	return ""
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

// to is where a key for this source goes: to its address, or into the hands of a program that knows the address itself.
func (s modelSource) to() connectors.To {
	if s.provider.Offers[s.via] == "" {
		return connectors.InHand()
	}
	_, address := s.kit()
	return connectors.At(address)
}

// shownModel is the name that a person sees for the model.
func (s modelSource) shownModel() string { return cmp.Or(s.model.Name, register.NameOf(s.model.ID)) }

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
