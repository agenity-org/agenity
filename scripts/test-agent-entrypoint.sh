#!/usr/bin/env bash
# scripts/test-agent-entrypoint.sh — regression test for #254.
#
# Verifies that agent-entrypoint.sh ALWAYS overwrites a sign-in in $HOME from
# /run/secrets/, even when it already exists there: the home of an agent stays,
# so what lies in it is from an earlier start. And that the daemon's note for
# claude-code goes INTO .claude.json: the note wins, the agent's own settings
# stay. claude-code itself gets no sign-in this way (docs/adr/0005).
#
# Test substrate: tmpfs $HOME, faked /run/secrets/, real entrypoint
# script (sourced from this repo). Asserts:
#   1. First boot writes content "FRESH-A" → both files end up with "FRESH-A".
#   2. Second boot with /run/secrets/ now carrying "FRESH-B" → both files
#      end up with "FRESH-B" (NOT pinned to "FRESH-A" by the existence guard),
#      and a tool server that the agent added in between is still there.
#   3. A program that cannot merge → the note alone.
#   4. An agent that works in the folder of its account → the note lands there.
#
# Run: ./scripts/test-agent-entrypoint.sh
# Exits 0 on PASS, 1 on FAIL.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ENTRYPOINT="$SCRIPT_DIR/agent-entrypoint.sh"

if [[ ! -f "$ENTRYPOINT" ]]; then
    echo "test-agent-entrypoint.sh: $ENTRYPOINT missing — has it been moved?" >&2
    exit 2
fi

# Sandbox $HOME and /run/secrets/. We can't bind-mount inside the test,
# so we shim the entrypoint by overriding the absolute /run/secrets/
# path via a sed-rewrite into a tmp copy, and running with a tmpfs HOME.
TMP_ROOT="$(mktemp -d -t chepherd-entrypoint-test-XXXXXX)"
trap 'rm -rf "$TMP_ROOT"' EXIT

FAKE_HOME="$TMP_ROOT/home"
FAKE_SECRETS="$TMP_ROOT/secrets"
mkdir -p "$FAKE_HOME" "$FAKE_SECRETS"

# The program of the agent image, which merges the note.
(cd "$SCRIPT_DIR/.." && go build -o "$TMP_ROOT/chepherd" .)

# Rewrite /run/secrets/ → $FAKE_SECRETS inside a copy of the entrypoint.
SHIM_ENTRYPOINT="$TMP_ROOT/agent-entrypoint.shim.sh"
sed "s|/run/secrets/|$FAKE_SECRETS/|g; s|/usr/local/bin/chepherd|$TMP_ROOT/chepherd|g" "$ENTRYPOINT" > "$SHIM_ENTRYPOINT"
chmod +x "$SHIM_ENTRYPOINT"

# Replace the `exec "$@"` tail with a no-op so the entrypoint returns
# after the copy step.
sed -i 's|^exec "\$@"$|true|' "$SHIM_ENTRYPOINT"

run_entrypoint() {
    HOME="$FAKE_HOME" "$SHIM_ENTRYPOINT"
}

assert_file_content() {
    local path="$1"; local expected="$2"; local label="$3"
    if [[ ! -f "$path" ]]; then
        echo "FAIL — $label: file $path does not exist" >&2
        return 1
    fi
    local actual
    actual="$(cat "$path")"
    if [[ "$actual" != "$expected" ]]; then
        echo "FAIL — $label: expected '$expected' in $path, got '$actual'" >&2
        return 1
    fi
}

# ─── Spawn 1 ─────────────────────────────────────────────────────────
echo "FRESH-A-credentials" > "$FAKE_SECRETS/gemini-creds"
echo '{"theme":"FRESH-A"}' > "$FAKE_SECRETS/claude-onboarding"
run_entrypoint
assert_file_content "$FAKE_HOME/.gemini/oauth_creds.json" "FRESH-A-credentials" "spawn-1 credentials"
assert_file_content "$FAKE_HOME/.claude.json"              '{"theme":"FRESH-A"}' "spawn-1 onboarding"
echo "✓ spawn-1: both files landed FRESH-A as expected."

# ─── Spawn 2 ─ same HOME, NEW /run/secrets/ content. The pre-#254 bug
# was that the existence guard skipped the copy and the agent kept
# yesterday's content. Assert FRESH-B lands. ───────────────────────────
echo "FRESH-B-credentials" > "$FAKE_SECRETS/gemini-creds"
echo '{"theme":"FRESH-B"}' > "$FAKE_SECRETS/claude-onboarding"
echo '{"mcpServers":{"own":{}},"theme":"FRESH-A"}' > "$FAKE_HOME/.claude.json"
run_entrypoint
assert_file_content "$FAKE_HOME/.gemini/oauth_creds.json" "FRESH-B-credentials" "spawn-2 credentials (regression — #254)"
assert_file_content "$FAKE_HOME/.claude.json"              '{"mcpServers":{"own":{}},"theme":"FRESH-B"}' "spawn-2 onboarding  (regression — #254)"
echo "✓ spawn-2: both files refreshed to FRESH-B, the agent's own tool server stayed."

# ─── Spawn 3 ─ the program cannot merge. ─────────────────────────────
mv "$TMP_ROOT/chepherd" "$TMP_ROOT/elsewhere"
run_entrypoint 2>/dev/null
mv "$TMP_ROOT/elsewhere" "$TMP_ROOT/chepherd"
assert_file_content "$FAKE_HOME/.claude.json" '{"theme":"FRESH-B"}' "spawn-3 onboarding without the program"
echo "✓ spawn-3: the note alone when it cannot be merged."

# ─── Spawn 4 ─ claude-code keeps its settings in the folder of its account. ─
ACCOUNT="$TMP_ROOT/account"
mkdir -p "$ACCOUNT"
rm -f "$FAKE_HOME/.claude.json"
CLAUDE_CONFIG_DIR="$ACCOUNT" run_entrypoint
assert_file_content "$ACCOUNT/.claude.json" '{"theme":"FRESH-B"}' "spawn-4 onboarding in the folder of the account"
if [[ -e "$FAKE_HOME/.claude.json" ]]; then
    echo "FAIL — spawn-4: the note is in HOME, where claude-code does not look" >&2
    exit 1
fi
echo "✓ spawn-4: the note is where claude-code reads it."

# ─── No secrets case ─────────────────────────────────────────────────
# Ensure the entrypoint is silent + doesn't error when the secret
# files are missing.
rm -f "$FAKE_SECRETS/gemini-creds" "$FAKE_SECRETS/claude-onboarding"
rm -rf "$FAKE_HOME/.claude" "$FAKE_HOME/.gemini"
mkdir -p "$FAKE_HOME/.claude"
run_entrypoint
if [[ -e "$FAKE_HOME/.gemini" || -e "$FAKE_HOME/.claude.json" ]]; then
    echo "FAIL — empty-secrets: unexpected files materialised in HOME" >&2
    exit 1
fi
echo "✓ empty-secrets: no spurious files when /run/secrets/ is empty."

echo
echo "✓ agent-entrypoint.sh refresh-on-every-spawn behaviour intact (#254)."
