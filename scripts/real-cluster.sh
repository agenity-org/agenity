#!/usr/bin/env bash
# Agents in a real Kubernetes: a cluster of three computers in containers (kind), with a real
# kubelet, real limits of memory and a real network. It builds the images of this folder, installs
# the chart as a person would, and shows one thing after the other with agents in Pods. The tests
# in Go show the same without a cluster, against a stand-in.
#
# Anybody can run it. It needs docker or podman, kind, kubectl, helm, curl and jq, 12 GB of memory
# and 20 GB on the disk, and no account and no key: the model is scripts/real-cluster/model.mjs.
# It takes its cluster and its images away again. With KEEP=1 they stay, to look around.
set -euo pipefail
cd "$(dirname "$0")/.."

name="agenity-real-cluster"
ns=agents
agenity="agenity-chepherd"                   # as the chart calls it, and its Pod is number 0
node=kindest/node:v1.37.0@sha256:a1ed56cfb0e7b93589bdf97c8cd566405a265939e3620fc4f5de89adff580ae5
gitea=$(sed -n 's/^[[:space:]]*giteaVersion *= "\(.*\)".*/\1/p' internal/runtime/embedded_gitea.go)
house=$name-worker                           # here are Agenity, the Git server and the model
image=localhost/$name                        # /agenity:here and /agents:here
points=(1 2)

work=$(mktemp -d)
export KUBECONFIG=$work/kubeconfig
token='' door='' way='' point='' seen=0
rows=()

# ---- what is said, and the end

step() { printf '\n== %s\n' "$*"; }
say() { printf '   %s\n' "$*"; }
fail() {
  printf '\nNOT RIGHT%s: %s\n' "${point:+ (point $point)}" "$*" >&2
  exit 1
}

# begin <point> <what it is about>, then seen <what was seen> at its end.
begin() {
  point=$1 about=$2 since=$SECONDS
  step "$1. $2"
}
seen() {
  seen=$((seen + 1))
  rows+=("| $point. $about | $* | $((SECONDS - since)) s |")
  printf 'SEEN %s: %s (%s s)\n' "$point" "$*" "$((SECONDS - since))"
  point=''
}

trouble() {
  echo "-- the computers and the Pods"
  kubectl get nodes,pods --all-namespaces -o wide
  echo "-- the last events"
  k get events --sort-by=.lastTimestamp | tail -40
  echo "-- the agents, as the page shows them"
  api GET sessions | jq -c '.sessions[] | {name, live, where, far, note, coming_back}'
  local who
  for who in ada ben; do
    echo "-- the chat of $who"
    api GET "chats/$who/messages" | jq -c '.messages[-8:][] | {at, by_person, kind, body: .body[:400]}'
  done
  echo "-- the end of Agenity's log"
  k logs "$agenity-0" --tail 60
  echo "-- the end of the log of the program that creates Pods"
  k logs "deploy/$agenity-pods" --tail 40
  echo "-- what the model did last"
  k logs model --tail 30 | cut -c1-600
  for who in $(k get pods -l app.kubernetes.io/component=agent-pod -o name); do
    echo "-- the end of the log of $who"
    k logs "$who" --tail 20
  done
}

end() {
  local code=$? row
  trap - EXIT
  [ "$code" = 0 ] || [ ! -s "$KUBECONFIG" ] || trouble 2>&1 || true
  {
    echo
    echo "## Agents in a real cluster: seen $seen of ${#points[@]}"
    echo
    echo "| What | Seen | Time |"
    echo "|---|---|---|"
    for row in "${rows[@]}"; do echo "$row"; done
    [ -z "$point" ] || echo "| $point. $about | **not seen** | |"
    echo
    echo "All of it: $((SECONDS / 60)) min $((SECONDS % 60)) s"
  } | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
  [ "$code" != 0 ] || [ "$seen" = "${#points[@]}" ] || code=1
  # shellcheck disable=SC2046 # one word for each job
  kill $(jobs -p) 2> /dev/null || true
  if [ -z "${KEEP:-}" ]; then
    kind delete cluster --name "$name" > /dev/null 2>&1 || true
    "$engine" rmi -f "$image/agenity:here" "$image/agents:here" > /dev/null 2>&1 || true
    rm -rf "$work"
  else
    echo "The cluster stays: export KUBECONFIG=$KUBECONFIG. Take it away with: kind delete cluster --name $name"
  fi
  exit "$code"
}

# within <seconds> <what comes> <command...> tries the command until it succeeds.
within() {
  local until=$((SECONDS + $1)) limit=$1 what=$2
  shift 2
  until "$@" > /dev/null 2>&1; do
    [ "$SECONDS" -lt "$until" ] || fail "$what: not within $limit seconds"
    sleep 1
  done
}

# ---- the cluster and Agenity

k() { kubectl --namespace "$ns" "$@"; }

# open makes a way from here to the page, as a person without an address for it does, and makes it
# again when the Pod of Agenity is another one.
open() {
  [ -z "$way" ] || { kill "$way" && wait "$way"; } 2> /dev/null || true
  : > "$work/way"
  k port-forward "service/$agenity" :80 > "$work/way" 2>&1 &
  way=$!
  within 60 "a way to Agenity" grep -q '^Forwarding from 127' "$work/way"
  door=$(sed -n 's/^Forwarding from \(127[^ ]*\) .*/http:\/\/\1/p' "$work/way")
  within 60 "an answer of Agenity" curl -fsS "$door/healthz"
}

# api <method> <path> [JSON] asks Agenity as the page does. What is secret stands on no command line.
api() {
  local body=()
  [ $# -lt 3 ] || body=(--data-binary "@$work/body")
  [ $# -lt 3 ] || printf '%s' "$3" > "$work/body"
  curl -sS --fail-with-body --max-time 120 -X "$1" "${body[@]}" "$door/api/v1/$2" \
    -K <(printf 'header = "Authorization: Bearer %s"\n' "$token")
}
# does <method> <path> <JSON>: the same, and it has to be taken.
does() { api "$@" > "$work/answer" || fail "Agenity does not take $1 $2: $(cat "$work/answer")"; }

# starts <agent> [more JSON]: an agent on OpenCode, in the cluster.
starts() {
  does POST sessions "$(jq -nc --arg n "$1" --argjson more "${2:-{\}}" \
    '{name: $n, agent: "opencode", team: ("of-" + $n), place: "kubernetes", stat_sheet: {model_tier: "own-lab/stand-in"}} + $more')"
}
row() { api GET sessions | jq -ce --arg n "$1" '.sessions[] | select(.name == $n)'; }
works() { row "$1" | jq -e 'select(.where == "kubernetes" and .far.state == "runs")'; }

# pod <agent> is its Pod, not one that is on its way out.
pod() {
  k get pods -l app.kubernetes.io/component=agent-pod -o json |
    jq -ce --arg n "$1" '.items[] | select(.metadata.annotations["agenity.org/name"] == $n and .metadata.deletionTimestamp == null)'
}
# same <uid> <agent>, another <uid> <agent>: whether its Pod is that one, or a new one that runs.
same() { [ "$(pod "$2" | jq -r .metadata.uid)" = "$1" ]; }
another() { pod "$2" | jq -e --arg u "$1" 'select(.metadata.uid != $u and .status.phase == "Running")'; }
# calm <Pod as JSON>: which one it is, and how often its containers began again.
calm() { jq -c '[.metadata.uid, [.status.containerStatuses[].restartCount]]'; }
ourselves() { k get pods -o json | jq -c '[.items[] | select(.metadata.labels["app.kubernetes.io/component"] != "agent-pod") | [.metadata.name, .metadata.uid, .status.containerStatuses[].restartCount]] | sort'; }

# asks <agent> <word> <line>... : a message of the person. The answer begins with the word.
asks() {
  local who=$1 word=$2
  shift 2
  does POST "chats/$who/messages" "$(jq -nc '$ARGS.positional | join("\n") | {body: .}' --args "word: $word" "$@")"
}
answers() {
  api GET "chats/$1/messages" |
    jq -r --arg w "$2: " '.messages[] | select(.by_person | not) | .body | split("\n")[] | select(startswith($w)) | ltrimstr($w)'
}
answered() { answers "$1" "$2" | grep -q .; }
# answer <agent> <word> <seconds> waits for it, and there is one and no second.
answer() {
  within "$3" "the answer of $1 to \"$2\"" answered "$1" "$2"
  local all
  all=$(answers "$1" "$2")
  [ "$(wc -l <<< "$all")" = 1 ] || fail "$1 has answered \"$2\" more than once: $all"
  printf '%s' "$all"
}

# told <words> is how many lines of the person's inbox have these words.
told() { api GET inbox | jq --arg w "$1" '[.inbox[] | select(.body | contains($w))] | length'; }

# ended <uid> is how the container of a Pod ended, from what the cluster said while it was there.
ended() {
  jq -c --arg u "$1" 'select(.object.metadata.uid == $u) | .object.status.containerStatuses[]?.state.terminated | select(.)' \
    "$work/pods" 2> /dev/null | tail -1
}
has_ended() { ended "$1" | grep -q .; }

# ---- before anything is made

for tool in kind kubectl helm curl jq; do
  command -v "$tool" > /dev/null || fail "this needs $tool"
done
engine=$(command -v docker || command -v podman) || fail "this needs docker or podman"
if "$engine" --version | grep -qi podman; then export KIND_EXPERIMENTAL_PROVIDER=podman; fi
if kind get clusters 2> /dev/null | grep -qx "$name"; then fail "there is a cluster $name already"; fi
trap end EXIT

step "The images of this folder, and a cluster of three computers"
"$engine" --version
kind version
cat > "$work/kind.yaml" << END
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
  - {role: control-plane, image: "$node"}
  - {role: worker, image: "$node"}
  - {role: worker, image: "$node"}
END

# timed <what> <command...> writes what it says to a file, and how long it took.
timed() {
  local what=$1 from=$SECONDS
  shift
  "$@" > "$work/$what.log" 2>&1 || { tail -40 "$work/$what.log"; echo "NOT RIGHT: $what"; return 1; }
  say "$what: $((SECONDS - from)) s"
}
build() {
  timed "the image $1 is built" "$engine" build -t "$image/$1:here" -f "$2" .
  timed "the image $1 is packed" "$engine" save -o "$work/$1.tar" "$image/$1:here"
}
load() {
  timed "the image $1 is on $2" kind load image-archive "$work/$1.tar" --name "$name" --nodes "$2"
  rm "$work/$1.tar"
}
timed "the cluster is there" kind create cluster --name "$name" --config "$work/kind.yaml" --wait 180s & cluster=$!
build agenity Containerfile & first=$!
build agents Dockerfile.agent & second=$!
wait "$cluster"
wait "$first"
load agenity "$house" & first=$!
wait "$second"
load agents "$house,${house}2"
wait "$first"
df -h "$work" | tail -1

step "Agenity from its chart, a Git server and a model"
kubectl create namespace "$ns"
key=made-up-$RANDOM$RANDOM
k create configmap model --from-file=scripts/real-cluster/model.mjs
k apply -f - << END
apiVersion: v1
kind: Pod
metadata: {name: model, labels: {is: model}}
spec:
  nodeSelector: {kubernetes.io/hostname: $house}
  containers:
    - name: model
      image: $image/agents:here
      command: [node, /model/model.mjs]
      env: [{name: KEY, value: $key}, {name: PORT, value: "9000"}]
      volumeMounts: [{name: model, mountPath: /model}]
  volumes: [{name: model, configMap: {name: model}}]
---
apiVersion: v1
kind: Service
metadata: {name: model}
spec: {selector: {is: model}, ports: [{port: 9000}]}
---
apiVersion: v1
kind: Pod
metadata: {name: git, labels: {is: git}}
spec:
  nodeSelector: {kubernetes.io/hostname: $house}
  containers:
    - name: git
      image: docker.io/gitea/gitea:$gitea-rootless
      env:
        - {name: GITEA__security__INSTALL_LOCK, value: "true"}
        - {name: GITEA__server__ROOT_URL, value: "http://git.$ns.svc:3000/"}
        - {name: GITEA__server__OFFLINE_MODE, value: "true"}
        - {name: GITEA__database__DB_TYPE, value: sqlite3}
      readinessProbe: {httpGet: {path: /api/v1/version, port: 3000}, periodSeconds: 2}
---
apiVersion: v1
kind: Service
metadata: {name: git}
spec: {selector: {is: git}, ports: [{port: 3000}]}
END
from=$SECONDS
helm install agenity deploy/chart --namespace "$ns" --wait --timeout 4m \
  --set "image.repository=$image/agenity,image.tag=here" \
  --set "elsewhere.kubernetes.enabled=true" \
  --set "elsewhere.kubernetes.image.repository=$image/agents,elsewhere.kubernetes.image.tag=here" \
  --set "nodeSelector.kubernetes\.io/hostname=$house" | grep STATUS
say "the chart is installed and ready: $((SECONDS - from)) s"
k get pods --watch --output-watch-events -o json > "$work/pods" 2> /dev/null &
open
token=$(k exec "$agenity-0" -c chepherd -- cat /home/chepherd/.local/state/chepherd-v05/auth.printed)
[ -n "$token" ] || fail "there is no token for the page"

# What a person does on the page at the beginning: a Git account, models, and where agents run.
k wait --for=condition=Ready pod/git pod/model --timeout=180s
k exec git -- gitea admin user create --username ada --email ada@example.org \
  --random-password --must-change-password=false > /dev/null
does POST git-providers "$(k exec git -- gitea admin user generate-access-token --username ada --token-name agenity --raw \
  --scopes read:user,read:organization,write:repository,write:issue,write:user | tail -1 |
  jq -Rc --arg a "http://git.$ns.svc:3000" '{kind: "gitea", repo_url: $a, token: .}')"
account=$(jq -r .id "$work/answer")
does POST setup/models "$(jq -nc --arg a "http://model.$ns.svc:9000/v1" --arg k "$key" '{name: "Lab", address: $a, key: $k, model: "stand-in"}')"
does PUT setup '{"places": ["kubernetes"], "finished": true}'
does POST repositories "$(jq -nc --arg a "$account" '{account: $a, name: "bakery", private: true}')"
kubectl cordon "$house" > /dev/null # the agents begin on the other computer

# ---- the points

point_1() {
  begin 1 "An agent begins in a Pod of its own, answers, and its row says where it runs"
  local who here says
  starts ada "$(jq -nc --arg a "$account" --arg u "http://git.$ns.svc:3000/ada/bakery.git" '{provider_id: $a, clone_url: $u}')"
  starts ben
  for who in ada ben; do
    within 120 "$who runs in a Pod" works "$who"
    here=$(pod "$who" | jq -r .metadata.name)
    say "$(row "$who" | jq -r '"\(.name): \(.far.place), \(.far.says)"') $(k get pod "$here" -o jsonpath='{.metadata.name} on {.spec.nodeName}')"
  done
  # ada has a repository, and pushes. ben has none.
  # shellcheck disable=SC2016 # it runs there
  asks ada first 'run: echo flour > list.txt && git add list.txt && git commit -qm "What we need" && git push -q && echo "says $(hostname)"'
  # shellcheck disable=SC2016
  asks ben first 'run: echo oven > ~/tools.txt; echo "says $(hostname)"'
  for who in ada ben; do
    says=$(answer "$who" first 90)
    [ "$says" = "$(pod "$who" | jq -r .metadata.name)" ] || fail "$who does not answer from its Pod: $says"
    row "$who" | jq -e '.far.place == "Kubernetes"' > /dev/null || fail "the row of $who does not say where it runs: $(row "$who")"
  done
  seen "both agents answer from Pods of their own, one with a repository and one without, and both rows say Kubernetes"
}

point_2() {
  begin 2 "A step needs more memory than the Pod has"
  local pod_ada pod_ben us how at says steps begun finished more why
  pod_ada=$(pod ada | jq -r .metadata.uid) pod_ben=$(pod ben | calm) us=$(ourselves)
  # ben is in the middle of a long step when it happens.
  # shellcheck disable=SC2016
  asks ben long 'run: date +%s >> ~/steps; sleep 60; date +%s >> ~/steps; echo "says $(tr "\n" " " < ~/steps)"'
  # shellcheck disable=SC2016
  within 60 "ben begins its step" k exec "$(pod ben | jq -r .metadata.name)" -- sh -c 'test -s ~/steps'
  # shellcheck disable=SC2016
  asks ada big 'run: python3 -c "print(len(b\"x\" * (5 << 30)))"' \
    'smaller: echo "says $(python3 -c "print(len(b\"x\" * (5 << 20)))") and $(cat list.txt)"'
  within 60 "the cluster ends the Pod of ada" has_ended "$pod_ada"
  how=$(ended "$pod_ada")
  say "the cluster: $how"
  [ "$(jq -r .reason <<< "$how")" = OOMKilled ] || fail "it did not end for its memory"
  within 90 "a new Pod for ada comes by itself" another "$pod_ada" ada
  why="Its last step needed more memory than its container has (4 GB)."
  says=$(answer ada big 120)
  say "ada: $says"
  [ "$says" = "I read why: $why 5242880 and flour" ] || fail "ada does not know why, has not what it pushed, or has not ended its work"
  [ "$(told "$why")" = 1 ] || fail "the person reads the reason $(told "$why") times: $(api GET inbox)"
  say "the person: $(api GET inbox | jq -r --arg w "$why" '.inbox[] | select(.body | contains($w)) | .body')"
  steps=$(answer ben long 90)
  say "ben: $steps"
  at=$(jq '.finishedAt | fromdate' <<< "$how")
  read -r begun finished more <<< "$steps"
  { [ -z "$more" ] && [ "$begun" -le "$at" ] && [ "$at" -le "$finished" ]; } || fail "the step of ben did not go on over it, once"
  [ "$(pod ben | calm)" = "$pod_ben" ] || fail "ben has another Pod"
  [ "$(ourselves)" = "$us" ] || fail "a Pod of Agenity began again: $us, now $(ourselves)"
  seen "OOMKilled, a new Pod by itself, the work is ended, and the person reads: $why Nobody else noticed"
}

for one in "${points[@]}"; do "point_$one"; done
