package memory

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The address of a clause (docs/adr/0044): "7.3 (b)" of a contract is art_7__para_3__point_b, whatever file it is
// in. What begins a clause is read from its first words. The number stays in the text as it is printed.

// The levels of a text with clauses, from the outside. What lies deeper than a point is an item.
const (
	annexLevel = iota + 1
	partLevel
	titleLevel
	chapterLevel
	sectionLevel
	articleLevel
	sectionInArticle // "Article II, Section 1"
	paraLevel
	pointLevel
)

var levelNames = []string{"", "annex", "part", "title", "chp", "sec", "art", "sec", "para", "point"}

func levelName(level int) string {
	if level < len(levelNames) {
		return levelNames[level]
	}
	return "item"
}

// The words that name a level, in English, German, Turkish and Arabic. Whole words, without the case.
var levelWords = map[string]int{
	"annex": annexLevel, "appendix": annexLevel, "schedule": annexLevel, "exhibit": annexLevel, "anhang": annexLevel, "anlage": annexLevel, "ek": annexLevel, "الملحق": annexLevel, "ملحق": annexLevel,
	"part": partLevel, "teil": partLevel, "kısım": partLevel, "الجزء": partLevel, "الباب": partLevel,
	"title": titleLevel, "titel": titleLevel,
	"chapter": chapterLevel, "kapitel": chapterLevel, "bölüm": chapterLevel, "الفصل": chapterLevel,
	"section": sectionLevel, "sec.": sectionLevel, "abschnitt": sectionLevel,
	"article": articleLevel, "art.": articleLevel, "artikel": articleLevel, "madde": articleLevel, "clause": articleLevel, "klausel": articleLevel, "§": articleLevel, "المادة": articleLevel, "مادة": articleLevel, "البند": articleLevel,
}

const (
	aNumber = `\d{1,4}(?:\.\d{1,3})*(?:[a-z]\b)?|[ivxlcdm]{1,7}\b|[a-z]\b`
	inWords = `(?:ال)[\p{Arabic}]+(?:\s+(?:عشرة|عشر|و[\p{Arabic}]+|بعد\s+المائة(?:\s+و[\p{Arabic}]+)?))*`
)

var (
	namedClause = regexp.MustCompile(`(?i)^(annex|appendix|schedule|exhibit|anhang|anlage|ek|الملحق|ملحق|part|teil|kısım|الجزء|الباب|title|titel|chapter|kapitel|bölüm|الفصل|section|sec\.|abschnitt|article|art\.|artikel|madde|clause|klausel|§|المادة|مادة|البند)\s*(?:\(\s*(` + aNumber + `)\s*\)|(` + aNumber + `)|(` + inWords + `))(?:\s*(bis\b|ter\b|quater\b|مكرر))?(.*)$`)
	decimals    = regexp.MustCompile(`^(\d{1,3}(?:\.\d{1,3})+)\.?(?:\s+|$)(.*)$`)
	numberedAs  = regexp.MustCompile(`^(\d{1,3})([.)\-–])\s+(.*)$`)
	ofHeading   = regexp.MustCompile(`^(\d{1,3})\s+(\D.*)$`)
	bracketed   = regexp.MustCompile(`^\(\s*(\d{1,3}[a-z]?)\s*\)\s*(.*)$`)
	lettered    = regexp.MustCompile(`^(?:(\()\s*([A-Za-z]{1,6}|[\x{0621}-\x{064A}]{1,2})\s*\)|([a-z]{1,5})\s*([).])|([\x{0621}-\x{064A}]{1,2})\s*([).\-–]))\s+(.*)$`)
	roman       = regexp.MustCompile(`^[ivxlcdm]+$`)
)

// marker is how a paragraph begins.
type marker struct {
	level int
	ids   []string // "7", "3bis", "b"; of 7.3.1 they are 7, 3, 1
	form  string   // how it is written: "(1)", "a.", "" when a word names it
	rest  string   // what stands behind it
	doubt bool     // it can also be a sentence that only speaks of that clause
}

func (m marker) id() string { return m.ids[0] }

// western gives digits and letters one form: ٣ is 3.
var western = strings.NewReplacer("٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
	"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9", "\u00a0", " ", "\u202f", " ", "\u200f", "", "\u200e", "", "\u0640", "")

// markOf reads the beginning of a paragraph. heading says that the document calls it one.
func markOf(text string, heading bool) (marker, bool) {
	line, below, _ := strings.Cut(text, "\n")
	line = western.Replace(plain(strings.TrimPrefix(line, "- ")))
	if m := namedClause.FindStringSubmatch(line); m != nil {
		return namedMark(m, heading, below != "")
	}
	if m := decimals.FindStringSubmatch(line); m != nil && (strings.ContainsFunc(m[2], unicode.IsLetter) || heading && m[2] == "") { // and not two numbers
		return marker{level: articleLevel, ids: strings.Split(m[1], "."), form: "1.1", rest: m[2]}, true
	}
	if m := numberedAs.FindStringSubmatch(line); m != nil {
		level := paraLevel
		if heading {
			level = articleLevel
		}
		return marker{level: level, ids: []string{m[1]}, form: "1" + m[2], rest: m[3]}, true
	}
	if m := ofHeading.FindStringSubmatch(line); m != nil && heading {
		return marker{level: articleLevel, ids: []string{m[1]}, form: "1", rest: m[2]}, true
	}
	if m := bracketed.FindStringSubmatch(line); m != nil {
		return marker{level: paraLevel, ids: []string{m[1]}, form: "(1)", rest: m[2]}, true
	}
	if m := lettered.FindStringSubmatch(line); m != nil {
		letters, sign := m[2]+m[3]+m[5], m[1]+m[4]+m[6]
		id := strings.ToLower(letters)
		if !roman.MatchString(id) && strings.Trim(id, id[:1]) != "" && id[0] < 0x80 { // (aa) is a point, (see) is a word
			return marker{}, false
		}
		kind := "a"
		if id != letters {
			kind = "A"
		}
		return marker{level: pointLevel, ids: []string{id}, form: sign + kind, rest: m[7]}, true
	}
	return marker{}, false
}

func namedMark(m []string, heading, more bool) (marker, bool) {
	level, id, rest := levelWords[strings.ToLower(m[1])], strings.ToLower(m[2]+m[3]), m[6]
	if m[4] != "" {
		n := arabicOrdinal(m[4])
		if n == 0 {
			return marker{}, false
		}
		id = strconv.Itoa(n)
	}
	if (level == articleLevel || level == sectionLevel) && !strings.ContainsAny(id, "0123456789") && !roman.MatchString(id) {
		return marker{}, false // "Section a"
	}
	begins, doubt := titles(rest, more)
	if !heading && !begins {
		return marker{}, false // "Article 7 applies to ..." speaks of it
	}
	if roman.MatchString(id) && level != annexLevel { // an annex is called I or C, and both are its name
		id = strconv.Itoa(romanNumber(id))
	}
	ids := strings.Split(id, ".")
	if again := strings.ToLower(m[5]); again != "" {
		if again == "مكرر" {
			again = "bis"
		}
		ids[len(ids)-1] += again
	}
	return marker{level: level, ids: ids, rest: strings.TrimLeft(rest, " .:–—-|)"), doubt: doubt && !heading}, true
}

// titles says whether a clause begins with this behind its number, or whether a sentence only speaks of one.
func titles(rest string, more bool) (begins, doubt bool) {
	rest = strings.TrimSpace(rest)
	if rest == "" || strings.ContainsAny(rest[:1], ".:-|") || strings.HasPrefix(rest, "–") || strings.HasPrefix(rest, "—") {
		return true, false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	first, _, _ := strings.Cut(rest, " ")
	switch {
	case unicode.Is(unicode.Arabic, r) && first != "من" && first != "و":
		return true, true
	case unicode.IsUpper(r):
		return true, more || utf8.RuneCountInString(rest) > 120 || strings.HasSuffix(rest, ".") || strings.HasSuffix(rest, ";")
	}
	return false, false
}

func romanNumber(s string) (n int) {
	value := map[byte]int{'i': 1, 'v': 5, 'x': 10, 'l': 50, 'c': 100, 'd': 500, 'm': 1000}
	for i := range len(s) {
		if v := value[s[i]]; i+1 < len(s) && v < value[s[i+1]] {
			n -= v
		} else {
			n += v
		}
	}
	return n
}

// The numbers of articles as Arabic laws write them, without "ال" and with one form of the letters.
var ordinals = map[string]int{
	"اولي": 1, "اول": 1, "حاديه": 1, "حادي": 1, "ثانيه": 2, "ثاني": 2, "ثالثه": 3, "ثالث": 3, "رابعه": 4, "رابع": 4, "خامسه": 5, "خامس": 5, "سادسه": 6, "سادس": 6, "سابعه": 7, "سابع": 7,
	"ثامنه": 8, "ثامن": 8, "تاسعه": 9, "تاسع": 9, "عاشره": 10, "عاشر": 10,
	"عشرون": 20, "عشرين": 20, "ثلاثون": 30, "ثلاثين": 30, "اربعون": 40, "اربعين": 40, "خمسون": 50, "خمسين": 50, "ستون": 60, "ستين": 60, "سبعون": 70, "سبعين": 70, "ثمانون": 80, "ثمانين": 80, "تسعون": 90, "تسعين": 90,
	"مائه": 100, "مئه": 100, "مائتين": 200, "مئتين": 200, "مائتان": 200, "مئتان": 200,
}

var oneForm = strings.NewReplacer("أ", "ا", "إ", "ا", "آ", "ا", "ى", "ي", "ة", "ه")

// arabicOrdinal reads "الخامسة والعشرون بعد المائة", 0 when it is no number.
func arabicOrdinal(text string) (n int) {
	for i, word := range strings.Fields(text) {
		word = oneForm.Replace(word)
		if word == "بعد" {
			continue
		}
		if word == "عشر" || word == "عشره" {
			if n < 1 || n > 9 {
				return 0
			}
			n += 10
			continue
		}
		if i > 0 {
			word = strings.TrimPrefix(word, "و")
		}
		v := ordinals[strings.TrimPrefix(word, "ال")]
		if v == 0 {
			return 0
		}
		n += v
	}
	return n
}

// marksOf reads how each paragraph begins. False when the document has no clauses.
func marksOf(blocks []block) (marks []marker, has bool) {
	marks = make([]marker, len(blocks))
	last := map[int][]string{} // the number before, at each level
	strong, quoted := 0, 0
	for i, b := range blocks {
		if quoted > 0 { // the new text of another document has its numbers, and they are not those of this one
			if quoted--; closes(b.text) {
				quoted = 0
			}
			continue
		}
		if opens(b.text) && !closes(b.text) {
			quoted = 60
			continue
		}
		if b.table || b.note {
			continue
		}
		m, is := markOf(b.text, b.depth > 0)
		if !is || m.doubt && !follows(last[m.level], m.ids) {
			continue
		}
		if marks[i] = m; m.level <= articleLevel {
			last[m.level] = m.ids
			strong++
		}
	}
	return marks, strong > 1
}

func opens(text string) bool {
	return strings.HasPrefix(text, "“") || strings.HasPrefix(text, "„") || strings.HasPrefix(text, "«") || strings.HasPrefix(text, "‘") || strings.HasPrefix(text, `"`)
}

func closes(text string) bool {
	text = strings.TrimRight(text, " .,;:*_")
	for _, sign := range []string{"”", "“", "»", "’", `"`} {
		if strings.HasSuffix(text, sign) && len(text) > len(sign) {
			return true
		}
	}
	return false
}

// follows says whether a number comes after another one: 1 at the beginning, then 2, or 1bis, or 1.1.
func follows(before, ids []string) bool {
	number := func(s string) int { n, _ := strconv.Atoi(strings.TrimRight(s, "abcdefghijklmnopqrstuvwxyz")); return n }
	at := 0
	for at < len(before) && at < len(ids) && before[at] == ids[at] {
		at++
	}
	if at == len(ids) {
		return false
	}
	was := 0
	if at < len(before) {
		was = number(before[at])
	}
	n := number(ids[at])
	return n == was+1 && !slices.ContainsFunc(ids[at+1:], func(id string) bool { return id != "1" }) || n > 0 && n == was && at == len(ids)-1
}

// step is a part of a place.
type step struct {
	level    int
	id, form string
	place    string // the whole one down to here
	depth    int    // when a heading has the number, else 0; -1 until that is known
}

// placer goes through the paragraphs of a document and knows in which clause it is.
type placer struct {
	path   []step
	used   map[string]int
	named  bool // articles are called by a word: a number alone lies in one
	parted bool // or they have parts such as 7.3: a number alone is one
	under  bool // sections are parts of articles, and not the other way round
}

// clauses gives each paragraph its place, nil when the document has no clauses.
func clauses(blocks []block) (places []string, marks []marker) {
	marks, has := marksOf(blocks)
	if !has {
		return nil, nil
	}
	p := &placer{used: map[string]int{}, under: sectionsUnder(blocks, marks)}
	for _, m := range marks {
		p.named = p.named || m.form == "" && (m.level == articleLevel || m.level == sectionLevel)
		p.parted = p.parted || m.form == "1.1"
	}
	romans(marks)
	places = make([]string, len(blocks))
	tables := map[string]int{}
	for i, m := range marks {
		switch b := blocks[i]; {
		case m.level > 0:
			p.enter(m)
			for k := range p.path {
				if p.path[k].depth < 0 {
					p.path[k].depth = b.depth
				}
			}
		case b.depth > 0 && !(i > 0 && marks[i-1].level > 0 && marks[i-1].rest == "" && isTitle(b, m)):
			p.leave(b.depth)
		}
		places[i] = p.place()
		if blocks[i].table {
			tables[places[i]]++
			places[i] = strings.TrimPrefix(fmt.Sprintf("%s__table_%d", places[i], tables[places[i]]), "__")
		}
		if places[i] == "" { // in no clause
			places[i] = counted(i+1, i+1)
		}
	}
	return places, marks
}

// leave ends what a heading without a number ends: "Signatures" is no part of the last clause.
func (p *placer) leave(depth int) {
	for n := len(p.path); n > 0; n-- {
		s := p.path[n-1]
		if s.depth == 0 && s.form == "" || s.depth > 0 && (s.depth < depth || s.depth == depth && s.level < articleLevel) {
			return
		}
		p.path = p.path[:n-1]
	}
}

func (p *placer) place() string {
	if len(p.path) == 0 {
		return ""
	}
	return p.path[len(p.path)-1].place
}

func (p *placer) article() int {
	at := slices.IndexFunc(p.path, func(s step) bool { return s.level == articleLevel })
	if at < 0 && !p.under {
		at = slices.IndexFunc(p.path, func(s step) bool { return s.level == sectionLevel })
	}
	return at
}

func (p *placer) enter(m marker) {
	switch at := p.article(); {
	case m.form == "":
		level := m.level
		if level == sectionLevel && p.under {
			level = sectionInArticle
			if at >= 0 && len(m.ids) == 2 && m.ids[0] == p.path[at].id { // "Section 2.1" of Article II
				m.ids = m.ids[1:]
			}
		}
		p.to(level, m.ids[0], "", len(m.ids) == 1)
		p.parts(m.ids[1:])
	case len(m.ids) > 1:
		if at >= 0 && p.path[at].id == m.ids[0] {
			m.ids = m.ids[1:]
		} else if at < 0 || !p.named {
			p.to(articleLevel, m.ids[0], "", false)
			m.ids = m.ids[1:]
		}
		p.parts(m.ids)
	case m.level == articleLevel && (at < 0 || !p.named), m.level == paraLevel && !p.named && p.parted && m.form == "1.":
		p.to(articleLevel, m.id(), "", true)
	default:
		p.below(max(m.level, paraLevel), m.id(), m.form)
	}
}

// parts goes to 3.1 below the article where it is.
func (p *placer) parts(ids []string) {
	at := p.article()
	for n, id := range ids {
		level, here := paraLevel+n, at+1+n
		if n < len(ids)-1 && here < len(p.path) && p.path[here].level == level && p.path[here].id == id {
			continue // it is in there already
		}
		p.to(level, id, "1.1", n == len(ids)-1)
	}
}

// below goes to a number or a letter. What is written in the same way lies beside each other, and what is written in
// another way lies in the one before.
func (p *placer) below(level int, id, form string) {
	if i := slices.IndexFunc(p.path, func(s step) bool { return s.form == form }); i >= 0 {
		level = p.path[i].level
	} else if n := len(p.path); n > 0 {
		level = max(level, p.path[n-1].level+1)
	}
	p.to(level, id, form, true)
}

// to ends what lies at this level or deeper, and goes in there. stands says that a paragraph begins with it.
func (p *placer) to(level int, id, form string, stands bool) {
	for len(p.path) > 0 && p.path[len(p.path)-1].level >= level {
		p.path = p.path[:len(p.path)-1]
	}
	name, above := levelName(level)+"_"+id, p.place()
	if level == articleLevel { // its number runs through all chapters, but begins again in an annex
		above = ""
		if len(p.path) > 0 && p.path[0].level == annexLevel {
			above = p.path[0].place
		}
	}
	place := strings.TrimPrefix(above+"__"+name, "__")
	if stands {
		if p.used[place]++; p.used[place] > 1 {
			whole := strings.TrimPrefix(p.place()+"__"+name, "__")
			if whole != place {
				p.used[whole]++
			}
			if place = whole; p.used[place] > 1 {
				place = fmt.Sprintf("%s~%d", place, p.used[place])
			}
		}
	}
	p.path = append(p.path, step{level, id, form, place, -1})
}

// sectionsUnder says whether the sections of this document are parts of its articles.
func sectionsUnder(blocks []block, marks []marker) bool {
	for i, m := range marks {
		if m.level != sectionLevel {
			continue
		}
		for j := i - 1; j >= 0 && j >= i-2; j-- {
			if marks[j].level == articleLevel {
				return true
			}
			if marks[j].level != 0 || !isTitle(blocks[j], marks[j]) {
				return false
			}
		}
		return false
	}
	return false
}

// romans finds out of each (i), (v), (x) or (c) whether it is a letter or a Roman number, and gives the numbers a form
// of their own. It is a letter when it comes after the one before it in the alphabet.
func romans(marks []marker) {
	letter, number := map[string]string{}, map[string]string{} // the one before, of each form
	for i := range marks {
		m := &marks[i]
		if m.level != pointLevel {
			if m.level > 0 {
				clear(letter)
				clear(number)
			}
			continue
		}
		id := m.id()
		if !roman.MatchString(id) || isLetter(marks[i:], letter[m.form], number[m.form]) {
			letter[m.form] = id
			delete(number, m.form)
			continue
		}
		number[m.form] = id
		m.form += "i"
	}
}

func isLetter(marks []marker, letter, number string) bool {
	id, form := marks[0].id(), marks[0].form
	switch {
	case len(id) > 1 || number != "" && romanNumber(id) == romanNumber(number)+1:
		return false
	case letter == "":
		return id != "i" // a list can go on from c
	case len(letter) > 1 || id[0] != letter[0]+1:
		return false
	case id != "i":
		return true
	}
	for _, next := range marks[1:] { // after (h) comes (i), and the next one says which it is
		if next.level > 0 {
			return next.form != form || next.id() != "ii"
		}
	}
	return true
}

// within says whether a place is another one or lies in it.
func within(place, in string) bool {
	return place == in || strings.HasPrefix(place, in+"__")
}

// spanOf is the place of paragraphs that follow each other.
func spanOf(places []string) string {
	first, last := places[0], places[len(places)-1]
	if within(last, first) {
		return first
	}
	if from, _ := countedOf(first); from > 0 {
		if _, to := countedOf(last); to > 0 {
			return counted(from, to)
		}
	}
	return first + "-" + last
}

// above are the headings over a passage, each with its depth.
type above struct {
	depths []int
	texts  []string
}

func (a *above) set(depth int, text string) {
	n := len(a.depths)
	for n > 0 && a.depths[n-1] >= depth {
		n--
	}
	a.depths, a.texts = append(a.depths[:n], depth), append(a.texts[:n], text)
}

// assemble puts the paragraphs of a document together to passages, and gives each its place. A passage is a numbered
// paragraph with its points.
func assemble(blocks []block) (all []piece) {
	blocks = withoutList(cutLong(blocks))
	places, marks := clauses(blocks)
	if places == nil {
		return byLength(blocks)
	}
	var heads above
	var parts []Passage
	var says []string // the places of the paragraphs that are no headings
	lead, goesOn, size := "", "", 0
	flush := func() {
		if len(parts) > 0 {
			if len(says) == 0 {
				says = []string{parts[0].Place, parts[len(parts)-1].Place}
			}
			body := make([]string, len(parts))
			for i, p := range parts {
				body[i] = p.Text
			}
			head := strings.Trim(strings.Join(heads.texts, " › ")+" › "+goesOn, " ›")
			all = append(all, piece{place: spanOf(says), head: short(head, mostHead), body: strings.Join(body, "\n\n"), parts: parts})
		}
		parts, says, goesOn, size = nil, nil, "", 0
	}
	for i, b := range blocks {
		m, letters := marks[i], utf8.RuneCountInString(b.text)
		holds := m.level > 0 && m.level <= articleLevel && len(m.ids) == 1
		if len(says) > 0 && (b.depth > 0 || holds || m.level > 0 && m.level <= paraLevel || size+letters > passageSize) {
			flush()
		}
		if b.depth > 0 || holds {
			depth, text := b.depth, plain(strings.TrimPrefix(b.text, "- "))
			if depth == 0 {
				depth = 6 + m.level
			}
			if m.level > 0 && m.rest == "" && i+1 < len(blocks) && isTitle(blocks[i+1], marks[i+1]) {
				text += " " + plain(blocks[i+1].text)
			}
			heads.set(depth, short(text, 160))
			lead = ""
		} else if m.level > 0 && m.level <= paraLevel {
			lead = b.text
		} else if len(parts) == 0 && m.level > paraLevel { // points without the sentence that they end
			goesOn = short(plain(lead), 160)
		}
		text := b.text
		if b.depth > 0 {
			text = strings.Repeat("#", b.depth) + " " + text
		}
		parts = append(parts, Passage{Place: places[i], Text: text, Page: b.page})
		size += letters
		if b.depth == 0 && !(m.level > 0 && m.rest == "") && !(i > 0 && marks[i-1].level > 0 && marks[i-1].rest == "" && isTitle(b, m)) {
			says = append(says, places[i])
		}
	}
	flush()
	return all
}

// withoutList leaves out a list of contents: many short paragraphs one after the other, and each begins a paragraph once
// more further down, there with its text. An address belongs to that one. A list that is not called so and has no numbers
// can be a sentence of its own ("these breads:"), and stays.
func withoutList(blocks []block) []block {
	const many, longest = 5, 30 // entries, and the words of one
	words := func(b block) []string {
		if b.table {
			return nil
		}
		text := strings.ToLower(ofLink.ReplaceAllString(b.text, "$1"))
		return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	last := map[string]int{} // the last paragraph that begins with these words
	entries := make([]string, len(blocks))
	for i, b := range blocks {
		all := words(b)
		if len(all) <= longest && !strings.ContainsAny(lastOf(b.text), ".;:") {
			entries[i] = strings.Join(all, " ")
		}
		if i+1 < len(blocks) && len(all) < longest { // "Article 5", and its title below it
			all = append(all, words(blocks[i+1])...)
		}
		begin := ""
		for _, w := range all[:min(len(all), longest)] {
			begin = strings.TrimSpace(begin + " " + w)
			last[begin] = i
		}
	}
	later := func(i int) int { // where the entry stands with its text, 0 when it is none
		if i >= len(blocks) || entries[i] == "" {
			return 0
		}
		at := last[entries[i]]
		if i > 0 && entries[i-1] != "" {
			at = max(at, last[entries[i-1]+" "+entries[i]])
		}
		if at <= i {
			return 0
		}
		return at
	}
	numbered := func(all []block) (n int) {
		for _, b := range all {
			if m, is := markOf(b.text, b.depth > 0); is && m.level != pointLevel {
				n++
			}
		}
		return n
	}
	var out []block
	for i := 0; i < len(blocks); {
		to, leads := i, map[int]bool{} // where the entries lead
		var only []block               // what stands only here
		for missing := 0; to == i || to < later(i); {
			if at := later(to); at > 0 {
				leads[at] = true
				to++
				continue
			}
			next := to + 1 // "Article 31" and "(repealed)" stand nowhere else
			for next < min(to+2, len(blocks)) && entries[next] != "" && later(next) == 0 {
				next++
			}
			if later(next) == 0 || entries[to] == "" || 10*missing >= to-i {
				break
			}
			only = append(only, blocks[to:next]...)
			to, missing = next, missing+1
		}
		if n := len(leads); n >= many && later(to-1)-later(i) >= 2*n &&
			(3*numbered(blocks[i:to]) >= n || i > 0 && ofContents.MatchString(plain(blocks[i-1].text))) {
			out = append(out, only...)
			i = to
			continue
		}
		out = append(out, blocks[i])
		i++
	}
	return out
}

var ofContents = regexp.MustCompile(`(?i)^(?:(?:table of )?contents|inhalt(?:sverzeichnis|sübersicht)?|içindekiler|sommaire|table des matières|índice|indice|(?:قائمة )?المحتويات|فهرس(?: المحتويات)?|الفهرس):?$`)

var ofLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

// isTitle is a short line without a number and without an end: the title that stands under "Article 6".
func isTitle(b block, m marker) bool {
	return m.level == 0 && !b.table && utf8.RuneCountInString(b.text) <= 160 && !strings.Contains(b.text, "\n") && !strings.ContainsAny(lastOf(b.text), ".;:,!?؛،؟")
}

func lastOf(text string) string {
	r, n := utf8.DecodeLastRuneInString(strings.TrimRight(text, " *_”“»’\")"))
	if n == 0 {
		return " "
	}
	return string(r)
}
