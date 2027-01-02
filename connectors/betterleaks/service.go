// Package betterleaks looks for passwords and keys with the program of that name. It is fetched from the release page of its maker the first time somebody
// needs it, and its licence is open (MIT): Agenity starts it and passes it on to nobody.
package betterleaks

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/agenity-org/agenity/internal/safety"
)

//go:embed connector.yaml
var file []byte

func init() { safety.Built[safety.Secret].Register(file, tool{}) }

// program is taken only with these sums. One that is new for some days only is not taken.
var program = safety.Program{Name: "betterleaks", Version: "1.10.1", From: "https://github.com/betterleaks/betterleaks/releases/download/v1.10.1/", Packed: "betterleaks", Files: map[string][2]string{
	"linux/amd64":  {"betterleaks_1.10.1_linux_x64.tar.gz", "c174b42d7aa60caf58c0c3e555c0e4bed01fe6b0d99a412bce777b5af4ce913e"},
	"linux/arm64":  {"betterleaks_1.10.1_linux_arm64.tar.gz", "62a63199f9f61a6b5e5a6f58f048493db20fbc8c770014f4d903a4d97886e1bf"},
	"darwin/amd64": {"betterleaks_1.10.1_darwin_x64.tar.gz", "1ae2e3885d161918d8ad2e911e205e73f0d9ffba52c85b38126586c52d355ef4"},
	"darwin/arm64": {"betterleaks_1.10.1_darwin_arm64.tar.gz", "ca91eb3b006f15478411f235b5e2712fb15cea74f6701ebadc2364efe0af1403"},
}}

type tool struct{}

// Version is that of the program: its rules come with it.
func (tool) Version() (release, rules string) { return program.Version, "" }

func (tool) Look(ctx context.Context, w *safety.Work) (all safety.Answer, err error) {
	at, err := w.Brings(ctx, program)
	if err != nil {
		return all, err
	}
	// It writes no secret into its report, takes no setting from the files and believes no comment in them.
	code, text, err := w.Run(ctx, safety.Command{Program: program.Name, At: at, Out: "leaks.json", Args: []string{"dir", "{safe}/look", "--no-banner", "--no-color", "--log-level", "error", "--redact=100", "--ignore-gitleaks-allow",
		"--gitleaks-ignore-path", "{safe}/none", "--max-archive-depth", "0", "--report-format", "json", "--report-path", "{safe}/out/leaks.json"}})
	if err != nil {
		return all, err
	}
	var said []struct {
		RuleID     string
		File       string
		StartLine  int
		EndLine    int
		Attributes map[string]string
	}
	if err := json.Unmarshal(text, &said); err != nil || code > 1 {
		return all, fmt.Errorf("%s ended with %d: %w", program.Name, code, cmp.Or(err, errors.New("that is a fault")))
	}
	for _, one := range said {
		f, known := w.File(one.File)
		if !known {
			return all, fmt.Errorf("%s names a file that nobody gave it", program.Name)
		}
		all.Found = append(all.Found, safety.Hit{File: f.Name, Line: one.StartLine, End: one.EndLine, Rule: one.RuleID, Level: cmp.Or(one.Attributes["confidence"], safety.Medium)})
	}
	return all, nil
}
