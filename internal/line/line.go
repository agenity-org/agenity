// Package line connects Agenity with a container that runs somewhere else.
//
// The container calls home: it opens the connection, so no port is open there. What carries
// the bytes is a WebSocket or a data channel over a hub, and neither has to be trusted: the
// line itself is SSH, with Agenity as the server. The container knows Agenity by its key, and
// Agenity knows the container by a key that the container makes in its memory. The token that
// it was started with ties the two together and works once.
//
// Agenity opens terminals and runs commands in the container. The container opens nothing in
// Agenity but the one address for its tools, its model and its repository, and who asks there
// is decided by the line, not by what the container says. See
// docs/adr/0007-agents-call-home.md.
package line

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// The kinds of channels. Agenity opens the first two, the container the third.
const (
	terminals = "terminal@agenity.org"
	commands  = "command@agenity.org"
	home      = "home@agenity.org"
)

// alive is the request with which each side asks whether the other one is still there.
const alive = "alive@agenity.org"

// Variable is the only setting that a container gets: where its Agenity is and how it gets in.
const Variable = "AGENITY_LINE"

// Door is what a container needs for its line.
type Door struct {
	// To is a WebSocket (ws://host:9090/line, wss://...), or the hub on which Agenity has a
	// room (hub+https://hub.example).
	To string `json:"to"`
	// As names the container for Agenity.
	As string `json:"as"`
	// Token opens the line once.
	Token string `json:"token"`
	// Key is the fingerprint of Agenity's key.
	Key string `json:"key"`
}

// Address is what of Door.To a person knows: the host, and its port.
func Address(to string) string {
	if u, err := url.Parse(strings.TrimPrefix(to, "hub+")); err == nil && u.Host != "" {
		return u.Host
	}
	return to
}

func (d Door) String() string {
	b, _ := json.Marshal(d)
	return string(b)
}

// Plain is the same for a command that a person types: no shell finds a sign of its own in it.
func (d Door) Plain() string { return base64.RawURLEncoding.EncodeToString([]byte(d.String())) }

// TakeDoor reads the setting and takes it out of the environment, so that no program that is
// started later has it. The old name is there too: settings are copied to it when Agenity starts.
func TakeDoor() (Door, error) {
	text := os.Getenv(Variable)
	_ = os.Unsetenv(Variable)
	_ = os.Unsetenv(strings.Replace(Variable, "AGENITY_", "CHEPHERD_", 1))
	var d Door
	if text == "" {
		return d, errors.New("the setting " + Variable + " is missing. Agenity gives it to a container that it starts")
	}
	if plain, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(text)); err == nil {
		text = string(plain) // from the command that a person has typed, see Plain
	}
	if err := json.Unmarshal([]byte(text), &d); err != nil {
		return d, errors.New("the setting " + Variable + " cannot be read") // not why: the token is in it
	}
	if d.To == "" || d.As == "" || d.Key == "" {
		return d, errors.New("the setting " + Variable + " is not complete")
	}
	return d, nil
}

// Command is what runs in a container. Its environment is that of the image, and Env.
type Command struct {
	Argv []string `json:"argv"`
	Env  []string `json:"env,omitempty"`
	Dir  string   `json:"dir,omitempty"`
	Rows uint16   `json:"rows,omitempty"`
	Cols uint16   `json:"cols,omitempty"`
}

// ended is how a program ended.
type ended struct {
	Code  int    `json:"code"`
	Error string `json:"error,omitempty"`
}

func (e ended) err() error {
	switch {
	case e.Error != "":
		return errors.New(e.Error)
	case e.Code != 0:
		return fmt.Errorf("exit status %d", e.Code)
	}
	return nil
}

// ErrBroken: there is no line now. It can come back.
var ErrBroken = errors.New("there is no line to the computer now")

// The times that count on both sides. Tests shorten them.
var (
	handshake = 15 * time.Second // from the connection to the line
	askEvery  = 15 * time.Second // how often each side asks whether the other is there
	askLimit  = 30 * time.Second // how long it waits for the answer
)

// keepAsking ends a line whose other side does not answer any more: a computer that is
// switched off says nothing.
func keepAsking(c ssh.Conn, done <-chan struct{}) {
	for {
		select {
		case <-done:
			return
		case <-time.After(askEvery):
		}
		answered := make(chan struct{})
		go func() {
			defer close(answered)
			_, _, _ = c.SendRequest(alive, true, nil)
		}()
		select {
		case <-done:
			return
		case <-answered:
		case <-time.After(askLimit):
			_ = c.Close()
			return
		}
	}
}

// answerAlive answers the requests of the other side; there is no other kind.
func answerAlive(reqs <-chan *ssh.Request) {
	for r := range reqs {
		if r.WantReply {
			_ = r.Reply(r.Type == alive, nil)
		}
	}
}

// both carries bytes in both directions until one side has ended, and closes both.
func both(a, b io.ReadWriteCloser) {
	done := make(chan struct{}, 2)
	carry := func(to, from io.ReadWriteCloser) {
		_, _ = io.Copy(to, from)
		if half, ok := to.(interface{ CloseWrite() error }); ok {
			_ = half.CloseWrite()
		} else {
			_ = to.Close()
		}
		done <- struct{}{}
	}
	go carry(a, b)
	go carry(b, a)
	<-done
	<-done
	_ = a.Close()
	_ = b.Close()
}

func openChannel(c ssh.Conn, kind string, what any) (ssh.Channel, <-chan *ssh.Request, error) {
	b, err := json.Marshal(what)
	if err != nil {
		return nil, nil, err
	}
	ch, reqs, err := c.OpenChannel(kind, b)
	var refused *ssh.OpenChannelError
	if errors.As(err, &refused) {
		return nil, nil, &Refusal{refused.Message}
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrBroken, err)
	}
	return ch, reqs, nil
}

// Refusal is why the other side does not do what it was asked for.
type Refusal struct{ Why string }

func (r *Refusal) Error() string { return r.Why }
