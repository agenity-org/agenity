package signin

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/agenity-org/agenity/internal/auth/signintest"
)

// Somebody new is on the way back, and the service has not answered for them yet. What a person here decides meanwhile counts for them:
// whoever is told that the door is shut finds nobody in afterwards who has come by it.
func TestWhatIsDecidedMeanwhileCounts(t *testing.T) {
	for what, one := range map[string]struct {
		does func(p *place, key string)
		how  string
	}{
		"nothing":                   {func(*place, string) {}, Came},
		"only whom I add":           {func(p *place, _ string) { p.must(p.k.Opens(p.stands(), false)) }, Unknown},
		"the service has sent some": {func(p *place, key string) { p.must(p.sends(key, "u-eve")) }, Unknown},
		"it is taken away":          {func(p *place, _ string) { p.must(p.k.Ends(p.stands())) }, Again},
		"another one is in use":     {func(p *place, _ string) { p.usesAgain(p.pushing(), true) }, Again},
	} {
		t.Run(what, func(t *testing.T) {
			p := begin(t)
			asked, goes := make(chan struct{}), make(chan struct{})
			var waits atomic.Bool // the next call does
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if waits.CompareAndSwap(true, false) {
					close(asked)
					<-goes
				}
				p.there.ServeHTTP(w, r)
			}))
			defer srv.Close()
			p.there.Set(func(s *signintest.Service) { s.Gives = srv.URL + "/token" })
			p.usesAgain(p.pushing(), true)
			key, err := p.k.Pushes(p.stands())
			p.must(err)
			address, carries, err := p.k.Begin(t.Context())
			p.must(err)
			back := p.back(address, "u-ada")
			waits.Store(true)
			how := make(chan string, 1)
			go func() {
				is, _ := p.k.Returns(t.Context(), carries, back)
				how <- is
			}()
			<-asked
			one.does(p, key)
			close(goes)
			if is := <-how; is != one.how {
				t.Errorf("they hear %q, want %q", is, one.how)
			}
		})
	}
}
