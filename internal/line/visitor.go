package line

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net"
	"sync"

	"golang.org/x/crypto/ssh"
)

// Why an Agenity does not let a visitor in.
var (
	ErrUsed     = errors.New("somebody else has used it before")
	ErrLate     = errors.New("its time is over")
	ErrNoMore   = errors.New("it is not valid (any more)")
	ErrSomebody = errors.New("somebody else answers in the place of Agenity")
)

// Visit is a line from one Agenity to another one. Whoever opened it can ask the other one,
// and that is all: at this end nobody starts, reads or opens anything over it.
type Visit struct {
	conn ssh.Conn
	done chan struct{}
	once sync.Once
}

// Call opens a line to the Agenity behind the door. Its token is only needed for the first one:
// from then on the key opens it. The line stands until ctx ends, or one side closes it.
func Call(ctx context.Context, door Door, key ed25519.PrivateKey, dial func(context.Context) (net.Conn, error)) (*Visit, error) {
	signer, err := ssh.NewSignerFromSigner(key)
	if err != nil {
		return nil, err
	}
	conn, chans, reqs, why, err := knock(ctx, dial, door, signer)
	switch {
	case err == nil:
	case errors.Is(err, ErrSomebody):
		return nil, ErrSomebody
	case why == "": // the connection broke, and the other one has not decided
		return nil, err
	case why == errUsed.Error():
		return nil, ErrUsed
	case why == errLate.Error():
		return nil, ErrLate
	default:
		return nil, ErrNoMore
	}
	v := &Visit{conn: conn, done: make(chan struct{})}
	go answerAlive(reqs)
	go keepAsking(conn, v.done)
	go func() {
		for one := range chans {
			_ = one.Reject(ssh.Prohibited, "nothing is opened here")
		}
	}()
	stop := context.AfterFunc(ctx, v.Close)
	go func() { _ = conn.Wait(); stop(); v.Close() }()
	return v, nil
}

// Dial opens a way to what the other Agenity answers there (Host.ServeHome).
func (v *Visit) Dial(ctx context.Context) (net.Conn, error) {
	ch, reqs, err := openChannel(v.conn, home, nil)
	if err != nil {
		return nil, err
	}
	go ssh.DiscardRequests(reqs)
	ours, theirs := net.Pipe() // who speaks HTTP wants deadlines, and a channel has none
	go both(ch, theirs)
	return ours, nil
}

// Done is closed when the line has ended.
func (v *Visit) Done() <-chan struct{} { return v.done }

// Close ends the line.
func (v *Visit) Close() {
	v.once.Do(func() {
		close(v.done)
		_ = v.conn.Close()
	})
}
