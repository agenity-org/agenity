package board

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/foryou"
)

// A file that the person has kept for the project goes into its repository (docs/adr/0031), with the
// connected account and in one commit. It never goes over another file.

// Keep puts a file into the repository and says where it lies: when another one has this path, under the
// next free name, and when the same one lies there already, there.
func (b *Board) Keep(ctx context.Context, path string, content []byte, message string) (at, page string, err error) {
	mine := gitID(content)
	at = path
	for n := 2; n < 100; {
		id, page, err := b.git.Lies(ctx, at)
		switch {
		case err != nil:
			return "", "", b.explainKeep(err)
		case id == mine:
			return at, link(page), nil
		case id != "":
			at = foryou.Numbered(path, n)
			n++
			continue
		}
		page, err = b.git.Write(ctx, forge.File{Path: at}, content, message)
		if err != nil {
			// Somebody else may have written one in this moment.
			if id, _, look := b.git.Lies(ctx, at); look == nil && id != "" {
				continue
			}
			return "", "", b.explainKeep(err)
		}
		return at, link(page), nil
	}
	return "", "", Refusal{Status: http.StatusConflict, Words: "There are too many files with the name " + path + " already."}
}

// Remove takes a file out of the repository, in one commit. One that is not there is no mistake. What it said can
// still be read in the history.
func (b *Board) Remove(ctx context.Context, path, message string) error {
	id, _, err := b.git.Lies(ctx, path)
	if err == nil && id != "" && id != forge.Folder {
		err = b.git.Remove(ctx, forge.File{Path: path, ID: id}, message)
	}
	if err != nil {
		return b.explainKeep(err)
	}
	return nil
}

// Set lets a file of Agenity itself say this, over what it said before. When it says that already, there is no commit.
func (b *Board) Set(ctx context.Context, path string, content []byte, message string) error {
	id, _, err := b.git.Lies(ctx, path)
	switch {
	case err != nil:
	case id == gitID(content):
		return nil
	case id == forge.Folder:
		return Refusal{Status: http.StatusConflict, Words: "In the repository is a folder with the name " + path + "."}
	default: // over the one that is there, if there is one
		_, err = b.git.Write(ctx, forge.File{Path: path, ID: id}, content, message)
	}
	if err != nil {
		return b.explainKeep(err)
	}
	return nil
}

// Sets is Set for the repository of a project, for internal/rules.
func Sets(stateDir string) func(ctx context.Context, project, path string, content []byte, message string) error {
	return func(ctx context.Context, project, path string, content []byte, message string) error {
		b, err := Open(stateDir, project)
		if err != nil {
			return err
		}
		return b.Set(ctx, path, content, message)
	}
}

// Puts and Removes are Keep and Remove for the repository of a project, for internal/lessons.
func Puts(stateDir string) func(ctx context.Context, project, path string, content []byte, message string) (at string, err error) {
	return func(ctx context.Context, project, path string, content []byte, message string) (string, error) {
		b, err := Open(stateDir, project)
		if err != nil {
			return "", err
		}
		at, _, err := b.Keep(ctx, path, content, message)
		return at, err
	}
}

func Removes(stateDir string) func(ctx context.Context, project, path, message string) error {
	return func(ctx context.Context, project, path, message string) error {
		b, err := Open(stateDir, project)
		if err != nil {
			return err
		}
		return b.Remove(ctx, path, message)
	}
}

// gitID is what Git calls a file with this content.
func gitID(content []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(content))
	h.Write(content)
	return hex.EncodeToString(h.Sum(nil))
}

// needsPull is the refusal of a main branch that takes nothing without a pull request.
type needsPull struct{ Refusal }

func (e needsPull) Unwrap() error { return e.Refusal }

// NeedsPull says whether an error is that refusal.
func NeedsPull(err error) bool { return errors.As(err, new(needsPull)) }

// explainKeep says for a person why a file could not be put there.
func (b *Board) explainKeep(err error) error {
	var said *forge.HTTPError
	if errors.As(err, &said) && said.Status < 500 && len(b.at.keys) > 0 {
		words := strings.ToLower(said.Said)
		for _, one := range []string{"protected", "rule violation", "not allowed to push", "push to this branch", "pull request"} {
			if strings.Contains(words, one) {
				fmt.Fprintf(os.Stderr, "board: %s: %v\n", b.at.api, err)
				return needsPull{Refusal{Status: http.StatusUnprocessableEntity, Words: "The main branch of this repository takes nothing without a pull request. Ask the lead to bring it in, or keep it for yourself."}}
			}
		}
	}
	return b.explainPull(err, "write files there")
}
