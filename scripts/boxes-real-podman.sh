#!/usr/bin/env bash
# Runs the tests of the boxes of the checks (docs/adr/0039) with a real podman, in place of the
# stand-in of internal/places/podmantest: two rounds side by side, walls, limits, what a change
# tries to be believed, and that nothing is left. It needs podman without root and Go.
#
# Then the most of them once more for the two other ways in which Agenity calls podman: through the
# service of podman, as when Agenity is in a container itself, and as root, where sudo asks for nothing.
#
# The image is a small one: the programs that a box needs, this Agenity, and for mise a script that
# runs the file tasks/NAME, as the tests want it.
set -euo pipefail
cd "$(dirname "$0")/.."

image=localhost/agenity-box-test:now
tools=localhost/agenity-box-test:tools
browser=localhost/agenity-box-test:browser
[ "$(id -u)" != 0 ] || { echo "run this without root, as a person does" >&2; exit 1; }
if [ -n "$(podman volume ls --quiet)" ]; then
  echo "there are volumes of podman already, and the tests count what is left" >&2
  exit 1
fi
podman info --format 'podman {{.Version.Version}}, {{.Host.OCIRuntime.Name}}, groups by {{.Host.CgroupManager}}, cgroups {{.Host.CgroupsVersion}}, it can limit {{.Host.CgroupControllers}}'

work=$(mktemp -d)
service=
trap '[ -z "$service" ] || kill "$service" || true; podman image rm --force "$browser" "$tools" "$image" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
CGO_ENABLED=0 go build -o "$work/agenity" .
cat >"$work/mise" <<'EOF'
#!/bin/sh
case $1 in install) [ ! -f tasks/install ] || exec sh tasks/install ;; run) exec sh "tasks/$2" ;; exec) shift 2; exec "$@" ;; esac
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
# The same with the real mise, which Agenity fetches.
cat >"$work/Dockerfile" <<EOF
FROM $image
USER root
RUN HOME=/tmp/mise agenity mise --version && install -m 755 /tmp/mise/.cache/agenity/mise-*/mise /usr/local/bin/mise && rm -rf /tmp/mise
USER agent
EOF
podman build --quiet -t "$tools" "$work" >/dev/null
# The same with what the recipe of the agents' image installs for a browser, word for word.
step=$(awk '/^# For a project whose tests drive a browser/ {on = 1} on && /^$/ {exit} on' Dockerfile.agent)
grep -q xvfb <<<"$step" || { echo "the step for a browser is not in Dockerfile.agent any more" >&2; exit 1; }
printf 'FROM %s\nUSER root\nENV DEBIAN_FRONTEND=noninteractive\n%s\nUSER agent\n' "$tools" "$step" >"$work/Dockerfile"
podman build --quiet -t "$browser" "$work" >/dev/null

go test -c -o "$work/delivery.test" ./internal/delivery
export AGENITY_TEST_PODMAN=$image
cd internal/delivery # where go test runs them

# all TITLE "TESTS" CALL...: runs these tests, and wants each of them to pass. One that is skipped
# proves nothing. The other ways are tried also when one is red, and the end says which were.
red=()
all() {
  local title=$1 tests=$2
  shift 2
  echo "=== $title"
  if ! "$@" "$work/delivery.test" -test.v -test.count=1 -test.timeout 20m -test.run "^($(tr ' ' '|' <<<"$tests"))\$" | tee "$work/log"; then
    red+=("$title")
  elif grep -q -- '^ *--- SKIP' "$work/log" || [ "$(grep -c -- '^--- PASS' "$work/log")" != "$(wc -w <<<"$tests")" ]; then
    echo "$title: not all of these tests ran: $tests" >&2
    red+=("$title")
  fi
}
# over says what was red, and ends this script.
over() {
  [ ${#red[@]} = 0 ] || printf '=== red: %s\n' "${red[@]}"
  exit $((${#red[@]} > 0))
}

each="TestTwoRoundsSideBySide TestNobodyBelievesTheChange TestNobodyBelievesTheSetup TestABoxIsShut TestABoxHasLimits TestABoxEndsWithAgenity TestAnImageThatIsNotThere"
all "podman without root" "$each TestAnAgentTriesACommand TestNoTryReachesAnotherBox TestTheChangeReadsNothingOfOurPrograms TestABoxReachesOnlyTheHostsOfItsList TestTheStockIsOfTheMainBranch TestABoxThatStartsSlowly TestTheToolsOfEachStackComeIntoABox TestAStepGetsItsKeyAndNobodyElseDoes TestAStepReachesOnlyItsHosts TestAStepHasAnEnd TestTheWorkIsFinishedWithoutAKey" \
  env AGENITY_TEST_PODMAN_TOOLS="$tools"

all "a real browser with a window" "TestABrowserForTheChecks TestARealBrowserInABox" \
  env AGENITY_TEST_PODMAN="$browser" AGENITY_TEST_PODMAN_BROWSER="$browser"

podman system service --time=0 "unix://$work/podman.sock" &
service=$!
for _ in $(seq 100); do [ ! -S "$work/podman.sock" ] || break; sleep 0.1; done
all "the service of podman, as from a container" "$each" env AGENITY_TEST_PODMAN_CALL="podman --remote --url unix://$work/podman.sock"

# What starts the container is another program on some computers, and it makes other groups for the limits.
if command -v runc >/dev/null; then
  all "podman with runc" "TestABoxHasLimits" env AGENITY_TEST_PODMAN_CALL="podman --runtime $(command -v runc)"
else
  echo "=== podman with runc: not run, there is no runc here"
fi

if ! sudo -n true 2>/dev/null; then
  echo "=== podman as root: not run, sudo asks for a password here"
  [ -z "${CI:-}" ] || red+=("podman as root")
  over
fi
podman save "$image" | sudo -n podman load >/dev/null
# at_the_limit WORDS...: only shows, for a red test of the limits, who ends what when a container of root goes over its memory.
at_the_limit() {
  local id
  echo "=== a container of root goes over its memory, with: $*"
  id=$(sudo -n podman run --detach --log-driver k8s-file --network none --memory 128m --memory-swap 128m "$@" "$image" sh -c \
    'cat /proc/self/attr/current; cd /sys/fs/cgroup; grep -H . /proc/self/oom_score_adj memory.oom.group; sleep 3; head -c 300000000 /dev/zero | tail | wc -c; echo it goes on; cat memory.events')
  sudo -n systemctl show "libpod-$id.scope" -p OOMPolicy -p Delegate -p MemoryMax -p ControlGroup
  sudo -n podman wait "$id"
  sudo -n podman logs "$id" 2>&1
  sudo -n podman inspect --format 'exit {{.State.ExitCode}}, podman says that its memory was over: {{.State.OOMKilled}}' "$id"
  sudo -n podman rm "$id" >/dev/null
  sudo -n journalctl --since '-20 s' --no-pager | grep -iE 'oom|killed process|libpod-' | cut -c1-300 | tail -20
}
at_the_limit --annotation run.oci.systemd.subgroup= || true
at_the_limit --annotation run.oci.systemd.subgroup= --annotation "org.systemd.property.OOMPolicy='continue'" || true
all "podman as root" "$each" sudo -n env HOME=/root PATH="$PATH" AGENITY_TEST_PODMAN="$image"
sudo -n podman image rm --force "$image" >/dev/null
over
