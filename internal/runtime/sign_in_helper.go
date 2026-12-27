package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
)

// SignInHelperName and a number are the name of a sign-in helper.
const SignInHelperName = "oauth-capture-"

var aSignInHelper = regexp.MustCompile("^" + SignInHelperName + `\d+$`)

// StartSignInHelper starts claude-code without a sign-in, so that it prints the
// address where a person signs in. It is a process of the daemon and not an
// agent: it enters no registry, so no list, pane, team, hook or tool can see it
// or type to it, and it gets neither a briefing nor a credential.
//
// The caller ends it with stop. That also removes what it had in the state folder:
// with containers claude-code leaves the whole sign-in in its home, also the part
// that no agent gets, with which it can be renewed.
func (r *Runtime) StartSignInHelper(name, cwd string) (sess *session.Session, stop func(), err error) {
	agent, err := agentcatalog.Lookup(register.ClaudeCode)
	if err != nil {
		return nil, nil, fmt.Errorf("sign-in helper: %w", err)
	}
	if err := r.canStart(); err != nil {
		return nil, nil, fmt.Errorf("sign-in helper: %w", err)
	}
	defer func() {
		if err != nil {
			r.removeSignIn(name)
		}
	}()
	argv, env := r.resolve(agent, nil, nil)
	// With one of these claude-code asks for no sign-in, or it takes the new one to that server.
	env = stripEnv(r.inherited(env, nil), "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL")
	home, err := r.containerRuntime.AgentHomeDir(name, r.stateDir)
	if err != nil {
		return nil, nil, fmt.Errorf("sign-in helper: home: %w", err)
	}
	if r.sharedHome() && firstRunIsOver(home) {
		argv = append(argv[:1], "auth", "login")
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
		_ = r.stopContainer(name, closeClient(sess))
		r.removeSignIn(name)
	}, nil
}

// firstRunIsOver says whether claude-code has asked its first questions in this home.
// Then it goes straight to its prompt, without a sign-in too, and never prints the
// address by itself.
func firstRunIsOver(home string) bool {
	var note struct {
		Done bool `json:"hasCompletedOnboarding"`
	}
	b, err := os.ReadFile(filepath.Join(home, ".claude.json"))
	return err == nil && json.Unmarshal(b, &note) == nil && note.Done
}

// removeSignIn removes the folder of a sign-in helper that has ended. Without
// containers the helper worked in the person's own home, which is not in there.
func (r *Runtime) removeSignIn(name string) {
	dir := filepath.Join(r.stateDir, "agents", name)
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity] a sign-in for Claude is still in %s, because Agenity cannot remove that folder: %v. The next start of Agenity tries it again\n", dir, err)
	}
}

// removeOldSignIns removes what sign-in helpers left that this daemon did not end:
// earlier versions left all of them, and a daemon that was killed the last one. An
// agent can have such a name too, and keeps its home; when nobody could read which
// agents there are, all of them stay.
func (r *Runtime) removeOldSignIns() {
	r.mu.Lock()
	if r.sessionsRepo != nil && r.desiredRepo == nil { // see LoadAgents
		r.mu.Unlock()
		return
	}
	agents := map[string]bool{}
	for name := range r.byName {
		agents[name] = true
	}
	for _, d := range r.desired {
		agents[cmp.Or(d.home, d.spec.Name)] = true
	}
	r.mu.Unlock()
	all, _ := os.ReadDir(filepath.Join(r.stateDir, "agents"))
	for _, e := range all {
		if e.IsDir() && aSignInHelper.MatchString(e.Name()) && !agents[e.Name()] {
			r.removeSignIn(e.Name())
		}
	}
}
