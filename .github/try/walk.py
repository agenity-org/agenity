"""What a person does in the dashboard, in a real browser, against the image run as the OpenOva chart runs it.
A stand-in answers for the model; the account in the vault is made up."""
import json, os, re, subprocess, sys, time, urllib.request
from playwright.sync_api import sync_playwright

os.makedirs('shots', exist_ok=True)
sh = lambda c: subprocess.run(c, shell=True, capture_output=True, text=True)
out = lambda k, v: print(f'RESULT walk {k}: {v}', flush=True)
B = 'http://127.0.0.1:8082'
# The home on the volume, the onboarding file and the daemon's lookup file, as the chart's first container writes them.
H = '/tmp/vol3/claude-home'
trust = {'hasTrustDialogAccepted': True, 'hasCompletedProjectOnboarding': True}
sh(f'sudo rm -rf /tmp/vol3 /tmp/lookup3 /tmp/repo3; mkdir -p {H}/.claude /tmp/lookup3 /tmp/repo3')
json.dump({'hasCompletedOnboarding': True, 'bypassPermissionsModeAccepted': True, 'autoPermissionsNotificationCount': 99,
           'projects': {'/var/chepherd/repo': trust, '/home/chepherd': trust}}, open(H + '/.claude.json', 'w'))
json.dump({'claudeAiOauth': {'accessToken': 'daemon-lookup-placeholder', 'expiresAt': 4102444800000}}, open('/tmp/lookup3/credentials.json', 'w'))
sh('sudo chown -R 1000:1000 /tmp/vol3 /tmp/lookup3 /tmp/repo3')
r = sh('docker run -d --name walk --user 1000:1000 --cpus 1 --memory 2g -p 8082:8080 -v /tmp/vol3:/var/chepherd/state -v /tmp/vol3/claude-home/.claude:/home/chepherd/.claude '
       '-v /tmp/vol3/claude-home/.claude.json:/home/chepherd/.claude.json -v /tmp/lookup3:/var/chepherd/daemon-lookup:ro '
       '-e CHEPHERD_AUTH_MODE=none -e CHEPHERD_DEFAULT_MODEL=claude-opus-4-7 -e KUBERNETES_SERVICE_HOST= -e CHEPHERD_CLAUDE_CREDS_PATH=/var/chepherd/daemon-lookup/credentials.json '
       '-e ANTHROPIC_BASE_URL=http://127.0.0.1:9991 '
       '-v /tmp/repo3:/var/chepherd/repo '
       'img run --headless --listen 0.0.0.0:8080 --state-dir /var/chepherd/state --cwd /var/chepherd/repo --no-shepherd --agent claude-code')
if r.returncode: sys.exit(r.stderr)
for _ in range(100):
    try: urllib.request.urlopen(B + '/healthz', timeout=1); break
    except Exception: time.sleep(.3)
stub = re.search(r"stub=r'''(.*?)'''", open(os.path.dirname(__file__) + '/probe.py').read(), re.S).group(1)
open('/tmp/stub3.py', 'w').write(stub)
sh('docker cp /tmp/stub3.py walk:/tmp/stub.py'); sh('docker exec -d walk python3 /tmp/stub.py 9991 /tmp/s')


def api(m, p, b=None):
    q = urllib.request.Request(B + p, data=json.dumps(b).encode() if b else None, method=m, headers={'Content-Type': 'application/json'})
    return json.load(urllib.request.urlopen(q, timeout=20))


n = 0
with sync_playwright() as p:
    page = p.chromium.launch().new_page(viewport={'width': 1440, 'height': 900})
    page.set_default_timeout(3500)
    said, failed = [], []
    page.on('console', lambda m: said.append(m.text[:200]) if m.type == 'error' else None)
    page.on('pageerror', lambda e: said.append('PAGE ERROR ' + str(e)[:300]))
    page.on('response', lambda x: failed.append(f'{x.status} {x.request.method} {x.url.replace(B, "")[:110]}') if x.status >= 400 else None)

    def step(name, fn):
        global n
        n += 1
        a, b = len(said), len(failed)
        try: v = fn(); v = 'ok' if v is None else v
        except Exception as e: v = f'FAILED {type(e).__name__}: ' + ' '.join(str(e).split())[:260]
        page.wait_for_timeout(700)
        page.screenshot(path=f'shots/{n:02d}-{name.replace(" ", "-")}.png')
        out(f'{n:02d} {name}', v)
        for x in dict.fromkeys(failed[b:]): out(f'{n:02d}   answer', x)
        for x in list(dict.fromkeys(said[a:]))[:4]: out(f'{n:02d}   console', x)

    dlg = page.locator('.wiz')
    nxt = lambda: dlg.locator('button.next')

    def go():
        if nxt().is_disabled(): return 'NEXT IS DISABLED; text: ' + ' '.join(dlg.locator('.body').inner_text().split())[:500]
        nxt().click()

    step('open', lambda: (page.goto(B + '/app/?token=sso'), page.wait_for_timeout(2500), page.title())[-1])
    step('text of the empty page', lambda: ' '.join(page.locator('body').inner_text().split())[:500])
    step('settings', lambda: (page.get_by_role('button', name='Account menu').click(), page.get_by_role('menuitem', name='Settings').click(), page.wait_for_timeout(900), ' '.join(page.locator('body').inner_text().split())[:700])[-1])
    step('close settings', lambda: page.goto(B + '/app/') and None)
    step('open the wizard without an account', lambda: page.locator('button[title="Spawn agents"]').first.click())
    step('shapes offered', lambda: ' | '.join(' '.join(t.split()) for t in dlg.locator('.template-grid .card').all_inner_texts()))
    step('choose the first shape', lambda: dlg.locator('.template-grid .card').first.click())
    step('to step 2', go)
    step('places for code', lambda: ' | '.join(' '.join(t.split()) for t in dlg.locator('.repo-providers-grid button').all_inner_texts()))
    step('choose built-in', lambda: (dlg.locator('.repo-providers-grid button').first.click(), page.wait_for_timeout(1500), ' '.join(dlg.locator('.body').inner_text().split())[:600])[-1])

    def sandbox():
        box = dlg.locator('#new-sb')
        if box.count():
            box.fill('proof')
            page.wait_for_timeout(400)
        return 'next enabled' if nxt().is_enabled() else 'next disabled'
    step('name a new sandbox', sandbox)
    step('to step 3', go)
    step('step 3', lambda: ' '.join(dlg.locator('.body').inner_text().split())[:400])
    step('to step 4', go)
    step('step 4', lambda: ' '.join(dlg.locator('.body').inner_text().split())[:400])
    step('to step 5', go)
    step('step 5 without an account', lambda: ('next enabled; ' if nxt().is_enabled() else 'next disabled; ') + ' '.join(dlg.locator('.body').inner_text().split())[:500])
    step('press connect a claude account', lambda: (dlg.get_by_text('Connect Claude account').first.click(), page.wait_for_timeout(2500), ' '.join(dlg.locator('.body').inner_text().split())[:600])[-1])
    cred = {'claudeAiOauth': {'accessToken': 'made-up', 'refreshToken': 'made-up', 'expiresAt': 4102444800000, 'scopes': ['user:inference'], 'subscriptionType': 'max'}}
    def signed_in():
        # as "Connect Claude account" leaves it without containers: one sign-in in the home that all agents share
        open('/tmp/cred.json', 'w').write(json.dumps(cred))
        r = sh("docker exec walk sh -c 'mkdir -p ~/.claude; echo $HOME'; docker cp /tmp/cred.json walk:/tmp/cred.json; "
               "docker exec walk sh -c 'cp /tmp/cred.json ~/.claude/.credentials.json && ls -la ~/.claude'")
        return ' '.join((r.stdout + r.stderr).split())[:300] + '; accounts: ' + str(api('GET', '/api/v1/claude-tokens'))[:200]
    step('a person has signed in to Claude', signed_in)

    def again():
        page.goto(B + '/app/'); page.wait_for_timeout(1500)
        page.locator('button[title="Spawn agents"]').first.click(); page.wait_for_timeout(900)
        dlg.locator('.template-grid .card').first.click(); nxt().click(); page.wait_for_timeout(600)
        dlg.locator('.repo-providers-grid button').first.click(); page.wait_for_timeout(900); sandbox()
        nxt().click(); page.wait_for_timeout(500); nxt().click(); page.wait_for_timeout(500); nxt().click(); page.wait_for_timeout(1200)
        s = dlg.locator('select')
        for i in range(s.count()):
            o = [x for x in s.nth(i).locator('option').all() if x.get_attribute('value') and not x.is_disabled()]
            if o: s.nth(i).select_option(o[0].get_attribute('value'))
        page.wait_for_timeout(500)
        return ('next enabled; ' if nxt().is_enabled() else 'next disabled; ') + ' '.join(dlg.locator('.body').inner_text().split())[:400]
    step('wizard again up to the account', again)
    step('to step 6', go)
    step('step 6', lambda: ' '.join(dlg.inner_text().split())[:600])
    step('launch', lambda: (nxt().click(), page.wait_for_timeout(15000), ' '.join((dlg.inner_text() if dlg.count() else page.locator('body').inner_text()).split())[:700])[-1])
    repo = '/var/chepherd/state/workspaces/embedded-proof'
    step('the repository on disk', lambda: ' '.join(sh(f'docker exec walk git -C {repo} log --oneline --stat --all; docker exec walk git -C {repo} status --short --branch; docker exec walk ls -la {repo}').stdout.split())[:500] or 'NOTHING THERE')
    step('page after the launch', lambda: (page.goto(B + '/app/'), page.wait_for_timeout(9000), f'{page.locator(".xterm").count()} terminals; ' + ' '.join(page.locator('body').inner_text().split())[:400])[-1])

    def team():
        page.locator('button[title="Spawn agents"]').first.click(); page.wait_for_timeout(900)
        dlg.locator('.template-grid .card').nth(2).click(); nxt().click(); page.wait_for_timeout(600)
        dlg.locator('.repo-providers-grid button').first.click(); page.wait_for_timeout(900)
        dlg.locator('#new-sb').fill('proof'); page.wait_for_timeout(400)
        for w in (500, 500, 1200): nxt().click(); page.wait_for_timeout(w)
        s = dlg.locator('select')
        for i in range(s.count()):
            o = [x for x in s.nth(i).locator('option').all() if x.get_attribute('value') and not x.is_disabled()]
            if o: s.nth(i).select_option(o[0].get_attribute('value'))
        page.wait_for_timeout(400); nxt().click(); page.wait_for_timeout(900); nxt().click(); page.wait_for_timeout(22000)
        return ' '.join((dlg.inner_text() if dlg.count() else page.locator('body').inner_text()).split())[:600]
    step('a team of three in the same repository', team)
    step('sessions after the launch', lambda: json.dumps([{k: s.get(k) for k in ('name', 'agent', 'role', 'team', 'cwd', 'exited')} for s in api('GET', '/api/v1/sessions')['sessions'] or []])[:600])
    step('start one agent without the wizard', lambda: str(api('POST', '/api/v1/sessions', {'Name': 'helper', 'Agent': 'claude-code', 'Team': 'default', 'Role': 'worker'}))[:200])
    def code_folder():
        where = {x['name']: x.get('cwd') for x in api('GET', '/api/v1/sessions')['sessions'] or []}.get('helper')
        assert where == '/var/chepherd/repo', f'the agent works in {where}'
        return f'it works in {where}'
    step('an agent without a folder works in the code folder', code_folder)
    step('dashboard with an agent', lambda: (page.goto(B + '/app/'), page.wait_for_timeout(12000), f'{page.locator(".xterm").count()} terminals on the page')[-1])

    def typing():
        t = page.locator('.xterm').first
        t.click(); page.keyboard.type('hello from the browser', delay=30); page.wait_for_timeout(1200)
        page.screenshot(path='shots/typed.png'); page.keyboard.press('Enter'); page.wait_for_timeout(5000)
        s = t.locator('.xterm-rows').inner_text() if t.locator('.xterm-rows').count() else '(drawn on a canvas)'
        return ' '.join(s.split())[-500:]
    names = lambda: [x['name'] for x in api('GET', '/api/v1/sessions')['sessions'] or [] if not x.get('exited')]
    alive = lambda: page.evaluate('() => new Promise(r => setTimeout(() => r("the page answers"), 50))')

    def accounts():
        s = dlg.locator('select')
        for i in range(s.count()):
            o = [x for x in s.nth(i).locator('option').all() if x.get_attribute('value') and not x.is_disabled()]
            if o: s.nth(i).select_option(o[0].get_attribute('value'))
        page.wait_for_timeout(400)

    def changed_mind():
        before = names()
        page.locator('button[title="Spawn agents"]').first.click(); page.wait_for_timeout(900)
        dlg.locator('.template-grid .card').nth(2).click(); nxt().click(); page.wait_for_timeout(600)
        dlg.locator('button.back').click(); page.wait_for_timeout(600)
        dlg.locator('.template-grid .card').first.click(); page.wait_for_timeout(300)
        chosen = ' '.join(dlg.locator('.template-grid .card').first.inner_text().split())[:60]
        nxt().click(); page.wait_for_timeout(600)
        dlg.locator('.repo-providers-grid button').first.click(); page.wait_for_timeout(900)
        dlg.locator('#new-sb').fill('changed'); page.wait_for_timeout(400)
        for w in (500, 500, 1200): nxt().click(); page.wait_for_timeout(w)
        accounts(); nxt().click(); page.wait_for_timeout(900)
        last = ' '.join(dlg.locator('.body').inner_text().split())[:250]
        nxt().click(); page.wait_for_timeout(15000)
        return f'chose {chosen}; new agents: {sorted(set(names()) - set(before))}; last step said: {last}'
    step('three agents, then back to one', changed_mind)

    def stop_open_pane():
        page.goto(B + '/app/'); page.wait_for_timeout(6000)
        there = names(); gone = there[0]
        urllib.request.urlopen(urllib.request.Request(B + '/api/v1/sessions/' + gone, method='DELETE'), timeout=20).read()
        page.wait_for_timeout(5000)
        return f'stopped {gone}; {alive()}; {page.locator(".xterm").count()} terminals; left {names()}'
    step('an agent ends while its pane is open', stop_open_pane)
    step('type into the terminal', typing)
    def asking():
        t = [' '.join(x.split()) for x in page.locator('.xterm-rows').all_inner_texts()]
        return f'{sum("oauth/authorize" in x.replace(" ", "") or "Select login" in x for x in t)} of {len(t)} terminals; the first shows: {t[0][-300:] if t else "nothing"}'
    step('terminals that ask to sign in', asking)
    step('reload keeps the terminal', lambda: (page.reload(), page.wait_for_timeout(5000), f'{page.locator(".xterm").count()} terminals')[-1])
    step('dark theme', lambda: page.get_by_role('button', name='Toggle theme').click())

    def light_wizard():
        page.keyboard.press('Escape'); page.locator('button[title="Spawn agents"]').first.click(); page.wait_for_timeout(900)
        dlg.locator('.template-grid .card').first.click(); page.screenshot(path='shots/dark-1.png')
        nxt().click(); page.wait_for_timeout(600); dlg.locator('.repo-providers-grid button').first.click(); page.wait_for_timeout(900)
        dlg.locator('#new-sb').fill('light'); page.wait_for_timeout(400); page.screenshot(path='shots/dark-2.png')
        for i, w in enumerate((500, 500, 1200)): nxt().click(); page.wait_for_timeout(w); page.screenshot(path=f'shots/dark-{i + 3}.png')
        accounts(); nxt().click(); page.wait_for_timeout(900); page.screenshot(path='shots/dark-6.png')
        page.keyboard.press('Escape'); return alive()
    step('the wizard in the dark theme', light_wizard)

    def small():
        page.set_viewport_size({'width': 390, 'height': 844}); page.wait_for_timeout(1500)
        w = page.evaluate('document.documentElement.scrollWidth')
        return f'page is {w} wide on a phone of 390'
    step('phone size', small)
print(sh('docker logs walk 2>&1 | grep -iE "error|fail|warn" | cut -c1-260 | tail -25').stdout)
