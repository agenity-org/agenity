// Package osvscanner looks for libraries with a known vulnerability, with the program osv-scanner and a copy of the records of osv.dev. The program is fetched
// from the release page of its maker the first time somebody needs it, and its licence is open (Apache-2.0): Agenity starts it and passes it on to nobody.
package osvscanner

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/safety"
)

//go:embed connector.yaml
var file []byte

func init() { safety.Built[safety.Library].Register(file, &tool{}) }

// program is taken only with these sums. One that is new for some days only is not taken.
var program = safety.Program{Name: "osv-scanner", Version: "2.7.1", From: "https://github.com/google/osv-scanner/releases/download/v2.7.1/", Files: map[string][2]string{
	"linux/amd64":  {"osv-scanner_linux_amd64", "fb7dab19a8bd9bbe5c3189f09d4b7ee1820c9553a23bac202648a56efd2f6ee8"},
	"linux/arm64":  {"osv-scanner_linux_arm64", "983d22fbad9724514e3fcc6acc83b5fa64c5ffa6b0d9f510028f22c1b223ff81"},
	"darwin/amd64": {"osv-scanner_darwin_amd64", "b8420d5485ba792626315f1bf9a5a2046e971d38eea75bf9090c38852dbc3b1b"},
	"darwin/arm64": {"osv-scanner_darwin_arm64", "b22c02877a811c8f78956e8643efa554932b7378f590d13f8e97d4e9448a29f3"},
}}

type tool struct{ lists sync.Map } // *safety.Home → *Data

func (t *tool) data(h *safety.Home) *Data {
	one, _ := t.lists.LoadOrStore(h, &Data{Dir: h.Known, From: h.From, Now: h.Time})
	return one.(*Data)
}

func (*tool) Version() (release, rules string) { return program.Version, "" }

func (*tool) Server() string { return strings.Split(OSV, "/")[2] }

func (t *tool) Wants(ctx context.Context, h *safety.Home, kinds []string, fresh bool) (day time.Time, none []string, err error) {
	return t.data(h).Wants(ctx, kinds, fresh)
}

// osvSays is what osv-scanner writes.
type osvSays struct {
	Results []struct {
		Source   struct{ Path string }
		Packages []struct {
			Package         struct{ Name, Version, Ecosystem string }
			Vulnerabilities []osvRecord
			Groups          []struct {
				IDs      []string
				Aliases  []string
				Severity string `json:"max_severity"`
			}
		}
	}
}

type osvRecord struct {
	ID, Summary, Details string
	Affected             []struct {
		Package struct{ Name, Ecosystem string }
		Ranges  []struct {
			Type   string
			Events []map[string]string
		}
	}
	Specific map[string]any `json:"database_specific"`
}

func (t *tool) Look(ctx context.Context, w *safety.Work) (all safety.Answer, err error) {
	at, err := w.Brings(ctx, program)
	if err != nil {
		return all, err
	}
	lays := map[string][]byte{"none.toml": nil}
	for _, kind := range safety.Kinds() {
		lays["none/osv-scalibr/"+kind+"/all.zip"] = empty()
	}
	if err := w.Lays(ctx, lays); err != nil {
		return all, err
	}
	asks := func(data string, some []safety.Given) (said osvSays, err error) {
		args := []string{"scan", "source", "--offline", "--offline-vulnerabilities", "--config", "{safe}/none.toml", "--no-call-analysis=all", "--all-vulns", "--all-packages",
			"--verbosity", "error", "--format", "json", "--output-file", "{safe}/out/libraries.json"}
		for _, one := range some {
			below := strings.TrimPrefix(one.Name, safety.Folder+"/")
			args = append(args, "--lockfile", below[strings.LastIndexByte(below, '/')+1:]+":{safe}/"+below)
		}
		// It goes to a lock file step by step from the first folder of the computer and opens each one. Without that it says that it does not know the file, for every file.
		code, text, err := w.Run(ctx, safety.Command{Program: program.Name, At: at, Env: []string{"OSV_SCANNER_LOCAL_DB_CACHE_DIRECTORY={safe}/" + data}, Args: args, Out: "libraries.json", Sees: []string{"/"}})
		if err != nil {
			return said, err
		}
		if code > 1 {
			return said, fmt.Errorf("%s ended with %d", program.Name, code)
		}
		return said, json.Unmarshal(text, &said)
	}
	// First only what stands in the lock files, by the program that knows their forms.
	some := w.Files
	there, err := asks("none", some)
	if err != nil && ctx.Err() == nil && !errors.Is(err, safety.ErrMemory) { // one that nobody can read keeps no other from being looked at
		there, all.Unread, some = osvSays{}, map[string]string{}, nil
		for _, one := range w.Files {
			said, no := asks("none", []safety.Given{one})
			if no != nil {
				all.Unread[one.Name] = no.Error()
				continue
			}
			there.Results, some = append(there.Results, said.Results...), append(some, one)
		}
		if len(some) == 0 {
			return all, nil
		}
		err = nil
	}
	if err != nil {
		return all, err
	}
	names := map[string][]string{}
	for _, one := range there.Results {
		its, known := w.File(one.Source.Path)
		if !known {
			return all, fmt.Errorf("%s names a file that nobody gave it", program.Name)
		}
		for _, p := range one.Packages {
			if its.Counts(p.Package.Name) {
				all.Libraries = append(all.Libraries, safety.Named{File: its.Name, Name: p.Package.Name, Version: p.Package.Version})
				names[its.Kind] = append(names[its.Kind], p.Package.Name)
			}
		}
	}
	// Then what is known of these, and of no others.
	records, lays := 0, map[string][]byte{}
	for _, kind := range safety.Kinds() {
		zip := empty()
		if len(names[kind]) > 0 {
			var b bytes.Buffer
			n, err := t.data(w.Home).Records(kind, names[kind], &b)
			if err != nil {
				return all, err
			}
			records, zip = records+n, b.Bytes()
		}
		lays["data/osv-scalibr/"+kind+"/all.zip"] = zip
	}
	if records == 0 {
		return all, nil
	}
	if err := w.Lays(ctx, lays); err != nil {
		return all, err
	}
	said, err := asks("data", some)
	if err != nil {
		return all, err
	}
	for _, one := range said.Results {
		its, known := w.File(one.Source.Path)
		if !known {
			return all, fmt.Errorf("%s names a file that nobody gave it", program.Name)
		}
		for _, p := range one.Packages {
			if !its.Counts(p.Package.Name) {
				continue
			}
			for _, g := range p.Groups {
				all.Found = append(all.Found, reads(its.Kind, safety.Hit{File: its.Name, Library: p.Package.Name, Version: p.Package.Version, Level: levelOf(g.Severity)}, g.IDs, g.Aliases, p.Vulnerabilities))
			}
		}
	}
	return all, nil
}

// levelOf is the severity of a number of CVSS, by the scale of its makers.
func levelOf(score string) string {
	n, err := strconv.ParseFloat(score, 64)
	switch {
	case err != nil || n <= 0:
		return safety.Unrated
	case n >= 9:
		return safety.Critical
	case n >= 7:
		return safety.High
	case n >= 4:
		return safety.Medium
	}
	return safety.Low
}

// reads takes out of the records what a person needs of a vulnerability that has all these names.
func reads(kind string, f safety.Hit, ids, aliases []string, records []osvRecord) safety.Hit {
	ids = slices.Clone(ids)
	for _, one := range records {
		if !slices.Contains(ids, one.ID) {
			continue
		}
		if strings.HasPrefix(one.ID, "MAL-") {
			f.Evil, f.Level = true, safety.Critical
		}
		if word, _ := one.Specific["severity"].(string); f.Level == safety.Unrated {
			f.Level = cmp.Or(map[string]string{"CRITICAL": safety.Critical, "HIGH": safety.High, "MODERATE": safety.Medium, "MEDIUM": safety.Medium, "LOW": safety.Low}[strings.ToUpper(word)], safety.Unrated)
		}
		if f.Words == "" {
			f.Words = safety.InOneLine(one.Summary)
		}
		for _, its := range one.Affected {
			if safety.KeyOf(kind, its.Package.Name) != safety.KeyOf(kind, f.Library) {
				continue
			}
			for _, r := range its.Ranges {
				for _, e := range r.Events {
					if v := e["fixed"]; v != "" && r.Type != "GIT" && safety.OlderThan(f.Version, v) && (f.Fixed == "" || safety.OlderThan(v, f.Fixed)) {
						f.Fixed = v
					}
				}
			}
		}
	}
	for _, one := range aliases {
		if !slices.Contains(ids, one) {
			ids = append(ids, one)
		}
	}
	first := func(id string) int { // people look up a GHSA or a CVE, and it says more
		return slices.IndexFunc([]string{"MAL-", "GHSA-", "CVE-", ""}, func(p string) bool { return strings.HasPrefix(id, p) })
	}
	slices.SortStableFunc(ids, func(a, b string) int { return first(a) - first(b) })
	if runes := []rune(f.Words); len(runes) > 160 {
		f.Words = string(runes[:159]) + "…"
	}
	if len(ids) > 0 {
		f.Rule, f.Also = ids[0], ids[1:]
	}
	return f
}
