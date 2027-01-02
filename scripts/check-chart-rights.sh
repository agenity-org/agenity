#!/usr/bin/env bash
# The Helm chart gives the daemon's Pod no rights in the cluster: agents that run beside the
# daemon in that Pod could use them. Agents have Pods of their own by default: a second account may
# create Pods and the disks for sign-ins, and it may do nothing else.
set -euo pipefail
cd "$(dirname "$0")/.."

roles() {
	helm template chepherd deploy/chart "$@" | { grep -E '^kind: (Cluster)?Role(Binding)?$' || true; }
}

without=$(roles --set elsewhere.kubernetes.enabled=false)
if [ -n "$without" ]; then
	printf 'FAIL: the chart gives rights in the cluster that nothing of it uses:\n%s\n' "$without"
	exit 1
fi

# Whoever sets nothing gets a Pod for each agent, with a disk for each account, and none beside Agenity.
same() { helm template chepherd deploy/chart "$@"; }
if [ "$(same)" != "$(same --set elsewhere.kubernetes.enabled=true,elsewhere.kubernetes.signIns.enabled=true,elsewhere.beside=false)" ]; then
	echo "FAIL: with its own settings the chart does not give each agent a Pod of its own"
	exit 1
fi
if same | grep -q AGENITY_AGENTS_BESIDE || [ "$(same --set elsewhere.beside=true | grep -A1 'name: AGENITY_AGENTS_BESIDE$' | grep -c 'value: "1"$')" != 1 ]; then
	echo "FAIL: agents run beside Agenity where nobody allows it, or not where somebody does"
	exit 1
fi

# The rights with agents in Pods of their own, and who gets them.
asked=$(helm template chepherd deploy/chart --set elsewhere.kubernetes.enabled=true,elsewhere.kubernetes.signIns.enabled=false |
	{ grep -E -A1 '^    resources: |^  - kind: ServiceAccount$' || true; } | grep -E 'resources:|verbs:|name:' | sed 's/^ *//')
want='resources: ["pods"]
verbs: ["create", "get", "list", "watch", "delete"]
name: chepherd-pods'
if [ "$asked" != "$want" ]; then
	printf 'FAIL: with elsewhere.kubernetes.enabled=true the chart gives:\n%s\n' "$asked"
	exit 1
fi

# The right to create Pods never comes without the policy that holds it to one form, and no
# image without a fixed tag.
on() { helm template chepherd deploy/chart --set elsewhere.kubernetes.enabled=true,elsewhere.kubernetes.signIns.enabled=false "$@" 2>&1; }
if [ "$(on | grep -cE '^kind: ValidatingAdmissionPolicy(Binding)?$')" != 2 ]; then
	echo "FAIL: elsewhere.kubernetes.enabled=true comes without the policy for the form of the Pods"
	exit 1
fi
# A cluster with a policy of its own gets nothing that counts outside the namespace.
if on --set elsewhere.kubernetes.admissionPolicy=false | grep -E '^kind: (Cluster|ValidatingAdmission)'; then
	echo "FAIL: without its own policy the chart still has an object of the whole cluster"
	exit 1
fi
if on | grep -E '^kind: Cluster'; then
	echo "FAIL: the chart gives a right in the whole cluster"
	exit 1
fi
for wrong in elsewhere.kubernetes.image.tag=latest 'elsewhere.kubernetes.images={example.org/speech}'; do
	if on --set "$wrong" | grep -q '^kind: '; then
		echo "FAIL: the chart takes an image without a fixed tag: $wrong"
		exit 1
	fi
done

# Whoever takes the sign-ins out gets no volume for them. One for all accounts is no right in the
# cluster, Agenity and the Pods see the same one, and where one node only can have it the Pods go there.
shared() { on --set elsewhere.kubernetes.signIns.enabled=true --set elsewhere.kubernetes.signIns.volume=shared "$@"; }
if on | grep -qE 'sign-ins|SIGN_INS|account-claims|persistentvolumeclaims'; then
	echo "FAIL: the sign-ins lie on a volume of their own, although they are switched off"
	exit 1
fi
if [ "$(shared | grep -cE '^kind: PersistentVolumeClaim$|^    - ReadWriteMany$|mountPath: /home/chepherd/.local/state/chepherd-v05/claude-accounts$|claimName: chepherd-sign-ins$|- --sign-ins=chepherd-sign-ins$|name: AGENITY_PODS_SIGN_INS$')" != 6 ]; then
	echo "FAIL: Agenity and the Pods of agents do not get the same volume with the sign-ins"
	exit 1
fi
if shared | grep -q -- --beside= || ! shared --set elsewhere.kubernetes.signIns.accessMode=ReadWriteOnce | grep -q -- '--beside=app.kubernetes.io/name=chepherd,app.kubernetes.io/instance=chepherd$'; then
	echo "FAIL: the Pods do not go where the volume with the sign-ins can be"
	exit 1
fi
if shared --set elsewhere.kubernetes.signIns.existingClaim=mine | grep -q '^kind: PersistentVolumeClaim$' || shared --set elsewhere.kubernetes.namespace=other | grep -q '^kind: '; then
	echo "FAIL: the chart takes a volume that the Pods of agents cannot have, or makes one beside that of the installation"
	exit 1
fi

# With a disk for each account the program may make one, never take one away, and a rule of its own
# holds it to one form. Agenity gets no disk of these.
each() { on --set elsewhere.kubernetes.signIns.enabled=true "$@"; }
if [ "$(each | grep -A1 'resources: \["persistentvolumeclaims"\]$' | sed -n 's/^    verbs: //p')" != '["create", "get"]' ]; then
	echo "FAIL: the program that creates Pods does not have the two rights for the disks of accounts, or has more"
	exit 1
fi
if [ "$(each | grep -cE '^kind: ValidatingAdmissionPolicy(Binding)?$')" != 4 ] || [ "$(each | grep -A1 'name: AGENITY_PODS_SIGN_INS$' | grep -c 'value: account$')" != 1 ] ||
	[ "$(each | grep -c -- '- --account-claims$')" != 1 ] || each | grep -qE 'mountPath: .*/claude-accounts$|^kind: PersistentVolumeClaim$|- --sign-ins='; then
	echo "FAIL: a disk for each account comes without its rule, or together with the one for all"
	exit 1
fi
if each --set elsewhere.kubernetes.signIns.volume=both | grep -q '^kind: '; then
	echo "FAIL: the chart takes a way for the sign-ins that nobody knows"
	exit 1
fi

# A cluster that calls an Agenity somewhere else gets the small program and nothing of Agenity itself.
# It may read and write one Secret, by its name, and has no way in from outside.
home() { helm template here deploy/chart --namespace agenity --set-string home.line=bWFkZS11cA "$@"; }
if [ "$(home | grep -E '^kind: ' | sort -u | tr -d '\n')" != "kind: Deploymentkind: NetworkPolicykind: Rolekind: RoleBindingkind: Secretkind: Servicekind: ServiceAccountkind: ValidatingAdmissionPolicykind: ValidatingAdmissionPolicyBinding" ] ||
	[ "$(home | grep -c '^kind: Deployment$')" != 1 ]; then
	echo "FAIL: a cluster that calls gets something else than the program that creates Pods"
	exit 1
fi
if [ "$(home | grep -A2 'resources: \["secrets"\]$' | tail -2 | sed 's/^ *//' | tr '\n' ' ')" != 'resourceNames: ["here-chepherd-pods-line"] verbs: ["get", "update"] ' ]; then
	echo "FAIL: in a cluster that calls the program does not have the right to its own Secret alone"
	exit 1
fi
if home | grep -qE 'type: (NodePort|LoadBalancer)|nodePort:|hostPort:|hostNetwork: true|- --from=' || ! home | grep -q 'type: ClusterIP$'; then
	echo "FAIL: a cluster that calls has a way in"
	exit 1
fi
# The token of the command is in that Secret and in no argument, which everybody with a look at the Pod reads.
if [ "$(home | grep -c 'bWFkZS11cA\|YldGa1pTMTFjQQ')" != 1 ]; then
	echo "FAIL: the token of the command does not lie in the Secret alone"
	exit 1
fi

# Agenity writes on the disk that it is given, and not beside it.
if [ "$(helm template chepherd deploy/chart | grep -oE '(--state-dir=|mountPath: )/home/chepherd/[^ ]+$' | grep -o '/.*' | sort | uniq -c | tr -s ' ' | cut -d' ' -f2)" != 2 ]; then
	echo "FAIL: the data of Agenity does not lie on the disk of the chart"
	exit 1
fi

# What the installation has connected from the start is there, each thing where Agenity looks for it.
if [ "$(helm template chepherd deploy/chart --set 'connectors.connected={dale,fell}' --set 'connectors.files.a\.yaml=x' | grep -cE 'mountPath: /etc/agenity/connectors$|^  a.yaml: x$|^    connectors: \["dale","fell"\]$|name: chepherd-connectors$')" != 5 ]; then
	echo "FAIL: what the installation has connected is not in the chart"
	exit 1
fi

# What the installation brings lies where Agenity looks for it.
if [ "$(helm template chepherd deploy/chart --set 'register.files.a\.yaml=x' --set register.keysSecret=k | grep -cE 'mountPath: /etc/agenity/(register|keys)$|^  a.yaml: x$|secretName: k$')" != 4 ]; then
	echo "FAIL: the files of the installation do not get to Agenity"
	exit 1
fi

# What opens the things of each person comes from the place that the installation names, and from no other.
own='name: AGENITY_OWN_SECRET_FILE$|value: /etc/agenity/own/secret$|mountPath: /etc/agenity/own$'
if [ "$(helm template chepherd deploy/chart --set own.secret=k | grep -cE "$own|secretName: k$")" != 4 ] ||
	[ "$(helm template chepherd deploy/chart --set own.secretProviderClass=k | grep -cE "$own|driver: secrets-store.csi.k8s.io$|secretProviderClass: k$")" != 5 ] ||
	helm template chepherd deploy/chart | grep -qE "$own"; then
	echo "FAIL: the secret for what each person has here does not get to Agenity"
	exit 1
fi

# The databases that help the Library: each with its address and its password as a file, only where one is named.
stores='name: (AGENITY_(NEO4J|PGVECTOR)_[A-Z_]+|neo4j|pgvector)$|value: "?(bolt|postgres)://|value: /etc/agenity/(neo4j|pgvector)/password$|mountPath: /etc/agenity/(neo4j|pgvector)$'
if [ "$(helm template chepherd deploy/chart --set knowledge.neo4j.address=bolt://n:7687 --set knowledge.neo4j.secret=k --set knowledge.pgvector.address=postgres://a@p/d --set knowledge.pgvector.secretProviderClass=c | grep -cE "$stores|secretName: k$|secretProviderClass: c$")" != 17 ] ||
	[ "$(helm template chepherd deploy/chart --set knowledge.neo4j.address=bolt://n:7687 | grep -cE "$stores")" != 3 ] ||
	helm template chepherd deploy/chart --set knowledge.neo4j.secret=k | grep -qE "$stores"; then
	echo "FAIL: the databases that help the Library do not get to Agenity as they are named"
	exit 1
fi

# A sign-in at a Git server comes back to the address that the installation names.
if ! helm template chepherd deploy/chart --set chepherd.publicURL=https://a.example.com | grep -qE '^ +- --public-url=https://a.example.com$' || helm template chepherd deploy/chart | grep -q -- --public-url; then
	echo "FAIL: chepherd.publicURL does not get to Agenity"
	exit 1
fi

# The small voice has no rights either, and only Agenity gets to it.
voice() { helm template chepherd deploy/chart --set voice.small.enabled=true,elsewhere.kubernetes.enabled=false; }
if voice | grep -E '^kind: (Cluster)?Role(Binding)?$'; then
	echo "FAIL: the voice comes with rights in the cluster"
	exit 1
fi
if [ "$(voice | grep -c '^kind: NetworkPolicy$')" != 1 ] || ! voice | grep -A1 'name: AGENITY_VOICE_SMALL_URL' | grep -q 'value: http://chepherd-voice.default.svc:8080$'; then
	echo "FAIL: the voice is open to everybody, or Agenity does not know where it is"
	exit 1
fi

echo "OK: the daemon has no rights in the cluster, and the program that creates Pods has the few that it needs"
