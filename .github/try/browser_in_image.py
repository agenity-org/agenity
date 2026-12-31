"""Do the checks of a project have a real browser in the finished image of the workspace? A project whose walk opens a window with an extension: main, a branch that breaks
it, a branch that does not (docs/adr/0058). No agent and no model takes part: what stands in for an agent is a plain shell, because a round is only for what a session of
Agenity has pushed. All data is made up.

  browser_in_image.py <image> <fixture>                      the image, as the chart of OpenOva starts it: its user, folders and environment, 2 processors, 4 GiB, no swap, the usual
                                                             seccomp profile of docker, and a way out. <fixture> is internal/delivery/testdata/browser
  browser_in_image.py --here <program> <folder> <fixture>    a trial without a container: the program runs on this machine with the environment of this script, gitea is on its PATH.
                                                             What only a container shows is not looked at then
  browser_in_image.py --listen <card> <file>                 the script calls that itself, as root: which hosts were asked, by the names in the greetings of TLS"""
import json, os, re, signal, socket, struct, subprocess, sys, threading, time, urllib.error, urllib.request


def name_in(hello):
    """the host in the greeting of a TLS client, '' while not all of it is here"""
    number = lambda at: int.from_bytes(hello[at:at + 2], 'big')
    try:
        if hello[0] != 22 or hello[5] != 1: return '?'
        at = 43; at += 1 + hello[at]; at += 2 + number(at); at += 1 + hello[at]; at += 2
        while at + 4 <= len(hello):
            if number(at) == 0:
                name = hello[at + 9:at + 9 + number(at + 7)]
                return name.decode() if len(name) == number(at + 7) else ''
            at += 4 + number(at + 2)
    except IndexError: pass
    return ''


def listens(card, file):
    line = socket.socket(socket.AF_PACKET, socket.SOCK_RAW, socket.htons(3)); line.setsockopt(socket.SOL_SOCKET, 33, 64 << 20)  # 33: SO_RCVBUFFORCE
    line.bind((card, 0)); line.settimeout(1); calls, open_, told, ends = [], {}, 0, time.time() + 1200
    while time.time() < ends and not os.path.exists(file + '.stop'):
        try: p = line.recv(4096)  # the head of it is enough: the numbers in it say how much came
        except TimeoutError: p = b''
        now = time.time()
        if len(p) >= 54 and p[12:14] == b'\x08\x00' and p[23] == 6:
            t = 14 + (p[14] & 15) * 4; from_, to, seq = struct.unpack('!HHI', p[t:t + 8]); data = t + (p[t + 12] >> 4) * 4; many = 14 + int.from_bytes(p[16:18], 'big') - data
            if to == 443:
                key = (p[26:30], from_, p[30:34])
                if p[t + 13] & 2 or key not in open_: open_[key] = {'hello': b'', 'host': '', 'first': None, 'bytes': 0, 'from': now, 'to': now}; calls.append(open_[key])
                one = open_[key]
                if many > 0 and not one['host'] and len(one['hello']) < 16384: one['hello'] += p[data:data + many]; one['host'] = name_in(one['hello'])
            elif from_ == 443 and many > 0 and (one := open_.get((p[30:34], to, p[26:30]))):
                if one['first'] is None: one['first'] = seq
                came = (seq + many - one['first']) % 2 ** 32
                if came < 2 ** 31: one['bytes'] = max(one['bytes'], came); one['to'] = now
        if now - told > 1:
            told, hosts = now, {}
            for one in calls:
                h = hosts.setdefault(one['host'] or '?', {'calls': 0, 'bytes': 0, 'from': one['from'], 'to': 0})
                h['calls'] += 1; h['bytes'] += one['bytes']; h['from'] = min(h['from'], one['from']); h['to'] = max(h['to'], one['to'])
            json.dump(hosts, open(file + '.new', 'w')); os.chmod(file + '.new', 0o644); os.rename(file + '.new', file)


if sys.argv[1] == '--listen': sys.exit(listens(*sys.argv[2:4]))

HERE = sys.argv[1] == '--here'
if HERE: PROGRAM, ROOT, FIXTURE = map(os.path.abspath, sys.argv[2:5]); IMG = ''
else: IMG, FIXTURE, ROOT = sys.argv[1], os.path.abspath(sys.argv[2]), '/tmp/browser-in-image'
PORT = 18080 if HERE else 8080
B, S, NOTES, bad, began = f'http://127.0.0.1:{PORT}', ROOT + '/state', ROOT + '/hosts.json', [], time.time()
IN = S if HERE else '/var/chepherd/state'  # the state as the workspace itself sees it
HOME = ROOT + '/home' if HERE else '/home/chepherd'
LOGIN = ROOT + '/login.sh' if HERE else '/tmp/login.sh'
MODELS = ['platform.claude.com', 'api.anthropic.com', 'console.anthropic.com', 'claude.ai', 'claude.com', 'mcp-proxy.anthropic.com']  # nobody is asked there
STORES = ['storage.googleapis.com', 'playwright.download.prss.microsoft.com', 'cdn.playwright.dev']  # of browsers
MIB, MOST, ALL = 1 << 20, 4 << 30, 11.5 * 60
SAID = 'Harbour: 4 words, drawn with letters'
LACKS = re.compile(r"Executable doesn't exist|npx playwright install|Host system is missing|error while loading shared libraries|Missing X server|XServer running|socket\(\) failed|there is no display|"
                   r'needs a browser|libraries of the system are missing|could not be fetched|Chromium for Playwright \S+ is not here|Xvfb is not installed')
sh = lambda *c, **k: subprocess.run(c, capture_output=True, text=True, stdin=subprocess.DEVNULL, **k)
left = lambda most: max(5, min(most, began + ALL - time.time()))


def clean(text):
    """no secret stands in what is printed: no login in an address, no token, and of a commit its beginning"""
    text = re.sub(r'://[^/@\s"]+@', '://…@', str(text)); text = re.sub(r'\beyJ[\w.-]+|\bsk-[\w-]{8,}|\bgh[a-z]_\w+', '…', text)
    return re.sub(r'\b([0-9a-f]{8})[0-9a-f]{24,}\b', r'\1…', text)


def out(ok, name, more=''):
    if not ok: bad.append(name)
    print(f'RESULT browser {"ok " if ok else "BAD"} {name}: {" ".join(clean(more).split())[:700]} ({time.time() - began:.0f} s)', flush=True)
    return ok


def must(*c, **k):
    r = sh(*c, **k)
    if r.returncode: raise RuntimeError(clean(f'{" ".join(c)[:200]}: {r.returncode} {r.stdout[-400:]}{r.stderr[-800:]}'))
    return r.stdout.strip()


def ask(method, path, body=None):
    q = urllib.request.Request(B + path, data=json.dumps(body).encode() if body is not None else None, method=method, headers={'Content-Type': 'application/json'})
    try:
        with urllib.request.urlopen(q, timeout=left(90)) as r: return json.loads(r.read())
    except urllib.error.HTTPError as e: raise RuntimeError(f'{method} {path}: {e.code} {clean(e.read().decode())[:500]}')


def until(seconds, what):
    ends = time.time() + left(seconds)
    while time.time() < ends:
        try: r = what()
        except (OSError, ValueError): r = None  # it does not answer yet
        if r: return r
        time.sleep(0.5)


OWN = os.environ | {'HOME': HOME, 'PATH': f'{ROOT}/bin:' + os.environ['PATH'], 'LANG': 'C.UTF-8'}  # of a trial
work = lambda *c, at=None: must(*c, cwd=at, env=OWN) if HERE else must('docker', 'exec', *(['-w', at] if at else []), 'work', *c)
logs = lambda: open(ROOT + '/daemon.log').read() if HERE else (lambda r: r.stdout + r.stderr)(sh('docker', 'logs', 'work'))


def starts():
    # the home on the volume and the placeholder, as the first container of the chart writes them
    for d in (S + '/claude-home/.claude', ROOT + '/lookup', ROOT + '/repo', ROOT + '/bin', ROOT + '/home'): os.makedirs(d, exist_ok=True)
    trust = {'hasTrustDialogAccepted': True, 'hasCompletedProjectOnboarding': True}
    json.dump({'hasCompletedOnboarding': True, 'bypassPermissionsModeAccepted': True, 'autoPermissionsNotificationCount': 99, 'projects': {'/var/chepherd/repo': trust, '/home/chepherd': trust}}, open(S + '/claude-home/.claude.json', 'w'))
    json.dump({'claudeAiOauth': {'accessToken': 'daemon-lookup-placeholder', 'expiresAt': 4102444800000}}, open(ROOT + '/lookup/credentials.json', 'w'))
    # git of a person who pushes: the login of the built-in Git server goes from its file to git, and is seen nowhere
    open(ROOT + '/login.sh', 'w').write('#!/bin/sh\n[ "$1" != get ] || exec python3 -c \'import json; c = json.load(open("' + IN + '/built-in-git/credentials.json")); print("username=" + c["admin_user"] + "\\npassword=" + c["admin_pass"])\'\n')
    os.chmod(ROOT + '/login.sh', 0o755); run = ['run', '--headless', '--no-shepherd', '--agent', 'claude-code', '--state-dir', IN]
    if HERE:
        if not os.path.lexists(ROOT + '/bin/agenity'): os.symlink(PROGRAM, ROOT + '/bin/agenity')
        env = OWN | {'CHEPHERD_AUTH_MODE': 'none', 'CHEPHERD_FORCE_BAREEXEC': '1', 'CHEPHERD_CLAUDE_CREDS_PATH': ROOT + '/lookup/credentials.json'}
        return subprocess.Popen([PROGRAM, *run, '--listen', f'127.0.0.1:{PORT}', '--mcp-listen', f'127.0.0.1:{PORT + 1}', '--cwd', ROOT + '/repo'], env=env, stdin=subprocess.DEVNULL, stdout=open(ROOT + '/daemon.log', 'a'), stderr=subprocess.STDOUT)
    must('sudo', 'chown', '-R', '1000:1000', S, ROOT + '/lookup', ROOT + '/repo')
    subprocess.Popen(['sudo', 'python3', os.path.abspath(__file__), '--listen', 'docker0', NOTES], stdin=subprocess.DEVNULL)
    env = {'CHEPHERD_AUTH_MODE': 'none', 'CHEPHERD_DEFAULT_MODEL': 'claude-opus-4-7', 'KUBERNETES_SERVICE_HOST': '', 'KUBERNETES_SERVICE_PORT': '', 'KUBERNETES_PORT': '', 'ENABLE_TOOL_SEARCH': 'false', 'CHEPHERD_CLAUDE_CREDS_PATH': '/var/chepherd/daemon-lookup/credentials.json'}
    must('docker', 'create', '--name', 'work', '--user', '1000:1000', '--cpus', '2', '--memory', '4g', '--memory-swap', '4g', '-p', f'127.0.0.1:{PORT}:8080', *(x for h in MODELS for x in ('--add-host', h + ':127.0.0.1')), *(x for k, v in env.items() for x in ('-e', f'{k}={v}')),
         '-v', S + ':/var/chepherd/state', '-v', S + '/claude-home/.claude:/home/chepherd/.claude', '-v', ROOT + '/repo:/var/chepherd/repo', '-v', ROOT + '/lookup:/var/chepherd/daemon-lookup:ro', '--entrypoint', 'sh', IMG,
         '-c', 'ln -sfn /var/chepherd/state/claude-home/.claude.json /home/chepherd/.claude.json && exec /usr/local/bin/chepherd-entrypoint "$@"', 'workspace', *run, '--listen', '0.0.0.0:8080', '--cwd', '/var/chepherd/repo')
    must('docker', 'cp', ROOT + '/login.sh', 'work:' + LOGIN); must('docker', 'cp', FIXTURE, 'work:/tmp/fixture'); must('docker', 'start', 'work')


memory = {'used': (0, 0), 'programs': (0, 0), 'killed': 'nobody looked'}  # the most of it, and when


def looks():
    """the memory of the container four times a second: as docker stats counts it, and that of its programs alone, without the files that the system keeps in it"""
    folder = '/sys/fs/cgroup' + open(f'/proc/{must("docker", "inspect", "-f", "{{.State.Pid}}", "work")}/cgroup').read().strip().split('::')[1]
    while True:
        try:
            stat = {k: int(v) for k, v in (l.split() for l in open(folder + '/memory.stat'))}; now = {'used': int(open(folder + '/memory.current').read()) - stat['inactive_file'], 'programs': stat['anon'] + stat['shmem']}
            memory['killed'] = re.search(r'oom_kill (\d+)', open(folder + '/memory.events').read())[1]
        except OSError: return  # it has ended
        for k, v in now.items(): memory[k] = max(memory[k], (v, time.time() - began))
        time.sleep(0.25)


rounds = {}  # those that are over, with their logs


def round_of(commit, seconds):
    seen, start = '', time.time()
    def over():
        nonlocal seen
        one = next((r for r in ask('GET', '/api/v1/rounds')['rounds'] or [] if r['commit'] == commit), None)
        if not one: return None
        why = (one.get('waiting') or {}).get('why', ''); now = ' '.join(filter(None, (one['id'], one['state'], one.get('step'), why)))
        if now != seen: seen = now; print(f'  {time.time() - began:.0f} s: {clean(now)}', flush=True)
        if 'tried once more' in why: one |= {'state': 'broke', 'words': why}  # the first time counts here
        return one if one['state'] not in ('waits', 'runs') else None
    one = until(seconds, over) or {'state': 'not over', 'words': seen or 'there is no round for it', 'id': (re.match(r'r\d+', seen) or [''])[0]}
    one['log'] = ask('GET', f'/api/v1/rounds/{one["id"]}/log')['log'] if one['id'] else ''; one['s'] = time.time() - start; rounds[commit] = one
    one['told'] = f'{one["state"]} at {one.get("step") or "its end"} after {one["s"]:.0f} s with the waiting; ' + ', '.join(f'{t["step"]} {t["seconds"]:.0f} s' for t in one.get('took') or []) + '; ' + ' | '.join(filter(None, (one.get('words'), one.get('help'))))
    return one


def git(*args): return work('git', '-c', 'user.name=ada', '-c', 'user.email=ada@example.org', '-c', 'commit.gpgsign=false', *args, at=folder)
def pushes(branch, words):
    git('add', '-A'); git('commit', '-q', '-m', words)
    git('-c', f'credential.{server}.helper=', '-c', f'credential.{server}.helper={LOGIN}', 'push', '-q', 'origin', 'HEAD:refs/heads/' + branch)
    return git('rev-parse', 'HEAD')
def counts(how):
    """another way to count the words, in the extension"""
    file = folder + '/extension/count.js'; was = work('cat', file); new = was.replace('.length', how)
    if new == was: raise RuntimeError('the fixture counts in another way: look by hand')
    work('python3', '-c', 'import sys; open(sys.argv[1], "w").write(sys.argv[2] + "\\n")', file, new)


def walk():
    global folder, server
    if not until(90, lambda: urllib.request.urlopen(B + '/healthz', timeout=5).status == 200): raise RuntimeError('the workspace does not answer')
    if HERE: print('the program:', work('agenity', 'version'))
    else:
        threading.Thread(target=looks, daemon=True).start()
        its = work('sh', '-c', 'agenity version | head -1; uname -r; command -v Xvfb; id -u; grep -E "^(Seccomp|NoNewPrivs|CapEff)" /proc/1/status'); docker = json.loads(must('docker', 'info', '-f', '{{json .}}'))
        out('/usr/bin/Xvfb' in its and re.search(r'Seccomp:\s+2', its) and any(re.match('name=seccomp,profile=(builtin|default)', x) for x in docker['SecurityOptions']), 'the image starts, with Xvfb, under the usual filter of docker', f'{its} docker {docker["ServerVersion"]} {docker["SecurityOptions"]}')

    # a person begins a project on the built-in Git server, with a shell in it
    ask('PUT', '/api/v1/setup', {'finished': True})
    one = ask('POST', '/api/v1/sessions', {'name': 'terminal', 'team': 'words', 'agent': 'sovereign-shell', 'role': 'worker', 'provider_id': 'embedded', 'cwd': '/home/chepherd/repos/words', 'clone_url': ''}); folder = one['cwd']
    address = git('config', 'remote.origin.url'); server = re.match(r'https?://[^/]+', re.sub(r'//[^/@]+@', '//', address))[0]
    out(until(30, lambda: any(s['name'] == 'terminal' and s.get('live') for s in ask('GET', '/api/v1/sessions')['sessions'])), 'a project on the built-in Git server', address)
    where = ask('GET', '/api/v1/rounds'); out(where['where'].get('place') == 'beside' and not where.get('open') and not where.get('off'), 'the checks run beside Agenity, and all walls stand', [where['where'].get('words'), where.get('open'), where.get('off')])

    # main: the files of the project, and the commands as Agenity writes them
    work('cp', '-r', (FIXTURE if HERE else '/tmp/fixture') + '/.', folder); said = work('agenity', 'commands', 'web', at=folder); text = work('cat', folder + '/mise.toml')
    out('npm run test:e2e' in text and 'npm run test"' in text, 'Agenity writes the file with the commands', said.split('\n')[0])
    main = pushes('main', 'feat: count the words of a page'); one = round_of(main, 420); browser_came(one)
    out(one['state'] == 'green' and not one.get('no_walk'), 'the round of main is green', one['told']); out(SAID in one['log'], 'its walk said it', walk_of(one))

    # a branch that breaks it: the walk goes to its end, and what it saw is wrong
    git('checkout', '-q', '-b', 'one-too-many'); counts('.length + 1'); one = round_of(pushes('one-too-many', 'feat: count the end too'), 150)
    out(one['state'] == 'red' and one.get('step') == 'walk' and 'Harbour: 5 words, drawn with letters' in walk_of(one), 'what is wrong stays red at the walk', one['told'])
    out('5 words' in one.get('words', ''), 'and the reason is what the walk said', one.get('words'))
    # and one that does not
    git('checkout', '-q', '-b', 'no-empty-words', main); counts('.filter(Boolean).length'); one = round_of(pushes('no-empty-words', 'fix: an empty page has no word'), 150)
    out(one['state'] == 'green' and SAID in one['log'], 'a good branch is green', one['told']); out('is fetched now' not in one['log'], 'and nothing was fetched again', walk_of(one))


def walk_of(one):
    """what the walk of a round wrote"""
    part = one['log'].partition('== walk ==')[2].partition('[walk took')[0]
    return '\n'.join(l for l in part.split('\n') if 'Harbour' in l) or part[-500:] or 'there was no walk'


def browser_came(one):
    version = (re.search(r'Chromium for Playwright (\S+) is fetched now', one['log']) or ['', '?'])[1]; at = f'{IN}/browsers/playwright-{version}'
    r = sh(*([] if HERE else ['docker', 'exec', 'work']), 'sh', '-c', f'stat -c %Y {at}/INSTALLATION_COMPLETE && du -sm {at} && ls {at} && for p in {at}/chromium-*/chrome-linux*/chrome {at}/chromium_headless_shell-*/chrome-*/chrome-headless-shell {at}/ffmpeg-*/ffmpeg-linux; do test -x $p && echo "PROGRAM $p" && ldd $p 2>&1 | grep "not found"; done; true')
    time.sleep(1.5); hosts = json.load(open(NOTES)) if os.path.exists(NOTES) else {}; asked = {h: hosts[h] for h in STORES if h in hosts}
    each = '; '.join(f'{h}: {x["bytes"] / MIB:.0f} MB in {x["to"] - x["from"]:.1f} s' for h, x in asked.items())
    there = r.returncode == 0 and r.stdout[:1].isdigit(); size = re.search(r'(?m)^(\d+)\t', r.stdout) if there else None
    all_of = int(r.stdout.split()[0]) + 1 - min(x['from'] for x in asked.values()) if there and asked else 0
    out(there and sum(x['bytes'] for x in asked.values()) > 100 * MIB, 'Chromium was fetched', f'Playwright {version}; {each or "nobody saw a call to a store"}; there with the unpacking after about {all_of:.0f} s; {size[1] if size else "?"} MB on the disk; {" ".join(r.stdout.split()[3:7]) if there else clean(r.stderr[-300:])}')
    if 'cdn.playwright.dev' in asked: print('  the second address was needed')
    out(there and r.stdout.count('PROGRAM ') == 3 and 'not found' not in r.stdout, 'no library is missing', f'{r.stdout.count("PROGRAM ")} programs, missing: {[l.split()[0] for l in r.stdout.split(chr(10)) if "not found" in l]}')
    print('  hosts that were asked:', ', '.join(f'{h} {x["bytes"] / MIB:.1f} MB' for h, x in sorted(hosts.items(), key=lambda x: -x[1]['bytes'])), flush=True)


program = None
try: program = starts(); walk()
except Exception as e: out(False, 'it goes on to its end', f'{type(e).__name__} {e}')
lacks = sorted({m[0] for one in rounds.values() for m in LACKS.finditer(' '.join(filter(None, (one.get('words'), one.get('help'), one['log']))))} | {m[0] for m in LACKS.finditer(logs())}) if HERE or sh('docker', 'inspect', 'work').returncode == 0 else ['nothing ran']
out(not lacks and len(rounds) == 3, 'no word about a missing library, display or browser', lacks or f'looked at {len(rounds)} rounds and the log of the program')
if HERE: program and (program.send_signal(signal.SIGTERM), program.wait(60))
else:
    say = lambda k: f'{memory[k][0] / MIB:.0f} MB at {memory[k][1]:.0f} s'
    out(memory['killed'] == '0' and memory['used'][0] < MOST * 0.9, 'the peak of the memory of 4096 MB', f'{say("used")} as docker stats counts it, {say("programs")} of its programs alone; ended by the system for want of it: {memory["killed"]}')
if bad:
    print('--- the program about rounds and browsers'); print('\n'.join(clean(l)[:400] for l in logs().split('\n') if re.search(r'delivery:|browsers:|round|walls|panic|fatal|gitea|warning', l, re.I))[-6000:])
    for one in rounds.values(): print(f'--- the log of the round {one["id"]}, {one["state"]}\n' + clean('\n'.join(l[:300] for l in one['log'].split('\n')[-70:])))
if not HERE: open(NOTES + '.stop', 'w').close()
print('RESULT browser', 'BAD: ' + '; '.join(bad) if bad else 'nothing BAD'); sys.exit(bool(bad))
