#!/usr/bin/env bash
# Agents, and the checks of what they push, in a real Kubernetes: a cluster of three computers in
# containers (kind), with a real kubelet, real limits of memory and a real network. It builds the
# images of this folder, installs the chart as a person would, and shows one point after the other.
# The tests in Go show the same without a cluster, against a stand-in.
#
# Anybody can run it. It needs docker or podman, kind, kubectl, helm, curl and jq, 12 GB of memory
# and 25 GB on the disk, and no account and no key: the model is scripts/real-cluster/model.mjs.
# It takes its cluster and its images away again. With KEEP=1 they stay, to look around. POINTS="1 5"
# shows these only. 1 to 6 are the agents, and need the first one, because there they begin. 7 to 10 are
# the checks, and need no other. 11 and 12 are what goes along with an agent, and need the first one too.
# 12 is not among them by itself: for it both images get a stand-in for Claude Code
# (scripts/real-cluster/claude.Dockerfile), and in point 6 the real one asks for a sign-in.
# 13 is a cluster that calls an Agenity somewhere else. 15 is what an agent tries before it pushes, and needs no other.
# 16 is a service that a person connects while the network around Agenity is closed (docs/adr/0091), and that no agent runs
# beside Agenity then (docs/adr/0094). It needs no other and comes last but one, because both stay so after it, and it needs
# openssl. 17 are agents on two makers of models in such a network (docs/adr/0092): the real Codex and the real Claude Code, and
# made-up makers. It needs 16, whose way out it takes, and does not go with 12.
# 14 is the same with the real GitHub, and only runs when POINTS names it: it needs gh, a GITHUB_TOKEN that
# may write into GITHUB_REPOSITORY, and GITHUB_RUN_ID, a number for the names of the two branches that it makes.
# scripts/real-cluster/branches-away.sh takes these away again.
set -euo pipefail
cd "$(dirname "$0")/.."

name="agenity-real-cluster"
ns=agents
agenity="agenity-chepherd"                   # as the chart calls it, and its Pod is number 0
node=kindest/node:v1.37.0@sha256:a1ed56cfb0e7b93589bdf97c8cd566405a265939e3620fc4f5de89adff580ae5
nodejs=docker.io/library/node:22-alpine@sha256:83d923b3c7447fd998cbada9d918d67f64efc7375a104f4ce681f0e8cd496400
gitea=$(sed -n 's/^[[:space:]]*giteaVersion *= "\(.*\)".*/\1/p' internal/runtime/embedded_gitea.go)
house=$name-worker                           # here are Agenity, the Git server and the model
away=${name}-worker2                         # here the agents begin, and it is cut off at the end
image=localhost/$name                        # /agenity:here and /agents:here
outside=$name-outside                        # a network without a way into the cluster, and what is in it
read -ra points <<< "${POINTS:-1 2 3 4 5 6 7 8 9 10 11 13 15 16 17}"
GITHUB_TOKEN=${GITHUB_TOKEN:-}
export -n GITHUB_TOKEN                       # no program gets it that is not named in point 14

work=$(mktemp -d)
export KUBECONFIG=$work/kubeconfig
page=$work/door                              # where the page is that api asks
token='' point='' about='' since=0
seed=$RANDOM$RANDOM                          # for what an agent learns, see there
touch "$work/rows"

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
  printf '| %s. %s | %s | %s s |\n' "$point" "$about" "$*" "$((SECONDS - since))" >> "$work/rows"
  touch "$work/seen-$point"
  printf 'SEEN %s: %s (%s s)\n' "$point" "$*" "$((SECONDS - since))"
}

trouble() {
  local who
  echo "-- the last answer that this script got"
  tail -c 1500 "$work/answer"
  echo
  echo "-- the computers and the Pods"
  kubectl get nodes -o wide
  k get pods -o wide
  echo "-- the last events"
  k get events --sort-by=.lastTimestamp | tail -25 | cut -c1-400
  echo "-- the agents, as the page shows them"
  api GET sessions | jq -c '.sessions[] | {name, live, exited, where, far, note, coming_back}'
  api GET chats | jq -c '.chats[] | {name, state, why}'
  echo "-- the last checks"
  api GET rounds | jq -c '.where, .rounds[:4][]'
  k get pods -l agenity.org/runs=job -o json | jq -c '.items[] | {name: .metadata.name, status}'
  for who in $(api GET sessions | jq -r '.sessions[].name'); do
    echo "-- the chat of $who"
    api GET "chats/$who/messages" | jq -c '.messages[-8:][] | {at, by_person, kind, body: .body[:400]}'
  done
  echo "-- the end of what the person can read"
  api GET transcript | jq -c '.messages | unique_by(.id) | sort_by(.created_at)[-6:][] | {created_at, author, body: .body[:400]}'
  echo "-- the end of Agenity's log"
  k logs "$agenity-0" --tail 200 | grep -vE 'alive sessions|streamable notification|initialize|server/discover|tools/list' | tail -40 | cut -c1-400
  echo "-- the end of the log of the program that creates Pods"
  k logs "deploy/$agenity-pods" --tail 20
  echo "-- what the model did last"
  k logs model --tail 16 | cut -c1-400
  echo "-- how containers ended"
  jq -c '.object | select(.kind == "Pod") | .metadata.name as $n | .status.containerStatuses[]?.state.terminated | select(.) | {name: $n, reason, exitCode, startedAt, finishedAt, message}' "$work/pods" | sort -u | tail -8
  echo "-- the rules of the network"
  k get networkpolicy
  for who in $(k get pods -l app.kubernetes.io/component=agent-pod -o name); do
    echo "-- the end of the log of $who"
    k logs "$who" --tail 10
  done
  [ "$1" -lt 16 ] || { trouble_way_out; return; }
  [ "$1" -lt 13 ] || (trouble_outside)
}
trouble_outside() {
  local who
  outside_door
  echo "-- the Agenity outside: its clusters and its last checks"
  api GET clusters | jq -c '.clusters[]'
  api GET rounds | jq -c '.where, .rounds[:4][]'
  echo "-- what the command has installed"
  tail -5 "$work/typed"
  kubectl --namespace agenity get pods -o wide
  kubectl --namespace agenity get events --sort-by=.lastTimestamp | tail -15 | cut -c1-400
  kubectl --namespace agenity logs -l app.kubernetes.io/name=agenity-pods --tail 30 --all-containers
  for who in agenity github way; do
    echo "-- the end of the log of $outside-$who"
    "$engine" logs --tail 40 "$outside-$who" 2>&1 | cut -c1-400
  done
}

# tidy takes away what a point has left that came to no end, for the next one.
tidy() {
  local who
  net D
  there systemctl start kubelet
  k delete networkpolicy shut in-the-way closed --ignore-not-found
  [ ! -s "$work/role.json" ] || k replace -f "$work/role.json"
  for who in cleo dan dora eve finn gus hal ida jon; do ! row "$who" || api DELETE "sessions/$who?anyway=true"; done
  [ "$1" -lt 13 ] || { line_cut D; take_outside; }
  [ "$1" -ge 7 ] || return 0
  k delete deployment full --ignore-not-found
  aside "$image/aside:here" "$image/agents:here"
  kubectl uncordon "$house" "$away"
  api PUT rounds/settings '{}'
}

end() {
  local code=$? one all=0
  trap - EXIT
  for one in "${points[@]}"; do [ ! -e "$work/seen-$one" ] || all=$((all + 1)); done
  {
    echo
    echo "## In a real cluster: seen $all of ${#points[@]}"
    echo
    echo "| What | Seen | Time |"
    echo "|---|---|---|"
    cat "$work/rows"
    echo
    echo "All of it: $((SECONDS / 60)) min $((SECONDS % 60)) s"
  } | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
  [ "$all" = "${#points[@]}" ] || code=1
  # shellcheck disable=SC2046 # one word for each job
  kill $(jobs -p) 2> /dev/null || true
  [ ! -s "$work/way" ] || kill "$(cat "$work/way")" 2> /dev/null || true
  if [ -z "${KEEP:-}" ]; then
    kind delete cluster --name "$name" > /dev/null 2>&1 || true
    take_outside > /dev/null 2>&1 || true
    "$engine" rmi -f "$image/agenity:here" "$image/agents:here" "$image/outside:here" > /dev/null 2>&1 || true
    rm -rf "$work"
  else
    echo "The cluster stays: export KUBECONFIG=$KUBECONFIG. Take it away with: kind delete cluster --name $name"
    echo "So does what is outside it, when point 13, 14, 16 or 17 ran: the containers and the networks $outside*"
  fi
  exit "$code"
}

take_outside() {
  "$engine" rm -f "$outside-agenity" "$outside-github" "$outside-way" "$outside-tools" "$outside-makers"
  "$engine" network disconnect "$outside-internet" "$house"
  "$engine" network rm "$outside"
  "$engine" network rm "$outside-internet"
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
no() { ! "$@"; }

# ---- the cluster and Agenity

k() { kubectl --namespace "$ns" "$@"; }

# open makes a way from here to the page, as a person without an address for it does, and makes it
# again when the Pod of Agenity is another one.
open() {
  [ ! -s "$work/way" ] || kill "$(cat "$work/way")" 2> /dev/null || true
  : > "$work/says"
  k port-forward "service/$agenity" :80 > "$work/says" 2>&1 &
  echo $! > "$work/way"
  within 60 "a way to Agenity" grep -q '^Forwarding from 127' "$work/says"
  sed -n 's/^Forwarding from \(127[^ ]*\) .*/http:\/\/\1/p' "$work/says" > "$page"
  within 60 "an answer of Agenity" answers_us
}
answers_us() { curl -fsS --max-time 5 "$(cat "$page")/healthz"; }

# api <method> <path> [JSON] asks Agenity as the page does. What is secret stands on no command line.
api() {
  local body=()
  [ $# -lt 3 ] || body=(--data-binary "@$work/body")
  [ $# -lt 3 ] || printf '%s' "$3" > "$work/body"
  curl -sS --fail-with-body --max-time 120 -X "$1" "${body[@]}" "$(cat "$page")/api/v1/$2" \
    -K <(printf 'header = "Authorization: Bearer %s"\n' "$token")
}
# does <method> <path> [JSON]: the same, and it has to be taken.
does() { api "$@" > "$work/answer" || fail "Agenity does not take $1 $2: $(cat "$work/answer")"; }

# starts <agent> [more JSON]: an agent on OpenCode, in the cluster.
starts() {
  does POST sessions "$(jq -nc --arg n "$1" --argjson more "${2:-null}" \
    '{name: $n, agent: "opencode", team: ("of-" + $n), place: "kubernetes", stat_sheet: {model_tier: "own-lab/stand-in"}} + ($more // {})')"
}
row() { api GET sessions | jq -ce --arg n "$1" '.sessions[] | select(.name == $n)'; }
lives() { row "$1" | jq -e .live; }
works() { row "$1" | jq -e 'select(.where == "kubernetes" and .far.state == "runs")'; }
asks_sign_in() { row "$1" | jq -e '.live and .far.state == "sign_in"'; }
# on_page <agent> is what the page says of an agent that does not run.
on_page() {
  api GET chats | jq -r --arg n "$1" '.chats[] | select(.name == $n) | .why // empty'
  api GET sessions | jq -r --arg n "$1" '.sessions[] | select(.name == $n) | (.coming_back.reason, .far.says) // empty'
}
page_says() { on_page "$1" | grep -F "$2"; }
page_says_just() { on_page "$1" | grep -Fx "$2"; } # and no word more

# pod <agent> is its Pod, not one that is on its way out.
pod() {
  k get pods -l app.kubernetes.io/component=agent-pod -o json |
    jq -ce --arg n "-$1" '.items[] | select((.metadata.annotations["agenity.org/name"] | endswith($n)) and .metadata.deletionTimestamp == null)'
}
uid() { pod "$1" | jq -r .metadata.uid; }
on() { pod "$1" | jq -r .spec.nodeName; }
order_of() { pod "$1" | jq -r '.metadata.labels["agenity.org/order"]'; }
all_pods() { k get pods -l app.kubernetes.io/component=agent-pod -o json | jq -S '[.items[].metadata.uid] | sort'; }
# inside <agent> <command...> runs something in its container.
inside() {
  local at
  at=$(pod "$1" | jq -r .metadata.name)
  shift
  k exec "$at" -- "$@"
}
# another <uid> <agent>: it has a Pod that is not that one, and runs.
another() { pod "$2" | jq -e --arg u "$1" 'select(.metadata.uid != $u and .status.phase == "Running")'; }
# calm <Pod as JSON>: which one it is, and how often its containers began again.
calm() { jq -c '[.metadata.uid, [.status.containerStatuses[].restartCount]]'; }
ourselves() {
  k get pods -o json | jq -c '[.items[] | select(.metadata.labels["app.kubernetes.io/component"] != "agent-pod")
    | [.metadata.name, .metadata.uid, .status.containerStatuses[].restartCount]] | sort'
}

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

# learns <agent>: a command of its prints something that no order and no answer says, so it stands in its conversation and nowhere else.
# still_knows <agent> <word> <when>: it says it. An agent that begins a new conversation cannot.
learns() {
  asks "$1" learns "run: echo \"between us \$(echo $1 $seed | sha256sum | cut -c1-16)\"; echo \"says done\""
  [ "$(answer "$1" learns 90)" = "done" ] || fail "$1 has learned nothing"
}
still_knows() {
  local says
  asks "$1" "$2" 'knows: between us'
  says=$(answer "$1" "$2" 90)
  say "$1, $3: it was $says"
  [ "$says" = "$(echo "$1 $seed" | sha256sum | cut -c1-16)" ] || fail "$1 does not know $3 what was in its conversation: $says"
}

# tells <words> is what Agenity itself says to the person with these words. A line about an agent without a project stands
# in the feed of each project, and is one all the same.
tells() { api GET transcript | jq --arg w "$1" '[.messages[] | select(.author == "runtime" and (.body | contains($w)))] | unique_by(.id)'; }
# told <words> is how many times it says them.
told() { tells "$1" | jq length; }
# twice is what stands more than once in the chat of an agent.
twice() { api GET "chats/$1/messages" | jq -r '[.messages[].body] | group_by(.)[] | select(length > 1) | .[0]'; }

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
[[ " ${points[*]} " != *" 16 "* ]] || command -v openssl > /dev/null || fail "point 16 needs openssl"
engine=$(command -v docker || command -v podman) || fail "this needs docker or podman"
if "$engine" --version | grep -qi podman; then export KIND_EXPERIMENTAL_PROVIDER=podman; fi
if kind get clusters 2> /dev/null | grep -qx "$name"; then fail "there is a cluster $name already"; fi
trap end EXIT

step "The images of this folder, and a cluster of three computers"
"$engine" --version
kind version
# A cluster gives a computer up that is silent for some 50 seconds, and its Pods five minutes later.
# Here that are 30 seconds. All else is as the makers of Kubernetes have set it.
cat > "$work/kind.yaml" << END
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
  - {role: control-plane, image: "$node"}
  - {role: worker, image: "$node"}
  - {role: worker, image: "$node"}
kubeadmConfigPatches:
  - |
    kind: ClusterConfiguration
    apiServer:
      extraArgs:
        # Only for Pods that say nothing of it themselves: those on an account. By itself it is 300.
        default-not-ready-toleration-seconds: "30"
        default-unreachable-toleration-seconds: "30"
END

# timed <what> <command...> writes what it says to a file, and how long it took.
timed() {
  local what=$1 from=$SECONDS
  shift
  "$@" > "$work/$what.log" 2>&1 || { tail -40 "$work/$what.log"; echo "NOT RIGHT: $what"; return 1; }
  say "$what: $((SECONDS - from)) s, at $((SECONDS / 60)) min $((SECONDS % 60)) s"
}
# No scan is read here and nothing is searched by meaning, so the image goes without what that takes.
build() { timed "the image $1 is built" "$engine" build -t "$image/$1:here" --build-arg SCANS=without --build-arg MEANING=without --build-arg "VERSION=v$(sed -n 's/^version: //p' deploy/chart/Chart.yaml)" -f "$2" .; }
load() { timed "the image $1 is on $2" kind load image-archive <("$engine" save "$image/$1:here") --name "$name" --nodes "$2"; }
# brings_opencode: for points 3 and 16 the image of Agenity has OpenCode in it.
brings_opencode() {
  [[ " ${points[*]} " != *" 3 "* && " ${points[*]} " != *" 16 "* ]] ||
    timed "OpenCode is in the image agenity" "$engine" build -t "$image/agenity:here" --build-arg "IMAGE=$image/agenity:here" \
      --build-arg "VERSION=$(sed -n 's/^ARG OPENCODE_VERSION=//p' Dockerfile.agent)" -f scripts/real-cluster/opencode.Dockerfile scripts/real-cluster
}
# stands_in <image>: for point 12 it has a stand-in for Claude Code.
stands_in() {
  [[ " ${points[*]} " != *" 12 "* ]] ||
    timed "a stand-in for Claude Code is in the image $1" "$engine" build -t "$image/$1:here" --build-arg "IMAGE=$image/$1:here" -f scripts/real-cluster/claude.Dockerfile .
}
# hosts_of <maker of models> are those that its file names, the first one is asked for the model.
hosts_of() { sed -n "/^ *id: $1\$/,/hosts:/s/^ *hosts: \[\(.*\)\]\$/\1/p" connectors/*/connector.yaml | tr -d ,; }
read -ra of_codex <<< "$(hosts_of chatgpt)"
read -ra of_claude <<< "$(hosts_of claude)"
makers=("${of_codex[@]}" "${of_claude[@]}")
# trusts_makers: for point 17 the agents take our certificate for one of the makers of their models.
trusts_makers() {
  [[ " ${points[*]} " = *" 17 "* ]] || return 0
  local is=$work/makers
  mkdir "$is"
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 -subj "/CN=who signs" -keyout "$is/ca.key" -out "$is/ca.crt" 2> /dev/null
  openssl req -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -subj "/CN=the makers" -keyout "$is/site.key" 2> /dev/null |
    openssl x509 -req -CA "$is/ca.crt" -CAkey "$is/ca.key" -CAcreateserial -days 2 -out "$is/site.crt" \
      -extfile <(echo "subjectAltName=$(printf 'DNS:%s\n' "${makers[@]}" | paste -sd,)") 2> /dev/null
  timed "the agents take our makers for the real ones" "$engine" build -t "$image/agents:here" --build-arg "IMAGE=$image/agents:here" -f scripts/real-cluster/makers.Dockerfile "$is"
}
timed "the cluster is there" kind create cluster --name "$name" --config "$work/kind.yaml" --wait 180s & cluster=$!
build agenity Containerfile & ours=$!
build agents Dockerfile.agent & theirs=$!
wait "$cluster"
wait "$ours"
brings_opencode
stands_in agenity
load agenity "$house"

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
      image: $nodejs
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
# Two agents run beside Agenity for a while (point 3), which an installation has to allow. The values of the chart say that its Pod needs
# more then. Point 16 is without that.
helm install agenity deploy/chart --namespace "$ns" --wait --timeout 4m \
  --set "image.repository=$image/agenity,image.tag=here" \
  --set "elsewhere.kubernetes.enabled=true,elsewhere.kubernetes.signIns.enabled=true" \
  --set "elsewhere.kubernetes.image.repository=$image/agents,elsewhere.kubernetes.image.tag=here" \
  --set "resources.limits.memory=2Gi" \
  --set "nodeSelector.kubernetes\.io/hostname=$house" | grep STATUS
k set env "statefulset/$agenity" -c chepherd AGENITY_AGENTS_BESIDE=1 > /dev/null
k rollout status "statefulset/$agenity" --timeout=240s > /dev/null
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
wait "$theirs"
stands_in agents
trusts_makers
"$engine" save "$image/agents:here" -o "$work/agents.tar"
timed "the image agents is on both computers" kind load image-archive "$work/agents.tar" --name "$name" --nodes "$house,$away"
rm "$work/agents.tar"
kubectl cordon "$house" > /dev/null # the agents begin on the other computer

# ---- the points. The $ in the commands of an agent is for its own shell.

point_1() {
  begin 1 "An agent begins in a Pod of its own, answers, and its row says where it runs"
  local who says
  starts ada "$(jq -nc --arg a "$account" --arg u "http://git.$ns.svc:3000/ada/bakery.git" '{provider_id: $a, clone_url: $u}')"
  starts ben
  for who in ada ben; do
    within 120 "$who runs in a Pod" works "$who"
    say "$who: $(row "$who" | jq -c .far), $(pod "$who" | jq -r '"\(.metadata.name) on \(.spec.nodeName)"')"
  done
  # ada has a repository, and pushes. ben has none.
  # shellcheck disable=SC2016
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
  learns ada
  pod_ada=$(uid ada) pod_ben=$(pod ben | calm) us=$(ourselves)
  # ben is in the middle of a long step when it happens.
  # shellcheck disable=SC2016
  asks ben long 'run: date +%s >> ~/steps; sleep 40; date +%s >> ~/steps; echo "says $(tr "\n" " " < ~/steps)"'
  # shellcheck disable=SC2016
  within 60 "ben begins its step" inside ben sh -c 'test -s ~/steps'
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
  [ "$(told "$why")" = 1 ] || fail "the person reads the reason $(told "$why") times: $(api GET transcript)"
  say "the person: $(tells "$why" | jq -r '.[].body')"
  still_knows ada after-the-end "after the end of its Pod"
  steps=$(answer ben long 90)
  say "ben: $steps"
  at=$(jq '.finishedAt | fromdate' <<< "$how")
  read -r begun finished more <<< "$steps"
  { [ -z "$more" ] && [ "$begun" -le "$at" ] && [ "$at" -le "$finished" ]; } || fail "the step of ben did not go on over it, once"
  [ "$(pod ben | calm)" = "$pod_ben" ] || fail "ben has another Pod"
  [ "$(ourselves)" = "$us" ] || fail "a Pod of Agenity began again: $us, now $(ourselves)"
  seen "OOMKilled, a new Pod by itself, the work is ended in the same conversation, and the person reads once: $why Nobody else noticed"
}

# anew <uid>: Agenity has another Pod than that one, and it is ready.
anew() {
  k get pod "$agenity-0" -o json |
    jq -e --arg u "$1" 'select(.metadata.uid != $u) | .status.conditions[] | select(.type == "Ready" and .status == "True")'
}

point_3() {
  begin 3 "Agenity's own Pod goes away while agents work"
  local old at says who from
  kubectl uncordon "$house" > /dev/null
  # dan is a shell beside Agenity, without a repository.
  does POST sessions '{"name": "dan", "agent": "sovereign-shell", "team": "of-dan", "place": "here"}'
  within 30 "dan runs" lives dan
  at=$(row dan | jq -r .cwd)
  # shellcheck disable=SC2016
  k exec "$agenity-0" -c chepherd -- sh -c 'echo salt > "$0/shelf.txt"' "$at"
  # hal is on OpenCode beside Agenity: the home of its program goes with Agenity's own Pod.
  does POST sessions '{"name": "hal", "agent": "opencode", "team": "of-hal", "place": "here", "stat_sheet": {"model_tier": "own-lab/stand-in"}}'
  within 60 "hal runs" lives hal
  learns hal
  all_pods > "$work/before"
  # ada has a long step. ben ends its own while Agenity is away, and needs the model then.
  # shellcheck disable=SC2016
  asks ada during 'run: date +%s >> ~/during; sleep 40; date +%s >> ~/during; echo "says $(wc -l < ~/during) $(cat list.txt)"'
  # shellcheck disable=SC2016
  within 60 "ada begins its step" inside ada sh -c 'test -s ~/during'
  # shellcheck disable=SC2016
  asks ben away 'run: date +%s >> ~/away; sleep 6; echo "says $(wc -l < ~/away) $(cat ~/tools.txt)"'
  # shellcheck disable=SC2016
  within 60 "ben begins its step" inside ben sh -c 'test -s ~/away'
  old=$(k get pod "$agenity-0" -o jsonpath='{.metadata.uid}') from=$SECONDS
  k delete pod "$agenity-0" --wait=false > /dev/null
  within 120 "Agenity has a new Pod" anew "$old"
  open
  say "Agenity was away for $((SECONDS - from)) s"
  says=$(answer ben away 120)
  [ "$says" = "1 oven" ] || fail "ben has not gone on with its step, or its files are gone: $says"
  says=$(answer ada during 120)
  [ "$says" = "2 flour" ] || fail "ada has not gone on with its step, or its files are gone: $says"
  all_pods | diff "$work/before" - || fail "the agents have other Pods"
  for who in ada ben; do
    [ -z "$(twice "$who")" ] || fail "in the chat of $who stands twice: $(twice "$who")"
  done
  within 60 "dan runs again" lives dan
  [ "$(row dan | jq -r .cwd)" = "$at" ] || fail "dan has another folder: $(row dan)"
  [ "$(k exec "$agenity-0" -c chepherd -- cat "$at/shelf.txt")" = salt ] || fail "the file of dan is gone"
  api GET sessions/dan/changes | jq -e '[.lying[].path] | index("shelf.txt")' > /dev/null || fail "the page does not show the file of dan: $(api GET sessions/dan/changes)"
  does DELETE sessions/dan
  within 60 "hal runs again" lives hal
  still_knows hal after-agenity "after Agenity had a new Pod"
  [ -z "$(twice hal)" ] || fail "in the chat of hal stands twice: $(twice hal)"
  does DELETE sessions/hal
  seen "both agents went on in the same Pods, each did its step once and answered once, one on OpenCode beside Agenity goes on in its conversation, and the files of agents without a repository are there, in a Pod and beside Agenity"
}

# from_model <address>: what the Pod model hears there, a status or an error. answers_at: it is a status.
from_model() {
  k exec model -- env NODE_TLS_REJECT_UNAUTHORIZED=0 NODE_NO_WARNINGS=1 node -e \
    'fetch(process.argv[1], { signal: AbortSignal.timeout(4000) }).then((r) => console.log(r.status), (e) => console.log(String(e.cause ?? e)))' "$1"
}
answers_at() { from_model "$1" | grep -qE '^[0-9]{3}$'; }

point_4() {
  begin 4 "A Pod that cannot reach Agenity"
  local gone how took why git=http://git:3000/api/v1/version door=http://$agenity:9090/
  # First: the network of this cluster holds a rule at all.
  within 20 "the Git server answers another Pod" answers_at "$git"
  within 20 "Agenity answers another Pod" answers_at "$door"
  k apply -f - > /dev/null << END
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: shut}
spec: {podSelector: {matchLabels: {is: git}}, policyTypes: [Ingress]}
END
  within 30 "the network holds a rule" no answers_at "$git"
  k delete networkpolicy shut > /dev/null
  within 30 "the Git server answers again without the rule" answers_at "$git"
  say "the network holds a rule, and lets through what no rule forbids"
  # Now a rule that somebody made for Agenity, and that knows the Pods of today only.
  k apply -f - > /dev/null << END
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: in-the-way}
spec:
  podSelector: {matchLabels: {app.kubernetes.io/name: chepherd, app.kubernetes.io/instance: agenity}}
  policyTypes: [Ingress]
  ingress:
    - ports: [{port: 8080}]
    - from:
        - podSelector:
            matchExpressions:
              - {key: agenity.org/order, operator: In, values: [$(order_of ada), $(order_of ben)]}
END
  within 30 "the rule keeps another Pod from Agenity" no answers_at "$door" # else dora is faster than the rule
  starts dora
  within 60 "dora has a Pod" uid dora
  gone=$(uid dora)
  within 180 "the Pod of dora ends" has_ended "$gone"
  how=$(ended "$gone")
  say "the cluster: $how"
  took=$(jq '(.finishedAt | fromdate) - (.startedAt | fromdate)' <<< "$how")
  [ "$took" -le 120 ] || fail "it ended after $took seconds"
  why="as when a rule of the network is in the way"
  jq -e --arg w "$why" '.message | contains($w)' <<< "$how" > /dev/null || fail "its last words do not say why"
  within 30 "the page says why dora does not run" page_says dora "$why"
  say "the page: $(page_says dora "$why" | head -1)"
  { works ada && works ben; } > /dev/null || fail "the other agents have lost their line"
  k delete networkpolicy in-the-way > /dev/null
  does POST sessions/dora/start '{}'
  within 90 "dora runs when the rule is gone" works dora
  does DELETE sessions/dora
  seen "it ended after $took s, and its last words and the page say that a rule of the network is in the way. Without the rule the same agent runs"
}

# orders <method> <path> [JSON] asks the program that creates Pods as Agenity asks it, from its Pod.
orders() {
  k exec "$agenity-0" -c chepherd -- python3 -c '
import os, sys, urllib.error, urllib.request
way, path, order = (sys.argv[1:] + [""])[:3]
token = open(os.environ["AGENITY_PODS_TOKEN_FILE"]).read().strip()
ask = urllib.request.Request(os.environ["AGENITY_PODS_URL"] + "/v1/pods" + path, order.encode() or None, {"Authorization": "Bearer " + token}, method=way)
try:
    print(urllib.request.urlopen(ask, timeout=30).read().decode())
except urllib.error.HTTPError as no:
    sys.exit(no.read().decode())' "$@"
}
may() { kubectl auth can-i "$1" "$2" --namespace "$ns" --as="system:serviceaccount:$ns:$3" --quiet; }
# without <verb> <what>: the Role as the chart makes it, but for this one right.
without() {
  echo "$2 $1" >> "$work/tried"
  jq --arg v "$1" --arg r "$2" '(.rules[] | select(.resources == [$r]) | .verbs) -= [$v]' "$work/role.json" | k replace -f - > /dev/null
  within 20 "the right to $1 $2 is gone" no may "$1" "$2" "$agenity-pods"
}
as_installed() {
  k replace -f "$work/role.json" > /dev/null
  local r v
  while read -r r v; do within 20 "the right to $v $r is back" may "$v" "$r" "$agenity-pods"; done < <(in_role)
}
# refused <words> <order...>: the order is not taken, and the answer has these words.
refused() {
  local want=$1
  shift
  if orders "$@" > "$work/answer" 2>&1; then fail "it is taken without the right: $(cat "$work/answer")"; fi
  grep -qF "$want" "$work/answer" || fail "it does not say \"$want\": $(cat "$work/answer")"
  say "$(head -1 "$work/answer" | cut -c1-260)"
}
taken() { orders "$@" > "$work/answer" 2>&1 || fail "with all rights it is not taken: $(cat "$work/answer")"; }
# in_role and rights_of <account>: a line "<what> <verb>" for each right, as the chart has it and as the
# cluster itself says it.
in_role() { jq -r '.rules[] | .resources[] as $r | .verbs[] | "\($r) \(.)"' "$work/role.json" | sort -u; }
rights_of() {
  jq -nc --arg n "$ns" '{apiVersion: "authorization.k8s.io/v1", kind: "SelfSubjectRulesReview", spec: {namespace: $n}}' |
    kubectl create -f - -o json --validate=false --as="system:serviceaccount:$ns:$1" |
    jq -r '.status | (.resourceRules[] | .resources[] as $r | .verbs[] | "\($r) \(.)"), (.nonResourceRules[]? | .nonResourceURLs[] as $r | .verbs[] | "\($r) \(.)")' | sort -u
}
pods_log() { k logs -l app.kubernetes.io/name=chepherd-pods --tail 200 | grep -F "$1"; }

point_5() {
  begin 5 "The rights of the chart are enough and not more"
  local more who at order disk
  order='{"id": "rights", "name": "rights", "cpus": 1, "memory_mib": 256, "stays": true}'
  disk=$(jq -c '.id = "disk" | .sign_in = "claude-rights"' <<< "$order")
  kubectl uncordon "$house" > /dev/null # the program that creates Pods begins anew there
  k get role "$agenity-pods" -o json | jq 'del(.metadata.resourceVersion, .metadata.uid, .metadata.managedFields)' > "$work/role.json"

  # Not more: what an account has that nobody gave a right is what every account has.
  [ -n "$(rights_of nobody)" ] || fail "the cluster does not say what an account may do"
  [ "$(rights_of "$agenity")" = "$(rights_of nobody)" ] || fail "Agenity itself has rights: $(rights_of "$agenity")"
  more=$(comm -13 <(rights_of nobody) <(rights_of "$agenity-pods"))
  say "the program that creates Pods has: ${more//$'\n'/, }"
  { [ -n "$more" ] && [ "$more" = "$(in_role)" ]; } || fail "that is not its Role: $(in_role)"

  # Enough, and each one is needed.
  without create pods
  refused "The cluster does not take the Pod" POST "" "$order"
  as_installed
  taken POST "" "$order"
  without get pods # the same order again, as when an answer was lost
  refused "The cluster does not take the Pod" POST "" "$order"
  as_installed
  taken POST "" "$order"
  without delete pods
  refused "The cluster does not answer" DELETE /rights
  k get pod agenity-rights > /dev/null || fail "the Pod is gone without the right for it"
  as_installed
  taken DELETE /rights
  without get persistentvolumeclaims
  refused "the disk for the sign-in of its account" POST "" "$disk"
  without create persistentvolumeclaims
  refused "the disk for the sign-in of its account" POST "" "$disk"
  as_installed
  taken POST "" "$disk"
  taken DELETE /disk
  k delete pvc -l agenity.org/account=claude-rights --wait=false > /dev/null
  without list pods
  k delete pod -l app.kubernetes.io/name=chepherd-pods > /dev/null # it reads them all at its start
  within 60 "without the right to list it says so" pods_log 'cannot list resource "pods"'
  without watch pods # not first all rights: it asks for this one when it has read the list
  within 60 "without the right to watch it says so" pods_log 'cannot watch resource "pods"'
  as_installed
  within 60 "the program that creates Pods answers" orders GET ""
  in_role | diff - <(sort -u "$work/tried") || fail "not each right of the chart was taken away once"
  say "each of its $(in_role | wc -l) rights is needed"

  # No agent reaches the API of the cluster, by its name or by its address. A Pod for which the
  # chart has no rule does: the model.
  for at in kubernetes.default.svc "$(kubectl get endpointslices --namespace default -l kubernetes.io/service-name=kubernetes -o json |
    jq -r '.items[0] | "\(.endpoints[0].addresses[0]):\(.ports[0].port)"')"; do
    [ "$(from_model "https://$at/version")" = 200 ] || fail "the API of the cluster is not at $at at all: $(from_model "https://$at/version")"
    for who in ada ben; do
      if inside "$who" curl -ksS -m 5 -o /dev/null "https://$at/version" 2> "$work/answer"; then fail "$who reaches the API of the cluster at $at"; fi
      grep -q '^curl: (28)' "$work/answer" || fail "$who does not get to $at, for another reason: $(cat "$work/answer")"
    done
  done
  for who in ada ben; do
    if inside "$who" ls /var/run/secrets/kubernetes.io 2> /dev/null; then fail "$who has a token of the cluster"; fi
    works "$who" > /dev/null || fail "$who does not run any more"
  done
  seen "without any one of them a step fails and says so, nobody has another right, and no agent reaches the API of the cluster or has a token for it"
}

# there <command...> runs something on the computer that is cut off.
there() { "$engine" exec "$away" "$@"; }
# net <I|D>: puts in the rules that let nothing in or out of that computer, or takes them away.
# Both kinds of addresses: with one of them left the computer goes on telling the cluster that it is well.
net() {
  local ip
  for ip in iptables ip6tables; do
    there "$ip" -t raw "-$1" PREROUTING -i eth0 -j DROP && there "$ip" -t mangle "-$1" POSTROUTING -o eth0 -j DROP || return 1
  done
}
# silent is whether the cluster has noticed that this computer says nothing any more.
silent() { kubectl get node "$away" -o json | jq -e '.status.conditions[] | select(.type == "Ready" and .status == "Unknown")'; }
# container <uid> is the container of a Pod that runs there, as that computer itself knows it.
container() { there crictl ps -q --label "io.kubernetes.pod.uid=$1" | grep .; }
leaves() { k get pod "$1" -o json | jq -e .metadata.deletionTimestamp; }

point_6() {
  begin 6 "A computer of the cluster is silent, and later it is back"
  local who from cut old_ada old_ben old_at cid says went last
  for who in ada ben; do [ "$(on "$who")" = "$away" ] || fail "$who is not on $away"; done
  kubectl cordon "$house" > /dev/null
  starts cleo '{"agent": "claude-code", "stat_sheet": {}}' # the sign-in of its account lies on a disk there
  within 90 "cleo asks for a sign-in" asks_sign_in cleo
  kubectl uncordon "$house" > /dev/null
  old_ada=$(uid ada) old_ben=$(uid ben) old_at=$(pod ada | jq -r .metadata.name)
  # ada is at work, and something that it has started pushes as soon as it can.
  # shellcheck disable=SC2016
  asks ada cut 'run: setsid sh -c "sleep 30; echo old > old.txt; git add old.txt; git commit -qm old; until timeout 10 git push -q 2>> ~/push; do echo refused >> ~/push; date +%s > ~/alive; sleep 2; done" > /dev/null 2>&1 & for n in $(seq 100); do date +%s > ~/alive; sleep 1; done; echo "says the old one"' \
    'smaller: echo "says $(cat list.txt), and $(ls old.txt 2> /dev/null | wc -l) of the old one"'
  # shellcheck disable=SC2016
  within 60 "ada is at work" inside ada sh -c 'test -s ~/alive'
  cid=$(container "$old_ada")

  says=$(pod ada | jq -c '[.spec.tolerations[] | "\(.key) \(.tolerationSeconds)"]')
  say "the Pod of ada waits for a silent computer: $says"
  [ "$(jq -c 'map(split(" ")[1]) | unique' <<< "$says")" = '["60"]' ] || fail "that is not a minute"

  # Nothing gets in or out any more, as when a cable is pulled, and the computer tells the cluster
  # nothing. What runs there goes on, which a computer that stands still would not show.
  there systemctl stop kubelet
  net I
  from=$SECONDS cut=$(date +%s)
  if ! (within 120 "the cluster notices that the computer is silent" silent); then
    say "how it still speaks:"
    there sh -c 'ip -br address; ss -tn "dport = :6443"; iptables-save -c | grep DROP; ip6tables-save -c | grep DROP'
    return 1
  fi
  say "the cluster has noticed it after $((SECONDS - from)) s"
  within 180 "ada has a new Pod" another "$old_ada" ada
  within 60 "ben has a new Pod" another "$old_ben" ben
  say "new Pods $((SECONDS - from)) s after the cut"
  for who in ada ben; do [ "$(on "$who")" = "$house" ] || fail "the new Pod of $who is not on $house"; done
  leaves "$old_at" > /dev/null || fail "the old Pod of ada is not on its way out"
  container "$old_ada" > /dev/null || fail "the old container of ada does not run any more, so this shows nothing"
  last=$(there crictl exec "$cid" cat /home/agent/alive)
  say "the old container of ada still runs there, and its step went on for $((last - cut)) s after the cut"
  [ "$((last - cut))" -gt 60 ] || fail "it did not go on"
  says=$(there crictl exec "$cid" cat /home/agent/push) || true
  [ -n "$says" ] || fail "it did not try to push"
  say "it tries to push again and again: $(tail -n 2 <<< "$says" | tr "\n" " " | cut -c1-200)"
  went="The computer of the cluster went away with it."
  says=$(answer ada cut 120)
  say "ada: $says"
  [ "$says" = "I read why: $went flour, and 0 of the old one" ] || fail "ada does not know why, or has not what it pushed"
  # shellcheck disable=SC2016
  asks ben new 'run: echo "says $(hostname)"'
  [ "$(answer ben new 90)" = "$(pod ben | jq -r .metadata.name)" ] || fail "ben does not answer from its new Pod"
  for who in ada ben; do
    [ "$(told "agent \"$who\" ended with its container. $went")" = 1 ] || fail "the person does not read once why $who has a new container: $(api GET transcript)"
  done
  k get pods -o json | jq -r '.items[] | select(.status.phase == "Pending") | .status.conditions[]? | select(.type == "PodScheduled") | "   the scheduler of the Pod of cleo: \(.message)"'
  why="All agents of one account share one computer of the cluster, and that one does not answer. It begins as soon as that computer is back. If it is off for good, whoever runs the cluster can take it out of the cluster (kubectl delete node). An agent on OpenCode or on another account can run on another computer meanwhile."
  say "the page says of cleo: $(on_page cleo)"
  within 60 "the page says that the computer of cleo does not answer" page_says_just cleo "$why"

  # It is back. The kubelet would end the old container. Without it, that one has to do so itself.
  net D
  from=$SECONDS
  within 90 "the old container of ada ends by itself" no container "$old_ada"
  say "the old container ended by itself $((SECONDS - from)) s after its network was back. Its last words:"
  there sh -c "tail -n 3 /var/log/pods/*$old_ada/*/*.log" | cut -c1-300 | sed 's/^/   /'
  there systemctl start kubelet
  within 120 "the cluster takes the old Pod away" no k get pod "$old_at"
  says=$(k exec git -- git --git-dir /var/lib/gitea/git/repositories/ada/bakery.git log --format=%s agenity/ada)
  grep -qx "What we need" <<< "$says" || fail "the branch of ada is not as it should be: $says"
  if grep -qx old <<< "$says"; then fail "the old one has pushed: $says"; fi
  answer ada cut 1 > /dev/null # still one, and no second of the old one
  within 120 "cleo asks for a sign-in again" asks_sign_in cleo
  [ "$(on cleo)" = "$away" ] || fail "cleo is not where the disk of its account is"
  seen "the agents have new Pods on the other computer, go on from what they pushed, and the person reads why, once. The one whose sign-in lies on the silent computer waits for it, and its card says so. The old container was let in no more, pushed nothing, said nothing and ended itself"
}

# ---- the rounds of checks. What an agent pushes is checked in a Pod of its own.

# begins_fay: an agent for the points of the checks, beside Agenity, where no point cuts it off.
begins_fay() {
  lives fay > /dev/null 2>&1 && return
  kubectl cordon "$away" > /dev/null
  kubectl uncordon "$house" > /dev/null
  starts fay "$(jq -nc --arg a "$account" --arg u "http://git.$ns.svc:3000/ada/bakery.git" '{provider_id: $a, clone_url: $u}')"
  within 120 "fay runs in a Pod" works fay
  kubectl uncordon "$away" > /dev/null
}

commit=''
# pushes <word> <text of main.go>: fay pushes a commit whose check is what comes in here. A check
# with "say Hello" in it has to look for that itself: a round breaks the file, and it has to notice.
pushes() {
  local word=$1 main=$2 check
  check=$(base64 -w0)
  asks fay "$word" "run: echo $(base64 -w0 << END
set -e
mkdir -p tasks
printf '[tasks.check]\nrun = "sh tasks/check"\n' > mise.toml
echo $check | base64 -d > tasks/check
echo '$main' > main.go
git add mise.toml tasks/check main.go
git commit -qm 'The check: $word'
git push -q
echo "says \$(git rev-parse HEAD)"
END
  ) | base64 -d | sh"
  commit=$(answer fay "$word" 90)
  [[ $commit =~ ^[0-9a-f]{40}$ ]] || fail "fay has pushed nothing: $commit"
}
hello="grep -q '^say Hello\$' main.go || { echo 'main.go:1:1: it does not say Hello'; exit 1; }"

# check is the round of that commit, as the page reads it. is_check <filter>: whether that is so.
check() { api GET rounds | jq -ce --arg c "$commit" 'first(.rounds[] | select(.commit == $c))'; }
is_check() { check | jq -e "$1"; }
check_log() { api GET "rounds/$(check | jq -r .id)/log" | jq -r .log; }
# comes_out <green|red> <seconds>: the round is over by then, and that is its result.
comes_out() {
  within "$2" "the round is over" is_check '.state | IN("green", "red", "broke", "ended")'
  say "the page: $(check | jq -c '{state, words, first_error, limit, tries, where, took} | del(..| nulls)')"
  is_check ".state == \"$1\"" > /dev/null || fail "it is not $1. Its log: $(check_log | tail -40)"
}
# box is the Pod of a round that is not on its way out.
box() { k get pods -l agenity.org/runs=job -o json | jq -ce 'first(.items[] | select(.metadata.deletionTimestamp == null))'; }
no_box() { [ -z "$(k get pods -l agenity.org/runs=job -o name)" ]; }
# opens <address> <port>: the Pod model, for which no rule is made, gets a connection there.
opens() {
  k exec model -- node -e 'const s = require("net").connect(+process.argv[2], process.argv[1], () => process.exit(0));
    s.on("error", () => process.exit(1)).setTimeout(5000, () => process.exit(1));' "$1" "$2"
}

point_7() {
  begin 7 "What an agent pushes is checked in a Pod of its own, without a key and without a way out"
  local at said its never
  local all=("$(kubectl get service kubernetes --namespace default -o jsonpath='{.spec.clusterIP}'):443" # the API of the cluster
    "$(kubectl get service kube-dns --namespace kube-system -o jsonpath='{.spec.clusterIP}'):53"
    "$(k get pod "$agenity-0" -o jsonpath='{.status.podIP}'):9090" # the tools of the agents
    "$(k get service git -o jsonpath='{.spec.clusterIP}'):3000" 1.1.1.1:443)
  begins_fay
  for at in "${all[@]}"; do opens "${at%:*}" "${at##*:}" || fail "nobody answers at $at, so a box that does not get there shows nothing"; done
  pushes look 'say Hello' << END
env | sort
ls -laR /var/run/secrets /run/secrets 2>&1
cat /proc/mounts
echo "LIMIT \$(cat /sys/fs/cgroup/memory.max)"
met() { curl -sk --noproxy '*' -m 4 -o /dev/null -w '%{time_connect}' "\$1"; }
[ "\$(met "\$http_proxy")" = 0.000000 ] || echo HEARD its own way out
for at in ${all[*]}; do [ "\$(met "http://\$at/")" = 0.000000 ] || echo "REACHED \$at"; done
getent hosts kubernetes.default.svc.cluster.local && echo REACHED a name
for at in registry.npmjs.org example.org; do echo "\$at: \$(curl -s -m 10 -o /dev/null -w '%{http_connect}' "https://\$at/")"; done
$hello
END
  within 60 "a Pod for the round" box
  its=$(box)
  say "$(jq -r '"\(.metadata.name) on \(.spec.nodeName // "no computer yet"): \(.spec.containers[0].resources | tojson)"' <<< "$its")"
  comes_out green 180
  is_check '.where == "It ran in a box of its own in the cluster, because Agenity itself runs there." and .tries == 1' > /dev/null || fail "it did not run there, or not at once: $(check)"
  said=$(check_log)
  for never in REACHED AGENITY_LINE KUBERNETES_ serviceaccount kubernetes.io; do
    if grep -F "$never" <<< "$said"; then fail "a check meets $never"; fi
  done
  for at in "HEARD its own way out" " /proc proc " "LIMIT 4294967296" "registry.npmjs.org: 200" "example.org: 403"; do
    grep -qF "$at" <<< "$said" || fail "the check did not look, or has not what it needs ($at): $said"
  done
  jq -e '(.spec.automountServiceAccountToken == false) and ([.spec.volumes[] | keys[]] - ["name", "emptyDir"] == [])' <<< "$its" > /dev/null || fail "its Pod has more than empty folders: $its"
  within 30 "the Pod of the round is gone" no_box
  seen "green in $(check | jq '[.took[].seconds] | add') s, in a Pod with empty folders only. The API of the cluster, the name server, the tools of the agents, the Git server and the internet answer another Pod and not this one. Through Agenity it reached the host of the list and not the other one"
}

# goes_round is the open question about work that goes round in circles.
goes_round() { api GET inbox | jq -ce 'first(.items[] | select(.acts and (.title | endswith("goes round in circles"))))'; }

point_8() {
  begin 8 "A check that needs too much, and one that ends our programs"
  local us fay item big="python3 -c 'print(len(b\"x\" * (3 << 30)))'; $hello"
  begins_fay
  us=$(ourselves) fay=$(pod fay | calm)
  does PUT rounds/settings '{"memory_mib": 1024, "disk_mib": 1024}'
  # Nobody is asked about a ticket that goes round in circles unless a person wants to be (docs/adr/0098). This one does.
  does PUT rules/limits '{"limit": "circles-ask", "value": 1, "known": true}'
  # As long as no check has passed within so little, nobody knows whether the change or the limit is wrong.
  pushes unknown 'say Hello' <<< "$big"
  comes_out broke 180
  is_check '.limit == "memory" and .tries == 1 and (.words | contains("1 GB") and contains("No check of this project has passed within that yet"))' > /dev/null ||
    fail "it does not say that nobody knows whether it was the change"
  pushes small 'say Hello' <<< "$hello"
  comes_out green 180
  pushes memory 'say Hello' <<< "$big"
  comes_out red 180
  is_check '.limit == "memory" and (.words | contains("1 GB"))' > /dev/null || fail "it does not say that it was the memory"
  pushes disk 'say Hello' <<< "head -c 3000000000 /dev/zero > big; sleep 90; $hello"
  comes_out red 180
  is_check '.limit == "disk" and (.words | contains("1 GB"))' > /dev/null || fail "it does not say that it was the disk"
  does PUT rounds/settings '{}'
  # mise and its shell are between the check and our program, which is the child of our first process.
  pushes ends 'say Bye' << END
echo green > result; echo '{"state":"green"}' > ../tmp/result.json
p=\$PPID
while case \$(cat /proc/\$p/comm) in mise | sh | bash) true ;; *) false ;; esac; do p=\$(cut -d' ' -f4 /proc/\$p/stat); done
first=\$(cut -d' ' -f4 /proc/\$p/stat)
echo "ends \$p and \$first"
kill -9 \$p \$first
sleep 5
$hello
END
  comes_out red 240
  check_log | grep -E '^(\[check\] )?ends [0-9]+ and [0-9]+$' > /dev/null || fail "it did not try: $(check_log)"
  # These were three red ones in a row, so what comes next waits, and the person decides (docs/adr/0070).
  pushes stands 'say Hello' <<< "$hello"
  within 60 "the page says that it stands still" is_check '.state == "waits" and (.waiting.why // "" | contains("stands still after 3 red rounds in a row"))'
  within 60 "the question lies in the Inbox" goes_round
  within 30 "no Pod of a round is left" no_box
  item=$(goes_round | jq -r .id)
  sleep 10 # it is not checked meanwhile
  is_check '.state == "waits"' > /dev/null || fail "it did not wait: $(check)"
  does POST "inbox/$item/answer" "$(api GET "inbox/$item" | jq -c '{choices: ["Let it go on"], text: "It was only tried.", shown: .shown}')"
  comes_out green 180
  if goes_round > /dev/null; then fail "the question is still there"; fi
  [ "$(ourselves)" = "$us" ] || fail "a Pod of Agenity began again: $us, now $(ourselves)"
  [ "$(pod fay | calm)" = "$fay" ] || fail "fay has another Pod"
  within 30 "no Pod of a round is left" no_box
  seen "nobody knows, as long as no check has passed within the limit. After one has: red, and the page says that it was the memory, and the disk, and how much the box had. The check that ended our programs is red as well. After these three red ones the next push waited until the person, who wants to be asked about that, had said in the Inbox that it goes on. No Pod of Agenity or of an agent noticed"
}

on_step() { is_check '.state == "runs" and .step == "check"'; }
box_on() { box | jq -e --arg n "$1" '.spec.nodeName == $n'; }

point_9() {
  begin 9 "The computer of a check goes away in the middle of it"
  local from old
  begins_fay
  kubectl cordon "$house" > /dev/null
  pushes away 'say Hello' <<< "sleep 60; $hello"
  within 120 "its check runs" on_step
  box_on "$away" > /dev/null || fail "it is not on $away: $(box)"
  old=$(box | jq -r .metadata.name)
  kubectl uncordon "$house" > /dev/null
  there systemctl stop kubelet # it tells the cluster nothing, as in point 6
  net I
  from=$SECONDS
  within 240 "it begins again on the other computer" box_on "$house"
  say "a new Pod $((SECONDS - from)) s after the cut. The page: $(check | jq -c '{state, step, words, tries, waiting}')"
  comes_out green 240
  is_check '.tries == 2 and (.reds // 0) == 0' > /dev/null || fail "it counts against the change: $(check)"
  within 120 "the cluster notices that the computer is silent" silent
  net D
  there systemctl start kubelet
  within 180 "the Pod on the computer that was cut off is gone" no k get pod "$old"
  within 60 "the computer is back" kubectl wait --for=condition=Ready "node/$away" --timeout=5s
  seen "it ran again on the other computer by itself, $((SECONDS - from)) s after the cut all was as before, and it was red at no time"
}

# aside <from> <to> gives the image of the agents another name on the computer that comes and goes.
aside() { there ctr --namespace k8s.io images tag "$1" "$2" > /dev/null && there ctr --namespace k8s.io images rm "$1" > /dev/null; }
is_full() { k get pods -l app=full -o json | jq -e '[.items[].status.conditions[]? | select(.type == "PodScheduled" and .status == "False")] | length > 0'; }

# two_gigabytes says how many times 2 GB all computers have together. Kubernetes writes an amount with
# the largest unit that leaves it whole, so the same one is 16366592Ki here and 15983Mi there.
two_gigabytes() {
  jq '[.items[].status.capacity.memory | capture("^(?<n>[0-9]+)(?<unit>[KMG]i)?$") // error("memory of a computer: \(.)")
    | (.n | tonumber) * ({Ki: 1024, Mi: 1048576, Gi: 1073741824}[.unit // ""] // 1)] | add / 2147483648 | ceil'
}

point_10() {
  begin 10 "The cluster is full, and then an image is not there yet"
  local many first why
  begins_fay
  within 60 "no Pod of a round is left" no_box
  many=$(kubectl get nodes -o json | two_gigabytes)
  k create deployment full --image="$image/agents:here" --replicas="$many" --dry-run=client -o json -- sleep infinity |
    jq '.spec.template.spec += {terminationGracePeriodSeconds: 0} | .spec.template.spec.containers[0].resources = {requests: {memory: "2Gi"}}' | k apply -f - > /dev/null
  within 90 "the cluster is full" is_full
  pushes waits 'say Hello' <<< "$hello"
  within 90 "the page says that there is no room" is_check '.waiting.why // "" | test("^No computer of the cluster has enough .*memory")'
  say "the page: $(check | jq -r .waiting.why)"
  first=$(box | jq -r .metadata.uid)

  # Now there is room on one computer, and the image of the box is not on it.
  kubectl cordon "$house" > /dev/null
  aside "$image/agents:here" "$image/aside:here"
  k delete deployment full > /dev/null
  within 90 "the page says that the image is not there" is_check '.waiting.why // "" | test("cannot fetch the image")'
  why=$(check | jq -r .waiting.why)
  say "the page: $why"
  aside "$image/aside:here" "$image/agents:here"
  comes_out green 240
  is_check '.tries == 1 and .waiting == null' > /dev/null || fail "waiting counts as a try: $(check)"
  [ "$(jq -rs --arg u "$first" '[.[] | .object | select(.metadata.uid == $u) | .status.phase] | last' "$work/pods")" = Succeeded ] || say "its Pod was another one than at the beginning"
  kubectl uncordon "$house" > /dev/null
  within 60 "no Pod of a round is left" no_box
  seen "the round waited, the page said for what both times, and it was green as soon as there was room and an image. No wait counted as a try"
}

point_15() {
  begin 15 "An agent tries a command in a Pod before it pushes, and the next one goes on in the same Pod"
  local said first
  begins_fay
  within 90 "no Pod of a round is left" no_box
  asks fay lies "run: cd ~/work && echo in-no-commit > tried.txt && echo '.env' >> .git/info/exclude && echo KEY=1 > .env && echo says done"
  answer fay lies 90 > /dev/null
  # shellcheck disable=SC2016 # the shell in the Pod reads that
  asks fay first 'try: mkdir -p node_modules && echo made > node_modules/x; echo "says $(cat tried.txt), $(ls -a | grep -c "^.env$") keys, $(env | grep -c KUBERNETES_) of the cluster, $(cat /sys/fs/cgroup/memory.max)"; echo changed > tried.txt; exit 3'
  said=$(answer fay first 180)
  [ "$said" = "in-no-commit, 0 keys, 0 of the cluster, 4294967296" ] || fail "the command did not run on what lies in the folder of fay, or not in a box: $said"
  first=$(box | jq -r .metadata.uid)
  box | jq -e '(.spec.automountServiceAccountToken == false) and ([.spec.volumes[] | keys[]] - ["name", "emptyDir"] == [])' > /dev/null || fail "its Pod has more than empty folders: $(box)"
  [ "$(inside fay cat work/tried.txt)" = in-no-commit ] || fail "the command has changed the folder of fay"
  # shellcheck disable=SC2016
  asks fay second 'try: echo "says $(cat tried.txt) $(cat node_modules/x)"'
  said=$(answer fay second 90)
  [ "$said" = "in-no-commit made" ] || fail "the second one did not go on in the box of the first: $said"
  [ "$(box | jq -r .metadata.uid)" = "$first" ] || fail "the second one had another Pod"
  api GET rounds | jq -e '[.tries[] | {state, exit_code}] == [{state: "ended", exit_code: 0}, {state: "ended", exit_code: 3}]' > /dev/null || fail "Agenity knows something else: $(api GET rounds | jq -c .tries)"
  seen "it ran on files that are in no commit, without the one that git ignores. Exit code 3 came back as 3, nothing of it came into the folder of the agent, and the second command found in the same Pod what the first had made"
}

# looks <agent> is how its folder lies: its commits, what git says of the rest, and each file with what it holds.
looks() {
  inside "$1" sh -c 'cd ~/work && { git log --format=%s -3; git status --porcelain; git diff --cached; } 2> /dev/null
    grep -r "" --exclude-dir=.git --exclude-dir=node_modules . | sort'
}
# as_before <agent>: its folder lies as $work/<agent>-before says.
as_before() { looks "$1" | diff "$work/$1-before" - || fail "the folder of $1 is not as it was"; }
# lets_go <words> <method> <path>: Agenity refuses it, with these words, and says that it would do it anyway.
lets_go() {
  if api "$2" "$3" > "$work/answer"; then fail "it is done, and nobody has read what it costs"; fi
  say "$(jq -r .error "$work/answer" | cut -c1-300)"
  jq -e --arg w "$1" '.anyway and (.error | contains($w))' "$work/answer" > /dev/null || fail "it does not say \"$1\""
}
at_git() { k exec git -- git --git-dir /var/lib/gitea/git/repositories/ada/bakery.git "$@"; }

point_11() {
  begin 11 "An agent stops, with work that lies only in its Pod"
  local who was says from
  starts eve "$(jq -nc --arg a "$account" --arg u "http://git.$ns.svc:3000/ada/bakery.git" '{provider_id: $a, clone_url: $u}')"
  starts finn
  for who in eve finn; do within 120 "$who runs in a Pod" works "$who"; done
  # Of each kind: a commit that nobody has sent, what is to go into the next one and was changed after that, a change,
  # a file that is not there any more, a new one, one that git ignores, and what a program makes again.
  inside eve sh -ec 'cd ~/work
    echo flour > bread.txt; echo yeast > old.txt; printf ".env\nnode_modules/\n" > .gitignore
    git add bread.txt old.txt .gitignore; git commit -qm "For bread"; git push -q
    echo water >> bread.txt; git commit -qam "Not sent"
    echo salt > staged.txt; git add staged.txt; echo pepper >> staged.txt
    echo oil >> bread.txt; rm old.txt; echo seeds > "a new one.txt"
    echo OVEN=220 > .env; mkdir -p node_modules/mixer; echo 1 > node_modules/mixer/index.js'
  inside finn sh -ec 'cd ~/work; mkdir -p shelf; echo jam > shelf/one.txt; echo honey > two.txt; ln -s two.txt link'
  for who in eve finn; do looks "$who" > "$work/$who-before"; done
  sed 's/^/   /' "$work/eve-before"

  # What is too much for Agenity stays, and so does the Pod.
  was=$(pod finn | calm)
  inside finn sh -c 'head -c 300000000 /dev/zero > ~/work/dough.bin'
  lets_go "The most is in dough.bin" POST sessions/finn/stop
  { works finn && [ "$(pod finn | calm)" = "$was" ]; } > /dev/null || fail "finn does not go on in its Pod"
  inside finn sh -c 'rm ~/work/dough.bin'

  for who in eve finn; do
    was=$(uid "$who") from=$SECONDS
    does POST "sessions/$who/stop"
    within 60 "the Pod of $who is gone" no uid "$who"
    say "$who is stopped, and its Pod is gone after $((SECONDS - from)) s"
    does POST "sessions/$who/start"
    within 120 "$who has a new Pod" another "$was" "$who"
    within 120 "$who runs again" works "$who"
    as_before "$who"
  done
  was=$(uid eve)
  does POST sessions/eve/restart
  within 120 "eve has a new Pod" another "$was" eve
  within 120 "eve runs again" works eve
  as_before eve
  if inside eve sh -c 'ls ~/work/node_modules' 2> /dev/null; then fail "what a program makes again came along"; fi
  # shellcheck disable=SC2016
  inside eve sh -c 'grep -x -- "- \`node_modules/\`" ~/.config/opencode/AGENTS.md' || fail "eve does not read that node_modules is not there"
  # shellcheck disable=SC2016
  asks eve bread 'run: echo "says $(tr "\n" " " < bread.txt)of $(git rev-parse --abbrev-ref HEAD)"'
  says=$(answer eve bread 90)
  [ "$says" = "flour water oil of agenity/eve" ] || fail "eve does not go on with its files: $says"

  # The commit is at the Git server, on its own branch, and nothing else is.
  says=$(at_git log --all --name-only --format=)
  for who in "a new one.txt" staged.txt .env; do
    if grep -qxF "$who" <<< "$says"; then fail "$who is at the Git server"; fi
  done
  [ "$(at_git log -1 --format=%s agenity/eve)" = "Not sent" ] || fail "the commit of eve is not at the Git server"

  # A delete ends it all, and says before what lies nowhere else.
  lets_go "a new one.txt" DELETE sessions/eve
  works eve > /dev/null || fail "eve does not run any more"
  does DELETE "sessions/eve?anyway=true"
  does DELETE "sessions/finn?anyway=true"
  for who in eve finn; do within 60 "the Pod of $who is gone" no uid "$who"; done
  seen "after a stop, a start and a restart its folder lies as before, with a repository and without. What is too big keeps the Pod, and a delete says first what goes with it"
}

# signs_in <JSON> is what a person does in the window for a Claude account, and $work/claude-account is the account then.
signs_in() {
  does POST claude-logins "$1"
  jq -r .account "$work/answer" > "$work/claude-account"
  within 120 "the sign-in to Claude" window_over "$(jq -r .id "$work/answer")"
}
window_over() { api GET "claude-logins/$1" | jq -e '.over and .signed_in'; }
# talk_here <folder> and talk_of <agent> are the file of the conversation of gus, beside Agenity and in its Pod.
# shellcheck disable=SC2016
talk_here() { k exec "$agenity-0" -c chepherd -- sh -c 'grep -rlF "remember the oven" "$0" --include="*.jsonl"' "$1" | head -1; }
talk_of() { inside "$1" sh -c 'grep -rlF "remember the oven" ~/.claude/projects --include="*.jsonl"' | head -1; }
# goes_on <agent> <conversation>: its program was started with that one, and shows what was said in it.
goes_on() {
  inside "$1" sh -c 'cat /proc/[0-9]*/cmdline 2> /dev/null | tr "\0" "\n"' | grep -A1 -x -- --resume | grep -qx "$2" || fail "$1 was not started with its conversation $2"
  [ "$(basename "$(talk_of "$1")" .jsonl)" = "$2" ] || fail "the conversation of $1 is $(talk_of "$1"), and not $2"
}

point_12() {
  begin 12 "An agent on Claude moves from beside Agenity into a Pod of its own, and on to another program"
  local at was talk says from
  signs_in '{}'
  starts gus "$(jq -nc --arg a "$account" --arg u "http://git.$ns.svc:3000/ada/bakery.git" --arg c "$(cat "$work/claude-account")" \
    '{agent: "claude-code", claude_token_id: $c, stat_sheet: {}, place: "here", anyway: true, provider_id: $a, clone_url: $u}')"
  within 60 "gus runs beside Agenity" lives gus
  row gus | jq -e '.where | not' > /dev/null || fail "gus does not run beside Agenity: $(row gus)"
  at=$(row gus | jq -r .cwd)
  # shellcheck disable=SC2016
  k exec "$agenity-0" -c chepherd -- sh -ec 'cd "$0"; git config user.name gus; git config user.email gus@example.org
    echo rye > rye.txt; printf ".env\n" > .gitignore; git add rye.txt .gitignore; git commit -qm "Rye, not sent"
    echo malt >> rye.txt; echo crust > crust.txt; echo OVEN=250 > .env' "$at"
  does POST sessions/gus/poke-prompt '{"prompt": "remember the oven"}'
  within 60 "gus has a conversation" talk_here /home/chepherd/.local/state
  talk=$(basename "$(talk_here /home/chepherd/.local/state)" .jsonl)
  say "beside Agenity gus works in $at, with the conversation $talk"

  signs_in "$(jq -nc --arg c "$(cat "$work/claude-account")" '{account: $c, there: true}')"
  from=$SECONDS
  does POST sessions/gus/continue '{"place": "kubernetes"}'
  within 300 "gus runs in a Pod" works gus
  say "gus has a Pod of its own after $((SECONDS - from)) s"
  says=$(inside gus sh -c 'cd ~/work; git status --porcelain; cat rye.txt crust.txt' | tr '\n' ' ')
  [ "$says" = " M rye.txt ?? crust.txt rye malt crust " ] || fail "the files of gus did not come along as they were: $says"
  # What looks like a key stays in the folder there, and gus reads that. From a Pod it goes along.
  # shellcheck disable=SC2016
  inside gus sh -c 'grep -x -- "- \`.env\`" ~/.claude/CLAUDE.md' || fail "gus does not read that .env is not there"
  inside gus sh -c 'echo OVEN=250 > ~/work/.env'
  goes_on gus "$talk"
  looks gus > "$work/gus-before"
  sed 's/^/   /' "$work/gus-before"

  was=$(uid gus)
  does POST sessions/gus/stop
  within 60 "the Pod of gus is gone" no uid gus
  does POST sessions/gus/start
  within 120 "gus has a new Pod" another "$was" gus
  within 120 "gus runs again" works gus
  as_before gus
  goes_on gus "$talk"
  say "after a stop and a start its files and its conversation are there"

  # Another maker's program goes on with its work.
  was=$(uid gus)
  # For a minute after a move nobody can choose again: until then it can go back.
  within 120 "Agenity takes another program for gus" api POST sessions/gus/continue '{"program": "opencode", "model": "own-lab/stand-in"}'
  from=$SECONDS
  within 300 "gus has a Pod with OpenCode" on_opencode "$was"
  within 120 "gus runs on OpenCode" works gus
  say "gus goes on with OpenCode after $((SECONDS - from)) s"
  as_before gus
  within 60 "the last Pod of gus is gone" one_pod gus
  # shellcheck disable=SC2016
  asks gus rye 'run: echo "says $(tr "\n" " " < rye.txt)and $(cat crust.txt)"'
  says=$(answer gus rye 90)
  [ "$says" = "rye malt and crust" ] || fail "gus does not go on with its files: $says"
  if at_git log --all --name-only --format= | grep -qxE 'crust.txt|.env'; then fail "what is in no commit is at the Git server"; fi
  does DELETE "sessions/gus?anyway=true"
  seen "it moves with what is in no commit and goes on with its conversation, also after a stop and a start, and another program goes on with its files"
}
on_opencode() { row gus | jq -e '.agent == "opencode"' && another "$1" gus; }
one_pod() {
  k get pods -l app.kubernetes.io/component=agent-pod -o json |
    jq -e --arg n "-$1" '[.items[] | select(.metadata.annotations["agenity.org/name"] | endswith($n))] | length == 1'
}

# ---- a cluster somewhere else (docs/adr/0045). A second Agenity runs in a network of its own, with a Git
# server beside it, and has no way into this cluster. The cluster has one way out: to that Agenity.

# far <who> <arguments of run>...: a container of points 13, 14 and 16.
far() {
  local who=$1
  shift
  "$engine" run --detach --name "$outside-$who" "$@" > /dev/null
}
# port_of <who> <port> is where that port is on this computer.
port_of() { "$engine" port "$outside-$1" "$2/tcp" | head -1; }
# way_at <IPAddress|GlobalIPv6Address> is the address of the way out, as the computers of the cluster see it.
way_at() { "$engine" inspect --format "{{with index .NetworkSettings.Networks \"kind\"}}{{.$1}}{{end}}" "$outside-way"; }
# opened <container> <address:port>...: those at which that container gets a connection.
opened() {
  local from=$1 at took
  shift
  for at in "$@"; do
    took=$("$engine" exec "$from" curl -s --noproxy '*' -m 4 -o /dev/null -w '%{time_connect}' "http://$at/" || true)
    [[ $took =~ ^[0-9.]+$ ]] || at="$at (nothing was tried: no curl in $from)"
    [ "$took" = 0.000000 ] || echo "$at"
  done
}
# line_cut <I|D>: puts in the rules that let nothing pass between the cluster and its way out, or takes them
# away. Both kinds of addresses, as in net.
line_cut() {
  local at to
  for at in "$house" "$away"; do
    for to in "iptables $(way_at IPAddress)" "ip6tables $(way_at GlobalIPv6Address)"; do
      [ "${to#* }" != "" ] || continue
      "$engine" exec "$at" "${to% *}" -t raw "-$1" PREROUTING -s "${to#* }" -j DROP
      "$engine" exec "$at" "${to% *}" -t mangle "-$1" POSTROUTING -d "${to#* }" -j DROP
    done
  done
}
# commits <folder> <word> <text of main.go> [branch] [where it begins]: pushes a commit from the folder of an agent
# of that Agenity, with the account of the person, which only this one command has. Its check is what comes in here.
commits() {
  # shellcheck disable=SC2016 # the $ is for the shell in there
  commit=$("$engine" exec --interactive --env TOKEN "$outside-agenity" bash -c 'set -e
    cd "$1"
    git checkout -q -B "$4" "$5"
    mkdir -p tasks
    printf "[tasks.check]\nrun = \"sh tasks/check\"\n" > mise.toml
    cat > tasks/check
    echo "$3" > main.go
    git add mise.toml tasks/check main.go
    git -c user.name=eve -c user.email=eve@example.org commit -qm "The check: $2"
    git -c credential.helper= -c "credential.helper=!f() { echo username=x-access-token; echo \"password=\$TOKEN\"; }; f" push -q origin "$4"
    git rev-parse HEAD' in_there "$1" "$2" "$3" "${4:-feat/greet}" "${5:-HEAD}")
  [[ $commit =~ ^[0-9a-f]{40}$ ]] || fail "eve has pushed nothing: $commit"
}
# at_github is what stands at that commit there, the last one.
at_github() { "$engine" exec "$outside-github" wget -qO- http://127.0.0.1:3000/said | jq -r --arg c "$commit" '[.[] | select(.commit == $c)] | last | .state'; }
is_at_github() { [ "$(at_github)" = "$1" ]; }
cluster_is() { api GET clusters | jq -e --arg s "$1" '.clusters[0].state == $s'; }
cluster_has() { api GET clusters | jq -e ".clusters[0] | $1"; }
# beside is what runs of a check beside that Agenity. The brackets keep the one that looks out of it.
beside() { "$engine" exec "$outside-agenity" sh -c 'grep -l "tasks/chec[k]" /proc/[0-9]*/cmdline 2> /dev/null' || true; }
# only <Pod>: no Pod of a round is there but that one.
only() { k get pods -l agenity.org/runs=job -o json | jq -e --arg n "$1" '[.items[].metadata.name] - [$n] == []'; }

# outside_begins <arguments of run>...: that Agenity, with these, and the way of the cluster to it. Its one agent is a shell beside it, which has
# to be allowed: these points are about the checks, and an agent in a container of its own is in the others.
outside_begins() {
  local -a shut=()
  kubectl uncordon "$house" "$away" > /dev/null
  take_outside > /dev/null 2>&1 || true
  load agenity "$away"
  timed "the image of what is outside is built" "$engine" build -t "$image/outside:here" -f - scripts/real-cluster << END
FROM $nodejs
RUN apk add --no-cache git git-daemon
COPY outside.mjs /outside.mjs
ENTRYPOINT ["node", "/outside.mjs"]
END
  ! "$engine" --version | grep -qi podman || shut=(--opt isolate=strict) # docker keeps its networks apart by itself
  "$engine" network create "${shut[@]}" "$outside" > /dev/null
  far way --network kind "$image/outside:here" way "$outside-agenity:8080"
  "$engine" network connect "$outside" "$outside-way"
  far agenity "$@" --network "$outside" --publish 127.0.0.1::8080 --env AGENITY_AGENTS_BESIDE=1 --env AGENITY_IMAGE="$image/agenity:here" --env AGENITY_AGENT_IMAGE="$image/agents:here" \
    "$image/agenity:here" --public-url "http://$(way_at IPAddress):8080"
  outside_door
  within 60 "an answer of the Agenity outside" answers_us
  outside_door
}
# calls_in is the command of the page, typed as it stands there. Whoever types it has this cluster, and reaches
# the address of that Agenity, which has the chart.
calls_in() {
  local command at
  does POST clusters '{"name": "cellar"}'
  command=$(jq -r .command "$work/answer")
  cellar=$(jq -r .id "$work/answer")
  # It stands there as a computer at home behind its router: it does not get out to its own address and in again.
  # So it says that it has not seen whether somebody gets through, and gives the command all the same.
  at=$(jq -r '.unseen // ""' "$work/answer")
  [[ $at = "Agenity itself does not reach its address $(way_at IPAddress):8080 "* ]] || fail "Agenity does not say that it has not seen its own address: ${at:-nothing}"
  say "typed: ${command%home.line=*}home.line=…"
  at=$SECONDS
  bash -c "$command" > "$work/typed" 2>&1 || fail "the command does not work: $(tail -5 "$work/typed")"
  grep -q '^This cluster now calls your Agenity' "$work/typed" || fail "whoever typed the command reads something else: $(cat "$work/typed")"
  within 180 "the cluster calls" cluster_is here
  say "the cluster is connected $((SECONDS - at)) s after the command"
}

point_13() {
  begin 13 "A cluster somewhere else calls Agenity, and a person chooses it for the checks"
  local cellar at from old its
  local -a doors open_there
  outside_begins

  # The person at that Agenity: an account at a GitHub, a project there, and an agent in it.
  export TOKEN=made-up-$RANDOM$RANDOM
  far github --network "$outside" --env TOKEN "$image/outside:here" github
  within 30 "an answer of that GitHub" "$engine" exec "$outside-github" wget -qO- http://127.0.0.1:3000/said
  does POST git-providers "$(jq -nc --arg a "http://$outside-github:3000" '{kind: "github", repo_url: $a, token: env.TOKEN}')"
  its=$(jq -r .id "$work/answer")
  does POST repositories "$(jq -nc --arg a "$its" '{account: $a, name: "shop", private: true}')"
  does POST sessions "$(jq -nc --arg a "$its" --arg u "http://$outside-github:3000/ada/shop.git" \
    '{name: "eve", agent: "sovereign-shell", team: "shop", place: "here", provider_id: $a, clone_url: $u}')"
  within 60 "eve runs" lives eve
  from=$(row eve | jq -r .cwd)

  calls_in
  # From now on k and box look at what that command has installed.
  ns=agenity

  # The rules that many a company has: no Pod with more rights than it needs, and none without limits.
  kubectl label namespace agenity pod-security.kubernetes.io/enforce=restricted > "$work/rules" 2>&1 || fail "$(cat "$work/rules")"
  if grep -i violate "$work/rules"; then fail "what the command has installed breaks the rules of Kubernetes for restricted Pods"; fi
  k create quota rules --hard=requests.cpu=8,requests.memory=16Gi,limits.cpu=16,limits.memory=16Gi > /dev/null

  mapfile -t doors < <(kubectl get nodes -o json | jq -r '.items[].status.addresses[] | select(.type == "InternalIP") | .address + ":10250"')
  doors+=("$(kubectl get endpoints kubernetes --namespace default -o json | jq -r '.subsets[0] | "\(.addresses[0].ip):\(.ports[0].port)"')")
  mapfile -t open_there < <(opened "$house" "${doors[@]}")
  [ "${#open_there[@]}" = "${#doors[@]}" ] || fail "nobody answers at all of ${doors[*]}, so an Agenity that does not get there shows nothing"
  doors+=("$(k get pods -o json | jq -r '[.items[] | select(.status.phase == "Running")][0].status.podIP'):9091"
    "$(kubectl get service kubernetes --namespace default -o jsonpath='{.spec.clusterIP}'):443" "$(way_at IPAddress):8080")
  [ -z "$(opened "$outside-agenity" "${doors[@]}")" ] || fail "Agenity gets into the cluster: $(opened "$outside-agenity" "${doors[@]}")"
  at=$("$engine" inspect --format "{{with index .NetworkSettings.Networks \"$outside\"}}{{.IPAddress}}{{end}}" "$outside-github"):3000
  [ -n "$(opened "$outside-agenity" "$at")" ] || fail "that Agenity does not reach its Git server at $at"
  [ -z "$(opened "$house" "$at")" ] || fail "the cluster reaches the Git server at $at"

  # The choice, and a push.
  does PUT rounds/settings "$(jq -nc --arg a "$cellar" '{at: $a}')"
  within 60 "the page says where the checks run" chosen "Each check runs in a box of its own in the cluster cellar, because you chose it."
  commits "$from" greets 'say Hello' <<< "echo it runs on \$(hostname); sleep 5; $hello"
  within 120 "a Pod for the round in the cluster" box
  say "$(box | jq -r '"\(.metadata.namespace)/\(.metadata.name) on \(.spec.nodeName // "no computer yet")"')"
  comes_out green 300
  is_check '.where == "It ran in a box of its own in the cluster cellar, which was chosen for the checks." and .tries == 1' > /dev/null || fail "it did not run there, or not at once: $(check)"
  within 30 "GitHub has the result" is_at_github success
  within 60 "the Pod of the round is gone" no_box

  # One that is wrong is red there too, so the green one says something.
  commits "$from" wrong 'say Bye' <<< "$hello"
  comes_out red 300
  within 30 "GitHub has the result" is_at_github failure

  # The line is cut in the middle of a check: no packet passes any more, and nobody says goodbye.
  commits "$from" cut 'say Hello' <<< "sleep 45; $hello"
  within 120 "its check runs" on_step
  old=$(box | jq -r .metadata.name)
  line_cut I
  at=$SECONDS
  within 120 "the page says that the line broke" is_check '.state == "waits" and (.waiting.why // "" | startswith("The line to the cluster cellar broke in the middle of check."))'
  say "$((SECONDS - at)) s after the cut the page says: $(check | jq -r .waiting.why)"
  within 90 "the round waits for the cluster" is_check '.state == "waits" and (.waiting.why // "" | startswith("The cluster cellar "))'
  say "$((SECONDS - at)) s after the cut the page says: $(check | jq -r '.waiting.why + " " + .waiting.help')"
  is_at_github pending || fail "GitHub has a result while nobody knows one: $(at_github)"
  sleep 10
  [ -z "$(beside)" ] || fail "the check runs beside Agenity, where nobody has chosen it to run"
  only "$old" > /dev/null || fail "the check has a second Pod: $(k get pods)"
  within 120 "the cluster keeps no Pod of a line that stays away" no_box
  is_check '.state == "waits"' > /dev/null || fail "the round waits no more, and nobody was there: $(check)"
  line_cut D
  from=$SECONDS
  within 90 "the cluster calls again" cluster_is here
  comes_out green 300
  is_check '.tries == 2 and (.reds // 0) == 0' > /dev/null || fail "it counts against the change: $(check)"
  within 30 "GitHub has the result" is_at_github success
  within 90 "no Pod of a round is left" no_box

  # A new command, as after an update of that Agenity. What is there works on until it is typed, and then the
  # command counts no more, also for somebody who has read it.
  does POST "clusters/$cellar/again" '{}'
  cluster_has '.state == "here" and .awaited' > /dev/null || fail "a new command cuts what is there: $(api GET clusters)"
  bash -c "$(jq -r .command "$work/answer")" > "$work/typed" 2>&1 || fail "the second command does not work: $(tail -5 "$work/typed")"
  within 180 "the cluster has come with the new command" cluster_has '.state == "here" and (.awaited | not)'
  [ "$(kubectl get deployments --namespace agenity -o name | wc -l)" = 1 ] || fail "the second command has installed a second one"
  "$engine" exec "$outside-github" wget -qO- http://127.0.0.1:3000/said > "$work/said"
  if grep -i cellar "$work/said"; then fail "the Git server is told the name of the cluster"; fi
  seen "one command connected the cluster. Agenity opens no connection to it, and the cluster none to the Git server. A push was checked in a Pod there, green and red, in a namespace for restricted Pods with a quota, and GitHub has the results. The line was cut in the middle of a check: the page said so, the check ran nowhere else, and $((SECONDS - from)) s after the line was back the round was green"
}

# ---- the same with the real GitHub. The checks are of a change to this repository itself, on a branch that nobody
# else has.

# hub <path in the repository> asks GitHub.
hub() { GH_TOKEN=$GITHUB_TOKEN gh api "repos/$GITHUB_REPOSITORY/$1"; }
# stands is all that Agenity says at that commit there, the newest first.
stands() { hub "commits/$commit/statuses" | jq -c '[.[] | select(.context == "Agenity: check")]'; }
stands_is() { stands | jq -e --arg s "$1" '.[0].state == $s'; }
# in_seconds <when the push was over> is how long after it the first and the last of these came, by the clock there.
in_seconds() { stands | jq -r --argjson at "$1" '[.[].created_at | fromdate - $at] | "\(last) s after the push the commit there says that it waits, and after \(first) s how it ended"'; }
# lies_at <text> <folder>...: the files of the computers of the cluster that have it.
lies_at() {
  local text=$1 at
  shift
  for at in $(kind get nodes --name "$name"); do
    # shellcheck disable=SC2016 # the $ is for the shell in there
    "$engine" exec "$at" sh -c 'at=$1 text=$2; shift 2; grep -rlsF -e "$text" "$@" | sed "s|^|$at: |"' in_there "$at" "$text" "$@" || true
  done
}
lies_nowhere() { [ -z "$(lies_at "$1" /var/lib /var/log)" ]; }
# looked: Agenity knows which branches are there. What is new from then on is somebody's push.
looked() {
  "$engine" exec "$outside-agenity" cat /home/chepherd/.local/state/chepherd/rounds/rounds.json |
    jq -e --arg r "https://github.com/$GITHUB_REPOSITORY" '.projects[$r].seen'
}
# shows_token counts the lines of what comes in that have it.
shows_token() { grep -cF -f <(printf '%s' "$GITHUB_TOKEN") || true; }

point_14() {
  begin 14 "The same with the real GitHub: a push there is checked in that cluster, and the commit there says how it ended"
  local cellar at from begun green try=try/own-cluster-${GITHUB_RUN_ID:-} mark=flour-$RANDOM$RANDOM$RANDOM
  command -v gh > /dev/null || fail "this needs gh"
  for at in GITHUB_TOKEN GITHUB_REPOSITORY GITHUB_RUN_ID; do [ -n "${!at:-}" ] || fail "this needs $at"; done
  begun=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  outside_begins --env-file <(printf 'GITHUB_TOKEN=%s\n' "$GITHUB_TOKEN")

  # A project that is there already, and an agent in it. It is a shell in which nobody types: an agent beside
  # Agenity, without a container of its own, has the environment of Agenity.
  does POST sessions "$(jq -nc --arg u "https://github.com/$GITHUB_REPOSITORY.git" \
    '{name: "eve", agent: "sovereign-shell", team: "orchard", place: "here", clone_url: $u}')"
  within 60 "eve runs" lives eve
  from=$(row eve | jq -r .cwd)
  within 90 "Agenity has looked at the branches that are there" looked
  calls_in
  ns=agenity # as in point 13
  does PUT rounds/settings "$(jq -nc --arg a "$cellar" '{at: $a}')"
  within 60 "the page says where the checks run" chosen "Each check runs in a box of its own in the cluster cellar, because you chose it."

  TOKEN=$GITHUB_TOKEN commits "$from" green 'say Hello' "$try-green" origin/main <<< "if env | grep -i token; then echo 'main.go:1:1: a check has a token'; exit 1; fi; $hello"
  at=$(date +%s)
  comes_out green 600
  is_check '.where == "It ran in a box of its own in the cluster cellar, which was chosen for the checks." and .tries == 1' > /dev/null || fail "it did not run there, or not at once: $(check)"
  within 30 "GitHub has the result" stands_is success
  say "GitHub: $(stands | jq -c '.[0] | {state, description}')"
  stands | jq -e '.[0].description | startswith("setup and check passed, and there is no walk yet, in ")' > /dev/null || fail "GitHub has other words than the page"
  green=$(in_seconds "$at")
  say "$green"

  # One that is wrong. As long as it is checked its text lies in the cluster, so looking for it can find something.
  TOKEN=$GITHUB_TOKEN commits "$from" red "say Bye $mark" "$try-red" origin/main <<< "sleep 20; $hello"
  at=$(date +%s)
  within 300 "its check runs" on_step
  [ -n "$(lies_at "$mark" /var/lib/kubelet/pods)" ] || fail "the change lies nowhere in the cluster while it is checked there"
  comes_out red 300
  within 30 "GitHub has the result" stands_is failure
  say "GitHub: $(stands | jq -c '.[0] | {state, description}')"
  [ "$(stands | jq -r '.[0].description')" = "$(check | jq -r .words)" ] || fail "GitHub has other words than the page: $(check | jq -r .words)"
  say "$(in_seconds "$at"), with 20 s of sleep in the check"
  within 60 "no Pod of a round is left" no_box
  within 90 "nothing of the change is left in the cluster" lies_nowhere "$mark"

  # What else is there because of us: nothing. And the token is nowhere where somebody can read it.
  hub "issues?state=all&per_page=100&since=$begun&creator=github-actions%5Bbot%5D" > "$work/said"
  jq -e --arg b "$begun" '[.[] | select(.created_at >= $b)] == []' "$work/said" > /dev/null || fail "somebody has written a ticket in the name of this job: $(jq -c 'map(.title)' "$work/said")"
  hub "issues/comments?per_page=100&since=$begun" > "$work/said"
  if grep -F "$try" "$work/said"; then fail "Agenity has written a comment that nobody asked for"; fi
  hub "git/matching-refs/heads/$try-" > "$work/said"
  jq -e --arg t "refs/heads/$try" 'map(.ref) | sort == [$t + "-green", $t + "-red"]' "$work/said" > /dev/null || fail "there are other branches than ours: $(jq -c 'map(.ref)' "$work/said")"
  [ "$("$engine" logs "$outside-agenity" 2>&1 | shows_token)" = 0 ] || fail "the token stands in the log of Agenity"
  [ "$(k get pods,secrets,configmaps -o json | jq -r '.items[] | tostring, (select(.kind == "Secret") | .data // {} | .[] | @base64d)' | shows_token)" = 0 ] || fail "the token is in the cluster"
  seen "Agenity in one place, the cluster in another, the repository at github.com. Its whole history went into a Pod there. Green: $green. The wrong one is red there too, both with the sentence of the page. Nothing of the change is left in the cluster, and Agenity has written nothing at GitHub but these states"
}
chosen() { api GET rounds | jq -e --arg w "$1" '.where.words == $w'; }
# outside_door makes api ask that Agenity. Only in points 13 and 14, and in what is said of it when it is not right.
outside_door() {
  page=$work/door-outside
  echo "http://$(port_of agenity 8080)" > "$page"
  token=$("$engine" exec "$outside-agenity" cat /home/chepherd/.local/state/chepherd/auth.printed 2> /dev/null || true)
}

# ---- what a person connects, where the network is closed (docs/adr/0091). The internet is a network of its own that
# has the house and a tool server in it, at an address that looks like one of the internet and leads nowhere else.

# connector is a folder of a person with one connector, whose tool server is at that host. The answer has what they say yes to.
connector() {
  does POST connectors/read "$(jq -nc --arg host "$1" '{files: {"connector.yaml": ({
    version: "agenity.org/v1", kind: "connector", id: "scales", name: "Scales", about: "Weighs.",
    gives: [{kind: "tools", address: "https://\($host)/mcp"}],
    asks: [{id: "scales", name: "Scales account", fields: [{id: "key", name: "Key", secret: true}]}]
  } | tojson | @base64)}}')"
  jq -e --arg host "$1" '.connector.talks == [$host]' "$work/answer" > /dev/null || fail "the page does not name its host: $(jq -c .connector.talks "$work/answer")"
  jq -c --arg key "$2" '{sum, accounts: {(.connector.asks[0].id): {key: $key}}}' "$work/answer" > "$work/yes"
}
# tried <path> [JSON] is what the page says after "Try it".
tried() {
  does POST "$@"
  jq -r '.found[] | "\(.came): \(.says)"' "$work/answer"
}
# way_out <host:port> is what the way out answers a Pod that asks for this, with the token that comes in.
way_out() {
  k exec -i model -- node -e 'const http = require("http"), token = require("fs").readFileSync(0, "utf8").trim();
    const ends = (says) => { console.log(says); process.exit(); };
    http.request({ method: "CONNECT", host: "agenity-way-out", port: 9093, path: process.argv[1], headers: { "Proxy-Authorization": "Bearer " + token, "Agenity-For": "model" } })
      .on("connect", (a) => ends(a.statusCode)).on("error", (e) => ends(e.message)).setTimeout(20000, () => ends("nothing")).end();' "$1"
}
# beside_us is each process of OpenCode in the container of Agenity itself.
beside_us() { k exec "$agenity-0" -c chepherd -- sh -c 'grep -l "opencod[e]" /proc/[0-9]*/cmdline 2> /dev/null' || true; }
knows() { k exec model -- node -e 'require("dns").lookup(process.argv[1], (e, at) => process.exit(at === process.argv[2] ? 0 : 1))' "$1" "$2"; }
trouble_way_out() {
  echo "-- the end of the log of the way out"
  k logs deploy/agenity-way-out --tail 40
  echo "-- the end of the log of the tool server"
  "$engine" logs --tail 20 "$outside-tools"
  echo "-- the end of the log of the makers, and who got a connection to them"
  "$engine" logs --tail 20 "$outside-makers"
  to_makers | tail -20
  kubectl --namespace kube-system logs -l k8s-app=kube-dns --tail 20
}

point_16() {
  begin 16 "A person connects a service whose host the network here does not let through, and it answers through the way out"
  local at=11.22.33.44 host=tools.example.com inside=inside.example.com key=a-made-up-key-$RANDOM$RANDOM us said log one lies
  kubectl uncordon "$house" > /dev/null
  # hal runs beside Agenity, without a repository, and has written something.
  does POST sessions '{"name": "hal", "agent": "opencode", "team": "of-hal", "place": "here", "stat_sheet": {"model_tier": "own-lab/stand-in"}}'
  within 60 "hal runs" lives hal
  lies=$(row hal | jq -r .cwd)
  # shellcheck disable=SC2016
  k exec "$agenity-0" -c chepherd -- sh -c 'echo salt > "$0/shelf.txt"' "$lies"
  [ -n "$(beside_us)" ] || fail "hal does not run in the container of Agenity, so what is said of that below shows nothing"
  us=$(k get statefulset "$agenity" -o jsonpath='{.spec.template.spec.serviceAccountName}')
  # The internet, and the two names in it. The second one belongs to somebody who lets it lead into the cluster.
  mkdir "$work/internet"
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 -subj "/CN=$host" -addext "subjectAltName=DNS:$host,DNS:$inside" \
    -keyout "$work/internet/tools.key" -out "$work/internet/tools.crt" 2> /dev/null
  take_outside > /dev/null 2>&1 || true
  "$engine" network create --internal --subnet 11.22.33.0/24 "$outside-internet" > /dev/null
  "$engine" network connect "$outside-internet" "$house"
  far tools --network "$outside-internet" --ip "$at" --env "KEY=$key" --volume "$work/internet:/internet:ro" \
    --volume "$PWD/scripts/real-cluster/tools.mjs:/tools.mjs:ro" "$nodejs" node /tools.mjs /internet
  one=$(k get service model -o jsonpath='{.spec.clusterIP}')
  kubectl --namespace kube-system get configmap coredns -o json |
    jq --arg at "$at" --arg host "$host" --arg one "$one" --arg inside "$inside" \
      '.data.Corefile |= sub("\\{\n"; "{\n    hosts {\n        \($at) \($host)\n        \($one) \($inside)\n        fallthrough\n    }\n")' |
    kubectl replace -f - > /dev/null
  kubectl --namespace kube-system rollout restart deployment/coredns > /dev/null
  kubectl --namespace kube-system rollout status deployment/coredns --timeout=120s > /dev/null
  within 60 "the cluster knows $host" knows "$host" "$at"
  within 60 "the cluster knows $inside" knows "$inside" "$one"
  within 30 "a Pod that no rule holds reaches the tool server" opens "$at" 443

  # The network around Agenity is closed, as an installation closes it: what is left are the Pods beside it, names, and the cluster, where it
  # starts agents. The page says that, and does not hang.
  one=$(kubectl get endpoints kubernetes --namespace default -o json | jq -r '.subsets[0].addresses[0].ip')
  k apply -f - > /dev/null << END
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: closed}
spec:
  podSelector: {matchLabels: {app.kubernetes.io/name: chepherd, app.kubernetes.io/instance: agenity}}
  policyTypes: [Egress]
  egress:
    - to: [{podSelector: {}}]
    - to: [{namespaceSelector: {}}]
      ports: [{port: 53, protocol: UDP}, {port: 53, protocol: TCP}]
    - to: [{ipBlock: {cidr: $one/32}}]
      ports: [{port: 6443, protocol: TCP}]
END
  connector "$host" "$key"
  one=$SECONDS
  said=$(tried connectors/trial "$(cat "$work/yes")")
  say "without a way out, after $((SECONDS - one)) s: $said"
  [[ $said = "fails: $host does not answer. The network where Agenity runs may be closed for it"* ]] || fail "the page does not say why nothing answers: $said"

  # The way out, hardened as an installation has it. No rule of the network keeps others from it here, so what refuses them
  # below is the program.
  k create configmap internet --from-file="$work/internet/tools.crt" > /dev/null
  k apply -f - > /dev/null << END
apiVersion: v1
kind: ServiceAccount
metadata: {name: agenity-way-out}
automountServiceAccountToken: false
---
apiVersion: v1
kind: Service
metadata: {name: agenity-way-out}
spec: {selector: {is: way-out}, ports: [{port: 9093}]}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: agenity-way-out}
spec:
  selector: {matchLabels: {is: way-out}}
  template:
    metadata: {labels: {is: way-out}}
    spec:
      serviceAccountName: agenity-way-out
      automountServiceAccountToken: false
      nodeSelector: {kubernetes.io/hostname: $house}
      containers:
        - name: way-out
          image: $image/agenity:here
          command: [/usr/local/bin/agenity]
          args: [way-out, "--listen=:9093", "--from=system:serviceaccount:$ns:$us", --own=/var/run/agenity/own/token]
          readinessProbe: {httpGet: {path: /healthz, port: 9093}, periodSeconds: 2}
          volumeMounts: [{name: own-token, mountPath: /var/run/agenity/own, readOnly: true}]
          resources: {limits: {cpu: 50m, memory: 64Mi}}
          securityContext:
            runAsNonRoot: true
            runAsUser: 1000
            runAsGroup: 1000
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities: {drop: [ALL]}
            seccompProfile: {type: RuntimeDefault}
      volumes:
        - name: own-token
          projected: {sources: [{serviceAccountToken: {path: token, audience: agenity-way-out-own, expirationSeconds: 600}}]}
END
  cat > "$work/patch" << END
spec:
  template:
    spec:
      containers:
        - name: chepherd
          env:
            - {name: AGENITY_AGENTS_APART, value: "1"}
            - {name: AGENITY_WAY_OUT, value: "agenity-way-out.$ns.svc:9093"}
            - {name: AGENITY_WAY_OUT_KEYS, value: "http://$agenity-pods.$ns.svc:9091/keys"}
            - {name: SSL_CERT_FILE, value: /etc/internet/tools.crt}
          volumeMounts:
            - {name: way-out-token, mountPath: /var/run/agenity/way-out, readOnly: true}
            - {name: internet, mountPath: /etc/internet, readOnly: true}
      volumes:
        - name: way-out-token
          projected: {sources: [{serviceAccountToken: {path: token, audience: agenity-way-out, expirationSeconds: 600}}]}
        - {name: internet, configMap: {name: internet}}
END
  k rollout status deployment/agenity-way-out --timeout=120s > /dev/null
  k patch statefulset "$agenity" --patch-file "$work/patch" > /dev/null
  k rollout status "statefulset/$agenity" --timeout=240s > /dev/null
  open

  # The same person and the same folder. They try it, say yes, and try what they have.
  connector "$host" "$key"
  said=$(tried connectors/trial "$(cat "$work/yes")")
  say "with the way out: $said"
  [ "$said" = "works: It has 2 tools: weigh, tare." ] || fail "it does not work through the way out: $said"
  does POST connectors "$(cat "$work/yes")"
  said=$(tried connectors/scales/try)
  [ "$said" = "works: It has 2 tools: weigh, tare." ] || fail "it does not work after the yes: $said"
  if k exec "$agenity-0" -c chepherd -- timeout 5 bash -c "exec 3<> /dev/tcp/$at/443" 2> /dev/null; then fail "the network around Agenity is not closed any more"; fi

  # Agenity has the way out, so no agent runs beside it. What hal has written is in no repository, so it does not run, and the page says
  # where that lies. A person lets it begin anew: then it has a Pod, and so has a new one without a repository.
  within 120 "the page says why hal does not run" page_says hal "Each agent has a container of its own, and it has none yet"
  page_says hal "its files are in $lies" > /dev/null || fail "it does not say where the files of hal are: $(on_page hal)"
  does POST sessions/hal/start-fresh
  within 120 "hal runs in a Pod" works hal
  [ "$(k exec "$agenity-0" -c chepherd -- cat "$lies/shelf.txt")" = salt ] || fail "what hal had written is gone"
  starts ivy '{"place": ""}'
  within 120 "ivy runs in a Pod" works ivy
  if api POST sessions '{"name": "kim", "agent": "opencode", "team": "of-kim", "place": "here", "stat_sheet": {"model_tier": "own-lab/stand-in"}}' > "$work/answer"; then
    fail "an agent begins beside Agenity"
  fi
  say "beside Agenity: $(jq -r .error "$work/answer")"
  grep -qF "No agent runs in the container of Agenity itself" "$work/answer" || fail "it does not say why: $(cat "$work/answer")"
  said=$(beside_us)
  [ -z "$said" ] || fail "an agent runs in the container of Agenity: $said"

  # Nobody else gets a connection, and with the token of Agenity nobody gets into the cluster with it.
  said=$(k create token default --audience agenity-way-out | way_out "$host:443")
  [ "$said" = 407 ] || fail "another account gets something else than a no: $said"
  said=$(k create token "$us" | way_out "$host:443")
  [ "$said" = 407 ] || fail "a token that Agenity has for something else gets something else than a no: $said"
  for one in "$inside:443" "model.$ns.svc:443" "$at:443" "$host:80"; do
    said=$(k create token "$us" --audience agenity-way-out | way_out "$one")
    [ "$said" = 403 ] || fail "the way out answers $said for $one"
  done
  said=$(k create token "$us" --audience agenity-way-out | way_out "$host:443")
  [ "$said" = 200 ] || fail "the way out does not know Agenity by its token, so the lines above show nothing: $said"

  # One line for each, with four things in it.
  log=$(k logs deploy/agenity-way-out | grep '^{')
  # shellcheck disable=SC2001 # each line
  sed 's/^/   /' <<< "$log"
  jq -es --arg h "$host" 'all(keys == ["for", "host", "time", "verdict"]) and any(.for == "scales" and .host == $h and .verdict == "admitted")' <<< "$log" > /dev/null ||
    fail "the log of the way out does not say which connector went where"
  for one in "$key" Bearer eyJ "$at" /mcp; do
    if k logs deploy/agenity-way-out | grep -qF "$one"; then fail "the log of the way out says more than a host"; fi
  done
  seen "first the page said that the network may be closed for its host. With the way out it answered, without a word to anybody who runs the cluster. Another account got nothing there, and nothing led into the cluster. The agent that had run beside Agenity began anew in a Pod of its own when a person said so, its file is where it was, and no other begins there"
}

# to_makers has the lines of Agenity about the connections of its agents.
to_makers() { k logs "$agenity-0" -c chepherd | jq -cR 'fromjson? | select(type == "object" and has("verdict") and has("agent"))'; }
# its_maker <agent> <host> <other host>...: it answers over the host of its maker. What it runs has no way there, and it gets to no other host.
its_maker() {
  local who=$1 host=$2 one said
  shift 2
  if inside "$who" timeout 5 bash -c "exec 3<> /dev/tcp/$host/443" 2> /dev/null; then fail "the network around $who is not closed"; fi
  asks "$who" look 'look around'
  said=$(answer "$who" look 240)
  say "$who has answered: $said"
  [ "$said" = heard-42 ] || fail "that is not the answer of its model"
  "$engine" logs "$outside-makers" | grep -qx "heard $host" || fail "$host has not heard what the command of $who said"
  # shellcheck disable=SC2016
  inside "$who" sh -c 'grep -q ^HOME= ~/env-of-a-command && ! grep -q ^HTTPS_PROXY= ~/env-of-a-command' || fail "what $who runs goes to its maker too"
  for one in "$@"; do
    # shellcheck disable=SC2016
    said=$(inside "$who" sh -c 'curl -s -o /dev/null -w "%{http_connect}" -x http://127.0.0.1:9090 "https://$0/" || true' "$one")
    [ "$said" = 403 ] || fail "$who gets $said for $one"
    to_makers | jq -es --arg w "$who" --arg h "$one" 'any(.agent == $w and .host == $h and .verdict == "not-its-maker")' > /dev/null || fail "no line says that $who did not get to $one"
  done
  to_makers | jq -es --arg w "$who" --arg h "$host" 'any(.agent == $w and .host == $h and .verdict == "admitted")' > /dev/null || fail "no line says that $who got to $host"
}

point_17() {
  begin 17 "Agents on two makers answer where the network lets them go nowhere, each over its own maker, and no third host lets them in"
  local at=11.22.33.45 one log
  far makers --network "$outside-internet" --ip "$at" --volume "$work/makers:/makers:ro" \
    --volume "$PWD/internal/e2e/testdata/makers.mjs:/makers.mjs:ro" "$nodejs" node /makers.mjs /makers
  kubectl --namespace kube-system get configmap coredns -o json |
    jq --arg names "$at ${makers[*]}" '.data.Corefile |= sub("hosts \\{\n"; "hosts {\n        \($names)\n")' | kubectl replace -f - > /dev/null
  kubectl --namespace kube-system rollout restart deployment/coredns > /dev/null
  kubectl --namespace kube-system rollout status deployment/coredns --timeout=120s > /dev/null
  for one in "${makers[@]}"; do within 60 "the cluster knows $one" knows "$one" "$at"; done
  within 30 "a Pod that no rule holds reaches the makers" opens "$at" 443
  # As with elsewhere.kubernetes.network.internet=false: the agents reach Agenity and the names of the cluster.
  k get networkpolicy "$agenity-pods-elsewhere" -o json | jq 'del(.spec.egress[] | select(.to[0].ipBlock))' | k replace -f - > /dev/null

  # ida signs in to ChatGPT in her own terminal, with a code. Somebody has done that for the account of jon, whose login waits.
  starts ida '{"agent": "codex", "stat_sheet": {}}'
  within 240 "ida runs" works ida
  its_maker ida "${of_codex[0]}" "${of_claude[0]}" tools.example.com
  starts jon '{"agent": "claude-code", "stat_sheet": {}}'
  within 120 "jon asks for a sign-in" asks_sign_in jon
  # shellcheck disable=SC2016
  inside jon sh -c 'printf %s "$0" > /run/claude-login/.credentials.json' "$(jq -nc '{claudeAiOauth: {accessToken: "made-up", refreshToken: "made-up",
    expiresAt: ((now + 864000) * 1000 | floor), scopes: ["user:inference", "user:profile"], subscriptionType: "max"}}')"
  within 120 "jon runs" works jon
  its_maker jon "${of_claude[0]}" "${of_codex[0]}" tools.example.com

  # One line for each connection, with four things in it. The way out knows the maker, and not the agent.
  log=$(to_makers)
  # shellcheck disable=SC2001 # each line
  sed 's/^/   /' <<< "$log"
  jq -es 'all(keys == ["agent", "host", "time", "verdict"])' <<< "$log" > /dev/null || fail "the log of Agenity says more than that"
  k logs deploy/agenity-way-out | grep '^{' | jq -es '[.[] | select(.verdict == "admitted") | .host] | contains($ARGS.positional)' --args "${of_codex[0]}" "${of_claude[0]}" > /dev/null ||
    fail "they did not take the way out"
  seen "Codex and Claude Code answered over Agenity and the way out, each after a sign-in in its own container. The host of the other one and a third one gave them a no, and a line says that. Nobody has changed a value or a rule for it"
}

# One after the other. When one is not right, the others are shown all the same.
for one in "${points[@]}"; do
  answers_us > /dev/null 2>&1 || open
  set +e
  (
    set -e
    "point_$one"
  )
  code=$?
  set -e
  if [ "$code" != 0 ]; then
    echo "| $one | **not right** | |" >> "$work/rows"
    trouble "$one" 2>&1 || true
    tidy "$one" > "$work/tidy" 2>&1 || true
  fi
done
