package texts

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/limits"
)

// A person can take back each text, so the shipped ones fit the place themselves, and say what stands at each of their marks.
func TestTheShippedTextsFit(t *testing.T) {
	for _, one := range Register {
		text, known := one.ID.Shipped(), map[string]bool{}
		for _, m := range one.Marks {
			known[m.Name] = true
			if m.Is == "" || !strings.Contains(text, "{"+m.Name+"}") {
				t.Errorf("%s: {%s} is explained and not there, or the other way round", one.ID, m.Name)
			}
			if _, is := limits.Of(limits.ID(m.Name)); is {
				t.Errorf("%s: {%s} is a limit too", one.ID, m.Name)
			}
		}
		for _, at := range marked.FindAllString(text, -1) {
			if _, is := limits.Of(limits.ID(strings.Trim(at, "{}"))); !is && !known[strings.Trim(at, "{}")] {
				t.Errorf("%s: nobody knows what stands at %s", one.ID, at)
			}
		}
		if why := one.Lacks(text); why != "" || one.Name == "" || one.Who == "" {
			t.Errorf("%s: %q, %q, %s", one.ID, one.Name, one.Who, why)
		}
		if (text == "") != (one.ID == Place || one.ID == Project) {
			t.Errorf("%s has %d letters", one.ID, utf8.RuneCountInString(text))
		}
	}
}

func TestWhatATextLacks(t *testing.T) {
	lead, _ := Of(Lead)
	place, _ := Of(Place)
	for text, want := range map[string]string{
		"Lead. > {goal}": "", "Lead.": "needs {goal} somewhere: what the person wants", "": "says nothing",
		"{goal}" + strings.Repeat("ü", 11_995): "has 12001 letters, and there is room for 12000",
	} {
		if got := lead.Lacks(text); (got == "") != (want == "") || !strings.Contains(got, want) {
			t.Errorf("%.20q: %q", text, got)
		}
	}
	if got := place.Lacks(""); got != "" {
		t.Errorf("nothing about the place: %q", got)
	}
}

func TestATextIsFilled(t *testing.T) {
	short := func(id limits.ID) string { return "<" + string(id) + ">" }
	const text = "Do {what}.\n\n{proven}\n\nAfter {red-checks} stop, {and} {not this}.\n- {merging}\n- {asking}\n- The end of {merging}"
	for name, one := range map[string]struct {
		is   map[string]string
		want string
	}{
		"all":     {map[string]string{"what": "it {red-checks}", "proven": "**P**", "merging": "M", "asking": "A"}, "Do it {red-checks}.\n\n**P**\n\nAfter <red-checks> stop, {and} {not this}.\n- M\n- A\n- The end of M"},
		"nothing": {map[string]string{"what": "it", "proven": "", "merging": "", "asking": ""}, "Do it.\n\nAfter <red-checks> stop, {and} {not this}.\n- The end of "},
		"unknown": {nil, strings.ReplaceAll(text, "{red-checks}", "<red-checks>")},
	} {
		if got := Fill(text, one.is, short); got != one.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, one.want)
		}
	}
	if got := Says(nil).Of("", Lead, map[string]string{"goal": "Fish", "merging": "M"}); !strings.Contains(got, "> Fish\n") || !strings.Contains(got, "After 3 red checks") || marked.MatchString(got) {
		t.Errorf("as shipped a lead reads\n%s", got)
	}
	if all := Limits(Lead.Shipped()); len(all) < 4 || all[0].ID != limits.NoPlan {
		t.Errorf("the limits in it are %v", all)
	}
}
