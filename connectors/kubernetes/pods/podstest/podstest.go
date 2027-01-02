//go:build linux

// Package podstest stands in for a cluster of Kubernetes where there is none: the part of its API that
// the program `agenity pods` uses, and a computer that runs what is in a Pod for a round of checks. It
// refuses a Pod that has more than such a round needs, so a test sees a wrong form. A container of it
// is a process in a folder of its own: it has no walls, no network of its own and no limits. Those are
// proven in a real cluster (scripts/real-cluster.sh), and that an API server takes the form in
// connectors/kubernetes/pods.
package podstest

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/places/podmantest"
)

// Command is the first argument with which a test program becomes a container: its TestMain calls Main then.
const Command = "pod-stand-in"

// Secret is the one that the program may read and write.
const Secret = "agenity-pods-line"

// The namespace, and the account of Agenity in it.
const (
	Namespace = "agents"
	Agenity   = "system:serviceaccount:agents:agenity"
)

type object = map[string]any

// Cluster is a cluster with one computer.
type Cluster struct {
	t      testing.TB
	Env    []string // of the image
	Client *http.Client
	URL    string
	// TokenOfPods and TokenOfAgenity are files with the tokens of the two accounts.
	TokenOfPods, TokenOfAgenity string

	key     *ecdsa.PrivateKey
	disks   string // the folders of the Pods
	mu      sync.Mutex
	pods    map[string]*pod
	events  []object
	changed chan struct{} // closed at each event, and made anew
	refuse  string
	hold    object // what a new Pod says instead of running, nil when it runs
	made    []object
	atWork  sync.WaitGroup
	secret  map[string]any // what is in Secret
	version int            // of it
	// OnSecret is called with each new content, before it is kept. An error is what the cluster says.
	OnSecret func(data map[string]any) error
}

type pod struct {
	object object
	run    *exec.Cmd
	over   bool   // its program has ended
	says   object // the status instead of the one of its end
}

// New makes one. env is the environment of the image, audience the program that Agenity's token is for.
func New(t testing.TB, audience string, env ...string) *Cluster {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &Cluster{t: t, Env: env, key: key, disks: podmantest.Folder(t), pods: map[string]*pod{}, changed: make(chan struct{})}
	srv := httptest.NewUnstartedServer(c)
	srv.Config.SetKeepAlivesEnabled(true)
	srv.Start()
	c.URL, c.Client = srv.URL, srv.Client()
	c.TokenOfPods, c.TokenOfAgenity = c.token("agenity-pods", "https://kubernetes.default.svc"), c.token("agenity", audience)
	t.Cleanup(func() {
		for _, name := range c.Left() {
			c.end(name, nil)
		}
		c.atWork.Wait()
		srv.CloseClientConnections()
		srv.Close()
	})
	return c
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (c *Cluster) token(account, audience string) (file string) {
	head, _ := json.Marshal(object{"alg": "ES256", "kid": "k1"})
	says, _ := json.Marshal(object{
		"iss": "https://cluster.example", "sub": "system:serviceaccount:" + Namespace + ":" + account, "aud": []string{audience}, "exp": time.Now().Add(time.Hour).Unix(),
		"kubernetes.io": object{"namespace": Namespace, "serviceaccount": object{"name": account, "uid": "uid-" + account}},
	})
	text := b64(head) + "." + b64(says)
	sum := sha256.Sum256([]byte(text))
	r, s, err := ecdsa.Sign(rand.Reader, c.key, sum[:])
	if err != nil {
		c.t.Fatal(err)
	}
	file = filepath.Join(c.t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(text+"."+b64(append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...))), 0o600); err != nil {
		c.t.Fatal(err)
	}
	return file
}

// Refuse lets the cluster take no Pod any more, with these words. "" takes them again.
func (c *Cluster) Refuse(words string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refuse = words
}

// Hold lets no new Pod run, and says this of it. With nil all of them run.
func (c *Cluster) Hold(says object) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hold = says; says != nil {
		return
	}
	for _, name := range c.leftLocked() {
		if p := c.pods[name]; p.run == nil {
			c.startLocked(name, p)
		}
	}
}

// Left are the Pods that are there and not over.
func (c *Cluster) Left() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.leftLocked()
}

func (c *Cluster) leftLocked() (names []string) {
	for name := range c.pods {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Made are all Pods that the cluster took, as they are now.
func (c *Cluster) Made() []object {
	c.mu.Lock()
	defer c.mu.Unlock()
	made := make([]object, len(c.made))
	for i, one := range c.made {
		made[i] = asItIs(one)
	}
	return made
}

// Take deletes all Pods, as somebody does who cleans up.
func (c *Cluster) Take() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, name := range c.leftLocked() {
		c.deleteLocked(name, c.pods[name])
	}
}

// What a cluster says of a Pod that does not run yet, for Hold.
var (
	NoRoom    = object{"phase": "Pending", "conditions": []object{{"type": "PodScheduled", "status": "False", "reason": "Unschedulable", "message": "0/1 nodes are available: 1 Insufficient memory."}}}
	SlowImage = object{"phase": "Pending", "conditions": []object{{"type": "PodScheduled", "status": "True"}}, "containerStatuses": []object{{"name": "main", "state": object{"waiting": object{"reason": "ContainerCreating"}}}}}
	NoImage   = object{"phase": "Pending", "conditions": []object{{"type": "PodScheduled", "status": "True"}}, "containerStatuses": []object{{"name": "main", "state": object{"waiting": object{"reason": "ImagePullBackOff", "message": "Back-off pulling image"}}}}}
)

// The ends that a cluster gives a Pod, as the kubelet of Kubernetes 1.35 writes them, for End.
var (
	NoMemory = object{"phase": "Failed", "containerStatuses": []object{{"name": "main", "state": object{"terminated": object{"exitCode": 137, "reason": "OOMKilled"}}}}}
	TooMuch  = object{"phase": "Failed", "reason": "Evicted", "message": "Pod ephemeral local storage usage exceeds the total limit of containers 11Gi. "}
	NodeGone = object{"phase": "Failed", "conditions": []object{{"type": "DisruptionTarget", "status": "True", "reason": "PreemptionByScheduler"}}}
)

// End ends all Pods, and says this of them.
func (c *Cluster) End(says object) {
	for _, name := range c.Left() {
		c.end(name, says)
	}
}

func (c *Cluster) end(name string, says object) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch p := c.pods[name]; {
	case p == nil:
	case p.run != nil:
		p.says = says
		_ = p.run.Process.Signal(syscall.SIGTERM)
	case says != nil:
		c.saysLocked(p, says)
	}
}

// asItIs is a copy, which stays as it is now.
func asItIs(one object) (is object) {
	b, _ := json.Marshal(one)
	_ = json.Unmarshal(b, &is)
	return is
}

func (c *Cluster) tellLocked(kind string, one object) {
	version := strconv.Itoa(len(c.events) + 1)
	one["metadata"].(object)["resourceVersion"] = version
	c.events = append(c.events, object{"type": kind, "object": asItIs(one)})
	close(c.changed)
	c.changed = make(chan struct{})
}

func (c *Cluster) saysLocked(p *pod, status object) {
	p.object["status"] = status
	c.tellLocked("MODIFIED", p.object)
}

func (c *Cluster) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	answer := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	no := func(code int, message string) {
		answer(code, object{"kind": "Status", "code": code, "message": message})
	}
	own, _ := os.ReadFile(c.TokenOfPods)
	if r.Header.Get("Authorization") != "Bearer "+string(own) {
		no(http.StatusUnauthorized, "Unauthorized")
		return
	}
	if r.URL.Path == "/api/v1/namespaces/"+Namespace+"/secrets/"+Secret {
		c.keeps(r, answer, no)
		return
	}
	at, isPods := strings.CutPrefix(r.URL.Path, "/api/v1/namespaces/"+Namespace+"/pods")
	name := strings.TrimPrefix(at, "/")
	switch {
	case r.URL.Path == "/.well-known/openid-configuration":
		answer(200, object{"issuer": "https://cluster.example"})
	case r.URL.Path == "/openid/v1/jwks":
		point, err := c.key.PublicKey.Bytes()
		if err != nil {
			c.t.Error(err)
			return
		}
		answer(200, object{"keys": []object{{"kid": "k1", "kty": "EC", "crv": "P-256", "use": "sig", "x": b64(point[1:33]), "y": b64(point[33:])}}})
	case !isPods || strings.Contains(name, "/"):
		no(http.StatusForbidden, "pods \""+name+"\" is forbidden: the account agenity-pods cannot do that")
	case r.Method == http.MethodPost && name == "":
		c.create(r, answer, no)
	case r.Method == http.MethodGet && r.URL.Query().Get("watch") == "true":
		c.watch(w, r)
	case r.Method == http.MethodGet && name == "":
		c.mu.Lock()
		defer c.mu.Unlock()
		items := []object{}
		for _, one := range c.leftLocked() {
			items = append(items, c.pods[one].object)
		}
		answer(200, object{"metadata": object{"resourceVersion": strconv.Itoa(len(c.events))}, "items": items})
	case r.Method == http.MethodGet || r.Method == http.MethodDelete:
		c.mu.Lock()
		defer c.mu.Unlock()
		p := c.pods[name]
		if p == nil {
			no(http.StatusNotFound, "pods \""+name+"\" not found")
			return
		}
		answer(200, p.object)
		if r.Method == http.MethodDelete {
			c.deleteLocked(name, p)
		}
	default:
		no(http.StatusMethodNotAllowed, r.Method)
	}
}

// keeps reads and writes the Secret, as the API server does it: a version that is old is refused.
func (c *Cluster) keeps(r *http.Request, answer func(int, any), no func(int, string)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.Method == http.MethodPut {
		var is struct {
			Metadata struct {
				ResourceVersion string `json:"resourceVersion"`
			} `json:"metadata"`
			Data map[string]any `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&is); err != nil {
			no(http.StatusBadRequest, err.Error())
			return
		}
		if is.Metadata.ResourceVersion != strconv.Itoa(c.version) {
			no(http.StatusConflict, "the object has been modified")
			return
		}
		if c.OnSecret != nil {
			if err := c.OnSecret(is.Data); err != nil {
				no(http.StatusForbidden, err.Error())
				return
			}
		}
		c.secret = is.Data
		c.version++
	}
	answer(200, object{"apiVersion": "v1", "kind": "Secret", "type": "Opaque", "data": c.secret,
		"metadata": object{"name": Secret, "namespace": Namespace, "resourceVersion": strconv.Itoa(c.version)}})
}

func (c *Cluster) deleteLocked(name string, p *pod) {
	p.object["metadata"].(object)["deletionTimestamp"] = "2026-12-31T00:00:00Z"
	if p.run != nil && !p.over {
		c.tellLocked("MODIFIED", p.object)
		_ = p.run.Process.Signal(syscall.SIGTERM) // and startLocked takes it away
		return
	}
	delete(c.pods, name)
	c.tellLocked("DELETED", p.object)
}

func (c *Cluster) watch(w http.ResponseWriter, r *http.Request) {
	from, _ := strconv.Atoi(r.URL.Query().Get("resourceVersion"))
	w.WriteHeader(200)
	for {
		c.mu.Lock()
		news, changed := c.events[from:], c.changed
		c.mu.Unlock()
		for _, one := range news {
			_ = json.NewEncoder(w).Encode(one)
		}
		from += len(news)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			return
		case <-changed:
		}
	}
}

func (c *Cluster) create(r *http.Request, answer func(int, any), no func(int, string)) {
	var one object
	if err := json.NewDecoder(r.Body).Decode(&one); err != nil {
		no(http.StatusBadRequest, err.Error())
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	name, _ := one["metadata"].(object)["name"].(string)
	switch wrong := wrongIn(one); {
	case c.refuse != "":
		no(http.StatusForbidden, c.refuse)
		return
	case wrong != "":
		no(http.StatusUnprocessableEntity, "the stand-in does not take this Pod: "+wrong)
		return
	case c.pods[name] != nil:
		no(http.StatusConflict, "pods \""+name+"\" already exists")
		return
	}
	p := &pod{object: one}
	c.pods[name] = p
	c.made = append(c.made, one)
	one["status"] = object{"phase": "Pending"}
	c.tellLocked("ADDED", one)
	if c.hold != nil {
		c.saysLocked(p, c.hold)
	} else {
		c.startLocked(name, p)
	}
	answer(http.StatusCreated, one)
}

// wrongIn says what a Pod has that no round of checks needs, or does not have, "" for nothing.
func wrongIn(one object) string {
	spec, _ := one["spec"].(object)
	all, _ := spec["containers"].([]any)
	if len(all) != 1 {
		return "it has not one container"
	}
	main, _ := all[0].(object)
	text, _ := json.Marshal(one)
	size, _ := main["resources"].(object)
	requests, _ := size["requests"].(object)
	limits, _ := size["limits"].(object)
	for wrong, is := range map[string]bool{
		"it is not known as a job":            one["metadata"].(object)["labels"].(object)["agenity.org/runs"] != "job",
		"it has a key of the cluster":         spec["automountServiceAccountToken"] != false || spec["serviceAccountName"] != nil,
		"it names other services":             spec["enableServiceLinks"] != false,
		"it can ask for names":                spec["dnsPolicy"] != "None" || !bytes.Contains(text, []byte(`"dnsConfig":{"nameservers":["127.0.0.1"]}`)),
		"it has no end":                       spec["activeDeadlineSeconds"] == nil || spec["restartPolicy"] != "Never",
		"it runs another program":             fmt.Sprint(main["command"]) != "[/usr/local/bin/agenity]",
		"it could write into the image":       main["securityContext"].(object)["readOnlyRootFilesystem"] != true,
		"it can take memory from others":      requests["memory"] == nil || requests["memory"] != limits["memory"],
		"its disk is not kept":                requests["ephemeral-storage"] == nil || requests["ephemeral-storage"] != limits["ephemeral-storage"],
		"it has a Secret, a claim or a node":  bytes.Contains(text, []byte("valueFrom")) || bytes.Contains(text, []byte("persistentVolumeClaim")) || bytes.Contains(text, []byte("hostPath")),
		"a folder has no limit":               bytes.Count(text, []byte(`"emptyDir"`)) != bytes.Count(text, []byte(`"sizeLimit"`)),
		"it takes requests":                   main["ports"] != nil || main["readinessProbe"] != nil,
		"it shares something with a computer": spec["hostNetwork"] != nil || spec["hostPID"] != nil,
	} {
		if is {
			return wrong
		}
	}
	return ""
}

// startLocked runs what is in a Pod.
func (c *Cluster) startLocked(name string, p *pod) {
	me, err := os.Executable()
	if err != nil {
		c.t.Error(err)
		return
	}
	main := p.object["spec"].(object)["containers"].([]any)[0].(object)
	disk, err := os.MkdirTemp(c.disks, "pod-")
	if err != nil {
		c.t.Error(err)
		return
	}
	home := filepath.Join(disk, "home")
	args := []string{Command}
	for _, one := range main["args"].([]any) {
		args = append(args, one.(string))
	}
	run := exec.Command(me, args...)
	run.Env = append([]string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + home}, c.Env...)
	for _, one := range main["env"].([]any) {
		run.Env = append(run.Env, one.(object)["name"].(string)+"="+strings.ReplaceAll(one.(object)["value"].(string), "$$(", "$("))
	}
	var said bytes.Buffer
	run.Dir, run.Stdout, run.Stderr = home, &said, &said
	if err := os.Mkdir(home, 0o755); err != nil {
		c.t.Error(err)
		return
	}
	placed := []object{{"type": "PodScheduled", "status": "True"}}
	c.saysLocked(p, object{"phase": "Pending", "conditions": placed})
	if err := run.Start(); err != nil {
		c.t.Error(err)
		return
	}
	p.run = run
	c.saysLocked(p, object{"phase": "Running", "podIP": "127.0.0.1", "conditions": placed, "containerStatuses": []object{{"name": "main", "ready": true, "state": object{"running": object{}}}}})
	c.atWork.Add(1)
	go func() {
		defer c.atWork.Done()
		_ = run.Wait()
		c.mu.Lock()
		defer c.mu.Unlock()
		p.over = true
		code, phase := run.ProcessState.ExitCode(), "Succeeded"
		if code != 0 {
			phase = "Failed"
		}
		status := p.says
		if status == nil {
			status = object{"phase": phase, "containerStatuses": []object{{"name": "main", "state": object{"terminated": object{"exitCode": code, "message": said.String()}}}}}
		}
		c.saysLocked(p, status)
		if p.object["metadata"].(object)["deletionTimestamp"] != nil {
			delete(c.pods, name)
			c.tellLocked("DELETED", p.object)
		}
	}()
}

// Main is a container. It returns the exit code.
func Main(args []string) int {
	me, err := os.Executable()
	if err != nil {
		return 126
	}
	cmd := exec.Command(me, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	code, err := podmantest.Contain(cmd, 24*time.Hour, nil)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 126
	}
	return code
}
