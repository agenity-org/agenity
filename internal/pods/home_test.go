package pods

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/places"
)

// What the chart gives the program in a cluster that calls an Agenity somewhere else, in a real API
// server: its own Secret and the Pods of its form.
func TestTheRightsWhereItCallsHome(t *testing.T) {
	admin := apiServer(t)
	const ns = "building"
	must(t, admin.call(t.Context(), "POST", "/api/v1/namespaces", nil, object{"apiVersion": "v1", "kind": "Namespace", "metadata": object{
		"name": ns, "labels": object{"pod-security.kubernetes.io/enforce": "restricted"},
	}}, nil))
	must(t, admin.call(t.Context(), "POST", "/api/v1/namespaces/"+ns+"/serviceaccounts", nil, object{"apiVersion": "v1", "kind": "ServiceAccount", "metadata": object{"name": "default"}}, nil))
	secrets := "/api/v1/namespaces/" + ns + "/secrets"
	must(t, admin.call(t.Context(), "POST", secrets, nil, object{"apiVersion": "v1", "kind": "Secret", "metadata": object{"name": "of-somebody"}, "stringData": object{"password": "made-up"}}, nil))
	args := install(t, admin, ns, "home.line=bWFkZS11cA", "home.proxy=http://proxy.example.org:3128", "home.ca=made-up")
	if flag(args, "from") != "" {
		t.Error("a token of this cluster lets somebody in")
	}
	// The API server only warns of a Deployment whose Pods it will not take, so it is asked for the Pod.
	var its struct{ Spec struct{ Template object } }
	must(t, admin.call(t.Context(), "GET", "/apis/apps/v1/namespaces/"+ns+"/deployments/agents-chepherd-pods", nil, nil, &its))
	pod := its.Spec.Template
	pod["apiVersion"], pod["kind"] = "v1", "Pod"
	pod["metadata"].(map[string]any)["name"] = "as-the-chart-has-it"
	if err := admin.call(t.Context(), "POST", "/api/v1/namespaces/"+ns+"/pods", map[string][]string{"dryRun": {"All"}, "fieldValidation": {"Strict"}}, pod, nil); err != nil {
		t.Errorf("a namespace for restricted Pods does not take the program: %v", err)
	}
	mine := flag(args, "key-secret")
	own, _ := as(t, admin, ns, "agents-chepherd-pods")

	key, err := own.Key(t.Context(), ns, mine)
	must(t, err)
	again, err := own.Key(t.Context(), ns, mine)
	must(t, err)
	if !key.Equal(again) {
		t.Error("the key is not kept")
	}
	var is struct {
		Data     map[string][]byte
		Metadata struct{ Labels map[string]string }
	}
	must(t, admin.call(t.Context(), "GET", secrets+"/"+mine, nil, nil, &is))
	if string(is.Data["line"]) != "bWFkZS11cA" || len(is.Data[keyField]) != 32 || is.Metadata.Labels["app.kubernetes.io/instance"] != "agents" {
		t.Errorf("what Helm has written is not there any more: %d fields, %v", len(is.Data), is.Metadata.Labels)
	}

	if _, err := own.Key(t.Context(), ns, "of-somebody"); err == nil {
		t.Error("it reads the Secret of somebody else")
	}
	for _, no := range []struct{ method, path string }{
		{"GET", secrets}, {"DELETE", secrets + "/" + mine}, {"DELETE", secrets + "/of-somebody"}, {"GET", "/api/v1/namespaces/default/secrets"},
		{"GET", "/api/v1/namespaces/" + ns + "/configmaps"}, {"GET", "/api/v1/nodes"},
	} {
		if err := own.call(t.Context(), no.method, no.path, nil, nil, nil); !isCode(err, http.StatusForbidden) {
			t.Errorf("%s %s: %v", no.method, no.path, err)
		}
	}
	if err := own.call(t.Context(), "POST", secrets, nil, object{"apiVersion": "v1", "kind": "Secret", "metadata": object{"name": "another"}}, nil); !isCode(err, http.StatusForbidden) {
		t.Errorf("it makes a Secret: %v", err)
	}

	// The same policy as in the cluster of Agenity: a round is taken, and one with the Secret is not.
	p := New(own, Settings{Namespace: ns, Owner: flag(args, "owner"), AgentImage: flag(args, "agent-image"), CPUs: 4, MemoryMiB: 8192, Disk: flag(args, "most-disk")})
	owner, err := own.itself()
	must(t, err)
	round := func(change func(main object)) error {
		form, err := p.form(places.Order{ID: "r1-abcdefgh", Name: "a round of checks", Job: true, CPUs: 4, MemoryMiB: 4096, DiskMiB: 10 << 10, EndsAfter: 30 * time.Minute,
			Arguments: []string{"round-box", "first"}, Settings: map[string]string{"AGENITY_LINE": "a pass"}})
		must(t, err)
		form["metadata"].(object)["ownerReferences"] = []object{owner}
		change(form["spec"].(object)["containers"].([]object)[0])
		return own.call(t.Context(), "POST", p.path(""), map[string][]string{"dryRun": {"All"}, "fieldValidation": {"Strict"}}, form, nil)
	}
	eventually(t, "no round reads the Secret of the line", func() bool {
		err := round(func(main object) { main["envFrom"] = []object{{"secretRef": object{"name": mine}}} })
		return err != nil && strings.Contains(err.Error(), "read no Secret")
	})
	if err := round(func(object) {}); err != nil {
		t.Errorf("a round, as this program makes it: %v", err)
	}
}
