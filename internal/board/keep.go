package board

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/foryou"
)

// A file that the person has kept for the project goes into its repository (docs/adr/0031), with the
// connected account and in one commit. It never goes over another file.

// files is what each kind of Git server does in its own way.
type files interface {
	// lies is the Git ID of the file with this path on the main branch, and its address. The ID is "" when
	// there is none, and "folder" when that is a folder.
	lies(ctx context.Context, path string) (id, link string, err error)
	write(ctx context.Context, path string, content []byte, message string) (link string, err error)
	// over writes over the file that has this Git ID.
	over(ctx context.Context, path, id string, content []byte, message string) error
	// remove takes away the file that has this Git ID.
	remove(ctx context.Context, path, id, message string) error
}

var _, _, _ files = github{}, gitlab{}, gitea{}

const isFolder = "folder"

// Keep puts a file into the repository and says where it lies: when another one has this path, under the
// next free name, and when the same one lies there already, there.
func (b *Board) Keep(ctx context.Context, path string, content []byte, message string) (at, link string, err error) {
	mine := gitID(content)
	at = path
	for n := 2; n < 100; {
		id, link, err := b.issues.(files).lies(ctx, at)
		switch {
		case err != nil:
			return "", "", b.explainKeep(err)
		case id == mine:
			return at, link, nil
		case id != "":
			at = foryou.Numbered(path, n)
			n++
			continue
		}
		link, err = b.issues.(files).write(ctx, at, content, message)
		if err != nil {
			// Somebody else may have written one in this moment.
			if id, _, look := b.issues.(files).lies(ctx, at); look == nil && id != "" {
				continue
			}
			return "", "", b.explainKeep(err)
		}
		return at, link, nil
	}
	return "", "", Refusal{http.StatusConflict, "There are too many files with the name " + path + " already."}
}

// Remove takes a file out of the repository, in one commit. One that is not there is no mistake. What it said can
// still be read in the history.
func (b *Board) Remove(ctx context.Context, path, message string) error {
	id, _, err := b.issues.(files).lies(ctx, path)
	if err == nil && id != "" && id != isFolder {
		err = b.issues.(files).remove(ctx, path, id, message)
	}
	if err != nil {
		return b.explainKeep(err)
	}
	return nil
}

// Set lets a file of Agenity itself say this, over what it said before. When it says that already, there is no commit.
func (b *Board) Set(ctx context.Context, path string, content []byte, message string) error {
	id, _, err := b.issues.(files).lies(ctx, path)
	switch {
	case err != nil:
	case id == gitID(content):
		return nil
	case id == isFolder:
		return Refusal{http.StatusConflict, "In the repository is a folder with the name " + path + "."}
	case id == "":
		_, err = b.issues.(files).write(ctx, path, content, message)
	default:
		err = b.issues.(files).over(ctx, path, id, content, message)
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
	var said *discovery.HTTPError
	if errors.As(err, &said) && said.Status < 500 && len(b.at.keys) > 0 {
		words := strings.ToLower(said.Said)
		for _, one := range []string{"protected", "rule violation", "not allowed to push", "push to this branch", "pull request"} {
			if strings.Contains(words, one) {
				fmt.Fprintf(os.Stderr, "board: %s: %v\n", b.at.api, err)
				return needsPull{Refusal{http.StatusUnprocessableEntity, "The main branch of this repository takes nothing without a pull request. Ask the lead to bring it in, or keep it for yourself."}}
			}
		}
	}
	return b.explainPull(err, "write files there")
}

// ─── GitHub and Gitea ────────────────────────────────────────────

// inPath is a path as a part of an address.
func inPath(path string) string {
	parts := strings.Split(path, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

// https://docs.github.com/en/rest/repos/contents, https://gitea.com/swagger.v1.json
func (s *server) hubLies(ctx context.Context, path string) (id, to string, err error) {
	var said json.RawMessage
	if err := s.ask(ctx, http.MethodGet, "/contents/"+inPath(path), nil, &said); err != nil {
		return "", "", unlessGone(err)
	}
	if bytes.HasPrefix(bytes.TrimSpace(said), []byte("[")) {
		return isFolder, "", nil
	}
	var is struct {
		SHA  string `json:"sha"`
		HTML string `json:"html_url"`
	}
	err = json.Unmarshal(said, &is)
	return cmp.Or(is.SHA, isFolder), link(is.HTML), err
}

func (s *server) hubWrite(ctx context.Context, method, path string, content []byte, message string) (string, error) {
	var made struct {
		Content struct {
			HTML string `json:"html_url"`
		} `json:"content"`
	}
	err := s.ask(ctx, method, "/contents/"+inPath(path), map[string]any{"message": message, "content": base64.StdEncoding.EncodeToString(content)}, &made)
	return link(made.Content.HTML), err
}

func (s *server) hubOver(ctx context.Context, path, id string, content []byte, message string) error {
	return s.ask(ctx, http.MethodPut, "/contents/"+inPath(path), map[string]any{"message": message, "sha": id, "content": base64.StdEncoding.EncodeToString(content)}, nil)
}

func (g github) over(ctx context.Context, path, id string, content []byte, message string) error {
	return g.hubOver(ctx, path, id, content, message)
}

func (g gitea) over(ctx context.Context, path, id string, content []byte, message string) error {
	return g.hubOver(ctx, path, id, content, message)
}

func (s *server) hubRemove(ctx context.Context, path, id, message string) error {
	return s.ask(ctx, http.MethodDelete, "/contents/"+inPath(path), map[string]any{"message": message, "sha": id}, nil)
}

func (g github) remove(ctx context.Context, path, id, message string) error {
	return g.hubRemove(ctx, path, id, message)
}

func (g gitea) remove(ctx context.Context, path, id, message string) error {
	return g.hubRemove(ctx, path, id, message)
}

func (g github) lies(ctx context.Context, path string) (string, string, error) {
	return g.hubLies(ctx, path)
}

func (g github) write(ctx context.Context, path string, content []byte, message string) (string, error) {
	return g.hubWrite(ctx, http.MethodPut, path, content, message)
}

func (g gitea) write(ctx context.Context, path string, content []byte, message string) (string, error) {
	return g.hubWrite(ctx, http.MethodPost, path, content, message)
}

// ─── GitLab ──────────────────────────────────────────────────────

func (g gitlab) mainOf(ctx context.Context) (branch, web string, err error) {
	var its struct {
		Branch string `json:"default_branch"`
		WebURL string `json:"web_url"`
	}
	err = g.ask(ctx, http.MethodGet, "", nil, &its)
	return cmp.Or(its.Branch, "main"), link(its.WebURL), err
}

// https://docs.gitlab.com/api/repository_files/
func (g gitlab) lies(ctx context.Context, path string) (id, to string, err error) {
	branch, web, err := g.mainOf(ctx)
	if err != nil {
		return "", "", err
	}
	var is struct {
		ID string `json:"blob_id"`
	}
	if err := g.ask(ctx, http.MethodGet, "/repository/files/"+url.PathEscape(path)+"?ref="+url.QueryEscape(branch), nil, &is); err != nil {
		return "", "", unlessGone(err)
	}
	return cmp.Or(is.ID, isFolder), labLink(web, branch, path), nil
}

func (g gitlab) write(ctx context.Context, path string, content []byte, message string) (string, error) {
	return g.sends(ctx, http.MethodPost, path, content, message)
}

func (g gitlab) over(ctx context.Context, path, _ string, content []byte, message string) error {
	_, err := g.sends(ctx, http.MethodPut, path, content, message)
	return err
}

func (g gitlab) sends(ctx context.Context, method, path string, content []byte, message string) (string, error) {
	branch, web, err := g.mainOf(ctx)
	if err != nil {
		return "", err
	}
	var made struct{}
	err = g.ask(ctx, method, "/repository/files/"+url.PathEscape(path), map[string]any{
		"branch": branch, "encoding": "base64", "content": base64.StdEncoding.EncodeToString(content), "commit_message": message,
	}, &made)
	return labLink(web, branch, path), err
}

func (g gitlab) remove(ctx context.Context, path, _, message string) error {
	branch, _, err := g.mainOf(ctx)
	if err != nil {
		return err
	}
	return g.ask(ctx, http.MethodDelete, "/repository/files/"+url.PathEscape(path), map[string]any{"branch": branch, "commit_message": message}, nil)
}

func labLink(web, branch, path string) string {
	if web == "" {
		return ""
	}
	return web + "/-/blob/" + inPath(branch) + "/" + inPath(path)
}
