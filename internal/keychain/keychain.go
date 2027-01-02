// Package keychain stores chepherd's provider credentials in the OS
// keychain (macOS Keychain, Windows Credential Manager, Linux Secret
// Service). Falls back to a 0600-mode JSON file at
// ~/.config/chepherd/credentials.json when no OS keychain is available
// (headless Linux without libsecret/DBus, etc.).
//
// The keychain entry name pattern is: "chepherd.<provider>.<instance>".
// Example: "chepherd.claude.refresh_token", "chepherd.cloud.<name>.token".
//
// On Linux this package uses the `secret-tool` CLI (libsecret) when
// available. On macOS, `security` CLI. On Windows, the future Win32
// Credential Manager binding (stubbed for v0.5; falls back to file).
// The CLI-shelling approach keeps chepherd's binary deps minimal — no
// CGo, no platform-specific Go imports.
package keychain

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const serviceName = "chepherd"

// ErrNotFound indicates the entry doesn't exist.
var ErrNotFound = errors.New("keychain: not found")

// Backend is the implementation interface. Multiple backends per OS;
// we pick the first that's available at runtime.
type Backend interface {
	Name() string
	Available() bool
	Set(key, value string) error
	Get(key string) (string, error)
	Delete(key string) error
}

// Computer is the keychain of this computer: that of its system, and a file where there is none.
func Computer() Backend {
	for _, b := range platformBackends() {
		if b.Available() {
			return b
		}
	}
	return newFileBackend()
}

func platformBackends() []Backend {
	switch runtime.GOOS {
	case "darwin":
		return []Backend{newMacOSBackend(), newFileBackend()}
	case "linux":
		return []Backend{newSecretToolBackend(), newFileBackend()}
	default:
		return []Backend{newFileBackend()}
	}
}

// ----- macOS `security` backend -----

type macosBackend struct{}

func newMacOSBackend() Backend       { return &macosBackend{} }
func (b *macosBackend) Name() string { return "macos-security" }
func (b *macosBackend) Available() bool {
	_, err := exec.LookPath("security")
	return err == nil
}

// mostOfALine is what "security -i" reads of one command. What is longer it would cut off.
const mostOfALine = 4000

// Set gives the value to "security" over its standard input: every program of this computer can read
// the line of a command that runs.
func (b *macosBackend) Set(key, value string) error {
	quoted := func(s string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"` }
	line := "add-generic-password -U -a " + serviceName + " -s " + quoted(key) + " -w " + quoted(value) + "\n"
	if strings.ContainsAny(key+value, "\n\r\x00") || len(line) > mostOfALine {
		return errors.New("security add: the keyring takes one line of at most 4,000 letters")
	}
	cmd := exec.Command("security", "-i")
	cmd.Stdin = strings.NewReader(line)
	out, err := cmd.CombinedOutput()
	// A command that it reads there can fail without an exit code.
	if back, wrong := b.Get(key); wrong != nil || back != value {
		said := strings.ReplaceAll(strings.TrimSpace(string(out)), value, "...")
		return fmt.Errorf("security add: the keyring did not keep it: %s", strings.TrimSpace(fmt.Sprint(said, " ", errors.Join(err, wrong))))
	}
	return nil
}
func (b *macosBackend) Get(key string) (string, error) {
	out, err := exec.Command("security", "find-generic-password", "-a", serviceName, "-s", key, "-w").Output()
	if err != nil {
		if exit := new(exec.ExitError); errors.As(err, &exit) && strings.Contains(string(exit.Stderr), "could not be found") {
			return "", ErrNotFound
		}
		return "", err
	}
	return strings.TrimRight(string(out), "\n"), nil
}
func (b *macosBackend) Delete(key string) error {
	cmd := exec.Command("security", "delete-generic-password", "-a", serviceName, "-s", key)
	if _, err := cmd.CombinedOutput(); err != nil {
		// If not found, return ErrNotFound for parity with other backends.
		return ErrNotFound
	}
	return nil
}

// ----- Linux `secret-tool` (libsecret) backend -----

type secretToolBackend struct{}

func newSecretToolBackend() Backend       { return &secretToolBackend{} }
func (b *secretToolBackend) Name() string { return "linux-secret-tool" }
func (b *secretToolBackend) Available() bool {
	_, err := exec.LookPath("secret-tool")
	if err != nil {
		return false
	}
	// Verify DBus session is reachable (secret-tool fails silently without).
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return false
	}
	return true
}
func (b *secretToolBackend) Set(key, value string) error {
	cmd := exec.Command("secret-tool", "store", "--label="+key, "service", serviceName, "key", key)
	cmd.Stdin = strings.NewReader(value)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("secret-tool store: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
func (b *secretToolBackend) Get(key string) (string, error) {
	out, err := exec.Command("secret-tool", "lookup", "service", serviceName, "key", key).Output()
	if err != nil {
		return "", ErrNotFound
	}
	v := strings.TrimRight(string(out), "\n")
	if v == "" {
		return "", ErrNotFound
	}
	return v, nil
}
func (b *secretToolBackend) Delete(key string) error {
	if _, err := exec.Command("secret-tool", "clear", "service", serviceName, "key", key).Output(); err != nil {
		return ErrNotFound
	}
	return nil
}

// ----- File fallback (0600-mode JSON) -----

type fileBackend struct{ path string }

// fileTurn is for one at a time: each change writes the whole file.
var fileTurn sync.Mutex

func newFileBackend() Backend {
	home, _ := os.UserHomeDir()
	return &fileBackend{path: filepath.Join(home, ".config", "chepherd", "credentials.json")}
}
func (b *fileBackend) Name() string    { return "file-0600" }
func (b *fileBackend) Available() bool { return true } // always works as last resort
func (b *fileBackend) load() (map[string]string, error) {
	data, err := os.ReadFile(b.path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}
func (b *fileBackend) save(m map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(b.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := b.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, b.path)
}
func (b *fileBackend) Set(key, value string) error {
	fileTurn.Lock()
	defer fileTurn.Unlock()
	m, err := b.load()
	if err != nil {
		return err
	}
	m[key] = value
	return b.save(m)
}
func (b *fileBackend) Get(key string) (string, error) {
	fileTurn.Lock()
	defer fileTurn.Unlock()
	m, err := b.load()
	if err != nil {
		return "", err
	}
	v, ok := m[key]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}
func (b *fileBackend) Delete(key string) error {
	fileTurn.Lock()
	defer fileTurn.Unlock()
	m, err := b.load()
	if err != nil {
		return err
	}
	if _, ok := m[key]; !ok {
		return ErrNotFound
	}
	delete(m, key)
	return b.save(m)
}
