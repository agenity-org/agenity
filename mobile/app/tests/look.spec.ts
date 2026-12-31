// The look: one source with the page, letters of its own, and everything to be read, tapped and enlarged on each screen.
import type { Page } from '@playwright/test';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { expect, test, type Agenity } from './agenity';
import { memoryOf, openOf, ownOf, sheetOf } from './projects';

const SRC = join(__dirname, '../src'), WEB = join(__dirname, '../../../web/src');
const files = (readdirSync(SRC, { recursive: true }) as string[]).filter((f) => /\.tsx?$/.test(f)).map((f) => [f, readFileSync(join(SRC, f), 'utf8')] as const);
const SCREENS = ['/', '/state', '/talk', '/board', '/team', '/library', '/library?whose=mine', '/own?id=own-b', '/sentence', '/menu', '/ticket?team=bookshop&number=2', '/source?team=bookshop&id=ticket:12%23comment-20270105T141502', '/parts', '/chats', '/chat/ada', '/chat/Agenity', '/project/bookshop', '/project/garden-sensors', '/room/bookshop', '/settings', '/settings/language', '/phone'];
/** Everything that a screen can show is there. */
const full = ({ state }: Agenity) => { state.memory = memoryOf(); state.sheets = { 2: sheetOf() }; state.courses.bookshop = openOf('shop'); state.mine = ownOf(); state.mineIs = { place: 'beside', off: true, shared: ['bookshop'], several: true }; Object.assign(state.chats[2], { needs: 'sign_in' }); state.said.ada[3].noted = [{ id: 'own-a', text: 'Write prices without cents.', project: 'x', team: 'bookshop' }]; };
/** The screen stands there, in its letters: an empty page has no fault. */
async function rests(page: Page) {
  await expect(page.getByRole('heading').first()).toBeVisible();
  await expect.poll(() => page.evaluate(() => [...document.fonts].filter((f) => f.status === 'loaded').length)).toBe(3);
  await page.waitForTimeout(500);
  expect(await page.evaluate(() => document.body.innerText.length)).toBeGreaterThan(60);
}

test('no colour and no weight of a letter is written out in the app: they come from the look of the page', () => {
  for (const [file, text] of files) {
    expect(text.match(/['"`]#[0-9a-f]{3,8}['"`]|rgba?\(/gi), file).toBeNull();
    if (file !== 'theme.ts') expect(text.match(/fontWeight|fontStyle/g), file).toBeNull();
  }
});

test('the signs are those of the page, line by line', () => {
  const linesOf = (text: string) => { const from = text.indexOf('LINES = {'); return Object.fromEntries([...text.slice(from, text.indexOf('\n  };', from) > 0 ? text.indexOf('\n  };', from) : text.indexOf('\n};', from)).matchAll(/^\s+'?([\w-]+)'?: '([^']+)'/gm)].map((m) => [m[1], m[2]])); };
  const its = linesOf(readFileSync(join(WEB, 'components/Icon.svelte'), 'utf8')), ours = linesOf(files.find(([f]) => f.endsWith('Icon.tsx'))![1]);
  expect(Object.keys(ours).length).toBeGreaterThan(15);
  for (const [name, line] of Object.entries(ours)) expect(line, name).toBe(its[name]);
});

test('every text of a screen stands in the folder of the words', () => {
  for (const [file, text] of files) {
    if (!/^(app|parts)\//.test(file) || file === 'app/parts.tsx') continue;
    const code = text.replace(/\/\/.*$|\/\*[\s\S]*?\*\//gm, '');
    expect(code.match(/>\s*[A-Z][a-z]+[^<>{}=;()]*</g), `${file}: between tags`).toBeNull();
    expect(code.match(/\b(title|label|placeholder|aria-label|why|more|what)="[A-Z][^"]*"/g), `${file}: in a property`).toBeNull();
  }
});

test('the letters are Archivo, from the app itself, and nothing asks another server', async ({ app, agenity, page }) => {
  const asked: string[] = [];
  page.on('request', (r) => { if (!r.url().startsWith(agenity.at) && !/^(data|blob):/.test(r.url())) asked.push(r.url()); });
  await app('/parts');
  await rests(page);
  const { loaded, others } = await page.evaluate(() => ({
    loaded: [...document.fonts].filter((f) => f.status === 'loaded').map((f) => f.family.replace(/"/g, '')).sort(),
    others: [...document.querySelectorAll('body *')].filter((e) => [...e.childNodes].some((n) => n.nodeType === 3 && n.textContent!.trim())).filter((e) => !['STYLE', 'SCRIPT', 'NOSCRIPT'].includes(e.tagName) && !/^"?Archivo-/.test(getComputedStyle(e).fontFamily)).map((e) => e.textContent),
  }));
  expect(loaded).toEqual(['Archivo-ExtraBold', 'Archivo-Regular', 'Archivo-SemiBold']);
  expect(others, 'texts in other letters').toEqual([]);
  expect(asked).toEqual([]);
});

/** What cannot be read or tapped on the screen. Colours are measured as WCAG 2.2 does it, with all that lies behind and over them. */
const faults = (page: Page) => page.evaluate(() => {
  type C = [number, number, number, number];
  const parse = (c: string): C => { const n = (c.match(/[\d.]+/g) ?? ['0', '0', '0', '0']).map(Number); return [n[0], n[1], n[2], n[3] ?? 1]; };
  const over = (top: C, below: C): C => [0, 1, 2].map((i) => top[i] * top[3] + below[i] * (1 - top[3])).concat(1) as C;
  const light = (c: C) => { const [r, g, b] = c.slice(0, 3).map((v) => { const x = v / 255; return x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4; }); return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
  const ratio = (a: C, b: C) => { const [x, y] = [light(a), light(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
  const seen = (e: Element) => { const r = e.getBoundingClientRect(), s = getComputedStyle(e); return r.width > 0 && r.height > 0 && s.visibility !== 'hidden'; };
  const ground = (e: Element | null): C => { const all: C[] = []; for (let x = e; x; x = x.parentElement) { const c = parse(getComputedStyle(x).backgroundColor); if (c[3]) all.push(c); if (c[3] === 1) break; } return all.reverse().reduce((below, c) => over(c, below), [255, 255, 255, 1] as C); };
  const bad: string[] = [];
  for (const e of document.querySelectorAll('body *')) {
    if (['STYLE', 'SCRIPT', 'NOSCRIPT'].includes(e.tagName) || !seen(e) || e.closest('[aria-disabled="true"], [aria-hidden="true"]')) continue;
    const s = getComputedStyle(e), name = (e.getAttribute('aria-label') || e.textContent || e.tagName).slice(0, 40);
    if ([...e.childNodes].some((n) => n.nodeType === 3 && n.textContent!.trim())) {
      let clear = 1; for (let x: Element | null = e; x; x = x.parentElement) clear *= Number(getComputedStyle(x).opacity);
      const c = parse(s.color), below = ground(e), size = parseFloat(s.fontSize), needs = size >= 24 || (size >= 18.66 && /Bold/.test(s.fontFamily)) ? 3 : 4.5, is = ratio(over([c[0], c[1], c[2], c[3] * clear], below), below);
      if (is < needs) bad.push(`contrast ${is.toFixed(2)}: ${name}`);
      if (size < 13) bad.push(`letters of ${size}: ${name}`);
    }
    if (e.matches('button, [role=button], [role=tab], [role=radio], [role=link], a, input, textarea') && !e.closest('[data-testid=message]') && !e.matches('[role=switch], input[type=checkbox]')) {
      const r = e.getBoundingClientRect(), box = e.matches('textarea') ? e.parentElement!.getBoundingClientRect() : r;
      if (Math.min(box.width, box.height) < 43.5) bad.push(`to tap ${Math.round(r.width)}×${Math.round(r.height)}: ${name}`);
      if (!(e.getAttribute('aria-label') || e.textContent || (e as HTMLInputElement).placeholder)) bad.push(`without a name: ${e.outerHTML.slice(0, 80)}`);
    }
  }
  return bad;
});
/** What does not fit: the page is wider than the phone, or words stand out of their button or card. */
const spills = (page: Page) => page.evaluate(() => {
  const bad: string[] = [], wide = document.documentElement.clientWidth;
  if (document.documentElement.scrollWidth > wide) bad.push(`the page is ${document.documentElement.scrollWidth} wide`);
  for (const e of document.querySelectorAll('body *')) {
    if (![...e.childNodes].some((n) => n.nodeType === 3 && n.textContent!.trim()) || ['STYLE', 'SCRIPT', 'NOSCRIPT'].includes(e.tagName)) continue;
    const r = e.getBoundingClientRect(), name = e.textContent!.slice(0, 40);
    if (!r.width || !r.height) continue;
    const box = e.closest('button, [role=button], [role=radio], [role=tab], [role=article]')?.getBoundingClientRect();
    if (box && (r.left < box.left - 1 || r.right > box.right + 1 || r.top < box.top - 1 || r.bottom > box.bottom + 1)) bad.push(`out of its button: ${name}`);
    let rolls = false; for (let x = e.parentElement; x; x = x.parentElement) if (/auto|scroll/.test(getComputedStyle(x).overflowX) && x.scrollWidth > x.clientWidth + 1 && getComputedStyle(x).overflowX !== 'hidden') rolls = true;
    if (!rolls && (r.left < -1 || r.right > wide + 1)) bad.push(`out of the screen: ${name}`);
  }
  return bad;
});
/** As a phone does it for who has set larger letters: each size and its line grow, headings to 1.7 only, and what stands in the picture of the burn-down to 1.3 (MOST_LETTERS there). */
const enlarge = (page: Page, by: number) => page.evaluate((by) => {
  const all = [...document.querySelectorAll<HTMLElement>('body *')].filter((e) => [...e.childNodes].some((n) => n.nodeType === 3 && n.textContent!.trim()) || e.matches('textarea, input')).map((e) => { const s = getComputedStyle(e); return [e, parseFloat(s.fontSize), parseFloat(s.lineHeight), /ExtraBold/.test(s.fontFamily)] as const; });
  for (const [e, size, line, head] of all) { const k = e.closest('[data-testid=burn]') ? Math.min(by, 1.3) : head ? Math.min(by, 1.7) : by; e.style.fontSize = `${size * k}px`; if (line) e.style.lineHeight = `${line * k}px`; }
}, by);

for (const look of ['light', 'dark'] as const) for (const width of [390, 430]) test(`everything can be read and tapped: ${look}, ${width} wide`, async ({ app, agenity, page }) => {
  full(agenity);
  await page.setViewportSize({ width, height: 844 });
  await page.emulateMedia({ colorScheme: look });
  for (const path of SCREENS) {
    await app(path);
    await rests(page);
    expect(await faults(page), path).toEqual([]);
    expect(await spills(page), path).toEqual([]);
  }
});

for (const by of [1.35, 2]) test(`who has set larger letters gets them, and everything fits: ${by} times`, async ({ app, agenity, page }) => {
  full(agenity);
  await page.setViewportSize({ width: 390, height: 844 });
  for (const path of SCREENS) {
    await app(path);
    await rests(page);
    await enlarge(page, by);
    expect(await spills(page), path).toEqual([]);
  }
});

test('from right to left nothing leaves the screen', async ({ app, agenity, page }) => {
  full(agenity);
  await page.setViewportSize({ width: 390, height: 844 });
  for (const path of SCREENS) {
    await app(path);
    await rests(page);
    await page.evaluate(() => { document.documentElement.dir = 'rtl'; });
    await page.waitForTimeout(100);
    expect(await spills(page), path).toEqual([]);
  }
});

test('whoever wants less motion sees a still wave, and everybody else a moving one', async ({ app, agenity, page }) => {
  const high = () => page.getByTestId('live-wave').evaluate((e) => [...e.firstElementChild!.children].map((b) => Math.round(b.getBoundingClientRect().height)));
  for (const motion of ['reduce', 'no-preference'] as const) {
    await page.emulateMedia({ reducedMotion: motion });
    await app('/chats');
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    agenity.answers('Agenity', `It is at 23 of 40 points, ${motion}.`);
    await expect(page.getByTestId('live-does')).toHaveText('Tap to interrupt');
    await page.waitForTimeout(400);
    const one = await high();
    await page.waitForTimeout(250);
    expect(one).toHaveLength(15);
    if (motion === 'reduce') expect(await high()).toEqual(one); else expect(await high()).not.toEqual(one);
    await page.getByRole('button', { name: 'End the conversation' }).click();
  }
});

// ---- Before anything is known, and when there is nothing ----

test('an answer that comes at once needs no word, a slow one is named, and a very slow one is explained', async ({ app, agenity, page }) => {
  agenity.state.slow = 6500;
  await app('/chats');
  await expect(page.getByRole('status').filter({ hasText: 'Looking up your chats …' })).toBeVisible();
  await expect(page.getByText('This takes longer than usual.')).toHaveCount(0);
  await expect(page.getByText('This takes longer than usual.')).toBeVisible({ timeout: 6000 });
  await expect(page.getByTestId('chat-row')).toHaveCount(4, { timeout: 9000 });
  await expect(page.getByText('Looking up')).toHaveCount(0);
});

test('without a network and with nothing known it says so, and tries again by hand', async ({ app, agenity, page }) => {
  await app('/chats'); // the page itself has to come from somewhere
  await expect(page.getByTestId('chat-row')).toHaveCount(4);
  await page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('last ')).forEach((k) => localStorage.removeItem(k)));
  agenity.away(true);
  await page.reload();
  const trouble = page.getByRole('alert');
  await expect(trouble).toContainText('Your chats could not be shown');
  agenity.away(false);
  await trouble.getByRole('button', { name: 'Try again' }).click();
  await expect(page.getByTestId('chat-row')).toHaveCount(4);
  await expect(trouble).toHaveCount(0);
});

test('where there is nothing yet, one sentence says what comes here', async ({ app, agenity, page }) => {
  agenity.state.chats = []; agenity.state.courses.bookshop = { repo: 'https://git.example/ada/bookshop', cards: [], days: [] };
  await app('/chats');
  await expect(page.getByRole('heading', { name: 'Nobody to talk with yet' })).toBeVisible();
  await app('/state');
  await expect(page.getByRole('heading', { name: 'No tickets yet' }).or(page.getByRole('heading', { name: 'No tickets here' }))).toBeVisible();
  agenity.state.old = true;
  await app('/project/garden-sensors');
  await expect(page.getByRole('heading', { name: 'No tickets yet' })).toBeVisible();
  await app('/room/garden-sensors');
  await expect(page.getByRole('heading', { name: 'Nothing here yet' })).toBeVisible();
});
