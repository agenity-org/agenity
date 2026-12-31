package runtimehttp

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"

	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// Stop, start and start fresh of an agent that stays in the list. DELETE on an agent
// still removes it, as the phone apps, the command line and the tools expect.
//
//	POST /api/v1/sessions/{name}/stop         its program ends, the agent stays: "stopped"
//	POST /api/v1/sessions/{name}/start        it goes on with its conversation
//	POST /api/v1/sessions/{name}/start-fresh  it begins a new one, whether it runs or not
//
// A start that is refused for want of memory says with "anyway" whether ?anyway=true would do it.
// It reports whether the call was one of them.
func (s *Server) stopOrStart(w http.ResponseWriter, r *http.Request, name, sub string) bool {
	if s.rt == nil || r.Method != http.MethodPost {
		return false
	}
	var info *runtime.SessionInfo
	var err error
	switch sub {
	case "stop":
		err = s.rt.StopAndKeep(s.doer(r.Context()), name)
	case "start", "start-fresh":
		info, err = s.rt.StartNow(s.doer(r.Context()), name, sub == "start", r.URL.Query().Get("anyway") == "true")
	default:
		return false
	}
	switch {
	case err != nil:
		refuse(w, err)
	case info != nil:
		writeJSON(w, http.StatusOK, info)
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name, "stopped": true})
	}
	return true
}

// refuse answers with the reason, in words that the page can show as they are.
func refuse(w http.ResponseWriter, err error) {
	says := map[string]any{"error": plain(err)}
	if no := (*runtime.NoMemory)(nil); errors.As(err, &no) {
		says["anyway"] = no.Anyway
	}
	writeJSON(w, busyOr400(err), says)
}

var programsWords = regexp.MustCompile(`\bruntime\.[A-Z][A-Za-z]*: (?:agent secrets: )?`)

// plain is the text of an error for a person, without the names of our functions in it.
func plain(err error) string {
	if trouble.OfTheStore(err) {
		fmt.Fprintf(os.Stderr, "[http] %v\n", err)
		return trouble.Says("This did not work.", err)
	}
	if no := (*runtime.NoMemory)(nil); errors.As(err, &no) {
		return no.ForPerson()
	}
	return programsWords.ReplaceAllString(err.Error(), "")
}
