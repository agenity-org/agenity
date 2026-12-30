// Agents in containers of their own: the question for a sign-in in the cluster, who moves there, and
// what a person can say to it. At the width of a phone and of a screen.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { claudeCode, signInWindow, typesCode } from './claude';
import { paleTexts } from './contrast';
import { bar, openSettings } from './page';

let api: StandIn;
let pageErrors: string[];

test.beforeEach(async ({ page }) => {
  api = await standIn();
  await claudeCode(page, api);
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  api.claude = [{ id: 'work', label: 'ann@example.org' }, { id: 'spare', label: 'Spare' }];
  api.ownPlaces = [{ id: 'cluster', name: 'Our cluster', about: 'Each agent has a container of its own.', trust: 'own', ready: true, by_itself: 'New agents go there by themselves.' }];
  api.chosen.places = ['here', 'cluster'];
  api.sessions = [agent('boss', { role: 'orchestrator', claude_account: 'work' }), agent('ada', { claude_account: 'work' })];
  api.asksThere = [{ account: 'work', label: 'ann@example.org', place: 'cluster', agents: ['ada', 'boss'] }, { account: 'spare', label: 'Spare', place: 'cluster' }];
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

async function open(page: Page, theme: 'dark' | 'light') {
  await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(api.url + '/app/');
  await expect(bar(page)).toBeVisible();
}
const asks = (page: Page) => page.getByTestId('sign-in-there');
const WORK = 'Sign in once more for ann@example.org, then its agents get containers of their own.';
const SPARE = 'Sign in once more for Spare, then its agents get containers of their own.';
const wide = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

for (const [size, theme] of [[{ width: 1280, height: 800 }, 'dark'], [{ width: 390, height: 700 }, 'light']] as const) {
  test(`the page asks once for each account, and the answer is a sign-in in the cluster, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    await open(page, theme);
    // On the first page only for an account that agents work on.
    await expect(asks(page)).toHaveCount(1);
    await expect(asks(page)).toContainText(WORK);
    await expect(asks(page).getByRole('button')).toBeInViewport({ ratio: 1 });
    expect(await wide(page)).toBeLessThanOrEqual(0);
    expect(await paleTexts(page, '[data-testid="sign-in-there"]')).toEqual([]);
    await page.screenshot({ path: info.outputPath('first-page.png') });

    await openSettings(page, 'Accounts');
    const settings = page.getByRole('dialog', { name: 'Settings' });
    await expect(settings.getByTestId('sign-in-there')).toHaveText([new RegExp(WORK.replaceAll('.', '\\.')), new RegExp(SPARE.replaceAll('.', '\\.'))]);
    await settings.getByTestId('sign-in-there').first().scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath('settings.png') });

    // A wrong code changes nothing. The right one takes the question away, in both places.
    await settings.getByRole('button', { name: 'Sign in for ann@example.org' }).click();
    await expect(signInWindow(page)).toContainText('Sign in to Claude in your cluster');
    await expect(signInWindow(page)).toContainText('This window runs in a small container of your cluster');
    await page.screenshot({ path: info.outputPath('window.png') });
    await typesCode(page, 'bad');
    await expect(signInWindow(page).getByRole('alert')).toContainText('Nobody is signed in.');
    await signInWindow(page).getByRole('button', { name: 'Try again' }).click();
    await typesCode(page, 'good');
    await expect(signInWindow(page)).toHaveCount(0);
    expect(api.logins.map((l) => [l.account, l.there, l.signed_in])).toEqual([['work', true, false], ['work', true, true]]);
    await expect(settings.getByTestId('sign-in-there')).toHaveCount(1);
    await expect(settings.getByTestId('sign-in-there')).toContainText(SPARE);
    await page.getByRole('button', { name: /Close/ }).last().click();
    await expect(asks(page)).toHaveCount(0);
    expect(api.claude, 'the account here is as it was').toEqual([{ id: 'work', label: 'ann@example.org' }, { id: 'spare', label: 'Spare' }]);
  });
}
