// The projects on which several people work, each with an Agenity: two pages at once with two
// real programs and a real hub, and what the page makes of everything that it can be told.
import { spawn } from 'node:child_process';
import { existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { test, expect, type Browser, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { agenity, endAll, listening, notBuilt, soon, type Agenity } from './program';
import { agent, standIn, type StandIn } from './stand-in';
import { bar, withOthers } from './page';

const HUB = fileURLToPath(new URL('../../chepherd-hub', import.meta.url));

let pageErrors: string[];
test.beforeEach(() => { pageErrors = []; });
test.afterEach(async () => { await endAll(); expect(pageErrors, 'errors on the page').toEqual([]); });

const projects = async (page: Page) => {
  await withOthers(page);
  return page.getByRole('dialog');
};

test.describe('two people with two Agenities', () => {
  test.skip(notBuilt || (!process.env.CI && !existsSync(HUB)), 'the programs are not built');
  test.describe.configure({ timeout: 180_000 });

  /** The page of somebody, in a browser of their own. */
  async function pageOf(browser: Browser, a: Agenity) {
    const page = await (await browser.newContext()).newPage();
    page.on('pageerror', (e) => pageErrors.push(e.message));
    await page.addInitScript((t) => localStorage.setItem('chepherd-token', t), a.token);
    await page.goto(`http://127.0.0.1:${a.port}/app/#agents`);
    await expect(bar(page)).toBeVisible(soon);
    return page;
  }

  test('one starts a project and invites, the other joins, they write, and one is taken out', async ({ browser }) => {
    const { createServer } = await import('node:http');
    const free = await listening(createServer()); // a port that nobody has a moment later
    await endAll();
    const hub = spawn(HUB, ['--listen', `127.0.0.1:${free}`, '--stun-listen', '', '--turn-listen', ''], { stdio: 'ignore' });
    try {
      const address = `http://127.0.0.1:${free}`;
      await expect.poll(() => fetch(address + '/healthz').then((r) => r.status, () => 0), soon).toBe(200);
      const [a, b] = [await agenity('local', { AGENITY_HUB_URL: address }), await agenity('local')];
      const [ada, ben] = [await pageOf(browser, a), await pageOf(browser, b)];

      const his = await projects(ben), hers = await projects(ada);
      await expect(hers).toContainText('Start one and invite others');
      await hers.getByRole('button', { name: 'Start a project' }).click();
      await hers.getByLabel('Name of the project').fill('The Shop');
      await hers.getByLabel('Address of its repository').fill('https://git.example.org/ada/app.git');
      await hers.getByLabel('Your team that leads it').selectOption('default');
      await hers.getByLabel('Your name in the project').fill('ada');
      await hers.getByRole('button', { name: 'Start', exact: true }).click();
      await expect(hers.getByRole('alert')).toContainText('small letters');
      await hers.getByLabel('Name of the project').fill('shop');
      await hers.getByRole('button', { name: 'Start', exact: true }).click();
      const shop = hers.getByRole('region', { name: 'Project shop' });
      await expect(shop).toContainText('You lead it, and your name in it is ada');
      await expect(shop).toContainText('No lead runs in your team default');
      await shop.getByRole('button', { name: 'Invite somebody' }).click();
      const invitation = await shop.getByTestId('invitation').inputValue();
      expect(invitation).toContain(address + '/join#');
      await expect(shop.getByTestId('what')).toContainText('nothing else of yours');
      await expect(shop).toContainText('An open invitation');

      // The address opens a page of the hub that says what to do with it.
      const outside = await (await browser.newContext()).newPage();
      await outside.goto(invitation);
      await expect(outside.getByRole('heading')).toContainText('You are invited');
      await outside.close();

      await his.getByRole('button', { name: 'Join a project' }).click();
      await his.getByLabel('The invitation that you got').fill('https://example.org/');
      await his.getByRole('button', { name: 'Look at it' }).click();
      await expect(his.getByRole('alert')).toContainText('This is not an invitation');
      await his.getByLabel('The invitation that you got').fill(invitation);
      await his.getByRole('button', { name: 'Look at it' }).click();
      await expect(his.getByTestId('invited')).toContainText('ada invites you to the project shop. Its repository is https://git.example.org/ada/app.', soon);
      await expect(shop, 'nobody else can use it now').toContainText('Somebody has opened an invitation', soon);
      await expect(shop.getByTestId('invitation')).toHaveCount(0);
      await his.getByLabel('Your name in the project').fill('ada');
      await his.getByLabel('Your team that works on it').selectOption('default');
      await his.getByRole('button', { name: 'Join', exact: true }).click();
      await expect(his.getByRole('alert')).toContainText('The Agenity of the lead says', soon);
      await his.getByLabel('Your name in the project').fill('ben');
      await his.getByRole('button', { name: 'Join', exact: true }).click();
      const same = his.getByRole('region', { name: 'Project shop' });
      await expect(same).toContainText('ada leads it, and your name in it is ben', soon);
      await same.getByText('Settings', { exact: true }).click();
      await expect(same).toContainText('Your agents ask you before they take a ticket');
      await expect(same.locator('li', { hasText: 'ada' }).first()).toContainText('there now', soon);
      await expect(shop.locator('li', { hasText: 'ben' }).first()).toContainText('there now', soon);

      // Each sees at once what the other one writes, as text and nothing more.
      await same.getByLabel('Write to ada').fill('Hello <b>Ada</b>');
      await same.getByRole('button', { name: 'Send' }).click();
      await expect(shop.getByTestId('messages')).toContainText('Hello <b>Ada</b>', soon);
      await expect(shop.getByTestId('messages').locator('li', { hasText: 'Hello' })).toContainText('ben');
      await shop.getByLabel('Write to ben').fill('Hello Ben');
      await shop.getByRole('button', { name: 'Send' }).click();
      await expect(same.getByTestId('messages')).toContainText('Hello Ben', soon);
      await expect(shop.getByLabel('Write to ben')).toHaveValue('');

      // What one is writing stays while the list is read again.
      await same.getByLabel('Write to ada').fill('half a sent');
      await shop.getByRole('button', { name: 'Take ben out' }).click();
      await expect(shop).toContainText('Take ben out? Their tickets are free again.');
      await expect(same.getByLabel('Write to ada')).toHaveValue('half a sent');
      await shop.getByRole('button', { name: 'Take out', exact: true }).click();
      await expect(shop.locator('ul').first()).not.toContainText('ben');
      await expect(same).toContainText('ended the project, or taken', soon);
      await expect(same.getByLabel('Write to ada')).toHaveCount(0);
      await same.getByRole('button', { name: 'Take it off the list' }).click();
      await expect(same).toHaveCount(0);

      // Somebody starts their first Agenity with an invitation. Nobody hears of it before their setup is done.
      await shop.getByRole('button', { name: 'Invite somebody' }).click();
      const second = await shop.getByTestId('invitation').inputValue();
      const cem = await pageOf(browser, await agenity('local', { AGENITY_INVITATION: second }));
      await expect(cem.getByTestId('invitation-line')).toContainText('You are invited to a project. After these steps you see whose it is', soon);
      await expect(cem.getByRole('dialog')).toHaveCount(0);
      await expect(shop.getByTestId('invitation')).toHaveValue(second);
      await shop.getByRole('button', { name: 'Take back' }).click();
      await expect(shop.getByTestId('invitation')).toHaveCount(0);

      await shop.getByText('Settings', { exact: true }).click();
      await shop.getByRole('button', { name: 'Do not let them see it' }).click();
      await expect(shop).toContainText('so nobody else can join', soon);
      await expect(shop.getByRole('button', { name: 'Invite somebody' })).toHaveCount(0);
    } finally {
      hub.kill();
    }
  });

  test('the one who invites has an address: the other comes straight there, and nobody has a hub', async ({ browser }) => {
    const { createServer } = await import('node:http');
    const free = await listening(createServer());
    await endAll();
    const address = `http://127.0.0.1:${free}`;
    const a = await agenity('local', { CHEPHERD_HUB_URL: '', AGENITY_DIRECT_LISTEN: `127.0.0.1:${free}`, AGENITY_DIRECT_ADDRESS: address });
    const b = await agenity('local', { CHEPHERD_HUB_URL: '' });
    const [ada, ben] = [await pageOf(browser, a), await pageOf(browser, b)];
    const start = async (dialog: ReturnType<Page['getByRole']>, name: string, you: string) => {
      await dialog.getByRole('button', { name: 'Start a project' }).click();
      await dialog.getByLabel('Name of the project').fill(name);
      await dialog.getByLabel('Address of its repository').fill(`https://git.example.org/${you}/app.git`);
      await dialog.getByLabel('Your team that leads it').selectOption('default');
      await dialog.getByLabel('Your name in the project').fill(you);
      await dialog.getByRole('button', { name: 'Start', exact: true }).click();
      return dialog.getByRole('region', { name: 'Project ' + name });
    };
    const shop = await start(await projects(ada), 'shop', 'ada');
    await shop.getByRole('button', { name: 'Invite somebody' }).click();
    const invitation = await shop.getByTestId('invitation').inputValue();
    expect(invitation).toContain(address + '/join#');

    // The link in a browser says what to do. The rest of this Agenity is not at its address.
    const outside = await (await browser.newContext()).newPage();
    await outside.goto(invitation);
    await expect(outside.getByRole('heading')).toContainText('You are invited');
    for (const path of ['/app/', '/api/v1/projects', '/api/v1/sessions']) expect((await outside.request.get(address + path)).status(), path).toBe(404);
    await outside.close();

    const his = await projects(ben);
    const own = await start(his, 'mine', 'ben');
    await expect(own, 'nobody can reach the Agenity of Ben').toContainText('Others cannot reach this Agenity yet', soon);
    await his.getByRole('button', { name: 'Join a project' }).click();
    await his.getByLabel('The invitation that you got').fill(invitation);
    await his.getByRole('button', { name: 'Look at it' }).click();
    await expect(his.getByTestId('invited')).toContainText('ada invites you to the project shop', soon);
    await his.getByLabel('Your name in the project').fill('ben');
    await his.getByLabel('Your team that works on it').selectOption('default');
    await his.getByRole('button', { name: 'Join', exact: true }).click();
    const same = his.getByRole('region', { name: 'Project shop' });
    await expect(shop.locator('li', { hasText: 'ben' }).first()).toContainText('there now', soon);
    await same.getByLabel('Write to ada').fill('Hello Ada');
    await same.getByRole('button', { name: 'Send' }).click();
    await expect(shop.getByTestId('messages')).toContainText('Hello Ada', soon);
    await shop.getByRole('button', { name: 'Take ben out' }).click();
    await shop.getByRole('button', { name: 'Take out', exact: true }).click();
    await expect(same).toContainText('ended the project, or taken', soon);
  });
});

test.describe('what the page shows', () => {
  let api: StandIn;
  test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
  test.beforeEach(async ({ page }) => { api = await standIn(); page.on('pageerror', (e) => pageErrors.push(e.message)); });
  test.afterEach(async () => { await api.close(); });

  const shop = (extra: object = {}) => ({
    id: 'p1', state: 'in', local: 'shop', team: 'default', agent: 'boss', name: 'shop', repo: 'https://git.example.org/ada/app', lead: 'ada', you: 'ben', code: true, self: false, waiting: 0,
    people: [{ name: 'ada', lead: true, here: true }, { name: 'ben', here: true, you: true }, { name: 'cem', here: false }], work: [], messages: [], ...extra,
  });
  async function open(page: Page) {
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.goto(api.url + '/app/#agents');
    await expect(bar(page)).toBeVisible();
  }

  test('started with an invitation: first the setup, then whose project it is, then a lead that works for it', async ({ page }) => {
    Object.assign(api, { isNew: true, invitation: 'https://hub.example.org/join#abc', projectSays: { id: 'p1', name: 'shop', lead: 'ada', repo: 'https://git.example.org/ada/app', hub: '' } });
    await open(page);
    await expect(page.getByTestId('setup')).toBeVisible();
    await expect(page.getByTestId('invitation-line')).toContainText('After these steps you see whose it is');
    await expect(page.getByTestId('invitation-line').getByRole('button')).toHaveCount(0);
    expect(api.projectCalls).toEqual([]);

    api.claude.push({ id: 'c1', label: 'Mine' });
    api.providers.push({ id: 'gitea-1', kind: 'gitea', repo_url: 'https://git.elsewhere.org', login: 'ben', display_name: 'ben at git.elsewhere.org' });
    api.chosen.finished = true;
    await page.reload();
    const dialog = page.getByRole('dialog', { name: 'Join a project' });
    await expect(dialog.getByTestId('invited')).toContainText('ada invites you to the project shop. Its repository is https://git.example.org/ada/app.');
    expect(await paleTexts(page, 'dialog')).toEqual([]);
    await expect(dialog.getByLabel('Your team that works on it')).toHaveValue(' new');
    await dialog.getByLabel('Your name in the project').fill('ben');
    await dialog.getByLabel('Yes. That uses your subscriptions.').check();
    await dialog.getByRole('button', { name: 'Join', exact: true }).click();
    await expect(dialog.getByRole('alert')).toContainText('The repository of this project is at git.example.org. Connect your account there first');
    expect(api.projectCalls.map((c) => c.path), 'nobody joins without an agent that can work').toEqual(['/look']);

    api.providers.push({ id: 'gitea-2', kind: 'gitea', repo_url: 'https://git.example.org', login: 'ben', display_name: 'ben at git.example.org' });
    Object.assign(api, { untrusted: '/home/chepherd/repos/ada/app', launchError: 'This repository brings settings for the programs of your agents.' });
    await dialog.getByRole('button', { name: 'Join', exact: true }).click();
    await expect(dialog.getByRole('alert')).toContainText('brings settings for the programs');
    await expect(dialog).toContainText('You are in the project, and your lead has not started.');
    api.invitation = '';
    await dialog.getByRole('button', { name: 'Trust this folder and start' }).click();
    await expect(dialog).toHaveCount(0);
    expect(api.projectCalls.at(-1)).toMatchObject({ method: 'POST', path: '/join', id: 'p1', you: 'ben', team: 'shop', self: true });
    expect(api.projectCalls.filter((c) => c.path === '/join').length).toBe(1);
    expect(api.launched.at(-1)).toMatchObject({ name: 'lead', team: 'shop', agent: 'claude-code', provider_id: 'gitea-2', account_id: 'c1', clone_url: 'https://git.example.org/ada/app', cwd: '/home/chepherd/repos/ada/app' });
    expect(api.launched.at(-1).goal).toContain('Work for the project “shop”, which ada leads');
    await expect(page.getByTestId('invitation-line')).toHaveCount(0);
  });

  test('an invitation at the start can wait, and be turned down', async ({ page }) => {
    api.sessions = [agent('boss')];
    Object.assign(api, { invitation: 'https://hub.example.org/join#abc', projectSays: { id: 'p1', name: 'shop', lead: 'ada', repo: 'https://git.example.org/ada/app', hub: '' } });
    await open(page);
    const dialog = page.getByRole('dialog', { name: 'Join a project' });
    await expect(dialog.getByTestId('invited')).toContainText('ada invites you');
    await expect(dialog.getByLabel('Your team that works on it'), 'the team that is there').toHaveValue('default');
    await dialog.getByRole('button', { name: 'Back' }).click();
    await page.getByRole('dialog', { name: 'Projects' }).getByRole('button', { name: 'Close' }).click();
    await page.waitForTimeout(500);
    await expect(page.getByRole('dialog'), 'it does not open by itself again').toHaveCount(0);
    await page.getByTestId('invitation-line').getByRole('button', { name: 'Look at it' }).click();
    await dialog.getByRole('button', { name: 'No, thank you' }).click();
    await expect(page.getByRole('dialog', { name: 'Projects' })).toBeVisible();
    expect(api.projectCalls.at(-1)).toEqual({ method: 'DELETE', path: '/p1', link: 'https://hub.example.org/join#abc' });
  });

  test('an agent wants a ticket, and the person decides on the line', async ({ page }) => {
    api.sessions = [agent('boss')];
    api.projects = [shop({ wishes: [{ number: 3, agent: 'boss', at: '2026-06-01T07:30:00Z' }] })];
    await open(page);
    const line = page.getByTestId('wish-line');
    await expect(line).toContainText('boss wants to take ticket #3 of the project shop.');
    api.projectNo = 'The lead says: it is taken.';
    await line.getByRole('button', { name: 'Yes' }).click();
    await expect(line.getByRole('alert')).toContainText('it is taken');
    api.projectNo = '';
    api.projects = [shop()];
    await line.getByRole('button', { name: 'No' }).click();
    await expect(line).toHaveCount(0);
    expect(api.projectCalls).toEqual([
      { method: 'POST', path: '/p1/wishes/3', yes: true }, { method: 'POST', path: '/p1/wishes/3', yes: false }]);
  });

  test('who works on what, and no address that others write runs anything', async ({ page }) => {
    api.sessions = [agent('boss')];
    api.projects = [shop({
      state: 'led', you: 'ada', trouble: 'The hub does not answer.', repo: 'javascript:alert(1)',
      people: [{ name: 'ada', lead: true, here: true, you: true }, { id: 'm1', name: 'ben', here: true }],
      work: [{ number: 1, title: '<img src=x onerror=alert(1)>', who: 'ben', until: '2026-06-02T07:30:00Z' },
        { number: 2, title: 'Paint it', who: 'ben', until: '2026-06-02T07:30:00Z', handed: true, pull: 9, url: 'https://git.example.org/ada/app/pull/9' },
        { number: 4, title: 'Nail it', who: 'ben', until: '2026-06-02T07:30:00Z', handed: true, pull: 10, url: 'javascript:alert(2)' }],
      messages: [{ seq: 1, news: true, text: '“ben” has joined.', at: '2026-06-01T07:30:00Z' }, { seq: 2, from: 'ben', by: 'boss', text: 'one\ntwo', at: '2026-06-01T07:31:00Z' }, { seq: 3, mine: true, from: 'ada', to: 'ben', text: 'three', at: '2026-06-01T07:32:00Z' }],
    })];
    await open(page);
    const dialog = await projects(page);
    await expect(dialog).toContainText('The hub does not answer.');
    await expect(dialog).not.toContainText('No lead runs');
    const work = dialog.getByTestId('work').locator('li');
    await expect(work.nth(0)).toContainText('<img src=x onerror=alert(1)>');
    await expect(work.nth(0)).toContainText('ben, free again on 2 Jun, 11:30 if nothing is heard');
    await expect(work.nth(1).getByRole('link')).toHaveAttribute('href', 'https://git.example.org/ada/app/pull/9');
    await expect(work.nth(2)).toContainText('handed in');
    await expect(dialog.locator('a[href^="javascript"], img')).toHaveCount(0);
    await expect(dialog.getByTestId('messages').locator('li')).toContainText([/^Agenity, 1 Jun, 11:30/, /^ben \(boss\), 1 Jun, 11:31/, /^You to ben/]);
    await expect(dialog, 'nobody can reach it, and it says what to do').toContainText('Others cannot reach this Agenity yet');
    for (const flag of ['--direct-address', '--hub-url']) await expect(dialog).toContainText(flag);
    await expect(dialog.getByRole('button', { name: 'Invite somebody' })).toHaveCount(0);
    await work.nth(0).getByRole('button', { name: 'Take ticket 1 back' }).click();
    await expect.poll(() => api.projectCalls).toEqual([{ method: 'POST', path: '/free', project: 'shop', number: 1 }]);
    for (const theme of ['light', 'dark']) {
      await page.evaluate((t) => { document.documentElement.dataset.theme = t; }, theme);
      expect(await paleTexts(page, 'dialog'), theme).toEqual([]);
    }
  });

  test('an invitation that is for another project by now: the person sees that one before the next yes', async ({ page }) => {
    api.sessions = [agent('boss')];
    api.projects = [];
    const names = ['shop', 'other'];
    const yes: string[] = [];
    let looks = 0;
    await page.route('**/api/v1/projects/look', (route) => {
      const name = names[Math.min(looks++, 1)];
      return route.fulfill({ json: { id: 'p2', name, repo: 'https://git.example.org/ada/' + name, lead: 'ada' } });
    });
    await page.route('**/api/v1/projects/join', (route) => {
      yes.push(names[looks - 1]);
      return yes.length > 1 ? route.fulfill({ json: {} }) : route.fulfill({ status: 409, json: { error: 'The invitation is for something else by now.' } });
    });
    await open(page);
    const dialog = await projects(page);
    await dialog.getByRole('button', { name: 'Join a project' }).click();
    await dialog.getByLabel('The invitation that you got').fill('https://hub.example.org/join#x');
    await dialog.getByRole('button', { name: 'Look at it' }).click();
    await expect(dialog.getByTestId('invited')).toContainText('https://git.example.org/ada/shop');
    await dialog.getByLabel('Your name in the project').fill('ben');
    await dialog.getByLabel('Your team that works on it').selectOption('default');
    await dialog.getByRole('button', { name: 'Join', exact: true }).click();
    await expect(dialog.getByRole('alert')).toContainText('something else by now');
    await expect(dialog.getByTestId('invited')).toContainText('the project other. Its repository is https://git.example.org/ada/other');
    await expect(dialog.getByLabel('Your name in the project')).toHaveValue('ben');
    await dialog.getByRole('button', { name: 'Join', exact: true }).click();
    await expect(dialog.getByTestId('invited')).toHaveCount(0);
    expect(yes).toEqual(['shop', 'other']);
  });

  test('a message to one of several, also to somebody who is away', async ({ page }) => {
    api.sessions = [agent('boss')];
    api.projects = [shop()];
    api.projectSays = { waits: true };
    await open(page);
    const dialog = await projects(page);
    await dialog.getByLabel('To', { exact: true }).selectOption('cem');
    await dialog.getByLabel('Write to them').fill('Do you have a brush?');
    await dialog.getByRole('button', { name: 'Send' }).click();
    await expect(dialog.getByRole('status')).toContainText('The Agenity of cem is not there at the moment');
    expect(api.projectCalls).toEqual([{ method: 'POST', path: '/messages', to: 'cem@shop', text: 'Do you have a brush?' }]);
    await dialog.getByText('Settings', { exact: true }).click();
    await dialog.getByRole('button', { name: 'Leave the project' }).click();
    await dialog.getByRole('button', { name: 'Stay' }).click();
    await page.keyboard.press('Escape');
    await expect(dialog).toHaveCount(0);
    expect(api.projectCalls.length).toBe(1);
  });

  test('on a phone nothing is wider than the screen', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 780 });
    api.sessions = [agent('boss')];
    api.projects = [shop({ repo: 'https://git.example.org/' + 'a'.repeat(120), work: [{ number: 1, title: 'x'.repeat(200), who: 'cem', until: '2026-06-02T07:30:00Z' }] })];
    await open(page);
    await withOthers(page);
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByRole('region', { name: 'Project shop' })).toBeVisible();
    expect(await dialog.evaluate((d) => d.scrollWidth <= d.clientWidth && d.getBoundingClientRect().right <= innerWidth)).toBe(true);
  });
});
