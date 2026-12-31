package memory

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
)

// A Word file is a set of XML files in a ZIP. It says itself what is a heading, a number, a footnote and what was
// deleted, so nothing is guessed here (docs/adr/0044). It comes from outside: what is unpacked has an end, and what
// a reader of the document does not see is not read.

const (
	longestPart = 50e6  // bytes of one file in the ZIP, unpacked
	longestAll  = 100e6 // of all that is read of it
	deepest     = 200   // elements in each other
)

// Why a document is not read.
var (
	errPassword = errors.New("password")
	errBroken   = errors.New("broken")
	errLarge    = errors.New("large")
)

// office is an open Word or Excel file.
type office struct {
	files map[string]*zip.File
	left  int64 // bytes that may still be unpacked
}

func openOffice(content []byte) (*office, error) {
	if bytes.HasPrefix(content, []byte("\xD0\xCF\x11\xE0")) { // so begins one that is locked, and one of before 2007
		return nil, errPassword
	}
	z, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, errBroken
	}
	o := &office{files: map[string]*zip.File{}, left: longestAll}
	for _, f := range z.File {
		o.files[strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(f.Name, `\`, "/")), "/")] = f
	}
	return o, nil
}

// part gives a file of it, nil when it is not there.
func (o *office) part(name string) ([]byte, error) {
	f := o.files[strings.TrimPrefix(name, "/")]
	if f == nil {
		return nil, nil
	}
	r, err := f.Open()
	if err != nil {
		return nil, errBroken
	}
	defer r.Close()
	most := min(o.left, longestPart)
	b, err := io.ReadAll(io.LimitReader(r, most+1))
	if err != nil {
		return nil, errBroken
	}
	if int64(len(b)) > most {
		return nil, errLarge
	}
	o.left -= int64(len(b))
	return b, nil
}

// node is an element of XML, by its name without the space of names.
type node struct {
	name string
	attr map[string]string
	kids []*node
	text string // of a node without a name
}

func (n *node) get(names ...string) *node {
	for _, name := range names {
		if n == nil {
			return nil
		}
		i := slices.IndexFunc(n.kids, func(k *node) bool { return k.name == name })
		if i < 0 {
			return nil
		}
		n = n.kids[i]
	}
	return n
}

func (n *node) val(names ...string) string {
	if n = n.get(names...); n == nil {
		return ""
	}
	return n.attr["val"]
}

// on is a switch: <w:b/> and <w:b w:val="1"/> are on.
func (n *node) on(names ...string) bool {
	if n = n.get(names...); n == nil {
		return false
	}
	return !slices.Contains([]string{"0", "false", "off", "none"}, n.attr["val"])
}

// eachElement gives the elements with one of these names to do, one after the other, and keeps none of them.
func eachElement(content []byte, names []string, do func(*node) error) error {
	d := xml.NewDecoder(bytes.NewReader(content))
	for {
		t, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return errBroken
		}
		if e, is := t.(xml.StartElement); is && slices.Contains(names, e.Name.Local) {
			n, err := element(d, e, 0)
			if err != nil {
				return err
			}
			if err := do(n); err != nil {
				return err
			}
		}
	}
}

func element(d *xml.Decoder, e xml.StartElement, deep int) (*node, error) {
	if deep > deepest {
		return nil, errBroken
	}
	n := &node{name: e.Name.Local}
	for _, a := range e.Attr {
		if n.attr == nil {
			n.attr = make(map[string]string, len(e.Attr))
		}
		if a.Name.Space != "xmlns" {
			n.attr[a.Name.Local] = a.Value
		}
	}
	for {
		t, err := d.Token()
		if err != nil {
			return nil, errBroken
		}
		switch t := t.(type) {
		case xml.StartElement:
			k, err := element(d, t, deep+1)
			if err != nil {
				return nil, err
			}
			n.kids = append(n.kids, k)
		case xml.CharData:
			if n.name == "t" || n.name == "v" {
				n.text += string(t)
			}
		case xml.EndElement:
			return n, nil
		}
	}
}

// links are what the parts of a part are called in it.
func (o *office) links(of string) (map[string]string, error) {
	b, err := o.part(path.Join(path.Dir(of), "_rels", path.Base(of)+".rels"))
	if err != nil {
		return nil, err
	}
	all := map[string]string{}
	return all, eachElement(b, []string{"Relationship"}, func(n *node) error {
		to := n.attr["Target"]
		if n.attr["TargetMode"] != "External" {
			if strings.HasPrefix(to, "/") {
				to = strings.TrimPrefix(to, "/")
			} else {
				to = path.Join(path.Dir(of), to)
			}
		}
		all[n.attr["Id"]] = to
		return nil
	})
}

type wordReader struct {
	*office
	styles  map[string]*wordStyle
	lists   map[string]string // the number of a list, and its kind
	kinds   map[string]map[int]*wordLevel
	restart map[string]map[int]int // of a list: where its levels begin again
	counts  map[string][]int       // by the kind: what was counted last at each level
	begun   map[string]bool
	links   map[string]string
	notes   map[string]string // footnotes, by their address
	noted   []string          // those of the paragraph that is read
	boxes   []*node           // texts beside it
	blocks  []block
	title   string
	left    left
}

type wordStyle struct {
	name, on, list string
	level, outline int // -1 for none
	hidden, table  bool
}

// wordLevel is how one level of a list is numbered.
type wordLevel struct {
	start         int
	format, text  string
	style         string
	again         int // it begins again after this level, 0 for never and -1 for each above
	western, none bool
}

// word reads a Word file.
func word(content []byte) (reading, error) {
	o, err := openOffice(content)
	if err != nil {
		return reading{}, err
	}
	main := "word/document.xml"
	if root, err := o.links("."); err == nil { // it can have another name
		for _, to := range root {
			if strings.HasSuffix(to, "document.xml") || strings.HasSuffix(to, "document2.xml") {
				main = to
			}
		}
	}
	w := &wordReader{office: o, styles: map[string]*wordStyle{}, lists: map[string]string{}, kinds: map[string]map[int]*wordLevel{}, restart: map[string]map[int]int{}, counts: map[string][]int{}, begun: map[string]bool{}, notes: map[string]string{}, left: left{}}
	text, err := o.part(main)
	if err != nil {
		return reading{}, err
	}
	if text == nil {
		return reading{}, errBroken
	}
	if w.links, err = o.links(main); err != nil {
		return reading{}, err
	}
	in := path.Dir(main)
	for _, step := range []struct {
		part  string
		names []string
		do    func(*node) error
	}{
		{"styles.xml", []string{"style"}, w.style},
		{"numbering.xml", []string{"abstractNum", "num"}, w.list},
		{"footnotes.xml", []string{"footnote"}, w.note},
		{"endnotes.xml", []string{"endnote"}, w.note},
	} {
		b, err := o.part(path.Join(in, step.part))
		if err == nil {
			err = eachElement(b, step.names, step.do)
		}
		if err != nil {
			return reading{}, err
		}
	}
	if b, err := o.part(path.Join(in, "comments.xml")); err == nil && b != nil {
		_ = eachElement(b, []string{"comment"}, func(*node) error { w.left["comments"]++; return nil })
	}
	// One after the other, so that a long document is never in the memory as a whole.
	if err := eachElement(text, []string{"p", "tbl", "sdt"}, func(n *node) error { w.all(&node{kids: []*node{n}}, false); return nil }); err != nil {
		return reading{}, err
	}
	if w.title == "" { // what the properties of the file call it is mostly the name of a template
		for _, b := range w.blocks {
			if b.depth > 0 {
				w.title = plain(b.text)
				break
			}
		}
	}
	return reading{title: w.title, pieces: assemble(w.blocks), left: w.left}, nil
}

func (w *wordReader) style(n *node) error {
	s := &wordStyle{name: strings.ToLower(n.val("name")), on: n.val("basedOn"), list: n.val("pPr", "numPr", "numId"), level: -1, outline: -1, hidden: n.on("rPr", "vanish"), table: n.attr["type"] == "table"}
	if v, err := strconv.Atoi(n.val("pPr", "outlineLvl")); err == nil && v < 9 {
		s.outline = v
	}
	if v, err := strconv.Atoi(n.val("pPr", "numPr", "ilvl")); err == nil {
		s.level = v
	}
	if d, is := strings.CutPrefix(s.name, "heading "); is && s.outline < 0 {
		if v, err := strconv.Atoi(d); err == nil && v > 0 && v < 10 {
			s.outline = v - 1
		}
	}
	w.styles[n.attr["styleId"]] = s
	return nil
}

// from goes over a style and those that it is based on.
func (w *wordReader) from(style string, do func(id string, s *wordStyle) bool) {
	for range 20 {
		s := w.styles[style]
		if s == nil || do(style, s) {
			return
		}
		style = s.on
	}
}

func (w *wordReader) list(n *node) error {
	if n.name == "num" {
		id := n.attr["numId"]
		w.lists[id] = n.val("abstractNumId")
		for _, k := range n.kids {
			if k.name != "lvlOverride" {
				continue
			}
			level, _ := strconv.Atoi(k.attr["ilvl"])
			if v, err := strconv.Atoi(k.val("startOverride")); err == nil {
				if w.restart[id] == nil {
					w.restart[id] = map[int]int{}
				}
				w.restart[id][level] = v
			}
		}
		return nil
	}
	levels := map[int]*wordLevel{}
	for _, k := range n.kids {
		if k.name != "lvl" {
			continue
		}
		at, _ := strconv.Atoi(k.attr["ilvl"])
		l := &wordLevel{start: 1, format: k.val("numFmt"), text: k.val("lvlText"), style: k.val("pStyle"), again: -1, western: k.on("isLgl")}
		if v, err := strconv.Atoi(k.val("start")); err == nil {
			l.start = v
		}
		if v, err := strconv.Atoi(k.val("lvlRestart")); err == nil {
			l.again = v
		}
		levels[at] = l
	}
	w.kinds[n.attr["abstractNumId"]] = levels
	return nil
}

func (w *wordReader) note(n *node) error {
	if n.attr["type"] != "" { // the line above the notes
		return nil
	}
	var all []string
	for _, p := range n.kids {
		if p.name == "p" {
			if text := w.words(p, "", true); text != "" {
				all = append(all, text)
			}
		}
	}
	w.notes[n.name+n.attr["id"]] = strings.Join(all, " ")
	w.boxes, w.noted = nil, nil
	return nil
}

// all reads what stands in the body, in a cell or in a text beside.
func (w *wordReader) all(n *node, shaded bool) {
	for _, k := range n.kids {
		switch k.name {
		case "p":
			w.paragraph(k, shaded)
		case "tbl":
			w.table(k)
		case "sdt":
			if g := k.get("sdtPr", "docPartObj", "docPartGallery"); g != nil && strings.Contains(strings.ToLower(g.attr["val"]), "contents") {
				continue // the table of contents says again what comes
			}
			if c := k.get("sdtContent"); c != nil {
				w.all(c, shaded)
			}
		case "ins", "moveTo", "customXml", "smartTag", "AlternateContent", "Choice":
			w.all(k, shaded)
		}
	}
}

func (w *wordReader) paragraph(n *node, shaded bool) {
	style, depth, name := n.val("pPr", "pStyle"), 0, ""
	if s := w.styles[style]; s != nil {
		name = s.name
	}
	if strings.HasPrefix(name, "toc ") || strings.HasPrefix(name, "toa ") || name == "table of figures" {
		return // it says again what comes
	}
	if name == "title" {
		depth = 1
	}
	w.from(style, func(_ string, s *wordStyle) bool {
		if s.outline >= 0 && depth == 0 {
			depth = min(s.outline+1, 6)
		}
		return depth > 0
	})
	if v, err := strconv.Atoi(n.val("pPr", "outlineLvl")); err == nil {
		if depth = 0; v < 9 {
			depth = min(v+1, 6)
		}
	}
	text := w.words(n, style, shaded || shade(n.get("pPr", "shd")))
	noted, boxes := w.noted, w.boxes
	w.noted, w.boxes = nil, nil
	number := ""
	if text != "" || n.get("pPr", "numPr") != nil {
		number = w.number(n, style)
	}
	if text != "" {
		if number != "" {
			text = number + " " + text
		}
		for _, note := range noted {
			text += "\n" + note
		}
		if depth > 0 {
			text = strings.ReplaceAll(text, "\n", " ")
			if w.title == "" && name == "title" {
				w.title = plain(text)
			}
		}
		w.blocks = append(w.blocks, block{text: text, depth: depth})
	}
	for _, b := range boxes {
		w.all(b, true)
	}
}

func shade(n *node) bool {
	if n == nil {
		return false
	}
	fill := strings.ToLower(n.attr["fill"])
	return fill != "" && fill != "auto" && fill != "ffffff"
}

// words are what somebody reads of a paragraph.
func (w *wordReader) words(p *node, style string, shaded bool) string {
	unseen := false
	w.from(style, func(_ string, s *wordStyle) bool { unseen = unseen || s.hidden; return unseen })
	var b strings.Builder
	var read func(n *node, deep int)
	read = func(n *node, deep int) {
		for _, k := range n.kids {
			switch k.name {
			case "del", "moveFrom":
				w.left["changes"]++
			case "ins", "moveTo":
				if n.name != "rPr" {
					w.left["changes"]++
				}
				read(k, deep)
			case "pPr", "rPr", "instrText", "delText", "Fallback":
			case "hyperlink":
				to := w.links[k.attr["id"]]
				before := b.Len()
				read(k, deep)
				if text := b.String()[before:]; leads(to) && strings.TrimSpace(text) != "" {
					was := b.String()[:before]
					b.Reset()
					b.WriteString(was + "[" + strings.NewReplacer("[", "(", "]", ")").Replace(strings.TrimSpace(text)) + "](" + strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29").Replace(to) + ")")
				}
			case "r":
				if r := k.get("rPr"); r != nil || unseen {
					small, _ := strconv.Atoi(r.val("sz"))
					style := r.val("rStyle")
					hidden := unseen && !(r.get("vanish") != nil && !r.on("vanish")) || r.on("vanish") || small > 0 && small <= 3 ||
						strings.EqualFold(r.val("color"), "FFFFFF") && !shaded && !shade(r.get("shd")) && r.get("highlight") == nil
					w.from(style, func(_ string, s *wordStyle) bool { hidden = hidden || s.hidden; return hidden })
					if hidden {
						if strings.TrimSpace(textOf(k)) != "" {
							w.left["hidden"]++
						}
						continue
					}
				}
				read(k, deep)
			case "t":
				b.WriteString(k.text)
			case "tab", "ptab":
				b.WriteString(" ")
			case "br", "cr":
				b.WriteString(lineBreak)
			case "noBreakHyphen":
				b.WriteString("-")
			case "footnoteReference", "endnoteReference":
				if note := w.notes[strings.TrimSuffix(k.name, "Reference")+k.attr["id"]]; note != "" {
					n := len(w.noted) + 1
					fmt.Fprintf(&b, " (note %d)", n)
					w.noted = append(w.noted, fmt.Sprintf("(note %d: %s)", n, note))
				}
			case "drawing", "pict", "object":
				if box := find(k, "txbxContent"); box != nil {
					w.boxes = append(w.boxes, box)
					continue
				}
				if about := find(k, "docPr"); about != nil && about.attr["descr"] != "" {
					b.WriteString(" " + about.attr["descr"] + " ")
				}
				w.left["pictures"]++
			default: // sdt, smartTag, oMath: what is in them
				if deep < deepest {
					read(k, deep+1)
				}
			}
		}
	}
	read(p, 0)
	return oneLine(clean(b.String()))
}

func textOf(n *node) string {
	if n.name == "t" {
		return n.text
	}
	var b strings.Builder
	for _, k := range n.kids {
		b.WriteString(textOf(k))
	}
	return b.String()
}

func find(n *node, name string) *node {
	for _, k := range n.kids {
		if k.name == "Fallback" {
			continue
		}
		if k.name == name {
			return k
		}
		if f := find(k, name); f != nil {
			return f
		}
	}
	return nil
}

// number is the one that Word puts before a paragraph, counted as Word does.
func (w *wordReader) number(n *node, style string) string {
	list, level := n.val("pPr", "numPr", "numId"), -1
	if v, err := strconv.Atoi(n.val("pPr", "numPr", "ilvl")); err == nil {
		level = v
	}
	if list == "" { // it has that of its style, and a style can say only which level of a list that is
		w.from(style, func(_ string, s *wordStyle) bool { list = s.list; return list != "" })
		for at, l := range w.kinds[w.lists[list]] {
			if l.style == style && level < 0 {
				level = at
			}
		}
		if level < 0 {
			w.from(style, func(_ string, s *wordStyle) bool { level = s.level; return level >= 0 })
		}
	}
	level = max(level, 0)
	kind, is := w.lists[list]
	levels := w.kinds[kind]
	if !is || list == "0" || levels[level] == nil || level > 8 {
		return ""
	}
	count := w.counts[kind]
	if count == nil {
		count = make([]int, 9)
		for i := range count {
			count[i] = -1 // not counted yet
		}
	}
	if !w.begun[list] {
		w.begun[list] = true
		for at, start := range w.restart[list] {
			if at < 9 {
				count[at] = start - 1
				for deeper := at + 1; deeper < 9; deeper++ {
					count[deeper] = -1
				}
			}
		}
	}
	for at := range level {
		if count[at] < 0 && levels[at] != nil { // "1.1" without a "1" before it
			count[at] = levels[at].start
		}
	}
	if count[level] < 0 {
		count[level] = levels[level].start
	} else {
		count[level]++
	}
	for deeper := level + 1; deeper < 9; deeper++ {
		if l := levels[deeper]; l == nil || l.again < 0 || l.again > level {
			count[deeper] = -1
		}
	}
	w.counts[kind] = count
	l := levels[level]
	if l.format == "bullet" {
		return "-"
	}
	text := l.text
	for at := range level + 1 {
		if part := levels[at]; part != nil {
			format := part.format
			if l.western {
				format = "decimal"
			}
			text = strings.ReplaceAll(text, "%"+strconv.Itoa(at+1), numbered(count[at], format))
		}
	}
	return strings.TrimSpace(text)
}

var (
	arabicAlphabet = []rune("أبتثجحخدذرزسشصضطظعغفقكلمنهوي")
	arabicAbjad    = []rune("أبجدهوزحطيكلمنسعفصقرشتثخذضظغ")
)

// numbered writes a number as a list in Word does.
func numbered(n int, format string) string {
	letters := func(all []rune) string {
		if n < 1 {
			return ""
		}
		return strings.Repeat(string(all[(n-1)%len(all)]), (n-1)/len(all)+1)
	}
	switch format {
	case "none":
		return ""
	case "lowerLetter":
		return letters([]rune("abcdefghijklmnopqrstuvwxyz"))
	case "upperLetter":
		return letters([]rune("ABCDEFGHIJKLMNOPQRSTUVWXYZ"))
	case "lowerRoman":
		return strings.ToLower(romanOf(n))
	case "upperRoman":
		return romanOf(n)
	case "decimalZero":
		return fmt.Sprintf("%02d", n)
	case "arabicAlpha":
		return letters(arabicAlphabet)
	case "arabicAbjad":
		return letters(arabicAbjad)
	}
	return strconv.Itoa(n)
}

func romanOf(n int) string {
	if n < 1 || n > 3999 {
		return strconv.Itoa(n)
	}
	var b strings.Builder
	for _, r := range []struct {
		n int
		s string
	}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}} {
		for ; n >= r.n; n -= r.n {
			b.WriteString(r.s)
		}
	}
	return b.String()
}

// table reads one as Markdown has it. One that only sets texts beside each other, as contracts in two languages do,
// is read cell by cell.
func (w *wordReader) table(n *node) {
	type cell struct {
		n     *node
		wide  int
		below bool // it goes on from the row above
	}
	var rows [][]cell
	arranges, widest := false, 0
	for _, r := range n.kids {
		if r.name != "tr" || r.get("trPr", "del") != nil || r.on("trPr", "hidden") {
			if r.name == "tr" {
				w.left["hidden"]++
			}
			continue
		}
		var row []cell
		cells := func(in *node) {
			for _, c := range in.kids {
				if c.name != "tc" {
					continue
				}
				wide, _ := strconv.Atoi(c.val("tcPr", "gridSpan"))
				merge := c.get("tcPr", "vMerge")
				row = append(row, cell{c, max(wide, 1), merge != nil && merge.attr["val"] != "restart"})
				paragraphs, clause := 0, false
				for _, p := range c.kids {
					text := textOf(p)
					if arranges = arranges || p.name == "tbl"; p.name != "p" || strings.TrimSpace(text) == "" {
						continue
					}
					paragraphs++
					if m, is := markOf(text, false); is && m.level <= articleLevel { // a whole one, and not its number or a price
						clause = clause || paragraphs > 1 || len(strings.Fields(m.rest)) > 3
					}
				}
				arranges = arranges || clause || paragraphs > 6
			}
		}
		cells(r)
		for _, k := range r.kids {
			if k.name == "sdt" {
				if c := k.get("sdtContent"); c != nil {
					cells(c)
				}
			}
		}
		if len(row) > 0 {
			rows = append(rows, row)
			widest = max(widest, len(row))
		}
	}
	texts := make([][]string, len(rows))
	for i, row := range rows {
		for _, c := range row {
			texts[i] = append(texts[i], strings.TrimSpace(textOf(c.n)))
		}
	}
	if arranges || widest < 2 || isList(texts) {
		from := len(w.blocks)
		defer func() { w.blocks = withNumbers(w.blocks, from) }()
		for _, row := range rows {
			for _, c := range row {
				if !c.below {
					w.all(c.n, true)
				}
			}
		}
		return
	}
	var b strings.Builder
	var notes []string
	for i, row := range rows {
		var texts []string
		for _, c := range row {
			var all []string
			for _, p := range c.n.kids {
				if p.name == "p" && !c.below {
					text := w.words(p, p.val("pPr", "pStyle"), true)
					if number := w.number(p, p.val("pPr", "pStyle")); number != "" && text != "" {
						text = number + " " + text
					}
					notes = append(notes, w.noted...)
					w.noted, w.boxes = nil, nil
					if text != "" {
						all = append(all, text)
					}
				}
			}
			texts = append(texts, strings.NewReplacer("|", "/", "\n", " ").Replace(strings.Join(all, " ")))
			for range c.wide - 1 {
				texts = append(texts, "")
			}
		}
		if strings.Join(texts, "") == "" {
			continue
		}
		b.WriteString("| " + strings.Join(texts, " | ") + " |\n")
		if i == 0 {
			b.WriteString("|" + strings.Repeat("---|", len(texts)) + "\n")
		}
	}
	if text := strings.TrimSpace(b.String() + strings.Join(notes, "\n")); text != "" {
		w.blocks = append(w.blocks, block{text: text, table: true})
	}
}
