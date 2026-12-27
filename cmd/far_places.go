package cmd

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/federation"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/webrtcrtc"
)

// runElsewhere makes the places of the register that this Agenity has a way to. What comes back
// is where their containers call home.
func runElsewhere(rt *runtime.Runtime, stateDir string) (*line.Host, error) {
	key, err := lineKey(filepath.Join(stateDir, "line.key"))
	if err != nil {
		return nil, err
	}
	host, err := line.NewHost(key)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 5 * time.Minute} // a question about a Pod waits up to 4 for news
	hub := ""
	if runFlagHubURL != "" {
		hub = "hub+" + strings.TrimRight(runFlagHubURL, "/") + "/" + orgOnHub(rt)
	}
	all := map[string]runtime.FarPlace{}
	for _, p := range register.Current().Places {
		far := runtime.FarPlace{Image: withTag(p.Image, Version), Stranger: p.Trust == "stranger"}
		switch p.ID {
		case "kubernetes":
			far.Door = os.Getenv("CHEPHERD_LINE_URL")
			far.Brought = far.Door != ""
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
	rt.RunElsewhere(host, all)
	return host, nil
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

// answerOnHub takes the calls of containers that come over the hub, until ctx ends. All of it
// goes out from here, and what is said on a line the hub cannot read.
func answerOnHub(ctx context.Context, me string, home *line.Host) {
	client := &http.Client{Timeout: 30 * time.Second}
	ice := webrtcrtc.Config{}
	if relay, err := webrtcrtc.FetchHubTURN(ctx, client, runFlagHubURL, me); err != nil {
		fmt.Fprintf(os.Stderr, "warning: the hub has no relay for agents on other computers, so some of them may not reach this one: %v\n", err)
	} else {
		ice = webrtcrtc.MergeTURN(ice, relay)
	}
	answerer := federation.NewHubAnswerer(runFlagHubURL, me, ice, client)
	answerer.Line = home.Serve
	answerer.Start(ctx)
}

// orgOnHub is the name of this Agenity on its hub.
func orgOnHub(rt *runtime.Runtime) string {
	if runFlagOrgID != "" {
		return runFlagOrgID
	}
	return "org-" + rt.InstanceUUID()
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
