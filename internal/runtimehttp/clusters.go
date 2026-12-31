package runtimehttp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/buildings"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/runtime"
)

// BuildingPath is where the clusters somewhere else call (docs/adr/0045). It asks nobody for a sign-in:
// whoever comes there has to show a key that Agenity knows, or the token of a command, over SSH.
const BuildingPath = "/building"

// Clusters are those that call this Agenity.
type Clusters struct {
	*buildings.Buildings
	// To is where they call. "" when this Agenity has no address that they could reach, and Why says that.
	To, Why string
	// Chart is the chart that the command installs, as a file, and ChartName its name. NoChart is why there is none.
	Chart              []byte
	ChartName, NoChart string
	// Images are the two that such a cluster fetches with that chart, and From the registries that have them.
	Images, From []string
	// Version of this Agenity.
	Version string
	// Added is called when one is expected.
	Added func()
}

// noClusters is why there are none, for a person.
const noClusters = "This Agenity takes no clusters from somewhere else."

type shownClusters struct {
	Clusters []shownCluster `json:"clusters"`
	// To is the address that they call, for a person who opens a way out for it, and From are the registries with
	// the Images. Why says why nobody can.
	To      string   `json:"to,omitempty"`
	From    []string `json:"from,omitempty"`
	Images  []string `json:"images,omitempty"`
	Why     string   `json:"why,omitempty"`
	Version string   `json:"version,omitempty"` // of this Agenity
}

type shownCluster struct {
	buildings.Shown
	Remove string `json:"remove"`          // the command that takes away what the first one has installed there
	Other  bool   `json:"other,omitempty"` // the program there is of another version than this Agenity
}

// expected is one with the command that connects it. The command is shown once.
type expected struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Command string    `json:"command"`
	Until   time.Time `json:"until"`
	File    string    `json:"file,omitempty"`   // where the page has the chart, when the person has to fetch it themself first
	Unseen  string    `json:"unseen,omitempty"` // why nobody knows whether a cluster gets through to this Agenity
	Look    string    `json:"look"`             // the command that shows what the program there says
}

// clusters answers GET /api/v1/clusters.
func (s *Server) clusters(w http.ResponseWriter, _ *http.Request) {
	if s.Clusters == nil {
		writeJSON(w, http.StatusOK, shownClusters{Clusters: []shownCluster{}, Why: noClusters})
		return
	}
	is := shownClusters{Clusters: []shownCluster{}, Why: cmp.Or(s.Clusters.Why, s.Clusters.NoChart), Version: s.Clusters.Version}
	for _, one := range s.Clusters.List() {
		is.Clusters = append(is.Clusters, shownCluster{Shown: one, Remove: "helm uninstall " + release(one.ID) + " --namespace agenity",
			Other: one.Version != "" && one.Version != s.Clusters.Version})
	}
	if is.Why == "" {
		is.To, is.From, is.Images = line.Address(s.Clusters.To), s.Clusters.From, s.Clusters.Images
	}
	writeJSON(w, http.StatusOK, is)
}

// addCluster answers POST /api/v1/clusters {"name"} with the command for it.
func (s *Server) addCluster(w http.ResponseWriter, r *http.Request) {
	var want struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&want); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "The name cannot be read."})
		return
	}
	s.connect(w, r, func(to string) (buildings.Building, line.Door, error) { return s.Clusters.Add(want.Name, to) }, "is expected")
}

// clusterAgain answers POST /api/v1/clusters/{id}/again with a new command for one that is known.
func (s *Server) clusterAgain(w http.ResponseWriter, r *http.Request) {
	s.connect(w, r, func(to string) (buildings.Building, line.Door, error) { return s.Clusters.Again(r.PathValue("id"), to) }, "is expected anew")
}

func (s *Server) connect(w http.ResponseWriter, r *http.Request, invite func(to string) (buildings.Building, line.Door, error), what string) {
	switch {
	case s.Clusters == nil:
		writeJSON(w, http.StatusConflict, map[string]any{"error": noClusters})
		return
	case s.Clusters.To == "" || s.Clusters.NoChart != "":
		writeJSON(w, http.StatusConflict, map[string]any{"error": cmp.Or(s.Clusters.Why, s.Clusters.NoChart)})
		return
	}
	shut, unseen := s.Clusters.reached(r.Context())
	if shut != "" {
		writeJSON(w, http.StatusConflict, map[string]any{"error": shut})
		return
	}
	one, door, err := invite(s.Clusters.To)
	if err != nil {
		s.noCluster(w, err)
		return
	}
	if s.Clusters.Added != nil {
		s.Clusters.Added()
	}
	s.rt.RecordEvent(runtime.Event{Kind: "cluster_expected", Actor: "person", Body: fmt.Sprintf("The cluster %s %s.", one.Name, what)})
	w.Header().Set("Cache-Control", "no-store") // the token of the command is in it
	is := expected{ID: one.ID, Name: one.Name, Command: s.Clusters.command(one.ID, door), Until: time.Now().Add(buildings.Lasts).UTC(), Unseen: unseen,
		Look: "kubectl --namespace agenity logs deployment/" + release(one.ID) + "-pods"}
	if s.Clusters.chartAt() == "" {
		is.File = BuildingPath + "/" + s.Clusters.ChartName
	}
	writeJSON(w, http.StatusOK, is)
}

// release is the name under which Helm knows what is installed there. It is another one for each connection,
// else a second Agenity would silently take the place of the first in one cluster.
func release(id string) string { return "agenity-" + id }

// command is the one line with which a person connects a cluster, also one where the program is
// already: then it takes the new token, the version of this Agenity, and keeps what they have set there. The door
// is written so that no shell and no Helm finds a sign of its own in it.
func (c *Clusters) command(id string, door line.Door) string {
	return "helm upgrade --install " + release(id) + " " + cmp.Or(c.chartAt(), "./"+c.ChartName) +
		" --namespace agenity --create-namespace --reset-then-reuse-values --set-string home.line=" + door.Plain()
}

// chartAt is where a cluster finds the chart: at the address that it calls anyway. A hub passes lines on and has
// no files, so it is "" there, and the person takes the chart from the page.
func (c *Clusters) chartAt() string {
	at, err := url.Parse(c.To)
	if err != nil || at.Scheme != "ws" && at.Scheme != "wss" {
		return ""
	}
	at.Scheme = map[string]string{"ws": "http", "wss": "https"}[at.Scheme]
	return at.JoinPath(c.ChartName).String()
}

// reached tries the way that a cluster will take, without a sign-in as it has none. shut says that somebody else
// answers there, as a sign-in in front of Agenity does: then no cluster gets through. unseen says that nobody
// answers this computer, which need not say anything about another one.
func (c *Clusters) reached(ctx context.Context) (shut, unseen string) {
	at := c.chartAt()
	if at == "" {
		return "", ""
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at, nil)
	if err != nil {
		return "", err.Error()
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		var no *url.Error
		if errors.As(err, &no) {
			err = no.Err
		}
		return "", fmt.Sprintf("Agenity itself does not reach its address %s (%v). So it has not seen whether a cluster does.", line.Address(c.To), err)
	}
	defer resp.Body.Close()
	got, err := io.ReadAll(io.LimitReader(resp.Body, int64(len(c.Chart))+1))
	if err == nil && resp.StatusCode == http.StatusOK && bytes.Equal(got, c.Chart) {
		return "", ""
	}
	what := fmt.Sprintf("answers with %d", resp.StatusCode)
	if to, err := resp.Location(); err == nil {
		what = "sends everybody on to " + to.Host
	}
	path, _ := url.Parse(at)
	return fmt.Sprintf("Something in front of this Agenity %s before anybody reaches it, as a sign-in does. A cluster has none, so it does not get through. "+
		"Whoever runs this Agenity lets everything under %s through without one, because Agenity itself asks there for a key, or gives it an address of its own with --direct-listen and --direct-address.",
		what, strings.TrimSuffix(path.Path, "/"+c.ChartName)), ""
}

// chart answers with the chart, to everybody: Helm brings no sign-in, and there is no secret in it. An older
// name gets it too, because Agenity can have become a newer one since the command was made.
func (s *Server) chart(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	if s.Clusters == nil || len(s.Clusters.Chart) == 0 || !strings.HasPrefix(name, "agenity-") || !strings.HasSuffix(name, ".tgz") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+s.Clusters.ChartName+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(s.Clusters.Chart)
}

// ForClusters is what a cluster somewhere else needs of this Agenity, and nothing else: where it calls, and the
// chart. It is for an address without a sign-in in front.
func (s *Server) ForClusters(mux interface {
	HandleFunc(string, func(http.ResponseWriter, *http.Request))
}) {
	mux.HandleFunc("GET "+BuildingPath, s.building)
	mux.HandleFunc("GET "+BuildingPath+"/{file}", s.chart)
}

// removeCluster answers DELETE /api/v1/clusters/{id}.
func (s *Server) removeCluster(w http.ResponseWriter, r *http.Request) {
	if s.Clusters == nil {
		s.noCluster(w, buildings.ErrUnknown)
		return
	}
	one, err := s.Clusters.Remove(r.PathValue("id"))
	if err != nil {
		s.noCluster(w, err)
		return
	}
	s.rt.RecordEvent(runtime.Event{Kind: "cluster_removed", Actor: "person", Body: fmt.Sprintf("The cluster %s was taken out.", one.Name)})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) noCluster(w http.ResponseWriter, err error) {
	var wrong *buildings.Wrong
	switch {
	case errors.As(err, &wrong):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": wrong.Why})
	case errors.Is(err, buildings.ErrUnknown):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "There is no such cluster (any more)."})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "It cannot be written down: " + err.Error()})
	}
}

// building is where they call.
func (s *Server) building(w http.ResponseWriter, r *http.Request) {
	if s.Clusters == nil {
		http.NotFound(w, r)
		return
	}
	s.Clusters.Host().ServeHTTP(w, r)
}
