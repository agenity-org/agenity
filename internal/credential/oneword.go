package credential

import (
	"regexp"
	"slices"
	"strings"
)

// People write the word for a password in their own language, join it to the name of a thing ("dbpw", "requirepass") and misspell it. A rule for each of these
// would never end. So each of them is read as the one word "password" first, and what the rules say about the value beside that word holds for all of them.

var (
	// aSign is the picture that people put before one.
	aSign = regexp.MustCompile(`(?m)^([\s>*•-]*)(?:🔑|🗝)\x{FE0F}?`)
	// asEver is said between the name and the value, and is no rule.
	asEver = regexp.MustCompile(`(?i) (?:wie (?:immer|gehabt|bisher)|as (?:always|ever|usual|before)|comme toujours|como siempre)\b`)
	aRun   = regexp.MustCompile(`[\pL\pM\pN@$]+`)
	// inTwo are names of two words or of a sign between two letters.
	inTwo = regexp.MustCompile(`(?i)\bm[aậạâ]t[ \t]+kh[aẩảâ]u\b|\bkata[ \t]+(?:sandi|laluan)\b|\bpalavra[ -]passe\b|\bpass[ \t]+wor[dt]\b|\bp/w\b|\bp\.w\.|\bu/p\b|\buser/pass\b`)
	// alone is "pass", "clave" or "p" where it can be nothing else: behind a user, behind whose it is, as a setting, as one of two words of a line, or around the value.
	alone = regexp.MustCompile(`(?im)\b(?:user(?:name)?|usr|login|benutzer|usuario|kullanici|u)\b[ \t:=*]+[^\s,;/|*]+[ \t,;/|*]+(?:and |und |y |et |ve |with |w/ ?)?(pass|clave|passe|p)\b(?:[ \t:=*]|$)` +
		`|(?:\bw/ ?|\b(?:with|wi-?fi|wlan|admin|root|db|guest|initial|sudo) |[_.])(pass)\b` +
		`|\b(?:the|my|our|your) (pass) (?:is|was|for|of|to)\b` +
		`|(?:^\W*|[,;:(–-]\s*|\.\s+)(pass)\s+is\s|\b(pass)["']?\s*[:=]` +
		`|[,/;|]\s*(pass)[ \t]+\S+\s*$` +
		`|(?:_|^)(pepper|salt)\s*[:=]` +
		`|<(secret|token)>[^<\s]+</|\bwebhook (secret)\b|\b(?-i:(PAT))\b[^:=\n|]{0,40}[:=]` +
		`|^\W*(pass)[ \t]+\S+\s*$`)
	// belowUser is that of a login over two lines: "u: ada", and "p: sunflower" below it.
	belowUser = regexp.MustCompile(`(?im)^[\s>*•-]*(?:u|usr|user|login)\s*[:=][^\n]*\n[\s>*•-]*(p)\s*[:=]`)
	// vowels are left out, and what stands there twice: "pasword", "passwrod" and "p4sswort" have the bones of the word they mean.
	vowels = regexp.MustCompile(`[aeiouyäöüåæø]+`)
	bones  = words(`pswrd pswrt pswrds pswrtr pswd knwrt knwrtr`)
	leet   = strings.NewReplacer("@", "a", "$", "s", "0", "o", "3", "e", "4", "a", "1", "i", "ß", "ss")

	// ofOthers is the word in languages that the names of this package do not have.
	ofOthers = words(`lösenord adgangskode kodeord passord salasana salasona parool heslo hasło geslo lozinka jelszó κωδικός κωδικόσ wagwoord slaptažodis contrasinal contrasenya pasahitza lykilorð fjalëkalim wpa wpa2 wpa3
		лозинка סיסמה סיסמא ססמה ססמא პაროლი գաղտնաբառ 口令 暗証番号`)
	glues = folded(`รหัสผ่าน سيسمه`) // languages that put no space between words
	// noPass end like the word and are others.
	noPass = words(`bypass compass encompass trespass surpass overpass underpass multipass onepass twopass engpass reisepass kompass anpass aufpass verpass impfpass skipass`)
)

// means says whether a word is a name of a password, written in another way than the rules know.
func means(word string) bool {
	if len(word) < 3 {
		return false
	}
	low := strings.ToLower(word)
	for _, end := range []string{"pw", "pwd", "psk", "psw", "pswd", "passw", "passwd", "pass"} {
		if strings.HasSuffix(low, end) && low != "pass" && low != "pwd" && low != "passwd" {
			return !noPass.has(low) && !mixed.MatchString(low[:len(low)-len(end)])
		}
	}
	if (low[0] == 'p' || low[0] == 'k' || low[0] == 'a') && strings.Contains(low, "w") && len(low) < 14 {
		if low = leet.Replace(low); !strings.HasPrefix(low, "passwor") && !strings.HasPrefix(low, "kennwor") {
			return bones.has(once(vowels.ReplaceAllString(low, "")))
		}
		return low != strings.ToLower(word)
	}
	if low[0] >= 'a' && low[0] <= 'z' && !beyond.MatchString(low) {
		return isOfOthers(low)
	}
	low = fold(low)
	return isOfOthers(low) || slices.ContainsFunc(glues, func(g string) bool { return strings.Contains(low, g) })
}

// isOfOthers knows the word of another language, also with an ending: "lösenordet", "hesla".
func isOfOthers(low string) bool {
	if ofOthers.has(low) {
		return true
	}
	r := []rune(low)
	for n := len(r) - 1; n >= 5 && n >= len(r)-3; n-- {
		if ofOthers.has(string(r[:n])) {
			return true
		}
	}
	return false
}

// once has each letter once that stands there several times in a row.
func once(word string) string {
	var b strings.Builder
	last := rune(0)
	for _, r := range word {
		if r != last {
			b.WriteRune(r)
		}
		last = r
	}
	return b.String()
}

const oneWord = "password"

// inOneWord is a text with that word in place of the others. It has as many lines as before.
func inOneWord(text string) string {
	text = inTwo.ReplaceAllString(aSign.ReplaceAllString(text, "${1}"+oneWord+" "), oneWord)
	text = asEver.ReplaceAllString(text, "")
	text = aRun.ReplaceAllStringFunc(text, func(w string) string {
		if means(w) {
			return oneWord
		}
		return w
	})
	for _, in := range []*regexp.Regexp{alone, belowUser} {
		var b strings.Builder
		at := 0
		for _, m := range in.FindAllStringSubmatchIndex(text, -1) {
			for i := 2; i < len(m); i += 2 {
				if m[i] >= 0 {
					b.WriteString(text[at:m[i]] + oneWord)
					at = m[i+1]
				}
			}
		}
		text = b.String() + text[at:]
	}
	return text
}
