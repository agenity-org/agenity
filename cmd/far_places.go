package cmd

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/rooms"
	"github.com/agenity-org/agenity/internal/runtime"
)

// runElsewhere makes the places of the register that this Agenity has a way to. What comes back
// is where their containers call home, and the room for those that come over the hub, nil when
// there are none. listen is where Agenity hears those that call without a hub.
func runElsewhere(rt *runtime.Runtime, stateDir, listen string) (*line.Host, *hubRoom, error) {
	key, err := lineKey(filepath.Join(stateDir, "line.key"))
	if err != nil {
		return nil, nil, err
	}
	host, err := line.NewHost(key)
	if err != nil {
		return nil, nil, err
	}
	client := &http.Client{Timeout: 5 * time.Minute} // a question about a Pod waits up to 4 for news
	hub := ""
	if runFlagHubURL != "" {
		hub = overHub + strings.TrimRight(runFlagHubURL, "/")
	}
	all := map[string]runtime.FarPlace{}
	for _, p := range register.Current().Places {
		far := runtime.FarPlace{Image: withTag(p.Image, Version), Stranger: p.Trust == "stranger"}
		switch p.ID {
		case "kubernetes":
			far.Door = os.Getenv("CHEPHERD_LINE_URL")
			far.Brought = far.Door != ""
			if far.Deaf = hearsNobody(far.Door, listen); far.Deaf != "" {
				fmt.Fprintf(os.Stderr, "warning: no agent can start in the place %s: %s\n", p.ID, far.Deaf)
			}
			if far.Brought {
				far.SignIns, far.Apart = signInsThere(os.Getenv("CHEPHERD_PODS_SIGN_INS"))
			}
			far.Place = &places.Kubernetes{Address: os.Getenv("CHEPHERD_PODS_URL"), TokenFile: os.Getenv("CHEPHERD_PODS_TOKEN_FILE"), Client: client}
		case "iogrid":
			levels := make([]places.Level, len(p.Levels))
			for i, l := range p.Levels {
				levels[i] = places.Level(l)
			}
			far.Door = hub
			far.Place = &places.IoGrid{
				Address: p.Address, Key: func() string { return rt.KeyOf(p.Account) }, USD: p.PerHour,
				Internet: p.Internet, Levels: levels, Client: client, Pause: 5 * time.Second,
			}
		default:
			continue
		}
		all[p.ID] = far
	}
	var room *hubRoom
	if hub != "" && callsOverHub() { // it hears from the first container on who may come in
		room = newHubRoom(rooms.Room{Hub: runFlagHubURL, Key: key, Home: runFlagOrgID}, host)
	}
	rt.RunElsewhere(host, all)
	return host, room, nil
}

var isRelease = regexp.MustCompile(`^v?(\d+\.\d+\.\d+)$`)

// withTag names the image that was made with this version, else the newest.
func withTag(image, version string) string {
	if image == "" || strings.Contains(image, "@") || strings.LastIndex(image, ":") > strings.LastIndex(image, "/") {
		return image
	}
	if m := isRelease.FindStringSubmatch(version); m != nil {
		return image + ":v" + m[1]
	}
	return image + ":latest"
}

// callsOverHub says whether a place is open whose containers reach this Agenity only over the
// hub. Without one nobody has to listen there.
func callsOverHub() bool {
	return slices.ContainsFunc(register.Current().Places, func(p register.Place) bool { return p.ID == "iogrid" && p.Ready })
}

// lineKey is the key by which containers know this Agenity again. It is made once.
func lineKey(file string) (ed25519.PrivateKey, error) {
	seed, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		seed = make([]byte, ed25519.SeedSize)
		_, _ = rand.Read(seed) // never fails, see its documentation
		err = os.WriteFile(file, seed, 0o600)
	}
	if err != nil {
		return nil, err
	}
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("%s is no key. Take it away, and Agenity makes a new one", file)
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// signInsThere reads what the chart says about the sign-ins of Claude in the cluster: account when
// each account has a disk of its own, anything else for the volume that Agenity has too.
func signInsThere(says string) (are, apart bool) { return says != "", says == "account" }

// hearsNobody says why a container that calls at door would find nobody, "" when it finds Agenity:
// the port behind it (--mcp-listen) can be open to this computer only. With wss something before
// Agenity ends the encryption, and that can be on this computer.
func hearsNobody(door, listen string) string {
	itself := func(host string) bool {
		ip := net.ParseIP(host)
		return host == "localhost" || ip != nil && ip.IsLoopback()
	}
	at, err := url.Parse(door)
	host, port, bad := net.SplitHostPort(listen)
	if err != nil || bad != nil || at.Scheme != "ws" || itself(at.Hostname()) || !itself(host) {
		return ""
	}
	return fmt.Sprintf("Agenity listens only to its own computer (%s), so an agent there would find nobody at %s. Whoever runs it sets --mcp-listen=0.0.0.0:%s, or CHEPHERD_MCP_LISTEN.", listen, at.Host, port)
}
