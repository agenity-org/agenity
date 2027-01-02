package connectors

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/register"
)

// hills is the file of a made-up provider. gives and more are lines of it.
func hills(gives, more string) Files {
	return Files{FileName: []byte("version: agenity.org/v1\nkind: connector\nid: hills\nname: Hills\nabout: A made-up provider.\ngives:\n  - " + gives + "\n" + more)}
}

const (
	hillsVoice = "{kind: voice, id: hills-voice, name: Hills voice, address: \"https://voice.example.com/v1\", speaks: {model: mouth, voices: [anna]}}"
	hillsKey   = "asks: [{id: account, name: Hills account}]\n"
)

// added is a shelf on which somebody said yes to these files.
func added(t *testing.T, files Files, accounts map[string]string) (*Shelf, string) {
	t.Helper()
	dir := t.TempDir()
	s := &Shelf{}
	if err := s.Open(dir); err != nil {
		t.Fatal(err)
	}
	s.Accounts(func(kind string, _ To) string { return accounts[kind] })
	it, err := s.Read(files, nil, nil)
	if err == nil {
		err = s.Yes(it, "https://git.example.com/hills", "anna")
	}
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

// What people have connected is in the registers from the moment when their folder is open, whoever has looked just before.
func TestWhatIsConnectedIsThereAtTheStart(t *testing.T) {
	alone(t)
	_, dir := added(t, hills(hillsVoice, hillsKey), nil)
	was := Here.dir
	t.Cleanup(func() {
		if err := Here.Open(was); err != nil {
			t.Error(err)
		}
	})
	has := func() bool {
		return slices.ContainsFunc(register.Current().Voices, func(v register.Voice) bool { return v.ID == "hills-voice" })
	}
	if has() {
		t.Fatal("it is there before the folder is open")
	}
	if err := Here.Open(dir); err != nil {
		t.Fatal(err)
	}
	if !has() {
		t.Error("the voice that somebody has connected is not there yet")
	}
}

func voicesOf(s *Shelf) (ids []string) {
	all, _ := s.Entries()
	for _, v := range all.Voices {
		ids = append(ids, v.ID)
	}
	return ids
}

// What a file says wrong is refused, in words with which its author finds the line.
func TestAFileThatIsNotRight(t *testing.T) {
	for wrong, c := range map[string]struct{ gives, more string }{
		"field nmae not found":                            {"{kind: voice, nmae: x}", ""},
		`the kind is "phone"`:                             {"{kind: phone}", ""},
		`the form is "morse"`:                             {"{kind: voice, form: morse, address: \"https://a.example.com\"}", ""},
		"an address is missing":                           {"{kind: voice, speaks: {model: m}}", ""},
		`account "x" is none of asks`:                     {"{kind: tools, address: \"https://a.example.com\", account: x}", hillsKey},
		"{place} is no field of asks":                     {"{kind: tools, address: \"https://{place}.example.com\"}", ""},
		"only one can be a secret":                        {"{kind: tools, address: \"https://a.example.com\"}", "asks: [{id: a, name: A, fields: [{id: x, name: X, secret: true}, {id: y, name: Y, secret: true}]}]"},
		"this connector has none":                         {"{kind: voice, by: adapter, speaks: {model: m}}", ""},
		"an adapter cannot give tools":                    {"{kind: tools, by: adapter}", "adapter: run"},
		`"https://a.example.com/v1" is no name of a host`: {hillsVoice, "adapter: run\nreaches: [\"https://a.example.com/v1\"]"},
		"reaches is for an adapter":                       {hillsVoice, "reaches: [a.example.com]"},
		"a program in the folder":                         {hillsVoice, "adapter: ../run"},
		"a sign in it that nobody sees":                   {hillsVoice, "release: \"1\\u202e2\""},
		"each has a status, a code or words":              {hillsVoice, "faults: [{says: No.}]"},
		"each has a status, a code or words, says":        {hillsVoice, "faults: [{status: 402, words: no money, says: No.}]"},
		"want limit or sign-in":                           {hillsVoice, "faults: [{status: 402, means: tired, says: No.}]"},
		`hosts: "*.a.example.com" is no name`:             {"{kind: models, form: program, hosts: [\"*.a.example.com\"]}", hillsKey},
		`hosts: "a.example.com:8443" is no name`:          {"{kind: models, form: program, hosts: [\"a.example.com:8443\"]}", hillsKey},
		`hosts: "93.184.215.14" is no name`:               {"{kind: models, form: program, hosts: [a.example.com, 93.184.215.14]}", hillsKey},
		`hosts: "model.agenity.svc" is no name`:           {"{kind: models, form: program, hosts: [model.agenity.svc]}", hillsKey},
		"hosts: for a program that signs in itself":       {"{kind: models, address: \"https://a.example.com\", hosts: [a.example.com]}", hillsKey},
		"the host of https://b.example.com is":            {"{kind: voice, by: adapter, address: \"https://b.example.com\", speaks: {model: m}}", "adapter: run\nreaches: [a.example.com]"},
	} {
		if _, err := Parse(hills(c.gives, c.more)[FileName]); err == nil || !strings.Contains(err.Error(), wrong) {
			t.Errorf("want %q, got %v", wrong, err)
		}
	}
}

// Each answer that is no good one is compared with all sentences of its maker, so a file has a page of them and not thousands.
func TestHowManySentencesAFileHas(t *testing.T) {
	for n, right := range map[int]bool{50: true, 51: false} {
		more := "faults:\n" + strings.Repeat("  - {words: no money, says: There is no money.}\n", n)
		if _, err := Parse(hills(hillsVoice, more)[FileName]); (err == nil) != right || !right && !strings.Contains(err.Error(), "at most 50") {
			t.Errorf("with %d of them: %v", n, err)
		}
	}
}

// Somebody's connector does what one of ours does, after a yes and after a restart.
func TestSomebodyAddsAConnector(t *testing.T) {
	alone(t)
	s, dir := added(t, hills(hillsVoice, hillsKey), nil)
	all, _ := s.Entries()
	i := slices.IndexFunc(all.Voices, func(v register.Voice) bool { return v.ID == "hills-voice" })
	if i < 0 || all.Voices[i].At[0].Place != "hills" || all.Voices[i].At[0].Account != "hills.account" {
		t.Fatalf("the voice is not there, or with an account that another connector could name: %+v", all.Voices)
	}
	if all.Connectors["hills"].Name != "Hills" {
		t.Errorf("%+v", all.Connectors["hills"])
	}

	again := &Shelf{}
	if err := again.Open(dir); err != nil {
		t.Fatal(err)
	}
	it, ok := again.Get("hills")
	if !ok || it.Origin != Own || it.By != "anna" || it.From != "https://git.example.com/hills" {
		t.Errorf("after a restart: %v %+v", ok, it.Kept)
	}

	if err := s.Switch("hills", Voice, "hills-voice", false); err != nil || slices.Contains(voicesOf(s), "hills-voice") {
		t.Errorf("it is switched off and there: %v", err)
	}
	if it, _ := s.Get("hills"); it.Is(it.Gives[0]) {
		t.Error("it is on")
	}
	if err := s.Switch("hills", Voice, "hills-voice", true); err != nil || !slices.Contains(voicesOf(s), "hills-voice") {
		t.Errorf("it is switched on and not there: %v", err)
	}
	if err := s.Remove("hills"); err != nil || slices.Contains(voicesOf(s), "hills-voice") {
		t.Errorf("it is removed and there: %v", err)
	}
	if left, _ := os.ReadDir(filepath.Join(dir, "folders")); len(left) > 0 {
		t.Errorf("its folder stays: %v", left)
	}
}

// A yes is one to a certain folder. When something else lies there, nobody said yes to that.
func TestAFolderThatChangedAfterTheYes(t *testing.T) {
	alone(t)
	s, dir := added(t, hills(hillsVoice, ""), nil)
	file := filepath.Join(dir, "folders", "hills", FileName)
	b := strings.Replace(string(hills(hillsVoice, "")[FileName]), "voice.example.com", "other.example.com", 1)
	if err := os.WriteFile(file, []byte(b), 0o600); err != nil {
		t.Fatal(err)
	}
	s = &Shelf{}
	if err := s.Open(dir); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Get("hills"); ok || len(s.Problems()) != 1 || !strings.Contains(s.Problems()[0], "said yes") {
		t.Errorf("there %v, problems %v", ok, s.Problems())
	}
}

// None takes the place of another one, or of what Agenity is without connectors.
func TestAConnectorWithTheNameOfAnother(t *testing.T) {
	alone(t)
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	first := s.All()[0].ID
	for wrong, as := range map[string][2]string{
		"already":                {"id: hills\n", "id: " + first + "\n"},
		"is a word of Agenity":   {"id: hills\n", "id: here\n"},
		"to begin with hills-":   {"id: hills-voice", "id: small"},
		"an installation brings": {"about: A made-up provider.\n", "about: A made-up provider.\nsettings: {hub: \"https://hub.example.com\"}\n"},
	} {
		text := strings.Replace(string(hills(hillsVoice, "")[FileName]), as[0], as[1], 1)
		if as[1] == "id: "+first+"\n" || as[1] == "id: here\n" {
			text = strings.Replace(text, "id: hills-voice, ", "", 1)
		}
		if _, err := s.Read(Files{FileName: []byte(text)}, nil, nil); err == nil || !strings.Contains(err.Error(), wrong) {
			t.Errorf("want %q, got %v", wrong, err)
		}
	}
	// A file beside Agenity and a variable of it, whose content would go to the provider.
	for wrong, more := range map[string]string{"key_file is for": "key_file: /var/lib/secret", "env is for": "env: HILLS_KEY"} {
		files := hills("{kind: models, id: hills-models, address: \"https://models.example.com/v1\", form: openai-chat, models: [{id: large}], "+more+"}", hillsKey)
		if _, err := s.Read(files, nil, nil); err == nil || !strings.Contains(err.Error(), wrong) {
			t.Errorf("want %q, got %v", wrong, err)
		}
	}
	for field, more := range map[string]string{"key_file": "", "client_id_file": "", "client_secret_file": ", client_id: made-up"} {
		files := hills("{kind: code, id: hills-code, address: \"https://git.example.com\", form: gitea, "+field+": /var/lib/secret"+more+"}", "")
		if _, err := s.Read(files, nil, nil); err == nil || !strings.Contains(err.Error(), field+" is for") {
			t.Errorf("%s: %v", field, err)
		}
	}
	for _, p := range []string{"../out", "/etc/x", "a/../../b", "a\\b"} {
		files := hills(hillsVoice, "")
		files[p] = []byte("x")
		if _, err := s.Read(files, nil, nil); err == nil || !strings.Contains(err.Error(), "no path in a folder") {
			t.Errorf("%s: %v", p, err)
		}
	}
}

// Who works with a service goes on with that one. So nobody can add another under its id, or one that looks like it, also
// while it is switched off.
func TestAConnectorThatIsTakenForAnother(t *testing.T) {
	alone(t)
	const file = "version: agenity.org/v1\nkind: connector\nid: %s\nname: %q\nabout: A made-up provider.\ngives: [{kind: events, name: %q, address: \"https://a.example.com\"}]\n"
	s, _ := added(t, hills(hillsVoice+"\n  - {kind: place, id: hills-all, name: All of Hills, address: \"https://p.example.com\"}", ""), nil)
	if err := s.Switch("hills", Place, "hills-all", false); err != nil {
		t.Fatal(err)
	}
	refused := func(id, name, service, why string) {
		t.Helper()
		if _, err := s.Read(Files{FileName: fmt.Appendf(nil, file, id, name, service)}, nil, nil); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s %q %q: %v", id, name, service, err)
		}
	}
	for _, id := range []string{"hills-voice", "hills-all", register.Current().Programs[0].ID} {
		refused(id, "Lake", "Lake", "the id "+id+" is that of something else")
	}
	for _, it := range s.All() { // each service that comes with Agenity
		for _, g := range it.Gives {
			if it.Origin == BuiltIn && g.ID != it.ID {
				refused(g.ID, "Lake", "Lake", map[bool]string{false: "is that of something else", true: "is a word of Agenity"}[g.ID == register.OnDevice])
			}
			if it.Origin == BuiltIn {
				refused("lake", "Lake", g.Name, "is that of something else")
			}
		}
	}
	for name, why := range map[string]string{"Hills": "something else", "h i l l s": "something else", "HILLS!": "something else", "Hil\u2002ls": "nobody sees", "H\u0456lls": "two alphabets"} {
		refused("lake", name, "Lake", why)
		refused("lake", "Lake", name, why)
	}
	// Its own next version keeps all of it, and a name in another alphabet is a name.
	if _, err := s.Read(hills(hillsVoice, ""), nil, nil); err != nil {
		t.Errorf("the next version: %v", err)
	}
	if _, err := s.Read(Files{FileName: fmt.Appendf(nil, file, "lake", "Озеро", "Озеро")}, nil, nil); err != nil {
		t.Error(err)
	}
}

// What the installation brings later goes before what a person has added, whatever their names are.
func TestTheServiceOfTheInstallationGoesFirst(t *testing.T) {
	alone(t)
	s, _ := added(t, Files{FileName: []byte(strings.Replace(string(hills(hillsVoice, "")[FileName]), "name: Hills\n", "name: A hill\n", 1))}, nil)
	theirs := "version: agenity.org/v1\nkind: connector\nid: hills-voice\nname: The voice of the house\nabout: Made up.\ngives: [{kind: voice, address: \"https://house.example.com/v1\", speaks: {model: mouth, voices: [anna]}}]\n"
	if err := os.WriteFile(filepath.Join(os.Getenv("CHEPHERD_CONNECTORS_DIR"), "house.yaml"), []byte(theirs), 0o600); err != nil {
		t.Fatal(err)
	}
	s.changed()
	all, _ := s.Entries()
	i := slices.IndexFunc(all.Voices, func(v register.Voice) bool { return v.ID == "hills-voice" })
	if i < 0 || all.Voices[i].At[0].Place != "hills-voice" {
		t.Errorf("the first one is %+v", all.Voices)
	}
}

// An address that a person fills in counts as soon as it is there, and not before.
func TestAnAddressThatAPersonFillsIn(t *testing.T) {
	alone(t)
	asks := "asks: [{id: account, name: Hills account, fields: [{id: address, name: Address}, {id: key, name: Key, secret: true}]}]\n"
	s, _ := added(t, hills("{kind: voice, id: hills-voice, address: \"{address}\", speaks: {model: mouth, voices: [anna]}}", asks), nil)
	if slices.Contains(voicesOf(s), "hills-voice") {
		t.Error("the voice is there without an address")
	}
	if err := s.Fill("hills", map[string]string{"address": "somewhere"}); err == nil {
		t.Error("that is no address")
	}
	if err := s.Fill("hills", map[string]string{"key": "s3cret"}); err == nil {
		t.Error("a secret was kept where it does not belong")
	}
	if err := s.Fill("hills", map[string]string{"address": " https://voice.example.com/v1 "}); err != nil || !slices.Contains(voicesOf(s), "hills-voice") {
		t.Errorf("the voice is not there: %v", err)
	}
}

// What an installation brings is there from the start, and it says what is connected.
func TestWhatTheInstallationBrings(t *testing.T) {
	alone(t)
	dir := os.Getenv("CHEPHERD_CONNECTORS_DIR")
	for name, text := range map[string]string{
		"hills.yaml":     strings.Replace(string(hills(hillsVoice, "")[FileName]), "gives:", "settings: {hub: \"https://hub.example.com\"}\ngives:", 1),
		"connected.yaml": "version: agenity.org/v1\nkind: connected\nconnectors: [hills]\n",
		"wrong.yaml":     "version: agenity.org/v1\nkind: connector\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := &Shelf{}
	it, ok := s.Get("hills")
	if !ok || it.Origin != Brought || !it.Ready || s.Settings().Hub != "https://hub.example.com" {
		t.Errorf("%v %v %v %+v", ok, it.Origin, it.Ready, s.Settings())
	}
	if len(s.Problems()) != 1 || !strings.Contains(s.Problems()[0], "wrong.yaml") {
		t.Errorf("one file is wrong, and only that is left out: %v", s.Problems())
	}
	if err := s.Remove("hills"); err == nil {
		t.Error("a person took away what the installation brings")
	}
}

// The program of a maker talks with the hosts that its file names. The installation can bring such a maker, in the place of one
// that is there or as another one, and the page names them. A person cannot.
func TestTheHostsOfAMaker(t *testing.T) {
	alone(t)
	own, _ := (&Shelf{}).Entries()
	signs := own.Providers[slices.IndexFunc(own.Providers, func(p register.Provider) bool { return len(p.Hosts) > 0 })]
	const maker = "version: agenity.org/v1\nkind: connector\nid: %s\nname: %[1]s maker\nabout: It makes models.\ngives:\n  - {kind: models, form: program, account: %s, %smodels: [{id: peak-1}]}\nasks: [{id: %[2]s, name: Its account, with: program}]\n"
	const hosts = "hosts: [api.peak.example, login.peak.example], "
	dir := os.Getenv("CHEPHERD_CONNECTORS_DIR")
	for name, text := range map[string]string{
		"peak.yaml":    fmt.Sprintf(maker, "peak", "peak-login", hosts),
		"another.yaml": fmt.Sprintf(maker, signs.ID, signs.Account, ""),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := &Shelf{}
	if len(s.Problems()) > 0 {
		t.Fatal(s.Problems())
	}
	if it, _ := s.Get("peak"); !slices.Equal(it.Calls(), []string{"api.peak.example", "login.peak.example"}) {
		t.Errorf("the page says that it talks with %q", it.Calls())
	}
	all, _ := s.Entries()
	hostsOf := map[string][][]string{}
	for _, p := range all.Providers {
		hostsOf[p.ID] = append(hostsOf[p.ID], p.Hosts)
	}
	// The register puts the second of a name in the place of the first, and keeps the hosts that it says nothing of.
	if got := fmt.Sprint(hostsOf["peak"], hostsOf[signs.ID]); got != fmt.Sprint([][]string{{"api.peak.example", "login.peak.example"}}, [][]string{signs.Hosts, nil}) {
		t.Errorf("the register gets %s", got)
	}
	if _, err := s.Read(Files{FileName: []byte(fmt.Sprintf(maker, "hill", "hill-login", hosts))}, nil, nil); err == nil || !strings.Contains(err.Error(), "gives.models.hosts is for the connectors that an installation brings") {
		t.Errorf("a person names hosts for a program: %v", err)
	}
}

// Who wants to know hears of a change after it counts.
func TestWhoHearsOfAChange(t *testing.T) {
	alone(t)
	s, _ := added(t, hills(hillsVoice, ""), nil)
	var heard []bool
	s.Tells(func() { heard = append(heard, slices.Contains(voicesOf(s), "hills-voice")) })
	for _, on := range []bool{false, true} {
		if err := s.Switch("hills", Voice, "hills-voice", on); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(heard, []bool{false, true}) {
		t.Errorf("%v", heard)
	}
}

// An account goes to what a person has named only when it was given for that. What comes with Agenity or with its
// installation needs no such yes, so what was connected before goes on.
func TestWhereAnAccountGoes(t *testing.T) {
	const theirs = `
version: agenity.org/v1
kind: connector
id: hill
name: Hill
about: Made up.
gives:
  - {kind: voice, address: "https://voice.hill.example/v1", listens: {model: ear}}
  - {kind: events, address: "{address}"}
asks: [{id: account, name: Hill account, fields: [{id: address, name: Address}, {id: key, name: Key, secret: true}]}]
`
	dir := t.TempDir()
	t.Setenv("CHEPHERD_CONNECTORS_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "hill.yaml"), []byte(theirs), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	goes := func(want ...string) {
		t.Helper()
		if is := s.GoesTo("hill.account"); !slices.Equal(is, want) {
			t.Errorf("it goes to %v, want %v", is, want)
		}
	}
	goes()
	if err := s.Fill("hill", map[string]string{"address": "https://hears.hill.example/x"}); err != nil {
		t.Fatal(err)
	}
	goes("hears.hill.example")
	if is := s.GoesBeyond("hill.account", []string{"hears.hill.example", "else.example"}); len(is) > 0 {
		t.Errorf("and beyond that to %v", is)
	}
}

// The address of an adapter is for Agenity alone: whoever names it would work with the account of that one.
func TestAnAddressThatIsNone(t *testing.T) {
	alone(t)
	s, _ := added(t, hills(hillsVoice, ""), nil)
	const voice = `{kind: voice, address: "%s", speaks: {model: mouth, voices: [anna]}}`
	for at, want := range map[string]string{
		"http://valleys.adapter.invalid/voice/valleys":   "Agenity alone calls it",
		"http://Valleys.Adapter.Invalid.:80/voice/hills": "Agenity alone calls it",
		"https://аpi.example.com/v1":                     "plain letters", // the first one is Cyrillic
		"https://a:b@api.example.com/v1":                 "no address",
		"file:///etc/made-up":                            "no address",
	} {
		for what, files := range map[string]Files{
			"of a voice":  hills(strings.ReplaceAll(voice, "%s", at), ""),
			"of models":   hills(`{kind: models, form: openai-chat, address: "https://api.example.com/v1", offers: {openai-audio: "`+at+`"}, speech: {listen: ear}, models: [{id: l}]}`, hillsKey),
			"of a page":   hills(hillsVoice, "page: \""+at+"\"\n"),
			"of a link":   hills(hillsVoice, "faults: [{status: 401, says: No., link: \""+at+"\"}]\n"),
			"of a device": hills(hillsVoice, "asks: [{id: account, name: A, with: browser, address: \""+at+"\"}]\n"),
		} {
			if _, err := s.Read(files, nil, nil); err == nil || what != "of models" && !strings.Contains(err.Error(), want) {
				t.Errorf("%s %s: %v", at, what, err)
			}
		}
		typed := hills(strings.ReplaceAll(voice, "%s", "{server}"), "asks: [{id: account, name: A, fields: [{id: server, name: Server}]}]\n")
		if _, err := s.Read(typed, map[string]string{"server": at}, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s typed: %v", at, err)
		}
	}
}

// A file that is very long, deep or growing ends at once.
func TestAFileThatIsTooMuch(t *testing.T) {
	long := string(hills(hillsVoice, "")[FileName]) + "asks:\n"
	for i := 0; len(long) <= mostFile; i++ {
		long += fmt.Sprintf("  - {id: a%d, name: A, fields: [{id: k%[1]d, name: K, secret: true}]}\n", i)
	}
	grows := "version: agenity.org/v1\nkind: connector\nid: hills\nname: Hills\nabout: &b0 [x,x,x,x,x,x,x,x,x]\n"
	for i := range 9 {
		grows += fmt.Sprintf("b%d: &b%[1]d [%s]\n", i+1, strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*b%d,", i), 9), ","))
	}
	for what, file := range map[string]string{"long": long, "growing": grows, "deep": "gives: " + strings.Repeat("[", mostFile-10)} {
		if _, err := Parse([]byte(file)); err == nil {
			t.Errorf("%s: it is right", what)
		} else if what == "long" && err.Error() != "the file is longer than 256 KB" {
			t.Error(err)
		}
	}
}

// A file of the computer does not come in by a link in the folder that is kept.
func TestALinkInTheKeptFolder(t *testing.T) {
	alone(t)
	_, dir := added(t, hills(hillsVoice, ""), nil)
	out := filepath.Join(t.TempDir(), "other")
	if err := errors.Join(os.WriteFile(out, []byte("x"), 0o600), os.Symlink(out, filepath.Join(dir, "folders", "hills", "sign.svg"))); err != nil {
		t.Fatal(err)
	}
	s := &Shelf{}
	if err := s.Open(dir); err != nil {
		t.Fatal(err)
	}
	if _, is := s.Get("hills"); is {
		t.Error("it is there")
	}
}

// A name in a file leads where its owner wants, so it is never in the network here. What a person typed can be.
func TestWhichHostsAreAbroad(t *testing.T) {
	alone(t)
	files := hills(hillsPlace, "adapter: run\nreaches: [api.example.com, \"api.example.com:8443\", 10.1.2.3, \"10.1.2.3:8443\", \"{server}\", nas.example]\nasks: [{id: account, name: A, fields: [{id: server, name: Server}, {id: other, name: Other}, {id: key, name: Key, secret: true}]}]\n")
	files["run"] = []byte("#!/bin/bash\n")
	s, _ := added(t, hills(hillsVoice, ""), nil)
	it, err := s.Read(files, map[string]string{"server": "https://at-home.example:9443/x", "other": "https://nas.example"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := it.Abroad(); !slices.Equal(got, []string{"api.example.com", "api.example.com:8443"}) {
		t.Errorf("%q", got)
	}
	if it.Origin = Brought; it.Abroad() != nil {
		t.Error("an installation says itself what is where")
	}
}
