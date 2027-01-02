// Package meaning asks a model that somebody else runs what a text means (docs/adr/0061).
package meaning

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Gateway is a model that somebody else runs, behind an address that takes an OpenAI-compatible POST …/embeddings, as the model
// gateway of a platform does. An installation there has no model of its own.
type Gateway struct {
	at, model string
	key       func() (string, error)
	client    *http.Client

	mu sync.Mutex
	is string // which one answers. Behind the same name there can be another one tomorrow
}

const (
	gatewayWaits = 2 * time.Minute
	atOnce       = 16       // texts in one request
	mostAnswer   = 16 << 20 // bytes of an answer
)

// NewGateway does not ask it yet: it can come later than Agenity. The address ends before /embeddings. The key is asked again for each
// request, because one there can live an hour. The client is one that follows nobody to another address: the key is for this one alone.
func NewGateway(address, model string, key func() (string, error), client *http.Client) (*Gateway, error) {
	at, err := url.Parse(address)
	if err != nil || at.Scheme != "http" && at.Scheme != "https" || at.Host == "" || at.RawQuery != "" || at.Fragment != "" {
		return nil, errors.New("the address of the model for the meaning is not one: it is https://host/v1")
	}
	if at.User != nil { // it would stand in what others can read
		return nil, errors.New("the address of the model for the meaning has a password in it: that has a place of its own")
	}
	if model == "" {
		return nil, errors.New("the model for the meaning has no name")
	}
	return &Gateway{at: strings.TrimSuffix(address, "/") + "/embeddings", model: model, key: key, client: client}, nil
}

// Name is the model that answers behind the address. It is asked for one word when nobody knows yet.
func (g *Gateway) Name(ctx context.Context) (string, error) {
	g.mu.Lock()
	is := g.is
	g.mu.Unlock()
	if is != "" {
		return is, nil
	}
	_, is, err := g.ask(ctx, []string{"Agenity"})
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.is = is
	return is, nil
}

// Of gives an error when another model answers than the one that Name has given. Name gives the new one then.
func (g *Gateway) Of(ctx context.Context, texts []string) (all [][]float32, err error) {
	for len(texts) > 0 {
		some := texts[:min(len(texts), atOnce)]
		like, is, err := g.ask(ctx, some)
		if err != nil {
			return nil, err
		}
		g.mu.Lock()
		was := g.is
		g.is = is
		g.mu.Unlock()
		if was != "" && was != is {
			return nil, fmt.Errorf("the model for the meaning is another one now: %s, and it was %s", is, was)
		}
		all, texts = append(all, like...), texts[len(some):]
	}
	return all, nil
}

func (g *Gateway) ask(ctx context.Context, texts []string) (all [][]float32, is string, err error) {
	ctx, end := context.WithTimeout(ctx, gatewayWaits)
	defer end()
	said, err := json.Marshal(map[string]any{"model": g.model, "input": texts})
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.at, bytes.NewReader(said))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	key, err := g.key()
	if err != nil {
		return nil, "", fmt.Errorf("the key for the model for the meaning: %w", err)
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, err := g.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("the model for the meaning: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, mostAnswer))
	if err != nil {
		return nil, "", fmt.Errorf("the model for the meaning: %w", err)
	}
	if res.StatusCode != http.StatusOK { // its sentence can have a piece of the text in it, its code has not
		var why struct {
			Error struct {
				Code any `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(body, &why)
		if code, _ := why.Error.Code.(string); code != "" && len(code) < 60 {
			return nil, "", fmt.Errorf("the model for the meaning: %s answers %d %s", g.model, res.StatusCode, code)
		}
		return nil, "", fmt.Errorf("the model for the meaning: %s answers %d", g.model, res.StatusCode)
	}
	var answer struct {
		Model string `json:"model"`
		Data  []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || len(answer.Data) != len(texts) {
		return nil, "", errors.New("the model for the meaning gives an answer that is none")
	}
	all = make([][]float32, len(texts))
	seen, size := make([]bool, len(texts)), len(answer.Data[0].Embedding)
	for _, d := range answer.Data {
		if d.Index < 0 || d.Index >= len(texts) || seen[d.Index] || len(d.Embedding) != size || size == 0 {
			return nil, "", errors.New("the model for the meaning gives an answer that is none")
		}
		seen[d.Index], all[d.Index] = true, one(d.Embedding)
	}
	return all, fmt.Sprintf("%s %s %d", g.model, answer.Model, size), nil
}

// one gives a row the length 1, and nil for one that has none.
func one(row []float32) []float32 {
	long := 0.0
	for _, n := range row {
		long += float64(n) * float64(n)
	}
	if long == 0 || math.IsNaN(long) || math.IsInf(long, 0) {
		return nil
	}
	long = math.Sqrt(long)
	for i := range row {
		row[i] = float32(float64(row[i]) / long)
	}
	return row
}
