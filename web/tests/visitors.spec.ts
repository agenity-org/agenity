// The pages for visitors (/, /docs, /download, /brand, /vs): the look of the app, on every screen, nothing that has to run first, and no word that is not so.
import { test, expect } from '@playwright/test';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { paleTexts } from './contrast';
import { standIn, type StandIn } from './stand-in';
import { LOOKS, SCHEMES, on } from '../src/lib/look.js';

const HOME = '/index.html'; // at / a daemon shows its own page, and a site this one
const PAGES = [HOME, '/docs/', '/download/', '/brand/', '/vs/'];
const here = (path: string) => fileURLToPath(new URL(`../../${path}`, import.meta.url)), read = (path: string) => readFileSync(here(path), 'utf8');
/** The models that the connectors bring which come with Agenity (made by a test of the register). */
const offered = () => JSON.parse(read('web/tests/register.json')).providers as { name: string; get_key?: string; offers: Record<string, string>; models?: { price?: object }[] }[];
let api: StandIn;
test.beforeAll(async () => { api = await standIn(); });
test.afterAll(() => api.close());
const rgb = (hex: string) => `rgb(${[1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)).join(', ')})`;

for (const look of ['light', 'dark'] as const) for (const width of [360, 390, 720, 1360]) test(`a visitor sees the same look, ${width} wide, ${look}`, async ({ browser }, info) => {
  const context = await browser.newContext({ viewport: { width, height: 800 }, colorScheme: look, javaScriptEnabled: true }), page = await context.newPage();
  const wrong: string[] = [];
  page.on('pageerror', (e) => wrong.push(e.message));
  page.on('response', (r) => { if (r.status() >= 400) wrong.push(`${r.status()} ${r.url()}`); });
  for (const path of PAGES) {
    await page.goto(api.url + path);
    await expect(page.getByRole('heading', { level: 1 }), path).toHaveCount(1);
    const found = await page.evaluate(() => {
      const of = (s: string) => getComputedStyle(document.querySelector(s)!);
      const levels = [...document.querySelectorAll('h1, h2, h3')].map((h) => +h.tagName[1]);
      return {
        ground: of('body').backgroundColor, head: of('header').backgroundColor, letters: of('h1').fontFamily.split(',')[0], loaded: [...document.fonts].some((f) => f.family === 'Archivo' && f.status === 'loaded'),
        fits: document.documentElement.scrollWidth <= innerWidth, goesOn: document.documentElement.scrollHeight === innerHeight || (scrollTo({ top: 9e9, behavior: 'instant' }), scrollY > 0),
        steps: levels.every((l, i) => l <= (levels[i - 1] ?? 0) + 1),
        small: [...document.querySelectorAll<HTMLElement>('nav a, a.button, .links a')].map((a) => a.getBoundingClientRect()).filter((r) => r.width < 43.5 || r.height < 43.5).length,
        // Two things of one row never lie over each other or outside of what holds them.
        out: [...document.querySelectorAll('.grid > *, .colours > *, .facts > *, .steps > *, .shown > *, .picture, td, th, .topbar a')].filter((e) => e.getBoundingClientRect().right > innerWidth + 0.5 || e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent!.trim().slice(0, 40)),
      };
    });
    expect(found, path).toEqual({ ground: rgb(LOOKS[look].ground), head: rgb(on('sun', look).ground), letters: 'Archivo', loaded: true, fits: true, goesOn: true, steps: true, small: 0, out: [] });
    expect(await paleTexts(page, 'body'), path).toEqual([]);
    // Each picture that is seen is that of this look, and it is there.
    const pictures = page.locator('.picture img:visible');
    for (let i = 0; i < await pictures.count(); i++) {
      await pictures.nth(i).scrollIntoViewIfNeeded();
      await expect(pictures.nth(i)).toHaveClass(look);
      await expect.poll(() => pictures.nth(i).evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth > 300), path).toBe(true);
    }
    if (path === HOME) expect(await pictures.count(), 'a wide one says nothing on a phone').toBe(width > 600 ? 4 : 3);
    if (path === HOME && width > 1000) expect(new Set(await page.locator('.goes img:visible').evaluateAll((all) => all.map((i) => Math.round(i.getBoundingClientRect().top)))).size, 'they begin on one line').toBe(1);
    await page.evaluate(() => scrollTo({ top: 0, behavior: 'instant' }));
    await page.screenshot({ path: info.outputPath(`visit-${width}-${look}-${path.replace(/\W+/g, '-').replace(/^-|-$/g, '')}.png`), fullPage: true });
  }
  expect(wrong).toEqual([]);
  await context.close();
});

test('who has chosen other colours in the app sees them here too', async ({ page }) => {
  for (const [id, scheme] of Object.entries(SCHEMES)) for (const look of ['light', 'dark'] as const) {
    await page.goto(api.url + '/download/');
    await page.evaluate(([s, t]) => { localStorage.setItem('ws-scheme', s); localStorage.setItem('chepherd-theme', t); }, [id, look]);
    for (const path of [HOME, '/brand/']) {
      await page.goto(api.url + path);
      await expect(page.locator('body')).toHaveCSS('background-color', rgb(scheme[look].ground));
      await expect(page.locator('header')).toHaveCSS('background-color', rgb(on('sun', look, id as keyof typeof SCHEMES).ground));
      expect(await paleTexts(page, 'body'), `${path}, ${id}, ${look}`).toEqual([]);
    }
  }
});

test('a visitor reads the pages without a script', async ({ browser }) => {
  const context = await browser.newContext({ javaScriptEnabled: false }), page = await context.newPage();
  await page.goto(api.url + HOME);
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Say what you want. Your agents build it, and somebody else sees that it works.');
  await page.getByRole('link', { name: 'Get Agenity' }).click();
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Get Agenity');
  await expect(page.getByRole('link', { name: 'Agenity', exact: true })).toHaveAttribute('href', '/');
  await page.getByRole('link', { name: 'Install the chart' }).click();
  await expect(page).toHaveURL(/\/docs\/?#cluster$/);
  await expect(page.getByRole('heading', { name: 'In your cluster' })).toBeInViewport();
  await context.close();
});

test('each link of these pages leads somewhere, also an address of before', async ({ page }) => {
  const seen = new Set<string>();
  for (const path of PAGES) {
    await page.goto(api.url + path);
    for (const href of await page.locator('a[href]').evaluateAll((all) => all.map((a) => a.getAttribute('href')!))) if (!/^https:/.test(href)) seen.add(new URL(href, api.url + path).href);
  }
  expect(seen.size).toBeGreaterThan(9);
  for (const href of seen) {
    if (new URL(href).pathname === '/') continue;
    expect((await page.request.get(href)).status(), href).toBe(200);
    const { hash } = new URL(href);
    if (hash) { await page.goto(href); await expect(page.locator(hash), href).toHaveCount(1); }
  }
  for (const tool of ['claude-code', 'openrouter', 'tmux']) {
    await page.goto(`${api.url}/vs/${tool}/`);
    await expect(page, 'each was a page of its own').toHaveURL(new RegExp(`/vs/#${tool}$`));
    await expect(page.locator(`#${tool} h2`)).toBeInViewport();
  }
});

// Whoever writes "coming soon", copies a command from memory or tells of a feature that has gone is told here.
test('these pages say only what is there today', async ({ page }) => {
  const said: Record<string, string> = {};
  for (const path of PAGES) {
    await page.goto(api.url + path);
    said[path] = await page.evaluate(() => `${document.title} ${document.querySelector('meta[name=description]')!.getAttribute('content')} ${document.body.innerText} ${[...document.images].map((i) => i.alt).join(' ')}`);
    expect(said[path].match(/\b(soon|planned|roadmap|upcoming|will be|API keys?|Adam|Scrum Master|tribes?|yellow|black|white|orange|NewAPI)\b/gi) ?? [], path).toEqual([]);
  }
  // Each command is one that the repository has: of the README, of the chart, or of the script that tries the chart in a real cluster.
  const [readme, cluster, values, make, install] = ['README.md', 'scripts/real-cluster.sh', 'deploy/chart/values.yaml', 'Makefile', 'web/public/install.sh'].map(read);
  await page.goto(`${api.url}/docs/`);
  const commands = (await page.locator('.code-block').allInnerTexts()).join('\n');
  const line = (text: string) => commands.split('\n').some((l) => l.trim() === text);
  const start = readme.match(/curl -fsSL \S+install\.sh \| sh/)![0];
  expect(line(start) && install.includes(start), start).toBe(true);
  expect(line('agenity run') && line('agenity doctor') && existsSync(here('cmd/doctor.go'))).toBe(true);
  expect(line('make agent-image') && /^agent-image:/m.test(make)).toBe(true);
  expect(commands).toContain('helm install agenity deploy/chart');
  expect(cluster).toContain('helm install agenity deploy/chart');
  expect(existsSync(here('deploy/chart/Chart.yaml'))).toBe(true);
  expect(commands).toContain('--set elsewhere.kubernetes.enabled=true');
  expect(values).toMatch(/^elsewhere:\n(  .*\n|\s*\n)*?  kubernetes:\n    enabled: false/m);
  const service = cluster.match(/^agenity="([^"]+)"/m)![1], token = cluster.match(/cat (\/home\/\S+auth\.printed)/)![1];
  expect(commands).toContain(`svc/${service} 8080:${values.match(/webPort: (\d+)/)![1]}`);
  expect(commands).toContain(`exec ${service}-0 -c chepherd --`);
  expect(commands).toContain(`cat ${token}`);
  // The subscriptions that it names are those of the connectors that come with Agenity, each of them, and the README says as much.
  await page.goto(api.url + HOME);
  await expect(page.getByText('When one is nearly used up')).toContainText('Claude, Kimi, ChatGPT and GLM.');
  for (const [name, entry] of [['Claude', 'Claude subscription'], ['ChatGPT', 'ChatGPT subscription'], ['GLM', 'GLM Coding Plan'], ['Kimi', 'Kimi Code']]) { expect(said[HOME]).toContain(name); expect(offered().map((p) => p.name)).toContain(entry); }
});

test('the README names the makers whose models and prices Agenity has, and no other', () => {
  const makers = offered().filter((p) => p.get_key && !('own' in p.offers) && !/ Plan$| Code$/.test(p.name))
    .map((p) => ({ name: p.name.match(/^\w+/)![0], models: !!p.models?.length, price: !!p.models?.some((m) => m.price) }));
  const names = (said: string) => said.split(/, | and /).sort(), readme = read('README.md');
  expect(makers.length).toBeGreaterThan(5);
  expect(names(readme.match(/Agenity knows models of ([^;]+);/)![1])).toEqual(makers.filter((m) => m.models).map((m) => m.name).sort());
  expect(names(readme.match(/It knows the prices of ([^.]+)\./)![1])).toEqual(makers.filter((m) => m.price).map((m) => m.name).sort());
});

test('what stands there about another tool can be read at its own page', async ({ page }) => {
  await page.goto(`${api.url}/vs/`);
  const own: Record<string, RegExp> = { 'claude-code': /^https:\/\/code\.claude\.com\//, openrouter: /^https:\/\/openrouter\.ai\//, tmux: /^https:\/\/github\.com\/tmux\// };
  for (const [tool, site] of Object.entries(own)) {
    const says = page.locator(`#${tool} .grid > div`).first();
    await expect(says).toContainText(/Read there on \d+ \w+ 20\d\d/);
    const links = await says.locator('a').evaluateAll((all) => all.map((a) => (a as HTMLAnchorElement).href));
    expect(links.length).toBeGreaterThan(0);
    for (const link of links) expect(link).toMatch(site);
  }
});

test('the page of the look shows the colours that the app has, and none is written out', async ({ page }) => {
  await page.goto(`${api.url}/brand/`);
  for (const [job, i] of Object.keys(LOOKS.light).map((job, i) => [job, i] as const)) {
    const it = page.locator('.colours > li').filter({ has: page.getByRole('heading', { name: job, exact: true }) });
    await expect(it, `${i} ${job}`).toHaveCount(1);
    for (const [n, look] of (['light', 'dark'] as const).entries()) {
      await expect(it.locator('.one').nth(n)).toContainText((LOOKS[look] as Record<string, string>)[job]);
      await expect(it.locator('.one i').nth(n)).toHaveCSS('background-color', rgb((LOOKS[look] as Record<string, string>)[job]));
    }
  }
  const mark = await (await page.request.get(`${api.url}/favicon.svg`)).text();
  expect(mark).toContain(`fill="${LOOKS.light.sun}"`);
  const licence = await (await page.request.get(`${api.url}/archivo-licence.txt`)).text();
  expect(licence).toBe(read('web/src/fonts/LICENSE'));
  expect(licence, 'nobody has kept the name for the files as they were made').not.toMatch(/with Reserved Font Name/);
  const src = 'web/src/', files = ['pages', 'layouts'].flatMap((d) => readdirSync(here(src + d), { recursive: true, encoding: 'utf8' }).map((f) => `${src}${d}/${f}`)).filter((f) => /\.(astro|js)$/.test(f)).concat(`${src}styles/visitors.css`, `${src}words/visitors.js`, `${src}lib/brand.js`);
  expect(files.length).toBeGreaterThan(10);
  expect(files.filter((f) => /#[0-9a-f]{6}\b|#[0-9a-f]{3}\b(?!\w)|\brgba?\(/i.test(read(f).replace(/#22[68]/g, '')))).toEqual([]);
});
