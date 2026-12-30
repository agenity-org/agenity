package speech

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const secret = "my bank account is empty"

// A service that knows no wav is asked for mp3, and one that says what it wants is asked once.
func TestTheSoundThatAServiceKnows(t *testing.T) {
	var asked []string
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		asked = append(asked, body["response_format"])
		if body["response_format"] != "mp3" {
			http.Error(w, "only mp3", http.StatusBadRequest)
			return
		}
		_, _ = w.Write(Silence)
	}))
	defer service.Close()
	for sound, want := range map[string]string{"": "wav mp3 audio/mpeg", "mp3": "mp3 audio/mpeg", "wav": "wav it answers 400 Bad Request"} {
		asked = nil
		b, kind, err := Service{Address: service.URL, Speak: "mouth", Voice: "anna", Sound: sound}.ReadOut(t.Context(), "Hello.")
		if err != nil {
			kind = err.Error()
		} else {
			_ = b.Close()
		}
		if got := strings.Join(append(asked, kind), " "); got != want {
			t.Errorf("sound %q: %s, want %s", sound, got, want)
		}
	}
}

// A service that repeats what was said, or the key, brings neither into an error: those stand in the log.
func TestNoErrorHasAWordInIt(t *testing.T) {
	status := 0
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"I do not read out: ` + string(b) + r.Header.Get("Authorization") + `"}`))
	}))
	defer service.Close()
	s := Service{Name: "Our voice", Address: service.URL + "/", Key: "the-key", Listen: "whisper-1", Speak: "mouth", Voice: "anna", Near: "the bank"}
	for _, status = range []int{200, 302, 400, 401, 404, 422, 500, 503} {
		_, _, one := s.ReadOut(t.Context(), secret)
		_, two := s.WriteDown(t.Context(), []byte(secret), "en")
		if status == 200 {
			one = two
		}
		for _, err := range []error{one, two} {
			if err == nil || strings.Contains(err.Error(), "bank") || strings.Contains(err.Error(), "the-key") {
				t.Errorf("%d: %v", status, err)
			}
		}
	}
	service.Close()
	if _, err := s.WriteDown(t.Context(), []byte(secret), "en"); err == nil || strings.Contains(err.Error(), "the-key") {
		t.Error(err)
	}
	over, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.WriteDown(over, nil, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("who hangs up is told: %v", err)
	}
}

// Somebody is there when a call without a word is refused for what it lacks.
func TestWhoIsThere(t *testing.T) {
	status := 0
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	defer service.Close()
	for _, c := range []struct {
		status    int
		key, want string
	}{
		{200, "k", ""}, {400, "k", ""}, {422, "", ""}, {500, "", ""}, {401, "", ""},
		{401, "k", "Our voice does not take the key"}, {403, "k", "Our voice does not take the key"},
		{404, "k", "Our voice does not answer"}, {302, "", "Our voice does not answer"}, {502, "", "Our voice does not answer"}, {503, "k", "Our voice does not answer"},
	} {
		status = c.status
		got := ""
		if err := (Service{Name: "Our voice", Address: service.URL, Key: c.key}).Answers(t.Context(), Speaks); err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%d with the key %q: %q, want %q", c.status, c.key, got, c.want)
		}
	}
	service.Close()
	if err := (Service{Name: "Our voice", Address: service.URL}).Answers(t.Context(), Speaks); err == nil {
		t.Error("nobody is there")
	}
}

// ioGrid says 404 to a call that names no model, or one that it does not have, and it is there.
func TestWhoHasTheModel(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Model, Input string }
		switch _ = json.NewDecoder(r.Body).Decode(&q); {
		case q.Model != "mouth":
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":{"message":"There is no such model.","type":"invalid_request_error","param":null,"code":"model_not_found"}}`)
		case q.Input == "":
			w.WriteHeader(http.StatusBadRequest)
		default:
			t.Error("a question whether it is there says a word, and costs one")
		}
	}))
	defer service.Close()
	for model, want := range map[string]string{"mouth": "<nil>", "": "<nil>", "another": "Our voice does not have this voice"} {
		if err := (Service{Name: "Our voice", Address: service.URL, Key: "k", Speak: model}).Answers(t.Context(), Speaks); fmt.Sprint(err) != want {
			t.Errorf("%q: %v, want %s", model, err, want)
		}
	}
	if err := (Service{Name: "Our voice", Address: service.URL, Key: "k", Speak: "mouth"}).Answers(t.Context(), Listens); err != nil {
		t.Errorf("who listens is not asked for a model: %v", err)
	}
}

// A model that hears by names gets them, one that would take them for its order does not, and one
// that refuses them still listens.
func TestNamesGoToTheModelThatHearsByThem(t *testing.T) {
	refuses := 0
	var got []string
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		near := r.FormValue("prompt")
		got = append(got, near)
		if refuses != 0 && near != "" {
			http.Error(w, "I do not know "+near, refuses)
			return
		}
		_, _ = io.WriteString(w, `{"text":"Ask ioGrid to stop."}`)
	}))
	defer service.Close()
	for _, c := range []struct {
		model   string
		refuses int
		want    []string
	}{
		{"whisper-small.en", 0, []string{secret}},
		{"openai/Whisper-large-v3", 0, []string{secret}},
		{"cohere-transcribe-2.0", 0, []string{secret}},
		{"ear", 0, []string{""}},
		{"whisper-1", 400, []string{secret, ""}},
		{"gpt-4o-transcribe-diarize", 422, []string{secret, ""}},
	} {
		got, refuses = nil, c.refuses
		said, err := Service{Address: service.URL, Listen: c.model, Near: secret}.WriteDown(t.Context(), Silence, "en")
		if err != nil || said != "Ask ioGrid to stop." || !slices.Equal(got, c.want) {
			t.Errorf("%s, which answers %d to them: %q, %v, and it got %q", c.model, c.refuses, said, err, got)
		}
	}
	for _, refuses = range []int{401, 404, 413, 429, 500, 503} {
		got = nil
		if _, err := (Service{Address: service.URL, Listen: "whisper-1", Near: secret}).WriteDown(t.Context(), Silence, "en"); err == nil || strings.Contains(err.Error(), "bank") || len(got) != 1 {
			t.Errorf("%d has nothing to do with the names: %v after %d calls", refuses, err, len(got))
		}
	}
}

// Whisper can write down the names that it was given when it hears a noise. Nobody said them then.
func TestNamesThatNobodySaid(t *testing.T) {
	const near = "Tester, OpenOva, ioGrid, Agenity. Ask the team to wait."
	with, without := "", ""
	calls := 0
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		text := without
		if r.FormValue("prompt") != "" {
			text = with
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"text": text})
	}))
	defer service.Close()
	for _, c := range []struct {
		with, without, want string
		calls               int
	}{
		{" OpenOva, ioGrid, Agenity.", " [BLANK_AUDIO]", "", 2},
		{" Ask the team to wait.", "(wind blowing)", "", 2},
		{" OpenOva, Agenity.", "", "", 2},
		{" Tester, Agenity, ioGrid, Tester.", "", "", 2},
		{" Tester, OpenOva, iGrid, Tester, Agenity.", " Thank you.", "Thank you.", 2},
		{" The team.", " Thetim.", "The team.", 2}, // a name of two words is no list
		{" Tester, OpenOva, ioGrid, Agenity.", " you", "you", 2},
		{" Agenity.", " A gent ity.", "Agenity.", 2},
		{" OpenOva, ioGrid and Agenity.", " Open over, I owe Greet and a gent.", "OpenOva, ioGrid and Agenity.", 2},
		{" Agenity, stop.", "", "Agenity, stop.", 1},
		{" Ask ioGrid.", " Ask I owe grid.", "Ask ioGrid.", 2},
		{" [BLANK_AUDIO]", "Thank you.", "", 1},
	} {
		with, without, calls = c.with, c.without, 0
		if got, err := (Service{Address: service.URL, Listen: "whisper-small.en", Near: near}).WriteDown(t.Context(), Silence, "en"); err != nil || got != c.want || calls != c.calls {
			t.Errorf("%q with the names and %q without: %q, %v after %d calls, want %q after %d", c.with, c.without, got, err, calls, c.want, c.calls)
		}
	}
}

// A sound without words is nothing that somebody said.
func TestOnlyWordsAreSaid(t *testing.T) {
	for text, want := range map[string]string{
		" [BLANK_AUDIO]":                  "",
		"[BLANK_AUDIO] [ Silence ]":       "",
		"(wind blowing)":                  "",
		"*coughs* (sighs).":               "",
		"\u266a \u266a":                   "",
		"...":                             "",
		" Can you hear me? [BLANK_AUDIO]": "Can you hear me?",
		"Call me (after five) today":      "Call me (after five) today",
		"42":                              "42",
		"Beni duyuyor musun?":             "Beni duyuyor musun?",
	} {
		if got := spoken(text); got != want {
			t.Errorf("%q becomes %q, want %q", text, got, want)
		}
	}
}
