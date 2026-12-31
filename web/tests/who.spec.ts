// Who is signed in, at the top of the settings, where a sign-in gate stands in front and Agenity itself asks nobody (web/src/lib/who.svelte.js).
import { test, expect, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { more, openSettings, settings } from './page';
import { agent, standIn, type StandIn } from './stand-in';

let api: StandIn, wrong: string[];
const mail = 'ada.lovelace@example.org', me = (page: Page) => page.getByTestId('me'), letters = (page: Page) => settings(page).locator('.me i');
const atTheGate = () => api.asked.filter((a) => a.startsWith('/oauth2/'));
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.auth = 'none';
  api.sessions = [agent('lead', { team: 'shop' })];
  api.gate = { user: '0b1f5c1e-9a55', email: mail, preferredUsername: mail };
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
  page.on('console', (m) => { if (m.type() === 'error') wrong.push(m.text()); });
});
test.afterEach(() => api.close());

test('the settings say whom the gate let in, and signing out ends the session of the gate', async ({ page, context }) => {
  await page.goto(api.url + '/app/');
  await openSettings(page);
  await expect(me(page)).toHaveText(`Signed in as ${mail}`);
  await expect(letters(page)).toHaveText('AL');
  await expect(settings(page).getByText(mail), 'the address stands there once').toHaveCount(1);
  expect(await settings(page).locator('nav > *').first().getAttribute('class')).toContain('me');
  expect(await paleTexts(page, '.settings')).toEqual([]);
  expect(atTheGate()).toEqual(['/oauth2/userinfo']);
  expect(JSON.stringify([api.sent, api.calls]), 'the daemon hears nothing of it').not.toContain(mail);
  expect(api.tokens).toEqual([]);

  await more(page, 'Sign out');
  const door = page.getByTestId('signed-out');
  await expect(door.getByRole('heading', { name: 'You are signed out' })).toBeVisible();
  await expect(door).toContainText('sign out there as well');
  expect(await paleTexts(page, '[data-testid="signed-out"]')).toEqual([]);
  expect((await context.cookies()).filter((c) => c.name === 'gate')).toEqual([]);
  await page.waitForTimeout(1000); // what was under way hears a 401
  const asked = api.asked.length;
  await page.waitForTimeout(3500);
  expect(api.asked.slice(asked), 'nothing asks on, which would sign in again').toEqual([]);
  expect(wrong.filter((w) => !w.includes('401'))).toEqual([]);

  await door.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.locator('[data-place="home"]')).toBeVisible();
  await openSettings(page);
  await expect(me(page)).toHaveText(`Signed in as ${mail}`);
});

test('a name stands before the address, and one or two letters for it', async ({ page }) => {
  await page.goto(api.url + '/app/');
  await openSettings(page);
  for (const [preferredUsername, email, name, has] of [
    ['Grace Brewster Hopper', 'grace@example.org', 'Grace Brewster Hopper', 'GH'], ['ada', 'a@example.org', 'ada', 'A'], ['', 'ada+try@example.org', 'ada+try@example.org', 'A'],
    ["Mary O'Neill", 'm@example.org', "Mary O'Neill", 'MN'], ['김철수', 'k@example.org', '김철수', '김'], ['Émile Zola', '', 'Émile Zola', 'ÉZ'],
  ]) {
    api.gate = { user: '0b1f', email, preferredUsername };
    await expect(me(page), 'the page sees by itself that it is somebody else').toHaveText(`Signed in as ${name}`, { timeout: 8000 });
    await expect(letters(page)).toHaveText(has);
    await expect(settings(page).locator('.me small')).toHaveText(email && email !== name ? [email] : []);
  }
  expect(wrong).toEqual([]);
});

test('who could not sign out reads that, and the page goes on', async ({ page }) => {
  await page.goto(api.url + '/app/');
  api.gateNo = true;
  await more(page, 'Sign out');
  await expect(page.getByText('You are still signed in')).toBeVisible();
  const asked = api.calls.length;
  await expect.poll(() => api.calls.length, { timeout: 8000 }).toBeGreaterThan(asked + 3);
  api.gateNo = false;
  await more(page, 'Sign out');
  await expect(page.getByTestId('signed-out')).toBeVisible();
});

test('without a gate nothing of it is there, and nobody asks for it', async ({ page }) => {
  api.gate = null;
  await page.goto(api.url + '/app/');
  await openSettings(page);
  await page.waitForTimeout(3000);
  await expect(me(page)).toHaveCount(0);
  await expect(settings(page).getByRole('button', { name: 'Sign out' })).toHaveCount(0);
  expect(atTheGate()).toEqual([]);
  expect(wrong).toEqual([]);
});

test('where Agenity tells people apart it says itself who it is, and the gate signs out', async ({ page }) => {
  api.auth = 'oidc';
  const grace = { id: 'p-2', name: 'Grace', shown: 'Grace (grace@example.org)', mail: 'grace@example.org', first: true, me: true, out: false, seen: new Date().toISOString() };
  api.people = { how: 'company', me: grace, people: [grace], links: [], address: '', found: false, token: false };
  await page.goto(api.url + '/app/');
  await openSettings(page);
  await expect(me(page)).toHaveText('Signed in as Grace (grace@example.org)');
  await expect(letters(page)).toHaveText('G');
  expect(wrong).toEqual([]);
  await more(page, 'Sign out');
  await expect(page.getByTestId('signed-out')).toBeVisible();
  expect(atTheGate().filter((a) => a !== '/oauth2/userinfo')).toEqual(['/oauth2/sign_out']);
});

test.describe('on a phone', () => {
  test.use({ viewport: { width: 360, height: 780 }, hasTouch: true, isMobile: true });
  test('a long address fits, and so does the door', async ({ page }, info) => {
    const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
    api.gate = { user: '0b1f', email: 'augusta.ada.king.countess.of.lovelace@analytical-engines.example.org' };
    await page.goto(api.url + '/app/');
    await openSettings(page);
    await expect(me(page)).toContainText('augusta.ada');
    expect(await fits()).toBe(true);
    const out = settings(page).getByRole('button', { name: 'Sign out' });
    expect((await out.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await page.screenshot({ path: info.outputPath('settings.png') });
    await out.click();
    await expect(page.getByTestId('signed-out')).toBeVisible();
    expect(await fits()).toBe(true);
    await page.screenshot({ path: info.outputPath('door.png') });
  });
});
