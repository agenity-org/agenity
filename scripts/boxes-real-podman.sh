#!/usr/bin/env bash
# Runs the tests of the boxes of the checks (docs/adr/0039) with a real podman, in place of the
# stand-in of internal/places/podmantest: two rounds side by side, walls, limits, what a change
# tries to be believed, and that nothing is left. It needs podman without root and Go.
#
# The image is a small one: the programs that a box needs, this Agenity, and for mise a script that
# runs the file tasks/NAME, as the tests want it.
set -euo pipefail
cd "$(dirname "$0")/.."

image=localhost/agenity-box-test:now
tools=localhost/agenity-box-test:tools
[ "$(id -u)" != 0 ] || { echo "run this without root, as a person does" >&2; exit 1; }
if [ -n "$(podman volume ls --quiet)" ]; then
  echo "there are volumes of podman already, and the tests count what is left" >&2
  exit 1
fi
podman info --format 'podman {{.Version.Version}}, cgroups {{.Host.CgroupsVersion}}, it can limit {{.Host.CgroupControllers}}'

work=$(mktemp -d)
trap 'podman image rm --force "$tools" "$image" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
CGO_ENABLED=0 go build -o "$work/agenity" .
cat >"$work/mise" <<'EOF'
#!/bin/sh
case $1 in install) [ ! -f tasks/install ] || exec sh tasks/install ;; run) exec sh "tasks/$2" ;; esac
EOF
chmod 755 "$work/mise"
cat >"$work/Dockerfile" <<'EOF'
FROM docker.io/library/ubuntu:22.04
RUN apt-get update && apt-get install -y --no-install-recommends git curl ca-certificates mount && rm -rf /var/lib/apt/lists/*
COPY agenity mise /usr/local/bin/
RUN useradd -m -u 1000 -s /bin/bash agent && su agent -c 'mkdir -p ~/.claude'
USER agent
WORKDIR /home/agent
LABEL org.agenity.box=1
EOF
podman build --quiet -t "$image" "$work" >/dev/null
# The same with the real mise, which Agenity fetches as in Dockerfile.agent.
cat >"$work/Dockerfile" <<EOF
FROM $image
USER root
RUN HOME=/tmp/mise agenity mise --version && install -m 755 /tmp/mise/.cache/agenity/mise-*/mise /usr/local/bin/mise && rm -rf /tmp/mise
USER agent
EOF
podman build --quiet -t "$tools" "$work" >/dev/null

AGENITY_TEST_PODMAN=$image AGENITY_TEST_PODMAN_TOOLS=$tools go test ./internal/delivery -count=1 -timeout 25m -v \
  -run '^(TestTwoRoundsSideBySide|TestNobodyBelievesTheChange|TestTheChangeReadsNothingOfOurPrograms|TestABoxReachesOnlyTheHostsOfItsList|TestTheStockIsOfTheMainBranch|TestABoxIsShut|TestABoxHasLimits|TestABoxEndsWithAgenity|TestTheToolsOfEachStackComeIntoABox)$' | tee "$work/log"
# A test that is skipped proves nothing.
if grep -q -- '^ *--- SKIP' "$work/log" || [ "$(grep -c -- '^--- PASS' "$work/log")" != 9 ]; then
  echo "not all nine tests ran" >&2
  exit 1
fi
