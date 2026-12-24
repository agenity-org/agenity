package cmd

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
)

// release matches the version of a release, which needs the dashboard of its own tag.
// `make build` leaves the v of the tag in it, and gives other builds more than three
// numbers, or only the commit.
var release = regexp.MustCompile(`^v?(\d+\.\d+\.\d+)$`)

// whereToGo tells the person who started Agenity where the dashboard is, or why
// there is none and how to get it. inside says that the program contains one.
func whereToGo(listen, webDir string, inside bool) string {
	if listen == "" {
		return "Agenity is up, without the dashboard: --listen is empty."
	}
	served, why := inside, "this program does not contain it"
	if webDir != "" {
		page := filepath.Join(webDir, "app", "index.html")
		_, err := os.Stat(page)
		served, why = err == nil, "there is no "+page
	}
	if served {
		host, port, _ := net.SplitHostPort(listen)
		if host == "" || net.ParseIP(host).IsUnspecified() { // it listens on every address
			host = "127.0.0.1"
		}
		return "Agenity is up.\nDashboard: http://" + net.JoinHostPort(host, port) + "/app/"
	}
	if inside {
		return "Agenity is up, but without the dashboard: " + why + ".\nThis program contains one. To get it, start Agenity without --web-dir."
	}
	branch := ""
	if v := release.FindStringSubmatch(Version); v != nil {
		branch = "--branch v" + v[1] + " "
	}
	return fmt.Sprintf(`Agenity is up, but without the dashboard: %s.
To get it, build it with git and Node 22, and start Agenity with it:
  git clone %shttps://github.com/agenity-org/agenity
  (cd agenity/web && npm ci && npm run build)
  %s run --web-dir agenity/web/dist
`, why, branch, commandName(os.Args[0]))
}
