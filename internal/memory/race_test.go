//go:build race

package memory

import "time"

// tookTooLong is how long a text may take. Without the race detector the longest one here needs 65 ms, with it 24 times as long, and on a busy machine twice that.
const tookTooLong = 30 * time.Second
