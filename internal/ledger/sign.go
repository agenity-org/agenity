package ledger

// Signs are what a person tells tickets apart by. Each type has one of them, and stays what it is.
var Signs = []string{"story", "bug", "test", "text", "research"}

// SignOf is that of a type, "" when there is no such type.
func SignOf(kind string) string {
	switch kind {
	case "", "story", "task", "chore", "pipeline", "deployment":
		return "story"
	case "bug", "incident", "security", "debt":
		return "bug"
	case "test":
		return "test"
	case "document":
		return "text"
	case "spike", "review":
		return "research"
	}
	return ""
}
