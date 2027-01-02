package discovery

import (
	"bytes"
	"crypto/sha256"
	"io"
	"net/http"
	"sync"

	"github.com/agenity-org/agenity/internal/forge"
)

// A service can count the questions of an hour, and not those to which it answers "nothing has changed" (304) when they come
// with a login (forge.Facts.Unchanged). Agenity asks the same things again and again, so it keeps the last answers in its
// memory, each for the login that it was given to.
type seen struct {
	key  [sha256.Size]byte
	tag  string // of the server, for this answer
	body []byte
}

const mostSeen = 32 << 20 // bytes of answers. Then it begins anew, and with that the ones for logins that are over go too

var answers = struct {
	sync.Mutex
	of   map[[sha256.Size]byte]seen
	size int
}{of: map[[sha256.Size]byte]seen{}}

// before is what the server has answered to this question, and it asks only for what is different from that.
func before(kind Kind, req *http.Request, token string) (was seen) {
	if e, _ := forge.Of(kind); !e.Unchanged || req.Method != http.MethodGet || token == "" {
		return was
	}
	key := sha256.Sum256([]byte(token + "\n" + req.URL.String()))
	answers.Lock()
	was = answers.of[key]
	answers.Unlock()
	if was.key = key; was.tag != "" {
		req.Header.Set("If-None-Match", was.tag)
	}
	return was
}

// or puts the answer of before into resp when it still holds, and keeps a new one.
func (was seen) or(resp *http.Response) {
	switch tag := resp.Header.Get("ETag"); {
	case resp.StatusCode == http.StatusNotModified && was.tag != "":
		resp.StatusCode, resp.Body = http.StatusOK, io.NopCloser(bytes.NewReader(was.body))
	case resp.StatusCode == http.StatusOK && was.key != [sha256.Size]byte{} && tag != "":
		body, err := io.ReadAll(io.LimitReader(resp.Body, mostSeen))
		resp.Body = io.NopCloser(bytes.NewReader(body))
		if err != nil || len(body) > mostSeen/8 { // half an answer is none, and whoever reads it says so
			return
		}
		answers.Lock()
		defer answers.Unlock()
		if answers.size += len(body) - len(answers.of[was.key].body); answers.size > mostSeen {
			clear(answers.of)
			answers.size = len(body)
		}
		answers.of[was.key] = seen{was.key, tag, body}
	}
}
