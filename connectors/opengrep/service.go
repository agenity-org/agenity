// Package opengrep looks for insecure code with the program of that name and the rules in this folder. It is fetched from the release page of its maker the
// first time somebody needs it, and its licence is open (LGPL-2.1): Agenity starts it and passes it on to nobody.
package opengrep

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/agenity-org/agenity/internal/safety"
)

//go:embed connector.yaml
var file []byte

func init() { safety.Built[safety.Insecure].Register(file, tool{}) }

// program is taken only with these sums. One that is new for some days only is not taken.
var program = safety.Program{Name: "opengrep", Version: "2.1.0", From: "https://github.com/opengrep/opengrep/releases/download/v2.1.0/", Files: map[string][2]string{
	"linux/amd64":  {"opengrep_linux_x86", "d6a68a84c01a3d8ee933f60847decf1b4d0fd7791a26833b32b95922baf28974"},
	"linux/arm64":  {"opengrep_linux_aarch64", "3abfc87d66f208efd143a1b408d489af934cea7d9968ab1f37dca001f9886092"},
	"darwin/amd64": {"opengrep_osx_x86", "4009b6fa5c45e027835b54837eedf7aa5ea7d778c77a9f98f27cfbc463b2a0da"},
	"darwin/arm64": {"opengrep_osx_arm64", "0beb60121c3f1702c0aee34c0a7ca02599902f16676f54e4a95f317838f19bdd"},
}}

type tool struct{}

func (tool) Version() (release, rules string) { return program.Version, rulesOf().version }

// Explain gives the words of a rule.
func (tool) Explain(id string) (words, repair string) {
	its := rulesOf().rules[id]
	return its.words, its.repair
}

func (tool) Look(ctx context.Context, w *safety.Work) (all safety.Answer, err error) {
	at, err := w.Brings(ctx, program)
	if err != nil {
		return all, err
	}
	lays := map[string][]byte{"look/c/.semgrepignore": nil} // without one it leaves some folders out by itself
	for name, text := range rulesOf().files {
		lays["rules/"+name] = text
	}
	if err := w.Lays(ctx, lays); err != nil {
		return all, err
	}
	code, text, err := w.Run(ctx, safety.Command{Program: program.Name, At: at, Out: "code.json", Env: []string{"SEMGREP_SEND_METRICS=off", "SEMGREP_ENABLE_VERSION_CHECK=0"},
		Args: []string{"scan", "--config", "{safe}/rules", "--json", "--json-output={safe}/out/code.json", "--quiet",
			"--disable-nosem", "--no-git-ignore", "--no-rewrite-rule-ids", "--project-root={safe}/look/c", "--jobs", strconv.Itoa(w.Jobs), "--timeout", "5", "{safe}/look/c"}})
	if err != nil {
		return all, err
	}
	var said struct {
		Results []struct {
			ID         string `json:"check_id"`
			Path       string
			Start, End struct{ Line int }
		}
		Errors []struct {
			Message, Path string
		}
	}
	if err := json.Unmarshal(text, &said); err != nil || code > 1 {
		return all, fmt.Errorf("%s ended with %d: %w", program.Name, code, cmp.Or(err, errors.New("that is a fault")))
	}
	for _, one := range said.Results {
		f, known := w.File(one.Path)
		its, is := rulesOf().rules[one.ID]
		if !known {
			return all, fmt.Errorf("%s names a file that nobody gave it", program.Name)
		} else if !is { // it counts for nothing
			continue
		}
		all.Found = append(all.Found, safety.Hit{File: f.Name, Line: one.Start.Line, End: one.End.Line, Rule: one.ID, Level: its.level})
	}
	all.Unread = map[string]string{}
	for _, one := range said.Errors {
		if f, known := w.File(one.Path); known {
			all.Unread[f.Name] = one.Message
		}
	}
	return all, nil
}
