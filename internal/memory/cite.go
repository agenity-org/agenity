package memory

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/stores"
)

// How documents belong together, by rules (docs/adr/0044): the clause that a text cites, the name that a document
// has and by which others call it, the terms that it defines, the companies and contracts that it names. A rule that
// cannot say whose clause is meant says nothing.

// Relations of documents.
const (
	Amends  = "amends"
	Defines = "defines"     // a term
	Names   = "names"       // a company
	Called  = stores.Called // the document itself has this name
)

// Name is what a text calls something by: a law, a contract, a company. Which document has it is found when somebody
// asks, so it does not matter which of them came first. Term is a word with a meaning of its own.
const (
	Name = "name"
	Term = "term"
)

// re is a pattern in which \s is also a space that does not break and \d a digit of any of our scripts. Neither
// stands inside of [...].
func re(pattern string) *regexp.Regexp {
	return regexp.MustCompile(strings.NewReplacer(`\s`, `[\s\x{A0}\x{202F}]`, `\d`, `[0-9٠-٩۰-۹]`).Replace(pattern))
}

var (
	lawOfUnion = re(`(?i)\b(?:(?:Implementing|Delegated)\s+)?(?:Regulation|Directive|Decision|(?:Durchführungs)?Verordnung|Richtlinie)\s*(?:\((EU|EC|EG|EEC|EWG|Euratom)\)\s*)?(?:No\.?\s*|Nr\.?\s*)?(\d{2,4}/\d{1,4})(?:/(?:EU|EC|EG|EEC|EWG))?`)
	arabicLaw  = re(`(قانون|القانون|مرسوم|المرسوم|قرار|القرار|نظام|النظام|لائحة|اللائحة)(?:\s+[\p{Arabic}]+){0,4}?\s+رقم\s*\(?\s*(?:م\s*/\s*)?(\d{1,5})\s*\)?\s*(?:لسنة|لعام|سنة|/)\s*\(?\s*(\d{4})`)
	turkishLaw = re(`(\d{3,5})\s+sayılı\s+(?:[A-ZÇĞİÖŞÜ][\p{L}]*\s+){0,8}(?:Kanun|Yönetmelik|Kararname)[\p{L}]*`)
	englishAct = re(`\b((?:[A-Z][\w’'-]+\s+)(?:(?:and|of|the|for|\([A-Z][\w ]+\)|[A-Z][\w’'-]+)\s+){0,6}?(?:Act|Code|Law))\s+(?:of\s+)?(\d{4})\b`)
	contractNr = re(`(?i)\b(?:contract|agreement|order|offer|quotation|tender|invoice|vertrag|auftrag|bestellung|angebot|rechnung|sözleşme|sipariş|teklif|fatura)s?\s*(?:no\.?|number|nr\.?|nummer|#)(?:\s|[|:])*([A-Z0-9][\w./-]*\d[\w/-]*)`)
	arabicNr   = re(`(?:عقد|العقد|اتفاقية|الاتفاقية|طلب|فاتورة|الفاتورة|مناقصة|المناقصة|عرض)\s+رقم(?:\s|[|:])*\(?\s*([A-Za-z0-9٠-٩][\w./٠-٩-]*[0-9٠-٩][\w/٠-٩-]*)`)
	company    = re(`((?:[\p{Lu}0-9][\p{L}\p{M}0-9&.’'+-]*\s+(?:(?:&|und|and|ve|of|for|de|der)\s+)?){1,6}?)(GmbH\s*&\s*Co\.?\s*KG|GmbH|gGmbH|mbH|AG|KGaA|KG|OHG|e\.V\.|SE|S\.A\.R\.L\.|SARL|SAS|S\.A\.O\.G\.?|S\.A\.O\.C\.?|SAOG|SAOC|SPC|S\.A\.|S\.p\.A\.|B\.V\.|N\.V\.|Ltd\.?\s*Şti\.?|A\.\s?Ş\.|Limited|Ltd\.?|L\.L\.C\.?|LLC|LLP|Inc\.?|Corporation|Corp\.|PLC|plc|Pty\.?\s*Ltd\.?)(?:\s|[,;:.)“”"'’|\]]|$)`)
	arabicFirm = re(`شركة\s+((?:[\p{Arabic}]+\s+){1,7}?)\(?(ش\s?\.?\s?م\s?\.?\s?م|ذ\s?\.?\s?م\s?\.?\s?م|ش\s?\.?\s?م\s?\.?\s?ع|المحدودة)`)

	docNoun   = `(?:Agreement|Contract|Lease|Terms|Terms and Conditions|Conditions|Policy|Statement of Work|Handbook|Guidelines?|Code|Charter|Bylaws|Offer|Regulation|Rules|Plan|Protocol|Manual)`
	inQuotes  = regexp.MustCompile(`[“„«]([^“”„»«\n]{4,120})[”“»]|"([^"\n]{4,120})"`)
	hasNoun   = regexp.MustCompile(`(?i)\b(?:agreement|contract|lease|terms|conditions|policy|statement of work|handbook|guidelines?|code|charter|bylaws|offer|regulation|act|law|directive|rules|plan|protocol|manual|minutes|\p{L}*vertrag\p{L}*|\p{L}*vereinbarung|\p{L}*bedingungen|\p{L}*ordnung|\p{L}*gesetz\p{L}*|\p{L}*richtlinie|\p{L}*satzung|sözleşme\p{L}*|kanun\p{L}*|yönetmeli\p{L}*|şartname\p{L}*)\b|عقد|اتفاقية|قانون|لائحة|نظام|شروط|سياسة|محضر`)
	byItsName = re(`\b[Tt]he\s+((?:[A-Z][\w’'-]+\s+(?:(?:and|of|for|the)\s+)?){1,6}` + docNoun + `)\b`)
	shortName = regexp.MustCompile(`\(\s*[“"„‘]?([A-ZÄÖÜ][A-Za-zÄÖÜäöü-]{1,14})[”"“’]?\s*\)`)

	amending = re(`(?i)(?:\bamend(?:s|ing|ment(?:\s+(?:no\.?\s*)?[\w.-]+)?(?:\s+to)?)|\baddendum(?:\s+(?:no\.?\s*)?[\w.-]+)?\s+to|\bnachtrag(?:\s+(?:nr\.?\s*)?[\w.-]+)?\s+zu[mr]?|\bänderung(?:\s+de[rs]|\s+zu[mr]?)?|\bzur\s+änderung\s+de[rs]|بتعديل(?:\s+بعض\s+أحكام)?|ملحق(?:\s+رقم\s+\S+)?\s+(?:ل|إلى)|تعديل)\s*(?:the\s+|de[rms]\s+|its\s+)?[“"„«‘]?$`)
	amended  = re(`(?i)^[^.;]{0,60}?\b(?:(?:is|are|shall\s+be|will\s+be)\s+(?:hereby\s+)?(?:amended|replaced|deleted|supplemented|repealed)|(?:wird|werden)\s+(?:[\p{L}]+\s+){0,3}(?:geändert|ersetzt|gestrichen|aufgehoben|ergänzt))|^[^.]{0,80}?(?:değiştirilmiştir|yürürlükten\s+kaldırılmıştır)`)
	amendAr  = re(`(?:يستبدل|تستبدل|يعدل|يُعدل|تعدل|تُعدل|يلغى|تلغى|تضاف|يضاف)(?:\s+(?:بنص|نص|إلى))?\s*$`)

	means   = regexp.MustCompile(`(?i)^\s*(?:\([^)]{0,80}\)\s*)?(?:means?\b|shall\s+mean\b|has\s+the\s+meaning\b|have\s+the\s+meaning\b|bezeichnet\b|bedeutet\b|heißt\b|ifade eder|يقصد|تعني|يعني)`)
	herein  = re(`(?i)\((?:[^()“"„«]{0,60}\s)?[“"„«]([^“”"„»«]{2,50})[”"“»]\s*\)`)
	defined = regexp.MustCompile(`(?i)\b(?:definitions?|interpretation|defined terms|begriffsbestimmungen|definitionen|begriffe|tanımlar)\b|تعريفات|التعاريف|يقصد`)
	ofTerm  = regexp.MustCompile(`^[^\p{L}]*(\p{L}[^:.;,،“”"|]{1,50}):\s+\p{L}`)
)

// calls is a name that stands in a text.
type calls struct {
	from, to int
	key      string  // the same for each way to write it
	rule     string  // number, title, company or link
	at       Address // of a link: where it leads
}

func (c calls) address() Address {
	if c.at.Name != "" {
		return c.at
	}
	return Address{Kind: Name, Name: c.key}
}

// digits are those of a number as it is counted: ٣ is 3.
func digits(s string) string { return western.Replace(s) }

func oneSpace(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\u00a0", " ")), " ")
}

// titleKey is a title as others call it.
func titleKey(title string) string {
	key := strings.ToLower(oneSpace(plain(title)))
	key = strings.TrimPrefix(key, "the ")
	return strings.Trim(key, " .,:;“”\"")
}

// calledIn finds the names in a paragraph, from the left. No two of them overlap.
func calledIn(text string) (all []calls) {
	add := func(from, to int, key, rule string) {
		if key != "" && !slices.ContainsFunc(all, func(c calls) bool { return from < c.to && c.from < to }) {
			all = append(all, calls{from: from, to: to, key: key, rule: rule})
		}
	}
	for _, m := range lawOfUnion.FindAllStringSubmatchIndex(text, -1) {
		add(m[0], m[1], "eu "+digits(text[m[4]:m[5]]), "number")
	}
	for _, m := range arabicLaw.FindAllStringSubmatchIndex(text, -1) {
		add(m[0], m[1], strings.TrimPrefix(oneForm.Replace(text[m[2]:m[3]]), "ال")+" "+digits(text[m[4]:m[5]])+"/"+digits(text[m[6]:m[7]]), "number")
	}
	for _, m := range turkishLaw.FindAllStringSubmatchIndex(text, -1) {
		add(m[0], m[1], "tr "+text[m[2]:m[3]], "number")
	}
	for _, m := range englishAct.FindAllStringSubmatchIndex(text, -1) {
		add(m[0], m[1], titleKey(text[m[2]:m[3]])+" "+text[m[4]:m[5]], "number")
	}
	for _, numbers := range []*regexp.Regexp{contractNr, arabicNr} {
		for _, m := range numbers.FindAllStringSubmatchIndex(text, -1) {
			nr := strings.TrimRight(digits(text[m[2]:m[3]]), "./-")
			if len(nr) > 3 { // "Order No. 3" is one of many
				add(m[0], m[2]+len(strings.TrimRight(text[m[2]:m[3]], "./-")), "no. "+strings.ToLower(nr), "number")
			}
		}
	}
	for at := 0; at < len(text); {
		m := company.FindStringSubmatchIndex(text[at:])
		if m == nil {
			break
		}
		from, to := at+m[2], at+m[5]
		name := text[from : at+m[3]]
		for { // "The ACME Bakery GmbH", "Between ACME Bakery GmbH"
			first, rest, more := strings.Cut(name, " ")
			if !more || !slices.Contains([]string{"The", "This", "Between", "And", "With", "By", "To", "From", "For", "Die", "Der", "Das", "Zwischen", "Und", "Firma", "Company", "Of"}, first) {
				break
			}
			from += len(first) + 1 + len(rest) - len(strings.TrimLeft(rest, " "))
			name = strings.TrimLeft(rest, " ")
		}
		if strings.ContainsFunc(name, unicode.IsLetter) {
			add(from, to, companyKey(name, text[at+m[4]:at+m[5]]), "company")
		}
		at = to
	}
	for _, m := range arabicFirm.FindAllStringSubmatchIndex(text, -1) {
		add(m[0], m[1], "شركة "+oneForm.Replace(oneSpace(text[m[2]:m[3]])), "company")
	}
	for _, m := range inQuotes.FindAllStringSubmatchIndex(text, -1) {
		at := 2
		if m[2] < 0 {
			at = 4
		}
		title := text[m[at]:m[at+1]]
		if n := len(strings.Fields(title)); n > 1 && n < 14 && hasNoun.MatchString(title) && !strings.ContainsAny(lastOf(title), ".!?") {
			add(m[at], m[at+1], titleKey(title), "title")
		}
	}
	for _, m := range byItsName.FindAllStringSubmatchIndex(text, -1) {
		add(m[2], m[3], titleKey(text[m[2]:m[3]]), "title")
	}
	slices.SortFunc(all, func(a, b calls) int { return cmp.Compare(a.from, b.from) })
	return all
}

func companyKey(name, form string) string {
	form = strings.ToLower(strings.NewReplacer(".", "", " ", "").Replace(form))
	switch form {
	case "limited":
		form = "ltd"
	case "corporation":
		form = "corp"
	}
	return strings.ToLower(strings.Trim(oneSpace(name), " ,")) + " " + form
}

// labelOf is a name as it is written in a sentence. "" when it does not stand there.
func labelOf(key, sentence string) string {
	for _, c := range calledIn(sentence) {
		if c.key == key {
			return strings.Trim(sentence[c.from:c.to], " ,")
		}
	}
	return ""
}

// The parts of a citation: "Article 6(1)(b)", "§ 5 Abs. 2 Nr. 1", "point (b) of paragraph 1", "المادة (12)".
const (
	number1  = `\d{1,4}(?:\.\d{1,3})*[a-z]?`
	brackets = `(?:\s?\(\s*(?:\d{1,3}[a-z]?|[a-z]{1,4}|[\x{0621}-\x{064A}]{1,2})\s*\))*`
	artWord  = `(?:articles?|arts?\.|artikeln?|clauses?|sections?|secs?\.|klauseln?|ziffern?|ziff\.|madde)`
	artAr    = `(?:[وفبك]?ال|[وف]?لل)(?:مادتين|مادتان|مواد|مادة|بند)`
)

var (
	citedClause  = re(`(?i)(?:\b(` + artWord + `)\s*|(§§?)\s*)(` + number1 + `)(` + brackets + `)`)
	citedArabic  = re(`(` + artAr + `)\s*(?:\(\s*(` + number1 + `)\s*\)|(` + number1 + `)|(` + inWords + `))(?:\s*(مكرر))?`)
	citedTurkish = re(`(?i)\b(\d{1,3})\s?(?:\.|inci|ıncı|uncu|üncü|nci|ncı)\s*madde`)
	citedAnnex   = re(`\b(Annex(?:es)?|Appendix|Schedule|Exhibit|Anlage|Anhang)\s+([IVX]{1,5}|[A-Z]|\d{1,2})\b`)
	andMore      = re(`(?i)^\s*(,|and|or|to|und|oder|bis|sowie|&|–|-|و|أو|إلى)\s*(?:(?:and|or|und|oder)\s+)?\(?(` + number1 + `)\)?(` + brackets + `)`)
	paraWord     = `(?:paragraphs?|paras?\.|absatz|absätze|abs\.|(?:ال|لل)فقرة)`
	pointWord    = `(?:points?|sub-?paragraphs?|letters?|lit\.|litera|buchstaben?|nr\.|nummern?|(?:ال|لل)بند)`
	thenPart     = re(`(?i)^\s*,?\s*(?:in\s+)?(?:` + paraWord + `|` + pointWord + `)\s*\(?\s*(\d{1,3}[a-z]?|[a-z]{1,2}|[\x{0621}-\x{064A}])\s*(?:\)|\b|$)`)
	partOfIt     = re(`(?i)(?:` + paraWord + `|` + pointWord + `)\s*\(?\s*(\d{1,3}[a-z]?|[a-z]{1,2}|[\x{0621}-\x{064A}])\s*\)?\s*(?:of|von|des|in|من|,)\s*(?:the\s+)?$`)
	alone        = re(`(?i)(?:\b(?:paragraph|absatz)|(?:ال|لل)فقرة)\s*\(?\s*(\d{1,3}[a-z]?|[\x{0621}-\x{064A}])\s*(?:\)|\b|$)(` + brackets + `)`)
	inBrackets   = re(`\(\s*(\d{1,3}[a-z]?|[a-z]{1,4}|[\x{0621}-\x{064A}]{1,2})\s*\)`)

	ofThis    = re(`(?i)^\s*,?\s*(?:(?:of|to|in|under)\s+(?:this|these|the\s+present|the\s+(?:agreement|contract|lease|terms|conditions))\b|(?:von\s+)?diese[srnm]?\b|des\s+(?:vorliegenden\s+)?(?:vertrag|mietvertrag)e?s\b|من\s+(?:هذ[اه]|العقد|الاتفاقية)|bu\s)`)
	ofAnother = re(`(?i)^\s*,?\s*(?:of|des|der|vom|von|de[rs]|من|thereof\b)\s*\S`)
	toTheName = re(`(?i)^\s*,?\s*(?:(?:of|to|in|under|from|des|der|dem|vom|von|zum|zur|من|في)\s+)?(?:the\s+|der\s+|des\s+|dem\s+)?[“"„«‘]?\s*$`)
	ofShort   = re(`^\s*(?:(?:of\s+the|of|des|der)\s+)?([A-ZÄÖÜ][A-Za-zÄÖÜäöü]{0,9}[A-Z])\b`)
	fromName  = re(`(?i)^[”"“»’]?\s*(?:\([^()]{0,40}\)\s*)?,?\s*(?:in\s+)?$`)
)

// document is what the rules know of the one that they read, besides its project.
type document struct {
	formal   bool              // no notes of a project, but a contract, a law, a form
	places   []string          // of its clauses, nil when it has none
	of       string            // the name of the one that it amends, "" for none
	shorts   map[string]string // "GDPR" is what it calls another one from here on
	called   []string          // its own names
	says     []paragraphAt     // and where it says each of them
	defining string            // the article that defines terms
}

type paragraphAt struct {
	place, text string
	page        int
}

// documentOf reads what a document says about itself in its title and its first paragraphs.
func documentOf(formal bool, title string, pieces []piece) *document {
	d := &document{formal: formal, shorts: map[string]string{}}
	at := paragraphAt{text: title}
	if len(pieces) > 0 {
		first := byPart(pieces)[0]
		at.place, at.page = first.place, first.page(0)
	}
	call := func(key string) {
		if key != "" && !slices.Contains(d.called, key) {
			d.called, d.says = append(d.called, key), append(d.says, at)
		}
	}
	if n := len(strings.Fields(title)); n > 0 && n < 14 && (formal || hasNoun.MatchString(title)) {
		call(titleKey(title))
	}
	for _, m := range shortName.FindAllStringSubmatch(title, -1) {
		if !lawOfUnion.MatchString(title) { // the EU in "Regulation (EU) 2016/679"
			call(strings.ToLower(m[1]))
		}
	}
	n := 0
	for _, p := range byPart(pieces) {
		if !strings.HasPrefix(p.place, "L") && !strings.HasPrefix(p.place, "p_") && !strings.Contains(p.place, "!") {
			d.places = append(d.places, p.place)
		}
		for _, para := range paragraphs(p) {
			if n++; n > 12 {
				break
			}
			at = paragraphAt{p.place, plain(strings.TrimLeft(para.text, "# ")), p.page(para.line(0) - p.line)}
			for _, c := range calledIn(para.text) {
				before := strings.Trim(para.text[:c.from], " |*#_“\"")
				switch {
				case c.rule == "company":
				case before == "" && c.rule == "number":
					call(c.key)
				case d.of == "" && n < 6 && amending.MatchString(para.text[:c.from]):
					d.of = c.key
				}
			}
		}
	}
	return d
}

// ids are the numbers of a place, without what the levels are called: art_7__para_3__point_b is 7, 3, b.
func idsOf(place string) (ids []string, annex string) {
	for part := range strings.SplitSeq(place, "__") {
		name, id, _ := strings.Cut(part, "_")
		switch name {
		case "annex":
			annex = id
			continue
		case "part", "title", "chp", "table":
			continue
		case "art":
			ids = nil // the section above it does not count
		}
		ids = append(ids, id)
	}
	return ids, annex
}

// placeIn finds the clause with these numbers among those of a document: "Section 2.1 (a)" is that of Article II, and
// also the clause 2.1 (a). "" when it is not there.
func placeIn(places []string, asked string) string {
	want, annex := idsOf(asked)
	if len(want) == 0 { // an annex, a chapter
		if slices.ContainsFunc(places, func(p string) bool { return within(p, asked) }) {
			return asked
		}
		return ""
	}
	for _, p := range places {
		if ids, in := idsOf(p); in == annex && len(ids) >= len(want) && slices.Equal(ids[:len(want)], want) {
			parts := strings.Split(p, "__")
			return strings.Join(parts[:len(parts)-(len(ids)-len(want))], "__")
		}
	}
	return ""
}

// citation is a clause that a text cites.
type citation struct {
	from, to int
	place    string
}

// citations finds them in a paragraph. here is its place: "paragraph 2" alone means that of the same article.
func citations(text, here string) (all []citation) {
	free := func(from, to int) bool {
		return !slices.ContainsFunc(all, func(c citation) bool { return from < c.to && c.from < to })
	}
	place := func(nr string, more ...string) string {
		var parts []string
		for i, id := range append(strings.Split(strings.ToLower(digits(nr)), "."), more...) {
			switch {
			case i == 0:
				parts = append(parts, "art_"+id)
			case i == 1 && id[0] < 'a':
				parts = append(parts, "para_"+id)
			case i < 3:
				parts = append(parts, "point_"+id)
			default:
				parts = append(parts, "item_"+id)
			}
		}
		return strings.Join(parts, "__")
	}
	subs := func(s string) (ids []string) {
		for _, m := range inBrackets.FindAllStringSubmatch(s, -1) {
			ids = append(ids, strings.ToLower(digits(m[1])))
		}
		return ids
	}
	// around takes the parts that stand before and behind: "point (b) of paragraph 1 of", ", paragraph 2".
	around := func(from, to int, more []string) (int, int, []string) {
		for m := thenPart.FindStringSubmatchIndex(text[to:]); m != nil; m = thenPart.FindStringSubmatchIndex(text[to:]) {
			more = append(more, strings.ToLower(digits(text[to+m[2]:to+m[3]])))
			to += m[1]
		}
		for {
			before := rightBefore(text, from)
			m := partOfIt.FindStringSubmatchIndex(before)
			if m == nil {
				return from, to, more
			}
			more = append(more, strings.ToLower(digits(before[m[2]:m[3]])))
			from -= len(before) - m[0]
		}
	}
	add := func(from, to int, nr string, more []string, list bool) {
		from, to, more = around(from, to, more)
		if !free(from, to) {
			return
		}
		all = append(all, citation{from, to, place(nr, more...)})
		for list {
			m := andMore.FindStringSubmatchIndex(text[to:])
			if m == nil {
				return
			}
			next := digits(text[to+m[4] : to+m[5]])
			if first, _ := strconv.Atoi(strings.Split(strings.TrimRight(digits(nr), "abcdefghijklmnopqrstuvwxyz"), ".")[0]); first > 0 {
				if second, _ := strconv.Atoi(strings.Split(strings.TrimRight(next, "abcdefghijklmnopqrstuvwxyz"), ".")[0]); second < first {
					return // "Articles 6 and 2 days"
				}
			}
			all = append(all, citation{to + m[4], to + m[1], place(next, subs(text[to+m[6]:to+m[7]])...)})
			to += m[1]
		}
	}
	for _, m := range citedClause.FindAllStringSubmatchIndex(text, -1) {
		word := "§"
		if m[2] >= 0 {
			word = strings.ToLower(text[m[2]:m[3]])
		} else if m[5]-m[4] > len("§") {
			word = "§§"
		}
		list := word == "§§" || slices.Contains([]string{"articles", "arts.", "artikeln", "clauses", "sections", "secs.", "klauseln", "ziffern", "artikel"}, word)
		add(m[0], m[1], text[m[6]:m[7]], subs(text[m[8]:m[9]]), list)
	}
	for _, m := range citedArabic.FindAllStringSubmatchIndex(text, -1) {
		nr := ""
		for _, at := range []int{4, 6} {
			if m[at] >= 0 {
				nr = text[m[at]:m[at+1]]
			}
		}
		to := m[1]
		if m[8] >= 0 { // in words: as many as make a number
			words := strings.Fields(text[m[8]:m[9]])
			for len(words) > 0 && arabicOrdinal(strings.Join(words, " ")) == 0 {
				words = words[:len(words)-1]
			}
			if len(words) == 0 {
				continue
			}
			nr = strconv.Itoa(arabicOrdinal(strings.Join(words, " ")))
			at := m[8]
			for _, w := range words {
				at += strings.Index(text[at:], w) + len(w)
			}
			if to = at; m[10] >= 0 && at < m[9] {
				to = at
			}
		}
		if m[10] >= 0 {
			nr += "bis"
		}
		word := text[m[2]:m[3]]
		add(m[0], to, nr, nil, strings.HasSuffix(word, "مواد") || strings.HasSuffix(word, "تين") || strings.HasSuffix(word, "تان"))
	}
	for _, m := range citedTurkish.FindAllStringSubmatchIndex(text, -1) {
		add(m[0], m[1], text[m[2]:m[3]], nil, false)
	}
	for _, m := range citedAnnex.FindAllStringSubmatchIndex(text, -1) {
		if free(m[0], m[1]) {
			all = append(all, citation{m[0], m[1], "annex_" + strings.ToLower(text[m[4]:m[5]])})
		}
	}
	if at := articleIn(here); at != "" {
		for _, m := range alone.FindAllStringSubmatchIndex(text, -1) {
			from, to, ids := around(m[0], m[1], append([]string{strings.ToLower(digits(text[m[2]:m[3]]))}, subs(text[m[4]:m[5]])...))
			if !free(from, to) {
				continue
			}
			p := at
			for i, id := range ids {
				if i == 0 && id[0] < 'a' {
					p += "__para_" + id
				} else {
					p += "__point_" + id
				}
			}
			all = append(all, citation{from, to, p})
		}
	}
	slices.SortFunc(all, func(a, b citation) int { return cmp.Compare(a.from, b.from) })
	return all
}

// articleIn is the article in which a place lies, "" for none.
func articleIn(place string) string {
	parts := strings.Split(place, "__")
	for i, p := range slices.Backward(parts) {
		if strings.HasPrefix(p, "art_") || strings.HasPrefix(p, "sec_") {
			return strings.Join(parts[:i+1], "__")
		}
	}
	return ""
}

// cites are the pointers of a paragraph to clauses, documents, companies and terms, and those of the others that were
// found in it. d is nil when it stands in no document but in a ticket, a commit, a question.
func (p Project) cites(of Address, d *document, text, place string, others []pointer) (found []pointer) {
	named := slices.DeleteFunc(calledIn(text), func(c calls) bool {
		return slices.ContainsFunc(others, func(o pointer) bool { return c.from < o.to && o.from < c.to })
	})
	for _, o := range others {
		if o.at.Kind == File && o.at.Place == "" && formatOf(o.at.Name) != nil {
			named = append(named, calls{from: o.from, to: o.to, rule: "link", at: o.at})
		}
	}
	if d != nil {
		for _, c := range named { // "Regulation (EU) 2016/679 (GDPR)"
			if m := shortName.FindStringSubmatchIndex(text[c.to:]); m != nil && m[0] < 160 && c.key != "" && c.rule != "company" && !strings.ContainsAny(text[c.to:c.to+m[0]], ".;") {
				d.shorts[strings.ToLower(text[c.to+m[2]:c.to+m[3]])] = c.key
			}
		}
	}
	owns := func(at Address) bool {
		return d != nil && (at.Kind == Name && slices.Contains(d.called, at.Name) || at.Now() == of.Now())
	}
	clauses := citations(text, place)
	taken := map[int]bool{} // names that say whose clause it is
	for i, c := range clauses {
		at, kind := Address{Kind: Name, Place: c.place}, ""
		own := false
		// In "Articles 6 and 7 of the GDPR" the name behind the last one counts for all.
		end := c.to
		for j := i + 1; j < len(clauses) && together.MatchString(text[end:clauses[j].from]); j++ {
			end = clauses[j].to
		}
		next := slices.IndexFunc(named, func(n calls) bool {
			return n.rule != "company" && n.from >= end && n.from <= end+near && toTheName.MatchString(text[end:n.from])
		})
		before := slices.IndexFunc(named, func(n calls) bool {
			return n.rule != "company" && n.to <= c.from && n.to >= c.from-near && fromName.MatchString(text[n.to:c.from])
		})
		after := text[end:min(len(text), end+near)]
		short := ofShort.FindStringSubmatch(after)
		name := func(i int) { at, taken[i] = named[i].address(), true; at.Place = c.place }
		switch {
		case next >= 0:
			name(next)
		case ofThis.MatchString(after):
			own = true
		case short != nil:
			at.Name = strings.ToLower(short[1])
		case before >= 0:
			name(before)
		case ofAnother.MatchString(after):
			continue // of something that has no name that we know
		default:
			own = true
		}
		if d != nil && at.Kind == Name && d.shorts[at.Name] != "" {
			at.Name = d.shorts[at.Name]
		}
		if amended.MatchString(after) || amendAr.MatchString(rightBefore(text, c.from)) {
			kind = Amends
		}
		if own && kind == Amends && d != nil && d.of != "" && !ofThis.MatchString(after) {
			own, at.Name = false, d.of
		}
		if own = own || owns(at); own {
			if d == nil || d.of != "" && !ofThis.MatchString(after) {
				continue // it stays open whose clause this is
			}
			to := placeIn(d.places, c.place)
			if to == "" || within(place, to) { // it is not there, or it is this one
				continue
			}
			at = of
			at.Place = to
		}
		found = append(found, pointer{from: c.from, to: c.to, at: at, rule: "clause", kind: kind})
	}
	for i, n := range named {
		if taken[i] || n.rule == "link" || owns(n.address()) {
			continue
		}
		f := pointer{from: n.from, to: n.to, at: n.address(), rule: n.rule}
		switch {
		case n.rule == "company":
			f.kind = Names
		case amending.MatchString(rightBefore(text, n.from)):
			f.kind = Amends
		}
		found = append(found, f)
	}
	if d != nil && d.formal {
		found = append(found, d.terms(text, place)...)
	}
	for i, o := range others { // where the text says a clause of it, that is what it points to
		if !slices.ContainsFunc(named, func(n calls) bool { return n.rule == "link" && n.from == o.from && taken[slices.Index(named, n)] }) {
			found = append(found, others[i])
		}
	}
	slices.SortStableFunc(found, func(a, b pointer) int { return cmp.Compare(a.from, b.from) })
	return found
}

// rightBefore is what stands before a place, as far as it can say something about it.
func rightBefore(text string, at int) string {
	from := max(0, at-near)
	for from > 0 && !utf8.RuneStart(text[from]) {
		from--
	}
	return text[from:at]
}

// terms are the words to which a paragraph gives a meaning.
func (d *document) terms(text, place string) (found []pointer) {
	add := func(from, to int) {
		if key := titleKey(text[from:to]); key != "" && len(strings.Fields(key)) < 7 {
			found = append(found, pointer{from: from, to: to, at: Address{Kind: Term, Name: key}, rule: "term", kind: Defines})
		}
	}
	for _, m := range anyQuotes.FindAllStringSubmatchIndex(text, -1) {
		for at := 2; at < len(m); at += 2 {
			if m[at] >= 0 && means.MatchString(text[m[1]:]) {
				add(m[at], m[at+1])
			}
		}
	}
	for _, m := range herein.FindAllStringSubmatchIndex(text, -1) {
		if d.shorts[strings.ToLower(text[m[2]:m[3]])] == "" { // what it calls another document is no term
			add(m[2], m[3])
		}
	}
	if d.defining != "" && articleIn(place) == d.defining && len(found) == 0 { // "Bakery: a place where bread is made"
		from := 0
		if m, is := markOf(text, false); is && strings.HasSuffix(text, m.rest) {
			from = len(text) - len(m.rest)
		}
		if m := ofTerm.FindStringSubmatchIndex(text[from:]); m != nil {
			add(from+m[2], from+m[3])
		}
	}
	return found
}

var anyQuotes = regexp.MustCompile(`[“„«]([^“”„»«\n]{2,60})[”“»]|"([^"\n]{2,60})"|‘([^‘’\n]{2,60})’`)

// ownNames are the relations with which a document says how it is called.
func (d *document) ownNames() (all []persistence.MemoryRelation) {
	for i, key := range d.called {
		all = append(all, persistence.MemoryRelation{Kind: Called, Place: d.says[i].place, Quote: short(d.says[i].text, mostQuote), Target: Address{Kind: Name, Name: key}.Now(), MadeBy: "rule:name", State: Checked, Page: d.says[i].page})
	}
	return all
}
