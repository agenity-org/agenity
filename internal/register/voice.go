package register

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Voice is a way to talk aloud: who writes down what a person says, who reads the answers out,
// and where that can run. A person chooses one under Settings.
type Voice struct {
	ID    string `yaml:"id" json:"id"`
	Name  string `yaml:"name" json:"name"`             // the page says "<name> turns your speech into text."
	About string `yaml:"about" json:"about"`           // how good it is, in one sentence
	Needs string `yaml:"needs" json:"needs,omitempty"` // of the computer
	Costs string `yaml:"costs" json:"costs,omitempty"`
	// Suggest: the page shows it at first. The others are folded away under "More voices".
	Suggest bool `yaml:"suggest" json:"suggest,omitempty"`
	// Listens and Speaks are the two halves. One of them may be missing.
	Listens *VoiceHalf `yaml:"listens" json:"listens,omitempty"`
	Speaks  *VoiceHalf `yaml:"speaks" json:"speaks,omitempty"`
	// Sound is what it answers with, wav or mp3. Empty: wav, and mp3 when it does not know that. A
	// person hears the first word of a wav sooner: the page plays it while it arrives.
	Sound string       `yaml:"sound" json:"-"`
	At    []VoicePlace `yaml:"at" json:"at"`
}

// VoiceHalf is the model that listens or the one that speaks.
type VoiceHalf struct {
	Model  string   `yaml:"model" json:"model,omitempty"`
	Voices []string `yaml:"voices" json:"voices,omitempty"` // the first one is taken
	// Languages it knows, such as en. Empty: nobody has written them down. For another language
	// the page takes what the browser can do.
	Languages []string `yaml:"languages" json:"languages,omitempty"`
}

// The places where a voice can run. Any other is the id of a connector (internal/connectors).
const (
	InBrowser = "browser"
	OnDevice  = "device" // in the page too, with a model that Agenity brings
	Here      = "here"
	InCluster = "kubernetes" // the cluster in which Agenity runs. The choices of people are kept with this word
	AtService = "service"    // of the person or of the installation, by its address
)

var voicePlaces = []string{InBrowser, OnDevice, Here, InCluster, AtService}

// AtConnector says that it is a service of a connector, which has its name and its sentences.
func (p VoicePlace) AtConnector() bool { return !slices.Contains(voicePlaces, p.Place) }

// VoicePlace is a place with what is there: a service that runs already, by its address, or a
// program that Agenity starts.
type VoicePlace struct {
	Place string `yaml:"place" json:"place"`
	About string `yaml:"about" json:"about,omitempty"` // who gets the sound there
	// Address of a service with OpenAIAudio. A service without it: a person gives the address.
	Address string `yaml:"address" json:"-"`
	Account string `yaml:"account" json:"-"`  // the kind of the stored key for the address
	KeyFile string `yaml:"key_file" json:"-"` // the key of the installation
	GetKey  string `yaml:"get_key" json:"get_key,omitempty"`
	// Connect is where the account is connected with a click, by RFC 8628, and Scope what for.
	// Then nobody types a key.
	Connect string        `yaml:"connect" json:"-"`
	Scope   string        `yaml:"scope" json:"-"`
	Program *ProgramOrder `yaml:"program" json:"-"`
	// Listens and Speaks, only at a connector that gives a place: a program for each half, on a
	// computer that the person rents there. Address is then where it is ordered, Account who pays,
	// and On the id of the place, "" for the first one of the connector.
	Listens *ProgramOrder `yaml:"listens" json:"-"`
	Speaks  *ProgramOrder `yaml:"speaks" json:"-"`
	On      string        `yaml:"-" json:"-"`
	// From and Files, only OnDevice: the folder on the web with the model, and its files. The
	// program for them is in the page: the one of the connector By (web/src/lib/ear).
	By    string      `yaml:"-" json:"by,omitempty"`
	From  string      `yaml:"from" json:"-"`
	Files []VoiceFile `yaml:"files" json:"files,omitempty"`
}

// VoiceFile is a file of a model that listens in the page. The daemon fetches it once and hands
// it on only when it is the one with this sum.
type VoiceFile struct {
	Name   string `yaml:"name" json:"-"`
	SHA256 string `yaml:"sha256" json:"sha256"`
	Bytes  int64  `yaml:"bytes" json:"bytes"`
	// Languages it is for. Empty: every language needs it.
	Languages []string `yaml:"languages" json:"languages,omitempty"`
}

// Rents says that a person rents a computer for each half there.
func (p VoicePlace) Rents() bool { return p.Listens != nil || p.Speaks != nil }

// Rented is a program with where it is ordered.
func (p VoicePlace) Rented(o ProgramOrder) ProgramOrder {
	o.At, o.On, o.From, o.Account = p.Place, p.On, p.Address, p.Account
	return o
}

// ProgramOrder is a program that is no agent and that Agenity starts for itself, from an
// image. It answers over HTTP, only to Agenity.
type ProgramOrder struct {
	Image string `yaml:"image"`
	// Args may have {host} and {port}, where it has to listen, and {cores}, how many it may use.
	Args   []string          `yaml:"args"`
	Env    map[string]string `yaml:"env"`
	KeyEnv string            `yaml:"key_env"` // the variable for the key that every call shows
	Path   string            `yaml:"path"`    // of its interface, such as /v1
	// Keeps is the folder in the container for what it fetches once, and FetchesMiB how much
	// that is.
	Keeps      string       `yaml:"keeps"`
	FetchesMiB int          `yaml:"fetches_mib"`
	Settings   SettingsFile `yaml:"settings"`
	MemoryMiB  int          `yaml:"memory_mib"` // it gets no more
	Cores      int          `yaml:"cores"`      // likewise
	// On a rented computer: the memory of its graphics card, and a path that answers once the
	// program can work. The rest comes from the VoicePlace: the connector, its place, where it is
	// ordered and who pays.
	CardMemoryMiB int    `yaml:"card_memory_mib"`
	Ready         string `yaml:"ready"`
	Chart         string `yaml:"chart"` // the value of our chart that sets it up on a cluster
	At            string `yaml:"-"`
	On            string `yaml:"-"`
	From          string `yaml:"-"`
	Account       string `yaml:"-"`
}

// SettingsFile is a file that a program reads at its start.
type SettingsFile struct {
	At   string `yaml:"at"`
	Text string `yaml:"text"`
}

// Place finds what is said about a place.
func (v Voice) Place(id string) (VoicePlace, bool) {
	return find(v.At, id, func(p VoicePlace) string { return p.Place })
}

func (v Voice) check() error {
	switch {
	case !isID.MatchString(v.ID):
		return fmt.Errorf("id %q: small letters, digits and hyphens", v.ID)
	case v.Name == "" || v.About == "":
		return fmt.Errorf("%s: name and about are what a person reads, both are needed", v.ID)
	case v.Listens == nil && v.Speaks == nil:
		return fmt.Errorf("%s: want listens, speaks or both", v.ID)
	case v.Sound != "" && v.Sound != "mp3" && v.Sound != "wav":
		return fmt.Errorf("%s: sound is %q, want mp3 or wav", v.ID, v.Sound)
	case len(v.At) == 0:
		return fmt.Errorf("%s: at is empty: where does it run?", v.ID)
	}
	named := true // the models
	for i, p := range v.At {
		if j := slices.IndexFunc(v.At, func(o VoicePlace) bool { return o.Place == p.Place }); j < i {
			return fmt.Errorf("%s: the place %s is there twice", v.ID, p.Place)
		}
		if err := p.check(); err != nil {
			return fmt.Errorf("%s: %s: %w", v.ID, p.Place, err)
		}
		if p.Rents() && ((p.Listens == nil) != (v.Listens == nil) || (p.Speaks == nil) != (v.Speaks == nil)) {
			return fmt.Errorf("%s: %s: want a program for each half that it does, and for no other", v.ID, p.Place)
		}
		if p.Place == OnDevice {
			if err := v.checkFiles(p); err != nil {
				return fmt.Errorf("%s: %w", v.ID, err)
			}
		}
		named = named && p.Address == "" && p.Program == nil
	}
	for _, h := range []*VoiceHalf{v.Listens, v.Speaks} {
		if h == nil {
			continue
		}
		if !named && h.Model == "" {
			return fmt.Errorf("%s: a model is missing", v.ID)
		}
		if !named && h == v.Speaks && len(h.Voices) == 0 {
			return fmt.Errorf("%s: %s needs voices", v.ID, h.Model)
		}
		if i := slices.IndexFunc(h.Languages, func(l string) bool { return !isLanguage.MatchString(l) }); i >= 0 {
			return fmt.Errorf("%s: languages: %q, want two or three small letters, such as en", v.ID, h.Languages[i])
		}
	}
	return nil
}

// mostOfFile is how big a file of a model for the page may be. A browser holds it in its memory.
const mostOfFile = 256 << 20

var isSum = regexp.MustCompile(`^[0-9a-f]{64}$`)

// checkFiles says what is wrong with the model of a voice that listens in the page.
func (v Voice) checkFiles(p VoicePlace) error {
	if v.Listens == nil || v.Speaks != nil || len(v.Listens.Languages) == 0 {
		return errors.New("on the device: it listens only, and it names its languages")
	}
	if err := AudioAddress(p.From); err != nil || !strings.HasSuffix(p.From, "/") {
		return fmt.Errorf("from %q, want the address of a folder, such as https://models.example.com/ear/", p.From)
	}
	for _, f := range p.Files {
		if f.Name == "" || strings.ContainsAny(f.Name, "/?#% ") || !isSum.MatchString(f.SHA256) || f.Bytes <= 0 || f.Bytes > mostOfFile {
			return fmt.Errorf("the file %q: want its name, its sha256 and its bytes", f.Name)
		}
	}
	for _, l := range v.Listens.Languages {
		if !slices.ContainsFunc(p.Files, func(f VoiceFile) bool { return slices.Contains(f.Languages, l) }) {
			return fmt.Errorf("no file is for the language %s", l)
		}
	}
	return nil
}

// isAt says what is wrong with a place that is none of ours and no connector.
func (v Voice) isAt(connectors map[string]Brief) error {
	for _, p := range v.At {
		if _, is := connectors[p.Place]; !is && p.AtConnector() {
			return fmt.Errorf("%s: %s: want one of %s, or the id of a connector", v.ID, p.Place, strings.Join(voicePlaces, ", "))
		}
	}
	return nil
}

func (p VoicePlace) check() error {
	for _, address := range []string{p.Address, p.Connect} {
		if address == "" {
			continue
		}
		if err := AudioAddress(address); err != nil {
			return err
		}
	}
	if p.Connect != "" && (p.Address == "" || p.Account == "") {
		return errors.New("connect: want the address and the account that it is for")
	}
	if p.KeyFile != "" && !path.IsAbs(p.KeyFile) {
		return fmt.Errorf("key_file %q is no full path", p.KeyFile)
	}
	starts := p.Place == Here || p.Place == InCluster
	switch {
	case p.Program != nil && !starts:
		return errors.New("a program: Agenity starts no program there")
	case p.Rents() && (!p.AtConnector() || p.Address == "" || p.Account == "" || p.Program != nil):
		return errors.New("a rented computer: only at a connector, with the address where it is ordered and the account that pays")
	case p.Program != nil && p.Address != "":
		return errors.New("want an address or a program, not both")
	case p.Program == nil && p.Address == "" && (starts || p.AtConnector()):
		return errors.New("an address is missing")
	case (p.Place == InBrowser || p.Place == OnDevice) && p.Address != "":
		return errors.New("the browser has no address")
	case p.Place != OnDevice && (p.From != "" || len(p.Files) > 0):
		return errors.New("from and files: only on the device")
	case p.Program != nil:
		return p.Program.check()
	}
	for _, o := range []*ProgramOrder{p.Listens, p.Speaks} {
		if o == nil {
			continue
		}
		if o.KeyEnv != "" || o.Keeps != "" || o.Settings.At != "" {
			return errors.New("a rented computer: it takes no key_env, no settings and keeps nothing")
		}
		rented := *o
		rented.KeyEnv = "NONE" // only the place leads to it, and that asks for the key
		if err := rented.check(); err != nil {
			return err
		}
	}
	return nil
}

// AudioAddress says what is wrong with the address of a service that listens or speaks.
func AudioAddress(address string) error {
	if u, err := url.Parse(address); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%q is no address, such as https://voice.example.com/v1", address)
	}
	return nil
}

func (o ProgramOrder) check() error {
	switch {
	case o.Image == "" || strings.HasPrefix(o.Image, "-") || strings.ContainsAny(o.Image, " \t\n"):
		return fmt.Errorf("image %q", o.Image)
	case o.MemoryMiB <= 0 || o.Cores <= 0:
		return errors.New("memory_mib and cores are its limits, both are needed")
	case o.KeyEnv == "" || !isVariable.MatchString(o.KeyEnv):
		return fmt.Errorf("key_env %q is no name of a variable: others on the machine must not use it", o.KeyEnv)
	case o.CardMemoryMiB < 0 || o.Ready != "" && !strings.HasPrefix(o.Ready, "/"):
		return errors.New("card_memory_mib is a number of MB, and ready a path such as /health")
	case o.Path != "" && (!strings.HasPrefix(o.Path, "/") || path.Clean(o.Path) != o.Path):
		return fmt.Errorf("path %q, want one such as /v1", o.Path)
	case o.Keeps != "" && (!path.IsAbs(o.Keeps) || path.Clean(o.Keeps) != o.Keeps || strings.Contains(o.Keeps, ":")):
		return fmt.Errorf("keeps %q is no full path", o.Keeps)
	case o.Settings.At != "" && (!path.IsAbs(o.Settings.At) || path.Clean(o.Settings.At) != o.Settings.At || strings.Contains(o.Settings.At, ":")):
		return fmt.Errorf("settings.at %q is no full path", o.Settings.At)
	}
	for name := range o.Env {
		if !isVariable.MatchString(name) || name == o.KeyEnv {
			return fmt.Errorf("env: %q", name)
		}
	}
	return nil
}
