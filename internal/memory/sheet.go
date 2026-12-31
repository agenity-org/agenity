package memory

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// A sheet of Excel is read as somebody sees it (docs/adr/0044): the values as they were last calculated, with the row
// above them that says what they are. The place of a passage is the range that Excel gives it: Prices!A4:D9.

const (
	mostRows   = 20000 // of one file
	lastRow    = 1048576
	lastColumn = 16384
)

// sheets reads an Excel file.
func sheets(content []byte) (reading, error) {
	o, err := openOffice(content)
	if err != nil {
		return reading{}, err
	}
	main := "xl/workbook.xml"
	if root, err := o.links("."); err == nil {
		for _, to := range root {
			if strings.HasSuffix(to, "workbook.xml") {
				main = to
			}
		}
	}
	book, err := o.part(main)
	if err != nil {
		return reading{}, err
	}
	if book == nil {
		return reading{}, errBroken
	}
	links, err := o.links(main)
	if err != nil {
		return reading{}, err
	}
	s := &sheetReader{office: o, left: left{}}
	if err := s.common(path.Dir(main)); err != nil {
		return reading{}, err
	}
	var names, parts []string
	if err := eachElement(book, []string{"workbookPr", "sheet"}, func(n *node) error {
		switch {
		case n.name == "workbookPr":
			s.from1904 = n.attr["date1904"] == "1" || n.attr["date1904"] == "true"
		case n.attr["state"] == "hidden" || n.attr["state"] == "veryHidden":
			s.left["sheets"]++
		case strings.Contains(links[n.attr["id"]], "worksheets/"): // else it is a chart
			names, parts = append(names, clean(n.attr["name"])), append(parts, links[n.attr["id"]])
		}
		return nil
	}); err != nil {
		return reading{}, err
	}
	for i, name := range names {
		b, err := o.part(parts[i])
		if err != nil {
			return reading{}, err
		}
		if err := s.sheet(name, b); err != nil {
			return reading{}, err
		}
	}
	title := ""
	if len(names) == 1 {
		title = names[0]
	}
	return reading{title: title, pieces: s.pieces, left: s.left}, nil
}

type sheetReader struct {
	*office
	shared   []string
	formats  []string // of the styles of cells
	from1904 bool
	rows     int
	pieces   []piece
	left     left
}

// common reads the texts and the formats that all sheets share.
func (s *sheetReader) common(in string) error {
	b, err := s.part(path.Join(in, "sharedStrings.xml"))
	if err == nil {
		err = eachElement(b, []string{"si"}, func(n *node) error { s.shared = append(s.shared, textIn(n)); return nil })
	}
	if err != nil {
		return err
	}
	if b, err = s.part(path.Join(in, "styles.xml")); err != nil {
		return err
	}
	own := map[string]string{}
	return eachElement(b, []string{"numFmt", "cellXfs"}, func(n *node) error {
		if n.name == "numFmt" {
			own[n.attr["numFmtId"]] = n.attr["formatCode"]
			return nil
		}
		for _, x := range n.kids {
			id := x.attr["numFmtId"]
			format, is := own[id]
			if !is {
				format = builtIn[id]
			}
			s.formats = append(s.formats, format)
		}
		return nil
	})
}

// builtIn are the formats that have only a number.
var builtIn = map[string]string{"9": "0%", "10": "0.00%", "14": "d/m/yyyy", "15": "d-mmm-yy", "16": "d-mmm", "17": "mmm-yy", "18": "h:mm AM/PM", "19": "h:mm:ss AM/PM", "20": "h:mm", "21": "h:mm:ss", "22": "d/m/yyyy h:mm", "45": "mm:ss", "46": "[h]:mm:ss", "47": "mm:ss.0"}

// textIn is the text of a cell, without how the words are said in another script.
func textIn(n *node) string {
	var b strings.Builder
	for _, k := range n.kids {
		switch k.name {
		case "t":
			b.WriteString(k.text)
		case "r":
			b.WriteString(textIn(k))
		}
	}
	return b.String()
}

// cellAt is one with its column.
type cellAt struct {
	col  int
	text string
	is   bool // it is a text and no number
}

type rowAt struct {
	nr    int
	cells []cellAt
}

func (s *sheetReader) sheet(name string, content []byte) error {
	d := xml.NewDecoder(bytes.NewReader(content))
	hidden := map[int]bool{} // columns
	var region []rowAt
	last := 0
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return errBroken
		}
		e, is := t.(xml.StartElement)
		if !is {
			continue
		}
		switch e.Name.Local {
		case "col":
			n, err := element(d, e, 0)
			if err != nil {
				return err
			}
			if n.attr["hidden"] == "1" || n.attr["hidden"] == "true" {
				from, _ := strconv.Atoi(n.attr["min"])
				to, _ := strconv.Atoi(n.attr["max"])
				for c := max(from, 1); c <= min(to, lastColumn); c++ {
					hidden[c] = true
				}
				s.left["hidden"]++
			}
		case "row":
			n, err := element(d, e, 0)
			if err != nil {
				return err
			}
			nr := last + 1
			if v, err := strconv.Atoi(n.attr["r"]); err == nil {
				nr = v
			}
			if nr <= last || nr > lastRow {
				return errBroken
			}
			if n.attr["hidden"] == "1" || n.attr["hidden"] == "true" {
				s.left["hidden"]++
				last = nr // the table goes on below it
				continue
			}
			if s.rows++; s.rows > mostRows {
				s.left["rows"]++
				continue
			}
			row := s.row(n, nr, hidden)
			if len(row.cells) == 0 || nr > last+1 {
				s.table(name, region)
				region = nil
			}
			if len(row.cells) > 0 {
				region = append(region, row)
			}
			last = nr
		}
	}
	s.table(name, region)
	return nil
}

func (s *sheetReader) row(n *node, nr int, hidden map[int]bool) rowAt {
	row, col := rowAt{nr: nr}, 0
	for _, c := range n.kids {
		if c.name != "c" {
			continue
		}
		if col++; c.attr["r"] != "" {
			col = columnOf(c.attr["r"])
		}
		if col < 1 || col > lastColumn {
			continue
		}
		text, is := s.value(c)
		if text = strings.NewReplacer("|", "/", "\n", " ", "\r", " ").Replace(strings.TrimSpace(clean(text))); text != "" && !hidden[col] {
			row.cells = append(row.cells, cellAt{col, text, is})
		}
	}
	return row
}

// value is what stands in a cell.
func (s *sheetReader) value(c *node) (text string, isText bool) {
	v := ""
	if n := c.get("v"); n != nil {
		v = n.text
	}
	switch c.attr["t"] {
	case "s":
		if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(s.shared) {
			return s.shared[i], true
		}
		return "", true
	case "inlineStr":
		if n := c.get("is"); n != nil {
			return textIn(n), true
		}
		return "", true
	case "str":
		return v, true
	case "b":
		return map[string]string{"1": "yes", "0": "no"}[v], true
	case "e":
		return v, true
	case "d":
		return v, false
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return v, false
	}
	format := ""
	if i, err := strconv.Atoi(c.attr["s"]); err == nil && i >= 0 && i < len(s.formats) {
		format = s.formats[i]
	}
	return shownAs(n, format, s.from1904), false
}

var (
	quotedIn  = regexp.MustCompile(`"[^"]*"|\\.|\[[^\]]*\]|_.|\*.`)
	decimalIn = regexp.MustCompile(`\.([0#?]+)`)
)

// shownAs writes a number by its format: a day as 2026-12-31, a share as 12.5%, all others as they are.
func shownAs(n float64, format string, from1904 bool) string {
	first, _, _ := strings.Cut(format, ";")
	bare := strings.ToLower(quotedIn.ReplaceAllString(first, ""))
	switch {
	case strings.ContainsAny(bare, "yd") || strings.Contains(bare, "mmm") || strings.ContainsAny(bare, "hs") && !strings.ContainsAny(bare, "0#"), strings.Contains(strings.ToLower(first), "[h]"):
		day := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
		if from1904 {
			day = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
		}
		if n < 0 || n > 2958466 {
			break
		}
		at := day.Add(time.Duration(n*86400+0.5) * time.Second)
		if !strings.ContainsAny(bare, "yd") && !strings.Contains(bare, "mmm") {
			if hours := int(n * 24); hours >= 24 {
				return fmt.Sprintf("%d:%02d", hours, at.Minute())
			}
			return at.Format("15:04")
		}
		if n != float64(int(n)) && strings.Contains(bare, "h") {
			return at.Format("2006-01-02 15:04")
		}
		return at.Format("2006-01-02")
	case strings.Contains(bare, "%"):
		return strconv.FormatFloat(round(n*100), 'f', -1, 64) + "%"
	}
	text := strconv.FormatFloat(round(n), 'f', -1, 64)
	if m := decimalIn.FindStringSubmatch(bare); m != nil && strings.Trim(m[1], "0") == "" { // 12.50, and not 12.5
		whole, part, _ := strings.Cut(text, ".")
		if len(part) < len(m[1]) {
			text = whole + "." + part + strings.Repeat("0", len(m[1])-len(part))
		}
	}
	return text
}

// round takes away what a computer adds to 0.3.
func round(n float64) float64 {
	v, err := strconv.ParseFloat(strconv.FormatFloat(n, 'g', 15, 64), 64)
	if err != nil {
		return n
	}
	return v
}

func columnOf(cell string) (n int) {
	for _, r := range cell {
		if r < 'A' || r > 'Z' || n > lastColumn {
			break
		}
		n = n*26 + int(r-'A') + 1
	}
	return n
}

func columnName(n int) string {
	name := ""
	for ; n > 0; n = (n - 1) / 26 {
		name = string(rune('A'+(n-1)%26)) + name
	}
	return name
}

// table makes passages of rows that belong together. Each has the head of the table.
func (s *sheetReader) table(name string, rows []rowAt) {
	if len(rows) == 0 {
		return
	}
	in := name
	if first := rows[0]; len(rows) > 2 && len(first.cells) == 1 && len(rows[1].cells) > 1 { // a title above the table: "Prices of 2027"
		at := columnName(first.cells[0].col) + strconv.Itoa(first.nr)
		s.pieces = append(s.pieces, piece{place: name + "!" + at + ":" + at, head: name, body: first.cells[0].text})
		in += " › " + first.cells[0].text
		rows = rows[1:]
	}
	var cols []int
	for _, r := range rows {
		for _, c := range r.cells {
			if !slices.Contains(cols, c.col) {
				cols = append(cols, c.col)
			}
		}
	}
	slices.Sort(cols)
	first, end := cols[0], cols[len(cols)-1]
	place := func(from, to int) string {
		return fmt.Sprintf("%s!%s%d:%s%d", name, columnName(first), from, columnName(end), to)
	}
	line := func(r rowAt) string {
		texts := make([]string, len(cols))
		for _, c := range r.cells {
			i, _ := slices.BinarySearch(cols, c.col)
			texts[i] = c.text
		}
		return "| " + strings.Join(texts, " | ") + " |"
	}
	head := []string{}
	if len(rows) > 1 && len(rows[0].cells) > 1 && !slices.ContainsFunc(rows[0].cells, func(c cellAt) bool { return !c.is }) {
		head = []string{line(rows[0]), "|" + strings.Repeat("---|", len(cols))}
	}
	if len(cols) == 1 { // no table: lines below each other
		line = func(r rowAt) string { return r.cells[0].text }
		head = nil
	}
	body, from, size := slices.Clone(head), rows[0].nr, 0
	flush := func(to int) {
		if len(body) > len(head) {
			s.pieces = append(s.pieces, piece{place: place(from, to), head: in, body: strings.Join(body, "\n")})
		}
		body, size = slices.Clone(head), 0
	}
	if len(head) > 0 {
		rows = rows[1:]
	}
	before := from
	for i, r := range rows {
		text := line(r)
		if n := utf8.RuneCountInString(text); size > 0 && size+n > passageSize {
			flush(before)
			from = r.nr
		} else if i == 0 && len(head) == 0 {
			from = r.nr
		}
		body = append(body, text)
		size += utf8.RuneCountInString(text)
		before = r.nr
	}
	flush(before)
}
