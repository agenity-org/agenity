package boardtest

import (
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Files are those of the main branch, by their path.
func (h *Host) Files() map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return maps.Clone(h.files)
}

// Put lays a file into the main branch.
func (h *Host) Put(path, content string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.put(path, content)
}

// Commits are the messages of what was written through the API.
func (h *Host) Commits() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.commits)
}

func (h *Host) put(path, content string) {
	if h.files == nil {
		h.files = map[string]string{}
	}
	h.files[path] = content
}

// answerFile answers what is about a file of the repository, and says whether that was it.
// https://docs.github.com/en/rest/repos/contents, https://docs.gitlab.com/api/repository_files/,
// https://gitea.com/swagger.v1.json. The words of the refusals are those of the servers themselves.
func (h *Host) answerFile(a answer, r *http.Request, rest string, sent map[string]any) bool {
	start, method, exists := "/contents/", http.MethodPut, `{"message":"Invalid request.\n\n\"sha\" wasn't supplied."}`
	status, guarded, forbidden := 422, `{"message":"Repository rule violations found\n\nChanges must be made through a pull request.\n\n"}`, 409
	switch h.Kind {
	case "gitlab":
		start, method, exists = "/repository/files/", http.MethodPost, `{"message":"A file with this name already exists"}`
		status, guarded, forbidden = 400, `{"message":"You are not allowed to push into this branch"}`, 400
	case "gitea":
		method, exists = http.MethodPost, `{"message":"repository file already exists [path: x]"}`
		guarded, forbidden = `{"message":"branch is protected [name: main]"}`, 403
	}
	rest, _, _ = strings.Cut(rest, "?")
	name, is := strings.CutPrefix(rest, start)
	if !is {
		return false
	}
	path, _ := url.PathUnescape(name)
	content, there := h.files[path]
	link := h.URL + "/ada/app/blob/main/" + path
	id := fmt.Sprintf("%x", sha1.Sum(fmt.Appendf(nil, "blob %d\x00%s", len(content), content)))
	switch {
	case r.Method == http.MethodGet && there && h.Kind == "gitlab":
		a.say(200, map[string]any{"file_path": path, "blob_id": id, "ref": r.URL.Query().Get("ref")})
	case r.Method == http.MethodGet && there:
		a.say(200, map[string]any{"type": "file", "path": path, "sha": id, "html_url": link})
	case r.Method == http.MethodGet && h.Kind != "gitlab" && h.isFolder(path):
		a.say(200, []any{map[string]any{"type": "file"}})
	case r.Method == http.MethodGet || r.Method != method && r.Method != http.MethodDelete || r.Method == http.MethodDelete && !there:
		a.no(404)
	case h.Guarded:
		a.w.WriteHeader(forbidden)
		_, _ = io.WriteString(a.w, guarded)
	case r.Method == http.MethodDelete:
		text := func(name string) string { s, _ := sent[name].(string); return s }
		message := text("message") + text("commit_message")
		if message == "" || h.Kind == "gitlab" && text("branch") != "main" || h.Kind != "gitlab" && text("sha") != id {
			a.w.WriteHeader(422)
			return true
		}
		delete(h.files, path)
		h.commits = append(h.commits, message)
		if h.Kind == "gitlab" {
			a.w.WriteHeader(http.StatusNoContent)
		} else {
			a.say(200, map[string]any{"content": nil, "commit": map[string]any{"sha": id}})
		}
	case there:
		a.w.WriteHeader(status)
		_, _ = io.WriteString(a.w, exists)
	default:
		text := func(name string) string { s, _ := sent[name].(string); return s }
		bytes, err := base64.StdEncoding.DecodeString(text("content"))
		message := text("message") + text("commit_message")
		if err != nil || message == "" || h.Kind == "gitlab" && (text("branch") != "main" || text("encoding") != "base64") {
			a.w.WriteHeader(422)
			return true
		}
		h.put(path, string(bytes))
		h.commits = append(h.commits, message)
		if h.Kind == "gitlab" {
			a.say(201, map[string]any{"file_path": path, "branch": "main"})
		} else {
			a.say(201, map[string]any{"content": map[string]any{"path": path, "html_url": link}, "commit": map[string]any{"sha": id}})
		}
	}
	return true
}

func (h *Host) isFolder(path string) bool {
	for name := range h.files {
		if strings.HasPrefix(name, path+"/") {
			return true
		}
	}
	return false
}
