package microsoft

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/sources"
)

// files are what one person can reach.
type files struct {
	*Microsoft
	access func(ctx context.Context, refused bool) (string, error)

	mu    sync.Mutex
	pause error // it asked to wait. Until then nothing of this connection is asked.
}

// As implements sources.Kind.
func (m *Microsoft) As(access func(ctx context.Context, refused bool) (string, error)) sources.Source {
	return &files{Microsoft: m, access: access}
}

// item is a driveItem, as far as it counts here.
type item struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	URL     string    `json:"webUrl"`
	Size    int64     `json:"size"`
	Tag     string    `json:"eTag"`
	Changed time.Time `json:"lastModifiedDateTime"`
	Parent  *struct {
		ID string `json:"id"`
	} `json:"parentReference"`
	Folder *struct {
		Children int `json:"childCount"`
	} `json:"folder"`
	Package *struct{} `json:"package"` // a notebook: neither a folder nor a file
	Root    *struct{} `json:"root"`
	Deleted *struct{} `json:"deleted"`
	File    *struct {
		Hashes struct {
			Quick string `json:"quickXorHash"`
			Two   string `json:"sha256Hash"`
			One   string `json:"sha1Hash"`
		} `json:"hashes"`
	} `json:"file"`
}

const fields = "id,name,webUrl,size,eTag,lastModifiedDateTime,parentReference,folder,package,root,deleted,file"

func (i item) is() sources.Item {
	is := sources.Item{ID: i.ID, Name: i.Name, URL: i.URL, Size: i.Size, Changed: i.Changed, Folder: i.Folder != nil, Top: i.Root != nil, Gone: i.Deleted != nil}
	if i.Parent != nil {
		is.Parent = i.Parent.ID
	}
	if i.Folder != nil {
		is.Children = i.Folder.Children
	}
	if i.File != nil {
		is.Sum = cmp.Or(i.File.Hashes.Quick, i.File.Hashes.Two, i.File.Hashes.One)
	}
	is.Sum = cmp.Or(is.Sum, i.Tag) // it is another one too often, and never too seldom
	return is
}

func drive(id string) string { return "/drives/" + url.PathEscape(id) }

// Changes implements sources.Source with the feed of a library. Only its root is documented to have one.
func (f *files) Changes(ctx context.Context, in string, _ []string, mark string) (*sources.Changes, error) {
	at := mark
	if at == "" {
		at = f.Graph + drive(in) + "/root/delta?$select=" + url.QueryEscape(fields) + "&$top=500"
	} else if !strings.HasPrefix(at, f.Graph+"/") { // the token goes nowhere else
		return nil, &sources.Trouble{State: sources.Silent, Says: "the next page lies at another service"}
	}
	var page struct {
		Items []item `json:"value"`
		Next  string `json:"@odata.nextLink"`
		Delta string `json:"@odata.deltaLink"`
	}
	answer, err := f.ask(ctx, http.MethodGet, at, nil)
	if err != nil {
		return nil, err
	}
	defer answer.Body.Close()
	if answer.StatusCode == http.StatusGone { // the mark is too old, and it names where all begins anew
		return &sources.Changes{Again: true, Next: answer.Header.Get("Location")}, nil
	}
	if err := f.read(answer, &page); err != nil {
		return nil, err
	}
	if page.Next == "" && page.Delta == "" { // it must not pass for the end
		return nil, &sources.Trouble{State: sources.Silent, Says: "a page of changes has neither a next one nor a mark"}
	}
	c := &sources.Changes{Next: page.Next, Mark: page.Delta}
	for _, i := range page.Items {
		if i.Package == nil && i.ID != "" {
			c.Items = append(c.Items, i.is())
		}
	}
	return c, nil
}

// Open implements sources.Source. The file lies at another address, which is good for a short time without a token.
func (f *files) Open(ctx context.Context, r sources.Ref, most int64) ([]byte, error) {
	answer, err := f.ask(ctx, http.MethodGet, f.Graph+drive(r.Drive)+"/items/"+url.PathEscape(r.ID)+"/content", nil)
	if err != nil {
		return nil, err
	}
	if answer.StatusCode == http.StatusFound {
		answer.Body.Close()
		at, err := answer.Location()
		if err != nil || at.Scheme != "https" && !here(at.Hostname()) {
			return nil, &sources.Trouble{State: sources.Silent, Says: "it named no address for a file"}
		}
		r, err := http.NewRequestWithContext(ctx, http.MethodGet, at.String(), nil)
		if err != nil {
			return nil, silent(err)
		}
		r.Header.Set("User-Agent", f.Agent)
		if answer, err = f.HTTP.Do(r); err != nil {
			return nil, silent(err)
		}
		if err := busy(answer.StatusCode, answer.Header, f.now()); err != nil {
			answer.Body.Close()
			return nil, f.waits(err)
		}
		if answer.StatusCode != http.StatusOK { // it knows nobody there, so a no says nothing about the sign-in
			answer.Body.Close()
			return nil, &sources.Trouble{State: sources.Silent, Says: fmt.Sprintf("%d from where the file lies", answer.StatusCode)}
		}
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return nil, f.read(answer, nil)
	}
	content, err := io.ReadAll(io.LimitReader(answer.Body, most+1))
	switch {
	case err != nil:
		return nil, silent(err)
	case int64(len(content)) > most:
		return nil, sources.ErrLarge
	}
	return content, nil
}

// MayRead implements sources.Source: it asks for each item, all in one request. Only an answer that it is there is a yes.
func (f *files) MayRead(ctx context.Context, items []sources.Ref) ([]bool, error) {
	type request struct {
		ID     string `json:"id"`
		Method string `json:"method"`
		URL    string `json:"url"`
	}
	var all struct {
		Requests []request `json:"requests"`
	}
	for i, r := range items[:min(len(items), sources.AtOnce)] {
		all.Requests = append(all.Requests, request{strconv.Itoa(i), http.MethodGet, drive(r.Drive) + "/items/" + url.PathEscape(r.ID) + "?$select=id,deleted"})
	}
	body, err := json.Marshal(all)
	if err != nil {
		return nil, err
	}
	answer, err := f.ask(ctx, http.MethodPost, f.Graph+"/$batch", body)
	if err != nil {
		return nil, err
	}
	defer answer.Body.Close()
	var said struct {
		Responses []struct {
			ID      string            `json:"id"`
			Status  int               `json:"status"`
			Headers map[string]string `json:"headers"`
			Body    item              `json:"body"`
		} `json:"responses"`
	}
	if err := f.read(answer, &said); err != nil {
		return nil, err
	}
	may, heard := make([]bool, len(items)), 0
	for _, r := range said.Responses { // in any order
		i, err := strconv.Atoi(r.ID)
		if err != nil || i < 0 || i >= len(items) {
			continue
		}
		h := http.Header{}
		for k, v := range r.Headers {
			h.Set(k, v)
		}
		if err := busy(r.Status, h, f.now()); err != nil {
			return nil, f.waits(err)
		}
		if r.Status < 500 {
			heard++
		}
		may[i] = r.Status == http.StatusOK && r.Body.ID == items[i].ID && r.Body.Deleted == nil
	}
	if heard == 0 && len(items) > 0 {
		return nil, &sources.Trouble{State: sources.Silent, Says: "it answered none of the questions for a right"}
	}
	return may, nil
}

// Drives implements sources.Source.
func (f *files) Drives(ctx context.Context, site string) (all []sources.Drive, err error) {
	type found struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Type  string `json:"driveType"`
		Value []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"value"`
	}
	var one found
	if site == "" {
		if err := f.get(ctx, "/me/drive?$select=id,name,driveType", &one); err != nil {
			return nil, err
		}
		return []sources.Drive{{ID: one.ID, Title: one.Name, Own: true}}, nil
	}
	// A person pastes any address of the site: the page of a folder too.
	u, err := url.Parse(strings.TrimSpace(site))
	if err != nil || u.Host == "" {
		return nil, &sources.Trouble{State: sources.Vanished, Says: "that is no address of a site"}
	}
	path := ""
	if parts := strings.Split(strings.Trim(u.Path, "/"), "/"); len(parts) > 1 && (parts[0] == "sites" || parts[0] == "teams") {
		path = ":/" + parts[0] + "/" + url.PathEscape(parts[1])
	}
	if err := f.get(ctx, "/sites/"+u.Hostname()+path+"?$select=id", &one); err != nil {
		return nil, err
	}
	var in found
	if err := f.get(ctx, "/sites/"+url.PathEscape(one.ID)+"/drives?$select=id,name", &in); err != nil {
		return nil, err
	}
	for _, d := range in.Value {
		all = append(all, sources.Drive{ID: d.ID, Title: d.Name})
	}
	return all, nil
}

// Folders implements sources.Source. It is for a person who chooses, so one page of 200 names is enough of a long list.
func (f *files) Folders(ctx context.Context, in, folder string) ([]sources.Folder, error) {
	at := "/root"
	if folder != "" {
		at = "/items/" + url.PathEscape(folder)
	}
	all := []sources.Folder{}
	next := f.Graph + drive(in) + at + "/children?$select=id,name,webUrl,folder,package&$top=200"
	for pages := 0; next != "" && pages < 10 && len(all) < 200; pages++ { // the folders can stand behind many files
		var page struct {
			Value []item `json:"value"`
			Next  string `json:"@odata.nextLink"`
		}
		answer, err := f.ask(ctx, http.MethodGet, next, nil)
		if err != nil {
			return nil, err
		}
		err = f.read(answer, &page)
		answer.Body.Close()
		if err != nil {
			return nil, err
		}
		for _, i := range page.Value {
			if i.Folder != nil && i.Package == nil {
				all = append(all, sources.Folder{ID: i.ID, Title: i.Name, URL: i.URL, Holds: i.Folder.Children})
			}
		}
		if next = page.Next; next != "" && !strings.HasPrefix(next, f.Graph+"/") {
			break
		}
	}
	return all, nil
}

func (f *files) get(ctx context.Context, path string, into any) error {
	answer, err := f.ask(ctx, http.MethodGet, f.Graph+path, nil)
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	return f.read(answer, into)
}

// ask sends one request as the person. An answer that asks to wait stops everything of this connection until then: whoever goes on
// asking is locked out for longer.
func (f *files) ask(ctx context.Context, method, at string, body []byte) (*http.Response, error) {
	for refused := false; ; refused = true {
		f.mu.Lock()
		pause := f.pause
		f.mu.Unlock()
		if t, is := pause.(*sources.Trouble); is && f.now().Before(t.Until) { //nolint:errorlint // waits puts nothing else there
			return nil, t
		}
		token, err := f.access(ctx, refused)
		if err != nil {
			return nil, f.waits(err)
		}
		r, err := http.NewRequestWithContext(ctx, method, at, bytes.NewReader(body))
		if err != nil {
			return nil, silent(err)
		}
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("User-Agent", f.Agent)
		if body != nil {
			r.Header.Set("Content-Type", "application/json")
		}
		answer, err := f.HTTP.Do(r)
		if err != nil {
			return nil, silent(err)
		}
		if err := busy(answer.StatusCode, answer.Header, f.now()); err != nil {
			answer.Body.Close()
			return nil, f.waits(err)
		}
		if answer.StatusCode != http.StatusUnauthorized || refused {
			return answer, nil
		}
		answer.Body.Close() // the token can have been taken back before its time: once with a new one
	}
}

func (f *files) waits(err error) error {
	if t, is := err.(*sources.Trouble); is && t.State == sources.Busy { //nolint:errorlint // made in this package
		f.mu.Lock()
		f.pause = t
		f.mu.Unlock()
	}
	return err
}

// read takes the answer of Graph, or says what is wrong.
func (f *files) read(answer *http.Response, into any) error {
	body, err := io.ReadAll(io.LimitReader(answer.Body, 32<<20))
	if err != nil {
		return silent(err)
	}
	if answer.StatusCode == http.StatusOK && into != nil {
		if err := json.Unmarshal(body, into); err != nil {
			return &sources.Trouble{State: sources.Silent, Says: "its answer cannot be read"}
		}
		return nil
	}
	var no struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &no)
	t := &sources.Trouble{State: sources.Silent, Says: fmt.Sprintf("%d %.60s", answer.StatusCode, no.Error.Code)}
	switch answer.StatusCode {
	case http.StatusUnauthorized:
		t.State = sources.SignedOut
	case http.StatusForbidden:
		t.State = sources.Admin
	case http.StatusNotFound:
		t.State = sources.Vanished
	}
	return t
}
