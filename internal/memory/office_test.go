package memory

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// zipped is a ZIP with these files.
func zipped(t testing.TB, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, name := range slices.Sorted(maps.Keys(files)) { // the same bytes each time
		text := files[name]
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const (
	xmlHead  = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	ofWord   = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"`
	ofExcel  = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	relation = `http://schemas.openxmlformats.org/officeDocument/2006/relationships/`
)

// The styles and lists of a contract as Word makes them: the headings carry their numbers.
const (
	contractStyles = xmlHead + `<w:styles ` + ofWord + `>
<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
<w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/><w:basedOn w:val="Normal"/></w:style>
<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:pPr><w:numPr><w:numId w:val="1"/></w:numPr><w:outlineLvl w:val="0"/></w:pPr></w:style>
<w:style w:type="paragraph" w:styleId="Clause2"><w:name w:val="Clause Level 2"/><w:basedOn w:val="Normal"/><w:pPr><w:numPr><w:ilvl w:val="1"/><w:numId w:val="1"/></w:numPr></w:pPr></w:style>
<w:style w:type="paragraph" w:styleId="Clause3"><w:name w:val="Clause Level 3"/><w:basedOn w:val="Clause2"/><w:pPr><w:numPr><w:ilvl w:val="2"/></w:numPr></w:pPr></w:style>
<w:style w:type="paragraph" w:styleId="TOC1"><w:name w:val="toc 1"/><w:basedOn w:val="Normal"/></w:style>
<w:style w:type="paragraph" w:styleId="Note"><w:name w:val="Hidden note"/><w:rPr><w:vanish/></w:rPr></w:style>
</w:styles>`
	contractLists = xmlHead + `<w:numbering ` + ofWord + `>
<w:abstractNum w:abstractNumId="0"><w:multiLevelType w:val="multilevel"/>
<w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:pStyle w:val="Heading1"/><w:lvlText w:val="%1."/></w:lvl>
<w:lvl w:ilvl="1"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:pStyle w:val="Clause2"/><w:lvlText w:val="%1.%2"/></w:lvl>
<w:lvl w:ilvl="2"><w:start w:val="1"/><w:numFmt w:val="lowerLetter"/><w:pStyle w:val="Clause3"/><w:lvlText w:val="(%3)"/></w:lvl>
<w:lvl w:ilvl="3"><w:start w:val="1"/><w:numFmt w:val="lowerRoman"/><w:lvlText w:val="(%4)"/></w:lvl>
</w:abstractNum>
<w:abstractNum w:abstractNumId="1"><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="bullet"/><w:lvlText w:val="·"/></w:lvl></w:abstractNum>
<w:abstractNum w:abstractNumId="2"><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="lowerRoman"/><w:lvlText w:val="(%1)"/></w:lvl></w:abstractNum>
<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>
<w:num w:numId="2"><w:abstractNumId w:val="1"/></w:num>
<w:num w:numId="3"><w:abstractNumId w:val="2"/></w:num>
<w:num w:numId="4"><w:abstractNumId w:val="2"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="1"/></w:lvlOverride></w:num>
<w:num w:numId="5"><w:abstractNumId w:val="2"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="4"/></w:lvlOverride></w:num>
</w:numbering>`
)

// para is a paragraph of Word with this style and these runs.
func para(style string, runs ...string) string {
	p := ""
	if style != "" {
		p = `<w:pPr><w:pStyle w:val="` + style + `"/></w:pPr>`
	}
	for i, r := range runs {
		if !strings.HasPrefix(r, "<") {
			runs[i] = run(r)
		}
	}
	return "<w:p>" + p + strings.Join(runs, "") + "</w:p>"
}

func run(text string) string { return `<w:r><w:t xml:space="preserve">` + text + `</w:t></w:r>` }

func listed(list, level int, text string) string {
	return fmt.Sprintf(`<w:p><w:pPr><w:numPr><w:ilvl w:val="%d"/><w:numId w:val="%d"/></w:numPr></w:pPr>%s</w:p>`, level, list, run(text))
}

func wordTable(rows ...[]string) string {
	text := ""
	for _, row := range rows {
		text += "<w:tr>"
		for _, cell := range row {
			text += "<w:tc><w:p>" + run(cell) + "</w:p></w:tc>"
		}
		text += "</w:tr>"
	}
	return "<w:tbl>" + text + "</w:tbl>"
}

// wordFile is a Word file with this body.
func wordFile(t testing.TB, body ...string) []byte {
	t.Helper()
	return zipped(t, map[string]string{
		"[Content_Types].xml":          xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"_rels/.rels":                  xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + relation + `officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/_rels/document.xml.rels": xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId5" Type="` + relation + `hyperlink" Target="https://bakery.example.org/terms" TargetMode="External"/><Relationship Id="rId6" Type="` + relation + `hyperlink" Target="javascript:go()" TargetMode="External"/></Relationships>`,
		"word/styles.xml":              contractStyles,
		"word/numbering.xml":           contractLists,
		"word/footnotes.xml":           xmlHead + `<w:footnotes ` + ofWord + `><w:footnote w:type="separator" w:id="-1"><w:p><w:r><w:separator/></w:r></w:p></w:footnote><w:footnote w:id="1">` + para("", "A day on which the bakery is open.") + `</w:footnote></w:footnotes>`,
		"word/comments.xml":            xmlHead + `<w:comments ` + ofWord + `><w:comment w:id="0">` + para("", "marzipan?") + `</w:comment></w:comments>`,
		"word/header1.xml":             xmlHead + `<w:hdr ` + ofWord + `>` + para("", "marzipan") + `</w:hdr>`,
		"docProps/core.xml":            xmlHead + `<cp:coreProperties xmlns:cp="a" xmlns:dc="b"><dc:title>marzipan</dc:title></cp:coreProperties>`,
		"word/document.xml":            xmlHead + `<w:document ` + ofWord + `><w:body>` + strings.Join(body, "") + `<w:sectPr/></w:body></w:document>`,
	})
}

// contract is a Word file with all that contracts have.
func contract(t testing.TB) []byte {
	return wordFile(t,
		para("Title", "Supply Agreement"),
		`<w:sdt><w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr><w:sdtContent>`+para("TOC1", "1. marzipan")+`</w:sdtContent></w:sdt>`,
		para("TOC1", "2. marzipan"),
		para("", "between ACME Bakery GmbH and Corner Shop Ltd."),
		para("Heading1", "Goods"),
		para("Clause2", "The Supplier delivers bread on each Working Day", `<w:r><w:footnoteReference w:id="1"/></w:r>`, "."),
		para("Clause2", "The bread is"),
		para("Clause3", "fresh,"),
		listed(1, 3, "from the same day,"),
		listed(1, 3, "never frozen, and"),
		para("Clause3", "whole."),
		para("Heading1", "Late delivery"),
		para("Clause2", "For each hour of delay the Supplier pays ", `<w:del w:id="1"><w:r><w:delText>marzipan 1%</w:delText></w:r></w:del>`, `<w:ins w:id="2"><w:r><w:t>2%</w:t></w:r></w:ins>`, " of the price."),
		para("", "This holds without a reminder."),
		para("Clause2", "Clause 2.1 does not hold ", `<w:hyperlink r:id="rId5"><w:r><w:t>as our terms say</w:t></w:r></w:hyperlink>`, `<w:hyperlink r:id="rId6"><w:r><w:t> here</w:t></w:r></w:hyperlink>`, "."),
		para("Note", "marzipan"),
		para("", "Seen", `<w:r><w:rPr><w:vanish/></w:rPr><w:t> marzipan</w:t></w:r>`, `<w:r><w:rPr><w:color w:val="FFFFFF"/></w:rPr><w:t> marzipan</w:t></w:r>`, `<w:r><w:rPr><w:sz w:val="2"/></w:rPr><w:t> marzipan</w:t></w:r>`, `<w:r><w:rPr><w:vanish w:val="0"/></w:rPr><w:t> by all</w:t></w:r>`, "."),
		listed(2, 0, "a point"),
		`<w:tbl><w:tr><w:tc><w:p>`+run("Bread")+`</w:p></w:tc><w:tc><w:p>`+run("Price | each")+`</w:p></w:tc></w:tr><w:tr><w:tc><w:p>`+run("Rye")+`</w:p></w:tc><w:tc><w:p>`+run("4.20")+`</w:p></w:tc></w:tr></w:tbl>`,
		para("", `<w:r><mc:AlternateContent><mc:Choice><w:drawing><wp:docPr id="1" descr="A loaf"/></w:drawing></mc:Choice><mc:Fallback><w:pict/></mc:Fallback></mc:AlternateContent></w:r>`),
	)
}

func placesAndTexts(pieces []piece) (all []string) {
	for _, p := range byPart(pieces) {
		all = append(all, p.place+" "+p.body)
	}
	return all
}

func same(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("it is read as\n%s\nand not as\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAContractInWordIsReadAsSomebodySeesIt(t *testing.T) {
	r, err := word(contract(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.title != "Supply Agreement" {
		t.Errorf("its title is %q", r.title)
	}
	same(t, placesAndTexts(r.pieces), []string{
		"p_1 # Supply Agreement",
		"p_2 between ACME Bakery GmbH and Corner Shop Ltd.",
		"art_1 # 1. Goods",
		"art_1__para_1 1.1 The Supplier delivers bread on each Working Day (note 1).\n(note 1: A day on which the bakery is open.)",
		"art_1__para_2 1.2 The bread is",
		"art_1__para_2__point_a (a) fresh,",
		"art_1__para_2__point_a__item_i (i) from the same day,",
		"art_1__para_2__point_a__item_ii (ii) never frozen, and",
		"art_1__para_2__point_b (b) whole.",
		"art_2 # 2. Late delivery",
		"art_2__para_1 2.1 For each hour of delay the Supplier pays 2% of the price.",
		"art_2__para_1 This holds without a reminder.",
		"art_2__para_2 2.2 Clause 2.1 does not hold [as our terms say](https://bakery.example.org/terms) here.",
		"art_2__para_2 Seen by all.",
		"art_2__para_2 - a point",
		"art_2__para_2__table_1 | Bread | Price / each |\n|---|---|\n| Rye | 4.20 |",
		"art_2__para_2 A loaf",
	})
	var passages []string
	for _, p := range r.pieces {
		passages = append(passages, p.place+" ["+p.head+"]")
	}
	same(t, passages, []string{
		"p_2 [Supply Agreement]",
		"art_1__para_1 [1. Goods]",
		"art_1__para_2 [1. Goods]",
		"art_2__para_1 [2. Late delivery]",
		"art_2__para_2 [2. Late delivery]",
	})
	if want := (left{"changes": 2, "hidden": 4, "comments": 1, "pictures": 1}); fmt.Sprint(r.left) != fmt.Sprint(want) {
		t.Errorf("what is left out: %v, want %v", r.left, want)
	}
}

// A contract that sets the numbers in a column of their own is read by its clauses.
func TestATableOfAContractThatOnlySetsNumbers(t *testing.T) {
	cell := func(paras ...string) string { return "<w:tc>" + strings.Join(paras, "") + "</w:tc>" }
	row := func(cells ...string) string { return "<w:tr>" + strings.Join(cells, "") + "</w:tr>" }
	r, err := word(wordFile(t, `<w:tbl>`+
		row(cell(para("", "1.1")), cell(para("", "The Supplier bakes bread.")))+
		row(cell(para("", "1.2")), cell(para("", "The Supplier delivers it:"), para("", "(a) to the shop;"), para("", "(b) to the school.")))+
		`</w:tbl>`))
	if err != nil {
		t.Fatal(err)
	}
	var is []string
	for _, p := range byPart(r.pieces) {
		is = append(is, "["+p.place+"] "+p.body)
	}
	want := "[art_1__para_1] 1.1 The Supplier bakes bread.\n[art_1__para_2] 1.2 The Supplier delivers it:\n[art_1__para_2__point_a] (a) to the shop;\n[art_1__para_2__point_b] (b) to the school."
	if got := strings.Join(is, "\n"); got != want {
		t.Errorf("it is read as\n%s\nand not as\n%s", got, want)
	}
}

func TestListsCountAsInWord(t *testing.T) {
	body := []string{para("", "1.1 One."), para("", "1.2 Two."),
		listed(3, 0, "a"), listed(3, 0, "b"), listed(4, 0, "c"), listed(4, 0, "d"), listed(3, 0, "e"), listed(5, 0, "begins at four"), listed(1, 1, "without a chapter"), listed(9, 0, "of no list")}
	r, err := word(wordFile(t, body...))
	if err != nil {
		t.Fatal(err)
	}
	var is []string
	for _, p := range byPart(r.pieces) {
		is = append(is, p.body)
	}
	same(t, is, []string{"1.1 One.", "1.2 Two.", "(i) a", "(ii) b", "(i) c", "(ii) d", "(iii) e", "(iv) begins at four", "1.1 without a chapter", "of no list"})
	for want, is := range map[string]string{"aa": numbered(27, "lowerLetter"), "XIV": numbered(14, "upperRoman"), "ب": numbered(2, "arabicAlpha"), "ج": numbered(3, "arabicAbjad"), "07": numbered(7, "decimalZero")} {
		if is != want {
			t.Errorf("%q, want %q", is, want)
		}
	}
}

// What begins a clause, in the languages that are known, and what only speaks of one.
func TestClausesHaveTheAddressThatPeopleCite(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"a regulation": {`# Regulation 1
CHAPTER I
General provisions
Article 1
Subject
1. This Regulation lays down rules.
2. It holds for:
(a) bakeries;
(b) shops, where
(i) bread is sold;
(ii) bread is made;
(c) mills.
Article 5 of the Treaty stays as it is.
Article 2
Definitions
For this Regulation:
(1) ‘bread’ means a loaf;
(2) ‘shop’ means a place.
CHAPTER II
Duties
Article 3 Bakeries keep a book.
Article 3a
Article 9 Others keep none.
ANNEX I
Article 1
1. A form.
ANNEX II`, `p_1
chp_1
chp_1
art_1
art_1
art_1__para_1
art_1__para_2
art_1__para_2__point_a
art_1__para_2__point_b
art_1__para_2__point_b__item_i
art_1__para_2__point_b__item_ii
art_1__para_2__point_c
art_1__para_2__point_c
art_2
art_2
art_2
art_2__para_1
art_2__para_2
chp_2
chp_2
art_3
art_3a
art_3a
annex_i
annex_i__art_1
annex_i__art_1__para_1
annex_ii`},
		"a German law": {`§ 1 Anwendungsbereich
(1) Dieses Gesetz gilt für
1. Bäcker,
2. Läden,
a) die Brot verkaufen,
b) die es backen.
(2) § 5 bleibt unberührt.
§ 5 Abs. 2 gilt nicht.
§ 2 Der Bäcker führt ein Buch.
§ 2a Ausnahmen`, `art_1
art_1__para_1
art_1__para_1__point_1
art_1__para_1__point_2
art_1__para_1__point_2__item_a
art_1__para_1__point_2__item_b
art_1__para_2
art_1__para_2
art_2
art_2a`},
		"a Turkish law": {`MADDE 1 - Bu Kanunun amacı ekmektir.
(1) Birinci fıkra.
Madde 1 uyarınca karar verilir.
MADDE 2 – (1) Tanımlar.`, `art_1
art_1__para_1
art_1__para_1
art_2`},
		"an Arabic law": {`الفصل الأول
أحكام عامة
المادة الأولى
يسمى هذا القانون قانون الخبز.
المادة (٢)
١- المخبز: مكان الخبز.
أ- الخبز الطازج.
ب- الخبز القديم.
المادة 2 من القانون لا تسري.
المادة الثالثة: يلتزم المخبز بالنظافة.
المادة الحادية عشرة
المادة (١١) مكرر`, `chp_1
chp_1
art_1
art_1
art_2
art_2__para_1
art_2__para_1__point_أ
art_2__para_1__point_ب
art_2__para_1__point_ب
art_3
art_11
art_11bis`},
		"an American contract": {`ARTICLE I
DEFINITIONS
Section 1.1 Terms. Words have their meaning.
Section 1.2 Others. The same.
ARTICLE II
SALE
Section 2.1 Price. The price is 4.
(a) in cash,
(A) at once,
(B) or later,
(b) or not.`, `art_1
art_1
art_1__sec_1
art_1__sec_2
art_2
art_2
art_2__sec_1
art_2__sec_1__point_a
art_2__sec_1__point_a__item_a
art_2__sec_1__point_a__item_b
art_2__sec_1__point_b`},
		"numbers alone": {`1. Goods
1.1 Bread.
1.2.1 Rye.
1.2.2 Wheat.
2. Price
2.1 Four.
(h) one
(i) two
(j) three
1. Goods
1.1 Again.`, `art_1
art_1__para_1
art_1__para_2__point_1
art_1__para_2__point_2
art_2
art_2__para_1
art_2__para_1__point_h
art_2__para_1__point_i
art_2__para_1__point_j
art_1~2
art_1~2__para_1`},
		"an amendment": {`Article 1
Article 6 is replaced by the following:
‘Article 6
1. The new text.
2. More of it.’;
Article 2
This holds at once.`, `art_1
art_1
art_1
art_1
art_1
art_2
art_2`},
		"each chapter from one": {`Chapter 1
Article 1
Article 2
Chapter 2
Article 1
1. Again.`, `chp_1
art_1
art_2
chp_2
chp_2__art_1
chp_2__art_1__para_1`},
	} {
		var blocks []block
		for _, line := range strings.Split(c.text, "\n") {
			text, is := strings.CutPrefix(line, "# ")
			b := block{text: text}
			if is {
				b.depth = 1
			}
			blocks = append(blocks, b)
		}
		places, _ := clauses(blocks)
		var got, want []string
		for i, place := range strings.Split(c.want, "\n") {
			want = append(want, place+" "+blocks[min(i, len(blocks)-1)].text)
		}
		for i, place := range places {
			got = append(got, place+" "+blocks[i].text)
		}
		t.Run(name, func(t *testing.T) { same(t, got, want) })
	}
	for _, text := range []string{"1. First do this.\n2. Then do that.\n3. Rest.", "Shopping\n- bread\n- milk", "Article 7 is about bread.\nArticle 8 is not.", "The bakery\nArticle 7 Bread\nIt is baked at night."} {
		var blocks []block
		for _, line := range strings.Split(text, "\n") {
			blocks = append(blocks, block{text: line})
		}
		if places, _ := clauses(blocks); places != nil {
			t.Errorf("%q has no clauses, and gets %v", text, places)
		}
	}
}

// excelFile is one with these sheets, by their names. A name that begins with "-" is hidden.
func excelFile(t testing.TB, names []string, rows ...string) []byte {
	t.Helper()
	files := map[string]string{
		"xl/sharedStrings.xml": xmlHead + `<sst ` + ofExcel + `><si><t>Bread</t></si><si><r><t>Price </t></r><r><t>each</t></r><rPh sb="0" eb="1"><t>marzipan</t></rPh></si><si><t>Since</t></si><si><t>Rye | big</t></si></sst>`,
		"xl/styles.xml":        xmlHead + `<styleSheet ` + ofExcel + `><numFmts count="2"><numFmt numFmtId="164" formatCode="[$€-407]\ #,##0.00;[Red]-0.00"/><numFmt numFmtId="165" formatCode="yyyy\-mm\-dd\ hh:mm"/></numFmts><cellStyleXfs><xf numFmtId="14"/></cellStyleXfs><cellXfs><xf numFmtId="0"/><xf numFmtId="164"/><xf numFmtId="14"/><xf numFmtId="10"/><xf numFmtId="165"/><xf numFmtId="20"/></cellXfs></styleSheet>`,
	}
	book, links := "", ""
	for i, name := range names {
		hidden := ""
		if strings.HasPrefix(name, "-") {
			hidden = ` state="hidden"`
		}
		book += fmt.Sprintf(`<sheet name="%s" sheetId="%d"%s r:id="rId%[2]d"/>`, strings.ReplaceAll(strings.TrimPrefix(name, "-"), "&", "&amp;"), i+1, hidden)
		links += fmt.Sprintf(`<Relationship Id="rId%d" Type="%sworksheet" Target="worksheets/sheet%[1]d.xml"/>`, i+1, relation)
		files[fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)] = xmlHead + `<worksheet ` + ofExcel + `>` + rows[i] + `</worksheet>`
	}
	files["xl/workbook.xml"] = xmlHead + `<workbook ` + ofExcel + `><workbookPr/><sheets>` + book + `</sheets></workbook>`
	files["xl/_rels/workbook.xml.rels"] = xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + links + `</Relationships>`
	return zipped(t, files)
}

func TestASheetIsReadAsSomebodySeesIt(t *testing.T) {
	r, err := sheets(excelFile(t, []string{"Prices", "-Secret"},
		`<cols><col min="1" max="3" width="9"/><col min="4" max="4" hidden="1"/></cols><sheetData>
<row r="2"><c r="B2" t="s"><v>0</v></c><c r="C2" t="s"><v>1</v></c><c r="D2" t="inlineStr"><is><t>marzipan</t></is></c><c r="E2" t="s"><v>2</v></c></row>
<row r="3"><c r="B3" t="s"><v>3</v></c><c r="C3" s="1"><f>2*2.1</f><v>4.2000000000000002</v></c><c r="D3"><v>1</v></c><c r="E3" s="2"><v>46387</v></c></row>
<row r="4" hidden="1"><c r="B4" t="inlineStr"><is><t>marzipan</t></is></c></row>
<row r="5"><c r="B5" t="str"><f>A1</f><v>Simit</v></c><c r="C5" s="3"><v>0.125</v></c><c r="E5" s="4"><v>46387.5</v></c></row>
<row r="8"><c r="B8" t="inlineStr"><is><t>All prices with tax.</t></is></c></row>
<row r="9"><c r="B9" t="b"><v>1</v></c></row>
</sheetData>`, `<sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>marzipan</t></is></c></row></sheetData>`))
	if err != nil {
		t.Fatal(err)
	}
	var is []string
	for _, p := range r.pieces {
		is = append(is, p.place+" ["+p.head+"]\n"+p.body)
	}
	same(t, is, []string{
		"Prices!B2:E5 [Prices]\n| Bread | Price each | Since |\n|---|---|---|\n| Rye / big | 4.20 | 2026-12-31 |\n| Simit | 12.5% | 2026-12-31 12:00 |",
		"Prices!B8:B9 [Prices]\nAll prices with tax.\nyes",
	})
	if want := (left{"hidden": 2, "sheets": 1}); fmt.Sprint(r.left) != fmt.Sprint(want) {
		t.Errorf("what is left out: %v, want %v", r.left, want)
	}
}

// textRows are rows of cells with these texts, "" for an empty one.
func textRows(rows ...[]string) string {
	var b strings.Builder
	b.WriteString("<sheetData>")
	for i, row := range rows {
		fmt.Fprintf(&b, `<row r="%d">`, i+1)
		for c, text := range row {
			if text != "" {
				fmt.Fprintf(&b, `<c r="%s%d" t="inlineStr"><is><t>%s</t></is></c>`, columnName(c+1), i+1, text)
			}
		}
		b.WriteString("</row>")
	}
	return b.String() + "</sheetData>"
}

func TestATitleAboveATable(t *testing.T) {
	r, err := sheets(excelFile(t, []string{"Shop"}, textRows([]string{"", "Prices of 2027"}, []string{"Bread", "Price"}, []string{"Rye", "four"}, []string{"Simit", "one"})))
	if err != nil {
		t.Fatal(err)
	}
	var is []string
	for _, p := range r.pieces {
		is = append(is, p.place+" ["+p.head+"]\n"+p.body)
	}
	same(t, is, []string{"Shop!B1:B1 [Shop]\nPrices of 2027", "Shop!A2:B4 [Shop › Prices of 2027]\n| Bread | Price |\n|---|---|\n| Rye | four |\n| Simit | one |"})
}

// Some programs count the days from another one, and nobody waits for a sheet without an end.
func TestASheetCountsItsDaysAndEnds(t *testing.T) {
	day := excelFile(t, []string{"Days"}, `<sheetData><row r="1"><c r="A1" s="2"><v>46387</v></c></row></sheetData>`)
	for from, want := range map[string]string{"": "2026-12-31", ` date1904="1"`: "2031-01-01"} {
		r, err := sheets(inZip(t, day, "xl/workbook.xml", "<workbookPr/>", "<workbookPr"+from+"/>"))
		if err != nil || len(r.pieces) != 1 || r.pieces[0].body != want {
			t.Errorf("the day%s: %+v, %v", from, r.pieces, err)
		}
	}
	var rows strings.Builder
	for i := range mostRows + 3 {
		fmt.Fprintf(&rows, `<row r="%d"><c r="A%[1]d"><v>%[1]d</v></c></row>`, i+1)
	}
	r, err := sheets(excelFile(t, []string{"Long"}, `<sheetData>`+rows.String()+`</sheetData>`))
	if err != nil || r.left["rows"] != 3 || !strings.HasSuffix(r.pieces[len(r.pieces)-1].body, strconv.Itoa(mostRows)) {
		t.Errorf("a long sheet: %v left, %v", r.left, err)
	}
}

// inZip changes a text in one file of a ZIP.
func inZip(t testing.TB, content []byte, name, was, is string) []byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		b, err := fs.ReadFile(z, f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if files[f.Name] = string(b); f.Name == name {
			files[f.Name] = strings.Replace(string(b), was, is, 1)
		}
	}
	return zipped(t, files)
}

func TestALongSheetHasItsHeadInEachPassage(t *testing.T) {
	var rows strings.Builder
	rows.WriteString(`<sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row>`)
	for i := 2; i <= 200; i++ {
		fmt.Fprintf(&rows, `<row r="%d"><c r="A%[1]d" t="inlineStr"><is><t>Bread number %[1]d</t></is></c><c r="B%[1]d"><v>%[1]d</v></c></row>`, i)
	}
	r, err := sheets(excelFile(t, []string{"A & B's"}, rows.String()+`</sheetData>`))
	if err != nil {
		t.Fatal(err)
	}
	next := 1
	for i, p := range r.pieces {
		name, at, is := rangeOf(p.place)
		if !is || name != "A & B's" || at[1] != next || !strings.HasPrefix(p.body, "| Bread | Price each |\n|---|---|\n| Bread number ") || i > 0 && len(p.body) > 2*passageSize {
			t.Fatalf("%q after row %d: %.80q", p.place, next, p.body)
		}
		next = at[3] + 1
	}
	if next != 201 || len(r.pieces) < 5 {
		t.Errorf("%d passages down to row %d", len(r.pieces), next-1)
	}
	// Who opens it reads one table with one head, and a place in it stands by itself.
	o := &Opened{}
	if o.paragraphs(r.pieces); len(o.Parts) != 1 || o.Parts[0].Place != "A & B's!A1:B200" || strings.Count(o.Text, "| Bread | Price") != 1 || strings.Count(o.Text, "| Bread number ") != 199 || o.Parts[0].Text != o.Text {
		t.Errorf("opened: %d parts, the first at %s: %.300q", len(o.Parts), o.Parts[0].Place, o.Text)
	}
	o = &Opened{Place: r.pieces[1].place}
	o.paragraphs(r.pieces)
	var asked []bool
	for _, p := range o.Parts {
		asked = append(asked, p.Asked)
	}
	if !slices.Equal(asked, []bool{false, true, false}) || o.Parts[1].Place != r.pieces[1].place || o.Parts[1].Text != r.pieces[1].body {
		t.Errorf("opened at %s: %+v", r.pieces[1].place, asked)
	}
}

func TestDocumentsThatWantToBreakIt(t *testing.T) {
	large := wordFile(t, para("", strings.Repeat("bread ", 9e6)))
	for name, c := range map[string]struct {
		read    func([]byte) (reading, error)
		content []byte
		want    error
	}{
		"nothing":           {word, nil, errBroken},
		"no document":       {word, []byte("only words"), errBroken},
		"a password":        {word, []byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1 and more"), errPassword},
		"another ZIP":       {word, zipped(t, map[string]string{"a.txt": "b"}), errBroken},
		"another ZIP too":   {sheets, zipped(t, map[string]string{"a.txt": "b"}), errBroken},
		"too much in it":    {word, large, errLarge},
		"cut off":           {word, contract(t)[:900], errBroken},
		"deep":              {word, wordFile(t, strings.Repeat("<w:sdt><w:sdtContent>", 3000)+para("", "x")+strings.Repeat("</w:sdtContent></w:sdt>", 3000)), errBroken},
		"XML that ends":     {word, wordFile(t, "<w:p><w:r>"), errBroken},
		"entities in it":    {word, zipped(t, map[string]string{"word/document.xml": `<!DOCTYPE d [<!ENTITY a "b"><!ENTITY c SYSTEM "file:///etc/passwd">]><w:document ` + ofWord + `><w:body><w:p><w:r><w:t>&c;</w:t></w:r></w:p></w:body></w:document>`}), errBroken},
		"a style in a ring": {word, zipped(t, map[string]string{"word/document.xml": `<w:document ` + ofWord + `><w:body>` + para("A", "x") + `</w:body></w:document>`, "word/styles.xml": `<w:styles ` + ofWord + `><w:style w:styleId="A"><w:basedOn w:val="B"/></w:style><w:style w:styleId="B"><w:basedOn w:val="A"/></w:style></w:styles>`}), nil},
	} {
		if _, err := c.read(c.content); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

func FuzzWord(f *testing.F) {
	f.Add(`<w:p><w:pPr><w:numPr><w:ilvl w:val="8"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>x</w:t></w:r></w:p>`)
	f.Add(`<w:tbl><w:tr><w:tc><w:tcPr><w:gridSpan w:val="-4"/></w:tcPr><w:p/></w:tc></w:tr></w:tbl>`)
	f.Fuzz(func(t *testing.T, body string) {
		r, err := word(wordFile(t, body))
		if err != nil {
			return
		}
		for _, p := range byPart(r.pieces) {
			if p.place == "" {
				t.Errorf("a passage without a place: %q", p.body)
			}
		}
	})
}

func FuzzSheets(f *testing.F) {
	f.Add(`<sheetData><row r="9999999"><c r="ZZZZZZZZZZZZZZZZZ1"><v>1e300</v></c></row></sheetData>`)
	f.Fuzz(func(t *testing.T, body string) {
		if r, err := sheets(excelFile(t, []string{"A"}, body)); err == nil {
			for _, p := range r.pieces {
				if _, _, is := rangeOf(p.place); !is {
					t.Errorf("%q is no range", p.place)
				}
			}
		}
	})
}

func FuzzClauses(f *testing.F) {
	f.Add("Article 1\n1. a\n(a) b\n(i) c\n§ 2\nالمادة الثالثة\n1.1.1.1.1 d\nSection 4.5 E")
	f.Fuzz(func(t *testing.T, text string) {
		var blocks []block
		for i, line := range strings.Split(text, "\n") {
			blocks = append(blocks, block{text: line, depth: i % 3})
		}
		places, marks := clauses(blocks)
		seen := map[string]bool{}
		for i, place := range places {
			if place == "" || marks[i].level > 0 && seen[place] {
				t.Errorf("%q is the place of %q too", place, blocks[i].text)
			}
			seen[place] = seen[place] || marks[i].level > 0
		}
		assemble(blocks)
	})
}
