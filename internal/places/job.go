package places

import (
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What the container of a job is in every place. See docs/adr/0039-each-round-has-a-box-of-its-own.md.
const (
	// BoxLabel is on an image that can hold a job: its agenity knows how, and the program that runs the commands of a project is in it.
	BoxLabel = "org.agenity.box"
	// JobProgram is the first process of a job, in the image.
	JobProgram = "/usr/local/bin/agenity"
	// JobFolder is the only one in which a job can write, besides /tmp and the other folders in its
	// memory. It is a volume without a name, which goes away with the container.
	JobFolder = "/home/agent"
	// JobTmp is how much of its memory a job can have as /tmp, in MB.
	JobTmp = 512
)

// GB says an amount of memory or disk for people.
func GB(mib int) string {
	return strings.TrimSuffix(strconv.FormatFloat(float64(mib)/1024, 'f', 1, 64), ".0") + " GB"
}

// Stdio is the standard input and output of a program as one connection.
type Stdio struct {
	R, W *os.File
	once sync.Once
}

func (s *Stdio) Read(b []byte) (int, error)  { return s.R.Read(b) }
func (s *Stdio) Write(b []byte) (int, error) { return s.W.Write(b) }
func (s *Stdio) Close() (err error) {
	s.once.Do(func() { err = errors.Join(s.W.Close(), s.R.Close()) })
	return err
}
func (s *Stdio) LocalAddr() net.Addr  { return stdioAddr{} }
func (s *Stdio) RemoteAddr() net.Addr { return stdioAddr{} }
func (s *Stdio) SetDeadline(t time.Time) error {
	return errors.Join(s.R.SetDeadline(t), s.W.SetDeadline(t))
}
func (s *Stdio) SetReadDeadline(t time.Time) error  { return s.R.SetReadDeadline(t) }
func (s *Stdio) SetWriteDeadline(t time.Time) error { return s.W.SetWriteDeadline(t) }

// OwnStdio is that of this program, for the other end.
func OwnStdio() net.Conn { return &Stdio{R: os.Stdin, W: os.Stdout} }

type stdioAddr struct{}

func (stdioAddr) Network() string { return "stdio" }
func (stdioAddr) String() string  { return "stdio" }
