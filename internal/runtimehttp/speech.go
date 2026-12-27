package runtimehttp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// The page talks with a person aloud. A source of the register that listens and speaks
// (register.Speech) does it better than most browsers. Its key stays in the daemon, so the
// sound goes through here. Nothing of it is kept.

const (
	mostSound = 8 << 20 // of one sentence: four minutes of the WAV that the page makes
	mostWords = 2000    // letters that are read out at once
)

var (
	speechClient = &http.Client{
		Timeout: 2 * time.Minute,
		// The key goes to the address of the register and to no other.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	spokenLanguage = regexp.MustCompile(`^[a-z]{2,3}$`)
)

// speechWay says whether there is such a source, and what it can do.
func (s *Server) speechWay(w http.ResponseWriter, _ *http.Request) {
	v, _ := s.rt.SpeechService()
	languages := v.Languages
	if languages == nil {
		languages = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": v.Name, "listens": v.Listen != "", "speaks": v.Speak != "", "languages": languages})
}

// speechListen takes a sound (WAV) and answers with the words in it.
func (s *Server) speechListen(w http.ResponseWriter, r *http.Request) {
	v, ok := s.rt.SpeechService()
	if !ok || v.Listen == "" {
		noSpeech(w)
		return
	}
	sound, err := io.ReadAll(http.MaxBytesReader(w, r.Body, mostSound))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "The sound is too long."})
		return
	}
	var form bytes.Buffer // writing to it does not fail
	m := multipart.NewWriter(&form)
	_ = m.WriteField("model", v.Listen)
	_ = m.WriteField("response_format", "json")
	if l := r.URL.Query().Get("language"); spokenLanguage.MatchString(l) {
		_ = m.WriteField("language", l)
	}
	file, _ := m.CreateFormFile("file", "said.wav")
	_, _ = file.Write(sound)
	_ = m.Close()
	a := s.askSpeech(w, r, v, "/audio/transcriptions", m.FormDataContentType(), &form)
	if a == nil {
		return
	}
	defer a.Body.Close()
	var said struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(a.Body, 1<<20)).Decode(&said); err != nil {
		speechFailed(w, v, "its answer cannot be read: "+err.Error(), "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": strings.TrimSpace(said.Text)})
}

// speechSay reads a text out. The sound is passed on while it is made.
func (s *Server) speechSay(w http.ResponseWriter, r *http.Request) {
	v, ok := s.rt.SpeechService()
	if !ok || v.Speak == "" {
		noSpeech(w)
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body)
	if text := strings.TrimSpace(body.Text); err != nil || text == "" || len([]rune(text)) > mostWords {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("A text of 1 to %d letters is read out.", mostWords)})
		return
	}
	ask, _ := json.Marshal(map[string]string{"model": v.Speak, "voice": v.Voices[0], "input": body.Text, "response_format": "mp3"})
	a := s.askSpeech(w, r, v, "/audio/speech", "application/json", bytes.NewReader(ask))
	if a == nil {
		return
	}
	defer a.Body.Close()
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := io.Copy(w, a.Body); err != nil {
		panic(http.ErrAbortHandler) // the page must not take the first half for all of it
	}
}

// askSpeech is one call to the source. It is nil when there is no good answer, and then the
// page has been told.
func (s *Server) askSpeech(w http.ResponseWriter, r *http.Request, v runtime.SpeechService, path, kind string, body io.Reader) *http.Response {
	ask, err := http.NewRequestWithContext(r.Context(), http.MethodPost, v.Address+path, body)
	if err != nil {
		speechFailed(w, v, "its address cannot be read", "")
		return nil
	}
	ask.Header.Set("Content-Type", kind)
	ask.Header.Set("Authorization", "Bearer "+v.Key)
	a, err := speechClient.Do(ask)
	if err != nil {
		if r.Context().Err() == nil {
			speechFailed(w, v, strings.ReplaceAll(err.Error(), v.Key, "…"), "")
		}
		return nil
	}
	if a.StatusCode != http.StatusOK {
		why, _ := io.ReadAll(io.LimitReader(a.Body, 300)) // some repeat the key that they do not take
		_ = a.Body.Close()
		speechFailed(w, v, a.Status+" "+strings.ReplaceAll(string(why), v.Key, "…"), a.Header.Get("Retry-After"))
		return nil
	}
	return a
}

func noSpeech(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "Nothing here listens or speaks for the page."})
}

// speechFailed tells the page that the source did not answer, and the log of the daemon why.
func speechFailed(w http.ResponseWriter, v runtime.SpeechService, why, again string) {
	fmt.Printf("speech: %s: %s\n", v.Name, strings.Join(strings.Fields(why), " "))
	if again != "" {
		w.Header().Set("Retry-After", again)
	}
	writeJSON(w, http.StatusBadGateway, map[string]string{"error": v.Name + " does not answer."})
}
