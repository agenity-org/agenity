# Lays a version onto a Kubernetes cluster with Helm. When it does not get ready, Helm itself goes back to the one before.
set -euo pipefail

helm upgrade "$RELEASE" "$WORK/$CHART" --install --namespace "$NAMESPACE" --reset-then-reuse-values \
  --set-string "$VERSION_VALUE=$APP_VERSION" --rollback-on-failure --timeout 8m
helm history "$RELEASE" --namespace "$NAMESPACE" --max 5
