package places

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
	Client    *http.Client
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

// OnKubernetes says what an order wants that no Pod of the small program has. Without it the wish
// would be gone without a word, and the program runs where it should not.
func OnKubernetes(o Order) error {
	switch {
	case o.Job:
		return &Refusal{Code: NotPossible, Field: "job", Message: "Agenity cannot run checks on Kubernetes yet."}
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
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		send = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(k.Address, "/")+"/v1/pods"+path, send)
	if err != nil {
		return err
	}
	token, err := os.ReadFile(k.TokenFile)
	if err != nil {
		return fmt.Errorf("the token for the program that starts Pods: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	client := k.Client
	if client == nil {
		client = noRedirects
	}
	return answer(client, req, "The program that starts Pods", into, nil)
}
