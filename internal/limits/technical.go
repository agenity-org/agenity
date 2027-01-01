package limits

import (
	_ "embed"
	"strings"
	"sync"
)

// Number is a technical one of the program: how many bytes a packet has, the code of a protocol, the pause between two tries. It steers no
// work, so a person reads it and nobody changes it here. TestEveryNumberHasItsPlace keeps the list as the code is.
type Number struct {
	Where string `json:"where"` // the folder of the code
	Name  string `json:"name"`  // there
	Value string `json:"value"` // with its unit, where the code says one
	What  string `json:"what"`
}

//go:embed technical.tsv
var technical string

// Technical are all of them, by where they are.
var Technical = sync.OnceValue(func() (all []Number) {
	for line := range strings.Lines(technical) {
		if f := strings.Split(strings.TrimRight(line, "\n"), "\t"); len(f) == 4 && !strings.HasPrefix(line, "#") {
			all = append(all, Number{f[0], f[1], f[2], f[3]})
		}
	}
	return all
})
