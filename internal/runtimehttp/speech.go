package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/speech"
	"github.com/agenity-org/agenity/internal/vault"
)

// The page talks with a person aloud. A voice of the register (register.Voice) does it better
// than most browsers. Its key stays in the daemon, so the sound goes through here. Nothing of
// it is kept, and no word of it stands in the log.

const (
	mostSound = 8 << 20 // of one sentence: four minutes of the WAV that the page makes
	mostWords = 2000    // letters that are read out at once
	slowVoice = 3 * time.Second
)

var spokenLanguage = regexp.MustCompile(`^[a-z]{2,3}$`)

// speechWay says who listens and who speaks now. The page asks at the start of a conversation.
func (s *Server) speechWay(w http.ResponseWriter, _ *http.Request) {
	listen, _, done := s.rt.Speech(speech.Listens)
	done()
	speak, _, done := s.rt.Speech(speech.Speaks)
	done()
	writeJSON(w, http.StatusOK, map[string]any{"listen": listen, "speak": speak})
}

// talksAloud is when each person began the last conversation aloud.
type talksAloud struct {
	mu    sync.Mutex
	since map[string]int64
}

func (t *talksAloud) of(person string) int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.since[person]
}

func (t *talksAloud) begin(person string) int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.since == nil {
		t.since = map[string]int64{}
	}
	t.since[person] = max(time.Now().UnixMilli(), t.since[person]+1)
	return t.since[person]
}

// speechBegins notes that a person begins a conversation aloud on some device, and tells the pages: two of
// theirs in one room would both read each answer, and each would take the voice of the other for the person.
func (s *Server) speechBegins(w http.ResponseWriter, r *http.Request) {
	since := s.talks.begin(s.who(r.Context()))
	s.transcripts.notify(allTeams)
	writeJSON(w, http.StatusOK, map[string]any{"since": since})
}

// speechOf is who does one half now. ok is false when the page does it itself, or nobody, and
// then the page has been told.
func (s *Server) speechOf(w http.ResponseWriter, half string) (now runtime.VoiceNow, v speech.Service, done func(), ok bool) {
	now, v, done = s.rt.Speech(half)
	switch {
	case now.Name == "" || now.Place == register.OnDevice:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Nothing here listens or speaks for the page."})
	case now.State != runtime.VoiceReady:
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": now.Name + " is not ready. " + now.Reason})
	default:
		return now, v, done, true
	}
	done()
	return now, v, nil, false
}

// speechFile hands the page a file of the model with which it listens itself. The daemon fetches
// it when it is asked for the first time, so that answer can take a while.
func (s *Server) speechFile(w http.ResponseWriter, r *http.Request) {
	path, err := s.rt.VoiceFile(r.Context(), r.PathValue("sum"))
	switch {
	case r.Context().Err() != nil:
		return // the page has gone away
	case errors.Is(err, runtime.ErrNoVoiceFile):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": sentence(err)})
		return
	case err != nil:
		fmt.Printf("speech: %s\n", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": sentence(err)})
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // its address is its sum
	http.ServeFile(w, r, path)
}

// speechListen takes a sound (WAV) and answers with the words in it.
func (s *Server) speechListen(w http.ResponseWriter, r *http.Request) {
	_, v, done, ok := s.speechOf(w, speech.Listens)
	if !ok {
		return
	}
	defer done()
	sound, err := io.ReadAll(http.MaxBytesReader(w, r.Body, mostSound))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "The sound is too long."})
		return
	}
	language := r.URL.Query().Get("language")
	if !spokenLanguage.MatchString(language) {
		language = ""
	}
	names := s.namesToSay(r.Context())
	v.Near = near(names, saidBefore(r))
	from := time.Now()
	said, err := v.WriteDown(r.Context(), sound, language)
	seconds, loud, most := speech.Loudness(sound)
	became := fmt.Sprintf("%d words", len(word.FindAllString(said, -1)))
	switch {
	case r.Context().Err() != nil:
		became = "the page hung up"
	case err != nil:
		became = "no answer"
	}
	fmt.Printf("speech: heard %.1f s, %.0f dB, at most %.0f dB, in %.1f s: %s\n", seconds, loud, most, time.Since(from).Seconds(), became)
	if err != nil {
		speechFailed(w, r, v, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": named(said, names)})
}

// speechSay reads a text out. The sound is passed on while it is made. The page waits only some
// seconds for it; then it hangs up, and so does the daemon at the voice, which is free again.
func (s *Server) speechSay(w http.ResponseWriter, r *http.Request) {
	now, v, done, ok := s.speechOf(w, speech.Speaks)
	if !ok {
		return
	}
	defer done()
	var body struct {
		Text  string `json:"text"`
		Voice string `json:"voice"` // one of those that it has, "" for the usual one
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body)
	if text := strings.TrimSpace(body.Text); err != nil || text == "" || len([]rune(text)) > mostWords {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("A text of 1 to %d letters is read out.", mostWords)})
		return
	}
	if slices.Contains(now.Voices, body.Voice) { // the voice can be another one since the page has asked
		v.Voice = body.Voice
	}
	began, out := time.Now(), &atOnce{w: w}
	defer func() { // so that the log says when the person heard something, and how slow the voice was
		took, gone := time.Since(began).Seconds(), r.Context().Err() != nil
		switch letters := len([]rune(body.Text)); {
		case !out.first.IsZero() && gone:
			fmt.Printf("speech: read out %d letters, the first sound after %.1f s, the page hung up after %.1f s\n", letters, out.first.Sub(began).Seconds(), took)
		case !out.first.IsZero():
			fmt.Printf("speech: read out %d letters, the first sound after %.1f s, the last after %.1f s\n", letters, out.first.Sub(began).Seconds(), took)
		case gone && took > slowVoice.Seconds():
			fmt.Printf("speech: %s: the page hung up after %.1f seconds, before it had any sound\n", v.Name, took)
		}
	}()
	sound, kind, err := v.ReadOut(r.Context(), body.Text)
	if err != nil {
		speechFailed(w, r, v, err)
		return
	}
	defer sound.Close()
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") // nor does a proxy in front of it collect the sound
	if _, err := io.Copy(out, sound); err != nil {
		panic(http.ErrAbortHandler) // the page must not take the first half for all of it
	}
}

// atOnce passes on what it gets without collecting it first, and knows when the first of it came.
type atOnce struct {
	w     http.ResponseWriter
	first time.Time
}

func (a *atOnce) Write(b []byte) (int, error) {
	if a.first.IsZero() {
		a.first = time.Now()
	}
	n, err := a.w.Write(b)
	if err == nil {
		_ = http.NewResponseController(a.w).Flush() // who cannot do that sends it a little later
	}
	return n, err
}

// speechFailed tells the page that the service did not answer, and the log of the daemon why.
func speechFailed(w http.ResponseWriter, r *http.Request, v speech.Service, err error) {
	if r.Context().Err() != nil {
		return // the page has gone away
	}
	fmt.Printf("speech: %s: %s\n", v.Name, err)
	var no *speech.Error
	if errors.As(err, &no) && no.After != "" {
		w.Header().Set("Retry-After", no.After)
	}
	writeJSON(w, http.StatusBadGateway, map[string]string{"error": v.Name + " does not answer."})
}

// voiceNow shows the voices that there are, which one is chosen, and how it goes.
func (s *Server) voiceNow(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.rt.Voice())
}

// voiceConnect begins to connect the account that pays for a voice. The person says yes on the page
// that it answers with; the key goes from the service into the vault.
func (s *Server) voiceConnect(w http.ResponseWriter, r *http.Request) {
	refuse := func(code int, why string) { writeJSON(w, code, map[string]string{"error": why}) }
	var pick runtime.VoicePick
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&pick); err != nil {
		refuse(http.StatusBadRequest, "This is no voice.")
		return
	}
	if s.Vault == nil {
		refuse(http.StatusServiceUnavailable, "The account cannot be kept: the store for keys is closed.")
		return
	}
	c, err := s.rt.ConnectVoice(r.Context(), pick, s.who(r.Context()), func(kind, label, key string, hosts []string) error {
		id := "" // or that of their newest: it is refused by now, and nobody needs it again. That of somebody else stays.
		for _, before := range s.Vault.ListByProvider(kind) {
			if s.mayChange(r.Context(), before.ID) {
				id = before.ID
			}
		}
		_, err := s.keepKey(r.Context(), id, kind, label, key, hosts)
		return err
	})
	if err != nil {
		refuse(http.StatusBadGateway, sentence(err))
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// voiceChoose takes the choice of a person. A key goes into the vault, belongs to the address
// that came with it, and never comes back to the page.
func (s *Server) voiceChoose(w http.ResponseWriter, r *http.Request) {
	refuse := func(code int, why string) { writeJSON(w, code, map[string]string{"error": why}) }
	var body struct {
		Listen runtime.VoicePick `json:"listen"`
		Speak  runtime.VoicePick `json:"speak"`
		Own    *struct {
			Address string `json:"address"`
			Listen  string `json:"listen"`
			Speak   string `json:"speak"`
			Voice   string `json:"voice"`
			Key     string `json:"key"`
		} `json:"own"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
		refuse(http.StatusBadRequest, "This is no choice of a voice.")
		return
	}
	before := s.rt.OwnVoice()
	c, key := runtime.VoiceChoice{Listen: body.Listen, Speak: body.Speak, Own: before}, ""
	if o := body.Own; o != nil {
		c.Own = &runtime.OwnVoice{Address: strings.TrimRight(strings.TrimSpace(o.Address), "/"), Listen: strings.TrimSpace(o.Listen), Speak: strings.TrimSpace(o.Speak), Voice: strings.TrimSpace(o.Voice)}
		key = strings.TrimSpace(o.Key)
		if before != nil && before.Address == c.Own.Address {
			c.Own.KeyID, c.Own.By = before.KeyID, before.By
		}
		if key != "" || before == nil || *c.Own != *before {
			c.Own.By = s.me(r.Context())
		}
	}
	if body.Own != nil && before != nil && (key != "" || *c.Own != *before) && s.Vault != nil {
		theirs := slices.ContainsFunc(s.Vault.List(), func(k vault.CredMeta) bool { return k.ID == before.KeyID })
		if theirs && !s.mayRemove(r.Context(), before.KeyID) {
			refuse(http.StatusForbidden, s.nameOf(s.ownerOf(people.Subscription, before.KeyID))+" has connected the own voice that is here, with a key of theirs. There is room for one, so only they can change it. When they remove their key in the settings, you can connect yours.")
			return
		}
	}
	if err := s.rt.CheckVoice(c); err != nil {
		refuse(http.StatusBadRequest, sentence(err))
		return
	}
	if key != "" {
		if s.Vault == nil {
			refuse(http.StatusServiceUnavailable, "The key cannot be stored: the store for keys is closed.")
			return
		}
		at, _ := url.Parse(c.Own.Address)
		id, err := s.keepKey(r.Context(), c.Own.KeyID, runtime.VoiceAccount, cmp.Or(at.Host, c.Own.Address), key, []string{connectors.OriginOf(c.Own.Address)})
		if err != nil {
			refuse(http.StatusInternalServerError, "The key could not be stored: "+plain(err))
			return
		}
		c.Own.KeyID = id
	}
	if err := s.rt.ChooseVoice(c); err != nil {
		refuse(http.StatusInternalServerError, sentence(err))
		return
	}
	writeJSON(w, http.StatusOK, s.rt.Voice())
}

// keepKey stores a key that who asks gives for these hosts, in the place of their own of this ID or as a new one.
func (s *Server) keepKey(ctx context.Context, id, kind, label, key string, hosts []string) (string, error) {
	if id != "" && !s.mayChange(ctx, id) {
		id = "" // that of somebody who was taken out: it stays theirs, and nothing uses it any more
	}
	return s.storesFor(ctx, id, kind, label, "", key, hosts)
}

// sentence writes an error as one.
func sentence(err error) string {
	said := err.Error()
	return strings.ToUpper(said[:1]) + strings.TrimRight(said[1:], ".") + "."
}
