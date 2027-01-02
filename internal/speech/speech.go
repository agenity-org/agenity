// Package speech calls a service that writes down what a person says and reads texts out, over
// an OpenAI-compatible audio API (register.OpenAIAudio). Nothing of the sound and of the
// words is kept, and no error has a word of them in it.
package speech

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/wayout"
)

// Service is one that listens, speaks or both.
type Service struct {
	Name    string // for a person
	Address string // the path of a call is added to it
	Key     string // may be empty
	Listen  string // the model that writes down
	Speak   string // the model that reads out
	Voice   string // of Speak
	Sound   string // wav or mp3; empty: wav, and mp3 when it does not know that
	Near    string // for Listen: names that can come up, and what was said just before
	// Way is how its address is reached, nil for the usual one.
	Way http.RoundTripper
}

// The paths of the two calls.
const (
	Listens = "/audio/transcriptions"
	Speaks  = "/audio/speech"
)

// Error is why a service did not do it.
type Error struct {
	Status int    // of its answer, 0 without one
	After  string // its header Retry-After
	why    string

	noModel bool  // the service is there, and says that it has no such model
	because error // nobody answered
}

func (e *Error) Error() string { return e.why }
func (e *Error) Unwrap() error { return e.because }

// ErrKey is in the error of Answers when somebody is there who does not take the key.
var ErrKey = errors.New("does not take the key")

func (s Service) client() *http.Client {
	return &http.Client{
		Timeout:   2 * time.Minute,
		Transport: s.Way,
		// The key goes to the address of the service and to no other.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// call returns only a good answer. What a service says about a call that it refuses can repeat
// what was said, or the key, so it is thrown away.
func (s Service) call(ctx context.Context, path, kind string, body io.Reader) (*http.Response, error) {
	ask, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.Address, "/")+path, body)
	if err != nil {
		return nil, &Error{why: "its address cannot be read"}
	}
	ask.Header.Set("Content-Type", kind)
	if s.Key != "" {
		ask.Header.Set("Authorization", "Bearer "+s.Key)
	}
	a, err := s.client().Do(ask)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var u *url.Error // without the address: it stands beside the name of the service already
		if errors.As(err, &u) {
			err = u.Err
		}
		return nil, &Error{why: err.Error(), because: err}
	}
	if a.StatusCode != http.StatusOK {
		defer a.Body.Close()
		return nil, &Error{Status: a.StatusCode, After: a.Header.Get("Retry-After"), why: "it answers " + a.Status, noModel: lacksModel(a)}
	}
	return a, nil
}

// lacksModel tells a service without this model from an address where nobody is: both say 404.
func lacksModel(a *http.Response) bool {
	var said struct {
		Error struct {
			Code any `json:"code"`
		} `json:"error"`
	}
	return a.StatusCode == http.StatusNotFound && json.NewDecoder(io.LimitReader(a.Body, 64<<10)).Decode(&said) == nil && said.Error.Code == "model_not_found"
}

// takesNear are the models that get Near, as the field prompt. Its first maker says of it that it guides the
// spelling of names. Whisper hears by it, some of the others leave it alone. To a model that writes
// down because it is told to, prompt can be the order itself: the server of llama.cpp puts it in
// place of its own, and then the names are the order. So one with any other name gets none.
var takesNear = regexp.MustCompile(`(?i)whisper|transcribe`)

// Works lets a service say one word and write it down, each of them only where it has a model for that.
func (s Service) Works(ctx context.Context) error {
	sound := Silence
	if s.Speak != "" {
		said, _, err := s.ReadOut(ctx, "Hello.")
		if err != nil {
			return err
		}
		defer said.Close()
		if sound, err = io.ReadAll(io.LimitReader(said, 8<<20)); err != nil {
			return errors.New("its sound breaks off")
		}
	}
	if s.Listen == "" {
		return nil
	}
	_, err := s.WriteDown(ctx, sound, "")
	return err
}

// WriteDown returns the words in a sound (WAV). language is one such as en, or empty.
func (s Service) WriteDown(ctx context.Context, sound []byte, language string) (string, error) {
	near := s.Near
	if !takesNear.MatchString(s.Listen) {
		near = ""
	}
	said, err := s.writeDown(ctx, sound, language, near)
	var no *Error
	switch {
	case near == "":
	case errors.As(err, &no) && (no.Status == http.StatusBadRequest || no.Status == http.StatusUnprocessableEntity):
		return s.writeDown(ctx, sound, language, "") // it may only refuse the field
	case err == nil && repeats(said, near):
		// Whisper can write down what it was given when it hears a noise. Without that it says
		// whether somebody spoke at all, and about how much: a name that it does not know becomes
		// other words, but a whole list does not become one or two.
		if alone, err := s.writeDown(ctx, sound, language, ""); err != nil || 2*len(words(alone)) < len(words(said)) {
			return alone, err
		}
	}
	return said, err
}

func words(of string) []string {
	return strings.FieldsFunc(strings.ToLower(of), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) })
}

// repeats says whether a text may be only what stands in near. The model leaves out some of that,
// changes the order and says a name twice, so most of the words are enough.
func repeats(text, near string) bool {
	given, all := words(near), words(text)
	other := 0
	for _, w := range all {
		if !slices.Contains(given, w) {
			other++
		}
	}
	return len(all) > 0 && 4*other <= len(all)
}

func (s Service) writeDown(ctx context.Context, sound []byte, language, near string) (string, error) {
	var form bytes.Buffer // writing to it does not fail
	m := multipart.NewWriter(&form)
	_ = m.WriteField("model", s.Listen)
	_ = m.WriteField("response_format", "json")
	if language != "" {
		_ = m.WriteField("language", language)
	}
	if near != "" {
		_ = m.WriteField("prompt", near)
	}
	file, _ := m.CreateFormFile("file", "said.wav")
	_, _ = file.Write(sound)
	_ = m.Close()
	a, err := s.call(ctx, Listens, m.FormDataContentType(), &form)
	if err != nil {
		return "", err
	}
	defer a.Body.Close()
	var said struct {
		Text *string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(a.Body, 1<<20)).Decode(&said); err != nil || said.Text == nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", &Error{Status: a.StatusCode, why: "its answer has no text"}
	}
	return spoken(*said.Text), nil
}

// Models that listen write down a sound without words as "[BLANK_AUDIO]", "(wind blowing)" or "♪".
// Nobody says a square bracket. The others can be part of a sentence, so they only count alone.
var (
	noWords = regexp.MustCompile(`\[[^\[\]]*\]|[♪♫]+`)
	noise   = regexp.MustCompile(`^(?:\([^()]*\)|\*[^*]*\*|[\s.,-])+$`)
)

// spoken is what somebody said of what was written down, "" when nobody did.
func spoken(text string) string {
	said := strings.Join(strings.Fields(noWords.ReplaceAllString(text, " ")), " ")
	if noise.MatchString(said) || !strings.ContainsFunc(said, func(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) }) {
		return ""
	}
	return said
}

// ReadOut returns the sound of a text while it is made, and its content type. The page can play a
// WAV while it arrives, and an mp3 only when it has all of it.
func (s Service) ReadOut(ctx context.Context, text string) (io.ReadCloser, string, error) {
	kinds := map[string]string{"mp3": "audio/mpeg", "wav": "audio/wav"}
	sounds := []string{s.Sound}
	if s.Sound == "" {
		sounds = []string{"wav", "mp3"}
	}
	for i, sound := range sounds {
		ask, _ := json.Marshal(map[string]string{"model": s.Speak, "voice": s.Voice, "input": text, "response_format": sound})
		a, err := s.call(ctx, Speaks, "application/json", bytes.NewReader(ask))
		var no *Error
		if errors.As(err, &no) && (no.Status == http.StatusBadRequest || no.Status == http.StatusUnprocessableEntity) && i+1 < len(sounds) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		return a.Body, kinds[sound], nil
	}
	return nil, "", fmt.Errorf("no sound of %s", s.Name) // there is always one
}

// Answers asks whether somebody is at the address for one of the two paths, without a word to
// say and without a sound: whoever refuses that is there. The error is one for a person.
func (s Service) Answers(ctx context.Context, path string) error {
	ask := map[string]string{}
	if path == Speaks && s.Speak != "" {
		ask["model"] = s.Speak // without it some look for a model without a name, and say 404
	}
	body, _ := json.Marshal(ask)
	a, err := s.call(ctx, path, "application/json", bytes.NewReader(body))
	if err == nil {
		_ = a.Body.Close()
		return nil
	}
	var no *Error
	var why interface { // the way there can know better why, see internal/places
		error
		ForPerson() string
	}
	var silent *wayout.Silent // it names the host, and a person knows the service by its name
	switch {
	case errors.As(err, &why) && !errors.As(err, &silent):
		return why
	case errors.As(err, &no) && no.noModel && len(ask) > 0:
		return fmt.Errorf("%s does not have this voice", s.Name)
	case no != nil && no.noModel:
		return nil
	case no == nil || no.Status < 400 || no.Status == http.StatusNotFound || no.Status > 500: // 502 and the like come from who stands before it
		return fmt.Errorf("%s does not answer", s.Name)
	case (no.Status == http.StatusUnauthorized || no.Status == http.StatusForbidden) && s.Key != "":
		return fmt.Errorf("%s %w", s.Name, ErrKey)
	}
	return nil
}

// Silence is a second of it, as a WAV of 16 kHz.
var Silence = append([]byte("RIFF\x24\x7d\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data\x00\x7d\x00\x00"), make([]byte, 32000)...)
