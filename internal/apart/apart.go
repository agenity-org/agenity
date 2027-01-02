// Package apart knows whether anybody else's program may run beside Agenity. None may, unless whoever runs the installation says so. See
// docs/adr/0094-only-agenity-runs-in-its-container.md.
package apart

import "os"

// Holds is the step of record 0094 that this build keeps. 1: nobody else begins beside Agenity. 2: nothing that they wrote there
// before runs either (point 9). 3: it is so without any setting. The way out is asked for it at its start, so that it is never open
// beside an older one.
const Holds = 3

// Only says that nothing of anybody else runs beside Agenity: no agent, and no code of a project. Each has a container of its own, or
// does not run. That is how Agenity works. AGENITY_AGENTS_BESIDE=1 is the one way out of it, and nothing but that word is:
// whoever runs the installation sets it, and no page does. AGENITY_AGENTS_APART=1 is from when the rule had to be asked for. It wins.
func Only() bool { return said() || !beside() }

// Anew says that what lies in the home and in the folder of the state from before counts for nothing. So it is where both belong to
// Agenity alone: in a cluster, or where the installation says so with AGENITY_AGENTS_APART=1. On a computer of a person the home is
// theirs. The logins that their git has there are their own, and an agent that ran there did so as that person.
func Anew() bool { return said() || !beside() && os.Getenv("KUBERNETES_SERVICE_HOST") != "" }

func said() bool {
	switch os.Getenv("CHEPHERD_AGENTS_APART") { // AGENITY_AGENTS_APART
	case "", "0", "false":
		return false
	}
	return true
}

func beside() bool {
	is := os.Getenv("CHEPHERD_AGENTS_BESIDE") // AGENITY_AGENTS_BESIDE
	return is == "1" || is == "true"
}
