// The look (docs/adr/0034): the colours of lib/look.js measured against each other, and every part of src/parts in every
// state on its page /parts/, on three widths, light and dark. The pictures lie in test-results.
import { readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { expect, test, type Page } from '@playwright/test';
import { parse } from 'svelte/compiler';
import { parse as parseAstro } from '@astrojs/compiler';
import { LOOKS, NAMES, SCHEMES, on, onSunOf } from '../src/lib/look.js';
import { css as theLook } from '../src/styles/look.js';
import { paleTexts } from './contrast';
import { standIn, type StandIn } from './stand-in';

let api: StandIn;
test.beforeEach(async () => { api = await standIn(); });
test.afterEach(async () => { await api.close(); });

const WIDTHS = [[390, 844], [720, 1000], [1360, 860]] as const;
async function open(page: Page, look = 'light', size: readonly [number, number] = WIDTHS[2]) {
  await page.setViewportSize({ width: size[0], height: size[1] });
  await page.addInitScript((t) => localStorage.setItem('chepherd-theme', t), look);
  await page.goto(api.url + '/parts/');
  await page.evaluate(() => document.fonts.ready);
  await expect(page.getByText('Looking up the board')).toBeVisible(); // the page runs
}

for (const [name, scheme] of Object.entries(SCHEMES)) test(`every colour of ${name} can be read on every ground it stands on`, () => {
  const light = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((x) => (x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4))
    .reduce((sum, x, i) => sum + x * [0.2126, 0.7152, 0.0722][i], 0);
  const ratio = (a: string, b: string) => { const [x, y] = [light(a), light(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
  const pale: string[] = [];
  const least = (n: number, what: string, a: string, b: string) => { if (ratio(a, b) < n) pale.push(`${what}: ${ratio(a, b).toFixed(2)} instead of ${n}`); };
  for (const look of ['light', 'dark'] as const) {
    const here = scheme[look], badge = scheme.badge[look];
    for (const surface of ['ground', 'ink', 'sun', 'night']) {
      const c = on(surface, look, name as keyof typeof SCHEMES) as Record<string, string>;
      least(4.5, `letters on the sun, ${surface}, ${look}`, onSunOf(surface, look, name as keyof typeof SCHEMES), c.sun);
      for (const ground of ['ground', 'tint']) {
        for (const text of ['ink', 'soft', 'red', 'sea', 'good', 'warn']) least(4.5, `${text} on ${ground}, ${surface}, ${look}`, c[text], c[ground]);
        least(3, `edge on ${ground}, ${surface}, ${look}`, c.edge, c[ground]);
      }
    }
    const pick = (c: string, i: number) => parseInt(c.slice(i, i + 2), 16);
    const wash = (c: string, part: number) => '#' + [1, 3, 5].map((i) => Math.round(pick(c, i) * part + pick(here.ground, i) * (1 - part)).toString(16).padStart(2, '0')).join('');
    for (const c of ['red', 'sea', 'good', 'warn'] as const) for (const text of [c, 'ink', 'soft'] as const) least(4.5, `${text} on the wash of ${c}, ${look}`, here[text], wash(here[c], 0.1));
    for (const text of ['ink', 'soft'] as const) least(4.5, `${text} on the wash of the sun, ${look}`, here[text], wash(here.sun, scheme.wash / 100));
    least(3, `the badge on the ground, ${look}`, badge.ground, here.ground);
    least(4.5, `the number in the badge, ${look}`, badge.ink, badge.ground);
    for (const [name, value] of Object.entries(NAMES[look])) for (const ground of ['ground', 'tint'] as const) least(4.5, `the name in ${name} on ${ground}, ${look}`, value, here[ground]);
  }
  expect(pale).toEqual([]);
});

for (const look of ['light', 'dark'] as const) for (const size of WIDTHS) {
  test(`the parts at ${size[0]}, ${look}`, async ({ page }, info) => {
    const asked: string[] = [];
    page.on('request', (r) => asked.push(r.url()));
    await open(page, look, size);
    expect(asked.filter((u) => !u.startsWith(api.url)), 'another server').toEqual([]);
    expect(await page.evaluate(() => [...document.fonts].filter((f) => f.family === 'Archivo' && f.status === 'loaded').length), 'Archivo is here').toBeGreaterThan(0);
    expect(await paleTexts(page, '.parts')).toEqual([]);
    // Everything one taps is 44 px high and wide, and nothing stands outside of the page.
    expect(await page.locator('.parts').evaluate((top) => [...top.querySelectorAll('button, a, label:has(input), textarea, [role=button]')]
      .filter((b) => { const r = b.getBoundingClientRect(); return r.height < 43.5 || r.width < 43.5; }).map((b) => `${b.className} ${b.textContent}`))).toEqual([]);
    const outside = () => page.evaluate(() => [...document.querySelectorAll('body *')].filter((e) => { const r = e.getBoundingClientRect(); return r.width > 2 && (r.right > innerWidth + 1 || r.left < -1); }).map((e) => `${e.tagName} ${e.className}`));
    expect(await outside()).toEqual([]);
    await page.locator('.parts').evaluate((e) => { e.style.height = 'auto'; for (const x of [document.documentElement, document.body]) { x.style.height = 'auto'; x.style.overflow = 'visible'; } });
    await page.screenshot({ path: info.outputPath(`parts-${size[0]}-${look}.png`), fullPage: true, animations: 'disabled' });
    // The same from right to left.
    await page.evaluate(() => { document.documentElement.dir = 'rtl'; });
    expect(await outside(), 'from right to left').toEqual([]);
    await page.screenshot({ path: info.outputPath(`parts-${size[0]}-${look}-rtl.png`), fullPage: true, animations: 'disabled' });
    await page.evaluate(() => { document.documentElement.dir = 'ltr'; });

    await page.getByRole('button', { name: 'Open a sheet' }).click();
    const sheet = page.getByRole('dialog', { name: 'Order bread and choose a time' });
    await expect(sheet).toBeVisible();
    expect(await sheet.evaluate((e) => getComputedStyle(e).animationName), 'from below on a phone, where it stands on a wide page').toMatch(size[0] < 760 ? /up$/ : /come$/);
    await page.waitForTimeout(350);
    expect(await paleTexts(page, 'dialog')).toEqual([]);
    const box = (await sheet.boundingBox())!;
    if (size[0] < 760) expect(Math.round(box.y + box.height), 'it comes from below').toBe(size[1]);
    else expect(Math.abs(box.x + box.width / 2 - size[0] / 2)).toBeLessThan(2);
    await page.screenshot({ path: info.outputPath(`sheet-${size[0]}-${look}.png`) });
    await sheet.getByRole('button', { name: 'Good' }).click();
    await page.getByRole('button', { name: 'More for ann' }).click();
    await page.waitForTimeout(100);
    await page.screenshot({ path: info.outputPath(`menu-${size[0]}-${look}.png`) });
    expect(await paleTexts(page, '[role=menu]')).toEqual([]);
  });
}

test('without a choice the page is as the device, before the first thing is drawn', async ({ browser }) => {
  for (const colorScheme of ['light', 'dark'] as const) {
    const page = await browser.newPage({ colorScheme, javaScriptEnabled: false });
    await page.goto(api.url + '/parts/');
    expect(await page.evaluate(() => getComputedStyle(document.body).backgroundColor)).toBe(`rgb(${[1, 3, 5].map((i) => parseInt(LOOKS[colorScheme].ground.slice(i, i + 2), 16)).join(', ')})`);
    await page.close();
  }
});

test('who has chosen other colours has them before the first thing is drawn, light and dark', async ({ browser }) => {
  const rgb = (hex: string) => `rgb(${[1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)).join(', ')})`;
  for (const [name, scheme] of Object.entries(SCHEMES)) for (const look of ['light', 'dark'] as const) for (const says of ['the device', 'the person']) {
    const context = await browser.newContext({ colorScheme: says === 'the device' ? look : look === 'light' ? 'dark' : 'light' });
    const page = await context.newPage();
    await page.addInitScript(([n, t]) => { localStorage.setItem('ws-scheme', n); if (t) localStorage.setItem('chepherd-theme', t); }, [name, says === 'the person' ? look : '']);
    await page.route(/\.js(\?|$)/, (r) => r.abort()); // nothing of the page runs but what stands in its head
    await page.goto(api.url + '/parts/');
    const seen = await page.evaluate(() => {
      const of = (e: Element, what: string) => getComputedStyle(e).getPropertyValue(what);
      return { page: getComputedStyle(document.body).backgroundColor, sun: of(document.body, '--sun'), onSun: of(document.body, '--on-sun'), badge: of(document.body, '--badge'), head: getComputedStyle(document.querySelector('[data-on=sun]')!).backgroundColor };
    });
    expect(seen, `${name}, ${look}, says ${says}`).toEqual({ page: rgb(scheme[look].ground), sun: scheme[look].sun, onSun: scheme.onSun[look], badge: scheme.badge[look].ground, head: rgb(on('sun', look, name as keyof typeof SCHEMES).ground) });
    await context.close();
  }
});

test('nothing jumps when the letters come', async ({ page }) => {
  // The font of the device takes the same room as Archivo until that is there (styles/look.js): the lines break at the same
  // places. One of the many may break differently, because no two fonts share the width of every letter.
  let release = () => {};
  const until = new Promise<void>((r) => { release = r; });
  await page.route('**/*.woff2', async (route) => { await until; await route.continue(); });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(api.url + '/parts/', { waitUntil: 'domcontentloaded' });
  await expect(page.getByText('Looking up the board')).toBeVisible();
  const here = () => page.evaluate(() => [...document.querySelectorAll('.parts :is(h1, h2, h3, p, b, .button, label)')].map((e) => [e.textContent!.slice(0, 40), Math.round(e.getBoundingClientRect().height)] as const));
  const before = await here();
  release();
  await page.waitForFunction(() => [...document.fonts].some((f) => f.family === 'Archivo' && f.status === 'loaded'));
  await page.waitForTimeout(300);
  const after = await here();
  const jumped = before.flatMap(([t, h], i) => (h !== after[i][1] ? [`${t}: ${h} to ${after[i][1]}`] : []));
  expect(before.length).toBeGreaterThan(40);
  expect(jumped.length, jumped.join('\n')).toBeLessThanOrEqual(1);
});

test('the keyboard alone reaches and does everything', async ({ page }) => {
  await open(page);
  const focused = () => page.evaluate(() => document.activeElement?.textContent?.trim() || document.activeElement?.getAttribute('aria-label') || '');

  // A switch: one stop for Tab, the arrows choose.
  await page.getByRole('radio', { name: 'My computer' }).focus();
  await page.keyboard.press('ArrowRight');
  await expect(page.getByTestId('place')).toHaveText('Chosen: c');
  await expect(page.getByRole('radiogroup', { name: 'Where it runs' }).getByRole('radio', { name: 'Company' })).toBeChecked();

  // A busy button keeps the keyboard and does nothing.
  await page.getByRole('button', { name: 'Main thing', exact: true }).focus();
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'Saving …' }).focus();
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'Saving …' }).click({ force: true });
  expect(await focused()).toBe('Saving …');
  await expect(page.getByTestId('pressed')).toHaveText('Pressed 1 times');

  // A sheet: it begins at its name, nothing behind it can be reached, Escape closes it, and the keyboard is where it was.
  await page.getByRole('button', { name: 'Open a sheet' }).focus();
  await page.keyboard.press('Enter');
  const sheet = page.getByRole('dialog', { name: 'Order bread and choose a time' });
  await expect(sheet.getByRole('heading', { name: 'Order bread and choose a time' })).toBeFocused();
  for (let i = 0; i < 6; i++) { await page.keyboard.press('Tab'); expect(await page.evaluate(() => { const a = document.activeElement; return !a || a === document.body || !!a.closest('dialog'); })).toBe(true); }
  await page.keyboard.press('Escape');
  await expect(sheet).toHaveCount(0);
  expect(await focused()).toBe('Open a sheet');

  // A menu: the arrows go round and leave out what cannot be done now, a letter finds, Escape closes.
  await page.getByRole('button', { name: 'More for ann' }).focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('menuitem', { name: 'Continue with …' })).toBeFocused();
  await page.keyboard.press('ArrowUp');
  await expect(page.getByRole('menuitem', { name: 'Delete ann' })).toBeFocused();
  await page.keyboard.press('ArrowUp');
  await expect(page.getByRole('menuitemcheckbox', { name: 'Show its costs' })).toBeFocused();
  await page.keyboard.press('ArrowUp');
  await expect(page.getByRole('menuitem', { name: 'Open the terminal' })).toBeFocused(); // over "Start again", which is off
  await page.keyboard.press('Escape');
  await expect(page.getByRole('menu')).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'More for ann' })).toBeFocused();
  await page.keyboard.press('Enter');
  await page.keyboard.press('d');
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('picked')).toHaveText('delete');
  await expect(page.getByRole('button', { name: 'More for ann' })).toBeFocused();

  // The box: Enter sends once and empties it, Shift and Enter begins a line, and nothing is sent when nothing is there.
  const box = page.getByRole('textbox', { name: 'Message to Agenity' });
  await box.focus();
  await page.keyboard.press('Enter');
  await page.keyboard.type('one');
  await page.keyboard.press('Shift+Enter');
  await page.keyboard.type('two');
  const tall = (await box.boundingBox())!.height;
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('said')).toHaveText('Sent: one\ntwo');
  await expect(box).toHaveValue('');
  expect((await box.boundingBox())!.height).toBeLessThan(tall);
  // What reads is stopped by the same button, unless something is written.
  await page.getByRole('button', { name: 'Stop reading' }).click();
  await expect(page.getByTestId('reads-send')).toHaveAccessibleName('Send');
});

test('a tap beside a sheet closes it, a drag that ends there does not', async ({ page }) => {
  await open(page);
  const sheet = page.getByRole('dialog', { name: 'Order bread and choose a time' });
  await page.getByRole('button', { name: 'Open a sheet' }).click();
  await sheet.getByRole('heading', { name: 'Part 1', exact: true }).hover();
  await page.mouse.down();
  await page.mouse.move(20, 400);
  await page.mouse.up();
  await expect(sheet).toBeVisible();
  await page.mouse.click(20, 400);
  await expect(sheet).toHaveCount(0);
});

test('who listens hears names, numbers and what is going on', async ({ page }) => {
  await open(page);
  await expect(page.getByRole('meter', { name: 'Memory' })).toHaveAttribute('aria-valuetext', '1.1 of 4 GB');
  await expect(page.getByRole('img', { name: '2 things wait for you' })).toBeVisible();
  await expect(page.getByRole('list', { name: 'The team' }).getByRole('listitem')).toHaveCount(4);
  await expect(page.getByRole('status').filter({ hasText: 'Looking up the board' })).toBeVisible();
  await expect(page.getByRole('alert').filter({ hasText: 'The board could not be shown' })).toContainText('The Git server does not answer.');
  // After five seconds it says that this is long, and never before.
  await expect(page.getByText('This takes longer than usual')).toHaveCount(0);
  await expect(page.getByText('This takes longer than usual')).toBeVisible({ timeout: 6000 });
  // Trying again says so on the button, and the keyboard stays there.
  const again = page.getByRole('alert').getByRole('button');
  await again.click();
  await expect(again).toHaveText('Trying …');
  await expect(again).toBeFocused();
  await expect(again).toHaveText('Try again');
});

test('a link has the colour of the words around it, never the blue of the browser', async ({ page }) => {
  await open(page);
  expect(await page.evaluate(() => { const p = document.body.appendChild(document.createElement('p')); p.style.color = 'rgb(1, 2, 3)'; p.innerHTML = '<a href="#x">there</a>'; return getComputedStyle(p.firstElementChild!).color; })).toBe('rgb(1, 2, 3)');
});

test('who wants less motion gets none', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await open(page);
  await page.waitForTimeout(200);
  expect(await page.evaluate(() => document.getAnimations().filter((a) => a.playState === 'running').map((a) => (a as CSSAnimation).animationName))).toEqual([]);
});

test('the parts name their sides after the way one reads, and take each value from the look', () => {
  const folder = fileURLToPath(new URL('../src/parts/', import.meta.url));
  const wrong: string[] = [];
  for (const file of readdirSync(folder).filter((f) => f.endsWith('.svelte'))) {
    const css = readFileSync(folder + file, 'utf8').split('<style>')[1] ?? '';
    for (const found of css.match(/(?:margin|padding|border)-(?:left|right)|text-align: ?(?:left|right)|[; {](?:left|right):|float:|#[0-9a-f]{3,8}\b|var\(--calm-[a-z-]+/gi) ?? []) wrong.push(`${file}: ${found.trim()}`);
  }
  expect(wrong).toEqual([]);
});

test('the pages that the daemon draws by itself have the colours of the look', () => {
  const page = readFileSync(fileURLToPath(new URL('../../internal/rooms/page.go', import.meta.url)), 'utf8'), [light, dark] = [...page.matchAll(/:root \{([^}]*)\}/g)].map((m) => m[1]);
  const colours = (text: string) => Object.fromEntries([...text.matchAll(/--(\w+): (#\w{6})/g)].map((m) => [m[1], m[2]]));
  const of = (look: 'light' | 'dark') => ({ ...Object.fromEntries((['ground', 'ink', 'soft'] as const).map((n) => [n, LOOKS[look][n]])), head: on('sun', look).ground });
  expect(colours(light)).toEqual(of('light'));
  expect(colours(dark)).toEqual(of('dark'));
});

test('a sentence that sends somebody to a place calls it as the page does', () => {
  const root = fileURLToPath(new URL('../../', import.meta.url)), wrong: string[] = [];
  let read = 0;
  for (const folder of ['web/src', 'internal', 'mobile/app/src', 'mobile/core']) for (const file of readdirSync(root + folder, { recursive: true, encoding: 'utf8' }).filter((f) => /\.(js|ts|tsx|svelte|astro|go)$/.test(f) && !f.includes('node_modules'))) {
    read++;
    for (const found of readFileSync(`${root}${folder}/${file}`, 'utf8').match(/(?:under [“\"\\]*More[”\"\\]*,|\bunder State\b|\bState, Checks\b|\bMore, then\b|\bMore, (?:Accounts|Checks|Clusters|Phones|Appearance)|(?:in the settings,? under|\bSettings(?:,| ▸|, then)) [“"]?(?:Accounts|Voice|Phones|All agents|Roles|Skills))/g) ?? []) wrong.push(`${file}: ${found}`);
  }
  expect(read, 'it reads the files').toBeGreaterThan(500);
  expect(wrong).toEqual([]); // since docs/adr/0064 each of them has a page of its own
});

// Whoever translates the page finds all of it in one folder, and nothing stays English in the middle of another language.
test('no text stands in a component: each is in src/words', async () => {
  const src = fileURLToPath(new URL('../src/', import.meta.url)), found: string[] = [];
  // Read by eye or by a screen reader. What nobody translates may stay: a key of the keyboard, an address or a name as an example.
  const SAYS = /^(label|title|placeholder|aria-label|alt|says|what|why|more|about|note|intro|none|yes)$/, SAME = /^(px|ms|Ctrl\+Shift\+[CV]|[\w.\-]+|\S*[/.…]\S*)$/;
  const files = readdirSync(src, { recursive: true, encoding: 'utf8' }).filter((f) => f.endsWith('.svelte') && f !== 'parts/Parts.svelte'); // the page of the parts is for who builds
  for (const f of files) {
    const text = readFileSync(src + f, 'utf8'), all = parse(text, { modern: true }) as any;
    const says = (n: any, words: string) => found.push(`${f}:${text.slice(0, n.start).split('\n').length} ${words.trim().slice(0, 60)}`);
    const go = (n: any, tag: string): void => {
      if (!n || typeof n !== 'object') return;
      if (Array.isArray(n)) return n.forEach((x) => go(x, tag));
      if (n.type === 'Text') { if (/[A-Za-z]{2}/.test(n.data) && !(tag === 'code' || tag === 'kbd') && !(/^\s*[a-z]*\s*$/.test(n.data) ? /^\s*(px|ms)\s*$/.test(n.data) : SAME.test(n.data.trim()) && /[/.+]/.test(n.data))) says(n, n.data); return; }
      if (n.type === 'Attribute') {
        for (const x of [n.value].flat()) if (x?.type === 'Text') { if (SAYS.test(n.name) && /[A-Za-z]{2}/.test(x.data) && !(n.name === 'placeholder' && SAME.test(x.data))) says(n, x.data); } else go(x, tag);
        return;
      }
      if (n.type === 'Literal' && typeof n.value === 'string' && /^[A-Z“][a-z]* [a-z“]/.test(n.value)) says(n, n.value);
      if (n.type === 'TemplateElement' && /[a-z]{2,} [a-z]{2,}/.test(n.value.raw) && !/[<:;()]|px/.test(n.value.raw) && n.value.raw !== ' at once') says(n, n.value.raw); // " at once" is part of an id
      for (const [k, v] of Object.entries(n)) if (!['start', 'end', 'loc', 'metadata', 'css'].includes(k)) go(v, ['RegularElement', 'Component'].includes(n.type) ? n.name : tag);
    };
    go(all.fragment.nodes, ''); go(all.instance?.content, ''); go(all.module?.content, '');
  }
  // What is no component and still says something. Those of the voice (voice.js, speech.js, ear/) come with the next change of the voice.
  const says = ['frame', 'lib'].flatMap((d) => readdirSync(src + d, { recursive: true, encoding: 'utf8' }).filter((f) => f.endsWith('.js')).map((f) => `${d}/${f}`)).filter((f) => !/^lib\/(voice\.js|speech\.js|ear\/)/.test(f));
  for (const f of says) readFileSync(src + f, 'utf8').replace(/\/\*[^]*?\*\//g, '').split('\n').forEach((line, i) => {
    for (const [, words] of line.replace(/(^|\s)\/\/ .*$/, '').matchAll(/['"`]([A-Z][a-z]+ [a-z“$][^'"`]*)['"`]/g)) if (!/new RangeError\($/.test(line.slice(0, line.indexOf(words) - 1))) found.push(`${f}:${i + 1} ${words.slice(0, 60)}`);
  });
  expect(says.length, 'it reads what is no component').toBeGreaterThan(40);
  // The pages for visitors are written for Astro.
  const pages = readdirSync(src, { recursive: true, encoding: 'utf8' }).filter((f) => f.endsWith('.astro') && !/^pages\/(app|parts)\.astro$/.test(f));
  for (const f of pages) {
    const { ast } = await parseAstro(readFileSync(src + f, 'utf8'), { position: true });
    const go = (n: any, inside: string): void => {
      const says = (words: string) => found.push(`${f}:${n.position?.start.line ?? '?'} ${words.trim().slice(0, 60)}`), code = inside === 'expression' || n.type === 'frontmatter';
      if (n.type === 'text' && !code && !/^(code|kbd|script|style)$/.test(inside) && /[A-Za-z]{2}/.test(n.value)) says(n.value);
      if (code && n.value) for (const [, words] of n.value.matchAll(/['"`]([A-Z“][a-z]* [a-z“][^'"`]*)['"`]/g)) says(words);
      for (const a of n.attributes ?? []) if (a.kind === 'quoted' && SAYS.test(a.name) && /[A-Za-z]{2}/.test(a.value)) says(a.value);
      for (const c of n.children ?? []) go(c, n.type === 'expression' ? 'expression' : n.name ?? '');
    };
    go(ast, '');
  }
  expect(pages.length, 'it reads the pages for visitors').toBeGreaterThan(6);
  expect(files.length, 'it reads the components').toBeGreaterThan(80);
  expect(found).toEqual([]);
});

test('what is only for who listens to the page is not the name of something to read', () => {
  const src = fileURLToPath(new URL('../src/', import.meta.url));
  const drawn = readdirSync(src, { recursive: true, encoding: 'utf8' }).filter((f) => f.endsWith('.svelte') && /\.heard\b/.test(readFileSync(src + f, 'utf8').split('<style')[1] ?? ''));
  expect(drawn, 'base.css makes .heard one pixel large').toEqual([]);
});

test('no view uses a name that the look does not have', () => {
  const src = fileURLToPath(new URL('../src/', import.meta.url));
  const files = readdirSync(src, { recursive: true, encoding: 'utf8' }).filter((f) => /\.(svelte|css|astro)$/.test(f)).map((f) => [f, readFileSync(src + f, 'utf8')]);
  expect(files.length, 'it reads the views').toBeGreaterThan(80);
  const known = new Set([theLook({ latin: 'a', more: 'b' }), ...files.map(([, text]) => text)].flatMap((text) => text.match(/--[\w-]+(?=[:=}'"])/g) ?? []));
  const unknown = files.flatMap(([f, text]) => [...new Set([...text.matchAll(/var\((--[\w-]+)/g)].map((m) => m[1]))].filter((name) => !known.has(name)).map((name) => `${f}: ${name}`));
  expect(unknown).toEqual([]);
});
