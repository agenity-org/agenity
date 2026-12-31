package line

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A company lets nobody out but over its proxy, which asks for a name, and signs its certificates itself. The chart
// says both to the program with HTTPS_PROXY and SSL_CERT_DIR (home.proxy, home.ca). A process reads them once, so
// the program is one of its own here.
func TestOutOverTheProxyOfACompany(t *testing.T) {
	if os.Getenv("THE_PROGRAM_BEHIND_IT") != "" {
		door, err := TakeDoor()
		if err != nil {
			t.Fatal(err)
		}
		_, key, _ := ed25519.GenerateKey(nil)
		_ = (&Post{Door: door, Key: key, Say: t.Logf, Orders: http.NotFoundHandler()}).Run(context.Background())
		return
	}
	host := newHost(t, 1)
	host.Carried = func(string, string) func(net.Conn) { return nil }
	agenity := httptest.NewTLSServer(host)
	defer agenity.Close()
	asked := make(chan string, 100)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- r.Method + " " + r.Host
		if r.Header.Get("Proxy-Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("ada:word")) {
			http.Error(w, "who are you?", http.StatusProxyAuthRequired)
			return
		}
		to, err := net.Dial("tcp", agenity.Listener.Addr().String())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer to.Close()
		w.WriteHeader(http.StatusOK)
		from, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer from.Close()
		go func() { _, _ = io.Copy(to, from); _ = to.Close() }()
		_, _ = io.Copy(from, to)
	}))
	defer proxy.Close()
	ca := t.TempDir()
	if err := os.WriteFile(filepath.Join(ca, "ca.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: agenity.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	door := doorOf(host, "cellar")
	door.To = "wss://example.com/building" // the name in the certificate of httptest, and nobody here asks for its number
	runs := func(ctx context.Context, more ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestOutOverTheProxyOfACompany$", "-test.v")
		cmd.Env = append(os.Environ(), append([]string{"THE_PROGRAM_BEHIND_IT=1", Variable + "=" + door.String(), "HTTPS_PROXY=" + strings.Replace(proxy.URL, "://", "://ada:word@", 1)}, more...)...)
		return cmd
	}

	short, end := context.WithTimeout(t.Context(), 3*time.Second)
	defer end()
	if said, _ := runs(short).CombinedOutput(); !strings.Contains(string(said), "certificate") {
		t.Errorf("without the certificate of the company the program says: %s", said)
	}
	if up, _ := host.Line("cellar"); up {
		t.Error("it trusts whoever answers")
	}

	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	program := runs(ctx, "SSL_CERT_DIR="+ca)
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { stop(); _ = program.Wait() }()
	if _, err := host.Await(ctx, "cellar"); err != nil {
		t.Fatalf("it does not come over the proxy: %v", err)
	}
	if is := <-asked; is != "CONNECT example.com:443" {
		t.Errorf("the proxy was asked for %q", is)
	}
}
