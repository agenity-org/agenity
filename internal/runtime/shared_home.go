package runtime

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// Without podman or docker an agent runs in the home of the person who runs the
// daemon. The files there are that person's own, so nothing in this file may
// lose one of them:
//   - claude-code gets its briefing on its command line, and ~/.claude/CLAUDE.md
//     is not written;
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

// writeBriefing gives the agent its briefing as files in its home.
func (r *Runtime) writeBriefing(spec SpawnSpec, home string, peers []PeerBrief) {
	canon := r.teamCanonBody(spec.Team)
	program, _ := register.Current().Program(spec.AgentSlug)
	source, _ := sourceOf(program, r.modelOf(program, spec))
	spec.Team = cmp.Or(spec.Team, "none")
	if !r.sharedHome() {
		r.giveFiles("chepherd-spawn-briefing", spec.Name, home, briefingFiles(spec, peers, canon, source.lowLimit()))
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
	known := map[string]bool{"## What chepherd is": true, "## What Agenity is": true}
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

// hostAccount names the sign-in of this machine where an account is asked for,
// as the dashboard's list of accounts does. noAccount asks for none.
const (
	hostAccount = "host"
	noAccount   = "__none__"
)

// accountName is an account in a sentence for a person. The dashboard's list of
// accounts shows the label and not the id.
func (r *Runtime) accountName(id string) string {
	if id == hostAccount {
		return "the sign-in of this machine"
	}
	if r.vault != nil {
		for _, c := range r.vault.ListByProvider("claude-oauth") {
			if c.ID == id && c.Label != "" {
				return fmt.Sprintf("the account %q (%s)", c.Label, id)
			}
		}
	}
	return "the account " + id
}

// storedAccount is the account an agent is to start with: the picked one, or
// else the one it ran on before the daemon was restarted. "" when neither is
// known.
func (s SpawnSpec) storedAccount() string {
	if s.ClaudeTokenID != "" {
		return s.ClaudeTokenID
	}
	return s.ClaudeAccount
}

// saySharedSignIn notes that a pick has no effect without containers.
func (r *Runtime) saySharedSignIn(spec SpawnSpec) {
	unused := ""
	if id := spec.storedAccount(); id != "" && id != hostAccount && id != noAccount {
		unused = "; " + r.accountName(id) + " is not used"
	}
	fmt.Fprintf(os.Stderr, "[chepherd-spawn-secrets] %s: without containers all agents share the sign-in of this machine%s\n", spec.Name, unused)
}

// pickToKeep is the pick that a session goes on with: none when it gave way to
// the account the agent runs on, and none where no pick has an effect.
func (r *Runtime) pickToKeep(program, picked, runsOn string) string {
	if picked != noAccount && register.IsClaude(program) && (r.sharedHome() || runsOn != "" && runsOn != picked) {
		return ""
	}
	return picked
}

// validClaudeCreds says whether the access token lives for another minute.
func validClaudeCreds(payload string) bool {
	return claudeCredsExpiresAt(payload) > time.Now().Add(time.Minute).UnixMilli()
}

// workingClaudeCreds says whether an agent can start on this sign-in. A
// long-lived token names neither an end nor a refresh token, and works as far as
// anybody can tell.
func workingClaudeCreds(payload string) bool {
	if validClaudeCreds(payload) {
		return true
	}
	var doc struct {
		ClaudeAiOauth struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
			ExpiresAt    int64  `json:"expiresAt"`
		} `json:"claudeAiOauth"`
	}
	err := json.Unmarshal([]byte(payload), &doc)
	c := doc.ClaudeAiOauth
	return err == nil && c.AccessToken != "" && c.RefreshToken == "" && c.ExpiresAt == 0
}

// hostGoesFirst says whether the machine's own sign-in is used instead of the
// newest account from the vault, when none was picked. It is when it lives
// longer, and never when it has expired itself: the account can be renewed and
// kept, the file perhaps not.
func hostGoesFirst(host, account string) bool {
	return claudeCredsExpiresAt(host) > claudeCredsExpiresAt(account) && (account == "" || validClaudeCreds(host))
}

// errNoAnswer says nothing about the account: it may be renewed later.
var errNoAnswer = errors.New("the service that renews Claude sign-ins gives no usable answer; try again in a few minutes")

var errNoClaudeAccount = errors.New("no Claude sign-in works here. Connect Claude again in the dashboard, or sign in with claude on the machine where Agenity runs")

// claudeSignIn is the sign-in that was chosen for a start, and its account, as
// in SessionInfo.ClaudeAccount.
type claudeSignIn struct{ payload, account string }

// chooseSignIn chooses the account for the start of spec, unless that is done.
// Whoever stops an agent to start it again calls this before the stop: when no
// account works, the agent that runs must stay. The start then uses what was
// chosen here. It neither chooses again nor renews again.
func (r *Runtime) chooseSignIn(spec *SpawnSpec) error {
	claude := spec.AgentSlug == "" || register.IsClaude(spec.AgentSlug)
	if !claude || spec.signIn != nil || spec.storedAccount() == noAccount {
		return nil
	}
	// #264 — a refresh token works once. When the agents of a team start
	// together, or while the background renews, the account is read, renewed and
	// put back by one of them at a time.
	r.claudeRefreshMu.Lock()
	defer r.claudeRefreshMu.Unlock()
	payload, account, err := r.claudeCredsForStart(spec.Name, spec.storedAccount(), claudeSignInFile)
	if err != nil {
		return err
	}
	spec.signIn = &claudeSignIn{payload, account}
	return nil
}

// claudeCredsForStart returns the sign-in that an agent starts with and its
// account. It is renewed when needed: claude-code shows its login screen when the
// token has ended at the start, and never takes that screen away again.
//
// stored is the account the agent is to have, "" for none. One that neither works
// nor can be renewed counts as none (#765): a person who signs in again in the
// dashboard gets a new account, and the agent must reach it. While the service
// that renews it gives no answer it is not dead, and the start is refused: a
// short outage must not take the agent off the account that was picked for it.
// The price is an account that is dead without the service ever saying so: it is
// refused until a person removes it, and the error says that. A sign-in that
// cannot be read counts as none as well: an entry the vault cannot decrypt, or the
// file of this machine while somebody writes it.
// The caller holds claudeRefreshMu.
func (r *Runtime) claudeCredsForStart(agent, stored string, fs signInFile) (payload, account string, err error) {
	say := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, "[chepherd-spawn-secrets] %s: %s\n", agent, fmt.Sprintf(format, args...))
	}
	if r.sharedHome() {
		// claude-code reads and renews the sign-in in the home itself, and never
		// this copy. A renewal here would spend the refresh token of that file and
		// leave the file with the spent one.
		for _, id := range r.claudeAccounts("", fs) {
			if payload = r.storedClaudeCreds(id, fs); payload != "" {
				return payload, "", nil
			}
		}
		return "", "", errNoClaudeAccount
	}

	// A service that gives no answer is asked once: that may take ten seconds,
	// and every other start waits for the lock.
	var silent error
	fresh := func(id string) (string, error) {
		if silent != nil {
			return r.storedClaudeCreds(id, fs), nil
		}
		payload, err := r.freshClaudeCreds(id, fs)
		if errors.Is(err, errNoAnswer) {
			silent, err = err, nil
		}
		return payload, err
	}
	gaveWay := ""
	if stored != "" {
		payload, err = fresh(stored)
		if err == nil && workingClaudeCreds(payload) {
			say("%s is used (%d bytes)", r.accountName(stored), len(payload))
			return payload, stored, nil
		}
		if silent != nil {
			// The dashboard cannot give an agent another account, only remove one.
			helps := "remove this account in the dashboard under Settings, Accounts & Providers: the next start then takes another one"
			if stored == hostAccount {
				helps = "sign in again with claude on this machine"
			}
			err = fmt.Errorf("%s has expired: %w. If it stays like this, %s", r.accountName(stored), silent, helps)
			say("%v", err)
			return "", "", err
		}
		gaveWay = r.accountName(stored) + " has expired and cannot be renewed; "
		if err == nil && payload == "" {
			gaveWay = r.accountName(stored) + " is not there any more; "
		}
	}
	// What an agent without an account starts with when nothing works: the
	// renewal in the background may still bring it back.
	var last struct {
		payload, account string
		err              error
	}
	for _, id := range r.claudeAccounts(stored, fs) {
		payload, err = fresh(id)
		if err == nil && workingClaudeCreds(payload) {
			say("%s%s is used (%d bytes)", gaveWay, r.accountName(id), len(payload))
			return payload, id, nil
		}
		if last.account == "" && (err != nil || payload != "") {
			last.payload, last.account, last.err = payload, id, err
		}
	}
	switch {
	case stored != "" && silent != nil:
		err = fmt.Errorf("%sno other account works: %w. If it stays like this, add an account in the dashboard", gaveWay, silent)
		say("%v", err)
		return "", "", err
	case stored != "":
		say("%sno other account works", gaveWay)
		return "", "", errNoClaudeAccount
	case last.account == "":
		return "", "", errNoClaudeAccount
	case last.err == nil:
		why := "cannot be renewed"
		if silent != nil {
			why = silent.Error()
		}
		say("no account works; %s is used, which has expired: %s", r.accountName(last.account), why)
	}
	return last.payload, last.account, last.err
}

// claudeAccounts lists the accounts for an agent that has none of its own, the
// best one first: the newest of the vault, then the sign-in of this machine,
// then the older ones of the vault. The machine's goes first when it lives
// longer (#369): people who use claude there would otherwise get agents with a
// token that ended hours ago. without is left out.
func (r *Runtime) claudeAccounts(without string, fs signInFile) []string {
	var ids []string
	if r.vault != nil {
		for _, c := range r.vault.ListByProvider(fs.From) { // the newest is last
			if c.ID != without {
				ids = append(ids, c.ID)
			}
		}
		slices.Reverse(ids)
	}
	host := r.storedClaudeCreds(hostAccount, fs)
	if without == hostAccount || claudeCredsExpiresAt(host) == 0 {
		return ids // nobody is signed in there
	}
	if len(ids) == 0 || hostGoesFirst(host, r.storedClaudeCreds(ids[0], fs)) {
		return append([]string{hostAccount}, ids...)
	}
	return slices.Insert(ids, 1, hostAccount)
}

// storedClaudeCreds returns the sign-in of an account as it is stored, "" when
// there is none.
func (r *Runtime) storedClaudeCreds(account string, fs signInFile) string {
	if account == hostAccount {
		b, err := r.ReadFile(hostOAuthCredsPath(fs))
		if errors.Is(err, errLeadsOut) {
			fmt.Fprintf(os.Stderr, "[chepherd-spawn-secrets] the sign-in of this machine does not count: %v\n", err)
		}
		return string(b)
	}
	if r.vault == nil {
		return ""
	}
	v, err := r.vault.GetValue(account)
	if err != nil {
		return ""
	}
	return v
}

// freshClaudeCreds returns the sign-in of one account, renewed and put back when
// needed. When it cannot be renewed it comes back as it is, with errNoAnswer when
// the service did not refuse it. The caller holds claudeRefreshMu.
func (r *Runtime) freshClaudeCreds(account string, fs signInFile) (string, error) {
	payload := r.storedClaudeCreds(account, fs)
	if account == hostAccount {
		return r.renewHostCreds(payload, hostOAuthCredsPath(fs))
	}
	refreshed, ok, err := refreshClaudeOAuthIfNeeded(payload)
	if ok {
		if err := r.vault.UpdateValue(account, refreshed); err != nil {
			fmt.Fprintf(os.Stderr, "[chepherd-spawn-secrets] %s was renewed, but the new pair could not be stored: %v. The stored one is spent; sign in again when this one ends\n", r.accountName(account), err)
		}
	}
	return refreshed, err
}

// renewHostCreds returns payload, the sign-in in hostFile, renewed and put back
// when it has expired: a refresh token works once. When it could not be put
// back, nothing is renewed and the error says what to do.
func (r *Runtime) renewHostCreds(payload, hostFile string) (string, error) {
	if claudeCredsExpiresAt(payload) == 0 || validClaudeCreds(payload) {
		return payload, nil
	}
	in, target, err := r.within(hostFile)
	var f *os.File
	if err == nil {
		defer in.Close()
		f, err = openIn(in, target, os.O_WRONLY, 0)
	}
	if err != nil {
		return "", fmt.Errorf("the Claude sign-in on this machine has expired and cannot be renewed from here (%v). Start claude once on the machine itself, or add an account in the dashboard", err)
	}
	_ = f.Close()
	refreshed, ok, noAnswer := refreshClaudeOAuthIfNeeded(payload)
	// The call took a while, and the file may have changed.
	now, err := r.ReadFile(hostFile)
	if err == nil && signedInAgain(payload, string(now)) {
		return string(now), nil // the tokens of the old sign-in have no place there
	}
	if !ok {
		return payload, noAnswer
	}
	if err == nil {
		payload = string(now) // claude-code may have added the sign-in of a tool
	}
	whole := withNewTokens(payload, refreshed)
	if err := putBack(in, target, []byte(whole)); err != nil {
		fmt.Fprintf(os.Stderr, "[chepherd-spawn-secrets] %s: the renewed sign-in could not be put back: %v\n", hostFile, err)
	}
	return whole, nil
}

// signedInAgain says whether the file holds another refresh token than the one
// that was sent. A file that cannot be parsed is half written and says nothing.
func signedInAgain(sent, now string) bool {
	token := func(payload string) (string, error) {
		var doc struct {
			ClaudeAiOauth struct {
				RefreshToken string `json:"refreshToken"`
			} `json:"claudeAiOauth"`
		}
		err := json.Unmarshal([]byte(payload), &doc)
		return doc.ClaudeAiOauth.RefreshToken, err
	}
	was, _ := token(sent)
	is, err := token(now)
	return err == nil && is != was
}

// putBack replaces the file in one step, or in place where that is not allowed:
// a file that is mounted by itself, or a folder that is not ours to write.
func putBack(in tree, name string, body []byte) error {
	write := func(name string, flag int) error {
		f, err := openIn(in, name, os.O_WRONLY|os.O_CREATE|flag, 0o600)
		if err != nil {
			return err
		}
		_, err = f.Write(body)
		return errors.Join(err, f.Close())
	}
	tmp := filepath.Join(filepath.Dir(name), fmt.Sprintf(".credentials-%d", time.Now().UnixNano()))
	if write(tmp, os.O_EXCL) == nil && in.Rename(tmp, name) == nil {
		return nil
	}
	_ = in.Remove(tmp)
	return write(name, os.O_TRUNC)
}

// withNewTokens returns the credentials file with the tokens of renewed in it
// and everything else as it was; the same file holds the sign-ins of tools.
func withNewTokens(file, renewed string) string {
	read := func(s string) (doc, oauth map[string]any) {
		dec := json.NewDecoder(strings.NewReader(s))
		dec.UseNumber()
		if dec.Decode(&doc) != nil {
			return nil, nil
		}
		oauth, _ = doc["claudeAiOauth"].(map[string]any)
		return doc, oauth
	}
	doc, old := read(file)
	_, pair := read(renewed)
	if old == nil || pair == nil {
		return renewed
	}
	for _, key := range []string{"accessToken", "refreshToken", "expiresAt"} {
		old[key] = pair[key]
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return renewed
	}
	return string(b)
}
