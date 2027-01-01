#!/bin/sh
# Builds the adapters that come with Agenity (docs/adr/0077): each folder connectors/<name>/adapter becomes the program
# <folder>/<name>/adapter. Agenity finds them in "adapters" beside itself, and in lib/agenity/adapters beside its bin.
#
#   scripts/adapters.sh <folder>     GOOS and GOARCH say for which machine
set -eu
[ $# -eq 1 ] || { echo "usage: $0 <folder>" >&2; exit 2; }
mkdir -p "$1"
to=$(cd "$1" && pwd)
cd "$(dirname "$0")/.."
: > "$to/LIST" # what an archive needs to keep the folders, also with one adapter
for source in connectors/*/adapter; do
  [ -d "$source" ] || continue
  name=$(basename "$(dirname "$source")")
  CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$to/$name/adapter" "./$source"
  echo "$name" >> "$to/LIST"
done
