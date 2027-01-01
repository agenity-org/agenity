package connectors

import (
	"cmp"
	"slices"

	"github.com/agenity-org/agenity/internal/places"
)

// This file is the only one that gives an account to an adapter. What holds:
//
//   - An adapter gets one account at most: that which its file names for the service that is called, and which the same
//     file asks for. Accounts of other connectors have other names (see scope), so no file can name one of them.
//   - It gets it only for a connector that is on the shelf as somebody said yes to it: a folder that changed since, one
//     that was taken away and a service that is switched off get nothing.
//   - Before that yes it gets only what the person has typed to try it, and that is kept nowhere.
//   - It gets it in one variable of its own process, never on a command line and never in a file, see adapter.go.
//   - A program at a place can have an address of its own. Agenity goes there only when the file names that host too.
//
// It also says where an account goes. An account belongs to a connector and to the hosts for which its person gave it. The
// store of accounts (internal/vault) writes those down, asks GoesBeyond before it hands one out, and keeps it back while its
// connector sends it to any other host. So this holds for whoever works with an account, and nobody needs a rule of their own.

// GoesBeyond are the hosts to which the accounts of this kind go now and for which one was not given. Only those count that
// a person has named: all of a connector that a person has added, else what a person has typed into a field. What comes with
// Agenity or with its installation is theirs to say.
func (s *Shelf) GoesBeyond(kind string, given []string) (all []string) {
	for _, it := range s.All() {
		if slices.ContainsFunc(it.Asks, func(a Ask) bool { return a.ID == kind }) {
			all = append(all, it.goesTo(kind)...)
		}
	}
	slices.Sort(all)
	return slices.DeleteFunc(slices.Compact(all), func(host string) bool { return slices.Contains(given, host) })
}

// GoesTo are all of them.
func (s *Shelf) GoesTo(kind string) []string { return s.GoesBeyond(kind, nil) }

// goesTo are the hosts of this connector that get an account and that a person has named.
func (it Item) goesTo(account string) (all []string) {
	for _, to := range it.addresses() {
		typed := inBraces.MatchString(to.address)
		if to.account != account && to.account != anyAccount || !typed && it.Origin != Own {
			continue
		}
		at, err := fill(to.address, it.Values)
		if host := HostOf(at); err == nil && host != "" && !slices.Contains(all, host) {
			all = append(all, host)
		}
	}
	slices.Sort(all)
	return all
}

// calledAt is an address that a connector calls, and the account that it shows there.
type calledAt struct{ account, address string }

// anyAccount is that of an address to which an adapter can go: it has the account of the service that is called.
const anyAccount = "*"

// addresses are all that a connector and its adapter call. Those in braces are for a person to fill in.
func (it Item) addresses() (all []calledAt) {
	add := func(account, address string) {
		if address != "" {
			all = append(all, calledAt{account, address})
		}
	}
	for _, g := range it.Gives {
		if g.By != ByAdapter {
			add(g.Account, g.Address)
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

// accountFor is the account with which the adapter of a connector calls its service, "" when there is none.
func (s *Shelf) accountFor(it Item, g Gift) string {
	if g.Account == "" || !slices.ContainsFunc(it.Asks, func(a Ask) bool { return a.ID == g.Account }) {
		return ""
	}
	if it.trial != nil {
		return it.trial[g.Account]
	}
	now, ok := s.Get(it.ID)
	if !ok || now.sum != it.sum || now.Origin != it.Origin || !now.Is(g) || !slices.Equal(now.goesTo(g.Account), it.goesTo(g.Account)) {
		return "" // also for whoever still has the address of before
	}
	s.mu.Lock()
	accounts := s.accounts
	s.mu.Unlock()
	if accounts == nil {
		return ""
	}
	return accounts(g.Account)
}

// Reach is where a program at a place answers, and the account that Agenity shows there, "" when none is needed. Agenity
// goes only to hosts that the file of the connector names.
func (c *Computers) Reach(s places.Status) (address, account string, err error) {
	if s.Address == "" {
		return "", "", nil
	}
	if host := HostOf(s.Address); host == "" || host != HostOf(c.address) && !c.allowed(host) {
		return "", "", &Misbehaved{c.Name + " sends Agenity to " + cmp.Or(host, "no address") + ", which its file does not name. Agenity does not go there."}
	}
	if !s.WithAccount {
		return s.Address, "", nil
	}
	return s.Address, c.account(), nil
}
