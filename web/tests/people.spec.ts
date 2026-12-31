// Several people with one Agenity (docs/adr/0029): how somebody comes in, what each of them sees of the others, and
// how somebody goes. The way in and out with the real program (program.ts), the rest with a stand-in for the daemon.
import { test, expect, type Browser, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { go, more, openSettings, settings, show, theRed } from './page';
import { agenity, endAll, notBuilt, soon } from './program';
import { agent, standIn, type StandIn } from './stand-in';
import { addAgent, sheet } from './start';
import { ticket } from './tickets';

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
    await ada.goto(address + '/app/#/watch/agents');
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
    await grace.goto(address + '/app/#/watch/agents');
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
    await grace.goto(address + '/app/#/watch/agents');
    await expect(grace.locator('.xterm-rows')).toBeVisible(soon);
    const session = await grace.evaluate(() => localStorage.getItem('chepherd-token'));
    await more(grace, 'Sign out');
    const sure = grace.getByRole('dialog', { name: 'Sign out here?' });
    await expect(sure).toContainText('You need a new link to come in again');
    await sure.getByRole('button', { name: 'Cancel' }).click();
    await expect(grace.getByTestId('me'), 'nothing has ended yet').toHaveText('Signed in as Grace');
    await more(grace, 'Sign out');
    await sure.getByRole('button', { name: 'Sign out all the same' }).click();
    await expect(grace.locator('.login')).toBeVisible();
    await expect.poll(() => fetch(address + '/api/v1/sessions', { headers: { Authorization: 'Bearer ' + session } }).then((r) => r.status), soon).toBe(401);
  });

  test('a link in the browser of somebody else asks first', async ({ browser }) => {
    const a = await agenity('local'), address = `http://127.0.0.1:${a.port}`;
    const asAda = { Authorization: 'Bearer ' + a.token };
    const made = await (await fetch(address + '/api/v1/people/links', { method: 'POST', headers: asAda, body: '{}' })).json();
    const page = await browserOf(browser, a.token);
    await page.goto(address + '/app/#/watch/agents');
    await expect(page.locator('.xterm-rows')).toBeVisible(soon);
    await page.goto(`${address}/app/#come-in=${made.code}`); // the page is there already: only the end of the address changes
    await expect(page.getByTestId('come-in')).toContainText('Somebody is signed in here already');
    await page.getByRole('button', { name: 'Stay who is signed in here' }).click();
    await expect(page.locator('[data-place="home"]')).toBeVisible(soon);
    expect(page.url()).not.toContain('come-in');
    expect((await (await fetch(address + '/api/v1/people', { headers: asAda })).json()).links, 'nobody has used it').toHaveLength(1);
  });

  test('where Agenity asks nobody there is no list of people', async ({ browser }) => {
    const a = await agenity('none'), page = await browserOf(browser);
    await page.goto(`http://127.0.0.1:${a.port}/app/#come-in=${'x'.repeat(43)}`);
    await openSettings(page);
    await expect(settings(page).getByRole('link', { name: 'Phones', exact: true })).toBeVisible();
    await expect(settings(page).getByRole('link', { name: 'People', exact: true })).toHaveCount(0);
    expect(page.url()).not.toContain('come-in');
  });
});

test.describe('what each of them sees', () => {
  let api: StandIn;
  const ada = person('p-1', 'Ada', { first: true, me: true, mail: 'ada@example.org' }), grace = person('p-2', 'Grace');
  test.beforeEach(async ({ page }) => {
    api = await standIn();
    api.sessions = [agent('lead', { team: 'shop', plan: { goal: 'A shop', state: 'approved', yes: true, by: 'p-2', at: '2026-03-10T12:30:00Z' } })];
    api.people = { how: 'link', me: ada, people: [ada, grace], links: [], address: '', found: false, token: true };
    page.on('pageerror', (e) => pageErrors.push(e.message));
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  });
  test.afterEach(async () => { await api.close(); expect(pageErrors, 'errors on the page').toEqual([]); });

  const at = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
  test('a message has the name of the other person, and one of mine has none', async ({ page }) => {
    const says = (id: string, body: string, more: object = {}) => ({ id, author: 'operator', body, created_at: at(9), delivered: ['lead'], ...more });
    api.messages = [says('a', 'Sell socks.'), says('b', 'And hats.', { by: 'Grace' }), says('c', 'Not hats.')];
    await page.goto(api.url + '/app/#/talk');
    const messages = page.getByTestId('message');
    await expect(messages).toHaveText([/^You:\s+Sell socks\./, /^Grace\s+And hats\./, /^You:\s+Not hats\./]);
    await expect(messages.nth(1).locator('.by')).toBeVisible();
    const paper = (n: number) => messages.nth(n).locator('.bubble').evaluate((b) => getComputedStyle(b).backgroundColor);
    expect(await paper(1), 'one look tells hers from mine').not.toBe(await paper(0));
    expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);
    await show(page, 'Team room');
    await expect(page.getByTestId('transcript-row').locator('.chip.from')).toHaveText(['You', 'Grace', 'You']);
  });

  test('the project says who said yes to its plan', async ({ page }) => {
    api.raci.shop = { team: 'shop', lead: 'lead', goal: 'A shop', who: [{ name: 'person' }, { name: 'lead', leads: true }], rows: [] };
    await page.goto(api.url + '/app/#/state');
    const yes = page.getByTestId('whose-yes');
    await expect(yes).toContainText('Grace said yes to the plan on');
    api.sessions[0].plan.by = undefined; // it was the first person
    await expect(yes).toContainText('You said yes to the plan on', { timeout: 6000 });
  });

  const entry = (page: Page, name: string) => page.getByRole('list', { name: 'Connected subscriptions' }).getByRole('listitem').filter({ has: page.locator('b', { hasText: new RegExp(`^${name}$`) }) });
  test('nobody can do anything with the subscription of somebody else', async ({ page }) => {
    api.claude = [{ id: 'work', label: 'work' }, { id: 'home', label: 'home' }, { id: 'hers', label: 'hers', ended: true, agents: ['ben'] }];
    api.vault = [{ id: 'k1', label: 'My key', provider: 'openrouter' }, { id: 'k2', label: 'Her key', provider: 'openrouter', owner: 'Grace' }];
    api.owners = { hers: 'Grace' };
    api.lent = { work: ['shop'], hers: ['shop', 'blog'] };
    api.rules = false;
    api.people = { ...api.people, people: [{ ...ada, me: false }, person('p-3', 'Tim', { me: true })] };
    await page.goto(api.url + '/app/');
    await openSettings(page, 'Accounts');
    await expect(entry(page, 'hers')).toContainText('connected by Grace');
    await expect(entry(page, 'hers')).toContainText('Only the work that Grace has ordered runs on it, and all work of the projects shop, blog.');
    await expect(entry(page, 'Her key')).toContainText('connected by Grace');
    for (const name of ['hers', 'Her key']) await expect(entry(page, name).locator('button, select, input'), `there is nothing to press on ${name}`).toHaveCount(0);
    await expect(entry(page, 'work')).not.toContainText('connected by');
    await expect(entry(page, 'work').getByRole('button')).toHaveText(['Sign in again', 'Take back from shop', 'Remove']);
    await expect(entry(page, 'My key').getByRole('button')).toHaveText(['Remove']);
    await expect(entry(page, 'home').getByRole('combobox')).toHaveCount(1);
    await expect(page.getByText('Ada has chosen that for everybody here')).toBeVisible(); // it is her Agenity
    await expect(page.getByTestId('setup-models').getByRole('checkbox')).toHaveCount(0);
    expect(await paleTexts(page, '[data-testid="setup-models"]')).toEqual([]);

    await entry(page, 'work').getByRole('button', { name: 'Take work back from shop' }).click();
    await expect(page.getByText('work is not lent to shop any more.')).toBeVisible();
    expect(api.lends).toEqual(['DELETE work shop']);
    // What somebody has left who was taken out, the first person takes away. Nobody else could.
    api.rules = true; api.left = ['hers']; api.lent = {};
    await page.reload();
    await openSettings(page, 'Accounts');
    await expect(entry(page, 'hers')).toContainText('Grace is not here any more');
    await expect(entry(page, 'hers').getByRole('button')).toHaveText(['Remove']);
    await expect(page.getByTestId('setup-models').getByRole('checkbox')).toHaveCount(1);
  });

  test('who is alone here reads nothing of other people at the subscriptions', async ({ page }) => {
    api.people = { how: 'alone', people: [ada], me: ada };
    api.claude = [{ id: 'work', label: 'work' }, { id: 'home', label: 'home' }];
    api.raci.shop = { team: 'shop', lead: 'lead', goal: 'A shop', who: [{ name: 'person' }, { name: 'lead', leads: true }], rows: [] };
    await page.goto(api.url + '/app/#/state');
    await expect(page.getByTestId('project-page')).toContainText('A shop');
    await expect(page.getByTestId('lent')).toHaveCount(0);
    await openSettings(page, 'Accounts');
    await expect(entry(page, 'work')).toBeVisible();
    await expect(page.getByTestId('setup-models')).not.toContainText(/lend|lent|same person/);
  });

  test('somebody lends their subscription to a project, and takes it back', async ({ page }) => {
    api.claude = [{ id: 'work', label: 'work' }, { id: 'hers', label: 'hers' }];
    api.owners = { hers: 'Grace' };
    api.raci.shop = { team: 'shop', lead: 'lead', goal: 'A shop', who: [{ name: 'person' }, { name: 'lead', leads: true }], rows: [] };
    await page.goto(api.url + '/app/#/state');
    const lent = page.getByTestId('lent');
    await expect(lent).toContainText('Each piece of work runs on a subscription of the person who has ordered it.');
    await lent.getByRole('button', { name: 'Lend one of yours to this project' }).click();
    await expect(lent).toContainText('All work of shop may run on it then, whoever has ordered it.');
    await lent.getByRole('button', { name: 'Keep it to myself' }).click();
    expect(api.lends).toEqual([]);
    await lent.getByRole('button', { name: 'Lend one of yours to this project' }).click();
    await lent.getByRole('button', { name: 'Lend work' }).click();
    await expect(lent.getByRole('listitem')).toHaveText(/^\s*work\s*Lent by you\s+Take back\s*$/);
    await expect(lent.getByRole('status')).toHaveText('work is lent to shop.');
    await expect(lent.getByRole('button', { name: 'Lend one of yours' }), 'there is no other one').toHaveCount(0);
    expect(await paleTexts(page, '[data-testid="lent"]')).toEqual([]);
    await lent.getByRole('button', { name: 'Take work back' }).click();
    await expect(lent.getByRole('listitem')).toHaveCount(0);
    expect(api.lends).toEqual(['PUT work shop', 'DELETE work shop']);
    // Grace lends hers: everybody sees that, and only she takes it back.
    api.lent = { hers: ['shop'] };
    await page.reload();
    await expect(lent.getByRole('listitem')).toHaveText(/^\s*hers\s*Lent by Grace\s*$/);
    await expect(lent.getByRole('listitem').getByRole('button')).toHaveCount(0);
  });

  test('Team says what is mine and how full it is, and of the others only whose it is', async ({ page }) => {
    api.claude = [{ id: 'hers', label: 'hers', week: { used: 91 }, agents: ['ben'] }, { id: 'spare', label: 'spare' }];
    api.owners = { hers: 'Grace', spare: 'Grace' };
    api.lent = { hers: ['shop'] };
    await page.goto(api.url + '/app/#/team');
    const means = page.getByRole('region', { name: 'Subscriptions', exact: true });
    await expect(means).toContainText('You have connected none.');
    const others = means.getByRole('list', { name: 'Subscriptions of the others' }).getByRole('listitem');
    await expect(others).toHaveText([/^\s*hers\s*Connected by Grace, and lent to shop\s*$/, /^\s*spare\s*Connected by Grace\s*$/]);
    await expect(means, 'how full hers is, is her matter').not.toContainText(/91|At work|goes over|not known/);
    api.claude = [...api.claude, { id: 'work', label: 'work', week: { used: 40 } }];
    await page.reload();
    await expect(means).toContainText('40%');
    await expect(means, 'no work of mine goes over to hers').toContainText('its agents pause until it is fresh again');
    await expect(others).toHaveCount(2);
    expect(await paleTexts(page, '.means')).toEqual([]);
  });

  test('who signs out leaves nothing of what they asked for the next one', async ({ page }) => {
    await page.goto(api.url + '/app/#/library/how%20much%20do%20we%20owe');
    await more(page, 'Sign out');
    await expect(page.locator('.login')).toBeVisible();
    await expect(page.getByText('Did somebody let you in? Then ask them for a new link.')).toBeVisible();
    expect(page.url()).toBe(api.url + '/app/?project=shop#/');
    api.people = { ...api.people, people: [{ ...ada, me: false }, { ...grace, me: true }], me: grace };
    await page.getByRole('textbox', { name: 'Sign-in token' }).fill('x');
    await page.getByRole('button', { name: 'Enter' }).click();
    await expect(page.locator('[data-place="home"]')).toBeVisible();
    await more(page);
    await expect(page.getByTestId('me')).toHaveText('Signed in as Grace');
  });

  test('one more agent runs on mine, or on what was lent to its project', async ({ page }) => {
    api.sessions[0] = { ...api.sessions[0], repo_url: 'https://git.example/shop.git', cwd: '/work/shop' };
    api.claude = [{ id: 'hers', label: 'hers' }, { id: 'other', label: 'other' }, { id: 'work', label: 'work' }];
    api.owners = { hers: 'Grace', other: 'Grace' };
    api.lent = { hers: ['shop'] };
    await page.goto(api.url + '/app/#/watch/agents');
    await addAgent(page, 'shop');
    await sheet(page).getByRole('button', { name: 'Change the program and the model' }).click();
    const accounts = sheet(page).getByLabel('Account for this agent').locator('option');
    await expect(accounts.filter({ hasText: 'work' })).toHaveCount(1);
    await expect(accounts.filter({ hasText: 'hers' })).toHaveCount(1);
    await expect(accounts.filter({ hasText: 'other' }), 'she has not lent it').toHaveCount(0);
  });

  test('a question to somebody else is one line, and a phone of theirs reads no more of it', async ({ page }) => {
    const says = (id: string, body: string, more: object = {}) => ({ id, author: 'lead', body, created_at: at(9), ...more });
    api.messages = [says('a', 'The menu is online.'), says('b', 'A question to Grace. Nobody else reads it.', { kind: 'theirs' })];
    await page.goto(api.url + '/app/#/talk');
    const line = page.getByTestId('conversation').getByText('A question to Grace. Nobody else reads it.');
    await expect(line).toBeVisible();
    await expect(page.getByTestId('message')).toHaveCount(1);
    await show(page, 'Team room');
    await expect(page.getByTestId('team-transcript').getByTestId('shift-line')).toHaveText('A question to Grace. Nobody else reads it.');
  });

  test('a ticket that waits for somebody else says for whom, and is not red', async ({ page }) => {
    const repo = 'https://github.com/example/shop', by = { agent: 'lead', id: 'lead-1' };
    api.sessions = [agent('lead', { team: 'shop', repo_url: repo })];
    const words = 'Look at the yellow of the first page.';
    api.board = { server: 'GitHub', cards: [ticket(1, 'Seats', 'built', { asked: 'person' }), ticket(2, 'Lamps', 'built', { asked: 'person', waits_for: 'Grace' })] };
    for (const n of [1, 2]) api.sheets[n] = { asked: { to: 'person', by, at: at(5), words } };
    await page.goto(api.url + '/app/#/board');
    const card = (n: number) => page.locator(`[data-ticket="${n}"]`);
    await expect(card(1)).toContainText('Waits for you');
    await expect(card(2)).toContainText('Waits for Grace');
    const is = await theRed(page), red = (n: number) => card(n).evaluate((e, is) => getComputedStyle(e).boxShadow.includes(is), is);
    expect([await red(1), await red(2)]).toEqual([true, false]);

    await card(2).click();
    const it = page.getByRole('dialog', { name: 'Lamps' });
    await expect(it).toContainText('Grace is asked to look whether it works, by Tech Lead.');
    await expect(it).toContainText(words); // it stands in the ticket, where everybody reads it
    await expect(it).not.toContainText('Waits for you');
    await expect(it.getByRole('button', { name: 'It works', exact: true })).toBeVisible(); // whoever has seen it may say so
    await expect.poll(() => paleTexts(page, '[data-testid="ticket"]')).toEqual([]); // it comes in from the side
    await page.keyboard.press('Escape');
    await card(1).click();
    await expect(page.getByRole('dialog', { name: 'Seats' })).toContainText('Waits for you');
  });

  test('a phone opens the board at what waits for me, and not at what waits for somebody else', async ({ page }) => {
    api.sessions = [agent('lead', { team: 'shop', repo_url: 'https://github.com/example/shop' })];
    const lamps = ticket(2, 'Lamps', 'built', { asked: 'person', waits_for: 'Grace' });
    api.board = { server: 'GitHub', cards: [ticket(1, 'Seats', 'wishes'), lamps] };
    await page.setViewportSize({ width: 390, height: 844 });
    const card = (n: number) => page.locator(`[data-ticket="${n}"]`);
    await page.goto(api.url + '/app/#/board');
    await expect(card(2)).toBeAttached();
    await expect(card(1)).toBeInViewport({ ratio: 1 });
    delete lamps.waits_for;
    await page.reload();
    await expect(card(2)).toBeInViewport({ ratio: 1 });
  });

  test('another browser has come in as me', async ({ page }) => {
    const b = (id: string, what: string, more: object = {}) => ({ id, what, since: at(60), seen: at(1), ...more });
    api.people.browsers = [b('two', 'Chrome on Windows', { by: 'Ada', new: true, since: at(3) }), b('one', 'Firefox on Linux', { me: true })];
    api.people.people = [person('p-1', 'Ada', { first: true }), person('p-2', 'Grace', { me: true })];
    api.people.me = api.people.people[1];
    await page.goto(api.url + '/app/');
    const line = page.getByTestId('browser-line');
    await expect(line).toContainText('Somebody has signed in here as you: Chrome on Windows on');
    await expect(line).toContainText('with a link that Ada has made');
    expect(await paleTexts(page, '[data-testid="browser-line"]')).toEqual([]);
    await openSettings(page, 'People');
    const here = list(page, 'Where you are signed in');
    await expect(here).toHaveText([/^\s*Chrome on Windows.*with a link that Ada has made\s+Sign out there\s*$/, /^\s*Firefox on Linux\s*This is the one that you use now · Came in on [^·]*$/]);
    await here.first().getByRole('button', { name: 'Sign out in Chrome on Windows' }).click();
    await expect(here).toHaveCount(1);
    await expect(line).toHaveCount(0);
    api.people.browsers.unshift(b('three', 'Safari on an iPhone', { new: true, since: at(1) }));
    await page.reload();
    await expect(line).not.toContainText('with a link');
    await go(page, 'Board');
    await line.getByRole('link', { name: 'under People' }).click();
    await expect(here).toHaveCount(2);
    await line.getByRole('button', { name: 'It was me' }).click();
    await expect(line).toHaveCount(0);
  });

  test('Agenity says to somebody without a subscription what they need', async ({ page }) => {
    api.itself = { state: 'off', why: 'I answer you on a subscription of your own, and none is connected that I can use. Connect one under More, Accounts, and I answer what you have written.' };
    await page.goto(api.url + '/app/#/talk');
    await page.getByRole('button', { name: /Agenity.*cannot answer now/ }).click();
    await expect(page.getByTestId('conversation').getByRole('status')).toContainText('Connect one under More, Accounts');
  });

  const NOBODY = 'This Agenity was used before, and nobody has said yet whose it is. So it lets nobody in. Whoever runs it has to set AGENITY_FIRST_PERSON to the address of that person, or to the name that the sign-in service of your company has for them, and start it again.';
  for (const theme of ['light', 'dark'] as const) test(`a closed door says why, shows nothing of before, and opens by itself (${theme})`, async ({ page }) => {
    await page.addInitScript((t) => localStorage.setItem('chepherd-theme', t), theme);
    api.auth = 'oidc';
    api.messages = [{ id: 'a', author: 'operator', body: 'My secret plan.', created_at: at(9), delivered: ['lead'] }];
    await page.goto(api.url + '/app/#/talk');
    await expect(page.getByTestId('conversation')).toContainText('My secret plan.');
    api.closed = { error: 'You were taken out of this Agenity. The person who runs it can let you in again.', out: true };
    const door = page.getByTestId('closed');
    await expect(door.getByRole('heading')).toHaveText('You are not in this Agenity any more', { timeout: 8000 });
    await expect(door.getByRole('alert')).toContainText('can let you in again');
    await expect(page.locator('body')).not.toContainText('My secret plan.');
    api.closed = { error: NOBODY, out: false };
    await page.reload();
    await expect(door.getByRole('heading')).toHaveText('Nobody has said yet whose Agenity this is');
    await expect(door.getByRole('alert')).toContainText('AGENITY_FIRST_PERSON');
    await expect(page.locator('body')).not.toContainText('My secret plan.');
    expect(await paleTexts(page, '[data-testid="closed"]')).toEqual([]);
    expect((await door.getByRole('button', { name: 'Load again' }).boundingBox())!.height).toBeGreaterThanOrEqual(44);
    api.closed = null;
    await expect(page.getByTestId('conversation')).toContainText('My secret plan.', { timeout: 8000 });
  });

  test('where a company signs people in, the page asks for nothing and makes no links', async ({ page }) => {
    api.auth = 'oidc';
    api.people = { ...api.people, how: 'company', found: true, token: false };
    await page.goto(api.url + '/app/#/talk');
    const found = page.getByTestId('found-line');
    await expect(found).toContainText('all from before is yours');
    expect(api.tokens, 'the page has no token there').toEqual([]);
    await openSettings(page, 'People');
    await expect(list(page)).toHaveText([/Ada.*ada@example\.org · This is you · it is your Agenity/, /Grace.*Here today.*Take out/]);
    await expect(page.getByText('sign in with your company')).toBeVisible();
    await expect(page.getByRole('button', { name: /link|Let somebody in|another device/i })).toHaveCount(0);
    await expect(page.getByLabel('Your name')).toHaveCount(0);
    expect(await paleTexts(page, '.settings')).toEqual([]);
    expect(await paleTexts(page, '[data-testid="found-line"]')).toEqual([]);
    await found.getByRole('button', { name: 'I have read it' }).click();
    await expect(found).toHaveCount(0);
    await page.reload();
    await expect(page.getByTestId('conversation')).toBeVisible();
    await expect(found).toHaveCount(0);
  });

  for (const [width, theme] of [[1360, 'light'], [1360, 'dark'], [390, 'light'], [390, 'dark']] as const) {
    test(`who takes somebody out says what stays of their connections, ${width} wide, ${theme}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height: 900 });
      await page.addInitScript((t) => localStorage.setItem('chepherd-theme', t), theme);
      api.gitOf = { 'p-2': [
        { id: 'app:https://github.com#agenity-acme-x1y2z', name: 'acme at github.com', app: true, organization: true, projects: ['shop', 'blog'], keep: true },
        { id: 'github-grace', name: 'grace at github.com', projects: [], keep: false },
      ] };
      await page.goto(api.url + '/app/');
      await openSettings(page, 'People');
      await list(page).filter({ hasText: 'Grace' }).getByRole('button', { name: 'Take Grace out' }).click();
      const hers = list(page).filter({ hasText: 'Grace' });
      await expect(hers).toContainText('What Grace connected at a Git server goes too, but for what you keep. What you keep is yours then.');
      const acme = hers.getByRole('checkbox', { name: /Keep acme at github\.com/ }), own = hers.getByRole('checkbox', { name: /Keep grace at github\.com/ });
      await expect(acme).toBeChecked();
      await expect(own).not.toBeChecked();
      await expect(hers).toContainText('Projects work with it: shop, blog.');
      await expect(hers.getByRole('button', { name: 'Keep Grace', exact: true })).toBeVisible(); // of two that say "Keep", nobody knows which
      await expect(hers).toContainText('No project works with it.');
      expect(await paleTexts(page, '.settings')).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      for (const line of await hers.locator('label.tick').all()) expect((await line.boundingBox())!.height).toBeGreaterThanOrEqual(43.5);
      await page.screenshot({ path: info.outputPath(`people-out-${width}-${theme}.png`) });
      await acme.focus();
      await page.keyboard.press('Space');
      await own.check();
      await page.waitForTimeout(5500); // the list is read again meanwhile, and what is ticked stays
      await hers.getByRole('button', { name: 'Take out', exact: true }).click();
      await expect.poll(() => api.tookOut).toEqual({ id: 'p-2', git: { 'app:https://github.com#agenity-acme-x1y2z': 'away', 'github-grace': 'keep' } });
      await expect(list(page)).toHaveCount(1);
    });
  }

  test('nobody is taken out unseen when Agenity cannot say what is theirs', async ({ page }) => {
    api.gitOf = null;
    await page.goto(api.url + '/app/');
    await openSettings(page, 'People');
    await list(page).filter({ hasText: 'Grace' }).getByRole('button', { name: 'Take Grace out' }).click();
    await expect(page.locator('.settings').getByRole('alert')).toContainText('No answer about Grace');
    await expect(list(page).getByRole('button', { name: 'Take out', exact: true })).toHaveCount(0);
    expect(api.tookOut).toBeNull();
  });

  test.describe('on a phone', () => {
    test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
    test('the closed door, the subscriptions and what is lent fit', async ({ page }) => {
      const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
      const long = 'grace.with.a.long.address@example.org';
      api.claude = [{ id: 'work', label: 'work' }, { id: 'hers', label: long }];
      api.owners = { hers: 'Grace' };
      api.lent = { work: ['shop'], hers: ['shop'] };
      api.raci.shop = { team: 'shop', lead: 'lead', goal: 'A shop', who: [{ name: 'person' }, { name: 'lead', leads: true }], rows: [] };
      await page.goto(api.url + '/app/#/state');
      const lent = page.getByTestId('lent');
      await expect(lent.getByRole('listitem')).toHaveCount(2);
      expect(await fits()).toBe(true);
      for (const button of await lent.getByRole('button').all()) expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await openSettings(page, 'Accounts');
      await expect(entry(page, long.replaceAll('.', '\\.'))).toBeVisible();
      expect(await fits()).toBe(true);
      api.closed = { error: NOBODY, out: false };
      await page.reload();
      await expect(page.getByTestId('closed')).toBeVisible();
      expect(await fits()).toBe(true);
    });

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
