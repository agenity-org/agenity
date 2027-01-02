// Package docker starts the containers of the agents with Docker, by the service of the system.
package docker

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/places"
)

//go:embed connector.yaml
var file []byte

func init() { places.Bring(file, func() places.Engine { return engine{} }) }

type engine struct{}

func (engine) Ways() places.Ways {
	return places.Ways{Turn: 2, Build: "docker build -t chepherd-agent:latest -f Dockerfile.agent .", KeepsNames: true, HandsOn: true}
}

func (engine) Command() []string { return []string{"docker"} }
func (engine) Beside() bool      { return false }
func (engine) Flags() []string   { return nil }

func ask(args ...string) (string, error) {
	return places.Ask(places.Replies, append([]string{"docker"}, args...)...)
}

// Can is not about the image: Stops says it when that is not there, and how it is built.
func (engine) Can(string) (help string, err error) {
	if _, err := exec.LookPath("docker"); err != nil {
		return "", errors.New("docker is not in PATH")
	}
	if _, err := ask("info"); err != nil {
		return "Docker does not answer on this computer. Start it, and then Agenity again", errors.New("the service of docker does not answer")
	}
	return "", nil
}

func (engine) Here(system string) string {
	if system != "linux" {
		return "host.docker.internal"
	}
	if on, _ := ask("info", "--format", "{{.OperatingSystem}}"); strings.TrimSpace(on) == "Docker Desktop" {
		return "host.docker.internal"
	}
	return ""
}

func (e engine) Stops(s places.Start) error {
	if _, err := ask("image", "inspect", s.Image); err != nil && strings.Contains(strings.ToLower(err.Error()), "no such image") {
		return fmt.Errorf("docker does not have the image that agents run in: build it with `%s` in the source of Agenity", e.Ways().Build)
	}
	info, _ := ask("info", "--format", "{{.KernelVersion}} {{.SecurityOptions}}")
	kernel, options, _ := strings.Cut(strings.TrimSpace(info), " ")
	if here, _ := os.ReadFile("/proc/sys/kernel/osrelease"); s.Shares && kernel != "" && kernel != strings.TrimSpace(string(here)) {
		return fmt.Errorf("docker runs its containers on another machine or in a virtual one (Linux %s, here it is %s), where agents reach neither their files nor Agenity's tools: use a docker or podman that runs on this machine itself", kernel, strings.TrimSpace(string(here)))
	}
	// There the person is root in the container and every other user a stranger.
	if strings.Contains(options, "name=rootless") {
		return errors.New("docker runs without root here, and then an agent cannot write into its own home: use podman, or the docker service of the system")
	}
	if strings.Contains(options, "name=userns") { // likewise
		return errors.New("docker gives the users in its containers other numbers here (userns-remap), and then an agent cannot write into its own home: use podman, or a docker without userns-remap")
	}
	if s.Root {
		return errors.New("Agenity runs as root here, and then an agent, which is never root, cannot write into its own home with docker: start Agenity as another user, one who may use docker")
	}
	return nil
}

func (engine) Ready(string, string, []string, func(string)) error { return nil }

func (engine) As(uid, gid int) []string {
	return []string{"--user", fmt.Sprintf("%d:%d", uid, gid)}
}

func (engine) Machine(ask func(...string) (string, error)) (is places.Machine, err error) {
	out, err := ask("info", "--format", "{{.NCPU}} {{.MemTotal}} {{.SecurityOptions}}")
	if err != nil {
		return is, err
	}
	f := strings.SplitN(out+"  ", " ", 3)
	is.Cores, _ = strconv.Atoi(f[0])
	bytes, _ := strconv.ParseInt(f[1], 10, 64)
	is.MemoryMiB, is.OwnRoot = int(bytes>>20), strings.Contains(f[2], "name=rootless")
	return is, nil
}

// Jobs: a check in a container of it is not built yet (docs/adr/0094, point 8).
func (engine) Jobs(string, string) places.Jobs { return nil }
