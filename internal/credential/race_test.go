//go:build race

package credential

import "time"

// ofOneLine is how many characters the line has. The race detector looks at each access to the memory, and a megabyte takes minutes with it.
const ofOneLine = 1 << 17

// manyNotesTake is the most that the processors work for two times as many characters of notes: 27 to 32 seconds are usual.
const manyNotesTake = 50 * time.Second
