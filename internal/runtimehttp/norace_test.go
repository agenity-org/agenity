//go:build !race

package runtimehttp

// watched says that the race detector looks at each access to the memory, which takes up to 60 times as long.
const watched = false
