//go:build !linux

package steps

import "time"

func here() Moment { return Moment{Wall: time.Now().Round(0)} }
