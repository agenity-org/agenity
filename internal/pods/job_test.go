package pods

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/places"
)

// aRound is the order for a round of checks (internal/delivery).
var aRound = places.Order{ID: "r1-abcdefgh", Name: "a round of checks", Job: true, CPUs: 4, MemoryMiB: 4096, DiskMiB: 10 << 10, EndsAfter: 30 * time.Minute,
	Arguments: []string{"round-box", "first"}, Settings: map[string]string{"AGENITY_LINE": "a pass"}}

// All that a Pod of a round has. A change here is a change of what the code of an agent finds.
func TestTheFormOfAJob(t *testing.T) {
	s := &Settings{Owner: "agenity", AgentImage: "example.org/agent:1", CPUs: 4, MemoryMiB: 8192, Disk: "10Gi", AskMilliCPU: 100, AskMemoryMiB: 100}
	form, err := s.form(aRound)
	must(t, err)
	b, _ := json.MarshalIndent(form["spec"], "", " ")
	const want = `{
 "activeDeadlineSeconds": 1800,
 "automountServiceAccountToken": false,
 "containers": [{
  "args": ["round-box", "first"],
  "command": ["/usr/local/bin/agenity"],
  "env": [{"name": "AGENITY_LINE", "value": "a pass"}],
  "image": "example.org/agent:1",
  "name": "main",
  "resources": {
   "limits": {"cpu": "4", "ephemeral-storage": "11264Mi", "memory": "4096Mi"},
   "requests": {"cpu": "1000m", "ephemeral-storage": "11264Mi", "memory": "4096Mi"}
  },
  "securityContext": {"allowPrivilegeEscalation": false, "capabilities": {"drop": ["ALL"]}, "privileged": false, "readOnlyRootFilesystem": true},
  "terminationMessagePolicy": "FallbackToLogsOnError",
  "volumeMounts": [{"mountPath": "/home/agent", "name": "home"}, {"mountPath": "/tmp", "name": "tmp"}],
  "workingDir": "/home/agent"
 }],
 "dnsConfig": {"nameservers": ["127.0.0.1"]},
 "dnsPolicy": "None",
 "enableServiceLinks": false,
 "restartPolicy": "Never",
 "securityContext": {"fsGroup": 1000, "runAsGroup": 1000, "runAsNonRoot": true, "runAsUser": 1000, "seccompProfile": {"type": "RuntimeDefault"}},
 "terminationGracePeriodSeconds": 1,
 "tolerations": [
  {"effect": "NoExecute", "key": "node.kubernetes.io/unreachable", "operator": "Exists", "tolerationSeconds": 60},
  {"effect": "NoExecute", "key": "node.kubernetes.io/not-ready", "operator": "Exists", "tolerationSeconds": 60}
 ],
 "volumes": [{"emptyDir": {"sizeLimit": "11264Mi"}, "name": "home"}, {"emptyDir": {"medium": "Memory", "sizeLimit": "512Mi"}, "name": "tmp"}]
}`
	var a, z any
	must(t, json.Unmarshal(b, &a))
	must(t, json.Unmarshal([]byte(want), &z))
	is, _ := json.Marshal(a)
	be, _ := json.Marshal(z)
	if string(is) != string(be) {
		t.Errorf("the Pod of a round is\n%s\nand should be\n%s", is, be)
	}
	labels := form["metadata"].(object)["labels"].(object)
	if labels["agenity.org/runs"] != "job" || labels["app.kubernetes.io/name"] != "agenity-job" {
		t.Errorf("its labels are %v", labels)
	}
	if got := (*Settings).keeps(s, aRound); got != "The cluster keeps 4 GB of memory and 1 processor for it. It can use up to 4 GB and 4 processors." {
		t.Errorf("%q", got)
	}
	big := aRound
	big.DiskMiB = 11 << 10
	if _, err := s.form(big); places.CodeOf(err) != places.BadOrder {
		t.Errorf("a disk larger than the most: %v", err)
	}
}

func TestHowMuchOneJobGets(t *testing.T) {
	for amount, want := range map[string]int{"10Gi": 10 << 10, "512Mi": 512, "1.5Gi": 1536, "2G": 1907, "1073741824": 1024, "": 0, "x": 0, "9e9": 0, "Gi": 0, "1Ei": 0} {
		if got := mebibytes(amount); got != want {
			t.Errorf("%q is %d MB, want %d", amount, got, want)
		}
	}
	// Whoever starts a round asks for it, and one that is older does not know the question.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/most" {
			refuse(w, places.ErrNotThere)
		}
	}))
	defer srv.Close()
	k := &places.Kubernetes{Address: srv.URL, TokenFile: "/dev/null"}
	if _, err := k.Facts(t.Context()); places.CodeOf(err) != places.NotPossible || !strings.Contains(err.Error(), "from before Agenity had boxes") {
		t.Errorf("an older one: %v", err)
	}
}

// How the cluster ends a job over its limits, in the words of the kubelet.
func TestAJobOverItsLimits(t *testing.T) {
	for message, disk := range map[string]bool{
		"Pod ephemeral local storage usage exceeds the total limit of containers 11Gi. ":                                                             true,
		`Usage of EmptyDir volume "home" exceeds the limit "11Gi". `:                                                                                 true,
		`Container main exceeded its local ephemeral storage limit "11Gi". `:                                                                         true,
		"The node was low on resource: ephemeral-storage. Threshold quantity: 10Gi, available: 9Gi. Container main was using 8Gi, request is 11Gi, ": false,
		"The node was low on resource: memory. ":                                                                                                     false,
	} {
		var p pod
		text, _ := json.Marshal(object{"metadata": object{"labels": object{labelKind: job}}, "status": object{"phase": "Failed", "reason": "Evicted", "message": message}})
		must(t, json.Unmarshal(text, &p))
		s := p.status()
		if s.Disk != disk || !s.Job || (s.State == places.Failed) != disk || (s.State == places.Gone) == disk {
			t.Errorf("%q: %+v", message, s)
		}
	}
}

// What the policy of the chart takes for a round, and which of the network policies count for it.
func TestTheClusterTakesTheFormOfAJob(t *testing.T) {
	admin := apiServer(t)
	const ns = "agents"
	must(t, admin.call(t.Context(), "POST", "/api/v1/namespaces", nil, object{"apiVersion": "v1", "kind": "Namespace", "metadata": object{
		"name": ns, "labels": object{"pod-security.kubernetes.io/enforce": "restricted"},
	}}, nil))
	must(t, admin.call(t.Context(), "POST", "/api/v1/namespaces/"+ns+"/serviceaccounts", nil, object{"apiVersion": "v1", "kind": "ServiceAccount", "metadata": object{"name": "default"}}, nil))
	args := install(t, admin, ns)
	own, _ := as(t, admin, ns, "agents-chepherd-pods")
	p := New(own, Settings{Namespace: ns, Owner: flag(args, "owner"), AgentImage: flag(args, "agent-image"), Images: []string{flag(args, "image")}, CPUs: 4, MemoryMiB: 8192, Disk: flag(args, "most-disk")})
	owner, err := own.itself()
	must(t, err)
	with := func(o places.Order, change func(pod, spec, main object)) error {
		form, err := p.form(o)
		must(t, err)
		b, _ := json.Marshal(form)
		var pod object
		must(t, json.Unmarshal(b, &pod))
		pod["metadata"].(object)["ownerReferences"] = []any{owner}
		spec := pod["spec"].(object)
		change(pod, spec, spec["containers"].([]any)[0].(object))
		return own.call(t.Context(), "POST", p.path(""), map[string][]string{"dryRun": {"All"}, "fieldValidation": {"Strict"}}, pod, nil)
	}
	const itsForm = "is the program of Agenity for it"
	label := func(name, value string) func(pod, _, _ object) {
		return func(pod, _, _ object) { pod["metadata"].(object)["labels"].(object)[name] = value }
	}
	refused := map[string]struct {
		says   string
		change func(pod, spec, main object)
	}{
		"another program":              {itsForm, func(_, _, main object) { main["command"] = []any{"sh"} }},
		"another part of the program":  {itsForm, func(_, _, main object) { main["args"] = []any{"pods"} }},
		"another image of the chart":   {itsForm, func(_, _, main object) { main["image"] = "example.org/speech:1" }},
		"an image of somebody":         {"not one of the settings", func(_, _, main object) { main["image"] = "example.org/other" }},
		"the names of the cluster":     {itsForm, func(_, spec, _ object) { spec["dnsPolicy"] = "ClusterFirst"; delete(spec, "dnsConfig") }},
		"another server for names":     {itsForm, func(_, spec, _ object) { spec["dnsConfig"] = object{"nameservers": []any{"192.0.2.1"}} }},
		"names to try":                 {itsForm, func(_, spec, _ object) { spec["dnsConfig"].(object)["searches"] = []any{"example.org"} }},
		"no end":                       {itsForm, func(_, spec, _ object) { delete(spec, "activeDeadlineSeconds") }},
		"the network of an agent":      {"the labels of Agenity", label("agenity.org/runs", "agent")},
		"a kind that nobody knows":     {"the labels of Agenity", label("agenity.org/runs", "other")},
		"the label of another program": {"the labels of Agenity", label("app.kubernetes.io/name", "agenity-agent")},
		"a key of the cluster":         {"no account and no token", func(_, spec, _ object) { spec["automountServiceAccountToken"] = true }},
		"a Secret": {"read no Secret", func(_, _, main object) {
			main["env"] = []any{object{"name": "X", "valueFrom": object{"secretKeyRef": object{"name": "a", "key": "b"}}}}
		}},
		"the volume of somebody": {"empty folders", func(_, spec, _ object) {
			spec["volumes"] = append(spec["volumes"].([]any), object{"name": "c", "persistentVolumeClaim": object{"claimName": "x"}})
		}},
	}
	eventually(t, "the policy holds", func() bool {
		err := with(aRound, refused["another program"].change)
		return err != nil && strings.Contains(err.Error(), itsForm)
	})
	if err := with(aRound, func(_, _, _ object) {}); err != nil {
		t.Fatalf("a round, as this program makes it: %v", err)
	}
	for name, c := range refused {
		if err := with(aRound, c.change); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
	// An agent that says that it is a round gets no command of its own by that.
	agent := places.Order{ID: "a", CPUs: 1, MemoryMiB: 512, Stays: true}
	if err := with(agent, func(pod, _, main object) {
		label("agenity.org/runs", "job")(pod, nil, nil)
		label("app.kubernetes.io/name", "agenity-job")(pod, nil, nil)
		main["command"] = []any{"sh"}
	}); err == nil || !strings.Contains(err.Error(), itsForm) {
		t.Errorf("an agent as a round: %v", err)
	}

	// The rules of the network add up, so each that counts for a Pod opens something.
	var rules struct {
		Items []struct {
			Metadata struct{ Name string }
			Spec     struct {
				PodSelector struct {
					MatchLabels      map[string]string
					MatchExpressions []struct {
						Key, Operator string
						Values        []string
					}
				}
				PolicyTypes []string
				Ingress     []any
				Egress      []struct {
					To    []any
					Ports []struct{ Port int }
				}
			}
		}
	}
	must(t, admin.call(t.Context(), "GET", "/apis/networking.k8s.io/v1/namespaces/"+ns+"/networkpolicies", nil, nil, &rules))
	reaches := func(o places.Order) (names, ways []string) {
		form, err := p.form(o)
		must(t, err)
		labels := form["metadata"].(object)["labels"].(object)
		for _, one := range rules.Items {
			is := true
			for k, v := range one.Spec.PodSelector.MatchLabels {
				is = is && labels[k] == v
			}
			for _, e := range one.Spec.PodSelector.MatchExpressions {
				if e.Operator != "NotIn" {
					t.Fatalf("the test does not know %s", e.Operator)
				}
				is = is && !slices.Contains(e.Values, fmt.Sprint(labels[e.Key]))
			}
			if !is {
				continue
			}
			names = append(names, strings.TrimPrefix(one.Metadata.Name, "agents-chepherd-pods-"))
			if len(one.Spec.Ingress) > 0 {
				ways = append(ways, "in")
			}
			for _, e := range one.Spec.Egress {
				to, _ := json.Marshal(e.To)
				ways = append(ways, fmt.Sprintf("%v %s", e.Ports, to))
			}
			if !slices.Equal(one.Spec.PolicyTypes, []string{"Ingress", "Egress"}) && o.Job {
				t.Errorf("%s holds only %v", one.Metadata.Name, one.Spec.PolicyTypes)
			}
		}
		return names, ways
	}
	names, ways := reaches(aRound)
	if !slices.Equal(names, []string{"jobs"}) || len(ways) != 1 || !strings.HasPrefix(ways[0], "[{9092}] ") || strings.Contains(ways[0], "ipBlock") || !strings.Contains(ways[0], `"app.kubernetes.io/instance":"agents"`) {
		t.Errorf("a round has the rules %q and reaches %q", names, ways)
	}
	if names, ways := reaches(agent); !slices.Equal(names, []string{"elsewhere"}) || len(ways) != 3 || slices.ContainsFunc(ways, func(way string) bool { return strings.Contains(way, "9092") }) {
		t.Errorf("an agent has the rules %q and reaches %q", names, ways)
	}

	// Agenity opens that port, and knows its own address.
	var set struct {
		Items []struct {
			Spec struct {
				Template struct {
					Spec struct {
						Containers []struct {
							Env []struct {
								Name, Value string
								ValueFrom   struct{ FieldRef struct{ FieldPath string } }
							}
							Ports []struct{ ContainerPort int }
						}
					}
				}
			}
		}
	}
	must(t, admin.call(t.Context(), "GET", "/apis/apps/v1/namespaces/"+ns+"/statefulsets", nil, nil, &set))
	has := map[string]string{}
	for _, e := range set.Items[0].Spec.Template.Spec.Containers[0].Env {
		has[e.Name] = e.Value + e.ValueFrom.FieldRef.FieldPath
	}
	if has["AGENITY_BOX_LISTEN"] != ":9092" || has["AGENITY_POD_IP"] != "status.podIP" {
		t.Errorf("Agenity gets %q and %q", has["AGENITY_BOX_LISTEN"], has["AGENITY_POD_IP"])
	}
}
