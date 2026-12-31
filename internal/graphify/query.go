package graphify

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// Explain returns graphify's plain-language explanation of a node and its
// neighbors from a repo's graph.json — `graphify explain "<node>" --graph`.
// This is the read path the daemon exposes to agents over MCP (the agent
// can't reach a loopback graphify.serve from its own container, so the
// daemon proxies the query against the daemon-side graph).
func (c *Client) Explain(ctx context.Context, graphPath, node string) (string, error) {
	if graphPath == "" || node == "" {
		return "", fmt.Errorf("graphify explain: graphPath and node required")
	}
	return c.ask(ctx, graphPath, "explain", node, "--graph", graphPath)
}

// ShortestPath returns graphify's shortest path between two nodes —
// `graphify path "A" "B" --graph`. It goes along a link in both directions: an
// agent asks how two things belong together, and does not know which one calls.
func (c *Client) ShortestPath(ctx context.Context, graphPath, from, to string) (string, error) {
	if graphPath == "" || from == "" || to == "" {
		return "", fmt.Errorf("graphify path: graphPath, from, to required")
	}
	return c.ask(ctx, graphPath, "path", from, to, "--undirected", "--graph", graphPath)
}

// ask answers one question after the other: graphify reads the whole graph for each, which takes
// about five times its size in memory.
func (c *Client) ask(ctx context.Context, graphPath string, args ...string) (string, error) {
	for !c.asks.TryLock() {
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("graphify %s: others ask at the same time, ask again in a minute", args[0])
		case <-time.After(50 * time.Millisecond):
		}
	}
	defer c.asks.Unlock()
	if is, err := os.Stat(graphPath); err == nil && c.Room != nil {
		if room, known := c.Room(); known && room < 50<<20+5*is.Size() {
			return "", fmt.Errorf("graphify %s: an answer needs about %s of memory for a moment, and %s are free beside the agents; ask again later, or read the files", args[0], inGB(50<<20+5*is.Size()), inGB(max(room, 0)))
		}
	}
	cmd := c.command(ctx, args...)
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	err := run(cmd, 0)
	// 3: several things have this name, and it lists them. 4: none has it. Both are answers.
	if failed := (*exec.ExitError)(nil); errors.As(err, &failed) && (failed.ExitCode() == 3 || failed.ExitCode() == 4) {
		err = nil
	}
	if ctx.Err() != nil {
		return "", fmt.Errorf("graphify %s: it took too long", args[0])
	}
	if err != nil {
		return "", fmt.Errorf("graphify %s: %w (output: %s)", args[0], err, truncate(said.Bytes(), 400))
	}
	return said.String(), nil
}
