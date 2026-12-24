// The real program for a test of the page, with an agent that is a shell. It needs the
// one with the dashboard in it, as the job "web" of ci.yml builds it:
// `npm run build && (cd .. && go build -tags dashboard -o chepherd .)`.
import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { createServer, type Server } from 'node:http';
import { type AddressInfo } from 'node:net';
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

async function freePort() {
  const server = createServer();
  await new Promise<void>((ready) => server.listen(0, '127.0.0.1', ready));
  const { port } = server.address() as AddressInfo;
  await new Promise((done) => server.close(done));
  return port;
}

/** The program with one agent, "mine": a shell. */
export async function agenity(mode: 'none' | 'local') {
  const home = mkdtempSync(join(tmpdir(), 'agenity-')), work = join(home, 'work'), state = join(home, 'state');
  mkdirSync(work);
  const port = await freePort(), tools = await freePort();
  const program = spawn(PROGRAM, ['run', '--headless', '--no-shepherd', '--state-dir', state, '--listen', `127.0.0.1:${port}`, '--mcp-listen', `127.0.0.1:${tools}`], {
    env: { PATH: process.env.PATH, HOME: home, CHEPHERD_FORCE_BAREEXEC: '1', AGENITY_AUTH_MODE: mode }, stdio: ['ignore', 'pipe', 'pipe'],
  });
  const a = {
    port, tools, work, token: '', said: '', names: async () => [] as string[],
    has: (file: string) => existsSync(join(work, file)),
    read: (file: string) => readFileSync(join(work, file), 'utf8').trim(),
  };
  for (const out of [program.stdout, program.stderr]) out.on('data', (text) => { a.said += text; });
  const ended = new Promise((done) => program.on('exit', done));
  ends.push(async () => { program.kill(); await ended; rmSync(home, { recursive: true, force: true }); });
  await expect.poll(() => fetch(`http://127.0.0.1:${port}/healthz`).then((r) => r.status, () => 0), { message: 'the program answers', ...soon }).toBe(200);
  if (mode === 'local') a.token = readFileSync(join(state, 'auth.printed'), 'utf8').trim();
  // This is a program that asks, and no browser.
  const call = (init: RequestInit) => fetch(`http://127.0.0.1:${port}/api/v1/sessions`, { ...init, headers: a.token ? { Authorization: 'Bearer ' + a.token } : {} });
  const started = await call({ method: 'POST', body: JSON.stringify({ name: 'mine', agent: 'sovereign-shell', cwd: work }) });
  expect(started.status, await started.text()).toBe(201);
  a.names = async () => (await (await call({})).json()).sessions.map((s: { name: string }) => s.name).sort();
  return a;
}
export type Agenity = Awaited<ReturnType<typeof agenity>>;

/** Opens the dashboard at this address, with the terminal of "mine". */
export async function dashboard(page: Page, a: Agenity, address: string) {
  await page.addInitScript((t) => localStorage.setItem('chepherd-token', t), a.token || 'x');
  await page.goto(address + '/app/');
  await expect(page.locator('.xterm-rows')).toBeVisible(soon);
}
/** Types a command into it that writes this file, and waits until the shell has done it. */
export async function types(page: Page, a: Agenity, file: string, command = 'echo here') {
  await page.locator('.xterm-helper-textarea').focus();
  await page.keyboard.type(`${command} > ${a.work}/${file}\n`);
  await expect.poll(() => a.has(file), { message: 'what was typed arrives', ...soon }).toBe(true);
}
