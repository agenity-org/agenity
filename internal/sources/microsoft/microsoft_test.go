package microsoft

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/microsoft/standin"
)

const back = "http://localhost:9090/api/v1/sources/callback"

func service(t *testing.T) (*standin.Service, *Microsoft, sources.Ask) {
	t.Helper()
	s := standin.New("program")
	t.Cleanup(s.Close)
	s.Back = back
	m, err := New(s.Login(), s.Graph(), "test")
	if err != nil {
		t.Fatal(err)
	}
	return s, m, sources.Ask{Registration: sources.Registration{Client: "program"}}
}

// signedIn is a source as a person sees it who has signed in in their browser.
func signedIn(t *testing.T, s *standin.Service, m *Microsoft, a sources.Ask, person string) (sources.Source, *sources.Grant) {
	t.Helper()
	at, err := s.Signs(m.Browser(a, back, "state", "verifier"), person)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(at)
	g, err := m.Redeem(t.Context(), a, back, u.Query().Get("code"), "verifier")
	if err != nil {
		t.Fatalf("%v, after %s", err, at)
	}
	return m.As(func(context.Context, bool) (string, error) { return g.Access, nil }), g
}

func TestSignInInTheBrowser(t *testing.T) {
	s, m, a := service(t)
	s.Drive("d", "OneDrive", "mira", "")
	_, g := signedIn(t, s, m, a, "mira")
	if g.Account.Name != "mira@example.com" || g.Account.Key != "house/id-mira" {
		t.Errorf("the account is %+v", g.Account)
	}
	again, err := m.Renew(t.Context(), a, g.Renewal)
	if err != nil || again.Renewal == g.Renewal || again.Access == g.Access {
		t.Errorf("a renewed sign-in is a new pair: %v", err)
	}
	at, _ := s.Signs(m.Browser(a, back, "state", "verifier"), "mira")
	u, _ := url.Parse(at)
	if u.Query().Get("state") != "state" {
		t.Errorf("the state did not come back: %s", at)
	}
	if _, err := m.Redeem(t.Context(), a, back, u.Query().Get("code"), "of somebody else"); StateOf(err) != sources.SignedOut {
		t.Errorf("a code without its verifier: %v", err)
	}
	s.Out("mira", true)
	if _, err := m.Renew(t.Context(), a, again.Renewal); StateOf(err) != sources.SignedOut {
		t.Errorf("after a new password: %v", err)
	}
	if text := g.String() + " " + strings.TrimSpace(StateOf(err)); strings.Contains(text, g.Access) || strings.Contains(text, g.Renewal) {
		t.Error("a sign-in that is printed shows its token")
	}
}

func StateOf(err error) string { return sources.StateOf(err) }

func TestTheSmallestRightIsAskedFor(t *testing.T) {
	a := sources.Ask{Registration: sources.Registration{Client: "program"}}
	for want, a := range map[string]sources.Ask{
		"openid profile offline_access Files.Read":                {Registration: a.Registration},
		"openid profile offline_access Files.Read Sites.Selected": {Registration: a.Registration, Sites: true},
		"openid profile offline_access Files.Read Sites.Read.All": {Registration: sources.Registration{Client: "program", All: true}, Sites: true},
	} {
		if got := scopes(a); got != want {
			t.Errorf("%+v asks for %q", a, got)
		}
	}
}

func TestSignInWithACode(t *testing.T) {
	s, m, a := service(t)
	s.Drive("d", "OneDrive", "mira", "")
	for person, want := range map[string]string{"mira": "", "": sources.Refused} {
		c, err := m.Code(t.Context(), a)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.Poll(t.Context(), a, c); !errors.Is(err, sources.ErrNotYet) {
			t.Fatalf("before anybody has entered it: %v", err)
		}
		s.Entered(c.User, person)
		g, err := m.Poll(t.Context(), a, c)
		switch {
		case want == "" && (err != nil || g.Account.Name != "mira@example.com"):
			t.Errorf("after mira has entered it: %v", err)
		case want != "" && StateOf(err) != want:
			t.Errorf("after a no: %v", err)
		}
		c.Ends = time.Now().Add(-time.Second)
		if _, err := m.Poll(t.Context(), a, c); !errors.Is(err, sources.ErrLate) {
			t.Errorf("a code that is too old: %v", err)
		}
	}
	a.Client = "a wrong one"
	if _, err := m.Code(t.Context(), a); StateOf(err) != sources.Registered {
		t.Errorf("a program that nobody registered: %v", err)
	}
}

// The words with which the browser comes back, and what they mean for a person.
func TestWhatTheSignInSays(t *testing.T) {
	for _, c := range []struct{ code, says, want string }{
		{"access_denied", "AADSTS65004: User declined to consent.", sources.Refused},
		{"access_denied", "AADSTS90094: The grant requires admin permission.", sources.Admin},
		{"consent_required", "", sources.Admin},
		{"invalid_request", "AADSTS50011: The redirect URI does not match.", sources.Registered},
		{"unauthorized_client", "AADSTS700016: Application not found.", sources.Registered},
		{"interaction_required", "", sources.SignedOut},
		{"temporarily_unavailable", "", sources.Silent},
	} {
		if got := StateOf(Said(c.code, c.says)); got != c.want {
			t.Errorf("%s, %s is %q and not %q", c.code, c.says, got, c.want)
		}
	}
}

func TestAFileComesWithoutTheToken(t *testing.T) {
	s, m, a := service(t)
	s.Drive("d", "OneDrive", "mira", "")
	s.Put("d", "1", "", "plan.md", "# The plan")
	of, _ := signedIn(t, s, m, a, "mira")
	content, err := of.Open(t.Context(), sources.Ref{Drive: "d", ID: "1"}, 100)
	if err != nil || string(content) != "# The plan" {
		t.Fatalf("%q, %v", content, err)
	}
	if s.Count("leak") != 0 {
		t.Error("the address of the file got the token")
	}
	if _, err := of.Open(t.Context(), sources.Ref{Drive: "d", ID: "1"}, 5); !errors.Is(err, sources.ErrLarge) {
		t.Errorf("a file that is longer than what is wanted: %v", err)
	}
	if _, err := of.Open(t.Context(), sources.Ref{Drive: "d", ID: "9"}, 5); StateOf(err) != sources.Vanished {
		t.Errorf("a file that is not there: %v", err)
	}
}

// What Microsoft says of one file, and what that means: only a no to the token itself ends the sign-in.
func TestAFileThatDoesNotOpen(t *testing.T) {
	for _, c := range []struct {
		at, code int
		want     string
	}{
		{0, 400, sources.Silent}, {0, 401, sources.SignedOut}, {0, 403, sources.Admin}, {0, 404, sources.Vanished}, {0, 423, sources.Silent}, {0, 500, sources.Silent}, {0, 507, sources.Silent},
		{1, 400, sources.Silent}, {1, 401, sources.Silent}, {1, 403, sources.Silent}, {1, 404, sources.Silent}, {1, 410, sources.Silent}, {1, 500, sources.Silent},
	} {
		at := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c.at == 1 && strings.HasSuffix(r.URL.Path, "/content") {
				http.Redirect(w, r, "/there", http.StatusFound)
				return
			}
			w.WriteHeader(c.code)
		}))
		m, err := New(at.URL+"/login", at.URL+"/v1.0", "test")
		if err != nil {
			t.Fatal(err)
		}
		_, err = m.As(func(context.Context, bool) (string, error) { return "a", nil }).Open(t.Context(), sources.Ref{Drive: "d", ID: "1"}, 1e6)
		if is := StateOf(err); is != c.want {
			t.Errorf("%d from address %d is %q, want %q: %v", c.code, c.at, is, c.want, err)
		}
		at.Close()
	}
}

func TestOnlyAYesIsAYes(t *testing.T) {
	s, m, a := service(t)
	s.Drive("d", "OneDrive", "mira", "")
	s.Put("d", "open", "", "a.md", "a")
	s.Put("d", "closed", "", "b.md", "b", "somebody else")
	s.Put("d", "deleted", "", "c.md", "c")
	s.Delete("d", "deleted")
	of, _ := signedIn(t, s, m, a, "mira")
	may, err := of.MayRead(t.Context(), []sources.Ref{{Drive: "d", ID: "closed"}, {Drive: "d", ID: "open"}, {Drive: "d", ID: "deleted"}, {Drive: "other", ID: "open"}})
	if err != nil || len(may) != 4 || may[0] || !may[1] || may[2] || may[3] {
		t.Errorf("%v, %v", may, err)
	}
	if s.Count("batch") != 1 {
		t.Error("four questions are one request")
	}
	s.Dead(true)
	if may, err := of.MayRead(t.Context(), []sources.Ref{{Drive: "d", ID: "open"}}); err == nil || may != nil {
		t.Errorf("no answer is no: %v, %v", may, err)
	}
}

func TestAfterA429NothingIsAsked(t *testing.T) {
	s, m, a := service(t)
	s.Drive("d", "OneDrive", "mira", "")
	of, _ := signedIn(t, s, m, a, "mira")
	now := time.Now()
	m.now = func() time.Time { return now }
	s.Busy(2*time.Minute, time.Hour)
	for range 3 {
		_, err := of.Changes(t.Context(), "d", nil, "")
		if is := (*sources.Trouble)(nil); !errors.As(err, &is) || is.State != sources.Busy || !is.Until.Equal(now.Add(2*time.Minute)) {
			t.Fatalf("it asked to wait for two minutes: %v", err)
		}
		if _, err := of.MayRead(t.Context(), []sources.Ref{{Drive: "d", ID: "1"}}); StateOf(err) != sources.Busy {
			t.Fatalf("a question for a right waits too: %v", err)
		}
	}
	if s.Rude != 0 {
		t.Errorf("%d requests came while it had asked to wait", s.Rude)
	}
	s.Busy(0, -time.Second)
	now = now.Add(2 * time.Minute)
	if _, err := of.Changes(t.Context(), "d", nil, ""); err != nil {
		t.Errorf("after the time it goes on: %v", err)
	}
}

func TestThePagesOfTheFeed(t *testing.T) {
	s, m, a := service(t)
	s.Drive("d", "OneDrive", "mira", "")
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		s.Put("d", id, "", id+".md", id)
	}
	of, _ := signedIn(t, s, m, a, "mira")
	all := func(mark string) (last map[string]sources.Item, end string, again int) {
		last = map[string]sources.Item{}
		for {
			c, err := of.Changes(t.Context(), "d", nil, mark)
			if err != nil {
				t.Fatal(err)
			}
			if c.Again {
				again++
				clear(last)
			}
			for _, i := range c.Items {
				last[i.ID] = i
			}
			if c.Mark != "" {
				return last, c.Mark, again
			}
			mark = c.Next
		}
	}
	there, mark, _ := all("")
	if len(there) != 6 || there["5"].Name != "5.md" || !there["d-top"].Top || there["1"].Parent != "d-top" || there["1"].Sum == "" || there["1"].Sum == there["2"].Sum {
		t.Fatalf("a complete round has %+v", there)
	}
	s.Delete("d", "2")
	if changed, _, _ := all(mark); len(changed) != 1 || !changed["2"].Gone {
		t.Errorf("one was deleted: %+v", changed)
	}
	s.Forget("d")
	if there, _, again := all(mark); again != 1 || len(there) != 5 {
		t.Errorf("a mark that is too old begins anew: %d times, %d items", again, len(there))
	}
	asked := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	defer other.Close()
	if _, err := of.Changes(t.Context(), "d", nil, other.URL+"/v1.0/next"); err == nil || asked {
		t.Error("a next page at another host gets the token")
	}
}

func TestSitesThatAreNotOpen(t *testing.T) {
	s, m, a := service(t)
	s.Drive("d", "Contracts", "", "/sites/legal")
	s.Drive("o", "OneDrive", "mira", "")
	a.Sites = true
	at, err := s.Signs(m.Browser(a, back, "state", "v"), "mira")
	if err != nil || !strings.Contains(at, "AADSTS90094") {
		t.Fatalf("before an administrator has allowed it: %s, %v", at, err)
	}
	s.Allow()
	of, _ := signedIn(t, s, m, a, "mira")
	const page = "https://house.example.com/sites/legal/Contracts/Forms/AllItems.aspx?id=1"
	if _, err := of.Drives(t.Context(), page); StateOf(err) != sources.Admin {
		t.Errorf("a site that nobody has opened for this program: %v", err)
	}
	s.Allow("/sites/legal")
	if all, err := of.Drives(t.Context(), page); err != nil || len(all) != 1 || all[0].ID != "d" || all[0].Own {
		t.Errorf("%+v, %v", all, err)
	}
	if _, err := of.Drives(t.Context(), "https://house.example.com/sites/nowhere"); StateOf(err) != sources.Vanished {
		t.Errorf("a site that is not there: %v", err)
	}
}

func TestAnAddressWithoutTLS(t *testing.T) {
	for at, good := range map[string]bool{"http://localhost:1": true, "http://127.0.0.1:1": true, "https://login.example.com": true, "http://login.example.com": false, "ftp://localhost": false} {
		if _, err := New(at, "", "test"); (err == nil) != good {
			t.Errorf("%s: %v", at, err)
		}
	}
	m, _ := New("", "", "test")
	if m.HTTP.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Error("it follows an address with the token")
	}
}
