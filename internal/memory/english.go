package memory

import "strings"

// english brings the forms of a word together: "decides", "deciding" and "decided" are "decid". The
// rules are those of M. F. Porter, An algorithm for suffix stripping, 1980. The result is no word that
// somebody reads.
func english(word string) string {
	if len(word) < 3 {
		return word
	}
	for i := range len(word) {
		if word[i] < 'a' || word[i] > 'z' {
			return word
		}
	}
	w := stem(word)

	// 1a, 1b, 1c: plurals, -ed, -ing, -y
	switch {
	case w.ends("sses"), w.ends("ies"):
		w = w[:len(w)-2]
	case w.ends("ss"):
	case w.ends("s"):
		w = w[:len(w)-1]
	}
	cut := false
	switch {
	case w.ends("eed"):
		if w.before("eed").measure() > 0 {
			w = w[:len(w)-1]
		}
	case w.ends("ed") && w.before("ed").vowel():
		w, cut = w.before("ed"), true
	case w.ends("ing") && w.before("ing").vowel():
		w, cut = w.before("ing"), true
	}
	if cut {
		switch {
		case w.ends("at"), w.ends("bl"), w.ends("iz"):
			w += "e"
		case w.double() && !w.ends("l") && !w.ends("s") && !w.ends("z"):
			w = w[:len(w)-1]
		case w.measure() == 1 && w.cvc():
			w += "e"
		}
	}
	if w.ends("y") && w.before("y").vowel() {
		w = w.before("y") + "i"
	}

	// 2, 3: one ending becomes a shorter one
	for _, step := range [][][2]string{{
		{"ational", "ate"}, {"tional", "tion"}, {"enci", "ence"}, {"anci", "ance"}, {"izer", "ize"}, {"abli", "able"}, {"alli", "al"}, {"entli", "ent"},
		{"eli", "e"}, {"ousli", "ous"}, {"ization", "ize"}, {"ation", "ate"}, {"ator", "ate"}, {"alism", "al"}, {"iveness", "ive"}, {"fulness", "ful"},
		{"ousness", "ous"}, {"aliti", "al"}, {"iviti", "ive"}, {"biliti", "ble"},
	}, {
		{"icate", "ic"}, {"ative", ""}, {"alize", "al"}, {"iciti", "ic"}, {"ical", "ic"}, {"ful", ""}, {"ness", ""},
	}} {
		for _, rule := range step {
			if w.ends(rule[0]) {
				if b := w.before(rule[0]); b.measure() > 0 {
					w = b + stem(rule[1])
				}
				break
			}
		}
	}

	// 4: what is left of them goes
	for _, end := range []string{"ement", "ance", "ence", "able", "ible", "ment", "ant", "ent", "ion", "ism", "ate", "iti", "ous", "ive", "ize", "al", "er", "ic", "ou"} {
		if w.ends(end) {
			if b := w.before(end); b.measure() > 1 && (end != "ion" || b.ends("s") || b.ends("t")) {
				w = b
			}
			break
		}
	}

	// 5
	if w.ends("e") {
		if b := w.before("e"); b.measure() > 1 || b.measure() == 1 && !b.cvc() {
			w = b
		}
	}
	if w.measure() > 1 && w.double() && w.ends("l") {
		w = w[:len(w)-1]
	}
	return string(w)
}

type stem string

func (w stem) ends(with string) bool  { return len(w) > len(with) && strings.HasSuffix(string(w), with) }
func (w stem) before(end string) stem { return w[:len(w)-len(end)] }

func (w stem) consonant(i int) bool {
	switch w[i] {
	case 'a', 'e', 'i', 'o', 'u':
		return false
	case 'y':
		return i == 0 || !w.consonant(i-1)
	}
	return true
}

func (w stem) vowel() bool {
	for i := range len(w) {
		if !w.consonant(i) {
			return true
		}
	}
	return false
}

// measure is how often a vowel is followed by a consonant.
func (w stem) measure() (n int) {
	for i := 1; i < len(w); i++ {
		if w.consonant(i) && !w.consonant(i-1) {
			n++
		}
	}
	return n
}

func (w stem) double() bool {
	n := len(w)
	return n > 1 && w[n-1] == w[n-2] && w.consonant(n-1)
}

// cvc: consonant, vowel, consonant at the end, and the last one is not w, x or y.
func (w stem) cvc() bool {
	n := len(w)
	return n > 2 && w.consonant(n-1) && !w.consonant(n-2) && w.consonant(n-3) && !strings.ContainsRune("wxy", rune(w[n-1]))
}
