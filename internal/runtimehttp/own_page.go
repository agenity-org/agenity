package runtimehttp

import (
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/signedin"
	"github.com/agenity-org/agenity/internal/signin"
)

// ownPageOnly is in front of all routes: from a browser only Agenity's own page uses
// them, and no other page shows it inside itself.
//
// A browser sends what every open page asks for, so the cookie of a sign-in gate or
// the person's own machine does not say who wants it. The browser does, and a page
// cannot change that: in Sec-Fetch-Site, or in Origin for a WebSocket and for plain
// http to another machine. A page on another port or subdomain is a foreign one too.
// Programs that are no browser send neither, and pass.
//
// asksNobody is true without the sign-in token: in the mode "none", and in the mode "oidc", where the
// browser is signed in by the cookie of the gate, whichever page asks.
func ownPageOnly(next http.Handler, asksNobody bool, terminal io.Writer) http.Handler {
	var mu sync.Mutex
	told := map[string]time.Time{} // when the terminal last said it about a page
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Agenity shows no page of its own in a frame either. The only frame in its page has what
		// an agent made (web/src/lib/preview.js): its text is given to it, and it goes to no address.
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'; frame-src about:")
		w.Header().Set("X-Frame-Options", "DENY") // for browsers that do not know the first
		why := refusal(r, asksNobody)
		if why == "" {
			if asksNobody && r.Header.Get("X-Agenity-Page") != "" && !hasHTTPSCookie(r) {
				http.SetCookie(w, &http.Cookie{Name: httpsCookie, Value: "1", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			}
			next.ServeHTTP(w, r)
			return
		}
		// A page can ask without end. It gets one line a minute, and does not hide
		// the line about the page of a person whose proxy is not set up right.
		page := r.Header.Get("Origin")
		mu.Lock()
		maps.DeleteFunc(told, func(_ string, at time.Time) bool { return time.Since(at) >= time.Minute })
		if _, lately := told[page]; !lately && len(told) < 10 {
			told[page] = time.Now()
			fmt.Fprintln(terminal, "warning: "+why)
		}
		mu.Unlock()
		writeJSON(w, http.StatusForbidden, map[string]any{"error": why})
	})
}

// refusal says why a request is refused, and what a person can do about it. It is
// empty for one that is not.
func refusal(r *http.Request, asksNobody bool) string {
	origin := r.Header.Get("Origin")
	switch {
	case onlyShowsThePage(r):
		return ""
	case forForeignPage(r):
		page := "another page"
		if origin != "" {
			page = fmt.Sprintf("a page at %.200q", origin)
		}
		return fmt.Sprintf("refused: a browser asked for %s, and the address here is %.200q (X-Forwarded-Host %.200q). "+
			"If that page is Agenity's own, the proxy in front of Agenity must pass on the address in the browser, in the header Host or X-Forwarded-Host. "+
			"If you do not know that page, another website tried to use this Agenity.",
			page, r.Host, r.Header.Get("X-Forwarded-Host"))
	case asksNobody && nameProvesNothing(r) && strings.HasPrefix(origin, "https:"):
		return fmt.Sprintf("refused: a browser asked for a page at %.200q. Nothing shows that this request came over https too, and here no page has to show the sign-in token (AGENITY_AUTH_MODE is none or oidc). "+
			"If that page is Agenity's own, load it again, and let the browser keep its cookies.", origin)
	case asksNobody && nameProvesNothing(r):
		return fmt.Sprintf("refused: a browser asked for a page at %.200q. Over plain http that name does not show that the page is Agenity's own, and here no page has to show the sign-in token (AGENITY_AUTH_MODE is none or oidc). "+
			"Open the dashboard over https, or at the IP address, or use the sign-in token: start Agenity without that setting.", origin)
	}
	return ""
}

// onlyShowsThePage is true for the dashboard and its files, which a link on another
// website may open. The API is for the page itself, and some of its GETs do something:
// open a terminal or a stream, or ask a provider with a stored key. The way back from a
// sign-in at a Git server asks for a cookie that only this browser has.
func onlyShowsThePage(r *http.Request) bool {
	return (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		(!strings.HasPrefix(r.URL.Path, "/api") || slices.Contains([]string{gitSignInBack, gitAppMade, gitAppSeen, sourcesBack, signin.Back, signedin.Back}, r.URL.Path)) && r.Header.Get("Upgrade") == ""
}

// fewFromPrograms is for the GETs that change nothing here, but ask a provider with a
// stored key or read many files. Another website can make a browser send such a GET, for
// a picture say, and over plain http to another machine it looks like that of a program.
// The website does not get the answer, but could use up what the provider allows. So
// where no token is asked for, whoever does not say what the page says gets ten in a minute.
func fewFromPrograms(asksNobody bool) func(http.HandlerFunc) http.HandlerFunc {
	var mu sync.Mutex
	var lately []time.Time
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if asksNobody && r.Header.Get("X-Agenity-Page") == "" && r.Header.Get("Sec-Fetch-Site") == "" {
				mu.Lock()
				lately = slices.DeleteFunc(lately, func(at time.Time) bool { return time.Since(at) >= time.Minute })
				many := len(lately) >= 10
				if !many {
					lately = append(lately, time.Now())
				}
				mu.Unlock()
				if many {
					w.Header().Set("Retry-After", "60")
					writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "programs may ask for this ten times in a minute, all together, because here nobody shows the sign-in token (AGENITY_AUTH_MODE is none or oidc). Wait a minute, or start Agenity without that setting and send the token."})
					return
				}
			}
			next(w, r)
		}
	}
}

var crossOrigin http.CrossOriginProtection

func forForeignPage(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	ask := *r
	ask.Method = http.MethodPost // it lets every GET pass
	ask.Host = withoutUsualPort(r.Host, origin)
	if crossOrigin.Check(&ask) == nil {
		return false
	}
	// A proxy that changes Host names the one in the browser here, the first if there
	// are several. A foreign page cannot do that: the browser asks for permission
	// before it sends a header that a page has set, and gets none.
	first, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Host"), ",")
	ask.Host = withoutUsualPort(first, origin)
	return ask.Host == "" || crossOrigin.Check(&ask) != nil
}

// withoutUsualPort takes the port away that a browser leaves out of an address and
// some proxies add.
func withoutUsualPort(host, origin string) string {
	if strings.HasPrefix(origin, "https:") {
		return strings.TrimSuffix(host, ":443")
	}
	return strings.TrimSuffix(host, ":80")
}

// httpsCookie shows that a WebSocket came over https. Not all browsers say
// Sec-Fetch-Site there, a page cannot add a header, and a page that came over https can
// get a connection over plain http, to its own name but to another machine. A browser
// sends a cookie whose name begins with __Host- over https only, and lets nobody set it
// in another way. So it says nothing about who somebody is, and is no secret.
const httpsCookie = "__Host-agenity-https"

func hasHTTPSCookie(r *http.Request) bool {
	_, err := r.Cookie(httpsCookie)
	return err == nil
}

// nameProvesNothing is true for what a browser asks over plain http at a name that
// anybody can register. With https a certificate belongs to the name. Nobody registers
// an IP address, a name without a dot, or one with the endings here.
func nameProvesNothing(r *http.Request) bool {
	page, err := url.Parse(r.Header.Get("Origin"))
	if err != nil {
		return false
	}
	switch page.Scheme {
	case "http":
	case "https":
		// So the page came. The request did too when it has Sec-Fetch-Site or the cookie.
		// An older Safari sends no Sec-Fetch-Site, but the dashboard sends X-Agenity-Page
		// with every request. From https to plain http a page needs a permission for that
		// header, and gets none here. Authorization does not count: a browser adds a
		// password by itself.
		if r.Header.Get("Sec-Fetch-Site") != "" || r.Header.Get("X-Agenity-Page") != "" || hasHTTPSCookie(r) {
			return false
		}
	default:
		return false
	}
	name := strings.ToLower(strings.TrimSuffix(page.Hostname(), "."))
	if _, err := netip.ParseAddr(name); err == nil || !strings.Contains(name, ".") {
		return false
	}
	return !slices.ContainsFunc([]string{".localhost", ".local", ".lan", ".internal", ".home.arpa", ".test"}, func(ending string) bool {
		return strings.HasSuffix(name, ending)
	})
}
