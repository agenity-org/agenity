package standin

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
)

type asked struct {
	Method string
	Params struct{ Name string }
}

// readAgain reads a question and leaves it there for the next one who reads it.
func readAgain(r *http.Request) (q asked, err error) {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return q, err
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	if len(b) > 0 {
		err = json.Unmarshal(b, &q)
	}
	return q, err
}
