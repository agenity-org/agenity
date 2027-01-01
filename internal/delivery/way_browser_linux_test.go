package delivery_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/places/podmantest"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

// An agent of it is a program on this computer, as the real docker would start it in a container. It writes down the credential that the
// agent has and where it works, and an agent needs no port of its own for the tools.
const dockerOfTheWay = `#!/bin/bash
case "$1" in
run) shift;;
exec) shift; [ "$1" != -i ] || shift; cd "$(cat "TOOLS/at-$1")" || exit 1; shift; exec "$@";;
info) uname -r; exit 0;;
inspect) printf 'running\t\n'; exit 0;;
*) exit 0;;
esac
while [[ "$1" == -* ]]; do
  case "$1" in
  --name) name=$2; shift 2;;
  --workdir) at=$2; shift 2;;
  -v|-e|--network|--user|--security-opt|--entrypoint) shift 2;;
  *) shift;;
  esac
done
shift
printf '%s' "$at" > "TOOLS/at-$name"
printf '%s' "$CHEPHERD_TOKEN" > "TOOLS/own-${name##*-}"
all=("$@")
for i in "${!all[@]}"; do
  [ "${all[i]}" != with-tools-port ] || { all=("${all[@]:0:i-1}" "${all[@]:i+4}"); break; }
done
exec "${all[@]}"
`

// There is no image for agents, so they are in docker, and one for boxes.
const podmanOfTheWay = `#!/bin/sh
[ "$1 $2" != "image exists" ] || exit 1
export AGENITY_PODMAN_STANDIN='ENGINE'
exec 'PROGRAM' ` + podmantest.Command + ` "$@"
`

// The check waits until the browser has seen that it runs.
var ofTheWay = map[string]string{
	delivery.CommandsFile: "[tasks.setup]\nrun = \"sh tasks/setup\"\n[tasks.check]\nrun = \"sh tasks/check\"\n",
	"tasks/setup":         "true\n",
	"tasks/check":         "until [ -e 'TOOLS/check' ]; do sleep 0.1; done\ngrep -q '^say Hello$' main.go || { echo 'main.go:1:1: it does not say Hello'; exit 1; }\n",
	"main.go":             "say Hello\n",
}

// For web/tests/way-program.spec.ts: what a ticket meets on its way outside of Agenity. That is a Git server that Git clones from and pushes to,
// the boxes of the checks, and the programs that look for what is not safe. The folder in AGENITY_TEST_WAY_AT gets a docker and a podman for the
// PATH, and "ready" when all stands there. It is over when nobody holds its input any more.
func TestTheWayForABrowser(t *testing.T) {
	tools := os.Getenv("AGENITY_TEST_WAY_AT")
	if tools == "" {
		t.Skip("a browser is needed: web/tests/way-program.spec.ts")
	}
	does := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	mise := filepath.Join(tools, "mise-of-the-box")
	does(os.WriteFile(mise, []byte("#!/bin/sh\ncase $1 in install) ;; run) exec sh \"tasks/$2\" ;; exec) shift 2; exec \"$@\" ;; esac\n"), 0o755))
	engine := podmantest.New(t, "CHEPHERD_MISE="+mise)
	in := strings.NewReplacer("TOOLS", tools, "ENGINE", engine.Dir, "PROGRAM", engine.Call()[0]).Replace
	does(os.WriteFile(filepath.Join(tools, "docker"), []byte(in(dockerOfTheWay)), 0o755))
	does(os.WriteFile(filepath.Join(tools, "podman"), []byte(in(podmanOfTheWay)), 0o755))
	does(os.Symlink(standin.Programs(t, safety.VersionOf), filepath.Join(tools, "safe")))

	dir := t.TempDir()
	first, bare := filepath.Join(dir, "first"), filepath.Join(dir, "ada", "app.git")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=ada", "GIT_AUTHOR_EMAIL=ada@example.org", "GIT_COMMITTER_NAME=ada", "GIT_COMMITTER_EMAIL=ada@example.org")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main", first)
	for name, text := range ofTheWay {
		does(os.MkdirAll(filepath.Dir(filepath.Join(first, name)), 0o755))
		does(os.WriteFile(filepath.Join(first, name), []byte(in(text)), 0o644))
	}
	git("-C", first, "add", ".")
	git("-C", first, "commit", "-q", "-m", "begin")
	git("clone", "-q", "--bare", first, bare)

	h := boardtest.New(t, "gitea")
	knows := func() { // the Git server, what Git has
		for line := range strings.Lines(git("--git-dir", bare, "for-each-ref", "--format=%(refname:short) %(objectname)", "refs/heads")) {
			branch, commit, _ := strings.Cut(strings.TrimSpace(line), " ")
			h.Pushed("ada", branch, commit)
		}
	}
	knows()
	program, err := exec.LookPath("git")
	does(err)
	merges := regexp.MustCompile(`/pulls/(\d+)/merge$`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rest, ofGit := strings.CutPrefix(r.URL.Path, "/ada/app"); ofGit {
			if _, token, _ := r.BasicAuth(); token != h.Token {
				w.Header().Set("WWW-Authenticate", `Basic realm="ours"`)
				http.Error(w, "who are you?", http.StatusUnauthorized)
				return
			}
			r.URL.Path = "/ada/app.git" + strings.TrimPrefix(rest, ".git")
			(&cgi.Handler{Path: program, Args: []string{"http-backend"}, Root: "/", Env: []string{"GIT_PROJECT_ROOT=" + dir, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=ada"}}).ServeHTTP(w, r)
			if strings.HasSuffix(rest, "/git-receive-pack") {
				knows()
			}
			return
		}
		h.ServeHTTP(w, r)
		if m := merges.FindStringSubmatch(r.URL.Path); m != nil && r.Method == http.MethodPost { // and Git does what the API has said yes to
			number, _ := strconv.Atoi(m[1])
			if p := h.SeePull(number); p.Merged != "" {
				git("--git-dir", bare, "update-ref", "refs/heads/main", p.Merged)
				knows()
			}
		}
	}))
	t.Cleanup(server.Close)
	h.URL = server.URL

	is, err := json.Marshal(map[string]string{"url": h.URL, "token": h.Token})
	does(err)
	does(os.WriteFile(filepath.Join(tools, "ready.new"), is, 0o600))
	does(os.Rename(filepath.Join(tools, "ready.new"), filepath.Join(tools, "ready")))
	_, _ = io.Copy(io.Discard, os.Stdin)
}
