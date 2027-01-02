// Package port is what Agenity needs of a place where documents lie, for the Library of a project (docs/adr/0050, 0097): a sign-in that is
// renewed, which libraries and folders are there, what has changed in them, the content of a file, and whether a person may open it now.
//
// It knows no service, and it asks in words that no service has for itself. One at which people sign in is a folder in connectors/, whose
// code says what is its own way: see registry.go. One with folders in an open form (WebDAV) needs no code, see internal/sources/folders.
package port

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Kind is a kind of source at which a person can sign in.
type Kind interface {
	Abilities() Abilities
	// Carried is the registration that a release or the house has set, empty for none. Nothing in it is a secret.
	Carried() Registration
	// Checks says what is wrong with a registration that somebody typed: the field (client or tenant) and a sentence, "" when it can be right.
	Checks(r Registration) (field, why string)
	// Page is what somebody reads and presses who connects an account. back is where a browser comes back to, "" when it cannot.
	Page(back string) Page
	// Said is the trouble for the words with which a browser came back instead of a code.
	Said(code, description string) error
	// At is the address at which people sign in and where a sign-in is renewed. The renewal token goes there and nowhere else.
	At() string

	// Browser is the address to which the browser of a person goes to sign in. back is where it comes back to.
	Browser(a Ask, back, state, verifier string) string
	// Redeem takes the code with which the browser came back.
	Redeem(ctx context.Context, a Ask, back, code, verifier string) (*Grant, error)
	// Code begins a sign-in with a code, for a browser that cannot come back here.
	Code(ctx context.Context, a Ask) (*Code, error)
	// Poll says whether the person has entered the code: a Grant, or ErrNotYet.
	Poll(ctx context.Context, a Ask, c *Code) (*Grant, error)
	// Renew gets a new access. The renewal token in it is a new one, and the old one is not used again.
	Renew(ctx context.Context, a Ask, renewal string) (*Grant, error)

	// As is the source as one signed-in person sees it. access gives the token that is good now; it is
	// asked for each request, and again with true when the source has refused the last one.
	As(access func(ctx context.Context, refused bool) (string, error)) Source
}

// Source is what one person can reach at a source.
type Source interface {
	// Changes is a page of what has changed since the mark, "" for all there is. folders are those that somebody has chosen in this
	// library: a source that tells nothing of its changes goes through them, and the others tell of the whole library.
	Changes(ctx context.Context, drive string, folders []string, mark string) (*Changes, error)
	// Open reads a file. It ends with ErrLarge when it is longer than most.
	Open(ctx context.Context, r Ref, most int64) ([]byte, error)
	// MayRead says for each of at most AtOnce items whether the person may open it at this moment. An error means that
	// nobody knows, which is no for all.
	MayRead(ctx context.Context, items []Ref) ([]bool, error)

	// Drives are the libraries that the person can choose from: their own, or those of a site by its address.
	Drives(ctx context.Context, site string) ([]Drive, error)
	// Folders are those in a folder of a library, "" for the top of it.
	Folders(ctx context.Context, drive, in string) ([]Folder, error)
}

// Given is the kind of a connection to a connected service (docs/adr/0077, docs/adr/0086). Nobody signs in there for it: whoever has one
// looks with the account that they have given for that service, and the key of it stays where it is.
const Given = "connector"

// Top is the folder at the address of such a service, and with it all that lies there. The name of each folder there ends with this sign.
const Top = "/"

// Services are the connected services in which folders with documents lie.
type Services interface {
	// All are those that are switched on, as a person finds them.
	All(person string) []Service
	// As is a service as the person sees it to whom a connection belongs. Who that is is asked for each request, and with an error
	// there is none.
	As(service, connection string, person func() (string, error)) Source
}

// Service is one of them.
type Service struct {
	ID        string `json:"id"`
	Connector string `json:"connector"` // that brings it
	Name      string `json:"name"`
	Account   bool   `json:"account"` // the person has given one, or nobody needs one
}

// Abilities is what a kind of source can do.
type Abilities struct {
	Registers bool // it lets only registered programs in, see Registration
	Sites     bool // it has libraries of others beside those of the person
}

// Page is how a service wants Agenity to be made known, and how a person takes back what they allowed. Every address in it is one of the
// service, and every word is what stands on its pages.
type Page struct {
	Permissions string `json:"permissions"` // where a person sees there which programs they have let in
	Registers   string `json:"registers"`   // where a program is made known
	Client      Typed  `json:"client"`
	Tenant      Typed  `json:"tenant"`
	// Some are the steps for a program that gets only the sites which somebody opens for it, All those for one that gets every site.
	Some []Step `json:"some"`
	All  []Step `json:"all"`
}

// Typed is a field of a registration, as the service calls it.
type Typed struct {
	Name string `json:"name"`
	Why  string `json:"why,omitempty"`
}

// Step is one thing to do there. Code is to be copied.
type Step struct {
	Does string `json:"does"`
	Code string `json:"code,omitempty"`
}

// Registration is as whom Agenity comes to a source.
type Registration struct {
	Client string `json:"client"`
	Tenant string `json:"tenant,omitempty"`
	// All asks for every site that the person may open, and not only for those that were opened for this program.
	All bool `json:"all,omitempty"`
}

// Ask is what a sign-in asks for: the person's own files, and with Sites those of sites too.
type Ask struct {
	Registration
	Sites bool `json:"sites,omitempty"`
}

// Grant is what a sign-in gives. It is never written anywhere but in the vault: see String.
type Grant struct {
	Access  string
	Ends    time.Time
	Renewal string
	Account Account // empty when it was renewed
}

func (g *Grant) String() string   { return "a sign-in" }
func (g *Grant) GoString() string { return g.String() }

// Account is who the person is at the source.
type Account struct {
	Key  string `json:"key"`  // stays the same when the name changes
	Name string `json:"name"` // as the person knows it, mostly their address
}

// Code is a sign-in that waits for a person to enter a code at another address.
type Code struct {
	Device string // the half that stays here
	User   string // the half that the person enters
	At     string
	Every  time.Duration
	Ends   time.Time
}

// Drive is a library, or what a person has of their own.
type Drive struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Own   bool   `json:"own,omitempty"`
}

// Folder is one that can be chosen.
type Folder struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url,omitempty"`
	Holds int    `json:"holds"` // files and folders, or Unknown
}

// Unknown is what a folder holds when its source does not say.
const Unknown = -1

// Ref names an item at a source. In and Name say of a file in which folder it lies and what it is called there, for a source that knows it by
// nothing else. They are empty for one that is not known here.
type Ref struct{ Drive, ID, In, Name string }

// Item is a file or a folder as a page of changes has it.
type Item struct {
	ID       string
	Parent   string // its folder
	Name     string
	URL      string // where a person opens it
	Sum      string // of its content, or something else that is another one when the content is
	Size     int64
	Changed  time.Time
	Folder   bool
	Top      bool // the library itself
	Children int  // of a folder
	Gone     bool // it was deleted. Then only the ID is sure.
}

// Changes is one page.
type Changes struct {
	Items []Item
	Next  string // where the next page is, "" at the end
	Mark  string // from which to ask the next time, only at the end
	// Again says that the mark was too old: all begins anew, at Next. What came before does not count.
	Again bool
	// Early says that the source was not asked, because it is not time yet. Nothing is known then that was not known before.
	Early bool
}

// AtOnce is how many items MayRead takes.
const AtOnce = 20

// The states of a connection or a folder. The page has a sentence for each.
const (
	SignedOut  = "signed_out" // the sign-in does not count any more
	Admin      = "admin"      // an administrator there has to allow it
	Refused    = "refused"    // the person said no
	Busy       = "busy"       // it asks to wait
	Silent     = "silent"     // it does not answer, or not in words that one understands
	Vanished   = "gone"       // a folder or library is not there, or the person may not open it
	Many       = "many"       // much has gone at once: the person is asked
	Registered = "registration"
	TooMany    = "too_large" // more files than one library can have here
	Resting    = "resting"   // what stands here could be read by the agents of others, see Options.Rests
	Off        = "off"       // the connected service is switched off, or not there any more
	NoAccount  = "account"   // the person has given no account for it, or one that it does not take
)

// Trouble is why a source did not do what it was asked for.
type Trouble struct {
	State string
	Until time.Time // of Busy
	Says  string    // the words of the source, for the log. Never a token, never the name of a file.
}

func (t *Trouble) Error() string {
	if t.Says == "" {
		return "the source: " + t.State
	}
	return fmt.Sprintf("the source: %s: %s", t.State, t.Says)
}

// StateOf is the state that an error stands for.
func StateOf(err error) string {
	if t := (*Trouble)(nil); errors.As(err, &t) {
		return t.State
	}
	return Silent
}

var (
	ErrNotYet = errors.New("the person has not entered the code yet")
	ErrLate   = errors.New("the code is too old")
	ErrLarge  = errors.New("the file is too large")
)
