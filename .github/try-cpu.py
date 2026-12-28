# Three agents without a folder start in the home of the workspace; how much
# processor does the container use in the minute after? Agents are the image's own.
import json, subprocess, sys, time, urllib.error, urllib.request
sh = lambda c: subprocess.run(c, shell=True, capture_output=True, text=True).stdout.strip()
def api(method, path, body=None):
    r = urllib.request.Request('http://127.0.0.1:8080' + path, json.dumps(body).encode() if body else None, {'Content-Type': 'application/json'}, method=method)
    return urllib.request.urlopen(r, timeout=60).read()
cpu = lambda: int(sh('docker exec work cat /sys/fs/cgroup/cpu.stat').split()[1]) / 1e6
# Go's own source, a home with real code in it.
sh('cp -rL "$(go env GOROOT)/src" files && find files -type f ! -name "*.go" -delete; chmod -R a+rX files; docker cp files work:/home/chepherd/files')
print('RESULT files in the home:', sh('docker exec work sh -c "find ~ -type f | wc -l"'), flush=True)
time.sleep(10)
for what in ('nobody works', 'three agents just started'):
    if what.startswith('three'):
        try:
            for i in range(3): api('POST', '/api/v1/sessions', {'name': f'load-{i}', 'agent': 'claude-code'})
        except urllib.error.HTTPError as e:  # since 0.18 an agent needs somebody who is signed in; the walk measures three that are
            said = e.read().decode(); print('RESULT without a sign-in no agent starts:', said, flush=True)
            if 'no Claude account is signed in' not in said: sys.exit(1)
            break
    last, each = cpu(), []
    for _ in range(6):
        time.sleep(15); now = cpu(); each.append(f'{now - last:.1f}'); last = now
    print(f'RESULT {what}, seconds of processor in each 15 s (7.5 is all it may use): {" ".join(each)}', flush=True)
print('RESULT what the log says of the code graph:', sh('docker logs work 2>&1 | grep graphify | cut -c1-200 | tail -4'), flush=True)
