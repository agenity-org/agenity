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
<style>` + pageLook + `</style>
<header>` + theWave + `<h1>Connect this phone with your Agenity</h1></header>
<main>
<p>You have scanned the code that your Agenity shows. Open it in the app, and the phone is connected.</p>
<a class="do" id="open" href="agenity://phone">Open in the app</a>
<a class="get" href="https://github.com/agenity-org/agenity/releases/latest">I do not have the app yet</a>
<p class="small">The code works once and for ten minutes. Make a new one when it has ended. Do not pass it on: whoever opens it first is connected.</p>
</main>
<script>` + phoneScript + `</script>
</html>
`

// pageLook is that of the app, in the colours of web/src/lib/look.js (web/tests/look.spec.ts compares them). These pages may load nothing, so the
// letters are those of the device.
const pageLook = `
:root { color-scheme: light dark; --ground: #ffffff; --ink: #111111; --soft: #575757; --sun: #ffd500 }
@media (prefers-color-scheme: dark) { :root { --ground: #131313; --ink: #f3f3f3; --soft: #b5b5b5; --sun: #f2c800 } }
* { box-sizing: border-box; margin: 0 }
body { font: 17px/1.45 Archivo, system-ui, sans-serif; color: var(--ink); background: var(--ground); overflow-wrap: anywhere }
header, main { padding: 28px max(18px, 50vw - 17rem) }
header { color: #111111; background: var(--sun) }
h1 { margin-top: 12px; font-size: 1.9rem; font-weight: 800; line-height: 1.1; text-wrap: balance }
main > * + * { margin-top: 18px }
li + li { margin-top: 8px }
ol { padding-inline-start: 1.25em }
a { color: inherit; text-underline-offset: 3px }
a.do, a.get { display: flex; align-items: center; justify-content: center; min-height: 52px; padding: 8px 14px; border: 2px solid var(--ink); font-weight: 600; text-decoration: none }
a.do { color: var(--ground); background: var(--ink) }
a.get { margin-top: 12px }
.small { color: var(--soft); font-size: 15px }
`

const theWave = `<svg viewBox="0 0 24 24" width="40" height="40" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" aria-hidden="true"><path d="M3 10v4M7.5 6v12M12 3v18M16.5 7v10M21 10v4"/></svg>`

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
<style>` + pageLook + `</style>
<header>` + theWave + `<h1>You are invited to a project</h1></header>
<main>
<p>Somebody wants to work with you and your agents. The whole address of this page is the invitation.</p>
<ol>
<li>Copy the address of this page.</li>
<li>Open your own Agenity. Choose <b>Projects</b>, then <b>Projects with others</b>, then <b>Join a project</b>.</li>
<li>Paste the address there. You see whose project it is before you say yes.</li>
</ol>
<p>You have no Agenity yet? <a href="https://github.com/agenity-org/agenity#readme">Get it</a>, and start it with <code>agenity run --invitation 'the address of this page'</code>.</p>
<p class="small">The invitation works once and only for a short time. Do not pass it on: whoever opens it first has it.</p>
</main>
</html>
`
