package drive

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
)

// parents says of each process which one started it.
func parents() map[int]int {
	all := map[int]int{}
	files, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue // it has ended
		}
		pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(f)))
		// The name stands in brackets and can have any sign in it: "1 (a) b) S 0 ...".
		if at := bytes.LastIndexByte(b, ')'); at >= 0 {
			if rest := bytes.Fields(b[at+1:]); len(rest) > 1 {
				all[pid], _ = strconv.Atoi(string(rest[1]))
			}
		}
	}
	return all
}
