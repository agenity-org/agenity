package codemap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// Explain says what a thing in a map is and what it belongs to, in the words of the tool.
func (c *Drawn) Explain(ctx context.Context, file, node string) (string, error) {
	if file == "" || node == "" {
		return "", errors.New("code map: a map and a name are needed")
	}
	return c.ask(ctx, file, func() (string, error) { return c.Tool.Explain(ctx, file, node) })
}

// Path is the shortest way between two things in a map. It goes along a link in both directions: an agent asks how two things belong
// together, and does not know which one calls.
func (c *Drawn) Path(ctx context.Context, file, from, to string) (string, error) {
	if file == "" || from == "" || to == "" {
		return "", errors.New("code map: a map and two names are needed")
	}
	return c.ask(ctx, file, func() (string, error) { return c.Tool.Path(ctx, file, from, to) })
}

// ask answers one question after the other: a tool reads the whole map for each.
func (c *Drawn) ask(ctx context.Context, file string, answer func() (string, error)) (string, error) {
	for !c.asks.TryLock() {
		select {
		case <-ctx.Done():
			return "", errors.New("code map: others ask at the same time, ask again in a minute")
		case <-time.After(50 * time.Millisecond):
		}
	}
	defer c.asks.Unlock()
	if is, err := os.Stat(file); err == nil && c.Room != nil {
		takes := c.Tool.ToAnswer(is.Size())
		if room, known := c.Room(); known && room < takes {
			return "", fmt.Errorf("code map: an answer needs about %s of memory for a moment, and %s are free beside the agents; ask again later, or read the files", inGB(takes), inGB(max(room, 0)))
		}
	}
	says, err := answer()
	if ctx.Err() != nil {
		return "", errors.New("code map: it took too long")
	}
	if err != nil {
		return "", fmt.Errorf("code map: %s: %w", c.Name, err)
	}
	return says, nil
}
