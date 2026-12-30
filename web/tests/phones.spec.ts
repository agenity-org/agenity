// The phones that may talk to this Agenity: a code for a new one, the list, and away with one.
import { expect, test } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { openSettings } from './page';

let api: StandIn;
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('lead', { role: 'orchestrator' })];
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.goto(api.url + '/app/');
});
test.afterEach(() => api.close());

test('a phone comes in with the code, and the page says so by itself', async ({ page }) => {
  await openSettings(page, 'Phones');
  await page.getByRole('button', { name: 'Connect a phone' }).click();
  const code = page.getByTestId('phone-code');
  await expect(code.getByRole('img', { name: 'The code for the phone' })).toBeVisible();
  await expect(code).toContainText('for 10 more minutes');
  await expect(code.getByRole('link', { name: 'Get the app' })).toHaveAttribute('href', /releases/);
  api.phoneComes('Kitchen phone');
  await expect(page.getByRole('status').filter({ hasText: 'is connected' })).toContainText('Kitchen phone');
  await expect(code).toHaveCount(0); // it works once, so it goes
  await expect(page.getByRole('listitem').filter({ hasText: 'Kitchen phone' })).toContainText('Connected now');
});

test('a phone goes only after a second question', async ({ page }) => {
  api.phones = [{ id: 'a', name: 'Old phone', added: '2026-01-01T00:00:00Z', seen: '2026-01-02T00:00:00Z', here: false }];
  await openSettings(page, 'Phones');
  const row = page.getByRole('listitem').filter({ hasText: 'Old phone' });
  await expect(row).toContainText('days ago');
  await row.getByRole('button', { name: 'Remove Old phone' }).click();
  await row.getByRole('button', { name: 'Keep' }).click();
  expect(api.calls).not.toContain('DELETE /api/v1/phones/a');
  await row.getByRole('button', { name: 'Remove Old phone' }).click();
  await row.getByRole('button', { name: 'Remove', exact: true }).click();
  await expect(row).toHaveCount(0);
  expect(api.calls).toContain('DELETE /api/v1/phones/a');
});

test('without a hub the page says what is missing', async ({ page }) => {
  api.hub = '';
  await openSettings(page, 'Phones');
  await expect(page.getByText('--hub-url')).toBeVisible();
  await expect(page.getByText('--phones-address')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Connect a phone' })).toHaveCount(0);
});

test.describe('the page is open on the phone itself', () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  test('a button opens the app, because a phone cannot see its own screen', async ({ page }) => {
    await openSettings(page, 'Phones');
    await page.getByRole('button', { name: 'Connect a phone' }).click();
    await expect(page.getByRole('link', { name: 'Open in the app' })).toHaveAttribute('href', /^agenity:\/\/phone#[\w-]+$/);
  });
});
