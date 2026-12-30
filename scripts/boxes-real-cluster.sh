#!/usr/bin/env bash
# Runs the tests of the boxes of the checks (docs/adr/0039) in a real cluster, in place of the
# stand-in of internal/pods/podstest: the chart is installed, and the tests run in the Pod of Agenity,
# with its token, its address and its place in the rules of the network. They prove that no round
# reaches the API of the cluster, a name server, the tools of Agenity or the internet, that memory and
# disk are held, and that nothing the change tries is believed.
#
# It makes a cluster of its own (kind) and takes it away again. It needs docker, kind, kubectl, helm
# and Go. The network of kind holds a NetworkPolicy.
set -euo pipefail
cd "$(dirname "$0")/.."

name=agenity-boxes
image=agenity-box-test:1
work=$(mktemp -d)
export KUBECONFIG=$work/kubeconfig
trap 'kind delete cluster --name "$name" >/dev/null 2>&1 || true; docker image rm --force "$image" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

CGO_ENABLED=0 go build -o "$work/agenity" .
CGO_ENABLED=0 go test -c -o "$work/delivery.test" ./internal/delivery
cat >"$work/mise" <<'EOF'
#!/bin/sh
case $1 in install) [ ! -f tasks/install ] || exec sh tasks/install ;; run) exec sh "tasks/$2" ;; esac
EOF
chmod 755 "$work/mise"
cat >"$work/Dockerfile" <<'EOF'
FROM docker.io/library/ubuntu:22.04
RUN apt-get update && apt-get install -y --no-install-recommends git curl ca-certificates mount && rm -rf /var/lib/apt/lists/*
COPY agenity mise delivery.test /usr/local/bin/
RUN useradd -m -u 1000 -s /bin/bash agent && su agent -c 'mkdir -p ~/.claude'
USER agent
WORKDIR /home/agent
LABEL org.agenity.box=1
ENTRYPOINT ["/usr/local/bin/agenity"]
EOF
docker build --quiet -t "$image" "$work" >/dev/null

kind create cluster --name "$name" --wait 120s
kind load docker-image "$image" --name "$name"
kubectl create namespace agents
kubectl label namespace agents pod-security.kubernetes.io/enforce=restricted
helm template agents deploy/chart --namespace agents \
  --set image.repository="${image%:*}" --set-string image.tag="${image#*:}" --set image.pullPolicy=IfNotPresent \
  --set elsewhere.kubernetes.enabled=true --set elsewhere.kubernetes.image.repository="${image%:*}" \
  --set podSecurityContext.seccompProfile.type=RuntimeDefault >"$work/chart.yaml"
# The tests take the place of Agenity in its own Pod, so what they call and who may call them is as
# it is there. Everything else is the chart as it stands.
cat >"$work/kustomization.yaml" <<'EOF'
resources: [chart.yaml]
patches:
  - target: {kind: StatefulSet}
    patch: |
      - {op: add, path: /spec/template/spec/containers/0/command, value: ["sleep", "infinity"]}
      - {op: remove, path: /spec/template/spec/containers/0/args}
      - {op: remove, path: /spec/template/spec/containers/0/livenessProbe}
      - {op: remove, path: /spec/template/spec/containers/0/readinessProbe}
EOF
kubectl apply --namespace agents --kustomize "$work"
kubectl rollout status --namespace agents deployment/agents-chepherd-pods --timeout=180s
kubectl rollout status --namespace agents statefulset/agents-chepherd --timeout=180s

# What the chart has set for Agenity is what the tests take: the address of the program that starts
# Pods, the token for it, and the address of this Pod.
kubectl exec --namespace agents agents-chepherd-0 -- sh -c '
  mkdir -p /tmp/tests && cd /tmp/tests &&
  AGENITY_TEST_CLUSTER=$AGENITY_PODS_URL exec delivery.test -test.v -test.timeout 25m -test.run \
    "^(TestEachRoundHasAPodOfItsOwn|TestAPodHasNoKeyAndNoWayOut|TestNobodyBelievesTheChange|TestTheChangeReadsNothingOfOurPrograms|TestABoxReachesOnlyTheHostsOfItsList|TestABoxHasLimits)\$"' | tee "$work/log"
# A test that is skipped proves nothing.
if grep -q -- '^ *--- SKIP' "$work/log" || [ "$(grep -c -- '^--- PASS' "$work/log")" != 6 ]; then
  echo "not all six tests ran" >&2
  kubectl get pods,events --namespace agents >&2 || true
  exit 1
fi
if [ -n "$(kubectl get pods --namespace agents --selector agenity.org/runs=job --output name)" ]; then
  echo "a Pod of a round is left" >&2
  exit 1
fi
