package cmd

import (
	"context"

	"github.com/agenity-org/agenity/internal/telling"
)

// tells lets the connected services hear what happens, until the program ends: what is returned waits until nobody is being told any
// more, so that the store stays open so long.
func tells(t *telling.Teller) (ends func()) {
	ctx, end := context.WithCancel(context.Background())
	over := make(chan struct{})
	go func() {
		defer close(over)
		t.Run(ctx)
	}()
	return func() {
		end()
		<-over
	}
}
