package memory

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"path"
	"strings"

	"github.com/agenity-org/agenity/internal/persistence"
)

// slow says that to read such a file takes seconds. What was found in it is kept beside its passages, and opened from there.
func slow(name string) bool { return strings.EqualFold(path.Ext(name), ".pdf") }

// packed is a reading as it is kept.
type packed struct {
	Pieces []packedPiece `json:"pieces"`
	Left   left          `json:"left,omitempty"`
}

type packedPiece struct {
	Place string    `json:"place,omitempty"`
	Head  string    `json:"head,omitempty"`
	Body  string    `json:"body,omitempty"` // of one without paragraphs, else it is made of them
	Parts []Passage `json:"parts,omitempty"`
}

// pack takes pieces that have passed the guard.
func pack(pieces []piece, rest left) ([]byte, error) {
	all := packed{Left: rest}
	for _, p := range pieces {
		one := packedPiece{Place: p.place, Head: p.head, Body: p.body, Parts: p.parts}
		if len(p.parts) > 0 {
			one.Body = ""
		}
		all.Pieces = append(all.Pieces, one)
	}
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if err := json.NewEncoder(z).Encode(all); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil { // the end of it is written here
		return nil, err
	}
	return b.Bytes(), nil
}

func unpack(content []byte) (r reading, err error) {
	z, err := gzip.NewReader(bytes.NewReader(content))
	if err != nil {
		return r, err
	}
	var all packed
	if err := json.NewDecoder(z).Decode(&all); err != nil {
		return r, err
	}
	r.left = all.Left
	for _, p := range all.Pieces {
		one := piece{place: p.Place, head: p.Head, body: p.Body, parts: p.Parts}
		if len(p.Parts) > 0 {
			body := make([]string, len(p.Parts))
			for i, part := range p.Parts {
				body[i] = part.Text
			}
			one.body = strings.Join(body, "\n\n")
		}
		r.pieces = append(r.pieces, one)
	}
	return r, nil
}

// kept is what was found in a slow file when it was learned, or why nothing was. is is false when this version of it is
// another one than that.
func (k *Keeper) kept(ctx context.Context, ids []int64, dir, version, name string, s *persistence.MemorySource) (r reading, why string, is bool, err error) {
	if s == nil || !slow(name) {
		return r, "", false, nil
	}
	sum, err := repository{dir}.git(ctx, nil, "rev-parse", "--verify", "--quiet", version+":"+name)
	if err != nil || strings.TrimSpace(string(sum)) != s.Sum { // when it is not there at all, whoever reads it says so
		return r, "", false, nil
	}
	switch why, unread := strings.CutPrefix(s.Kind, Unread); {
	case why == "pdf": // from before they were read
		return r, "", false, nil
	case unread:
		return r, why, true, nil
	}
	content, err := k.o.Store.Reading(ctx, ids, s.ID)
	if err != nil || content == nil {
		return r, "", false, err
	}
	r, err = unpack(content)
	return r, "", err == nil, nil // one that is damaged is read anew
}
