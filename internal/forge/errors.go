package forge

import (
	"errors"
	"fmt"
	"net/http"
)

// HTTPError is the refusal of a server.
type HTTPError struct {
	Kind   Kind
	Status int
	Path   string // of the request
	Said   string // the beginning of the answer, for the log
}

func (e *HTTPError) Error() string {
	text := fmt.Sprintf("%s %d on %s", e.Kind, e.Status, e.Path)
	if e.Said != "" {
		text += ": " + e.Said
	}
	return text
}

var (
	// ErrOtherServer is an answer that leads to another server.
	ErrOtherServer = errors.New("the answer leads to another server")
	// ErrNoAnswer is an answer that is not that of a git host: a web page, for example.
	ErrNoAnswer = errors.New("this is not the answer of a git host")
	// ErrNoUser is an answer to the question whose account it is that names nobody.
	ErrNoUser = fmt.Errorf("%w: it names no user", ErrNoAnswer)
	// ErrNameTaken is the answer of a git host that has a repository of this name already.
	ErrNameTaken = errors.New("there is a repository of this name already")
)

// Refusal is a sentence for a person about what could not be done. Its status is never 401: at that the page asks a person
// to sign in to Agenity again.
type Refusal struct {
	Status int
	Words  string
}

func (e Refusal) Error() string { return e.Words }

// Status is that of a refusal of the server, 0 for another error.
func Status(err error) int {
	var said *HTTPError
	if errors.As(err, &said) {
		return said.Status
	}
	return 0
}

// UnlessGone is nil when there was nothing to take away.
func UnlessGone(err error) error {
	if Status(err) == http.StatusNotFound {
		return nil
	}
	return err
}

// UnlessEmpty is nil for a repository in which nothing lies: some say 404 then, and others 409.
func UnlessEmpty(err error) error {
	if Status(err) == http.StatusConflict {
		return nil
	}
	return UnlessGone(err)
}

// NoTicket is for a number that a pull request has, where both are counted together.
func NoTicket(number int) error {
	return Refusal{Status: http.StatusNotFound, Words: fmt.Sprintf("#%d is a pull request in this repository and no issue.", number)}
}

// MayNot is for what a server left out in silence.
func (s Server) MayNot() error {
	return &HTTPError{Kind: s.Kind, Status: http.StatusForbidden, Path: s.Repo, Said: "left out in silence"}
}

// Nobody is for a ticket that was to be given to somebody whom the server does not know there.
func (s Server) Nobody(name string) error {
	if name == "" {
		return s.MayNot()
	}
	return Refusal{http.StatusUnprocessableEntity, fmt.Sprintf("An issue here cannot be given to “%s”. It has to be the name of somebody at %s who works in this repository.", name, s.Name)}
}
