package places

import (
	"bytes"
	"cmp"
	"context"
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

// Kubernetes is the cluster of the person. Agenity itself may not create Pods: it hands its
// orders to a small program that can do that and nothing else (`agenity pods`, internal/pods).
type Kubernetes struct {
	// Address is where that program takes orders.
	Address string
	// TokenFile holds the token of Agenity's service account, made for that program only. The
	// cluster changes it from time to time.
	TokenFile string
	// Token is another way to it, for a cluster that a connector gives.
	Token  func() string
	Client *http.Client

	called string // the name of a cluster that calls Agenity, see Called
}

// Called is a cluster somewhere else, whose program has called Agenity: dial opens a way to it over
// that line. The line has proven both sides, so no token goes there.
func Called(name string, dial func(context.Context) (net.Conn, error)) *Kubernetes {
	return &Kubernetes{Address: "http://pods", called: name, Client: &http.Client{
		CheckRedirect: noRedirects.CheckRedirect,
		Transport: &http.Transport{
			DialContext:     func(ctx context.Context, _, _ string) (net.Conn, error) { return dial(ctx) },
			IdleConnTimeout: 90 * time.Second,
		},
	}}
}

// Cost is nothing: the cluster is there and paid for, whatever runs on it.
func (k *Kubernetes) Cost(Order) float64 { return 0 }

func (k *Kubernetes) Offers(ctx context.Context, o Order) error {
	if k.Address == "" {
		return &Refusal{Code: NotPossible, Message: "This installation cannot start agents on Kubernetes. Whoever runs it can switch that on in the Helm chart (elsewhere.kubernetes.enabled)."}
	}
	if err := OnKubernetes(o); err != nil {
		return err
	}
	return k.ask(ctx, http.MethodGet, "", nil, nil)
}

// Facts are the most for one job.
func (k *Kubernetes) Facts(ctx context.Context) (is Facts, err error) {
	if k.Address == "" {
		return is, &Refusal{Code: NotPossible, Message: "Agenity cannot start Pods here. Whoever runs it can switch that on in the Helm chart (elsewhere.kubernetes.enabled)."}
	}
	err = k.askAt(ctx, http.MethodGet, "/v1/most", nil, &is)
	if CodeOf(err) == NotThere && k.called != "" {
		err = &Refusal{Code: NotPossible, Message: "What Agenity has installed in the cluster " + k.called + " is of an older version. A new command under Connectors brings it up to date."}
	} else if CodeOf(err) == NotThere {
		err = &Refusal{Code: NotPossible, Message: "The program that starts Pods here is from before Agenity had boxes. It needs the version of Agenity itself."}
	}
	return is, err
}

// Sweep stops the jobs of an earlier Agenity. One that runs ends by itself when its line does, but
// one that waits for a computer would keep its place. Whoever starts Pods can be starting itself.
func (k *Kubernetes) Sweep(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for {
		all, err := k.List(ctx)
		if no := (*Refusal)(nil); errors.As(err, &no) && no.Later {
			select {
			case <-ctx.Done():
				return err
			case <-time.After(3 * time.Second):
				continue
			}
		}
		for _, one := range all {
			if one.Job && !one.State.Over() {
				err = errors.Join(err, k.Stop(ctx, one.ID))
			}
		}
		return err
	}
}

// OnKubernetes says what an order wants that no Pod of the small program has. Without it the wish
// would be gone without a word, and the program runs where it should not.
func OnKubernetes(o Order) error {
	switch {
	case o.CardMemoryMiB > 0:
		return &Refusal{Code: NotPossible, Field: "card_memory_mib", Message: fmt.Sprintf(
			"This program needs a graphics card with %d MB of memory, and Agenity gives a program on Kubernetes processors, memory and disk space, but no graphics card.", o.CardMemoryMiB)}
	case !Standard.Covers(o.Level):
		return &Refusal{Code: NoLevel, Field: "level", Message: fmt.Sprintf(
			"This program must be hidden from the owner of the computer (%s), and on Kubernetes whoever runs the cluster can read what runs there (%s).", o.Level, Standard)}
	}
	return nil
}

func (k *Kubernetes) Start(ctx context.Context, o Order) (s Status, err error) {
	if err := cmp.Or(o.check(), OnKubernetes(o)); err != nil { // the program there can be older and not know what it leaves out
		return s, err
	}
	return s, k.ask(ctx, http.MethodPost, "", o, &s)
}

// State asks that program, which answers when its cluster tells it something new.
func (k *Kubernetes) State(ctx context.Context, id string, known Status) (now Status, err error) {
	q := url.Values{"state": {string(known.State)}, "reason": {known.Reason}}
	for {
		now = Status{}
		err := k.ask(ctx, http.MethodGet, "/"+url.PathEscape(id)+"?"+q.Encode(), nil, &now)
		var no *Refusal
		switch {
		case err == nil && !now.same(known):
			return now, nil
		case ctx.Err() != nil:
			return Status{}, ctx.Err()
		case err != nil && (!errors.As(err, &no) || !no.Later):
			return Status{}, err
		case err != nil: // it is started anew, for example
			select {
			case <-ctx.Done():
				return Status{}, ctx.Err()
			case <-time.After(3 * time.Second):
			}
		}
	}
}

func (k *Kubernetes) Stop(ctx context.Context, id string) error {
	err := k.ask(ctx, http.MethodDelete, "/"+url.PathEscape(id), nil, nil)
	if CodeOf(err) == NotThere {
		return nil
	}
	return err
}

func (k *Kubernetes) List(ctx context.Context) (all []Status, err error) {
	if k.Address == "" { // nothing was ever started there
		return nil, nil
	}
	return all, k.ask(ctx, http.MethodGet, "", nil, &all)
}

func (k *Kubernetes) Log(ctx context.Context, id string) (string, error) {
	var b bytes.Buffer
	if err := k.ask(ctx, http.MethodGet, "/"+url.PathEscape(id)+"/log", nil, &b); err != nil {
		return "", err
	}
	return lastOf(&b, 8000)
}

func (k *Kubernetes) ask(ctx context.Context, method, path string, body, into any) error {
	return k.askAt(ctx, method, "/v1/pods"+path, body, into)
}

func (k *Kubernetes) askAt(ctx context.Context, method, path string, body, into any) error {
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		send = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(k.Address, "/")+path, send)
	if err != nil {
		return err
	}
	who := "The program that starts Pods"
	if k.called != "" {
		who = "The cluster " + k.called
	} else if k.Token != nil {
		req.Header.Set("Authorization", "Bearer "+k.Token())
	} else {
		token, err := os.ReadFile(k.TokenFile)
		if err != nil {
			return fmt.Errorf("the token for the program that starts Pods: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	}
	client := k.Client
	if client == nil {
		client = noRedirects
	}
	return answer(client, req, who, into, nil)
}
