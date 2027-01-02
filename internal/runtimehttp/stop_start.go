package runtimehttp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"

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
// A start that is refused for want of memory says with "anyway" whether ?anyway=true would do it. All of
// them, a restart and DELETE say it too when something of an agent lies only in its container. One that could read what no
// agent may says "reads" there: what stands there is what to send with the next try, see allows.
// It reports whether the call was one of them.
func (s *Server) stopOrStart(w http.ResponseWriter, r *http.Request, name, sub string) bool {
	if s.rt == nil || r.Method != http.MethodPost {
		return false
	}
	var info *runtime.SessionInfo
	var err error
	switch sub {
	case "stop":
		err = s.rt.StopNow(s.doer(r.Context()), name, anyway(r).costs())
	case "start", "start-fresh":
		info, err = s.rt.StartNow(s.doer(r.Context()), name, sub == "start", anyway(r).costs(), anyway(r).reads())
	default:
		return false
	}
	switch {
	case err != nil:
		refuse(w, err, anyway(r))
	case info != nil:
		writeJSON(w, http.StatusOK, info)
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name, "stopped": true})
	}
	return true
}

// allows is what somebody has read and wants all the same: "true", what a stop or a start costs, and "reads", that the agent
// can read what no agent may. Each is asked for itself, so a yes to one is none to the other: "true,reads" is both.
type allows string

const (
	yesToCosts allows = "true"
	yesToReads allows = "reads"
)

func anyway(r *http.Request) allows { return allows(r.URL.Query().Get("anyway")) }

func (s allows) has(one allows) bool {
	return slices.Contains(strings.Split(string(s), ","), string(one))
}
func (s allows) costs() bool         { return s.has(yesToCosts) }
func (s allows) reads() runtime.Lets { return runtime.Lets(s.has(yesToReads)) }

func (s *allows) UnmarshalJSON(b []byte) error {
	costs := false
	if json.Unmarshal(b, &costs) == nil {
		if *s = ""; costs {
			*s = yesToCosts
		}
		return nil
	}
	return json.Unmarshal(b, (*string)(s))
}

// nextTry is what to send with the next try, when a person can say yes to err. before is what they have said yes to already.
func nextTry(err error, before allows) any {
	one := allows("")
	if no := (*runtime.NoMemory)(nil); errors.As(err, &no) && no.Anyway || errors.As(err, new(*runtime.NotKept)) {
		one = yesToCosts
	} else if no := (*runtime.CouldRead)(nil); errors.As(err, &no) && !no.Now && no.Apart == "" {
		one = yesToReads
	}
	switch {
	case one == "":
		return false
	case before != "" && !before.has(one):
		return before + "," + one
	case one == yesToCosts:
		return true
	}
	return one
}

// refuse answers with the reason, in words that the page can show as they are.
func refuse(w http.ResponseWriter, err error, before allows) {
	if no := (refused{}); errors.As(err, &no) {
		writeJSON(w, no.status, map[string]any{"error": no.why})
		return
	}
	if errors.As(err, new(runtime.NotYours)) {
		notYours(err).write(w)
		return
	}
	says := map[string]any{"error": plain(err)}
	if errors.As(err, new(*runtime.NoMemory)) || errors.As(err, new(*runtime.NotKept)) || errors.As(err, new(*runtime.CouldRead)) {
		says["anyway"] = nextTry(err, before)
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
	if no := (*runtime.CouldRead)(nil); errors.As(err, &no) {
		return no.ForPerson()
	}
	return programsWords.ReplaceAllString(err.Error(), "")
}
