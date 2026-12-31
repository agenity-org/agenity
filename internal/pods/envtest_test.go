package pods

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/agenity-org/agenity/internal/places"
)

// A real API server of Kubernetes, of the programs of envtest: KUBEBUILDER_ASSETS names their
// folder. It checks and keeps what it gets, with the rights and the policies of a cluster. No
// computer belongs to it, so the test says what a node would say.
func apiServer(t *testing.T) *Cluster {
	t.Helper()
	assets := os.Getenv("KUBEBUILDER_ASSETS")
	if assets == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set: there is no API server of Kubernetes here")
	}
	dir := t.TempDir()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	put := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	signs := put("sa.key", string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})))
	run := func(name string, args ...string) {
		c := exec.Command(filepath.Join(assets, name), args...)
		var said bytes.Buffer
		c.Stdout, c.Stderr = &said, &said
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = c.Process.Kill()
			_ = c.Wait()
			if t.Failed() {
				b := said.Bytes()
				t.Logf("%s: ...%s", name, b[max(0, len(b)-1500):])
			}
		})
	}
	etcd, peer, port := freePort(t), freePort(t), freePort(t)
	run("etcd", "--data-dir="+filepath.Join(dir, "etcd"), "--listen-client-urls=http://127.0.0.1:"+etcd, "--advertise-client-urls=http://127.0.0.1:"+etcd,
		"--listen-peer-urls=http://127.0.0.1:"+peer, "--initial-advertise-peer-urls=http://127.0.0.1:"+peer, "--initial-cluster=default=http://127.0.0.1:"+peer, "--unsafe-no-fsync")
	run("kube-apiserver", "--etcd-servers=http://127.0.0.1:"+etcd, "--secure-port="+port, "--bind-address=127.0.0.1", "--cert-dir="+filepath.Join(dir, "certs"),
		"--service-account-issuer=https://test", "--service-account-key-file="+signs, "--service-account-signing-key-file="+signs, "--service-cluster-ip-range=10.0.0.0/24",
		"--authorization-mode=RBAC", "--token-auth-file="+put("tokens", "admin-of-the-test,admin,1,system:masters\n"), "--watch-cache=true")
	admin := &Cluster{Address: "https://127.0.0.1:" + port, TokenFile: put("admin", "admin-of-the-test"),
		Client: &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, ForceAttemptHTTP2: true}}}
	for end := time.Now().Add(90 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		if err := admin.call(t.Context(), "GET", "/api/v1/namespaces/kube-system", nil, nil, nil); err == nil {
			return admin
		} else if time.Now().After(end) {
			t.Fatalf("the API server does not come: %v", err)
		}
	}
}

func freePort(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port
}

// kinds is where the API has what the chart makes.
var kinds = map[string]string{
	"Secret":         "/api/v1/namespaces/%s/secrets",
	"ServiceAccount": "/api/v1/namespaces/%s/serviceaccounts", "Service": "/api/v1/namespaces/%s/services",
	"Deployment": "/apis/apps/v1/namespaces/%s/deployments", "StatefulSet": "/apis/apps/v1/namespaces/%s/statefulsets",
	"Role": "/apis/rbac.authorization.k8s.io/v1/namespaces/%s/roles", "RoleBinding": "/apis/rbac.authorization.k8s.io/v1/namespaces/%s/rolebindings",
	"ClusterRole": "/apis/rbac.authorization.k8s.io/v1/clusterroles", "ClusterRoleBinding": "/apis/rbac.authorization.k8s.io/v1/clusterrolebindings",
	"PersistentVolumeClaim":            "/api/v1/namespaces/%s/persistentvolumeclaims",
	"NetworkPolicy":                    "/apis/networking.k8s.io/v1/namespaces/%s/networkpolicies",
	"ValidatingAdmissionPolicy":        "/apis/admissionregistration.k8s.io/v1/validatingadmissionpolicies",
	"ValidatingAdmissionPolicyBinding": "/apis/admissionregistration.k8s.io/v1/validatingadmissionpolicybindings",
}

// install puts the chart into the cluster, as Helm would, and says with which arguments the
// second program runs there.
func install(t *testing.T, admin *Cluster, namespace string, set ...string) (args []string) {
	t.Helper()
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("there is no helm here")
	}
	with := []string{"template", "agents", "../../deploy/chart", "--namespace", namespace}
	for _, one := range append([]string{"elsewhere.kubernetes.enabled=true", "elsewhere.kubernetes.images={example.org/speech:1}"}, set...) {
		with = append(with, "--set", one)
	}
	out, err := exec.Command("helm", with...).Output()
	if err != nil {
		t.Fatalf("helm template: %v", err)
	}
	for in := yaml.NewDecoder(bytes.NewReader(out)); ; {
		var o map[string]any
		if err := in.Decode(&o); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if o == nil {
			continue
		}
		path, ok := kinds[o["kind"].(string)]
		if !ok {
			t.Fatalf("the test does not know the kind %v", o["kind"])
		}
		if strings.Contains(path, "%s") {
			path = fmt.Sprintf(path, namespace)
		}
		if err := admin.call(t.Context(), "POST", path, map[string][]string{"fieldValidation": {"Strict"}}, o, nil); err != nil {
			t.Fatalf("the cluster does not take a %v of the chart: %v", o["kind"], err)
		}
		if o["kind"] == "Deployment" {
			b, _ := json.Marshal(o)
			var d struct {
				Spec struct {
					Template struct {
						Spec struct{ Containers []struct{ Args []string } }
					}
				}
			}
			if err := json.Unmarshal(b, &d); err != nil {
				t.Fatal(err)
			}
			args = d.Spec.Template.Spec.Containers[0].Args
		}
	}
	return args
}

// as is the cluster as an account of it sees it.
func as(t *testing.T, admin *Cluster, namespace, name string, audiences ...string) (*Cluster, string) {
	t.Helper()
	var got struct{ Status struct{ Token string } }
	spec := object{"expirationSeconds": 3600}
	if len(audiences) > 0 {
		spec["audiences"] = audiences
	}
	if err := admin.call(t.Context(), "POST", "/api/v1/namespaces/"+namespace+"/serviceaccounts/"+name+"/token", nil,
		object{"apiVersion": "authentication.k8s.io/v1", "kind": "TokenRequest", "spec": spec}, &got); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(got.Status.Token), 0o600); err != nil {
		t.Fatal(err)
	}
	return &Cluster{Address: admin.Address, Client: admin.Client, TokenFile: file}, file
}

func flag(args []string, name string) string {
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "--"+name+"="); ok {
			return v
		}
	}
	return ""
}

func TestPodsInARealAPIServer(t *testing.T) {
	admin := apiServer(t)
	const ns = "agents"
	// The strictest rules that Kubernetes has for Pods.
	must(t, admin.call(t.Context(), "POST", "/api/v1/namespaces", nil, object{"apiVersion": "v1", "kind": "Namespace", "metadata": object{
		"name": ns, "labels": object{"pod-security.kubernetes.io/enforce": "restricted"},
	}}, nil))
	must(t, admin.call(t.Context(), "POST", "/api/v1/namespaces/"+ns+"/serviceaccounts", nil, object{"apiVersion": "v1", "kind": "ServiceAccount", "metadata": object{"name": "default"}}, nil))
	args := install(t, admin, ns)

	// The second program with its own account, and Agenity with its own.
	own, _ := as(t, admin, ns, "agents-chepherd-pods")
	p := New(own, Settings{Namespace: ns, Owner: flag(args, "owner"), AgentImage: flag(args, "agent-image"), Images: []string{flag(args, "image")},
		CPUs: 4, MemoryMiB: 8192, Disk: "10Gi", Pods: 3, Keep: 2 * time.Second, Say: t.Logf})
	ctx, cancel := context.WithCancel(t.Context())
	over := make(chan struct{})
	go func() { defer close(over); p.Run(ctx) }()
	defer func() { cancel(); <-over }()
	srv := httptest.NewServer(&Handler{Pods: p, From: flag(args, "from")})
	defer srv.Close()
	daemon, token := as(t, admin, ns, "agents-chepherd", Audience)
	place := &places.Kubernetes{Address: srv.URL, TokenFile: token}
	eventually(t, "the program follows the cluster", func() bool { return place.Offers(ctx, places.Order{}) == nil })

	order := places.Order{ID: "a1", Name: "Ada", CPUs: 2, MemoryMiB: 4096, Stays: true, Level: places.Standard, Internet: true,
		Arguments: []string{"agenity", "elsewhere"}, Settings: map[string]string{"AGENITY_LINE": `{"token":"$(HOME) made-up"}`}}
	s, err := place.Start(ctx, order)
	must(t, err)
	if s.ID != "a1" || s.Name != "Ada" || s.State != places.Waiting {
		t.Errorf("after the order: %+v", s)
	}
	if again, err := place.Start(ctx, order); err != nil || again.ID != "a1" {
		t.Errorf("the same order again: %+v, %v", again, err)
	}
	var one map[string]any
	must(t, admin.call(ctx, "GET", "/api/v1/namespaces/agents/pods/agenity-a1", nil, nil, &one))
	account := struct{ Metadata struct{ UID string } }{}
	must(t, admin.call(ctx, "GET", "/api/v1/namespaces/agents/serviceaccounts/agents-chepherd-pods", nil, nil, &account))
	b, _ := json.Marshal(one["metadata"].(map[string]any)["ownerReferences"])
	if uid := account.Metadata.UID; uid == "" || !strings.Contains(string(b), `"uid":"`+uid+`"`) {
		t.Errorf("the Pod does not belong to the account of the program (%s): %s", uid, b)
	}
	b, _ = json.Marshal(one["spec"])
	for _, want := range []string{`"automountServiceAccountToken":false`, `"readOnlyRootFilesystem":true`, `"runAsNonRoot":true`, `"allowPrivilegeEscalation":false`, `"drop":["ALL"]`, `"memory":"4Gi"`, `$$(HOME) made-up`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the Pod does not have %s: %s", want, b)
		}
	}
	// The API server gives a Pod 300 seconds that says nothing of it itself.
	if n, ours := strings.Count(string(b), `"tolerationSeconds":`), strings.Count(string(b), `"tolerationSeconds":60}`); n != 2 || ours != 2 {
		t.Errorf("the Pod stays on a silent computer as long as this: %s", b)
	}
	for _, never := range []string{"hostPath", "hostNetwork", "serviceAccountToken", "hostPort", "secretKeyRef"} {
		if strings.Contains(string(b), never) {
			t.Errorf("the Pod has %s: %s", never, b)
		}
	}

	// What a node would say, and what Agenity hears of it without asking again and again.
	next := func(want places.State) places.Status {
		t.Helper()
		within, stop := context.WithTimeout(ctx, 20*time.Second)
		defer stop()
		now, err := place.State(within, "a1", s)
		if err != nil || now.State != want {
			t.Fatalf("after %s: %+v, %v, want %s", s.State, now, err, want)
		}
		s = now
		return now
	}
	says := func(id, status string) {
		t.Helper()
		patch(t, admin, "/api/v1/namespaces/agents/pods/agenity-"+id+"/status", `{"status":`+status+`}`)
	}
	must(t, admin.call(ctx, "POST", "/api/v1/nodes", nil, object{"apiVersion": "v1", "kind": "Node", "metadata": object{"name": "n1"}}, nil))
	must(t, admin.call(ctx, "POST", "/api/v1/namespaces/agents/pods/agenity-a1/binding", nil, object{"apiVersion": "v1", "kind": "Binding",
		"target": object{"apiVersion": "v1", "kind": "Node", "name": "n1"}, "metadata": object{"name": "agenity-a1"}}, nil))
	next(places.Fetching)
	says("a1", `{"containerStatuses":[{"name":"main","image":"x","imageID":"","ready":false,"restartCount":0,"state":{"waiting":{"reason":"ImagePullBackOff","message":"Back-off: 401 Unauthorized"}}}]}`)
	if now := next(places.Fetching); !strings.Contains(now.Reason, "cannot fetch the image") || !strings.Contains(now.Reason, "401 Unauthorized") {
		t.Errorf("an image that is not there: %+v", now)
	}
	says("a1", `{"phase":"Running","podIP":"10.1.2.3","containerStatuses":[{"name":"main","image":"x","imageID":"x","ready":true,"restartCount":0,"state":{"running":{}}}]}`)
	next(places.Ready)
	if all, err := place.List(ctx); err != nil || len(all) != 1 || all[0].ID != "a1" {
		t.Errorf("the list: %+v, %v", all, err)
	}

	// Its node is drained: somebody else deletes the Pod.
	must(t, admin.call(ctx, "DELETE", "/api/v1/namespaces/agents/pods/agenity-a1", nil, nil, nil))
	next(places.Stopping)
	must(t, admin.call(ctx, "DELETE", "/api/v1/namespaces/agents/pods/agenity-a1", map[string][]string{"gracePeriodSeconds": {"0"}}, nil, nil))
	next(places.Gone)

	// A program with a port, which Agenity stops.
	speech := places.Order{ID: "s1", Name: "speech", Image: "example.org/speech:1", CPUs: 1, MemoryMiB: 512, Stays: true, Port: 8080, Ready: "/health"}
	_, err = place.Start(ctx, speech)
	must(t, err)
	says("s1", `{"phase":"Running","podIP":"10.1.2.4","conditions":[{"type":"PodScheduled","status":"True"}],"containerStatuses":[{"name":"main","image":"x","imageID":"x","ready":true,"restartCount":0,"state":{"running":{}}}]}`)
	now, err := place.State(ctx, "s1", places.Status{State: places.Waiting, Runs: 1})
	if err != nil || now.State != places.Ready || now.Address != "http://10.1.2.4:8080" {
		t.Errorf("a program that is ready: %+v, %v", now, err)
	}
	must(t, place.Stop(ctx, "s1"))
	for err == nil && !now.State.Over() {
		now, err = place.State(ctx, "s1", now)
	}
	if err != nil || now.State != places.Stopped {
		t.Errorf("a program that Agenity stopped: %+v, %v", now, err)
	}
	must(t, place.Stop(ctx, "never-there"))

	// One that ended is removed a while later.
	_, err = place.Start(ctx, places.Order{ID: "e1", CPUs: 1, MemoryMiB: 512, EndsAfter: time.Minute})
	must(t, err)
	says("e1", `{"phase":"Failed","containerStatuses":[{"name":"main","image":"x","imageID":"x","ready":false,"restartCount":0,"state":{"terminated":{"exitCode":3,"message":"first\nlast words"}}}]}`)
	now, err = place.State(ctx, "e1", places.Status{State: places.Waiting, Runs: 1})
	if err != nil || now.State != places.Ended || now.ExitCode == nil || *now.ExitCode != 3 || now.Reason != "last words" {
		t.Errorf("one that ended: %+v, %v", now, err)
	}
	if log, err := place.Log(ctx, "e1"); err != nil || log != "first\nlast words" {
		t.Errorf("what it wrote: %q, %v", log, err)
	}
	eventually(t, "the Pod that ended is removed", func() bool {
		return isCode(admin.call(ctx, "GET", "/api/v1/namespaces/agents/pods/agenity-e1", nil, nil, nil), 404)
	})

	// What it does not take.
	for name, c := range map[string]struct {
		o    places.Order
		code string
	}{
		"another image":       {places.Order{ID: "x", Image: "example.org/other", CPUs: 1, MemoryMiB: 512, Stays: true}, places.NotAllowed},
		"too much memory":     {places.Order{ID: "x", CPUs: 1, MemoryMiB: 9000, Stays: true}, places.BadOrder},
		"a name with a slash": {places.Order{ID: "x/y", CPUs: 1, MemoryMiB: 512, Stays: true}, places.BadOrder},
	} {
		if _, err := place.Start(ctx, c.o); places.CodeOf(err) != c.code {
			t.Errorf("%s: %v, want %s", name, err, c.code)
		}
	}
	for i := range 3 {
		_, err := place.Start(ctx, places.Order{ID: fmt.Sprintf("m%d", i), CPUs: 1, MemoryMiB: 512, Stays: true})
		must(t, err)
	}
	if _, err := place.Start(ctx, places.Order{ID: "m3", CPUs: 1, MemoryMiB: 512, Stays: true}); places.CodeOf(err) != places.TooMany {
		t.Errorf("one more than the most: %v", err)
	}

	// A program that starts anew finds what is there.
	second := New(own, p.Settings)
	go second.Run(ctx)
	eventually(t, "a new one knows the Pods", func() bool { all, _ := second.List(); return len(all) == 3 })

	// Nobody else gets anything: another account, or Agenity's own token for the cluster.
	_, other := as(t, admin, ns, "default", Audience)
	_, forCluster := as(t, admin, ns, "agents-chepherd")
	for name, file := range map[string]string{"another account": other, "a token that is not for this program": forCluster} {
		res := with(t, srv.URL+"/v1/pods", file)
		if res != http.StatusUnauthorized {
			t.Errorf("%s gets %d", name, res)
		}
	}
	// And what the two accounts may do in the cluster.
	for path, want := range map[string]int{"/api/v1/namespaces/agents/pods": 403, "/api/v1/namespaces/agents/secrets": 403} {
		if err := daemon.call(ctx, "GET", path, nil, nil, nil); !isCode(err, want) && !isCode(err, 401) {
			t.Errorf("Agenity itself asks for %s: %v", path, err)
		}
	}
	cluster, _ := as(t, admin, ns, "agents-chepherd")
	form, _ := p.form(places.Order{ID: "z", CPUs: 1, MemoryMiB: 512, Stays: true})
	if err := cluster.call(ctx, "POST", "/api/v1/namespaces/agents/pods", nil, form, nil); !isCode(err, 403) {
		t.Errorf("Agenity itself can create a Pod: %v", err)
	}
	for _, path := range []string{"/api/v1/namespaces/agents/secrets", "/api/v1/namespaces/kube-system/pods", "/api/v1/namespaces/agents/configmaps", "/api/v1/namespaces/agents/pods/agenity-m0/log"} {
		if err := own.call(ctx, "GET", path, nil, nil, nil); !isCode(err, 403) {
			t.Errorf("the second program asks for %s: %v", path, err)
		}
	}
	review := object{"apiVersion": "authentication.k8s.io/v1", "kind": "TokenReview", "spec": object{"token": "x"}}
	if err := own.call(ctx, "POST", "/apis/authentication.k8s.io/v1/tokenreviews", nil, review, nil); !isCode(err, 403) {
		t.Errorf("the second program asks the cluster about a token: %v", err)
	}
	// All of its rights, in the words of the cluster: five verbs for Pods, beside what every
	// account may do.
	rights := func(c *Cluster) (all []string) {
		var got struct {
			Status struct {
				ResourceRules []struct{ Verbs, APIGroups, Resources, ResourceNames []string }
			}
		}
		must(t, c.call(ctx, "POST", "/apis/authorization.k8s.io/v1/selfsubjectrulesreviews", nil, object{
			"apiVersion": "authorization.k8s.io/v1", "kind": "SelfSubjectRulesReview", "spec": object{"namespace": ns},
		}, &got))
		for _, r := range got.Status.ResourceRules {
			slices.Sort(r.Verbs)
			all = append(all, fmt.Sprintf("%v %v %v %v", r.APIGroups, r.Resources, r.ResourceNames, r.Verbs))
		}
		slices.Sort(all)
		return all
	}
	nobody, _ := as(t, admin, ns, "default")
	more := slices.DeleteFunc(rights(own), func(r string) bool { return slices.Contains(rights(nobody), r) })
	if len(more) != 1 || more[0] != "[] [pods] [] [create delete get list watch]" {
		t.Errorf("beside what every account may do, the second program may: %q", more)
	}
}

// The right to create Pods reaches further than the form of this program. The policy of the
// chart holds the account to the form, also when the program itself does not.
func TestTheClusterTakesOneFormOnly(t *testing.T) {
	admin := apiServer(t)
	const ns = "agents"
	must(t, admin.call(t.Context(), "POST", "/api/v1/namespaces", nil, object{"apiVersion": "v1", "kind": "Namespace", "metadata": object{"name": ns}}, nil))
	must(t, admin.call(t.Context(), "POST", "/api/v1/namespaces/"+ns+"/serviceaccounts", nil, object{"apiVersion": "v1", "kind": "ServiceAccount", "metadata": object{"name": "default"}}, nil))
	// What a cluster may add to each Pod by itself, and another way to run Pods.
	must(t, admin.call(t.Context(), "POST", "/apis/scheduling.k8s.io/v1/priorityclasses", nil, object{"apiVersion": "scheduling.k8s.io/v1", "kind": "PriorityClass",
		"metadata": object{"name": "usual"}, "value": 5, "globalDefault": true}, nil))
	must(t, admin.call(t.Context(), "POST", "/apis/node.k8s.io/v1/runtimeclasses", nil, object{"apiVersion": "node.k8s.io/v1", "kind": "RuntimeClass",
		"metadata": object{"name": "other"}, "handler": "other"}, nil))
	args := install(t, admin, ns)
	own, _ := as(t, admin, ns, "agents-chepherd-pods")
	p := New(own, Settings{Namespace: ns, Owner: flag(args, "owner"), AgentImage: flag(args, "agent-image"), Images: []string{flag(args, "image")}})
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
	agent := places.Order{ID: "a", Name: "Ada", CPUs: 2, MemoryMiB: 4096, Stays: true, Settings: map[string]string{"AGENITY_LINE": "x"}}
	speech := places.Order{ID: "s", Image: "example.org/speech:1", CPUs: 1, MemoryMiB: 512, EndsAfter: time.Minute, Port: 8080, Ready: "/health", Processor: "arm64"}
	as := func(name string) func(_, spec, _ object) {
		return func(_, spec, _ object) { spec["serviceAccountName"] = name }
	}
	volume := func(v object) func(_, spec, _ object) {
		return func(_, spec, _ object) {
			v["name"] = "more"
			spec["volumes"] = append(spec["volumes"].([]any), v)
		}
	}
	security := func(name string, v any) func(_, _, main object) {
		return func(_, _, main object) { main["securityContext"].(object)[name] = v }
	}
	inPod := func(name string, v any) func(_, spec, _ object) {
		return func(_, spec, _ object) { spec[name] = v }
	}
	forAll := func(name string, v any) func(_, spec, _ object) {
		return func(_, spec, _ object) { spec["securityContext"].(object)[name] = v }
	}
	inMain := func(name string, v any) func(_, _, main object) {
		return func(_, _, main object) { main[name] = v }
	}
	probe := object{"httpGet": object{"port": 80, "host": "192.0.2.1"}}
	refused := map[string]struct {
		says   string
		change func(pod, spec, main object)
	}{
		"another image":            {"The image is not one", func(_, _, main object) { main["image"] = "example.org/other:1" }},
		"the newest of its image":  {"The image is not one", func(_, _, main object) { main["image"] = "example.org/speech:latest" }},
		"a Secret for the image":   {"The image is not one", func(_, spec, _ object) { spec["imagePullSecrets"] = []any{object{"name": "other"}} }},
		"the account of Agenity":   {"no account", as("agents-chepherd")},
		"a token of the cluster":   {"no account", func(_, spec, _ object) { delete(spec, "automountServiceAccountToken") }},
		"a Secret as a folder":     {"no other volume", volume(object{"secret": object{"secretName": "x"}})},
		"a volume of somebody":     {"no other volume", volume(object{"persistentVolumeClaim": object{"claimName": "state"}})},
		"a folder of the node":     {"no other volume", volume(object{"hostPath": object{"path": "/"}})},
		"a token as a folder":      {"no other volume", volume(object{"projected": object{"sources": []any{object{"serviceAccountToken": object{"path": "t"}}}}})},
		"a folder without a limit": {"no other volume", volume(object{"emptyDir": object{}})},
		"a Secret as a variable": {"no Secret", func(_, _, main object) {
			main["env"] = []any{object{"name": "X", "valueFrom": object{"secretKeyRef": object{"name": "x", "key": "y"}}}}
		}},
		"all of a Secret as variables": {"no Secret", func(_, _, main object) { main["envFrom"] = []any{object{"secretRef": object{"name": "x"}}} }},
		"the network of the node":      {"nothing of their node", func(_, spec, _ object) { spec["hostNetwork"] = true }},
		"the processes of the node":    {"nothing of their node", func(_, spec, _ object) { spec["hostPID"] = true }},
		"a port of the node":           {"nothing of their node", func(_, _, main object) { main["ports"] = []any{object{"containerPort": 8080, "hostPort": 8080}} }},
		"a node of its choice":         {"nothing of their node", func(_, spec, _ object) { spec["nodeName"] = "n1" }},
		"root":                         {"no rights of root", security("runAsUser", 0)},
		"more rights later":            {"no rights of root", security("allowPrivilegeEscalation", true)},
		"all rights": {"privileged", func(_, _, main object) { // this API server says no by itself
			main["securityContext"].(object)["privileged"], main["securityContext"].(object)["allowPrivilegeEscalation"] = true, true
		}},
		"a right of root":         {"no rights of root", security("capabilities", object{"drop": []any{"ALL"}, "add": []any{"NET_BIND_SERVICE"}})},
		"another filter of calls": {"no rights of root", security("seccompProfile", object{"type": "Unconfined"})},
		"a second container": {"one container", func(_, spec, main object) {
			spec["containers"] = []any{main, object{"name": "b", "image": "example.org/speech:1"}}
		}},
		"a container before it": {"one container", func(_, spec, _ object) {
			spec["initContainers"] = []any{object{"name": "b", "image": "example.org/speech:1"}}
		}},
		"no limits": {"how much processor", func(_, _, main object) { delete(main["resources"].(object), "limits") }},
		"the label of another Pod": {"the labels of Agenity", func(pod, _, _ object) {
			pod["metadata"].(object)["labels"].(object)["app.kubernetes.io/component"] = "sign-in-gate"
		}},
		"no word that it is of an agent": {"the labels of Agenity", func(pod, _, _ object) {
			delete(pod["metadata"].(object)["labels"].(object), "app.kubernetes.io/component")
		}},
		"one more label": {"the labels of Agenity", func(pod, _, _ object) {
			pod["metadata"].(object)["labels"].(object)["app.kubernetes.io/instance"] = "agents"
		}},
		"the name of Agenity itself": {"the labels of Agenity", func(pod, _, _ object) {
			pod["metadata"].(object)["labels"].(object)["app.kubernetes.io/name"] = "chepherd"
		}},
		"the group of root":             {"no rights of root", forAll("runAsGroup", 0)},
		"files of the group of root":    {"no rights of root", forAll("fsGroup", 0)},
		"more groups":                   {"not: supplementalGroups", forAll("supplementalGroups", []any{0})},
		"settings of the kernel":        {"not: sysctls", forAll("sysctls", []any{object{"name": "net.ipv4.ip_unprivileged_port_start", "value": "0"}})},
		"no AppArmor":                   {"not: appArmorProfile", forAll("appArmorProfile", object{"type": "Unconfined"})},
		"no AppArmor for its container": {"not: appArmorProfile", security("appArmorProfile", object{"type": "Unconfined"})},
		"no AppArmor, in the old words": {"not: appArmorProfile", func(pod, _, _ object) {
			pod["metadata"].(object)["annotations"].(object)["container.apparmor.security.beta.kubernetes.io/main"] = "unconfined"
		}},
		"one more network": {"not: k8s.v1.cni.cncf.io/networks", func(pod, _, _ object) {
			pod["metadata"].(object)["annotations"].(object)["k8s.v1.cni.cncf.io/networks"] = "other"
		}},
		"another SELinux":           {"not: seLinuxOptions", security("seLinuxOptions", object{"type": "spc_t"})},
		"names of its own":          {"not: hostAliases", inPod("hostAliases", []any{object{"ip": "192.0.2.1", "hostnames": []any{"agenity"}}})},
		"another server for names":  {"not: dnsConfig", inPod("dnsConfig", object{"nameservers": []any{"192.0.2.1"}})},
		"another way to run":        {"not: runtimeClassName", inPod("runtimeClassName", "other")},
		"processes in common":       {"not: shareProcessNamespace", inPod("shareProcessNamespace", true)},
		"another program":           {"not: command", inMain("command", []any{"sh"})},
		"something when it ends":    {"not: lifecycle", inMain("lifecycle", object{"preStop": object{"httpGet": object{"port": 80, "host": "192.0.2.1"}}})},
		"a question to somebody":    {"not: livenessProbe", inMain("livenessProbe", probe)},
		"another one":               {"not: startupProbe", inMain("startupProbe", probe)},
		"whether somebody is ready": {"not: host", inMain("readinessProbe", probe)},
		"a program that says so":    {"not: exec", inMain("readinessProbe", object{"exec": object{"command": []any{"sh"}}})},
		"nobody's Pod":              {"belong to the account", func(pod, _, _ object) { delete(pod["metadata"].(object), "ownerReferences") }},
	}
	other := refused["another image"]
	eventually(t, "the policy holds", func() bool {
		err := with(agent, other.change)
		return err != nil && strings.Contains(err.Error(), other.says)
	})
	for name, o := range map[string]places.Order{"an agent": agent, "a program": speech} {
		if err := with(o, func(_, _, _ object) {}); err != nil {
			t.Errorf("%s, as this program makes it: %v", name, err)
		}
	}
	for name, c := range refused {
		if err := with(agent, c.change); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
	// It holds this account only: the Pods of others are not its business.
	must(t, admin.call(t.Context(), "POST", p.path(""), map[string][]string{"dryRun": {"All"}}, object{"apiVersion": "v1", "kind": "Pod", "metadata": object{"name": "b"},
		"spec": object{"containers": []object{{"name": "b", "image": "example.org/other"}}}}, nil))
}

// With the volume of the sign-ins the cluster takes that one volume more, for agents only, and of
// it the folder of one account.
func TestTheClusterTakesTheFolderOfOneAccount(t *testing.T) {
	admin := apiServer(t)
	const ns = "agents"
	must(t, admin.call(t.Context(), "POST", "/api/v1/namespaces", nil, object{"apiVersion": "v1", "kind": "Namespace", "metadata": object{"name": ns}}, nil))
	must(t, admin.call(t.Context(), "POST", "/api/v1/namespaces/"+ns+"/serviceaccounts", nil, object{"apiVersion": "v1", "kind": "ServiceAccount", "metadata": object{"name": "default"}}, nil))
	args := install(t, admin, ns, "elsewhere.kubernetes.signIns.enabled=true", "elsewhere.kubernetes.signIns.volume=shared", "elsewhere.kubernetes.signIns.accessMode=ReadWriteOnce")
	own, _ := as(t, admin, ns, "agents-chepherd-pods")
	p := New(own, Settings{Namespace: ns, Owner: flag(args, "owner"), AgentImage: flag(args, "agent-image"), Images: []string{flag(args, "image")}, SignIns: flag(args, "sign-ins"),
		Beside: map[string]string{"app.kubernetes.io/instance": "agents"}})
	if p.SignIns == "" || flag(args, "beside") != "app.kubernetes.io/name=chepherd,app.kubernetes.io/instance=agents" {
		t.Fatalf("the program runs with %q", args)
	}
	owner, err := own.itself()
	must(t, err)
	try := func(o places.Order, change func(spec, main object)) error {
		form, err := p.form(o)
		must(t, err)
		b, _ := json.Marshal(form)
		var pod object
		must(t, json.Unmarshal(b, &pod))
		pod["metadata"].(object)["ownerReferences"] = []any{owner}
		spec := pod["spec"].(object)
		change(spec, spec["containers"].([]any)[0].(object))
		return own.call(t.Context(), "POST", p.path(""), map[string][]string{"dryRun": {"All"}, "fieldValidation": {"Strict"}}, pod, nil)
	}
	agent := places.Order{ID: "a", Name: "Ada", CPUs: 2, MemoryMiB: 4096, Stays: true, SignIn: "claude-1a2b3c4d"}
	mount := func(name string, v any) func(spec, main object) {
		return func(_, main object) {
			all := main["volumeMounts"].([]any)
			if last := all[len(all)-1].(object); v == nil {
				delete(last, name)
			} else {
				last[name] = v
			}
		}
	}
	const says = "no other volume"
	eventually(t, "the policy holds", func() bool {
		err := try(agent, mount("subPath", nil))
		return err != nil && strings.Contains(err.Error(), says)
	})
	without := agent
	without.SignIn = ""
	for name, o := range map[string]places.Order{"an agent with an account": agent, "an agent without one": without} {
		if err := try(o, func(_, _ object) {}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, change := range map[string]func(spec, main object){
		"all accounts":                  mount("subPath", nil),
		"the note of Agenity about one": mount("subPath", "claude-1a2b3c4d/account.json"),
		"all of one account":            mount("subPath", "claude-1a2b3c4d"),
		"the folder of something else":  mount("subPath", ".run-1/.claude"),
		"a program that is no agent":    func(_, main object) { main["image"] = "example.org/speech:1" },
		"the volume with the data of Agenity": func(spec, _ object) {
			all := spec["volumes"].([]any)
			all[len(all)-1].(object)["persistentVolumeClaim"] = object{"claimName": "state-agents-chepherd-0"}
		},
	} {
		if err := try(agent, change); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, want %q", name, err, says)
		}
	}
}

func patch(t *testing.T, c *Cluster, path, body string) {
	t.Helper()
	req, _ := http.NewRequest("PATCH", c.Address+path, strings.NewReader(body))
	token, _ := os.ReadFile(c.TokenFile)
	req.Header.Set("Authorization", "Bearer "+string(token))
	req.Header.Set("Content-Type", "application/merge-patch+json")
	res, err := c.Client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if b, _ := io.ReadAll(res.Body); res.StatusCode != 200 {
		t.Fatalf("PATCH %s: %d %s", path, res.StatusCode, b)
	}
}

func with(t *testing.T, address, tokenFile string) int {
	t.Helper()
	token, _ := os.ReadFile(tokenFile)
	req, _ := http.NewRequest("GET", address, nil)
	req.Header.Set("Authorization", "Bearer "+string(token))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	return res.StatusCode
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func eventually(t *testing.T, what string, is func() bool) {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); !is(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("not so: %s", what)
		}
	}
}

// What a Pod says, in the words of the places. It needs no API server.
func TestTheStateOfAPod(t *testing.T) {
	for name, c := range map[string]struct {
		pod    string
		state  places.State
		reason string
	}{
		"nothing yet":            {`{}`, places.Waiting, ""},
		"no computer has room":   {`{"status":{"phase":"Pending","conditions":[{"type":"PodScheduled","status":"False","message":"0/3 nodes are available"}]}}`, places.Waiting, "0/3 nodes are available"},
		"no computer is free":    {`{"status":{"phase":"Pending","conditions":[{"type":"PodScheduled","status":"False","message":"0/3 nodes are available: 1 Insufficient cpu, 3 Insufficient memory. preemption: 0/3 nodes are available"}]}}`, places.Waiting, "No computer of the cluster has enough memory and processors free now. It begins as soon as one has. Whoever runs the cluster can add one."},
		"the name is wrong":      {`{"status":{"phase":"Pending","conditions":[{"type":"PodScheduled","status":"True"}],"containerStatuses":[{"state":{"waiting":{"reason":"InvalidImageName"}}}]}}`, places.Failed, "The name of the image in the settings is wrong."},
		"it runs, not ready":     {`{"status":{"phase":"Running","containerStatuses":[{"ready":false,"state":{"running":{}}}]}}`, places.Starting, ""},
		"it ended":               {`{"status":{"phase":"Succeeded","containerStatuses":[{"state":{"terminated":{"exitCode":0}}}]}}`, places.Ended, ""},
		"no memory":              {`{"spec":{"containers":[{"resources":{"limits":{"cpu":"2","memory":"4Gi"}}}]},"status":{"phase":"Failed","containerStatuses":[{"state":{"terminated":{"exitCode":137,"reason":"OOMKilled"}}}]}}`, places.Failed, "Its last step needed more memory than its container has (4 GB)."},
		"no memory, no limit":    {`{"status":{"phase":"Failed","containerStatuses":[{"state":{"terminated":{"exitCode":137,"reason":"OOMKilled"}}}]}}`, places.Failed, "Its last step needed more memory than its container has."},
		"evicted":                {`{"status":{"phase":"Failed","reason":"Evicted"}}`, places.Gone, "The computer of the cluster went away with it."},
		"its node went":          {`{"status":{"phase":"Failed","conditions":[{"type":"DisruptionTarget","status":"True"}],"containerStatuses":[{"state":{"terminated":{"exitCode":137}}}]}}`, places.Gone, "The computer of the cluster went away with it."},
		"its time was up":        {`{"status":{"phase":"Failed","reason":"DeadlineExceeded"}}`, places.Stopped, "Its time was up."},
		"it ends as it is taken": {`{"metadata":{"deletionTimestamp":"2026-12-28T00:00:00Z"},"status":{"phase":"Failed","containerStatuses":[{"state":{"terminated":{"exitCode":143}}}]}}`, places.Stopping, ""},
	} {
		var p pod
		must(t, json.Unmarshal([]byte(c.pod), &p))
		if s := p.status(); s.State != c.state || s.Reason != c.reason || s.Memory != strings.HasPrefix(name, "no memory") {
			t.Errorf("%s: %s, %q, want %s, %q", name, s.State, s.Reason, c.state, c.reason)
		}
	}
}
