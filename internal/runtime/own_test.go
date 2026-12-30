package runtime

import (
	"strings"
	"testing"
)

// What is noted is cut out of the message of the person, in whole sentences. What a model writes otherwise does not
// count, and neither does half a sentence that says the opposite.
func TestTheirSentence(t *testing.T) {
	long := "I want " + strings.Repeat("really ", 80) + "that you write the names of cities in capital letters because of the labels"
	for _, c := range []struct{ name, message, quote, want string }{
		{"as it stands", "Hello. Write amounts without cents. Thanks!", "Write amounts without cents.", "Write amounts without cents."},
		{"other letters and marks", "Hello. Write amounts, without cents! Thanks", "write amounts without CENTS", "Write amounts, without cents!"},
		{"half a sentence", "Hello. Do not write amounts without cents. Thanks", "write amounts without cents", "Do not write amounts without cents."},
		{"two sentences", "Hello. No red. Never green either! Thanks", "No red. Never green either!", "No red. Never green either!"},
		{"two lines", "Rules:\n- no red\n- no green, please\nThanks", "no red\n- no green, please", "- no red\n- no green, please"},
		{"a word of theirs that is too short", "I said no to that.", "no", ""},
		{"a short sentence of theirs", "No red. Go on.", "no red", "No red."},
		{"not theirs", "Write amounts without cents.", "Write amounts in lira.", ""},
		{"parts of words", "Rewrite amounts without centsation.", "write amounts without cents", ""},
		{"words that stand apart", "Write amounts. They come without cents.", "Write amounts without cents", ""},
		{"nothing", "Write amounts.", " … ", ""},
		{"Arabic", "مرحبا. اكتب المبالغ بدون فلس. شكرا", "اكتب المبالغ بدون فلس", "اكتب المبالغ بدون فلس."},
		{"a very long sentence", long, "write the names of cities in capital letters", "… write the names of cities in capital letters …"},
		{"all of a very long sentence", long, long, ""},
	} {
		if got := inTheirSentence(c.message, c.quote); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
