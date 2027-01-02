package connectors

import (
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/register"
)

// fieldsIn are the names of all fields that a file can have, as told has them.
func fieldsIn(field string, t reflect.Type) (all []string) {
	switch {
	case t == pattern:
		return []string{field}
	case t.Kind() == reflect.Pointer, t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Struct:
		return fieldsIn(field, t.Elem())
	case t.Kind() != reflect.Struct || t.NumField() == 0 && field != "":
		return []string{field}
	}
	for name, i := range fieldsOf(t) {
		at := field
		if name != "" {
			at = strings.TrimPrefix(field+"."+name, ".")
		}
		all = append(all, fieldsIn(at, t.Field(i).Type)...)
	}
	return all
}

// Who adds a field to the file of a connector says here what a person reads about it.
func TestEachFieldOfAFileIsTold(t *testing.T) {
	all := fieldsIn("", reflect.TypeFor[Connector]())
	for _, field := range all {
		if _, is := told[field]; !is {
			t.Errorf("%s: say in told.go what a person reads about it", field)
		}
	}
	for field := range told {
		if !slices.Contains(all, field) {
			t.Errorf("%s is no field any more", field)
		}
	}
}

// What the connectors of an installation say about its variables and files is nothing for those of a person, by the same list.
func TestAPersonSaysNothingForTheInstallation(t *testing.T) {
	c := &Connector{Gives: []Gift{{what: what{Kind: Models}, Models: &register.Provider{Models: []register.Model{{}}}}, {what: what{Kind: Code}, Code: &register.Git{}, Facts: forge.Facts{Workflow: &forge.Workflow{}}}}}
	var fill func(field string, v reflect.Value)
	n := 0
	fill = func(field string, v reflect.Value) {
		if v.Kind() == reflect.Pointer && !v.IsNil() {
			v = v.Elem()
		}
		switch {
		case v.Kind() == reflect.Slice && v.Type().Elem().Kind() == reflect.Struct:
			for i := range v.Len() {
				fill(field, v.Index(i))
			}
		case v.Kind() == reflect.Struct:
			for name, i := range fieldsOf(v.Type()) {
				at := field
				if name != "" {
					at = strings.TrimPrefix(field+"."+name, ".")
				}
				fill(at, v.Field(i))
			}
		case told[field].brought:
			n++
			was := reflect.New(v.Type()).Elem()
			was.Set(v)
			switch v.Kind() {
			case reflect.String:
				v.SetString("x")
			case reflect.Bool:
				v.SetBool(true)
			case reflect.Int:
				v.SetInt(1)
			case reflect.Slice:
				v.Set(reflect.MakeSlice(v.Type(), 1, 1))
			case reflect.Map:
				v.Set(reflect.MakeMap(v.Type()))
			case reflect.Pointer:
				v.Set(reflect.ValueOf(regexp.MustCompile("x")))
			default:
				t.Fatalf("%s: %s", field, v.Kind())
			}
			if _, _, err := (Item{Connector: *c, Kept: Kept{}, Origin: Own}).tells(); err == nil || !strings.HasPrefix(err.Error(), field+" is for the connectors that an installation brings") {
				t.Errorf("%s: %v", field, err)
			}
			if _, _, err := (Item{Connector: *c, Origin: Brought}).tells(); err != nil {
				t.Errorf("%s of an installation: %v", field, err)
			}
			v.Set(was)
		}
	}
	fill("", reflect.ValueOf(c))
	if n != 34 {
		t.Errorf("%d fields", n)
	}
}

// What nobody has written down makes a file refused, and not silent.
func TestAFieldWithoutWords(t *testing.T) {
	alone(t)
	s, _ := added(t, hills(hillsVoice, ""), nil)
	was := maps.Clone(told)
	t.Cleanup(func() { told = was })
	told = maps.Clone(told)
	delete(told, "gives.voice.speaks.voices")
	if _, err := s.Read(hills(hillsVoice, ""), nil, nil); err == nil || !strings.Contains(err.Error(), "gives.voice.speaks.voices: Agenity has no words") {
		t.Errorf("%v", err)
	}
}

// everything is a file of a person that says all that it can.
const everything = `version: agenity.org/v1
kind: connector
id: lake
name: Lake
about: Everything that one can give.
page: https://www.lake.example/about
picture: sign.svg
release: 1.0.0
adapter: run
reaches: [api.lake.example, forge.lake.example, "{server}"]
faults:
  - {status: 402, says: There is no credit left., link: "https://pay.lake.example/more"}
  - {code: busy, says: It is busy., again: true}
  - {words: come back tomorrow, means: limit, says: You have used your day.}
knows:
  names: {lake: "Lake "}
  fits: [{skill: tdd, program: opencode, models: [large], level: none, on: 2026-12-30, why: We counted it., counts: {none: {found: 1, of: 1, tried: 2}}}]
asks:
  - {id: account, name: Lake account, get_key: "https://keys.lake.example/new", fields: [{id: server, name: Server, hint: Yours, optional: true}, {id: key, name: Key, secret: true}]}
  - {id: browser, name: Lake sign-in, with: browser, address: "https://door.lake.example/device", scope: read write}
gives:
  - kind: models
    id: lake
    name: Lake
    form: openai-chat
    address: https://models.lake.example/v1
    about: Two of them.
    account: account
    offers: {anthropic-messages: "https://second.lake.example", openai-audio: "https://sound.lake.example/v1"}
    get_key: https://keys.lake.example/models
    login: lake login
    usd_per_day: 5
    speech: {listen: ear, speak: mouth, voices: [anna], languages: [en]}
    plan: {ask: "https://plan.lake.example/limits", form: counts, alone: true}
    models:
      - {id: large, name: Large, context: 1000, answer: 100, price: {in: 1, cached: 0.5, written: 1.5, out: 2, peak: {times: 2, utc: ["01:00-04:00"]}, long: {over: 10, in: 2, cached: 1, written: 3, out: 4}}, limits: {tokens_per_minute: 9, together: 2}, measured: {code: 0.9}, leads: true, speaks: true, tried: true, skills: 1}
  - kind: voice
    id: lake-voice
    name: Lake voice
    account: account
    needs: a quiet room.
    costs: one dollar an hour.
    suggest: true
    listens: {model: ear, voices: [anna], languages: [en]}
    speaks: {model: mouth, voices: [anna], languages: [en]}
    sound: mp3
    hears: What you say goes to Lake.
    try: true
    runs:
      at: lake-place
      listens: {image: "registry.lake.example/ear:1", args: [a], env: {B: c}, path: /v1, fetches_mib: 1, memory_mib: 1, cores: 1, card_memory_mib: 1, ready: /health}
      speaks: {image: "registry.lake.example/mouth:1", args: [a], env: {B: c}, path: /v1, fetches_mib: 1, memory_mib: 1, cores: 1, card_memory_mib: 1, ready: /health}
  - kind: voice
    id: lake-near
    name: Lake near
    listens: {model: ear}
    speaks: {model: mouth, voices: [anna]}
    beside: {chart: voice.lake.enabled, image: "registry.lake.example/near:1", args: [a], env: {B: c}, key_env: KEY, path: /v1, keeps: /models, fetches_mib: 1, memory_mib: 1, cores: 1, ready: /health, settings: {at: /near.ini, text: a}}
  - {kind: place, id: lake-place, name: Lake place, by: adapter, account: account, trust: own, for: [agents, programs], usd_per_hour: 0.35, internet: true, levels: [encrypted-memory], image: registry.lake.example/agent, get_key: "https://keys.lake.example/place"}
  - {kind: code, id: lake-code, name: Lake, form: gitea, address: "https://git.lake.example", client_id: made-up-client}
  - kind: code
    id: lake-forge
    name: Lake forge
    by: adapter
    address: "https://forge.lake.example"
    service:
      rights: to read and write
      no_tickets: The lake counts nothing.
      tokens: [LAKE_FORGE_TOKEN]
      nested: true
      pair: true
      named: true
      undated: true
      apart: true
      words: 100
      files: [.lake]
      links: {change: "/p/{number}", commit: "/c/{commit}", file: "/f/{commit}/{path}", newest: "/n/{path}", lines: "L{from}"}
      new_token: {page: /keys/new, help: Choose the lake there.}
      sign_in: {consent: /in, token: /token, scopes: everything of yours}
  - {kind: sign-in, id: lake-door, name: Lake door, address: "https://door.lake.example", client_id: made-up-door, scopes: [groups], with: {prompt: consent, access_type: offline}, world: true, people: {push: true, form: scim, address: "https://people.lake.example/scim", account: account, adds: true, id: lake_id, page: "https://admin.lake.example/users", hint: Send the lake_id too.}}
  - {kind: way, id: lake-way, name: Lake way, address: "stun:stun.lake.example:3478"}
  - {kind: keys, id: lake-keys, name: Lake keys, address: "https://keys.lake.example"}
  - {kind: meaning-model, id: lake-means, name: Lake meaning, form: openai-embeddings, address: "https://models.lake.example/v1", model: lake-small, account: account}
  - {kind: kit, id: lake-tongue, name: Lake tongue, form: json, address: "https://reads.lake.example", account: account, part: tongue, says: Tongue, projects: [tongue.toml], packages: [tongue.toml], endings: [.tng],
     tests: ["*_test.tng"], decides: [tongue.toml], tools: [{name: tongue, version: "2.1", named: [.tongue-version]}], locks: [tongue.sum], hosts: [packs.tongue.example], keeps: {TONGUE_HOME: packs},
     commands: {setup: {run: [tongue fetch]}, check: {run: [tongue lint, tongue test], needs: setup}}, reports: [{file: tongue.out, form: own, tool: tongue}]}
  - {kind: events, id: lake-ears, name: Lake ears, address: "https://ears.lake.example/hook", of: [step.over]}
  - kind: browser
    id: lake-browser
    name: Lake browser
    has: Lynx
    version: [{files: [lake.lock], words: 'lynx@(\d+)'}]
    from: ["https://files.lake.example/lynx/", "https://files.lake.example/older/", "{server}/lynx/"]
    sets: {LYNX_AT: "{folder}", LYNX_FETCHES: "no"}
    lacks: {browser: no lynx, libraries: no library, display: no display}
    others: {Marten: no marten}
    libraries: lynx libraries
  - {kind: release, id: lake-lift, name: Lake lift, program: {name: lift, version: 1.0.0, from: "https://get.lake.example/", packed: lift, files: {linux/amd64: {name: lift.tar.gz, sha256: ` + aSum + `}}},
     steps: [{title: Lift a version, key: An account., step: {name: lift, does: It lifts., program: {text: "set -euo pipefail; lake-lift"}}}]}
`

func lake(text string) Files {
	return Files{FileName: []byte(text), "sign.svg": []byte("<svg/>"), "run": []byte("#!/bin/bash\n")}
}

// Everything that a file says is read before the yes: here is all of it, for a file that says all.
func TestWhatAPersonReadsBeforeTheYes(t *testing.T) {
	alone(t)
	s, _ := added(t, hills(hillsVoice, ""), nil)
	it, err := s.Read(lake(everything), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	all, values, _ := it.tells()
	var text strings.Builder
	for _, one := range all {
		text.WriteString(map[bool]string{false: "  ", true: "* "}[one.seen] + one.text + "\n")
	}
	b, _ := os.ReadFile("testdata/told.txt")
	want, got := strings.Split(string(b), "\n"), strings.Split(text.String(), "\n")
	for i, one := range got {
		if i >= len(want) || want[i] != one {
			t.Errorf("line %d: %q", i+1, one)
		}
	}
	if len(want) > len(got) {
		t.Errorf("%d lines are missing", len(want)-len(got))
	}
	// The file above really has all of it.
	given := map[string]bool{}
	for _, of := range values {
		for at := range of {
			given[strings.ReplaceAll(numbers.ReplaceAllString(at, ""), "..", ".")] = true
		}
	}
	for field, r := range told {
		if of := fieldsOfInstallation[field] || bareKinds[field]; !of && !(r.says != nil && !r.rough) && !given[field] {
			t.Errorf("the file of this test does not say %s", field)
		}
	}
}

var numbers = regexp.MustCompile(`\.[0-9]+`)

// Kinds without a field of their own: that it is one of them is all that there is to say.
var bareKinds = map[string]bool{"gives.agents": true, "gives.tools": true, "gives.way": true, "gives.keys": true, "gives.meaning": true, "gives.relations": true}

// These only an installation can say, or a program that is not at a rented computer.
var fieldsOfInstallation = map[string]bool{
	"asks.fields.setting": true, "settings.hub": true, "settings.programs_file": true, "settings.hides": true, "gives.models.env": true, "gives.models.hosts": true, "gives.models.models.starts": true, "gives.models.programs": true, "gives.models.key_file": true,
	"gives.code.key_file": true, "gives.code.client_id_file": true, "gives.code.client_secret_file": true,
	"gives.voice.runs.listens.key_env": true, "gives.voice.runs.listens.keeps": true, "gives.voice.runs.listens.settings.at": true, "gives.voice.runs.listens.settings.text": true,
	"gives.voice.runs.speaks.key_env": true, "gives.voice.runs.speaks.keeps": true, "gives.voice.runs.speaks.settings.at": true, "gives.voice.runs.speaks.settings.text": true,
	"gives.voice.runs.listens.chart": true, "gives.voice.runs.speaks.chart": true, "gives.voice.beside.card_memory_mib": true,
	"gives.voice.page.from": true, "gives.voice.page.files.name": true, "gives.voice.page.files.sha256": true, "gives.voice.page.files.bytes": true, "gives.voice.page.files.languages": true,
	"gives.code.server":     true, // the form has it
	"gives.documents.sites": true, // its own code knows them
	"gives.service.hosts":   true, "gives.service.whole_host": true, "gives.service.scheme": true, "gives.service.headers": true, "gives.service.unchanged": true,
	"gives.service.public": true, "gives.service.looks": true, "gives.service.ssh": true, "gives.service.registry.address": true, "gives.service.registry.key": true,
	"gives.service.workflow.at": true, "gives.service.workflow.text": true, "gives.service.workflow.reads": true,
}

// Each change in a file is in the news of its version, whichever it is.
func TestEachChangeIsNews(t *testing.T) {
	alone(t)
	s, _ := added(t, lake(everything), nil)
	before, _ := s.Get("lake")
	for change, want := range map[[2]string][2]string{
		{"trust: own", "trust: stranger"}:                   {"Its computers belong to strangers.", "It says that its computers are yours. So projects that not everybody may read can run there."},
		{"[agents, programs]", "[programs]"}:                {"No agent runs on its computers, only programs such as that of a voice.", "Agents and programs can run on its computers, with the code and the accounts that they work with."},
		{", internet: true", ""}:                            {"", "What runs there reaches the whole internet."},
		{"registry.lake.example/agent", "other/agent"}:      {"Agents there start from the image other/agent.", "Agents there start from the image registry.lake.example/agent."},
		{"login: lake login", "login: lake in"}:             {"To sign in, it tells people to type this on their computer: lake in", "To sign in, it tells people to type this on their computer: lake login"},
		{"    suggest: true\n", ""}:                         {"", "Lake voice stands before other voices, where people choose one."},
		{"https://plan.lake.example", "https://a.b.c"}:      {"It talks with a.b.c.", "It talks with plan.lake.example."},
		{"api.lake.example, ", ""}:                          {"", "It talks with api.lake.example."},
		{"stun.lake.example:3478", "stun.lake.example:1"}:   {"It talks with stun.lake.example:1.", "It talks with stun.lake.example:3478."},
		{"scope: read write", "scope: everything"}:          {"The sign-in for Lake sign-in asks for these rights: everything.", "The sign-in for Lake sign-in asks for these rights: read write."},
		{"of: [step.over]", "of: []"}:                       {"It hears what happens in the projects that use it: everything.", "It hears what happens in the projects that use it: step.over."},
		{"{in: 1,", "{in: 3,"}:                              {"Changed for Lake: models.", ""},
		{"args: [a], env: {B: c}", "args: [b]"}:             {"Changed for Lake voice: runs.", ""},
		{"limits\", form: counts", "other\", form: counts"}: {"Changed for Lake: plan.", ""},
		{"level: none", "level: light"}:                     {"Changed for Lake: knows.", ""},
		{"There is no credit left.", "Pay."}:                {"Changed for Lake: faults.", ""},
		{"hint: Yours", "hint: Theirs"}:                     {"Changed for the account Lake account: fields.", ""},
		{"name: Lake\n", "name: The lake\n"}:                {"Changed for The lake: name.", ""},
		{"release: 1.0.0", "release: 1.0.1"}:                {"", ""},
		{"rights: to read and write", "rights: all"}:        {"The account for Lake forge needs these rights: all.", "The account for Lake forge needs these rights: to read and write."},
		{"words: 100", "words: 90"}:                         {"Changed for Lake forge: words.", ""},
	} {
		text := strings.Replace(everything, change[0], change[1], 1)
		if text == everything {
			t.Fatalf("the file has no %q", change[0])
		}
		it, err := s.Read(lake(text), nil, nil)
		if err != nil {
			t.Errorf("%q: %v", change, err)
			continue
		}
		news, gone := it.News(before)
		has := func(what string, all []string, want string) {
			if want == "" && change[0] != "name: Lake\n" && len(all) > 0 || want != "" && !slices.Contains(all, want) || len(all) > 1 && change[0] != "name: Lake\n" {
				t.Errorf("%q: %s %q, want %q", change, what, all, want)
			}
		}
		has("news", news, want[0])
		has("gone", gone, want[1])
	}
	// Another program, and a service and an account more or less.
	other := lake(everything)
	other["run"] = []byte("#!/bin/bash\necho\n")
	it, err := s.Read(other, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if news, gone := it.News(before); !slices.Equal(news, []string{"Its program has changed."}) || len(gone) > 0 {
		t.Errorf("another program: %q %q", news, gone)
	}
	less := strings.Replace(everything, "  - {id: browser, name: Lake sign-in, with: browser, address: \"https://door.lake.example/device\", scope: read write}\n", "", 1)
	less = less[:strings.Index(less, "  - {kind: events")]
	if it, err = s.Read(lake(less), nil, nil); err != nil {
		t.Fatal(err)
	}
	if news, gone := it.News(before); !slices.Equal(news, []string{"Lake forge works with the account Lake account.", "Lake door works with the account Lake account.", "Lake keys works with the account Lake account."}) || !slices.Equal(gone, []string{"It talks with ears.lake.example.", "It is there for events: Lake ears.", "It hears what happens in the projects that use it: step.over.",
		"It is there for the browser of tests: Lake browser.", "It gets the version of the browser that a project needs, and nothing else of the project.", "The tests of projects drive this browser of it, beside their code: Lynx.", "Agenity fetches the browser from files.lake.example, the address that you type under Server.", "The tests get these variables with it: LYNX_AT=(its folder), LYNX_FETCHES=no.", "Where the browser does not start, people read that they can type this on the computer of Agenity: lynx libraries",
		"It is there for release: Lake lift.",
		"A step that needs lift gets this program from get.lake.example, and it runs there with the keys of that step. You accept each such step by itself.", "It proposes a step: Lift a version.", "It asks for an account: Lake sign-in.", "The sign-in for Lake sign-in asks for these rights: read write.", "The accounts for Lake sign-in are removed."}) {
		t.Errorf("less: %q %q", news, gone)
	}
	_, ears, _ := strings.Cut(everything, "  - {kind: events")
	more := strings.Replace(everything, "  - {kind: events"+ears, "", 1) + "  - {kind: events" + ears + "  - {kind: tools, id: lake-tools, name: Lake tools, address: \"https://tools.lake.example\", account: account}\n"
	if it, err = s.Read(lake(more), nil, nil); err != nil {
		t.Fatal(err)
	}
	if news, gone := it.News(before); len(gone) > 0 || !slices.Equal(news, []string{"It talks with tools.lake.example.", "It is there for tools: Lake tools.", "Lake tools works with the account Lake account."}) {
		t.Errorf("more: %q %q", news, gone)
	}
}

// The files that come with Agenity say nothing for which there are no words.
func TestWhatComesWithAgenityIsTold(t *testing.T) {
	alone(t)
	for _, it := range (&Shelf{}).All() {
		all, _, err := it.tells()
		if err != nil {
			t.Errorf("%s: %v", it.ID, err)
		}
		for _, one := range all {
			if strings.Contains(one.text, "{") {
				t.Errorf("%s says to a person: %s", it.ID, one.text)
			}
		}
	}
}
