// A stand-in for the built-in Git server, for a test of the page that runs the program itself.
import { execFileSync } from 'node:child_process';
import { mkdirSync, writeFileSync } from 'node:fs';
import { createServer, type AddressInfo } from 'node:net';
import { dirname, join } from 'node:path';
import type { program } from './program';

// The built-in Git server is a stand-in here: it has the files of one private repository, and answers only from the
// moment on that the test says so.
export const GITEA = `#!/usr/bin/env node
const fs = require('fs'), path = require('path'), args = process.argv.slice(2), dir = path.dirname(args[args.indexOf('--config') + 1]);
if (!args.includes('web')) process.exit(0);
const port = Number(/HTTP_PORT = (\\d+)/.exec(fs.readFileSync(dir + '/app.ini', 'utf8'))[1]);
const stands = () => require('http').createServer((asked, answer) => {
  const url = new URL(asked.url, 'http://x'), at = url.pathname, is = (full_name) => ({ id: full_name.length, full_name, private: true });
  const all = () => fs.readdirSync(dir + '/repositories/agenity').map((name) => is('agenity/' + name.replace(/.git$/, '')));
  if (at.startsWith('/assets/')) return fs.readFile(dir + '/custom/public' + at, (no, file) => { answer.writeHead(no ? 404 : 200).end(no ? '' : file); }); // with it the server shows who it is
  if (!asked.headers.authorization && at !== '/api/v1/version') return answer.writeHead(401, { 'www-authenticate': 'Basic realm="Gitea"' }).end();
  if (at.startsWith('/api/')) {
    const [, repo] = /^.api.v1.repos.(agenity.[^/]+)$/.exec(at) || [], asks = asked.method + ' ' + at;
    if (/^GET .api.v1.users.[^/]+$/.test(asks)) return answer.writeHead(404).end(); // no project has an account yet
    const says = repo ? is(repo) : /^POST .*.tokens$/.test(asks) ? { sha1: 'a'.repeat(40) } : at === '/api/v1/user' ? { login: 'agenity' } : at.endsWith('/search') ? { data: url.searchParams.get('page') > 1 ? [] : all() } : [];
    return answer.writeHead(200, { 'content-type': 'application/json' }).end(JSON.stringify(says));
  }
  fs.readFile(dir + '/repositories' + at.replace(/^(.[^/]+.[^/.]+)(?:.git)?[/]/, '$1.git/'), (no, file) => { answer.writeHead(no ? 404 : 200).end(no ? '' : file); });
}).listen(port, '127.0.0.1');
const waits = () => (fs.existsSync(dir + '/stands') ? stands() : setTimeout(waits, 20));
waits();
`;

/** A project of somebody who has used this Agenity before, with these texts, at a server that stands: its folder. The program needs GITEA in its PATH. */
export async function ownGit(a: Awaited<ReturnType<typeof program>>, texts: Record<string, string>) {
  const own = join(a.home, 'state', 'built-in-git'), shop = join(a.home, 'state', 'workspaces', 'embedded-shop'), inner = createServer();
  await new Promise<void>((done) => inner.listen(0, '127.0.0.1', done));
  const { port } = inner.address() as AddressInfo;
  await new Promise((done) => inner.close(done));
  const bare = join(own, 'repositories', 'agenity', 'shop.git');
  mkdirSync(dirname(bare), { recursive: true });
  writeFileSync(join(own, 'app.ini'), `HTTP_PORT = ${port}\n`);
  writeFileSync(join(own, 'credentials.json'), JSON.stringify({ clone_url_base: `http://127.0.0.1:${port}`, admin_user: 'agenity', admin_pass: 'made up' }));
  writeFileSync(join(own, 'stands'), '');
  const git = (...args: string[]) => execFileSync('git', ['-c', 'user.name=Ann', '-c', 'user.email=ann@example.org', '-c', 'commit.gpgsign=false', ...args]);
  for (const [name, text] of Object.entries(texts)) { mkdirSync(dirname(join(shop, name)), { recursive: true }); writeFileSync(join(shop, name), text); }
  git('init', '-q', '-b', 'main', shop);
  git('-C', shop, 'add', '.');
  git('-C', shop, 'commit', '-q', '-m', 'The first texts');
  git('clone', '-q', '--bare', shop, bare);
  git('-C', bare, 'update-server-info');
  git('-C', shop, 'remote', 'add', 'origin', `http://127.0.0.1:${port}/agenity/shop.git`);
  await a.restart('SIGTERM');
  return shop;
}
