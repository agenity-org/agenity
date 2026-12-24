// A page that is not Agenity's own, in a real browser, against the real program
// (program.ts): it must start nothing, open no terminal and not show the dashboard
// inside itself, and Agenity's own page must work.
import { createServer, request, type IncomingMessage } from 'node:http';
import { connect } from 'node:net';
import { test, expect, type Page } from '@playwright/test';
import { agenity, anotherPage, dashboard, endAll, listening, notBuilt, soon, types, type Agenity } from './program';

test.skip(notBuilt, 'the program is not built');
// *.localhost is this machine for every browser. The other names stand for one that is
// reached over plain http: there the browser sends no Sec-Fetch-Site.
test.use({ launchOptions: { args: ['--host-resolver-rules=MAP *.test 127.0.0.1, MAP *.example 127.0.0.1'] } });
test.describe.configure({ timeout: 90_000 });
test.afterEach(endAll);

/** Starts an agent from the page that is open, with the request of its wizard. */
const starts = (page: Page, a: Agenity, name: string) => page.evaluate(async ({ name, cwd }) => {
  const r = await fetch('/api/v1/sessions', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ name, agent: 'sovereign-shell', cwd }) });
  return { status: r.status, error: (await r.json()).error };
}, { name, cwd: a.work });

for (const [who, from, to] of [
  ['another port of this machine', 'localhost', 'localhost'],
  ['another subdomain', 'other.site.localhost', 'agenity.site.localhost'],
  ['another website', 'foreign.localhost', 'agenity.localhost'],
  ['another website, plain http', 'foreign.test', 'agenity.test'],
  ['another subdomain, plain http', 'other.site.test', 'agenity.site.test'],
]) {
  test(`a page on ${who} starts nothing, opens no terminal and shows no dashboard`, async ({ page }) => {
    const a = await agenity('none');
    const foreign = await anotherPage();
    await page.goto(`http://${from}:${foreign}/`);
    const socket = await page.evaluate(async ({ to, cwd }) => {
      const agent = (name: string) => ({ name, agent: 'sovereign-shell', cwd });
      const socket = await new Promise((done) => {
        const ws = new WebSocket(`ws://${to}/api-v08/v1/sessions/mine/attach`);
        ws.onopen = () => { ws.send(`echo foreign > ${cwd}/foreign\n`); setTimeout(() => done('open'), 1000); };
        ws.onclose = () => done('refused');
      });
      const url = `http://${to}/api/v1/sessions`;
      await fetch(url, { method: 'POST', mode: 'no-cors', body: JSON.stringify(agent('by-fetch')) });
      const form = Object.assign(document.createElement('form'), { method: 'POST', enctype: 'text/plain', action: url, target: 'answer' });
      const text = JSON.stringify({ ...agent('by-form'), x: '=' }).split('=');
      form.append(Object.assign(document.createElement('input'), { name: text[0], value: text[1] }));
      const frame = (more: object) => new Promise((done) => {
        const f = Object.assign(document.createElement('iframe'), { ...more, onload: done });
        document.body.append(f);
      });
      document.body.append(form);
      await frame({ name: 'answer' }); // it is empty
      const answer = document.querySelector('iframe')!;
      await new Promise((done) => { answer.onload = done; form.submit(); });
      await frame({ src: `http://${to}/app/` });
      return socket;
    }, { to: `${to}:${a.port}`, cwd: a.work });
    // A frame that the browser leaves empty has an address of the browser's own.
    const shown = page.frames().slice(1).map((f) => f.url());
    expect({ socket, typed: a.has('foreign'), agents: await a.names(), shown }).toEqual({ socket: 'refused', typed: false, agents: ['mine'], shown: Array(2).fill('chrome-error://chromewebdata/') });
    expect(a.said).toContain(`refused: a browser asked for a page at "http://${from}:${foreign}"`);
    // In the same browser the dashboard works, and nobody typed anything before.
    await dashboard(page, a, `http://${to}:${a.port}`);
    await types(page, a, 'own');
    expect(a.has('foreign')).toBe(false);
  });
}

for (const [mode, host] of [
  ['none', '127.0.0.1'], ['none', 'localhost'], ['none', 'agenity.test'],
  ['local', '127.0.0.1'], ['local', 'localhost'], ['local', 'agenity.test'], ['local', 'agenity.example'],
] as const) {
  test(`the own page works at ${host} in the mode ${mode}`, async ({ page }) => {
    const a = await agenity(mode);
    await dashboard(page, a, `http://${host}:${a.port}`);
    await types(page, a, 'own');
    const asked = page.waitForRequest((r) => r.method() === 'POST');
    expect(await starts(page, a, 'another')).toMatchObject({ status: 201 });
    // The page adds it to every request. An older Safari shows the program nothing else.
    expect((await asked).headers()['x-agenity-page']).toBe('1');
    expect(await a.names()).toEqual(['another', 'mine']);
    expect(a.said).not.toContain('refused:');
  });
}

test('at a full name over plain http, without the token, the person reads what to do', async ({ page }) => {
  const a = await agenity('none');
  await dashboard(page, a, `http://agenity.example:${a.port}`);
  await expect(page.locator('.xterm-rows')).toContainText('no connection to this terminal', soon);
  const advice = /"http:\/\/agenity\.example:\d+".*over https.*IP address.*sign-in token/;
  expect(await starts(page, a, 'another')).toEqual({ status: 403, error: expect.stringMatching(advice) });
  expect(await a.names()).toEqual(['mine']);
  expect(a.said).toMatch(new RegExp('warning: refused: .*' + advice.source));
});

/** A proxy that asks the program under another Host, as nginx does without a line about it. */
async function proxy(to: number, more: (req: IncomingMessage) => Record<string, string>) {
  const headers = (req: IncomingMessage) => ({ ...req.headers, host: `127.0.0.1:${to}`, ...more(req) });
  const server = createServer((req, res) => {
    req.pipe(request({ host: '127.0.0.1', port: to, method: req.method, path: req.url, headers: headers(req) }, (r) => {
      res.writeHead(r.statusCode!, r.headers);
      r.pipe(res);
    }).on('error', () => res.destroy()));
  });
  server.on('upgrade', (req, socket) => {
    const other = connect(to, '127.0.0.1');
    other.write(`GET ${req.url} HTTP/1.1\r\n` + Object.entries(headers(req)).map(([k, v]) => `${k}: ${v}\r\n`).join('') + '\r\n');
    for (const [one, two] of [[socket, other], [other, socket]]) one.on('error', () => two.destroy()).on('close', () => two.destroy()).pipe(two);
  });
  return listening(server);
}

test('the own page works behind a proxy that names the address in X-Forwarded-Host', async ({ page }) => {
  const a = await agenity('none');
  const port = await proxy(a.port, (req) => ({ 'x-forwarded-host': req.headers.host! }));
  await dashboard(page, a, `http://agenity.test:${port}`);
  await types(page, a, 'own');
  expect(await starts(page, a, 'another')).toMatchObject({ status: 201 });
});

test('behind a proxy that hides the address, the person reads what to do', async ({ page }) => {
  const a = await agenity('none');
  const port = await proxy(a.port, () => ({}));
  await dashboard(page, a, `http://localhost:${port}`);
  await expect(page.locator('.xterm-rows')).toContainText('no connection to this terminal', soon);
  expect(a.said).toMatch(new RegExp(`refused: .*"http://localhost:${port}".*"127.0.0.1:${a.port}".*Host or X-Forwarded-Host`));
});
