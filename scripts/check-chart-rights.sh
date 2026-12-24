#!/usr/bin/env bash
# The Helm chart gives the daemon's Pod no rights in the cluster unless somebody
# asks for them. Agents that run beside the daemon in that Pod could use them.
set -euo pipefail
cd "$(dirname "$0")/.."

roles() {
	helm template chepherd deploy/chart "$@" | { grep -E '^kind: (Cluster)?Role(Binding)?$' || true; }
}

by_default=$(roles)
if [ -n "$by_default" ]; then
	printf 'FAIL: the chart gives rights in the cluster by default:\n%s\n' "$by_default"
	exit 1
fi

# The switch still works, so the check above looks for the right thing.
asked=$(roles --set rbac.agentSpawn=true)
if [ "$asked" != $'kind: Role\nkind: RoleBinding' ]; then
	printf 'FAIL: rbac.agentSpawn=true gives:\n%s\n' "$asked"
	exit 1
fi

echo "OK: the chart gives rights in the cluster only with rbac.agentSpawn=true"
