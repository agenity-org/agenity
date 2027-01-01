#!/usr/bin/env bash
# Agenity one-command install. The command it installs is `agenity`; `chepherd` works too.
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/agenity-org/agenity/main/install.sh | bash
#   -- or --
#   ./install.sh [--port PORT] [--cwd DIR] [--no-start]
#
# What it does:
#   1. Checks for Go 1.22+
#   2. Clones / updates the repo into ~/src/chepherd
#   3. Builds the dashboard, if Node is there
#   4. Builds the program, with the dashboard in it
#   5. Installs it to ~/.local/bin/chepherd
#   6. Creates a systemd user service (if available) or a start script
#   7. Starts chepherd and opens the browser

set -euo pipefail

REPO_URL="https://github.com/agenity-org/agenity.git"
INSTALL_DIR="$HOME/.local/bin"
STATE_DIR="$HOME/.local/state/chepherd"
SRC_DIR="$HOME/src/chepherd"
BIN_NAME="chepherd"
PORT="${CHEPHERD_PORT:-8080}"
CWD="${CHEPHERD_CWD:-$HOME}"
NO_START=0

# --- Parse args ---
while [[ $# -gt 0 ]]; do
  case "$1" in
    --port) PORT="$2"; shift 2 ;;
    --cwd)  CWD="$2";  shift 2 ;;
    --no-start) NO_START=1; shift ;;
    *) echo "Unknown arg: $1"; exit 1 ;;
  esac
done

info()  { echo -e "\033[32m[chepherd]\033[0m $*"; }
warn()  { echo -e "\033[33m[chepherd]\033[0m $*"; }
error() { echo -e "\033[31m[chepherd]\033[0m $*" >&2; exit 1; }

# ours prints the processes of this person whose command line begins with $1 and has the
# words $2 in it, and no others: `pkill -f` also hits an editor or a container.
ours() {
  ps -Aww -o pid= -o uid= -o args= | while read -r pid uid command; do
    if [[ "$uid" == "$UID" && "$command " == "$1 "* && "$command " == *"$2 "* ]]; then printf '%s ' "$pid"; fi
  done
}

# end asks these processes to end and waits: Agenity stops its agents first.
end() {
  local pids
  read -ra pids <<< "$(ours "$1" "$2")"
  [[ ${#pids[@]} -gt 0 ]] || return 0
  kill "${pids[@]}" 2>/dev/null || true
  for _ in {1..60}; do
    sleep 1
    read -ra pids <<< "$(ours "$1" "$2")"
    [[ ${#pids[@]} -gt 0 ]] || return 0
  done
  error "Process ${pids[*]} does not end: $1 ... End it with: kill -9 ${pids[*]}. Then run this installer again."
}

# --- Check Go ---
if ! command -v go &>/dev/null; then
  error "Go is required but not found. Install from https://go.dev/dl/ then re-run."
fi
GO_VER=$(go version | sed -E 's/.*go([0-9]+\.[0-9]+).*/\1/')  # no grep -P on macOS
GO_MAJOR=$(echo "$GO_VER" | cut -d. -f1)
GO_MINOR=$(echo "$GO_VER" | cut -d. -f2)
if [[ "$GO_MAJOR" -lt 1 ]] || [[ "$GO_MAJOR" -eq 1 && "$GO_MINOR" -lt 22 ]]; then
  error "Go 1.22+ required (found $GO_VER). Update from https://go.dev/dl/"
fi
info "Go $GO_VER found"

# --- Check Node (optional — for web UI) ---
HAS_NODE=0
if command -v node &>/dev/null && command -v npm &>/dev/null; then
  HAS_NODE=1
  info "Node $(node --version) found — web UI will be built"
else
  warn "Node/npm not found — web UI will not be installed. Install Node 20+ for the dashboard."
fi

# --- Clone or update repo ---
mkdir -p "$HOME/src"
if [[ -d "$SRC_DIR/.git" ]]; then
  info "Updating repo at $SRC_DIR"
  git -C "$SRC_DIR" pull --ff-only
else
  info "Cloning chepherd into $SRC_DIR"
  git clone "$REPO_URL" "$SRC_DIR"
fi

# --- Build the dashboard ---
TAGS=""
if [[ "$HAS_NODE" -eq 1 ]]; then
  info "Building the dashboard..."
  cd "$SRC_DIR/web"
  # Not npm ci: it deletes node_modules, and the development server that older versions
  # of this installer started still writes there.
  # With --include=dev: astro, which builds it, is needed also under NODE_ENV=production.
  npm install --include=dev --no-audit --no-fund --loglevel=error
  npm run build --silent
  TAGS="dashboard"
fi

# --- Build binary ---
info "Building chepherd..."
cd "$SRC_DIR"
NEW="${TMPDIR:-/tmp}/chepherd-install-$$"
go build -tags "$TAGS" -ldflags="-s -w" -o "$NEW" .
info "Build ok"

# --- Install binary ---
mkdir -p "$INSTALL_DIR"
mv "$NEW" "$INSTALL_DIR/$BIN_NAME"
chmod 755 "$INSTALL_DIR/$BIN_NAME" # whatever the umask is: an agent in a container can be another user
ln -sf "$BIN_NAME" "$INSTALL_DIR/agenity"
sh scripts/adapters.sh "$(dirname "$INSTALL_DIR")/lib/agenity/adapters" # what speaks for a service with a form of its own
info "Installed → $INSTALL_DIR/$BIN_NAME"

# --- PATH hint ---
if ! echo "$PATH" | grep -q "$INSTALL_DIR"; then
  warn "$INSTALL_DIR is not in your PATH."
  warn "Add this to your ~/.bashrc or ~/.zshrc:"
  warn "  export PATH=\"\$HOME/.local/bin:\$PATH\""
fi

# --- Create state dir (it holds the sign-in token: for this person only) ---
mkdir -p "$STATE_DIR"
chmod 700 "$STATE_DIR"

# --- systemd user service (if available) ---
SYSTEMD_DIR="$HOME/.config/systemd/user"
if command -v systemctl &>/dev/null && systemctl --user status &>/dev/null 2>&1; then
  mkdir -p "$SYSTEMD_DIR"
  # A word of the unit: a space does not end it, and %, $ and quotes mean themselves.
  word() { printf '"%s"' "$(printf '%s' "$1" | sed 's/[\\"]/\\&/g; s/%/%%/g; s/\$/$$/g')"; }
  cat > "$SYSTEMD_DIR/chepherd.service" <<UNIT
[Unit]
Description=chepherd multi-agent runtime
After=network.target

[Service]
ExecStart=$(word "$INSTALL_DIR/$BIN_NAME") run --cwd $(word "$CWD") --headless --listen 127.0.0.1:$PORT --state-dir $(word "$STATE_DIR")
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
UNIT
  systemctl --user daemon-reload
  systemctl --user enable chepherd.service
  info "Systemd user service installed: systemctl --user start|stop chepherd"
fi

# --- Start script ---
START_SCRIPT="$HOME/.local/bin/chepherd-start"
{
  echo '#!/usr/bin/env bash'
  echo '# Starts Agenity in the background. install.sh has written this file.'
  printf '%s=%q\n' PROGRAM "$INSTALL_DIR/$BIN_NAME" CWD "$CWD" PORT "$PORT" STATE_DIR "$STATE_DIR"
  cat <<'SCRIPT'
LOG="$STATE_DIR/runtime.log"

taken() { (exec 3<>"/dev/tcp/127.0.0.1/$PORT") 2>/dev/null; }

if taken; then
  echo "Nothing was started: port $PORT is taken, by an Agenity that runs already or by another program." >&2
  echo "An older Agenity in a terminal does not end at Ctrl-C. Close that terminal, then run: $0" >&2
  exit 1
fi
# The first start writes the sign-in token into the log. It is added to the log, in
# case an Agenity on another port still uses it.
(umask 077 && touch "$LOG") && chmod 600 "$LOG" || exit 1
nohup "$PROGRAM" run --cwd "$CWD" --headless --listen "127.0.0.1:$PORT" --state-dir "$STATE_DIR" >> "$LOG" 2>&1 &
pid=$!
for _ in {1..60}; do
  sleep 0.5
  if ! kill -0 "$pid" 2>/dev/null; then
    echo "Agenity did not start. The last line of $LOG: $(tail -n 1 "$LOG")" >&2
    exit 1
  fi
  if taken; then
    echo "Agenity started, as process $pid. $LOG says where the dashboard and the sign-in token are."
    exit 0
  fi
done
echo "Agenity (process $pid) does not answer at port $PORT yet. See $LOG" >&2
exit 1
SCRIPT
} > "$START_SCRIPT"
chmod +x "$START_SCRIPT"

# --- Start ---
if [[ "$NO_START" -eq 0 ]]; then
  # What this installer or its start script started before. An Agenity that the person
  # started, with other words or another state folder, goes on.
  end "$INSTALL_DIR/$BIN_NAME run --cwd" " --state-dir $STATE_DIR"
  if [[ "$HAS_NODE" -eq 1 ]]; then
    # Older versions of this installer started a development server for the dashboard.
    end "node $(cd "$SRC_DIR/web" && pwd -P)/node_modules/.bin/astro dev --port 4321" ""
  fi
  "$START_SCRIPT" </dev/null || error "The new version is installed, but it does not run."
  DASHBOARD="http://127.0.0.1:$PORT/app/"
  if curl -sf -o /dev/null "$DASHBOARD"; then
    info "Dashboard at $DASHBOARD"
    if command -v xdg-open &>/dev/null; then
      xdg-open "$DASHBOARD" &>/dev/null || true
    elif command -v open &>/dev/null; then
      open "$DASHBOARD" || true
    fi
  elif [[ "$HAS_NODE" -eq 0 ]]; then
    warn "There is no dashboard, because Node.js is missing. Install it and run this installer again."
  else
    warn "The dashboard does not answer at $DASHBOARD. See $STATE_DIR/runtime.log"
  fi
  info "The sign-in token is in $STATE_DIR/auth.printed"
fi

echo ""
info "Installation complete."
info "  Binary:   $INSTALL_DIR/$BIN_NAME"
info "  State:    $STATE_DIR"
info "  Start:    $START_SCRIPT"
if command -v systemctl &>/dev/null; then
  info "  Service:  systemctl --user start chepherd"
fi
