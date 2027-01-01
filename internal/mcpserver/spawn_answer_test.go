package mcpserver

import (
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// A lead reads what the cluster keeps for an agent that it started there, and from where that has
// its code. Of one beside it there is nothing to say.
func TestWhatALeadReadsOfANewAgent(t *testing.T) {
	info := &runtime.SessionInfo{ID: "1", Name: "ada"}
	if got := started(info, "It starts."); len(got) != 3 || got["id"] != "1" || got["name"] != "ada" || got["says"] != "It starts." {
		t.Errorf("beside it: %v", got)
	}
	info.Where, info.Branch = "kubernetes", "agenity/ada"
	info.Far = &runtime.FarState{Place: "Kubernetes", Keeps: "The cluster keeps 1 GB of memory and 0.5 processors for it."}
	const want = "It has a container of its own on Kubernetes. The cluster keeps 1 GB of memory and 0.5 processors for it. It has the repository from the git server, on the branch agenity/ada: push what it needs, and it pushes there what is to stay."
	if got := started(info, "It starts."); got["place"] != "kubernetes" || got["says"] != "It starts. "+want {
		t.Errorf("in the cluster: %v", got)
	}
}
