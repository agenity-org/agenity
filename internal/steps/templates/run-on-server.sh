# Runs one command of the list on a server. The server is known by its key, so nobody else can answer in its place.
set -euo pipefail

echo "server $SERVER_KEY" >"$TMPDIR/known"
exec ssh -F none -i "$SSH_KEY" -p "$SERVER_PORT" -o ProxyCommand="$REACH %h:%p" \
  -o HostKeyAlias=server -o UserKnownHostsFile="$TMPDIR/known" -o StrictHostKeyChecking=yes \
  -o IdentitiesOnly=yes -o BatchMode=yes "$SERVER_USER@$SERVER" -- "$REMOTE_COMMAND"
