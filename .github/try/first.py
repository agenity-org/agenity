"""The first person on a new workspace, in a real browser: the four steps, the sign-in to Claude, a real Git server, a goal, the plan, a helper, the ticket, a restart.
The image starts as the chart of OpenOva starts it: half a processor, no containers, and what is not allowed out gets no answer.
Claude Code is the real one of the image, and the Git server is a real Gitea; only the servers of Claude are a stand-in. All data is made up.   first.py <image> [builtin]   builtin: the person has no Git account and takes the built-in Git server"""
import hashlib, json, os, re, subprocess, sys, time, urllib.error, urllib.parse, urllib.request
from playwright.sync_api import sync_playwright

IMG, BUILTIN = sys.argv[1], sys.argv[2:] == ['builtin']
os.makedirs('shots', exist_ok=True)
sh = lambda c: subprocess.run(c, shell=True, capture_output=True, text=True)
B, S, bad, began = 'http://127.0.0.1:8080', '/tmp/state', [], time.time()
HOSTS = ['platform.claude.com', 'api.anthropic.com', 'console.anthropic.com', 'claude.ai', 'claude.com', 'mcp-proxy.anthropic.com']
VERSION, SUM = '1.21.11', '238056fa4616633a9ec5a358aac75275bd3f271d5e5238af3dd5f22c713fe97e'
GOAL = 'Please write the word done into a new file.'


def out(ok, name, more=''):
    if not ok: bad.append(name)
    print(f'RESULT first {"ok " if ok else "BAD"} {name}: {" ".join(str(more).split())[:500]} ({time.time() - began:.0f} s)', flush=True)


def must(c):
    r = sh(c)
    if r.returncode: sys.exit(f'{c[:160]}: {r.stdout[-300:]}{r.stderr[-600:]}')
    return r.stdout.strip()


def ask(method, url, token='', body=None):
    q = urllib.request.Request(url, data=json.dumps(body).encode() if body is not None else None, method=method, headers={'Content-Type': 'application/json'} | ({'Authorization': 'token ' + token} if token else {}))
    try:
        with urllib.request.urlopen(q, timeout=20) as r: return r.status, r.read().decode()
    except urllib.error.HTTPError as e: return e.code, e.read().decode()
    except OSError as e: return 0, str(e)


api = lambda p: json.loads(ask('GET', B + p)[1])
agents = lambda: {s['name']: s for s in api('/api/v1/sessions')['sessions'] or [] if not s.get('exited')}


def until(seconds, what):
    t = time.time()
    while time.time() - t < seconds:
        try: r = what()
        except Exception: r = None
        if r: return r
        time.sleep(1)


# a certificate for the stand-in
must('mkdir -p /tmp/ca && cd /tmp/ca && openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=try" -keyout ca.key -out ca.pem -addext basicConstraints=critical,CA:TRUE 2>/dev/null'
     ' && openssl req -newkey rsa:2048 -nodes -subj "/CN=platform.claude.com" -keyout server.key -out server.csr 2>/dev/null')
open('/tmp/ca/ext', 'w').write('subjectAltName=' + ','.join('DNS:' + h for h in HOSTS) + '\n')
must('cd /tmp/ca && openssl x509 -req -in server.csr -CA ca.pem -CAkey ca.key -CAcreateserial -days 2 -extfile ext -out server.pem 2>/dev/null && chmod -R a+rX . && chmod a+r *.key')

# a Git server with one person, and the token that the page tells them to make
G = must("docker network inspect bridge -f '{{(index .IPAM.Config 0).Gateway}}'"); GIT, at = f'http://{G}:3400', '/tmp/gitea'
must(f'mkdir -p {at}/work && curl -fsSL --retry 3 -o {at}/gitea https://dl.gitea.com/gitea/{VERSION}/gitea-{VERSION}-linux-amd64 && chmod 755 {at}/gitea')
if hashlib.sha256(open(at + '/gitea', 'rb').read()).hexdigest() != SUM: sys.exit('this is another Gitea')
open(at + '/app.ini', 'w').write(f'RUN_MODE = prod\n[server]\nHTTP_ADDR = 0.0.0.0\nHTTP_PORT = 3400\nROOT_URL = {GIT}/\nDISABLE_SSH = true\nOFFLINE_MODE = true\n[database]\nDB_TYPE = sqlite3\nPATH = {at}/gitea.db\n[security]\nINSTALL_LOCK = true\n[log]\nLEVEL = Error\n')
run = f'cd {at} && GITEA_WORK_DIR={at}/work HOME={at}/work ./gitea --config {at}/app.ini '
must(run + 'migrate'); must(run + 'admin user create --username ada --email ada@example.org --password made-up-word-1 --must-change-password=false')
TOKEN = must(run + 'admin user generate-access-token --username ada --token-name agenity --scopes read:user,read:organization,write:repository,write:issue,write:user --raw').split('\n')[-1]
# its shell must not hold the output of this walk: who reads that would wait for ever
subprocess.Popen(run + 'web', shell=True, start_new_session=True, stdin=subprocess.DEVNULL, stdout=open(at + '/log', 'w'), stderr=subprocess.STDOUT)
if not until(60, lambda: ask('GET', GIT + '/api/healthz')[0] == 200): sys.exit('Gitea does not answer')
def hub(p):
    if not BUILTIN: return json.loads(ask('GET', GIT + '/api/v1' + p, TOKEN)[1])
    c = json.loads(must('docker exec work cat /var/chepherd/state/built-in-git/credentials.json'))
    return json.loads(must(f"docker exec work curl -s -u {c['admin_user']}:{c['admin_pass']} '{c['clone_url_base']}/api/v1{p}'"))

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
must('docker cp .github/try/first_server.py work:/tmp/first_server.py')


def around():
    """the stand-in, and the closed way out: no answer, as a network rule drops it. The Git server is allowed"""
    must('docker exec -u 0 -d work python3 /tmp/first_server.py lead')
    pid = must("docker inspect -f '{{.State.Pid}}' work")
    for rule in (f'-d {G} -p tcp --dport 3400 -j ACCEPT', '-p tcp --syn -j DROP', '-p udp --dport 443 -j DROP'): must(f'sudo nsenter -t {pid} -n iptables -A OUTPUT -o eth0 {rule}')
    if not until(60, lambda: ask('GET', B + '/healthz')[0] == 200): sys.exit('the workspace does not answer: ' + sh('docker logs work 2>&1 | tail -20').stdout)


def walk(page):
    n = [0]; soon = 90_000
    def shot(name): n[0] += 1; page.screenshot(path=f'shots/{n[0]:02d}-{name}.png')
    has = lambda place, words, ms=soon: place.filter(has_text=re.compile(words) if isinstance(words, str) else words).first.wait_for(timeout=ms)
    page.goto(B + '/?token=sso')  # the bare address, as a person types it
    setup = page.get_by_test_id('setup'); setup.wait_for(timeout=soon); shot('setup')
    out(urllib.parse.urlsplit(page.url).path == '/app/', 'the bare address opens the setup', page.url)
    part = lambda name: setup.get_by_role('region', name=re.compile('^' + name)).first
    step = lambda name: setup.get_by_role('button', name=re.compile('^' + name))
    go = lambda name='Next': setup.get_by_role('button', name=name, exact=True).click()

    go(); page.wait_for_timeout(800); out('Connect a subscription first' in setup.inner_text(), 'without a subscription it says what is missing')
    dialog = page.get_by_role('dialog', name=re.compile('^Sign in to Claude'))
    def link():
        rows = dialog.locator('.xterm-rows'); has(rows, 'Paste code here if prompted >')
        text = ''.join(rows.locator('> div').all_text_contents()); m = re.search(r'(?:authorize\?z-|[?&]state=)([\w-]+)', text)
        out(m, 'Claude Code itself shows its link', text[:260]); return m[1]
    def types(code): dialog.locator('.xterm').click(); page.keyboard.type(code); page.keyboard.press('Enter')
    part('Subscriptions').get_by_role('button', name='Claude').first.click(); state = link(); shot('claude')
    types('wrong-code#' + state); again = dialog.get_by_role('button', name='Try again'); again.wait_for(timeout=soon); shot('wrong-code')
    out(True, 'a wrong code: it says so, and offers another try', dialog.inner_text()[-300:]); again.click(); page.wait_for_timeout(1500); types('good-code#' + link())
    dialog.wait_for(state='detached', timeout=soon); has(step('Subscriptions'), 'Claude'); shot('subscription'); out(True, 'the dialog closes by itself, and the subscription is there', step('Subscriptions').inner_text())
    seen = sh('docker logs work 2>&1').stdout + sh(f'sudo grep -rlE "sk-ant-(oat|ort)01-standin" {S} 2>/dev/null').stdout
    out('sk-ant-' not in seen, 'no log holds the sign-in; it lies in', [l for l in seen.split('\n') if l.startswith(S)])
    go()

    if BUILTIN:
        has(step('Git accounts'), 'The built-in Git server'); shot('git'); out(True, 'the built-in Git server is connected already', part('Git accounts').inner_text()); go()
    else: git = part('Git accounts'); has(git, 'The built-in Git server'); git.get_by_role('button', name='Add a Git account').click(); git.get_by_role('button', name='Gitea').click(); git.get_by_label('Address of your server').fill(GIT); git.get_by_label('Token', exact=True).fill(TOKEN); shot('git')
    if not BUILTIN: git.get_by_role('button', name='Save + Connect').click(); has(step('Git accounts'), 'ada'); out(True, 'the Git account is there', step('Git accounts').inner_text()); go()
    page.wait_for_timeout(1500); shot('places'); places = part('Where agents run'); out(places.get_by_role('checkbox', name='This installation').is_checked(), 'the place is chosen already', places.inner_text()); go()
    page.wait_for_timeout(1500); shot('voice'); voice = part('Voice'); has(voice, 'Choose a voice'); out(voice.get_by_role('radio').and_(page.locator(':checked')).count() == 1 and voice.get_by_role('textbox').count() == 0, 'the voice is one question, and is answered already', voice.inner_text()); go('Begin')

    # Agenity itself, above the projects: the setup ends with it
    page.get_by_role('heading', name='What shall we do?').wait_for(timeout=soon); page.wait_for_timeout(1000); shot('agenity')
    talk = page.get_by_test_id('message'); row = lambda name: page.get_by_test_id('chat-row').filter(has_text=name).first.click()
    def says(text): page.get_by_test_id('chat-box').fill(text); page.get_by_test_id('chat-send').click()
    def hears(words, what, ms=180_000): t = time.time(); talk.filter(has_text=re.compile(words)).last.wait_for(timeout=ms); out(True, what, f'{time.time() - t:.1f} s: ' + talk.last.inner_text())
    says('How far are my projects?'); hears('I looked: there is no project', 'Agenity itself looks at the projects and answers')
    says('And what can you do?'); hears('I pass it on', 'it answers the next one in the same conversation')
    out(agents() == {}, 'it is in no list of agents', sorted(agents()))
    page.get_by_role('button', name='New work').first.click()

    lead = page.get_by_test_id('ws-start'); lead.wait_for(timeout=soon); shot('lead'); lead.get_by_role('textbox').first.fill(GOAL); send = lead.get_by_role('button', name='Send')
    until(60, send.is_enabled) or out(False, 'the goal can be sent', lead.inner_text()); send.click()
    try: lead.wait_for(state='detached', timeout=soon)
    except Exception: shot('no-lead'); out(False, 'the lead starts', lead.inner_text()); raise
    shot('started'); page.get_by_test_id('plan-begun').wait_for(timeout=240_000); page.get_by_role('button', name='Read the plan').click()
    plan = page.get_by_role('dialog', name=re.compile('^The plan of')); plan.wait_for(); shot('plan'); out('writes the file' in plan.inner_text(), 'the plan says who helps', plan.inner_text())
    out(plan.get_by_role('button', name='Approve').count() == 0, 'nothing is approved in the plan'); page.keyboard.press('Escape'); plan.wait_for(state='detached', timeout=soon)
    page.get_by_role('tab', name='Chat').click(); row('Tech Lead'); shot('chat')
    out(until(120, lambda: 'helper-1' in agents()), 'a helper comes, and nobody had to say yes', sorted(agents())); page.get_by_role('tab', name='Board').click(); page.wait_for_timeout(6000); shot('board')
    out(page.get_by_test_id('kanban-card').filter(has_text='Write the word done').count(), 'the Board has the ticket'); page.get_by_role('tab', name='Chat').click()
    talk.filter(has_text='Finished. The word done stands in made.txt.').first.wait_for(timeout=300_000); shot('finished'); out(True, 'the lead says that it is finished')
    repos = hub('/user/repos'); out(len(repos) == 1, 'the project is a repository on the Git server', [r['full_name'] for r in repos]); at_ = '/repos/' + repos[0]['full_name']
    i, c = hub(at_ + '/issues/1'), hub(at_ + '/issues/1/comments'); out(i['state'] == 'closed' and len(c) == 1 and 'helper-1' in c[0]['body'], 'the ticket is closed, with the word of the helper', [i['title'], i['state']] + [x['body'] for x in c])
    log = [x['commit']['message'] for x in hub(at_ + '/commits?limit=3')]; out(any('The word done, #1' in x for x in log), 'what the helper made is on the Git server', log)
    out(until(60, lambda: list(agents()) == ['lead']), 'the helper is gone, the lead is there', sorted(agents())); page.get_by_role('tab', name='Changes').click(); page.wait_for_timeout(4000); shot('changes')

    if sh('docker exec work test -s /etc/agenity/environment.md').returncode == 0:
        r = sh("docker exec work sh -c 'grep -l \"OpenOva[ ]Sovereign\" /proc/[0-9]*/cmdline'").stdout.split(); out(r, 'the lead hears about the platform', r)  # the brackets: not this command itself
    if BUILTIN:
        r = sh("docker exec work sh -c 'ps -eo rss,args | grep [g]itea'").stdout; out(' web' in r, 'the Git server is a program in the workspace, with KB of memory', r)
        r = sh('docker exec work sh -c "cat /proc/net/tcp | cut -c7-20 | grep :5BB8; cat /proc/net/tcp6 | grep -c :5BB8"').stdout.split(); out(r[:1] == ['0100007F:5BB8'], 'only the workspace itself reaches it', r)  # 5BB8 is 23480
    # a new Pod: another container on the same volume
    page.get_by_role('tab', name='Chat').click(); row('Tech Lead'); talk.filter(has_text='Finished.').first.wait_for(timeout=soon); said = talk.all_inner_texts()
    out(len(said) >= 3 and sum('Finished. The word done' in x for x in said) == 1, 'the conversation has each message once', said)
    t = time.time(); must('docker restart -t 30 work'); around(); page.goto(B + '/app/')
    ok = until(150, lambda: agents()['lead'].get('live') and not agents()['lead'].get('coming_back')); out(ok, f'after a restart the lead is back ({time.time() - t:.0f} s)', {k: v for k, v in (agents().get('lead') or {}).items() if k in ('live', 'coming_back', 'halt', 'plan')})
    page.wait_for_timeout(4000); shot('after-restart'); out(page.get_by_test_id('setup').count() == 0, 'the four steps are not asked again')
    page.get_by_role('tab', name='Chat').click(); row('Tech Lead'); talk.filter(has_text='Finished.').first.wait_for(timeout=soon); out(talk.all_inner_texts()[:len(said)] == said, 'the conversation is still there', [len(said), talk.count()])
    # who wants to be asked first is asked, and nobody starts before the yes
    asks = page.request.put(B + '/api/v1/setup', data={'ask_first': True}); out(asks.ok and asks.json()['ask_first'], 'the person wants to be asked before bigger work', asks.status)
    page.get_by_test_id('chat-box').fill('Once more: ' + GOAL); page.get_by_test_id('chat-send').click()
    out(until(240, lambda: len(hub(at_ + '/issues?state=all')) == 2), 'the lead works on after the restart, still signed in', [x['title'] for x in hub(at_ + '/issues?state=all')]); shot('works-on')
    page.get_by_test_id('plan-line').wait_for(timeout=240_000); page.wait_for_timeout(8000); shot('asks-first'); out(list(agents()) == ['lead'], 'before the yes nobody else is there', sorted(agents()))
    page.get_by_test_id('chat-box').fill('Yes, go. I agree to the plan.'); page.get_by_test_id('chat-send').click(); out(until(120, lambda: 'helper-1' in agents()), 'a helper comes after the yes', sorted(agents()))
    out(until(180, lambda: list(agents()) == ['lead']), 'and goes when its work is done', sorted(agents()))
    row('Agenity'); hears('I pass it on', 'the conversation with Agenity is still there too'); says('Please thank the lead for the good work'); hears('I have told the lead', 'it passes a message on to the lead', 240_000)
    row('Tech Lead'); hears('Please thank the lead for the good work', 'the lead has the words of the person', 240_000); row('Agenity'); shot('passed-on')
    page.set_viewport_size({'width': 390, 'height': 844}); page.wait_for_timeout(1500); shot('phone'); w = page.evaluate('document.documentElement.scrollWidth'); out(w <= 390, 'it fits on a phone', w)


around()
r = sh('docker exec work curl -s -m 5 -o /dev/null -w "%{http_code} %{exitcode}" https://example.net/').stdout; out(r.strip() == '000 28', 'what is not allowed out gets no answer', r)
out(True, 'the programs', sh('docker exec work sh -c "agenity version; claude --version"').stdout)
with sync_playwright() as p:
    page = p.chromium.launch().new_page(viewport={'width': 1440, 'height': 900}, locale='en-GB'); page.set_default_timeout(20000)
    page.on('pageerror', lambda e: out(False, 'an error on the page', e))
    try: walk(page)
    except Exception as e:
        page.screenshot(path='shots/99-failed.png'); out(False, 'the person cannot go on', f'{type(e).__name__} {e}'[:300]); print(page.locator('body').inner_text()[:3000])
        print(sh('docker exec work tail -n 12 /tmp/said.txt').stdout[:6000]); print(sh("docker exec work sh -c 'cut -d\" \" -f2- /tmp/asked.txt | sort | uniq -c | sort -rn | head -20'").stdout)
print(sh('docker logs work 2>&1 | grep -v "eyJ" | grep -iE "error|fail|warn|cannot|refus" | cut -c1-240 | tail -25').stdout)
# three more agents that are signed in: do they leave the half processor free again?
cpu = lambda: int(sh('docker exec work cat /sys/fs/cgroup/cpu.stat').stdout.split()[1]) / 1e6
if not bad:
    made = [ask('POST', B + '/api/v1/sessions', body={'name': f'load-{i}', 'agent': 'claude-code'}) for i in range(3)]; last, each = cpu(), []
    for _ in range(5): time.sleep(15); now = cpu(); each.append(round(now - last, 1)); last = now
    out(all(c in (200, 201) for c, _ in made) and len(agents()) == 4 and each[-1] < 2, 'three more agents start, and then the processor is free: its seconds in each 15 s (7.5 is all)', [each, sorted(agents()), [r[:120] for c, r in made if c not in (200, 201)]])
heard = [e for e in api('/api/v1/events?limit=500').get('events') or [] if e.get('kind') == 'tool_refused']; out(not heard, 'no agent was refused a tool', [e.get('body') for e in heard])
print('RESULT first', 'BAD: ' + '; '.join(bad) if bad else 'nothing BAD'); sys.exit(bool(bad))
