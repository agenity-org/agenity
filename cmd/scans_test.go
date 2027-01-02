package cmd

import (
	"path/filepath"
	"testing"

	"github.com/agenity-org/agenity/internal/pinned"
)

func TestWhereTheFilesForScansComeFrom(t *testing.T) {
	const releases = "https://github.com/agenity-org/agenity/releases/"
	for version, want := range map[string]string{
		"0.38.0":      releases + "download/v0.38.0/",
		"0.38.1-next": releases + "latest/download/",
		"dev":         releases + "latest/download/",
	} {
		if got := scanFilesAt(version); got != want {
			t.Errorf("%s: %s", version, got)
		}
	}

	state := t.TempDir()
	t.Setenv("CHEPHERD_SCAN_FILES", "")
	if f := scanFiles(state, nil); f.Dir != filepath.Join(state, "scan-files") || f.From == nil || f.From(pinned.File{Name: "a-model"}) != scanFilesAt(Version)+"a-model" {
		t.Errorf("on a computer of somebody: %+v", f)
	}
	// An installation has them in its image, or not at all: it fetches nothing.
	t.Setenv("CHEPHERD_SCAN_FILES", "/app/scan-files")
	if f := scanFiles(state, nil); f.Dir != "/app/scan-files" || f.From != nil {
		t.Errorf("in an installation: %+v", f)
	}
}

func TestReadersLeaveRoomForTheAgents(t *testing.T) {
	const gb = 1 << 30
	for _, c := range []struct {
		processors int
		free       int64
		known      bool
		want       int
	}{
		{1, 0, false, 1}, {2, 8 * gb, true, 1}, {4, 8 * gb, true, 2}, {64, 64 * gb, true, 2}, // at most two, and half of the processors
		{8, 1050 << 20, true, 2}, {8, 850 << 20, true, 1}, {8, 649 << 20, true, 0}, {8, 100 << 20, true, 0}, {1, 0, true, 0}, // what the agents need comes first
	} {
		if got := readersAtOnce(c.processors, 300<<20, func() (int64, bool) { return c.free, c.known }); got != c.want {
			t.Errorf("%d processors, %d MB free (%v): %d readers", c.processors, c.free>>20, c.known, got)
		}
	}
}
