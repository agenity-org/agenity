package runtimehttp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// The page records and plays, the daemon has the key: a source of the installation listens and
// speaks, and nothing of its key or its words about it comes to the page.
func TestThePageListensAndSpeaksThroughTheDaemon(t *testing.T) {
	const key = "the-key-of-the-source"
	fails, who := false, "anna"
	log := outputOf(t)
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			t.Errorf("%s comes with %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		if fails {
			w.Header().Set("Retry-After", "2")
			b, _ := io.ReadAll(r.Body) // some repeat all that they do not like
			http.Error(w, "no such key: "+key+string(b), http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/v1/audio/transcriptions":
			f, head, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				return
			}
			sound, _ := io.ReadAll(f)
			if string(sound) != "a sound" || head.Filename != "said.wav" || r.FormValue("model") != "ear" || r.FormValue("language") != "en" {
				t.Errorf("%q %q %v", sound, head.Filename, r.MultipartForm.Value)
			}
			_, _ = w.Write([]byte(`{"text":" Make a page. "}`))
		case "/v1/audio/speech":
			b, _ := io.ReadAll(r.Body)
			if string(b) != `{"input":"What is its name?","model":"mouth","response_format":"wav","voice":"`+who+`"}` {
				t.Errorf("%s", b)
			}
			_, _ = w.Write([]byte("first half"))
			w.(http.Flusher).Flush()
			_, _ = w.Write([]byte(", second half"))
		default:
			t.Errorf("a call to %s", r.URL)
		}
	}))
	defer source.Close()
	var sentOn atomic.Int32
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sentOn.Add(1)
		http.Redirect(w, r, source.URL+"/v1/audio/transcriptions", http.StatusTemporaryRedirect)
	}))
	defer elsewhere.Close()
	h := newHousehold(t)
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	file := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	door := httptest.NewServer(h.person.Handler())
	defer door.Close()
	call := func(method, path, body string) (int, string, http.Header) {
		t.Helper()
		req, _ := http.NewRequest(method, door.URL+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+h.person.AuthToken)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, strings.TrimSpace(string(b)), r.Header
	}
	const (
		browser = `{"voice":"browser","place":"browser","name":"","languages":[],"state":"ready"}`
		none    = `{"listen":` + browser + `,"speak":` + browser + `}`
		ears    = `{"voice":"provider:voice","place":"service","name":"Our voice","languages":["en"],"state":"ready"}`
		mouth   = `{"voice":"provider:voice","place":"service","name":"Our voice","languages":["en"],"voices":["anna","ben"],"state":"ready"}`
	)
	if code, got, _ := call("GET", "/api/v1/speech", ""); code != 200 || got != none {
		t.Errorf("without a source: %d %s", code, got)
	}
	if code, got, _ := call("POST", "/api/v1/speech/listen", "a sound"); code != 404 {
		t.Errorf("without a source: %d %s", code, got)
	}
	file("voice.yaml", "version: agenity.org/v1\nkind: provider\nid: voice\nname: Our voice\naccount: voice-key\noffers: {openai-audio: \""+source.URL+"/v1/\"}\n"+
		"speech: {listen: ear, speak: mouth, voices: [anna, ben], languages: [en]}\nkey_file: "+filepath.Join(dir, "key")+"\n")
	time.Sleep(1100 * time.Millisecond) // a change of the register counts after a second
	if _, got, _ := call("GET", "/api/v1/speech", ""); got != none {
		t.Errorf("without its key: %s", got)
	}
	file("key", key+"\n")
	if _, got, _ := call("GET", "/api/v1/speech", ""); got != `{"listen":`+ears+`,"speak":`+mouth+`}` {
		t.Errorf("with its key: %s", got)
	}
	if code, got, _ := call("POST", "/api/v1/speech/listen?language=en", "a sound"); code != 200 || got != `{"text":"Make a page."}` {
		t.Errorf("it writes down: %d %s", code, got)
	}
	if code, got, head := call("POST", "/api/v1/speech/say", `{"text":"What is its name?"}`); code != 200 || got != "first half, second half" || head.Get("Content-Type") != "audio/wav" {
		t.Errorf("it reads out: %d %s %v", code, got, head)
	}
	for voice, reads := range map[string]string{"ben": "ben", "somebody else": "anna"} {
		who = reads
		if code, got, _ := call("POST", "/api/v1/speech/say", `{"text":"What is its name?","voice":"`+voice+`"}`); code != 200 || got != "first half, second half" {
			t.Errorf("read by %s: %d %s", voice, code, got)
		}
	}
	if code, _, _ := call("POST", "/api/v1/speech/say", `{"text":" "}`); code != 400 {
		t.Errorf("nothing to read: %d", code)
	}
	if code, _, _ := call("POST", "/api/v1/speech/listen", strings.Repeat("x", mostSound+1)); code != 413 {
		t.Errorf("too much sound: %d", code)
	}
	fails = true
	for path, body := range map[string]string{"listen?language=en": "a sound of a secret", "say": `{"text":"a secret"}`} {
		if code, got, head := call("POST", "/api/v1/speech/"+path, body); code != 502 || got != `{"error":"Our voice does not answer."}` || head.Get("Retry-After") != "2" {
			t.Errorf("%s, and the source fails: %d %s %v", path, code, got, head)
		}
	}
	if said := log(); !strings.Contains(said, "speech: Our voice: it answers 503") || strings.Contains(said, "secret") || strings.Contains(said, key) {
		t.Errorf("the log: %s", said)
	}
	file("voice.yaml", "version: agenity.org/v1\nkind: provider\nid: voice\nname: Our voice\naccount: voice-key\noffers: {openai-audio: \""+elsewhere.URL+"\"}\n"+
		"speech: {listen: ear, speak: mouth, voices: [anna]}\nkey_file: "+filepath.Join(dir, "key")+"\n")
	time.Sleep(1100 * time.Millisecond)
	fails = false
	if code, got, _ := call("POST", "/api/v1/speech/listen", "a sound"); code != 502 || sentOn.Load() != 1 {
		t.Errorf("the source sends on to another address, which must not get the key: %d %s, %d calls", code, got, sentOn.Load())
	}
	if _, got, _ := call("GET", "/api/v1/register", ""); strings.Contains(got, key) || strings.Contains(got, dir) {
		t.Error("the page gets the key or the place where it lies")
	}
	if c := h.rt.Choices(runtime.Order{}).ForAgents(); len(c.Providers) != 0 {
		t.Errorf("agents hear of it: %+v", c.Providers)
	}
}

// The person waits for the first word: what the voice has made goes to the page at once, also when it is little.
func TestTheFirstSoundDoesNotWaitForTheRest(t *testing.T) {
	log := outputOf(t)
	const first = "RIFF, and a little sound"
	arrived := make(chan struct{})
	voice := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(first))
		w.(http.Flusher).Flush()
		select {
		case <-arrived:
			_, _ = w.Write([]byte(", the rest"))
		case <-time.After(5 * time.Second):
		}
	}))
	defer voice.Close()
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	for name, body := range map[string]string{"key": "the key of a stand-in\n", "voice.yaml": "version: agenity.org/v1\nkind: provider\nid: voice\nname: Our voice\naccount: voice-key\n" +
		"offers: {openai-audio: \"" + voice.URL + "\"}\nspeech: {speak: mouth, voices: [anna], languages: [en]}\nkey_file: " + filepath.Join(dir, "key") + "\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h := newHousehold(t)
	door := httptest.NewServer(h.person.Handler())
	defer door.Close()
	req, _ := http.NewRequest("POST", door.URL+"/api/v1/speech/say", strings.NewReader(`{"text":"Hello."}`))
	req.Header.Set("Authorization", "Bearer "+h.person.AuthToken)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b := make([]byte, len(first))
	if _, err := io.ReadFull(r.Body, b); err != nil || string(b) != first {
		t.Fatalf("%d %q %v", r.StatusCode, b, err)
	}
	close(arrived)
	if rest, err := io.ReadAll(r.Body); err != nil || string(rest) != ", the rest" {
		t.Errorf("it has waited for the rest: %q %v", rest, err)
	}
	door.Close() // waits until the handler has ended
	if said := log(); strings.Count(said, "speech: read out 6 letters, the first sound after 0.") != 1 || strings.Contains(said, "Hello") {
		t.Errorf("when the person heard something: %s", said)
	}
}

// outputOf returns what the daemon prints from now on until it is asked, which ends it.
func outputOf(t *testing.T) func() string {
	t.Helper()
	was := os.Stdout
	file, err := os.Create(filepath.Join(t.TempDir(), "output"))
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = file
	end := func() string {
		os.Stdout = was
		_ = file.Close()
		b, _ := os.ReadFile(file.Name())
		return string(b)
	}
	t.Cleanup(func() { end() })
	return end
}

// The page does not wait long for a voice. When it hangs up the voice is told at once, because one
// that does one thing at a time would keep the next sentence waiting, and the log says how slow it was.
func TestWhoHangsUpFreesTheVoice(t *testing.T) {
	log := outputOf(t)
	asked, left := make(chan struct{}, 2), make(chan struct{}, 2)
	source := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		asked <- struct{}{}
		select {
		case <-r.Context().Done():
			left <- struct{}{}
		case <-time.After(20 * time.Second):
		}
	}))
	defer source.Close()
	h := newHousehold(t)
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	h.write(filepath.Join(dir, "key"), "k")
	h.write(filepath.Join(dir, "voice.yaml"), "version: agenity.org/v1\nkind: provider\nid: voice\nname: V\naccount: voice-key\noffers: {openai-audio: \""+source.URL+
		"\"}\nspeech: {speak: mouth, voices: [anna]}\nkey_file: "+filepath.Join(dir, "key")+"\n")
	door := httptest.NewServer(h.person.Handler())
	defer door.Close()
	for _, waits := range []time.Duration{200 * time.Millisecond, slowVoice + 200*time.Millisecond} {
		ctx, hangUp := context.WithCancel(t.Context())
		req, _ := http.NewRequestWithContext(ctx, "POST", door.URL+"/api/v1/speech/say", strings.NewReader(`{"text":"a secret"}`))
		req.Header.Set("Authorization", "Bearer "+h.person.AuthToken)
		go func() { <-asked; time.Sleep(waits); hangUp() }()
		if r, err := http.DefaultClient.Do(req); err == nil {
			_ = r.Body.Close()
			t.Fatalf("it answers %d", r.StatusCode)
		}
		select {
		case <-left:
		case <-time.After(2 * time.Second):
			t.Fatal("the voice goes on for nobody")
		}
	}
	door.Close() // waits until the handlers have ended
	said := log()
	if strings.Count(said, "speech: V: the page hung up after 3.") != 1 || strings.Count(said, "hung up") != 1 || strings.Contains(said, "secret") {
		t.Errorf("the log: %s", said)
	}
}

// A half sound must not look like a whole one.
func TestASoundThatBreaksOff(t *testing.T) {
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("first half"))
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}))
	defer source.Close()
	h := newHousehold(t)
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	for name, body := range map[string]string{"key": "k", "voice.yaml": "version: agenity.org/v1\nkind: provider\nid: voice\nname: V\naccount: voice-key\noffers: {openai-audio: \"" + source.URL +
		"\"}\nspeech: {speak: mouth, voices: [anna]}\nkey_file: " + filepath.Join(dir, "key") + "\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	door := httptest.NewServer(h.person.Handler())
	defer door.Close()
	req, _ := http.NewRequest("POST", door.URL+"/api/v1/speech/say", strings.NewReader(`{"text":"x"}`))
	req.Header.Set("Authorization", "Bearer "+h.person.AuthToken)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return // broken before its head: as good
	}
	defer r.Body.Close()
	if b, err := io.ReadAll(r.Body); err == nil {
		t.Errorf("it looks whole: %d %q", r.StatusCode, b)
	}
}
