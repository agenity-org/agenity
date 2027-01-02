// Package rooms is how Agenities that nobody can reach from outside find each other: through a
// room on a hub. A room belongs to a key. Its owner says which other keys may come in, and
// only they and the owner see that it is there. The hub carries how two computers find each
// other and nothing else: what they say then goes from one to the other and is encrypted
// between them. It knows a room by its key alone, and keeps none of it on a disk.
package rooms

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/agenity-org/agenity/internal/webrtcrtc"
)

// Sentence is what a hub with rooms answers an Agenity that does not know them.
const Sentence = "This hub keeps rooms now, and an Agenity of a version before 0.18 has none: nobody was told that you are here, and no message was passed on. Update Agenity, and invite the others into a project there."

const (
	speaks  = "Agenity-Hub" // the header by which a hub says that it knows rooms
	version = "2"

	headKey   = "Agenity-Key"
	headTime  = "Agenity-Time"
	headOnce  = "Agenity-Once"
	headProof = "Agenity-Proof"

	clocks = 5 * time.Minute // so far may two clocks be apart
)

// Of is the name of the room of a key, and of a key in a room. fingerprint is as SSH writes it.
func Of(fingerprint string) string {
	return strings.NewReplacer("+", "-", "/", "_").Replace(strings.TrimPrefix(fingerprint, "SHA256:"))
}

// Name is Of for a key itself.
func Name(key ed25519.PublicKey) string {
	k, err := ssh.NewPublicKey(key)
	if err != nil {
		return ""
	}
	return Of(ssh.FingerprintSHA256(k))
}

// Fingerprint is the key as SSH writes it.
func Fingerprint(key ed25519.PublicKey) string {
	k, err := ssh.NewPublicKey(key)
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(k)
}

// KeyOf is the key with which somebody knocks who has an invitation and is not known yet.
// Whoever holds the token has it, and nobody can get the token back from it.
func KeyOf(token string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("agenity-invitation-1\n" + token))
	return ed25519.NewKeyFromSeed(seed[:])
}

// what is signed for a request. SSH signs with the same keys, and nothing that it signs begins
// like this.
func what(r *http.Request, at, once string, body []byte) []byte {
	return fmt.Appendf(nil, "agenity-hub-2\n%s\n%s\n%s\n%s\n%x", r.Method, r.URL.RequestURI(), at, once, sha256.Sum256(body))
}

func sign(r *http.Request, key ed25519.PrivateKey, body []byte) {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // never fails
	at, once := strconv.FormatInt(time.Now().Unix(), 10), base64.RawURLEncoding.EncodeToString(b)
	r.Header.Set(headKey, base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey)))
	r.Header.Set(headTime, at)
	r.Header.Set(headOnce, once)
	r.Header.Set(headProof, base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, what(r, at, once, body))))
}

var errProof = errors.New("the request is not signed, or not as it should be. Is the clock of this computer right?")

// signer is the name of the key that a request comes from.
func signer(r *http.Request, body []byte) (name, once string, sent int64, err error) {
	key, bad := base64.RawURLEncoding.DecodeString(r.Header.Get(headKey))
	proof, worse := base64.RawURLEncoding.DecodeString(r.Header.Get(headProof))
	at, once := r.Header.Get(headTime), r.Header.Get(headOnce)
	sent, worst := strconv.ParseInt(at, 10, 64)
	if bad != nil || worse != nil || worst != nil || len(key) != ed25519.PublicKeySize || len(once) < 16 || len(once) > 64 ||
		time.Since(time.Unix(sent, 0)).Abs() > clocks || !ed25519.Verify(key, what(r, at, once, body), proof) {
		return "", "", 0, errProof
	}
	return Name(key), once, sent, nil
}

// farewell is what an owner signs for a key that may not come in any more. The hub shows it
// to that key alone, and cannot make one itself.
func farewell(room, key string) []byte {
	return fmt.Appendf(nil, "agenity-farewell-2\n%s\n%s", room, key)
}

// Farewell is the note for a key that may not come in any more.
func Farewell(owner ed25519.PrivateKey, key string) string {
	public := owner.Public().(ed25519.PublicKey)
	return base64.RawURLEncoding.EncodeToString(slicesConcat(public, ed25519.Sign(owner, farewell(Name(public), key))))
}

// isFarewell says whether the owner of the room has written the note for this key.
func isFarewell(note, room, key string) bool {
	b, err := base64.RawURLEncoding.DecodeString(note)
	if err != nil || len(b) != ed25519.PublicKeySize+ed25519.SignatureSize {
		return false
	}
	public := ed25519.PublicKey(b[:ed25519.PublicKeySize])
	return Name(public) == room && ed25519.Verify(public, farewell(room, key), b[ed25519.PublicKeySize:])
}

func slicesConcat(a, b []byte) []byte { return bytes.Join([][]byte{a, b}, nil) }

// List is who may come into a room, by the names of their keys, and the notes for those who
// may not any more.
type List struct {
	Guests []string          `json:"guests"`
	Gone   map[string]string `json:"gone,omitempty"`
	// Ways are the servers that the owner asks how the internet sees it. A guest that knows none of its own, as a phone, asks them too.
	Ways []string `json:"ways,omitempty"`
}

// mostWays are so many servers that one room names.
const mostWays = 8

func badWays(all []string) bool {
	return len(all) > mostWays || slices.ContainsFunc(all, func(one string) bool { return webrtcrtc.HostOf(one) == "" })
}

// frame is an offer or an answer on its way.
type frame struct {
	From    string    `json:"from,omitempty"`
	To      string    `json:"to,omitempty"`
	Talk    string    `json:"talk"` // the offer and its answer have the same
	Payload []byte    `json:"payload"`
	at      time.Time // when it came
}

type frames struct {
	Frames []frame `json:"frames"`
}

type refusal struct {
	Error string `json:"error"`
	Note  string `json:"note,omitempty"`
}
