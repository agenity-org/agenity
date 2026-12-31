//go:build !race

package credential

// ofOneLine is how many characters the line has. The race detector looks at each access to the memory, and a megabyte takes minutes with it.
const ofOneLine = 1 << 20
