package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/speech"
)

// Talking aloud has two halves: speech.Listens writes down what a person says, speech.Speaks
// reads the answers out. For each a person chooses a voice of the register and the place where
// it runs, or nobody. This file keeps the choice, and the programs that Agenity runs for it.

// VoicePick is the choice for one half. Both empty: nobody does it.
type VoicePick struct {
	Voice string `json:"voice"`
	Place string `json:"place"`
}

// OwnVoice is a service of which a person gave the address.
type OwnVoice struct {
	Address string `json:"address"`
	Listen  string `json:"listen,omitempty"` // the model that writes down
	Speak   string `json:"speak,omitempty"`  // the model that reads out
	Voice   string `json:"voice,omitempty"`  // of Speak
	KeyID   string `json:"key_id,omitempty"` // of the stored key for this address
	By      string `json:"by,omitempty"`     // who gave it, "" for the first person
}

// VoiceChoice is what a person chose. It lies in voice.json in the state folder.
type VoiceChoice struct {
	Listen VoicePick `json:"listen"`
	Speak  VoicePick `json:"speak"`
	Own    *OwnVoice `json:"own,omitempty"`
}

// of is the choice for one half.
func (c VoiceChoice) of(half string) VoicePick {
	if half == speech.Listens {
		return c.Listen
	}
	return c.Speak
}

// voiceNowLocked is the choice as it counts now: the own service of somebody who may not choose the voice of everybody any more hears nobody,
// as long as that lasts.
func (r *Runtime) voiceNowLocked() *VoiceChoice {
	c := r.voice.chosen
	if c == nil || c.Own == nil || c.Own.By == "" {
		return c
	}
	if book := r.rights.Load(); book == nil || book.Here(r.WhoIsPerson(c.Own.By, time.Time{})).Has(rights.ChangeInstallation) {
		return c
	}
	return r.withoutOwn(*c)
}

// withoutOwn is a choice without its own service. What that one did, does who does it when nobody has chosen.
func (r *Runtime) withoutOwn(c VoiceChoice) *VoiceChoice {
	for half, pick := range map[string]*VoicePick{speech.Listens: &c.Listen, speech.Speaks: &c.Speak} {
		if _, at, ok := pick.found(half); ok && ofPerson(at) {
			*pick = r.pickOf(nil, half)
		}
	}
	c.Own = nil
	return &c
}

// VoiceWithout forgets the own service that somebody gave who is out now.
func (r *Runtime) VoiceWithout(person string) error {
	r.voice.mu.Lock()
	c := r.voice.chosen
	if c == nil || c.Own == nil || person == "" || c.Own.By != person {
		r.voice.mu.Unlock()
		return nil
	}
	c = r.withoutOwn(*c)
	r.voice.mu.Unlock()
	return r.keepsVoice(*c)
}

// VoiceAccount is the kind of the stored key for an OwnVoice.
const VoiceAccount = "voice-service"

// The states of one half.
const (
	VoiceOff      = "off"
	VoiceStarting = "starting"
	VoiceReady    = "ready"
	VoiceFailed   = "failed"
)

// VoiceNow is who does one half at the moment.
type VoiceNow struct {
	VoicePick
	Name      string   `json:"name"`             // "" for the browser
	Languages []string `json:"languages"`        // empty: any
	Voices    []string `json:"voices,omitempty"` // of who speaks, the usual one first
	State     string   `json:"state"`
	Reason    string   `json:"reason,omitempty"` // of starting and failed, in words
	// Files is the model for the page, when the page itself does it (register.OnDevice).
	Files []register.VoiceFile `json:"files,omitempty"`
	By    string               `json:"by,omitempty"` // the connector whose program in the page it is for
}

// VoiceOption is a voice that a person can choose, with the places where it can run here.
type VoiceOption struct {
	register.Voice
	At []VoicePlaceOption `json:"at"`
}

// VoicePlaceOption is such a place, and what it lacks here.
type VoicePlaceOption struct {
	register.VoicePlace
	Missing  string `json:"missing,omitempty"`   // why nobody can choose it now, in one line
	NeedsKey string `json:"needs_key,omitempty"` // with another key a person can: the kind of account for it
	KeyFor   string `json:"key_for,omitempty"`   // whose key that is
	// Connecting: nobody types that key, the account is connected with a click.
	Connecting *VoiceConnect `json:"connect,omitempty"`
}

// VoiceState is all that the page shows of it.
type VoiceState struct {
	Chosen bool          `json:"chosen"` // a person chose, be it that nobody listens and speaks
	Listen VoiceNow      `json:"listen"`
	Speak  VoiceNow      `json:"speak"`
	Own    *OwnVoice     `json:"own,omitempty"`
	Voices []VoiceOption `json:"voices"`
}

type voices struct {
	mu       sync.Mutex
	chosen   *VoiceChoice                // nil: nobody chose yet
	programs map[string]*voiceProgram    // by voice and place, those that are wanted
	last     map[string]chan struct{}    // closed when the last one of that voice and place has ended
	asked    map[string]voiceAnswer      // by address, path and key
	trying   map[string]bool             // likewise, by saysAWord
	connects map[string]*voiceConnecting // by connectKey
	running  sync.WaitGroup
	over     chan struct{} // closed when the daemon ends
	pace     voicePace
	rentMu   sync.Mutex // of the file that rented.name keeps
}

// voicePace is how patient the daemon is with a program. Tests shorten it.
type voicePace struct {
	look     time.Duration // from one look at a program that starts to the next
	still    time.Duration // so long it may neither answer nor fetch anything
	unseen   time.Duration // likewise, where nobody here sees what it fetches
	pause    time.Duration // before the first new start; then twice as long
	settled  time.Duration // one that ran so long counts as good again
	lastWord time.Duration // so long one that is no longer wanted may finish a sentence
}

var usualVoicePace = voicePace{look: time.Second, still: 3 * time.Minute, unseen: fetchTime, pause: 5 * time.Second, settled: 10 * time.Minute, lastWord: time.Minute}

const voiceStarts = 4 // so often in a row a program is started before the daemon gives up

type voiceProgram struct {
	state, reason string
	run           *RunningProgram
	calls         sync.WaitGroup // those under way; none is added once it is no longer wanted
	quit          context.CancelFunc
}

type voiceAnswer struct {
	at  time.Time
	why string // "": somebody is there
	key bool   // the key is why
}

func (r *Runtime) voiceFile() string { return filepath.Join(r.stateDir, "voice.json") }

// loadVoice reads the choice. It starts nothing.
func (r *Runtime) loadVoice() {
	r.voice = voices{programs: map[string]*voiceProgram{}, last: map[string]chan struct{}{}, asked: map[string]voiceAnswer{}, trying: map[string]bool{}, connects: map[string]*voiceConnecting{}, over: make(chan struct{}), pace: usualVoicePace}
	r.programs = map[string]programStarter{
		register.Here:      &besideAgenity{r: r},
		register.InCluster: onCluster{},
	}
	b, err := os.ReadFile(r.voiceFile())
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var c VoiceChoice
	if err == nil {
		err = json.Unmarshal(b, &c)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-voice] the choice of a voice cannot be read, so nobody has chosen one: %v\n", err)
		return
	}
	r.voice.chosen = &c
}

// StartVoice starts the programs of the voice that a person chose before.
func (r *Runtime) StartVoice() {
	r.voice.mu.Lock()
	defer r.voice.mu.Unlock()
	r.startVoicesLocked()
	r.endLeftoversLocked()
}

// endLeftoversLocked stops the programs on rented computers that nobody wants and that a daemon
// which was killed has left running. They would go on to cost.
func (r *Runtime) endLeftoversLocked() {
	for _, v := range allVoices() {
		for _, at := range v.At {
			for _, half := range []string{speech.Listens, speech.Speaks} {
				w, ok := programFor(v, at, half)
				if !ok || !at.Rents() || r.voice.programs[w.key] != nil || closed(r.voice.over) {
					continue
				}
				over := make(chan struct{})
				r.voice.last[w.key] = over // a new one waits for this
				r.voice.running.Go(func() {
					defer close(over)
					ctx, cancel := context.WithTimeout(context.Background(), stopTime)
					defer cancel()
					rented{r}.leftovers(ctx, w.name, w.order)
				})
			}
		}
	}
}

// endVoice ends the programs, with the daemon.
func (r *Runtime) endVoice() {
	if r.voice.over == nil { // loadVoice has not run
		return
	}
	r.voice.mu.Lock()
	if !closed(r.voice.over) {
		close(r.voice.over)
	}
	for key, p := range r.voice.programs {
		p.quit()
		delete(r.voice.programs, key)
	}
	for key, c := range r.voice.connects {
		c.quit()
		delete(r.voice.connects, key)
	}
	r.voice.mu.Unlock()
	r.voice.running.Wait()
}

func closed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// allVoices are those of the register, and before them the speech services that the
// installation brings as a source.
func allVoices() []register.Voice {
	var all []register.Voice
	for _, p := range register.Current().Providers {
		if p.Speech == nil {
			continue
		}
		v := register.Voice{ID: "provider:" + p.ID, Name: p.Name, About: cmp.Or(p.About, "The speech service that this installation brings."),
			At: []register.VoicePlace{{Place: register.AtService, About: "What you say goes to this service.", Address: p.Offers[register.OpenAIAudio], Account: p.Account}}}
		if p.Speech.Listen != "" {
			v.Listens = &register.VoiceHalf{Model: p.Speech.Listen, Languages: p.Speech.Languages}
		}
		if p.Speech.Speak != "" {
			v.Speaks = &register.VoiceHalf{Model: p.Speech.Speak, Voices: p.Speech.Voices, Languages: p.Speech.Languages}
		}
		all = append(all, v)
	}
	return append(all, register.Current().Voices...)
}

func voiceHalf(v register.Voice, half string) *register.VoiceHalf {
	if half == speech.Listens {
		return v.Listens
	}
	return v.Speaks
}

// pickOf is the choice for one half. When nobody chose, it is the speech service of the
// installation, and without one the browser.
func (r *Runtime) pickOf(c *VoiceChoice, half string) VoicePick {
	if c != nil {
		return c.of(half)
	}
	for _, v := range allVoices() {
		if at := v.At[0]; strings.HasPrefix(v.ID, "provider:") && voiceHalf(v, half) != nil && r.voiceKey(at) != "" {
			return VoicePick{v.ID, at.Place}
		}
	}
	return VoicePick{register.InBrowser, register.InBrowser}
}

// found is the voice that somebody picked for one half, and what is at its place.
func (p VoicePick) found(half string) (v register.Voice, at register.VoicePlace, ok bool) {
	for _, v = range allVoices() {
		if v.ID == p.Voice && voiceHalf(v, half) != nil {
			at, ok = v.Place(p.Place)
			return v, at, ok
		}
	}
	return register.Voice{}, at, false
}

// ofPerson says that the person gives the address of the service.
func ofPerson(at register.VoicePlace) bool {
	return at.Place == register.AtService && at.Address == ""
}

// voiceKey is the key with which a voice is called at a place, or a computer for it is ordered there.
func (r *Runtime) voiceKey(at register.VoicePlace) string {
	key := ""
	if at.Account != "" {
		to := connectors.At(at.Address)
		if at.Rents() {
			to = connectors.Here.ToPlace(at.Place, at.On, at.Address)
		}
		key = r.KeyOf(at.Account, to)
	}
	if key == "" && at.KeyFile != "" {
		b, _ := os.ReadFile(at.KeyFile)
		key = strings.TrimSpace(string(b))
	}
	return key
}

// needsKey says that a service takes only calls with a key.
func needsKey(at register.VoicePlace) bool { return at.Account != "" || at.KeyFile != "" }

// serviceName is who runs the service at a place.
func serviceName(v register.Voice, at register.VoicePlace) string {
	if c, is := register.Current().Connector(at.Place); is {
		return c.Name
	}
	return v.Name
}

// who says who does one half, and how to call it. p is the program that Agenity runs for it.
func (r *Runtime) who(c *VoiceChoice, half string) (now VoiceNow, s speech.Service, p *voiceProgram) {
	now = VoiceNow{VoicePick: r.pickOf(c, half), Languages: []string{}, State: VoiceOff}
	if now.Voice == "" {
		return now, s, nil
	}
	fails := func(why string) (VoiceNow, speech.Service, *voiceProgram) {
		now.State, now.Reason = VoiceFailed, why
		return now, s, p
	}
	v, at, ok := now.found(half)
	if !ok {
		return fails("This voice is not there any more. Choose another one.")
	}
	h := voiceHalf(v, half)
	now.State = VoiceReady
	if at.Place == register.InBrowser {
		return now, s, nil
	}
	now.Name, now.Languages = v.Name, append(now.Languages, h.Languages...)
	if at.Place == register.OnDevice {
		now.Files, now.By = at.Files, at.By
		return now, s, nil
	}
	s = speech.Service{Name: v.Name, Address: at.Address, Listen: h.Model, Speak: h.Model, Sound: v.Sound, Way: connectors.Here.Through(nil)}
	if len(h.Voices) > 0 {
		now.Voices, s.Voice = h.Voices, h.Voices[0]
	}
	w, runs := programFor(v, at, half)
	switch {
	case runs:
		if p = r.voice.programs[w.key]; p == nil {
			return fails("It does not run.")
		}
		now.State, now.Reason = p.state, p.reason
		if p.run != nil {
			s.Address, s.Key = p.run.Where()
			s.Address += w.order.Path
		}
	case ofPerson(at):
		if c == nil || c.Own == nil {
			return fails("The address of the service is missing.")
		}
		s.Address, s.Listen, s.Speak, s.Voice = c.Own.Address, c.Own.Listen, c.Own.Speak, c.Own.Voice
		if c.Own.KeyID != "" && r.vaultNow() != nil {
			key, _ := r.vaultNow().GetValue(c.Own.KeyID, connectors.At(c.Own.Address))
			s.Key = strings.TrimSpace(key)
		}
	default:
		if s.Key = r.voiceKey(at); s.Key == "" && needsKey(at) {
			return fails("The key for " + serviceName(v, at) + " is missing.")
		}
	}
	return now, s, p
}

// Speech is who does one half now, for one call. After the call done has to be called: until
// then a program that is no longer wanted is not stopped.
func (r *Runtime) Speech(half string) (now VoiceNow, s speech.Service, done func()) {
	r.voice.mu.Lock()
	defer r.voice.mu.Unlock()
	now, s, p := r.who(r.voiceNowLocked(), half)
	if p == nil || now.State != VoiceReady {
		return now, s, func() {}
	}
	p.calls.Add(1)
	return now, s, p.calls.Done
}

const (
	answerTime = 3 * time.Second  // for one that is asked whether it is there
	answerGood = 30 * time.Second // so long the answer counts
)

// voiceAnswers says whether somebody listens or speaks at an address.
func (r *Runtime) voiceAnswers(s speech.Service, half string) voiceAnswer {
	model := ""
	if half == speech.Speaks {
		model = s.Speak
	}
	return r.askedOnce(s.Address+half+"\n"+model+"\n"+s.Key, func(ctx context.Context) (a voiceAnswer) {
		if err := s.Answers(ctx, half); err != nil {
			a.why, a.key = err.Error()+".", errors.Is(err, speech.ErrKey)
		}
		return a
	})
}

// askedOnce asks, and for a while it knows the answer.
func (r *Runtime) askedOnce(key string, ask func(context.Context) voiceAnswer) voiceAnswer {
	r.voice.mu.Lock()
	a, ok := r.voice.asked[key]
	r.voice.mu.Unlock()
	if ok && time.Since(a.at) < answerGood {
		return a
	}
	ctx, cancel := context.WithTimeout(context.Background(), answerTime)
	defer cancel()
	a = ask(ctx)
	a.at = time.Now()
	r.voice.mu.Lock()
	r.voice.asked[key] = a
	r.voice.mu.Unlock()
	return a
}

// How long it counts that a voice has said a word, and that it has not. A try costs what a word
// costs, one that finds no computer nothing.
const (
	wordWorked = 10 * time.Minute
	wordFailed = 30 * time.Second
	wordTime   = 30 * time.Second
)

// saysAWord says whether a voice does its work whose door answers also while nobody behind it has
// the model (Brief.TryVoice): the only way to know is a word. Nobody waits for that: until it is
// known for the first time, the voice is starting.
func (r *Runtime) saysAWord(pick VoicePick, s speech.Service, half string) (state, reason string) {
	v, at, ok := pick.found(half)
	if !ok {
		return VoiceFailed, "This voice is not there any more. Choose another one."
	}
	if half == speech.Listens {
		v.Speaks = nil
	} else {
		v.Listens = nil
	}
	key := s.Address + half + "\nworks\n" + s.Key
	r.voice.mu.Lock()
	defer r.voice.mu.Unlock()
	a, known := r.voice.asked[key]
	good := wordWorked
	if a.why != "" {
		good = wordFailed
	}
	if (!known || time.Since(a.at) > good) && !r.voice.trying[key] && !closed(r.voice.over) {
		r.voice.trying[key] = true
		r.voice.running.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), wordTime)
			defer cancel()
			go func() {
				select {
				case <-r.voice.over:
					cancel()
				case <-ctx.Done():
				}
			}()
			now := voiceAnswer{why: wordsAt(at, tryVoice(ctx, s, v))}
			r.voice.mu.Lock()
			defer r.voice.mu.Unlock()
			now.at = time.Now()
			r.voice.asked[key] = now
			delete(r.voice.trying, key)
		})
	}
	switch {
	case !known:
		return VoiceStarting, "It tries to say a word."
	case a.why != "":
		return VoiceFailed, a.why
	}
	return VoiceReady, ""
}

// wordsAt says to a person why a voice does not work, first in the sentence of who gives it.
func wordsAt(at register.VoicePlace, err error) string {
	if err == nil {
		return ""
	}
	var no *speech.Error
	if c, _ := register.Current().Connector(at.Place); errors.As(err, &no) {
		if says := c.Says(no.Status, ""); says != "" {
			return says
		}
	}
	return strings.ToUpper(err.Error()[:1]) + strings.TrimRight(err.Error()[1:], ".") + "."
}

// option says what a voice lacks at a place here.
func (r *Runtime) option(v register.Voice, at register.VoicePlace) (o VoicePlaceOption) {
	o.VoicePlace = at
	switch {
	case at.Program != nil:
		o.Missing = r.NoProgram(at.Place, programOf(v), *at.Program)
	case at.Rents():
		a := rented{r}.answers(at.Rented(register.ProgramOrder{}))
		none := needsKey(at) && r.voiceKey(at) == ""
		if o.Missing = a.why; a.key || a.why == "" && none {
			o.NeedsKey, o.KeyFor = at.Account, serviceName(v, at)
		}
		if a.key && none { // nothing else is missing
			o.Missing = ""
		}
	case at.Address != "":
		s := speech.Service{Name: serviceName(v, at), Address: at.Address, Key: r.voiceKey(at), Way: connectors.Here.Through(nil)}
		if v.Speaks != nil {
			s.Speak = v.Speaks.Model
		}
		for _, half := range []string{speech.Listens, speech.Speaks} {
			if voiceHalf(v, half) != nil && o.Missing == "" {
				a := r.voiceAnswers(s, half)
				o.Missing = a.why
				if a.key {
					o.NeedsKey, o.KeyFor = at.Account, s.Name
				}
			}
		}
		if o.Missing == "" && s.Key == "" && needsKey(at) {
			o.NeedsKey, o.KeyFor = at.Account, s.Name
		}
	}
	if o.NeedsKey != "" && at.Connect != "" {
		r.connectable(v, at, &o)
	}
	return o
}

// offered says whether a place has a meaning here: a daemon on a cluster has no machine of
// its own, and another one no cluster.
func offered(at register.VoicePlace) bool {
	onCluster := places.InCluster()
	return at.Program == nil || (at.Place == register.InCluster) == onCluster
}

// Voice is what the page shows: the choice, how it goes, and what there is to choose. It asks
// the services whether they are there, and starts nothing.
func (r *Runtime) Voice() VoiceState {
	r.voice.mu.Lock()
	c := r.voiceNowLocked()
	r.voice.mu.Unlock()
	st := VoiceState{Chosen: c != nil, Voices: []VoiceOption{}}
	if c != nil && c.Own != nil {
		own := *c.Own
		own.By, st.Own = "", &own
	}
	var all sync.WaitGroup
	for _, v := range allVoices() {
		o := VoiceOption{Voice: v}
		for _, at := range v.At {
			if offered(at) {
				o.At = append(o.At, VoicePlaceOption{VoicePlace: at})
			}
		}
		if len(o.At) == 0 {
			continue
		}
		for i := range o.At {
			all.Go(func() { o.At[i] = r.option(v, o.At[i].VoicePlace) })
		}
		st.Voices = append(st.Voices, o)
	}
	for half, now := range map[string]*VoiceNow{speech.Listens: &st.Listen, speech.Speaks: &st.Speak} {
		all.Go(func() {
			r.voice.mu.Lock()
			is, s, p := r.who(c, half)
			r.voice.mu.Unlock()
			if is.State == VoiceReady && is.Name != "" && is.Place != register.OnDevice && p == nil {
				if a := r.voiceAnswers(s, half); a.why != "" {
					is.State, is.Reason = VoiceFailed, a.why
				} else if c, _ := register.Current().Connector(is.Place); c.TryVoice {
					is.State, is.Reason = r.saysAWord(is.VoicePick, s, half)
				}
			}
			*now = is
		})
	}
	all.Wait()
	return st
}

// CheckVoice says what is wrong with a choice.
func (r *Runtime) CheckVoice(c VoiceChoice) error {
	for _, half := range []string{speech.Listens, speech.Speaks} {
		pick := c.of(half)
		if pick == (VoicePick{}) {
			continue
		}
		v, at, ok := pick.found(half)
		if !ok {
			return fmt.Errorf("there is no voice %q at %q for this", pick.Voice, pick.Place)
		}
		if lacks := r.option(v, at); lacks.Missing != "" {
			return fmt.Errorf("%s cannot be used yet: %s", v.Name, lacks.Missing)
		} else if lacks.Connecting != nil {
			return fmt.Errorf("%s needs your account at %s", v.Name, lacks.KeyFor)
		} else if lacks.NeedsKey != "" {
			return fmt.Errorf("%s needs your key for %s", v.Name, lacks.KeyFor)
		}
		if !ofPerson(at) {
			continue
		}
		switch {
		case c.Own == nil || c.Own.Address == "":
			return errors.New("the address of the service is missing")
		case half == speech.Listens && c.Own.Listen == "":
			return errors.New("the model that listens is missing")
		case half == speech.Speaks && (c.Own.Speak == "" || c.Own.Voice == ""):
			return errors.New("the model that speaks or its voice is missing")
		}
		if err := register.AudioAddress(c.Own.Address); err != nil {
			return err
		}
	}
	return nil
}

// ChooseVoice takes a choice, keeps it and starts what it needs. Who is speaking at that
// moment is heard to the end by the one that was chosen before. The same choice again starts
// a program that has failed once more.
func (r *Runtime) ChooseVoice(c VoiceChoice) error {
	if err := r.CheckVoice(c); err != nil {
		return err
	}
	return r.keepsVoice(c)
}

// keepsVoice does the same with a choice that nobody has to check.
func (r *Runtime) keepsVoice(c VoiceChoice) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	r.voice.mu.Lock()
	defer r.voice.mu.Unlock()
	if closed(r.voice.over) {
		return errors.New("this Agenity is ending")
	}
	path := r.voiceFile()
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return err
	}
	r.voice.chosen = &c
	clear(r.voice.asked)
	r.startVoicesLocked()
	return nil
}

// startVoicesLocked starts the programs that the choice needs, and ends the others.
func (r *Runtime) startVoicesLocked() {
	if r.voice.chosen == nil || closed(r.voice.over) {
		return
	}
	want := map[string]wantedProgram{}
	for _, half := range []string{speech.Listens, speech.Speaks} {
		if v, at, ok := r.voice.chosen.of(half).found(half); ok {
			if w, runs := programFor(v, at, half); runs {
				want[w.key] = w
			}
		}
	}
	for key, p := range r.voice.programs {
		if _, still := want[key]; !still || p.state == VoiceFailed {
			p.quit()
			delete(r.voice.programs, key)
		}
	}
	for key, w := range want {
		if r.voice.programs[key] != nil {
			continue
		}
		ctx, quit := context.WithCancel(context.Background())
		p := &voiceProgram{state: VoiceStarting, reason: "Its program is starting.", quit: quit}
		before, over := r.voice.last[key], make(chan struct{})
		r.voice.programs[key], r.voice.last[key] = p, over
		r.voice.running.Go(func() {
			defer close(over)
			defer quit()
			if before != nil {
				<-before // both would have the same name and the same folder
			}
			r.keepVoice(ctx, p, w)
		})
	}
}

// programOf is the name of the program of a voice.
func programOf(v register.Voice) string { return "voice-" + v.ID }

// wantedProgram is a program that a voice needs for one half or for both.
type wantedProgram struct {
	key, name, place string
	v                register.Voice // with the halves that this program does
	order            register.ProgramOrder
}

// programFor is the program that does one half at a place. A rented computer does one half only.
func programFor(v register.Voice, at register.VoicePlace, half string) (w wantedProgram, ok bool) {
	w = wantedProgram{key: v.ID + "@" + at.Place, name: programOf(v), place: at.Place, v: v}
	switch {
	case at.Program != nil:
		w.order = *at.Program
	case half == speech.Listens && at.Listens != nil:
		w.key, w.name, w.v.Speaks, w.order = w.key+"/listens", w.name+"-listens", nil, at.Rented(*at.Listens)
	case half == speech.Speaks && at.Speaks != nil:
		w.key, w.name, w.v.Listens, w.order = w.key+"/speaks", w.name+"-speaks", nil, at.Rented(*at.Speaks)
	default:
		return w, false
	}
	return w, true
}

// keepVoice runs the program of a voice until ctx ends, and starts it again when it ends by
// itself. After voiceStarts in a row it gives up.
func (r *Runtime) keepVoice(ctx context.Context, p *voiceProgram, w wantedProgram) {
	v := w.v
	is := func(state, reason string, run *RunningProgram) {
		r.voice.mu.Lock()
		changed := p.state != state
		p.state, p.reason, p.run = state, reason, run
		r.voice.mu.Unlock()
		if changed && ctx.Err() == nil {
			fmt.Printf("voice: %s: %s\n", v.Name, strings.TrimSpace(state+". "+reason))
		}
	}
	pace := r.voice.pace
	pause := pace.pause
	for starts := 1; ctx.Err() == nil; starts++ {
		is(VoiceStarting, cmp.Or(p.reason, "Its program is starting."), nil)
		run, err := r.StartProgram(ctx, w.place, w.name, w.order)
		why := ""
		if err != nil {
			why = "Its program does not start: " + strings.TrimRight(err.Error(), ".") + "."
		} else {
			why = r.untilVoiceAnswers(ctx, run, w, func(reason string) { is(VoiceStarting, reason, nil) })
			if why == "" && ctx.Err() == nil {
				is(VoiceReady, "", run)
				since := time.Now()
				select {
				case <-ctx.Done():
				case <-run.Ended:
					why = run.Why()
					if time.Since(since) > pace.settled {
						starts, pause = 1, pace.pause
					}
				}
			}
			if ctx.Err() != nil {
				r.lastWords(p)
			}
			run.Stop()
		}
		if ctx.Err() != nil {
			return
		}
		if starts >= voiceStarts {
			is(VoiceFailed, why, nil)
			return
		}
		is(VoiceStarting, why+" It is started again.", nil)
		select {
		case <-ctx.Done():
		case <-time.After(pause):
			pause *= 2
		}
	}
}

// lastWords waits for the calls that are under way, but not for ever, and not when the daemon ends.
func (r *Runtime) lastWords(p *voiceProgram) {
	done := make(chan struct{})
	go func() { p.calls.Wait(); close(done) }()
	select {
	case <-done:
	case <-r.voice.over:
	case <-time.After(r.voice.pace.lastWord):
	}
}

// untilVoiceAnswers waits until a program that was started does its work, and says why it does
// not. The first time that takes as long as the models need to come here: as long as something
// comes, it is not stuck.
func (r *Runtime) untilVoiceAnswers(ctx context.Context, run *RunningProgram, w wantedProgram, says func(string)) string {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	works := make(chan error)
	go func() {
		for {
			if run.Waits == nil || run.Waits() == "" {
				s := speech.Service{Name: w.v.Name, Sound: w.v.Sound}
				s.Address, s.Key = run.Where()
				s.Address += w.order.Path
				err := tryVoice(ctx, s, w.v)
				select {
				case works <- err:
				case <-ctx.Done():
					return
				}
				if err == nil {
					return
				}
			}
			select {
			case <-time.After(r.voice.pace.look):
			case <-ctx.Done():
				return
			}
		}
	}()
	why, most, moved, still, words := "", int64(-1), time.Now(), r.voice.pace.still, ""
	if run.Kept == "" { // nobody here sees whether something comes
		still = r.voice.pace.unseen
	}
	look := time.NewTicker(r.voice.pace.look)
	defer look.Stop()
	for {
		select {
		case <-ctx.Done():
			return ""
		case <-run.Ended:
			return run.Why()
		case err := <-works:
			if err == nil {
				return ""
			}
			why = err.Error()
		case <-look.C:
			if has := sizeOf(run.Kept); has != most {
				most, moved = has, time.Now()
			}
			mib := int(most >> 20)
			if run.Waits != nil && run.Waits() != "" {
				if now := run.Waits(); now != words {
					words, moved = now, time.Now()
				}
				why = words
				says(words)
			} else if run.Kept == "" {
				says("Its program is starting. The first time that takes some minutes.")
			} else if mib < w.order.FetchesMiB && w.order.FetchesMiB > 0 {
				says(fmt.Sprintf("It fetches its models, only this once: %d of %d MB are here.", mib, w.order.FetchesMiB))
			} else {
				says("Its program is starting.")
			}
			if time.Since(moved) > still {
				return "Its program runs, but it does not work: " + strings.TrimRight(cmp.Or(why, "no answer"), ".") + "."
			}
		}
	}
}

// tryVoice lets a voice say one word and write it down.
func tryVoice(ctx context.Context, s speech.Service, v register.Voice) error {
	sound := speech.Silence
	if v.Speaks != nil {
		s.Speak = v.Speaks.Model
		if len(v.Speaks.Voices) > 0 {
			s.Voice = v.Speaks.Voices[0]
		}
		said, _, err := s.ReadOut(ctx, "Hello.")
		if err != nil {
			return err
		}
		defer said.Close()
		if sound, err = io.ReadAll(io.LimitReader(said, 8<<20)); err != nil {
			return errors.New("its sound breaks off")
		}
	}
	if v.Listens == nil {
		return nil
	}
	s.Listen = v.Listens.Model
	_, err := s.WriteDown(ctx, sound, "")
	return err
}

// OwnVoice is the service of which a person gave the address, nil without one.
func (r *Runtime) OwnVoice() *OwnVoice {
	r.voice.mu.Lock()
	defer r.voice.mu.Unlock()
	if c := r.voiceNowLocked(); c != nil {
		return c.Own
	}
	return nil
}
