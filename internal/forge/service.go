package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Service is what a Git service does in its own way. What it returns is as the server says it: whoever asks looks at it
// before a person sees it.
type Service interface {
	// API is where a server at this address answers, "" when there cannot be one of this service.
	API(home string) string
	// In is where the repository with this path answers there.
	In(api, path string) string
	// Whose says who an account is.
	Whose(ctx context.Context, at Server) (Person, error)
	// Repositories are those that an account may use, by their owners: first the person, then the others by their names.
	Repositories(ctx context.Context, at Server) (Identity, []Org, error)
	// Create makes a repository for the person of an account, with a first commit in it: a clone of an empty one has no
	// branch to work on. A name that is taken is ErrNameTaken.
	Create(ctx context.Context, at Server, name string, private bool) (Repo, error)
	// Repository is one of them, nil where the service has no tickets (Facts.NoTickets).
	Repository(at Server) Repository
}

// Asker sends requests with an account. Another one comes only when the first is refused.
type Asker interface {
	// AskAt sends a request to an address of the server, and reads the answer into out.
	AskAt(ctx context.Context, method, address string, body, out any) error
	// Account is nil when there is one to ask with, and says else why not. Only an account hears what it may do.
	Account() error
}

// Server is where a service answers, and the repository that it is about.
type Server struct {
	Asker
	Anybody Asker // asks without an account: what everybody sees
	Kind    Kind
	Name    string // as a person calls it: "Forge at git.example.org"
	Home    string // its address, as the account has it
	API     string // where it answers
	Path    string // of the repository: owner/name, "" for none
	Repo    string // where that one answers
}

// Ask sends a request about the repository.
func (s Server) Ask(ctx context.Context, method, path string, body, out any) error {
	return s.AskAt(ctx, method, s.Repo+path, body, out)
}

// Mine reads the repository as an account sees it. Only that one can say what it may do there.
func (s Server) Mine(ctx context.Context, out any) error {
	if err := s.Account(); err != nil {
		return err
	}
	return s.Ask(ctx, http.MethodGet, "", nil, out)
}

// There says whether something of the repository has this address.
func (s Server) There(ctx context.Context, path string) (bool, error) {
	err := s.Ask(ctx, http.MethodGet, path, nil, &struct{}{})
	return err == nil, UnlessGone(err)
}

// Makes sends the request that makes a repository. The refusal of a name that is taken is ErrNameTaken.
func (s Server) Makes(ctx context.Context, address string, send, out any) error {
	err := s.AskAt(ctx, http.MethodPost, address, send, out)
	var refused *HTTPError
	if !errors.As(err, &refused) {
		return err
	}
	said := strings.Contains(strings.ToLower(refused.Said), "already")
	if refused.Status == http.StatusConflict || said && (refused.Status == http.StatusUnprocessableEntity || refused.Status == http.StatusBadRequest) {
		return fmt.Errorf("%w: %w", ErrNameTaken, err)
	}
	return err
}

// Person is who an account is.
type Person struct {
	Login string // by which the service knows them
	Name  string // as they call themselves
	// Address is the one for their commits that they let others see, "" when the service has none.
	Address string
}

// Identity is an account as the page shows it.
type Identity struct {
	Login       string `json:"login"`
	DisplayName string `json:"display_name,omitempty"`
	Email       string `json:"email,omitempty"`
	AvatarURL   string `json:"avatar_url,omitempty"`
}

// Org is an owner of repositories: a person, an organization, a group or a workspace.
type Org struct {
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	Repos     []Repo `json:"repos"`
}

// Repo is a repository that can become a project.
type Repo struct {
	Name          string    `json:"name"`
	FullName      string    `json:"full_name"`
	DefaultBranch string    `json:"default_branch"`
	Visibility    string    `json:"visibility"` // "public" | "private"
	CloneURL      string    `json:"clone_url"`  // without a name or a token in it
	UpdatedAt     time.Time `json:"updated_at"`
}

// Visibility is how a Repo says whether it is private.
func Visibility(private bool) string {
	if private {
		return "private"
	}
	return "public"
}

// Repository is one at a server: its tickets, its pull requests and its files.
type Repository interface {
	Tickets
	Epics
	Past
	Pulls
	Branches
	Files
	// Mark puts a status at a commit. Another one of the same name takes the place of the one before.
	Mark(ctx context.Context, commit string, m Mark) error
	// Public says whether people outside of the project can read the repository. What the server does not plainly call
	// private is public.
	Public(ctx context.Context) (bool, error)
}

// Tickets are the issues of a repository.
type Tickets interface {
	// List has the newest tickets first, of "open", "closed" or "all". more says that there are others.
	List(ctx context.Context, state string) (found []Issue, more bool, err error)
	Read(ctx context.Context, number int) (Issue, error)
	// Comments has the newest ones of a ticket, the oldest of them first. many is how many it has.
	Comments(ctx context.Context, number, many int) ([]Comment, error)
	Create(ctx context.Context, title, text string) (Issue, error)
	// Change returns what the ticket is then: a server leaves out in silence what the account may not change.
	Change(ctx context.Context, number int, to Change) (Issue, error)
	Comment(ctx context.Context, number int, text string) (id int64, err error)
	// Label gives a ticket a label, which it makes when the repository has none of that name. Unlabel takes one away.
	Label(ctx context.Context, number int, l Label) error
	Unlabel(ctx context.Context, number int, l Label) error
	// Relabel gives a ticket a label first, none when it has no name, and takes away then what loses says. So a refusal
	// leaves the ticket as it was.
	Relabel(ctx context.Context, number int, gets Label, loses func(Label) bool) error
	// TicketsOff says whether the repository has none, by its settings.
	TicketsOff(ctx context.Context) (bool, error)
}

// Epics are the milestones of a repository.
type Epics interface {
	// Epics are all of them, also the closed ones.
	Epics(ctx context.Context) ([]Epic, error)
	// WriteEpic makes one when number is 0, and changes the one with that number otherwise.
	WriteEpic(ctx context.Context, number int, to EpicChange) (Epic, error)
}

// Past is what the server remembers. A zero since asks for all.
type Past interface {
	// Changed are the tickets that were changed since then, open and closed.
	Changed(ctx context.Context, since time.Time) ([]Issue, error)
	// Happened is what was done to these tickets. A server that has one list for all of them can also tell of others.
	Happened(ctx context.Context, tickets []int, since time.Time) ([]Event, error)
	// About is Happened for one ticket, in a number of requests that others have no part in.
	About(ctx context.Context, ticket int, since time.Time) ([]Event, error)
	// Works are the pull requests that were changed since then, the newest first.
	Works(ctx context.Context, since time.Time) ([]Work, error)
}

// Pulls are the pull requests of a repository.
type Pulls interface {
	// Fork is where the account can push its work, made when there is none.
	Fork(ctx context.Context) (Fork, error)
	// Offer opens a pull request, or returns the one that is open for this branch already.
	Offer(ctx context.Context, from Fork, branch, title, text string) (Pull, error)
	Pull(ctx context.Context, number int) (Pull, error)
	// Merge does it only when the pull request still ends with this commit.
	Merge(ctx context.Context, number int, commit string) error
	Remark(ctx context.Context, number int, text string) error
	// Own are the pull requests whose branch lies in the repository itself, the newest first. Of branch "" they are all that
	// are open, else those of that branch in any state.
	Own(ctx context.Context, branch string, page int) (some []Pull, more bool, err error)
}

// Branches are those of a repository.
type Branches interface {
	// Branch makes one from the newest state of the main branch. One that is there already stays.
	Branch(ctx context.Context, name string) error
	HasBranch(ctx context.Context, name string) (bool, error)
	// Messages are those of the newest commits of a branch, "" for the main one, and none where there is no such branch.
	Messages(ctx context.Context, branch string) ([]string, error)
}

// Files are those of a repository. A file is named by the ID that Git gives to its content.
type Files interface {
	// Lies is the ID of the file with this path on the main branch, and its address. The ID is "" when there is none, and
	// Folder when that is a folder.
	Lies(ctx context.Context, path string) (id, link string, err error)
	// Text is a file as it is on a branch, "" for the main one. there is false when there is none.
	Text(ctx context.Context, path, branch string) (content []byte, id string, there bool, err error)
	// Write puts a file on a branch, "" for the main one, in one commit. id is that of the file that it takes the place of,
	// "" for a new one. link is its address where the server names one.
	Write(ctx context.Context, f File, content []byte, message string) (link string, err error)
	// Remove takes away the file that has this ID from the main branch.
	Remove(ctx context.Context, f File, message string) error
	// Tree is a page of the files on the main branch, none where nothing lies there yet.
	Tree(ctx context.Context, page int) (some []File, more bool, err error)
}

// Folder is the ID of what is no file.
const Folder = "folder"

// File is one of a repository.
type File struct {
	Path, ID string
	Branch   string // "" for the main one
}

// Issue is a ticket as the server has it.
type Issue struct {
	Number    int
	Title     string
	Text      string
	Closed    bool
	Labels    []Label
	Author    string
	Assignees []string
	URL       string
	Comments  int // how many
	Created   time.Time
	Updated   time.Time
	Ended     *time.Time // when it was closed
	Dropped   bool       // closed, but not because it was done
	Why       string     // it was closed, in the word of the server
	Epic      *Epic      // that it belongs to, nil for none
}

// Label is one of a ticket.
type Label struct {
	Name  string `json:"name"`
	Color string `json:"color,omitempty"` // six digits without a sign before them

	ID int64 `json:"-"` // where the server takes one away by its number
}

// Comment is one at a ticket.
type Comment struct {
	ID      int64     `json:"id"`
	Author  string    `json:"author"`
	Created time.Time `json:"created"`
	Text    string    `json:"text"`
}

// Change is what is to be different at a ticket. What is nil stays.
type Change struct {
	Title, Text *string
	Closed      *bool
	Dropped     bool    // with Closed: nobody wants it any more. Not each server keeps that
	Assignee    *string // the name at the Git server, "" for nobody
	Epic        *int    // its number, 0 for none
}

// Epic is what several tickets are together: a milestone.
type Epic struct {
	Number int    `json:"number"` // by which the server puts a ticket into it
	Name   string `json:"name"`
	Text   string `json:"text,omitempty"`
	URL    string `json:"url,omitempty"`
	Closed bool   `json:"closed,omitempty"` // at the server. That it is done says ledger.Whole
}

// EpicChange is what is to be different at one. What is nil stays.
type EpicChange struct {
	Name, Text *string
	Closed     *bool
}

// What can happen to a ticket.
const (
	Labeled   = "labeled"
	Unlabeled = "unlabeled"
	Closed    = "closed"
	Reopened  = "reopened"
)

// Event is something that happened to a ticket.
type Event struct {
	ID      int64
	Ticket  int
	At      time.Time
	What    string // one of those above. Another one means nothing
	Label   string
	Why     string // it was closed, "" when the event does not say it: then the ticket does
	Dropped bool
}

// Work is a pull request with its times.
type Work struct {
	Number              int
	Title, Text, Branch string
	Opened, Updated     time.Time
	Merged              *time.Time
	Author              string
}

// Pull is a pull request. Some services have another word for it.
type Pull struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Commit string `json:"commit"` // its newest one
	Into   string `json:"into"`   // the branch
	Branch string `json:"-"`      // from which it comes
	Author string `json:"author"`
	Open   bool   `json:"open"`
	Merged bool   `json:"merged"`
	Title  string `json:"title"`
	Clash  bool   `json:"-"` // the server says that it cannot be merged as it is: both sides have changed the same lines. Some say so too while they look

	Files   string `json:"files,omitempty"` // how many it changes, "" when the server does not say it; one says "1000+"
	Added   *int   `json:"added,omitempty"` // lines
	Removed *int   `json:"removed,omitempty"`
}

// Fork is where somebody works who may not write to the repository.
type Fork struct {
	Repo   string // its address, to push to
	Branch string // of the repository, into which the work goes
	Own    bool   // it is the repository itself: the account may write there

	Owner string // for the service: whose it is
	ID    int64  // for the service: its number
}

// Mark is a status at a commit.
type Mark struct {
	ID    int64  // a later one has a higher number
	State string // "pending", "success", "failure" or "error": nobody can say
	Name  string
	Words string
	By    string // the login that wrote it
}

// Late is a service whose list shows for a while what was before. Written are the tickets that were changed through this
// program a moment ago, the newest first: read by themselves they are as they are.
type Late interface{ Written() []int }

// EpicPages is a service that does not say the address of an epic. It is made from that of a ticket in the same repository,
// "" when that one does not tell it.
type EpicPages interface {
	EpicPage(ticket string, epic int) string
}

// Reviewed is a service that says for which commit somebody has agreed.
type Reviewed interface {
	// Reviews are those of a pull request, the oldest first.
	Reviews(ctx context.Context, number int) ([]Review, error)
}

// Review is what somebody has said about a commit of a pull request.
type Review struct {
	By     string
	Says   bool // it is a yes or a no, and not only a remark
	Passed bool // it is a yes
	Over   bool // it was taken back
	Counts bool // the word of its author counts there
	Commit string
	Text   string
	At     time.Time
}

// Keeper is a service that can keep its main branch for one login. Agenity needs that only where it runs the server itself.
type Keeper interface {
	// Keep gives a branch the rule that only this login merges into it, and where status is not "", only what has a good
	// one of that name. A rule that is there stays, and gets what it lacks of that. Of others nothing is taken away but
	// that these may merge. A branch that nobody has closed is closed only for a status.
	Keep(ctx context.Context, branch, login, status string, others []string) error
	// Keeps says whether the main branch takes only what has a good status of this name.
	Keeps(ctx context.Context, status string) (bool, error)
	// Marks are the statuses of a commit.
	Marks(ctx context.Context, commit string) ([]Mark, error)
}
