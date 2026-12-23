package cmd

import (
	"runtime/debug"
	"testing"

	"github.com/agenity-org/agenity/internal/runtimehttp"
)

func TestVersionOfABuildWithoutFlags(t *testing.T) {
	built := func(v string) func() (*debug.BuildInfo, bool) {
		return func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{Main: debug.Module{Version: v}}, true
		}
	}
	for _, c := range []struct{ set, recorded, want string }{
		{"0.9.6", "v0.9.5", "0.9.6"},
		{"dev", "v0.9.6", "0.9.6"},
		{"dev", "(devel)", "dev"},
		{"dev", "", "dev"},
	} {
		if got := versionOr(c.set, built(c.recorded)); got != c.want {
			t.Errorf("versionOr(%q) with %q recorded = %q, want %q", c.set, c.recorded, got, c.want)
		}
	}
}

func TestDashboardGetsTheVersion(t *testing.T) {
	if runtimehttp.Version != Version {
		t.Errorf("the dashboard is told %q, the program is %q", runtimehttp.Version, Version)
	}
}
