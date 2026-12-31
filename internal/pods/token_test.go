package pods

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/places"
)

// discovery is the part of a cluster that shows with which keys it signs. The keys are made up.
type discovery struct {
	mu     sync.Mutex
	keys   map[string]crypto.Signer
	closed bool
	asked  int
}

func (d *discovery) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || r.Header.Get("Authorization") != "Bearer its-own" {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"kind":"Status","message":"forbidden","code":403}`))
		return
	}
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		_ = json.NewEncoder(w).Encode(object{"issuer": "https://cluster.example", "jwks_uri": "https://elsewhere.example/keys"})
	case "/openid/v1/jwks":
		d.asked++
		all := []object{{"kty": "oct", "kid": "odd", "k": "AAAA"}}
		for id, key := range d.keys {
			one := object{"kid": id, "use": "sig"}
			switch k := key.Public().(type) {
			case *rsa.PublicKey:
				one["kty"], one["alg"], one["n"], one["e"] = "RSA", "RS256", b64(k.N.Bytes()), b64(big.NewInt(int64(k.E)).Bytes())
			case *ecdsa.PublicKey:
				point, err := k.Bytes()
				if err != nil {
					panic(err)
				}
				size := (len(point) - 1) / 2
				one["kty"], one["crv"], one["x"], one["y"] = "EC", k.Curve.Params().Name, b64(point[1:1+size]), b64(point[1+size:])
			}
			all = append(all, one)
		}
		_ = json.NewEncoder(w).Encode(object{"keys": all})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func rsaKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)
	return k
}

func ecKey(t *testing.T, c elliptic.Curve) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(c, rand.Reader)
	must(t, err)
	return k
}

// signed makes a token as Kubernetes does.
func signed(t *testing.T, key crypto.Signer, head, claims object) string {
	t.Helper()
	h, _ := json.Marshal(head)
	c, _ := json.Marshal(claims)
	text := b64(h) + "." + b64(c)
	hash := crypto.SHA256
	if k, ok := key.(*ecdsa.PrivateKey); ok {
		if k.Curve == elliptic.P384() {
			hash = crypto.SHA384
		}
		d := hash.New()
		d.Write([]byte(text))
		r, s, err := ecdsa.Sign(rand.Reader, k, d.Sum(nil))
		must(t, err)
		size := (k.Curve.Params().BitSize + 7) / 8
		return text + "." + b64(append(r.FillBytes(make([]byte, size)), s.FillBytes(make([]byte, size))...))
	}
	d := hash.New()
	d.Write([]byte(text))
	sum, err := key.Sign(rand.Reader, d.Sum(nil), hash)
	must(t, err)
	return text + "." + b64(sum)
}

// asCluster is what Kubernetes writes into the token of Agenity for this program.
func asCluster(change func(c object)) object {
	now := time.Now()
	c := object{
		"iss": "https://cluster.example", "sub": "system:serviceaccount:agents:agenity", "aud": []string{Audience},
		"iat": now.Unix(), "nbf": now.Unix(), "exp": now.Add(10 * time.Minute).Unix(), "jti": "x",
		"kubernetes.io": object{"namespace": "agents", "pod": object{"name": "p", "uid": "1"}, "serviceaccount": object{"name": "agenity", "uid": "2"}},
	}
	if change != nil {
		change(c)
	}
	return c
}

func TestWhoIsLetIn(t *testing.T) {
	key, stranger, small, middle := rsaKey(t), rsaKey(t), ecKey(t, elliptic.P256()), ecKey(t, elliptic.P384())
	d := &discovery{keys: map[string]crypto.Signer{"k1": key, "k2": small, "k3": middle}}
	cluster := httptest.NewServer(d)
	defer cluster.Close()
	own := filepath.Join(t.TempDir(), "token")
	must(t, os.WriteFile(own, []byte("its-own\n"), 0o600))
	const from = "system:serviceaccount:agents:agenity"
	p := New(&Cluster{Address: cluster.URL, TokenFile: own, Client: cluster.Client()}, Settings{Say: t.Logf})
	p.synced = true
	h := &Handler{Pods: p, From: from}
	call := func(token string) int {
		r := httptest.NewRequest("GET", "/v1/pods", nil)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}

	rs := object{"alg": "RS256", "kid": "k1"}
	good := signed(t, key, rs, asCluster(nil))
	for name, token := range map[string]string{
		"RSA":         good,
		"P-256":       signed(t, small, object{"alg": "ES256", "kid": "k2"}, asCluster(nil)),
		"P-384":       signed(t, middle, object{"alg": "ES384", "kid": "k3"}, asCluster(nil)),
		"a new clock": signed(t, key, rs, asCluster(func(c object) { c["nbf"] = time.Now().Add(20 * time.Second).Unix() })),
	} {
		if code := call(token); code != http.StatusOK {
			t.Errorf("the token of Agenity, %s: %d", name, code)
		}
	}

	parts := strings.Split(good, ".")
	public, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	asPassword := func(secret []byte) string {
		h, _ := json.Marshal(object{"alg": "HS256", "kid": "k1"})
		text := b64(h) + "." + parts[1]
		m := hmac.New(sha256.New, secret)
		m.Write([]byte(text))
		return text + "." + b64(m.Sum(nil))
	}
	unsigned := func(alg, kid string) string {
		h, _ := json.Marshal(object{"alg": alg, "kid": kid})
		return b64(h) + "." + parts[1] + "."
	}
	other, _ := json.Marshal(asCluster(func(c object) { c["sub"] = from; c["exp"] = time.Now().Add(time.Hour).Unix() }))
	of := func(namespace, name string) func(object) {
		return func(c object) {
			c["sub"] = "system:serviceaccount:" + namespace + ":" + name
			c["kubernetes.io"] = object{"namespace": namespace, "serviceaccount": object{"name": name, "uid": "3"}}
		}
	}
	refused := map[string]string{
		"nothing":                                 "",
		"no token":                                "abc",
		"three words":                             "a.b.c",
		"another account":                         signed(t, key, rs, asCluster(of("agents", "default"))),
		"the same name in another namespace":      signed(t, key, rs, asCluster(of("others", "agenity"))),
		"the token for the cluster itself":        signed(t, key, rs, asCluster(func(c object) { c["aud"] = []string{"https://cluster.example"} })),
		"no audience":                             signed(t, key, rs, asCluster(func(c object) { delete(c, "aud") })),
		"an audience that only begins so":         signed(t, key, rs, asCluster(func(c object) { c["aud"] = []string{Audience + "-2"} })),
		"an expired one":                          signed(t, key, rs, asCluster(func(c object) { c["exp"] = time.Now().Add(-time.Second).Unix() })),
		"one that never expires":                  signed(t, key, rs, asCluster(func(c object) { delete(c, "exp") })),
		"one for later":                           signed(t, key, rs, asCluster(func(c object) { c["nbf"] = time.Now().Add(5 * time.Minute).Unix() })),
		"another issuer":                          signed(t, key, rs, asCluster(func(c object) { c["iss"] = "https://other.example" })),
		"no issuer":                               signed(t, key, rs, asCluster(func(c object) { delete(c, "iss") })),
		"the key of another issuer":               signed(t, stranger, rs, asCluster(nil)),
		"the key of another issuer, by its name":  signed(t, stranger, object{"alg": "RS256", "kid": "theirs"}, asCluster(nil)),
		"a key without a name":                    signed(t, key, object{"alg": "RS256"}, asCluster(nil)),
		"alg none":                                unsigned("none", "k1"),
		"alg None":                                unsigned("None", "k1"),
		"no alg":                                  unsigned("", "k1"),
		"alg none, and the signature of another":  unsigned("none", "k1") + parts[2],
		"RS256 without a signature":               unsigned("RS256", "k1"),
		"the public key as a password":            asPassword(public),
		"the public key as a password, as a file": asPassword(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public})),
		"another algorithm of the same key":       signed(t, key, object{"alg": "RS512", "kid": "k1"}, asCluster(nil)),
		"the algorithm of another key":            signed(t, small, object{"alg": "RS256", "kid": "k2"}, asCluster(nil)),
		"other words under the same signature":    parts[0] + "." + b64(other) + "." + parts[2],
		"a rule that this program does not know":  signed(t, key, object{"alg": "RS256", "kid": "k1", "crit": []string{"x"}}, asCluster(nil)),
		"the subject is another account":          signed(t, key, rs, asCluster(func(c object) { c["sub"] = "system:serviceaccount:agents:default" })),
		"two names in one token":                  signed(t, key, rs, asCluster(func(c object) { of("agents", "default")(c); c["sub"] = from })),
		"a person of the cluster":                 signed(t, key, rs, asCluster(func(c object) { delete(c, "kubernetes.io") })),
	}
	for name, token := range refused {
		if code := call(token); code != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, code)
		}
	}
	d.mu.Lock()
	if d.asked != 1 {
		t.Errorf("the keys were read %d times: whoever sends nonsense makes this program ask the cluster", d.asked)
	}
	// The cluster changes its key.
	next := rsaKey(t)
	d.keys = map[string]crypto.Signer{"k4": next}
	d.mu.Unlock()
	older := func(age time.Duration) {
		s := &p.cluster.signers
		s.mu.Lock()
		s.read = time.Now().Add(-age)
		s.mu.Unlock()
	}
	older(keysPause + time.Second)
	if code := call(signed(t, next, object{"alg": "RS256", "kid": "k4"}, asCluster(nil))); code != http.StatusOK {
		t.Errorf("a token under the new key: %d", code)
	}
	if code := call(good); code != http.StatusUnauthorized {
		t.Errorf("a token under a key that the cluster does not have any more: %d", code)
	}
	// Without the keys nobody comes in, also who came in before.
	d.mu.Lock()
	d.closed = true
	d.mu.Unlock()
	older(keysHold + time.Second)
	if code := call(signed(t, next, object{"alg": "RS256", "kid": "k4"}, asCluster(nil))); code != http.StatusServiceUnavailable {
		t.Errorf("without the keys of the cluster: %d", code)
	}
	if who, err := p.cluster.WhoIs(context.Background(), good, ""); who != "" || err == nil {
		t.Errorf("without the keys it is %q, %v", who, err)
	}
	h.From = ""
	if code := call(good); code != http.StatusUnauthorized {
		t.Errorf("without a setting for whom it works: %d", code)
	}
}

// The account of this program, which the Pods belong to, stands in its own token.
func TestWhoThisProgramIs(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token")
	c := &Cluster{TokenFile: file}
	must(t, os.WriteFile(file, []byte(signed(t, rsaKey(t), object{"alg": "RS256"}, asCluster(nil))+"\n"), 0o600))
	if own, err := c.itself(); err != nil || own["name"] != "agenity" || own["uid"] != "2" || own["kind"] != "ServiceAccount" {
		t.Errorf("it is %v, %v", own, err)
	}
	must(t, os.WriteFile(file, []byte("no-token"), 0o600))
	if own, err := c.itself(); err == nil {
		t.Errorf("without a token it is %v", own)
	}
}

// By its label a cluster tells the Pods of agents from its own, and the sign-in of a person is
// on no disk.
func TestTheFormOfAPod(t *testing.T) {
	s := &Settings{Owner: "agenity", AgentImage: "example.org/agent:1", Images: []string{"example.org/speech:1"}, Disk: "10Gi"}
	for name, o := range map[string]places.Order{
		"agent":   {ID: "a", CPUs: 2, MemoryMiB: 4096, Stays: true},
		"program": {ID: "s", Image: "example.org/speech:1", CPUs: 1, MemoryMiB: 512, Stays: true, Port: 8080},
	} {
		form, err := s.form(o)
		must(t, err)
		b, _ := json.Marshal(form)
		if label := form["metadata"].(object)["labels"].(object)["app.kubernetes.io/component"]; label != "agent-pod" {
			t.Errorf("the label of an %s is %v", name, label)
		}
		memory := strings.Contains(string(b), `{"emptyDir":{"medium":"Memory","sizeLimit":"512Mi"},"name":"claude"}`) && strings.Contains(string(b), `{"mountPath":"/home/agent/.claude","name":"claude"}`)
		if memory != (name == "agent") {
			t.Errorf("the folder of the sign-in of an %s: %s", name, b)
		}
		if n := strings.Count(string(b), "sizeLimit"); n != strings.Count(string(b), "emptyDir") {
			t.Errorf("a folder of an %s has no limit: %s", name, b)
		}
	}
}

// A Pod leaves a computer that does not answer after a minute. One whose sign-in lies there stays as
// long as the cluster lets it: no other computer can take it.
func TestAPodLeavesAComputerThatDoesNotAnswer(t *testing.T) {
	s := &Settings{AgentImage: "example.org/agent:1", Images: []string{"example.org/speech:1"}, Accounts: true}
	for name, c := range map[string]struct {
		o    places.Order
		want string
	}{
		"an agent": {places.Order{ID: "a", CPUs: 1, MemoryMiB: 512, Stays: true},
			`[{"effect":"NoExecute","key":"node.kubernetes.io/unreachable","operator":"Exists","tolerationSeconds":60},{"effect":"NoExecute","key":"node.kubernetes.io/not-ready","operator":"Exists","tolerationSeconds":60}]`},
		"a program": {places.Order{ID: "s", Image: "example.org/speech:1", CPUs: 1, MemoryMiB: 512, Stays: true},
			`[{"effect":"NoExecute","key":"node.kubernetes.io/unreachable","operator":"Exists","tolerationSeconds":60},{"effect":"NoExecute","key":"node.kubernetes.io/not-ready","operator":"Exists","tolerationSeconds":60}]`},
		"an agent on an account": {places.Order{ID: "c", CPUs: 1, MemoryMiB: 512, Stays: true, SignIn: "claude-1a2b3c4d"}, "null"},
	} {
		form, err := s.form(c.o)
		must(t, err)
		if b, _ := json.Marshal(form["spec"].(object)["tolerations"]); string(b) != c.want {
			t.Errorf("%s has %s, and not %s", name, b, c.want)
		}
	}
}

// An agent sees the folder of one account, and nobody else sees any.
func TestTheFolderOfASignIn(t *testing.T) {
	with := &Settings{AgentImage: "example.org/agent:1", Images: []string{"example.org/speech:1"}, SignIns: "sign-ins"}
	bound := &Settings{AgentImage: "example.org/agent:1", SignIns: "sign-ins", Beside: map[string]string{"app.kubernetes.io/instance": "agents"}}
	agent := places.Order{ID: "a", CPUs: 1, MemoryMiB: 512, Stays: true, SignIn: "claude-1a2b3c4d"}
	text := func(s *Settings, o places.Order) string {
		form, err := s.form(o)
		must(t, err)
		b, _ := json.Marshal(form["spec"])
		return string(b)
	}
	const mount, claim = `{"mountPath":"/run/claude-login","name":"sign-in","subPath":"claude-1a2b3c4d/.claude"}`, `{"name":"sign-in","persistentVolumeClaim":{"claimName":"sign-ins"}}`
	if is := text(with, agent); !strings.Contains(is, mount) || !strings.Contains(is, claim) || strings.Contains(is, "affinity") {
		t.Errorf("the Pod is %s", is)
	}
	if is := text(bound, agent); !strings.Contains(is, `"podAffinity":{"requiredDuringSchedulingIgnoredDuringExecution":[{"labelSelector":{"matchLabels":{"app.kubernetes.io/instance":"agents"}},"topologyKey":"kubernetes.io/hostname"}]}`) {
		t.Errorf("where the volume is on one node only, the Pod is %s", is)
	}
	without := agent
	without.SignIn = ""
	if is := text(bound, without); strings.Contains(is, "persistentVolumeClaim") || strings.Contains(is, "affinity") {
		t.Errorf("without an account the Pod is %s", is)
	}
	speech := agent
	speech.Image = "example.org/speech:1"
	for name, c := range map[string]struct {
		s *Settings
		o places.Order
	}{"no volume here": {&Settings{AgentImage: "example.org/agent:1"}, agent}, "a program that is no agent": {with, speech}} {
		if _, err := c.s.form(c.o); places.CodeOf(err) != places.NotAllowed {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, account := range []string{"..", "../state", "a/b", "A", "a.b", ".run-1"} {
		o := agent
		if o.SignIn = account; places.CodeOf(o.Check()) != places.BadOrder {
			t.Errorf("an order takes the account %q", account)
		}
	}
}

// What an order wants and no Pod has is refused in words, and is not left out.
func TestAPodRefusesWhatItCannotDo(t *testing.T) {
	s := &Settings{AgentImage: "example.org/agent:1", Images: []string{"example.org/speech:1"}}
	fine := places.Order{ID: "a", CPUs: 1, MemoryMiB: 512, Stays: true}
	for name, c := range map[string]struct {
		change            func(o *places.Order)
		code, field, says string
	}{
		"a graphics card":           {func(o *places.Order) { o.CardMemoryMiB, o.Image = 8192, "example.org/speech:1" }, places.NotPossible, "card_memory_mib", "needs a graphics card with 8192 MB of memory, and Agenity gives a program on Kubernetes processors, memory and disk space, but no graphics card."},
		"hidden from the owner":     {func(o *places.Order) { o.Level = places.Sealed }, places.NoLevel, "level", "(sealed), and on Kubernetes whoever runs the cluster can read what runs there (standard)."},
		"the memory is encrypted":   {func(o *places.Order) { o.Level = places.EncryptedMemory }, places.NoLevel, "level", "(encrypted-memory), and on Kubernetes"},
		"a level that nobody knows": {func(o *places.Order) { o.Level = "x" }, places.BadOrder, "level", "Nobody knows the level"},
	} {
		o := fine
		c.change(&o)
		_, err := s.form(o)
		no, _ := err.(*places.Refusal)
		if no == nil || no.Code != c.code || no.Field != c.field || no.Later || !strings.Contains(no.Message, c.says) {
			t.Errorf("%s: %+v", name, no)
		}
	}
	for _, level := range []places.Level{"", places.Standard} {
		o := fine
		if o.Level = level; places.CodeOf(func() error { _, err := s.form(o); return err }()) != "" {
			t.Errorf("the level %q is refused", level)
		}
	}
}
