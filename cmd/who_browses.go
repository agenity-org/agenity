package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/runtime"
)

// whoBrowses is who has the browsers for the tests of a project, for a program that runs in its folder. An agent hears it from the
// daemon, which knows what was chosen for the project. Anybody else has the tool that is part of Agenity.
func whoBrowses(ctx context.Context) browsers.Choice {
	own := func() browsers.Choice { return connectors.Here.Browsers("") }
	if os.Getenv("CHEPHERD_MCP_URL") == "" || os.Getenv("CHEPHERD_TOKEN") == "" {
		return own()
	}
	var c browsers.Choice
	if err := asksDaemon(ctx, 20*time.Second, nil, &c); err != nil {
		fmt.Fprintf(os.Stderr, "[Agenity does not say who has the browsers of this project (%v), so its own tool has them]\n", err)
		return own()
	}
	if c.Why == "" && c.By.Mark == "" {
		c.By.Tool, _ = browsers.Built.Of(c.By.ID)
	} else if c.Why == "" {
		c.By.Tool = throughDaemon{}
	}
	return c
}

// throughDaemon is a tool that only the daemon can ask: it has the address and the key.
type throughDaemon struct{}

func (throughDaemon) Files(ctx context.Context, _ browsers.Reads, version, processor string) ([]browsers.File, error) {
	var a struct{ Files []browsers.File }
	err := asksDaemon(ctx, 2*time.Minute, url.Values{"version": {version}, "processor": {processor}}, &a)
	return a.Files, err
}

func asksDaemon(ctx context.Context, most time.Duration, about url.Values, into any) error {
	tools, err := url.Parse(os.Getenv("CHEPHERD_MCP_URL"))
	if err != nil || tools.Host == "" {
		return errors.New("it has no address")
	}
	at := url.URL{Scheme: "http", Host: tools.Host, Path: runtime.BrowsersPath, RawQuery: about.Encode()}
	if tools.Scheme == "wss" || tools.Scheme == "https" {
		at.Scheme = "https"
	}
	ctx, cancel := context.WithTimeout(ctx, most)
	defer cancel()
	ask, err := http.NewRequestWithContext(ctx, http.MethodGet, at.String(), nil)
	if err != nil {
		return err
	}
	ask.Header.Set("Authorization", "Bearer "+os.Getenv("CHEPHERD_TOKEN"))
	answer, err := (&http.Client{Transport: &http.Transport{}}).Do(ask) // past the proxy that the agent may have
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	said, err := io.ReadAll(io.LimitReader(answer.Body, 1<<20))
	if err != nil {
		return err
	}
	if answer.StatusCode != http.StatusOK {
		return errors.New(strings.TrimSpace(string(said)))
	}
	return json.Unmarshal(said, into)
}
