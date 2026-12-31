// What is outside the cluster in point 11 of scripts/real-cluster.sh. Each part runs in a container of its own:
//
//   github            a GitHub as a company has one: its interface under /api/v3 (https://docs.github.com/en/rest),
//                     as much of it as a round needs, and git over HTTP. TOKEN is that of its one account, ada.
//                     GET /said is what stands at its commits, for the script.
//   way <host:port>   the way through the internet: it passes each connection to its port 8080 on to there
//   ghcr <folder>     ghcr.io, with the one chart of that folder, which everybody reads, behind a proxy for HTTPS at
//                     port 3128. The folder has the key and the certificate for that name too.
import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, mkdtempSync, readFileSync, readdirSync } from 'node:fs';
import { createServer } from 'node:http';
import { createServer as createSecure } from 'node:https';
import { connect, createServer as createLine } from 'node:net';
import { gunzipSync } from 'node:zlib';

const [part, about] = process.argv.slice(2);
const json = (res, status, body) => { res.writeHead(status, { 'Content-Type': 'application/json' }); res.end(JSON.stringify(body)); };
const git = (...args) => execFileSync('git', args, { encoding: 'utf8' }).trim();

function github() {
  const { TOKEN } = process.env, said = [], issues = {}, root = mkdtempSync('/tmp/git-');
  const signedIn = (req) => {
    const [how = '', what = ''] = (req.headers.authorization ?? '').split(' ');
    return (how.toLowerCase() === 'basic' ? Buffer.from(what, 'base64').toString().split(':').slice(1).join(':') : what) === TOKEN;
  };
  const about = (req, name) => ({
    name, full_name: `ada/${name}`, owner: { login: 'ada' }, private: true, default_branch: 'main', has_issues: true, updated_at: new Date().toISOString(),
    clone_url: `http://${req.headers.host}/ada/${name}.git`, html_url: `http://${req.headers.host}/ada/${name}`, permissions: { admin: true, push: true, pull: true },
  });
  const all = () => (existsSync(`${root}/ada`) ? readdirSync(`${root}/ada`).map((f) => f.replace(/\.git$/, '')) : []);
  function make(name) { // with a first commit, as GitHub makes it with auto_init
    const dir = `${root}/ada/${name}.git`, who = ['-c', 'user.name=ada', '-c', 'user.email=ada@example.org'];
    git('init', '-q', '--bare', '-b', 'main', dir);
    git('-C', dir, 'config', 'http.receivepack', 'true');
    const tree = execFileSync('git', ['-C', dir, 'mktree'], { input: '', encoding: 'utf8' }).trim();
    git('-C', dir, 'update-ref', 'refs/heads/main', git('-C', dir, ...who, 'commit-tree', tree, '-m', 'Initial commit'));
  }
  // https://git-scm.com/docs/git-http-backend
  function overHTTP(req, res, url) {
    const env = {
      PATH: process.env.PATH, GIT_PROJECT_ROOT: root, GIT_HTTP_EXPORT_ALL: '1', PATH_INFO: url.pathname, QUERY_STRING: url.search.slice(1), REQUEST_METHOD: req.method,
      CONTENT_TYPE: req.headers['content-type'] ?? '', HTTP_CONTENT_ENCODING: req.headers['content-encoding'] ?? '', HTTP_GIT_PROTOCOL: req.headers['git-protocol'] ?? '', REMOTE_USER: 'ada', REMOTE_ADDR: '192.0.2.1',
    };
    if (req.headers['content-length']) env.CONTENT_LENGTH = req.headers['content-length'];
    const its = spawn('git', ['http-backend'], { env, stdio: ['pipe', 'pipe', 'inherit'] });
    its.stdin.on('error', () => {});
    req.pipe(its.stdin);
    let head = Buffer.alloc(0);
    its.stdout.on('data', function begins(some) {
      head = Buffer.concat([head, some]);
      const end = head.indexOf('\r\n\r\n');
      if (end < 0) return;
      const fields = head.subarray(0, end).toString().split('\r\n').map((l) => [l.slice(0, l.indexOf(':')), l.slice(l.indexOf(':') + 1).trim()]);
      res.writeHead(parseInt(fields.find(([k]) => k === 'Status')?.[1] ?? '200', 10), fields.filter(([k]) => k !== 'Status'));
      res.write(head.subarray(end + 4));
      its.stdout.off('data', begins);
      its.stdout.pipe(res);
    });
    its.on('close', () => res.end());
  }
  createServer(async (req, res) => {
    const url = new URL(req.url, 'http://here');
    if (url.pathname === '/said') return json(res, 200, said);
    if (!signedIn(req)) { res.setHeader('WWW-Authenticate', 'Basic realm="GitHub"'); return json(res, 401, { message: 'Bad credentials' }); }
    if (/^\/ada\/[\w-]+\.git\//.test(url.pathname)) return overHTTP(req, res, url);
    let body = '';
    for await (const some of req) body += some;
    const asked = body ? JSON.parse(body) : {}, at = `${req.method} ${url.pathname.replace(/^\/api\/v3/, '')}`;
    if (at === 'GET /user') return json(res, 200, { login: 'ada', id: 1, name: 'Ada', email: 'ada@example.org', avatar_url: '' });
    if (at === 'GET /user/orgs') return json(res, 200, []);
    if (at === 'GET /user/repos') return json(res, 200, url.searchParams.get('page') > 1 ? [] : all().map((name) => about(req, name)));
    if (at === 'POST /user/repos') { make(asked.name); return json(res, 201, about(req, asked.name)); }
    const [, method, name, rest = ''] = at.match(/^(\w+) \/repos\/ada\/([\w-]+)(\/.*)?$/) ?? [];
    if (!all().includes(name)) return json(res, 404, { message: 'Not Found' });
    if (method === 'GET' && !rest) return json(res, 200, about(req, name));
    if (method === 'POST' && rest.startsWith('/statuses/')) {
      said.push({ commit: rest.split('/')[2], ...asked });
      return json(res, 201, asked);
    }
    const mine = (issues[name] ??= []), [, number, more = ''] = rest.match(/^\/issues(?:\/(\d+)(\/\w+)?)?$/) ?? [], one = mine[number - 1];
    if (method === 'POST' && rest === '/issues') {
      mine.push({ number: mine.length + 1, title: asked.title, body: asked.body, state: 'open', labels: [], assignees: [], comments: 0, user: { login: 'ada' }, created_at: new Date().toISOString(), updated_at: new Date().toISOString(), html_url: `http://${req.headers.host}/ada/${name}/issues/${mine.length + 1}` });
      return json(res, 201, mine.at(-1));
    }
    if (one && !more) return json(res, 200, Object.assign(one, method === 'PATCH' ? asked : {}));
    if (one && more === '/labels' && method === 'POST') { one.labels.push(...asked.labels.map((label) => ({ name: label }))); return json(res, 200, one.labels); }
    if (one && method === 'POST') return json(res, 201, { id: 1, ...asked });
    if (method === 'GET' && rest === '/issues') return json(res, 200, url.searchParams.get('page') > 1 ? [] : mine);
    if (method === 'GET') { console.log(`nothing of ${at}`); return json(res, 200, []); } // lists that are empty here
    console.log(`this stand-in does not know ${at}`);
    return json(res, 404, { message: 'Not Found' });
  }).listen(3000);
}

function way() {
  const [host, port] = about.split(':');
  createLine((from) => {
    const to = connect(port, host);
    for (const [a, b] of [[from, to], [to, from]]) { a.pipe(b); a.on('error', () => b.destroy()); a.on('close', () => b.destroy()); }
  }).listen(8080);
}

// https://github.com/opencontainers/distribution-spec/blob/main/spec.md, and https://helm.sh/docs/topics/registries/ for what a chart is there
function ghcr() {
  const file = readdirSync(about).find((f) => f.endsWith('.tgz')), chart = readFileSync(`${about}/${file}`);
  const version = file.match(/-(\d+\.\d+\.\d+)\.tgz$/)[1], digest = (b) => `sha256:${createHash('sha256').update(b).digest('hex')}`;
  const config = Buffer.from(JSON.stringify({ name: 'agenity', version, appVersion: version, apiVersion: 'v2', type: 'application' }));
  const manifest = Buffer.from(JSON.stringify({
    schemaVersion: 2, mediaType: 'application/vnd.oci.image.manifest.v1+json',
    config: { mediaType: 'application/vnd.cncf.helm.config.v1+json', digest: digest(config), size: config.length },
    layers: [{ mediaType: 'application/vnd.cncf.helm.chart.content.v1.tar+gzip', digest: digest(chart), size: chart.length }],
  }));
  gunzipSync(chart); // else it is no chart
  const has = { [`manifests/${version}`]: manifest, [`manifests/${digest(manifest)}`]: manifest, [`blobs/${digest(config)}`]: config, [`blobs/${digest(chart)}`]: chart };
  const secure = createSecure({ key: readFileSync(`${about}/key.pem`), cert: readFileSync(`${about}/cert.pem`) }, (req, res) => {
    const what = req.url.replace(/^\/v2\/agenity-org\/charts\/agenity\//, ''), its = has[what];
    console.log(`${req.method} ${req.url}`);
    if (req.url === '/v2/') return json(res, 200, {});
    if (what === 'tags/list') return json(res, 200, { name: 'agenity-org/charts/agenity', tags: [version] });
    if (!its) return json(res, 404, { errors: [{ code: 'NAME_UNKNOWN' }] });
    res.writeHead(200, { 'Content-Type': its === manifest ? 'application/vnd.oci.image.manifest.v1+json' : 'application/octet-stream', 'Content-Length': its.length, 'Docker-Content-Digest': digest(its) });
    return res.end(req.method === 'HEAD' ? undefined : its);
  }).listen(0, '127.0.0.1');
  createServer().on('connect', (req, from) => {
    if (req.url !== 'ghcr.io:443') return from.end('HTTP/1.1 403 Forbidden\r\n\r\n');
    const to = connect(secure.address().port, '127.0.0.1', () => { from.write('HTTP/1.1 200 Connection established\r\n\r\n'); from.pipe(to).pipe(from); });
    for (const s of [from, to]) s.on('error', () => { from.destroy(); to.destroy(); });
  }).listen(3128);
}

({ github, way, ghcr })[part]();
