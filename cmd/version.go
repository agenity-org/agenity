package cmd

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/runtimehttp"
	"github.com/agenity-org/agenity/web"
)

// Set at build time via -ldflags. See the Makefile.
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildDate = "unknown"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Show version + build info",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("agenity %s\n", Version)
		fmt.Printf("  commit:     %s\n", Commit)
		fmt.Printf("  built:      %s\n", BuildDate)
		fmt.Printf("  go:         %s\n", runtime.Version())
		fmt.Printf("  os/arch:    %s/%s\n", runtime.GOOS, runtime.GOARCH)
		dashboard := "not in this program"
		if web.Dashboard() != nil {
			dashboard = "in this program"
		}
		fmt.Printf("  dashboard:  %s\n", dashboard)
	},
}

func init() {
	Version = versionOr(Version, debug.ReadBuildInfo)
	runtimehttp.Version = Version
	rootCmd.AddCommand(versionCmd)
}

// versionOr gives a build without -ldflags the version Go itself recorded: the
// tag for `go install ...@v0.9.6`, a version made from the commit in a clone.
func versionOr(set string, info func() (*debug.BuildInfo, bool)) string {
	if set != "dev" {
		return set
	}
	if b, ok := info(); ok && strings.HasPrefix(b.Main.Version, "v") {
		return strings.TrimPrefix(b.Main.Version, "v")
	}
	return set
}
