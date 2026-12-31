"""A stand-in for the servers of Claude: sign-in and model, for the walk through the new app (first_new.py). It runs in the container of the workspace, on
port 443. Only the code "good-code" is right. It writes down who asks for what, never a value but the end of a made-up token.
  first_new_server.py lead [<port> <folder with its certificate> <folder for what it writes down> <port of a way out that leads to it alone>]"""
import http.server, json, re, select, socket, ssl, sys, threading, time

PORT, CERT, NOTES, DOOR = (sys.argv[2:] + [None] * 4)[:4]; PORT, CERT, NOTES = int(PORT or 443), CERT or '/tmp/ca', NOTES or '/tmp'
LOG = NOTES + '/asked.txt'
WHO = {'uuid': '00000000-0000-4000-8000-000000000001', 'email': 'person@example.com', 'email_address': 'person@example.com', 'full_name': 'A Person', 'display_name': 'Person', 'has_claude_max': True, 'has_claude_pro': False}
ORG = {'uuid': '00000000-0000-4000-8000-000000000002', 'name': 'Example', 'organization_type': 'claude_max', 'rate_limit_tier': 'default_claude_max_20x', 'billing_type': 'stripe_subscription', 'has_extra_usage_enabled': False}
lock, given = threading.Lock(), [0]


def stream(text, model):
    m = {'id': f'msg_{time.time_ns()}', 'type': 'message', 'role': 'assistant', 'model': model, 'content': [], 'stop_reason': None, 'stop_sequence': None, 'usage': {'input_tokens': 1, 'output_tokens': 1}}
    ev = [('message_start', {'message': m}), ('content_block_start', {'index': 0, 'content_block': {'type': 'text', 'text': ''}}), ('content_block_delta', {'index': 0, 'delta': {'type': 'text_delta', 'text': text}}),
          ('content_block_stop', {'index': 0}), ('message_delta', {'delta': {'stop_reason': 'end_turn', 'stop_sequence': None}, 'usage': {'output_tokens': 1}}), ('message_stop', {})]
    return ''.join(f'event: {k}\ndata: {json.dumps({"type": k, **v})}\n\n' for k, v in ev).encode()


def calls(name, given_, model):
    """one tool, as Claude asks for it"""
    i = f'toolu_{time.time_ns()}'; m = {'id': f'msg_{time.time_ns()}', 'type': 'message', 'role': 'assistant', 'model': model, 'content': [], 'stop_reason': None, 'stop_sequence': None, 'usage': {'input_tokens': 1, 'output_tokens': 1}}
    ev = [('message_start', {'message': m}), ('content_block_start', {'index': 0, 'content_block': {'type': 'tool_use', 'id': i, 'name': name, 'input': {}}}), ('content_block_delta', {'index': 0, 'delta': {'type': 'input_json_delta', 'partial_json': json.dumps(given_)}}),
          ('content_block_stop', {'index': 0}), ('message_delta', {'delta': {'stop_reason': 'tool_use', 'stop_sequence': None}, 'usage': {'output_tokens': 1}}), ('message_stop', {})]
    return ''.join(f'event: {k}\ndata: {json.dumps({"type": k, **v})}\n\n' for k, v in ev).encode()


# With the word lead behind it the stand-in plays an agent that leads a helper: what the last message asks, one tool after another.
MODEL = 'claude-sonnet-5-6'
FILE = "echo done > made.txt && git add made.txt && git commit -qm \"The word done, #%d\" && git push -q origin HEAD:refs/heads/main && git log -1 --format=%%h:%%s"
PLAN = dict(how="One helper writes the file. I look at it.", agents=[dict(program="claude-code", model=MODEL, does="writes the file")], together=1, usd=1.5)
TICKET = dict(title="Write the word done", text="It has to stand in made.txt.", type="story", points=2, why="One file with one word.", proven_when="made.txt is in the project and holds the word done.")
ASKS = lambda n: dict(number=n, by="operator", why="Whether the word is spelled as you like it: it says done, in small letters.")
HELP = lambda n: [("spawn", dict(name="helper-1", agent="claude-code", model=MODEL)), ("write_ticket", dict(number=n, agent="helper-1", column="in-progress")),
        ("send_to_session", dict(name="helper-1", body=f"Write the word done into made.txt. It is ticket #{n}."))]
# n is the number of the ticket that was written last: a new project has one of its own already. w is what the last message says, who is who wrote it.
WAYS = [
    (r"Answers your question .*[Dd]oes it work", lambda w, who, n: [("send_to_session", dict(name="operator", kind="finished", body="Finished. The word done stands in made.txt."))] if re.search(r"\)\W+(?:n\\?n?)?It works", w) else []),
    (r"Once more: ", lambda w, who, n: [("write_ticket", TICKET), ("propose_plan", PLAN),
        ("send_to_session", dict(name="operator", body="I made a plan. One helper writes the file, and I look at it. Do you agree?"))]),
    (r"(?i)word done into a new file", lambda w, who, n: [("choices", {}), ("write_ticket", TICKET),
        ("propose_plan", PLAN), ("send_to_session", dict(name="operator", body="I made a plan. One helper writes the file, and I look at it."))] + HELP(n)),
    (r"I agree to the plan", lambda w, who, n: [("plan_answered", dict(yes=True, said="Yes, go. I agree to the plan."))] + HELP(n)),
    (r"It is ticket #\d+", lambda w, who, n: (lambda k: [("ticket", dict(number=k)), ("Bash", dict(command=f"i=0; until [ -e {NOTES}/seen ] || [ $i -ge 90 ]; do sleep 1; i=$((i+1)); done; " + FILE % k, description="writes the file")), ("write_ticket", dict(number=k, comment="made.txt is written.", column="uat")),
        ("send_to_session", dict(name=who, body=f"made.txt is written, look at ticket #{k}"))])(int(re.search(r"It is ticket #(\d+)", w)[1]))),
    (r"is written, look at", lambda w, who, n: [("Bash", dict(command="git pull -q; cat made.txt", description="looks at it")), ("stop_session", dict(name="helper-1")),
        ("prove", ASKS(int(re.search(r"look at ticket #(\d+)", w)[1])))]),
]
PLAIN = 'The stand-in answers.'


def texts(c): return [c] if isinstance(c, str) else [t for p in c or [] for t in ([p.get('text', '')] if p.get('type') == 'text' else [])]


def said(c): return [t for t in texts(c) if not t.lstrip().startswith('<')]  # not what Claude Code itself puts in between, which names the older messages again


def itself(told, tools):
    """Agenity itself: what stands behind the name of who speaks, and what the tool said"""
    at = max((i for i, m in enumerate(told) if m.get('role') == 'user' and re.search(r'\[(the person(?:, [^\]\n]+)?|[^\]\n]+ of the project [^\]\n]+)\] ', '\n'.join(texts(m.get('content'))))), default=-1)
    if at < 0: return PLAIN
    asked = '\n'.join(texts(told[at]['content'])).rsplit('] ', 1)[-1]
    got = ['\n'.join(texts(p.get('content'))) for m in told[at + 1:] if isinstance(m.get('content'), list) for p in m['content'] if p.get('type') == 'tool_result']
    name = lambda n: next(t for t in tools if t.endswith(n))
    if 'How far' in asked:
        if not got: return name('projects'), {}
        p = re.search(r'"Points": ?(\d+), ?"PointsOfDone": ?(\d+)', got[0])
        return 'I looked: there is no project.' if '"lead"' not in got[0] else f'I looked: {p[2]} of {p[1]} points are proven.' if p else 'I looked: there is a project.'
    if 'thank the lead' in asked: return (name('pass_on'), {'to': 'lead', 'text': 'The person says thank you.'}) if not got else 'I have told the lead. ' + got[0][:200]
    return 'I pass it on, and I look at your projects.'


def leads(b):
    told, tools = b.get('messages') or [], [t.get('name', '') for t in b.get('tools') or []]
    if any(t.endswith('pass_on') for t in tools): return itself(told, tools)
    parts = lambda m, kind: [p for p in m['content'] if p.get('type') == kind] if isinstance(m.get('content'), list) else []
    # The turn that runs began behind the last words that called no tool. Messages can come in the middle of it: each is read, and the work of all of them is done, one after the other.
    turn = told[max((i + 1 for i, m in enumerate(told) if m.get('role') == 'assistant' and not parts(m, 'tool_use')), default=0):]
    knock = [k for m in turn if m.get('role') == 'user' for k in re.findall(r'-knock taskID=([0-9a-fA-F-]+) from=([A-Za-z0-9_-]+)\]', '\n'.join(said(m.get('content'))))]
    if not tools or not knock: return PLAIN
    name = lambda n: min((t for t in tools if t == n or t.endswith('_' + n)), key=len, default=n)
    got = {p.get('tool_use_id'): '\n'.join(texts(p.get('content'))) for m in turn for p in parts(m, 'tool_result')}
    calls = [p for m in turn if m.get('role') == 'assistant' for p in parts(m, 'tool_use')]
    read = {c['input'].get('taskID'): got.get(c['id'], '') for c in calls if c['name'] == name('get_task')}
    for task, _ in knock:
        if task not in read: return name('get_task'), {'taskID': task}
    mine = re.findall(r'"did": ?\["made"[^\]]*\][^{}]*?"number": ?(\d+)', '\n'.join('\n'.join(texts(p.get('content'))) for m in told for p in parts(m, 'tool_result')))
    way = [step for task, who in dict.fromkeys(knock) for step in next((w(read[task], who, int(mine[-1]) if mine else 0) for words, w in WAYS if re.search(words, read[task])), [])]
    n = sum(c['name'] != name('get_task') for c in calls)
    return (name(way[n][0]), way[n][1]) if n < len(way) else PLAIN


class H(http.server.BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'

    def give(self, code, body, kind='application/json'):
        b = body if isinstance(body, bytes) else json.dumps(body).encode()
        self.send_response(code); self.send_header('content-type', kind); self.send_header('content-length', str(len(b))); self.end_headers(); self.wfile.write(b)

    def work(self):
        raw = self.rfile.read(int(self.headers.get('content-length') or 0)); path = self.path.split('?')[0]
        try: b = json.loads(raw or b'{}')
        except ValueError: b = {}
        if not isinstance(b, dict): b = {}
        a = self.headers.get('authorization') or ''
        with lock: open(LOG, 'a').write(f'{time.strftime("%H:%M:%S")} {self.command} {self.headers.get("host")}{path} grant={b.get("grant_type", "-")} model={b.get("model", "-")} token={a[-9:] or "-"}\n')
        if path.endswith('/oauth/token'):
            if b.get('grant_type') == 'authorization_code' and b.get('code') != 'good-code': return self.give(400, {'error': 'invalid_grant', 'error_description': "Invalid 'code' in request."})
            given[0] += 1
            return self.give(200, {'token_type': 'Bearer', 'access_token': f'sk-ant-oat01-standin-{given[0]}', 'refresh_token': f'sk-ant-ort01-standin-{given[0]}', 'expires_in': 28800,
                                   'scope': b.get('scope') or 'user:inference user:profile user:sessions:claude_code user:mcp_servers user:file_upload', 'account': WHO, 'organization': ORG})
        if path.endswith('/oauth/profile'): return self.give(200, {'account': WHO, 'organization': ORG})
        if path.endswith('/claude_cli/roles'): return self.give(200, {'organization_role': 'admin', 'workspace_role': None, 'organization_name': 'Example'})
        if path.endswith('/count_tokens'): return self.give(200, {'input_tokens': 1})
        if path.endswith('/v1/messages'):
            if not a: return self.give(401, {'type': 'error', 'error': {'type': 'authentication_error', 'message': 'no sign-in'}})
            t = leads(b) if 'lead' in sys.argv else PLAIN; m = b.get('model', 'claude')
            if 'lead' in sys.argv:
                last = (b.get('messages') or [{}])[-1]; c = last.get('content')
                with lock: open(NOTES + '/said.txt', 'a').write(json.dumps({'at': time.strftime('%H:%M:%S'), 'n': len(b.get('messages') or []), 'last': [last.get('role'), [c[:400]] if isinstance(c, str) else [(x.get('type'), str(x.get('text') or x.get('content') or x.get('input') or '')[:400]) for x in c or []]], 'says': t}) + '\n')
            if isinstance(t, tuple) and b.get('stream'): return self.give(200, calls(*t, m), 'text/event-stream')
            if isinstance(t, tuple): t = PLAIN
            if b.get('stream'): return self.give(200, stream(t, m), 'text/event-stream')
            return self.give(200, {'id': f'msg_{time.time_ns()}', 'type': 'message', 'role': 'assistant', 'model': m, 'content': [{'type': 'text', 'text': t}], 'stop_reason': 'end_turn', 'stop_sequence': None, 'usage': {'input_tokens': 1, 'output_tokens': 1}})
        self.give(200 if self.command != 'GET' else 404, {})

    do_GET = do_POST = do_PUT = do_PATCH = do_HEAD = work

    def log_message(self, *a): pass


def door(port):
    """the only way out where the walk runs without a container: whatever is asked for there ends at the stand-in, and nothing else is reached"""
    def leads_on(c):
        try:
            head = b''
            while b'\r\n\r\n' not in head: head += c.recv(4096) or exit()
            to = head.split()[1].decode()
            with lock: open(LOG, 'a').write(f'{time.strftime("%H:%M:%S")} way out to {to}\n')
            if not re.search(r'(^|\.)(claude\.com|claude\.ai|anthropic\.com):443$', to): c.sendall(b'HTTP/1.1 403 No\r\n\r\n'); return
            s = socket.create_connection(('127.0.0.1', PORT)); c.sendall(b'HTTP/1.1 200 OK\r\n\r\n')
            while True:
                for r in select.select([c, s], [], [])[0]:
                    got = r.recv(65536)
                    if not got: return
                    (s if r is c else c).sendall(got)
        except (OSError, SystemExit, IndexError): pass
        finally: c.close()
    l = socket.create_server(('127.0.0.1', port))
    while True: threading.Thread(target=leads_on, args=(l.accept()[0],), daemon=True).start()


if DOOR: threading.Thread(target=door, args=(int(DOOR),), daemon=True).start()
s = http.server.ThreadingHTTPServer(('127.0.0.1', PORT), H)
c = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); c.load_cert_chain(CERT + '/server.pem', CERT + '/server.key'); s.socket = c.wrap_socket(s.socket, server_side=True)
s.serve_forever()
