// Package connectorstest lets an installation bring made-up connectors, for tests. No test needs one that exists.
package connectorstest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
)

// Brings lets the installation bring these connectors, each by the text of its file, until the test is over. Without one it
// brings none. Nothing that a person has added is there.
func Brings(t *testing.T, files ...string) {
	t.Helper()
	dir, kept, after := t.TempDir(), t.TempDir(), t.TempDir()
	for i, text := range files {
		folder := filepath.Join(dir, fmt.Sprint("connector-", i))
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, connectors.FileName), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CHEPHERD_CONNECTORS_DIR", dir)
	again := func(dir string) {
		if err := connectors.Here.Open(dir); err != nil {
			t.Error(err)
		}
	}
	again(kept)
	t.Cleanup(func() { again(after) })
	if wrong := connectors.Here.Problems(); len(files) > 0 && len(wrong) > 0 {
		t.Fatal(wrong)
	}
}

// ComesWith lets Agenity come with these connectors only, each by the text of its file, until the test is over.
func ComesWith(t *testing.T, files ...string) {
	t.Helper()
	folders := fstest.MapFS{}
	for _, text := range files {
		id := regexp.MustCompile(`(?m)^id: (\S+)`).FindStringSubmatch(text)
		folders[id[1]+"/"+connectors.FileName] = &fstest.MapFile{Data: []byte(text)}
	}
	if err := connectors.Here.ComesWith(folders); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connectors.Here.ComesWith(nil) })
}

// NearVoice is a made-up connector with a program for both halves of a voice that Agenity starts on its own computer.
const NearVoice = `version: agenity.org/v1
kind: connector
id: reed
name: Reed
about: A made-up program that listens and speaks.
gives:
  - kind: voice
    id: small
    name: Private voice
    about: Nobody else hears you.
    listens: {model: ear, languages: [de, en]}
    speaks: {model: mouth, voices: [anna], languages: [en]}
    sound: wav
    beside:
      chart: voice.small.enabled
      image: reed.example/reed@sha256:997afcc08f53e946733e60c3677171103c47cd0d588b68375f30eca3978a5647
      args: [--set, /voice/reed.ini, --threads, "{cores}", --host, "{host}", --port, "{port}"]
      key_env: REED_KEY
      path: /v1
      keeps: /models
      fetches_mib: 708
      memory_mib: 2048
      cores: 4
      settings: {at: /voice/reed.ini, text: "[ear]"}
`

// PageVoice is a made-up connector with a model for a program in the page.
const PageVoice = `version: agenity.org/v1
kind: connector
id: pond
name: Pond
about: A made-up program that listens in the page.
gives:
  - kind: voice
    id: device
    name: This device
    about: Private.
    listens: {languages: [en]}
    page: {from: "http://127.0.0.1:1/", files: [{name: en.gz, sha256: 997afcc08f53e946733e60c3677171103c47cd0d588b68375f30eca3978a5647, bytes: 7, languages: [en]}]}
`

// Adds adds a connector as a person does, with what they have typed, until the test is over. Its adapter runs on this computer and
// not in a container.
func Adds(t testing.TB, files connectors.Files, typed map[string]string) connectors.Item {
	t.Helper()
	after := t.TempDir()
	if err := connectors.Here.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	connectors.Here.Boxes(Unboxed{t.TempDir()})
	t.Cleanup(func() {
		connectors.Here.Boxes(nil)
		if err := connectors.Here.Open(after); err != nil {
			t.Error(err)
		}
	})
	it, err := connectors.Here.Read(files, typed, nil)
	if err == nil {
		err = connectors.Here.Yes(it, "its folder", "")
	}
	if err != nil {
		t.Fatal(err)
	}
	if wrong := connectors.Here.Problems(); len(wrong) > 0 {
		t.Fatal(wrong)
	}
	return it
}

// Unboxed starts adapters on this computer, from a folder.
type Unboxed struct{ Folder string }

// Run is one call.
func (u Unboxed) Run(ctx context.Context, c connectors.Call) (connectors.Done, error) {
	dir, err := os.MkdirTemp(u.Folder, "")
	if err != nil {
		return connectors.Done{}, err
	}
	defer os.RemoveAll(dir)
	if err := c.Files.Write(filepath.Join(dir, "connector"), c.Program); err != nil {
		return connectors.Done{}, err
	}
	for {
		d, err := connectors.Start(ctx, filepath.Join(dir, "connector", filepath.FromSlash(c.Program)), []string{"PATH=" + os.Getenv("PATH")}, c)
		if !errors.Is(err, syscall.ETXTBSY) { // a program that another test starts at this moment still has the file that was just written
			return d, err
		}
		time.Sleep(time.Millisecond)
	}
}
