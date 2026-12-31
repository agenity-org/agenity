package runtimehttp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/keychain"
)

type inMemory struct {
	mu  sync.Mutex
	all map[string]string
}

func (m *inMemory) Set(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.all[key] = value
	return nil
}
func (m *inMemory) Get(key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if is, ok := m.all[key]; ok {
		return is, nil
	}
	return "", keychain.ErrNotFound
}
func (m *inMemory) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.all, key)
	return nil
}

// outside is a request of somebody who is no person here: no sign-in, and no page.
func (h *twoPeople) outside(method, path, body string, headers map[string]string) (int, string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.person.Handler().ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func signsCall(t *testing.T, secret, id string, at time.Time, body string) map[string]string {
	t.Helper()
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, key)
	fmt.Fprintf(mac, "%s.%d.%s", id, at.Unix(), body)
	return map[string]string{"webhook-id": id, "webhook-timestamp": fmt.Sprint(at.Unix()), "webhook-signature": "v1,AAAA v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))}
}

// An automation has an address of its own, and only who knows its secret comes in: with a signed call, or as an agent of
// others over A2A. Everybody else hears the same words, whether there is such an automation or not.
func TestAnAutomationIsCalledFromOutside(t *testing.T) {
	h := theTwo(t, "link")
	secrets := &inMemory{all: map[string]string{}}
	h.person.AutomationSecrets = secrets
	e, err := automations.New(t.Context(), automations.Options{Store: h.store.Automations(), Here: quick{}, Look: 5 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	h.person.Automations = e
	const at = "/api/v1/automations"
	wanted := `{"project": "https://git.example.org/crew/shop", "name": "Alarm", "does": "Look.", "when": {"call": true}, "active": true}`
	var one seenAutomation
	answer(t, h.person, h.grace(), "POST", at, wanted, 200, &one)
	call, a2a := at+"/"+one.ID+"/call", "/a2a/automations/"+one.ID
	if one.Call == nil || one.Call.Secret || one.Call.Path != call || one.Call.A2A != a2a {
		t.Fatalf("it is %+v", one.Call)
	}
	closed := func(what string, code int, body string) {
		t.Helper()
		if _, unknown := h.outside("POST", at+"/nobody/call", "", nil); code != http.StatusUnauthorized || !strings.HasPrefix(body, "Unauthorized") && body != unknown {
			t.Errorf("%s: %d %s", what, code, body)
		}
	}
	now := time.Now()
	code, body := h.outside("POST", call, "x", signsCall(t, "whsec_", "1", now, "x"))
	closed("without a secret nobody comes in", code, body)

	answer(t, h.person, h.ada(), "POST", at+"/"+one.ID+"/secret", "", 403, nil) // it is Grace's
	var made struct{ Secret string }
	answer(t, h.person, h.grace(), "POST", at+"/"+one.ID+"/secret", "", 200, &made)
	first := made.Secret
	answer(t, h.person, h.grace(), "POST", at+"/"+one.ID+"/secret", "", 200, &made)
	if made.Secret == first || len(made.Secret) < 40 {
		t.Fatal("a renewed secret is the old one")
	}

	good := signsCall(t, made.Secret, "1", now, "the disk is full")
	for what, headers := range map[string]map[string]string{"the old secret": signsCall(t, first, "1", now, "the disk is full"), "another body": signsCall(t, made.Secret, "1", now, "x"), "a call of yesterday": signsCall(t, made.Secret, "1", now.Add(-24*time.Hour), "the disk is full"),
		"no signature": {"webhook-id": "1"}, "another ID": {"webhook-id": "2", "webhook-timestamp": good["webhook-timestamp"], "webhook-signature": good["webhook-signature"]}} {
		code, body := h.outside("POST", call, "the disk is full", headers)
		closed(what, code, body)
	}
	code, body = h.outside("POST", call, "the disk is empty", good)
	closed("other words under a good signature", code, body)
	var run struct{ Run string }
	for i := range 2 { // whoever calls does not know whether the first one came
		code, body := h.outside("POST", call, "the disk is full", good)
		before := run.Run
		if err := json.Unmarshal([]byte(body), &run); err != nil || code != http.StatusAccepted || i > 0 && run.Run != before {
			t.Fatalf("a signed call: %d %s", code, body)
		}
	}
	answer(t, h.person, h.ada(), "GET", at+"/"+one.ID, "", 200, &one)
	if len(one.Runs) != 1 || !strings.Contains(one.Runs[0].What, "the disk is full") || !one.Call.Secret {
		t.Errorf("it has the runs %+v", one.Runs)
	}

	ctx := t.Context()
	go e.Work(ctx)
	bearer := func(secret, version string) map[string]string {
		return map[string]string{"Authorization": "Bearer " + secret, "A2A-Version": version}
	}
	for _, secret := range []string{first, "", "x"} {
		code, body := h.outside("GET", a2a+"/.well-known/agent-card.json", "", bearer(secret, "1.0"))
		closed("the card", code, body)
		code, body = h.outside("POST", a2a, `{"jsonrpc":"2.0","id":1,"method":"GetTask"}`, bearer(secret, "1.0"))
		closed("a task", code, body)
	}
	if code, body := h.outside("GET", a2a+"/.well-known/agent-card.json", "", bearer(made.Secret, "1.0")); code != 200 || !strings.Contains(body, `"url":"http://example.com`+a2a+`"`) || strings.Contains(body, "shop") {
		t.Errorf("the card is %d %s", code, body)
	}
	type task struct {
		ID        string
		ContextID string
		Status    struct {
			State   string
			Message struct{ Parts []struct{ Text string } }
		}
		Artifacts []struct{ Parts []struct{ Text string } }
	}
	asks := func(method, params, version string) (is task, code int) {
		t.Helper()
		_, body := h.outside("POST", a2a, `{"jsonrpc":"2.0","id":"q","method":"`+method+`","params":`+params+`}`, bearer(made.Secret, version))
		var got struct {
			ID     string
			Result json.RawMessage
			Error  struct{ Code int }
		}
		if err := json.Unmarshal([]byte(body), &got); err != nil || got.ID != "q" {
			t.Fatalf("%s: %v %s", method, err, body)
		}
		var sent struct{ Task *task }
		if _ = json.Unmarshal(got.Result, &sent); sent.Task != nil {
			return *sent.Task, got.Error.Code
		}
		_ = json.Unmarshal(got.Result, &is)
		return is, got.Error.Code
	}
	const message = `{"message":{"messageId":"m1","role":"ROLE_USER","contextId":"c","parts":[{"text":"Look at the search."}]}}`
	done, _ := asks("SendMessage", message, "1.0")
	if done.Status.State != "TASK_STATE_COMPLETED" || len(done.Artifacts) != 1 || done.Artifacts[0].Parts[0].Text != "All is well." {
		t.Errorf("an agent of others gets %+v", done)
	}
	if done.ContextID != "c" { // the one of the caller: another one may not come back
		t.Errorf("the answer belongs to the conversation %q", done.ContextID)
	}
	if again, _ := asks("SendMessage", message, "1.0"); again.ID != done.ID {
		t.Errorf("the same message is another run: %s and %s", done.ID, again.ID)
	}
	if is, _ := asks("GetTask", `{"id":"`+done.ID+`"}`, "1.0"); is.Status.State != "TASK_STATE_COMPLETED" {
		t.Errorf("the task is %+v", is)
	}
	for _, q := range []string{done.ID, "nobody"} { // a run takes one task and ends
		want := map[bool]int{true: -32004, false: -32001}[q == done.ID]
		if _, code := asks("SendMessage", strings.Replace(message, `"contextId":"c"`, `"taskId":"`+q+`"`, 1), "1.0"); code != want {
			t.Errorf("a second message to %q is answered with %d, want %d", q, code, want)
		}
	}
	if _, code := asks("CancelTask", `{"id":"`+done.ID+`"}`, "1.0"); code != -32002 {
		t.Errorf("a task that is over is stopped: %d", code)
	}
	for want, q := range map[int][3]string{-32009: {"GetTask", `{"id":"` + done.ID + `"}`, "0.3"}, -32001: {"GetTask", `{"id":"nobody"}`, "1.0"}, -32601: {"DeleteEverything", `{}`, "1.0"}, -32602: {"SendMessage", `{"message":{"messageId":"m2"}}`, "1.0"}} {
		if _, code := asks(q[0], q[1], q[2]); code != want {
			t.Errorf("%v is answered with %d, want %d", q, code, want)
		}
	}
	answer(t, h.person, h.grace(), "POST", at+"/"+one.ID+"/off", "", 200, nil)
	if _, code := asks("SendMessage", strings.Replace(message, "m1", "m3", 1), "1.0"); code != -32004 {
		t.Errorf("one that is switched off answers %d", code)
	}

	answer(t, h.person, h.grace(), "DELETE", at+"/"+one.ID, "", 200, nil)
	if len(secrets.all) > 0 {
		t.Errorf("of an automation that is gone is left: %d secrets", len(secrets.all))
	}
}

// The key for an agent of others goes in and never comes out, and it does not go to another address.
func TestTheKeyOfAnAgentOfOthers(t *testing.T) {
	h := theTwo(t, "link")
	secrets := &inMemory{all: map[string]string{}}
	h.person.AutomationSecrets = secrets
	e, err := automations.New(t.Context(), automations.Options{Store: h.store.Automations(), Here: quick{}})
	if err != nil {
		t.Fatal(err)
	}
	h.person.Automations = e
	const at = "/api/v1/automations"
	wanted := func(card, key string) string {
		return `{"project": "https://git.example.org/crew/shop", "name": "Asks", "does": "Look.", "when": {"clock": {"at": "08:00"}, "zone": "UTC"}, "on": {"agent": {"card": "` + card + `"}}` + key + `}`
	}
	var one seenAutomation
	do := func(method, path, body string) {
		t.Helper()
		one = seenAutomation{}
		if got := answer(t, h.person, h.grace(), method, path, body, 200, &one).Body.String(); strings.Contains(got, "k-123") {
			t.Errorf("%s %s says the key: %s", method, path, got)
		}
	}
	do("POST", at, wanted("https://a.example/agents/x", `, "agent_key": "k-123"`))
	id := one.ID
	if !one.AgentKey || secrets.all[AgentKey(id)] != "k-123" {
		t.Errorf("the key is not kept: %v", one.AgentKey)
	}
	if do("PUT", at+"/"+id, wanted("https://a.example/agents/x", "")); !one.AgentKey {
		t.Error("a change of something else takes the key away")
	}
	if do("PUT", at+"/"+id, wanted("https://b.example/agents/x", "")); one.AgentKey || len(secrets.all) > 0 {
		t.Error("the key goes to another address")
	}
	answer(t, h.person, h.grace(), "POST", at, wanted("https://a.example/x", `, "on_key": "vault-1"`), 400, nil)
	answer(t, h.person, h.grace(), "POST", at+"/"+id+"/secret", "", 400, nil) // the clock starts it

	// While the keychain takes nothing away, nothing changes, and the page hears why.
	do("PUT", at+"/"+id, wanted("https://b.example/agents/x", `, "agent_key": "k-123"`))
	for _, silent := range []*sealed{{inMemory: secrets, says: errors.New("the keychain does not answer")}, {inMemory: secrets}} {
		h.person.AutomationSecrets = silent
		for _, body := range []string{wanted("https://c.example/agents/x", ""), wanted("https://c.example/agents/x", `, "agent_key": "k-456"`), strings.Replace(wanted("", `, "agent_key": ""`), `{"agent": {"card": ""}}`, `{}`, 1), wanted("https://b.example/agents/x", `, "agent_key": ""`)} {
			var no struct{ Error string }
			if answer(t, h.person, h.grace(), "PUT", at+"/"+id, body, 503, &no); !strings.Contains(no.Error, "nothing was changed") {
				t.Errorf("the page hears %q", no.Error)
			}
			if do("GET", at+"/"+id, ""); one.On.Agent == nil || one.On.Agent.Card != "https://b.example/agents/x" || !one.AgentKey || secrets.all[AgentKey(id)] != "k-123" {
				t.Errorf("after %s it is %+v", body, one.On.Agent)
			}
		}
	}
	h.person.AutomationSecrets = secrets
	answer(t, h.person, h.ada(), "PUT", at+"/"+id, wanted("https://c.example/agents/x", ""), 403, nil) // it is Grace's
	if secrets.all[AgentKey(id)] != "k-123" {
		t.Error("somebody else takes the key away")
	}
	if do("PUT", at+"/"+id, wanted("https://c.example/agents/x", `, "agent_key": "k-456"`)); secrets.all[AgentKey(id)] != "k-456" || !one.AgentKey {
		t.Error("the key for the new address is not kept")
	}
	if do("PUT", at+"/"+id, wanted("https://c.example/agents/x", `, "agent_key": ""`)); len(secrets.all) != 0 || one.AgentKey {
		t.Error("the key cannot be taken away")
	}
}

// sealed is a keychain that takes nothing away, and says so or not.
type sealed struct {
	*inMemory
	says error
}

func (s *sealed) Delete(string) error { return s.says }

// Before a proposal is somebody's, everybody here can prepare it. The secret that one of them has made then does not start it
// on what is another one's.
func TestAYesEndsTheSecretsFromBefore(t *testing.T) {
	h := theTwo(t, "link")
	secrets := &inMemory{all: map[string]string{}}
	h.person.AutomationSecrets = secrets
	e, err := automations.New(t.Context(), automations.Options{Store: h.store.Automations(), Here: quick{}})
	if err != nil {
		t.Fatal(err)
	}
	h.person.Automations = e
	v, err := e.Propose(t.Context(), automations.Automation{Name: "Looks", Project: "https://git.example.org/crew/shop", Does: "Look.", When: automations.When{Call: true}}, "mira")
	if err != nil {
		t.Fatal(err)
	}
	at := "/api/v1/automations/" + v.ID
	var made struct{ Secret string }
	answer(t, h.person, h.grace(), "POST", at+"/secret", "", 200, &made)
	answer(t, h.person, h.ada(), "POST", at+"/on", "", 400, nil)
	answer(t, h.person, h.ada(), "POST", at+"/on", `{"seen": "another"}`, 400, nil)
	yes := `{"seen": "` + v.Version + `"}`
	h.person.AutomationSecrets = &sealed{inMemory: secrets}
	answer(t, h.person, h.ada(), "POST", at+"/on", yes, 503, nil)
	h.person.AutomationSecrets = secrets
	var one seenAutomation
	if answer(t, h.person, h.ada(), "GET", at, "", 200, &one); one.Active || one.Proposed == "" || one.Version != v.Version || !one.Call.Secret {
		t.Fatalf("before the yes it is %+v", one)
	}
	one = seenAutomation{}
	if answer(t, h.person, h.ada(), "POST", at+"/on", yes, 200, &one); !one.Active || one.OwnerName != "Ada" || one.Call.Secret {
		t.Errorf("after it: %+v", one)
	}
	if code, body := h.outside("POST", at+"/call", "x", signsCall(t, made.Secret, "1", time.Now(), "x")); code != http.StatusUnauthorized {
		t.Errorf("the secret of Grace starts what is Ada's: %d %s", code, body)
	}
	answer(t, h.person, h.grace(), "POST", at+"/secret", "", 403, nil)
	answer(t, h.person, h.ada(), "POST", at+"/secret", "", 200, &made)
	if code, body := h.outside("POST", at+"/call", "x", signsCall(t, made.Secret, "1", time.Now(), "x")); code != http.StatusAccepted {
		t.Errorf("her own secret: %d %s", code, body)
	}
}

// Whoever announces a call and does not send it holds no connection. One who has sent all of it gets its answer, however
// long the run takes.
func TestAStrangerHoldsNoConnection(t *testing.T) {
	h := theTwo(t, "link")
	h.person.AutomationSecrets = &inMemory{all: map[string]string{}}
	h.person.patience = 400 * time.Millisecond
	e, err := automations.New(t.Context(), automations.Options{Store: h.store.Automations(), Here: quick{}, Look: 5 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	h.person.Automations = e
	var one seenAutomation
	answer(t, h.person, h.grace(), "POST", "/api/v1/automations", `{"project": "https://git.example.org/crew/shop", "name": "Alarm", "does": "Look.", "when": {"call": true}, "active": true}`, 200, &one)
	var made struct{ Secret string }
	answer(t, h.person, h.grace(), "POST", "/api/v1/automations/"+one.ID+"/secret", "", 200, &made)
	srv := httptest.NewServer(h.person.Handler())
	defer srv.Close()
	a2a := "/a2a/automations/" + one.ID
	for _, head := range []string{"POST /api/v1/automations/nobody/call", "POST /api/v1/automations/" + one.ID + "/call", "POST /a2a/automations/nobody", "POST " + a2a, "GET " + a2a + "/.well-known/agent-card.json"} {
		for _, length := range []string{"Content-Length: 60000", "Transfer-Encoding: chunked"} {
			c, err := net.Dial("tcp", srv.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			_, _ = fmt.Fprintf(c, "%s HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer %s\r\n%s\r\n\r\n", head, made.Secret, length)
			over := make(chan struct{})
			go func() {
				_, _ = io.Copy(io.Discard, c)
				close(over)
			}()
			began, held := time.Now(), true
			for held && time.Since(began) < 5*time.Second {
				if _, err := io.WriteString(c, map[bool]string{true: "1\r\nx\r\n", false: "x"}[strings.HasPrefix(length, "T")]); err != nil {
					break
				}
				select {
				case <-over:
					held = false
				case <-time.After(50 * time.Millisecond):
				}
			}
			if time.Since(began) >= 5*time.Second {
				t.Errorf("%s, %s: one letter at a time holds the connection", head, length)
			}
			_ = c.Close()
		}
	}

	time.AfterFunc(3*h.person.patience, func() { e.Work(t.Context()) })
	r, err := http.NewRequest("POST", srv.URL+a2a, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"m1","role":"ROLE_USER","parts":[{"text":"Look."}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+made.Secret)
	r.Header.Set("A2A-Version", "1.0")
	got, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = got.Body.Close() }()
	if body, err := io.ReadAll(got.Body); err != nil || !strings.Contains(string(body), "TASK_STATE_COMPLETED") {
		t.Errorf("one who waits for a run gets %s, %v", body, err)
	}
}
