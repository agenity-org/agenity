package connectors

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/fit"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/register"
)

// What a connector gives becomes an entry of the registers (internal/register), so the rest of Agenity finds a voice or
// a source of models where it always did and never asks who brought it.

// errUnset: a person has not filled in a field that an address needs.
var errUnset = errors.New("a field is not filled in yet")

// byAdapter are the kinds for which an adapter can speak. The others are called by a program that is not Agenity itself.
var byAdapter = []string{Voice, Place, Agents, Documents, Events, Code, Map, Scans, PDF, Keys, Meaning, MeaningModel, Relations, Safety, Kit, Browser}

// adapterHost ends the address of an adapter. No name ends like this on any network (RFC 2606), so a call that does not
// go through the adapter goes nowhere.
const adapterHost = ".adapter.invalid"

// AdapterAddress is the address under which the adapter of a connector is called for one of its services.
func AdapterAddress(id string, g Gift) string {
	return "http://" + id + adapterHost + "/" + g.Kind + "/" + g.ID
}

// toAdapter says whether an address leads to an adapter, and to that of which connector.
func toAdapter(address string) (id string, is bool) {
	u, err := url.Parse(address)
	if err != nil {
		return "", false
	}
	return strings.CutSuffix(u.Host, adapterHost)
}

// fill puts the values that a person has typed into an address.
func fill(address string, values map[string]string) (string, error) {
	var missing error
	is := inBraces.ReplaceAllStringFunc(address, func(in string) string {
		v := strings.TrimSpace(values[strings.Trim(in, "{}")])
		if v == "" {
			missing = errUnset
		}
		return v
	})
	return is, missing
}

// example is a value for each field, to check a file before anybody has filled in one.
func example(address string) map[string]string {
	all := map[string]string{}
	for _, in := range inBraces.FindAllStringSubmatch(address, -1) {
		all[in[1]] = "example"
		if strings.HasPrefix(address, in[0]) {
			all[in[1]] = "https://service.example.com"
		}
	}
	return all
}

func (c *Connector) ask(id string) Ask {
	if i := slices.IndexFunc(c.Asks, func(a Ask) bool { return a.ID == id }); i >= 0 {
		return c.Asks[i]
	}
	return Ask{}
}

// key is an account that has something to keep. One whose fields are all no secret is known from those, and nobody waits
// for its key.
func (c *Connector) key(id string) string {
	if !hasSecret(c.ask(id)) {
		return ""
	}
	return id
}

func (c *Connector) gift(kind, id string) (Gift, bool) {
	for _, g := range c.Gives {
		if g.Kind == kind && (g.ID == id || id == "") {
			return g, true
		}
	}
	return Gift{}, false
}

// addressOf is where Agenity calls what is given.
func (c *Connector) addressOf(g Gift, values map[string]string) (string, error) {
	if g.By == ByAdapter && g.Code == nil { // git itself goes to the address of a Git service, see git.go
		return AdapterAddress(c.ID, g), nil
	}
	return fill(g.Address, values)
}

// entry is one service as an entry of the registers. values nil only checks it.
func (c *Connector) entry(g Gift, values map[string]string) (e register.Entries, err error) {
	if values == nil {
		values = example(g.Address)
	}
	at, err := c.addressOf(g, values)
	if err != nil {
		return e, err
	}
	switch {
	case g.Models != nil:
		p := *g.Models
		p.ID, p.Name, p.About, p.Account = g.ID, g.Name, cmp.Or(g.About, c.About), g.Account
		p.Models = slices.Clone(p.Models) // the register writes names into its own
		if p.Account == "" {
			return e, errors.New("models need an account: asks is empty, or it names more than one")
		}
		switch {
		case g.Form == FormProgram:
			p.Offers = map[string]string{register.Own: ""}
		case at != "":
			p.Offers = map[string]string{g.Form: at}
			for form, address := range g.Models.Offers {
				p.Offers[form] = address
			}
		}
		p.GetKey = cmp.Or(p.GetKey, c.ask(g.Account).GetKey)
		p.Faults = c.brief().Faults
		e.Providers = append(e.Providers, p)
	case g.Code != nil:
		s := *g.Code
		s.ID, s.Name, s.Server, s.Address, s.Adapted = g.ID, g.Name, g.Form, at, g.By == ByAdapter
		e.Git = append(e.Git, s)
	case g.Voice != nil:
		v, err := c.voice(g, at, values)
		if err != nil {
			return e, err
		}
		e.Voices = append(e.Voices, v)
	case g.Kind == GitServer: // its repositories are at a Git service like all others, and who works there says internal/runtime
		if at != "" || g.Account != "" {
			return e, errors.New("a Git server that runs beside Agenity makes its address and its accounts itself")
		}
	case g.Place != nil && g.Form == FormImage && !places.IsCluster(c.ID):
		// It starts containers on the computer of Agenity. That is one place whichever engine does it, and the register has it already.
		if !reflect.DeepEqual(*g.Place, PlaceGift{}) || at != "" {
			return e, fmt.Errorf("the form %s is for what starts agents on the computer of Agenity, and has no more fields", FormImage)
		}
	case g.Place != nil:
		p := g.Place
		for _, one := range p.For {
			if one != ForAgents && one != ForPrograms {
				return e, fmt.Errorf("for: %q, want %s or %s", one, ForAgents, ForPrograms)
			}
		}
		place := register.Place{
			ID: g.ID, Name: g.Name, About: cmp.Or(g.About, c.About), Trust: p.trust(), Account: c.key(g.Account), Address: at, GetKey: cmp.Or(p.GetKey, c.ask(g.Account).GetKey),
			PerHour: p.PerHour, Ready: true, Image: p.Image, Internet: p.Internet, Levels: p.Levels,
		}
		if err := place.Check(); err != nil {
			return e, err
		}
		if p.takes(ForAgents) {
			e.Places = append(e.Places, place)
		}
	}
	return e, e.Check()
}

// What may run in a place.
const (
	ForAgents   = "agents"
	ForPrograms = "programs"
)

// trust is who owns the computers there. Who does not say it gets the least.
func (p *PlaceGift) trust() string { return cmp.Or(p.Trust, "stranger") }

// takes says whether agents or programs may run there. Nobody's agent runs on a stranger's computer unless the file says
// that it may (docs/adr/0008).
func (p *PlaceGift) takes(one string) bool {
	if len(p.For) == 0 {
		return one == ForPrograms || p.trust() != "stranger"
	}
	return slices.Contains(p.For, one)
}

func (c *Connector) voice(g Gift, at string, values map[string]string) (register.Voice, error) {
	is := g.Voice
	v := register.Voice{
		ID: g.ID, Name: g.Name, About: cmp.Or(g.About, c.About), Needs: is.Needs, Costs: is.Costs, Suggest: is.Suggest,
		Listens: is.Listens, Speaks: is.Speaks, Sound: is.Sound,
	}
	p := register.VoicePlace{Place: c.ID, About: cmp.Or(is.Hears, "What you say goes to "+c.Name+"."), Address: at, Account: c.key(g.Account)}
	if is.Runs != nil {
		place, ok := c.gift(Place, is.Runs.At)
		if !ok {
			return v, fmt.Errorf("runs: this connector gives no place %q", is.Runs.At)
		}
		p.Listens, p.Speaks, p.Account = is.Runs.Listens, is.Runs.Speaks, c.key(place.Account)
		if values == nil {
			values = example(place.Address)
		}
		var err error
		if p.Address, err = fill(place.Address, values); err != nil {
			return v, err
		}
		p.Address = cmp.Or(p.Address, AdapterAddress(c.ID, place))
		p.On = place.ID
	}
	if !is.called() && at != "" || is.Runs != nil && (is.Beside != nil || is.Page != nil) || is.Beside != nil && is.Page != nil {
		return v, errors.New("want one of these: an address, runs, beside or page")
	}
	switch {
	case is.Beside != nil:
		p = register.VoicePlace{Place: register.Here, About: cmp.Or(is.Hears, "Its program runs where Agenity runs."), Program: is.Beside}
		cluster := p
		cluster.Place = register.InCluster
		v.At = []register.VoicePlace{p, cluster}
		return v, nil
	case is.Page != nil:
		v.At = []register.VoicePlace{{Place: register.OnDevice, About: cmp.Or(is.Hears, "What you say stays in this browser."), By: c.ID, From: is.Page.From, Files: is.Page.Files}}
		return v, nil
	}
	if a := c.ask(p.Account); a.With == WithBrowser {
		p.Connect, p.Scope = a.Address, a.Scope
	} else {
		p.GetKey = a.GetKey
	}
	v.At = []register.VoicePlace{p}
	return v, nil
}

// knows adds what the file says of the models of its maker. The first who says something has the word: Agenity, then the
// installation. What a person has added speaks of what an agent gets from there alone.
func (it Item) knows(all *register.Entries) {
	var only []string // the sources for which it holds, none for all
	if it.Origin == Own {
		only = []string{}
		for _, g := range it.Gives {
			if g.Models != nil {
				only = append(only, g.ID)
			}
		}
	}
	for begin, words := range it.Knows.Names {
		for _, source := range only {
			all.Names[source+"/"+begin] = words
		}
		if _, is := all.Names[begin]; !is && only == nil {
			all.Names[begin] = words
		}
	}
	for _, e := range it.Knows.Fits {
		e.By = fit.ByUs
		if it.Origin != BuiltIn {
			e.By = fit.ByMaker
		}
		if e.Sources = only; only == nil || len(only) > 0 {
			all.Fits = append(all.Fits, e)
		}
	}
}

// brief is what the rest of Agenity says about a connector without knowing it.
func (c *Connector) brief() register.Brief {
	b := register.Brief{Name: c.Name}
	for _, f := range c.Faults {
		b.Faults = append(b.Faults, register.Fault(f))
	}
	b.TryVoice = slices.ContainsFunc(c.Gives, func(g Gift) bool { return g.Voice != nil && g.Voice.Try })
	return b
}
