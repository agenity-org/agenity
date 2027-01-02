package register

import "testing"

// What a person reads for a model is made here once, with the words that the connector of its maker says. No page and no
// sentence of the daemon makes another one.
func TestNameOf(t *testing.T) {
	s := &Set{names: map[string]string{"cloud": "", "deep": "Deep ", "pal": "PAL-", "small": "Small "}}
	for id, name := range map[string]string{
		"cloud-peak-5-6":           "Peak 5.6",
		"cloud-peak-5-6[1m]":       "Peak 5.6",
		"source/cloud-peak-5-6":    "Peak 5.6",
		"cloud-peak-4-5-20251001":  "Peak 4.5",
		"small":                    "Small", // the program itself knows such a short one
		"pal":                      "PAL",
		"pal-5":                    "PAL-5",
		"pal-5.5-codex":            "PAL-5.5 Codex",
		"deep-v4-pro":              "Deep V4 Pro",
		"cloud":                    "cloud",
		"nobody-1":                 "nobody-1", // no maker says what it is called, so it is the only name there is
		"our-models/nobody2.5:32b": "our-models/nobody2.5:32b",
		"":                         "",
	} {
		if got := s.NameOf(id); got != name {
			t.Errorf("%q is called %q, not %q", id, got, name)
		}
	}
}
