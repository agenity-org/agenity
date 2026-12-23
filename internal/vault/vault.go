// Package vault provides an encrypted local credential store.
//
// Credentials are stored in ~/.local/state/chepherd/vault.json (or the
// runtime state-dir equivalent). Values are AES-256-GCM encrypted with the
// random key in vault.key beside it. Whoever can read both files can read the
// values; without vault.key they are lost.
//
// At spawn time the runtime calls Inject(sess) to merge matching credentials
// as env vars into the spawned agent's environment.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ProviderMeta describes a known credential provider.
type ProviderMeta struct {
	Label       string // human-readable (e.g. "Claude OAuth")
	DefaultEnv  string // default env var name at injection
	Description string
}

// KnownProviders lists the providers the UI exposes by default.
var KnownProviders = map[string]ProviderMeta{
	"claude-oauth": {
		Label:       "Claude OAuth (subscription)",
		DefaultEnv:  "", // delivered via /run/secrets/claude-credentials file mount
		Description: "Full claude-code OAuth credentials JSON (paste from ~/.claude/.credentials.json or auto-captured via spawn-wizard login flow).",
	},
	"anthropic-api": {
		Label:       "Anthropic API Key",
		DefaultEnv:  "ANTHROPIC_API_KEY",
		Description: "sk-ant-... — used by claude-code for direct API access",
	},
	"openai-api": {
		Label:       "OpenAI API Key",
		DefaultEnv:  "OPENAI_API_KEY",
		Description: "sk-... — OpenAI-compatible API access",
	},
	"google-api": {
		Label:       "Google Gemini API Key",
		DefaultEnv:  "GEMINI_API_KEY",
		Description: "Free key: https://aistudio.google.com/app/apikey (no credit card)",
	},
	"groq-api": {
		Label:       "Groq API Key",
		DefaultEnv:  "GROQ_API_KEY",
		Description: "Free key: https://console.groq.com/keys (no credit card)",
	},
	"cerebras-api": {
		Label:       "Cerebras API Key",
		DefaultEnv:  "CEREBRAS_API_KEY",
		Description: "Free key: https://cloud.cerebras.ai (no credit card)",
	},
	"dashscope-api": {
		Label:       "Alibaba DashScope (Qwen) API Key",
		DefaultEnv:  "DASHSCOPE_API_KEY",
		Description: "https://dashscope.console.aliyun.com",
	},
	"gemini-oauth": {
		Label:       "Gemini CLI login (Google OAuth)",
		DefaultEnv:  "", // delivered via creds-file mount (mirrors claude-oauth)
		Description: "Free, no credit card — sign in with a Google account",
	},
	"qwen-oauth": {
		Label:       "Qwen Code login (Qwen OAuth)",
		DefaultEnv:  "", // delivered via creds-file mount (mirrors claude-oauth)
		Description: "Free, no credit card — https://chat.qwen.ai",
	},
	"copilot-oauth": {
		Label:       "GitHub Copilot login",
		DefaultEnv:  "", // delivered via creds-file mount (mirrors claude-oauth)
		Description: "GitHub OAuth — enable Copilot Free at https://github.com/settings/copilot",
	},
	"openrouter": {
		Label:       "OpenRouter API Key",
		DefaultEnv:  "OPENROUTER_API_KEY",
		Description: "sk-or-... — route via openrouter.ai",
	},
	"newapi": {
		Label:       "NewAPI / qwen key",
		DefaultEnv:  "NEW_API_KEY",
		Description: "OpenOva NewAPI key for qwen-coder / kimi models",
	},
	"github-pat": {
		Label:       "GitHub PAT",
		DefaultEnv:  "GITHUB_TOKEN",
		Description: "github_pat_... — gh CLI, issue ops, PR creation",
	},
	"gitlab-pat": {
		Label:       "GitLab PAT",
		DefaultEnv:  "GITLAB_TOKEN",
		Description: "glpat-... — gl CLI / GitLab API",
	},
	"gitea": {
		Label:       "Gitea token",
		DefaultEnv:  "GITEA_TOKEN",
		Description: "Gitea personal access token",
	},
	"custom": {
		Label:       "Custom env var",
		DefaultEnv:  "",
		Description: "Arbitrary key=value injected verbatim",
	},
}

// Cred is one stored credential.
type Cred struct {
	ID        string    `json:"id"`
	Provider  string    `json:"provider"`
	Label     string    `json:"label"`   // user-given name (e.g. "work claude max")
	EnvVar    string    `json:"env_var"` // injection env var (overrides provider default)
	Cipher    string    `json:"cipher"`  // base64(nonce+ciphertext)
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type vaultFile struct {
	Creds []Cred `json:"creds"`
}

// Vault is the in-memory credential store backed by an encrypted JSON file.
type Vault struct {
	mu    sync.RWMutex
	path  string
	key   []byte
	creds []Cred
}

// Open loads (or creates) the vault at path. Encryption key lives at
// path's-parent/vault.key (real random 32 bytes, 0600); generated on
// first Open, persisted thereafter (#141).
//
// Without their key the stored values are lost, so no key file is ever
// overwritten or deleted. A vault that cannot be opened is an error that says
// what to do, and no file is changed.
func Open(path string) (*Vault, error) {
	v := &Vault{path: path}
	// The values come first: they decide what may be done about the key.
	if err := v.load(); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("vault load: %w", err)
	}
	dir := filepath.Dir(path)
	keyPath := filepath.Join(dir, "vault.key")
	key, err := readKey(keyPath)
	v.key = key
	switch {
	case len(v.creds) > 0:
		if err == nil {
			err = v.checkKey(keyPath)
		}
	case errors.Is(err, errKeySize):
		if err = setAside(keyPath, err); err == nil {
			v.key, err = newKey(keyPath)
		}
	case errors.Is(err, fs.ErrNotExist):
		v.key, err = newKey(keyPath)
	}
	if err != nil {
		return nil, fmt.Errorf("vault key: %w. The vault stays closed. Put the right vault.key back, readable for Agenity, and restart.%s "+
			"Or, to start with an empty vault, move vault.json and vault.key out of %s together and restart; "+
			"to return to the old credentials, stop Agenity, move the two files that are there now away together, and put both old files back", err, earlierKeys(keyPath), dir)
	}
	return v, nil
}

// List returns all credentials (values are NOT returned, only metadata).
func (v *Vault) List() []CredMeta {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make([]CredMeta, len(v.creds))
	for i, c := range v.creds {
		pm := KnownProviders[c.Provider]
		envVar := c.EnvVar
		if envVar == "" {
			envVar = pm.DefaultEnv
		}
		out[i] = CredMeta{
			ID:            c.ID,
			Provider:      c.Provider,
			ProviderLabel: pm.Label,
			Label:         c.Label,
			EnvVar:        envVar,
			CreatedAt:     c.CreatedAt,
			UpdatedAt:     c.UpdatedAt,
		}
	}
	return out
}

// CredMeta is the safe (value-less) view of a credential.
type CredMeta struct {
	ID            string    `json:"id"`
	Provider      string    `json:"provider"`
	ProviderLabel string    `json:"provider_label"`
	Label         string    `json:"label"`
	EnvVar        string    `json:"env_var"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Set stores (add or update) a credential. id="" creates a new entry.
func (v *Vault) Set(id, provider, label, envVar, plaintext string) (string, error) {
	ciphertext, err := v.encrypt(plaintext)
	if err != nil {
		return "", fmt.Errorf("encrypt: %w", err)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	now := time.Now().UTC()
	// Update existing?
	if id != "" {
		for i, c := range v.creds {
			if c.ID == id {
				v.creds[i].Provider = provider
				v.creds[i].Label = label
				v.creds[i].EnvVar = envVar
				v.creds[i].Cipher = ciphertext
				v.creds[i].UpdatedAt = now
				return id, v.save()
			}
		}
	}
	// New entry
	newID := fmt.Sprintf("%s-%d", provider, now.UnixNano())
	v.creds = append(v.creds, Cred{
		ID:        newID,
		Provider:  provider,
		Label:     label,
		EnvVar:    envVar,
		Cipher:    ciphertext,
		CreatedAt: now,
		UpdatedAt: now,
	})
	return newID, v.save()
}

// UpdateValue re-encrypts the credential value for an existing id,
// preserving provider / label / envVar / created_at. Used by the
// runtime's refresh-on-spawn path so the rotated OAuth pair lands
// back in the vault without losing the operator's label. Returns
// nil even if the id doesn't exist (no-op).
func (v *Vault) UpdateValue(id, plaintext string) error {
	ciphertext, err := v.encrypt(plaintext)
	if err != nil {
		return fmt.Errorf("encrypt: %w", err)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for i, c := range v.creds {
		if c.ID == id {
			v.creds[i].Cipher = ciphertext
			v.creds[i].UpdatedAt = time.Now().UTC()
			return v.save()
		}
	}
	return nil
}

// Delete removes a credential by ID.
func (v *Vault) Delete(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	for i, c := range v.creds {
		if c.ID == id {
			v.creds = append(v.creds[:i], v.creds[i+1:]...)
			return v.save()
		}
	}
	return fmt.Errorf("credential %s not found", id)
}

// GetValue returns the decrypted plaintext of one credential by ID.
// Used by AgentSecretsDir to materialize Claude OAuth credentials at the
// /run/secrets bind-mount path. Returns "not found" if id is unknown.
func (v *Vault) GetValue(id string) (string, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	for _, c := range v.creds {
		if c.ID == id {
			return v.decrypt(c.Cipher)
		}
	}
	return "", fmt.Errorf("credential %s not found", id)
}

// ListByProvider returns all credential metadata for one provider, in
// stable creation order. Empty result if no creds of that provider.
func (v *Vault) ListByProvider(provider string) []CredMeta {
	v.mu.RLock()
	defer v.mu.RUnlock()
	var out []CredMeta
	for _, c := range v.creds {
		if c.Provider != provider {
			continue
		}
		pm := KnownProviders[c.Provider]
		envVar := c.EnvVar
		if envVar == "" {
			envVar = pm.DefaultEnv
		}
		out = append(out, CredMeta{
			ID:            c.ID,
			Provider:      c.Provider,
			ProviderLabel: pm.Label,
			Label:         c.Label,
			EnvVar:        envVar,
			CreatedAt:     c.CreatedAt,
			UpdatedAt:     c.UpdatedAt,
		})
	}
	return out
}

// EnvFor returns the env-var map for the given providers (nil = all).
// Returned values are decrypted plaintext — callers inject into process env.
//
// Note: providers with an empty DefaultEnv (e.g. claude-oauth, where the
// credential is delivered via a file mount rather than env) are filtered
// out automatically — they never produce an env-var entry.
func (v *Vault) EnvFor(providers []string) (map[string]string, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	set := map[string]bool{}
	for _, p := range providers {
		set[p] = true
	}
	out := map[string]string{}
	for _, c := range v.creds {
		if len(providers) > 0 && !set[c.Provider] {
			continue
		}
		plain, err := v.decrypt(c.Cipher)
		if err != nil {
			return nil, fmt.Errorf("decrypt %s: %w", c.ID, err)
		}
		env := c.EnvVar
		if env == "" {
			if pm, ok := KnownProviders[c.Provider]; ok {
				env = pm.DefaultEnv
			}
		}
		if env != "" {
			out[env] = plain
		}
	}
	return out, nil
}

// ─── persistence ─────────────────────────────────────────────────────────────

func (v *Vault) load() error {
	data, err := os.ReadFile(v.path)
	if err != nil {
		return err
	}
	var vf vaultFile
	if err := json.Unmarshal(data, &vf); err != nil {
		return fmt.Errorf("parse %s: %w", v.path, err)
	}
	v.creds = vf.Creds
	return nil
}

func (v *Vault) save() error {
	data, err := json.MarshalIndent(vaultFile{Creds: v.creds}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(v.path), 0o700); err != nil {
		return err
	}
	return replaceFile(v.path, data)
}

// replaceFile puts a new file with mode 0600 in the place of the one at path,
// or of the one behind it when path is a symbolic link. After a crash or on a
// full disk the old file is still whole, unless it can only be written in place.
func replaceFile(path string, data []byte) error {
	path, err := behindLinks(path)
	if err != nil {
		return err
	}
	tmp, err := writeBeside(path, data)
	if err == nil {
		defer func() { _ = os.Remove(tmp) }()
		err = rename(tmp, path)
	}
	for _, refusal := range onlyInPlace {
		if errors.Is(err, refusal) {
			return os.WriteFile(path, data, 0o600)
		}
	}
	return err
}

// onlyInPlace are the answers when a file cannot be replaced and may still be
// writable: it is a mount of its own, or its folder is not ours to change. A
// full disk is not among them: there the old file must stay.
var onlyInPlace = []error{syscall.EBUSY, syscall.EACCES, syscall.EPERM, syscall.EROFS}

// Tests let these two fail.
var createTemp, rename = os.CreateTemp, os.Rename

// createFile is replaceFile for a file that must not be there yet. One that is
// there stays, and the error is fs.ErrExist.
func createFile(path string, data []byte) error {
	path, err := behindLinks(path)
	if err != nil {
		return err
	}
	tmp, err := writeBeside(path, data)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp) }()
	err = os.Link(tmp, path)
	if err == nil || errors.Is(err, fs.ErrExist) {
		return err
	}
	// This file system has no hard links.
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return fs.ErrExist
	}
	return os.Rename(tmp, path)
}

// writeBeside writes data to a new file in the folder of path, with mode 0600,
// and returns its name.
func writeBeside(path string, data []byte) (string, error) {
	tmp, err := createTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return "", err
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

// behindLinks returns the file that path leads to. It need not be there yet;
// filepath.EvalSymlinks wants that.
func behindLinks(path string) (string, error) {
	for range 40 {
		dir, name := filepath.Split(path)
		dir, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return "", err
		}
		path = filepath.Join(dir, name)
		to, err := os.Readlink(path)
		if err != nil {
			return path, nil // no link
		}
		if !filepath.IsAbs(to) {
			to = dir + string(filepath.Separator) + to
		}
		path = to
	}
	return "", fmt.Errorf("%s: too many symbolic links", path)
}

// ─── crypto ──────────────────────────────────────────────────────────────────

// keySize is the length of the AES-256 key in vault.key (#141).
const keySize = 32

var errKeySize = errors.New("wrong size")

func readKey(path string) ([]byte, error) {
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(key) != keySize {
		return nil, fmt.Errorf("%s has %d bytes, want %d: %w", path, len(key), keySize, errKeySize)
	}
	return key, nil
}

// checkKey tries the key on every stored value. A key that opens none is the
// wrong one. Values that do not open beside others that do are named in the log.
func (v *Vault) checkKey(path string) error {
	var closed []string
	for _, c := range v.creds {
		if _, err := v.decrypt(c.Cipher); err != nil {
			closed = append(closed, c.ID)
		}
	}
	if len(closed) == len(v.creds) {
		return fmt.Errorf("%s opens none of the %d stored credentials", path, len(v.creds))
	}
	if len(closed) > 0 {
		fmt.Fprintf(os.Stderr, "warn: vault: %s does not open %d of the %d stored credentials: %q\n", path, len(closed), len(v.creds), closed)
	}
	return nil
}

// newKey makes the first key. When another start was faster, it is that one's.
func newKey(path string) ([]byte, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	key := make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("rand: %w", err)
	}
	err := createFile(path, key)
	if errors.Is(err, fs.ErrExist) {
		return readKey(path)
	}
	return key, err
}

// setAside gives a key file that is no key a new name in its folder and prints
// it. why says what is wrong with the file.
func setAside(path string, why error) error {
	path, err := behindLinks(path)
	if err != nil {
		return err
	}
	// An empty file of our own keeps the name free.
	aside, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".old-*")
	if err != nil {
		return err
	}
	_ = aside.Close()
	if err := os.Rename(path, aside.Name()); err != nil {
		_ = os.Remove(aside.Name())
		return err
	}
	fmt.Fprintf(os.Stderr, "warn: vault: %v. Nothing is stored, so a new key is made. The old file is kept as %s\n", why, aside.Name())
	return nil
}

// earlierKeys names the files that setAside kept: one of them may be the right
// key when the old values are back.
func earlierKeys(path string) string {
	path, err := behindLinks(path)
	if err != nil {
		return ""
	}
	files, _ := os.ReadDir(filepath.Dir(path))
	var kept []string
	for _, f := range files {
		if strings.HasPrefix(f.Name(), filepath.Base(path)+".old-") {
			kept = append(kept, filepath.Join(filepath.Dir(path), f.Name()))
		}
	}
	if len(kept) == 0 {
		return ""
	}
	return " It may be one that was set aside earlier: " + strings.Join(kept, ", ") + "."
}

func (v *Vault) encrypt(plaintext string) (string, error) {
	block, err := aes.NewCipher(v.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

func (v *Vault) decrypt(encoded string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(v.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	ns := gcm.NonceSize()
	if len(data) < ns {
		return "", fmt.Errorf("ciphertext too short")
	}
	plaintext, err := gcm.Open(nil, data[:ns], data[ns:], nil)
	if err != nil {
		return "", fmt.Errorf("decrypt: %w", err)
	}
	return string(plaintext), nil
}
