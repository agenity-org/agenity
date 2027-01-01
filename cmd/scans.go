package cmd

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/runtime"
)

const (
	forReader  = 300 << 20 // bytes of memory that one page at a time takes
	forOthers  = 350 << 20 // that stay free beside what the agents come to
	mostAtOnce = 2         // pages, however large the computer is
)

// scanFiles are what it takes to read scans (docs/adr/0044, 8). The image of an installation has them, AGENITY_SCAN_FILES
// says where, and then nothing is ever fetched. On somebody's computer they come from the release of this program, when a
// person wants it.
func scanFiles(stateDir string, rt *runtime.Runtime) memory.ScanFiles {
	many := func() int { return readersAtOnce(goruntime.NumCPU(), rt.MemoryLeft) }
	if dir := os.Getenv("CHEPHERD_SCAN_FILES"); dir != "" {
		return memory.ScanFiles{Dir: dir, Many: many}
	}
	return memory.ScanFiles{
		Dir:  filepath.Join(stateDir, "scan-files"),
		From: func(f ocr.File) string { return scanFilesAt(Version) + f.Name },
		Many: many,
	}
}

func scanFilesAt(version string) string {
	const releases = "https://github.com/agenity-org/agenity/releases/"
	if version == "dev" || strings.Contains(version, "-") { // built between two releases
		return releases + "latest/download/"
	}
	return releases + "download/v" + version + "/"
}

// readersAtOnce is how many pages may be read at the same time: never more than half of the processors, and none when the
// agents need the memory.
func readersAtOnce(processors int, free func() (int64, bool)) int {
	many := max(min(processors/2, mostAtOnce), 1)
	if bytes, known := free(); known {
		many = min(many, int(max(bytes-forOthers, 0)/forReader))
	}
	return many
}
