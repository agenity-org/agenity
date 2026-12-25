"""A stand-in for the servers of Claude: sign-in and model. It runs in the container of the workspace, on port 443.
Only the code "good-code" is right. It writes down who asks for what, never a value but the end of a made-up token."""
import http.server, json, re, ssl, sys, threading, time

LOG = '/tmp/asked.txt'
WHO = {'uuid': '00000000-0000-4000-8000-000000000001', 'email': 'person@example.com', 'email_address': 'person@example.com', 'full_name': 'A Person', 'display_name': 'Person', 'has_claude_max': True, 'has_claude_pro': False}
ORG = {'uuid': '00000000-0000-4000-8000-000000000002', 'name': 'Example', 'organization_type': 'claude_max', 'rate_limit_tier': 'default_claude_max_20x', 'billing_type': 'stripe_subscription', 'has_extra_usage_enabled': False}
lock, given = threading.Lock(), [0]


def stream(text, model):
    m = {'id': 'msg_1', 'type': 'message', 'role': 'assistant', 'model': model, 'content': [], 'stop_reason': None, 'stop_sequence': None, 'usage': {'input_tokens': 1, 'output_tokens': 1}}
    ev = [('message_start', {'message': m}), ('content_block_start', {'index': 0, 'content_block': {'type': 'text', 'text': ''}}), ('content_block_delta', {'index': 0, 'delta': {'type': 'text_delta', 'text': text}}),
          ('content_block_stop', {'index': 0}), ('message_delta', {'delta': {'stop_reason': 'end_turn', 'stop_sequence': None}, 'usage': {'output_tokens': 1}}), ('message_stop', {})]
    return ''.join(f'event: {k}\ndata: {json.dumps({"type": k, **v})}\n\n' for k, v in ev).encode()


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
            t = 'The stand-in answers.'; m = b.get('model', 'claude')
            if b.get('stream'): return self.give(200, stream(t, m), 'text/event-stream')
            return self.give(200, {'id': 'msg_1', 'type': 'message', 'role': 'assistant', 'model': m, 'content': [{'type': 'text', 'text': t}], 'stop_reason': 'end_turn', 'stop_sequence': None, 'usage': {'input_tokens': 1, 'output_tokens': 1}})
        self.give(200 if self.command != 'GET' else 404, {})

    do_GET = do_POST = do_PUT = do_PATCH = do_HEAD = work

    def log_message(self, *a): pass


s = http.server.ThreadingHTTPServer(('127.0.0.1', 443), H)
c = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); c.load_cert_chain('/tmp/ca/server.pem', '/tmp/ca/server.key'); s.socket = c.wrap_socket(s.socket, server_side=True)
s.serve_forever()
