package cmd

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/agenity-org/agenity/deploy"
	"github.com/agenity-org/agenity/internal/buildings"
	"github.com/agenity-org/agenity/internal/rooms"
	"github.com/agenity-org/agenity/internal/runtimehttp"
)

// openBuildings are the clusters somewhere else that call this Agenity (docs/adr/0045). direct is its address
// without a sign-in in front, publicURL the one at which people open it, hub the one through which it is
// reached without an address. images are those that whoever runs it has named.
// They have a key of their own: a room at the hub belongs to one key.
func openBuildings(ctx context.Context, stateDir, direct, publicURL, hub, home string, images deploy.Images) (*runtimehttp.Clusters, error) {
	key, err := lineKey(filepath.Join(stateDir, "buildings.key"))
	if err != nil {
		return nil, err
	}
	all, err := buildings.Open(stateDir, key, func(text string) { fmt.Fprintln(os.Stderr, "[buildings] "+text) })
	if err != nil {
		return nil, err
	}
	c := &runtimehttp.Clusters{Buildings: all, Version: Version}
	if images, err = deploy.ImagesOf(images, Version); err != nil {
		c.NoChart = err.Error()
	} else if c.ChartName, c.Chart, err = deploy.Chart(Version, images); err != nil {
		return nil, err
	}
	c.From, c.Images = images.Registries(), []string{images.Agenity, images.Agents}
	c.To, c.Why = whereBuildingsCall(direct, publicURL, hub)
	if strings.HasPrefix(c.To, overHub) {
		room := newHubRoom(rooms.Room{Hub: hub, Key: key, Home: home}, all.Host()) // it has to hear of all that are let in
		var once sync.Once
		c.Added = func() { once.Do(func() { go room.keep(ctx) }) }
		if len(all.List()) > 0 {
			c.Added()
		}
	}
	all.LetIn()
	go all.Watch(ctx)
	return c, nil
}

// whereBuildingsCall is the address of this Agenity for a cluster somewhere else: its own when it has
// one that another computer can reach, and of two the one without a sign-in in front, else the hub, else
// none, and why.
func whereBuildingsCall(direct, publicURL, hub string) (to, why string) {
	publicURL = cmp.Or(direct, publicURL)
	at, err := url.Parse(publicURL)
	itself := func(host string) bool {
		ip := net.ParseIP(host)
		return host == "localhost" || strings.HasSuffix(host, ".localhost") || ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
	}
	switch {
	case publicURL != "" && err == nil && at.Host != "" && !itself(at.Hostname()):
		at.Scheme = map[string]string{"https": "wss"}[at.Scheme]
		if at.Scheme == "" {
			at.Scheme = "ws"
		}
		return at.Scheme + "://" + at.Host + strings.TrimRight(at.Path, "/") + runtimehttp.BuildingPath, ""
	case hub != "":
		return overHub + strings.TrimRight(hub, "/"), ""
	}
	return "", "This Agenity has no address that a cluster somewhere else can call. Whoever runs it says the address with --public-url (AGENITY_PUBLIC_URL), or connects it to a hub with --hub-url."
}
