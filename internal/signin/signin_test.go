package signin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/auth/signintest"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/vault"
)

const home = "https://agents.example"

// place is an Agenity with a service beside it.
type place struct {
	t      *testing.T
	dir    string
	there  *signintest.Service
	people *people.People
	vault  *vault.Vault
	k      *Keeper

	mu    sync.Mutex
	notes []string
	heard map[string][]string // in which groups somebody is
}

func begin(t *testing.T) *place {
	t.Helper()
	p := &place{t: t, dir: t.TempDir(), heard: map[string][]string{}}
	var there *signintest.Service
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { there.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	there = signintest.New(srv.URL)
	p.there = there
	there.Has(signintest.User{ID: "u-grace", Name: "Grace", Mail: "grace@example.org", Groups: []string{"staff"}})
	there.Has(signintest.User{ID: "u-ada", Name: "Ada", Mail: "ada@example.org", Groups: []string{"makers"}})
	p.starts()
	return p
}

func (p *place) must(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
}

// starts is a start of the program on the folder.
func (p *place) starts() {
	p.t.Helper()
	var err error
	p.vault, err = vault.Open(filepath.Join(p.dir, "vault.json"))
	p.must(err)
	p.people, err = people.Open(p.dir, "")
	p.must(err)
	p.k, err = Open(Options{Dir: p.dir, Home: home, People: p.people, Vault: p.vault,
		Heard: func(person string, who *auth.Identity) error {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.heard[person] = who.Groups
			return nil
		},
		Notes: func(person, did string) {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.notes = append(p.notes, person+" "+did)
		},
	})
	p.must(err)
	p.t.Cleanup(p.k.Close)
}

func (p *place) service() Service {
	return Service{Connector: "openid-connect", Name: "Our sign-in", Issuer: p.there.URL, Client: signintest.Client}
}

// back is what the browser of somebody brings back who signs in there.
func (p *place) back(address, who string) url.Values {
	p.t.Helper()
	u, err := url.Parse(address)
	p.must(err)
	return url.Values{"state": {u.Query().Get("state")}, "code": {p.there.Code(who, u.Query())}}
}

// connects lets the first person try the service, and use it.
func (p *place) connects(anybody bool) {
	p.t.Helper()
	address, carries, err := p.k.Tries(p.t.Context(), p.service(), signintest.Secret)
	p.must(err)
	if how, _ := p.k.Returns(p.t.Context(), carries, p.back(address, "u-grace")); how != Tried {
		p.t.Fatal(how)
	}
	is, _ := p.k.Trial()
	_, err = p.k.Uses(is.ID, anybody)
	p.must(err)
}

func (p *place) signsIn(who string) (how, token, person string) {
	p.t.Helper()
	address, carries, err := p.k.Begin(p.t.Context())
	p.must(err)
	how, waits := p.k.Returns(p.t.Context(), carries, p.back(address, who))
	if waits == "" {
		return how, "", ""
	}
	token, person, err = p.k.Takes(waits, "Firefox on Linux")
	p.must(err)
	return how, token, person
}

func (p *place) keys() int { return len(p.vault.ListByProvider(vault.SignInKey)) }

// soon waits until something is so that happens beside the test.
func soon(t *testing.T, what string, so func() bool) {
	t.Helper()
	for end := time.Now().Add(time.Minute); !so(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(what)
		}
	}
}

func TestNobodyComesInByAServiceThatNobodyHasTried(t *testing.T) {
	p := begin(t)
	if _, _, err := p.k.Begin(t.Context()); !errors.Is(err, ErrNone) {
		t.Errorf("nothing is connected: %v", err)
	}
	if _, err := p.k.Uses("", true); !errors.Is(err, ErrTrial) {
		t.Errorf("used without a trial: %v", err)
	}
	address, carries, err := p.k.Tries(t.Context(), p.service(), signintest.Secret)
	p.must(err)
	is, _ := p.k.Trial()
	if _, err := p.k.Uses(is.ID, true); !errors.Is(err, ErrTrial) || is.Done {
		t.Errorf("used before they have come back: %v", err)
	}
	if how, waits := p.k.Returns(t.Context(), carries, p.back(address, "u-grace")); how != Tried || waits != "" {
		t.Fatalf("%q, and a session: %q", how, waits)
	}
	if is, _ = p.k.Trial(); !is.Done || is.No != "" || is.Name != "Grace" || is.Mail != "grace@example.org" || !is.MailChecked || !slices.Equal(is.Groups, []string{"staff"}) || !is.Renews {
		t.Errorf("the result: %+v", is)
	}
	if _, in := p.k.Now(); in || p.people.SignsIn("") {
		t.Error("it is in use, and nobody has said so")
	}
	if _, err := p.k.Uses("another", true); !errors.Is(err, ErrTrial) {
		t.Errorf("the yes to another trial: %v", err)
	}
	if _, err := p.k.Uses(is.ID, false); err != nil {
		t.Fatal(err)
	}
	if !p.people.SignsIn("") || p.people.NameOf(p.people.First()) != "Grace" || !slices.Equal(p.heard[p.people.First()], []string{"staff"}) {
		t.Errorf("the first person signs in with it: %v", p.heard)
	}
	if _, err := p.k.Uses(is.ID, true); !errors.Is(err, ErrTrial) {
		t.Errorf("one yes counts twice: %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(p.dir, file))
	if strings.Contains(string(b), signintest.Secret) || p.keys() != 1 {
		t.Errorf("the secret stands in the file, %d keys: %s", p.keys(), b)
	}
}

func TestATrialThatFailsSaysWhyAndChangesNothing(t *testing.T) {
	p := begin(t)
	p.connects(true)
	before, _ := p.k.Now()
	address, carries, err := p.k.Tries(t.Context(), p.service(), "a-wrong-secret-9")
	p.must(err)
	if how, _ := p.k.Returns(t.Context(), carries, p.back(address, "u-grace")); how != Tried {
		t.Fatal(how)
	}
	is, _ := p.k.Trial()
	if !is.Done || is.No == "" || strings.Contains(is.No, "a-wrong-secret") || strings.Contains(is.No, "http") {
		t.Errorf("%+v", is)
	}
	if _, err := p.k.Uses(is.ID, true); !errors.Is(err, ErrTrial) {
		t.Errorf("%v", err)
	}
	if now, in := p.k.Now(); !in || now.Secret != before.Secret || p.keys() != 1 {
		t.Errorf("%+v", now)
	}
	if how, _, _ := p.signsIn("u-ada"); how != Came {
		t.Errorf("the one in use goes on: %q", how)
	}
}

func TestOnlyTheBrowserThatBeganComesIn(t *testing.T) {
	p := begin(t)
	p.connects(true)
	address, carries, err := p.k.Begin(t.Context())
	p.must(err)
	_, other, err := p.k.Begin(t.Context())
	p.must(err)
	q := p.back(address, "u-ada")
	for what, shows := range map[string]string{"nothing": "", "what another browser has": other, "something of their own": "e30", "a changed one": carries[:len(carries)-2] + "AA"} {
		if how, waits := p.k.Returns(t.Context(), shows, q); how != Again || waits != "" {
			t.Errorf("it shows %s: %q", what, how)
		}
	}
	if len(p.people.List()) != 1 {
		t.Error("somebody has come in")
	}
	if how, _ := p.k.Returns(t.Context(), carries, url.Values{"state": q["state"], "error": {"access_denied"}}); how != Refused {
		t.Errorf("they have said no: %q", how)
	}
	// What waits for the page is given once.
	how, waits := p.k.Returns(t.Context(), carries, q)
	if how != Came {
		t.Fatal(how)
	}
	token, person, err := p.k.Takes(waits, "")
	p.must(err)
	if v, ok := p.people.BySession(token); !ok || v.Person != person {
		t.Errorf("%+v", v)
	}
	if _, _, err := p.k.Takes(waits, ""); !errors.Is(err, ErrWaits) {
		t.Errorf("taken twice: %v", err)
	}
	// Too late, and after a restart.
	address, carries, err = p.k.Begin(t.Context())
	p.must(err)
	q = p.back(address, "u-ada")
	p.k.now = func() time.Time { return time.Now().Add(BeginLasts + time.Second) }
	if how, _ := p.k.Returns(t.Context(), carries, q); how != Again {
		t.Errorf("too late: %q", how)
	}
	p.starts()
	if how, _ := p.k.Returns(t.Context(), carries, q); how != Again {
		t.Errorf("after a restart: %q", how)
	}
	// One that began with a service that is not in use any more.
	address, carries, err = p.k.Begin(t.Context())
	p.must(err)
	p.must(p.k.Ends(p.stands()))
	if how, _ := p.k.Returns(t.Context(), carries, p.back(address, "u-ada")); how != Again {
		t.Errorf("the service was taken away meanwhile: %q", how)
	}
}

func TestWhoeverIsNotKnownStaysOutWhereTheDoorIsClosed(t *testing.T) {
	p := begin(t)
	p.connects(false)
	if how, _, _ := p.signsIn("u-ada"); how != Unknown || len(p.people.List()) != 1 {
		t.Errorf("nobody has added them: %q", how)
	}
	one, err := p.people.Prepare("Ada", "ada@example.org")
	p.must(err)
	p.there.Has(signintest.User{ID: "u-eve", Name: "Eve", Mail: "ada@example.org", Unchecked: true})
	if how, _, _ := p.signsIn("u-eve"); how != Unknown {
		t.Errorf("the service does not say that the address is theirs: %q", how)
	}
	how, token, person := p.signsIn("u-ada")
	if how != Came || person != one.ID || !slices.Equal(p.heard[person], []string{"makers"}) {
		t.Errorf("who was added: %q %q", how, person)
	}
	p.must(p.people.TakeOut(person))
	if _, in := p.people.BySession(token); in {
		t.Error("taken out, and in")
	}
	if how, _, _ := p.signsIn("u-ada"); how != Out {
		t.Errorf("taken out: %q", how)
	}
	p.must(p.k.Opens(p.stands(), true))
	if how, _, _ := p.signsIn("u-eve"); how != Came {
		t.Errorf("the door is open: %q", how)
	}
	if how, _, _ := p.signsIn("u-ada"); how != Out {
		t.Errorf("the door is open, and they were taken out: %q", how)
	}
}

func TestASignInGoesOnOnlyAsLongAsTheServiceSaysSo(t *testing.T) {
	p := begin(t)
	p.there.Set(func(s *signintest.Service) { s.Lasts = time.Hour })
	p.connects(true)
	_, token, person := p.signsIn("u-ada")
	v, _ := p.people.BySession(token)
	asked := func() (n int) {
		p.there.Set(func(s *signintest.Service) { n = s.Asked["refresh_token"] })
		return n
	}
	p.must(p.k.GoesOn(token))
	if asked() != 0 {
		t.Error("it was asked at once")
	}
	later := func(d time.Duration) { p.k.now = func() time.Time { return time.Now().Add(d) } }

	// A quarter of an hour later it is asked for all who wait.
	later(auth.RenewAtLatest + time.Second)
	p.there.Has(signintest.User{ID: "u-ada", Name: "Ada King", Mail: "ada@example.org", Groups: []string{"makers", "staff"}})
	var all sync.WaitGroup
	for range 20 {
		all.Go(func() {
			if err := p.k.GoesOn(token); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if n := asked(); n < 1 || p.people.NameOf(person) != "Ada King" || !slices.Equal(p.heard[person], []string{"makers", "staff"}) {
		t.Errorf("asked %d times, %q is in %v", n, p.people.NameOf(person), p.heard[person])
	}

	// It is away: what it has said counts as long as it has said, and not longer.
	p.there.Set(func(s *signintest.Service) { s.Away = true })
	later(2*auth.RenewAtLatest + time.Minute)
	p.must(p.k.GoesOn(token))
	later(time.Hour + time.Minute)
	if err := p.k.GoesOn(token); !errors.Is(err, ErrAway) {
		t.Errorf("it is away, and its word is over: %v", err)
	}
	p.there.Set(func(s *signintest.Service) { s.Away = false })
	if err := p.k.GoesOn(token); !errors.Is(err, ErrAway) {
		t.Errorf("it is asked again at once: %v", err)
	}
	later(time.Hour + 2*time.Minute)
	p.must(p.k.GoesOn(token))
	if _, in := p.people.BySession(token); !in {
		t.Error("it has said yes, and they are out")
	}

	// It says no: they are out, and what they have open ends. Nothing is left to ask with.
	p.there.Loses("u-ada")
	later(time.Hour + 20*time.Minute)
	p.must(p.k.GoesOn(token))
	if _, in := p.people.BySession(token); in || v.Over.Err() == nil {
		t.Errorf("the service says no: in %v, open %v", in, v.Over.Err())
	}
	soon(t, "its key is still there", func() bool { return p.keys() == 1 })
	if last := p.notes[len(p.notes)-1]; !strings.HasPrefix(last, person+" was signed out") {
		t.Errorf("nobody can read why: %q", last)
	}
	if how, _, _ := p.signsIn("u-ada"); how == Came {
		t.Error("they come in again")
	}
}

// One session is over and another one goes on: then the service has not said no to the person, and their phones go on.
func TestWhenOneOfTwoSessionsIsOver(t *testing.T) {
	p := begin(t)
	p.connects(true)
	_, one, person := p.signsIn("u-ada")
	_, other, _ := p.signsIn("u-ada")
	before, _ := p.people.Get(person)
	asked := func() (n int) {
		p.there.Set(func(s *signintest.Service) { n = s.Asked["refresh_token"] })
		return n
	}
	s, _ := p.people.Serviced(one)
	p.must(p.vault.Delete(s.Key)) // with nothing to ask with the service says no
	p.k.now = func() time.Time { return time.Now().Add(auth.RenewAtLatest + time.Second) }
	p.must(p.k.GoesOn(one))
	if _, in := p.people.BySession(one); in {
		t.Error("it goes on")
	}
	soon(t, "the service is asked about the other one", func() bool { return asked() > 0 })
	p.k.Close()
	if is, _ := p.people.Get(person); !is.Checked.After(before.Checked) {
		t.Errorf("the service has said yes at %v, and it is %v", before.Checked, is.Checked)
	}
	if _, in := p.people.BySession(other); !in {
		t.Error("the other one is over too")
	}
}

func TestWhatIsOpenEndsWhenTheServiceSaysNo(t *testing.T) {
	p := begin(t)
	p.there.Set(func(s *signintest.Service) { s.Lasts = 3 * time.Second })
	p.connects(true)
	_, token, _ := p.signsIn("u-ada")
	v, _ := p.people.BySession(token)
	done := p.k.Watches(v.Session)
	defer done()
	soon(t, "nobody asks the service while something is open", func() (so bool) {
		p.there.Set(func(s *signintest.Service) { so = s.Asked["refresh_token"] >= 2 })
		return so
	})
	if v.Over.Err() != nil {
		t.Error("the service has said that it goes on, and it has ended")
	}
	p.there.Loses("u-ada")
	select {
	case <-v.Over.Done():
	case <-time.After(time.Minute):
		t.Error("the service says no, and it goes on")
	}
}

func TestAServiceThatCannotBeAskedAgain(t *testing.T) {
	p := begin(t)
	p.there.Set(func(s *signintest.Service) { s.NoRefresh, s.Lasts = true, time.Hour })
	p.connects(true)
	if s, _ := p.k.Now(); s.Renews {
		t.Error("the page would say that it is asked again")
	}
	_, token, _ := p.signsIn("u-ada")
	s, _ := p.people.Serviced(token)
	if s.Key != "" || time.Until(s.Until) > time.Hour || time.Until(s.Until) < 50*time.Minute {
		t.Errorf("%+v", s)
	}
	p.must(p.k.GoesOn(token))
}

func TestItIsTheSameAfterARestart(t *testing.T) {
	p := begin(t)
	p.connects(true)
	_, token, person := p.signsIn("u-ada")
	if _, err := p.vault.Set("", vault.SignInKey, "", "", "of a session that is gone"); err != nil || p.keys() != 3 {
		t.Fatal(err, p.keys())
	}
	p.starts()
	if p.keys() != 2 {
		t.Errorf("%d keys: those without a session are destroyed", p.keys())
	}
	if v, in := p.people.BySession(token); !in || v.Person != person {
		t.Error("they are out after a restart")
	}
	p.k.now = func() time.Time { return time.Now().Add(4*time.Minute + 30*time.Second) }
	p.must(p.k.GoesOn(token))
	if how, _, again := p.signsIn("u-ada"); how != Came || again != person {
		t.Errorf("%q %q", how, again)
	}
	// Taken away: everybody who came in by it is out, and nothing is left of it.
	p.must(p.k.Ends(p.stands()))
	if _, in := p.people.BySession(token); in {
		t.Error("it is taken away, and they are in")
	}
	soon(t, "its keys are still there", func() bool { return p.keys() == 0 })
	if _, err := os.Stat(filepath.Join(p.dir, file)); err == nil {
		t.Error("the file is still there")
	}
	if code, _, err := p.people.Invite(person, ""); err != nil {
		t.Error("nobody can let them in again:", err)
	} else if _, who, err := p.people.ComeIn(code, "", ""); err != nil || who != person {
		t.Error(who, err)
	}
}

func TestWhoeverIsHereComesInByTheServiceFromThenOn(t *testing.T) {
	p := begin(t)
	code, _, err := p.people.Invite("", "")
	p.must(err)
	link, person, err := p.people.ComeIn(code, "Ada", "")
	p.must(err)
	p.connects(false)
	address, carries, err := p.k.Joins(t.Context(), person)
	p.must(err)
	how, waits := p.k.Returns(t.Context(), carries, p.back(address, "u-ada"))
	if how != Joined {
		t.Fatal(how)
	}
	token, who, err := p.k.Takes(waits, "")
	p.must(err)
	if _, in := p.people.BySession(link); in || who != person {
		t.Errorf("the link of before lets them in: %v, they are %q", in, who)
	}
	if v, in := p.people.BySession(token); !in || v.Person != person {
		t.Error("they are out")
	}
	// The first person joins them: then it is one person, and that is the first.
	address, carries, err = p.k.Joins(t.Context(), p.people.First())
	p.must(err)
	how, waits = p.k.Returns(t.Context(), carries, p.back(address, "u-ada"))
	if _, who, err = p.k.Takes(waits, ""); how != Joined || err != nil || who != p.people.First() {
		t.Errorf("%q %q %v", how, who, err)
	}
}

func TestTheAddressToComeBackToIsItsOwn(t *testing.T) {
	p := begin(t)
	p.connects(true)
	address, _, err := p.k.Begin(t.Context())
	p.must(err)
	u, _ := url.Parse(address)
	if got := u.Query().Get("redirect_uri"); got != home+Back {
		t.Errorf("%q", got)
	}
	p.k.o.Home = ""
	if _, _, err := p.k.Tries(t.Context(), p.service(), ""); !errors.Is(err, ErrHome) {
		t.Errorf("it does not know where it is: %v", err)
	}
}
