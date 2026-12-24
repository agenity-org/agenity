package style

import (
	"fmt"
	"os"
)

// useANSI reports whether direct ANSI output is desired for the current
// stdout. Honours the NO_COLOR convention + FORCE_COLOR override.
func useANSI() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if os.Getenv("FORCE_COLOR") != "" {
		return true
	}
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

var ansiEnabled = useANSI()

// Sprint formats text with a single foreground color.
func Sprint(c Color, text string) string {
	if !ansiEnabled {
		return text
	}
	return fmt.Sprintf("\033[38;2;%d;%d;%dm%s\033[0m", c>>16, c>>8&0xff, c&0xff, text)
}

// SprintBold combines bold + color.
func SprintBold(c Color, text string) string {
	if !ansiEnabled {
		return text
	}
	return "\033[1m" + Sprint(c, text)
}
