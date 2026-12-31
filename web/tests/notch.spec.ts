// A phone takes a part of its own screen: the notch at the top or at the side, and the line at the bottom. The page has the whole screen there (Look.astro), and
// nothing that one reads or taps lies under them (docs/adr/0034). The browser says how much that is, and here it says what an iPhone says.
import { expect, test, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { ticket } from './tickets';

let api: StandIn;
test.beforeEach(async ({ page }) => {
  api = await standIn();
  const at = { team: 'bakery', repo_url: 'https://github.com/example/bakery' };
  api.sessions = [agent('lead', { ...at, plan: { goal: 'A shop' } }), agent('builder', at)];
  api.board = { server: 'GitHub', cards: Array.from({ length: 30 }, (_, i) => ticket(i + 1, `Ticket ${i + 1} of the bakery`, ['wishes', 'ready', 'work', 'built', 'proven', 'parked'][i % 6])) };
  api.tells('lead', 'question', 'Which bank account gets the payments?', { why: 'The contract is yours.', choices: ['The old one', 'A new one'], at: new Date().toISOString() });
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
});
test.afterEach(() => api.close());

type Insets = { top: number; right: number; bottom: number; left: number };
const PHONES: [string, number, number, Insets][] = [['upright', 390, 844, { top: 59, right: 0, bottom: 34, left: 0 }], ['on its side', 844, 390, { top: 0, right: 59, bottom: 21, left: 59 }]];

async function takes(page: Page, insets: Insets) {
  const line = await page.context().newCDPSession(page);
  await line.send('Emulation.setSafeAreaInsetsOverride' as any, { insets });
}
/** What can be read or tapped and lies, where it is seen, under what the phone takes. */
const under = (page: Page, insets: Insets) => page.evaluate((k) => {
  const out: string[] = [], free = { left: k.left, top: k.top, right: innerWidth - k.right, bottom: innerHeight - k.bottom };
  const top = [...document.querySelectorAll('dialog[open]')].at(-1) ?? document.body; // what lies under a sheet cannot be used
  for (const e of top.querySelectorAll<HTMLElement>('*')) {
    const words = [...e.childNodes].filter((n) => n.nodeType === 3 && n.textContent!.trim());
    const boxes = e.matches('a, button, input, textarea, select, img') ? [e.getBoundingClientRect()] : [];
    for (const n of words) { const r = document.createRange(); r.selectNodeContents(n); boxes.push(...r.getClientRects()); }
    if (!boxes.length || getComputedStyle(e).visibility !== 'visible' || e.closest('.heard, [hidden], .skip')) continue;
    for (const b of boxes) {
      let left = Math.max(b.left, 0), high = Math.max(b.top, 0), right = Math.min(b.right, innerWidth), bottom = Math.min(b.bottom, innerHeight); // what is on the screen now
      for (let p: HTMLElement | null = e.parentElement; p && p !== document.documentElement; p = p.parentElement) {
        const c = getComputedStyle(p), r = p.getBoundingClientRect();
        if (c.overflowX !== 'visible' || c.overflowY !== 'visible' || c.clipPath !== 'none') { left = Math.max(left, r.left); right = Math.min(right, r.right); high = Math.max(high, r.top); bottom = Math.min(bottom, r.bottom); }
      }
      if (right - left < 2 || bottom - high < 2) continue; // it is not seen
      if (left < free.left - 1 || high < free.top - 1 || right > free.right + 1 || bottom > free.bottom + 1) out.push(`${e.tagName.toLowerCase()} "${(e.getAttribute('aria-label') ?? e.textContent!).trim().slice(0, 30)}" ${[left, high, right, bottom].map(Math.round)}`);
    }
  }
  return [...new Set(out)];
}, insets);

for (const [how, width, height, insets] of PHONES) test(`nothing lies under the notch or the line at the bottom, a phone ${how}`, async ({ page }, info) => {
  await page.setViewportSize({ width, height });
  await takes(page, insets);
  for (const at of ['#/', '#/board', '#/state', '#/talk', '#/team', '#/team/agents', '#/team/scheduled', '#/team/finished', '#/library', '#/more', '#/projects', '#/agent/builder', '#/new', '#/ticket/3']) {
    await page.goto(`${api.url}/app/?project=bakery${at}`);
    await expect(page.locator('#content')).toBeVisible();
    await page.waitForLoadState('networkidle');
    await page.waitForTimeout(350);
    expect(await page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--in-bottom').trim()), 'the browser says how much it is').toBe(`${insets.bottom}px`);
    expect(await under(page, insets), at).toEqual([]);
    await page.screenshot({ path: info.outputPath(`notch-${width}-${at.replace(/\W+/g, '-').replace(/^-|-$/g, '') || 'home'}.png`) });
  }
  // A menu, and what the page says for a moment.
  await page.goto(`${api.url}/app/?project=bakery#/team/agents`);
  await page.getByRole('button', { name: /^More for / }).first().click();
  await expect(page.getByRole('menu')).toBeVisible();
  await page.waitForTimeout(350);
  expect(await under(page, insets), 'a menu').toEqual([]);
});

test('who comes in and who only visits has the same', async ({ page }) => {
  for (const [how, width, height, insets] of PHONES) {
    await page.setViewportSize({ width, height });
    await takes(page, insets);
    for (const path of ['/index.html', '/docs/', '/vs/']) {
      await page.goto(api.url + path);
      await expect(page.locator('meta[name=viewport]')).toHaveAttribute('content', /viewport-fit=cover/);
      expect(await page.evaluate(() => scrollY), 'at the top').toBe(0);
      const sides = { ...insets, bottom: 0 }; // it is moved, and what one reads comes out from under the line
      expect(await under(page, sides), `${path}, ${how}`).toEqual([]);
      await page.evaluate(() => scrollTo({ top: 9e9, behavior: 'instant' }));
      expect(await under(page, { ...insets, top: 0 }), `the end of ${path}, ${how}`).toEqual([]);
    }
    await page.goto(`${api.url}/app/`);
    await page.evaluate(() => localStorage.removeItem('chepherd-token'));
  }
});
