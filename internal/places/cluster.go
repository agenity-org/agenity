package places

import (
	"context"
	"crypto/ed25519"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/line"
)

// Cluster is what a connector brings for the cluster in which Agenity itself runs. Agenity has no right there: it hands its orders to a small
// program beside it (Starter), and that one belongs to the connector. See docs/adr/0105-where-agents-run-is-a-connector-too.md.
type Cluster struct {
	// Switch and Most are the settings of the chart of Agenity with which whoever runs the installation lets agents start there, and gives
	// one container more.
	Switch, Most string
	// Command is that program: a command of this image, which the chart starts in a container of its own, with rights that Agenity does not have.
	Command func(Around) *cobra.Command
	// Knows says whose token one is, in a program without a way to the cluster. own is a file with a token of that program itself.
	Knows func(own string) Knows
}

// Around is what the program gives to the command of a connector.
type Around struct {
	Version func() string
	// Dial opens the way through a door that is a hub. It gives nil for one that is an address: the line opens that itself.
	Dial func(line.Door, ed25519.PrivateKey) Dials
}

// Dials opens one connection.
type Dials = func(context.Context) (net.Conn, error)

// Knows is who a program of a cluster is, by a token that the cluster has signed. Hear takes the public keys of the cluster that somebody
// brings, and whoever brings them is not believed.
type Knows interface {
	WhoIs(ctx context.Context, token, audience string) (string, error)
	Hear(keys []byte)
}

var clusters builtin.Tools[Cluster]

// BringCluster adds one. file is the connector.yaml of its connector, and its ID that of the place in the register.
func BringCluster(file []byte, is Cluster) { clusters.Register(file, is) }

// IsCluster says whether a place is the cluster in which Agenity itself runs.
func IsCluster(place string) bool { return clusters.Has(place) }

// InCluster says that Agenity runs in a cluster, whether the image has a connector for it or not: nobody has a container engine there, and no
// person a sign-in of their own.
func InCluster() bool { return os.Getenv("KUBERNETES_SERVICE_HOST") != "" }

// Commands are those of the connectors.
func Commands(with Around) (all []*cobra.Command) {
	for _, id := range clusters.IDs() {
		if is, _ := clusters.Of(id); is.Command != nil {
			all = append(all, is.Command(with))
		}
	}
	return all
}

// OwnCluster has the settings of the chart. They are empty where the image has no connector for it.
func OwnCluster() Cluster {
	for _, id := range clusters.IDs() {
		is, _ := clusters.Of(id)
		return is
	}
	return Cluster{}
}

// At says in which setting of the chart something stands, behind a text that names the chart.
func (c Cluster) At(setting string) string {
	if setting == "" {
		return ""
	}
	return " (" + setting + ")"
}

// Allows is who can let agents start in the cluster, and where.
func (c Cluster) Allows() string {
	return "Whoever runs it can switch that on in the Helm chart" + c.At(c.Switch)
}

// OwnStarter is the program that starts containers in the cluster of Agenity. It has no address where the chart did not set one up.
func OwnStarter() *Starter {
	return &Starter{
		Address: os.Getenv("CHEPHERD_PODS_URL"), TokenFile: os.Getenv("CHEPHERD_PODS_TOKEN_FILE"),
		Client: &http.Client{Timeout: 5 * time.Minute}, // a question about a container waits up to 4 for news
	}
}

// Works says that what the image has for the place of this connector can start something now, or why not.
func Works(ctx context.Context, connector string) error {
	if IsCluster(connector) {
		_, err := OwnStarter().Facts(ctx)
		return err
	}
	return engineWorks(connector)
}

// Has says whether the image has what starts containers for this connector.
func Has(connector string) bool { return HasEngine(connector) || IsCluster(connector) }
