//go:build !race

package ledger

// watched says that the race detector looks at each access to the memory, which takes many times as long.
const watched = false
