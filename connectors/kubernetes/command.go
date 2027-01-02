package kubernetes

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

	"github.com/agenity-org/agenity/connectors/kubernetes/pods"
	"github.com/agenity-org/agenity/internal/places"
)

// starter is what the command was told.
type starter struct {
	places.Around
	settings                              pods.Settings
	listen, from, askCPU, key, here, pass string
}

func command(with places.Around) *cobra.Command {
	p := &starter{Around: with, settings: pods.Settings{Say: log.Printf}}
	is := &cobra.Command{
		Use:    "pods",
		Short:  "The small program that starts agents as Pods on Kubernetes (used by the Helm chart; not interactive)",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE:   func(*cobra.Command, []string) error { return p.run() },
	}
	f, s := is.Flags(), &p.settings
	f.StringVar(&p.listen, "listen", ":9091", "where Agenity hands in its orders")
	f.StringVar(&p.from, "from", "", "the service account of Agenity, system:serviceaccount:<namespace>:<name>. Nobody else gets anything")
	f.StringVar(&p.key, "key-secret", "", "Agenity is somewhere else: this program calls it, with the door in AGENITY_LINE, and keeps its own key in this Secret")
	f.StringVar(&p.here, "here", "", "with --key-secret: where its Pods reach this program, ws://<service>:<port>")
	f.StringVar(&p.pass, "pass", ":9092", "with --key-secret: the port at which it passes the lines of its Pods on")
	f.StringVar(&s.Owner, "owner", "agenity", "the name of the installation. It knows its Pods by it")
	f.StringVar(&s.AgentImage, "agent-image", "", "the image of agents")
	f.StringSliceVar(&s.Images, "image", nil, "another image that an order may name; more than once for more")
	f.IntVar(&s.CPUs, "most-cpus", 4, "the most processors for one Pod")
	f.IntVar(&s.MemoryMiB, "most-memory", 8192, "the most memory for one Pod, in MB")
	f.StringVar(&p.askCPU, "ask-cpu", "500m", "the processors that the cluster keeps for an agent. It can use up to its most")
	f.IntVar(&s.AskMemoryMiB, "ask-memory", 1024, "the memory that the cluster keeps for an agent, in MB. It can use up to its most")
	f.StringVar(&s.Disk, "most-disk", "10Gi", "the most disk space for one Pod")
	f.IntVar(&s.Pods, "most-pods", 20, "the most Pods at the same time")
	f.StringSliceVar(&s.PullSecrets, "pull-secret", nil, "a Secret with which the cluster fetches the images")
	f.StringVar(&s.SignIns, "sign-ins", "", "the claim of the volume with the sign-ins of Claude, one folder for each account")
	f.StringToStringVar(&s.Beside, "beside", nil, "the labels of the Pod of Agenity, when that volume can be on one node only")
	f.BoolVar(&s.Accounts, "account-claims", false, "instead of that volume each account of Claude gets a claim of its own, which this program makes. All agents of the account run on one node")
	f.StringVar(&s.AccountClass, "account-class", "", "the storage class of these claims, empty for that of the cluster")
	f.StringVar(&s.AccountSize, "account-size", "1Gi", "the size of each of these claims")
	return is
}

func (c *starter) run() error {
	if (c.from == "") == (c.key == "") || c.settings.AgentImage == "" {
		return errors.New("--agent-image and one of --from and --key-secret are needed: the Helm chart gives them")
	}
	var err error
	if c.settings.AskMilliCPU, err = pods.Millis(c.askCPU); err != nil {
		return fmt.Errorf("--ask-cpu: %w", err)
	} else if c.settings.AskMemoryMiB < 1 {
		return errors.New("--ask-memory: write 1 or more")
	} else if c.settings.Accounts && c.settings.SignIns != "" {
		return errors.New("--account-claims and --sign-ins are two ways for the same thing: choose one")
	}
	cluster, own, err := pods.InCluster()
	if err != nil {
		return err
	}
	c.settings.Namespace = own
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	p := pods.New(cluster, c.settings)
	go p.Run(ctx)
	if c.key != "" {
		return c.callsHome(ctx, cluster, p)
	}
	s := &http.Server{Addr: c.listen, Handler: &pods.Handler{Pods: p, From: c.from}, ReadHeaderTimeout: 10 * time.Second}
	defer context.AfterFunc(ctx, func() { _ = s.Close() })()
	log.Printf("Agenity starts its Pods in %s, for %s", c.settings.Namespace, c.from)
	if err := s.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
