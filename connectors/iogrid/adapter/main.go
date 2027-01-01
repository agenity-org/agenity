// The adapter of ioGrid: it speaks the open form of places to Agenity (docs/PLUGINS.md), and ioGrid's interface for
// programs to ioGrid (docs/contracts/programs-v1.md in its repository). Agenity starts it for one call.
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cgi"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/places"
)

func main() {
	g := &grid{strings.TrimRight(os.Getenv("AGENITY_ADDRESS"), "/"), os.Getenv("AGENITY_ACCOUNT")}
	if err := cgi.Serve(http.StripPrefix(os.Getenv("SCRIPT_NAME"), g.form())); err != nil { // the address of the adapter goes before each path
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// grid is ioGrid with the account of a person, "" without one.
type grid struct{ address, account string }

// form is the open form of places.
func (g *grid) form() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /programs", func(w http.ResponseWriter, _ *http.Request) {
		var all struct {
			Programs []program `json:"programs"`
		}
		err := g.ask(http.MethodGet, "", "", nil, &all)
		list := places.RemoteList{Programs: []places.Status{}}
		for _, p := range all.Programs {
			list.Programs = append(list.Programs, g.status(p))
		}
		says(w, list, err)
	})
	mux.HandleFunc("POST /programs", func(w http.ResponseWriter, r *http.Request) {
		var o places.RemoteOrder
		if err := json.NewDecoder(r.Body).Decode(&o); err != nil {
			says(w, nil, &places.Refusal{Code: places.BadOrder, Message: "This order cannot be read."})
			return
		}
		var p program
		err := g.ask(http.MethodPost, "", o.ID, ordered(o), &p)
		says(w, g.status(p), err)
	})
	mux.HandleFunc("GET /programs/{id}", func(w http.ResponseWriter, r *http.Request) {
		var p program
		err := g.ask(http.MethodGet, "/"+url.PathEscape(r.PathValue("id")), "", nil, &p)
		says(w, g.status(p), err)
	})
	mux.HandleFunc("DELETE /programs/{id}", func(w http.ResponseWriter, r *http.Request) {
		says(w, struct{}{}, g.ask(http.MethodDelete, "/"+url.PathEscape(r.PathValue("id")), "", nil, nil))
	})
	mux.HandleFunc("GET /programs/{id}/log", func(w http.ResponseWriter, r *http.Request) {
		var b bytes.Buffer
		if err := g.ask(http.MethodGet, "/"+url.PathEscape(r.PathValue("id"))+"/logs?copy=1&from=0", "", nil, &b); err != nil {
			says(w, nil, err)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write(b.Bytes())
	})
	return mux
}

// says answers with a value, or with why there is none.
func says(w http.ResponseWriter, v any, err error) {
	status := http.StatusOK
	if err != nil {
		no := &refused{status: http.StatusBadGateway}
		if !errors.As(err, &no) {
			var r *places.Refusal
			if !errors.As(err, &r) {
				r = &places.Refusal{Code: places.NotReached, Message: err.Error()}
			}
			no = &refused{http.StatusBadRequest, r}
		}
		status, v = no.status, no.Refusal
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// refused is a no of ioGrid, with the status that it had.
type refused struct {
	status int
	*places.Refusal
}

// order is what an order is called there. A field that is not known there is an error, so level is left out where it says
// nothing.
type order struct {
	Name         string            `json:"name,omitempty"`
	Image        string            `json:"image"`
	Processor    string            `json:"processor,omitempty"`
	CPUs         int               `json:"cpus,omitempty"`
	MemoryMiB    int               `json:"memory_mib,omitempty"`
	CardMemory   int               `json:"card_memory_mib,omitempty"`
	EndsAfter    int               `json:"ends_after_secs,omitempty"`
	Stays        bool              `json:"stays,omitempty"`
	Port         int               `json:"port,omitempty"`
	Ready        string            `json:"ready,omitempty"`
	Internet     bool              `json:"internet,omitempty"`
	Checked      bool              `json:"checked,omitempty"`
	Level        string            `json:"level,omitempty"`
	Arguments    []string          `json:"arguments,omitempty"`
	Settings     map[string]string `json:"settings,omitempty"`
	SettingNames []string          `json:"setting_names,omitempty"` // only in an answer
}

var badInName = regexp.MustCompile(`[^A-Za-z0-9 ._-]+`)

func ordered(o places.RemoteOrder) order {
	name := strings.Trim(badInName.ReplaceAllString(o.Name, "-"), " ._-")
	is := order{
		Name: name[:min(len(name), 63)], Image: o.Image, Processor: o.Processor, CPUs: o.CPUs, MemoryMiB: o.MemoryMiB, CardMemory: o.CardMemoryMiB,
		EndsAfter: o.Seconds, Stays: o.Stays, Port: o.Port, Ready: o.Ready, Internet: o.Internet,
		Checked: len(o.Settings) > 0, Arguments: o.Arguments, Settings: o.Settings,
	}
	if o.Level != places.Standard {
		is.Level = string(o.Level)
	}
	return is
}

// program is one as ioGrid says it.
type program struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	State  places.State `json:"state"`
	Reason string       `json:"reason"`
	Copies []struct {
		State    places.State `json:"state"`
		Reason   string       `json:"reason"`
		ExitCode *int         `json:"exit_code"`
		Runs     int          `json:"runs"`
	} `json:"copies"`
}

func (g *grid) status(p program) places.Status {
	s := places.Status{ID: p.ID, Name: p.Name, State: p.State, Reason: p.Reason}
	if p.ID != "" { // ioGrid's own line leads to the port of a program, for whoever shows the account
		s.Address, s.WithAccount = g.address+"/v1/programs/"+url.PathEscape(p.ID)+"/http", true
	}
	if len(p.Copies) > 0 {
		one := p.Copies[0]
		s.ExitCode, s.Runs, s.Reason = one.ExitCode, one.Runs, cmp.Or(s.Reason, one.Reason)
	}
	return s
}

// client follows nobody to another address: a request holds the account.
var client = &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// ask sends one question. id names an order: the same twice is one program. into is a value, or a buffer for a text.
func (g *grid) ask(method, path, id string, body, into any) error {
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		send = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, g.address+"/v1/programs"+path, send)
	if err != nil {
		return err
	}
	req.Header.Set("X-Iogrid-Api-Key", cmp.Or(g.account, "none")) // without one it says whether it is there
	if id != "" {
		req.Header.Set("Idempotency-Key", id)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	a, err := client.Do(req)
	if err != nil {
		return &refused{http.StatusBadGateway, &places.Refusal{Code: places.NotReached, Message: "ioGrid does not answer."}}
	}
	defer a.Body.Close()
	if a.StatusCode/100 == 2 {
		if b, ok := into.(*bytes.Buffer); ok {
			_, err = io.Copy(b, io.LimitReader(a.Body, 4<<20))
			return err
		}
		if into == nil {
			return nil
		}
		if json.NewDecoder(io.LimitReader(a.Body, 16<<20)).Decode(into) != nil {
			return &refused{http.StatusBadGateway, &places.Refusal{Code: places.NotReached, Message: "ioGrid answers something that its adapter does not understand."}}
		}
		return nil
	}
	no := &places.Refusal{}
	if json.NewDecoder(io.LimitReader(a.Body, 64<<10)).Decode(no) != nil || no.Code == "" {
		no = &places.Refusal{Code: places.NotReached, Message: fmt.Sprintf("ioGrid answers with an error (%d).", a.StatusCode)}
	}
	switch {
	case no.Code == places.Off:
		no.Message = "ioGrid does not rent out computers yet."
	case no.Code == places.NoAccount && g.account == "":
		no.Message = "Connect your account at ioGrid first."
	case no.Code == places.NoAccount:
		no.Message = "ioGrid does not know this account (any more). Connect it again."
	case no.Code == places.BadOrder && no.Field == "internet":
		no.Code, no.Message = places.NoInternet, "Programs on ioGrid cannot reach the internet yet, and this one needs it."
	case no.Code == places.BadOrder && no.Field == "level":
		no.Code, no.Message = places.NoLevel, "No computer on ioGrid keeps this from its owner yet."
	}
	return &refused{a.StatusCode, no}
}
