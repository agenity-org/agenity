"""The first person on a new workspace, in a real browser: connect a Claude account, start an agent, talk to it, restart the workspace.
The image is the published one and starts as the chart of OpenOva starts it: half a processor, and what is not allowed out gets no answer.
Claude Code is the real one of the image; only the servers of Claude are a stand-in. signin.py <image> <good|wrong|lead>"""
import json, os, re, subprocess, sys, time, urllib.parse, urllib.request
from playwright.sync_api import sync_playwright

IMG, CASE = sys.argv[1:3]
os.makedirs('shots', exist_ok=True)
sh = lambda c: subprocess.run(c, shell=True, capture_output=True, text=True)
B, S, bad = 'http://127.0.0.1:8080', '/tmp/state', []
HOSTS = ['platform.claude.com', 'api.anthropic.com', 'console.anthropic.com', 'claude.ai', 'claude.com', 'mcp-proxy.anthropic.com']


def out(ok, name, more=''):
    if not ok: bad.append(name)
    print(f'RESULT {CASE} {"ok " if ok else "BAD"} {name}{": " if more != "" else ""}{more}', flush=True)


def must(c):
    r = sh(c)
    if r.returncode: sys.exit(f'{c[:160]}: {r.stdout[-300:]}{r.stderr[-600:]}')
    return r.stdout.strip()


# a certificate for the stand-in
must('mkdir -p /tmp/ca && cd /tmp/ca && openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=try" -keyout ca.key -out ca.pem -addext basicConstraints=critical,CA:TRUE 2>/dev/null'
     ' && openssl req -newkey rsa:2048 -nodes -subj "/CN=platform.claude.com" -keyout server.key -out server.csr 2>/dev/null')
open('/tmp/ca/ext', 'w').write('subjectAltName=' + ','.join('DNS:' + h for h in HOSTS) + '\n')
must('cd /tmp/ca && openssl x509 -req -in server.csr -CA ca.pem -CAkey ca.key -CAcreateserial -days 2 -extfile ext -out server.pem 2>/dev/null && chmod -R a+rX . && chmod a+r *.key')
# the home on the volume and the placeholder, as the first container of the chart writes them
trust = {'hasTrustDialogAccepted': True, 'hasCompletedProjectOnboarding': True}
must(f'mkdir -p {S}/claude-home/.claude /tmp/lookup /tmp/repo')
json.dump({'hasCompletedOnboarding': True, 'bypassPermissionsModeAccepted': True, 'autoPermissionsNotificationCount': 99, 'projects': {'/var/chepherd/repo': trust, '/home/chepherd': trust}}, open(f'{S}/claude-home/.claude.json', 'w'))
json.dump({'claudeAiOauth': {'accessToken': 'daemon-lookup-placeholder', 'expiresAt': 4102444800000}}, open('/tmp/lookup/credentials.json', 'w'))
must(f'sudo chown -R 1000:1000 {S} /tmp/lookup /tmp/repo')
must('docker run -d --name work --user 1000:1000 --cpus 0.5 --memory 2g -p 8080:8080 ' + ' '.join(f'--add-host {h}:127.0.0.1' for h in HOSTS) +
     f' -v {S}:/var/chepherd/state -v {S}/claude-home/.claude:/home/chepherd/.claude -v /tmp/repo:/var/chepherd/repo -v /tmp/lookup:/var/chepherd/daemon-lookup:ro -v /tmp/ca:/tmp/ca:ro '
     '-e CHEPHERD_AUTH_MODE=none -e CHEPHERD_DEFAULT_MODEL=claude-opus-4-7 -e KUBERNETES_SERVICE_HOST= -e KUBERNETES_SERVICE_PORT= -e KUBERNETES_PORT= -e ENABLE_TOOL_SEARCH=false '
     '-e CHEPHERD_CLAUDE_CREDS_PATH=/var/chepherd/daemon-lookup/credentials.json -e NODE_EXTRA_CA_CERTS=/tmp/ca/ca.pem --entrypoint sh ' + IMG +
     """ -c 'ln -sfn /var/chepherd/state/claude-home/.claude.json /home/chepherd/.claude.json && exec /usr/local/bin/chepherd-entrypoint "$@"' workspace """
     'run --headless --listen 0.0.0.0:8080 --state-dir /var/chepherd/state --cwd /var/chepherd/repo --no-shepherd --agent claude-code')
must('docker cp .github/try/signin_server.py work:/tmp/signin_server.py')


def around():
    """the stand-in, and the closed way out: no answer, as a network rule drops it"""
    must('docker exec -u 0 -d work python3 /tmp/signin_server.py ' + CASE)
    pid = must("docker inspect -f '{{.State.Pid}}' work")
    for rule in ('-p tcp --syn', '-p udp --dport 443'): must(f'sudo nsenter -t {pid} -n iptables -A OUTPUT -o eth0 {rule} -j DROP')
    for _ in range(120):
        try: urllib.request.urlopen(B + '/healthz', timeout=2); break
        except Exception: time.sleep(.5)
    else: sys.exit('the workspace does not answer: ' + sh('docker logs work 2>&1 | tail -20').stdout)


def api(p): return json.load(urllib.request.urlopen(B + p, timeout=20))


around()
r = sh('docker exec work curl -s -m 5 -o /dev/null -w "%{http_code} %{exitcode}" https://example.net/').stdout
out(r.strip() == '000 28', 'what is not allowed out gets no answer', r)
out('404' in sh('docker exec work curl -s -m 5 --cacert /tmp/ca/ca.pem -o /dev/null -w "%{http_code}" https://api.anthropic.com/').stdout, 'the stand-in answers for Claude')
print('RESULT', CASE, 'claude-code', sh('docker exec work claude --version').stdout.strip())

with sync_playwright() as p:
    page = p.chromium.launch().new_page(viewport={'width': 1440, 'height': 900}); page.set_default_timeout(15000)
    errors = []; page.on('pageerror', lambda e: errors.append(str(e)[:200]))
    dlg = page.get_by_test_id("ws-start") if CASE == "lead" else page.locator('.wiz'); nxt = dlg.get_by_role("button", name="Send") if CASE == "lead" else dlg.locator('button.next'); n = [0]
    said = lambda: ' '.join(dlg.inner_text().split())

    def shot(name): n[0] += 1; page.screenshot(path=f'shots/{CASE}-{n[0]:02d}-{name}.png')

    def link():
        """presses until the link stands there; gives seconds, state"""
        t = time.time(); a = dlg.locator('.url-block a')
        try: a.wait_for(timeout=90000)
        except Exception:
            shot('no-link'); out(False, 'the link to sign in appears', said()[-400:]); print(sh('docker logs work 2>&1 | tail -30').stdout); raise SystemExit(1)
        u = urllib.parse.urlsplit(a.get_attribute('href')); q = urllib.parse.parse_qs(u.query); s = time.time() - t
        short = u.query[2:] if u.query.startswith('z-') else ''  # newer versions: one word, and it stands behind the code too
        out(u.scheme == 'https' and u.netloc in ('claude.ai', 'claude.com', 'platform.claude.com') and ('state' in q and 'code_challenge' in q or len(short) == 43), f'the link to sign in appears after {s:.0f} s', f'{u.netloc}{u.path}, asks for {q.get("scope", ["?"])[0]}')
        return short or q['state'][0]

    def submit(code):
        t = time.time(); dlg.locator('input[placeholder^="e.g. abc"]').fill(code); dlg.get_by_role('button', name='Save + Connect').click()
        while time.time() - t < 100:
            page.wait_for_timeout(500)
            if dlg.locator('.connect-error').count(): return time.time() - t, dlg.locator('.connect-error').first.inner_text()
            if not dlg.locator('.claude-connect').count(): return time.time() - t, ''
        return time.time() - t, 'NOTHING HAPPENED: ' + said()[-300:]

    page.goto(B + '/?token=sso'); page.wait_for_timeout(3000)  # the bare address, as a person types it
    out(urllib.parse.urlsplit(page.url).path == '/app/' and page.get_by_test_id("ws-start").count() > 0, 'the bare address opens the workspace', page.url)
    if CASE == "lead":
        dlg.wait_for(); out("What do you want to get done?" in dlg.inner_text() and "Claude Code" in dlg.locator(".runs").inner_text(), "it begins with a question, not with a form", " ".join(dlg.inner_text().split())[:400])
        dlg.get_by_role("textbox").first.fill("Make a one-page website for a coffee shop")
    else:
        page.get_by_role("button", name="Put a team together yourself").click(); page.wait_for_timeout(1500); dlg.locator(".template-grid .card").first.click()
        nxt.click(); page.wait_for_timeout(1500)
        dlg.locator(".repo-providers-grid button").first.click(); page.wait_for_timeout(1500); dlg.locator("#new-sb").fill("first"); page.wait_for_timeout(800)
        for _ in range(3): nxt.click(); page.wait_for_timeout(1500)
    out(nxt.is_disabled(), 'without an account "Next" waits'); shot('accounts')
    dlg.get_by_text('Connect Claude account').first.click(); state = link(); shot('link')
    if CASE == 'wrong':
        s, e = submit('wrong-code#' + state); shot('wrong'); out('did not take this code' in e and s < 10, f'a wrong code is refused after {s:.0f} s', e)
        b = dlg.get_by_role('button', name='Try again'); out(b.count() == 1, '"Try again" stands there'); b.click(); state = link()
        s, e = submit('good-code#' + state); out(e == '', f'with the new link the right code is taken after {s:.0f} s', e)
    else:
        s, e = submit('good-code#' + state); out(e == '', f'the right code is taken after {s:.0f} s', e)
    page.wait_for_timeout(2500); shot('connected')
    out(any(x.get('id') == 'host' for x in api('/api/v1/claude-tokens').get('tokens') or []), 'the account stands in the list')
    out(nxt.is_enabled(), 'then "Next" is free', '' if nxt.is_enabled() else said()[-300:])
    if nxt.is_disabled():
        sel = dlg.locator('select')
        for i in range(sel.count()):
            o = [x for x in sel.nth(i).locator('option').all() if x.get_attribute('value') and not x.is_disabled()]
            if o: sel.nth(i).select_option(o[0].get_attribute('value'))
        page.wait_for_timeout(800)
    nxt.click(); page.wait_for_timeout(2000); shot('launch')
    if CASE != "lead": nxt.click()

    screen = lambda: ' '.join(page.locator('.xterm-rows').first.inner_text().split()) if page.locator('.xterm-rows').count() else ''

    def talk(word, title):
        """the agent stands ready, takes a line, and the answer comes"""
        t = time.time()
        while time.time() - t < 150 and '❯' not in screen() and '> ' not in screen(): page.wait_for_timeout(1000)
        up = time.time() - t; page.wait_for_timeout(4000); shot(title); s = screen(); asks = re.search(r'Select login|oauth/authorize|Paste code|/login|Invalid|expired', s)
        out(not asks, f'{title}: the agent stands there after {up:.0f} s and asks for no sign-in', s[-260:] if asks else '')
        before = sh('docker exec work cat /tmp/asked.txt').stdout.count('model=claude')
        page.locator('.xterm').first.click(); page.keyboard.type(word, delay=40); page.wait_for_timeout(800); page.keyboard.press('Enter'); t = time.time()
        while time.time() - t < 90:
            page.wait_for_timeout(1000); s = screen()
            if word in s and 'The stand-in answers.' in s.split(word)[-1]: break
        shot(title + '-answer'); out(word in s and 'The stand-in answers.' in s.split(word)[-1], f'{title}: it answers after {time.time() - t:.0f} s', '' if 'stand-in answers' in s else s[-300:])
        return s

    def until(seconds, what):
        t = time.time()
        while time.time() - t < seconds:
            try: r = what()
            except Exception: r = None
            if r: return time.time() - t, r
            page.wait_for_timeout(1000)
        return time.time() - t, None

    if CASE == 'lead':
        all_ = lambda: {s['name']: s for s in api('/api/v1/sessions')['sessions']}
        talk_ = page.get_by_test_id("team-transcript"); heard = lambda w: w in talk_.inner_text()
        s, ok = until(120, lambda: heard("Make a one-page website for a coffee shop")); out(ok, f"the conversation stands there {s:.0f} s after Send"); s, ok = until(120, lambda: heard("What is the name of the shop?")); shot("asks"); out(ok, f"the lead asks back after {s:.0f} s", " ".join(talk_.inner_text().split())[-300:])
        page.get_by_test_id("transcript-compose").fill("Cafe Blue. The rest you decide."); page.get_by_test_id("transcript-send").click()
        read = page.get_by_role('button', name='Read the plan'); s, ok = until(240, lambda: read.count()); shot('plan-line'); out(ok, f'the plan waits for the person {s:.0f} s after the start', '' if ok else screen()[-400:])
        if ok:
            out(len(all_()) == 1, 'before the yes nobody else is there', sorted(all_())); me = next(iter(all_()))
            read.first.click(); page.wait_for_timeout(1000); shot('plan'); d = page.locator('dialog[open]'); text = ' '.join(d.inner_text().split()); out('coffee shop Cafe Blue' in text and 'writes the page' in text, 'the plan can be read', text[:500])
            d.get_by_role('button', name='Approve').click(); s, ok = until(60, lambda: 'helper-1' in all_()); page.wait_for_timeout(3000); shot('helper'); out(ok, f'a helper comes {s:.0f} s after the yes', sorted(all_()))
            if not ok: print(sh('docker exec work sh -c "head -c 9000 /tmp/said.txt; echo; echo ....; tail -n 6 /tmp/said.txt"').stdout); print(sh('docker logs work 2>&1 | grep -v eyJ | grep -iE "spawn|plan|refus|mcp" | cut -c1-260 | tail -30').stdout); print('RESULT', CASE, 'BAD: ' + '; '.join(bad)); sys.exit(1)
            cwd = all_()[me]['cwd']; s, ok = until(240, lambda: sh(f'docker exec work cat {cwd}/index.html').returncode == 0); out(ok, f'the helper wrote the page after {s:.0f} s', cwd)
            s, ok = until(120, lambda: sorted(all_()) == [me]); out(ok, f'the helper is gone after {s:.0f} s', sorted(all_())); shot('done')
            s, ok = until(60, lambda: 'Finished: index.html is there.' in page.locator('body').inner_text()); out(ok, 'the person sees that it is finished'); shot('finished')
            page.get_by_role('tab', name='Changes').first.click(); page.wait_for_timeout(2500); shot('changes'); pane = page.locator('.changes:visible').first; out('index.html' in pane.inner_text(), 'Changes lists the page', ' '.join(pane.inner_text().split())[:300])
            try:
                with page.expect_download(timeout=20000) as f: pane.get_by_role('button', name='Download all').click()
                import zipfile; z = zipfile.ZipFile(f.value.path()); out(any(n.endswith('index.html') for n in z.namelist()), 'all files are downloaded', z.namelist())
            except Exception as e: out(False, 'the download', str(e)[:300])
            must('docker restart -t 30 work'); around(); page.goto(B + '/app/'); s, ok = until(120, lambda: (all_().get(me) or {}).get('plan', {}).get('state') == 'approved'); out(ok, f'after a restart the lead is back with its plan, {s:.0f} s'); page.wait_for_timeout(5000); shot('after-restart')
        out(not errors, 'no error on the page', ' | '.join(errors[:3])); print(sh('docker logs work 2>&1 | grep -v eyJ | cut -c1-240 | tail -25').stdout); print('RESULT', CASE, 'BAD: ' + '; '.join(bad) if bad else 'nothing BAD'); sys.exit(bool(bad))

    page.wait_for_timeout(5000); talk('hello-one', 'first agent')
    asked = sh('docker exec work cat /tmp/asked.txt').stdout; seen = set(re.findall(r'model=claude\S* token=(\S+)', asked))
    out(bool(seen) and all('standin' in x for x in seen), 'the agent works with the sign-in of this person', ' '.join(sorted(seen)))
    # what the agent made is read and downloaded, also when it is committed (0.14.0)
    cwd = api('/api/v1/sessions')['sessions'][0]['cwd']
    made = sh(f"docker exec work sh -c 'cd {cwd} && printf \"one\\ntwo\\n\" > made.txt && git add made.txt && git -c user.name=a -c user.email=a@example.com commit -qm made && git status --short'"); out(made.returncode == 0, 'a file is made and committed in the folder of the agent', (made.stdout + made.stderr)[-200:])
    page.get_by_role('tab', name='Changes').first.click(); page.wait_for_timeout(2500); shot('changes'); pane = page.locator('.changes:visible').first
    out('All 2 files in this folder' in pane.inner_text(), 'Changes lists all files', ' '.join(pane.inner_text().split())[:300])
    try:
        pane.get_by_role('button', name='made.txt').click(); page.wait_for_timeout(1500); shot('file')
        with page.expect_download(timeout=20000) as d: pane.get_by_role('button', name='Download', exact=True).click()
        text = open(d.value.path()).read(); out(text == 'one\ntwo\n' and d.value.suggested_filename == 'made.txt', 'one file is downloaded', repr(text[:80]))
        with page.expect_download(timeout=20000) as d: pane.get_by_role('button', name='Download all').click()
        import zipfile; z = zipfile.ZipFile(d.value.path()); out(not z.testzip() and sorted(n.split('/', 1)[1] for n in z.namelist()) == ['README.md', 'made.txt'], 'all files are downloaded', z.namelist())
    except Exception as e: out(False, 'the download', str(e)[:300])
    page.get_by_role('tab', name='Work').first.click(); page.wait_for_timeout(1500)
    # a new Pod: another container on the same volume
    must('docker restart -t 30 work'); around(); page.goto(B + '/app/'); page.wait_for_timeout(8000)
    s = talk('hello-two', 'after a restart'); out('hello-one' in s, 'after a restart: the conversation is still there', '' if 'hello-one' in s else s[:300])
    out(not errors, 'no error on the page', ' | '.join(errors[:3]))
print('RESULT', CASE, 'asked at the stand-in:'); print(sh("docker exec work sh -c 'cut -d\" \" -f2- /tmp/asked.txt | sort | uniq -c | sort -rn | head -30'").stdout)
print('RESULT', CASE, 'log of the workspace:'); print(sh('docker logs work 2>&1 | grep -iE "error|fail|warn|sign|oauth" | cut -c1-240 | tail -20').stdout)
print('RESULT', CASE, 'BAD: ' + '; '.join(bad) if bad else 'nothing BAD'); sys.exit(bool(bad))
