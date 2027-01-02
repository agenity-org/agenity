// The real program for a test of the page, with an agent that is a shell. It needs the
// one with the dashboard in it, as the job "web" of ci.yml builds it:
// `npm run build && (cd .. && go build -tags dashboard -o chepherd .)`.
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer, request, type IncomingMessage, type Server, type ServerResponse } from 'node:http';
import { createServer as createSecureServer } from 'node:https';
import { connect, type AddressInfo, type Socket } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, type Page } from '@playwright/test';

const PROGRAM = fileURLToPath(new URL('../../chepherd', import.meta.url));
export const notBuilt = !process.env.CI && !existsSync(PROGRAM);

// On a busy machine the program, its shells and their end take their time.
export const soon = { timeout: 20_000 };

const ends: (() => unknown)[] = [];
/** Ends all that a test has started. Each spec calls it after each test. */
export async function endAll() { for (const end of ends.splice(0).reverse()) await end(); }

export async function listening(server: Server) {
  await new Promise<void>((ready) => server.listen(0, '127.0.0.1', ready));
  ends.push(() => { server.close(); server.closeAllConnections(); });
  return (server.address() as AddressInfo).port;
}
/** The port of a page that is not Agenity's. */
export const anotherPage = () => listening(createServer((_, res) => { res.writeHead(200, { 'content-type': 'text/html' }); res.end('<p>another page</p>'); }));

/** What stands in front of the program and decides who comes in, as a sign-in gate does. */
export class Gate {
  asked: string[] = [];
  refuses: (path: string) => number = () => 0; // the code of the answer
  sendsOn = ''; // to its sign-in page, in place of a code
  renews = false; // sends on to itself, and from there back
  open = new Set<Socket>(); // the WebSockets
  holds = 0; // each of them, for so many milliseconds, before the program hears of it
  count = (what: string) => this.asked.filter((path) => path.includes(what)).length;
}
/** A proxy that asks the program under another Host, as nginx does without a line about it. */
export async function proxy(to: number, more: (req: IncomingMessage) => Record<string, string>, gate = new Gate(), tls?: { key: Buffer; cert: Buffer }) {
  const headers = (req: IncomingMessage) => ({ ...req.headers, host: `127.0.0.1:${to}`, ...more(req) });
  const refused = (req: IncomingMessage) => { gate.asked.push(req.url!); return gate.refuses(req.url!); };
  const answer = (req: IncomingMessage, res: ServerResponse) => {
    const code = refused(req);
    const back = new URL(req.url!, 'http://x').searchParams.get('back');
    if (back) { gate.renews = false; res.writeHead(302, { location: back }).end(); return; }
    if (gate.renews) { res.writeHead(302, { location: '/renew?back=' + encodeURIComponent(req.url!) }).end(); return; }
    if (gate.sendsOn) { res.writeHead(302, { location: gate.sendsOn }).end(); return; }
    if (code) { res.writeHead(code, { 'content-type': 'application/json' }).end('{"error":"no session"}'); return; }
    req.pipe(request({ host: '127.0.0.1', port: to, method: req.method, path: req.url, headers: headers(req) }, (r) => {
      res.writeHead(r.statusCode!, r.headers);
      r.pipe(res);
    }).on('error', () => res.destroy()));
  };
  const server = (tls ? createSecureServer(tls, answer) : createServer(answer)) as Server;
  server.on('upgrade', async (req, socket: Socket) => {
    const code = refused(req);
    if (code) { socket.end(`HTTP/1.1 ${code} No\r\nContent-Length: 0\r\nConnection: close\r\n\r\n`); return; }
    if (gate.holds) await new Promise((over) => setTimeout(over, gate.holds));
    const other = connect(to, '127.0.0.1');
    gate.open.add(socket);
    socket.on('close', () => gate.open.delete(socket));
    other.write(`GET ${req.url} HTTP/1.1\r\n` + Object.entries(headers(req)).map(([k, v]) => `${k}: ${v}\r\n`).join('') + '\r\n');
    for (const [one, two] of [[socket, other], [other, socket]]) one.on('error', () => two.destroy()).on('close', () => two.destroy()).pipe(two);
  });
  return listening(server);
}

/** A key and a certificate for these names, as Go's own tool makes them. */
export function certificate(...names: string[]) {
  const dir = mkdtempSync(join(tmpdir(), 'agenity-tls-'));
  const go = (args: string[], cwd?: string) => execFileSync('go', args, { cwd, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }); // so that an error holds its words
  try {
    go(['run', join(go(['env', 'GOROOT'], dir).trim(), 'src/crypto/tls/generate_cert.go'), '--host', names.join(','), '--ecdsa-curve', 'P256'], dir);
    return { key: readFileSync(join(dir, 'key.pem')), cert: readFileSync(join(dir, 'cert.pem')) };
  } finally { rmSync(dir, { recursive: true, force: true }); }
}

// A port for the program, which listens there a moment later. Meanwhile nobody else may take
// it. So this process holds the first port of a hundred, and gives out the others: another one
// finds that taken and takes another hundred. They are below the ports that the system gives to
// every connection and every listener that asks for none (from 32768 on).
let nextPort = 0;
async function freePort() {
  const listen = (port: number) => new Promise<Server | undefined>((done) => {
    const server = createServer().on('error', () => done(undefined));
    server.listen(port, '127.0.0.1', () => done(server));
  });
  for (;;) {
    if (nextPort % 100 === 0) {
      const first = 100 * (100 + Math.floor(Math.random() * 220)), held = await listen(first);
      if (!held) continue;
      held.unref();
      nextPort = first + 1;
    }
    const port = nextPort++, server = await listen(port);
    if (server) { await new Promise((done) => server.close(done)); return port; }
  }
}

/** The program with an empty state folder and no agent. `first` is what each shell does first. */
export async function program(mode: 'none' | 'local', settings: Record<string, string> = {}, first = '') {
  const home = mkdtempSync(join(tmpdir(), 'agenity-')), work = join(home, 'work'), state = join(home, 'state');
  mkdirSync(work);
  if (first) writeFileSync(join(home, '.profile'), first);
  const port = await freePort(), tools = await freePort();
  const start = () => spawn(PROGRAM, ['run', '--headless', '--no-shepherd', '--state-dir', state, '--listen', `127.0.0.1:${port}`, '--mcp-listen', `127.0.0.1:${tools}`], {
    env: { PATH: process.env.PATH, HOME: home, CHEPHERD_FORCE_BAREEXEC: '1', AGENITY_AGENTS_BESIDE: '1', AGENITY_AUTH_MODE: mode, ...settings }, stdio: ['ignore', 'pipe', 'pipe'],
  });
  let runs = start();
  const a = {
    port, tools, home, work, token: '', said: '', restart: async (signal: 'SIGTERM' | 'SIGKILL', meanwhile = async () => {}) => {
      const over = ended;
      runs.kill(signal);
      await over;
      await meanwhile(); // while it does not run
      runs = start();
      await answers();
    }, names: async () => [] as string[],
    has: (file: string) => existsSync(join(work, file)),
    read: (file: string) => readFileSync(join(work, file), 'utf8').trim(),
  };
  let ended: Promise<unknown>;
  const answers = async () => {
    for (const out of [runs.stdout, runs.stderr]) out.on('data', (text) => { a.said += text; });
    ended = new Promise((done) => runs.on('exit', done));
    await expect.poll(() => fetch(`http://127.0.0.1:${port}/healthz`).then((r) => r.status, () => a.said), { message: 'the program answers', ...soon }).toBe(200);
  };
  ends.push(async () => {
    runs.kill();
    await ended;
    // Agenity asks podman at its start whether it works. One that is ended in between leaves a folder that nobody may open.
    execFileSync('chmod', ['-R', 'u+rwX', home]);
    try { rmSync(home, { recursive: true, force: true, maxRetries: 20, retryDelay: 100 }); } catch (why) {
      // What podman keeps there can belong to somebody else. It is a folder for a moment, and what was tested was right.
      console.warn(`${why}\nleft in ${home}: ${spawnSync('find', [home, '-not', '-type', 'd'], { encoding: 'utf8' }).stdout.split('\n').slice(0, 8).join(', ')}`);
    }
  });
  await answers();
  if (mode === 'local') a.token = readFileSync(join(state, 'auth.printed'), 'utf8').trim();
  return a;
}

export type Program = Awaited<ReturnType<typeof program>>;

/** The same with one agent, "mine": a shell. */
export async function agenity(mode: 'none' | 'local', settings: Record<string, string> = {}, first = '') {
  const a = await program(mode, settings, first);
  // This is a program that asks, and no browser.
  const call = (init: RequestInit) => fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { ...init, headers: a.token ? { Authorization: 'Bearer ' + a.token } : {} });
  const started = await call({ method: 'POST', body: JSON.stringify({ name: 'mine', agent: 'sovereign-shell', cwd: a.work }) });
  expect(started.status, await started.text()).toBe(201);
  a.names = async () => (await (await call({})).json()).sessions.map((s: { name: string }) => s.name).sort();
  return a;
}
export type Agenity = Awaited<ReturnType<typeof agenity>>;

/** Opens the dashboard at this address, with the terminal of "mine". */
export async function dashboard(page: Page, a: Agenity, address: string) {
  await page.addInitScript((t) => { if (window === top) localStorage.setItem('chepherd-token', t); }, a.token || 'x');
  await page.goto(address + '/app/#agents');
  await expect(page.locator('.xterm-rows')).toBeVisible(soon);
}
/** Types a command into it that writes this file, and waits until the shell has done it. */
export async function types(page: Page, a: Agenity, file: string, command = 'echo here') {
  await page.locator('.xterm-helper-textarea').focus();
  await page.keyboard.type(`${command} > ${a.work}/${file}\n`);
  await expect.poll(() => a.has(file), { message: 'what was typed arrives', ...soon }).toBe(true);
}
