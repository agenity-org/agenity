// More (docs/adr/0089, 7 and 8): the person's own things in the app, and the places of the organization in the browser of the phone.
import type { Page } from '@playwright/test';
import { expect, test } from './agenity';

const PAGE = 'https://agenity.example';
/** What the app has given to the browser of the phone. */
async function opens(page: Page) {
  await page.addInitScript(() => { const went: string[] = []; Object.assign(globalThis, { went }); globalThis.open = ((url: string) => { went.push(url); return null; }) as typeof globalThis.open; });
  return () => page.evaluate(() => (globalThis as any).went as string[]);
}

test('More lies behind the picture, and the places of the organization open in the browser', async ({ app, agenity, page }) => {
  agenity.state.address = PAGE;
  const went = await opens(page);
  await app('/inbox');
  await page.getByTestId('me').click();
  const places = page.getByRole('list', { name: 'Your organization' }).getByRole('link');
  await expect(places).toHaveText(['Users', 'Connectors', 'Places', 'Rules', 'Records']);
  await expect(page.getByText('They open in the browser of this phone.')).toBeVisible();
  for (let i = 0; i < 5; i++) await places.nth(i).click();
  await page.getByRole('link', { name: /^Profile/ }).click();
  await page.getByRole('link', { name: 'Who waits for whom' }).click();
  await expect.poll(went).toEqual(['users', 'connectors', 'places', 'rules', 'records', 'me', 'waits'].map((place) => `${PAGE}/app/#/${place}`));
  await page.getByRole('button', { name: 'Back' }).click();
  await expect(page).toHaveURL(/\/inbox$/);
});

test('without an address one sentence says where the places are, and nothing looks as if it opened', async ({ app, page }) => {
  await app('/more');
  await expect(page.getByText('You find these in Agenity on your computer')).toBeVisible();
  await expect(page.getByRole('list', { name: 'Your organization' }).getByRole('listitem')).toHaveCount(5);
  await expect(page.getByRole('link')).toHaveCount(0);
  await expect(page.getByText('Profile', { exact: true })).toHaveCount(0);
});

test('an address that is none opens nothing', async ({ app, agenity, page }) => {
  agenity.state.address = 'javascript:alert(1)//';
  await app('/more');
  await expect(page.getByRole('list', { name: 'Your organization' }).getByRole('listitem')).toHaveCount(5);
  await expect(page.getByRole('link')).toHaveCount(0);
});

test('light or dark holds at once, in every place and after a start', async ({ app, page }) => {
  const ground = () => page.evaluate(() => { const of = [...document.querySelectorAll('div')].map((e) => getComputedStyle(e).backgroundColor).find((c) => c !== 'rgba(0, 0, 0, 0)'); return !of ? NaN : of.match(/\d+/g)!.slice(0, 3).reduce((sum, n) => sum + +n, 0) / 3; });
  await page.emulateMedia({ colorScheme: 'light' });
  await app('/more');
  await page.getByRole('button', { name: 'Appearance' }).click();
  await expect(page.getByRole('radio', { name: 'As this phone' })).toBeChecked();
  await expect.poll(ground).toBeGreaterThan(200);
  await page.getByRole('radio', { name: 'Dark' }).click();
  await expect.poll(ground).toBeLessThan(60);
  await app('/board');
  await expect.poll(ground, 'it stays').toBeLessThan(60);
  await app('/settings/look');
  await page.getByRole('radio', { name: 'As this phone' }).click();
  await expect.poll(ground).toBeGreaterThan(200);
  await page.emulateMedia({ colorScheme: 'dark' });
  await expect.poll(ground, 'it follows the phone again').toBeLessThan(60);
});

test('one says for which kinds the phone rings, and it turns back when Agenity does not take it', async ({ app, agenity, page }) => {
  await app('/more');
  await page.getByRole('button', { name: 'When to tell me' }).click();
  const news = page.getByRole('switch', { name: 'News: Phone rings' });
  await expect(news).not.toBeChecked();
  await expect(page.getByRole('switch', { name: 'A question: Phone rings' })).toBeChecked();
  await expect(page.getByText('It is on Home, Board and Team, and is never sent to you.')).toBeVisible();
  await news.click();
  await expect(news).toBeChecked();
  await expect.poll(() => agenity.state.tells.news).toEqual({ home: false, bell: true, phone: true });
  await page.route('**/api/v1/inbox/tells', (route) => (route.request().method() === 'PUT' ? route.fulfill({ status: 500, json: { error: 'The disk of Agenity is full.' } }) : route.continue()));
  await news.click();
  await expect(page.getByText('The disk of Agenity is full.')).toBeVisible();
  await expect(news).toBeChecked();
});

test('an older Agenity has no kinds, and the switch of the phone stays', async ({ app, page }) => {
  await page.route('**/api/v1/inbox/tells', (route) => route.fulfill({ status: 404, json: { error: 'A phone cannot ask for this.' } }));
  await app('/settings/tell');
  await expect(page.getByRole('switch', { name: 'Tell me while the app is closed' })).toBeVisible();
  await expect(page.getByText('What this phone tells you')).toHaveCount(0);
  await expect(page.getByRole('alert')).toHaveCount(0);
});
