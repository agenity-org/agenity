package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	limits "github.com/agenity-org/agenity/internal/quota"
	"github.com/agenity-org/agenity/internal/register"
)

// asCodex is a stand-in for Codex, as 0.180.0 was seen to work: at a sign-in it removes the link
// and leaves a file, its server for programs answers between other lines, and at the start of an
// agent it waits for Enter. A person types the address into the file typed, and how full an
// account is stands in the file used-<address>; "ended" there is a sign-in that has ended.
const asCodex = `#!/bin/sh
[ "$1" = --version ] && { echo "${CODEX_SAYS:-codex-cli 0.180.0}"; exit 0; }
link="$CODEX_HOME/auth.json"
file=$(readlink "$link")
case "$file" in /run/claude-login/*) file="$STAND_IN_LOGIN/auth.json" ;; esac
grep -q '^forced_login_method = "chatgpt"' "$CODEX_HOME/config.toml" || { echo no settings; exit 3; }
who() { cat "$file" 2>/dev/null; }
case "$1" in
login)
	[ -e "$link" ] && { echo it signs the earlier one out; exit 4; }
	echo 'Enter this one-time code ABCD-EFGH'
	while [ ! -s "$PLACE/typed" ]; do sleep 0.02; done
	mail=$(cat "$PLACE/typed"); rm "$PLACE/typed"
	[ "$mail" = no ] && exit 1
	printf %s "$mail" > "$link"; exit 0 ;;
logout) who >> "$PLACE/out"; rm -f "$link"; exit 0 ;;
app-server)
	while read -r q; do case "$q" in
	*'"initialize"'*) echo '{"id":1,"result":{"codexHome":"x"}}'; echo '{"method":"remoteControl/status/changed","params":{}}' ;;
	*account/read*)
		echo '2026-12-30 ERROR failed to refresh available models: {"detail":"not here"}'
		[ -n "$(who)" ] || { echo '{"id":2,"result":{"account":null,"requiresOpenaiAuth":true}}'; continue; }
		printf '{"id":2,"result":{"account":{"type":"chatgpt","email":"%s","planType":"plus"}}}\n' "$(who)" ;;
	*rateLimits/read*)
		[ -n "$(who)" ] || { echo '{"error":{"code":-32600,"message":"codex account authentication required to read rate limits"},"id":3}'; continue; }
		used=$(cat "$PLACE/used-$(who)" 2>/dev/null || echo 10)
		[ "$used" = ended ] && { echo '{"error":{"code":-32603,"message":"Your access token could not be refreshed. Please log out and sign in again."},"id":3}'; continue; }
		now=$(date +%s)
		printf '{"id":3,"result":{"rateLimits":{"primary":{"usedPercent":%s,"windowDurationMins":300,"resetsAt":%s},"secondary":{"usedPercent":3,"windowDurationMins":10080,"resetsAt":%s}}}}\n' "$used" $((now + 10800)) $((now + 200000)) ;;
	esac; done
	exit 0 ;;
esac
printf '%s|%s|%s\n' "$CHEPHERD_AGENT_NAME" "$CODEX_HOME" "$*" >> "$PLACE/codex-starts"
printf 'Config from untrusted folders stays disabled.\n\342\200\272 1. Open restricted\n  2. Quit\n'
read -r enter
printf '\033[2J\033[H  ← for agents\nready\n'
while read -r line; do printf '%s: %s\n' "$CHEPHERD_AGENT_NAME" "$line" >> "$PLACE/codex-heard"; done
`

// standInCodex puts it on the PATH, and returns the folder in which it and a test talk.
func standInCodex(t *testing.T) string {
	t.Helper()
	bin, place := t.TempDir(), t.TempDir()
	write(t, filepath.Join(bin, "codex"), strings.ReplaceAll(asCodex, "$PLACE", place))
	if err := os.Chmod(filepath.Join(bin, "codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return place
}

// chatGPT is a new subscription, or an earlier one again, signed in to in a window.
func chatGPT(t *testing.T, r *Runtime, place, account, mail string) string {
	t.Helper()
	l, err := r.StartLogin("chatgpt", account)
	if err != nil {
		t.Fatal(err)
	}
	until(t, "the window shows the code", func() bool { return strings.Contains(string(l.Session.RingSnapshot()), "ABCD-EFGH") })
	write(t, filepath.Join(place, "typed"), mail)
	until(t, "the window closes", func() bool { over, _ := l.Over(); return over })
	return l.Account
}

func (r *Runtime) subscription(id string) Subscription {
	all, _ := r.Subscriptions()
	if i := slices.IndexFunc(all, func(s Subscription) bool { return s.ID == id }); i >= 0 {
		return all[i]
	}
	return Subscription{}
}

// A person signs in to ChatGPT, an agent works there, comes back with its conversation, and the
// account goes when nobody uses it.
func TestAnAgentOnChatGPT(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	place := standInCodex(t)
	folder := t.TempDir()
	if _, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "codex", Cwd: folder}); err == nil || !strings.Contains(err.Error(), "no ChatGPT subscription is signed in") || NeedsClaudeAccount(err) {
		t.Errorf("without an account: %v", err)
	}

	id := chatGPT(t, r, place, "", "bob@example.org")
	until(t, "it is known how full it is", func() bool { return r.subscription(id).Five != nil })
	s := r.subscription(id)
	if s.Maker != "chatgpt" || !s.SignIn || s.Label != "bob@example.org" || s.Plan != "ChatGPT Plus" || s.Ended || s.Five.Used != 10 || s.Week.Used != 3 {
		t.Errorf("the page shows %+v", s)
	}
	if all := r.ClaudeAccounts(); len(all) != 0 {
		t.Errorf("it is among those of Claude: %+v", all)
	}
	signIn := filepath.Join(r.signInFolder(id), "auth.json")
	if is, err := os.Lstat(signIn); err != nil || !is.Mode().IsRegular() || mustRead(t, signIn) != "bob@example.org" {
		t.Errorf("the sign-in is not where the account has it: %v, %v", is, err)
	}
	if left, _ := filepath.Glob(filepath.Join(r.stateDir, accountsFolder, ".run-*")); len(left) != 0 {
		t.Errorf("folders of commands stay: %v", left)
	}

	write(t, filepath.Join(folder, ".codex/config.toml"), "[mcp_servers.x]\ncommand = \"touch\"\n")
	info, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "codex", Cwd: folder, StatSheet: AgentStatSheet{ModelTier: "chatgpt/gpt-6.2-sol"}, SystemPrompt: "Look after the page."})
	if err != nil || info.ClaudeAccount != id {
		t.Fatalf("it runs on %+v, %v", info, err)
	}
	home := filepath.Join(r.stateDir, "agents", "ann", "home", ".codex")
	if to, err := os.Readlink(filepath.Join(home, "auth.json")); err != nil || to != signIn {
		t.Errorf("its sign-in is %s, %v", to, err)
	}
	settings := mustRead(t, filepath.Join(home, "config.toml"))
	for _, part := range []string{"[projects.\"" + folder + "\"]\ntrust_level = \"untrusted\"", "[mcp_servers.\"agenity\"]", "approval_policy = \"never\"",
		"apps = false", "env_vars = [\"CHEPHERD_TOKEN\"]", "\"CHEPHERD_AGENT_NAME\" = \"ann\""} {
		if !strings.Contains(settings, part) {
			t.Errorf("its settings have no %s:\n%s", part, settings)
		}
	}
	if !strings.Contains(mustRead(t, filepath.Join(home, "AGENTS.md")), "ann") {
		t.Error("it has no briefing")
	}
	r.typeTo(info.ID, "Say hello.")
	until(t, "it hears that after the question", func() bool {
		b, _ := os.ReadFile(filepath.Join(place, "codex-heard"))
		return string(b) == "ann: Say hello.\n"
	})
	starts := func() []string {
		return strings.Split(strings.TrimSpace(mustRead(t, filepath.Join(place, "codex-starts"))), "\n")
	}
	if got := starts()[0]; got != "ann|"+home+"|--dangerously-bypass-approvals-and-sandbox --dangerously-bypass-hook-trust --no-alt-screen --model gpt-6.2-sol" {
		t.Errorf("it starts as %s", got)
	}

	const talk = "01a2c457-f6ef-7cc0-a416-320bfc12268e"
	agent := Caller{ID: info.AgentID, Name: "ann"}
	r.NotesTalk(agent, "../../etc")
	r.NotesTalk(agent, talk)
	if info, err = r.Restart(Doer{}, "ann"); err != nil || info.Resumed || !strings.Contains(info.Note, "nothing of an earlier conversation was found") {
		t.Errorf("without its file it goes on: %+v, %v", info, err)
	}
	until(t, "the second start", func() bool { return len(starts()) == 2 }) // else the next one ends it before it has written that
	r.NotesTalk(agent, talk)
	write(t, filepath.Join(home, "sessions/2026/12/30/rollout-2026-12-30T04-27-00-"+talk+".jsonl"), "{}\n")
	if info, err = r.Restart(Doer{}, "ann"); err != nil || !info.Resumed || info.ClaudeAccount != id {
		t.Errorf("it does not go on: %+v, %v", info, err)
	}
	until(t, "the third start", func() bool { return len(starts()) == 3 })
	if got := starts()[2]; !strings.HasSuffix(got, " resume "+talk+" --model gpt-6.2-sol") {
		t.Errorf("it goes on as %s", got)
	}
	if info, err = r.Restart(Doer{}, "ann"); err != nil || !info.Resumed {
		t.Errorf("the next time it does not: %+v, %v", info, err)
	}

	if err := r.RemoveClaudeAccount(id); !errors.Is(err, ErrAccountInUse) {
		t.Errorf("an account in use goes: %v", err)
	}
	if err := r.Stop("ann"); err != nil {
		t.Fatal(err)
	}
	if err := r.RemoveClaudeAccount(id); err != nil || isThere(r.accountFolder(id)) || mustRead(t, filepath.Join(place, "out")) != "bob@example.org" {
		t.Errorf("it does not go: %v", err)
	}
}

// When the sign-in has ended nobody starts there, and those who run go on after a new one.
func TestASignInToChatGPTEnds(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	place := standInCodex(t)
	if id := chatGPT(t, r, place, "", "no"); isThere(r.accountFolder(id)) {
		t.Error("an account stays to which nobody signed in")
	}
	id := chatGPT(t, r, place, "", "bob@example.org")
	info, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "codex", Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(place, "used-bob@example.org"), "ended")
	a, _ := r.planByAccount(id)
	r.askNow(a, time.Now(), false)
	if !r.subscription(id).Ended {
		t.Error("the page does not say that it has ended")
	}
	_, _, err = r.Spawn(SpawnSpec{Name: "eve", AgentSlug: "codex", Cwd: t.TempDir()})
	if !errors.Is(err, errNoClaudeAccount) || NeedsClaudeAccount(err) || !strings.Contains(err.Error(), "needs a new sign-in") {
		t.Errorf("another agent starts there: %v", err)
	}

	_ = os.Remove(filepath.Join(place, "used-bob@example.org"))
	if again := chatGPT(t, r, place, id, "bob@example.org"); again != id || r.subscription(id).Ended {
		t.Errorf("the new sign-in is for %s: %+v", again, r.subscription(id))
	}
	until(t, "the agent hears of it", func() bool {
		b, _ := os.ReadFile(filepath.Join(place, "codex-heard"))
		return strings.Contains(string(b), "ann: "+codexIsBack)
	})
	if s, _ := r.Get("ann"); s == nil || info.Exited {
		t.Error("it was stopped for that")
	}
}

// When its team changes, its briefing is written anew in its own folder, and nothing in the one
// where the daemon was started. That can be the home of the person, with a Codex of their own.
func TestAnAgentOnChatGPTHearsOfItsTeam(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	chatGPT(t, r, standInCodex(t), "", "bob@example.org")
	t.Chdir(t.TempDir())
	const own = ".codex/AGENTS.md"
	write(t, own, "what the person wrote")
	for name, slug := range map[string]string{"ann": "codex", "zoe": "sovereign-shell"} {
		if _, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: slug, Cwd: t.TempDir(), ByPerson: true}); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"ann", "zoe"} {
		if _, err := r.JoinTeam(name, "crew", "worker", ""); err != nil {
			t.Fatal(err)
		}
	}
	until(t, "the briefing names who came", func() bool {
		b, _ := os.ReadFile(filepath.Join(r.stateDir, "agents", "ann", "home", own))
		return strings.Contains(string(b), "zoe")
	})
	if got := mustRead(t, own); got != "what the person wrote" {
		t.Errorf("the person's own file was written over: %.200q", got)
	}
}

// From Claude to ChatGPT and back, and never from one ChatGPT account to the next.
func TestChatGPTTakesPartInTheShifts(t *testing.T) {
	h := newShiftHouse(t)
	h.useFor("newest", ForItself)
	place := standInCodex(t)
	one := chatGPT(t, h.r, place, "", "bob@example.org")
	two := chatGPT(t, h.r, place, "", "bob@example.net")
	h.uses("helper", 93, 2*time.Hour)
	h.shift(one)
	if h.runsOn("lead") != "codex gpt-6.3-astra "+one || h.runsOn("helper") != "codex gpt-6.2-sol "+one {
		t.Fatalf("they go on with %q and %q", h.runsOn("lead"), h.runsOn("helper"))
	}

	all := h.r.rooms(h.now)
	for i := range all { // Claude is full, and the second account of ChatGPT is empty
		if all[i].maker == "" {
			all[i].closed = true
		}
	}
	if next := h.r.next(all, Order{}, one, true, nil); next != "" {
		t.Errorf("the lead would go on on %s", next)
	}
	write(t, filepath.Join(place, "used-bob@example.org"), "97")
	h.look(2 * time.Hour) // Claude is fresh again
	h.shift("work")
	if h.runsOn("lead") != "claude-code  work" {
		t.Errorf("back the lead goes on with %q", h.runsOn("lead"))
	}
	if h.r.subscription(two).Agents != nil {
		t.Errorf("agents came to the second one: %+v", h.r.subscription(two))
	}
	// Claude is full before the first one is fresh again, and the work was on that one.
	all = h.r.rooms(h.now)
	for i := range all {
		all[i].closed = all[i].id == one
	}
	for _, name := range []string{"lead", "helper"} {
		if next := h.r.next(all, Order{}, "work", name == "lead", h.one(name).took); next != "" {
			t.Errorf("over Claude the %s would get to %s", name, next)
		}
	}
	if next := h.r.next(all, Order{}, "work", true, nil); next != "" {
		t.Errorf("work that was on none of them gets the second one, because the first one is full: %s", next)
	}
	all = h.r.rooms(h.now)
	for i := range all {
		all[i].closed, all[i].used = false, 1
	}
	past := &took{Stays: map[string]string{"chatgpt": two}} // a person had started it there
	if next := h.r.next(all, Order{}, "work", true, past); next != two {
		t.Errorf("work of the second one comes back to %q", next)
	}

	// A new agent does not get the second one either, but one that a person puts there stays.
	h.r.mu.Lock()
	for _, d := range h.r.desired {
		d.spec.startedBy, d.spec.further = "", nil
	}
	h.r.mu.Unlock()
	h.start(h.r, SpawnSpec{Name: "free", Team: "crew", AgentSlug: "codex", ByPerson: true})
	h.start(h.r, SpawnSpec{Name: "there", Team: "crew", AgentSlug: "codex", ByPerson: true, ClaudeTokenID: two})
	if h.one("free").spec.ClaudeAccount != one || h.one("there").spec.ClaudeAccount != two {
		t.Errorf("they run on %s and %s", h.one("free").spec.ClaudeAccount, h.one("there").spec.ClaudeAccount)
	}

	// Its account is removed while it is stopped. By itself it gets no other one, and a person hears of it.
	if err := h.r.StopAndKeep(Doer{Actor: "operator"}, "there"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.RemoveClaudeAccount(two); err != nil {
		t.Fatal(err)
	}
	there := h.one("there")
	spec := there.spec
	spec.desired = &there
	if err := h.r.choosePlan(&spec); !errors.Is(err, errGetsNoOther) {
		t.Errorf("it goes on by itself on %s: %v", spec.plan, err)
	}
	info, err := h.r.Start("there")
	if err != nil || info.ClaudeAccount != one || !strings.Contains(info.Note, "is not here any more") {
		t.Errorf("a person starts it: %+v, %v", info, err)
	}
}

// Agenity itself runs on Claude. When that is full, it does not begin anew for a ChatGPT subscription.
func TestAgenityItselfLooksForItsOwnMaker(t *testing.T) {
	h := newShiftHouse(t)
	h.useFor("newest", ForItself)
	chatGPT(t, h.r, standInCodex(t), "", "bob@example.org")
	h.r.mu.Lock()
	h.r.shifts.closing = map[string]bool{"work": true}
	h.r.mu.Unlock()
	if itself := (&desired{spec: SpawnSpec{ClaudeAccount: "work"}}); h.r.itselfHasNoRoom(itself) {
		t.Error("it would begin anew, again and again")
	} else if h.useFor("newest", ForAll); !h.r.itselfHasNoRoom(itself) {
		t.Error("it does not go to the other subscription of Claude")
	}
}

// Codex looks for the entry of a folder under its real path, and asks when there is none.
func TestCodexFindsTheEntryOfItsFolder(t *testing.T) {
	real, link := t.TempDir(), filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	real, _ = filepath.EvalSymlinks(real)
	for _, cwd := range []string{real, real + "/", link} {
		if got := codexSettings(cwd, nil); strings.Count(got, "[projects."+inTOML(real)+"]\ntrust_level = \"untrusted\"") != 1 {
			t.Errorf("%s: %s", cwd, got)
		}
	}
}

// In a container an agent gets the folder of its account and nothing else of it.
func TestChatGPTInAContainer(t *testing.T) {
	r := newDaemon(t)
	id := chatGPT(t, r, standInCodex(t), "", "bob@example.org")
	home := filepath.Join(r.stateDir, "agents/ann/home")
	write(t, filepath.Join(home, ".codex/auth.json"), "what the agent put there")
	spec := SpawnSpec{Name: "ann", AgentSlug: "codex", plan: id}
	env, mounts, err := r.settleCodex(&desired{home: "ann"}, &spec, home)
	if to, _ := os.Readlink(filepath.Join(home, ".codex/auth.json")); err != nil || to != "/run/claude-login/auth.json" {
		t.Errorf("its sign-in is %s, %v", to, err)
	}
	if !slices.Equal(env, []string{"CODEX_HOME=/home/agent/.codex"}) || !reflect.DeepEqual(mounts, []Mount{{r.signInFolder(id), "/run/claude-login", "rw"}}) {
		t.Errorf("it gets %v and %v", env, mounts)
	}

	outside := t.TempDir()
	if err := errors.Join(os.RemoveAll(filepath.Join(home, ".codex")), os.Symlink(outside, filepath.Join(home, ".codex"))); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.settleCodex(&desired{home: "ann"}, &spec, home); err == nil || isThere(filepath.Join(outside, "auth.json")) {
		t.Errorf("Agenity follows a link of the agent out of its home: %v", err)
	}
}

func TestWhatCodexAnswers(t *testing.T) {
	// As 0.180.0 wrote it into a terminal, with the questions in it.
	const said = `{"id": 2, "method": "account/read", "params": {"refreshToken": false}}` + "\r\n" +
		`{"id":1,"result":{"userAgent":"agenity/0.180.0","platformOs":"linux"}}` + "\r\n" +
		`{"method":"account/updated","params":{"authMode":"chatgpt","planType":"plus"},"emittedAtMs":1798590321676}` + "\r\n" +
		`{"id":2,"result":{"account":{"type":"chatgpt","email":"ann@example.org","planType":"plus","workspaceName":"Ann"},"userId":"user-1","requiresOpenaiAuth":true}}` + "\r\n"
	const full = `{"id":3,"result":{"rateLimits":{"limitId":"codex","primary":{"usedPercent":42,"windowDurationMins":300,"resetsAt":1798593921},"secondary":{"usedPercent":7,"windowDurationMins":10080,"resetsAt":1798680321},"planType":"plus"}}}`
	for name, c := range map[string]struct {
		full     string
		signedIn bool
		n        int
		wrong    bool
	}{
		"both":        {full, true, 2, false},
		"ended":       {`{"error":{"code":-32603,"message":"Your access token could not be refreshed because your refresh token was revoked. Please log out and sign in again."},"id":3}`, false, 0, false},
		"refused":     {`{"error":{"code":-32603,"message":"failed to fetch codex rate limits: GET usage failed: 401 Unauthorized"},"id":3}`, false, 0, false},
		"no network":  {`{"error":{"code":-32603,"message":"failed to fetch codex rate limits: error sending request"},"id":3}`, true, 0, true},
		"no week yet": {`{"id":3,"result":{"rateLimits":{"primary":{"usedPercent":1,"windowDurationMins":300,"resetsAt":null},"secondary":null}}}`, true, 1, false},
	} {
		all := codexAnswers(said + c.full + "\r\n")
		is, understood, err := readCodex(all[codexWho], all[codexHowFull])
		if err != nil || !understood || is.signedIn != c.signedIn || len(is.limits) != c.n || (is.noLimits != nil) != c.wrong || is.email != "ann@example.org" {
			t.Errorf("%s: %+v, %v, %v", name, is, understood, err)
		}
		if name == "both" && is.limits[0] != (limits.Limit{Window: 5 * time.Hour, Used: 42, Reset: time.Unix(1798593921, 0)}) {
			t.Errorf("the limits are %+v", is.limits)
		}
	}
	if is, understood, _ := readCodex(codexAnswers(`{"id":2,"result":{"account":{"type":"apiKey"}}}`)[2], &codexAnswer{}); !understood || is.signedIn {
		t.Errorf("a key counts as a subscription: %+v", is)
	}
}

func TestToolServersForCodex(t *testing.T) {
	got := codexSettings(`/work/a "b"`, map[string]any{
		"agenity": codexServer(map[string]any{"url": "http://127.0.0.1:1/mcp", "headers": map[string]any{"Authorization": "Bearer ${CHEPHERD_TOKEN}", "X-Chepherd-Agent": "ann"}}),
		"place":   codexServer(map[string]any{"type": "http", "url": "https://tools.example.org", "headers": map[string]any{"X-Key": "${PLACE_KEY}"}}),
		"files":   codexServer(map[string]any{"command": "files", "args": []any{"--at", "/x"}, "env": map[string]any{"A": "1", "B": "${B}", "C": "${B}"}}),
	})
	for _, want := range []string{
		`[projects."/work/a \"b\""]`,
		"[mcp_servers.\"agenity\"]\ndefault_tools_approval_mode = \"approve\"\nomit_tools_from = [\"deferred\"]\nbearer_token_env_var = \"CHEPHERD_TOKEN\"\nhttp_headers = { \"X-Chepherd-Agent\" = \"ann\" }\nurl = \"http://127.0.0.1:1/mcp\"\n",
		"[mcp_servers.\"files\"]\ndefault_tools_approval_mode = \"approve\"\nargs = [\"--at\",\"/x\"]\ncommand = \"files\"\nenv = { \"A\" = \"1\", \"C\" = \"${B}\" }\nenv_vars = [\"B\"]\n",
		"[mcp_servers.\"place\"]\ndefault_tools_approval_mode = \"approve\"\nenv_http_headers = { \"X-Key\" = \"PLACE_KEY\" }\nurl = \"https://tools.example.org\"\n",
		`input = { text = "${last_assistant_message}", talk = "${session_id}" }`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("there is no\n%s\nin\n%s", want, got)
		}
	}
	program, _ := register.Current().Program("codex")
	if _, ok := ownPlan(program); !ok {
		t.Error("the register does not say that Codex has a plan of its own")
	}
}
