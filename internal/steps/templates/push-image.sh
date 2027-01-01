# Pushes the image that the project has built, under the version, and never over one that is there.
set -euo pipefail

DOCKER_CONFIG=$(mktemp -d /dev/shm/login-XXXXXXXX) # in memory: crane writes the password there
export DOCKER_CONFIG
printf '%s' "$REGISTRY_PASSWORD" | crane auth login "$REGISTRY" --username "$REGISTRY_USER" --password-stdin

to="$REGISTRY/$IMAGE:$APP_VERSION"
if crane digest "$to" >/dev/null 2>&1; then
  echo "$to is there already. Nothing was changed."
  exit 1
fi
crane push "$WORK/$IMAGE_FILE" "$to"
echo "$to has the digest $(crane digest "$to")"
