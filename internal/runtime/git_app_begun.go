package runtime

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// GitAppBegun is an App that a person has begun to make at the service and has not come back with, or a moment ago. It is
// on the disk: when Agenity starts again while they are there, the service has the App already, and only what stands here
// lets Agenity take its key. One browser can have several, one for each window.
//
// Nothing in the file lets anybody in: of what the browser shows it has the sums, and the code is encrypted.
type GitAppBegun struct {
	Browser    string          `json:"browser"`        // the sum of what stands in its cookie
	State      string          `json:"state"`          // the sum of the word that the service sends back
	Kind       GitProviderKind `json:"kind,omitempty"` // as gitApp.Kind
	Server     string          `json:"server"`
	From       string          `json:"from,omitempty"`   // where on the page
	Person     string          `json:"person,omitempty"` // who began
	Ends       time.Time       `json:"ends"`
	CodeCipher string          `json:"code_cipher,omitempty"`
	Code       string          `json:"-"`            // that the service sent, as long as it can still be used
	ID         string          `json:"id,omitempty"` // of the App, when there is one
}

var gitAppsBegunMu sync.Mutex

func gitAppsBegunPath(stateDir string) string {
	return filepath.Join(stateDir, "git-apps-begun.json")
}

func wordSum(word string) string {
	sum := sha256.Sum256([]byte(word))
	return hex.EncodeToString(sum[:])
}

func readGitAppsBegun(stateDir string) (all []*GitAppBegun, err error) {
	b, err := os.ReadFile(gitAppsBegunPath(stateDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(b *GitAppBegun) bool { return b == nil || time.Now().After(b.Ends) }), nil
}

func changeGitAppsBegun(stateDir string, change func(all []*GitAppBegun) []*GitAppBegun) error {
	gitAppsBegunMu.Lock()
	defer gitAppsBegunMu.Unlock()
	all, err := readGitAppsBegun(stateDir)
	if err != nil {
		return err
	}
	if all = change(all); len(all) == 0 {
		if err := os.Remove(gitAppsBegunPath(stateDir)); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return writeWhole(gitAppsBegunPath(stateDir), all)
}

// BeginGitApp keeps one that begins, with the words that the browser and the service show later.
func BeginGitApp(stateDir, browser, state string, one GitAppBegun) error {
	one.Browser, one.State = wordSum(browser), wordSum(state)
	return changeGitAppsBegun(stateDir, func(all []*GitAppBegun) []*GitAppBegun { return append(all, &one) })
}

// GitAppsBegun are those of one browser, the newest last.
func GitAppsBegun(stateDir, browser string) (its []GitAppBegun, err error) {
	gitAppsBegunMu.Lock()
	defer gitAppsBegunMu.Unlock()
	all, err := readGitAppsBegun(stateDir)
	if err != nil {
		return nil, err
	}
	for _, one := range all {
		if one.Browser != wordSum(browser) {
			continue
		}
		if one.CodeCipher != "" {
			seal, err := deriveProviderKeyStable(stateDir)
			if err != nil {
				return nil, err
			}
			if one.Code, err = aesDecrypt(seal, one.CodeCipher); err != nil { // then the person begins again
				fmt.Fprintf(os.Stderr, "runtime: the code for an App cannot be read: %v\n", err)
			}
		}
		its = append(its, *one)
	}
	return its, nil
}

// Knows says whether this is the one that the service means with state.
func (b GitAppBegun) Knows(state string) bool { return state != "" && b.State == wordSum(state) }

// Keep writes down how far this one is: its code and its App.
func (b GitAppBegun) Keep(stateDir string) error {
	b.CodeCipher = ""
	if b.Code != "" {
		seal, err := deriveProviderKeyStable(stateDir)
		if err != nil {
			return err
		}
		if b.CodeCipher, err = aesEncrypt(seal, b.Code); err != nil {
			return err
		}
	}
	return changeGitAppsBegun(stateDir, func(all []*GitAppBegun) []*GitAppBegun {
		for _, one := range all { // whoever was taken out meanwhile has none any more
			if one.State == b.State {
				*one = b
			}
		}
		return all
	})
}

// ForgetGitAppsBegun drops what a person has begun, who was taken out.
func ForgetGitAppsBegun(stateDir string, theirs func(person string) bool) error {
	return changeGitAppsBegun(stateDir, func(all []*GitAppBegun) []*GitAppBegun {
		return slices.DeleteFunc(all, func(b *GitAppBegun) bool { return theirs(b.Person) })
	})
}
