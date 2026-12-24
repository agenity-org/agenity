package runtime

import (
	"context"
	"errors"
	"fmt"

	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// StartSignInHelper starts claude-code without a sign-in, so that it prints the
// address where a person signs in. It is a process of the daemon and not an
// agent: it enters no registry, so no list, pane, team, hook or tool can see it
// or type to it, and it gets neither a briefing nor the daemon's token.
//
// The caller ends it with stop.
func (r *Runtime) StartSignInHelper(name, cwd string) (sess *session.Session, stop func(), err error) {
	agent, err := agentcatalog.Lookup("claude-code")
	if err != nil {
		return nil, nil, fmt.Errorf("sign-in helper: %w", err)
	}
	if err := r.canStart(); err != nil {
		return nil, nil, fmt.Errorf("sign-in helper: %w", err)
	}
	argv, env := r.resolve(agent, nil, nil)
	env = withoutPersonsTerminal(env, nil)
	home, err := r.containerRuntime.AgentHomeDir(name, r.stateDir)
	if err != nil {
		return nil, nil, fmt.Errorf("sign-in helper: home: %w", err)
	}
	secrets, _, err := r.materializeAgentSecrets(SpawnSpec{Name: name, AgentSlug: agent.Slug, ClaudeTokenID: noAccount})
	if err != nil {
		return nil, nil, fmt.Errorf("sign-in helper: secrets: %w", err)
	}
	art, err := r.spawner.Spawn(context.Background(), SpawnRequest{
		Name: name, AgentHomeDir: home, SecretsDir: secrets, Cwd: cwd, Mounts: r.withName([]Mount{{cwd, cwd, "rw"}}), Argv: argv, Env: env,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("sign-in helper: %w", err)
	}
	if art.PodName != "" {
		return nil, nil, errors.New("sign-in helper: it cannot run in a pod yet")
	}
	dir, err := r.startIn(cwd)
	if err != nil {
		return nil, nil, fmt.Errorf("sign-in helper: %w", err)
	}
	sess, err = session.New(newSessionID(name), session.Spec{Command: art.LocalArgv, Env: art.LocalEnv, Cwd: dir})
	if err != nil {
		return nil, nil, fmt.Errorf("sign-in helper: %w", err)
	}
	return sess, func() {
		_ = sess.Close()
		_ = r.containerRuntime.StopContainer(name)
	}, nil
}
