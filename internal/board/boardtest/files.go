package boardtest

import (
	"cmp"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	folders "path"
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
	if h.answerBranch(a, r, rest, sent) || h.answerTree(a, r, rest) {
		return true
	}
	name, is := strings.CutPrefix(rest, start)
	if !is {
		return false
	}
	path, _ := url.PathUnescape(name)
	if branch := cmp.Or(r.URL.Query().Get("ref"), said(sent, "branch")); branch != "" && branch != "main" {
		h.answerOn(a, r, branch, path, sent)
		return true
	}
	content, there := h.files[path]
	link := h.URL + "/ada/app/blob/main/" + path
	id := fmt.Sprintf("%x", sha1.Sum(fmt.Appendf(nil, "blob %d\x00%s", len(content), content)))
	over := there && r.Method == http.MethodPut && (h.Kind == "gitlab" || said(sent, "sha") == id)
	switch {
	case r.Method == http.MethodGet && there && h.Kind == "gitlab":
		a.say(200, map[string]any{"file_path": path, "blob_id": id, "ref": r.URL.Query().Get("ref"), "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(content))})
	case r.Method == http.MethodGet && there:
		a.say(200, map[string]any{"type": "file", "path": path, "sha": id, "html_url": link, "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(content))})
	case r.Method == http.MethodGet && h.Kind != "gitlab" && h.isFolder(path):
		a.say(200, []any{map[string]any{"type": "file"}})
	case r.Method == http.MethodGet || r.Method != method && r.Method != http.MethodDelete && !over || r.Method == http.MethodDelete && !there:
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
	case there && !over:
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

// answerTree lists the files of the main branch, with their folders. https://docs.github.com/en/rest/git/trees,
// https://docs.gitlab.com/api/repositories/
func (h *Host) answerTree(a answer, r *http.Request, rest string) bool {
	main := fmt.Sprintf("%x", sha1.Sum([]byte("main")))
	if r.Method != http.MethodGet || rest != "/git/trees/"+main && (h.Kind != "gitlab" || rest != "/repository/tree") {
		return false
	}
	if len(h.files) == 0 {
		a.no(map[string]int{"github": 409, "gitlab": 404, "gitea": 404}[h.Kind])
		return true
	}
	all, had := []any{}, map[string]bool{}
	for _, at := range slices.Sorted(maps.Keys(h.files)) {
		if dir := folders.Dir(at); dir != "." && !had[dir] {
			had[dir] = true
			all = append(all, map[string]any{"path": dir, "type": "tree", "sha": main, "id": main})
		}
		id := fmt.Sprintf("%x", sha1.Sum(fmt.Appendf(nil, "blob %d\x00%s", len(h.files[at]), h.files[at])))
		all = append(all, map[string]any{"path": at, "type": "blob", "sha": id, "id": id})
	}
	switch h.Kind {
	case "gitlab":
		a.say(200, page(a.w, r, "per_page", 100, all))
	case "gitea":
		some := page(a.w, r, "per_page", 50, all) // 1000, and it is set by whoever runs it
		a.say(200, map[string]any{"tree": some, "truncated": len(some) == 50})
	default:
		a.say(200, map[string]any{"tree": all, "truncated": false})
	}
	return true
}

func said(sent map[string]any, name string) string { s, _ := sent[name].(string); return s }

// Messages are those of the commits of another branch.
func (h *Host) Messages(branch string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.messages[branch])
}

// Changes a file on another branch, as a person does who reads a pull request.
func (h *Host) PutOn(branch, path, content string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.branches[branch][path] = content
}

// On are the files of another branch, nil when there is no such branch.
func (h *Host) On(branch string) map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return maps.Clone(h.branches[branch])
}

// answerBranch makes a branch, and says whether there is one. https://docs.github.com/en/rest/git/refs,
// https://docs.gitlab.com/api/branches/
func (h *Host) answerBranch(a answer, r *http.Request, rest string, sent map[string]any) bool {
	makes := func(name string, there int) {
		if h.branches[name] != nil {
			a.no(there)
			return
		}
		if h.branches == nil {
			h.branches = map[string]map[string]string{}
		}
		h.branches[name] = maps.Clone(h.files)
		if h.branches[name] == nil {
			h.branches[name] = map[string]string{}
		}
		if h.messages == nil {
			h.messages = map[string][]string{}
		}
		h.messages[name] = slices.Clone(h.commits)
		h.has("ada", name, fmt.Sprintf("%x", sha1.Sum([]byte(name))))
		a.say(201, map[string]any{"name": name})
	}
	one, reads := strings.CutPrefix(rest, map[string]string{"github": "/git/ref/heads/", "gitlab": "/repository/branches/", "gitea": "/branches/"}[h.Kind])
	one, _ = url.PathUnescape(one)
	switch {
	case rest == map[string]string{"gitlab": "/repository/commits"}[h.Kind] || h.Kind != "gitlab" && rest == "/commits":
		q := r.URL.Query()
		branch, texts := cmp.Or(q.Get("sha"), q.Get("ref_name"), "main"), h.commits
		if branch != "main" {
			if texts = h.messages[branch]; h.branches[branch] == nil {
				a.no(404)
				return true
			}
		}
		all := []any{}
		for _, text := range slices.Backward(texts) {
			all = append(all, map[string]any{"message": text, "commit": map[string]any{"message": text}})
		}
		a.say(200, all)
	case reads && r.Method == http.MethodGet && (one == "main" || h.branches[one] != nil):
		id := fmt.Sprintf("%x", sha1.Sum([]byte(one)))
		a.say(200, map[string]any{"name": one, "object": map[string]any{"sha": id}, "commit": map[string]any{"id": id}})
	case reads && r.Method == http.MethodGet:
		a.no(404)
	case h.Kind == "github" && rest == "/git/refs" && r.Method == http.MethodPost:
		makes(strings.TrimPrefix(said(sent, "ref"), "refs/heads/"), 422)
	case h.Kind == "gitlab" && rest == "/repository/branches" && r.Method == http.MethodPost:
		makes(said(sent, "branch"), 400)
	case h.Kind == "gitea" && rest == "/branches" && r.Method == http.MethodPost:
		makes(said(sent, "new_branch_name"), 409)
	default:
		return false
	}
	return true
}

// answerOn is about a file of another branch than the main one.
func (h *Host) answerOn(a answer, r *http.Request, branch, path string, sent map[string]any) {
	files := h.branches[branch]
	content, there := files[path]
	id := fmt.Sprintf("%x", sha1.Sum(fmt.Appendf(nil, "blob %d\x00%s", len(content), content)))
	creates := map[string]string{"github": http.MethodPut, "gitea": http.MethodPost, "gitlab": http.MethodPost}[h.Kind]
	switch {
	case files == nil || r.Method == http.MethodGet && !there:
		a.no(404)
	case r.Method == http.MethodGet:
		a.say(200, map[string]any{"type": "file", "path": path, "sha": id, "blob_id": id, "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(content))})
	case !there && r.Method != creates || there && r.Method != http.MethodPut || there && h.Kind != "gitlab" && said(sent, "sha") != id:
		a.no(422)
	default:
		bytes, err := base64.StdEncoding.DecodeString(said(sent, "content"))
		if err != nil || said(sent, "message")+said(sent, "commit_message") == "" {
			a.no(422)
			return
		}
		files[path] = string(bytes)
		h.messages[branch] = append(h.messages[branch], said(sent, "message")+said(sent, "commit_message"))
		h.has("ada", branch, fmt.Sprintf("%x", sha1.Sum(fmt.Append(nil, branch, len(h.asked)))))
		a.say(201, map[string]any{"content": map[string]any{"path": path}})
	}
}

func (h *Host) isFolder(path string) bool {
	for name := range h.files {
		if strings.HasPrefix(name, path+"/") {
			return true
		}
	}
	return false
}
