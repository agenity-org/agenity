package e2e

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"
)

// An agent without a container of its own runs as the same user as Agenity. It reads neither what Agenity was started with, nor its
// memory. This test is such a program. Its files such an agent can read, so the page hears that there are no containers.
func TestNobodyReadsTheMemoryOfAgenity(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads all")
	}
	h := newHouse(t, ".local/state/chepherd")
	h.starts()
	for _, name := range []string{"environ", "mem", "maps"} {
		f, err := os.Open(fmt.Sprintf("/proc/%d/%s", h.cmd.Process.Pid, name))
		if err == nil {
			_, err = f.Read(make([]byte, 1))
			_ = f.Close()
		}
		if !errors.Is(err, fs.ErrPermission) {
			t.Errorf("%s of Agenity: %v", name, err)
		}
	}
	if now := h.get("/api/v1/setup"); !strings.Contains(now, `"beside":true`) {
		t.Errorf("the page hears of the Git accounts: %s", now)
	}
}
