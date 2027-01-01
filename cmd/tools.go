package cmd

// toolsOff says why no agent can change something with a connected tool, "" when one can, with the yes of a person. See
// internal/toolcalls.
func toolsOff(signsIn bool) string {
	if signsIn {
		return ""
	}
	return "This tool can change something, and nobody can say yes to it here, because Agenity asks nobody who they are: an agent could say yes in your name. Start it without AGENITY_AUTH_MODE=none."
}
