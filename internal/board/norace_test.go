//go:build !race

package board

import "time"

// tableMayTake is the bar of the page, 300 ms. With the race detector the same table needs up to 40 times as long.
const tableMayTake = 300 * time.Millisecond
