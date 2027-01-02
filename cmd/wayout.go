package cmd

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/apart"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/wayout"
)

var (
	wayOutDoor   = wayout.Door{Log: os.Stdout}
	wayOutOwn    string
	wayOutListen string
	wayOutApart  int
	wayOutCmd    = &cobra.Command{
		Use:    "way-out",
		Short:  "The small program that carries the calls of Agenity to what people have connected (used by the Helm chart; not interactive)",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE:   func(*cobra.Command, []string) error { return runWayOut() },
	}
)

func init() {
	f := wayOutCmd.Flags()
	f.StringVar(&wayOutListen, "listen", ":9093", "where Agenity asks for a connection")
	f.StringVar(&wayOutDoor.From, "from", "", "the service account of Agenity, system:serviceaccount:<namespace>:<name>. Nobody else gets one")
	f.StringVar(&wayOutOwn, "own", "", "a token of this program's own account. It is shown to nobody, and proves the public keys of the cluster that Agenity brings along")
	f.StringVar(&wayOutDoor.Not, "not", "", "the domains of the installation itself, with commas between them. It leads to none of them")
	f.IntVar(&wayOutDoor.Most, "most", 256, "the most connections at the same time")
	f.DurationVar(&wayOutDoor.Still, "still", 10*time.Minute, "how long a connection may be without a byte")
	f.IntVar(&wayOutApart, "apart", 0, "the step of docs/adr/0094 on which the Helm chart counts. An image that does not keep it does not start")
	rootCmd.AddCommand(wayOutCmd)
}

func runWayOut() error {
	if wayOutDoor.From == "" || wayOutDoor.Most < 1 || wayOutDoor.Still <= 0 {
		return errors.New("--from and --own are needed, and --most and --still are more than 0: the Helm chart gives them")
	}
	if wayOutApart > apart.Holds {
		return fmt.Errorf("--apart: this image keeps step %d of docs/adr/0094, and the Helm chart counts on step %d. Take a newer image", apart.Holds, wayOutApart)
	}
	if _, err := os.Stat(wayOutOwn); err != nil {
		return fmt.Errorf("--own: %w", err)
	}
	knows := places.OwnCluster().Knows
	if knows == nil {
		return errors.New("this image has no connector for a cluster, so nobody here knows who calls")
	}
	who := knows(wayOutOwn)
	wayOutDoor.WhoIs, wayOutDoor.Hear = who.WhoIs, who.Hear
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	s := &http.Server{Addr: wayOutListen, Handler: &wayOutDoor, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 32 << 10}
	defer context.AfterFunc(ctx, func() { _ = s.Close() })()
	log.Printf("the way out is open for %s", wayOutDoor.From)
	if err := s.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
