package runtime

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
)

// Without podman or docker an agent runs in the home of the person who runs the
// daemon. The files there are that person's own, so nothing in this file may
// lose one of them:
//   - claude-code has a folder of its own for its settings (claude_accounts.go) and
//     gets its briefing on its command line, and ~/.claude/CLAUDE.md is not written;
//   - an agent type that reads no file of ours gets none;
//   - the others read fixed files in the home. The daemon remembers what it
//     wrote last. Anything else it finds there is the person's, or the agent
//     program's, and is kept beside the file before it is replaced. Settings
//     are added to the ones that are there.

// homeFiles lets one start at a time read, merge and write there.
var homeFiles sync.Mutex

// sharedHome says whether agents run in the daemon's own home.
func (r *Runtime) sharedHome() bool {
	return r.containerRuntime != nil && r.containerRuntime.Name() == "bare"
}

// agentsAfter is by how many steps of nice(2) an agent beside the daemon comes after it. With 10
// a program has about a tenth of the weight of the daemon.
const agentsAfter = 10

// after is that for one agent. What is in a container of its own shares the processor by the
// limits of that. And a person waits for the answer of Agenity itself.
func (r *Runtime) after(agent string) int {
	if !r.sharedHome() || agent == itselfID {
		return 0
	}
	return agentsAfter
}

// beforeOpenCode lets one OpenCode at a time make the database of a home: of two that begin at the
// same moment in a new one, the second ends with "Standalone server exited before reporting
// readiness" (OpenCode 2.6.7). Once it is there they start side by side. What it returns is called
// with the session, or with nil when none has begun.
func (r *Runtime) beforeOpenCode(slug string, env []string) func(*session.Session) {
	nothing := func(*session.Session) {}
	if p, _ := register.Current().Program(slug); !r.sharedHome() || register.Adapter(slug) != "opencode" || p.Ready == "" {
		return nothing
	}
	home, _ := os.UserHomeDir()
	data := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "HOME="); ok {
			home = v
		} else if v, ok := strings.CutPrefix(kv, "XDG_DATA_HOME="); ok {
			data = v
		}
	}
	r.firstOpenCode.Lock()
	if _, err := os.Stat(filepath.Join(cmp.Or(data, filepath.Join(home, ".local", "share")), "opencode", "opencode.db")); err == nil {
		r.firstOpenCode.Unlock()
		return nothing
	}
	return func(s *session.Session) {
		if s == nil {
			r.firstOpenCode.Unlock()
			return
		}
		go func() {
			defer r.firstOpenCode.Unlock()
			if o := r.overOf(s.ID); o != nil {
				o.takes()
				return
			}
			AnswerFirstQuestions(s) // it returns when the agent takes messages, has ended, or is very slow
		}()
	}
}

// writeBriefing gives the agent its briefing as files in its home.
func (r *Runtime) writeBriefing(spec SpawnSpec, home string, peers []PeerBrief) {
	canon := r.teamCanonBody(spec.Team)
	program, _ := register.Current().Program(spec.AgentSlug)
	source, _ := sourceOf(program, r.modelOf(program, spec))
	spec.Team = cmp.Or(spec.Team, "none")
	if ofCodex := signerFor(spec.AgentSlug) == codexSigns; ofCodex || !r.sharedHome() {
		if ofCodex { // its folder is its own in any case
			home = spec.claudeHome
		}
		r.giveFiles("chepherd-spawn-briefing", spec.Name, home, briefingFiles(spec, peers, canon, source.lowLimit()))
		r.takeOldSkills(spec, home)
		return
	}
	rel := flavorContextFile(spec.AgentSlug)
	if rel == "" {
		return // claude-code: see sharedHomeBriefing; the rest read no file of ours
	}
	homeFiles.Lock()
	defer homeFiles.Unlock()
	path := filepath.Join(home, rel)
	body := []byte(renderFlavorBriefing(spec, peers, canon, source.lowLimit()))
	if own := r.ownFile(program, spec.place, rel); own != "" {
		setAsideLeftBriefing(path)
		if err := os.WriteFile(own, body, 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "[chepherd-shared-home] %s: %s not written: %v\n", spec.Name, own, err)
		}
		return
	}
	if err := r.replaceInHome(path, body, true); err != nil {
		fmt.Fprintf(os.Stderr, "[chepherd-shared-home] %s: %s not written: %v\n", spec.Name, path, err)
	}
}

// ownFile is where an agent has a file of its own in place of the one at rel in a home that
// many share, "" when its program cannot be told of one or the home is its own.
func (r *Runtime) ownFile(p register.Program, place, rel string) string {
	if !r.sharedHome() || p.SettingsEnv == "" || place == "" || rel == "" {
		return ""
	}
	return filepath.Join(r.stateDir, "sessions", place, filepath.Base(rel))
}

// setAsideLeftBriefing renames a briefing that Agenity up to 0.14 wrote into the home of the
// person: it tells every later agent there that it is the one of then.
func setAsideLeftBriefing(path string) {
	b, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(b), "# Agenity worker briefing — ") && !strings.HasPrefix(string(b), "# Agenity mesh worker — ") {
		return
	}
	kept := besideName(path)
	if err := os.Rename(path, kept); err != nil {
		fmt.Fprintf(os.Stderr, "[chepherd-shared-home] %s: the briefing of an earlier agent stays: %v\n", path, err)
		return
	}
	fmt.Fprintf(os.Stderr, "[chepherd-shared-home] the briefing of an earlier agent, %s, is now %s\n", path, kept)
}

// writeSettings adds cfg to the settings file at path.
func (r *Runtime) writeSettings(path string, cfg map[string]any) error {
	homeFiles.Lock()
	defer homeFiles.Unlock()
	merged, loses := addToSettings(path, cfg)
	b, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return err
	}
	return r.replaceInHome(path, b, loses)
}

// sharedHomeBriefing is the text claude-code gets on its command line instead
// of files: the briefing and the skills.
func sharedHomeBriefing(spec SpawnSpec, peers []PeerBrief) string {
	var b strings.Builder
	spec.Team = cmp.Or(spec.Team, "none")
	b.WriteString(strings.Replace(renderAgentClaudeMD(spec, peers), briefingRegenNote,
		"This briefing was given to you at start and does not change. Call `agenity.list` for the agents that are there now.\n\n", 1))
	writeEmbeddedSkills(&b, spec)
	return b.String()
}

// setAsideOldBriefing renames a ~/.claude/CLAUDE.md that an earlier version
// generated. It names one past agent, and every session in this home reads it.
// One that the person wrote in stays, and the log says so.
func setAsideOldBriefing(home string) {
	path := filepath.Join(home, ".claude", "CLAUDE.md")
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	generated, only := isGeneratedBriefing(string(b))
	switch {
	case !generated:
	case !only:
		fmt.Fprintf(os.Stderr, "[chepherd-shared-home] %s is an old generated briefing with text of your own. It stays; remove the generated part, every claude in this home reads it.\n", path)
	default:
		kept := besideName(path)
		if err := os.Rename(path, kept); err != nil {
			fmt.Fprintf(os.Stderr, "[chepherd-shared-home] %s: old generated briefing stays: %v\n", path, err)
			return
		}
		fmt.Fprintf(os.Stderr, "[chepherd-shared-home] the generated briefing %s is now %s\n", path, kept)
	}
}

// isGeneratedBriefing says whether a text is a generated briefing from its
// first line to its last, and whether it has only the headings of one.
func isGeneratedBriefing(s string) (generated, only bool) {
	s = strings.TrimSpace(s)
	for _, name := range []string{"chepherd", "Agenity"} {
		if strings.HasPrefix(s, "# "+name+" worker briefing — ") && strings.HasSuffix(s, "_Generated by "+name+" at spawn time. To regenerate, stop + respawn this agent._") {
			generated = true
		}
	}
	if !generated {
		return false, false
	}
	known := map[string]bool{}
	for _, one := range []string{"What chepherd is", "What Agenity is", "Your identity", "Your peers (snapshot at spawn time)", "How to talk to peers", "Inbound peer messages — the knock pattern", "How to talk to the operator", "How to react to team changes", "What good looks like for your role", "MCP tools you have"} {
		known["## "+one] = true // up to 0.25
	}
	for _, line := range strings.Split(renderAgentClaudeMD(SpawnSpec{}, nil), "\n") {
		if strings.HasPrefix(line, "#") {
			known[strings.TrimSpace(line)] = true
		}
	}
	for n, line := range strings.Split(s, "\n") {
		if n > 0 && strings.HasPrefix(line, "#") && !known[strings.TrimSpace(line)] {
			return true, false
		}
	}
	return true, true
}

// addToSettings returns the settings file at path with cfg added to it: what
// cfg names wins, one level down as well, and everything else stays. loses says
// that a value is replaced that somebody else set; an entry of the daemon's own
// tool server changes with every agent and does not count.
func addToSettings(path string, cfg map[string]any) (merged map[string]any, loses bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, false
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var own map[string]any
	if dec.Decode(&own) != nil || own == nil {
		return cfg, true
	}
	if _, err := dec.Token(); err != io.EOF {
		return cfg, true // a comment after the settings, for one, cannot be merged
	}
	set := func(m map[string]any, key string, value any) {
		if old, there := m[key]; there && !sameJSON(old, value) && !isOurServer(old) {
			loses = true
		}
		m[key] = value
	}
	// The server was called chepherd until December 2026. Our own entry goes, or
	// the agent would have every tool twice.
	for _, key := range []string{"mcpServers", "mcp"} {
		if servers, ok := own[key].(map[string]any); ok && isOurServer(servers["chepherd"]) {
			delete(servers, "chepherd")
		}
	}
	for key, value := range cfg {
		theirs, both := own[key].(map[string]any)
		add, ok := value.(map[string]any)
		if !both || !ok {
			set(own, key, value)
			continue
		}
		for k, v := range add {
			set(theirs, k, v)
		}
	}
	return own, loses
}

// isOurServer says whether a tool server in a settings file is the daemon's: it
// names the agent it was written for.
func isOurServer(entry any) bool {
	b, err := json.Marshal(entry)
	return err == nil && (bytes.Contains(b, []byte(`"CHEPHERD_AGENT_NAME":`)) || bytes.Contains(b, []byte(`"X-Chepherd-Agent":`)))
}

func sameJSON(a, b any) bool {
	x, err1 := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}

// replaceInHome puts body at path, with the rights of the file that was there. A
// file that the daemon did not write is kept beside it when keep is set. A link
// is always kept as the link it is and never written through: it may lead to
// another file of the person's own. The path always holds the old file or the
// new one.
func (r *Runtime) replaceInHome(path string, body []byte, keep bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	rights := os.FileMode(0o600) // settings hold tokens
	if fi, err := os.Stat(path); err == nil {
		rights = fi.Mode().Perm()
	}
	if fi, err := os.Lstat(path); err == nil {
		link := fi.Mode()&os.ModeSymlink != 0
		if !link {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			keep = keep && fingerprint(b) != r.lastWritten(path)
		}
		if link || keep {
			kept := besideName(path)
			if err := keepAs(path, kept, link, rights); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "[chepherd-shared-home] %s: what was there is kept as %s\n", path, kept)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".agenity-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(body)
	if err == nil {
		err = tmp.Chmod(rights)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	return r.noteWritten(path, body)
}

// keepAs gives the file at path a second name, and leaves it where it is.
func keepAs(path, kept string, link bool, rights os.FileMode) error {
	if link {
		to, err := os.Readlink(path)
		if err != nil {
			return err
		}
		return os.Symlink(to, kept)
	}
	if os.Link(path, kept) == nil {
		return nil
	}
	b, err := os.ReadFile(path) // a file system without hard links
	if err != nil {
		return err
	}
	return os.WriteFile(kept, b, rights)
}

// The daemon keeps a fingerprint of what it last wrote to each path.

func (r *Runtime) notePath(path string) string {
	return filepath.Join(r.stateDir, "shared-home", fingerprint([]byte(path)))
}

func (r *Runtime) lastWritten(path string) string {
	b, _ := os.ReadFile(r.notePath(path))
	return string(b)
}

func (r *Runtime) noteWritten(path string, body []byte) error {
	note := r.notePath(path)
	if err := os.MkdirAll(filepath.Dir(note), 0o700); err != nil {
		return err
	}
	return os.WriteFile(note, []byte(fingerprint(body)), 0o600)
}

func fingerprint(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func besideName(path string) string {
	return fmt.Sprintf("%s.before-agenity-%d", path, time.Now().UnixNano())
}

// forLog shortens long arguments: a briefing in the log three times per start
// hides everything else.
func forLog(argv []string) []string {
	out := make([]string, len(argv))
	for i, a := range argv {
		if len(a) > 200 {
			a = fmt.Sprintf("%s… (%d bytes)", strings.ToValidUTF8(a[:60], ""), len(a))
		}
		out[i] = a
	}
	return out
}

// AgentsBeside says whether agents run beside the daemon as its own user, so that they can read its files: only where the installation allows
// that (apart.Only). It takes no lock: the book of rights asks it.
func (r *Runtime) AgentsBeside() bool { return r.sharedHome() && !r.apart() }
