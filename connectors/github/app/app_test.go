package app_test

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/forge/gitapp"
	"github.com/agenity-org/agenity/internal/forge/gitapp/gitapptest"
)

const back, seen = "http://localhost:8080/back", "http://localhost:8080/seen"

func made(t *testing.T, h *gitapptest.Host, organization string) gitapp.App {
	t.Helper()
	action, manifest, err := service.Form(h.URL, organization, back, seen)
	if err != nil {
		t.Fatal(err)
	}
	to, err := h.Create(action, manifest, "s")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(to)
	if u.Query().Get("state") != "s" || !strings.HasPrefix(to, back+"?") {
		t.Fatalf("the browser is sent to %s", to)
	}
	a, err := service.Make(t.Context(), h.URL, u.Query().Get("code"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Make(t.Context(), h.URL, u.Query().Get("code")); err == nil || strings.Contains(err.Error(), u.Query().Get("code")) {
		t.Fatalf("a code is good once, and the error has it not: %v", err)
	}
	return a
}

// One App for each account, private, without a webhook and without a right to administer.
func TestWhatIsAskedFor(t *testing.T) {
	for organization, action := range map[string]string{"": "https://github.com/settings/apps/new", "acme": "https://github.com/organizations/acme/settings/apps/new"} {
		at, text, err := service.Form("https://github.com", organization, back, seen)
		var m map[string]any
		if err != nil || at != action || json.Unmarshal([]byte(text), &m) != nil {
			t.Fatal(at, text, err)
		}
		if m["public"] != false || m["hook_attributes"] != nil || m["url"] == "" || m["redirect_url"] != back || m["setup_url"] != seen || m["setup_on_update"] != true {
			t.Fatal(text)
		}
		for name := range m["default_permissions"].(map[string]any) {
			if !slices.Contains([]string{"metadata", "contents", "pull_requests", "issues", "statuses", "checks", "actions", "workflows"}, name) {
				t.Errorf("the App asks for %s", name)
			}
		}
	}
	long := strings.Repeat("a", 39)
	if _, text, err := service.Form("https://github.com", long, back, seen); err != nil || !strings.Contains(text, `"name":"agenity-`) {
		t.Fatal(text, err)
	} else {
		var m struct{ Name string }
		if _ = json.Unmarshal([]byte(text), &m); len(m.Name) > 34 {
			t.Errorf("%s has %d characters", m.Name, len(m.Name))
		}
	}
	for _, name := range []string{"acme/x", "../ada", "acme?a=b", "-acme", strings.Repeat("a", 40)} {
		if _, _, err := service.Form("https://github.com", name, back, seen); err == nil {
			t.Errorf("%q is the name of an organization", name)
		}
	}
}

func TestTheAddressOfAServer(t *testing.T) {
	for typed, want := range map[string]string{"": "https://github.com", "github.com": "https://github.com", "https://GitHub.com/acme/app": "https://github.com",
		"https://git.acme.example/": "https://git.acme.example", "http://localhost:3000": "http://localhost:3000",
		"http://git.acme.example": "", "ftp://github.com": "", "https://": ""} {
		if got, err := service.Server(typed); got != want || (err == nil) != (want != "") {
			t.Errorf("%q is %q, %v", typed, got, err)
		}
	}
}

func TestALoginIsForOneRepository(t *testing.T) {
	h := gitapptest.New(t)
	shop, bank := h.Make("acme/shop"), h.Make("acme/bank")
	h.Make("acme/tax")
	a := made(t, h, "acme")
	if s, err := service.Look(t.Context(), a); err != nil || len(s.Installations) != 0 {
		t.Fatal(s, err)
	}
	h.Install(a.Slug, "acme/shop", "acme/bank")
	s, err := service.Look(t.Context(), a)
	if err != nil || len(s.Installations) != 1 || len(s.Installations[0].Repositories) != 2 || s.Installations[0].All {
		t.Fatalf("%+v, %v", s, err)
	}
	in := s.Installations[0]
	if len(s.Rights.Lacks(service.Agenitys())) > 0 || len(in.Rights.Lacks(service.Agenitys())) > 0 {
		t.Fatal(s.Rights, in.Rights)
	}
	began := time.Now()
	l, err := service.Login(t.Context(), a, in.ID, shop, service.Agents(false))
	if err != nil {
		t.Fatal(err)
	}
	if l.Ends.After(began.Add(time.Hour+time.Second)) || l.Ends.Before(began.Add(59*time.Minute)) {
		t.Errorf("it ends in %v", time.Until(l.Ends))
	}
	at, may := h.May(l.Token)
	if !slices.Equal(at, []string{"acme/shop"}) || may["statuses"] != "read" || may["workflows"] != "" || may["contents"] != "write" {
		t.Errorf("an agent may %v at %v", may, at)
	}
	if l, err = service.Login(t.Context(), a, in.ID, bank, service.Agenitys()); err != nil {
		t.Fatal(err)
	}
	if at, may := h.May(l.Token); !slices.Equal(at, []string{"acme/bank"}) || may["statuses"] != "write" || may["workflows"] != "write" {
		t.Errorf("Agenity may %v at %v", may, at)
	}
	service.End(t.Context(), a, l.Token)
	if at, _ := h.May(l.Token); at != nil {
		t.Errorf("it is ended, and opens %v", at)
	}
}

// An installation for all repositories, with more than one page of them.
func TestAllRepositories(t *testing.T) {
	h := gitapptest.New(t)
	for i := range 230 {
		h.Make("ada/r" + strings.Repeat("x", i+1))
	}
	a := made(t, h, "")
	h.Install(a.Slug)
	s, err := service.Look(t.Context(), a)
	if err != nil || !s.Installations[0].All || len(s.Installations[0].Repositories) != 230 || a.Organization || a.Owner != "ada" {
		t.Fatalf("%d, %v", len(s.Installations[0].Repositories), err)
	}
	if n := h.Asked(); n["app"] != 5 || n["installation"] != 4 { // two codes and three of the App; three pages, and the end of the token
		t.Errorf("%v", n)
	}
}

// A login that opens more than was asked for is not handed on, and it is ended.
func TestALoginForSomethingElseIsRefused(t *testing.T) {
	h := gitapptest.New(t)
	shop := h.Make("acme/shop")
	h.Make("acme/bank")
	a := made(t, h, "acme")
	h.Install(a.Slug)
	s, err := service.Look(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	for what, change := range map[string]func(answer map[string]any){
		"all repositories":   func(answer map[string]any) { answer["repository_selection"] = "all" },
		"nobody knows which": func(answer map[string]any) { delete(answer, "repositories") },
		"another one":        func(answer map[string]any) { answer["repositories"].([]map[string]any)[0]["id"] = shop + 1 },
		"one more": func(answer map[string]any) {
			answer["repositories"] = append(answer["repositories"].([]map[string]any), map[string]any{"id": shop + 1, "full_name": "acme/bank"})
		},
		"more rights": func(answer map[string]any) {
			answer["permissions"] = map[string]string{"contents": "write", "administration": "write"}
		},
		"a higher right": func(answer map[string]any) { answer["permissions"] = map[string]string{"statuses": "write"} },
	} {
		word := ""
		h.Token = func(answer map[string]any) { word = answer["token"].(string); change(answer) }
		l, err := service.Login(t.Context(), a, s.Installations[0].ID, shop, service.Agents(false))
		if gitapp.WhyNot(err) != gitapp.Strange || l.Token != "" {
			t.Errorf("%s: %q, %v", what, l.Token, err)
		}
		if at, _ := h.May(word); word == "" || len(at) > 0 {
			t.Errorf("%s: the login still opens %v", what, at)
		}
	}
}

func TestEachTroubleHasItsName(t *testing.T) {
	h := gitapptest.New(t)
	shop := h.Make("acme/shop")
	h.Make("acme/bank")
	a := made(t, h, "acme")
	h.Install(a.Slug, "acme/shop")
	s, err := service.Look(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	in := s.Installations[0].ID
	login := func(want gitapp.Why) {
		t.Helper()
		_, err := service.Login(t.Context(), a, in, shop, service.Agents(false))
		if gitapp.WhyNot(err) != want {
			t.Errorf("%q is said for %q: %v", gitapp.WhyNot(err), want, err)
		}
		if err != nil && (strings.Contains(err.Error(), "PRIVATE") || strings.Contains(err.Error(), "eyJ")) {
			t.Errorf("the error has a key: %v", err)
		}
	}
	login("")

	h.Suspend(a.Slug, true)
	login(gitapp.Suspended)
	if s, err := service.Look(t.Context(), a); err != nil || !s.Installations[0].Suspended {
		t.Errorf("%+v, %v", s, err)
	}
	h.Suspend(a.Slug, false)

	h.Rights(a.Slug, "issues", "read")
	login(gitapp.Waits)
	if s, err := service.Look(t.Context(), a); err != nil || !slices.Equal(s.Installations[0].Rights.Lacks(s.Rights), []string{"issues"}) {
		t.Errorf("%+v, %v", s, err)
	}
	h.Rights(a.Slug, "issues", "write")

	h.Install(a.Slug, "acme/bank")
	login(gitapp.NotReached)
	h.Install(a.Slug, "acme/shop")

	h.Silent(true)
	login(gitapp.Silent)
	h.Silent(false)

	// A clock that is wrong is put right with the time that GitHub says, and the login ends by ours.
	for _, off := range []time.Duration{40 * time.Minute, -40 * time.Minute} {
		h.Clock(off)
		if l, err := service.Login(t.Context(), a, in, shop, service.Agents(false)); err != nil || (service.Off(a)-off).Abs() > 2*time.Second || (time.Until(l.Ends)-time.Hour).Abs() > 5*time.Second {
			t.Errorf("%v off: %v, ends in %v, %v", off, service.Off(a), time.Until(l.Ends), err)
		}
	}
	h.Clock(0)
	login("")
	if service.Off(a) != 0 {
		t.Errorf("the clock is right, and is %v off", service.Off(a))
	}

	// After its limit GitHub is not asked again before the time that it says.
	until := time.Now().Add(2 * time.Second)
	h.Limit("", until)
	login(gitapp.Limit)
	h.Forget()
	login(gitapp.Limit)
	if n := h.Asked()["app"]; n != 0 {
		t.Errorf("it was asked %d times all the same", n)
	}
	time.Sleep(time.Until(until) + 1100*time.Millisecond)
	login("")

	h.Uninstall(a.Slug)
	login(gitapp.Away)
	h.Delete(a.Slug)
	if _, err := service.Look(t.Context(), a); gitapp.WhyNot(err) != gitapp.Gone {
		t.Errorf("deleted: %v", err)
	}
}
