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
	"cmp"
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
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/register"
)

// ProviderMeta describes a known credential provider.
type ProviderMeta struct {
	Label       string // human-readable (e.g. "Claude OAuth")
	DefaultEnv  string // default env var name at injection
	Description string
}

// KnownProviders are the kinds of accounts that are no source of models. Those are in
// internal/register.
var KnownProviders = map[string]ProviderMeta{
	"newapi": {
		Label:       "NewAPI key",
		DefaultEnv:  "NEW_API_KEY",
		Description: "The key of a server with NewAPI",
	},
	"document-source": {
		Label:       "Documents that lie elsewhere",
		Description: "The key with which a sign-in at OneDrive or SharePoint is renewed. No agent gets it, see internal/sources",
	},
	"voice-service": {
		Label:       "Your own voice service",
		Description: "The key of the service that listens and speaks for you, see Voice behind your picture",
	},
	SignInKey: {
		Label:       "Sign-in of a person",
		Description: "With what Agenity asks the connected sign-in service. No agent gets it and no page shows it (docs/adr/0084)",
	},
	ThereKey: {
		Label:       "Sign-in at a service",
		Description: "The keys that came of a sign-in there. No agent gets them and no page shows them (docs/adr/0090)",
	},
	StepKey: {
		Label:       "Key of a step",
		Description: "Only the program of a step gets it, and never an agent (docs/adr/0059)",
	},
	"custom": {
		Label:       "Custom env var",
		DefaultEnv:  "",
		Description: "Arbitrary key=value injected verbatim",
	},
}

// GitToken is an account of a Git service.
type GitToken struct {
	ID string
	ProviderMeta
}

// GitTokens are the accounts that the Git services take, as their connectors say it.
func GitTokens() (all []GitToken) {
	for _, c := range connectors.Here.All() {
		for _, g := range c.Gives {
			its, known := forge.Of(forge.Kind(g.Form))
			if g.Kind != connectors.Code || !known || len(its.Tokens) == 0 {
				continue
			}
			for _, a := range c.Asks {
				if a.With != connectors.FormProgram { // a program signs in itself
					all = append(all, GitToken{a.ID, ProviderMeta{Label: a.Name, DefaultEnv: its.Tokens[0], Description: c.About}})
				}
			}
		}
	}
	return all
}

// metaOf describes a kind of account.
func metaOf(kind string) ProviderMeta {
	if m, ok := KnownProviders[kind]; ok {
		return m
	}
	for _, t := range GitTokens() {
		if t.ID == kind {
			return t.ProviderMeta
		}
	}
	for _, p := range register.Current().Providers {
		if p.Account == kind {
			return ProviderMeta{Label: p.Name, DefaultEnv: p.Env, Description: p.About}
		}
	}
	for _, p := range register.Current().Places {
		if p.Account == kind {
			return ProviderMeta{Label: p.Name, Description: p.About}
		}
	}
	for _, c := range connectors.Here.All() { // an agent, a voice or a folder of documents stands in no list of its own
		for _, a := range c.Asks {
			if a.ID == kind {
				return ProviderMeta{Label: a.Name, Description: c.About}
			}
		}
	}
	return ProviderMeta{}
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
	// Hosts are the addresses for which its person gave it, see internal/connectors/account.go. Without any it is one from before
	// they were written down, and that is another thing than one that was given for none.
	Hosts []string `json:"hosts"`
}

// rests are the addresses for which its person has still to say yes. While there is one, nothing gets this account.
func (c Cred) rests() []string { return connectors.Here.GoesBeyond(c.Provider, c.Hosts) }

// goes says whether it may go there now.
func (c Cred) goes(to connectors.To) bool { return connectors.Here.Goes(c.Provider, c.Hosts, to) }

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
		pm := metaOf(c.Provider)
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
			Rests:         c.rests(),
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
	// Rests: its connector sends it to these addresses now, and its person gave it for others. Nothing gets it before they say yes.
	Rests []string `json:"rests,omitempty"`
}

// Set stores (add or update) a credential. id="" creates a new entry.
func (v *Vault) Set(id, provider, label, envVar, plaintext string) (string, error) {
	return v.SetFor(id, provider, label, envVar, plaintext, connectors.Here.GoesTo(provider), func(string) error { return nil })
}

// SetFor is the same where a new one belongs to somebody: note writes down whose the one with this ID is, before it is
// there. When note cannot, nothing is stored. What cannot be stored is not there either. hosts are the addresses for which
// its person gives it, see connectors.GoesTo.
func (v *Vault) SetFor(id, provider, label, envVar, plaintext string, hosts []string, note func(id string) error) (string, error) {
	ciphertext, err := v.encrypt(plaintext)
	if err != nil {
		return "", fmt.Errorf("encrypt: %w", err)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	now := time.Now().UTC()
	hosts = append([]string{}, hosts...) // nil is for those that were there before this was written down
	// Update existing?
	if id != "" {
		for i, c := range v.creds {
			if c.ID == id {
				v.creds[i].Provider = provider
				v.creds[i].Label = label
				v.creds[i].EnvVar = envVar
				v.creds[i].Cipher = ciphertext
				v.creds[i].UpdatedAt = now
				v.creds[i].Hosts = hosts
				return id, v.save()
			}
		}
	}
	// New entry
	newID := fmt.Sprintf("%s-%d", provider, now.UnixNano())
	if err := note(newID); err != nil {
		return "", err
	}
	v.creds = append(v.creds, Cred{
		ID:        newID,
		Provider:  provider,
		Label:     label,
		EnvVar:    envVar,
		Cipher:    ciphertext,
		CreatedAt: now,
		UpdatedAt: now,
		Hosts:     hosts,
	})
	if err := v.save(); err != nil {
		v.creds = v.creds[:len(v.creds)-1]
		return "", err
	}
	return newID, nil
}

// ErrGone says that what was to be replaced is not there any more.
var ErrGone = errors.New("the credential is not there any more")

// Replace gives one that is there another value. It never makes a new one: whoever has destroyed a key meanwhile has destroyed it.
func (v *Vault) Replace(id, plaintext string) error {
	ciphertext, err := v.encrypt(plaintext)
	if err != nil {
		return fmt.Errorf("encrypt: %w", err)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	i := slices.IndexFunc(v.creds, func(c Cred) bool { return c.ID == id })
	if i < 0 {
		return ErrGone
	}
	v.creds[i].Cipher, v.creds[i].UpdatedAt = ciphertext, time.Now().UTC()
	return v.save()
}

// GiveFor writes down that the person of an account gives it for these addresses too, beside those for which it was given
// before.
func (v *Vault) GiveFor(id string, hosts []string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	i := slices.IndexFunc(v.creds, func(c Cred) bool { return c.ID == id })
	if i < 0 {
		return ErrGone
	}
	was := v.creds[i].Hosts
	hosts = append(slices.Clone(was), hosts...)
	slices.Sort(hosts)
	v.creds[i].Hosts = slices.Compact(hosts)
	err := v.save()
	if err != nil {
		v.creds[i].Hosts = was
	}
	return err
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

// ErrRests says that an account was not given for where it is to go.
var ErrRests = errors.New("the person of this account has not given it for this address")

// GetValue returns the decrypted plaintext of one credential by ID, for where it is about to go. Whoever asks goes there with
// it and nowhere else. Returns "not found" if id is unknown, and ErrRests for one that its person did not give for that.
func (v *Vault) GetValue(id string, to connectors.To) (string, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	for _, c := range v.creds {
		if c.ID == id {
			if !c.goes(to) {
				return "", ErrRests
			}
			return v.decrypt(c.Cipher)
		}
	}
	return "", fmt.Errorf("credential %s not found", id)
}

// Has says whether one with this ID is there and can be read.
func (v *Vault) Has(id string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return slices.ContainsFunc(v.creds, func(c Cred) bool {
		if c.ID != id {
			return false
		}
		_, err := v.decrypt(c.Cipher)
		return err == nil
	})
}

// IsOneOf says whether this is the value of an account of that kind, also of one that rests.
func (v *Vault) IsOneOf(provider, value string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return slices.ContainsFunc(v.creds, func(c Cred) bool {
		if c.Provider != provider {
			return false
		}
		is, err := v.decrypt(c.Cipher)
		return err == nil && strings.TrimSpace(is) == value
	})
}

// StepKey is the kind of the keys that only the program of a step gets.
const StepKey = "step-key"

// SignInKey is the kind of what the sign-in service is asked with: the secret of the client there, and the refresh tokens. Only
// internal/signin has to do with it.
const SignInKey = "sign-in-service"

// ThereKey is the kind of what came of the sign-in of a person at a service that they connect. Only internal/signedin has to do with it.
const ThereKey = "sign-in-there"

// OfSignIn says whether nobody but Agenity itself has to do with the accounts of this kind.
func OfSignIn(kind string) bool { return kind == SignInKey || kind == ThereKey }

// IsSignInKey says whether this is one of them.
func (v *Vault) IsSignInKey(id string) bool {
	return slices.ContainsFunc(append(v.ListByProvider(SignInKey), v.ListByProvider(ThereKey)...), func(c CredMeta) bool { return c.ID == id })
}

// IsStepKey says whether this is one of them.
func (v *Vault) IsStepKey(id string) bool {
	return slices.ContainsFunc(v.ListByProvider(StepKey), func(c CredMeta) bool { return c.ID == id })
}

// Holds says whether the vault at path has something of a kind, also while it is not open. Where nobody can tell, it has.
func Holds(path, provider string) bool {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	var f vaultFile
	return err != nil || json.Unmarshal(b, &f) != nil || slices.ContainsFunc(f.Creds, func(c Cred) bool { return c.Provider == provider })
}

// ForUse are those of one provider that something can work with now: none that rests.
func (v *Vault) ForUse(provider string) []CredMeta {
	return slices.DeleteFunc(v.ListByProvider(provider), func(c CredMeta) bool { return len(c.Rests) > 0 })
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
		pm := metaOf(c.Provider)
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
			Rests:         c.rests(),
		})
	}
	return out
}

// EnvFor returns the env-var map for the given providers (nil = all).
// Returned values are decrypted plaintext — callers inject into process env.
//
// Note: providers with an empty DefaultEnv are filtered out
// automatically — they never produce an env-var entry.
func (v *Vault) EnvFor(providers []string) (map[string]string, error) {
	return v.env(func(kind, _ string) bool { return len(providers) == 0 || slices.Contains(providers, kind) })
}

// EnvWithout is EnvFor(nil) without those that are left out, by their kind and the name of
// their variable. Those are not decrypted.
func (v *Vault) EnvWithout(out func(kind, variable string) bool) (map[string]string, error) {
	return v.env(func(kind, variable string) bool { return !out(kind, variable) })
}

func (v *Vault) env(wanted func(kind, variable string) bool) (map[string]string, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := map[string]string{}
	for _, c := range v.creds {
		if !wanted(c.Provider, cmp.Or(c.EnvVar, metaOf(c.Provider).DefaultEnv)) || !c.goes(connectors.InHand()) {
			continue
		}
		plain, err := v.decrypt(c.Cipher)
		if err != nil {
			return nil, fmt.Errorf("decrypt %s: %w", c.ID, err)
		}
		env := c.EnvVar
		if env == "" {
			env = metaOf(c.Provider).DefaultEnv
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
