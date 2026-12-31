#!/usr/bin/env bash
#
# board-real-gitea.sh [version]: the tests of internal/board against a Gitea that runs, and
# without a version also those of the one that Agenity starts: what the login of a project can
# do there, that no agent merges there past the check, and the memory of a project.
# It loads the program from its official place, compares the checksum, starts it in a
# folder of its own for this one run, and needs no container and no root. Without a
# version it is the one that Agenity starts itself (internal/runtime/embedded_gitea.go).

set -euo pipefail
cd "$(dirname "$0")/.."

version="${1:-$(sed -n 's/^[[:space:]]*giteaVersion *= "\(.*\)".*/\1/p' internal/runtime/embedded_gitea.go)}"
dir="$(mktemp -d)"
server=""
trap '[ -z "$server" ] || kill "$server" 2>/dev/null || true; rm -rf "$dir"' EXIT

file="gitea-$version-linux-amd64"
from="https://dl.gitea.com/gitea/$version/$file"
curl -fsSL --retry 3 -o "$dir/$file" "$from"
curl -fsSL --retry 3 -o "$dir/$file.sha256" "$from.sha256"
(cd "$dir" && sha256sum -c "$file.sha256")
case "$version" in # noted here in December 2026
1.21.11) noted=238056fa4616633a9ec5a358aac75275bd3f271d5e5238af3dd5f22c713fe97e ;;
28.5.0) noted=0f42727ad4b1ead8183b4dc73e6c5163a8c95ecb4317e766e6548cd81dc2c78b ;;
*) noted="" ;;
esac
[ -z "$noted" ] || echo "$noted  $dir/$file" | sha256sum -c -
chmod +x "$dir/$file"

port=$((20000 + RANDOM % 20000))
mkdir -p "$dir/work" "$dir/home"
cat > "$dir/app.ini" <<END
RUN_MODE = prod
[server]
HTTP_ADDR = 127.0.0.1
HTTP_PORT = $port
ROOT_URL = http://127.0.0.1:$port/
DISABLE_SSH = true
OFFLINE_MODE = true
[database]
DB_TYPE = sqlite3
PATH = $dir/gitea.db
[security]
INSTALL_LOCK = true
[log]
LEVEL = Error
END
gitea() { env GITEA_WORK_DIR="$dir/work" HOME="$dir/home" "$dir/$file" --config "$dir/app.ini" "$@"; }

password="made-up-$RANDOM$RANDOM"
gitea migrate > "$dir/log" 2>&1 || { tail -20 "$dir/log"; exit 1; }
gitea admin user create --username ada --email ada@example.org --password "$password" --must-change-password=false > /dev/null
gitea admin user create --username ben --email ben@example.org --password "$password" --must-change-password=false > /dev/null
token() { gitea admin user generate-access-token --username "${3:-ada}" --token-name "$1" --scopes "$2" --raw | tail -1; }
all="$(token all all)"
# What the page tells a person to choose (GitAccountForm.svelte), and one that only reads.
writes="$(token writes read:user,read:organization,write:repository,write:issue)"
reads="$(token reads read:user,read:repository,read:issue)"
guest="$(token writes read:user,read:organization,write:repository,write:issue ben)" # somebody else, who only reads the project

GITEA_WORK_DIR="$dir/work" HOME="$dir/home" "$dir/$file" web --config "$dir/app.ini" >> "$dir/log" 2>&1 &
server=$!
for _ in $(seq 60); do
    curl -fsS "http://127.0.0.1:$port/api/healthz" > /dev/null 2>&1 && break
    sleep 1
done
api() { curl -fsS -o /dev/null -H "Authorization: token $all" -H "Content-Type: application/json" -X "$1" -d "$3" "http://127.0.0.1:$port/api/v1$2"; }
api POST /user/repos '{"name":"app","private":true}'
api POST /user/repos '{"name":"no-issues","private":true}'
api PATCH /repos/ada/no-issues '{"has_issues":false}'
api POST /user/repos '{"name":"shared","private":true,"auto_init":true,"default_branch":"main"}'
api PUT /repos/ada/shared/collaborators/ben '{"permission":"read"}'
api POST /user/repos '{"name":"log","private":true,"auto_init":true,"default_branch":"main"}'
api POST /user/repos '{"name":"quick","private":true,"auto_init":true,"default_branch":"main"}'
echo "Gitea says: $(curl -fsS "http://127.0.0.1:$port/api/v1/version")"

AGENITY_TEST_GITEA="http://127.0.0.1:$port" AGENITY_TEST_GITEA_TOKEN="$writes" AGENITY_TEST_GITEA_READS="$reads" AGENITY_TEST_GITEA_PASSWORD="$password" AGENITY_TEST_GITEA_GUEST="$guest" \
    go test -count=1 -v -run 'ARealGitea' ./internal/board/
[ -z "${1:-}" ] || exit 0

mkdir "$dir/bin"
ln "$dir/$file" "$dir/bin/gitea"
AGENITY_REAL_GITEA="$dir/bin" go test -count=1 -v -p 1 -run 'RealProgram|PastTheCheckAtARealGitea' ./internal/runtime/ ./internal/board/
