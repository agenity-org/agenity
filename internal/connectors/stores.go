package connectors

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/meaning"
	"github.com/agenity-org/agenity/internal/stores"
)

// Who helps the memory of a project (docs/adr/0100): a store that finds what means nearly the same, the model that says what a text
// means, and a store that gets the relations. Each is one job.

// MeaningGift finds what means nearly the same.
type MeaningGift struct{}

// MeaningModelGift says what a text means.
type MeaningModelGift struct {
	Model string `yaml:"model"` // its name there. It may have {names} of fields that are no secret
}

// RelationsGift gets the relations.
type RelationsGift struct{}

func (m *MeaningModelGift) check(form string, fields map[string]bool) error {
	for _, in := range inBraces.FindAllStringSubmatch(m.Model, -1) {
		if !fields[in[1]] {
			return fmt.Errorf("model: {%s} is no field of asks, or a secret one", in[1])
		}
	}
	if (form == FormEmbeddings) != (m.Model != "") {
		return fmt.Errorf("model: the form %s needs the name of the model there, and no other form has one", FormEmbeddings)
	}
	return nil
}

// isGiven takes what the settings of the installation say, when they name all of an address (Field.Setting).
func (it *Item) isGiven() bool {
	values := map[string]string{}
	for _, a := range it.Asks {
		for _, f := range a.Fields {
			if v := f.set(); v != "" && !f.Secret {
				values[f.ID] = v
			}
		}
	}
	if len(values) == 0 || it.Origin == Own {
		return false
	}
	for _, g := range it.Gives {
		if _, err := fill(g.Address, values); err != nil {
			return false
		}
	}
	it.Values = values
	return true
}

// IsSet says whether its services can be called with what somebody typed into the fields that are no secret, and without one.
func (it Item) IsSet() bool {
	if len(it.Values) == 0 {
		return false
	}
	for _, a := range it.Asks {
		if a.With != WithFields || slices.ContainsFunc(a.Fields, func(f Field) bool { return !f.Optional && it.Values[f.ID] == "" }) {
			return false
		}
	}
	return !slices.ContainsFunc(it.Gives, func(g Gift) bool { _, err := fill(g.Address, it.Values); return err != nil })
}

// Shown are its values as anybody here may read them. In the settings of an installation an address can have a password in it, which
// then does not work (see toolAt), and is no less a password.
func (it Item) Shown() map[string]string {
	all := maps.Clone(it.Values)
	for id, v := range all {
		if at, err := url.Parse(v); err == nil && at.User != nil {
			all[id] = at.Redacted()
		} else if err != nil && strings.Contains(v, "@") {
			all[id] = "…" + v[strings.LastIndex(v, "@"):]
		}
	}
	return all
}

// set is what the installation says for a field. The settings are read under their older name, see internal/envalias.
func (f Field) set() string {
	if f.Setting == "" {
		return ""
	}
	return strings.TrimSpace(os.Getenv("CHEPHERD_" + strings.TrimPrefix(f.Setting, "AGENITY_")))
}

func (it Item) givenBy() error { return fmt.Errorf("the installation says where %s is", it.Name) }

// keyOf is the secret that the installation has for an account, for where it is about to go: to what this connector calls with it, and
// nowhere else. It is read again each time: it can be another one tomorrow.
func (it Item) keyOf(account string, to To) (string, error) {
	all := to.origins()
	if !to.inHand && (len(all) == 0 || slices.ContainsFunc(all, func(at string) bool { return at == "" || !it.calls(account, at) })) {
		return "", nil
	}
	for _, f := range it.ask(account).Fields {
		if at := f.set(); at != "" && f.Secret {
			b, err := os.ReadFile(at)
			return strings.TrimSpace(string(b)), err
		}
	}
	return "", nil
}

// calls says whether the connector goes to this address with this account.
func (it Item) calls(account, at string) bool {
	return slices.ContainsFunc(it.addresses(), func(to calledAt) bool {
		if to.account != account && to.account != anyAccount {
			return false
		}
		whole, err := fill(to.address, it.Values)
		return to.origin(it.Values) == at || to.tool && err == nil && whole == at
	})
}

// Own says what each tool of the image gets beside what its connector has.
func (s *Shelf) Own(own stores.With) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.own = own
}

// Stores are who does these jobs, for what was chosen for each, see Doer.
func (s *Shelf) Stores(meaning, model, relations string) stores.Now {
	return stores.Now{
		Meaning:   chosen(s, Meaning, meaning, s.meaningOf),
		Model:     chosen(s, MeaningModel, model, s.modelOf),
		Relations: chosen(s, Relations, relations, s.relationsOf),
	}
}

func chosen[T any](s *Shelf, kind, who string, open func(Item, Gift) (T, error)) stores.Chosen[T] {
	it, g, err := s.Doer(kind, who)
	if err != nil {
		return stores.Chosen[T]{}
	}
	return stores.Chosen[T]{By: it.ID, Name: it.Name, Stands: it.Stands(), Open: func() (T, error) { return open(it, g) }}
}

func (s *Shelf) meaningOf(it Item, g Gift) (stores.MeaningHome, error) {
	if g.Form == FormImage {
		return opens(s, it, g, &stores.BuiltMeanings)
	}
	at, err := s.storeAt(it, g)
	return meaningService{at}, err
}

func (s *Shelf) relationsOf(it Item, g Gift) (stores.Home, error) {
	if g.Form == FormImage {
		return opens(s, it, g, &stores.BuiltRelations)
	}
	return s.storeAt(it, g)
}

func (s *Shelf) modelOf(it Item, g Gift) (stores.Model, error) {
	if g.Form == FormImage {
		return opens(s, it, g, &stores.BuiltModels)
	}
	at, err := s.called(it, g)
	if err != nil {
		return nil, missing(it, err)
	}
	name, _ := fill(g.Model.Model, it.Values)
	return meaning.NewGateway(at.address, name, s.secretOf(it, g, At(at.address)), at.client)
}

func missing(it Item, err error) error {
	if errors.Is(err, errUnset) {
		return fmt.Errorf("the address of %s is missing", it.Name)
	}
	return err
}

// opens makes a tool of the image ready.
func opens[T any](s *Shelf, it Item, g Gift, built interface {
	Of(id string) (stores.Opens[T], bool)
}) (none T, err error) {
	s.mu.Lock()
	with := s.own
	s.mu.Unlock()
	with.Name, with.Values = it.Name, it.Values
	if with.Address, err = fill(g.Address, it.Values); err != nil {
		return none, missing(it, err)
	}
	to := toolAt(with.Address)
	if to == "" && it.Given { // one that only its driver can read, such as several hosts or a socket
		to = with.Address
	}
	with.Secret = s.secretOf(it, g, To{all: []string{to}, several: true})
	open, _ := built.Of(it.ID) // it is there, see checkGift
	return open(with)
}

// secretOf gives the secret for a service each time that it is called there.
func (s *Shelf) secretOf(it Item, g Gift, to To) func() (string, error) {
	return func() (string, error) {
		if it.Given {
			return it.keyOf(g.Account, to)
		}
		return s.accountFor(it, g, to), nil
	}
}

// storeService is a store of somebody else: calls with JSON, see docs/PLUGINS.md. Its account is asked for anew at each.
type storeService struct {
	s  *Shelf
	it Item
	g  Gift
}

// meaningService is one that finds what means nearly the same.
type meaningService struct{ storeService }

var (
	_ stores.Home        = storeService{}
	_ stores.MeaningHome = meaningService{}
)

func (s *Shelf) storeAt(it Item, g Gift) (storeService, error) {
	_, err := s.called(it, g)
	return storeService{s, it, g}, missing(it, err)
}

func (h storeService) Name() string { return h.it.Name }

// Made has the connector in it: another one that answers under the same name of an index has not what this one got.
func (h storeService) Made() string { return h.it.ID + " 1" }

func (h storeService) asks(ctx context.Context, path string, body, into any) error {
	at, err := h.s.called(h.it, h.g)
	if err != nil {
		return err
	}
	if h.g.By != ByAdapter {
		at.client.Timeout = 0 // whoever asks says how long it may take
	}
	_, err = at.asks(ctx, http.MethodPost, path, nil, body, into)
	return err
}

func (h storeService) Begin(ctx context.Context, index string) (int64, error) {
	var a struct {
		UpTo int64 `json:"up_to"`
	}
	err := h.asks(ctx, "/begin", map[string]any{"index": index}, &a)
	return a.UpTo, err
}

func (h storeService) Drop(ctx context.Context, index string) error {
	return h.asks(ctx, "/drop", map[string]any{"index": index}, nil)
}

// storeSource is a source as such a store gets it.
type storeSource struct {
	Project string `json:"project"`
	Address string `json:"address"`
	Source  int64  `json:"source,omitempty"`
	Set     int64  `json:"set,omitempty"`
	Kind    string `json:"kind,omitempty"`

	Passages []storePassage  `json:"passages,omitempty"`
	Says     []storeRelation `json:"says,omitempty"`
}

type storePassage struct {
	ID      int64     `json:"id"`
	Numbers []float32 `json:"numbers"`
}

type storeRelation struct {
	ID     int64  `json:"id"`
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Sort   string `json:"sort,omitempty"`
}

func (h storeService) Take(ctx context.Context, index string, upTo int64, put, gone []stores.Held) error {
	puts, goes := []storeSource{}, []storeSource{}
	for _, one := range put {
		is := storeSource{Project: one.Project, Address: one.Address, Source: one.Source, Set: one.Set, Kind: one.Kind}
		for _, m := range one.Means {
			is.Passages = append(is.Passages, storePassage{m.Passage, m.Like})
		}
		for _, r := range one.Says {
			is.Says = append(is.Says, storeRelation{r.ID, r.Kind, r.Target, r.Sort})
		}
		puts = append(puts, is)
	}
	for _, one := range gone {
		goes = append(goes, storeSource{Project: one.Project, Address: one.Address})
	}
	return h.asks(ctx, "/take", map[string]any{"index": index, "up_to": upTo, "put": puts, "gone": goes}, nil)
}

func (h meaningService) Near(ctx context.Context, q stores.Near) (all []stores.Nearest, err error) {
	var a struct {
		Passages []struct {
			Source, ID int64
			Near       float64
		}
	}
	err = h.asks(ctx, "/near", map[string]any{
		"index": q.Index, "project": q.Project, "numbers": q.Like, "kinds": q.Kinds, "limit": q.Limit,
		"readers": map[string]any{"sets": orNone(q.Seen.Sets), "sources": orNone(q.Seen.May), "without": orNone(q.Seen.Not)},
	}, &a)
	if err != nil {
		return nil, err
	}
	for _, p := range a.Passages[:min(len(a.Passages), q.Limit)] {
		if !(p.Near >= -1 && p.Near <= 1.001) { // it would lift one text above all others
			return nil, fmt.Errorf("%s answers something that Agenity does not understand", h.it.Name)
		}
		all = append(all, stores.Nearest{Source: p.Source, Passage: p.ID, How: min(p.Near, 1)})
	}
	return all, nil
}

func orNone(all []int64) []int64 {
	if all == nil {
		return []int64{}
	}
	return all
}

// tryStore has such a store take one source in an index of its own, which is gone again afterwards, or asks the model for one text.
func (s *Shelf) tryStore(ctx context.Context, it Item, g Gift) (string, error) {
	if g.Kind == MeaningModel {
		m, err := s.modelOf(it, g)
		if err != nil {
			return "", s.noAddress(err)
		}
		defer ends(m)
		all, err := m.Of(ctx, []string{"Agenity tries whether this model answers."})
		switch {
		case err != nil && g.Form == FormImage: // it can still be on its way here
			return "", untried(strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + ".")
		case err != nil:
			return "", err
		case len(all) != 1 || len(all[0]) == 0:
			return "", fmt.Errorf("%s says nothing for a text", it.Name)
		}
		return "It says what a text means.", nil
	}
	var home stores.Home
	var err error
	if g.Kind == Meaning {
		home, err = s.meaningOf(it, g)
	} else {
		home, err = s.relationsOf(it, g)
	}
	if err != nil {
		return "", s.noAddress(err)
	}
	defer ends(home)
	index := "try-" + strings.ToLower(rand.Text()[:12])
	if _, err := home.Begin(ctx, index); err != nil {
		return "", deepest(it, g, err)
	}
	defer func() {
		ctx, end := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer end()
		_ = home.Drop(ctx, index)
	}()
	half := float32(math.Sqrt(0.5))
	one := stores.Held{Project: "try", Address: "file:one.md", Source: 1, Set: 1, Kind: "text", Means: []stores.Means{{Passage: 1, Like: []float32{half, half}}}}
	if g.Kind == Relations {
		one.Means, one.Says = nil, []stores.Says{{ID: 1, Kind: "cites", Target: "file:two.md", Sort: "text"}}
	}
	if err := home.Take(ctx, index, 1, []stores.Held{one}, nil); err != nil {
		return "", deepest(it, g, err)
	}
	asked, is := home.(stores.MeaningHome)
	if !is {
		return "It took a relation, and forgot it again.", nil
	}
	all, err := asked.Near(ctx, stores.Near{Index: index, Project: "try", Like: []float32{half, half}, Kinds: []string{"text"}, Seen: stores.Seen{Sets: []int64{1}}, Limit: 1})
	if err != nil {
		return "", deepest(it, g, err)
	}
	if len(all) != 1 || all[0].Passage != 1 || all[0].How < 0.9 {
		return "", fmt.Errorf("%s does not find again what it got", it.Name)
	}
	return "It took a text as numbers, and found it again.", nil
}

func (s *Shelf) noAddress(err error) error {
	if strings.HasPrefix(err.Error(), "the address of ") {
		return untried("An address is missing.")
	}
	return err
}

func ends(of any) {
	if c, is := of.(interface{ Close() error }); is {
		_ = c.Close()
	}
}

// deepest is why a tool of the image fails, without all that its library puts around it.
func deepest(it Item, g Gift, err error) error {
	if g.Form != FormImage {
		return err
	}
	for {
		var next error
		switch of := err.(type) { //nolint:errorlint // each step is looked at
		case interface{ Unwrap() error }:
			next = of.Unwrap()
		case interface{ Unwrap() []error }:
			next = cmp.Or(of.Unwrap()...)
		}
		if next == nil {
			return fmt.Errorf("%s: %w", it.Name, err)
		}
		err = next
	}
}
