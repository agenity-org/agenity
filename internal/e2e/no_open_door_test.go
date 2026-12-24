// The daemon is never open by accident. These tests start the real program: a
// start whose sign-in cannot be set up ends before a port is open, and only the
// mode "none" serves without a check.
package e2e

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/vault"
)

// buildDaemon compiles the program this repository ships.
func buildDaemon(t *testing.T) string {
	t.Helper()
	bin, err := build(t)
	if err != nil {
		t.Fatal(err)
	}
	return bin
}

func build(t *testing.T, args ...string) (bin string, err error) {
	t.Helper()
	if testing.Short() {
		t.Skip("starts the real program")
	}
	bin = filepath.Join(t.TempDir(), "agenity")
	cmd := exec.Command("go", append(append([]string{"build", "-o", bin}, args...), ".")...)
	cmd.Dir = repository(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build: %w\n%s", err, out)
	}
	return bin, nil
}

func repository(t *testing.T) string {
	t.Helper()
	gomod, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		t.Fatalf("go env GOMOD: %v", err)
	}
	return filepath.Dir(strings.TrimSpace(string(gomod)))
}

type startedDaemon struct {
	t         *testing.T
	cmd       *exec.Cmd
	http, mcp string
	log       string
	ended     chan struct{}
}

// startDaemon runs the program on stateDir as a service does.
func startDaemon(t *testing.T, bin, stateDir string, env []string, args ...string) *startedDaemon {
	t.Helper()
	d := newDaemon(t, bin, stateDir, env, append([]string{"--headless"}, args...)...)
	d.start()
	return d
}

func (d *startedDaemon) start() {
	d.t.Helper()
	out, err := os.Create(d.log)
	if err != nil {
		d.t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	d.cmd.Stdout, d.cmd.Stderr = out, out
	if err := d.cmd.Start(); err != nil {
		d.t.Fatalf("start: %v", err)
	}
	d.started()
}

// newDaemon is the program on stateDir before its start. env is added to an
// environment that holds none of the program's own settings.
func newDaemon(t *testing.T, bin, stateDir string, env []string, args ...string) *startedDaemon {
	t.Helper()
	d := &startedDaemon{
		t:     t,
		http:  fmt.Sprintf("127.0.0.1:%d", freeTCPPort(t)),
		mcp:   fmt.Sprintf("127.0.0.1:%d", freeTCPPort(t)),
		log:   filepath.Join(t.TempDir(), "log"),
		ended: make(chan struct{}),
	}
	d.cmd = exec.Command(bin, append([]string{"run", "--state-dir", stateDir,
		"--listen", d.http, "--mcp-listen", d.mcp}, args...)...)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "CHEPHERD_") && !strings.HasPrefix(kv, "AGENITY_") {
			d.cmd.Env = append(d.cmd.Env, kv)
		}
	}
	d.cmd.Env = append(d.cmd.Env, "HOME="+t.TempDir(), "CHEPHERD_FORCE_BAREEXEC=1")
	d.cmd.Env = append(d.cmd.Env, env...)
	return d
}

// started waits for its end from now on.
func (d *startedDaemon) started() {
	go func() { _ = d.cmd.Wait(); close(d.ended) }()
	d.t.Cleanup(d.stop)
}

func (d *startedDaemon) stop() {
	_ = d.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-d.ended:
	case <-time.After(5 * time.Second):
		_ = d.cmd.Process.Kill()
		<-d.ended
	}
}

func (d *startedDaemon) output() string {
	b, err := os.ReadFile(d.log)
	if err != nil {
		d.t.Fatal(err)
	}
	return string(b)
}

// serves waits until addr answers on path.
func (d *startedDaemon) serves(addr, path string) {
	d.t.Helper()
	if err := waitForHTTPOK(addr, path, 15*time.Second); err != nil {
		d.t.Fatalf("%v\n%s", err, d.output())
	}
}

// api and tools ask the API and the tool server with a token ("" = without one).
func (d *startedDaemon) api(token string) int {
	return d.ask(http.MethodGet, "http://"+d.http+"/api/v1/sessions", "", token)
}

func (d *startedDaemon) tools(token string) int {
	return d.ask(http.MethodPost, "http://"+d.mcp+"/mcp/rpc", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, token)
}

// saysAuth looks at the word by which the dashboard knows whether to ask for a token.
func (d *startedDaemon) saysAuth(want string) {
	d.t.Helper()
	resp, err := http.Get("http://" + d.http + "/healthz")
	if err != nil {
		d.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var health struct{ Profile struct{ Auth string } }
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil || health.Profile.Auth != want {
		d.t.Errorf("/healthz says %q in profile.auth (%v), want %q", health.Profile.Auth, err, want)
	}
}

func (d *startedDaemon) ask(method, url, body, token string) int {
	d.t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		d.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		d.t.Fatalf("%v\n%s", err, d.output())
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func TestAStartWithoutAWorkingSignInEndsBeforeAnythingListens(t *testing.T) {
	bin := buildDaemon(t)
	for name, c := range map[string]struct {
		env   []string
		state func(t *testing.T, dir string)
		says  []string
	}{
		"oidc": {
			env:  []string{"CHEPHERD_AUTH_MODE=oidc", "CHEPHERD_OIDC_ISSUER=https://issuer.example"},
			says: []string{"oidc", "sign-in gate", "CHEPHERD_AUTH_MODE=none"},
		},
		"oidc without an issuer": {
			env:  []string{"CHEPHERD_AUTH_MODE=oidc"},
			says: []string{"oidc", "sign-in gate", "CHEPHERD_AUTH_MODE=none"},
		},
		"the preset enterprise": {
			env:  []string{"CHEPHERD_PROFILE=enterprise"},
			says: []string{"enterprise", "sign-in gate", "CHEPHERD_AUTH_MODE=none"},
		},
		"an unknown word": {
			env:  []string{"AGENITY_AUTH_MODE=off"},
			says: []string{`unknown mode "off"`, "local", "none"},
		},
		"the signing secret cannot be read": {
			state: func(t *testing.T, dir string) { mkdir(t, filepath.Join(dir, "auth.secret")) },
			says:  []string{"auth.secret"},
		},
		"the token cannot be read": {
			state: func(t *testing.T, dir string) { mkdir(t, filepath.Join(dir, "auth.printed")) },
			says:  []string{"auth.printed"},
		},
		"the token cannot be saved": {
			state: func(t *testing.T, dir string) {
				if err := os.Symlink(filepath.Join(dir, "no-such-folder", "token"), filepath.Join(dir, "auth.printed")); err != nil {
					t.Fatal(err)
				}
			},
			says: []string{"auth.printed"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if c.state != nil {
				c.state(t, dir)
			}
			d := startDaemon(t, bin, dir, c.env)
			for limit := time.Now().Add(30 * time.Second); ; {
				for _, addr := range []string{d.http, d.mcp} {
					if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
						_ = conn.Close()
						t.Fatalf("%s is open\n%s", addr, d.output())
					}
				}
				select {
				case <-d.ended:
				case <-time.After(5 * time.Millisecond):
					if time.Now().After(limit) {
						t.Fatalf("still running\n%s", d.output())
					}
					continue
				}
				break
			}
			if code := d.cmd.ProcessState.ExitCode(); code <= 0 {
				t.Errorf("exit code %d, want an error", code)
			}
			out := d.output()
			if strings.Contains(out, "listening on") {
				t.Errorf("something listened before the end:\n%s", out)
			}
			for _, want := range c.says {
				if !strings.Contains(out, want) {
					t.Errorf("the message does not say %q:\n%s", want, out)
				}
			}
		})
	}
}

func mkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
}

// A platform with its own sign-in in front sets this mode on purpose.
func TestTheModeNoneServesWithoutATokenAndSaysSo(t *testing.T) {
	bin := buildDaemon(t)
	for name, env := range map[string][]string{
		"alone":                      {"CHEPHERD_AUTH_MODE=none"},
		"over the preset enterprise": {"CHEPHERD_AUTH_MODE=none", "CHEPHERD_PROFILE=enterprise"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			d := startDaemon(t, bin, dir, env)
			d.serves(d.http, "/healthz")
			d.saysAuth("none")
			if got := d.api(""); got != http.StatusOK {
				t.Errorf("the API answers %d without a token, want 200", got)
			}
			if got := d.tools(""); got != http.StatusOK {
				t.Errorf("the tool server answers %d without a token, want 200", got)
			}
			d.shows("Press Ctrl-C to stop")
			if out := d.output(); !strings.Contains(out, "warning: CHEPHERD_AUTH_MODE=none") || strings.Contains(out, "Sign-in token") {
				t.Errorf("the start does not say that nothing is checked, or names a token:\n%s", out)
			}
			if _, err := os.Stat(filepath.Join(dir, "auth.printed")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("a token was issued that nothing checks (%v)", err)
			}
			// "Nobody" is not a browser with another website open.
			r, err := http.NewRequest(http.MethodPost, "http://"+d.http+"/api/v1/sessions", nil)
			if err != nil {
				t.Fatal(err)
			}
			r.Header.Set("Origin", "https://foreign.example")
			resp, err := http.DefaultClient.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Errorf("the API answers %d for another website, want 403", resp.StatusCode)
			}
			d.shows(`refused: a browser asked for a page at "https://foreign.example"`)
		})
	}
}

// The start tells the person how to replace the token. This does what it says.
func TestTheTokenIsReplacedByDeletingItsFileAndRestarting(t *testing.T) {
	bin, dir := buildDaemon(t), t.TempDir()
	file := filepath.Join(dir, "auth.printed")
	read := func() string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(b))
	}
	check := func(d *startedDaemon, token string, want int) {
		t.Helper()
		if got := d.api(token); got != want {
			t.Errorf("the API answers %d, want %d", got, want)
		}
		if got := d.tools(token); got != want {
			t.Errorf("the tool server answers %d, want %d", got, want)
		}
	}

	d := startDaemon(t, bin, dir, nil)
	d.serves(d.http, "/healthz")
	first := read()
	d.saysAuth("local")
	check(d, "", http.StatusUnauthorized)
	check(d, first, http.StatusOK)
	out := d.output()
	if !strings.Contains(out, first) || !strings.Contains(out, "does not expire") || !strings.Contains(out, "delete "+file) {
		t.Errorf("the first start does not print the token and how to replace it:\n%s", out)
	}
	if strings.Contains(out, "operator, 30d") { // "30d" alone also stands in some instance ids
		t.Errorf("the start names an expiry that nothing checks:\n%s", out)
	}
	d.stop()

	d = startDaemon(t, bin, dir, nil)
	d.serves(d.http, "/healthz")
	if read() != first {
		t.Error("a plain restart replaced the token")
	}
	check(d, first, http.StatusOK)
	d.stop()

	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond) // a token is dated to the second
	d = startDaemon(t, bin, dir, nil)
	d.serves(d.http, "/healthz")
	second := read()
	if second == first {
		t.Fatal("the token is the same as before")
	}
	check(d, first, http.StatusUnauthorized)
	check(d, second, http.StatusOK)
	d.stop()

	// A file with only a line end holds no token. It used to switch the check off.
	if err := os.WriteFile(file, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d = startDaemon(t, bin, dir, nil)
	d.serves(d.http, "/healthz")
	check(d, "", http.StatusUnauthorized)
	check(d, read(), http.StatusOK)
}

// Without the dashboard's port the tool server is still there.
func TestTheToolServerAsksForTheTokenWithoutTheDashboard(t *testing.T) {
	bin, dir := buildDaemon(t), t.TempDir()
	d := startDaemon(t, bin, dir, nil, "--listen", "")
	d.serves(d.mcp, "/mcp/healthz")
	if got := d.tools(""); got != http.StatusUnauthorized {
		t.Fatalf("the tool server answers %d without a token, want 401", got)
	}
	token, err := os.ReadFile(filepath.Join(dir, "auth.printed"))
	if err != nil {
		t.Fatal(err)
	}
	if got := d.tools(string(token)); got != http.StatusOK {
		t.Errorf("the tool server answers %d with the token, want 200", got)
	}
}

// The tool server is the first to listen, long before the start is over. A hub
// that is slow to answer holds the start right there.
func TestTheToolServerAsksForTheTokenFromItsFirstMoment(t *testing.T) {
	bin := buildDaemon(t)
	reached, answer := make(chan struct{}, 1), make(chan struct{})
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		select {
		case reached <- struct{}{}:
		default:
		}
		<-answer
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(func() { close(answer); hub.Close() })

	d := startDaemon(t, bin, t.TempDir(), nil, "--hub-url", hub.URL)
	select {
	case <-reached:
	case <-time.After(15 * time.Second):
		t.Fatalf("the start never asked the hub\n%s", d.output())
	}
	d.serves(d.mcp, "/mcp/healthz")
	if got := d.tools(""); got != http.StatusUnauthorized {
		t.Errorf("the tool server answers %d without a token during the start, want 401", got)
	}
}

// Two daemons may be started at once on a new folder. The one that ends at the
// database must not have written the token that the other one does not know.
func TestAStartThatEndsAtTheDatabaseWritesNoToken(t *testing.T) {
	bin, dir := buildDaemon(t), t.TempDir()
	mkdir(t, filepath.Join(dir, "chepherd.db"))
	d := startDaemon(t, bin, dir, nil)
	select {
	case <-d.ended:
	case <-time.After(30 * time.Second):
		t.Fatalf("still running\n%s", d.output())
	}
	if !strings.Contains(d.output(), "chepherd.db") {
		t.Fatalf("it did not end at the database:\n%s", d.output())
	}
	for _, f := range []string{"auth.printed", "auth.secret"} {
		if _, err := os.Lstat(filepath.Join(dir, f)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s was written (%v)", f, err)
		}
	}
}

// Without the token no agent can use its tools.
func TestAgentsGetTheToken(t *testing.T) {
	bin, dir, stub, work := buildDaemon(t), t.TempDir(), t.TempDir(), t.TempDir()
	seen, creds := filepath.Join(stub, "seen"), filepath.Join(stub, "credentials.json")
	claude := "#!/bin/sh\nprintf %s \"$CHEPHERD_TOKEN\" > '" + seen + ".part'\nmv '" + seen + ".part' '" + seen + "'\nsleep 60\n"
	if err := os.WriteFile(filepath.Join(stub, "claude"), []byte(claude), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(creds, []byte(`{"claudeAiOauth":{"accessToken":"placeholder","expiresAt":4102444800000}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	d := startDaemon(t, bin, dir, []string{"PATH=" + stub + ":" + os.Getenv("PATH"), "CHEPHERD_CLAUDE_CREDS_PATH=" + creds})
	d.serves(d.http, "/healthz")
	token, err := os.ReadFile(filepath.Join(dir, "auth.printed"))
	if err != nil {
		t.Fatal(err)
	}
	spawn := fmt.Sprintf(`{"name":"one","agent":"claude-code","cwd":%q}`, work)
	if got := d.ask(http.MethodPost, "http://"+d.http+"/api/v1/sessions", spawn, string(token)); got/100 != 2 {
		t.Fatalf("starting an agent answers %d\n%s", got, d.output())
	}
	var got []byte
	for limit := time.Now().Add(15 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if got, err = os.ReadFile(seen); err == nil {
			break
		}
		if time.Now().After(limit) {
			t.Fatalf("the agent never ran\n%s", d.output())
		}
	}
	if len(got) == 0 {
		t.Fatal("the agent has no token")
	}
	if code := d.tools(string(got)); code != http.StatusOK {
		t.Errorf("the tool server answers %d to the agent's token, want 200", code)
	}
	settings, err := os.ReadFile(filepath.Join(work, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(settings), string(got)) {
		t.Error("the agent's tool settings do not hold the token")
	}
}

// A vault that will not open leaves the daemon running without it, says why,
// and changes neither of its files.
func TestAVaultThatWillNotOpenIsLeftAsItIs(t *testing.T) {
	bin := buildDaemon(t)
	for name, wrong := range map[string]string{
		"a key of the wrong size": "half a key",
		"a key of another vault":  strings.Repeat("x", 32),
	} {
		t.Run(name, func(t *testing.T) { vaultStaysAsItIs(t, bin, wrong) })
	}
}

func vaultStaysAsItIs(t *testing.T, bin, wrong string) {
	dir := t.TempDir()
	v, err := vault.Open(filepath.Join(dir, "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Set("", "custom", "a value", "SOME_VALUE", "kept"); err != nil {
		t.Fatal(err)
	}
	values, key := filepath.Join(dir, "vault.json"), filepath.Join(dir, "vault.key")
	stored, err := os.ReadFile(values)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte(wrong), 0o600); err != nil {
		t.Fatal(err)
	}

	d := startDaemon(t, bin, dir, nil)
	d.serves(d.http, "/healthz")
	token, err := os.ReadFile(filepath.Join(dir, "auth.printed"))
	if err != nil {
		t.Fatal(err)
	}
	add := `{"provider":"custom","label":"another","env_var":"OTHER","value":"x"}`
	if got := d.ask(http.MethodPost, "http://"+d.http+"/api/v1/vault", add, string(token)); got != http.StatusServiceUnavailable {
		t.Errorf("adding a value answers %d, want 503", got)
	}
	if out := d.output(); !strings.Contains(out, "warn: vault:") || !strings.Contains(out, key) {
		t.Errorf("the start does not name the key file:\n%s", out)
	}
	if b, _ := os.ReadFile(key); string(b) != wrong {
		t.Error("the key file was replaced")
	}
	if b, _ := os.ReadFile(values); string(b) != string(stored) {
		t.Error("the stored values were changed")
	}
}
