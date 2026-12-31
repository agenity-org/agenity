package memory

import (
	"slices"
	"strings"
	"testing"
)

// What a paragraph of a document points to: "kind target#place | the words".
func TestWhatADocumentCites(t *testing.T) {
	p := NewProject("https://git.example.org/ada/shop", []string{"docs/lease.docx", "docs/notes.md"})
	of := Address{Kind: File, Name: "docs/supply.docx"}
	own := []string{"art_2__para_1", "art_7__para_3", "art_7__para_3__point_b", "art_7__para_4", "annex_i__art_1", "annex_ii"}
	for _, c := range []struct {
		text string
		want []string
	}{
		{"This does not touch clause 7.3 (b), and clauses 7.3 and 7.4 hold.", []string{"refers #art_7__para_3__point_b", "refers #art_7__para_3", "refers #art_7__para_4"}},
		{"See Section 2.1 of this Agreement and Annex II.", []string{"refers #art_2__para_1", "refers #annex_ii"}},
		{"Clause 9.9 is not there, and Article 7.3 of the plan of the town is not ours.", nil},
		{"As point (b) of paragraph 3 says.", nil},
		{"Under Article 6(1)(b) of Regulation (EU) 2016/679 the data are kept.", []string{"refers name:eu 2016/679#art_6__para_1__point_b"}},
		{"Under Articles 6 and 9 of Regulation (EU) No 2016/679 they are kept.", []string{"refers name:eu 2016/679#art_6", "refers name:eu 2016/679#art_9"}},
		{"Directive 95/46/EC, Article 7, is over.", []string{"refers name:eu 95/46#art_7"}},
		{"Regulation (EU) 2016/679 of the European Parliament (“GDPR”) holds, above all Article 17 GDPR and point (b) of Article 6(1) of the GDPR.",
			[]string{"refers name:eu 2016/679", "refers name:eu 2016/679#art_17", "refers name:eu 2016/679#art_6__para_1__point_b"}},
		{"Nach § 5 Abs. 2 Nr. 1 BGB und §§ 433, 434 BGB.", []string{"refers name:bgb#art_5__para_2__point_1", "refers name:bgb#art_433", "refers name:bgb#art_434"}},
		{"Es gilt § 7 Abs. 3 dieses Vertrages.", []string{"refers #art_7__para_3"}},
		{"تسري أحكام المادة (١٢) من القانون رقم 35 لسنة ٢٠٠٣.", []string{"refers name:قانون 35/2003#art_12"}},
		{"مع مراعاة المادة السابعة من هذا العقد", []string{"refers #art_7"}},
		{"6098 sayılı Türk Borçlar Kanunu madde 12 uygulanır.", []string{"refers name:tr 6098#art_12"}},
		{"The Companies Act 2006 and clause 4.2 of the Supply Agreement hold.", []string{"refers name:companies act 2006", "refers name:supply agreement#art_4__para_2"}},
		{"Article 6 of the General Terms and Conditions holds.", []string{"refers name:general terms and conditions#art_6"}},
		{"See Contract No. C-2027-04 and order no. 312.", []string{"refers name:no. c-2027-04"}},
		{"This Agreement replaces Contract No. C-2026-01.", []string{"replaces name:no. c-2026-01"}},
		{"The ACME Bakery GmbH and Corner Shop Ltd. agree; ACME BAKERY GmbH and Corner Shop Limited pay.", []string{"names name:acme bakery gmbh", "names name:corner shop ltd", "names name:acme bakery gmbh", "names name:corner shop ltd"}},
		{"بين شركة مخابز الواحة ش.م.م وغيرها.", []string{"names name:شركة مخابز الواحه"}},
		{"“Working Day” means a day on which the bakery is open.", []string{"defines term:working day"}},
		{"ACME Bakery GmbH (hereinafter the “Supplier”) delivers.", []string{"names name:acme bakery gmbh", "defines term:supplier"}},
		{"Clause 3 of [the lease](lease.docx) holds, and docs/notes.md too.", []string{"refers file:docs/lease.docx#art_3", "refers file:docs/notes.md"}},
		{"Articles 6 and 2 days are nothing, and “a word” is no title.", nil},
	} {
		d := &document{formal: true, places: own, shorts: map[string]string{}, called: []string{"the contract"}}
		is := citesOf(p, of, d, c.text, "art_1__para_1")
		if !slices.Equal(is, c.want) {
			t.Errorf("%s\ncites %q\nand not %q", c.text, is, c.want)
		}
	}
	// Its own name leads to nothing, and a clause of itself to the clause.
	itself := &document{formal: true, places: own, shorts: map[string]string{}, called: []string{"bread contract"}}
	if is := citesOf(p, of, itself, "The Bread Contract holds, above all clause 7.3 of the Bread Contract.", "art_1"); !slices.Equal(is, []string{"refers #art_7__para_3"}) {
		t.Errorf("of itself: %q", is)
	}
	// Alone, a paragraph means the article in which it is cited.
	d := &document{formal: true, places: own, shorts: map[string]string{}}
	if is := citesOf(p, of, d, "Paragraph 3 holds, and so does point (b) of paragraph 3.", "art_7__para_4"); !slices.Equal(is, []string{"refers #art_7__para_3", "refers #art_7__para_3__point_b"}) {
		t.Errorf("alone: %q", is)
	}
	// What amends another one speaks of that, and of itself only when it says so.
	d.of = "supply agreement"
	if is := citesOf(p, of, d, "Article 7 is replaced by the following text. Article 2 stays, and Article 7 of this Amendment holds from May.", "art_1"); !slices.Equal(is, []string{"amends name:supply agreement#art_7", "refers #art_7"}) {
		t.Errorf("an amendment: %q", is)
	}
	if is := citesOf(p, of, d, "يستبدل بنص المادة (5) النص الآتي", "art_1"); !slices.Equal(is, []string{"amends name:supply agreement#art_5"}) {
		t.Errorf("an Arabic amendment: %q", is)
	}
	// In a definition the word stands before a colon.
	d = &document{formal: true, shorts: map[string]string{}, defining: "art_1"}
	if is := citesOf(p, of, d, "أ- المخبز: مكان يصنع فيه الخبز.", "art_1__para_1"); !slices.Equal(is, []string{"defines term:المخبز"}) {
		t.Errorf("a definition: %q", is)
	}
}

func citesOf(p Project, of Address, d *document, text, place string) (is []string) {
	for _, para := range paragraphs(piece{body: text}) {
		found := p.cites(of, d, para.text, place, p.pointers(of, para.text))
		for i, f := range found {
			kind := f.kind
			if kind == "" {
				kind = Refers
				if f.rule != "clause" {
					kind = kindOf(of, para.text, found[:i+1])
				}
			}
			at := f.at.Now()
			if at == of.Now() {
				at = ""
			}
			if f.at.Place != "" {
				at += "#" + f.at.Place
			}
			is = append(is, kind+" "+unwritten(at))
		}
	}
	return is
}

func TestADocumentSaysHowItIsCalled(t *testing.T) {
	for _, c := range []struct {
		title, text string
		called      []string
		of          string
	}{
		{"Supply Agreement", "Contract No. C-2027-04\n\nbetween ACME Bakery GmbH and others, under Regulation (EU) 2016/679", []string{"supply agreement", "no. c-2027-04"}, ""},
		{"Amendment No. 1", "Amendment No. 1 to Contract No. C-2027-04\n\nArticle 7 is replaced.", []string{"amendment no. 1"}, "no. c-2027-04"},
		{"Amendment No. 2", "Amendment No. 2 to the “Supply Agreement” of 3 May 2027", []string{"amendment no. 2"}, "supply agreement"},
		{"Nachtrag Nr. 1", "Nachtrag Nr. 1 zum „Liefervertrag über Mehl“", []string{"nachtrag nr. 1"}, "liefervertrag über mehl"},
		{"Regulation on data", "REGULATION (EU) 2016/679 OF THE EUROPEAN PARLIAMENT\n\nof 27 April 2016 on data, repealing Directive 95/46/EC", []string{"regulation on data", "eu 2016/679"}, ""},
		{"Bürgerliches Gesetzbuch (BGB)", "Buch 1", []string{"bürgerliches gesetzbuch (bgb)", "bgb"}, ""},
		{"قانون العمل", "قانون العمل رقم ٣٥ لسنة ٢٠٠٣", []string{"قانون العمل", "قانون 35/2003"}, ""},
		{"Verordnung (EU) 2027/12", "Verordnung (EU) 2027/12 zur Änderung der Verordnung (EU) 2016/679", []string{"verordnung (eu) 2027/12", "eu 2027/12"}, "eu 2016/679"},
	} {
		d := documentOf(true, c.title, []piece{{body: c.text}})
		if !slices.Equal(d.called, c.called) || d.of != c.of {
			t.Errorf("%s: called %q, of %q", c.title, d.called, d.of)
		}
	}
	if d := documentOf(false, "Notes of the week", nil); d.called != nil {
		t.Errorf("notes are called %q", d.called)
	}
	if is := labelOf("acme bakery gmbh", "between ACME  Bakery GmbH and others"); is != "ACME  Bakery GmbH" {
		t.Errorf("a name is written %q", is)
	}
}

func FuzzCites(f *testing.F) {
	f.Add("point (b) of paragraph 3 of Articles 6, 7 and 9 of Regulation (EU) 2016/679 (“GDPR”), المادة السابعة عشرة و(ب) §§ 3-5")
	p := NewProject("", nil)
	f.Fuzz(func(t *testing.T, text string) {
		d := documentOf(true, text, []piece{{body: text}})
		for _, para := range paragraphs(piece{body: clean(text)}) {
			for _, c := range p.cites(Address{Kind: File, Name: "a.docx"}, d, para.text, "art_1", nil) {
				if c.from < 0 || c.to > len(para.text) || c.from >= c.to {
					t.Errorf("%d to %d of %d", c.from, c.to, len(para.text))
				}
				if s := para.sentence(c.from, c.to); strings.Contains(s, "\n") {
					t.Errorf("%q is no sentence", s)
				}
			}
		}
	})
}
