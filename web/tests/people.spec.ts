// Several people with one Agenity (docs/adr/0029): how somebody comes in, what each of them sees of the others, and
// how somebody goes. The way in and out with the real program (program.ts), the rest with a stand-in for the daemon.
import { test, expect, type Browser, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { menu, openSettings } from './page';
import { agenity, endAll, notBuilt, soon } from './program';
import { agent, standIn, type StandIn } from './stand-in';

const person = (id: string, name: string, more: object = {}) => ({ id, name, shown: name, first: false, me: false, out: false, seen: new Date().toISOString(), ...more });
const list = (page: Page, name = 'Who is here') => page.getByRole('list', { name }).getByRole('listitem');
let pageErrors: string[];
test.beforeEach(() => { pageErrors = []; });

test.describe('with the real program', () => {
  test.skip(notBuilt, 'the program is not built');
  test.describe.configure({ timeout: 120_000 });
  test.afterEach(async () => { await endAll(); expect(pageErrors, 'errors on the page').toEqual([]); });

  /** A browser of its own, with a token in it or not. */
  async function browserOf(browser: Browser, token = '') {
    const page = await (await browser.newContext()).newPage();
    page.on('pageerror', (e) => pageErrors.push(e.message));
    if (token) await page.addInitScript((t) => { if (!localStorage.getItem('was-here')) { localStorage.setItem('chepherd-token', t); localStorage.setItem('was-here', '1'); } }, token);
    return page;
  }

  test('somebody comes in with a link that works once, and is out at once when they are taken out', async ({ browser }) => {
    const a = await agenity('local'), address = `http://127.0.0.1:${a.port}`;
    const ada = await browserOf(browser, a.token);
    await ada.goto(address + '/app/#agents');
    await openSettings(ada, 'People');
    await ada.getByLabel('Your name, as the others see it').fill('Ada');
    await ada.getByRole('button', { name: 'Save' }).click();
    await expect(ada.getByTestId('me')).toHaveText('Signed in as Ada');
    await ada.getByRole('button', { name: 'Let somebody in' }).click();
    const box = ada.getByTestId('people-link');
    await expect(box).toContainText('works only on this computer');
    await expect(box).toContainText('let in only whom you trust');
    const link = await box.getByRole('textbox').inputValue();
    expect(link).toMatch(new RegExp(`^${address}/app/#come-in=[\\w-]{43}$`));

    const grace = await browserOf(browser), sockets: { closed: boolean }[] = [];
    grace.on('websocket', (ws) => { const s = { closed: false }; sockets.push(s); ws.on('close', () => { s.closed = true; }); });
    await grace.goto(link);
    const comeIn = grace.getByRole('button', { name: 'Come in' });
    await comeIn.click();
    await expect(grace.getByRole('alert')).toHaveText('What is your name? The others see it.');
    await grace.getByLabel('Your name, as the others see it').fill('ada');
    await comeIn.click();
    await expect(grace.getByRole('alert')).toContainText('name'); // somebody else has it, and the link is still good
    await grace.getByLabel('Your name, as the others see it').fill('Grace');
    await comeIn.click();
    await openSettings(grace, 'People');
    expect(grace.url()).not.toContain('come-in');
    await expect(grace.getByTestId('me')).toHaveText('Signed in as Grace');
    await expect(grace.getByLabel('Your name, as the others see it')).toHaveValue('Grace');
    await expect(list(grace)).toHaveCount(2);
    await expect(grace.getByRole('button', { name: 'Let somebody in' })).toHaveCount(0);
    await expect(grace.getByRole('button', { name: /^Take / })).toHaveCount(0);
    // The page of the one who made the link says so by itself.
    await expect(list(ada).filter({ hasText: 'Grace' })).toContainText('Here today', soon);
    await expect(box).toHaveCount(0);

    const eve = await browserOf(browser);
    await eve.goto(link);
    await eve.getByLabel('Your name, as the others see it').fill('Eve');
    await eve.getByRole('button', { name: 'Come in' }).click();
    await expect(eve.getByRole('heading', { name: 'This link does not work any more' })).toBeVisible();
    await expect(list(ada)).toHaveCount(2);

    // She looks at a terminal when she is taken out.
    await grace.goto('about:blank'); // else only the end of the address changes
    await grace.goto(address + '/app/#agents');
    await expect(grace.locator('.xterm-rows')).toBeVisible(soon);
    await expect.poll(() => sockets.some((s) => !s.closed), soon).toBe(true);
    await list(ada).filter({ hasText: 'Grace' }).getByRole('button', { name: 'Take Grace out' }).click();
    await list(ada).getByRole('button', { name: 'Keep' }).click();
    await list(ada).filter({ hasText: 'Grace' }).getByRole('button', { name: 'Take Grace out' }).click();
    expect(sockets.some((s) => !s.closed), 'only a second yes takes her out').toBe(true);
    await list(ada).getByRole('button', { name: 'Take out', exact: true }).click();
    await expect.poll(() => sockets.every((s) => s.closed), soon).toBe(true);
    await expect(grace.locator('.login')).toBeVisible(soon);
    await expect(list(ada)).toHaveCount(1);

    // She is let back in, as the same person.
    await list(ada, 'Not here any more').getByRole('button', { name: 'Let Grace back in' }).click();
    const again = await box.getByRole('textbox').inputValue();
    expect(again).toContain('#sign-in=');
    await grace.goto('about:blank');
    await grace.goto(again);
    await grace.getByRole('button', { name: 'Sign in' }).click();
    await openSettings(grace, 'People');
    await expect(grace.getByTestId('me')).toHaveText('Signed in as Grace');
    await expect(list(ada).filter({ hasText: 'Grace' })).toContainText('Here today', soon);
    await expect(list(ada, 'Not here any more')).toHaveCount(0);

    // Who has a session needs another link after they sign out, and reads that before.
    await grace.goto('about:blank');
    await grace.goto(address + '/app/#agents');
    await expect(grace.locator('.xterm-rows')).toBeVisible(soon);
    const session = await grace.evaluate(() => localStorage.getItem('chepherd-token'));
    await menu(grace, 'Sign out');
    await expect(grace.getByRole('menu')).toContainText('You need a new link to come in again');
    await grace.getByRole('menuitem', { name: 'Sign out all the same' }).click();
    await expect(grace.locator('.login')).toBeVisible();
    await expect.poll(() => fetch(address + '/api/v1/sessions', { headers: { Authorization: 'Bearer ' + session } }).then((r) => r.status), soon).toBe(401);
  });

  test('a link in the browser of somebody else asks first', async ({ browser }) => {
    const a = await agenity('local'), address = `http://127.0.0.1:${a.port}`;
    const asAda = { Authorization: 'Bearer ' + a.token };
    const made = await (await fetch(address + '/api/v1/people/links', { method: 'POST', headers: asAda, body: '{}' })).json();
    const page = await browserOf(browser, a.token);
    await page.goto(address + '/app/#agents');
    await expect(page.locator('.xterm-rows')).toBeVisible(soon);
    await page.goto(`${address}/app/#come-in=${made.code}`); // the page is there already: only the end of the address changes
    await expect(page.getByTestId('come-in')).toContainText('Somebody is signed in here already');
    await page.getByRole('button', { name: 'Stay who is signed in here' }).click();
    await expect(page.locator('.xterm-rows')).toBeVisible(soon);
    expect(page.url()).not.toContain('come-in');
    expect((await (await fetch(address + '/api/v1/people', { headers: asAda })).json()).links, 'nobody has used it').toHaveLength(1);
  });

  test('where Agenity asks nobody there is no list of people', async ({ browser }) => {
    const a = await agenity('none'), page = await browserOf(browser);
    await page.goto(`http://127.0.0.1:${a.port}/app/#come-in=${'x'.repeat(43)}`);
    await openSettings(page);
    await expect(page.getByRole('button', { name: 'Phones', exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'People', exact: true })).toHaveCount(0);
    expect(page.url()).not.toContain('come-in');
  });
});

test.describe('what each of them sees', () => {
  let api: StandIn;
  const ada = person('p-1', 'Ada', { first: true, me: true, mail: 'ada@example.org' }), grace = person('p-2', 'Grace');
  test.beforeEach(async ({ page }) => {
    api = await standIn();
    api.sessions = [agent('lead', { team: 'shop', plan: { goal: 'A shop', state: 'approved', by: 'p-2', at: '2026-03-10T12:30:00Z' } })];
    api.people = { how: 'link', me: ada, people: [ada, grace], links: [], address: '', found: false, token: true };
    page.on('pageerror', (e) => pageErrors.push(e.message));
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  });
  test.afterEach(async () => { await api.close(); expect(pageErrors, 'errors on the page').toEqual([]); });

  const at = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
  test('a message has the name of the other person, and one of mine has none', async ({ page }) => {
    const says = (id: string, body: string, more: object = {}) => ({ id, author: 'operator', body, created_at: at(9), delivered: ['lead'], ...more });
    api.messages = [says('a', 'Sell socks.'), says('b', 'And hats.', { by: 'Grace' }), says('c', 'Not hats.')];
    await page.goto(api.url + '/app/');
    const messages = page.getByTestId('message');
    await expect(messages).toHaveText([/^You:\s+Sell socks\./, /^Grace\s+And hats\./, /^You:\s+Not hats\./]);
    await expect(messages.nth(1).locator('.by')).toBeVisible();
    const paper = (n: number) => messages.nth(n).locator('.bubble').evaluate((b) => getComputedStyle(b).backgroundColor);
    expect(await paper(1), 'one look tells hers from mine').not.toBe(await paper(0));
    expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);
    await page.getByRole('tablist').getByText('Team room').click();
    await expect(page.getByTestId('transcript-row').locator('.chip.from')).toHaveText(['You', 'Grace', 'You']);
  });

  test('the project says who said yes to its plan', async ({ page }) => {
    api.raci.shop = { team: 'shop', lead: 'lead', goal: 'A shop', who: [{ name: 'person' }, { name: 'lead', leads: true }], rows: [] };
    await page.goto(api.url + '/app/#project');
    const yes = page.getByTestId('whose-yes');
    await expect(yes).toContainText('Grace said yes to the plan on');
    api.sessions[0].plan.by = undefined; // it was the first person
    await expect(yes).toContainText('You said yes to the plan on', { timeout: 6000 });
  });

  test('a subscription says who has connected it', async ({ page }) => {
    api.claude = [{ id: 'work', label: 'work' }, { id: 'hers', label: 'hers' }];
    api.owners = { hers: 'Grace' };
    await page.goto(api.url + '/app/');
    await openSettings(page, 'Accounts');
    const entries = page.getByRole('list', { name: 'Connected subscriptions' }).getByRole('listitem');
    await expect(entries.filter({ hasText: 'hers' })).toContainText('connected by Grace');
    await expect(entries.filter({ hasText: 'work' })).not.toContainText('connected by');
  });

  test('where a company signs people in, the page asks for nothing and makes no links', async ({ page }) => {
    api.auth = 'oidc';
    api.people = { ...api.people, how: 'company', found: true, token: false };
    await page.goto(api.url + '/app/');
    const found = page.getByTestId('found-line');
    await expect(found).toContainText('all from before is yours');
    expect(api.tokens, 'the page has no token there').toEqual([]);
    await openSettings(page, 'People');
    await expect(list(page)).toHaveText([/Ada.*ada@example\.org · This is you · it is your Agenity/, /Grace.*Here today.*Take out/]);
    await expect(page.getByText('sign in with your company')).toBeVisible();
    await expect(page.getByRole('button', { name: /link|Let somebody in|another device/i })).toHaveCount(0);
    await expect(page.getByLabel('Your name')).toHaveCount(0);
    expect(await paleTexts(page, '.settings-overlay')).toEqual([]);
    expect(await paleTexts(page, '[data-testid="found-line"]')).toEqual([]);
    await page.keyboard.press('Escape');
    await found.getByRole('button', { name: 'I have read it' }).click();
    await expect(found).toHaveCount(0);
    await page.reload();
    await expect(page.getByTestId('conversation')).toBeVisible();
    await expect(found).toHaveCount(0);
  });

  test.describe('on a phone', () => {
    test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
    test('the list of people fits', async ({ page }) => {
      api.people.people = [ada, person('p-2', 'Grace with quite a long name that she wants the others to see', { mail: 'grace.with.a.long.address@example.org' })];
      await page.goto(api.url + '/app/');
      await openSettings(page, 'People');
      await expect(list(page)).toHaveCount(2);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      for (const button of await list(page).getByRole('button').all()) expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    });
  });
});
