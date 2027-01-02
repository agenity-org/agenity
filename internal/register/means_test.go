package register

import (
	"fmt"
	"strings"
	"testing"
)

// A piece of an answer is found in capitals or not, and only near its beginning: an answer can be as long as its server likes.
func TestWhatTheWordsOfAMakerMean(t *testing.T) {
	p := Provider{Faults: []Fault{{Words: "No more Äpfel", Means: MeansLimit}, {Code: "who", Means: MeansSignIn}, {Words: "only said"}}}
	begin := strings.Repeat("é", 1000)
	for text, want := range map[string]string{
		"":                         "",
		"There are NO MORE ÄPFEL.": MeansLimit,
		begin + "no more äpfel":    MeansLimit,
		"This is only said.":       "",
		strings.Repeat("é", 1<<20) + "no more äpfel": "",
	} {
		if is := p.Means(400, text); is != want {
			t.Errorf("%.40q and so on, %d bytes, means %q", text, len(text), is)
		}
	}
	if is := p.Means(400, "", "what", "who"); is != MeansSignIn {
		t.Errorf("its code means %q", is)
	}
}

// What an answer costs does not grow with the number of sentences that a maker has: the answer is read once.
func TestAnAnswerIsReadOnceForAllTheWordsOfAMaker(t *testing.T) {
	text := strings.Repeat("É", 1<<15)
	copies := func(n int) float64 {
		var p Provider
		for i := range n {
			p.Faults = append(p.Faults, Fault{Words: fmt.Sprintf("word %d", i), Means: MeansLimit})
		}
		return testing.AllocsPerRun(3, func() { p.Means(400, text) })
	}
	if one, many := copies(1), copies(50); many > one {
		t.Errorf("for one sentence it takes %v pieces of memory, for fifty %v", one, many)
	}
}
