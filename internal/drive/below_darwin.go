package drive

import (
	"os/exec"
	"strconv"
	"strings"
)

// parents says of each process which one started it.
func parents() map[int]int {
	all := map[int]int{}
	out, _ := exec.Command("/bin/ps", "-axo", "pid=,ppid=").Output()
	for one := range strings.Lines(string(out)) {
		if f := strings.Fields(one); len(f) == 2 {
			pid, _ := strconv.Atoi(f[0])
			all[pid], _ = strconv.Atoi(f[1])
		}
	}
	return all
}
