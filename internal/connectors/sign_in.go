package connectors

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The sign-in that a connector gives (docs/adr/0084). The file says everything in which one service differs from another, so the
// program knows none of them by name.

// SignInGift is where people sign in, and who they are.
type SignInGift struct {
	ClientID string            `yaml:"client_id"` // as whom Agenity comes there. "{field}" for one that a person fills in
	Scopes   []string          `yaml:"scopes"`    // beside openid, profile and email
	With     map[string]string `yaml:"with"`      // what this service wants to hear besides, when somebody is sent there
	World    bool              `yaml:"world"`     // everybody in the world can have an account there
	People   *People           `yaml:"people"`
}

// People is how those come here who can sign in there. Where the file says nothing of it, each of them appears when they first sign in.
type People struct {
	Push    bool   `yaml:"push"`    // the service can send them, as SCIM 2.0
	Form    string `yaml:"form"`    // scim or list, where it has a list of them
	Address string `yaml:"address"` // of that list. "": the adapter brings them
	Account string `yaml:"account"`
	Adds    bool   `yaml:"adds"` // somebody new can be made at that address, and let in no more
	ID      string `yaml:"id"`   // where a sign-in says the ID that they have in the list, or as they are sent. "" for sub
	Page    string `yaml:"page"` // on which one adds people there by hand
	Hint    string `yaml:"hint"` // what one has to know to let the service send them
}

// changeable are words of a sign-in that somebody can choose for themselves. Nobody is found by one of them.
var changeable = []string{"name", "given_name", "family_name", "middle_name", "nickname", "preferred_username", "username", "email", "upn", "phone_number", "profile", "website"}

func (c *Connector) checkSignIn(g *SignInGift, fields map[string]bool) error {
	p := People{}
	if g.People != nil {
		p = *g.People
	}
	for _, in := range inBraces.FindAllStringSubmatch(g.ClientID+p.Address+p.Page, -1) {
		if !fields[in[1]] {
			return fmt.Errorf("client_id or people: {%s} is no field of asks, or a secret one", in[1])
		}
	}
	for _, one := range g.Scopes {
		if one == "" || strings.ContainsAny(one, " \"\\") {
			return fmt.Errorf("scopes: %q is none", one)
		}
	}
	for name, says := range g.With {
		if !isField.MatchString(name) || says == "" {
			return fmt.Errorf("with: %q: small letters, and what it is", name)
		}
	}
	switch {
	case g.People == nil:
	case p == People{}:
		return errors.New("people: push, the form of a list, or a page")
	case p.Form == "" && (p.Address != "" || p.Account != ""):
		return fmt.Errorf("people: an address and an account are for a list, and it has a form: %s or %s", FormSCIM, FormList)
	case p.Form != "" && p.Form != FormSCIM && p.Form != FormList:
		return fmt.Errorf("people: the form is %q, want %s or %s", p.Form, FormSCIM, FormList)
	case p.Adds && p.Form != FormSCIM:
		return fmt.Errorf("people: adds is for a list of the form %s", FormSCIM)
	case p.ID != "" && !isField.MatchString(p.ID):
		return fmt.Errorf("people: the id %q: small letters, digits and _", p.ID)
	case slices.Contains(changeable, p.ID):
		return fmt.Errorf("people: the id %q: somebody can change what stands there, and would be somebody else then", p.ID)
	case addressWith(p.Page) != nil:
		return fmt.Errorf("people: page: %w", addressWith(p.Page))
	case strings.HasPrefix(p.Page, "http://"):
		return errors.New("people: page: want an address with https")
	case line("people: hint", p.Hint, 200) != nil:
		return line("people: hint", p.Hint, 200)
	case p.Form == "":
	case p.Address == "" && c.Adapter == "":
		return errors.New("people: an address is missing, or an adapter that brings them")
	case addressWith(p.Address) != nil:
		return fmt.Errorf("people: %w", addressWith(p.Address))
	case p.Account != "" && c.ask(p.Account).ID == "":
		return fmt.Errorf("people: the account %q is none of asks", p.Account)
	}
	return nil
}

// SignInAt is a service at which people can sign in here.
type SignInAt struct {
	Name, Address, Client string
	Scopes                []string
	With                  map[string]string
}

// PeopleOf is how those come here who sign in with a connector. values are what was typed for its sign-in.
func (it Item) PeopleOf(values map[string]string) (is People) {
	if g, gives := it.gift(SignIn, ""); gives && g.SignIn != nil && g.SignIn.People != nil {
		is = *g.SignIn.People
		if page, err := fill(is.Page, values); err == nil && address(page) == nil {
			is.Page = page
		} else {
			is.Page = ""
		}
	}
	return is
}

// SignsIn is the sign-in of a connector with what somebody has typed for it just now. What stands here from before is not taken: it
// may be from somebody else, and this is about who comes in.
func (it Item) SignsIn(values map[string]string) (is SignInAt, err error) {
	g, gives := it.gift(SignIn, "")
	switch {
	case !gives:
		return is, fmt.Errorf("nobody signs in at %s", it.Name)
	case !g.LetsIn():
		return is, fmt.Errorf("%s does not say how somebody signs in there: its file needs an address and a client_id", it.Name)
	}
	typed := values
	values = map[string]string{}
	for id, v := range typed { // whoever copies an address copies its beginning and its end too
		v = strings.TrimSpace(v)
		if in := "{" + id + "}"; strings.Contains(g.Address, in+"/") {
			v = strings.TrimRight(v, "/")
		} else if strings.Contains(g.Address, "://"+in) {
			v = strings.TrimRight(strings.TrimPrefix(v, "https://"), "/")
		}
		values[id] = v
	}
	if err := it.fits(values); err != nil {
		return is, err
	}
	is = SignInAt{Name: cmp.Or(values[nameField], g.Name), Scopes: g.SignIn.Scopes, With: g.SignIn.With}
	if err := cmp.Or(line("The name", is.Name, 40), oneAlphabet(is.Name)); err != nil {
		return is, err
	}
	if is.Address, err = fill(g.Address, values); err != nil {
		return is, err
	}
	if err := address(is.Address); err != nil {
		return is, fmt.Errorf("%w. It looks like https://sign-in.example.com", err)
	}
	is.Client, err = fill(g.SignIn.ClientID, values)
	return is, err
}

// LetsIn says whether its file has all that it takes for people to sign in here with it.
func (g Gift) LetsIn() bool {
	return g.Kind == SignIn && g.By != ByAdapter && g.SignIn != nil && g.SignIn.ClientID != ""
}

// nameField is the field in which a person says how people here call a service that has no name of its own in the file.
const nameField = "name"

// OnlySignsIn says whether an account is for a sign-in and for nothing else: the one of the client, and the one with which its list of
// people is read. They are given where the sign-in is set up, and kept with it.
func (it Item) OnlySignsIn(account string) bool {
	is := false
	for _, g := range it.Gives {
		signs := g.Kind == SignIn && g.SignIn != nil && g.SignIn.ClientID != ""
		if g.Account == account && !signs {
			return false
		}
		is = is || g.Account == account || signs && g.SignIn.People != nil && g.SignIn.People.Account == account
	}
	return is
}
