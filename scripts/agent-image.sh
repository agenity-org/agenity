#!/usr/bin/env bash
# The image that agents run in, as the releases make it (docs/adr/0055): the tools are an image of their own at the
# registry, and Agenity's program comes on top of them. Whoever builds for himself needs only Dockerfile.agent.
#
#   agent-image.sh tools <package>            says where the tools are, by digest, and makes them only when they are not there
#   agent-image.sh anew <package>             makes them in any case, with what the system has repaired until today
#   agent-image.sh build <tools> <image>      the image of the agents on these tools, with podman
#   agent-image.sh cost <image> <tools> [<former image>]
#                                             after the push: how much a computer has to fetch. Red when the image does not
#                                             begin with the very layers of the tools, and when AT_MOST (in MB) is exceeded
#
# The name of the tools is tools-<month>-<the text of their part>-<processor>. MONTH is another month than this one.
# With SIGNED=yes the tools are signed by the workflow that makes them, and taken only with that signature.
set -euo pipefail
shopt -s inherit_errexit
cd "$(dirname "$0")/.."
work=$(mktemp -d)
builder=
trap '[ -z "$builder" ] || docker buildx rm --force "$builder" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

# The part of the tools as docker reads it: a comment changes nothing in the image, so it does not change the name.
recipe() {
  awk '/^FROM tools$/ { exit } /^FROM .* AS tools$/ { on = 1 } on' Dockerfile.agent | grep -vE '^[[:space:]]*(#|$)'
}

# The digest of what lies under this name, or nothing. Only the registry's own "there is no such thing" counts as
# nothing: after any other trouble the tools would be made again, and every computer would fetch all of them again.
there() {
  if skopeo inspect --raw "docker://$1" >"$work/manifest" 2>"$work/trouble"; then
    echo "sha256:$(sha256sum <"$work/manifest" | cut -d' ' -f1)"
  elif ! grep -qiE '(manifest|name) unknown' "$work/trouble"; then
    cat "$work/trouble" >&2
    return 1
  fi
}

# Only what the workflows of this repository made on main or for a version. Who may write to the package alone cannot
# put anything into a release.
signature() {
  [ "${SIGNED:-}" = yes ] || return 0
  case $1 in
    write) cosign sign --yes "$2" >&2 ;;
    read) cosign verify --certificate-oidc-issuer https://token.actions.githubusercontent.com \
      --certificate-identity-regexp "^https://github\\.com/$GITHUB_REPOSITORY/\\.github/workflows/(release-images|agent-tools)\\.yml@refs/(heads/main|tags/v[^/]+)\$" \
      "$2" >/dev/null ;;
  esac
}

# Builds the tools and sends them to the registry without a name yet. No folder goes along, so nothing but the text can
# be in them. What it leaves in the image (type=inline) lets a later build of this month take over the steps that did
# not change, as the same layers.
make() {
  builder=agent-tools-$$
  docker buildx create --name "$builder" --driver docker-container --driver-opt network=host >&2
  recipe | docker buildx build --builder "$builder" --progress plain --provenance=false --sbom=false "$@" --cache-to type=inline \
    --output "type=image,name=$package,push-by-digest=true,push=true" --metadata-file "$work/made" - >&2
  docker buildx rm --force "$builder" >&2
  made=$(jq -er '."containerimage.digest"' "$work/made")
}

layers() { skopeo inspect --raw "docker://$1" | jq -er '.layers[] | "\(.digest) \(.size)"'; }
sum() { awk '{ all += $2 } END { printf "%.0f", all / 1000000 }' "$1"; }

case ${1:-}:$# in
  tools:2 | anew:2)
    package=$2
    case $(uname -m) in
      x86_64) arch=amd64 ;;
      aarch64 | arm64) arch=arm64 ;;
      *) echo "No agent image for $(uname -m)." >&2; exit 1 ;;
    esac
    month=${MONTH:-$(date -u +%Y-%m)}
    text=$(recipe | sha256sum | cut -c1-12)
    name=$package:tools-$month-$text-$arch
    newest=$package:tools-$month-$arch # the last ones of this month, whatever their text
    digest=
    if [ "$1" = tools ]; then digest=$(there "$name"); fi
    if [ -n "$digest" ]; then
      echo "The tools are there: $name" >&2
    else
      echo "The tools are made: $name" >&2
      if [ "$1" = anew ]; then make --no-cache; else make --cache-from "type=registry,ref=$newest"; fi
      signature write "$package@$made"
      # The release and main often build at the same time. The second one takes the tools of the first, or the next
      # release would stand on others than this one.
      if [ "$1" = tools ]; then digest=$(there "$name"); fi
      if [ -z "$digest" ]; then
        digest=$made
        skopeo copy --preserve-digests "docker://$package@$digest" "docker://$name" >&2
        skopeo copy --preserve-digests "docker://$package@$digest" "docker://$newest" >&2
      fi
    fi
    signature read "$package@$digest"
    echo "$package@$digest"
    ;;
  build:3)
    awk -v tools="$2" '/^FROM .* AS tools$/ { off = 1 } /^FROM tools$/ { off = 0; $0 = "FROM " tools } !off' Dockerfile.agent >"$work/Dockerfile"
    podman build --pull -f "$work/Dockerfile" -t "$3" .
    ;;
  cost:3 | cost:4)
    layers "$2" >"$work/image"
    layers "$3" >"$work/tools"
    parts=$(wc -l <"$work/tools")
    if ! head -n "$parts" "$work/image" | cmp -s - "$work/tools"; then
      echo "$2 does not begin with the layers of $3. Each computer would fetch the tools again." >&2
      diff "$work/tools" "$work/image" >&2 || true
      exit 1
    fi
    tail -n "+$((parts + 1))" "$work/image" >"$work/new"
    echo "$2: $(sum "$work/image") MB packed, of which $(sum "$work/new") MB lie on top of the tools."
    if [ $# = 4 ] && [ -n "$(there "$4")" ]; then
      layers "$4" >"$work/former"
      grep -vxFf "$work/former" "$work/image" >"$work/new" || true
      echo "A computer that has $4 ($(sum "$work/former") MB) fetches $(sum "$work/new") MB."
    fi
    if [ "$(sum "$work/new")" -gt "${AT_MOST:-1000000}" ]; then
      echo "That is more than $AT_MOST MB." >&2
      exit 1
    fi
    ;;
  *)
    sed -n '5,11s/^# \{0,1\}//p' "$0" >&2
    exit 2
    ;;
esac
