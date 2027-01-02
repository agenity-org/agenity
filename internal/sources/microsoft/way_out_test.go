package microsoft

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/wayout"
	"github.com/agenity-org/agenity/internal/wayout/wayouttest"
)

func aToken(context.Context, bool) (string, error) { return "a", nil }

// filesAt is a Graph that says of each file that it lies at address.
func filesAt(t *testing.T, address string) *Microsoft {
	t.Helper()
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, address, http.StatusFound)
	}))
	t.Cleanup(graph.Close)
	m, err := New(graph.URL+"/login", graph.URL+"/v1.0", "test")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Graph says where a file lies. The way out is asked for that only where Microsoft keeps files, and any other host is called
// directly, as ever: nobody has named it.
func TestTheWayOutIsAskedForHostsOfMicrosoftAlone(t *testing.T) {
	for host, asked := range map[string]bool{
		"house.sharepoint.com": true, "house-my.sharepoint.com": true, "b0mpua-by3301.files.1drv.com": true, "my.microsoftpersonalcontent.com": true,
		"house.sharepoint.us": true, "House.SharePoint.com": true,
		"anybody.example": false, "sharepoint.com.anybody.example": false,
	} {
		m, got := filesAt(t, "https://"+host+"/download?it=1"), wayouttest.Opens(t, "")
		if _, err := m.As(aToken).Open(t.Context(), sources.Ref{Drive: "d", ID: "1"}, 1e6); err == nil {
			t.Errorf("%s: it opens", host)
		}
		if all := got(); len(all) > 0 != asked {
			t.Errorf("%s: the way out is asked for %q", host, all)
		}
	}

	// A file that lies there comes.
	there := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" { // the token must not come here
			fmt.Fprint(w, "the minutes of Monday")
		}
	}))
	defer there.Close()
	m := filesAt(t, "https://house-my.sharepoint.com/download?it=1")
	by := there.Client().Transport.(*http.Transport).Clone()
	by.DialContext = (&net.Dialer{}).DialContext
	by.TLSClientConfig.ServerName = "example.com" // the certificate of httptest is for that
	m.HTTP.Transport = wayout.Around(by).For(Name, m.names)
	got := wayouttest.Opens(t, there.Listener.Addr().String())
	if content, err := m.As(aToken).Open(t.Context(), sources.Ref{Drive: "d", ID: "1"}, 1e6); err != nil || string(content) != "the minutes of Monday" || !slices.Equal(got(), []string{"microsoft house-my.sharepoint.com:443"}) {
		t.Errorf("a file at SharePoint: %q, %v, asked for %q", content, err, got())
	}

	// The service itself, at the addresses that it has without a word of anybody.
	m, err := New("", "", "test")
	if err != nil {
		t.Fatal(err)
	}
	got = wayouttest.Opens(t, "")
	_, _ = m.Code(t.Context(), sources.Ask{})
	_, _ = m.As(aToken).Drives(t.Context(), "")
	if all := got(); !slices.Equal(all, []string{"microsoft login.microsoftonline.com:443", "microsoft graph.microsoft.com:443"}) {
		t.Errorf("the service itself: %q", all)
	}
}
