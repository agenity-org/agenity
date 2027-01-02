// Package apart knows whether the container of Agenity itself is for its own programs alone. See
// docs/adr/0094-only-agenity-runs-in-its-container.md.
package apart

import "os"

// Holds is the step of record 0094 that this build keeps. 1: nobody else begins beside Agenity. 2: nothing that they wrote there
// before runs either (point 9). The way out is asked for it at its start, so that it is never open beside an older one.
const Holds = 2

// Only says that nothing of anybody else runs in the container of Agenity: no agent, and no code of a project. Each has a container of
// its own, or does not run. An installation says it with AGENITY_AGENTS_APART=1, and whatever else somebody writes there means it too.
func Only() bool {
	switch os.Getenv("CHEPHERD_AGENTS_APART") { // AGENITY_AGENTS_APART
	case "", "0", "false":
		return false
	}
	return true
}
