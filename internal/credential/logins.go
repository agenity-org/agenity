package credential

import (
	"regexp"
	"slices"
	"strings"
)

// A login has a value also where no word for a password stands: behind the one who comes in ("ada@example.org / sunflower", "log in as admin with …"), and
// at the place of a command that takes one. What stands there is held, whatever it looks like.

const (
	aValue = `['"“„«‹(]?([^\s,;|"'“”„«»()<>]{4,})['"”“»›]?`
	atEnd  = `\)?(?:\s*\([^)]*\))?\s*[.!]?\s*$`
)

var (
	// behindSomebody have the value in their last group. A line that has none of the words is not looked at: there are many of them.
	behindSomebody = []struct {
		words []string
		is    *regexp.Regexp
	}{
		// a mail address, or a user at a host
		{words: []string{"@"}, is: regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+[)\]'"` + "`" + `]*(?:\s*(?:/+|,|:|\||–|—|→|\(|\s-)\s*|\t+|\s{2,})` + aValue + atEnd)},
		{words: []string{"@"}, is: regexp.MustCompile(`(?i)\b[\w.+-]+@[\w-]+(?:\.[\w-]+)+ (?:and|with|und|mit|et|avec|y|con|en|met) ` + aValue + atEnd)},
		// who may do everything
		{words: []string{"admin", "root", "sa"}, is: regexp.MustCompile(`(?i)(?:^|[\s(:,"'` + "`" + `])(?:(?:admin|administrator|root|sa)\s*(?:/|:|,)|admin(?: (?:panel|page|area|console|user))?\s*[:=])\s*` + aValue + atEnd)},
		// "log in as ada with …"
		{words: []string{"in as ", "in with "}, is: regexp.MustCompile(`\b(?:[Ll]og(?:s|ged)?|[Ss]ign(?:s|ed)?)[ -]?in (?:as|with) [^\sA-Z]\S* (?:with|and|/|,)(?: the word)? ?` + aValue)},
		{words: []string{"("}, is: regexp.MustCompile(`(?i)\b(?:password|pw|pin|kennwort|passwort)\s*\((?:still|now|currently|immer noch|noch|jetzt|new|neu)\s+` + aValue + `\)`)},
		{words: []string{"mit ", "met ", "als ", "avec ", "con "}, is: regexp.MustCompile(`(?i)\b(?:anmelden|einloggen|login|zugang|anmeldung|inloggen|connexion|connecter|entrar|acceder) (?:mit|als|met|avec|con) \S+ (?:und|mit|en|et|y|/) ` + aValue)},
		{words: []string{"basic"}, is: regexp.MustCompile(`(?i)\bbasic[ -]auth\b.*?[\s:,(][^\s/:,]+(?:\s*[/:]\s*|\s)` + aValue + atEnd)},
		{words: []string{"://"}, is: regexp.MustCompile(`://[^\s()]+\s+\([^\s/()]+\s*/\s*` + aValue + atEnd)},
		{words: []string{"user", "benutzer", "usuario"}, is: regexp.MustCompile(`(?i)\b(?:user(?:name)?|benutzer|usuario)\b[ :=]+[^\s,/]+\s*[,/]\s*` + aValue + atEnd)},
		{words: []string{"lock", "open", "crypt", "zip", "gets in", "get in"}, is: regexp.MustCompile(`(?i)\b(?:unlocks?|opens?|decrypts?|unzips?|gets? in|encrypted)\b[^.:]{0,30} with (?:the (?:word|phrase|words) )?` + aValue + atEnd)},
	}
	// takes are commands and calls with a secret at a place of its own.
	takes = regexp.MustCompile(`(?i)\bIDENTIFIED\s+(?:WITH\s+\S+\s+)?BY\s+(?:PASSWORD\s+)?['"][^'"$<]|\b(?:unzip|zip)\b.*\s-P\s*[^\s$<-]|\b7za?\b.*\s-p[^\s$<]|\bmc\s+(?:alias|config host)\s+(?:set|add)(?:\s+\S+){3}\s+[^\s$<]` +
		`|\s-U\s+[^\s%]+%[^\s$<]|\blftp\b.*\s-u\s+[^\s,]+,[^\s$<]|\bldap\w+\b.*\s-w\s+[^\s$<]|\becho\s+[^|]+\|\s*sudo\s+(?:\S+\s+)*-S|\b(?:PRIVATE|DEPLOY|JOB)-TOKEN:\s*[^\s$<]|_auth(?:Token)?\s*=\s*[^\s$<]` +
		`|\bauth\s*=\s*\(\s*['"][^'"]*['"]\s*,\s*['"]|(?:\b(?:log_?in|sign_?in)|connect|authenticate|basic_?auth)\w*\((?:[^()]*,\s*)?['"][^'"]+['"]\s*,\s*['"][^'"$<]+['"]\s*\)|\bcommunity\s+\S+\s+(?:RO|RW)\b` +
		`|\bnet\s+(?:use\s+(?:\S+\s+)?\\\\\S+|user\s+\S+)\s+[^\s/*$<]|\s/p(?:ass(?:word)?)?:[^\s$<]|\badd_user\s+\S+\s+[^\s$<]|^\s*(?:>\s*)?(?-i:AUTH)\s+[^\s$<]+(?:\s+\S+)?\s*$|\b(?:encrypted|locked|protected|unlocks?|opens?)\b[^.]{0,30} with the (?:phrase|words) \S|\badmin\s*[/:]\s*admin\b`)
	// withUser is any command that names a user and then something behind a letter that means a password in most of them.
	withUser = regexp.MustCompile(`\s(?:-u|-U|-D|--user(?:name)?|--login)[\s=]*[^\s-]\S*.*?\s-(?:p|P|w|a|pw)[\s=]*['"]?([^\s'"<$-][^\s'"]*)`)
	// together is a user and a password with one sign between them, behind the letter of a command or before a host.
	together = regexp.MustCompile(`\s(?:-u|-a|--user|--auth|--login)[\s=]*['"]?[^\s:'"]+:([^\s'"<$]{4,})|\b[\w.-]+:([^\s:@/'"$<{]{4,})@[\w.-]+(?:[:/(]|$)`)
	aPort    = regexp.MustCompile(`^[\d.:/]+(?:tcp|udp)?$`)
	// fivePieces is a line of the file in which psql keeps its logins.
	fivePieces = regexp.MustCompile(`(?:^|\s)[\w.*-]+:(?:\d{2,5}|\*):[\w*-]+:[\w*-]+:\S+\s*$`)
	// inGroupsOf is how the keys of licences, devices and second factors are written, so that somebody can type them.
	inGroupsOf = regexp.MustCompile(`\b(?:[A-Z0-9]{4}(?:-[A-Z0-9]{4}){2,}|[A-Z0-9]{5}(?:-[A-Z0-9]{5}){2,}|[A-Z0-9]{6}(?:-[A-Z0-9]{6}){2,})\b|(?:^|[:=]\s*)[a-z]{4}(?: [a-z]{4}){3}\s*$`)
	// locked are things that open with a number, and turned is the number of a dial.
	locked = pattern(`\b(?:safes?|tresor\w*|locks?|padlock|lockers?|keypad|alarm(?:anlage)?|key ?box|schlusselbox|vorhange?schloss|zahlenschloss|kombination|combination|kasa|tan|kenncode|garage|gate|portail|portillon|voicemail|mailbox)\b`)
	turned = regexp.MustCompile(`(?i)(?:\b\d{1,2}\s*(?:x\s*)?(?:left|right|links|rechts)\b.*){2}|(?:\b(?:left|right|links|rechts)\s+\d{1,2}\b.*){2}`)
	// roles stand beside "admin" and are no value.
	roles = words(`admin admins editor editors viewer viewers user users member members owner owners guest guests manager operator reader writer lead support staff everyone everybody nobody public anonymous github gitlab google apple microsoft keycloak
		oidc saml oauth passkey passkeys cookie cookies browser button click mouse keyboard enter escape page pages panel console dashboard only access rights role roles read write full both same itself nothing group groups team teams host hosts`)
	typed    = regexp.MustCompile(`^\d{4,6}[A-Z]$|^[A-Z]\d{4,6}$`)
	numbered = regexp.MustCompile(`^\pL{4,}\d{1,4}$`)
	// strong is what people make when a form asks for a letter, a number and a sign: "Sommer2026!", or tells them to change it soon: "Welcome2027".
	strong = regexp.MustCompile(`^\pL{3,}\d{2,4}[!$%&*+#?]+$|^\p{Lu}\p{Ll}{3,}(?:19|20)\d\d$`)
)

// isLogin says whether this word, which stands where a value stands, can be one.
func isLogin(text string) bool {
	text = text[strings.LastIndexAny(strings.TrimRight(text, "/:"), "/:")+1:] // of "ada:sunflower" the second
	w := word{text: strings.Trim(text, around)}
	return w.text != "" && !w.isNothing() && !roles.has(w.text) && !strings.Contains(w.text, "://") && !strings.HasPrefix(text, "$") && !strings.HasPrefix(text, "<") &&
		(letters.MatchString(fold(w.text)) || w.isMixed() || numbered.MatchString(w.text) || numeral.MatchString(w.text) || isCalled.MatchString(strings.ToLower(w.text)))
}

// givesLogin says whether a line gives one away without a word for it.
func givesLogin(line string, all []word) bool {
	if takes.MatchString(line) || fivePieces.MatchString(line) || inGroupsOf.MatchString(line) {
		return true
	}
	if m := withUser.FindStringSubmatch(line); m != nil && !aPort.MatchString(m[1]) {
		return true
	}
	if m := together.FindStringSubmatch(line); m != nil && isLogin(m[1]+m[2]) && !strings.Contains(line, "@sha256:") {
		return true
	}
	low := strings.ToLower(line)
	for _, one := range behindSomebody {
		if !slices.ContainsFunc(one.words, func(w string) bool { return strings.Contains(low, w) }) {
			continue
		}
		if m := one.is.FindStringSubmatch(line); m != nil && isLogin(m[1]) {
			return true
		}
	}
	if is := fold(line); len(all) <= 12 && locked.MatchString(is) {
		if turned.MatchString(is) {
			return true
		}
		for i, w := range all {
			if (numeral.MatchString(w.text) || typed.MatchString(w.text)) && !aYear.MatchString(w.text) && !isTime.MatchString(w.text) && !(i+1 < len(all) && units.has(fold(all[i+1].text)) && !ofLists.has(fold(all[i+1].text))) {
				return true
			}
		}
	}
	// "TeamViewer 448 221 904, marrow77"
	if n := len(all); n > 1 && n <= 8 {
		last := all[n-1]
		if behind := strings.TrimRight(line[:strings.LastIndex(line, last.text)], " \t(\"'`*"); strings.HasSuffix(behind, ",") || strings.HasSuffix(behind, "/") || strings.HasSuffix(behind, "–") || strings.HasSuffix(behind, "—") || strings.HasSuffix(behind, "→") {
			if last.text != strings.ToUpper(last.text) && !known.MatchString(strings.ToLower(last.text)) && (withNumber.MatchString(last.text) || last.isMixed() && !isMeasure(last.text)) {
				return true
			}
		}
	}
	return slices.ContainsFunc(all, func(w word) bool { return strong.MatchString(w.text + strings.TrimRight(w.after, ".,;:")) })
}
