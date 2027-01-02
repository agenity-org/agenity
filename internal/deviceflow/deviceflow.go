// Package deviceflow connects an account at a service without a typed key: the device
// authorization grant of RFC 8628. The person says yes on a page of the service, and Agenity asks
// until it has the token. Agenity runs on people's own computers and in Pods, so there is no
// address to which the service could send a browser back.
package deviceflow

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	// ErrNotOffered: the service is there, and connects nobody this way.
	ErrNotOffered = errors.New("it does not connect accounts so far")
	// ErrSilent: nobody answers there, or not as RFC 8628 says.
	ErrSilent = errors.New("it does not answer")
	// ErrNo: the person said no.
	ErrNo = errors.New("the answer there was no")
	// ErrLate: nobody said yes in time.
	ErrLate = errors.New("nobody said yes there in time")
)

// Grant is a question that a person answers on a page of the service.
type Grant struct {
	Page  string // where they say yes
	Code  string // the page shows it too, so that they know it is the same question
	Until time.Time

	way          http.RoundTripper
	base, device string
	every        time.Duration
}

// The RFC's usual pause between two questions, and a limit for the life of a grant. Tests shorten second.
const (
	usualPause = 5
	longest    = 30 * 60
)

var second = time.Second

const grantType = "urn:ietf:params:oauth:grant-type:device_code"

// Offered says whether the service connects accounts this way. It begins nothing: it asks for the
// token of a grant that there is not, which a service that knows this way refuses. way leads there, nil for the usual one.
func Offered(ctx context.Context, way http.RoundTripper, base string) error {
	_, status, err := post(ctx, way, base+"/token", map[string]string{"grant_type": grantType, "device_code": "none", "client_id": "agenity", "client_name": "Agenity"}, &struct{}{})
	switch {
	case status == http.StatusNotFound:
		return ErrNotOffered
	case status == 0 || status >= 500:
		return cmp.Or(err, ErrSilent)
	}
	return nil
}

// Ask begins: it gets the page and the code for the person.
func Ask(ctx context.Context, way http.RoundTripper, base, scope string) (*Grant, error) {
	var got struct {
		Device   string `json:"device_code"`
		Code     string `json:"user_code"`
		Page     string `json:"verification_uri"`
		Complete string `json:"verification_uri_complete"`
		Expires  int    `json:"expires_in"`
		Interval int    `json:"interval"`
	}
	refused, status, err := post(ctx, way, base+"/code", map[string]string{"client_id": "agenity", "client_name": "Agenity", "scope": scope}, &got)
	switch {
	case status == http.StatusNotFound:
		return nil, ErrNotOffered
	case err != nil:
		return nil, err
	case refused != "":
		return nil, fmt.Errorf("it refuses that (%s)", refused)
	}
	page := cmp.Or(got.Complete, got.Page)
	if got.Device == "" || !isPage(page) {
		return nil, ErrSilent
	}
	lasts := min(cmp.Or(max(got.Expires, 0), 10*60), longest)
	return &Grant{Page: page, Code: got.Code, Until: time.Now().Add(time.Duration(lasts) * second),
		way: way, base: base, device: got.Device, every: time.Duration(cmp.Or(max(got.Interval, 0), usualPause)) * second}, nil
}

// Wait asks until the person has answered, and returns the token.
func (g *Grant) Wait(ctx context.Context) (string, error) {
	ctx, cancel := context.WithDeadlineCause(ctx, g.Until, ErrLate)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return "", context.Cause(ctx)
		case <-time.After(g.every):
		}
		var got struct {
			Token string `json:"access_token"`
		}
		refused, _, err := post(ctx, g.way, g.base+"/token", map[string]string{
			"grant_type": grantType, "device_code": g.device, "client_id": "agenity", "client_name": "Agenity",
		}, &got)
		switch {
		case err != nil: // the way was broken, or the service starts anew: less often then
			g.every = min(2*g.every, time.Minute)
		case refused == "authorization_pending":
		case refused == "slow_down":
			g.every += 5 * second
		case refused == "access_denied":
			return "", ErrNo
		case refused == "expired_token":
			return "", ErrLate
		case refused != "":
			return "", fmt.Errorf("it refuses that (%s)", refused)
		case strings.TrimSpace(got.Token) == "":
			return "", ErrSilent
		default:
			return strings.TrimSpace(got.Token), nil
		}
	}
}

// patience is for one question to the service.
const patience = 10 * time.Second

// post asks. refused is the error code of the service. err: it did not answer, or in no form that we know.
func post(ctx context.Context, way http.RoundTripper, address string, body map[string]string, into any) (refused string, status int, err error) {
	b, err := json.Marshal(body)
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(b))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	client := &http.Client{
		Transport:     way,
		Timeout:       patience,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	a, err := client.Do(req)
	if err != nil {
		return "", 0, ErrSilent
	}
	defer a.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(a.Body, 64<<10))
	if err != nil || a.StatusCode >= 500 {
		return "", a.StatusCode, ErrSilent
	}
	if a.StatusCode == http.StatusOK {
		if json.Unmarshal(raw, into) != nil {
			return "", a.StatusCode, ErrSilent
		}
		return "", a.StatusCode, nil
	}
	var no struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &no) != nil || !isCode(no.Error) {
		return "", a.StatusCode, ErrSilent
	}
	return no.Error, a.StatusCode, nil
}

// isPage: the browser of the person opens it, so it is a web page and nothing else.
func isPage(address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.User != nil {
		return false
	}
	host := u.Hostname()
	return u.Scheme == "https" || u.Scheme == "http" && (host == "127.0.0.1" || host == "localhost")
}

// isCode: an error code goes into a sentence for the person, so it is a word and not a text.
func isCode(s string) bool {
	return s != "" && len(s) <= 40 && strings.Trim(s, "abcdefghijklmnopqrstuvwxyz_") == ""
}
