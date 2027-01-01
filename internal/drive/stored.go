package drive

import "github.com/agenity-org/agenity/internal/persistence"

// Stored is an event as the log keeps it, for whoever reads a conversation that may be over.
func Stored(r persistence.ConversationEvent) Event { return fromRow(r) }
