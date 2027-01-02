# Publishes one commit as a release at GitHub, with the notes that GitHub makes itself.
set -euo pipefail

ask() { # method, address below the repository, more for curl
  curl -sS --fail-with-body --max-time 60 -X "$1" "https://api.github.com/repos/$REPOSITORY/$2" \
    -H @<(printf 'Authorization: Bearer %s' "$GITHUB_TOKEN") -H 'Accept: application/vnd.github+json' "${@:3}"
}

if ask GET "releases/tags/$APP_VERSION" >/dev/null 2>&1; then
  echo "There is a release $APP_VERSION already. Nothing was changed."
  exit 1
fi
ask POST releases -d "{\"tag_name\": \"$APP_VERSION\", \"target_commitish\": \"$APP_COMMIT\", \"generate_release_notes\": true}" >"$TMPDIR/release" ||
  { cat "$TMPDIR/release"; exit 1; }
echo "$APP_VERSION of $APP_COMMIT is published at https://github.com/$REPOSITORY/releases/tag/$APP_VERSION"
