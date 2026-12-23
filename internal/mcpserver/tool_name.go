package mcpserver

import "strings"

// toolName returns the tool a call names. The tools are agenity.<tool>;
// chepherd.<tool>, their name until December 2026, is still accepted, so an
// agent with an older briefing or its own notes keeps working.
func toolName(name string) (string, bool) {
	for _, prefix := range []string{"agenity.", "chepherd."} {
		if tool, ok := strings.CutPrefix(name, prefix); ok {
			// Agents were told of this one for months; the tool is "list".
			if tool == "list_sessions" {
				tool = "list"
			}
			return tool, true
		}
	}
	return "", false
}
