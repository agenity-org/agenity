package drive

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"strconv"
)

// Between Agenity and the carrier stands a terminal, and whatever carries that: a container, a
// Pod, a line to another computer. Other text can come in between, and a part can be missing. So
// each message is one line of its own that begins with a sign which no JSON has, and each line of
// the program has its number and a sum over it.
//
// From the carrier:
//
//	hello <store> <last> <version>   it is there. last is the newest number of the store
//	line <n> <sum> <kind><text>      see the kinds below
//	took <run> <id>                  the program has been given that
//
// To the carrier:
//
//	who                              say hello again
//	from <store> <n>                 send what comes after n
//	got <n>                          so much has arrived, and more can come
//	kept <n>                         the log has it, and the carrier can throw it away
//	tell <run> <id> <text>           give the program this line, once
//	again <run>                      the program hangs: end it, and start it again
//	stop                             end the program, and yourself
const sign = 0x1e

const frameVersion = 1

// The kinds of lines in the store of a carrier.
const (
	lineOut   = 'L' // the program said it
	lineErr   = 'S' // the program said it where it writes its faults
	lineLong  = 'X' // it was longer than mostLine: how long, and how it begins
	lineBegan = 'R' // the program was started, with the ID of this run
	lineEnded = 'E' // it has ended: the run and the code
	lineAlone = 'A' // the carrier itself has answered a question, see allowed
)

const (
	mostLine = 8 << 20 // of the program. What is longer is no message of an agent
	mostHead = 4 << 10 // of a longer one that is kept
	mostText = mostLine + 1<<10
)

var sums = crc32.MakeTable(crc32.Castagnoli)

func frame(verb string, fields ...any) []byte {
	b := append([]byte{sign}, verb...)
	for _, f := range fields {
		b = append(b, ' ')
		if raw, ok := f.([]byte); ok {
			b = append(b, raw...)
		} else {
			b = fmt.Append(b, f)
		}
	}
	return append(b, '\n')
}

func lineFrame(n int64, text []byte) []byte {
	b := make([]byte, 0, len(text)+32)
	b = append(b, sign)
	b = append(b, "line "...)
	b = strconv.AppendInt(b, n, 10)
	b = append(b, ' ')
	b = strconv.AppendUint(b, uint64(crc32.Checksum(text, sums)), 16)
	b = append(b, ' ')
	b = append(b, text...)
	return append(b, '\n')
}

// readLine reads what comes after "line ".
func readLine(rest []byte) (n int64, text []byte, ok bool) {
	number, rest, _ := bytes.Cut(rest, []byte{' '})
	sum, text, has := bytes.Cut(rest, []byte{' '})
	n, err := strconv.ParseInt(string(number), 10, 64)
	want, err2 := strconv.ParseUint(string(sum), 16, 32)
	return n, text, has && err == nil && err2 == nil && len(text) > 0 && crc32.Checksum(text, sums) == uint32(want)
}

// split finds the messages in what comes out of a terminal. What stands between them is other.
type split struct {
	rest  []byte
	frame func(verb string, rest []byte)
	other func([]byte)
}

func (s *split) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		if len(s.rest) == 0 { // not within a message
			at := bytes.IndexByte(p, sign)
			if at != 0 {
				text := p
				if at > 0 {
					text = p[:at]
				}
				s.other(text)
				p = p[len(text):]
				continue
			}
		}
		end := bytes.IndexByte(p, '\n')
		if end < 0 {
			if len(s.rest)+len(p) > mostText { // no message is that long
				s.rest = nil
				return n, nil
			}
			s.rest = append(s.rest, p...)
			return n, nil
		}
		line := p[:end]
		if len(s.rest) > 0 {
			line = append(s.rest, line...)
		}
		s.rest, p = nil, p[end+1:]
		verb, rest, _ := bytes.Cut(bytes.TrimSuffix(line[1:], []byte{'\r'}), []byte{' '})
		s.frame(string(verb), rest)
	}
	return n, nil
}
