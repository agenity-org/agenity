package pods

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Cluster is the API of Kubernetes, as far as this program uses it: a handful of requests in
// JSON. The client library of Kubernetes would be larger than all of Agenity.
type Cluster struct {
	Address   string
	TokenFile string
	Client    *http.Client

	signers signers
}

const account = "/var/run/secrets/kubernetes.io/serviceaccount/"

// InCluster is the cluster that this program runs in, and the namespace of its Pod.
func InCluster() (*Cluster, string, error) {
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return nil, "", errors.New("this program runs in a Pod only: there is no KUBERNETES_SERVICE_HOST")
	}
	ca, err := os.ReadFile(account + "ca.crt")
	if err != nil {
		return nil, "", err
	}
	namespace, err := os.ReadFile(account + "namespace")
	if err != nil {
		return nil, "", err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, "", errors.New("the certificate of the cluster cannot be read")
	}
	return &Cluster{
		Address: "https://" + net.JoinHostPort(host, port), TokenFile: account + "token",
		Client: &http.Client{Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: true,
			IdleConnTimeout: 90 * time.Second, TLSHandshakeTimeout: 10 * time.Second,
		}},
	}, strings.TrimSpace(string(namespace)), nil
}

// apiError is an answer of the cluster that is no yes.
type apiError struct {
	Code    int    `json:"code"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

func (e *apiError) Error() string { return fmt.Sprintf("the cluster says %d: %s", e.Code, e.Message) }

func isCode(err error, code int) bool {
	var e *apiError
	return errors.As(err, &e) && e.Code == code
}

// open sends a request and returns the body of a yes. The caller closes it.
func (c *Cluster) open(ctx context.Context, method, path string, query url.Values, body any) (io.ReadCloser, error) {
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		send = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Address+path+"?"+query.Encode(), send)
	if err != nil {
		return nil, err
	}
	if c.TokenFile != "" {
		token, err := os.ReadFile(c.TokenFile) // the cluster changes it every hour
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 == 2 {
		return res.Body, nil
	}
	defer res.Body.Close()
	e := &apiError{}
	b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if json.Unmarshal(b, e) != nil || e.Message == "" {
		e.Message = strings.TrimSpace(string(b))
	}
	e.Code = res.StatusCode
	return nil, e
}

// call is open for an answer in JSON.
func (c *Cluster) call(ctx context.Context, method, path string, query url.Values, body, into any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	r, err := c.open(ctx, method, path, query, body)
	if err != nil {
		return err
	}
	defer r.Close()
	if into == nil {
		return nil
	}
	return json.NewDecoder(r).Decode(into)
}
