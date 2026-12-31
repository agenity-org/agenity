# Goes back to the version that was on the cluster before the last one.
set -euo pipefail

helm rollback "$RELEASE" --namespace "$NAMESPACE" --wait --timeout 8m
helm history "$RELEASE" --namespace "$NAMESPACE" --max 5
