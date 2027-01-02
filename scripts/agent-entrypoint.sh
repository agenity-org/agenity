#!/bin/bash
# chepherd agent container entrypoint.
#
# claude-code needs two things to start without a question: the sign-in of its account, and
# what it was told in .claude.json. The first one is not here: it lies in a folder that is
# mounted, where claude-code reads and renews it itself (internal/runtime/claude_accounts.go).
#
# For the other programs materializeAgentSecrets puts their sign-in into /run/secrets/.
# This script copies each one to where its program reads it at the start.
set -e

mkdir -p "$HOME/.claude/projects"

# #254 — ALWAYS overwrite the sign-ins from /run/secrets/ on every container boot: the home
# of an agent stays, and what lies there from an earlier start is older.
#
# #741 — a table of "<secret-file> <dest-path>" rows. Each row: if
# /run/secrets/<secret-file> exists, mkdir -p its destination dir, copy,
# and chmod 600. Adding a program = append a row here AND its sign_in in
# internal/register/shipped/programs.yaml.
#
# NOTE: a leading "~/" in the dest is expanded to "$HOME/" below; we keep
# the table values readable rather than pre-resolving in Go.
copy_secret() {
    # $1 = secret filename under /run/secrets ; $2 = ~-relative dest path
    local src="/run/secrets/$1"
    local dest="${2/#\~\//$HOME/}"
    if [ -f "$src" ]; then
        mkdir -p "$(dirname "$dest")"
        cp "$src" "$dest"
        chmod 600 "$dest"
    fi
}

# secret-file → dest-path table.
copy_secret gemini-creds       "~/.gemini/oauth_creds.json"
copy_secret qwen-creds         "~/.qwen/oauth_creds.json"
copy_secret copilot-creds      "~/.config/gh/hosts.yml"

# The daemon's note for claude-code goes INTO the agent's own .claude.json: what
# the agent keeps there, such as the tool servers it added, stays. When that is not
# possible the note alone is better than an agent that does not start.
if [ -f /run/secrets/claude-onboarding ]; then
    settings="${CLAUDE_CONFIG_DIR:-$HOME}/.claude.json"
    /usr/local/bin/chepherd merge-claude-note /run/secrets/claude-onboarding "$settings" \
        || copy_secret claude-onboarding "$settings"
fi

# #741 — opencode.json (model + MCP) is written by the DAEMON
# (writeFlavorMCPConfig) to the bind-mounted home BEFORE this entrypoint runs.
# We must NOT write it here: a boot-time write runs AFTER the mount and would
# clobber the daemon's `mcp` block. Model selection is preserved in the daemon
# (opencodeModelFromEnv: OPENCODE_MODEL, else a model that starts an agent); if a
# provider key is only present at container runtime, opencode auto-resolves the
# model from it. Nothing to do here.

exec "$@"
