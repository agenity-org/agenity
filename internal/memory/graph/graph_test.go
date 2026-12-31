package graph

import (
	"context"
	"fmt"
	"testing"

	"github.com/neo4j/neo4j-go-driver/v6/neo4j"

	"github.com/agenity-org/agenity/internal/memory"
)

// Neo4j needs up to some seconds for the plan of a question that it sees the first time. So each one that somebody can ask, over
// up to Far steps, through whatever and with whatever rights, was asked before by Warm.
func TestWarmAsksWhateverCanBeAsked(t *testing.T) {
	warmed, asked := map[string]bool{}, map[string]bool{}
	n := 0
	notes := func(in map[string]bool) run { // each question finds one thing more
		return func(_ context.Context, cypher string, _ map[string]any) ([]*neo4j.Record, error) {
			in[cypher] = true
			n++
			return []*neo4j.Record{{Values: []any{int64(0), fmt.Sprintf("name:%d", n), int64(1), []any{int64(1)}, []any{"a", "b"}}}}, nil
		}
	}
	if err := each(func(w memory.Walk, from []map[string]any, end memory.End, says int, counts bool) error {
		_, err := (&question{run: notes(warmed), Walk: w}).ask(t.Context(), from, end, says, 1, counts)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	ends := []memory.End{{Kinds: []string{memory.Text, memory.Rule}}, {Sort: memory.Law}, {At: []string{"name:a", "name:b"}}}
	for _, seen := range []memory.Seen{{}, {Sets: []int64{1, 2}}, {May: []int64{3}}, {Not: []int64{4}}, {May: []int64{3}, Not: []int64{4}}} {
		for _, to := range ends {
			for _, through := range append(ends, memory.End{}) {
				for steps := 1; steps <= far; steps++ {
					q := &question{run: notes(asked), Walk: memory.Walk{Index: "i", Project: "p", Through: through, To: to, Kinds: memory.Kinds, Steps: steps, Limit: 200, Seen: seen}}
					if _, err := q.follow(t.Context()); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	for cypher := range asked {
		if !warmed[cypher] {
			t.Errorf("nobody has asked this before:\n%s", cypher)
		}
	}
	if len(asked) != len(warmed) || len(asked) < 40 {
		t.Errorf("%d can be asked, and %d were", len(asked), len(warmed))
	}
}
