package steps

import (
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

var boot = sync.OnceValue(func() string {
	text, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(text))
})

// here is now on this computer. CLOCK_BOOTTIME goes on while a laptop sleeps, and nobody can set it.
func here() Moment {
	m := Moment{Wall: time.Now().Round(0)}
	var up unix.Timespec
	if unix.ClockGettime(unix.CLOCK_BOOTTIME, &up) == nil {
		m.Boot, m.Up = boot(), time.Duration(up.Nano())
	}
	return m
}
