"""Runs the image as the bp-agenity chart does (uid 1000, volume, arguments, environment) and uses it."""
import json,os,re,subprocess,sys,time,urllib.request
name=sys.argv[1]
def sh(c,**k): return subprocess.run(c,shell=True,capture_output=True,text=True,**k)
def out(k,v): print(f'RESULT {name:13} {k}: {v}',flush=True)
sh('sudo rm -rf /tmp/vol; mkdir -p /tmp/vol; sudo chown 1000:1000 /tmp/vol')
RUN=('docker run -d --name work --user 1000:1000 --add-host host.containers.internal:127.0.0.1 -p 8080:8080 -v /tmp/vol:/var/chepherd/state '
 '-e CHEPHERD_AUTH_MODE=none -e CHEPHERD_DEFAULT_MODEL=claude-opus-4-7 -e KUBERNETES_SERVICE_HOST= -e CHEPHERD_CLAUDE_CREDS_PATH=/tmp/lookup.json '
 """-e CHEPHERD_EXTRA_MCP_JSON='{"mcpServers":{"openova":{"command":"/usr/local/bin/openova-mcp","args":[],"env":{}}}}' """
 'img run --headless --listen 0.0.0.0:8080 --state-dir /var/chepherd/state --no-shepherd --agent claude-code')
def start():
    r=sh(RUN)
    if r.returncode: print(r.stderr); sys.exit(1)
    for _ in range(100):
        try: urllib.request.urlopen('http://127.0.0.1:8080/healthz',timeout=1); break
        except Exception: time.sleep(.3)
    else: print(sh('docker logs work').stdout[-3000:]); sys.exit('did not start')
    sh("""docker exec work sh -c 'echo "{\\"claudeAiOauth\\":{\\"accessToken\\":\\"x\\",\\"expiresAt\\":4102444800000}}" > /tmp/lookup.json'""")
def api(m,p,b=None):
    r=urllib.request.Request('http://127.0.0.1:8080'+p,data=json.dumps(b).encode() if b else None,method=m,headers={'Content-Type':'application/json'})
    return json.load(urllib.request.urlopen(r,timeout=10))
stub=r'''
import http.server,json,sys,os
PORT=int(sys.argv[1]); D=sys.argv[2]; os.makedirs(D,exist_ok=True)
def sse(blocks,stop):
    ev=[('message_start',{'type':'message_start','message':{'id':'m','type':'message','role':'assistant','model':'claude-opus-4-7','content':[],'stop_reason':None,'stop_sequence':None,'usage':{'input_tokens':1,'output_tokens':1}}})]
    for n,b in enumerate(blocks):
        if b['type']=='text':
            ev+=[('content_block_start',{'type':'content_block_start','index':n,'content_block':{'type':'text','text':''}}),('content_block_delta',{'type':'content_block_delta','index':n,'delta':{'type':'text_delta','text':b['text']}})]
        else:
            ev+=[('content_block_start',{'type':'content_block_start','index':n,'content_block':{'type':'tool_use','id':b['id'],'name':b['name'],'input':{}}}),('content_block_delta',{'type':'content_block_delta','index':n,'delta':{'type':'input_json_delta','partial_json':'{}'}})]
        ev.append(('content_block_stop',{'type':'content_block_stop','index':n}))
    ev+=[('message_delta',{'type':'message_delta','delta':{'stop_reason':stop,'stop_sequence':None},'usage':{'output_tokens':1}}),('message_stop',{'type':'message_stop'})]
    return ''.join('event: %s\ndata: %s\n\n'%(a,json.dumps(b)) for a,b in ev).encode()
calls=[0]
class H(http.server.BaseHTTPRequestHandler):
    def do_POST(s):
        b=json.loads(s.rfile.read(int(s.headers.get('content-length',0))) or '{}')
        names=[t['name'] for t in b.get('tools',[])]; want=[n for n in names if 'chepherd' in n and n.endswith('_list')]
        if names: open(D+'/tools','w').write(json.dumps(names))
        res=[c for m in b.get('messages',[]) if isinstance(m.get('content'),list) for c in m['content'] if c.get('type')=='tool_result']
        if res: open(D+'/results','w').write(json.dumps(res))
        if want and calls[0]<3 and len(res)==calls[0]:
            calls[0]+=1; out=sse([{'type':'tool_use','id':'toolu_%d'%calls[0],'name':want[0]}],'tool_use')
        else: out=sse([{'type':'text','text':'done'}],'end_turn')
        s.send_response(200); s.send_header('content-type','text/event-stream'); s.send_header('content-length',str(len(out))); s.end_headers(); s.wfile.write(out)
    def do_GET(s): s.send_response(200); s.send_header('content-length','2'); s.end_headers(); s.wfile.write(b'{}')
    def log_message(s,*a): pass
http.server.ThreadingHTTPServer(('127.0.0.1',PORT),H).serve_forever()'''
cfg='{}'
def version():
    global cfg
    out('version',sh('docker exec work chepherd version').stdout.split('\n')[0])
def page():
    global cfg
    page=sh('docker exec work cat /app/web/dist/app/index.html').stdout
    out('dashboard',('workspaces' if re.search(r'_astro/Dashboardws\.',page) else 'OLD')+', title '+re.search('<title>(.*?)</title>',page).group(1))
def answers():
    global cfg
    out('dashboard answers',urllib.request.urlopen('http://127.0.0.1:8080/app/',timeout=5).status)
def agent():
    global cfg
    api('POST','/api/v1/vault',{'provider':'groq-api','label':'proof','env_var':'X','value':'not-a-real-key'})
    api('POST','/api/v1/sessions',{'Name':'w1','Agent':'claude-code','Team':'t1','Role':'worker'}); time.sleep(4)
    cfg=sh('docker exec work cat /var/chepherd/state/sessions/w1/.mcp.json').stdout or sh("docker exec work sh -c 'find /var/chepherd/state/sessions -name .mcp.json | head -1 | xargs cat'").stdout
    out('tool servers in the agent\'s file',sorted(json.loads(cfg)['mcpServers']))
    time.sleep(6)
    out('sessions the dashboard lists',json.dumps(api('GET','/api/v1/sessions'))[:420])
    out('claude processes',sh("docker exec work sh -c 'ls /proc | grep -E ^[0-9]+$ | while read p; do tr \"\\0\" \" \" </proc/$p/cmdline 2>/dev/null; echo; done | grep -c \"[c]laude.*mcp-config\"'").stdout.strip())
def verdict(mode,d):
    t=sh('docker exec work cat %s/tools'%d).stdout; t=json.loads(t) if t else []
    r=sh('docker exec work cat %s/results'%d).stdout; r=json.loads(r) if r else []
    ok=sum((not x.get('is_error')) and 'w1' in json.dumps(x) for x in r)
    out(mode,'%d runtime tools offered, %d of %d calls worked'%(sum('chepherd' in x for x in t),ok,len(r)))
    for x in r:
        if x.get('is_error') or 'w1' not in json.dumps(x): out(mode+' error',json.dumps(x.get('content'))[:200])
def claude_code():
    out('Claude Code',sh('docker exec work claude --version').stdout.strip())
    key='stub-key-0123456789abcdefghij'
    home={'hasCompletedOnboarding':True,'bypassPermissionsModeAccepted':True,'autoPermissionsNotificationCount':99,'theme':'dark','customApiKeyResponses':{'approved':[key[-20:]],'rejected':[]},'projects':{'/tmp/h':{'hasTrustDialogAccepted':True,'hasCompletedProjectOnboarding':True}}}
    pty=r"""import pty,os,sys,time,select,struct,fcntl,termios
pid,fd=pty.fork()
if pid==0: os.execvp(sys.argv[1],sys.argv[1:])
fcntl.ioctl(fd,termios.TIOCSWINSZ,struct.pack('HHHH',50,160,0,0))
t0=time.time(); steps=[(15,b'hello'),(16,b'\r'),(32,b'again'),(33,b'\r')]
while time.time()-t0<48:
    if steps and time.time()-t0>steps[0][0]: os.write(fd,steps.pop(0)[1])
    if select.select([fd],[],[],.2)[0]:
        try: d=os.read(fd,65536)
        except OSError: break
        sys.stdout.buffer.write(d); sys.stdout.flush()
os.kill(pid,9)
"""
    for f,c in (('stub.py',stub),('m.json',cfg),('c.json',json.dumps(home)),('p.py',pty)): open('/tmp/'+f,'w').write(c); sh('docker cp /tmp/%s work:/tmp/%s'%(f,f))
    sh("docker exec work sh -c 'mkdir -p /tmp/h; cat /tmp/c.json > /tmp/h/.claude.json'")
    for port,d in ((9991,'/tmp/a'),(9992,'/tmp/b')): sh('docker exec -d work python3 /tmp/stub.py %d %s'%(port,d))
    time.sleep(1); e='-e ANTHROPIC_API_KEY=%s -e ENABLE_TOOL_SEARCH=false -e HOME=/tmp/h -e TERM=xterm-256color -w /tmp/h work '%key
    sh('docker exec -e ANTHROPIC_BASE_URL=http://127.0.0.1:9991 '+e+'timeout 60 claude -p hello --mcp-config /tmp/m.json --dangerously-skip-permissions --debug-file /tmp/dbg1')
    verdict('one-shot','/tmp/a')
    r=sh('docker exec -e ANTHROPIC_BASE_URL=http://127.0.0.1:9992 '+e+'python3 /tmp/p.py claude --mcp-config /tmp/m.json --dangerously-skip-permissions --debug-file /tmp/dbg2')
    verdict('long-running','/tmp/b')
    if 'chepherd' not in sh('docker exec work cat /tmp/b/tools').stdout: print('SCREEN',re.sub(r'\x1b\[[0-9;?]*[a-zA-Z]|\s+',' ',r.stdout)[-700:])
    print(sh("docker exec work sh -c 'grep -iE \"chepherd\" /tmp/dbg2 | grep -iE \"drop|connect|clos|tools\" | cut -c1-200 | head -14'").stdout)
    for n,m in ((1,'one-shot'),(2,'long-running')): out(m+' drops',sh("docker exec work grep -c 'connection dropped' /tmp/dbg%d"%n).stdout.strip())
def restart():
    global cfg
    sh('docker rm -f work'); start()
    out('key after the container is replaced','kept' if 'proof' in json.dumps(api('GET','/api/v1/vault')) else 'LOST')
start(); bad=0
for f in (version,page,answers,agent,claude_code,restart):
    try: f()
    except Exception as e: bad=1; print(f'RESULT {name:13} {f.__name__} could not be checked: {type(e).__name__}: {str(e)[:300]}',flush=True)
sys.exit(bad)
