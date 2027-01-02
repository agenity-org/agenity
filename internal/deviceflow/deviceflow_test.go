package deviceflow

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// service answers the questions for a token one after the other.
func service(t *testing.T, code string, answers ...string) (base string, asked *[]map[string]string) {
	t.Helper()
	second = time.Millisecond
	t.Cleanup(func() { second = time.Second })
	asked = &[]map[string]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q map[string]string
		_ = json.NewDecoder(r.Body).Decode(&q)
		if q["device_code"] == "none" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		*asked = append(*asked, q)
		if r.URL.Path == "/device/code" {
			_, _ = io.WriteString(w, code)
			return
		}
		now := answers[0]
		if len(answers) > 1 {
			answers = answers[1:]
		}
		switch now {
		case "broken":
			w.WriteHeader(http.StatusBadGateway)
		case "token":
			_, _ = io.WriteString(w, `{"access_token":" the-token ","token_type":"Bearer"}`)
		default:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"`+now+`"}`)
		}
	}))
	t.Cleanup(s.Close)
	return s.URL + "/device", asked
}

const good = `{"device_code":"d","user_code":"ABCD-EFGH","verification_uri":"https://grid.example/yes","verification_uri_complete":"https://grid.example/yes?code=ABCD-EFGH","expires_in":20000,"interval":1}`

func TestAPersonSaysYes(t *testing.T) {
	base, asked := service(t, good, "authorization_pending", "broken", "slow_down", "authorization_pending", "token")
	if err := Offered(t.Context(), nil, base); err != nil {
		t.Fatal(err)
	}
	g, err := Ask(t.Context(), nil, base, "ai")
	if err != nil {
		t.Fatal(err)
	}
	if g.Page != "https://grid.example/yes?code=ABCD-EFGH" || g.Code != "ABCD-EFGH" {
		t.Errorf("%+v", g)
	}
	if token, err := g.Wait(t.Context()); token != "the-token" || err != nil {
		t.Errorf("%q, %v", token, err)
	}
	if q := (*asked)[0]; q["client_name"] != "Agenity" || q["scope"] != "ai" {
		t.Errorf("it asked %v", q)
	}
	if q := (*asked)[1]; q["device_code"] != "d" || q["grant_type"] != "urn:ietf:params:oauth:grant-type:device_code" {
		t.Errorf("it asked %v", q)
	}
	if g.every != 7*time.Millisecond { // 1, doubled after the break, and 5 more as it was told
		t.Errorf("it asks every %s", g.every)
	}
}

func TestNobodySaysYes(t *testing.T) {
	for answer, want := range map[string]error{"access_denied": ErrNo, "expired_token": ErrLate} {
		base, _ := service(t, good, answer)
		g, err := Ask(t.Context(), nil, base, "ai")
		if err != nil {
			t.Fatal(err)
		}
		if token, err := g.Wait(t.Context()); token != "" || !errors.Is(err, want) {
			t.Errorf("%s: %q, %v", answer, token, err)
		}
	}
	base, _ := service(t, `{"device_code":"d","verification_uri":"https://grid.example/yes","expires_in":30,"interval":1}`, "authorization_pending")
	g, err := Ask(t.Context(), nil, base, "ai")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Wait(t.Context()); !errors.Is(err, ErrLate) {
		t.Errorf("when the time is over: %v", err)
	}
	g.Until = time.Now().Add(time.Hour)
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := g.Wait(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("when Agenity ends: %v", err)
	}
}

func TestAServiceThatDoesNotOfferIt(t *testing.T) {
	none := httptest.NewServer(http.NotFoundHandler())
	defer none.Close()
	if err := Offered(t.Context(), nil, none.URL+"/device"); !errors.Is(err, ErrNotOffered) {
		t.Error(err)
	}
	if _, err := Ask(t.Context(), nil, none.URL+"/device", "ai"); !errors.Is(err, ErrNotOffered) {
		t.Error(err)
	}
	if err := Offered(t.Context(), nil, "http://127.0.0.1:1/device"); !errors.Is(err, ErrSilent) {
		t.Error(err)
	}
}

// The browser of the person opens the page that the service names.
func TestThePageIsAWebPage(t *testing.T) {
	for _, page := range []string{"javascript:alert(1)", "http://grid.example/yes", "https://me@grid.example/yes", "file:///etc/passwd", "/yes", ""} {
		base, _ := service(t, `{"device_code":"d","verification_uri":"`+page+`"}`, "token")
		if g, err := Ask(t.Context(), nil, base, "ai"); err == nil {
			t.Errorf("it opens %q", g.Page)
		}
	}
}
