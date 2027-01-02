package board

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gitea "github.com/agenity-org/agenity/connectors/gitea/server"
	"github.com/agenity-org/agenity/internal/gitserver"
	"github.com/agenity-org/agenity/internal/runtime"
)

// podmanWithoutContainers does what podman and the image of Gitea do with the built-in Git server,
// with the program itself: OLD for the image of an earlier Agenity, NEW for any other one. The
// settings are those of the image, and what Agenity gives the container in its environment.
const podmanWithoutContainers = `#!/bin/bash
set -u
cd '%[1]s' && mkdir -p home image || exit 1
echo "$*" >> calls
alive() { [ -e pid ] && kill -0 "$(cat pid)" 2>/dev/null; }
gitea() { env -i PATH="$PATH" USER="${USER:-git}" HOME="$PWD/home" GITEA_WORK_DIR="$DATA/gitea" GITEA_CUSTOM="$DATA/gitea" "$PWD/image/gitea" "$@"; }
DATA=$(cat data 2>/dev/null)
case "$*" in
'image exists '*) ;;
'ps -a '*) [ ! -e pid ] || echo chepherd-gitea ;;
'ps '*) ! alive || echo chepherd-gitea ;;
*'.Config.Labels'*) cat label ;;
*'.RestartCount'*) if alive; then echo 'true 0'; else echo 'false 0'; fi ;;
'inspect '*) echo 127.0.0.79 ;;
'logs '*) tail -n 200 log ;;
'stop '*) kill "$(cat pid)"; for _ in $(seq 600); do alive || exit 0; sleep 0.1; done; exit 1 ;;
'rm '*) ! alive || kill -9 "$(cat pid)"; rm -f pid label ;;
'exec --user git chepherd-gitea gitea --config /data/gitea/conf/app.ini '*) shift 7; gitea --config "$DATA/gitea/conf/app.ini" "$@" ;;
'exec --interactive --user git chepherd-gitea sh -c '*) sh -c "$8" "$9" "$DATA${10#/data}" "${11}" ;;
'run '*)
  : > label
  while [ $# -gt 0 ]; do
    case "$1" in
    -v) case "$2" in *:/data:rw) DATA=${2%%:/data:rw} ;; esac; shift ;;
    -e) export "$2"; shift ;;
    --label) echo "${2#*=}" > label; shift ;;
    esac
    image=$1; shift
  done
  echo "$DATA" > data
  case "$image" in *:1.21) ln -sfn '%[2]s' image/gitea ;; *) ln -sfn '%[3]s' image/gitea ;; esac # the same path, as in the image
  mkdir -p "$DATA/gitea/conf" "$DATA/gitea/log" "$DATA/git"
  ini=$DATA/gitea/conf/app.ini
  [ -e "$ini" ] || sed "s|/data/|$DATA/|" template > "$ini"
  export GITEA__server__HTTP_ADDR=127.0.0.79 # a container has an address of its own
  '%[3]s' config edit-ini --in-place --apply-env --config "$ini" > /dev/null || exit 1
  gitea web > log 2>&1 < /dev/null &
  sleep 0.2
  pgrep -P $! > pid || echo $! > pid ;;
*) echo "podman $*: not known here" >&2; exit 125 ;;
esac
`

// giteaTemplate is /etc/templates/app.ini of the image 1.21, as its start fills it in.
const giteaTemplate = `APP_NAME = Gitea: Git with a cup of tea
RUN_MODE = prod

[repository]
ROOT = /data/git/repositories

[repository.local]
LOCAL_COPY_PATH = /data/gitea/tmp/local-repo

[repository.upload]
TEMP_PATH = /data/gitea/uploads

[server]
APP_DATA_PATH = /data/gitea
DOMAIN           = localhost
SSH_DOMAIN       = localhost
HTTP_PORT        = 3000
ROOT_URL         =
DISABLE_SSH      = false
SSH_PORT         = 22
SSH_LISTEN_PORT  = 22
LFS_START_SERVER = false

[database]
PATH = /data/gitea/gitea.db
DB_TYPE = sqlite3
HOST    = localhost:3306
NAME    = gitea
USER    = root
PASSWD  =
LOG_SQL = false

[indexer]
ISSUE_INDEXER_PATH = /data/gitea/indexers/issues.bleve

[session]
PROVIDER_CONFIG = /data/gitea/sessions

[picture]
AVATAR_UPLOAD_PATH = /data/gitea/avatars
REPOSITORY_AVATAR_UPLOAD_PATH = /data/gitea/repo-avatars

[attachment]
PATH = /data/gitea/attachments

[log]
MODE = console
LEVEL = info
ROOT_PATH = /data/gitea/log

[security]
INSTALL_LOCK = false
SECRET_KEY   =
REVERSE_PROXY_LIMIT = 1
REVERSE_PROXY_TRUSTED_PROXIES = *

[service]
DISABLE_REGISTRATION = false
REQUIRE_SIGNIN_VIEW  = false

[lfs]
PATH = /data/git/lfs
`

func writeFile(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	err := os.MkdirAll(filepath.Dir(path), 0o755)
	if err == nil {
		err = os.WriteFile(path, []byte(text), mode)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// realGitea makes podmanWithoutContainers the podman of this process, where AGENITY_REAL_GITEA_OLD
// and AGENITY_REAL_GITEA_NEW name two programs, a Gitea of 1.21 and one of the version that Agenity
// starts. It returns a way to call it.
func realGitea(t *testing.T) (podman func(args ...string) string) {
	t.Helper()
	old, now := os.Getenv("AGENITY_REAL_GITEA_OLD"), os.Getenv("AGENITY_REAL_GITEA_NEW")
	if old == "" || now == "" {
		t.Skip("AGENITY_REAL_GITEA_OLD and AGENITY_REAL_GITEA_NEW name no programs")
	}
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "podman"), fmt.Sprintf(podmanWithoutContainers, bin, old, now), 0o755)
	writeFile(t, filepath.Join(bin, "template"), giteaTemplate, 0o600)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Cleanup(func() { _ = exec.Command("podman", "rm", "-f", "chepherd-gitea").Run() })
	return func(args ...string) string {
		t.Helper()
		out, err := exec.Command("podman", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("podman %s: %v\n%s", args[0], err, out)
		}
		return string(out)
	}
}

// administrator is the address of the built-in Git server with the login of Agenity there.
func administrator(t *testing.T, state string) *gitea.Login {
	t.Helper()
	info, err := gitea.New(gitserver.In{State: state}).Load()
	if err != nil {
		t.Fatal(err)
	}
	return info
}

// A new installation, and one whose tables are broken: the page says what Gitea says.
func TestTheBuiltInGitBeginsWithARealProgram(t *testing.T) {
	podman, state := realGitea(t), t.TempDir()
	if _, err := runtime.EnsureBuiltInGit(state, "shop"); err != nil { // the project is made with the password that Gitea made up
		t.Fatal(err)
	}
	info := administrator(t, state)
	b, err := Open(state, info.CloneURLBase+"/"+info.AdminUser+"/shop")
	if err != nil {
		t.Fatal(err)
	}
	walk(t, b, info.AdminUser)
	of, err := OpenForAgent(state, info.CloneURLBase+"/"+info.AdminUser+"/shop") // and with the login of the project
	if err != nil {
		t.Fatal(err)
	}
	mine, err := of.Create(t.Context(), "Whose is it?", "")
	if err != nil {
		t.Fatal(err)
	}
	if mine, err = of.Read(t.Context(), mine.Number); err != nil || mine.Author != "agenity-shop" {
		t.Fatalf("a ticket of an agent is one of %q: %v", mine.Author, err)
	}
	walk(t, of, mine.Author)

	// It is read with that login for everybody, and what Agenity writes there goes with one of its own in
	// this project. The login of the administrator does neither: here the server does not take it.
	file := filepath.Join(state, "embedded-gitea", "credentials.json")
	writeFile(t, file, fmt.Sprintf(`{"clone_url_base":%q,"admin_user":%q,"admin_pass":"made-up-and-wrong"}`, info.CloneURLBase, info.AdminUser), 0o600)
	wrong, err := Open(state, info.CloneURLBase+"/"+info.AdminUser+"/shop")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := wrong.Read(t.Context(), mine.Number); err != nil || got.Title != mine.Title {
		t.Errorf("it reads %+v, %v", got, err)
	}
	if ours, err := wrong.Create(t.Context(), "Who writes this?", ""); err != nil {
		t.Error(err)
	} else if ours, err = wrong.Read(t.Context(), ours.Number); err != nil || ours.Author != "agenity-itself-shop" {
		t.Errorf("a ticket of a person is one of %q: %v", ours.Author, err)
	}
	writeFile(t, file, fmt.Sprintf(`{"clone_url_base":%q,"admin_user":%q,"admin_pass":%q}`, info.CloneURLBase, info.AdminUser, info.AdminPass), 0o600)
	if all, _ := filepath.Glob(filepath.Join(state, "embedded-gitea-*")); len(all) != 0 {
		t.Errorf("copies of nothing: %q", all)
	}
	podman("stop", "--time", "60", "chepherd-gitea")
	tables := filepath.Join(state, "embedded-gitea", "data", "gitea", "gitea.db")
	writeFile(t, tables, strings.Repeat("no tables ", 1000), 0o600)
	for _, last := range []string{"-wal", "-shm"} { // what it wrote last lies beside them
		if err := os.Remove(tables + last); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	_, err = runtime.EnsureBuiltInGit(state, "")
	if err == nil || !strings.Contains(err.Error(), "does not start: ") || !strings.Contains(err.Error(), "file is not a database") {
		t.Fatalf("got %v", err)
	}
	t.Log(err)
	_, _, no := b.List(t.Context(), "")
	refused(t, no, http.StatusBadGateway, err.Error()) // the Board says it too
}

// What an earlier Agenity made with the old Gitea is there with the new one, and all goes on.
func TestTheBuiltInGitMovesWithItsWork(t *testing.T) {
	run := realGitea(t)
	t.Setenv("GITHUB_TOKEN", "")
	ctx, state := t.Context(), t.TempDir()
	must := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}

	// What an earlier Agenity did.
	dir := filepath.Join(state, "embedded-gitea")
	const at, user = "http://127.0.0.79:3000", "chepherd-admin"
	version := func() (v struct{ Version string }) {
		if resp, err := http.Get(at + "/api/v1/version"); err == nil {
			defer resp.Body.Close()
			_ = json.NewDecoder(resp.Body).Decode(&v)
		}
		return v
	}
	earlier := func() {
		t.Helper()
		run("run", "-d", "--name", "chepherd-gitea", "--restart", "unless-stopped",
			"-v", filepath.Join(dir, "data")+":/data:rw", "-v", filepath.Join(dir, "config")+":/etc/gitea:rw",
			"-e", "USER_UID=1000", "-e", "USER_GID=1000", "-e", "GITEA__server__DISABLE_SSH=true", "-e", "GITEA__security__INSTALL_LOCK=true",
			"-e", "GITEA__service__DISABLE_REGISTRATION=true", "-e", "GITEA__service__REGISTER_EMAIL_CONFIRM=false", "-e", "GITEA__database__DB_TYPE=sqlite3",
			"docker.io/gitea/gitea:1.21")
		for end := time.Now().Add(time.Minute); version().Version == ""; time.Sleep(200 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("the old one does not start: %s", run("logs", "chepherd-gitea"))
			}
		}
		if v := version().Version; !strings.HasPrefix(v, "1.21.") {
			t.Fatalf("the old one is %s", v)
		}
	}
	earlier()
	_, password, _ := strings.Cut(run("exec", "--user", "git", "chepherd-gitea", "gitea", "--config", "/data/gitea/conf/app.ini", "admin", "user", "create",
		"--username", user, "--random-password", "--random-password-length", "24", "--email", user+"@chepherd.local", "--admin", "--must-change-password=false"),
		"generated random password is '")
	password, _, _ = strings.Cut(password, "'")
	writeFile(t, filepath.Join(dir, "credentials.json"), fmt.Sprintf(`{"clone_url_base":%q,"admin_user":%q,"admin_pass":%q}`, at, user, password), 0o600)
	api := func(secret, method, path string, send any, want int) []byte {
		t.Helper()
		b, _ := json.Marshal(send)
		req, err := http.NewRequest(method, at+"/api/v1"+path, bytes.NewReader(b))
		must("a request", err)
		req.Header.Set("Content-Type", "application/json")
		if name, word, both := strings.Cut(secret, ":"); both {
			req.SetBasicAuth(name, word)
		} else {
			req.Header.Set("Authorization", "token "+secret)
		}
		resp, err := http.DefaultClient.Do(req)
		must(path, err)
		defer resp.Body.Close()
		said, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, said)
		}
		return said
	}
	admin := user + ":" + password
	api(admin, "POST", "/user/repos", map[string]any{"name": "shop", "auto_init": true, "default_branch": "main", "private": false}, 201)
	api(admin, "POST", "/admin/users", map[string]any{"username": "ben", "email": "ben@example.org", "password": password, "must_change_password": false}, 201)
	var token, guest struct{ SHA1 string }
	must("a token", json.Unmarshal(api(admin, "POST", "/users/"+user+"/tokens", map[string]any{"name": "one", "scopes": []string{"write:repository", "write:issue", "read:user"}}, 201), &token))
	must("a token", json.Unmarshal(api("ben:"+password, "POST", "/users/ben/tokens", map[string]any{"name": "one", "scopes": []string{"write:repository", "write:issue", "read:user", "read:organization"}}, 201), &guest))
	api(admin, "PUT", "/repos/"+user+"/shop/collaborators/ben", map[string]any{"permission": "read"}, 204)

	git := func(work, secret string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "credential.helper=!f() { echo username=" + user + "; echo password=$LOGIN; }; f"}, args...)...)
		cmd.Dir = work
		cmd.Env = append(os.Environ(), "LOGIN="+secret, "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(work, secret, branch, name string) string {
		t.Helper()
		git(work, secret, "checkout", "-q", "-B", branch)
		writeFile(t, filepath.Join(work, name), "made\n", 0o600)
		git(work, secret, "add", name)
		git(work, secret, "commit", "-q", "-m", name)
		git(work, secret, "push", "-q", "origin", branch)
		return git(work, secret, "rev-parse", "HEAD")
	}
	work := t.TempDir()
	git(work, password, "clone", "-q", at+"/"+user+"/shop.git", ".")
	commit(work, password, "main", "before.txt")

	board := func() *Board {
		t.Helper()
		b, err := Open(state, at+"/"+user+"/shop")
		must("the board", err)
		return b
	}
	b := board()
	first, err := b.Create(ctx, "The door does not open", "It is stuck.")
	must("create", err)
	must("points", b.Estimate(ctx, first.Number, 5))
	must("move", b.Move(ctx, first.Number, "status/uat"))
	must("comment", alone(b.Comment(ctx, first.Number, "Oil helps.")))
	must("give", b.Change(ctx, first.Number, Change{Assignee: ptr(user)}))
	second, err := b.Create(ctx, "The window is dirty", "")
	must("create", err)
	must("close", b.Change(ctx, second.Number, Change{Closed: ptr(true)}))
	oil := commit(work, password, "with-oil", "oil.txt")
	own, err := b.Fork(ctx)
	must("where the lead works", err)
	open, err := b.Offer(ctx, own, "with-oil", "Oil", "Refs #1")
	must("offer", err)
	before, _, err := b.List(ctx, "all")
	must("list", err)

	// This Agenity starts.
	began := time.Now()
	if _, err := runtime.EnsureBuiltInGit(state, "garden"); err != nil {
		t.Fatalf("%v\n%s", err, run("logs", "chepherd-gitea"))
	}
	info := administrator(t, state)
	t.Logf("%s follows on 1.21 after %s", version().Version, time.Since(began).Round(100*time.Millisecond))
	for _, line := range strings.Split(run("logs", "chepherd-gitea"), "\n") {
		if strings.Contains(line, "[W]") || strings.Contains(line, "[E]") || strings.Contains(line, "[F]") {
			t.Log(line)
		}
	}
	if v := version().Version; strings.HasPrefix(v, "1.") {
		t.Fatalf("it is %s", v)
	}
	if info.CloneURLBase != at || info.AdminPass != password {
		t.Errorf("another address or account: %s", info.CloneURLBase)
	}
	if _, err := os.Stat(filepath.Join(dir+"-1.21", "data", "gitea", "gitea.db")); err != nil {
		t.Errorf("no copy: %v", err)
	}

	b = board()
	after, _, err := b.List(ctx, "all")
	must("list", err)
	for i := range after { // their address and their last change can be written in another way
		after[i].URL, after[i].Updated = before[i].URL, before[i].Updated
	}
	if a, z := fmt.Sprintf("%+v", before), fmt.Sprintf("%+v", after); len(before) != 2 || a != z {
		t.Errorf("the tickets were\n%s\nand are\n%s", a, z)
	}
	if i, err := b.Read(ctx, first.Number); err != nil || i.Points != 5 || i.Column != "uat" || len(i.Assignees) != 1 || i.Comments != 1 {
		t.Errorf("the ticket: %+v %v", i, err)
	}
	if said, err := b.Comments(ctx, first); err != nil || len(said) != 1 || said[0].Text != "Oil helps." {
		t.Errorf("the comment: %+v %v", said, err)
	}
	if p, err := b.Pull(ctx, open.Number); err != nil || !p.Open || p.Commit != oil {
		t.Errorf("the pull request: %+v %v", p, err)
	}
	must("merge what was open", b.Merge(ctx, open.Number, oil))

	git(work, password, "checkout", "-q", "main")
	git(work, password, "pull", "-q", "origin", "main")
	if _, err := os.Stat(filepath.Join(work, "oil.txt")); err != nil {
		t.Error("the merge is not in the project")
	}
	commit(work, token.SHA1, "main", "after.txt") // with a token of before in the place of the password
	fresh := t.TempDir()
	git(fresh, password, "clone", "-q", strings.Replace(at, "://", "://"+user+":"+token.SHA1+"@", 1)+"/"+user+"/shop.git", ".")
	for _, name := range []string{"before.txt", "oil.txt", "after.txt"} {
		if _, err := os.Stat(filepath.Join(fresh, name)); err != nil {
			t.Errorf("a new clone lacks %s", name)
		}
	}
	git(t.TempDir(), password, "clone", "-q", info.CloneURLForRepo("garden"), ".")

	// The whole way of a ticket, and of the work of a guest with a token of before.
	walk(t, b, user)
	ben, err := Open(connected(t, runtime.GitProvider{Kind: "gitea", RepoURL: at, Token: guest.SHA1, CommitName: "Ben"}), at+"/"+user+"/shop")
	must("the board of the guest", err)
	n := 0
	workOfAGuest(t, b, ben, func(_ Fork, branch string) string {
		n++
		send := map[string]any{"branch": branch, "content": "b2ls", "message": fmt.Sprint("Oil ", n)}
		if n == 1 {
			delete(send, "branch")
			send["new_branch"] = branch
		}
		var said struct{ Commit struct{ SHA string } }
		must("push", json.Unmarshal(api(guest.SHA1, "POST", fmt.Sprint("/repos/ben/shop/contents/oil-", n), send, 201), &said))
		time.Sleep(time.Second) // it brings a pull request up to date a moment later
		return said.Commit.SHA
	})

	// Nobody can register.
	resp, err := http.PostForm(at+"/user/sign_up", url.Values{"user_name": {"eve"}, "email": {"eve@example.org"}, "password": {password}, "retype": {password}})
	must("sign up", err)
	resp.Body.Close()
	api(admin, "GET", "/users/eve", nil, 404)

	// It ends and starts again on what it has written, without another copy.
	run("stop", "--time", "60", "chepherd-gitea")
	if _, err := runtime.EnsureBuiltInGit(state, "shop"); err != nil {
		t.Fatal(err)
	}
	if again, _, err := board().List(context.Background(), "all"); err != nil || len(again) < 3 {
		t.Errorf("after a restart: %d tickets, %v", len(again), err)
	}
	if all, _ := filepath.Glob(dir + "-*"); len(all) != 1 {
		t.Errorf("copies: %q", all)
	}

	// And back, as the log says.
	run("stop", "--time", "60", "chepherd-gitea")
	run("rm", "-f", "chepherd-gitea")
	must("move it away", os.Rename(dir, dir+".new"))
	must("put the copy there", os.Rename(dir+"-1.21", dir))
	earlier()
	back, _, err := board().List(context.Background(), "all")
	must("list", err)
	if a, z := fmt.Sprintf("%+v", before), fmt.Sprintf("%+v", back); a != z {
		t.Errorf("the tickets were\n%s\nand with the copy they are\n%s", a, z)
	}
}
