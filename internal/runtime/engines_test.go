package runtime

import (
	"os/user"

	"github.com/agenity-org/agenity/connectors/podman"
	"github.com/agenity-org/agenity/internal/places"
)

// The engines that are connectors, for the tests of what they start. What only one of them has a name for is that of its own package.

func engineOf(id string) places.Brought {
	for _, e := range places.Engines() {
		if e.ID == id {
			return e
		}
	}
	panic("there is no connector " + id)
}

func inPodman() *Containers { return &Containers{engine: engineOf("podman")} }
func inDocker() *Containers { return &Containers{engine: engineOf("docker")} }

var podmanSocket, copySays, numbersIn = &podman.Socket, &podman.Says, &podman.NumbersIn

func personsName() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return ""
}

// What a person reads where no engine can start a container.
const (
	noPodman = "this computer has neither podman nor Docker. Install one of them and start Agenity again, which finds it by itself"
	noImage  = "podman is here, but not the image of the agents. Make it as the README says (make agent-image), and start Agenity again"
	noDocker = "Docker does not answer on this computer. Start it, and then Agenity again"
)
