package rooms

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
)

// PhonePage is what somebody sees whose phone has scanned the code of an Agenity with its own camera
// (docs/adr/0020). What stands behind the # opens the Agenity, and no browser sends that to the
// hub: only the one line of the page's script reads it, and gives it to the app.
func PhonePage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'sha256-"+phoneScriptSum+"'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(phonePage))
}

const phoneScript = `document.getElementById("open").href = "agenity://phone" + location.hash`

var phoneScriptSum = func() string {
	sum := sha256.Sum256([]byte(phoneScript))
	return base64.StdEncoding.EncodeToString(sum[:])
}()

const phonePage = `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Connect this phone with Agenity</title>
<style>
body { font: 17px/1.55 system-ui, sans-serif; max-width: 26rem; margin: 14vh auto 0; padding: 0 1.5rem; color: #1b2330; background: #eef1f6 }
h1 { font-size: 1.7rem; line-height: 1.25; letter-spacing: -.02em }
a.do { display: block; margin: 1.6rem 0 .8rem; padding: .85rem; border-radius: 2rem; text-align: center; font-weight: 600; text-decoration: none; color: #fff; background: #2a63e0 }
a.get { display: block; padding: .6rem; text-align: center; color: #2459cc }
p.small { color: #51607a; font-size: 15px; margin-top: 2rem }
@media (prefers-color-scheme: dark) { body { color: #eef1f5; background: #0c0e12 } a.do { color: #06121f; background: #6ea8fe } a.get { color: #6ea8fe } p.small { color: #a7b0bd } }
</style>
<h1>Connect this phone with your Agenity</h1>
<p>You have scanned the code that your Agenity shows. Open it in the app, and the phone is connected.</p>
<a class="do" id="open" href="agenity://phone">Open in the app</a>
<a class="get" href="https://github.com/agenity-org/agenity/releases/latest">I do not have the app yet</a>
<p class="small">The code works once and for ten minutes. Make a new one when it has ended. Do not pass it on: whoever opens it first is connected.</p>
<script>` + phoneScript + `</script>
</html>
`

// JoinPage is what somebody sees who opens an invitation to a project in a browser (docs/adr/0009).
// What stands behind the # opens the project, and no browser sends that to who shows this page.
func JoinPage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(joinPage))
}

const joinPage = `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>An invitation to a project</title>
<style>
body { font: 17px/1.55 system-ui, sans-serif; max-width: 34rem; margin: 15vh auto 0; padding: 0 1.25rem; color: #1c2430; background: #fff }
li { margin: .4rem 0 }
a { color: #2459cc }
p.small { color: #5a6472; font-size: 15px }
@media (prefers-color-scheme: dark) { body { color: #e6eaf0; background: #12161c } a { color: #6ea8fe } p.small { color: #9aa5b4 } }
</style>
<h1>You are invited to a project</h1>
<p>Somebody wants to work with you and your agents. The whole address of this page is the invitation.</p>
<ol>
<li>Copy the address of this page.</li>
<li>Open your own Agenity. In its menu choose <b>Projects with others</b>, then <b>Join a project</b>.</li>
<li>Paste the address there. You see whose project it is before you say yes.</li>
</ol>
<p>You have no Agenity yet? <a href="https://github.com/agenity-org/agenity#readme">Get it</a>, and start it with <code>agenity run --invitation 'the address of this page'</code>.</p>
<p class="small">The invitation works once and only for a short time. Do not pass it on: whoever opens it first has it.</p>
</html>
`
