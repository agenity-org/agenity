// Package standin answers like the sign-in service of Microsoft and like Graph, as far as Agenity asks them. It is for tests: no
// test goes out to the network. It behaves as the documentation says that docs/adr/0050 names, with what is unpleasant in it: pages,
// items that come twice, a deleted item without its name, a moved folder without what lies in it, marks that are too old, 429.
//
// What only the real service can show is what the documentation leaves open, and whether it does what it says.
package standin

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Service is the stand-in.
type Service struct {
	*httptest.Server

	// Client is the one program that is registered, and Back where its people come back to.
	Client string
	Back   string
	// Page is how many items a page of the feed has.
	Page int
	// Quiet leaves out what lay in a folder that was deleted.
	Quiet bool

	mu       sync.Mutex
	drives   map[string]*drive
	sites    map[string][]string // path of a site: its libraries
	admin    bool                // an administrator has allowed the sites
	opened   map[string]bool     // sites that were opened for a program with Sites.Selected
	codes    map[string]code
	devices  map[string]*device
	renewals map[string]grant
	access   map[string]grant
	loads    map[string]string // one address for one file, once
	locked   time.Time         // 429 until then
	retry    time.Duration
	out      map[string]bool // people whose sign-in was taken back
	dead     bool
	Rude     int // requests that came though it had asked to wait
	Asked    map[string]int
	seq      int
}

type drive struct {
	id, name, owner, site string
	items                 map[string]*item
	oldest                int // marks before it are too old
}

type item struct {
	id, parent, name string
	folder, top      bool
	deleted          bool
	content          string
	size             int64
	only             []string // who may open it, nil for all who reach the library
	seq              int
	changed          time.Time
}

type grant struct {
	person, client, scope string
	ends                  time.Time
}

type code struct {
	grant
	challenge, back string
}

type device struct {
	grant
	user, state string
}

// New starts one with a registered program.
func New(client string) *Service { return At(client, nil) }

// At is New with a server of one's own, for a program that keeps running.
func At(client string, on func(http.Handler) *httptest.Server) *Service {
	s := &Service{Client: client, Page: 3, drives: map[string]*drive{}, sites: map[string][]string{}, opened: map[string]bool{}, codes: map[string]code{}, devices: map[string]*device{},
		renewals: map[string]grant{}, access: map[string]grant{}, loads: map[string]string{}, out: map[string]bool{}, Asked: map[string]int{}}
	m := http.NewServeMux()
	m.HandleFunc("GET /login/{tenant}/oauth2/v2.0/authorize", s.authorize)
	m.HandleFunc("POST /login/{tenant}/oauth2/v2.0/devicecode", s.device)
	m.HandleFunc("POST /login/{tenant}/oauth2/v2.0/token", s.token)
	m.HandleFunc("GET /enter", s.enter)
	m.HandleFunc("GET /load/{key}", s.load)
	m.HandleFunc("/v1.0/", s.graph)
	if on == nil {
		on = httptest.NewServer
	}
	s.Server = on(m)
	return s
}

// Login is where people sign in.
func (s *Service) Login() string { return s.URL + "/login" }

// Graph is where files are asked for.
func (s *Service) Graph() string { return s.URL + "/v1.0" }

// Drive makes a library: of a person, or of a site by its path ("/sites/legal").
func (s *Service) Drive(id, name, owner, site string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := &drive{id: id, name: name, owner: owner, site: site, items: map[string]*item{}}
	s.drives[id] = d
	if site != "" {
		s.sites[site] = append(s.sites[site], id)
	}
	s.put(d, &item{id: id + "-top", name: "root", folder: true, top: true})
}

// Put writes an item, or changes it. A name that ends with "/" is a folder. parent "" is the top.
func (s *Service) Put(in, id, parent, name, content string, only ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.drives[in]
	folder := strings.HasSuffix(name, "/")
	if parent == "" {
		parent = in + "-top"
	}
	s.put(d, &item{id: id, parent: parent, name: strings.TrimSuffix(name, "/"), folder: folder, content: content, size: int64(len(content)), only: only})
}

// Large is a file of which only the size is there.
func (s *Service) Large(in, id, parent, name string, size int64) {
	s.Put(in, id, parent, name, "x")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drives[in].items[id].size = size
}

// Move gives an item another folder. What lies in it is not in the feed for that.
func (s *Service) Move(in, id, parent string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.drives[in]
	i := *d.items[id]
	if i.parent = parent; parent == "" {
		i.parent = in + "-top"
	}
	s.put(d, &i)
}

// Only changes who may open an item. The feed does not say so.
func (s *Service) Only(in, id string, who ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drives[in].items[id].only = who
}

// Delete takes an item away, and what lies in it.
func (s *Service) Delete(in, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.delete(s.drives[in], id, false)
}

func (s *Service) delete(d *drive, id string, below bool) {
	for _, i := range d.items {
		if i.parent == id && !i.deleted {
			s.delete(d, i.id, true)
		}
	}
	i := *d.items[id]
	i.deleted = true
	if below && s.Quiet {
		d.items[id].deleted = true
		d.items[id].seq = 0
		return
	}
	s.put(d, &i)
}

func (s *Service) put(d *drive, i *item) {
	s.seq++
	i.seq, i.changed = s.seq, time.Date(2026, 12, 1, 8, 0, s.seq%60, 0, time.UTC)
	d.items[i.id] = i
}

// Forget makes every mark too old.
func (s *Service) Forget(in string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	s.drives[in].oldest = s.seq
}

// Busy answers 429 for a while, and names the time after which it goes on.
func (s *Service) Busy(retry time.Duration, lasts time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.locked, s.retry = time.Now().Add(lasts), retry
}

// Dead lets it answer nothing useful, or again.
func (s *Service) Dead(is bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dead = is
}

// Out takes the sign-in of a person back, as a new password does.
func (s *Service) Out(person string, is bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.out[person] = is
}

// Allow is an administrator who allows the sites, and opens some for this program.
func (s *Service) Allow(sites ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.admin = true
	for _, site := range sites {
		s.opened[site] = true
	}
}

// Entered is a person who enters a code. "" says no.
func (s *Service) Entered(user, person string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.devices {
		if d.user == user {
			d.person, d.state = person, "yes"
			if person == "" {
				d.state = "no"
			}
		}
	}
}

// Count is how often something was asked: "delta", "content", "batch", "token" and so on.
func (s *Service) Count(what string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Asked[what]
}

// Signs is where the browser of a person comes back to after they have signed in.
func (s *Service) Signs(address, person string) (back string, err error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("as", person)
	u.RawQuery = q.Encode()
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	answer, err := c.Get(u.String())
	if err != nil {
		return "", err
	}
	defer answer.Body.Close()
	if at := answer.Header.Get("Location"); at != "" {
		return at, nil
	}
	return "", fmt.Errorf("it did not send the browser back: %s", answer.Status)
}

// ---- sign-in ----

func no(w http.ResponseWriter, status int, word string, number int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": word, "error_description": fmt.Sprintf("AADSTS%d: in many words", number), "error_codes": []int{number}})
}

func (s *Service) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.Get("client_id") != s.Client || q.Get("redirect_uri") != s.Back || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("response_type") != "code" {
		http.Error(w, "AADSTS50011: this program or this address is not registered", http.StatusBadRequest)
		return
	}
	person := q.Get("as")
	if person == "" { // the page on which a person chooses
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<!doctype html><title>Stand-in</title><h1>This is a stand-in, and not Microsoft</h1>")
		for _, p := range s.people() {
			q.Set("as", p)
			fmt.Fprintf(w, `<p><a href="?%s">%s</a></p>`, html.EscapeString(q.Encode()), html.EscapeString(p))
		}
		return
	}
	back := url.Values{"state": {q.Get("state")}}
	switch {
	case person == "nobody":
		back.Set("error", "access_denied")
		back.Set("error_description", "AADSTS65004: User declined to consent to access the app.")
	case strings.Contains(q.Get("scope"), "Sites.") && !s.admin:
		back.Set("error", "access_denied")
		back.Set("error_description", "AADSTS90094: An administrator has to give consent.")
	default:
		key := rand.Text()
		s.codes[key] = code{grant{person, s.Client, q.Get("scope"), time.Now().Add(time.Minute)}, q.Get("code_challenge"), q.Get("redirect_uri")}
		back.Set("code", key)
	}
	http.Redirect(w, r, s.Back+"?"+back.Encode(), http.StatusFound)
}

func (s *Service) people() (all []string) {
	for _, d := range s.drives {
		if d.owner != "" && !slices.Contains(all, d.owner) {
			all = append(all, d.owner)
		}
	}
	slices.Sort(all)
	return append(all, "nobody")
}

func (s *Service) device(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.PostFormValue("client_id") != s.Client {
		no(w, http.StatusBadRequest, "unauthorized_client", 700016)
		return
	}
	d := &device{grant: grant{client: s.Client, scope: r.PostFormValue("scope")}, user: rand.Text()[:9], state: "waits"}
	key := rand.Text()
	s.devices[key] = d
	_ = json.NewEncoder(w).Encode(map[string]any{"device_code": key, "user_code": d.user, "verification_uri": s.URL + "/enter", "expires_in": 900, "interval": 1, "message": "in many words"})
}

func (s *Service) enter(w http.ResponseWriter, r *http.Request) {
	s.Entered(r.URL.Query().Get("code"), r.URL.Query().Get("as"))
	fmt.Fprint(w, "entered")
}

func (s *Service) token(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Asked["token"]++
	if s.dead {
		http.Error(w, "", http.StatusBadGateway)
		return
	}
	if err := r.ParseForm(); err != nil || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.PostForm.Has("client_secret") {
		no(w, http.StatusBadRequest, "invalid_request", 7000218)
		return
	}
	if r.PostFormValue("client_id") != s.Client {
		no(w, http.StatusBadRequest, "unauthorized_client", 700016)
		return
	}
	var g grant
	switch r.PostFormValue("grant_type") {
	case "authorization_code":
		key := r.PostFormValue("code")
		c, is := s.codes[key]
		delete(s.codes, key)
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if !is || base64.RawURLEncoding.EncodeToString(sum[:]) != c.challenge || r.PostFormValue("redirect_uri") != c.back {
			no(w, http.StatusBadRequest, "invalid_grant", 70008)
			return
		}
		g = c.grant
	case "urn:ietf:params:oauth:grant-type:device_code":
		d := s.devices[r.PostFormValue("device_code")]
		switch {
		case d == nil:
			no(w, http.StatusBadRequest, "bad_verification_code", 70019)
			return
		case d.state == "waits":
			no(w, http.StatusBadRequest, "authorization_pending", 70016)
			return
		case d.state == "no":
			no(w, http.StatusBadRequest, "authorization_declined", 70017)
			return
		}
		delete(s.devices, r.PostFormValue("device_code"))
		g = d.grant
	case "refresh_token":
		var is bool
		if g, is = s.renewals[r.PostFormValue("refresh_token")]; !is || s.out[g.person] {
			no(w, http.StatusBadRequest, "invalid_grant", 50173)
			return
		}
	default:
		no(w, http.StatusBadRequest, "unsupported_grant_type", 70003)
		return
	}
	g.ends = time.Now().Add(time.Hour)
	access, renewal := "access-"+rand.Text(), "renewal-"+rand.Text()
	s.access[access], s.renewals[renewal] = g, g
	claims, _ := json.Marshal(map[string]any{"aud": s.Client, "tid": "house", "oid": "id-" + g.person, "name": g.person, "preferred_username": g.person + "@example.com"})
	id := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`)) + "." + base64.RawURLEncoding.EncodeToString(claims) + ".x"
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"token_type": "Bearer", "access_token": access, "refresh_token": renewal, "expires_in": 3600, "scope": g.scope, "id_token": id})
}

// ---- Graph ----

func fails(w http.ResponseWriter, status int, word string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": word, "message": "in many words"}})
}

func (s *Service) graph(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead {
		http.Error(w, "", http.StatusBadGateway)
		return
	}
	if time.Now().Before(s.locked) {
		if s.retry > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(s.retry.Seconds())))
		}
		s.Asked["429"]++
		if s.Asked["429"] > 1 {
			s.Rude++
		}
		fails(w, http.StatusTooManyRequests, "activityLimitReached")
		return
	}
	g, is := s.access[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	if !is || s.out[g.person] || time.Now().After(g.ends) {
		fails(w, http.StatusUnauthorized, "InvalidAuthenticationToken")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1.0")
	if path == "/$batch" && r.Method == http.MethodPost {
		s.batch(w, r, g)
		return
	}
	if r.Method != http.MethodGet {
		fails(w, http.StatusMethodNotAllowed, "invalidRequest")
		return
	}
	status, body, headers := s.get(g, path, r.URL.Query())
	for k, v := range headers {
		w.Header().Set(k, v)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (s *Service) batch(w http.ResponseWriter, r *http.Request, g grant) {
	s.Asked["batch"]++
	var all struct {
		Requests []struct{ ID, Method, URL string }
	}
	if err := json.NewDecoder(r.Body).Decode(&all); err != nil || len(all.Requests) > 20 || len(all.Requests) == 0 {
		fails(w, http.StatusBadRequest, "BadRequest")
		return
	}
	answers := []map[string]any{}
	for _, one := range slices.Backward(all.Requests) { // in any order
		u, err := url.Parse(one.URL)
		if err != nil || u.Host != "" {
			fails(w, http.StatusBadRequest, "BadRequest")
			return
		}
		status, body, headers := s.get(g, u.Path, u.Query())
		answers = append(answers, map[string]any{"id": one.ID, "status": status, "headers": headers, "body": body})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"responses": answers})
}

func wrong(status int, word string) (int, any, map[string]string) {
	return status, map[string]any{"error": map[string]any{"code": word}}, nil
}

func (s *Service) get(g grant, path string, q url.Values) (status int, body any, headers map[string]string) {
	if path == "/me/drive" {
		for _, d := range s.drives {
			if d.owner == g.person {
				return 200, map[string]any{"id": d.id, "name": d.name, "driveType": "business"}, nil
			}
		}
		return wrong(404, "ResourceNotFound")
	}
	if rest, is := strings.CutPrefix(path, "/sites/"); is {
		return s.site(g, rest)
	}
	parts := strings.Split(strings.TrimPrefix(path, "/drives/"), "/")
	d := s.drives[parts[0]]
	if d == nil || len(parts) < 2 || !s.reaches(g, d) {
		return wrong(404, "itemNotFound")
	}
	switch what := strings.Join(parts[1:], "/"); {
	case what == "root/delta":
		return s.delta(g, d, q)
	case what == "root/children":
		return s.children(g, d, d.id+"-top")
	case len(parts) >= 3 && parts[1] == "items":
		i := d.items[parts[2]]
		if i == nil || i.deleted || !s.opens(g, d, i) {
			return wrong(404, "itemNotFound")
		}
		switch strings.Join(parts[3:], "/") {
		case "":
			s.Asked["item"]++
			return 200, s.shows(d, i), nil
		case "children":
			return s.children(g, d, i.id)
		case "content":
			s.Asked["content"]++
			key := rand.Text()
			s.loads[key] = i.content
			return 302, nil, map[string]string{"Location": s.URL + "/load/" + key}
		}
	}
	return wrong(400, "invalidRequest")
}

func (s *Service) load(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, is := s.loads[r.PathValue("key")]
	delete(s.loads, r.PathValue("key"))
	if !is || r.Header.Get("Authorization") != "" { // the token must not come here
		s.Asked["leak"]++
		http.Error(w, "", http.StatusUnauthorized)
		return
	}
	fmt.Fprint(w, content)
}

func (s *Service) site(g grant, rest string) (int, any, map[string]string) {
	if site, is := strings.CutSuffix(rest, "/drives"); is {
		site, _ = url.PathUnescape(site)
		all := []map[string]any{}
		for _, id := range s.sites[strings.TrimPrefix(site, "site,")] {
			if d := s.drives[id]; s.reaches(g, d) {
				all = append(all, map[string]any{"id": d.id, "name": d.name})
			}
		}
		return 200, map[string]any{"value": all}, nil
	}
	_, path, _ := strings.Cut(rest, ":")
	if s.sites[path] == nil {
		return wrong(404, "itemNotFound")
	}
	if !s.sees(g, path) {
		return wrong(403, "accessDenied")
	}
	return 200, map[string]any{"id": "site," + path}, nil
}

func (s *Service) sees(g grant, site string) bool {
	return strings.Contains(g.scope, "Sites.Read.All") || strings.Contains(g.scope, "Sites.Selected") && s.opened[site]
}

func (s *Service) reaches(g grant, d *drive) bool {
	return d.owner == g.person || d.site != "" && s.sees(g, d.site)
}

// opens says whether a person may open an item: nobody has closed it or a folder above it for them.
func (s *Service) opens(g grant, d *drive, i *item) bool {
	for ; i != nil; i = d.items[i.parent] {
		if i.only != nil && !slices.Contains(i.only, g.person) {
			return false
		}
	}
	return true
}

func (s *Service) children(g grant, d *drive, of string) (int, any, map[string]string) {
	s.Asked["children"]++
	all := []map[string]any{}
	for _, i := range d.items {
		if i.parent == of && !i.deleted && s.opens(g, d, i) {
			all = append(all, s.shows(d, i))
		}
	}
	slices.SortFunc(all, func(a, b map[string]any) int { return strings.Compare(a["name"].(string), b["name"].(string)) })
	return 200, map[string]any{"value": all}, nil
}

func (s *Service) shows(d *drive, i *item) map[string]any {
	is := map[string]any{"id": i.id, "parentReference": map[string]any{"driveId": d.id, "id": i.parent}}
	if i.deleted { // without its name
		is["deleted"] = map[string]any{"state": "deleted"}
		return is
	}
	is["name"], is["webUrl"], is["size"], is["eTag"], is["lastModifiedDateTime"] = i.name, "https://files.example.com/"+d.id+"/"+i.id, i.size, fmt.Sprintf("%s,%d", i.id, i.seq), i.changed.Format(time.RFC3339)
	switch {
	case i.folder:
		n := 0
		for _, c := range d.items {
			if c.parent == i.id && !c.deleted {
				n++
			}
		}
		is["folder"] = map[string]any{"childCount": n}
	default:
		sum := sha256.Sum256([]byte(i.content + strconv.FormatInt(i.size, 10)))
		is["file"] = map[string]any{"hashes": map[string]any{"quickXorHash": base64.StdEncoding.EncodeToString(sum[:20])}}
	}
	if i.top {
		is["root"] = map[string]any{}
	}
	return is
}

// delta is the feed. Its mark has the number of the last change that was given, and of a page the item after which it goes on.
func (s *Service) delta(g grant, d *drive, q url.Values) (int, any, map[string]string) {
	s.Asked["delta"]++
	since, after, until := 0, 0, s.seq
	if t := q.Get("token"); t != "" {
		if _, err := fmt.Sscanf(t, "%d.%d.%d", &since, &after, &until); err != nil {
			return wrong(400, "invalidRequest")
		}
		if until == 0 {
			until = s.seq
		}
	} else {
		s.Asked["complete"]++
	}
	at := s.Graph() + "/drives/" + url.PathEscape(d.id) + "/root/delta?token="
	if since > 0 && since < d.oldest {
		s.Asked["410"]++
		return 410, map[string]any{"error": map[string]any{"code": "resyncChangesApplyDifferences"}}, map[string]string{"Location": at + fmt.Sprintf("0.0.%d", s.seq)}
	}
	var all []*item
	for _, i := range d.items {
		if i.seq > since && i.seq <= until && i.seq > 0 && (since > 0 || !i.deleted) && (i.deleted || s.opens(g, d, i)) {
			all = append(all, i)
		}
	}
	slices.SortFunc(all, func(a, b *item) int { return a.seq - b.seq })
	value := []map[string]any{}
	i := after
	for ; i < len(all) && len(value) < s.Page; i++ {
		value = append(value, s.shows(d, all[i]))
	}
	if after == 0 && len(all) > 1 && !all[len(all)-1].deleted && !all[len(all)-1].top { // the last item comes twice, first with an old name
		early := s.shows(d, all[len(all)-1])
		early["name"], early["eTag"] = "an old name.md", "old"
		value = append([]map[string]any{early}, value...)
	}
	page := map[string]any{"value": value}
	if i < len(all) {
		page["@odata.nextLink"] = at + fmt.Sprintf("%d.%d.%d", since, i, until)
	} else {
		page["@odata.deltaLink"] = at + fmt.Sprintf("%d.0.0", until)
	}
	return 200, page, nil
}
