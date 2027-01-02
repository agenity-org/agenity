package kits

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const junit = `<?xml version="1.0" encoding="ISO-8859-1"?>
<testsuites><testsuite name="a" tests="4">
  <testcase classname="Money" name="adds"/>
  <testcase classname="Money" name="takes away" file="test/money.ex" line="7"><failure message="&#10;3 is not 4">more</failure></testcase>
  <testsuite name="b"><testcase name="waits"><skipped/></testcase>
  <testcase name="falls"><error>
    it fell
    here</error></testcase></testsuite>
</testsuite></testsuites>`

const sarif = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"Credo"}},"results":[
  {"level":"note","message":{"text":"a long name"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"lib/a.ex"},"region":{"startLine":3}}}]},
  {"level":"error","message":{"text":"this never ends\nmore"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"lib/b.ex"}}}]},
  {"level":"error","message":{"text":"somebody said that it is fine"},"suppressions":[{"kind":"inSource"}]},
  {"kind":"pass","message":{"text":"it is good"}}]},
  {"tool":{"driver":{"name":"Dialyxir"}}}]}`

// A program of a language that nobody knew says in one of the open forms how a check went.
func TestTheOpenFormsOfAReport(t *testing.T) {
	for name, one := range map[string]struct {
		read func(string, []byte) (Went, error)
		text string
		want Went
		err  string
	}{
		"junit":              {JUnit, junit, Went{Tests: &Ran{Run: 3, Red: 2, Skipped: 1, Tools: []string{"exunit"}}, First: "test/money.ex:7: Money takes away: 3 is not 4"}, ""},
		"junit without one":  {JUnit, `<testsuite name="none"/>`, Went{Tests: &Ran{Tools: []string{"exunit"}}}, ""},
		"junit, another XML": {JUnit, `<html/>`, Went{}, "no testsuite"},
		"junit, cut off":     {JUnit, `<testsuite><testcase name="a">`, Went{}, "unexpected EOF"},
		"sarif":              {SARIF, sarif, Went{Found: map[string]int{"credo": 2, "dialyxir": 0}, First: "lib/b.ex: this never ends"}, ""},
		"sarif, another":     {SARIF, `{"results":[]}`, Went{}, "no runs"},
		"tap": {TAP, "TAP version 14\n1..5\nok 1 - adds\n    not ok 1 - a part of the next\nnot ok 2 - takes away # see 7\n  ---\n  message: no\n  ...\nok 3 # SKIP nobody is there\nnot ok 4 - later # TODO\nok - without a number\n",
			Went{Tests: &Ran{Run: 3, Red: 1, Skipped: 2, Tools: []string{"exunit"}}, First: "takes away"}, ""},
		"tap that stops":        {TAP, "1..9\nok 1\nBail out! No database\nok 2\n", Went{Tests: &Ran{Run: 2, Red: 1, Tools: []string{"exunit"}}, First: "it stopped: No database"}, ""},
		"tap among other lines": {TAP, "okay, we begin\nnot okay\nok 1 a\n", Went{Tests: &Ran{Run: 1, Tools: []string{"exunit"}}}, ""},
		"no tap":                {TAP, "okay, all is well\n", Went{}, "no test is in it"},
	} {
		got, err := one.read("exunit", []byte(one.text))
		if one.err != "" {
			if err == nil || !strings.Contains(err.Error(), one.err) {
				t.Errorf("%s: %v, want %q", name, err, one.err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, one.want) {
			t.Errorf("%s: %+v (tests %+v), %v", name, got, got.Tests, err)
		}
	}
}

// What a service has read is counted only when it can be.
func TestTheAnswerOfAReader(t *testing.T) {
	type tests = struct {
		Run     int `json:"run"`
		Red     int `json:"red"`
		Skipped int `json:"skipped"`
	}
	for name, one := range map[string]struct {
		is  Answer
		err string
	}{
		"nothing":            {Answer{}, "no tests and of no linter"},
		"more red than run":  {Answer{Tests: &tests{Run: 1, Red: 2}}, "cannot be"},
		"less than none":     {Answer{Found: map[string]int{"credo": -1}}, "cannot be"},
		"a name of its own":  {Answer{Found: map[string]int{"<b>": 1}}, "cannot be"},
		"no test, and right": {Answer{Tests: &tests{}}, ""},
	} {
		if _, err := one.is.Went("exunit"); (err == nil) != (one.err == "") || err != nil && !strings.Contains(err.Error(), one.err) {
			t.Errorf("%s: %v, want %q", name, err, one.err)
		}
	}
	went, err := Answer{Tests: &tests{5, 1, 2}, Found: map[string]int{"credo": 0}, First: "\n  a\nb"}.Went("exunit")
	if want := (Went{Tests: &Ran{5, 1, 2, []string{"exunit"}}, Found: map[string]int{"credo": 0}, First: "a"}); err != nil || !reflect.DeepEqual(went, want) {
		t.Errorf("%+v, %v", went, err)
	}
}

const elixir = `
part: elixir
says: Elixir
projects: [mix.exs]
endings: [.ex, .exs]
tests: ["*_test.exs", "test/**/support/*.ex"]
decides: [.credo.exs, "config/*.exs"]
tools: [{name: elixir, version: "1.19", named: [.tool-versions]}]
locks: [mix.lock]
hosts: [repo.hex.pm]
keeps: {HEX_HOME: hex, MIX_HOME: mix}
commands:
  setup: {run: [mix deps.get]}
  check: {run: [mix credo, "mix test --formatter JUnitFormatter"], needs: setup}
reports: [{file: _build/junit.xml, form: junit, tool: exunit}, {form: tap}, {file: cover/lcov.info, form: lcov}]
`

func own(t *testing.T, text string) Own {
	t.Helper()
	var o Own
	if err := yaml.Unmarshal([]byte(text), &o); err != nil {
		t.Fatal(err)
	}
	return o
}

// A language is a file with commands: Agenity knows its projects, tests, tools, hosts, caches and reports from that.
func TestALanguageOfAFile(t *testing.T) {
	o := own(t, elixir)
	if err := o.Check(); err != nil {
		t.Fatal(err)
	}
	k := o.Kit(nil)
	s := Of(k)
	for name, want := range map[string][2]bool{ // a test, decides what the check says
		"test/money_test.exs": {true, false}, "money_test.exs": {true, false}, "test/support/a.ex": {true, false}, "test/a/b/support/c.ex": {true, false}, "lib/money.ex": {},
		".credo.exs": {false, true}, "apps/one/.credo.exs": {false, true}, "config/test.exs": {false, true}, "apps/one/config/test.exs": {}, "config/a/test.exs": {},
	} {
		decides := false
		for _, one := range s.Decides() {
			decides = decides || one.Files != nil && one.Files.MatchString(name)
		}
		if is := [2]bool{k.More.MatchString(name), decides}; is != want {
			t.Errorf("%s: %v, want %v", name, is, want)
		}
	}
	if got := k.Keeps("/kept"); !reflect.DeepEqual(got, []string{"HEX_HOME=/kept/elixir-hex", "MIX_HOME=/kept/elixir-mix"}) {
		t.Errorf("it keeps %q", got)
	}
	if got := k.Commands(nil)["check"]; got.Needs != "setup" || len(got.Run) != 2 {
		t.Errorf("its check is %+v", got)
	}
	if !s.IsLock("mix.lock") || !s.Counts(".ex") || s.Counts(".py") {
		t.Error("its files are not known")
	}
	if len(k.Results) != 2 || len(k.Reports) != 1 || k.Reports[0].Name != "cover/lcov.info" {
		t.Errorf("its reports are %+v and %+v", k.Results, k.Reports)
	}
	if went, err := k.Results[0].Read(context.Background(), []byte(junit)); err != nil || went.Tests.Tools[0] != "exunit" {
		t.Errorf("%+v, %v", went, err)
	}
}

// A file that cannot be is refused with a sentence that says what is wanted.
func TestWhatALanguageCannotSay(t *testing.T) {
	for change, want := range map[[2]string]string{
		{"projects: [mix.exs]", "projects: []"}:                "projects: none is there",
		{"projects: [mix.exs]", "projects: [a/mix.exs]"}:       "want the name of a file",
		{"endings: [.ex, .exs]", "endings: [ex]"}:              "want one such as .ex",
		{"[.credo.exs, \"config/*.exs\"]", "[../x]"}:           "decides:",
		{"HEX_HOME: hex", "PATH: hex"}:                         "want a variable of its programs",
		{"HEX_HOME: hex", "HTTPS_PROXY: hex"}:                  "want a variable of its programs",
		{"HEX_HOME: hex", "HEX_HOME: ../hex"}:                  "want a variable of its programs",
		{"commands:\n", "commands:\n  deploy: {run: [lay]}\n"}: "want one of setup, check:fast, check, walk, build",
		{"needs: setup", "needs: walk"}:                        "is none of its other commands",
		{"[mix deps.get]", "[\" \"]"}:                          "a line of it is empty",
		{"[mix deps.get]", "[\"mix\\ndeps.get\"]"}:             "has a sign in it that nobody sees",
		{"[mix deps.get]", "[]"}:                               "run has 0 lines",
		{"form: junit", "form: html"}:                          "want one of junit, sarif, tap, lcov, cobertura, own",
		{"{form: tap}", "{form: sarif}"}:                       "file is missing",
		{"file: _build/junit.xml", "file: ../junit.xml"}:       "want its place in the folder of the project",
		{"file: _build/junit.xml", "file: \"*/junit.xml\""}:    "want its place in the folder of the project",
		{"name: elixir", "name: \"elixir; rm\""}:               "want a name such as elixir",
	} {
		text := strings.Replace(elixir, change[0], change[1], 1)
		if text == elixir {
			t.Fatalf("there is no %q", change[0])
		}
		if err := own(t, text).Check(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", change, err, want)
		}
	}
}

// The program in the place of an agent hears from Agenity how its project is built.
func TestASetOverTheWire(t *testing.T) {
	o := own(t, elixir)
	said := Of(o.Kit(nil)).Wire()
	if len(said) != 1 || said[0].Own == nil || said[0].Built != "" {
		t.Fatalf("%+v", said)
	}
	heard := OfWire(append(said, Wire{Built: "no-such"}))
	if k := heard.For("elixir"); k == nil || k.Commands(nil)["check"].Run[0] != "mix credo" || heard.Starts != nil {
		t.Errorf("%+v", heard)
	}
}
