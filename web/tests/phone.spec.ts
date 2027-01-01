// The dashboard on a phone, in a real browser with the real program (program.ts): one pane at
// a time in full height, every agent one tap away, and the line one writes in stays in sight.
import { test, expect, type Locator, type Page } from '@playwright/test';
import { agenity, endAll, notBuilt, soon, types, type Agenity } from './program';
import { bar, show } from './page';

test.skip(notBuilt, 'the program is not built');
test.afterEach(endAll);
test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });

const at = (a: Agenity) => `http://localhost:${a.port}`;
const joins = async (a: Agenity, name: string) => {
  const r = await fetch(`${at(a)}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name, team: 'default', agent: 'sovereign-shell', cwd: a.work }) });
  expect(r.ok, await r.text()).toBe(true);
};
const tab = (page: Page, name: string) => page.getByTestId('phone-tabs').getByRole('tab', { name });
const box = async (l: Locator) => (await l.boundingBox())!;
async function opens(page: Page, a: Agenity) {
  await page.goto(at(a) + '/app/#agents');
  await expect(page.getByTestId('phone-tabs')).toBeVisible(soon);
}

test('a phone shows one agent at a time in full height, and all of them have a tab', async ({ page }) => {
  const a = await agenity('none');
  for (const name of ['ann', 'bob', 'cat', 'dan']) await joins(a, name);
  await opens(page, a);
  await expect(page.locator('.leaf')).toHaveCount(1);
  await expect(page.locator('.srow')).toHaveCount(5); // it opens on the list
  for (const name of ['mine', 'ann', 'bob', 'cat', 'dan']) {
    await tab(page, name).click();
    await expect(tab(page, name)).toHaveAttribute('aria-selected', 'true');
    await expect(page.locator('.leaf')).toHaveCount(1);
    await expect(page.locator('.leaf .agent-pill')).toContainText(name);
    await expect(page.locator('.xterm-rows')).toBeVisible(soon);
    expect((await box(page.locator('.term-pane'))).height).toBeGreaterThan(550);
  }
  await page.evaluate(() => localStorage.setItem('chepherd-token', 'x'));
  await tab(page, 'mine').click();
  await types(page, a, 'typed-on-a-phone');
  // Back in the list, a tap on a name goes to its terminal.
  await tab(page, 'Agents').click();
  await page.locator('.srow', { hasText: 'bob' }).click();
  await expect(page.locator('.leaf .agent-pill')).toContainText('bob');
});

test('a tap opens the menu of an agent, and what one taps is 40 px', async ({ page }) => {
  const a = await agenity('none');
  await joins(a, 'ann');
  await opens(page, a);
  const more = page.getByLabel('More for ann');
  await expect(more).toHaveCSS('opacity', '1');
  await more.click();
  for (const label of ['Restart', 'Stop', 'Agent settings', 'Team settings']) {
    await expect(page.getByRole('menuitem', { name: label })).toBeVisible();
  }
  const small = await page.locator('button:visible, select:visible, input:visible').evaluateAll((all) => all
    .map((e) => ({ of: e.getAttribute('aria-label') || e.textContent!.trim(), ...e.getBoundingClientRect().toJSON() }))
    .filter((b) => b.width < 40 || b.height < 40).map((b) => `${b.of} ${Math.round(b.width)}x${Math.round(b.height)}`));
  expect(small).toEqual([]);
  // The whole menu is on the screen.
  const menu = await box(page.getByRole('menu'));
  expect(menu.x).toBeGreaterThanOrEqual(0);
  expect(menu.x + menu.width).toBeLessThanOrEqual(390);
  expect(menu.y + menu.height).toBeLessThanOrEqual(844);
});

for (const tall of [844, 497]) test(`the keyboard of a phone does not hide the line one writes in, on a screen of ${tall}`, async ({ page }) => {
  await page.setViewportSize({ width: 390, height: tall });
  // A real keyboard makes only the visible part of the page smaller.
  await page.addInitScript((tall) => {
    const v = Object.assign(new EventTarget(), { height: tall, width: 390, offsetTop: 0, offsetLeft: 0, scale: 1 });
    Object.defineProperty(window, 'visualViewport', { value: v });
    Object.assign(window, { keyboard: (height: number) => { v.height = tall - height; v.dispatchEvent(new Event('resize')); } });
  }, tall);
  const takes = Math.round(tall * 0.42);
  const keyboard = (height: number) => page.evaluate((h) => (window as any).keyboard(h), height);
  const a = await agenity('none');
  await opens(page, a);
  await show(page, 'Team room');
  const write = page.getByTestId('transcript-compose'), send = page.getByTestId('transcript-send');
  await write.fill('written on a phone');
  await keyboard(takes);
  for (const l of [write, send]) await expect.poll(async () => { const b = await box(l); return b.y + b.height; }).toBeLessThanOrEqual(tall - takes);
  expect((await box(page.getByTestId('team-transcript'))).y, 'and nothing is pushed out at the top').toBeGreaterThanOrEqual(0);
  await send.click();
  await expect(page.getByTestId('transcript-row').filter({ hasText: 'written on a phone' })).toBeVisible();
  await keyboard(0);
  await expect.poll(async () => { const b = await box(send); return b.y + b.height; }).toBeGreaterThan(tall - 144);
  await expect(page.getByRole('button', { name: 'Team room. Choose somebody else' }), 'the head is back').toBeInViewport();
  // In a terminal what is left above the keyboard belongs to the agent.
  await show(page, 'Agents');
  await tab(page, 'mine').click();
  await page.locator('.xterm').click();
  await keyboard(takes);
  await expect(bar(page)).toBeHidden();
  await expect.poll(async () => (await box(page.locator('.term-pane'))).height).toBeGreaterThan(tall - takes - 80);
  await keyboard(0); // the cursor stays in the terminal
  await expect(bar(page)).toBeVisible();
});
