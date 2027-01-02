package connectors

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/colleague"
	"github.com/agenity-org/agenity/internal/connectors/there"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/speech"
	"github.com/agenity-org/agenity/internal/wayout"
)

// called is how Agenity calls a service: at its address, or through the adapter.
func (s *Shelf) called(it Item, g Gift) (service, error) {
	if g.By == ByAdapter {
		w, err := s.way(it, g, "")
		if err != nil {
			return service{}, err
		}
		return service{g.Name, AdapterAddress(it.ID, g), g.Form, "", calls(w)}, nil
	}
	at, err := fill(g.Address, it.Values)
	if err != nil {
		return service{}, err
	}
	if g.Models != nil && at == "" {
		at = g.Models.Offers[g.Form]
	}
	return service{g.Name, at, g.Form, s.accountFor(it, g, At(at)), calls(s.guest(it, wayout.For(it.ID, it.names())))}, nil
}

// names says whether this connector names a host: whether it is one of those that the page shows, or of typed, which are
// addresses that somebody has given beside the file.
func (it Item) names(typed ...string) func(host string) bool {
	all := it.Calls()
	for _, at := range typed {
		all = append(all, HostOf(at))
	}
	return func(host string) bool { return slices.Contains(all, host) }
}

// For is the transport for what somebody has connected with the connector id, as it is at the moment of a call. typed are
// addresses that they gave with it.
func (s *Shelf) For(id string, typed ...string) http.RoundTripper {
	return wayout.For(cmp.Or(id, "typed"), func(host string) bool {
		it, _ := s.Get(id)
		return it.names(typed...)(host)
	})
}

// byHost goes to a host for the connector that names it, and is switched on.
type byHost struct{ s *Shelf }

func (n byHost) RoundTrip(r *http.Request) (*http.Response, error) {
	for _, it := range n.s.All() {
		if slices.ContainsFunc(it.Gives, it.Is) && it.names()(strings.ToLower(r.URL.Hostname())) {
			return wayout.For(it.ID, nil).RoundTrip(r)
		}
	}
	return wayout.For("", func(string) bool { return false }).RoundTrip(r)
}

// calls makes a client that follows nobody to another address: a call holds an account.
func calls(way http.RoundTripper) *http.Client {
	return &http.Client{Transport: way, Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (s *Shelf) voiceOf(it Item, g Gift) (speech.Service, error) {
	at, err := s.called(it, g)
	if err != nil {
		return speech.Service{}, err
	}
	v := speech.Service{Name: at.name, Address: at.address, Key: at.key, Sound: g.Voice.Sound, Way: at.client.Transport}
	if g.Voice.Listens != nil {
		v.Listen = g.Voice.Listens.Model
	}
	if g.Voice.Speaks != nil {
		v.Speak = g.Voice.Speaks.Model
		if len(g.Voice.Speaks.Voices) > 0 {
			v.Voice = g.Voice.Speaks.Voices[0]
		}
	}
	return v, nil
}

func (s *Shelf) signInOf(it Item, g Gift) (is signIn, err error) {
	if is.service, err = s.called(it, g); err != nil || g.SignIn.People == nil || g.SignIn.People.Form == "" {
		return is, err
	}
	p := g.SignIn.People
	list := g
	list.Address, list.Account = p.Address, p.Account
	if p.Address == "" { // the adapter brings them
		list.Address, list.By = g.Address, ByAdapter
	}
	if is.people, err = s.called(it, list); list.By == ByAdapter {
		is.people.address += "/people"
	}
	is.peopleForm = p.Form
	return is, err
}

func (s *Shelf) agentOf(ctx context.Context, it Item, g Gift) (*colleague.Agent, error) {
	at, err := s.called(it, g)
	if err != nil {
		return nil, err
	}
	client := at.client
	if g.By != ByAdapter {
		client = colleague.Client(it.ID, it.names())
		client.Transport = s.guest(it, client.Transport)
	}
	return colleague.Find(ctx, client, at.address, at.key)
}

// Computers are those of a place of a connector, for whoever starts programs there.
type Computers struct {
	places.Place
	Name string // of the connector
	// reach is in account.go.
	address string
	allowed func(host string) bool
	account func(address string) string
}

// Place finds a place of a connector. id is "" for the first one, and address another one than that of its file. held
// keeps the account that it has now: what was ordered with one is also ended with it.
func (s *Shelf) Place(connector, id, address string, held bool) (*Computers, error) {
	it, ok := s.Get(connector)
	g, is := it.gift(Place, id)
	if !ok || !is || !it.Is(g) {
		return nil, &places.Refusal{Code: places.NotPossible, Message: "This connector is switched off, or it is not there any more."}
	}
	if _, is := toAdapter(address); is {
		address = ""
	}
	return s.placeOf(it, g, address, held)
}

// ToPlace is where an order for a place of a connector goes with its account: there, or where the adapter of the place goes.
func (s *Shelf) ToPlace(connector, id, address string) To {
	it, _ := s.Get(connector)
	g, is := it.gift(Place, id)
	if !is || g.By != ByAdapter {
		return At(address)
	}
	if _, is := toAdapter(address); is || address == "" {
		address, _ = fill(g.Address, it.Values)
	}
	return it.goal(address)
}

// ErrNoPlace says that no connector gives a place.
var ErrNoPlace = errors.New("no connector gives this place")

// PlaceOf finds the place with this id, whoever gives it.
func (s *Shelf) PlaceOf(id, address string) (*Computers, error) {
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if g.Kind == Place && g.ID == id {
				return s.Place(it.ID, id, address, false)
			}
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrNoPlace, id)
}

func (s *Shelf) placeOf(it Item, g Gift, address string, held bool) (*Computers, error) {
	w, err := s.way(it, g, address)
	if err != nil {
		return nil, err
	}
	w.follows = !held
	c := &Computers{Name: it.Name, address: w.address, account: w.hasFor, allowed: func(host string) bool { return it.reaches(host, it.Values) }}
	typed := ""
	if it.Origin != Own { // the installation has named it, see way.hosts
		typed = address
	}
	at, client, key := w.address, calls(s.guest(it, wayout.For(it.ID, it.names(typed)))), w.has
	if g.By == ByAdapter {
		at, client, key = AdapterAddress(it.ID, g), calls(w), nil
	}
	if g.Form == FormImage {
		return nil, &places.Refusal{Code: places.NotPossible, Message: it.Name + " starts containers where Agenity itself runs, and gives no place elsewhere."}
	}
	if g.Form == FormPods {
		c.Place = &places.Starter{Address: at, Token: w.has, Client: client}
		return c, nil
	}
	r := &places.Remote{Name: it.Name, Address: at, Key: key, USD: g.Place.PerHour, Internet: g.Place.Internet, Client: client}
	for _, l := range g.Place.Levels {
		r.Levels = append(r.Levels, places.Level(l))
	}
	c.Place = r
	return c, nil
}

// CardOf is the address of the card of an agent, by which an automation names it. It is empty before a person has said where
// the agent is.
func (it Item) CardOf(g Gift) string {
	if g.Agents == nil {
		return ""
	}
	if g.By == ByAdapter {
		return AdapterAddress(it.ID, g)
	}
	at, err := fill(g.Address, it.Values)
	if err != nil {
		return ""
	}
	return at
}

// IsCard says whether two addresses are those of the same card.
func IsCard(a, b string) bool {
	return a != "" && strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
}

// Agents are those that somebody can give work to now.
func (s *Shelf) Agents() []AgentThere {
	all := []AgentThere{}
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if card := it.CardOf(g); card != "" && it.Is(g) {
				all = append(all, AgentThere{g.Name, card})
			}
		}
	}
	return all
}

// AgentThere is an agent of a connector.
type AgentThere struct {
	Name string `json:"name"`
	Card string `json:"card"`
}

// Agent finds an agent by the address of its card, and works there with the account of its connector. The bool says whether
// a connector gives it.
func (s *Shelf) Agent(ctx context.Context, card string) (*colleague.Agent, bool, error) {
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if it.Is(g) && IsCard(it.CardOf(g), card) {
				a, err := s.agentOf(ctx, it, g)
				return a, true, err
			}
		}
	}
	if s.AgentOff(card) {
		return nil, true, errors.New("the connector of this agent is switched off, or it is not there any more")
	}
	return nil, false, nil
}

// AgentOff says whether a card is that of an agent of a connector, and no connector that is switched on gives it.
func (s *Shelf) AgentOff(card string) bool {
	_, off := toAdapter(card)
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if IsCard(it.CardOf(g), card) {
				if it.Is(g) {
					return false
				}
				off = true
			}
		}
	}
	return off
}

// Found is what came of a try of one service.
type Found struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
	// Came is Works, Fails, Untried or WantsSignIn.
	Came string `json:"came"`
	Says string `json:"says"` // in plain words
	Link string `json:"link,omitempty"`
	// Door is where a person signs in, with WantsSignIn.
	Door *there.Door `json:"-"`
}

const (
	Works   = "works"
	Fails   = "fails"
	Untried = "untried" // it was not called, and Says has the reason
	// WantsSignIn: a person signs in there, and then it works.
	WantsSignIn = "sign-in"
)

const tryTime = 90 * time.Second // for one service, with the start of a container, or of a model that is loaded first

// Try calls each service of a connector once. mine gives the accounts of whoever tries one that is on the shelf: nobody tries
// with those of somebody else. For one that was only read it is nil, and counts what was typed.
func (s *Shelf) Try(ctx context.Context, it Item, mine func(kind string, to To) string) []Found {
	if it.mine, it.tried = mine, true; mine == nil {
		it.mine = func(string, To) string { return "" }
	}
	all := make([]Found, len(it.Gives))
	done := make(chan struct{})
	for i, g := range it.Gives {
		go func() {
			ctx, cancel := context.WithTimeout(ctx, tryTime)
			defer cancel()
			f := Found{Kind: g.Kind, ID: g.ID, Name: g.Name, Came: Works}
			it := it
			it.heard = &heard{}
			says, err := s.try(ctx, it, g)
			wants := "It wants you to sign in."
			if was := (*NotIn)(nil); errors.As(err, &was) {
				wants = was.Says
			}
			f.Door, err = s.wantsSignIn(ctx, it, g, err)
			var not untried
			switch {
			case f.Door != nil:
				f.Came, says = WantsSignIn, wants
			case errors.As(err, &not):
				f.Came, says = Untried, string(not)
			case err != nil:
				f.Came = Fails
				says, f.Link = it.words(err)
			}
			f.Says = says
			all[i] = f
			done <- struct{}{}
		}()
	}
	for range it.Gives {
		<-done
	}
	return all
}

// untried is why a service was not called.
type untried string

func (u untried) Error() string { return string(u) }

// try calls one service and says in a sentence what came.
func (s *Shelf) try(ctx context.Context, it Item, g Gift) (string, error) {
	switch {
	case g.Release != nil:
		return "", untried("Its program is fetched when a step needs it, and its sum is looked at then.")
	case g.Form == FormProgram:
		return "", untried("Its program signs in itself, when you connect an account.")
	case g.Form == FormCommands:
		return "", untried("Nothing is called: its commands run when a project in " + g.Kit.Part + " is checked.")
	case g.ByPerson():
		return "", untried("Everybody signs in there for themselves.")
	case g.Voice != nil && g.Voice.Runs != nil:
		return "", untried("It runs on a computer that you rent, so nothing was ordered to try it.")
	case g.Voice != nil && g.Voice.Beside != nil:
		return "", untried("Its program starts when somebody chooses this voice, so nothing was started to try it.")
	case g.Voice != nil && g.Voice.Page != nil:
		return "", untried("It works in your browser, so Agenity cannot try it by itself.")
	}
	if g.Form == FormImage && g.Address != "" {
		return s.tryStore(ctx, it, g)
	}
	at, err := s.called(it, g)
	if a := it.ask(g.Account); hasSecret(a) && g.SignIn == nil && !s.hasAccount(it, g, at) {
		switch {
		case a.With == WithBrowser || it.trial == nil && secretName(a) != "":
			return "", untried("It needs your account there first: " + a.Name + ".")
		case secretName(a) != "":
			return "", untried(a.Name + ": " + secretName(a) + " is missing.")
		}
	}
	if errors.Is(err, errUnset) && g.LetsIn() {
		return "", untried("Somebody signs in with it once before it counts.")
	}
	if errors.Is(err, errUnset) {
		return "", untried("An address is missing.")
	}
	if err != nil {
		return "", err
	}
	switch g.Kind {
	case Models:
		m := models{at}
		model := ""
		if len(g.Models.Models) > 0 {
			model = g.Models.Models[0].ID
		} else if all, err := m.Models(ctx); err != nil {
			return "", err
		} else if len(all) == 0 {
			return "", fmt.Errorf("%s has no model for this account", g.Name)
		} else {
			model = all[0]
		}
		_, err := m.Says(ctx, model, "Answer with the word yes.")
		return model + " answers.", err
	case Voice:
		v, err := s.voiceOf(it, g)
		if err == nil {
			err = v.Works(ctx)
		}
		switch {
		case v.Speak == "":
			return "It listens.", err
		case v.Listen == "":
			return "It speaks.", err
		}
		return "It says a word and writes it down.", err
	case Place:
		if g.Form == FormImage {
			if places.IsCluster(it.ID) {
				return "It starts containers in the cluster of Agenity.", places.Works(ctx, it.ID)
			}
			return "It starts containers on this computer.", places.Works(ctx, it.ID)
		}
		c, err := s.placeOf(it, g, "", true)
		if err != nil {
			return "", err
		}
		if k, is := c.Place.(*places.Starter); is {
			_, err := k.Facts(ctx)
			return "It takes orders.", err
		}
		all, err := c.List(ctx)
		return fmt.Sprintf("It takes orders. %s there now.", count(len(all), "program runs", "programs run")), err
	case Code:
		who, err := s.codeOf(it, g, at).Whose(ctx)
		return "It knows you as " + who + ".", err
	case Agents:
		a, err := s.agentOf(ctx, it, g)
		if err != nil {
			return "", err
		}
		return "Its card says that it is " + a.Name + ".", nil
	case Tools:
		if err := at.covers(); err != nil {
			return "", err
		}
		all, left, err := tools{at, it.toolServer(g)}.Tools(ctx)
		switch {
		case err != nil || len(all)+left == 0:
			return "It answers, and has no tools.", err
		case len(all) == 0:
			return "It answers, and none of its tools can be used." + leftOut(left), nil
		}
		return fmt.Sprintf("It has %s: %s.%s", count(len(all), "tool", "tools"), few(all), leftOut(left)), nil
	case Documents:
		all, err := documents{at}.Names(ctx)
		return fmt.Sprintf("It has %s there.", count(len(all), "file or folder", "files and folders")), err
	case SignIn:
		is, err := s.signInOf(it, g)
		if err != nil {
			return "", err
		}
		if _, err := is.Doors(ctx); err != nil {
			return "", err
		}
		says := "People can sign in there."
		if is.peopleForm != "" {
			all, err := is.People(ctx)
			if err != nil {
				return "", err
			}
			says += fmt.Sprintf(" It knows %s.", count(len(all), "person", "people"))
		}
		return says, nil
	case Map:
		tool, err := s.mapOf(it, g)
		if err != nil {
			return "", err
		}
		if away, is := tool.(mapService); is {
			return "It draws a map.", away.Works(ctx)
		}
		_, err = tool.Version()
		return "It is part of Agenity, and ready.", err
	case Scans:
		tool, err := s.scannerOf(it, g)
		if err != nil {
			return "", err
		}
		if away, is := tool.(scanService); is {
			return "It reads the picture of a page.", away.Works(ctx)
		}
		return "It is part of Agenity.", nil
	case PDF:
		tool, err := s.pdfOf(it, g)
		if err != nil {
			return "", err
		}
		if away, is := tool.(pdfService); is {
			return "It reads a PDF file.", away.Works(ctx)
		}
		return "It is part of Agenity, and ready.", nil
	case Way:
		return "It says how the internet sees this computer.", g.Way.works(ctx, g.Name, at.address)
	case Keys:
		in, err := s.keysOf(it, g)
		if err != nil {
			return "", err
		}
		return "It kept a secret, gave it back and took it away.", triesKeys(g.Name, in)
	case Meaning, MeaningModel, Relations:
		return s.tryStore(ctx, it, g)
	case Browser:
		return s.tryBrowser(ctx, it, g)
	case Safety:
		tool, err := s.searcherOf(it, g)
		if err != nil {
			return "", err
		}
		if away, is := tool.(searchService); is {
			return "It looks for " + safety.LooksFor[g.Safety.LooksFor] + ".", away.Works(ctx)
		}
		return "It is part of Agenity. Its program is fetched when a change needs it.", nil
	case Kit:
		if g.Form == FormImage {
			return "It is part of Agenity, and ready.", nil
		}
		return "It reads the reports of a check.", s.readsWell(ctx, it, g)
	case GitServer: // what it says itself stands beside the choice, on the page Connectors
		return "It is part of Agenity.", nil
	case Events:
		return "It took a call that was signed.", events{at}.Hear(ctx, Event{ID: "try", Kind: "connector_tried", At: time.Now(), Says: "Agenity tries whether this address hears it."})
	}
	return "", untried("Agenity does not know how to try this.")
}

// hasAccount says whether there is an account for this service, as it is called.
func (s *Shelf) hasAccount(it Item, g Gift, at service) bool {
	if at.client == nil { // nobody has typed its address yet
		return s.accountFor(it, g, InHand()) != ""
	}
	return at.account() != ""
}

// hasSecret says whether an account has something that is kept in the store of accounts, also when it is not needed.
func hasSecret(a Ask) bool {
	return a.ID != "" && (a.With != WithFields || slices.ContainsFunc(a.Fields, func(f Field) bool { return f.Secret }))
}

// needs says whether nobody gets into a service without an account.
func (it Item) needs(g Gift) bool {
	a := it.ask(g.Account)
	return hasSecret(a) && (a.With == WithBrowser || secretName(a) != "")
}

// secretName is what the secret of an account is called, "" when it asks for none. One that is only a hint is not needed.
func secretName(a Ask) string {
	for _, f := range a.Fields {
		if f.Secret && !f.Optional {
			return f.Name
		}
	}
	return ""
}

func count(n int, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprint(n, " ", more)
}

// few are the first names of many.
func few(names []string) string {
	if len(names) > 5 {
		return strings.Join(names[:5], ", ") + " and more"
	}
	return strings.Join(names, ", ")
}

// words says to a person what went wrong, first in the sentence of the provider, and where it is solved.
func (c *Connector) words(err error) (says, link string) {
	var (
		status statusError
		voice  *speech.Error
		place  *places.Refusal
		nobody *net.OpError
		silent *wayout.Silent
		not    *NotIn
		f      *Fault
	)
	switch {
	case errors.As(err, &silent):
		return silent.ForPerson(), ""
	case errors.As(err, &not):
		return not.Says, ""
	case errors.As(err, &nobody):
		return c.Name + " does not answer.", ""
	case errors.As(err, &status):
		f = c.Fault(status.status, "")
	case errors.As(err, &voice):
		f = c.Fault(voice.Status, "")
	case errors.As(err, &place):
		f = c.Fault(place.Status, place.Code)
	case errors.Is(err, context.DeadlineExceeded):
		return c.Name + " does not answer in time.", ""
	}
	if f != nil {
		return f.Says, f.Link
	}
	return sentence(cmp.Or(err.Error(), "it does not work")), ""
}
