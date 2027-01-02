package runtime

import (
	"context"
	"errors"
	"fmt"

	"github.com/agenity-org/agenity/internal/apart"
	"github.com/agenity-org/agenity/internal/places"
)

// AgentSpawner brings up an agent on this machine: in a container of its own, or beside the daemon
// where whoever runs the installation has said so. Agents that run somewhere else are orders to a place (elsewhere.go).
type AgentSpawner interface {
	// Mode is the canonical name, "podman-sidecar".
	Mode() string

	// Spawn returns the argv that ptyhost executes.
	Spawn(ctx context.Context, req SpawnRequest) (*SpawnArtifact, error)

	// Terminate stops the agent container. Idempotent.
	Terminate(ctx context.Context, name string) error
}

// SpawnRequest carries everything a spawner needs to provision an agent.
// Subset of SpawnSpec — only the bits relevant after argv has been
// resolved by the agent catalog.
type SpawnRequest struct {
	Name         string
	AgentHomeDir string
	SecretsDir   string
	Cwd          string
	Mounts       []Mount  // the folder that Cwd is or lies in, and what covers a part of it
	Argv         []string // resolved CLI argv (claude --dangerously-skip-permissions ...)
	Env          []string // KEY=VALUE pairs
	// Own: it is a program of Agenity itself: what it thinks with, a seat, or the window for a sign-in. Who forgets to say so starts none
	// where only those run beside Agenity (apart.go).
	Own bool
}

// SpawnArtifact is how the daemon starts the process of the agent.
type SpawnArtifact struct {
	LocalArgv []string
	LocalEnv  []string
}

// NewAgentSpawner constructs the spawner. mode is $CHEPHERD_SPAWNER, and names one thing in
// two words. The names operator and direct stood for Pods and were never built.
func NewAgentSpawner(mode string, cr ContainerRuntime) (AgentSpawner, error) {
	switch mode {
	case "", "podman-sidecar", "local":
		return &LocalRuntimeSpawner{cr: cr}, nil
	}
	return nil, fmt.Errorf("the setting CHEPHERD_SPAWNER=%q is not one of podman-sidecar and local. Take it out: agents in Pods of their own are switched on in the Helm chart%s", mode, places.OwnCluster().At(places.OwnCluster().Switch))
}

// ─── LocalRuntimeSpawner ─────────────────────────────────────────────────────
//
// Wraps the existing ContainerRuntime (Containers / BareExecRuntime) so the chepherd daemon's spawn path is unchanged when
// running in single-host mode.

type LocalRuntimeSpawner struct {
	cr ContainerRuntime
}

func (s *LocalRuntimeSpawner) Mode() string { return "podman-sidecar" }

func (s *LocalRuntimeSpawner) Spawn(_ context.Context, req SpawnRequest) (*SpawnArtifact, error) {
	if !req.Own && apart.Only() && s.cr.Name() == "bare" {
		return nil, errors.New(besideNone)
	}
	if c, is := s.cr.(*Containers); is {
		if err := c.ready(); err != nil {
			return nil, err
		}
	}
	argv, env := s.cr.SpawnArgs(req.Name, req.AgentHomeDir, req.SecretsDir, req.Cwd, req.Mounts, req.Argv, req.Env)
	return &SpawnArtifact{LocalArgv: argv, LocalEnv: env}, nil
}

func (s *LocalRuntimeSpawner) Terminate(_ context.Context, name string) error {
	// Best-effort stop — ignored if container already gone.
	// The PTY teardown in session.go is the source of truth for "stopped".
	return nil
}
