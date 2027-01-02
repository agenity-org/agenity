package cmd

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/pinned"
	"github.com/agenity-org/agenity/internal/runtime"
)

const (
	forOthers  = 350 << 20 // bytes of memory that stay free beside what the agents come to
	mostAtOnce = 2         // pages, however large the computer is
)

// scanFiles are what it takes to read scans (docs/adr/0044, 8). The image of an installation has them, AGENITY_SCAN_FILES
// says where, and then nothing is ever fetched. On somebody's computer they come from the release of this program, when a
// person wants it.
func scanFiles(stateDir string, rt *runtime.Runtime) memory.ScanFiles {
	f := memory.ScanFiles{
		Who:  func(repo string) (ocr.By, error) { return rt.ScanTool(rt.ProjectAt(repo)) },
		Many: func(takes int64) int { return readersAtOnce(goruntime.NumCPU(), takes, rt.MemoryLeft) },
		Dir:  os.Getenv("CHEPHERD_SCAN_FILES"),
	}
	if f.Dir == "" {
		f.Dir, f.From = filepath.Join(stateDir, "scan-files"), func(f pinned.File) string { return scanFilesAt(Version) + f.Name }
	}
	return f
}

func scanFilesAt(version string) string {
	const releases = "https://github.com/agenity-org/agenity/releases/"
	if version == "dev" || strings.Contains(version, "-") { // built between two releases
		return releases + "latest/download/"
	}
	return releases + "download/v" + version + "/"
}

// readersAtOnce is how many pages may be read at the same time, when one takes so many bytes of memory: never more than half of the processors, and none when the
// agents need the memory.
func readersAtOnce(processors int, takes int64, free func() (int64, bool)) int {
	many := max(min(processors/2, mostAtOnce), 1)
	if bytes, known := free(); known {
		many = min(many, int(max(bytes-forOthers, 0)/takes))
	}
	return many
}
