package mcpserver

import (
	"encoding/json"
	"net/http"

	"github.com/agenity-org/agenity/internal/browsers"
)

// handleBrowsers answers the program that runs the commands of a project, which an agent starts in its folder: who has the browsers for the tests of the project that it
// works in, and with ?version= and ?processor= which files one of these is. The second is for a tool that only the daemon can ask.
func (s *Server) handleBrowsers(w http.ResponseWriter, r *http.Request) {
	by, ok := s.caller(r, "")
	if !ok || !by.agent {
		http.Error(w, errNoCaller, http.StatusUnauthorized)
		return
	}
	project := ""
	if _, info := s.rt.Get(by.Name); info != nil {
		project = info.Team
	}
	choice, answer := s.rt.Browsers(project), any(nil)
	if version := r.URL.Query().Get("version"); version == "" {
		answer = choice
	} else if choice.Why != "" || choice.By.Tool == nil || choice.By.Mark == "" { // one without a mark is part of each program
		http.Error(w, "nobody here is asked for the files of a browser", http.StatusNotFound)
		return
	} else {
		files, err := choice.By.Tool.Files(r.Context(), nil, version, r.URL.Query().Get("processor"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		answer = struct {
			Files []browsers.File `json:"files"`
		}{files}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(answer)
}
