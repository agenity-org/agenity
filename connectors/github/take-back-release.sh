# Makes a release at GitHub a draft again: nobody but the people of the repository sees it then. Its tag stays.
set -euo pipefail

ask() { # method, address below the repository, more for curl
  curl -sS --fail-with-body --max-time 60 -X "$1" "https://api.github.com/repos/$REPOSITORY/$2" \
    -H @<(printf 'Authorization: Bearer %s' "$GITHUB_TOKEN") -H 'Accept: application/vnd.github+json' "${@:3}"
}

number=$(ask GET "releases/tags/$APP_VERSION" | python3 -c 'import json, sys; print(json.load(sys.stdin)["id"])')
ask PATCH "releases/$number" -d '{"draft": true}' >/dev/null
echo "The release $APP_VERSION is a draft again."
