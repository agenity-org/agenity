package codemap

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Each question reads the whole graph into the memory, and many agents ask.
func TestQuestionsAreAnsweredOneAfterTheOther(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	c := (&Maps{}).By(stub(writeStub(t, "echo begin >> '"+log+"'\nsleep 0.3\necho end >> '"+log+"'\n")))
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, err := c.Explain(context.Background(), "/g/graph.json", "x"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if b, _ := os.ReadFile(log); string(b) != strings.Repeat("begin\nend\n", 3) {
		t.Errorf("they ran as %q", b)
	}
	c.asks.Lock()
	defer c.asks.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := c.Explain(ctx, "/g/graph.json", "x"); err == nil || !strings.Contains(err.Error(), "ask again in a minute") {
		t.Errorf("who had no turn hears %v", err)
	}
}

func TestQuery_Validation(t *testing.T) {
	c := (&Maps{StateDir: t.TempDir()}).By(stub(""))
	if _, err := c.Explain(context.Background(), "", "x"); err == nil {
		t.Error("Explain: expected error for empty graphPath")
	}
	if _, err := c.Explain(context.Background(), "g", ""); err == nil {
		t.Error("Explain: expected error for empty node")
	}
	if _, err := c.Path(context.Background(), "g", "a", ""); err == nil {
		t.Error("ShortestPath: expected error for empty endpoint")
	}
}
