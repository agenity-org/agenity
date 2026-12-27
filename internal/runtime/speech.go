package runtime

import (
	"strings"

	"github.com/agenity-org/agenity/internal/register"
)

// SpeechService is a source that listens and speaks for the page, with the key for it.
type SpeechService struct {
	register.Speech
	Name    string
	Address string // the path of a call is added to it
	Key     string
}

// SpeechService is the first source of the register that listens or speaks and that has a
// key.
func (r *Runtime) SpeechService() (SpeechService, bool) {
	for _, p := range register.Current().Providers {
		if p.Speech == nil {
			continue
		}
		if key := r.keyFor(p.Account, ""); key != "" {
			return SpeechService{*p.Speech, p.Name, strings.TrimRight(p.Offers[register.OpenAIAudio], "/"), key}, true
		}
	}
	return SpeechService{}, false
}
