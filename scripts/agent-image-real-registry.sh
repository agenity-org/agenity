#!/usr/bin/env bash
# The image of the agents in its two parts, with the real docker and podman and a registry on this machine
# (docs/adr/0055). It shows what the tests with stand-ins cannot:
#   1  a second release finds the tools and makes none
#   2  two versions of Agenity have the same layers below the program, and a computer with the first fetches only the program
#   3  a new version of one tool leaves the steps above it as they are
#   4  the image has the programs, the user, the folders and the labels that Agenity relies on
#   5  Dockerfile.agent alone, with podman and without any image of ours, gives the same
# At the end it says which files are not as in the image of the last release. That is for a reader and never red.
# It needs docker, podman, skopeo, jq, some 20 GB and half an hour. The tests of Agenity do not start it.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
package=localhost:5000/agent
config=$HOME/.config/containers/registries.conf.d/agent-image-test.conf
trap 'docker rm --force agent-image-registry >/dev/null 2>&1 || true; rm -rf "$work" "$config"' EXIT
say() { printf '\n== %s\n' "$*"; }
wrong() { echo "WRONG: $*" >&2; exit 1; }

docker run --detach --name agent-image-registry --publish 127.0.0.1:5000:5000 registry:2 >/dev/null
mkdir -p "$(dirname "$config")"
printf '[[registry]]\nlocation = "localhost:5000"\ninsecure = true\n' >"$config" # http, for podman and skopeo
timeout 60 bash -c 'until curl -fsS http://localhost:5000/v2/ >/dev/null 2>&1; do sleep 1; done'

# Two versions of Agenity and a third with one more step for the tools, each a folder of its own.
for version in one two three; do
  mkdir "$work/$version"
  git archive HEAD | tar -x -C "$work/$version"
done
printf 'package main\n\nfunc init() { println("the second version") }\n' >"$work/two/zz_second_version.go"
sed -i '/^LABEL org.agenity.claude-code=/i RUN touch /etc/one-more-step' "$work/three/Dockerfile.agent"
of() { local version=$1; shift; "$work/$version/scripts/agent-image.sh" "$@"; }

say "1. The tools are made once"
tools=$(of one tools "$package")
mkdir "$work/no-docker"
printf '#!/bin/sh\necho "docker was asked: $*" >&2\nexit 97\n' >"$work/no-docker/docker"
chmod +x "$work/no-docker/docker"
again=$(PATH="$work/no-docker:$PATH" of two tools "$package") || wrong "the second release makes tools of its own"
[ "$again" = "$tools" ] || wrong "the second release stands on $again and not on $tools"

say "2. Two versions, the same tools"
for version in one two; do
  of "$version" build "$tools" "$package:$version"
  podman push "$package:$version"
done
of one cost "$package:one" "$tools"
AT_MOST=60 of two cost "$package:two" "$tools" "$package:one"
podman run --rm --network none "$package:two" agenity version 2>&1 | grep "the second version" || wrong "the second image has another program"

say "3. One more step for the tools"
more=$(of three tools "$package")
[ "$more" != "$tools" ] || wrong "a changed recipe gives the same tools"
AT_MOST=1 of three cost "$more" "$tools" # its first layers are those of the tools before

# What Agenity relies on. The user, the entry point and the labels, and the files in the folders that are ours.
settings() { podman image inspect "$1" | jq -S '.[0].Config | {User, WorkingDir, Entrypoint, Cmd, Env, Labels: (.Labels | with_entries(select(.key | startswith("org.agenity"))))}'; }
files() {
  podman run --rm --user 0 --network none --entrypoint find "$1" "${@:2}" -xdev \
    ! -path '*/node_modules/*' ! -path '*/dist-packages/*' ! -path '/proc/*' ! -path '/sys/*' ! -path '/dev/*' -printf '%M %U:%G %p %l\n' | sort -k3
}
look() {
  podman run --rm --network none "$1" sh -ec '
    agenity version; agenity elsewhere --help >/dev/null; mise --version; git --version; curl --version >/dev/null
    claude --version; opencode --version; codex --version; aider --version
    for program in qwen-code gemini copilot lean-coder tool-coder agent-entrypoint; do test -x "/usr/local/bin/$program"; done
    test ! -e /usr/local/bin/chepherd-agent-entrypoint
    grep disableRemoteControl /etc/claude-code/managed-settings.json
    test "$(id -u):$(pwd):$HOME" = 1000:/home/agent:/home/agent; touch "$HOME/.claude/projects/try" "$HOME/.local/bin/try"'
  podman run --rm --entrypoint sh "$1" -ec '
    env -u AGENITY_MISE HOME=/tmp/own agenity mise --version; cmp /tmp/own/.cache/agenity/mise-*/mise /usr/local/bin/mise'
}

say "4. What Agenity relies on"
look "$package:one"
settings "$package:one" | tee "$work/settings"
jq -e '.User == "agent" and .WorkingDir == "/home/agent" and .Entrypoint == ["/usr/local/bin/agent-entrypoint"]
  and .Labels["org.agenity.box"] == "1" and (.Labels["org.agenity.claude-code"] | test("^[0-9.]+$"))' "$work/settings" >/dev/null ||
  wrong "the settings of the image"
files "$package:one" /home /run/secrets /usr/local/bin /etc/claude-code >"$work/files"
files "$package:one" / >"$work/all"

say "Not as in the image of the last release (< there, > here), without what npm and pip bring"
last=ghcr.io/agenity-org/agenity-agent:latest
if podman pull --quiet "$last" >/dev/null; then
  settings "$last" | diff - "$work/settings" || true
  files "$last" / >"$work/last"
  diff "$work/last" "$work/all" | grep '^[<>]' >"$work/other" || true
  wc -l <"$work/other"
  head -n 300 "$work/other"
  podman image rm --force "$last" >/dev/null
else
  echo "It did not come, so nothing was compared."
fi

say "5. Dockerfile.agent alone"
podman image rm --force "$package:two" >/dev/null
podman build -f Dockerfile.agent -t localhost/agent:alone .
look localhost/agent:alone
settings localhost/agent:alone | diff "$work/settings" - || wrong "built alone it has other settings"
files localhost/agent:alone /home /run/secrets /usr/local/bin /etc/claude-code | diff "$work/files" - || wrong "built alone it has other files"
say "All as it should be"
