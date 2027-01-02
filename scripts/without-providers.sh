#!/usr/bin/env bash
# The program knows kinds of service and never a name (docs/adr/0077, docs/adr/0088). This takes the folders of those
# providers away that have a name nowhere else, makers of models too, and then the program has to build, to start and to
# pass its tests. Some tests are about makers that exist. Those that they need stand in tests-need.txt, and stay until
# the tests have passed. Then they go too, and the program has to build and to start once more.
#
#   scripts/without-providers.sh [go package ...]     all packages when none is named
#
# It works in a copy of this tree and changes nothing here.
set -euo pipefail
cd "$(dirname "$0")/.."
copy=$(mktemp -d)
runs=$(mktemp -d) # what the program writes is no file of this tree: it may name the tools that it found
daemon=
cleanup() {
  [ -z "$daemon" ] || { kill "$daemon" 2>/dev/null || true; wait "$daemon" 2>/dev/null || true; }
  chmod -R u+w "$copy" "$runs" && rm -rf "$copy" "$runs"
}
trap cleanup EXIT
tar --exclude=./.git --exclude=node_modules --exclude=./web/dist -cf - . | tar -xf - -C "$copy"
cd "$copy"
mkdir -p web/dist && [ -e web/dist/index.html ] || echo '<!doctype html>' > web/dist/index.html

left=internal/connectors/testdata/names-left.txt
need=internal/connectors/testdata/tests-need.txt
kept=internal/connectors/testdata/names-kept.txt
gone=()
for folder in connectors/*/; do
  [ -e "$folder/connector.yaml" ] || continue
  name=$(basename "$folder")
  grep -q "^$name " "$left" && continue
  grep -qx "$name" "$need" && continue
  grep -q "^$name internal/runtime/embedded_" "$kept" && continue # Agenity itself starts that one, and speaks with it through its folder
  rm -r "$folder"
  gone+=("$name")
done
[ ${#gone[@]} -gt 0 ] || { echo "every provider has its name somewhere else, or a test needs it"; exit 1; }
echo "without: ${gone[*]}"

# starts builds the program with the folders that are left, and starts it.
starts() {
  go generate ./connectors

  go build ./...
  echo "it builds"

  go build -o "$copy/agenity" .
  mkdir -p "$runs/home"
  # Below the ports that the system gives out by itself, and two on which nobody listens.
  taken() { (exec 3<> "/dev/tcp/127.0.0.1/$1") 2> /dev/null; }
  port=$((20000 + RANDOM % 6000 * 2))
  while taken "$port" || taken "$((port + 1))"; do port=$((20000 + RANDOM % 6000 * 2)); done
  HOME="$runs/home" "$copy/agenity" run --listen "127.0.0.1:$port" --mcp-listen "127.0.0.1:$((port + 1))" --state-dir "$runs/state" --cwd "$runs/home" > "$runs/says" 2>&1 &
  daemon=$!
  for _ in $(seq 120); do
    if curl -fsS "http://127.0.0.1:$port/healthz" > /dev/null 2>&1; then
      echo "it starts"
      break
    fi
    kill -0 "$daemon" 2>/dev/null || { cat "$runs/says"; echo "it does not start"; exit 1; }
    sleep 1
  done
  curl -fsS "http://127.0.0.1:$port/healthz" > /dev/null || { tail -40 "$runs/says"; echo "it does not answer"; exit 1; }
  kill "$daemon" && wait "$daemon" 2>/dev/null || true
  daemon=
}

starts
# A list of what the whole program has is not compared with a part of it.
WITHOUT_PROVIDERS="${gone[*]}" go test -count=1 -timeout 60m "${@:-./...}"
echo "its tests pass"

gone=()
while read -r name; do
  [ -e "connectors/$name/connector.yaml" ] || continue
  rm -r "connectors/$name"
  gone+=("$name")
done < <(grep -v '^#' "$need")
echo "and without: ${gone[*]}"
starts
