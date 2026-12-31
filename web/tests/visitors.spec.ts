// The pages for visitors (/, /docs, /download, /brand, /vs/...): the look of the app, on every screen, and nothing that has to run first.
import { test, expect } from '@playwright/test';
import { paleTexts } from './contrast';
import { standIn, type StandIn } from './stand-in';
import { LOOKS, on } from '../src/lib/look.js';

const HOME = '/index.html'; // at / a daemon shows its own page, and a site this one
const PAGES = [HOME, '/docs/', '/download/', '/brand/', '/vs/claude-code/', '/vs/openrouter/', '/vs/tmux/'];
let api: StandIn;
test.beforeAll(async () => { api = await standIn(); });
test.afterAll(() => api.close());
const rgb = (hex: string) => `rgb(${[1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)).join(', ')})`;

for (const look of ['light', 'dark'] as const) for (const width of [360, 720, 1360]) test(`a visitor sees the same look, ${width} wide, ${look}`, async ({ browser }, info) => {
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
        fits: document.documentElement.scrollWidth <= innerWidth, goesOn: document.documentElement.scrollHeight === innerHeight || (scrollTo(0, 9e9), scrollY > 0),
        steps: levels.every((l, i) => l <= (levels[i - 1] ?? 0) + 1),
        small: [...document.querySelectorAll<HTMLElement>('nav a, a.button')].map((a) => a.getBoundingClientRect()).filter((r) => r.width < 43.5 || r.height < 43.5).length,
        // Two things of one row never lie over each other or outside of what holds them.
        out: [...document.querySelectorAll('.grid > *, .colours > *, td, th, .topbar a')].filter((e) => e.getBoundingClientRect().right > innerWidth + 0.5 || e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent!.trim().slice(0, 40)),
      };
    });
    expect(found, path).toEqual({ ground: rgb(LOOKS[look].ground), head: rgb(on('sun', look).ground), letters: 'Archivo', loaded: true, fits: true, goesOn: true, steps: true, small: 0, out: [] });
    if (path !== '/brand/') expect(await paleTexts(page, 'body'), path).toEqual([]); // that page shows colours of its own
    await page.evaluate(() => scrollTo(0, 0));
    await page.screenshot({ path: info.outputPath(`visit-${width}-${look}-${path.replace(/\W+/g, '-').replace(/^-|-$/g, '')}.png`), fullPage: true });
  }
  expect(wrong).toEqual([]);
  await context.close();
});

test('a visitor reads the pages without a script', async ({ browser }) => {
  const context = await browser.newContext({ javaScriptEnabled: false }), page = await context.newPage();
  await page.goto(api.url + HOME);
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('A control room for your AI engineering team.');
  await page.getByRole('link', { name: 'Get Agenity' }).click();
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Get Agenity');
  await expect(page.getByRole('link', { name: 'Agenity', exact: true })).toHaveAttribute('href', '/');
  await context.close();
});
