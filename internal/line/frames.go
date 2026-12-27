package line

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"sync"
)

// What goes over the channel of a terminal: frames of a kind, a length and that many bytes.
// Output and input carry where they begin, counted from the start of the program. So whoever
// connects again says how much it has, and nothing comes twice or is left out.
const (
	hello  = 'h' // to Agenity, first: a greeting
	output = 'o' // to Agenity: at, bytes
	sized  = 's' // to Agenity: a size, for the output behind it that was made before Agenity came
	typed  = 'a' // to Agenity: how much input the program has got
	over   = 'e' // to Agenity: ended. All output went before it
	input  = 'i' // to the container: at, bytes
	resize = 'r' // to the container: a size
	signal = 'g' // to the container: a number
	enough = 'd' // to the container: Agenity knows that the program has ended
)

const (
	mostInFrame = 32 << 10
	longest     = 1 << 20 // nobody sends a longer frame
)

// attach is what Agenity wants of a terminal when it opens the channel.
type attach struct {
	Name  string   `json:"name"`
	Start *Command `json:"start,omitempty"` // when there is no terminal of this name yet
	From  int64    `json:"from"`            // the output that it has already
}

type greeting struct {
	Typed int64 `json:"typed"` // the input that the program has got so far
}

type size struct {
	Rows uint16 `json:"rows"`
	Cols uint16 `json:"cols"`
}

// framed writes frames from several goroutines and reads them in one.
type framed struct {
	mu sync.Mutex
	to io.Writer
	r  *bufio.Reader
}

func frames(ch io.ReadWriter) *framed { return &framed{to: ch, r: bufio.NewReaderSize(ch, 64<<10)} }

func (f *framed) send(kind byte, parts ...[]byte) error {
	b := make([]byte, 5, 5+mostInFrame+8)
	for _, p := range parts {
		b = append(b, p...)
	}
	b[0] = kind
	binary.BigEndian.PutUint32(b[1:], uint32(len(b)-5))
	f.mu.Lock()
	defer f.mu.Unlock()
	_, err := f.to.Write(b)
	return err
}

func (f *framed) sendJSON(kind byte, v any) error {
	b, _ := json.Marshal(v) // only our own types
	return f.send(kind, b)
}

// sendAt sends bytes that begin at a place, in as many frames as it takes.
func (f *framed) sendAt(kind byte, at int64, b []byte) error {
	for len(b) > 0 {
		n := min(len(b), mostInFrame)
		if err := f.send(kind, place(at), b[:n]); err != nil {
			return err
		}
		at, b = at+int64(n), b[n:]
	}
	return nil
}

func (f *framed) next() (kind byte, b []byte, err error) {
	var head [5]byte
	if _, err := io.ReadFull(f.r, head[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(head[1:])
	if n > longest {
		return 0, nil, errOdd
	}
	b = make([]byte, n)
	_, err = io.ReadFull(f.r, b)
	return head[0], b, err
}

var errOdd = errors.New("the other side of the line says something that nobody understands")

func place(at int64) []byte { return binary.BigEndian.AppendUint64(nil, uint64(at)) }

func placeOf(b []byte) (at int64, rest []byte, err error) {
	if len(b) < 8 {
		return 0, nil, errOdd
	}
	if at = int64(binary.BigEndian.Uint64(b)); at < 0 {
		return 0, nil, errOdd
	}
	return at, b[8:], nil
}
