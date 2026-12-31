package memory

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// The words of a text in the form under which they are found. A text is taken apart once, when it
// is read, and a question in the same way. So both databases have the same words.

// A Language is one of those with rules of their own. All others have only the small letters without accents.
const (
	English = "en"
	Turkish = "tr"
	Arabic  = "ar"
)

const longestWord = 40 // letters; what is longer is a sum or a key, and nobody asks for it

// token is a word at its place in a text.
type token struct {
	term     string
	from, to int // bytes
}

// tokens takes a text apart. A name in code gives its pieces and itself: write_ticket is found as
// "write", as "ticket" and as "writeticket".
func tokens(text, language string) (all []token) {
	add := func(plain string, from, to int) {
		if term := formOf(plain, language); term != "" {
			all = append(all, token{term, from, to})
		}
	}
	for from := 0; from < len(text); {
		r, n := utf8.DecodeRuneInString(text[from:])
		if !inWord(r) {
			from += n
			continue
		}
		to := from
		for to < len(text) {
			r, n := utf8.DecodeRuneInString(text[to:])
			if !inWord(r) && r != '_' {
				break
			}
			to += n
		}
		word := text[from:to]
		if parts := pieces(word); len(parts) > 1 {
			if whole := fold(strings.ReplaceAll(word, "_", "")); utf8.RuneCountInString(whole) <= longestWord {
				all = append(all, token{whole, from, to})
			}
			for _, p := range parts {
				add(word[p[0]:p[1]], from+p[0], from+p[1])
			}
		} else {
			// "l'article" is about the article, and "Agenity'nin" about Agenity.
			next := afterApostrophe(text[to:])
			if next == 0 || utf8.RuneCountInString(word) > 2 {
				add(word, from, to)
			}
			if next > 0 && utf8.RuneCountInString(word) > 2 {
				to += next
				for to < len(text) {
					r, n := utf8.DecodeRuneInString(text[to:])
					if !inWord(r) {
						break
					}
					to += n
				}
			}
		}
		from = to
	}
	return all
}

func inWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || r == 'ـ'
}

// afterApostrophe is how long the apostrophe is with which a text goes on in the middle of a word, 0 for none.
func afterApostrophe(rest string) int {
	r, n := utf8.DecodeRuneInString(rest)
	if r != '\'' && r != '’' {
		return 0
	}
	if next, _ := utf8.DecodeRuneInString(rest[n:]); !unicode.IsLetter(next) {
		return 0
	}
	return n
}

// pieces takes a name in code apart where a line or a capital letter begins a new word.
func pieces(word string) (parts [][2]int) {
	begin := 0
	end := func(at int) {
		if at > begin {
			parts = append(parts, [2]int{begin, at})
		}
		begin = at
	}
	var before rune
	for i, r := range word {
		next, _ := utf8.DecodeRuneInString(word[i+utf8.RuneLen(r):])
		switch {
		case r == '_':
			end(i)
			begin = i + 1
		case unicode.IsUpper(r) && (unicode.IsLower(before) || unicode.IsUpper(before) && unicode.IsLower(next)):
			end(i)
		}
		before = r
	}
	end(len(word))
	return parts
}

// fold gives a word small letters without accents. Turkish has two letters i, and who has no Turkish
// keyboard writes both as one.
func fold(word string) string {
	ascii := true
	for i := range len(word) {
		if word[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return strings.ToLower(word)
	}
	var b strings.Builder
	for _, r := range norm.NFKD.String(word) {
		switch r = unicode.ToLower(r); {
		case unicode.Is(unicode.Mn, r), r == 'ـ': // an accent, a vowel sign, a line that makes a word longer
		case r == 'ı':
			b.WriteByte('i')
		case r == 'ى':
			b.WriteRune('ي')
		case r == 'ة':
			b.WriteRune('ه')
		case r == 'ٱ':
			b.WriteRune('ا')
		case r == 'ß':
			b.WriteString("ss")
		case unicode.IsDigit(r): // in the signs of every script
			if d := digit(r); d >= 0 {
				b.WriteByte(byte('0' + d))
			}
		case unicode.IsLetter(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// digit is the worth of a sign for a number. In Unicode the ten of a script stand one after the other.
func digit(r rune) int {
	for zero := r; zero > r-10; zero-- {
		if !unicode.IsDigit(zero - 1) {
			return int(r - zero)
		}
	}
	return int(r-'0') % 10 // several scripts stand side by side; none that people write with
}

// formOf is a word as the search has it, "" for one that it leaves out.
func formOf(word, language string) string {
	plain := fold(word)
	if n := utf8.RuneCountInString(plain); n == 0 || n > longestWord {
		return ""
	}
	first, _ := utf8.DecodeRuneInString(plain)
	switch {
	case unicode.Is(unicode.Arabic, first):
		return arabic(plain)
	case language == English:
		return english(plain)
	case language == Turkish:
		return turkish(plain)
	}
	return plain
}

// forms are all under which a word of a question can stand in the texts. Which language they have
// nobody says, and a project can have several.
func forms(word string) (all []string) {
	for _, language := range []string{English, Turkish, ""} {
		if f := formOf(word, language); f != "" && !slices.Contains(all, f) {
			all = append(all, f)
		}
	}
	return all
}

// turkish cuts a word after five letters. Turkish puts everything behind the stem, and studies of its
// search found this as good as a full analysis.
func turkish(word string) string {
	n := 0
	for i := range word {
		if n == 5 && word[0] > '9' {
			return word[:i]
		}
		n++
	}
	return word
}

// arabic takes the article, short words that are written together with the next one, and the usual
// endings away (the rules are known as "light10").
func arabic(word string) string {
	w := []rune(word)
	if len(w) >= 4 && w[0] == 'و' {
		w = w[1:]
	}
	for _, p := range []string{"وال", "بال", "كال", "فال", "ال", "لل"} {
		if l := []rune(p); len(w) >= len(l)+2 && slices.Equal(w[:len(l)], l) {
			w = w[len(l):]
			break
		}
	}
	for _, s := range []string{"ها", "ان", "ات", "ون", "ين", "يه", "ه", "ي"} {
		if l := []rune(s); len(w) >= len(l)+2 && slices.Equal(w[len(w)-len(l):], l) {
			w = w[:len(w)-len(l)]
		}
	}
	return string(w)
}

// Words that a question has whatever it is about. They are left out of it. Where one of them means
// something in another language, that word is lost there.
var stop = func() map[string][]string {
	of := map[string][]string{}
	for language, words := range map[string]string{
		English: `a about above after again all also am among an and another any anybody anyone anything are as at be because been before being below between both but by
			can cannot could did do does doing done down during each either else ever every everybody everything few for from further get gets give given goes got had has have having he
			her here hers him his how i if in into is it its itself just let like many may me might more most much must my need needs neither never no nobody nor not nothing now of off often on once
			one only or other our out over own please really same shall she should since so some somebody somebody something still such than that the their them then there these they this those
			through to too under until up us very was we were what when where whether which while who whom whose why will with within without would yes yet you your`,
		Turkish: `acaba ama ancak artık aslında az bana bazı belki ben benim beri bile bir biraz birçok biri birkaç biz bizim bu buna bunda bundan bunlar bunu bunun burada çok çünkü da daha de değil
			diye dolayı eğer en gibi göre hangi hangisi hatta hem henüz hep hepsi her hiç için ile ise işte kadar kaç kendi kez ki kim kime kimin lakin mı mi mu mü nasıl ne neden nerede nereye niçin
			niye o olan olarak oldu olduğu olduğunu olması olmaz olsa olur ona ondan onlar onu onun orada oysa öyle pek rağmen sadece sanki sen senin siz sizin son sonra şey şu şöyle tüm üzere var ve veya ya yani yapılan
			yapılır yapmak yine yok yoksa zaten gerekir gerek edilir eder etmek midir mıdır mudur müdür`,
		Arabic: `من في على إلى عن مع هذا هذه ذلك تلك التي الذي الذين ما ماذا متى أين كيف كم هل أن إن إذا أو أم ثم لا لم لن ليس كان كانت يكون تكون هو هي هم نحن أنا أنت قد لقد كل بعض غير بين بعد قبل عند حتى لماذا
			أي أية وهو وهي كما لكن بل أيضا حيث منذ خلال ضد نعم يجب يمكن فيه فيها عليه عليها به بها له لها`,
		"de": `aber alle als also am an auch auf aus bei bin bis da damit dann das dass dein dem den der des die dies diese dieser doch du durch ein eine einem einen einer eines er es für gibt haben hat hier ich ihr
			im in ist ja kann kein keine man mehr mein mich mir mit muss nach nicht noch nur ob oder ohne sein sich sie sind so über um und uns unter vom von vor wann war warum was weil welche welcher wenn wer werden wie wieso wir wird wo zu zum zur`,
		"fr": `à au aux avec ce ces cette comment dans de des du elle en est et être eux fait faut il ils je la le les leur lui ma mais me même mes moi mon ne nos notre nous on ont ou où par pas plus pour pourquoi qu
			quand que quel quelle quelles quels qui quoi sa sans se ses si son sont sur ta te tes toi ton tu un une vos votre vous`,
		"es": `a al algo como con cual cuando cuándo cuánto de del donde dónde el ella ellos en entre era es esta está este esto ha hasta hay la las le les lo los más me mi muy no nos nosotros o para pero por porque qué que quien quién
			se ser si sí sin sobre son su sus también tan te tiene todo un una unos y ya yo cómo cuál`,
	} {
		for w := range strings.FieldsSeq(words) {
			of[language] = append(of[language], fold(w))
		}
		slices.Sort(of[language])
	}
	return of
}()

// asking are words with which people ask, and which say nothing about what they look for. The index has them.
var asking = strings.Fields(`explain tell say says said mean means meant happen happens happened work works working find show way ways thing things use used uses reason reasons decide decided
	acikla anlat soyle goster bul anlami اشرح وضح معنى سبب`)

func stops(word, language string) bool {
	_, is := slices.BinarySearch(stop[language], word)
	return is
}

// stopsAnywhere is for a question: it is too short to say its language.
func stopsAnywhere(word string) bool {
	for language := range stop {
		if stops(word, language) {
			return true
		}
	}
	return false
}

// languageOf is English, Turkish, Arabic or "", by the small words of a text.
func languageOf(text string) string {
	n, of := 0, map[string]int{}
	for word := range strings.FieldsFuncSeq(text, func(r rune) bool { return !inWord(r) }) {
		if n++; n > 2000 {
			break
		}
		if r, _ := utf8.DecodeRuneInString(word); unicode.Is(unicode.Arabic, r) {
			of[Arabic] += 5
			continue
		}
		plain := fold(word)
		for language := range stop {
			if language != Arabic && stops(plain, language) {
				of[language]++
			}
		}
	}
	best, most := "", n/20 // of a hundred words at least five are small ones
	for _, language := range []string{English, Turkish, Arabic, "de", "fr", "es"} {
		if of[language] > most {
			best, most = language, of[language]
		}
	}
	return best
}

// termsOf are the words of a text for the index, without the small ones of its language.
func termsOf(text, language string) (all []string) {
	for _, t := range tokens(text, language) {
		if !stops(fold(text[t.from:t.to]), language) {
			all = append(all, t.term)
		}
	}
	return all
}
