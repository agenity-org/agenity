package delivery

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
)

// AuthorsAdapter starts the adapter of a connector for the one who writes it: on their own computer and in their own
// pipeline, without a container. It has the same gate, so a host that the file does not name is refused and named. But
// nothing keeps a program from going around it, so nobody else's adapter is started like this.
type AuthorsAdapter struct{}

// Run is one call, in a folder that is gone afterwards.
func (AuthorsAdapter) Run(ctx context.Context, c connectors.Call) (d connectors.Done, err error) {
	dir, err := os.MkdirTemp("", "agenity-connector-")
	if err != nil {
		return d, err
	}
	defer os.RemoveAll(dir)
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		return d, err
	}
	folder := filepath.Join(dir, "connector")
	if err := c.Files.Write(folder, c.Program); err != nil {
		return d, err
	}
	line, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return d, err
	}
	out := &gate{own: c.Reaches, abroad: c.Abroad, only: true}
	proxy := &http.Server{Handler: out, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = proxy.Serve(line) }()
	defer proxy.Close()
	at, none := "http://"+line.Addr().String(), "localhost,127.0.0.1,::1"
	d, err = connectors.Start(ctx, filepath.Join(folder, filepath.FromSlash(c.Program)), []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + home, "LANG=C.UTF-8",
		"HTTPS_PROXY=" + at, "https_proxy=" + at, "HTTP_PROXY=" + at, "http_proxy=" + at, "NO_PROXY=" + none, "no_proxy=" + none,
	}, c)
	d.Refused, _, _ = out.seen()
	d.Inside = out.led()
	return d, err
}
