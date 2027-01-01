package own

import (
	"slices"
	"strings"
	"testing"
)

// The marks in the tickets and commits of others are made of this rule, so this table does not change after the first release (docs/adr/0056, 14).
func TestWhatMakesTwoTextsOneThing(t *testing.T) {
	for _, two := range [][2]string{
		{"Port the parser to C", "Port the parser to C++"},
		{"Port the parser to C", "Port the parser to C#"},
		{"Port the parser to C++", "Port the parser to C#"},
		{"The offset is 5", "The offset is -5"},
		{"Try again when the tries are < 3", "Try again when the tries are > 3"},
		{"At most <= 3", "At most < 3"},
		{"Use == for prices", "Use != for prices"},
		{"Use == for prices", "Use = for prices"},
		{"The export has a header ✅", "The export has a header ❌"},
		{"Ship it to 🇩🇪", "Ship it to 🇹🇷"},
		{"The page shows 👍", "The page shows 👍🏿"},
		{"a -> b", "a <- b"},
		{"The price is 5 €", "The price is 5 $"},
		{"Add 10 %", "Add 10"},
		{"The limit is 1.5", "The limit is 15"},
		{"The limit is 1.5", "The limit is 1,5"},
		{"Copy *.go", "Copy .go"},
		{"Copy src/** to out", "Copy src/* to out"},
		{"Lint `**/*.go`", "Lint `*/*.go`"},
		{"2 * 3", "2 3"},
		{"2 ** 3", "2 * 3"},
		{"Call init", "Call __init__"},
		{"The field is _id", "The field is id"},
		{"cd ..", "cd ."},
		{"Look into ~/notes", "Look into /notes"},
		{"Look into /notes", "Look into notes"},
		{"Range [0, 1]", "Range (0, 1)"},
		{"Is it done?", "It is done"},
		{"Is it slow?", "Is it slow"},
		{"The id is '5'", "The id is 5"},
		{"5' wide", `5" wide`},
		{"Delete it: not now", "Delete it not now"},
		{"ş", "s"},
		{"Zeige die Maße", "Zeige die Masse"},
		{"~~Print the bill~~", "Print the bill"},
		{"1. Fill the table 2. Show both", "1. Fill the table 3. Show both"},
	} {
		if slices.Equal(Spelled(two[0]), Spelled(two[1])) {
			t.Errorf("%q and %q are one", two[0], two[1])
		}
	}
	for _, one := range [][2]string{
		{"Prices are kept in cents", "prices are kept in cents."},
		{"Prices are kept in cents", "  Prices  are kept\tin\u00a0cents !"},
		{"Prices are kept in cents", "**Prices** are kept in *cents*"},
		{"Prices are kept in cents", "**Prices are kept in `cents`.**"},
		{"Prices are kept in cents", "***Prices are kept*** in cents…"},
		{"Prices are kept in cents", "Pri\u200bces are kept in cents\ufeff"},
		{"The button “Save” is grey", `The button "Save" is grey`},
		{"The button „Save“ is grey", "The button «Save» is grey"},
		{"It’s slow", "It's slow"},
		{"Prices — in cents", "Prices - in cents"},
		{"Pages 5–10", "Pages 5-10"},
		{"It is −5 outside", "It is -5 outside"},
		{"Wait ... then go", "Wait … then go"},
		{"The page shows ❤️", "The page shows ❤"},
		{"Zo\u00eb", "Zoe\u0308"},
		{"Tax: 1. [ ] Fill the table 2. [x] Show both", "Tax: 1. [x] Fill the table 2. Show both"},
		{"Port it to C++", "Port it to C++."},
		{"Port it to C#", "port it to `C#`"},
	} {
		if a, b := Spelled(one[0]), Spelled(one[1]); !slices.Equal(a, b) {
			t.Errorf("%q and %q are two: %q, %q", one[0], one[1], a, b)
		}
	}
	for _, text := range []string{"", "...", "!!", "✅"} {
		if got := strings.Join(Spelled(text), " "); got != text {
			t.Errorf("of %q stays %q", text, got)
		}
	}
}

func TestTheSignsOfAText(t *testing.T) {
	for text, want := range map[string]string{
		"Port the parser to C++, then to C#.":                  "c# c++",
		"The offset is -5, at 10 % (or 10%)":                   "% -5 10%",
		"A well-known file: docs/a.md - for ada@example.org!":  "",
		"Rock & roll, \"quoted\" (and in brackets), v1.2.3-rc": "",
		"a → b ✅": "→ ✅",
	} {
		if got := strings.Join(Signs(text), " "); got != want {
			t.Errorf("of %q the signs are %q", text, got)
		}
	}
}

// What an agent notes about a person is one sentence however often it is said, and another one with another sign.
func TestTwoRulesThatDifferInASign(t *testing.T) {
	if !sameWords("Write it in Go, please.", "write it in go please") || sameWords("Write it in C", "Write it in C++") {
		t.Error("the same sentence is two, or two are one")
	}
}
