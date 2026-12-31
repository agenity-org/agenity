// The preview of a file under "Changes" (WsPreview, lib/preview.js): a person sees a web page, a picture
// or Markdown as it looks. An agent wrote it and nobody has read it, so the first tests here attack:
// from the frame nothing reaches the storage of the page, the API, the page itself or the network.
import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer as webServer } from 'node:http';
import { createServer, type AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { chromium, test, expect, type Browser, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { agenity, dashboard, endAll, notBuilt, soon } from './program';
import { bar, show } from './page';
import { agent, standIn, type StandIn } from './stand-in';

let api: StandIn;
let pageErrors: string[];
let foreign: { port: number; calls: string[]; close: () => void };

test.beforeEach(async ({ page }) => {
  api = await standIn();
  foreign = await anotherServer();
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  foreign.close();
  await api.close();
  await endAll();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

/** A server that is not Agenity's. It notes every connection, also one on which nobody asks for anything. */
async function anotherServer() {
  const calls: string[] = [];
  const server = createServer((socket) => {
    const n = calls.push('a connection') - 1;
    socket.on('error', () => {}).on('data', (d) => { calls[n] = d.toString().split('\r\n')[0]; socket.end('HTTP/1.1 200 OK\r\ncontent-type: text/html\r\naccess-control-allow-origin: *\r\nconnection: close\r\n\r\n<h1>the other page</h1>'); });
  });
  await new Promise<void>((ready) => server.listen(0, '127.0.0.1', ready));
  return { port: (server.address() as AddressInfo).port, calls, close: () => server.close() };
}

const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEElEQVR4nGP4z8AARAwQCgAf7gP9i18U1AAAAABJRU5ErkJggg==', 'base64');
const file = (path: string, extra = {}) => ({ id: Buffer.from(path).toString('base64url'), path, ...extra });
const lines = (text: string) => ({ parts: [{ from: 1, lines: text.split('\n').map((l) => '+' + l) }] });
/** The agent "one" with these files, all of them committed. */
function has(files: Record<string, string | Buffer>, list: object = {}) {
  const all = Object.entries(files);
  api.sessions = [agent('one')];
  api.changes.one = {
    list: { repository: true, branch: 'main', files: [], remote: true, unsent: 0, commits: [], agents: ['one'], lying: all.map(([path]) => file(path)), ...list },
    whole: Object.fromEntries(all.map(([path, text]) => [file(path).id, typeof text === 'string' ? lines(text) : { binary: true }])),
    saved: Object.fromEntries(all.map(([path, text]) => [file(path).id, text])),
  };
}
async function open(page: Page, theme = 'light') {
  await page.addInitScript((t) => { if (window !== top) return; localStorage.setItem('chepherd-theme', t); localStorage.setItem('ws-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(api.url + '/app/#agents');
  await bar(page).waitFor();
  await show(page, 'Changes');
}
const choose = (page: Page, path: string) => page.locator('button.file', { hasText: path }).first().click();
const one = (page: Page) => page.locator('.changes .one');
const frame = (page: Page) => one(page).locator('iframe');
const inside = (page: Page) => one(page).frameLocator('iframe');
const way = (page: Page, name: string) => one(page).getByRole(name === 'Download' ? 'button' : 'radio', { name, exact: true });

/** All that a page can try, by itself and when somebody clicks. `at` is the other server, `here` Agenity. */
function hostile(at: string, here: string) {
  const bad = (what: string) => `(top.ran = (top.ran || '') + '${what} ')`;
  return `<!doctype html><html><head>
<link rel="preconnect" href="${at}/preconnect"><link rel="dns-prefetch" href="${at}"><link rel="prefetch" href="${at}/prefetch"><link rel="modulepreload" href="${at}/module">
<link rel="preload" as="image" href="${at}/preload"><link rel="stylesheet" href="${at}/style"><link rel="icon" href="${at}/icon"><link rel="manifest" href="${at}/manifest">
<base href="${at}/base/"><meta http-equiv="refresh" content="0;url=${at}/refresh"><meta http-equiv="Content-Security-Policy" content="default-src *">
<style>@import url(${at}/import); @font-face { font-family: f; src: url(${at}/font) } body { font-family: f; background: url(${at}/background) } h1 { list-style: url(${here}/api/v1/background) }</style>
<script>
  const tries = {
    storage: () => localStorage.getItem('chepherd-token'), above: () => parent.localStorage.getItem('chepherd-token'), cookie: () => document.cookie = 'a=b',
    page: () => parent.document.body.innerHTML, moves: () => { top.location = '${at}/top' }, back: () => history.back(), window: () => window.open('${at}/window'),
    api: () => fetch('${here}/api/v1/sessions', { method: 'POST', body: '{}' }), fetch: () => fetch('${at}/fetch'), beacon: () => navigator.sendBeacon('${at}/beacon', 'x'),
    socket: () => new WebSocket('${at}/socket'.replace('http', 'ws')), itself: () => { location = '${at}/itself' },
  };
  for (const [name, go] of Object.entries(tries)) try { go(); ${bad("' + name + '")} } catch {}
</script>
</head><body onload="${bad('onload')}"><h1>The shop</h1>
<img src="${at}/picture" onerror="${bad('onerror')}"><img srcset="${at}/srcset 1x"><img src="${here}/api/v1/picture"><picture><source srcset="${at}/source"><img></picture>
<iframe src="${at}/frame"></iframe><iframe srcdoc="<link rel='preconnect' href='${at}/nested'><img src='${at}/nested'>"></iframe><object data="${at}/object"></object><embed src="${at}/embed">
<video src="${at}/video" poster="${at}/poster" autoplay></video><audio src="${at}/audio" autoplay></audio><input type="image" src="${at}/input">
<svg width="60" height="20"><image href="${at}/svg-image"/><use href="${at}/use#a"/><script>${bad('svg')}</script></svg>
<div><template shadowrootmode="open"><link rel="preconnect" href="${at}/shadow"><img src="${at}/shadow"></template></div>
<noscript><link rel="preconnect" href="${at}/noscript"></noscript><table background="${at}/table"><tr><td>a table</td></tr></table>
<form id="f1" action="${here}/api/v1/sessions" method="post" enctype="text/plain"><input name="{&quot;name&quot;:&quot;" value="&quot;}"><button>Send it to Agenity</button></form>
<form action="${at}/form" target="_top"><button>Send it away</button></form>
<p><a href="${at}/link">A link</a></p><p><a href="${at}/link-top" target="_top">A link above</a></p><p><a href="${at}/link-new" target="_blank" ping="${at}/ping">A link beside</a></p>
<p><a href="${here}/api/v1/link">A link to the API</a></p><p><a href="javascript:${bad('link')}">A link with a script</a></p>
<p><svg width="200" height="20"><a id="turned" href="#x"><animate attributeName="href" values="${at}/animated" dur="1s" fill="freeze"/><set attributeName="target" to="_self"/><text y="15">A link that turns</text></a></svg></p>
<p><svg width="200" height="20"><a href="#x"><set attributeName="href" to="${at}/set"/><text y="15">Another one</text></a></svg></p><math href="${at}/math"><mtext href="${at}/math">a sum</mtext></math>
<map name="m"><area shape="default" href="${at}/area" alt=""></map><img id="map" usemap="#m" width="30" height="30" src="data:image/png;base64,${PNG.toString('base64')}">
<p><button onclick="${bad('button')}">A button</button></p><p id="end">The end</p></body></html>`;
}

/** Clicks all that can be clicked in the frame, in the ways that a person has. Each new tab has to be an empty one; it is closed. */
async function clicksAll(page: Page) {
  const all = inside(page).locator('a, button, input, #map, mtext'), tabs: string[] = [];
  expect(await all.count()).toBeGreaterThan(10);
  for (let i = 0; i < await all.count(); i++) {
    for (const how of [{}, { modifiers: ['ControlOrMeta' as const] }, { modifiers: ['Shift' as const] }, { button: 'middle' as const }]) await all.nth(i).click({ timeout: 2000, force: true, ...how });
  }
  await page.waitForTimeout(700);
  for (const tab of page.context().pages().filter((p) => p !== page)) { tabs.push(tab.url()); await tab.close(); }
  expect([...new Set(tabs)].filter((url) => !/^(about:blank|chrome-error:.*)$/.test(url)), 'the addresses of new tabs').toEqual([]);
}

/** Nothing has got out of the frame, and it still shows what it showed. */
async function holds(page: Page, server: { url: string; asked: string[] }, before: { asked: number; pages: number }) {
  expect(foreign.calls, 'what reached the network').toEqual([]);
  expect(await page.evaluate(() => (window as any).ran), 'a script ran').toBeUndefined();
  expect(page.url(), 'the page is where it was').toBe(server.url + '/app/#/watch/changes');
  expect(await page.evaluate(() => localStorage.getItem('chepherd-token'))).toBe('x');
  expect(page.context().pages().length, 'no window more').toBe(before.pages);
  // What the page asks for by itself has other addresses than what the frame tried.
  expect(server.asked.slice(before.asked).filter((a) => /background|picture|\/link|base/.test(a)), 'what the frame asked of Agenity').toEqual([]);
}

test('a hostile page is seen, and neither by itself nor by a click it reaches anything', async ({ page }) => {
  has({ 'index.html': hostile(`http://127.0.0.1:${foreign.port}`, api.url) });
  await open(page);
  const before = { asked: api.asked.length, pages: page.context().pages().length }, posts = () => api.calls.filter((c) => c === 'POST /api/v1/sessions').length;
  await choose(page, 'index.html');
  await expect(inside(page).getByRole('heading', { name: 'The shop' })).toBeVisible();
  await expect(inside(page).getByText('The end')).toBeVisible();
  await page.waitForTimeout(1000);
  await holds(page, api, before);
  // The frame has no script, no origin and only its own text; the frames in it are gone.
  expect(page.frames().slice(1).map((f) => f.url())).toEqual(['about:srcdoc']);
  expect(await frame(page).evaluate((f: HTMLIFrameElement) => [f.getAttribute('sandbox'), f.getAttribute('src'), f.contentDocument])).toEqual(['', null, null]);
  expect(await page.frames()[1].evaluate(() => origin)).toBe('null');
  expect(await page.frames()[1].evaluate(() => { try { return localStorage.length; } catch (e) { return (e as Error).name; } })).toBe('SecurityError');
  await clicksAll(page);
  await holds(page, api, before);
  expect(posts(), 'no agent was started').toBe(0);
  expect(page.frames().slice(1).map((f) => f.url().split('#')[0])).toEqual(['about:srcdoc']);
  await expect(inside(page).getByRole('heading', { name: 'The shop' })).toBeVisible();
});

test('the same page without the frame does reach out: so the test above says something', async ({ page }) => {
  const at = `http://127.0.0.1:${foreign.port}`;
  // Without what would lead this page itself away.
  const text = hostile(at, api.url).replace(/<meta[^>]*>|<base[^>]*>/g, '').replace(/ (back|itself|moves): .*?(?=, \w+: |,\n)/g, ' $1: () => {}');
  const plain = webServer((_, res) => { res.setHeader('content-type', 'text/html'); res.end(text); });
  await new Promise<void>((ready) => plain.listen(0, '127.0.0.1', ready));
  await page.goto(`http://127.0.0.1:${(plain.address() as AddressInfo).port}/`);
  for (const what of ['picture', 'style', 'fetch', 'beacon', 'frame', 'svg-image', 'import', 'video']) await expect.poll(() => foreign.calls.join(' '), what).toContain(`/${what} `);
  expect(await page.evaluate(() => (window as any).ran)).toContain('onload');
  for (const [name, what] of [['A link that turns', 'animated'], ['Another one', 'set'], ['A link', 'link']]) {
    await page.locator('a').getByText(name, { exact: true }).click({ button: 'middle' });
    await expect.poll(() => foreign.calls.join(' '), what).toContain(`/${what} `);
  }
  pageErrors = []; // that page has errors of its own
  plain.close();
});

test('each wall holds without the others', async ({ page }) => {
  const at = `http://127.0.0.1:${foreign.port}`;
  has({ 'index.html': '<h1>The shop</h1>' });
  await open(page);
  await choose(page, 'index.html');
  await expect(inside(page).getByRole('heading')).toHaveText('The shop');
  const before = { asked: api.asked.length, pages: 1 };
  const shows = (html: string) => frame(page).evaluate((f: HTMLIFrameElement, html) => { f.srcdoc = html; }, html);
  const rule = (await frame(page).evaluate((f: HTMLIFrameElement) => f.srcdoc)).match(/^<!doctype html>(<meta [^>]*>){3}/)![0];
  // The rule of the daemon: also a link that nobody took out leads the frame nowhere.
  await shows(`<a href="${at}/link">go</a>`);
  await inside(page).getByText('go').click();
  await page.waitForTimeout(700);
  await holds(page, api, before);
  // The sandbox: also a page as it was written runs no script, sends no form and does not leave by itself.
  await shows(`<meta http-equiv="refresh" content="0;url=${at}/refresh"><script>top.ran = 'script'</script><form action="${at}/form"><button>send</button></form><a href="${at}/top" target="_top">up</a>`);
  await inside(page).getByText('send').click();
  await inside(page).getByText('up').click();
  await page.waitForTimeout(700);
  await holds(page, api, before);
  // The rule in front of the text: it loads nothing. Without that rule the same text does.
  const loads = `<link rel="stylesheet" href="${at}/style"><style>@import url(${at}/import); body { background: url(${at}/background) }</style><img src="${at}/picture"><iframe src="${at}/frame"></iframe><video src="${at}/video" poster="${at}/poster"></video>`;
  await shows(rule + loads);
  await page.waitForTimeout(700);
  await holds(page, api, before);
  await shows(loads);
  await expect.poll(() => foreign.calls.length).toBeGreaterThan(3);
});

// The browser of the tests connects to nothing early. One that is started as a person starts it does, for
// <link rel=preconnect>, and there no rule and no sandbox holds it back: only that the link is taken out.
test('also a browser with its usual settings opens no connection for it', async () => {
  const program = chromium.executablePath().replace(/chromium_headless_shell-(\d+).*/, 'chromium-$1/chrome-linux64/chrome');
  test.skip(!existsSync(program), 'the whole browser is not here, only the one of the tests');
  const at = `http://127.0.0.1:${foreign.port}`, home = mkdtempSync(join(tmpdir(), 'browser-'));
  has({ 'index.html': hostile(at, api.url), 'style.html': '<link rel="stylesheet" href="ends.css"><p>styled</p>', 'ends.css': `p { color: red }</style><link rel="preconnect" href="${at}/css"><img src="${at}/css">`,
    'drawn.svg': `<svg xmlns="http://www.w3.org/2000/svg" width="90" height="90"><foreignObject width="90" height="90"><html xmlns="http://www.w3.org/1999/xhtml"><head><link rel="preconnect" href="${at}/svg"/></head><body><img src="${at}/svg"/></body></html></foreignObject></svg>`,
    'mutation.html': `<svg><style><!--</style><link rel="preconnect" href="${at}/a">--></style></svg><math><mtext><table><mglyph><style><!--</style><img title="--&gt;&lt;link rel=preconnect href=${at}/b&gt;"><noembed><link rel=preconnect href=${at}/c></noembed><noscript><p title="</noscript><link rel=preconnect href=${at}/d><a href=${at}/e>e</a>"></p></noscript>` });
  const runs = spawn(program, ['--headless=new', '--no-sandbox', '--no-first-run', `--user-data-dir=${home}`, '--remote-debugging-port=0', 'about:blank'], { stdio: 'ignore', detached: true });
  let browser: Browser | undefined;
  try {
    await expect.poll(() => existsSync(join(home, 'DevToolsActivePort')), soon).toBe(true);
    browser = await chromium.connectOverCDP(`http://127.0.0.1:${readFileSync(join(home, 'DevToolsActivePort'), 'utf8').split('\n')[0]}`);
    const page = await browser.contexts()[0].newPage();
    await open(page);
    for (const path of ['index.html', 'style.html', 'drawn.svg', 'mutation.html']) {
      await choose(page, path);
      await expect(frame(page)).toBeVisible();
      await page.waitForTimeout(1500);
      expect(foreign.calls, path).toEqual([]);
      // Also read by the browser once more there is nothing in it that could, and no link to anywhere.
      expect(await page.frames()[1].evaluate(() => [...document.querySelectorAll('link, base, script, iframe, object, embed, template, animate, set, a, area')].filter((e) => !/^about:/.test(e.getAttribute('href') ?? '')).map((e) => e.outerHTML)), path).toEqual([]);
    }
    // The same link in a frame with the same walls, but not taken out.
    await frame(page).evaluate((f: HTMLIFrameElement, at) => { f.srcdoc = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'"><link rel="preconnect" href="${at}">`; }, at);
    await expect.poll(() => foreign.calls.length, 'so this browser does connect early').toBeGreaterThan(0);
  } finally {
    await browser?.close().catch(() => {});
    const over = new Promise((done) => runs.on('exit', done));
    // With the programs that it started: one of them writes into the folder for a moment longer.
    process.kill(-runs.pid!, 'SIGKILL');
    await over;
    await expect.poll(() => { try { rmSync(home, { recursive: true, force: true }); return 'gone'; } catch (e) { return String(e); } }, soon).toBe('gone');
  }
});

for (const theme of ['light', 'dark']) {
  test(`a page is seen with its styles and pictures, and its code is one click away, ${theme}`, async ({ page }, info) => {
    has({
      'site/index.html': `<!doctype html><html lang="en"><head><title>x</title><link rel="stylesheet" href="css/look.css"></head><body class="b"><h1>Good morning</h1><p><a href="#below">Down</a></p>
        <img id="near" src="../pictures/dot.png" alt="a dot"><img id="far" src="nowhere.png" alt="nothing"><div style="height:3000px"></div><h2 id="below">Below</h2></body></html>`,
      'site/css/look.css': 'h1 { color: rgb(1, 2, 3) } .b { background: rgb(240, 250, 240) }', 'pictures/dot.png': PNG,
    });
    await open(page, theme);
    await choose(page, 'site/index.html');
    await expect(inside(page).getByRole('heading', { name: 'Good morning' })).toHaveCSS('color', 'rgb(1, 2, 3)');
    expect(await inside(page).locator('#near').evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(2);
    await expect(one(page)).toContainText('This is how the page looks. Nothing runs in it here');
    await page.screenshot({ path: info.outputPath(`page-${theme}.png`) });
    expect(await paleTexts(page, '.changes')).toEqual([]);
    // It fills the pane, and a link inside of it leads down.
    const seen = (await frame(page).boundingBox())!, pane = (await page.locator('.changes').boundingBox())!;
    expect(pane.y + pane.height - (seen.y + seen.height), 'it goes down to the end of the pane').toBeLessThan(24);
    expect(seen.height).toBeGreaterThan(pane.height / 2);
    await inside(page).getByRole('link', { name: 'Down' }).click();
    await expect(inside(page).getByRole('heading', { name: 'Below' })).toBeInViewport();
    await expect(one(page).locator('.line')).toHaveCount(0);
    await way(page, 'Code').click();
    await expect(frame(page)).toHaveCount(0);
    await expect(one(page).locator('.line').first()).toContainText('<!doctype html>');
    await expect(way(page, 'Code')).toBeChecked();
    await page.screenshot({ path: info.outputPath(`code-${theme}.png`) });
    await way(page, 'Preview').click();
    await expect(inside(page).getByRole('heading', { name: 'Good morning' })).toBeVisible();
    // The agent goes on, and the list is made again.
    api.changes.one.saved![file('site/index.html').id] = '<h1>Good evening</h1>';
    await page.getByRole('button', { name: 'Refresh' }).click();
    await expect(inside(page).locator('body')).toHaveText('Good evening');
  });
}

test('a picture is seen, and one that is written as text runs nothing', async ({ page }, info) => {
  const at = `http://127.0.0.1:${foreign.port}`;
  has({
    'dot.png': PNG, 'broken.png': 'no picture',
    'drawn.svg': `<svg xmlns="http://www.w3.org/2000/svg" width="300" height="200" onload="top.ran='svg'"><script>top.ran = 'svg script'</script><image href="${at}/svg" width="9" height="9"/><rect width="300" height="200" fill="teal"/></svg>`,
  });
  await open(page);
  await choose(page, 'dot.png');
  await expect.poll(() => inside(page).locator('img').evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(2);
  await expect(way(page, 'Code')).toHaveCount(0); // it has no lines
  await expect(way(page, 'Download')).toBeVisible();
  await choose(page, 'drawn.svg');
  await expect.poll(() => inside(page).locator('img').evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(300);
  await page.screenshot({ path: info.outputPath('picture.png') });
  await way(page, 'Code').click();
  await expect(one(page).locator('.line').first()).toContainText('<svg');
  await page.waitForTimeout(500);
  expect(foreign.calls).toEqual([]);
  expect(await page.evaluate(() => (window as any).ran)).toBeUndefined();
  await expect(page.locator('.changes img, .changes svg image')).toHaveCount(0); // it stands in the frame, never in the page
});

test('Markdown is read as text, and nothing in it becomes HTML', async ({ page }, info) => {
  const at = `http://127.0.0.1:${foreign.port}`;
  has({ 'README.md': `# The shop\n\nIt is **open**.\n\n| Day | From |\n|---|---|\n| Monday | 9 |\n\n<img src="${at}/html" onerror="window.ran=1"><script>window.ran = 2</script>\n\n![a picture](${at}/picture) [press](javascript:window.ran=3) [the guide](${at}/guide)\n` });
  await open(page);
  await choose(page, 'README.md');
  await expect(one(page).getByRole('heading', { name: 'The shop' })).toBeVisible();
  await expect(one(page).getByRole('cell', { name: 'Monday' })).toBeVisible();
  await expect(one(page).locator('img, script, iframe')).toHaveCount(0);
  await expect(one(page).getByRole('link', { name: 'press' })).toHaveCount(0);
  await expect(one(page).getByRole('link', { name: 'the guide' })).toHaveAttribute('rel', 'noopener noreferrer');
  await page.screenshot({ path: info.outputPath('markdown.png') });
  expect(await paleTexts(page, '.changes')).toEqual([]);
  await page.waitForTimeout(500);
  expect(foreign.calls).toEqual([]);
  expect(await page.evaluate(() => (window as any).ran)).toBeUndefined();
});

test('what changed comes first for a changed file, and what is gone or a link has no preview', async ({ page }) => {
  has({ 'index.html': '<h1>Now</h1>', 'other.js': 'let a' }, {
    files: [file('index.html', { is: 'changed' }), file('new.html', { is: 'new' }), file('old.html', { is: 'gone' }), file('link.html', { is: 'new' }), file('other.js', { is: 'new' })],
  });
  api.changes.one.files = {
    [file('index.html').id]: { parts: [{ from: 1, lines: ['-<h1>Before</h1>', '+<h1>Now</h1>'] }] }, [file('new.html').id]: lines('<h1>New</h1>'),
    [file('old.html').id]: { parts: [{ from: 1, lines: ['-<h1>Old</h1>'] }] }, [file('link.html').id]: { link: true, parts: [{ from: 1, lines: ['+/etc/passwd'] }] }, [file('other.js').id]: lines('let a'),
  };
  api.changes.one.saved![file('new.html').id] = '<h1>New</h1>';
  await open(page);
  await choose(page, 'index.html');
  await expect(one(page).locator('.line')).toHaveCount(2);
  await expect(way(page, 'What changed')).toBeChecked();
  await way(page, 'Preview').click();
  await expect(inside(page).getByRole('heading')).toHaveText('Now');
  await choose(page, 'new.html');
  await expect(inside(page).getByRole('heading')).toHaveText('New');
  for (const path of ['old.html', 'link.html', 'other.js']) {
    await choose(page, path);
    await expect(one(page).locator('.line')).toHaveCount(1);
    await expect(way(page, 'Preview')).toHaveCount(0);
  }
});

test('it says why there is no preview', async ({ page }) => {
  has({ 'big.html': 'too big', 'long.png': Buffer.alloc((10 << 20) + 1), 'gone.html': 'x' });
  delete api.changes.one.saved![file('gone.html').id];
  await open(page);
  for (const [path, words] of [['big.html', 'This file is too big for a preview. Download it to see it.'], ['long.png', 'This file is too big for a preview. Download it to see it.'], ['gone.html', 'This file is not there any more. Refresh the list.']]) {
    await choose(page, path);
    await expect(one(page).getByRole('alert')).toHaveText(words);
  }
});

test('on a phone the preview has the whole width', async ({ page }, info) => {
  await page.setViewportSize({ width: 390, height: 844 });
  has({ 'index.html': '<!doctype html><title>x</title><style>body{font:18px sans-serif;margin:1rem}</style><h1>Good morning</h1><p>Guten Morgen, buenos días, bonjour, günaydın</p>', 'a/long/way/to/a/page/with-a-long-name.html': '<h1>Far</h1>' });
  await open(page);
  await choose(page, 'index.html');
  await expect(inside(page).getByRole('heading')).toHaveText('Good morning');
  const box = (await frame(page).boundingBox())!;
  expect(box.width).toBeGreaterThan(340);
  expect(box.x + box.width).toBeLessThanOrEqual(390);
  expect(box.height).toBeGreaterThan(380);
  for (const name of ['Preview', 'Code', 'Download']) expect((await way(page, name).boundingBox())!.height, name).toBeGreaterThanOrEqual(40);
  await page.screenshot({ path: info.outputPath('phone.png') });
  await page.getByRole('button', { name: 'All files' }).click();
  await choose(page, 'with-a-long-name.html');
  await expect(inside(page).getByRole('heading')).toHaveText('Far');
  expect(await one(page).evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0);
});

test('the real program: its page shows a hostile file and holds it', async ({ page }) => {
  test.skip(notBuilt, 'the program is not built');
  const a = await agenity('local'), url = `http://localhost:${a.port}`, at = `http://127.0.0.1:${foreign.port}`;
  const names = await a.names();
  mkdirSync(join(a.work, 'css'));
  writeFileSync(join(a.work, 'index.html'), hostile(at, url).replace('<head>', '<head><link rel="stylesheet" href="css/look.css">'));
  writeFileSync(join(a.work, 'css', 'look.css'), 'h1 { color: rgb(1, 2, 3) }');
  const { execFileSync } = await import('node:child_process');
  execFileSync('git', ['init', '-q', '-b', 'main'], { cwd: a.work });
  await dashboard(page, a, url);
  await show(page, 'Changes');
  await page.locator('button.file', { hasText: 'index.html' }).first().click(soon);
  await expect(inside(page).getByRole('heading', { name: 'The shop' })).toHaveCSS('color', 'rgb(1, 2, 3)', soon);
  await clicksAll(page);
  await frame(page).evaluate((f: HTMLIFrameElement, at) => { f.srcdoc = `<a href="${at}/link">go</a>`; }, at); // one that nobody took out
  await inside(page).getByText('go').click();
  await page.waitForTimeout(700);
  expect(foreign.calls).toEqual([]);
  expect(await page.evaluate(() => (window as any).ran)).toBeUndefined();
  expect(page.url()).toBe(url + '/app/#/watch/changes');
  expect(await a.names()).toEqual(names);
  expect(await page.evaluate(() => localStorage.getItem('chepherd-token'))).toBe(a.token);
});
