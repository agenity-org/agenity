package runtime

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"slices"
)

// credential is what an agent shows the tool server to say who it is. Each start
// makes a new one, and it ends with the session. Only its hash is kept, and only
// in memory: nothing on the disk opens the tool server in an agent's name.
type credential struct {
	session string
	agent   string // its ID, which stays
	name    string // the one of the start; its program goes on sending it after a rename
	noted   bool   // that it sent another name
}

// newCredential makes the credential of one start, which works at once: the agent
// can call before Spawn has it in the list.
func (r *Runtime) newCredential(session, agent, name string) string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails
	text := base64.RawURLEncoding.EncodeToString(b)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.credentials[sha256.Sum256([]byte(text))] = &credential{session: session, agent: agent, name: name}
	return text
}

// endCredentialLocked takes the credential of a session back.
func (r *Runtime) endCredentialLocked(session string) {
	for hash, c := range r.credentials {
		if c.session == session {
			delete(r.credentials, hash)
		}
	}
}

// AnAgentHas says whether the settings of an agent in the state folder give
// Agenity's tools the person's token, as those of versions before the credentials do.
func AnAgentHas(token, stateDir string) bool {
	dir := os.DirFS(stateDir) // its name can have the signs of a pattern in it
	files, _ := fs.Glob(dir, "sessions/*/.mcp.json")
	return slices.ContainsFunc(files, func(file string) bool {
		var settings struct {
			MCPServers map[string]struct{ Env, Headers map[string]string }
		}
		b, _ := fs.ReadFile(dir, file)
		_ = json.Unmarshal(b, &settings) // what it cannot read is not ours

		// the entry has had both names
		return slices.ContainsFunc([]string{"agenity", "chepherd"}, func(name string) bool {
			ours := settings.MCPServers[name]
			return ours.Env["CHEPHERD_TOKEN"] == token || ours.Headers["Authorization"] == "Bearer "+token
		})
	})
}

// Caller is who wants something of Agenity. An agent has an ID, and that says which one it
// is: its name can become another one while it calls. A person's tool has only a name.
type Caller struct{ Name, ID string }

// AgentWith returns the agent with this credential under the name that it has now, and
// false when no running agent has it. sent is the name that came with the call; it
// decides nothing, and another one than the agent's own is an event, once.
func (r *Runtime) AgentWith(text, sent string) (Caller, bool) {
	r.mu.Lock()
	c := r.credentials[sha256.Sum256([]byte(text))]
	if c == nil {
		r.mu.Unlock()
		return Caller{}, false
	}
	name := c.name
	if info := r.info[c.session]; info != nil {
		name = info.Name
	}
	other := sent != "" && sent != name && sent != c.name && !c.noted
	c.noted = c.noted || other
	r.mu.Unlock()
	if other {
		r.RecordEvent(Event{
			Kind: "other_name", Actor: name,
			Body: fmt.Sprintf("agent %q called a tool under the name %q; it counts as %q", name, sent, name),
			Meta: map[string]any{"name": name, "sent": sent},
		})
	}
	return Caller{Name: name, ID: c.agent}, true
}
