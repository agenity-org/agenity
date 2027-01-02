package memory

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/pdf/pdftest"
	"github.com/agenity-org/agenity/internal/persistence"
)

// theDocuments are a repository with contracts, a law, notes and a list of prices.
func theDocuments(t testing.TB) *repo {
	r := newRepo(t)
	r.commit("docs: the law", map[string]string{"docs/law/data.html": `<html><title>Regulation on data</title><body><h1>REGULATION (EU) 2016/679</h1>
<h2>Article 6</h2><p>Lawfulness of processing</p><ol><li>Processing is lawful only if one of these applies:<ol type="a"><li>the person has given consent;</li><li>it is necessary for a contract;</li></ol></li><li>Member States may keep their rules.</li></ol>
<h2>Article 17</h2><p>Right to erasure</p><p>1. The person has the right to have the data erased, unless Article 6(2) applies.</p></body></html>`})
	r.commit("docs: the contract with the mill", map[string]string{"docs/contracts/supply.docx": string(wordFile(t,
		para("Title", "Supply Agreement"),
		para("", "Contract No. C-2027-04"),
		para("", "between ACME Bakery GmbH (the “Customer”) and Miller &amp; Sons Ltd. (the “Supplier”)"),
		para("Heading1", "Definitions"),
		para("Clause2", "“Working Day” means a day on which the bakery is open."),
		para("Heading1", "Late delivery"),
		para("Clause2", "For each hour of delay the Supplier pays 2% of the price."),
		para("Clause2", "Clause 2.1 does not hold when the Customer has"),
		para("Clause3", "changed the order, or"),
		para("Clause3", "closed the ramp."),
		para("Heading1", "Data"),
		para("Clause2", "The Supplier keeps the data of drivers under Article 6(1)(b) of Regulation (EU) 2016/679."),
	))})
	r.commit("docs: less for a delay", map[string]string{
		"docs/contracts/amendment.docx": string(wordFile(t,
			para("Title", "Amendment No. 1"),
			para("", "Amendment No. 1 to Contract No. C-2027-04"),
			para("", "ACME Bakery GmbH and Miller &amp; Sons Ltd. agree:"),
			para("", "Article 1"), para("", "Clause 2.1 is replaced by the following: “2.1 For each hour of delay the Supplier pays 1% of the price.”"),
			para("", "Article 2"), para("", "The rest of the Supply Agreement stays as it is."),
		)),
		"docs/notes.md":              "# Notes\n\nThe mill was late twice. Clause 2.1 of the Supply Agreement says what it pays.\n\nWe asked ACME Bakery GmbH for the list.\n",
		"docs/prices.xlsx":           string(excelFile(t, []string{"Prices"}, `<sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>Rye flour</t></is></c><c r="B2" s="1"><v>4.2</v></c></row></sheetData>`)),
		"docs/scan of the lease.pdf": string(pdftest.File("", nil, pdftest.Page{Content: pdftest.Picture(0, 0, pdftest.Width, pdftest.Height)})),
		"docs/locked.docx":           "\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1",
		"docs/all.docx":              strings.Repeat("a", longestBook+1),
		"shop/testdata/bill.pdf":     "%PDF-1.7 ...",
		"src/tests/page.docx":        "nobody reads this",
		"web/logo.png":               "PNG",
	})
	return r
}

func lineOfAll(l Line) string {
	name := func(t Thing) string {
		a, _ := ParseAddress(t.ID)
		if a.Kind == Name || a.Kind == Term {
			return "“" + t.Title + "”"
		}
		return a.Name[strings.LastIndex(a.Name, "/")+1:]
	}
	at := func(s string) string {
		if a, _ := ParseAddress(s); a.Place != "" {
			return "#" + a.Place
		}
		return ""
	}
	is := name(l.From) + at(l.Place) + " " + l.Kind + " " + name(l.To) + at(l.At)
	if !l.To.There {
		is += " (not here)"
	}
	return is
}

func TestDocumentsBelongTogether(t *testing.T) {
	readsPDF(t)
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := theDocuments(t)
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		who := Reader{Project: shop}
		all := func(id string) (up, down []string) {
			t.Helper()
			is, err := k.Related(t.Context(), who, id, nil, 50)
			if err != nil {
				t.Fatalf("%s: %v", id, err)
			}
			for _, l := range is.Up {
				if !strings.Contains(l.Kind, Changes) {
					up = append(up, lineOfAll(l))
				}
			}
			for _, l := range is.Down {
				if l.Kind != Changes {
					down = append(down, lineOfAll(l))
				}
			}
			slices.Sort(up)
			slices.Sort(down)
			return up, down
		}
		want := func(what string, is, want []string) {
			t.Helper()
			if !slices.Equal(is, want) {
				t.Errorf("%s:\n%s\nwant\n%s", what, strings.Join(is, "\n"), strings.Join(want, "\n"))
			}
		}
		up, down := all("file:docs/contracts/supply.docx")
		want("the contract says", up, []string{
			"supply.docx#art_3__para_1 refers data.html#art_6__para_1__point_b",
			"supply.docx#p_3 names “ACME Bakery GmbH”",
			"supply.docx#p_3 names “Miller & Sons Ltd.”",
		})
		want("about the contract", down, []string{
			"amendment.docx#art_1 amends supply.docx#art_2__para_1",
			"amendment.docx#art_2 refers supply.docx",
			"amendment.docx#p_2 amends supply.docx",
			"notes.md#L3 refers supply.docx#art_2__para_1",
		})
		// Of one clause, those that mean it come first, also from the same document.
		is, err := k.Related(t.Context(), who, "file:docs/contracts/supply.docx#art_2__para_1", nil, 3)
		if err != nil {
			t.Fatal(err)
		}
		var first []string
		for _, l := range is.Down {
			first = append(first, lineOfAll(l))
		}
		slices.Sort(first)
		want("about clause 2.1", first, []string{
			"amendment.docx#art_1 amends supply.docx#art_2__para_1",
			"notes.md#L3 refers supply.docx#art_2__para_1",
			"supply.docx#art_2__para_2 refers supply.docx#art_2__para_1",
		})
		// By their names, as people write them.
		_, down = all("name:eu%202016/679")
		want("about the law", down, []string{"supply.docx#art_3__para_1 refers data.html#art_6__para_1__point_b"})
		around, err := k.Related(t.Context(), who, "ACME Bakery GmbH", nil, 8)
		if err != nil || around.Thing.Title != "ACME Bakery GmbH" || len(around.Down) != 3 {
			t.Errorf("a company: %+v, %v", around, err)
		}
		for asked, want := range map[string]string{
			"clause 2.1 of the Supply Agreement":                     "2.1 For each hour of delay the Supplier pays 2% of the price.",
			"Article 6(1)(b) of Regulation (EU) 2016/679":            "b. it is necessary for a contract;",
			"file:docs/contracts/supply.docx#sec_2__para_2__point_a": "(a) changed the order, or",
		} {
			o, err := k.Open(t.Context(), who, asked)
			if err != nil {
				t.Errorf("%s: %v", asked, err)
				continue
			}
			var here []string
			for _, p := range o.Parts {
				if p.Asked {
					here = append(here, p.Text)
				}
			}
			if !slices.Equal(here, []string{want}) {
				t.Errorf("%s opens at %q", asked, here)
			}
		}
		// A question that names a clause gets that clause.
		for question, place := range map[string]string{
			"What does clause 2.2 of the Supply Agreement say?":                 "file:docs/contracts/supply.docx@*#art_2__para_2",
			"What does Article 17 of Regulation (EU) 2016/679 say?":             "file:docs/law/data.html@*#art_17",
			"what do we pay for a delay of an hour?":                            "file:docs/contracts/amendment.docx@*#art_1",
			"What is a Working Day?":                                            "file:docs/contracts/supply.docx@*#art_1__para_1",
			"Under which contract may the ramp be closed, and what holds then?": "file:docs/contracts/supply.docx@*#art_2__para_2",
			"What does rye flour cost each?":                                    "file:docs/prices.xlsx@*#Prices!A1:B2",
			"scan of the lease":                                                 "file:docs/scan%20of%20the%20lease.pdf@*",
		} {
			hits := k.ask(t, who, question).Results
			if len(hits) == 0 {
				t.Errorf("%s: nothing", question)
				continue
			}
			a, _ := ParseAddress(hits[0].ID)
			if a.Version = "*"; a.String() != place && !strings.HasPrefix(a.String(), place+"__") {
				t.Errorf("%s\nis answered by %s: %s", question, a, hits[0].Text)
			}
		}
		// A clause that was changed says so, and what holds now stands before it.
		hits := k.ask(t, who, "What does clause 2.1 of the Supply Agreement say?").Results
		if len(hits) < 2 || !strings.Contains(hits[0].ID, "amendment.docx") || !strings.HasSuffix(hits[0].ID, "#art_1") || !strings.Contains(hits[1].ID, "supply.docx") || hits[1].State != Amended || hits[1].By.ID != hits[0].ID {
			t.Errorf("a clause that was changed: %+v", hits)
		}
		o, err := k.Open(t.Context(), who, "file:docs/contracts/supply.docx")
		if err != nil || len(o.Changed) != 1 || !strings.Contains(o.Changed[0].ID, "amendment.docx") {
			t.Fatalf("a contract that was changed opens as %+v, %v", o, err)
		}
		for _, p := range o.Parts {
			if changed := p.By != nil; changed != (p.Place == "art_2__para_1") || changed && !strings.HasSuffix(p.By.ID, "#art_1") {
				t.Errorf("%s: changed by %+v", p.Place, p.By)
			}
		}
		// What nobody can read is known by its name, and what belongs to tests or programs is not there at all.
		library, err := k.Library(t.Context(), who)
		if err != nil {
			t.Fatal(err)
		}
		count := library.Sources[0].Count
		if count["unread:scan"] != 1 || count["unread:password"] != 1 || count["unread:large"] != 1 || count["unread:broken"] != 0 || count["unread:pdf"] != 0 || count[Text] != 5 {
			t.Errorf("the library counts %v", count)
		}
		if o, err := k.Open(t.Context(), who, "file:docs/locked.docx"); err != nil || o.Unread != "password" || len(o.Parts) > 0 {
			t.Errorf("a locked one opens as %+v, %v", o, err)
		}
		if _, err := k.Related(t.Context(), who, "name:nobody", nil, 8); err != ErrNotHere {
			t.Errorf("a name that nobody has: %v", err)
		}
	})
}

// Two that are called the same: no text that names them is put down to one of them.
func TestANameThatTwoHaveLeadsToNeither(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		file := func(nr string) string {
			return string(wordFile(t, para("Title", "Supply Agreement"), para("", "Contract No. "+nr), para("Heading1", "Goods"), para("Clause2", "Bread."), para("Clause2", "Rolls.")))
		}
		r.commit("docs: two", map[string]string{"docs/a.docx": file("C-2027-01"), "docs/b.docx": file("C-2027-02"),
			"docs/notes.md": "# Notes\n\nClause 1.2 of the Supply Agreement is wrong.\n\nClause 1.1 of Contract No. C-2027-02 is right. This Agreement is over.\n"})
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		who := Reader{Project: shop}
		for id, want := range map[string]int{"file:docs/a.docx": 0, "file:docs/b.docx": 1} {
			is, err := k.Related(t.Context(), who, id, []string{Refers}, 8)
			if err != nil || len(is.Down) != want {
				t.Errorf("%s: %+v, %v", id, is, err)
			}
		}
		is, err := k.Related(t.Context(), who, "name:supply%20agreement", nil, 8)
		if err != nil || len(is.Down) != 3 || is.Thing.Title != "Supply Agreement" {
			t.Errorf("the name itself: %+v, %v", is, err)
		}
		// One of them goes: the text means the other one from that moment on.
		r.commit("docs: only one", map[string]string{"docs/b.docx": ""})
		k.mustRead(t, shop)
		if is, err = k.Related(t.Context(), who, "file:docs/a.docx", []string{Refers}, 8); err != nil || len(is.Down) != 1 || lineOfAll(is.Down[0]) != "notes.md#L3 refers a.docx#art_1__para_2" {
			t.Errorf("the one that is left: %+v, %v", is, err)
		}
	})
}

// A contract that takes the place of another one, by its number: the old one says so.
func TestAContractThatIsReplacedSaysSo(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("docs: old", map[string]string{"docs/old.docx": string(wordFile(t, para("Title", "Lease"), para("", "Contract No. L-2025-07"), para("", "The rent is 900 a month for the oven room."))),
			"docs/new.docx": string(wordFile(t, para("Title", "New lease"), para("", "Contract No. L-2027-01"), para("", "This contract replaces Contract No. L-2025-07."), para("", "The rent is 950 a month for the oven room.")))})
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		hits := k.ask(t, Reader{Project: shop}, "What is the rent for the oven room?").Results
		if len(hits) < 2 || !strings.Contains(hits[0].ID, "new.docx") || hits[len(hits)-1].State != Old || hits[len(hits)-1].By == nil || !strings.Contains(hits[len(hits)-1].By.ID, "new.docx") {
			t.Errorf("the old one does not say that it is replaced: %+v", hits)
		}
	})
}

// What speaks of the same is found without a word that says so, and only by who may read it.
func TestWhatSpeaksOfTheSame(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		files := map[string]string{
			"docs/oven.md":   "# The oven\n\nIt is old.\n\n## Night\n\nThe thermostat of the Bongard oven drifts when the humidity rises, and the sourdough collapses.\n",
			"docs/log.md":    "# Log\n\nMonday was quiet.\n\n## Tuesday\n\nAgain the sourdough had collapsed: humidity 91 percent, and the thermostat drifted by nine degrees.\n",
			"docs/linked.md": "# Repair\n\nThe thermostat drifts, the humidity rises, the sourdough collapses: see [the oven](oven.md).\n",
			"docs/names.md":  "# Names\n\nThe program calls oven_thermostat_humidity_sourdough_drift each minute.\n",
		}
		for _, name := range []string{"a", "b"} {
			files["docs/list-"+name+".docx"] = string(wordFile(t, para("Title", "Cleaning "+strings.ToUpper(name)), para("Heading1", "Each day"), para("Clause2", "The mixing bowls are washed with hot water."),
				para("Clause2", "The shelves are wiped before the first delivery."), para("Clause2", "The list "+name+" hangs beside the door of the store room.")))
		}
		for i := range 60 { // so that a word can be rare
			files["docs/day"+string(rune('a'+i/26))+string(rune('a'+i%26))+".md"] = "# A day\n\nWe sold bread and rolls to everybody who came, and closed at noon.\n"
		}
		r.commit("docs: all", files)
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		who := Reader{Project: shop}
		is, err := k.Related(t.Context(), who, "file:docs/oven.md", nil, 8)
		if err != nil {
			t.Fatal(err)
		}
		if len(is.Alike) == 0 || is.Alike[0].Title != "Log" || !strings.HasSuffix(is.Alike[0].ID, "#L5-L7") || !strings.HasSuffix(is.Alike[0].Here, "#L5-L7") || is.Alike[0].Same != 0 {
			t.Fatalf("beside the oven stands %+v", is.Alike)
		}
		words := slices.Clone(is.Alike[0].Words)
		slices.Sort(words)
		if !slices.Equal(words, []string{"collapses", "drifts", "humidity", "sourdough", "thermostat"}) {
			t.Errorf("both have %q", words)
		}
		if slices.ContainsFunc(is.Alike, func(a Alike) bool { return a.Title == "Repair" }) {
			t.Error("a text that links here stands there twice")
		}
		// One name is one word, whatever it is made of.
		if is, err = k.Related(t.Context(), who, "file:docs/names.md", nil, 8); err != nil || len(is.Alike) > 0 {
			t.Errorf("beside a name stands %+v, %v", is.Alike, err)
		}
		is, err = k.Related(t.Context(), who, "file:docs/list-a.docx", nil, 8)
		if err != nil || len(is.Alike) != 1 || is.Alike[0].Same != 2 || is.Alike[0].Of != 3 || !strings.Contains(is.Alike[0].ID, "list-b.docx") {
			t.Errorf("a copy: %+v, %v", is.Alike, err)
		}
		// Who asks for one kind of line gets that and nothing beside it.
		if is, err = k.Related(t.Context(), who, "file:docs/oven.md", []string{Refers}, 8); err != nil || len(is.Alike) > 0 {
			t.Errorf("only what refers: %+v, %v", is.Alike, err)
		}
	})
}

// A document of one person amends, names and repeats what everybody reads. For everybody else nothing of it shows: not
// that a clause was changed, not that a name has two documents, not a company, a term, a word or a number.
func TestNobodySeesTheDocumentsOfOthers(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		k := keeper(store, map[string]*repo{shop: theDocuments(t)})
		k.mustRead(t, shop)
		ways := map[string]func(who Reader) any{}
		for _, q := range []string{"What does clause 2.1 of the Supply Agreement say?", "Clause 3.1 of Contract No. C-2027-04", "ACME Bakery GmbH", "Miller & Sons Ltd.", "Harbour Bank PLC", "What is a Working Day?", "What is a Blackout?",
			"what do we pay for a delay of an hour?", "Amendment No. 2", "rye flour", "When was the mill late?"} {
			ways["search "+q] = func(who Reader) any {
				a, err := k.Search(t.Context(), who, Question{Words: q, Limit: 20})
				return []any{a, fmt.Sprint(err)}
			}
		}
		for _, id := range []string{"file:docs/contracts/supply.docx", "file:docs/contracts/supply.docx#art_2__para_1", "clause 2.1 of the Supply Agreement", "file:docs/contracts/amendment.docx", "docs/notes.md", "file:private/a.docx", "name:supply%20agreement",
			"name:no.%20c-2027-04", "name:no.%20h-9", "Harbour Bank PLC", "ACME Bakery GmbH", "name:amendment%20no.%202", "term:working%20day", "term:blackout", "name:eu%202016/679"} {
			ways["open "+id] = func(who Reader) any { a, err := k.Open(t.Context(), who, id); return []any{a, fmt.Sprint(err)} }
			ways["related "+id] = func(who Reader) any {
				a, err := k.Related(t.Context(), who, id, nil, 50)
				return []any{a, fmt.Sprint(err)}
			}
		}
		ways["library"] = func(who Reader) any { a, err := k.Library(t.Context(), who); return []any{a, fmt.Sprint(err)} }
		said := func(who Reader) map[string]string {
			all := map[string]string{}
			for name, ask := range ways {
				all[name] = asJSON(t, ask(who))
			}
			return all
		}
		bob, agent := Reader{shop, "bob"}, Reader{Project: shop}
		before := map[Reader]map[string]string{bob: said(bob), agent: said(agent)}
		ada := said(Reader{shop, "ada"})

		p := NewProject(shop, nil)
		hidden := func(name string, body ...string) persistence.MemorySource {
			r, text, err := read(t.Context(), nil, name, wordFile(t, body...), nil)
			if err != nil {
				t.Fatal(err)
			}
			return source(p, Address{Kind: File, Name: name}, Text, r.title, "", text, r.pieces, time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC), time.Now(), "ada")
		}
		if err := store.Memory().Put(t.Context(), shop, []persistence.MemorySource{
			hidden("private/a.docx", para("Title", "Amendment No. 2"), para("", "Amendment No. 2 to Contract No. C-2027-04"), para("", "ACME Bakery GmbH, Miller &amp; Sons Ltd. and Harbour Bank PLC agree:"),
				para("", "Article 1"), para("", "Clause 2.1 is replaced by the following: “2.1 For each hour of delay the Supplier pays 9% of the price.”"), para("", "Article 2"), para("", "“Blackout” means a day without power. “Working Day” means a Sunday.")),
			hidden("private/b.docx", para("Title", "Supply Agreement"), para("", "Contract No. H-9"), para("Heading1", "Late delivery"), para("Clause2", "The mill was late twice, and the drivers closed the ramp."), para("Clause2", "Rye flour.")),
		}); err != nil {
			t.Fatal(err)
		}
		for who, was := range before {
			for name, now := range said(who) {
				if now != was[name] {
					t.Errorf("%+v, %s: what is hidden shows.\nbefore: %s\nafter: %s", who, name, was[name], now)
				}
			}
		}
		// Whose they are sees all of it.
		others := 0
		for name, now := range said(Reader{shop, "ada"}) {
			if now != ada[name] {
				others++
			}
		}
		if others < 20 {
			t.Errorf("only %d of %d answers are others for whom they belong to", others, len(ways))
		}
	})
}

// A paragraph that comes before others moves their numbers. They are the same paragraphs.
func TestAParagraphIsTheSameUnderAnotherNumber(t *testing.T) {
	first := sentencesOf([]persistence.MemoryPassage{{Body: "2.1 For each hour of delay the Supplier pays 2%.\n\n(b) goods that came after noon"}})
	then := sentencesOf([]persistence.MemoryPassage{{Body: "2.3 For each hour of delay the Supplier pays 2%.\n\n(d) goods that came after noon\n\n2.4 Too short."}})
	if len(first) != 2 || len(then) != 2 || both(first, then) != 2 {
		t.Errorf("%v and %v have %d in common", first, then, both(first, then))
	}
}
