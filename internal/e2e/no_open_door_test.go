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
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/safety/standin"
	"github.com/agenity-org/agenity/internal/vault"
)

// buildDaemon compiles the program this repository ships.
func buildDaemon(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("starts the real program")
	}
	if bin := os.Getenv("AGENITY_TEST_PROGRAM"); bin != "" { // the one with the dashboard, for a browser
		return bin
	}
	root := repository(t)
	built.once.Do(func() {
		built.bin = filepath.Join(built.dir, "agenity")
		cmd := exec.Command("go", "build", "-o", built.bin, ".")
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			built.err = fmt.Errorf("go build: %w\n%s", err, out)
		}
	})
	if built.err != nil {
		t.Fatal(built.err)
	}
	return built.bin
}

// built is the program as it is, once for all tests: each of them only starts it.
var built struct {
	once     sync.Once
	dir, bin string
	err      error
}

func TestMain(m *testing.M) {
	standin.Main()
	os.Exit(withProgram(m))
}

func withProgram(m *testing.M) int {
	os.Setenv("CHEPHERD_AGENTS_BESIDE", "1") // the agents of these tests have no container
	dir, err := os.MkdirTemp("", "agenity-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	built.dir = dir
	return m.Run()
}

// build makes the program anew, with what a test puts into it.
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
	d.cmd.Env = append(d.cmd.Env, "HOME="+t.TempDir(), "CHEPHERD_FORCE_BAREEXEC=1", "AGENITY_AGENTS_BESIDE=1", "AGENITY_SAFE_PROGRAMS="+t.TempDir(), "AGENITY_SAFE_DATA=http://127.0.0.1:1") // no test fetches 300 MB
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
			env:  []string{"CHEPHERD_AUTH_MODE=oidc", "CHEPHERD_OIDC_ISSUER=https://issuer.example"}, // for whom was not said
			says: []string{"oidc", "AGENITY_OIDC_AUDIENCE"},
		},
		"oidc without an issuer": {
			env:  []string{"CHEPHERD_AUTH_MODE=oidc", "CHEPHERD_OIDC_AUDIENCE=gate"},
			says: []string{"oidc", "AGENITY_OIDC_ISSUER"},
		},
		"the issuer over plain http": {
			env:  []string{"CHEPHERD_AUTH_MODE=oidc", "CHEPHERD_OIDC_ISSUER=http://issuer.example", "CHEPHERD_OIDC_AUDIENCE=gate"},
			says: []string{"AGENITY_OIDC_ISSUER", "https://"},
		},
		"the preset enterprise": {
			env:  []string{"CHEPHERD_PROFILE=enterprise"},
			says: []string{"enterprise", "AGENITY_OIDC_ISSUER", "AGENITY_OIDC_AUDIENCE"},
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
			state: func(t *testing.T, dir string) { mkdir(t, filepath.Join(dir, "auth.printed.new")) },
			says:  []string{"auth.printed"},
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
			if got := d.tools(""); got != http.StatusUnauthorized {
				t.Errorf("the tool server answers %d to nobody's call, want 401", got)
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

// The tool server is the first to listen, long before the start is over. So it is asked again
// and again from before it is there until the dashboard answers.
func TestTheToolServerAsksForTheTokenFromItsFirstMoment(t *testing.T) {
	d := startDaemon(t, buildDaemon(t), t.TempDir(), nil)
	early, limit := 0, time.Now().Add(30*time.Second)
	for {
		c, err := net.Dial("tcp", d.http)
		if err == nil {
			_ = c.Close()
			break
		}
		if time.Now().After(limit) {
			t.Fatalf("it does not start\n%s", d.output())
		}
		if c, err = net.Dial("tcp", d.mcp); err != nil {
			continue
		}
		_ = c.Close()
		early++
		if got := d.tools(""); got != http.StatusUnauthorized {
			t.Fatalf("the tool server answers %d without a token during the start, want 401", got)
		}
	}
	if early == 0 {
		t.Error("it was never asked during the start")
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

// The person's token opens everything, so no agent has it: neither the one that a
// version before gave to every agent, nor today's. What an agent has instead opens
// the tool server only, and for one start.
func TestAnAgentHasItsOwnCredentialAndNotThePersonsToken(t *testing.T) {
	bin := buildDaemon(t)
	for what, env := range map[string][]string{"local": nil, "none": {"CHEPHERD_AUTH_MODE=none"}} {
		t.Run(what, func(t *testing.T) {
			const old = "the-token-that-a-version-before-gave-to-every-agent"
			dir, stub, work, home := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
			seen, printed := filepath.Join(stub, "seen"), filepath.Join(dir, "auth.printed")
			before := filepath.Join(dir, "sessions/another/.mcp.json")
			if err := errors.Join(os.MkdirAll(filepath.Dir(before), 0o700), os.Mkdir(filepath.Join(home, ".claude"), 0o700)); err != nil {
				t.Fatal(err)
			}
			for file, body := range map[string]string{
				filepath.Join(stub, "claude"):                    saysWhoIsSignedIn + "[ \"$CHEPHERD_AGENT_NAME\" = one ] || exec sleep 60 # Agenity itself starts beside it\n{ printf '%s\\n' \"$CHEPHERD_TOKEN\" \"$@\"; env; } > '" + seen + ".part'\nmv '" + seen + ".part' '" + seen + "'\nsleep 60\n",
				filepath.Join(home, ".claude/.credentials.json"): "made-up",
				printed:                           old,
				filepath.Join(dir, "auth.secret"): strings.Repeat("x", 32),
				before:                            `{"mcpServers":{"agenity":{"headers":{"Authorization":"Bearer ` + old + `"}}}}`,
			} {
				if err := os.WriteFile(file, []byte(body), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			var persons string
			var d *startedDaemon
			start := func() {
				t.Helper()
				d = startDaemon(t, bin, dir, append([]string{"HOME=" + home, "PATH=" + stub + ":" + os.Getenv("PATH"), "AGENITY_TOKEN=" + old}, env...))
				d.serves(d.http, "/healthz")
				b, err := os.ReadFile(printed)
				if err != nil {
					t.Fatal(err)
				}
				persons = string(b)
			}
			// agent waits for the start of the agent and checks what it has.
			agent := func() (credential string) {
				t.Helper()
				var got []byte
				for limit := time.Now().Add(30 * time.Second); got == nil; time.Sleep(50 * time.Millisecond) {
					got, _ = os.ReadFile(seen)
					if time.Now().After(limit) {
						t.Fatalf("the agent never ran\n%s", d.output())
					}
				}
				_ = os.Remove(seen)
				credential, _, _ = strings.Cut(string(got), "\n")
				if len(credential) < 40 {
					t.Fatalf("the agent has no credential: %q", credential)
				}
				if strings.Contains(string(got), persons) || strings.Contains(string(got), old) {
					t.Errorf("the agent has a token of the person:\n%s", got)
				}
				if n := strings.Count(string(got), credential); n != 2 { // the first line, and the variable
					t.Errorf("the agent has its credential in %d places: on its command line?\n%s", n, got)
				}
				if code := d.tools(credential); code != http.StatusOK {
					t.Errorf("the tool server answers %d to the agent, want 200", code)
				}
				if what == "local" {
					for _, c := range []struct{ method, path, body string }{
						{http.MethodGet, "/api/v1/sessions", ""},
						{http.MethodPost, "/api/v1/sessions", `{"name":"two","agent":"claude-code"}`},
						{http.MethodGet, "/api/v1/vault", ""},
						{http.MethodPost, "/api/v1/runners/register", "{}"},
					} {
						if code := d.ask(c.method, "http://"+d.http+c.path, c.body, credential); code != http.StatusUnauthorized {
							t.Errorf("%s %s answers %d to the agent, want 401", c.method, c.path, code)
						}
					}
				}
				settings, err := os.ReadFile(filepath.Join(work, ".mcp.json"))
				if err != nil || !strings.Contains(string(settings), `"${CHEPHERD_TOKEN}"`) {
					t.Errorf("its settings do not point to its credential (%v): %s", err, settings)
				}
				for _, root := range []string{dir, work, home} {
					err := filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
						if err != nil || !e.Type().IsRegular() || path == printed || path == before {
							return err
						}
						b, err := os.ReadFile(path)
						for _, secret := range []string{credential, persons, old} {
							if strings.Contains(string(b), secret) {
								t.Errorf("%s holds a secret", path)
							}
						}
						return err
					})
					if err != nil {
						t.Error(err)
					}
				}
				if out := d.output(); strings.Contains(out, credential) || strings.Contains(out, persons) {
					t.Errorf("a secret is in the log:\n%s", out)
				}
				return credential
			}
			refused := func(what, token string) {
				t.Helper()
				if got := d.tools(token); got != http.StatusUnauthorized {
					t.Errorf("the tool server answers %d to %s, want 401", got, what)
				}
				if got := d.api(token); env == nil && got != http.StatusUnauthorized {
					t.Errorf("the API answers %d to %s, want 401", got, what)
				}
			}

			start()
			renewed := persons
			if what == "local" {
				if persons == old || d.api(persons) != http.StatusOK || d.tools(persons) != http.StatusOK {
					t.Errorf("the token is not a new one that works: %q", persons)
				}
				if out := d.output(); !strings.Contains(out, "sign-in token is a new one") || !strings.Contains(out, printed) {
					t.Errorf("the start does not say that the token is a new one, and where it is:\n%s", out)
				}
			}
			refused("the old token", old)
			body := fmt.Sprintf(`{"name":"one","agent":"claude-code","cwd":%q}`, work)
			if got := d.ask(http.MethodPost, "http://"+d.http+"/api/v1/sessions", body, persons); got/100 != 2 {
				t.Fatalf("starting an agent answers %d\n%s", got, d.output())
			}
			first := agent()
			d.stop()

			start()
			if persons != renewed {
				t.Error("the second start replaced the token once more")
			}
			if second := agent(); second == first {
				t.Error("the agent that came back has the credential of the start before")
			}
			refused("the agent of the start before", first)
		})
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
