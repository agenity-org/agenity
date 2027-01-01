package credential

import (
	"path"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// The third measure (docs/adr/0056, 6). Somebody hands over a heap of old notes. Nobody has said each sentence of it to
// Agenity, as with Said, and no page about passwords has to stay a page, as with Written. A list of the forms in which people
// write a password down never ends, so it is turned round: whatever could be one is held back, and the person lets in what is none.

// Held are the lines of a text that could hold a secret, counted from 1.
func Held(text string) (held []int) {
	was := strings.Split(text, "\n")
	var tooLong []int
	for i, l := range was {
		if len(l) > longestLine {
			tooLong, was[i] = append(tooLong, i+1), ""
		}
	}
	h := &heap{lines: edged(strings.Split(inOneWord(strings.Join(was, "\n")), "\n"))}
	h.held = make([]bool, len(h.lines))
	text = strings.Join(h.lines, "\n")
	at, ends := 0, make([]int, len(h.lines))
	for i, l := range h.lines {
		at += len(l) + 1
		ends[i] = at
	}
	h.names = make([]names, len(h.lines))
	atOnce(len(h.lines), func(i int) { h.names[i] = namesIn(h.lines[i]) })
	var places [2][][2]int
	var both sync.WaitGroup // it is what takes the time
	for i, said := range []bool{true, false} {
		both.Go(func() { places[i] = look(text, said) })
	}
	both.Wait()
	for i, said := range []bool{true, false} {
		for _, p := range places[i] {
			from, _ := slices.BinarySearch(ends, p[0]+1)
			if said && !h.names[from].told {
				continue // "the key of an order", and what has the form of a value is looked for below
			}
			for i := from; i < len(ends) && (i == from || ends[i-1] < p[1]); i++ {
				h.held[i] = true
			}
		}
	}
	h.blocks()
	atOnce(len(h.lines), func(i int) { h.held[i] = h.held[i] || couldGive(h.lines[i], h.names[i]) })
	h.below()
	h.columns()
	for i, is := range h.held {
		if is && strings.Trim(was[i], " \t\r-=_*|:`~>#+") != "" && !isFence.MatchString(was[i]) && strings.TrimSpace(was[i]) != LeftOut {
			held = append(held, i+1)
		}
	}
	held = append(held, tooLong...)
	slices.Sort(held)
	return held
}

// longestLine is how long a line can be that somebody reads. A program has written a longer one, and it can hold anything.
const longestLine = 1 << 15

// atOnce does something for each line, on all the processors that there are: each line is looked at alone, and there can be many.
func atOnce(lines int, do func(i int)) {
	var all sync.WaitGroup
	many := max(1, lines/(4*runtime.GOMAXPROCS(0)))
	for from := 0; from < lines; from += many {
		all.Go(func() {
			for i := from; i < min(from+many, lines); i++ {
				do(i)
			}
		})
	}
	all.Wait()
}

// Could says whether a few words that somebody types could hold a secret.
func Could(text string) bool { return len(Held(text)) > 0 }

// CouldName says whether the name of a file could give one away, or of a folder in which it lies. A name has no signs that would say
// what is the value, so the word for a login is enough. A folder that begins with "-" is the path of another one, as Claude Code writes it: what looks
// random in it is a folder of this computer.
func CouldName(name string) bool {
	for _, one := range strings.Split(name, "/") {
		stem := inOneWord(strings.TrimSuffix(one, path.Ext(one)))
		n := namesIn(stem)
		if n.sure || !strings.HasPrefix(one, "-") && (couldGive(stem, n) || couldNumber(stem, n)) {
			return true
		}
	}
	return false
}

// couldNumber says whether a name of a file with a word for a login or for a lock has something beside it that looks like a value. The number with which it begins is that of the file.
func couldNumber(stem string, n names) bool {
	opens := n.door || locked.MatchString(fold(strings.NewReplacer("-", " ", "_", " ").Replace(stem)))
	all := wordsIn(strings.NewReplacer("-", " ", "_", " ").Replace(stem))
	for i, w := range all {
		if i > 0 && opens && numeral.MatchString(w.text) && !aYear.MatchString(w.text) || (n.any() || opens) && withNumber.MatchString(w.text) && !known.MatchString(strings.ToLower(w.text)) {
			return true
		}
	}
	return false
}

var isFence = regexp.MustCompile("^\\s*(?:```|~~~)[\\w+-]*\\s*$")

type heap struct {
	lines []string
	names []names
	held  []bool
}

// ─── A block with a key in it ────────────────────────────────────

var (
	begins   = regexp.MustCompile(`-----BEGIN |PuTTY-User-Key-File|---- BEGIN SSH2`)
	finishes = regexp.MustCompile(`-----END |Private-MAC:|---- END SSH2`)
	isHead   = regexp.MustCompile(`^[A-Za-z][A-Za-z-]{2,30}: \S`)
)

// blocks holds a key from its first line to its last. One without an end goes as far as its lines look like one.
func (h *heap) blocks() {
	for i := 0; i < len(h.lines); i++ {
		if !begins.MatchString(h.lines[i]) {
			continue
		}
		end := slices.IndexFunc(h.lines[i:], finishes.MatchString)
		if next := slices.IndexFunc(h.lines[i+1:], begins.MatchString); end >= 0 && (next < 0 || end <= next) {
			for n := i; n <= i+end; n++ {
				h.held[n] = true
			}
			i += end
			continue
		}
		for h.held[i] = true; i+1 < len(h.lines); i++ {
			line := strings.Trim(h.lines[i+1], " \t\r>|*`")
			if strings.Contains(line, " ") && !isHead.MatchString(line) || headed.MatchString(h.lines[i+1]) {
				break
			}
			h.held[i+1] = true
		}
	}
}

// ─── The word for a login ────────────────────────────────────────

// names says which words for a login a line has. sure ones mean nothing else. The others count with a value that looks like one.
type names struct {
	sure, maybe bool
	told        bool // people say it to each other, so any word can be it: a password, a PIN, the wifi
	door        bool // it is told, or stands beside who comes in: a login, a user, a code
	many        bool // only keys, tokens or secrets, and several of them: a text about them, and no name of a value
	ends        bool // the line stops where the value would stand
	phrase      bool // it is one of several words
}

func (n names) any() bool { return n.sure || n.maybe }

var (
	edge = regexp.MustCompile(`([\p{Ll}\d])(\p{Lu})`)
	// theirs are other things with such a word in their name. First the settings of a key: how long it lasts, how it is sent, where it lies.
	theirs = pattern(`\b(?:(?:api|access|refresh|session|signing|encryption|auth|id|private|bearer|service|client) ?)?(?:keys?|tokens?|secrets?) (?:ttl|life ?time|max|min|age|size|length|seconds|minutes|hours|days|header|prefix|path|file|dir|folder|issuer|audience|algorithm|alg|enabled|rotation|expir\w*|per page|cache size)\b|\blog ?in (?:attempts?|limits?|rate|timeout)\b|(?:error|status|http|exit|return|country|area|currency|postal|post|zip|qr|bar|product|promo|colou?r|language|lang|source|dead|test|demo|sample|example|machine|byte|web ?assembly|go|rust|python|typescript|javascript|svelte|front ?end|back ?end|claude|vs|visual studio|foreign|primary|sort|partition|cache|map|json|yaml|dict|object|idempotency|public|fehler|lander|sprach|artikel|hata|ulke|posta)[ -]?(?:codes?|keys?|kod\w*|schlussel)\b|\b(?:code|kod)[ -]?(?:review|base|owner|style|coverage|change|path|gen|generation|freeze|block|fence|smell|quality|line|editor|snippet|example)s?\b|\bkey[ -]?(?:point|feature|result|idea|figure|person|people|account|word|board|value|metric|decision|takeaway|stroke|frame|note|hole|press)s?\b|\bkey(?: thing| question| part|s? of the map)|\b(?:mon|tur|hot|don|joc|pass)keys?\b|\btokens? (?:count|usage|cost|limit|budget|bucket|price|window|saver)s?\b|\btokens (?:in|out|per|used|left|went|for each|each|a day|today|so far)\b|[\d.,]+ ?[kKmM]? tokens\b|\blog-?in (?:form|page|screen|button|flow|link|test|view|dialog|route|works?|with|is|was|bug|service|method|time)s?\b|\bpassword[ -]?(?:manager|min|max|length|ttl|expiry|history|attempt|reset|field|form|policy|strength|rule|page|mail|hash|hashing|less|safe|box)\w*`)

	sureName  = pattern(`passwor|passwd|pass ?phras|passcod|kennwor|losungswor|geheimnis|geheimzahl|geheim ?nummer|zugangs|zugriffsdat|anmeldedat|login ?dat|credential|contrasen|mots? de passe|motdepasse|wachtwoor|haslo|парол|sifre|parola|senha|密|パス|暗証|비밀|كلمه (?:ال)?(?:مرور|سر|دخول)|(?:ال)?رقم (?:ال)?سري|باسوو?رد|पासवर्ड|پاس|secret|seed ?phrase|(?:recovery|backup|unlock|entry|door|gate|alarm|safe|till|garage|key ?box|security|access|verification|pin|one time) ?(?:code|phrase|key|word|kod)|(?:api|access|private|signing|encryption|ssh|gpg|deploy|bearer|auth|refresh|master|session|client|bot|service|license|wifi|wlan) ?(?:key|token|schlussel|anahtar)|\b(?:pw|pwd|pins?|mdp|otp|totp|puk|cvv|cvc|iban|clave)\b|\bpass ?(?:[:=|/]|$)|\bbearer\b`)
	maybeName = pattern(`\b(?:wi ?-?fi|wlan|log ?-?ins?|sign ?-?ins?|tokens?|keys?|codes?|auth|zugang|zugriff|anmeldung|schlussel\w*|losung|geheim\w*|kod|kodu|kodlar\w*|kode|anahtar\w*|giris\w*|gizli\w*|users?|username|accounts?|konto|hesap|kullanici\w*|benutzer\w*|codigos?|llaves?|cles?|jetons?|identifiants?)\b|مفتاح|مفاتيح|رمز|رموز|سر|دخول|كود|حساب|مستخدم|कोड|कुंजी|टोकन|كوڈ|كليد|ٹوكن|キー|トークン|密钥|令牌|ключ|токен|логин`)
	// made are names of what a machine makes up. Nobody chooses a word for it, so a word beside it says something about it.
	made        = pattern(`(?:api|access|private|signing|encryption|ssh|gpg|deploy|bearer|auth|refresh|session|client|bot|service|license|id) ?(?:keys?|tokens?|secrets?|schlussel\w*|anahtar\w*)\b|\bsecrets?\b|\bbearer\b|\bclient credentials\b|\b(?:tokens?|keys?|schlussel\w*|anahtar\w*|llaves?|cles?|jetons?)\b|مفتاح|مفاتيح|कुंजी|टोकन|كليد|ٹوكن|キー|トークン|密钥|令牌|ключ|токен`)
	moreThanOne = pattern(`\b(?:keys|tokens|secrets|credentials|llaves|cles|jetons|anahtarlar\w*)\b|مفاتيح`)
	overAir     = pattern(`\b(?:wi ?-?fi|wlan)\b`)
	phrases     = pattern(`phras|seed|mnemonic|words|worter|kelime|عبار|kurtarma`)
	asks        = regexp.MustCompile(`[?؟][\s*_"'` + "`" + `]*$`)
	// openEnds is a line behind whose last word the value comes.
	openEnds = pattern(`(?:[:=→>]|\b(?:is|are|was|ist|sind|lautet|lauten|war|est|sont|es|son|to|auf|used|use|called))[\s*_"'` + "`" + `]*$|(?:هي|هو)\s*$`)
)

// moreStems are in the names above, beside the stems of the older measure.
var moreStems = folded(`wifi wi|fi wlan log|in signin sign|in auth user account konto hesap kullanici benutzer zugang zugriff anmeld bearer iban clave llave jeton identifiant haslo giris gizli
	phras word wort zahl nummer daten contrasen wachtwoor totp api शब्द حساب مستخدم دخول رمز رموز سر كود كوڈ مفتاح مفاتيح كليد ٹوكن कोड कुंजी टोकन キー トークン 暗証 密钥 令牌 ключ токен логин`)

// couldBeNamed is false for most lines, and quick: each name has one of these in it.
func couldBeNamed(line string) bool {
	return slices.ContainsFunc(moreStems, func(s string) bool { return strings.Contains(line, s) }) || hasOne(line)
}

func namesIn(line string) (n names) {
	if len(line) > 4000 {
		line = strings.ToValidUTF8(line[:4000], "") // what stands behind that is looked at by its form alone
	}
	is := fold(strings.NewReplacer("_", " ", "-", " ", "*", " ", "`", " ").Replace(edge.ReplaceAllString(line, "$1 $2")))
	if !couldBeNamed(is) { // most lines end here
		return n
	}
	is = theirs.ReplaceAllString(is, " ")
	n.sure, n.maybe = sureName.MatchString(is) || sure.MatchString(is), maybeName.MatchString(is)
	if !n.any() {
		return n
	}
	rest := made.ReplaceAllString(is, " ")
	n.told = sureName.MatchString(rest) || sure.MatchString(rest) || overAir.MatchString(is)
	n.door = n.told || maybeName.MatchString(rest)
	n.many = !n.door && moreThanOne.MatchString(is)
	bare := strings.Trim(is, " \t\r#>+.")
	n.ends = n.told && asks.MatchString(line) || openEnds.MatchString(strings.TrimRight(is, " \t\r")) || len(strings.Fields(bare)) <= 5 && !strings.ContainsAny(bare, ".:=|,;") || headed.MatchString(line)
	n.phrase = phrases.MatchString(is)
	return n
}

// ─── What looks like a value ─────────────────────────────────────

// word is a piece of a line, as it was written.
type word struct {
	text          string // without the signs around it
	before, after string
}

const around = "\"'“”„‘’«»‹›()[]{}<>*_`~,.;:!?…،؛؟।۔-–—|=→/\\&"

func wordsIn(line string) (all []word) {
	for _, f := range strings.FieldsFunc(line, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("|\"'`“”„«»(){}<>,;", r) }) {
		core := strings.TrimLeft(f, around)
		w := word{before: f[:len(f)-len(core)]}
		w.text = strings.TrimRight(core, around)
		w.after = strings.Trim(core[len(w.text):], "*_") // of a word in bold letters
		if w.text != "" {
			all = append(all, w)
		}
	}
	return all
}

var (
	inBase64  = regexp.MustCompile(`^[A-Za-z0-9+/]{32,}={0,2}$`)
	whole     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	uuid      = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	commit    = regexp.MustCompile(`^(?:[0-9a-f]{7,12}|[0-9a-f]{40})$`)
	digest    = regexp.MustCompile(`(?i)\bsha(?:1|256|512)[:= -]+[0-9a-f]{12,}`)
	pieces    = regexp.MustCompile(`\p{Lu}?\p{Ll}+|\p{Lu}+|\p{Nd}+`)
	runs      = regexp.MustCompile(`\pL+|\p{Nd}+`)
	aYear     = regexp.MustCompile(`^(?:19|20)\d\d$`)
	anAddress = regexp.MustCompile(`^[\w.+-]+@[\w-]+(?:\.[\w-]+)+$`)
	// withPort is a host, a picture of a container, or a place in a file with a number behind it.
	withPort = regexp.MustCompile(`^[\w./*-]+:(?:v?\d+(?:[.:/-]\w+)*|latest|\d+-\d+)/?$`)
	aFile    = regexp.MustCompile(`(?i)\.(?:go|js|mjs|ts|tsx|jsx|json|jsonl|ya?ml|md|html?|txt|sh|py|rs|java|sql|svelte|vue|css|toml|conf|ini|pdf|docx?|xlsx?|csv|png|jpe?g|svg|webp|zip|tgz|gz|tar|log|db|lock|exe|dmg|apk|ipa|wasm|so|mod|sum|env|tpl|service|local|com|org|net|io|dev|app|cloud|internal|svc)(?::\d+(?:[:-]\d+)?)?$`)
	numeral  = regexp.MustCompile(`^[\d٠-٩]{4,}[#*]?$|^\d{2,6}(?:[- ]\d{2,6})+$`)
)

// isRandom says whether a run of letters and digits is one that nobody has thought up as a word.
func isRandom(text string) bool {
	if n := utf8.RuneCountInString(text); n < 8 || uuid.MatchString(text) || anAddress.MatchString(text) || aFile.MatchString(text) || withPort.MatchString(text) || isTime.MatchString(text) {
		return false
	}
	if commit.MatchString(text) {
		return false
	}
	if n := len(text); inBase64.MatchString(text) && strings.ToLower(text) != text && strings.ToUpper(text) != text && len(pieces.FindAllString(text, -1))*4 > n {
		return true
	}
	if n := len(text); n >= 16 && len(pieces.FindAllString(text, -1))*3 > n && !strings.ContainsAny(text, "-_./:") {
		return true // QyNTUxOQAAACBmYWtl
	}
	for _, some := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("-_./:=@", r) }) {
		some = strings.TrimFunc(some, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if utf8.RuneCountInString(some) < 8 || known.MatchString(strings.ToLower(some)) || commit.MatchString(some) || size.MatchString(some) {
			continue
		}
		parts, long, year := runs.FindAllString(some, -1), 0, false
		changes := 0
		for i, p := range parts {
			digits := unicode.IsDigit([]rune(p)[0])
			if digits {
				long = max(long, len(p))
				year = year || aYear.MatchString(p)
			}
			if i > 0 && digits != unicode.IsDigit([]rune(parts[i-1])[0]) {
				changes++
			}
		}
		if changes >= 3 || changes == 2 && long >= 3 && !year || changes >= 1 && long >= 5 && len(some) >= 12 {
			return true
		}
		if n := len(some); n >= 16 && len(pieces.FindAllString(some, -1))*3 > n {
			return true
		}
	}
	return false
}

var isTime = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:[tT_-].*)?$|^\d{8}[tT-]\d{4,6}[zZ]?$`)

// isMixed says whether a word has letters among digits, or signs within, as a password has and hardly a word.
func (w word) isMixed() bool {
	t := token{word: strings.ToLower(w.text), before: w.before, after: w.after}
	if uuid.MatchString(w.text) || whole.MatchString(w.text) {
		return true // beside a word for a login it is one, also where a commit has the same form
	}
	return t.isCode() && strings.Trim(w.text, "0123456789.,:- ") != "" && !isCalled.MatchString(t.word) && !commit.MatchString(w.text) && !withPort.MatchString(w.text) && !aFile.MatchString(w.text) && !anAddress.MatchString(w.text) &&
		!ordinal.MatchString(t.word) && !size.MatchString(t.word) && !isTime.MatchString(w.text)
}

// looksMade says whether this could be the value of such a name. What people tell each other can be any word with a sign in it. What a machine makes up
// is neither a measure nor the name of a method, no way through a program and no piece of a formula.
func (w word) looksMade(n names) bool {
	if n.told {
		return w.isMixed() || withNumber.MatchString(w.text) && !known.MatchString(strings.ToLower(w.text))
	}
	return w.isMixed() && !isMeasure(w.text)
}

// withNumber is what many people take for a password: words with a number behind them, "marrow77", "Sun+Flower+44".
var withNumber = regexp.MustCompile(`^\pL{3,}(?:[-_.+]\pL{3,})*[-_.+]?\d{2,4}$`)

var (
	chord       = regexp.MustCompile(`(?i)^(?:ctrl|strg|control|cmd|command|alt|option|shift|umschalt|meta|super|win|fn)(?:\+\S+)+$`)
	formulas    = regexp.MustCompile(`[+*^=×·÷%<>~]+`)
	quantity    = regexp.MustCompile(`^\d+(?:[.,]\d+)?(?:\pL{1,5}|e[+-]?\d{1,3})?$`)
	indexed     = regexp.MustCompile(`^\pL{1,8}\d{1,2}$|^\pL{1,4}\d{3}$|^\pL$`)
	onlyLetters = regexp.MustCompile(`^\pL+$`)
)

// isMeasure says whether each piece of it says how much, which one or how: "4.2k", "5/min", "1e6", "HMAC-SHA256", "max_age=900", "tokens_in*0.25",
// "/api/v1/keys", "Ctrl+K", "PKCS#12".
func isMeasure(text string) bool {
	if chord.MatchString(text) || strings.HasPrefix(strings.ToUpper(text), "PKCS#") {
		return true
	}
	parts := formulas.Split(text, -1)
	reckons := len(parts) > 1
	if reckons && !slices.ContainsFunc(parts, func(p string) bool { return quantity.MatchString(p) || indexed.MatchString(p) && len(p) < 3 }) {
		return false // two words with a sign between them are no formula
	}
	for _, part := range parts {
		if part == "" || quantity.MatchString(part) && (reckons || len(part) < 4 || !isDigits(part)) {
			continue
		}
		for _, p := range strings.FieldsFunc(part, func(r rune) bool { return strings.ContainsRune("/-_.:,", r) }) {
			low := strings.ToLower(p)
			switch {
			case isDigits(p) && len(p) > 3 && !aYear.MatchString(p) && !reckons:
				if part != strings.ToUpper(part) { // SHOP-1234 is a ticket, tulip-4471 is none
					return false
				}
			case isDigits(p), onlyLetters.MatchString(p), quantity.MatchString(p), indexed.MatchString(p), known.MatchString(low), ordinal.MatchString(low):
			default:
				return false
			}
		}
	}
	return true
}

func isDigits(text string) bool { return strings.Trim(text, "0123456789") == "" }

// ordinal is a word with a small number behind it, or one in the middle: "phase2", "oauth2client", "p95".
var ordinal = regexp.MustCompile(`^\pL+\d{1,2}$|^\pL{3,}\d\pL{2,}\d?$|^\d{1,3}\pL{2,}$|^[a-z]\d{1,4}$`)

// size is that of a picture: 4032x3024.
var size = regexp.MustCompile(`^\d{2,5}[x×]\d{2,5}$`)

// nothing are words in the place of a value that are none.
var nothing = words(`none no yes na n/a tbd todo later same unknown empty opaque jwt cookie unset missing changed rotated revoked deleted removed gone new old required optional hidden asked ask see siehe keine keiner ja nein offen spater yok var evet hayir لا نعم string int bool text number null nil true false`)

func (w word) isNothing() bool {
	word := fold(w.text)
	t := token{word: word, before: w.before, after: w.after}
	return harmless(word) || nothing.has(word) || t.isOpen() || known.MatchString(word) || aFile.MatchString(w.text) || strings.HasPrefix(w.before, "/") || strings.Contains(w.before, "./") || strings.HasSuffix(w.text, "://")
}

var (
	// givesSign stands between a name and its value.
	givesSign = regexp.MustCompile(`[-=]+>|[:=→]+|\|`)
	// aPin has its number anywhere in a short line.
	aPin = pattern(`\b(?:pins?|pincodes?|pinnummer|code is)\b`)
	// withNumberBehind is a login in one word: "ada/sunflower1".
	withNumberBehind = regexp.MustCompile(`^\pL{2,15}/\pL{4,}\d{1,4}$`)
	// commands take a secret behind a letter or as a word of its own.
	commands = regexp.MustCompile(`(?i)\bsshpass\s+-p\s*\S|\bcurl\b.*\s(?:-u|--user)[\s=]*['"]?[^\s:'"]+:[^\s'"<$]|\b(?:mysql|mysqldump|mariadb)\b.*\s-p[^\s<$]|\bredis-cli\b.*\s-a\s+[^\s<$]|\b(?:docker|podman|helm registry|oc|az|skopeo)\b.*\slogin\b.*\s-p[\s=]+[^\s<$]|\s--?(?:password|passwd|pass|token|secret|api-?key)[\s=]+['"]?[^\s<$'"-]|\b(?:Bearer|Basic)\s+[A-Za-z0-9+/=._~-]{12,}`)
	// pair is a user with what stands behind them: "ada:plumHarbour4471x", "admin / plumHarbour4471x".
	pair = regexp.MustCompile(`(?:^|[\s("'` + "`" + `=])([\p{L}\p{N}][\p{L}\p{N}._%+@-]*)(?::|\s+/\s+)([^\s:/|]{4,})`)
	// withKey are links that open something for whoever has them.
	withKey = regexp.MustCompile(`(?i)://[^/\s@:]{12,}@|hooks\.slack\.com/services/\S|discord(?:app)?\.com/api/webhooks/\S|[?&](?:[\w-]*(?:key|token|secret|sig|signature|password|pass|pwd|code|auth)[\w-]*)=[^\s&<$]{6,}`)
	// starts are how the keys of known makers begin.
	starts = regexp.MustCompile(`\b(?:dckr_(?:pat|oat)_|gl(?:pat|rt|dt|ptt|soat|cbt|ft|imt|agent)-|SG\.|xapp-|xox[a-z]-|xwfp-|GOCSPX-|ya29\.|1//0|AGE-SECRET-KEY-|A(?:K|S)IA[A-Z0-9]{8}|pypi-|rubygems_|shp(?:at|ss|ca|pa)_|do[por]_v1_|hv[sbr]\.|sq0(?:atp|csp)-|tskey-|sntry[su]_|lin_api_|figd_|ATATT|ATCTT|nvapi-|gsk_|xai-|pplx-|PMAK-|dapi[0-9a-f]{8}|gl(?:sa|c)_|sbp_|sk-|[srp]k_(?:live|test)_|whsec_|npm_|hf_|gh[opsur]_|github_pat_|AIza|eyJ|r8_|EAA[A-Z]|FlyV1|ops_eyJ|vault:v\d:)[A-Za-z0-9_+/=.-]{6,}|\b\d{8,10}:[A-Za-z0-9_-]{30,}|\$2[aby]\$\d\d\$\S{20,}|\$argon2\w*\$\S{10,}`)
)

// couldGive says whether a line could give a secret away by itself. n are the words for a login that it has.
func couldGive(line string, n names) bool {
	if commands.MatchString(line) && !strings.Contains(line, LeftOut) || withKey.MatchString(line) || starts.MatchString(line) {
		return true
	}
	plain := digest.ReplaceAllString(line, " ")
	all := wordsIn(plain)
	for _, w := range all {
		for _, one := range strings.FieldsFunc(w.text, func(r rune) bool { return r == '=' || r == '\\' }) {
			if isRandom(one) || isRandom(strings.Join(strings.Split(one, "://")[1:], "")) {
				return true
			}
		}
	}
	if givesLogin(plain, all) {
		return true
	}
	for _, m := range pair.FindAllStringSubmatch(plain, -1) {
		w, spaced := word{text: strings.TrimRight(m[2], around)}, strings.Contains(m[0], " / ")
		if w.isMixed() && !withPort.MatchString(m[1]+":"+w.text) && !(isMeasure(m[1]) && isMeasure(w.text) && (spaced || quantity.MatchString(w.text))) ||
			n.door && spaced && !w.isNothing() && !isDigits(m[1]) && !strings.Contains(m[1], ".md") && len(all) <= 8 {
			return true
		}
	}
	if !n.any() {
		return false
	}
	if n.door && slices.ContainsFunc(all, func(w word) bool { return withNumberBehind.MatchString(w.text) }) {
		return true
	}
	if row := cells(line, "|"); len(row) > 1 {
		return rowGives(row)
	}
	for i, w := range all {
		if w.looksMade(n) && !namesIn(w.text).any() && !(token{word: strings.ToLower(w.text)}).counts(tokens(rest(all[i+1:]))) && near(all, i) {
			return true
		}
	}
	if len(all) <= 10 && aPin.MatchString(fold(plain)) && slices.ContainsFunc(all, func(w word) bool { return numeral.MatchString(w.text) && !aYear.MatchString(w.text) }) {
		return true
	}
	// "Password: sunflower", "Code: 4471", and at each sign behind the first: "user: ada, password: sunflower".
	from := 0
	for i, at := range givesSign.FindAllStringIndex(plain, 40) {
		if strings.HasPrefix(plain[at[1]:], "//") { // of an address
			continue
		}
		left := plain[from:at[0]]
		if to := at[1]; plain[at[0]:to] == "=" && to < len(plain) && plain[to] != ' ' && strings.TrimRight(left, " ") == left { // a setting: "--set redis.auth=…"
			left = left[strings.LastIndexAny(left, " \t")+1:]
		}
		if name := namesIn(left); name.any() && (i == 0 || name.told) && len(strings.Fields(left)) <= 9 && given(name, left, plain[at[0]:]) {
			return true
		}
		from = at[1]
	}
	return false
}

// given says whether a value stands behind a sign. left is the name before it, and right begins with the sign.
func given(name names, left, right string) bool {
	values := wordsIn(right)
	if len(values) == 0 {
		return false
	}
	v := values[0]
	counts := func(i int) bool {
		return token{word: strings.ToLower(values[i].text), after: values[i].after}.counts(tokens(rest(values[i+1:])))
	}
	switch {
	case counts(0) || v.isNothing(): // "PIN: the same as the door, 4471"
		for i, w := range values[:min(len(values), 8)] {
			if name.told && !counts(i) && (w.looksMade(name) || numeral.MatchString(w.text) && !aYear.MatchString(w.text)) {
				return true
			}
		}
		return false
	case !name.sure && v.looksMade(name): // key=Zr81mm
		return true
	case name.many:
		return false
	case numeral.MatchString(v.text):
		return name.sure || !aYear.MatchString(v.text) && len(values) == 1
	case name.told:
		return true
	case name.sure: // "Access token: signed, 15 minutes" says something about it
		return (onlyLetters.MatchString(v.text) || !isMeasure(v.text)) && (len(values) == 1 || strings.HasPrefix(right, "=") && !strings.HasPrefix(right, "= ") || v.isMixed()) || commit.MatchString(v.text) && !onlyLetters.MatchString(v.text)
	}
	return len(values) == 1 && len(strings.Fields(left)) <= 4 && letters.MatchString(fold(v.text)) && !strings.Contains(right, "/")
}

// near says whether a word for a login stands not far from this one. A line can be a page long.
func near(all []word, i int) bool {
	if len(all) <= 14 {
		return true
	}
	var some []string
	for _, w := range all[max(0, i-10):min(len(all), i+5)] {
		some = append(some, w.text)
	}
	return namesIn(strings.Join(some, " ")).any()
}

func rest(words []word) string {
	var all []string
	for _, w := range words[:min(len(words), 3)] {
		all = append(all, w.text+w.after)
	}
	return strings.Join(all, " ")
}

// ─── The value stands below its name ─────────────────────────────

var (
	headed = regexp.MustCompile(`^\s{0,3}#{1,6}\s+\S|^\s*\*\*[^*]+\*\*:?\s*$|^\s*__[^_]+__:?\s*$`)
	point  = regexp.MustCompile(`^\s*(?:>\s*)*(?:(?:[-*+•]|\d+[.)])\s+(?:\[[ xX]?\]\s+)?)?`)
	// says is who says a line of a chat, and when.
	says  = regexp.MustCompile(`^(?:\[?\d[\d.:/, -]{3,20}(?:[AaPp][Mm])?\]?\s*(?:-\s*)?)?\p{Lu}\pL{1,15}(?: \p{Lu}\pL{1,15})?:\s+`)
	drawn = regexp.MustCompile(`^\s*(?:=+|-+)\s*$`)
)

// isValue says whether a line that stands below a name is a value of it.
func isValue(line string, n names) bool {
	line = says.ReplaceAllString(point.ReplaceAllString(line, ""), "")
	all := wordsIn(line)
	if len(all) == 0 {
		return false
	}
	for i, w := range all[:min(len(all), 4)] {
		if w.looksMade(n) && !(token{word: strings.ToLower(w.text)}).counts(tokens(rest(all[i+1:]))) || numeral.MatchString(w.text) && !n.many && !aYear.MatchString(w.text) && len(all) <= 3 {
			return true
		}
	}
	if n.phrase && len(all) >= 6 && !strings.ContainsAny(line, ".:;") {
		return true
	}
	return n.told && len(all) == 1 && letters.MatchString(fold(all[0].text)) && !all[0].isNothing()
}

// lists are words that say that logins come below, and ofLists stand beside them. A heading of nothing else has a value in each short line below it.
var (
	lists = words(`passwords passworter kennworter logins login accounts account users user benutzer zugange zugang zugangsdaten credentials konten konto pins codes sifreler parolalar hesaplar kullanicilar contrasenas cuentas usuarios
		access zugriff comptes utilisateurs identifiants كلمات حسابات`)
	ofLists  = words(`the all our my your of for test demo staging live old new current shared default und and y et ve fur die der das alle unsere im in von vom & /`)
	brackets = regexp.MustCompile(`\([^)]*\)`)
)

func onlyNames(line string) (some bool) {
	all := wordsIn(strings.TrimLeft(point.ReplaceAllString(line, ""), "# "))
	if len(all) > 5 {
		return false
	}
	for _, w := range all {
		if is := fold(w.text); lists.has(is) || namesIn(w.text).told {
			some = true
		} else if !ofLists.has(is) {
			return false
		}
	}
	return some
}

// isListed says whether a short line has a value at its end: "- staging: sunflower", "- ada sunflower".
func isListed(line string, n names) bool {
	line = strings.TrimRight(brackets.ReplaceAllString(point.ReplaceAllString(line, ""), ""), " \t\r.")
	all := wordsIn(line)
	if len(all) < 2 || len(all) > 5 || !isLogin(all[len(all)-1].text) {
		return false
	}
	return n.told && len(all) == 2 || separates.MatchString(line)
}

var separates = regexp.MustCompile(`\S(?:\s*[:=,/|→]|\s+[-–—]+>?)\s*\S+$`)

func (h *heap) below() {
	for i, n := range h.names {
		only := (n.any() && n.ends || headed.MatchString(h.lines[i])) && onlyNames(h.lines[i])
		if (!n.any() || !n.ends) && !only {
			continue
		}
		heading := headed.MatchString(h.lines[i]) || i+1 < len(h.lines) && drawn.MatchString(h.lines[i+1])
		misses := 0
		for j := i + 1; j < len(h.lines) && (heading || misses < 2); j++ {
			line := strings.TrimSpace(h.lines[j])
			switch {
			case line == "" || drawn.MatchString(line) || strings.HasPrefix(line, "```"):
				continue
			case headed.MatchString(h.lines[j]) || heading && j-i > 60:
				misses, heading = 2, false
				continue
			case isValue(h.lines[j], n) || only && isListed(h.lines[j], n):
				h.held[j] = true
			case !heading:
				misses++
			}
		}
	}
}

// ─── The value stands in a table ─────────────────────────────────

// rowGives looks at a row of a table cell by cell: a name counts for its own cell and for the next one, and what people tell each other for the whole row.
func rowGives(row []string) bool {
	for i, cell := range row {
		n := namesIn(cell)
		if !n.any() {
			continue
		}
		if couldGive(cell, n) || i+1 < len(row) && slices.ContainsFunc(wordsIn(row[i+1]), func(w word) bool { return w.looksMade(n) }) {
			return true
		}
		for _, other := range row {
			if n.told && slices.ContainsFunc(wordsIn(other), func(w word) bool { return w.looksMade(n) && !namesIn(w.text).any() }) {
				return true
			}
		}
	}
	return false
}

var ruler = regexp.MustCompile(`^\s*:?-{2,}:?\s*(?:\|\s*:?-{2,}:?\s*)+$`)

// edged gives the rows of a table without a line at its edge that line, so that all tables look the same.
func edged(lines []string) []string {
	for i := 1; i < len(lines); i++ {
		if !ruler.MatchString(lines[i]) || !strings.Contains(lines[i-1], "|") {
			continue
		}
		for j := i - 1; j < len(lines) && strings.Contains(lines[j], "|"); j++ {
			if !strings.HasPrefix(strings.TrimSpace(lines[j]), "|") {
				lines[j] = "| " + strings.TrimSpace(lines[j]) + " |"
			}
		}
	}
	return lines
}

func cells(line, by string) (all []string) {
	if line = strings.TrimSpace(line); by == "|" {
		if !strings.HasPrefix(line, "|") {
			return nil
		}
		line = strings.Trim(line, "|")
	}
	for _, c := range strings.Split(line, by) {
		all = append(all, strings.Trim(strings.TrimSpace(c), `"'`))
	}
	return all
}

func (h *heap) columns() {
	for i := range h.lines {
		if !h.names[i].any() || i > 0 && len(cells(h.lines[i-1], "|")) > 1 {
			continue
		}
		for _, by := range []string{"|", ",", ";", "\t"} {
			top := cells(h.lines[i], by)
			if len(top) < 2 || slices.ContainsFunc(top, func(c string) bool { return len(strings.Fields(c)) > 4 || c == "" && by != "|" }) {
				continue
			}
			for c, head := range top {
				n := namesIn(head)
				n.told = n.told || n.any() && theirNet.MatchString(fold(h.lines[i])) // the key of a network is what people tell each other
				if !n.any() {
					continue
				}
				for j := i + 1; j < len(h.lines); j++ {
					row := cells(h.lines[j], by)
					if len(row) != len(top) && (by != "|" || len(row) < 2) {
						break
					}
					if c < len(row) && (isCell(row[c], n) || by == "|" && isIn(row[c], n)) {
						h.held[j] = true
					}
				}
			}
		}
	}
}

var theirNet = pattern(`\b(?:wi ?-?fi|wlan|ssid|networks?|netz\w*|reseau)\b`)

var cellParts = regexp.MustCompile(`(?i)\s*(?:<br ?/?>|/|,|:)\s*`)

func isCell(cell string, n names) bool {
	all := wordsIn(cell)
	if len(all) == 0 || len(all) > 6 {
		return false
	}
	if n.told && len(all) == 1 {
		return !all[0].isNothing()
	}
	return slices.ContainsFunc(all, func(w word) bool { return w.looksMade(n) }) || len(all) == 1 && !n.many && numeral.MatchString(all[0].text)
}

// isIn says whether a cell of a table with lines has a value below such a name, in whatever words: what stands in that column is one. A login has its value behind the one who comes in.
func isIn(cell string, n names) bool {
	all := wordsIn(cell)
	if n.told && len(all) > 0 && len(all) <= 6 && !all[0].isNothing() {
		return true
	}
	parts := cellParts.Split(strings.Trim(strings.TrimSpace(cell), "`"), -1) // "ada / sunflower"
	return n.door && len(parts) == 2 && len(wordsIn(parts[0])) == 1 && len(wordsIn(parts[1])) == 1 && isLogin(parts[1])
}
