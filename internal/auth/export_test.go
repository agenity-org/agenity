package auth

import "time"

// SetClock lets a test say what time it is.
func SetClock(p *OIDCProvider, now func() time.Time) { p.now = now }
