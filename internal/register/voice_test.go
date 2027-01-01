package register

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// What is shipped: each voice says what it is for, and what Agenity starts is one certain
// image with certain models.
func TestTheVoicesThatAreShipped(t *testing.T) {
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	s := again()
	want := map[string]string{"browser": "browser", "device": "device", "small": "here kubernetes", "own": "service"}
	if len(s.Voices) != len(want) {
		t.Errorf("%d voices", len(s.Voices))
	}
	for _, v := range s.Voices {
		var at []string
		for _, p := range v.At {
			at = append(at, p.Place)
			if p.About == "" {
				t.Errorf("%s at %s does not say who gets the sound", v.ID, p.Place)
			}
			if len(p.Files) > 0 && (!regexp.MustCompile(`^https://\S+/resolve/[0-9a-f]{40}/\S+/$`).MatchString(p.From) || len(p.Files) != 17) {
				t.Errorf("%s: %d files from %s, which can be others tomorrow", v.ID, len(p.Files), p.From)
			}
			if p.Program == nil {
				continue
			}
			if !regexp.MustCompile(`@sha256:[0-9a-f]{64}$`).MatchString(p.Program.Image) {
				t.Errorf("%s: %s can be another image tomorrow", v.ID, p.Program.Image)
			}
			urls := regexp.MustCompile(`https://\S+`).FindAllString(p.Program.Settings.Text, -1)
			for _, u := range urls {
				if !regexp.MustCompile(`/resolve/[0-9a-f]{40}/`).MatchString(u) {
					t.Errorf("%s: %s can be another model tomorrow", v.ID, u)
				}
			}
			if len(urls) != 4 {
				t.Errorf("%s: %d models", v.ID, len(urls))
			}
		}
		if got := strings.Join(at, " "); got != want[v.ID] || v.Listens == nil || (v.Speaks == nil) != (v.ID == "device") {
			t.Errorf("%s runs at %q, want %q", v.ID, got, want[v.ID])
		}
		if strings.Contains(v.About+v.Needs+v.Costs, "—") {
			t.Errorf("%s: a dash that people do not write", v.ID)
		}
	}
}

func TestWhatAVoiceNeeds(t *testing.T) {
	const good = `version: agenity.org/v1
kind: voice
id: ours
name: Our voice
about: Good.
listens: {model: ear, languages: [en]}
speaks: {model: mouth, voices: [anna]}
at:
  - {place: here, address: "http://127.0.0.1:8790/v1"}
`
	program := `at: [{place: here, program: {image: "voice:1", key_env: KEY, memory_mib: 1, cores: 1, keeps: /models, settings: {at: /a.ini}}}]`
	rented := `at: [{place: hills, address: "http://x", account: a, listens: {image: "ear:1", memory_mib: 1, cores: 2}, speaks: {image: "mouth:1", memory_mib: 1, cores: 1, ready: /health, card_memory_mib: 1}}]`
	device := `at: [{place: device, from: "https://x/y/", files: [{name: a.gz, sha256: "` + strings.Repeat("0a", 32) + `", bytes: 9, languages: [en]}]}]`
	speaks := "speaks: {model: mouth, voices: [anna]}\n"
	at := "at:\n  - {place: here, address: \"http://127.0.0.1:8790/v1\"}\n"
	Plug(func() (Entries, string) { return Entries{Connectors: map[string]Brief{"hills": {Name: "Hills"}}}, "" })
	t.Cleanup(func() { Plug(nil) })
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	for _, c := range []struct{ old, with, want string }{
		{"", "", ""},
		{at, program, ""},
		{at, strings.Replace(program, "/models", "models", 1), "no full path"},
		{at, strings.Replace(program, "/a.ini", "/a.ini:rw", 1), "no full path"},
		{at, strings.Replace(program, "cores: 1", "cores: 0", 1), "its limits"},
		{at, strings.Replace(program, "KEY", "key", 1), "no name of a variable"},
		{at, strings.Replace(program, "voice:1", "--privileged", 1), "image"},
		{at, strings.Replace(program, "place: here", "place: hills", 1), "starts no program there"},
		{at, strings.Replace(program, "{place: here,", "{place: here, address: \"http://x\",", 1), "not both"},
		{at, rented, ""},
		{at, strings.Replace(rented, "place: hills", "place: here", 1), "only at a connector"},
		{at, strings.Replace(rented, "account: a, ", "", 1), "only at a connector"},
		{at, strings.Replace(rented, "speaks:", "listens:", 1), "already"},
		{at, strings.Replace(rented, "image: \"ear:1\"", "image: \"ear:1\", keeps: /models", 1), "keeps nothing"},
		{at, strings.Replace(rented, "cores: 2", "cores: 0", 1), "its limits"},
		{at, strings.Replace(rented, "ready: /health", "ready: health", 1), "a path such as"},
		{speaks + at, device, ""},
		{at, device, "listens only"},
		{speaks + at, strings.Replace(device, "https://x/y/", "https://x/y", 1), "address of a folder"},
		{speaks + at, strings.Replace(device, "https://x/y/", "/etc/", 1), "address of a folder"},
		{speaks + at, strings.Replace(device, "a.gz", "../a.gz", 1), "want its name"},
		{speaks + at, strings.Replace(device, "0a0a", "0A0A", 1), "its sha256"},
		{speaks + at, strings.Replace(device, "bytes: 9", "bytes: 999999999", 1), "its bytes"},
		{speaks + at, strings.Replace(device, "languages: [en]", "languages: [tr]", 1), "no file is for the language en"},
		{speaks + at, strings.Replace(device, "place: device", "place: service", 1), "only on the device"},
		{speaks + at, strings.Replace(device, "place: device", "place: device, address: \"http://x\"", 1), "no address"},
		{"listens: {model: ear, languages: [en]}\n", "", ""},
		{"about: Good.\n", "", "both are needed"},
		{"id: ours", "id: Ours", "small letters"},
		{"model: ear", "models: ear", "models"},
		{"languages: [en]", "languages: [en-US]", "such as en"},
		{", voices: [anna]", "", "needs voices"},
		{"model: ear, ", "", "a model is missing"},
		{"http://127", "ftp://127", "is no address"},
		{"http://127", "http://me:secret@127", "is no address"},
		{", address: \"http://127.0.0.1:8790/v1\"", "", "an address is missing"},
		{"place: here", "place: moon", "want one of"},
		{"place: here", "place: browser", "no address"},
		{at, "at: []\n", "where does it run"},
		{at, at + "  - {place: here, address: \"http://x\"}\n", "there twice"},
	} {
		put(t, filepath.Join(dir, "ours.yaml"), strings.Replace(good, c.old, c.with, 1))
		s := again()
		_, ok := s.Voice("ours")
		if why := strings.Join(s.Problems, " "); c.want == "" && (!ok || why != "") || c.want != "" && !strings.Contains(why, c.want) {
			t.Errorf("%q in place of %q: found %v, problems %q, want %q", c.with, c.old, ok, why, c.want)
		}
	}
}
