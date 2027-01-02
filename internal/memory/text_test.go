package memory

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAddressesComeBackAsTheyWere(t *testing.T) {
	for _, a := range []Address{
		{Kind: File, Name: "docs/plan.md"},
		{Kind: File, Name: "docs/a b@c#d%20.md", Version: "a7b7d26b9c01", Place: "L3-L9"},
		{Kind: File, Name: "وثائق/خطة.md", Place: "L3"},
		{Kind: Commit, Name: "a7b7d26b9c01"},
		{Kind: Ticket, Name: "57", Place: "comment-20270120T090000"},
		{Kind: Change, Name: "12"},
	} {
		got, err := ParseAddress(a.String())
		if err != nil || got != a {
			t.Errorf("%s comes back as %+v, %v", a, got, err)
		}
		if strings.ContainsAny(a.String(), " \n") {
			t.Errorf("%q does not hold together in a text", a)
		}
	}
	for said, want := range map[string]string{" #57 ": "ticket:57", "ticket:57": "ticket:57", "file:100%.md": "file:100%25.md"} {
		if got, err := ParseAddress(said); err != nil || got.String() != want {
			t.Errorf("%q is %s, %v", said, got, err)
		}
	}
	for _, said := range []string{"", "57", "#0", "#-3", "ticket:x", "ticket:", "file:", "mail:7", "file:a%00b", "file:a@b%0Ac", "https://example.org"} {
		if got, err := ParseAddress(said); err == nil {
			t.Errorf("%q is taken as %+v", said, got)
		}
	}
}

func FuzzParseAddress(f *testing.F) {
	for _, s := range []string{"file:docs/plan.md@a7b#L3-L9", "#57", "file:%", "file:%zz@%23#%40", "change:1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		a, err := ParseAddress(s)
		if err != nil {
			return
		}
		if again, err := ParseAddress(a.String()); err != nil || again != a {
			t.Errorf("%q is %+v and then %+v, %v", s, a, again, err)
		}
	})
}

// A word of a question is found in every form that a text has it in, and not in a word that only looks like it.
func TestWordsAreFoundInTheirForms(t *testing.T) {
	for _, c := range []struct{ language, asked, stands string }{
		{English, "decision", "Decisions"},
		{English, "renewing", "renews"},
		{English, "subscription", "SUBSCRIPTIONS"},
		{English, "ticket", "write_ticket"},
		{English, "write_ticket", "writeTicket"},
		{English, "ticket", "TicketRepo"},
		{English, "HTTP", "HTTPServer"},
		{English, "naive", "naïve"},
		{Turkish, "abonelik", "aboneliklerin"},
		{Turkish, "ABONELİK", "abonelik"},
		{Turkish, "ışık", "ISIK"},
		{Turkish, "Agenity", "Agenity'nin"},
		{Turkish, "karar", "kararlarımızdan"},
		{Arabic, "القرار", "قرار"},
		{Arabic, "قرارات", "والقرارات"},
		{Arabic, "إجازة", "الإجازات"},
		{Arabic, "مادة", "المَادّة"},
		{Arabic, "٢٠٢٧", "2027"},
		{"", "Straße", "STRASSE"},
		{"", "article", "l'article"},
		{"", "2027", "２０２７"},
	} {
		in := termsOf(c.stands, c.language)
		if !slices.ContainsFunc(wordsOf(c.asked), func(a asked) bool {
			return slices.ContainsFunc(a.forms, func(f string) bool { return slices.Contains(in, f) })
		}) {
			t.Errorf("%q does not find %q: %+v in %q", c.asked, c.stands, wordsOf(c.asked), in)
		}
	}
	for _, c := range []struct{ language, asked, stands string }{
		{English, "organ", "organisation"}, {English, "port", "portrait"}, {Turkish, "kara", "karar"}, {Arabic, "كتاب", "مكتب"}, {"", "der", "den"},
	} {
		if in := termsOf(c.stands, c.language); slices.ContainsFunc(forms(c.asked), func(f string) bool { return slices.Contains(in, f) }) {
			t.Errorf("%q finds %q: %q", c.asked, c.stands, in)
		}
	}
}

func TestQuestionsWithoutTheirSmallWords(t *testing.T) {
	for question, want := range map[string][]string{
		"Why did we do it this way?":                {"way"},
		"How do we handle renewals of the sign-in?": {"handle", "renewals", "sign"},
		"Oturum açma neden değişti?":                {"Oturum", "açma", "değişti"},
		"لماذا اخترنا قاعدة البيانات هذه؟":          {"اخترنا", "قاعدة", "البيانات"},
		"Wie wird das Konto erneuert?":              {"Konto", "erneuert"},
		"":                                          nil,
		"?!":                                        nil,
		strings.Repeat("very ", 300) + "long " + "long long": {"long"},
	} {
		var got []string
		for _, w := range wordsOf(question) {
			got = append(got, w.shown)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%.40q leaves %q, want %q", question, got, want)
		}
	}
}

func TestLanguages(t *testing.T) {
	for text, want := range map[string]string{
		"The daemon keeps a copy of the repository and asks for what has changed.":  English,
		"Bu karar ile birlikte her ajan kendi klasöründe çalışır ve bir not yazar.": Turkish,
		"يعمل كل وكيل في مجلده الخاص ويكتب ملاحظة قصيرة في النهاية.":                Arabic,
		"Der Dienst hält eine Kopie und fragt nach dem, was sich geändert hat.":     "de",
		"a7b7d26b 9c01 57 main go vet test build":                                   "",
	} {
		if got := languageOf(text); got != want {
			t.Errorf("%.30q is %q, want %q", text, got, want)
		}
	}
}

func TestPassagesKeepTheirLines(t *testing.T) {
	text := "# Plan\n\nFirst words.\n\n## Part one\n\n" + strings.Repeat("A sentence that is there to be long. ", 20) + "\n\n```sh\n# no heading\nmake\n```\n\nThe end.\n"
	title, pieces := markdown(text)
	if title != "Plan" || len(pieces) != 2 {
		t.Fatalf("%q, %d pieces: %+v", title, len(pieces), pieces)
	}
	all := strings.Split(text, "\n")
	for _, p := range pieces {
		from, to := linesOf(p.place)
		if strings.Join(all[from-1:to], "\n") != p.body {
			t.Errorf("%s has other words than the passage:\n%s", p.place, p.body)
		}
	}
	if pieces[1].head != "Plan › Part one" {
		t.Errorf("the headings above: %q", pieces[1].head)
	}
	if _, long := markdown(strings.Repeat("One more line of a text without an empty one.\n", 400)); len(long) < 10 {
		t.Errorf("a text of 18,000 letters has %d pieces", len(long))
	}
}

func TestRelationsSayWhatStandsThere(t *testing.T) {
	p := NewProject(shop, []string{"docs/adr/0001-store.md", "docs/adr/0002-colours.md", "docs/adr/0003-new.md", "internal/order/write.go", "docs/plan.md", "README.md"})
	type rel struct{ kind, target, place string }
	for _, c := range []struct {
		of   string
		text string
		want []rel
	}{
		{"file:docs/adr/0003-new.md", "- Status: accepted. Supersedes [0001](0001-store.md) and [0002](0002-colours.md)", []rel{{Refers, "file:docs/adr/0001-store.md", ""}, {Refers, "file:docs/adr/0002-colours.md", ""}}},
		{"file:docs/adr/0003-new.md", "Supersedes [0001](0001-store.md) and [0002](0002-colours.md).", []rel{{Replaces, "file:docs/adr/0001-store.md", ""}, {Replaces, "file:docs/adr/0002-colours.md", ""}}},
		{"file:docs/adr/0001-store.md", "- Status: superseded by [0003](0003-new.md)", []rel{{ReplacedBy, "file:docs/adr/0003-new.md", ""}}},
		{"file:docs/adr/0003-new.md", "Of [0001](0001-store.md) it replaces that the orders lie in a file.", []rel{{Refers, "file:docs/adr/0001-store.md", ""}}},
		{"file:docs/adr/0003-new.md", "It replaces point 1 of [0001](0001-store.md).", []rel{{Refers, "file:docs/adr/0001-store.md", ""}}},
		{"file:docs/adr/0003-new.md", "It builds on ADR 2 and does not replace ADR 1.", []rel{{BasedOn, "file:docs/adr/0002-colours.md", ""}, {Refers, "file:docs/adr/0001-store.md", ""}}},
		{"file:docs/plan.md", "See internal/order/write.go:3-9, ../README.md, adr/0099-gone.md and [a gap](adr/0099-gone.md).", []rel{{Refers, "file:internal/order/write.go", "L3-L9"}, {Refers, "file:docs/adr/0099-gone.md", ""}}},
		{"commit:a7b7d26b9c01", "fix: a lock (#12)\n\nCloses #7 and #8. Not #9.", []rel{{Refers, "ticket:12", ""}, {Implements, "ticket:7", ""}, {Implements, "ticket:8", ""}, {Refers, "ticket:9", ""}}},
		{"commit:a7b7d26b9c01", "This reverts commit 0123456789abcdef0123456789abcdef01234567.", []rel{{Repeals, "commit:0123456789ab", ""}}},
		{"ticket:7", "As in " + shop + "/pull/9 and " + shop + "/blob/main/docs/plan.md#L4, not https://git.example.org/ada/other/pull/3. The colour is #123456789.", []rel{{Refers, "change:9", ""}, {Refers, "file:docs/plan.md", "L4"}}},
		{"file:docs/plan.md", "```\nsee docs/adr/0001-store.md\n```\nWe have 2002 of them, e.g. and/or 24/7.", nil},
	} {
		of, err := ParseAddress(c.of)
		if err != nil {
			t.Fatal(err)
		}
		_, pieces := markdown(c.text)
		var got []rel
		for _, r := range relations(p, of, "", pieces) {
			got = append(got, rel{r.Kind, r.Target, r.TargetPlace})
			if r.Quote == "" || !strings.Contains(plain(strings.ReplaceAll(c.text, "\n", " ")), strings.Trim(r.Quote, "…")) {
				t.Errorf("%q has another sentence than the text: %q", c.text, r.Quote)
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q\n got %v\nwant %v", c.of, c.text, got, c.want)
		}
	}
}

// A GitLab counts tickets and merge requests each for themselves: #7 is never !7.
func TestNumbersOfAGitLab(t *testing.T) {
	p := NewProject(shop, nil)
	p.apart = true
	_, pieces := markdown("Closes #7, see !7. Not!8")
	var got []string
	for _, r := range relations(p, Address{Kind: Commit, Name: "a7b7d26b9c01"}, "", pieces) {
		got = append(got, r.Target)
	}
	if want := []string{"ticket:7", "change:7"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := p.alias("ticket:7"); !slices.Equal(got, []string{"ticket:7"}) {
		t.Errorf("ticket 7 is also %v", got)
	}
	if got := NewProject(shop, nil).alias("ticket:7"); !slices.Equal(got, []string{"ticket:7", "change:7"}) {
		t.Errorf("elsewhere ticket 7 is %v", got)
	}
}

func TestTextsThatWantToBreakIt(t *testing.T) {
	p := NewProject(shop, nil)
	long := strings.Repeat("(", 20000) + strings.Repeat("a/", 20000) + strings.Repeat("#1 ", 20000)
	for _, text := range []string{"\x00", "\xff\xfe", long, strings.Repeat("x", 200000), strings.Repeat("`", 5000), strings.Repeat("- [a](b.md)\n", 5000), "\u202eabc", strings.Repeat("ۖ", 5000)} {
		begin := time.Now()
		s, _, _, _ := file(t.Context(), nil, p, "docs/x.md", "v", time.Now(), []byte(text), nil)
		for _, passage := range s.Passages {
			if len([]rune(passage.Body)) > longestLine+2*passageSize+10 {
				t.Errorf("a passage of %d letters", len([]rune(passage.Body)))
			}
		}
		if took := time.Since(begin); took > tookTooLong {
			t.Errorf("%.20q takes %v", text, took)
		}
		wordsOf(text)
	}
}
