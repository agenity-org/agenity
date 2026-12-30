#!/usr/bin/env bash
# Takes the built-in Git server of an Agenity in containers to its new version, with a real podman:
# Agenity 0.35.2, which starts Gitea 1.21, makes the work, and the Agenity of this folder goes on
# with it. The tests in Go show the same without containers.
#
# Both are started with scripts/start.sh and have its names and folders. Where there is an Agenity
# already, this ends before it changes anything. It needs podman without root, curl and jq, and
# takes about ten minutes.
set -euo pipefail
cd "$(dirname "$0")/.."

earlier=0.35.2
earlier_sum=05df36c9b76117493ab44d83a222a0caa84832d4a988d31571293d755ba16834 # of its file for Linux on amd64
port=18083
state=$HOME/.local/state/chepherd
folder=$state/embedded-gitea
kept=$folder-1.21
named() { sed -n "s/^[[:space:]]*$1 *= \"\(.*\)\".*/\1/p" internal/runtime/embedded_gitea.go; }
version=$(named giteaVersion)
image=docker.io/gitea/gitea:$version@$(named giteaDigest) # as Agenity names it
now=localhost/agenity-move:now
before=localhost/agenity-move:before

step() { printf '\n== %s\n' "$*"; }
fail() {
  printf '\nNOT RIGHT: %s\n' "$*" >&2
  exit 1
}

if [ -e "$state" ] || podman container exists chepherd || podman container exists chepherd-gitea; then
  fail "there is an Agenity on this computer, and this would use its names and its folder"
fi

work=$(mktemp -d)
page=web/dist/app/index.html # scripts/start.sh asks for it, and nobody looks at the page here
[ -e "$page" ] && page=""
agents=localhost/chepherd-agent:latest # no agent begins, but Agenity asks for their image
podman image exists "$agents" && agents=""
end() {
  local code=$?
  if [ "$code" -ne 0 ]; then
    echo "-- the end of Agenity's log"; podman logs --tail 40 chepherd 2>&1 || true
    echo "-- the end of the Git server's log"; podman logs --tail 40 chepherd-gitea 2>&1 || true
    podman ps -a || true
  fi
  scripts/stop.sh > /dev/null 2>&1 || true
  podman unshare rm -rf "$state" || true # not there when this began
  podman rmi -f $agents "$before" "$now" > /dev/null 2>&1 || true
  [ -z "$page" ] || rm -f "$page"
  rm -rf "$work"
  exit "$code"
}
trap end EXIT

# start <image>, as a person does it.
start() {
  CHEPHERD_IMAGE=$1 CHEPHERD_PORT=$port CHEPHERD_NO_HOST_CLAUDE=1 scripts/start.sh
  for _ in $(seq 60); do
    curl -fsS -o /dev/null "http://127.0.0.1:$port/healthz" 2> /dev/null && return
    sleep 1
  done
  fail "Agenity does not answer"
}

# agenity <method> <path> [JSON] asks Agenity. What is secret stands on no command line, here and below.
agenity() {
  curl -sS --max-time 300 -X "$1" -d "${3:-}" "http://127.0.0.1:$port/api/v1/$2" \
    -K <(printf 'header = "Authorization: Bearer %s"\n' "$(cat "$state/auth.printed")")
}

# project <name> has the server started, the project made and cloned, as for its first agent. No
# program for agents has this name, so none begins.
project() {
  agenity POST sessions '{"name":"one","agent":"nobody","provider_id":"embedded","cwd":"/home/chepherd/repos/chepherd-admin/'"$1"'"}'
  echo
}

trouble() { agenity GET setup | jq -r '.git.accounts[] | select(.id == "embedded") | .trouble // ""'; }

login() { jq -r ".$1" "$folder/credentials.json"; }

# api <admin|ada> <method> <path> [JSON] asks the Git server, from the network of the agents.
api() {
  local json=${4:-}
  {
    if [ "$1" = admin ]; then
      printf 'user = "%s:%s"\n' "$(login admin_user)" "$(login admin_pass)"
    else
      printf 'header = "Authorization: token %s"\n' "$token"
    fi
    printf 'request = "%s"\nurl = "%s/api/v1/%s"\n' "$2" "$(login clone_url_base)" "$3"
    [ -z "$json" ] || printf 'header = "Content-Type: application/json"\ndata = "%s"\n' "${json//\"/\\\"}"
  } | podman exec -i chepherd curl -sS --fail --max-time 60 -K -
}

# push <line> has ada push a line from one clone and pull it into another.
push() {
  local from
  from=$(login clone_url_base)
  podman exec -i chepherd bash -se << END
cd "\$(mktemp -d)"
git clone -q "${from/:\/\//://ada:$token@}/chepherd-admin/shop.git" a
git clone -q "${from/:\/\//://ada:$token@}/chepherd-admin/shop.git" b
echo "$1" >> a/work.txt
git -C a add work.txt
git -C a -c user.name=ada -c user.email=ada@example.org commit -q -m "$1"
git -C a push -q
git -C b pull -q
[ "\$(tail -n 1 b/work.txt)" = "$1" ]
END
}

# there <line>...: the user, the token, the issue and the repository with these lines are there.
there() {
  local text line
  [ "$(api ada GET user | jq -r .login)" = ada ] || fail "the user or the token is gone"
  [ "$(api ada GET repos/chepherd-admin/shop/issues/1 | jq -r '.title + " by " + .user.login')" = "Two loaves by ada" ] || fail "the issue is gone"
  text=$(api ada GET repos/chepherd-admin/shop/raw/work.txt)
  for line; do grep -qx "$line" <<< "$text" || fail "\"$line\" is not in the repository"; done
}

runs() { api admin GET version | jq -r .version; }

# moved waits for the server of this version, which begins with Agenity.
moved() {
  for _ in $(seq 300); do
    if [ "$(cat "$folder/version" 2> /dev/null)" = "$version" ] && [ "$(runs 2> /dev/null)" = "$version" ]; then return; fi
    sleep 1
  done
  fail "Gitea $version does not run after five minutes. $(trouble)"
}

# all <folder> lists what is in it: owner and group as the containers see them, rights, sum, name.
all() {
  podman unshare bash -c 'cd "$1" && find . -printf "%U:%G %m %y %p %l\n" | sort -k4 && find . -type f -print0 | sort -z | xargs -0 sha256sum' - "$1"
}
same() { diff "$1" "$2" > "$work/diff" || fail "$3: $(head -20 "$work/diff")"; }
copies() { find "$state" -maxdepth 1 -name 'embedded-gitea-*' | wc -l; }

step "The image of this folder, and the same one with Agenity $earlier in it"
podman --version
podman build -t "$now" . > "$work/build" 2>&1 || { tail -40 "$work/build"; fail "the image cannot be built"; }
curl -fsSL --retry 3 -o "$work/earlier.tar.gz" "https://github.com/agenity-org/agenity/releases/download/v$earlier/chepherd_${earlier}_linux_amd64.tar.gz"
echo "$earlier_sum  $work/earlier.tar.gz" | sha256sum -c -
mkdir "$work/earlier"
tar -xzf "$work/earlier.tar.gz" -C "$work/earlier" chepherd
printf 'FROM %s\nCOPY chepherd /usr/local/bin/chepherd\n' "$now" > "$work/earlier/Containerfile"
podman build -t "$before" "$work/earlier"
[ -z "$agents" ] || podman tag "$now" "$agents"
[ -z "$page" ] || { mkdir -p "$(dirname "$page")" && echo "no page" > "$page"; }

step "Agenity $earlier: a project, a user, a token, an issue and a commit"
start "$before"
project shop
was=$(runs)
[[ "$was" == 1.21.* ]] || fail "Agenity $earlier runs Gitea $was"
password=made-up-$RANDOM$RANDOM$RANDOM
api admin POST admin/users '{"username":"ada","email":"ada@example.org","password":"'"$password"'","must_change_password":false}' > /dev/null
api admin PUT repos/chepherd-admin/shop/collaborators/ada '{"permission":"write"}'
token=$(api admin POST users/ada/tokens '{"name":"hands","scopes":["write:repository","write:issue","read:user"]}' | jq -r .sha1)
api ada POST repos/chepherd-admin/shop/issues '{"title":"Two loaves"}' > /dev/null
push "baked with 1.21"
there "baked with 1.21"
scripts/stop.sh
all "$folder" > "$work/before"
size=$(podman unshare du -sm "$folder" | cut -f1)
echo "Gitea $was has written $size MB"

step "This Agenity goes on with it"
begin=$SECONDS
start "$now"
moved
first=$((SECONDS - begin))
podman image exists "$image" || fail "podman does not find the image under its name again, and each start would load it"
podman logs chepherd 2>&1 | grep -F "follows on 1.21. To go back" || fail "the log does not say how to go back"
all "$kept" > "$work/kept"
same "$work/before" "$work/kept" "the copy is not what 1.21 has left"
[ -z "$(podman unshare find "$folder/data/git/repositories" "$folder/data/gitea/gitea.db" "$folder/data/gitea/conf/app.ini" ! -user 1000)" ] ||
  fail "some of the server's files belong to somebody else now"
there "baked with 1.21"
push "baked with $version"
there "baked with 1.21" "baked with $version"
project cellar
api admin GET repos/chepherd-admin/cellar > /dev/null || fail "Agenity cannot make a project any more"
[ -z "$(trouble)" ] || fail "it runs, and the page says: $(trouble)"
scripts/stop.sh

step "It starts a second time"
begin=$SECONDS
start "$now"
moved
second=$((SECONDS - begin))
[ "$(copies)" = 1 ] || fail "there are $(copies) copies"
all "$kept" > "$work/kept"
same "$work/before" "$work/kept" "the copy has changed"
there "baked with 1.21" "baked with $version"
scripts/stop.sh

step "Back to Agenity $earlier with the copy, as the log says"
mv "$folder" "$state/moved"
mv "$kept" "$folder"
start "$before"
project shop
[ "$(runs)" = "$was" ] || fail "it is $(runs)"
there "baked with 1.21"
push "baked after the way back"
scripts/stop.sh

step "A move that fails: 1.21 does not know this setting, and $version refuses its value"
ini=$folder/data/gitea/conf/app.ini
plain=$work/app.ini
podman unshare cat "$ini" > "$plain"
sed 's/^\[server\]$/&\nPUBLIC_URL_DETECTION = planted/' "$plain" | podman unshare tee "$ini" > /dev/null # the owner stays
all "$folder" > "$work/before"
start "$now"
for _ in $(seq 180); do
  why=$(trouble)
  [ -z "$why" ] || break
  sleep 1
done
echo "The page says: $why"
[[ "$why" == *"Gitea $version does not start: "*PUBLIC_URL_DETECTION*"What it had before, as Gitea 1.21 left it, lies in $kept." ]] || fail "that does not say what is wrong and where the copy lies"
project shop | grep -F "The built-in Git server does not run" || fail "the start of an agent does not say it"
[ ! -e "$folder/version" ] || fail "the folder counts as moved"
scripts/stop.sh
all "$kept" > "$work/kept"
same "$work/before" "$work/kept" "the copy is not what 1.21 has left"
start "$before"
project shop
[ "$(runs)" = "$was" ] || fail "it is $(runs)"
there "baked with 1.21" "baked after the way back"
scripts/stop.sh

step "The reason is gone, and it moves"
podman unshare tee "$ini" < "$plain" > /dev/null
begin=$SECONDS
start "$now"
moved
third=$((SECONDS - begin))
[ "$(copies)" = 1 ] || fail "there are $(copies) copies"
there "baked with 1.21" "baked after the way back"
push "baked at last"

unpacked=$(($(podman image inspect --format '{{.Size}}' "$image") / 1000000))
packed=$(skopeo inspect "docker://${image/:$version@/@}" 2> /dev/null | jq '[.LayersData[].Size] | add / 1000000 | round' || true)
{
  echo "## The built-in Git server goes from Gitea $was to $version"
  echo
  echo "| Measured with $(podman --version) | |"
  echo "|---|---|"
  echo "| Start until the server answers, with the image loaded and the folder copied | $first s |"
  echo "| The same with the image there already | $third s |"
  echo "| Every later start | $second s |"
  echo "| The image: loaded, and on the disk | ${packed:-?} MB, $unpacked MB |"
  echo "| The folder that was copied | $size MB |"
} | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
