// Package openbao keeps the secrets of Agenity in OpenBao, in its store of keys and values (version 2) at the path "secret".
package openbao

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/agenity-org/agenity/internal/keychain"
)

//go:embed connector.yaml
var file []byte

func init() { keychain.Built.Register(file, tool{}) }

type tool struct{}

// Opens is for the token of somebody who may read, write and delete there.
func (tool) Opens(address, token string, client *http.Client) keychain.Store {
	return store{strings.TrimRight(address, "/") + "/v1/secret/", token, client}
}

type store struct {
	address string
	token   string
	client  *http.Client
}

const mostAnswer = 1 << 20

// calls asks for one secret: in "data" lies its newest version, and "metadata" is all of it.
func (s store) calls(method, part, key string, body any) ([]byte, error) {
	if key == "" {
		return nil, errors.New("a secret without a name")
	}
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		send = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, s.address+part+"/"+key, send)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Vault-Token", s.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	a, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("OpenBao does not answer: %w", err)
	}
	defer func() { _ = a.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(a.Body, mostAnswer))
	switch {
	case a.StatusCode == http.StatusNotFound:
		return nil, keychain.ErrNotFound
	case a.StatusCode == http.StatusForbidden || a.StatusCode == http.StatusUnauthorized:
		return nil, fmt.Errorf("OpenBao does not let this token in there (%d)", a.StatusCode)
	case a.StatusCode/100 != 2:
		return nil, fmt.Errorf("OpenBao answers with an error (%d): %.300s", a.StatusCode, bytes.TrimSpace(b))
	}
	return b, err
}

func (s store) Set(key, value string) error {
	_, err := s.calls(http.MethodPost, "data", key, map[string]any{"data": map[string]string{"value": value}})
	if errors.Is(err, keychain.ErrNotFound) {
		return errors.New(`OpenBao has no store of keys and values at the path "secret"`)
	}
	return err
}

func (s store) Get(key string) (string, error) {
	b, err := s.calls(http.MethodGet, "data", key, nil)
	if err != nil {
		return "", err
	}
	var is struct {
		Data struct {
			Data map[string]string `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &is); err != nil {
		return "", fmt.Errorf("OpenBao answers something else: %w", err)
	}
	value, there := is.Data.Data["value"]
	if !there {
		return "", keychain.ErrNotFound
	}
	return value, nil
}

// Delete takes away each version of it.
func (s store) Delete(key string) error {
	_, err := s.calls(http.MethodDelete, "metadata", key, nil)
	return err
}
