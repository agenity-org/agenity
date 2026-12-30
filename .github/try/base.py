"""The system and the tools of the workspace image are an image of their own, so that a new version of Agenity costs
whoever fetches it only the program. That base changes when the lower part of the recipe does, or BASE_OF in the workflow
(for the updates of the system). What stands there between "# own layer: <name>" and "# end of the layer" is built upon it,
as a base of its own, so that a new part costs only itself.

base.py use <Containerfile>      finds the base in the registry, or makes it; the recipe then begins FROM it
base.py cost <image> <before>    what <image> brings to a place that has <before>

Environment: IMAGE (the package), BASE_OF, CLAUDE (its version), SEED (optional: an image whose lower layers become the base)."""
import hashlib, json, os, re, shutil, subprocess, sys

OWN = re.compile(r'(?s)# own layer: ([a-z]+)\n.*?# end of the layer\n')
FIRST, NEXT, LAST = 'FROM ubuntu:22.04\n', 'COPY --from=go-builder  /usr/local/bin/chepherd', 'useradd -m -u 1000'

def run(*a, may_fail=False):
    x = subprocess.run(a, capture_output=True, text=True)
    if x.returncode and not may_fail:
        sys.exit(f'{" ".join(a)[:200]}: {x.returncode}\n{x.stdout[-1500:]}{x.stderr[-1500:]}')
    return '' if x.returncode else x.stdout

def plain(ref):
    """skopeo takes a tag or a digest, and not both"""
    return re.sub(r':[^:@/]+@', '@', ref)

def manifest(ref):
    m = json.loads(run('skopeo', 'inspect', '--raw', 'docker://' + plain(ref)))
    if 'manifests' in m:
        one = [d for d in m['manifests'] if d.get('platform', {}).get('architecture') == 'amd64']; assert len(one) == 1, m
        return manifest(re.sub(r'(:[^:@/]+)?(@.*)?$', '', ref) + '@' + one[0]['digest'])
    return m

def cut(seed, tag):
    """the layers of seed below the program, under tag; every one stays as it is"""
    d = 'base-of-seed'; shutil.rmtree(d, ignore_errors=True)
    run('skopeo', '--override-arch', 'amd64', '--override-os', 'linux', 'copy', '-q', 'docker://' + plain(seed), 'dir:' + d)
    m = json.load(open(d + '/manifest.json')); c = json.load(open(f"{d}/{m['config']['digest'][7:]}"))
    at = [i for i, h in enumerate(c['history']) if h.get('created_by', '').startswith('COPY /usr/local/bin/chepherd ')]
    assert len(at) == 1 and LAST in c['history'][at[0] - 1]['created_by'], [h.get('created_by', '')[:80] for h in c['history']]
    keep = c['history'][:at[0]]; n = sum(not h.get('empty_layer') for h in keep)
    path = [e for e in c['config']['Env'] if e.startswith('PATH=')]; assert len(path) == 1
    config = json.dumps({'architecture': c['architecture'], 'os': c['os'], 'created': keep[-1]['created'], 'config': {'Env': path, 'Cmd': ['/bin/bash']},
                         'history': keep, 'rootfs': {'type': 'layers', 'diff_ids': c['rootfs']['diff_ids'][:n]}}).encode()
    digest = hashlib.sha256(config).hexdigest(); open(f'{d}/{digest}', 'wb').write(config)
    m['config'].update(digest='sha256:' + digest, size=len(config)); m['layers'] = m['layers'][:n]
    json.dump(m, open(d + '/manifest.json', 'w'))
    run('skopeo', 'copy', '-q', '--preserve-digests', 'dir:' + d, 'docker://' + tag); shutil.rmtree(d)
    print(f'the base is {n} layers of the seed')

def there(tag, recipe, text, seed=None):
    """the digest of the image under tag, which is made from text when it is not there"""
    if not run('skopeo', 'inspect', '--raw', 'docker://' + tag, may_fail=True):
        if seed: cut(seed, tag)
        else:
            open('Containerfile.base', 'w').write(text); print('built:', tag.split(':')[-1])
            run('docker', 'build', '-q', '-t', tag, '-f', 'Containerfile.base', os.path.dirname(recipe) or '.'); run('docker', 'push', '-q', tag)
    run('docker', 'pull', '-q', tag); digest = json.loads(run('docker', 'image', 'inspect', tag))[0]['RepoDigests'][0].split('@')[1]
    print('base:', tag.split(':')[-1], 'is', digest)
    return digest

def use(recipe):
    image, s = os.environ['IMAGE'], open(recipe).read()
    assert s.count(FIRST) == 1 and s.count(NEXT) == 1, 'the platform changed the recipe: look by hand'
    i, j = s.index(FIRST), s.index(NEXT); low, n = re.subn(r'(?m)^(ARG CLAUDE_CODE_VERSION=).*$', r'\g<1>' + os.environ['CLAUDE'], s[i:j]); assert n == 1
    own, low = [(m[1], m[0]) for m in OWN.finditer(low)], OWN.sub('', low)
    of = lambda kind, text: f"{image}:openova-{kind}-{os.environ['BASE_OF']}-{hashlib.sha256(text.encode()).hexdigest()[:12]}"
    digest = there(of('base', low), recipe, low, os.environ.get('SEED'))
    for name, part in own:
        text = f'FROM {image}@{digest}\n{part}'; digest = there(of(name, text), recipe, text)
    open(recipe, 'w').write(f'{s[:i]}FROM {image}@{digest}\n\n{s[j:]}')

def cost(new, before):
    mib = lambda layers: f'{sum(x["size"] for x in layers) / 2**20:.0f} MiB in {len(layers)} layers'
    a, b = manifest(new)['layers'], {x['digest'] for x in manifest(before)['layers']}
    print('RESULT it brings', mib([x for x in a if x['digest'] not in b]), 'packed; the whole is', mib(a))

{'use': use, 'cost': cost}[sys.argv[1]](*sys.argv[2:])
