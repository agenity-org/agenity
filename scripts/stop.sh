#!/usr/bin/env bash
# Stop the running chepherd container.
set -euo pipefail

there=$(podman ps -aq --filter 'name=^chepherd$') # when podman itself fails, it says why and this ends here
if [ -z "$there" ]; then
  echo "chepherd was not running"
  exit 0
fi
# Agenity ends its agents and notes that they come back; that takes a moment.
podman stop --time 20 chepherd >/dev/null 2>&1 || true
# podman does not remove a container whose network others use, as the agents do. What is
# still there, agents of an older version or a container of yours, goes first.
users=$(podman ps -a --filter network=container:chepherd --format '{{.Names}}' | xargs)
if [ -n "$users" ] && podman rm -f $users >/dev/null; then
  echo "also removed, because they used the network of chepherd: $users" >&2
fi
podman rm -f -i chepherd >/dev/null || true # start.sh runs it with --rm: it may be gone
if podman container inspect chepherd >/dev/null 2>&1; then
  echo "chepherd could not be stopped, see above" >&2
  exit 1
fi
echo "chepherd stopped"
