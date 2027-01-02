package connectors

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/register"
)

// This file is the only one that gives an account to an adapter, and the only one that says where an account may go.
//
// An account goes with its address. Whoever asks the store of accounts (internal/vault) for one names the address to which it
// is about to go (To), and the store gives it only when Goes says yes at that moment. Nobody looks an address up first and
// shows the account there later, so it does not matter who changes a connector in between. What holds for everybody:
//
//   - A person gives an account for addresses, and the store writes them down. It goes to those.
//   - It also goes to what stands fixed in the file of a connector that came with Agenity or with its installation, and to
//     what the installation has written into its own files of the register. That is theirs to say.
//   - What a person has typed into a field, and everything about a connector that a person has added, counts only when the
//     account was given for it. For such a connector with an adapter the program counts as well as its hosts.
//   - While its connector sends it anywhere else too, the whole account rests until its person says yes.
//   - One address is the same as another when scheme, host and port are the same.
//
// What holds for an adapter beside that:
//
//   - It gets one account at most: that which its file names for the service that is called, and which the same file asks for.
//     Accounts of other connectors have other names (see scope), so no file can name one of them.
//   - It gets it only for a connector that is on the shelf as somebody said yes to it: a folder that changed since, one
//     that was taken away and a service that is switched off get nothing.
//   - Before that yes it gets only what the person has typed to try it, and that is kept nowhere. Whoever tries one that is
//     on the shelf does it with their own accounts.
//   - It gets it in one variable of its own process, never on a command line and never in a file, see adapter.go.
//   - A program at a place can have an address of its own. Agenity goes there only when the file names that one too.

// To is where an account is about to go. Its zero value is nowhere, and nothing goes there.
type To struct {
	address string
	all     []string // origins, and the program of an adapter
	several bool     // all counts, also when nothing is in it
	inHand  bool
}

// At is a call to this address, of Agenity itself or of something that it starts for that.
func At(address string) To { return To{address: address} }

// InHand is for what a program gets that runs here, in its variables or in the file of its sign-in: it knows itself where it
// goes. It gets only an account that does not rest.
func InHand() To { return To{inHand: true} }

// and is the same with one address more.
func (to To) and(address string) To {
	return To{all: append(slices.Clone(to.origins()), OriginOf(address)), several: true}
}

func (to To) origins() []string {
	if to.several {
		return to.all
	}
	return []string{OriginOf(to.address)}
}

// hosts are the same without the program, for a person to read.
func (to To) hosts() []string {
	all := slices.DeleteFunc(slices.Clone(to.origins()), func(at string) bool { return at == "" || strings.HasPrefix(at, ProgramMark) })
	slices.Sort(all)
	return slices.Compact(all)
}

// OriginOf is an address without its path, as a person reads it: its host, with the port when that is not the usual one.
// Where nothing encrypts the way there it begins with http://. It is "" for what is no address.
func OriginOf(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || !plainHost(u.Host) {
		return ""
	}
	host := strings.ToLower(u.Host)
	switch u.Scheme {
	case "https":
		return strings.TrimSuffix(host, ":443")
	case "http":
		return "http://" + strings.TrimSuffix(host, ":80")
	}
	return ""
}

// toolAt is the same for an address that only a tool of the image knows, such as that of a database: without its user and its path, but
// with what stands behind the "?". That can say how the way there is encrypted, or even another host.
func toolAt(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme == "" || u.Hostname() == "" || !plainHost(u.Host) {
		return ""
	}
	if _, has := u.User.Password(); has {
		return ""
	}
	return (&url.URL{Scheme: u.Scheme, Host: strings.ToLower(u.Host), RawQuery: u.RawQuery}).String()
}

// Goes says whether an account of this kind may go there now. given is what its person gave it for, and nil for one that was
// there before Agenity wrote that down. Such a one goes where it always went, and to no address that somebody types later.
func (s *Shelf) Goes(kind string, given []string, to To) bool {
	if len(s.GoesBeyond(kind, given)) > 0 {
		return false
	}
	if to.inHand {
		return true
	}
	if id, is := toAdapter(to.address); is { // whoever calls it shows no account there: the adapter has one, and goes on with it
		it, _ := s.Get(id)
		in := strings.SplitN(to.address, "/", 7) // "http:", "", the host, the kind, the service, and the path
		if len(in) < 5 {
			return false
		}
		g, is := it.gift(in[3], in[4])
		at, err := fill(g.Address, it.Values)
		if !is || err != nil {
			return false
		}
		to = it.goal(at)
	}
	ours, known := s.ours(kind)
	return !slices.ContainsFunc(to.origins(), func(at string) bool {
		return at == "" || !slices.Contains(given, at) && !slices.Contains(ours, at) && (given != nil || known)
	})
}

// ours are the addresses for an account of this kind that Agenity and its installation name. known says whether anything
// here asks for one at all.
func (s *Shelf) ours(kind string) (all []string, known bool) {
	for _, it := range s.All() {
		if it.ask(kind).ID == "" {
			continue
		}
		if it.Origin == Own { // no file of the installation is for it
			return nil, true
		}
		all, known = append(all, it.goesTo(kind, false)...), true
	}
	for _, at := range register.Current().Shows(kind) {
		all, known = append(all, OriginOf(at)), true
	}
	return all, known
}

// GoesBeyond is where the accounts of this kind go now and for which one was not given, as far as a person has named it.
func (s *Shelf) GoesBeyond(kind string, given []string) []string {
	if given == nil && !slices.ContainsFunc(s.All(), func(it Item) bool { return it.Origin == Own && it.ask(kind).ID != "" }) {
		return nil
	}
	return slices.DeleteFunc(s.GoesTo(kind), func(at string) bool { return slices.Contains(given, at) })
}

// GoesTo is where the accounts of this kind go now, as far as a person has named it. It is never nil: whoever gives an account
// gives it for this, and be it that there is nothing of the kind.
func (s *Shelf) GoesTo(kind string) []string {
	all := []string{}
	for _, it := range s.All() {
		if it.ask(kind).ID != "" {
			all = append(all, it.GoesTo(kind)...)
		}
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// GoesTo is the same for this connector as it is here, also when it is not on the shelf.
func (it Item) GoesTo(kind string) []string { return it.goesTo(kind, true) }

// goesTo is where this connector sends an account: what a person has named, or the rest.
func (it Item) goesTo(account string, named bool) []string {
	all := []string{}
	for _, to := range it.addresses() {
		if to.account != account && to.account != anyAccount || named != (it.Origin == Own || to.typed()) {
			continue
		}
		if at := to.origin(it.Values); at != "" {
			all = append(all, at)
		}
	}
	if named && it.Origin == Own && it.Adapter != "" {
		all = append(all, it.mark)
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// Fixed is where a connector of a person sends an account whatever anybody types: what its file names, and its program.
func (it Item) Fixed(account string) []string {
	it.Values = nil
	return it.GoesTo(account)
}

// Typed is where this connector sends an account because of these values. An address of which they are only a part is not
// one of them, and neither is one of which they name only the path.
func (it Item) Typed(account string, values map[string]string) (all []string) {
	for _, to := range it.addresses() {
		if at := to.origin(values); at != "" && to.typed() && (to.account == account || to.account == anyAccount) {
			all = append(all, at)
		}
	}
	return all
}

// Stands is another one as soon as its file, its program or a value that somebody has typed is another one. A page shows a
// person where an account goes and sends this back with it, so that their yes holds for what they have read and for nothing
// that came later.
func (it Item) Stands() string {
	b, _ := json.Marshal([]any{it.sum, it.Values}) // the keys of a map come in their order
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

// GivenWith is for which addresses an account is given by who types these values with it, when the page has shown these. Who
// types an address knows it, and means none that it takes the place of: neither the one that stands there now nor the one that
// stood there when the page was opened. So nothing stays of what was shown but where the account goes with these values.
func (it Item) GivenWith(account string, to []string, values map[string]string) []string {
	all := map[string]string{}
	maps.Copy(all, it.Values)
	typed := map[string]bool{}
	for id, is := range values {
		if strings.TrimSpace(is) != "" { // an empty field stays as it was
			all[id], typed["{"+id+"}"] = is, true
		}
	}
	if !slices.ContainsFunc(it.addresses(), func(at calledAt) bool {
		return at.typed() && (at.account == account || at.account == anyAccount) &&
			slices.ContainsFunc(inBraces.FindAllString(untilPath.FindString(at.address), -1), func(in string) bool { return typed[in] })
	}) {
		return to
	}
	goes := append(it.Typed(account, all), it.Fixed(account)...)
	to = slices.DeleteFunc(slices.Clone(to), func(at string) bool { return !slices.Contains(goes, at) })
	return append(to, it.Typed(account, values)...)
}

// ProgramMark begins what stands for an adapter with all its files among the addresses for which an account is given: another
// program at the same hosts is not the one to which somebody said yes.
const ProgramMark = "program:"

// goal is where the adapter of this connector can go with its account, for a service at this address.
func (it Item) goal(address string) To {
	to := To{several: true}
	for _, at := range it.addresses() {
		if at.account != anyAccount {
			continue
		}
		if _, err := fill(at.address, it.Values); err != nil { // nobody has typed it, and the adapter does not reach it
			continue
		}
		to.all = append(to.all, at.origin(it.Values))
	}
	if it.Origin == Own {
		to.all = append(to.all, it.mark)
	} else if address != "" { // see way.hosts
		to.all = append(to.all, OriginOf(address))
	}
	return to
}

// calledAt is an address that a connector calls, and the account that it shows there.
type calledAt struct {
	account, address string
	tool             bool // one of the image goes there, see toolAt
}

// untilPath is an address up to its path. What a person types behind that changes nothing about where an account goes.
var untilPath = regexp.MustCompile(`^(?i:https?://)?[^/?#]*`)

// typed says whether a person types where this is.
func (to calledAt) typed() bool { return inBraces.MatchString(untilPath.FindString(to.address)) }

// origin is that of this address with these values, "" when one is missing.
func (to calledAt) origin(values map[string]string) string {
	at, err := fill(untilPath.FindString(to.address), values)
	if err != nil {
		return ""
	}
	if to.tool {
		return toolAt(at)
	}
	return OriginOf(at)
}

// anyAccount is that of an address to which an adapter can go: it has the account of the service that is called.
const anyAccount = "*"

// addresses are all that a connector and its adapter call. Those in braces are for a person to fill in.
func (it Item) addresses() (all []calledAt) {
	add := func(account, address string) {
		if address != "" {
			all = append(all, calledAt{account: account, address: address})
		}
	}
	for _, g := range it.Gives {
		if g.knownToTool() {
			all = append(all, calledAt{g.Account, g.Address, true})
		} else if g.Way == nil && (g.By != ByAdapter || it.Origin != Own) { // see way.hosts. No account goes to a server of WayGift, see inFile
			add(g.Account, g.Address)
		}
		if g.Voice != nil && g.Voice.Page != nil { // its model, without an account
			add("", g.Voice.Page.From)
		}
		if g.SignIn != nil && g.SignIn.People != nil {
			add(g.SignIn.People.Account, g.SignIn.People.Address)
		}
		if g.Models != nil {
			for _, at := range g.Models.Offers {
				add(g.Account, at)
			}
			if g.Models.Plan != nil { // it is asked with the same account
				add(g.Account, g.Models.Plan.Ask)
			}
			for _, host := range g.Models.Hosts {
				add(g.Account, "https://"+host)
			}
		}
	}
	for _, a := range it.Asks {
		add(a.ID, a.Address)
	}
	for _, host := range it.Reaches {
		if !inBraces.MatchString(host) {
			host = "https://" + host
		}
		add(anyAccount, host)
	}
	return all
}

// accountVariable is where an adapter finds its account.
const accountVariable = "AGENITY_ACCOUNT"

// accountFor is the account with which a service of a connector is called there, "" when there is none for that.
func (s *Shelf) accountFor(it Item, g Gift, to To) string {
	if g.Account == "" || it.ask(g.Account).ID == "" {
		return ""
	}
	if it.trial != nil {
		return it.trial[g.Account]
	}
	now, ok := s.Get(it.ID)
	if !ok || now.sum != it.sum || now.Origin != it.Origin || !now.Is(g) {
		return ""
	}
	if it.Given {
		key, _ := it.keyOf(g.Account, to)
		return key
	}
	s.mu.Lock()
	accounts := s.accounts
	s.mu.Unlock()
	if it.mine != nil {
		accounts = it.mine
	}
	if accounts == nil {
		return ""
	}
	return accounts(g.Account, to)
}

// Reach is where a program at a place answers, and the account that Agenity shows there, "" when none is needed. Agenity
// goes only to hosts that the file of the connector names.
func (c *Computers) Reach(s places.Status) (address, account string, err error) {
	if s.Address == "" {
		return "", "", nil
	}
	if host := HostOf(s.Address); host == "" || host != HostOf(c.address) && !c.allowed(host) {
		return "", "", &Misbehaved{says: c.Name + " sends Agenity to " + cmp.Or(host, "no address") + ", which its file does not name. Agenity does not go there."}
	}
	if !s.WithAccount {
		return s.Address, "", nil
	}
	if account = c.account(s.Address); account == "" {
		return "", "", &Misbehaved{says: c.Name + " sends Agenity to " + OriginOf(s.Address) + " with an account, and there is none that was given for that."}
	}
	return s.Address, account, nil
}
