"""The first hour of a person in the new app (Home, Inbox, Agents, Board, Library), in a real browser and by taps alone: the four steps, the sign-in to Claude, a
real Git server, a goal, the plan, a helper, the ticket, the first question on Home and its answer, how far it is, a restart.
Claude Code is the real one of the image, and the Git server is a real Gitea; only the servers of Claude are a stand-in (first_new_server.py). All data is made up.

  first_new.py <image> [builtin] [phone]          the finished image, as the chart of OpenOva starts it: half a processor, no containers, and what is not allowed out
                                                  gets no answer. builtin: the person takes the built-in Git server. phone: all of it at 390, else at 1360
  first_new.py --here <program> <gitea> <claude>  a trial without a container: the program runs on this machine, with a way out that leads to the stand-in alone.
          <folder> [builtin] [phone]              What only a container shows (the closed way out, the half processor) is not looked at then"""
import hashlib, json, os, re, shutil, signal, subprocess, sys, time, urllib.error, urllib.parse, urllib.request
from playwright.sync_api import sync_playwright

HERE = sys.argv[1] == '--here'
if HERE: PROGRAM, GITEA, CLAUDE, ROOT = map(os.path.abspath, sys.argv[2:6]); MORE, IMG = sys.argv[6:], ''
else: IMG, MORE, ROOT = sys.argv[1], sys.argv[2:], '/tmp'
BUILTIN, PHONE = 'builtin' in MORE, 'phone' in MORE
WIDE, HIGH = (390, 844) if PHONE else (1360, 900)
SHOTS = (ROOT + '/out/' if HERE else '') + 'shots'; os.makedirs(SHOTS, exist_ok=True)
sh = lambda c: subprocess.run(c, shell=True, capture_output=True, text=True)
PORT, CA = 8080 if not HERE else 18080, ROOT + '/ca'
B, S, bad, began = f'http://127.0.0.1:{PORT}', ROOT + '/state', [], time.time()
HOSTS = ['platform.claude.com', 'api.anthropic.com', 'console.anthropic.com', 'claude.ai', 'claude.com', 'mcp-proxy.anthropic.com']
VERSION, SUM = '1.21.11', '238056fa4616633a9ec5a358aac75275bd3f271d5e5238af3dd5f22c713fe97e'
GOAL = 'Please write the word done into a new file.'
TITLE = 'Write the word done'


def out(ok, name, more=''):
    if not ok: bad.append(name)
    print(f'RESULT first_new {"ok " if ok else "BAD"} {name}: {" ".join(str(more).split())[:500]} ({time.time() - began:.0f} s)', flush=True)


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
must(f'mkdir -p {CA} && cd {CA} && openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=try" -keyout ca.key -out ca.pem -addext basicConstraints=critical,CA:TRUE 2>/dev/null'
     ' && openssl req -newkey rsa:2048 -nodes -subj "/CN=platform.claude.com" -keyout server.key -out server.csr 2>/dev/null')
open(CA + '/ext', 'w').write('subjectAltName=' + ','.join('DNS:' + h for h in HOSTS) + '\n')
must(f'cd {CA} && openssl x509 -req -in server.csr -CA ca.pem -CAkey ca.key -CAcreateserial -days 2 -extfile ext -out server.pem 2>/dev/null && chmod -R a+rX . && chmod a+r *.key')

# a Git server with one person, and the token that the page tells them to make
G = '127.0.0.1' if HERE else must("docker network inspect bridge -f '{{(index .IPAM.Config 0).Gateway}}'"); GIT, at = f'http://{G}:3400', ROOT + '/gitea'
if not BUILTIN:
    must(f'mkdir -p {at}/work')
    if HERE: shutil.copy(GITEA, at + '/gitea')
    else:
        must(f'curl -fsSL --retry 3 -o {at}/gitea https://dl.gitea.com/gitea/{VERSION}/gitea-{VERSION}-linux-amd64 && chmod 755 {at}/gitea')
        if hashlib.sha256(open(at + '/gitea', 'rb').read()).hexdigest() != SUM: sys.exit('this is another Gitea')
    open(at + '/app.ini', 'w').write(f'RUN_MODE = prod\n[server]\nHTTP_ADDR = 0.0.0.0\nHTTP_PORT = 3400\nROOT_URL = {GIT}/\nDISABLE_SSH = true\nOFFLINE_MODE = true\n[database]\nDB_TYPE = sqlite3\nPATH = {at}/gitea.db\n[security]\nINSTALL_LOCK = true\n[log]\nLEVEL = Error\n')
    run = f'cd {at} && GITEA_WORK_DIR={at}/work HOME={at}/work ./gitea --config {at}/app.ini '
    must(run + 'migrate'); must(run + 'admin user create --username ada --email ada@example.org --password made-up-word-1 --must-change-password=false')
    TOKEN = must(run + 'admin user generate-access-token --username ada --token-name agenity --scopes read:user,read:organization,write:repository,write:issue,write:user --raw').split('\n')[-1]
    # its shell must not hold the output of this walk: who reads that would wait for ever
    subprocess.Popen(run + 'web', shell=True, start_new_session=True, stdin=subprocess.DEVNULL, stdout=open(at + '/log', 'w'), stderr=subprocess.STDOUT)
    if not until(60, lambda: ask('GET', GIT + '/api/healthz')[0] == 200): sys.exit('Gitea does not answer')
IN = '/var/chepherd/state' if not HERE else S  # the state as the workspace itself sees it
NOTES = ROOT + '/notes' if HERE else '/tmp'  # where the stand-in writes, and where it hears that the walk has seen its helper
work = lambda c: sh(c) if HERE else sh(f'docker exec work sh -c {json.dumps(c).replace("$", chr(92) + "$").replace("`", chr(92) + "`")}')


def hub(p):
    if not BUILTIN: return json.loads(ask('GET', GIT + '/api/v1' + p, TOKEN)[1])
    c = json.loads(work(f'cat {IN}/built-in-git/credentials.json').stdout)
    return json.loads(work(f"curl -s -u {c['admin_user']}:{c['admin_pass']} '{c['clone_url_base']}/api/v1{p}'").stdout)


# the home on the volume and the placeholder, as the first container of the chart writes them
trust = {'hasTrustDialogAccepted': True, 'hasCompletedProjectOnboarding': True}
must(f'mkdir -p {S}/claude-home/.claude {ROOT}/lookup {ROOT}/repo')
json.dump({'hasCompletedOnboarding': True, 'bypassPermissionsModeAccepted': True, 'autoPermissionsNotificationCount': 99, 'projects': {'/var/chepherd/repo': trust, '/home/chepherd': trust, ROOT + '/repo': trust, ROOT + '/home': trust}}, open(f'{S}/claude-home/.claude.json', 'w'))
json.dump({'claudeAiOauth': {'accessToken': 'daemon-lookup-placeholder', 'expiresAt': 4102444800000}}, open(ROOT + '/lookup/credentials.json', 'w'))
runs = {}  # what runs on this machine in a trial
if not HERE:
    must(f'sudo chown -R 1000:1000 {S} /tmp/lookup /tmp/repo')
    must('docker run -d --name work --user 1000:1000 --cpus 0.5 --memory 2g -p 8080:8080 ' + ' '.join(f'--add-host {h}:127.0.0.1' for h in HOSTS) +
         f' -v {S}:/var/chepherd/state -v {S}/claude-home/.claude:/home/chepherd/.claude -v /tmp/repo:/var/chepherd/repo -v /tmp/lookup:/var/chepherd/daemon-lookup:ro -v /tmp/ca:/tmp/ca:ro '
         '-e AGENITY_AGENTS_BESIDE=1 -e CHEPHERD_AUTH_MODE=none -e CHEPHERD_DEFAULT_MODEL=claude-opus-4-7 -e KUBERNETES_SERVICE_HOST= -e KUBERNETES_SERVICE_PORT= -e KUBERNETES_PORT= -e ENABLE_TOOL_SEARCH=false '
         '-e CHEPHERD_CLAUDE_CREDS_PATH=/var/chepherd/daemon-lookup/credentials.json -e NODE_EXTRA_CA_CERTS=/tmp/ca/ca.pem --entrypoint sh ' + IMG +
         """ -c 'ln -sfn /var/chepherd/state/claude-home/.claude.json /home/chepherd/.claude.json && exec /usr/local/bin/chepherd-entrypoint "$@"' workspace """
         'run --headless --listen 0.0.0.0:8080 --state-dir /var/chepherd/state --cwd /var/chepherd/repo --no-shepherd --agent claude-code')
    must('docker cp ' + os.path.join(os.path.dirname(os.path.abspath(__file__)), 'first_new_server.py') + ' work:/tmp/first_server.py')


def around():
    """the stand-in, and the closed way out: no answer, as a network rule drops it. The Git server is allowed"""
    if HERE:
        os.makedirs(ROOT + '/notes', exist_ok=True); os.makedirs(ROOT + '/home', exist_ok=True); os.makedirs(ROOT + '/bin', exist_ok=True)
        for name, file in (('claude', CLAUDE), ('gitea', GITEA)):
            if not os.path.lexists(f'{ROOT}/bin/{name}'): os.symlink(file, f'{ROOT}/bin/{name}')
        for name in ('.claude', '.claude.json'):
            if not os.path.lexists(f'{ROOT}/home/{name}'): os.symlink(f'{S}/claude-home/{name}', f'{ROOT}/home/{name}')
        if 'server' not in runs:
            runs['server'] = subprocess.Popen([sys.executable, os.path.join(os.path.dirname(os.path.abspath(__file__)), 'first_new_server.py'), 'lead', '18443', CA, ROOT + '/notes', '18444'], stdout=open(ROOT + '/out/server.log', 'a'), stderr=subprocess.STDOUT)
        door = 'http://127.0.0.1:18444'
        env = {'HOME': ROOT + '/home', 'PATH': f'{ROOT}/bin:' + os.environ['PATH'], 'LANG': 'C.UTF-8', 'TMPDIR': os.environ.get('TMPDIR', ROOT), 'AGENITY_AGENTS_BESIDE': '1', 'CHEPHERD_AUTH_MODE': 'none', 'AGENITY_AUTH_MODE': 'none', 'CHEPHERD_FORCE_BAREEXEC': '1', 'CHEPHERD_DEFAULT_MODEL': 'claude-opus-4-7', 'ENABLE_TOOL_SEARCH': 'false',
               'CHEPHERD_CLAUDE_CREDS_PATH': ROOT + '/lookup/credentials.json', 'NODE_EXTRA_CA_CERTS': CA + '/ca.pem', 'SSL_CERT_FILE': CA + '/ca.pem', 'HTTPS_PROXY': door, 'HTTP_PROXY': door, 'NO_PROXY': '127.0.0.1,localhost'}
        runs['work'] = subprocess.Popen([PROGRAM, 'run', '--headless', '--listen', f'127.0.0.1:{PORT}', '--mcp-listen', f'127.0.0.1:{PORT + 1}', '--state-dir', S, '--cwd', ROOT + '/repo', '--no-shepherd', '--agent', 'claude-code'], env=env, stdin=subprocess.DEVNULL, stdout=open(ROOT + '/out/daemon.log', 'a'), stderr=subprocess.STDOUT)
    else:
        must('docker exec -u 0 -d work python3 /tmp/first_server.py lead')
        pid = must("docker inspect -f '{{.State.Pid}}' work")
        for rule in (f'-d {G} -p tcp --dport 3400 -j ACCEPT', '-p tcp --syn -j DROP', '-p udp --dport 443 -j DROP'): must(f'sudo nsenter -t {pid} -n iptables -A OUTPUT -o eth0 {rule}')
    if not until(60, lambda: ask('GET', B + '/healthz')[0] == 200): sys.exit('the workspace does not answer: ' + logs()[-3000:])


logs = lambda: open(ROOT + '/out/daemon.log').read() if HERE else sh('docker logs work 2>&1').stdout
def again():
    """a new Pod: another container on the same volume"""
    if HERE: runs['work'].send_signal(signal.SIGTERM); runs['work'].wait(60)
    else: must('docker restart -t 30 work')
    around()


def walk(page):
    n = [0]; soon = 90_000
    def shot(name): n[0] += 1; page.screenshot(path=f'{SHOTS}/{n[0]:02d}-{name}.png')
    def tap(l):  # nothing is typed but words, and nothing is reached by a key
        if not PHONE: return l.click()
        shuts = page.get_by_test_id('in-notice').get_by_role('button', name='Close', exact=True)  # it goes by itself after twelve seconds, and lies over the top of the page until then
        if shuts.is_visible() and page.get_by_role('dialog').count() == 0:
            try: shuts.tap(timeout=2000)
            except Exception: pass
        l.tap()
    has = lambda place, words, ms=soon: place.filter(has_text=re.compile(words) if isinstance(words, str) else words).first.wait_for(timeout=ms)
    page.goto(B + '/?token=sso')  # the bare address, as a person types it
    setup = page.get_by_role('region', name='Set up Agenity', exact=True); setup.wait_for(timeout=soon); shot('setup')
    out(urllib.parse.urlsplit(page.url).path == '/app/', 'the bare address opens the setup', page.url)
    part = lambda name: setup.get_by_role('region', name=re.compile('^(✓|\\d)? ?' + name)).first
    step = lambda name: setup.get_by_role('button', name=re.compile('^(✓|\\d)? ?' + name))
    go = lambda name='Next': tap(setup.get_by_role('button', name=name, exact=True))
    fits = lambda what: out(page.evaluate('document.documentElement.scrollWidth') <= WIDE, f'{what} fits on the screen', page.evaluate('document.documentElement.scrollWidth'))
    fits('the setup')

    go(); page.wait_for_timeout(800); out('Connect a subscription first' in setup.inner_text(), 'without a subscription it says what is missing')
    dialog = page.get_by_role('dialog', name=re.compile('^Sign in to Claude'))
    def link():
        rows = dialog.locator('.xterm-rows'); has(rows, 'Paste code here if prompted >')  # the screen of a program has no names
        text = ''.join(rows.locator('> div').all_text_contents()); m = re.search(r'(?:authorize\?z-|[?&]state=)([\w-]+)', text)
        out(m, 'Claude Code itself shows its link', text[:260]); return m[1]
    def types(code): tap(dialog.locator('.xterm')); page.keyboard.type(code); page.keyboard.press('Enter')
    tap(part('Subscriptions').get_by_role('button', name='Claude').first); state = link(); shot('claude')
    types('wrong-code#' + state); retry = dialog.get_by_role('button', name='Try again'); retry.wait_for(timeout=soon); shot('wrong-code')
    out(True, 'a wrong code: it says so, and offers another try', dialog.inner_text()[-300:]); tap(retry); page.wait_for_timeout(1500); types('good-code#' + link())
    dialog.wait_for(state='detached', timeout=soon); has(step('Subscriptions'), 'Claude'); shot('subscription'); out(True, 'the dialog closes by itself, and the subscription is there', step('Subscriptions').inner_text())
    seen = logs() + sh(('' if HERE else 'sudo ') + f'grep -rlE "sk-ant-(oat|ort)01-standin" {S} 2>/dev/null').stdout
    out('sk-ant-' not in seen, 'no log holds the sign-in; it lies in', [l for l in seen.split('\n') if l.startswith(S)])
    go()

    if BUILTIN:
        has(step('Git accounts'), 'The built-in Git server'); shot('git'); out(True, 'the built-in Git server is connected already', part('Git accounts').inner_text()); go()
    else:
        git = part('Git accounts'); has(git, 'The built-in Git server' if not HERE else 'Git'); tap(git.get_by_role('button', name='Add a Git account')); tap(git.get_by_role('button', name='Gitea'))
        git.get_by_label('Address of your server').fill(GIT); git.get_by_label('Token', exact=True).fill(TOKEN); shot('git')
        tap(git.get_by_role('button', name='Save + Connect')); has(step('Git accounts'), 'ada'); out(True, 'the Git account is there', step('Git accounts').inner_text()); go()
    page.wait_for_timeout(1500); shot('places'); places = part('Where agents run'); out(places.get_by_role('checkbox', name='This installation').is_checked(), 'the place is chosen already', places.inner_text()); go()
    page.wait_for_timeout(1500); shot('voice'); voice = part('Voice'); has(voice, 'Choose a voice'); out(voice.get_by_role('radio').and_(page.locator(':checked')).count() == 1 and voice.get_by_role('textbox').count() == 0, 'the voice is one question, and is answered already', voice.inner_text()); go('Begin')

    # ─── the places of the app, as a person finds them ─────────────
    main, nav = page.get_by_role('main'), page.get_by_role('navigation', name='Agenity')
    name = lambda x: nav.get_by_role('link', name=re.compile(f'^{x}\\b')).first
    back, talks = page.get_by_role('button', name=re.compile('Choose somebody else$')), page.get_by_role('navigation', name='Your agents')
    def to(x):
        tap(name(x)); page.wait_for_timeout(900)
    def talk(who):
        label = 'Your conversation with Agenity' if who == 'Agenity' else re.compile('^Your conversation with the Tech Lead')
        area = page.get_by_role('region', name=label)
        if not re.search(r'#/agents(/chat.*)?$', page.url): to('Agents')
        if not area.is_visible():
            until(20, lambda: talks.is_visible() or back.is_visible())
            if not talks.is_visible(): tap(back)
            tap(talks.locator('a, button').filter(has_text=who).first)
        area.wait_for(timeout=soon); page.wait_for_timeout(500); return area
    def views(x):
        """a tab of the page Agents"""
        if '#/agents' not in page.url: to('Agents')
        tap(main.get_by_role('link', name=x, exact=True).first); page.wait_for_timeout(900)
    message = page.get_by_role('log', name='Messages').get_by_role('article')
    def says(text): page.get_by_role('textbox', name=re.compile('^Message to ')).fill(text); tap(page.get_by_role('button', name='Send', exact=True))
    def hears(words, what, ms=180_000): t = time.time(); message.filter(has_text=re.compile(words)).last.wait_for(timeout=ms); out(True, what, f'{time.time() - t:.1f} s: ' + message.last.inner_text())
    def far():
        """[proven, all]. When nothing is left the page says one number: all of them"""
        left, of, every = re.search(r'(\d+) of (\d+) points? left|All (\d+) points? are done', main.inner_text()).groups()
        return [int(every), int(every)] if every else [int(of) - int(left), int(of)]
    asks, item = main.get_by_test_id('in-row'), page.get_by_test_id('in-item')  # what waits for the person, and the one that is open
    def leaves():
        shut = page.get_by_role('button', name='Close the conversation', exact=True)
        if shut.is_visible(): tap(shut)
    def leaves():
        shut = page.get_by_role('button', name='Close the conversation', exact=True)
        if shut.is_visible(): tap(shut)
    of_project = lambda: page.goto(re.sub(r'\?[^#]*', '', page.url).split('#')[0] + f'?project={project()}#/home')
    project = lambda: next(a['team'] for a in agents().values() if a.get('team'))

    # Agenity itself, above the projects: the setup ends with it
    page.get_by_role('heading', name='What shall we do?').wait_for(timeout=soon); page.wait_for_timeout(1000); shot('agenity'); fits('the first page')
    says('How far are my projects?'); hears('I looked: there is no project', 'Agenity itself looks at the projects and answers')
    says('And what can you do?'); hears('I pass it on', 'it answers the next one in the same conversation')
    out(agents() == {}, 'it is in no list of agents', sorted(agents()))

    # ─── the first project ─────────────────────────────────────────
    lead = page.get_by_role('region', name='What do you want to get done?')
    def begins():
        to('Home'); shot('home-empty'); fits('Home before the first project'); tap(main.get_by_role('button', name='New work', exact=True).first)
    out(all(x['is'] == 0 for x in api('/api/v1/rules/limits')['limits'] if x['id'] in ('ask-first', 'agents-ask', 'tools-ask', 'steps-ask', 'circles-ask', 'readers-ask', 'proof-ask')), 'nobody is asked for a yes unless a person switched it on')
    first = ask('PUT', B + '/api/v1/rules/limits', body={'limit': 'proof-ask', 'value': 1, 'known': True}); out(first[0] == 200, 'this person wants to look at finished tickets', first[1][:200] if first[0] != 200 else '')
    begins(); lead.wait_for(timeout=soon); shot('new-work'); fits('New work'); lead.get_by_role('textbox').first.fill(GOAL); send = lead.get_by_role('button', name='Send', exact=True)
    until(60, send.is_enabled) or out(False, 'the goal can be sent', lead.inner_text()); tap(send)
    try: lead.wait_for(state='detached', timeout=soon)
    except Exception: shot('no-lead'); out(False, 'the lead starts', lead.inner_text()); raise
    shot('started')
    if PHONE: page.wait_for_timeout(1500); to('Home')  # there the line about the plan stands over the page, and not over a conversation
    page.get_by_role('button', name=re.compile('^Read (it|the plan)$')).first.wait_for(timeout=240_000); tap(page.get_by_role('button', name=re.compile('^Read (it|the plan)$')).first)
    plan = page.get_by_role('dialog', name=re.compile('^The plan of')); plan.wait_for(); shot('plan'); out('writes the file' in plan.inner_text(), 'the plan says who helps', plan.inner_text())
    out(plan.get_by_role('button', name='Approve').count() == 0, 'nothing is approved in the plan'); tap(plan.get_by_role('button', name='Close')); plan.wait_for(state='detached', timeout=soon)
    talk('Tech Lead'); shot('conversation')
    out(until(120, lambda: 'helper-1' in agents()), 'a helper comes, and nobody had to say yes', sorted(agents()))
    views('Terminal'); shot('team'); fits('the terminals as tiles'); out(until(20, lambda: sum(x.strip().startswith('helper-1') for x in main.get_by_test_id('agent-tile').all_inner_texts()) == 1), 'the helper is a tile among the terminals', main.inner_text()[:400])
    to('Board'); card = main.get_by_role('link', name=re.compile(TITLE)); card.first.wait_for(timeout=soon); page.wait_for_timeout(2500); shot('board'); fits('the Board'); out(card.count() == 1, 'the Board has the ticket', main.inner_text()[:300])

    # ─── the first question of the project waits in the Inbox ──────
    of_project(); page.wait_for_timeout(1500); shot('home'); fits('Home'); before = far()
    leaves(); to('Inbox'); work(f'touch {NOTES}/seen'); asks.filter(has_text=TITLE).first.wait_for(timeout=120_000); page.wait_for_timeout(1000); shot('inbox'); fits('the Inbox')
    one = asks.filter(has_text=TITLE).first; out(re.search(r'\d', name('Inbox').inner_text()), 'the Inbox asks whether the ticket works, and its name counts it', [one.inner_text(), name('Inbox').inner_text()])
    tap(one); item.wait_for(); page.wait_for_timeout(800); shot('inbox-item'); fits('one of the Inbox'); out('work' in item.inner_text().lower(), 'it says what is asked', item.inner_text()[:400])
    tap(item.get_by_role('link', name=re.compile(TITLE)).or_(item.get_by_role('link', name=re.compile('icket'))).first); sheet = page.get_by_role('dialog', name=TITLE, exact=True); sheet.wait_for(); page.wait_for_timeout(1500); shot('ticket'); fits('the ticket')
    out('made.txt is in the project and holds the word done' in sheet.inner_text() and 'made.txt is written.' in sheet.inner_text(), 'the ticket says when it is proven, and what the helper said', sheet.inner_text()[:500])
    tap(sheet.get_by_role('button', name='It works', exact=True)); has(sheet, 'is proven, by your word', 30_000); shot('it-works'); tap(sheet.get_by_role('button', name='Close')); sheet.wait_for(state='detached')
    of_project(); ok = until(30, lambda: far()[0] == before[0] + 2); shot('home-proven'); out(ok, 'the number on Home goes up by its two points', [before, far()])
    to('Inbox'); out(until(20, lambda: asks.filter(has_text=TITLE).count() == 0), 'and nothing waits any more', main.inner_text()[:400])
    def under():
        """what stands under the question in the Inbox, once it is done"""
        to('Inbox'); tap(page.get_by_role('link', name='Done', exact=True).or_(page.get_by_role('tab', name='Done', exact=True)).first); one = asks.filter(has_text=TITLE).first; one.wait_for(timeout=soon); tap(one); item.wait_for()
        ok = until(60, lambda: 'Finished. The word done stands in made.txt.' in item.inner_text()); page.wait_for_timeout(500); return ok, item.inner_text()
    ok, words = under(); shot('finished'); out(ok, 'the lead says under the question that it is finished', words[-300:]); page.goto(page.url.split('#')[0] + '#/home')
    repos = hub('/user/repos'); out(len(repos) == 1, 'the project is a repository on the Git server', [r['full_name'] for r in repos]); at_ = '/repos/' + repos[0]['full_name']
    mine = lambda: [i for i in hub(at_ + '/issues?state=all&type=issues') if i['title'] == TITLE]
    i = mine()[0]; c = hub(f"{at_}/issues/{i['number']}/comments"); out(i['state'] == 'closed' and any('helper-1' in x['body'] for x in c), 'the ticket is closed, with the word of the helper', [i['title'], i['state']] + [x['body'] for x in c])
    log = [x['commit']['message'] for x in hub(at_ + '/commits?limit=5')]; out(any('The word done, #' in x for x in log), 'what the helper made is on the Git server', log)
    out(until(60, lambda: list(agents()) == ['lead']), 'the helper is gone, the lead is there', sorted(agents()))
    views('Terminal'); tap(main.locator('[data-testid=agent-tile][data-agent=lead]').get_by_role('link')); page.wait_for_timeout(1500); shot('terminal')
    views('Results'); has(main, 'As of', 30_000); page.wait_for_timeout(1000); every = main.get_by_text(re.compile(r'^(All \d+ files|The file) in this folder$'))
    file = main.get_by_role('button', name=re.compile('made.txt$')).last
    if not file.is_visible() and every.count(): tap(every.first); page.wait_for_timeout(500)
    shot('files'); fits('the files'); out(file.is_visible(), 'the files of the lead have what the helper made', main.inner_text()[:400])

    if not HERE and work('test -s /etc/agenity/environment.md').returncode == 0:
        r = sh("docker exec work sh -c 'grep -l \"OpenOva[ ]Sovereign\" /proc/[0-9]*/cmdline'").stdout.split(); out(r, 'the lead hears about the platform', r)  # the brackets: not this command itself
    if BUILTIN and not HERE:
        r = work('ps -eo rss,args | grep [g]itea').stdout; out(' web' in r, 'the Git server is a program in the workspace, with KB of memory', r)
        r = sh('docker exec work sh -c "cat /proc/net/tcp | cut -c7-20 | grep :5BB8; cat /proc/net/tcp6 | grep -c :5BB8"').stdout.split(); out(r[:1] == ['0100007F:5BB8'], 'only the workspace itself reaches it', r)  # 5BB8 is 23480
    # ─── a restart ─────────────────────────────────────────────────
    talk('Tech Lead'); message.filter(has_text='I made a plan.').first.wait_for(timeout=soon); said = message.all_inner_texts()
    out(len(said) >= 2 and sum('I made a plan.' in x for x in said) == 1 and not any('Finished. The word done' in x for x in said), 'the conversation has each message once, and nothing of the Inbox', said)
    t = time.time(); again(); page.goto(B + '/app/')
    ok = until(150, lambda: agents()['lead'].get('live') and not agents()['lead'].get('coming_back')); out(ok, f'after a restart the lead is back ({time.time() - t:.0f} s)', {k: v for k, v in (agents().get('lead') or {}).items() if k in ('live', 'coming_back', 'halt', 'plan')})
    page.wait_for_timeout(4000); shot('after-restart'); out(setup.count() == 0, 'the four steps are not asked again')
    of_project(); out(until(60, lambda: far() == [before[0] + 2, before[1]]), 'Home still says how far it is', far())
    ok, words = under(); out(ok, 'after a restart the answer still stands under its question', words[-200:]); page.goto(page.url.split('#')[0] + '#/home'); talk('Tech Lead'); message.filter(has_text='I made a plan.').first.wait_for(timeout=soon); out([x for x in message.all_inner_texts()][:len(said)] == said, 'the conversation is still there', [len(said), message.count()])
    # who wants to be asked first is asked, and nobody starts before the yes
    first = page.request.put(B + '/api/v1/rules/limits', data={'limit': 'ask-first', 'value': 1, 'known': True}); out(first.ok and any(x['id'] == 'ask-first' and x['is'] == 1 for x in first.json().get('limits', [])), 'the person wants to be asked before bigger work', [first.status, first.text()[:200] if not first.ok else ''])
    says('Once more: ' + GOAL)
    out(until(240, lambda: len(mine()) == 2), 'the lead works on after the restart, still signed in', [x['title'] for x in mine()]); shot('works-on')
    page.get_by_text('Do you say yes to this plan?').first.wait_for(timeout=240_000); page.wait_for_timeout(8000); shot('asks-first'); out(list(agents()) == ['lead'], 'before the yes nobody else is there', sorted(agents()))
    says('Yes, go. I agree to the plan.'); out(until(120, lambda: 'helper-1' in agents()), 'a helper comes after the yes', sorted(agents()))
    out(until(180, lambda: list(agents()) == ['lead']), 'and goes when its work is done', sorted(agents()))
    of_project(); page.wait_for_timeout(1500); now = far(); leaves(); to('Inbox'); asks.filter(has_text=TITLE).first.wait_for(timeout=120_000); tap(asks.filter(has_text=TITLE).first); item.wait_for()
    tap(item.get_by_role('button', name='It does not work', exact=True)); item.get_by_role('textbox').first.fill('It says Done, with a large letter.'); shot('does-not-work'); tap(item.get_by_role('button', name='Send', exact=True).first)
    page.wait_for_timeout(1500); shot('said-no'); tap(page.get_by_role('button', name='Close', exact=True).last); gone = until(30, lambda: asks.filter(has_text=TITLE).count() == 0); of_project(); page.wait_for_timeout(1500)
    out(gone and far()[0] == now[0], 'what does not work leaves the Inbox, and counts nothing', [gone, now, far()])
    out(until(30, lambda: any(x['state'] == 'open' for x in mine())) and any('with a large letter' in x['body'] for i in mine() for x in hub(f"{at_}/issues/{i['number']}/comments")), 'the ticket is open, with what the person saw')
    talk('Agenity'); hears('I pass it on', 'the conversation with Agenity is still there too'); says('Please thank the lead for the good work'); hears('I have told the lead', 'it passes a message on to the lead', 240_000)
    says('How far are my projects?'); hears(r'I looked: \d+ of \d+ points are proven', 'Agenity says how far it is'); m = re.findall(r'I looked: (\d+) of (\d+)', message.last.inner_text()); of_project(); page.wait_for_timeout(1500); out(m and [int(x) for x in m[-1]] == far(), 'and that is the number on Home', [m, far()])
    talk('Tech Lead'); hears('Please thank the lead for the good work', 'the lead has the words of the person', 240_000); shot('passed-on')


around()
if not HERE:
    r = sh('docker exec work curl -s -m 5 -o /dev/null -w "%{http_code} %{exitcode}" https://example.net/').stdout; out(r.strip() == '000 28', 'what is not allowed out gets no answer', r)
    out(True, 'the programs', work('agenity version; claude --version').stdout)
with sync_playwright() as p:
    context = p.chromium.launch().new_context(viewport={'width': WIDE, 'height': HIGH}, locale='en-GB', has_touch=PHONE, is_mobile=PHONE); page = context.new_page(); page.set_default_timeout(20000)
    page.on('pageerror', lambda e: out(False, 'an error on the page', e))
    try: walk(page)
    except Exception as e:
        page.screenshot(path=SHOTS + '/99-failed.png'); out(False, 'the person cannot go on', f'{type(e).__name__} {e}'[:300]); print(page.locator('body').inner_text()[:3000])
        for path in ('/api/v1/chats/lead/messages', '/api/v1/inbox'): print('THE SERVER', path, json.dumps(api(path))[-2500:])
        page.reload(); page.wait_for_timeout(4000); page.screenshot(path=SHOTS + '/99-reloaded.png'); print('AFTER A RELOAD', page.locator('#content').inner_text()[-900:])
        notes = ROOT + '/notes' if HERE else '/tmp'
        print(work(f'tail -n 12 {notes}/said.txt').stdout[:6000]); print(work(f"cut -d' ' -f2- {notes}/asked.txt | sort | uniq -c | sort -rn | head -20").stdout)
print('\n'.join([l[:240] for l in logs().split('\n') if re.search('error|fail|warn|cannot|refus', l, re.I) and 'eyJ' not in l][-25:]))
# three more agents that are signed in: do they leave the half processor free again?
if not bad and not HERE:
    cpu = lambda: int(sh('docker exec work cat /sys/fs/cgroup/cpu.stat').stdout.split()[1]) / 1e6
    made = [ask('POST', B + '/api/v1/sessions', body={'name': f'load-{i}', 'agent': 'claude-code'}) for i in range(3)]; last, each = cpu(), []
    for _ in range(5): time.sleep(15); now = cpu(); each.append(round(now - last, 1)); last = now
    out(all(c in (200, 201) for c, _ in made) and len(agents()) == 4 and each[-1] < 2, 'three more agents start, and then the processor is free: its seconds in each 15 s (7.5 is all)', [each, sorted(agents()), [r[:120] for c, r in made if c not in (200, 201)]])
heard = [e for e in api('/api/v1/events?limit=500').get('events') or [] if e.get('kind') == 'tool_refused']; out(not heard, 'no agent was refused a tool', [e.get('body') for e in heard])
if HERE:
    for one in runs.values(): one.terminate()
    sh(f'pkill -f {ROOT}/gitea/app.ini')
print('RESULT first_new', 'BAD: ' + '; '.join(bad) if bad else 'nothing BAD'); sys.exit(bool(bad))
