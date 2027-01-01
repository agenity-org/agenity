// The whole way with the real program and a real sign-in service beside it, a process of its own (docs/adr/0084): the first person connects it, tries it and
// uses it; a second one comes in and gets the role of their group; the service removes them, and they are out.
import { execFileSync, spawn } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, test, type Browser, type Page } from '@playwright/test';
import { bar } from './page';
import { endAll, notBuilt, program, soon } from './program';

test.skip(notBuilt, 'the program is not built');
test.describe.configure({ timeout: 240_000 });

const ends: (() => unknown)[] = [];
let built: string;
test.beforeAll(() => {
  built = mkdtempSync(join(tmpdir(), 'agenity-sign-in-'));
  execFileSync('go', ['build', '-o', join(built, 'service'), './internal/auth/signintest/service'], { cwd: join(import.meta.dirname, '../..'), stdio: 'inherit' });
});
test.afterAll(() => rmSync(built, { recursive: true, force: true }));
test.afterEach(async () => { for (const end of ends.splice(0).reverse()) await end(); await endAll(); });

async function signInService() {
  const runs = spawn(join(built, 'service'), { stdio: ['pipe', 'pipe', 'inherit'] });
  ends.push(() => runs.kill());
  const at = await new Promise<string>((says) => runs.stdout.once('data', (line) => says(String(line).trim())));
  const set = async (method: string, path: string, body?: object) => { const r = await fetch(at + path, { method, body: body && JSON.stringify(body) }); expect(r.status, await r.text()).toBe(204); };
  return {
    at,
    has: (id: string, name: string, groups: string[] = [], more: object = {}) => set('PUT', '/set/users', { id, name, mail: `${id}@example.com`, groups, ...more }),
    loses: (id: string) => set('DELETE', `/set/users/${id}`),
    is: (what: object) => set('PUT', '/set', what),
  };
}
const signs = (page: Page) => page.getByTestId('signs-in');

test('a service is connected on the page, lets people in with the role of their group, and puts them out', async ({ page, context, browser }, info) => {
  const wrong: string[] = [], watches = (one: Page) => one.on('pageerror', (e) => wrong.push(e.message));
  watches(page);
  const there = await signInService();
  await there.has('ada', 'Ada Example', ['Office']);
  await there.has('ben', 'Ben Example', ['Bakers']);
  await there.has('cem', 'Cem Example');
  const a = await program('local'), at = `http://localhost:${a.port}`; // the address that Agenity knows for itself
  const ask = (path: string, init: RequestInit = {}, token = a.token) => fetch(`http://127.0.0.1:${a.port}/api/v1${path}`, { ...init, headers: { Authorization: `Bearer ${token}` } });
  const shot = (one: Page, name: string) => one.screenshot({ path: info.outputPath(`${name}.png`) });

  await test.step('the first person comes in with the token, as ever', async () => {
    await page.goto(`${at}/app/#/connectors/any-openid-connect`);
    await page.locator('.login textarea').fill(a.token);
    await page.getByRole('button', { name: 'Enter' }).click();
    await expect(bar(page)).toBeVisible(soon);
  });
  await test.step('they try it: a second tab, one sign-in, and what came stands in the first', async () => {
    await expect(signs(page).getByLabel('The service sends people back to', { exact: true })).toHaveValue(`${at}/api/v1/sign-in/callback`);
    await signs(page).getByLabel('What people read on the button').fill('Our company');
    await signs(page).getByLabel('Address of the service').fill(there.at);
    await signs(page).getByLabel('Client ID').fill('agenity');
    await signs(page).getByLabel('Client secret').fill('wrong');
    const tries = async (button: string) => {
      const [second] = await Promise.all([context.waitForEvent('page'), signs(page).getByRole('button', { name: button }).click()]);
      watches(second);
      await second.getByRole('link', { name: 'Ada Example' }).click();
      await expect(second.getByRole('heading', { name: 'Back from the sign-in service' })).toBeVisible(soon);
      // The tab may be gone before the click has come back, and that is what the button is for.
      await Promise.all([second.waitForEvent('close', soon), second.getByRole('button', { name: 'Close this tab' }).click().catch(() => {})]);
    };
    await tries('Try it');
    await expect(signs(page).getByRole('alert')).toContainText('It did not work', soon);
    await signs(page).getByLabel('Client secret').fill('not-a-secret-of-anybody');
    await tries('Try it again');
    await expect(signs(page).getByTestId('signs-in-came')).toContainText('ada@example.com', soon);
    await expect(signs(page).getByTestId('signs-in-came')).toContainText('Office');
    await shot(page, 'walk-1-came');
    expect((await (await ask('/sign-in')).json()).service, 'nothing counts yet').toBeFalsy();
  });
  await test.step('they use it', async () => {
    await signs(page).getByRole('radio', { name: 'Everybody there' }).check();
    await signs(page).getByRole('button', { name: 'Use it' }).click();
    await expect(signs(page)).toContainText('People sign in here with Our company.', soon);
    await expect(signs(page), 'what "Everybody there" means where agents run beside Agenity').toContainText('So whoever comes in begins and changes nothing here before somebody gives them a role.');
    await shot(page, 'walk-2-used');
  });

  const another = async (who: Browser, name: string) => {
    const one = await (await who.newContext()).newPage();
    ends.push(() => one.context().close());
    watches(one);
    await one.goto(`${at}/app/`);
    await one.getByRole('button', { name: 'Sign in with Our company' }).click(soon);
    await one.getByRole('link', { name }).click();
    return one;
  };
  const tokenOf = (one: Page) => one.evaluate(() => localStorage.getItem('chepherd-token') ?? '');
  const projects = async (token: string) => (await (await ask('/access', {}, token)).json()).projects?.map((p: any) => p.name);
  let ben: Page, cem: Page, benToken = '', cemToken = '';
  await test.step('a second person comes in with one press, and is nobody special', async () => {
    const began = await ask('/sessions', { method: 'POST', body: JSON.stringify({ name: 'mine', agent: 'sovereign-shell', team: 'shop', cwd: a.work }) });
    expect(began.status, await began.text()).toBe(201);
    await there.is({ lasts: 4 }); // so the service is asked again soon whether they are still there
    ben = await another(browser, 'Ben Example');
    await expect(bar(ben)).toBeVisible(soon);
    benToken = await tokenOf(ben);
    const { people } = await (await ask('/people')).json();
    expect(people.map((p: any) => p.name).sort()).toEqual(['Ada Example', 'Ben Example']);
    expect((await ask('/sign-in', { method: 'DELETE' }, benToken)).status).toBe(403);
    expect(await projects(benToken)).toEqual([]);
  });
  await test.step('their group gets a role, and with it they see what the group sees', async () => {
    const { groups } = await (await ask('/access')).json(), bakers = groups.find((g: any) => g.name === 'Bakers');
    expect(bakers).toMatchObject({ source: 'sign-in', count: 1 });
    const given = await ask('/access/grants', { method: 'POST', body: JSON.stringify({ kind: 'group', who: bakers.id, role: 'looks', scope: 'project', project: 'shop' }) });
    expect(given.ok, await given.text()).toBe(true);
    expect(await projects(benToken)).toEqual(['shop']);
    await page.goto(`${at}/app/#/users`);
    await expect(page.locator('#content')).toContainText('Ben Example', soon);
    await shot(page, 'walk-3-users');
  });
  await test.step('the service removes them, and they are out, with what stands open', async () => {
    await there.loses('ben');
    await expect.poll(async () => (await ask('/access', {}, benToken)).status, soon).toBe(401);
    await expect(ben.getByRole('button', { name: 'Sign in with Our company' }).or(ben.getByText('You have to sign in again'))).toBeVisible({ timeout: 60_000 });
    await shot(ben, 'walk-4-out');
    await there.is({ lasts: 300 });
  });
  await test.step('the service is away: who is in goes on, nobody new comes in, and the first person does with the token', async () => {
    cem = await another(browser, 'Cem Example');
    await expect(bar(cem)).toBeVisible(soon);
    cemToken = await tokenOf(cem);
    // Agents run beside Agenity here. So he begins nothing before somebody gives him a role, and reads that before he sets anything up.
    await expect(cem.getByRole('heading', { name: 'You cannot begin yet' })).toBeVisible(soon);
    await expect(cem.locator('#content')).toContainText('as soon as somebody here has given you a role. Ask the person whose Agenity this is.');
    await shot(cem, 'walk-7-not-yet');
    expect((await ask('/teams', { method: 'POST', body: JSON.stringify({ name: 'his' }) }, cemToken)).status).toBe(403);
    const { people } = await (await ask('/people')).json(), his = people.find((p: any) => p.name === 'Cem Example').id;
    const given = await ask('/access/grants', { method: 'POST', body: JSON.stringify({ kind: 'person', who: his, role: 'looks', scope: 'project', project: 'shop' }) });
    expect(given.ok, await given.text()).toBe(true);
    await cem.evaluate(() => window.dispatchEvent(new Event('focus')));
    await expect(cem.getByRole('heading', { name: 'You cannot begin yet' })).toHaveCount(0, soon);
    await there.is({ away: true });
    expect((await ask('/access', {}, cemToken)).status).toBe(200);
    const one = await (await browser.newContext()).newPage();
    ends.push(() => one.context().close());
    await one.goto(`${at}/app/`);
    await one.getByRole('button', { name: 'Sign in with Our company' }).click(soon);
    await one.waitForURL((url) => !url.href.startsWith(at), soon); // the service itself has no answer there
    await one.goto(`${at}/app/`);
    await one.getByRole('button', { name: 'With the token of this Agenity' }).click(soon);
    await one.locator('.login textarea').fill(a.token);
    await one.getByRole('button', { name: 'Enter' }).click();
    await expect(bar(one)).toBeVisible(soon);
    await there.is({ away: false });
  });
  await test.step('the service gets a key, and somebody whom it sends is here before they come', async () => {
    await page.goto(`${at}/app/#/connectors/any-openid-connect`);
    const row = signs(page).getByTestId('signs-in-sends');
    await row.getByRole('button', { name: 'Make the key' }).click(soon);
    const key = await row.getByLabel('Key to enter there', { exact: true }).inputValue(soon), to = await row.getByLabel('Address to enter there', { exact: true }).inputValue();
    expect(to).toBe(`${at}/scim/v2`);
    await shot(page, 'walk-5-key');
    const sends = (bearer: string) => fetch(`${to.replace('localhost', '127.0.0.1')}/Users`, {
      method: 'POST', headers: { Authorization: `Bearer ${bearer}`, 'content-type': 'application/scim+json' },
      body: JSON.stringify({ schemas: ['urn:ietf:params:scim:schemas:core:2.0:User'], userName: 'dan@example.com', externalId: 'dan', displayName: 'Dan Example', active: true, emails: [{ value: 'dan@example.com', primary: true }] }),
    });
    expect((await sends(key)).status).toBe(201);
    await page.evaluate(() => window.dispatchEvent(new Event('focus')));
    await expect(row).toContainText('only whom it sends comes in', soon);
    await row.getByRole('button', { name: 'End it' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'End it' }).click();
    await expect(row).toContainText('Not yet.', soon);
    await expect(signs(page).getByRole('radio', { name: 'Only whom I add' }), 'the end of the key opens the door to nobody').toBeChecked(soon);
    expect((await sends(key)).status).toBe(401);
    expect(a.said, 'the key is not in the log').not.toContain(key);
  });
  await test.step('taken away here, whoever came by it is out at once', async () => {
    await page.goto(`${at}/app/#/connectors/any-openid-connect`);
    await signs(page).getByRole('button', { name: 'Take it away' }).click(soon);
    const asks = page.getByRole('dialog', { name: 'Take Our company away?' });
    await expect(asks).toContainText('Cem Example');
    await shot(page, 'walk-6-away');
    await asks.getByRole('button', { name: 'Take it away' }).click();
    await expect(signs(page).getByRole('button', { name: 'Try it' })).toBeVisible(soon);
    expect((await ask('/access', {}, cemToken)).status).toBe(401);
    await expect(cem.locator('.login textarea').or(cem.getByText('You have to sign in again'))).toBeVisible({ timeout: 60_000 });
    await expect(bar(page), 'the first person goes on').toBeVisible();
  });
  expect(a.said, 'no secret in the log').not.toContain('not-a-secret-of-anybody');
  expect(wrong, 'errors on the page').toEqual([]);
});
