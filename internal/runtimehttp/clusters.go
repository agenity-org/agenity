package runtimehttp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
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
	// Chart is the chart that the command installs, and Version which one of it.
	Chart, Version string
	// Added is called when one is expected.
	Added func()
}

// noClusters is why there are none, for a person.
const noClusters = "This Agenity takes no clusters from somewhere else."

type shownClusters struct {
	Clusters []buildings.Shown `json:"clusters"`
	// To is the address that they call, for a person who opens a way out for it. Why says why nobody can.
	To  string `json:"to,omitempty"`
	Why string `json:"why,omitempty"`
}

// expected is one with the command that connects it. The command is shown once.
type expected struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Command string    `json:"command"`
	Until   time.Time `json:"until"`
}

// clusters answers GET /api/v1/clusters.
func (s *Server) clusters(w http.ResponseWriter, _ *http.Request) {
	if s.Clusters == nil {
		writeJSON(w, http.StatusOK, shownClusters{Clusters: []buildings.Shown{}, Why: noClusters})
		return
	}
	is := shownClusters{Clusters: s.Clusters.List(), Why: s.Clusters.Why}
	if s.Clusters.To != "" {
		is.To = line.Address(s.Clusters.To)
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
	s.connect(w, func(to string) (buildings.Building, line.Door, error) { return s.Clusters.Add(want.Name, to) }, "is expected")
}

// clusterAgain answers POST /api/v1/clusters/{id}/again with a new command for one that is known.
func (s *Server) clusterAgain(w http.ResponseWriter, r *http.Request) {
	s.connect(w, func(to string) (buildings.Building, line.Door, error) { return s.Clusters.Again(r.PathValue("id"), to) }, "is expected anew")
}

func (s *Server) connect(w http.ResponseWriter, invite func(to string) (buildings.Building, line.Door, error), what string) {
	switch {
	case s.Clusters == nil:
		writeJSON(w, http.StatusConflict, map[string]any{"error": noClusters})
		return
	case s.Clusters.To == "":
		writeJSON(w, http.StatusConflict, map[string]any{"error": s.Clusters.Why})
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
	writeJSON(w, http.StatusOK, expected{ID: one.ID, Name: one.Name, Command: s.Clusters.command(door), Until: time.Now().Add(buildings.Lasts).UTC()})
}

// command is the one line with which a person connects a cluster, also one where the program is
// already: then it takes the new token and the version of this Agenity. The door is written so that no shell
// and no Helm finds a sign of its own in it.
func (c *Clusters) command(door line.Door) string {
	version := ""
	if c.Version != "" {
		version = " --version " + c.Version
	}
	return "helm upgrade --install agenity-here " + c.Chart + version + " --namespace agenity --create-namespace --set-string home.line=" + door.Plain()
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
