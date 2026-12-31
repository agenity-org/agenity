package pods

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/places"
)

// namespace is one of a cluster: it keeps what is made there, and does not take a name twice.
type namespace struct {
	mu     sync.Mutex
	has    map[string]object // by kind and name
	refuse func(r *http.Request) string
}

func (n *namespace) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	defer n.mu.Unlock()
	no := func(code int, message string) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(object{"kind": "Status", "code": code, "message": message})
	}
	at := strings.TrimPrefix(r.URL.Path, "/api/v1/namespaces/agents/")
	if n.refuse != nil {
		if message := n.refuse(r); message != "" {
			no(http.StatusForbidden, message)
			return
		}
	}
	if r.Method == http.MethodPost {
		var asked object
		_ = json.NewDecoder(r.Body).Decode(&asked)
		at += "/" + asked["metadata"].(object)["name"].(string)
		if n.has[at] != nil {
			no(http.StatusConflict, "already exists")
			return
		}
		n.has[at] = asked
	}
	if n.has[at] == nil {
		no(http.StatusNotFound, "not found")
		return
	}
	_ = json.NewEncoder(w).Encode(n.has[at])
}

func (n *namespace) all(kind string) (names []string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for at := range n.has {
		if strings.HasPrefix(at, kind+"/") {
			names = append(names, path.Base(at))
		}
	}
	return names
}

// installation is the starter of one installation in that namespace.
func (n *namespace) installation(t *testing.T, owner string) *Pods {
	t.Helper()
	srv := httptest.NewServer(n)
	t.Cleanup(srv.Close)
	p := New(&Cluster{Address: srv.URL, Client: srv.Client()}, Settings{Namespace: "agents", Owner: owner, AgentImage: "example.org/agent:1", Accounts: true, AccountClass: "gp3"})
	p.synced, p.owner = true, object{}
	return p
}

func onAccount(id, account string) places.Order {
	return places.Order{ID: id, CPUs: 2, MemoryMiB: 4096, Stays: true, SignIn: account}
}

// madeUpAccount is one that nobody has.
const madeUpAccount = "claude-1a2b3c4d"

// Two installations are in one namespace, and both have an account of the same ID. Neither ever
// names the disk of the other one, and none of their Pods goes to those of the other one.
func TestTwoInstallationsInOneNamespace(t *testing.T) {
	long := strings.Repeat("a-workspace-with-a-long-name-", 2) // 58 characters, the same in both
	for name, owners := range map[string][2]string{
		"one name begins with the other": {"workspace-agenity", "workspace-agenity-test"},
		"names that are cut":             {long + "one", long + "two"},
	} {
		n := &namespace{has: map[string]object{}}
		of := map[string]string{} // the claim of an installation
		for i, owner := range owners {
			p := n.installation(t, owner)
			for _, id := range []string{"a", "b"} {
				if _, err := p.Start(t.Context(), onAccount(id+owner[len(owner)-3:], madeUpAccount)); err != nil {
					t.Fatalf("%s: %s: %v", name, owner, err)
				}
				pod := n.has["pods/agenity-"+id+owner[len(owner)-3:]]
				spec, _ := json.Marshal(pod["spec"])
				labels := pod["metadata"].(object)["labels"].(object)
				claim := p.claimOf(madeUpAccount)
				if len(claim) > 63 || !strings.Contains(string(spec), `"persistentVolumeClaim":{"claimName":"`+claim+`"}`) || strings.Count(string(spec), "claimName") != 1 {
					t.Errorf("%s: the Pod of %s has %s, want the claim %s", name, owner, spec, claim)
				}
				if p.claimOf("claude-9f9f9f9f") == claim {
					t.Errorf("%s: two accounts of %s have the claim %s", name, owner, claim)
				}
				made := n.has["persistentvolumeclaims/"+claim]
				if made == nil || made["metadata"].(object)["labels"].(object)[labelOwner] != owner {
					t.Errorf("%s: the claim of %s is %v", name, owner, made)
				}
				of[owner] = claim
				// The first Pod of an account goes anywhere only when it matches itself.
				terms := pod["spec"].(object)["affinity"].(object)["podAffinity"].(object)["requiredDuringSchedulingIgnoredDuringExecution"].([]any)
				wants := terms[0].(object)["labelSelector"].(object)["matchLabels"].(object)
				if len(terms) != 1 || len(wants) != 2 || wants[labelOwner] != owner || wants[labelAccount] != madeUpAccount || terms[0].(object)["topologyKey"] != "kubernetes.io/hostname" {
					t.Errorf("%s: a Pod of %s goes to %v", name, owner, terms)
				}
				for label, value := range wants {
					if labels[label] != value {
						t.Errorf("%s: a Pod of %s does not match itself: %s is %v", name, owner, label, labels[label])
					}
				}
			}
			if claims := n.all("persistentvolumeclaims"); len(claims) != i+1 {
				t.Errorf("%s: %d installations with two agents each on one account have the claims %v", name, i+1, claims)
			}
		}
		if of[owners[0]] == of[owners[1]] {
			t.Errorf("%s: both have %s", name, of[owners[0]])
		}
	}
}

// A claim that is there is taken only when its labels say that it is that of this account in this
// installation. The name alone can be that of somebody else.
func TestAClaimOfSomebodyElse(t *testing.T) {
	n := &namespace{has: map[string]object{}}
	// Both come to the name x-account-account-y.
	if _, err := n.installation(t, "x").Start(t.Context(), onAccount("a", "account-y")); err != nil {
		t.Fatal(err)
	}
	other := n.installation(t, "x-account")
	if a, b := other.claimOf("y"), n.installation(t, "x").claimOf("account-y"); a != b {
		t.Fatalf("this test wants one name for two: %s and %s", a, b)
	}
	_, err := other.Start(t.Context(), onAccount("b", "y"))
	if places.CodeOf(err) != places.Conflict || !strings.Contains(err.Error(), "is not that of this account in this installation") {
		t.Errorf("the disk of another installation: %v", err)
	}
	for what, labels := range map[string]object{
		"without a label":             {},
		"of another account":          {labelOwner: "agenity", labelAccount: "claude-9f9f9f9f"},
		"of nobody":                   {labelAccount: madeUpAccount},
		"of an installation, no more": {labelOwner: "agenity"},
	} {
		p := n.installation(t, "agenity")
		n.has["persistentvolumeclaims/"+p.claimOf(madeUpAccount)] = object{"metadata": object{"labels": labels}}
		if _, err := p.Start(t.Context(), onAccount("c", madeUpAccount)); places.CodeOf(err) != places.Conflict {
			t.Errorf("a disk %s: %v", what, err)
		}
	}
	if pods := n.all("pods"); len(pods) != 1 {
		t.Errorf("the Pods %v, want only the first one", pods)
	}
}

// What the cluster has to say about the claim reaches people, and a claim that is there needs no
// room.
func TestTheClaimOfAnAccount(t *testing.T) {
	n := &namespace{has: map[string]object{}}
	p := n.installation(t, "agenity")
	const quota = `persistentvolumeclaims "agenity-account-claude-1a2b3c4d" is forbidden: exceeded quota: disks, requested: persistentvolumeclaims=1,requests.storage=1Gi, used: persistentvolumeclaims=5,requests.storage=20Gi, limited: persistentvolumeclaims=5,requests.storage=20Gi`
	n.refuse = func(r *http.Request) string {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/persistentvolumeclaims") {
			return quota
		}
		return ""
	}
	const want = `The share of the cluster that this installation has is full. disk space (requests.storage): 20 GB of 20 GB are taken, and this needs 1 GB; disks (persistentvolumeclaims): 5 of 5 are taken, and this needs 1. Whoever runs the cluster can raise the quota "disks".`
	if _, err := p.Start(t.Context(), onAccount("a", madeUpAccount)); !places.IsFull(err) || err.Error() != want {
		t.Errorf("no disk is left: %v, want %s", err, want)
	}
	if len(n.has) != 0 {
		t.Errorf("a Pod without its disk: %v", n.has)
	}
	was := n.refuse
	n.refuse = nil
	if _, err := p.Start(t.Context(), onAccount("a", madeUpAccount)); err != nil {
		t.Fatal(err)
	}
	claim := n.has["persistentvolumeclaims/agenity-account-claude-1a2b3c4d"]
	if spec, _ := json.Marshal(claim["spec"]); string(spec) != `{"accessModes":["ReadWriteOnce"],"resources":{"requests":{"storage":"1Gi"}},"storageClassName":"gp3"}` {
		t.Errorf("the claim is %s", spec)
	}
	if claim["metadata"].(object)["ownerReferences"] != nil {
		t.Error("the claim has an owner, and goes away with it")
	}
	n.refuse = was
	if _, err := p.Start(t.Context(), onAccount("b", madeUpAccount)); err != nil {
		t.Errorf("its disk is there, and it needs no other one: %v", err)
	}
	// An agent without a sign-in of Claude has nothing of it.
	if _, err := p.Start(t.Context(), onAccount("c", "")); err != nil {
		t.Fatal(err)
	}
	pod, _ := json.Marshal(n.has["pods/agenity-c"])
	if text := string(pod); strings.Contains(text, "persistentVolumeClaim") || strings.Contains(text, "ffinity") || strings.Contains(text, labelAccount) || strings.Contains(text, "fsGroupChangePolicy") {
		t.Errorf("without an account the Pod is %s", text)
	}
	n.refuse = func(r *http.Request) string {
		if strings.Contains(r.URL.Path, "/persistentvolumeclaims") {
			return "cannot get resource"
		}
		return ""
	}
	if _, err := p.Start(t.Context(), onAccount("d", madeUpAccount)); places.CodeOf(err) != places.NotPossible || !strings.Contains(err.Error(), "the disk for the sign-in of its account: cannot get resource") {
		t.Errorf("without the right for it: %v", err)
	}
}

// Why a Pod waits when the one computer that it can go to is full. Nobody needs another computer
// for that, and the words of the scheduler say it to nobody.
func TestTheComputerOfAnAccountIsFull(t *testing.T) {
	const more = " preemption: 0/3 nodes are available: 3 No preemption victims found for incoming pod."
	for message, want := range map[string]string{
		"0/3 nodes are available: 1 Insufficient memory, 2 node(s) didn't match pod affinity rules." + more:                                                                     "All agents of one Claude account share one computer of the cluster, and that one does not have enough memory free now. It begins as soon as another one of them ends.",
		"0/3 nodes are available: 1 node(s) were unschedulable, 2 node(s) didn't match pod affinity rules." + more:                                                              "All agents of one Claude account share one computer of the cluster, and that one does not have room for it now.",
		"0/3 nodes are available: 1 Insufficient cpu, 2 node(s) had volume node affinity conflict." + more:                                                                      "The disk with the sign-in of its Claude account is in one part of the cluster, and no computer there has enough processors free now.",
		"0/3 nodes are available: 1 node(s) had untolerated taint {node.kubernetes.io/unreachable: }, 2 node(s) didn't match pod affinity rules." + more:                        "All agents of one Claude account share one computer of the cluster, and that one does not answer. It begins as soon as that computer is back.",
		"0/3 nodes are available: 1 node(s) had untolerated taint {node.kubernetes.io/not-ready: }, 2 node(s) had volume node affinity conflict." + more:                        "All agents of one Claude account share one computer of the cluster, and that one does not answer.",
		"0/3 nodes are available: 1 node(s) had untolerated taint {node.kubernetes.io/unreachable: }, 2 node(s) didn't match PersistentVolume's node affinity." + more:          "All agents of one Claude account share one computer of the cluster, and that one does not answer.",
		"0/3 nodes are available: 1 Insufficient memory, 1 node(s) had untolerated taint {node.kubernetes.io/unreachable: }, 1 node(s) didn't match pod affinity rules." + more: "All agents of one Claude account share one computer of the cluster, and that one does not have enough memory free now.",
		"0/3 nodes are available: 1 node(s) had untolerated taint {node.kubernetes.io/unreachable: }, 2 Insufficient memory." + more:                                            "No computer of the cluster has enough memory free now.",
		"0/3 nodes are available: 1 Insufficient memory, 1 node(s) didn't match PersistentVolume's node affinity, 1 node(s) had untolerated taint(s)." + more:                   "The disk with the sign-in of its Claude account is in one part of the cluster, and no computer there has enough memory free now.",
		"0/3 nodes are available: 1 node(s) didn't match pod affinity rules, 2 node(s) had untolerated taint(s)." + more:                                                        "All agents of one Claude account share one computer of the cluster, and that one takes nobody now: it does not answer, or it is kept for something else.",
		"0/3 nodes are available: 1 node(s) didn't match PersistentVolume's node affinity, 1 node(s) had untolerated taint(s), 1 node(s) were unschedulable." + more:            "The disk with the sign-in of its Claude account is in one part of the cluster, and no computer there has room for it now.",
		"0/3 nodes are available: 3 Insufficient memory." + more:                                                                                                                "No computer of the cluster has enough memory free now.",
		"0/3 nodes are available: 3 node(s) had untolerated taint {a: b}.":                                                                                                      "0/3 nodes are available: 3 node(s) had untolerated taint",
	} {
		if got := noNode(message, false); !strings.HasPrefix(got, want) {
			t.Errorf("%s\nis said as: %s\nwant: %s", message, got, want)
		}
	}
}

// The computer with the disk of an account dies. The scheduler does not say so: these are its words in
// a real cluster (1.37), where the other taint is that of the control plane. But another Pod of the
// account cannot end there. So whoever waits reads the reason, also when it waited before that was
// known, and nobody on another account reads it.
func TestTheComputerOfAnAccountIsSilent(t *testing.T) {
	const words = "0/3 nodes are available: 1 node(s) didn't match PersistentVolume's node affinity, 2 node(s) had untolerated taint(s). preemption: 0/3 nodes are available: 3 Preemption is not helpful for scheduling."
	const silent, unknown = "that one does not answer. It begins as soon as that computer is back.", "no computer there takes it now: it does not answer, or it is kept for something else."
	p := New(&Cluster{}, Settings{Namespace: "agents", Owner: "agenity", Late: 100 * time.Millisecond})
	take := func(id, account, more, status string) {
		t.Helper()
		var one pod
		must(t, json.Unmarshal([]byte(fmt.Sprintf(`{"metadata":{"name":"agenity-%s","labels":{"agenity.org/order":%q,"agenity.org/account":%q}%s},"status":%s}`, id, id, account, more, status)), &one))
		p.mu.Lock()
		defer p.mu.Unlock()
		p.takeLocked(&one)
		p.changedLocked()
	}
	reads := func(id, want string) {
		t.Helper()
		p.mu.Lock()
		defer p.mu.Unlock()
		if s := p.known[id].status; s.State != places.Waiting || !strings.Contains(s.Reason, want) {
			t.Errorf("%s: %s, %q, want %q", id, s.State, s.Reason, want)
		}
	}
	const runs = `{"phase":"Running","containerStatuses":[{"ready":true,"state":{"running":{}}}]}`
	waits := fmt.Sprintf(`{"phase":"Pending","conditions":[{"type":"PodScheduled","status":"False","reason":"Unschedulable","message":%q}]}`, words)
	take("old", madeUpAccount, "", runs)
	take("before", madeUpAccount, "", waits)
	take("other", "claude-0f0f0f0f", "", waits)
	reads("before", unknown)
	take("old", madeUpAccount, `,"deletionTimestamp":"2026-12-31T00:00:00Z","deletionGracePeriodSeconds":0`, runs)
	reads("before", unknown) // it still has time to end
	eventually(t, "its computer counts as gone", func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.known["old"].status.State == places.Gone
	})
	reads("before", silent)
	take("after", madeUpAccount, "", waits)
	reads("after", silent)
	reads("other", unknown)
	p.mu.Lock() // the computer is back, or somebody took it out of the cluster
	p.awayLocked("old")
	p.mu.Unlock()
	reads("after", unknown)
}
