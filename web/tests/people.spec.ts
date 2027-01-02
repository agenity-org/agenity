// Several people with one Agenity (docs/adr/0029): how somebody comes in, what each of them sees of the others, and
// how somebody goes. The way in and out with the real program (program.ts), the rest with a stand-in for the daemon.
import { test, expect, type Browser, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { account, agentsList, aside, content, go, ofProject, opensAccount, opensConnector, show, signsOut, tab, tells, theRed } from './page';
import { agenity, endAll, notBuilt, soon } from './program';
import { agent, standIn, type StandIn } from './stand-in';
import { addAgent, sheet } from './start';
import { ticket } from './tickets';

const person = (id: string, name: string, more: object = {}) => ({ id, name, shown: name, first: false, me: false, out: false, seen: new Date().toISOString(), ...more });
const list = (page: Page, name = 'Users') => page.getByRole('list', { name, exact: true }).getByRole('listitem');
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

  test('somebody comes in with a link that works once, and is out at once when they are removed', async ({ browser }) => {
    const a = await agenity('local'), address = `http://127.0.0.1:${a.port}`;
    const ada = await browserOf(browser, a.token);
    await ada.goto(address + '/app/#/watch/agents');
    await tells(ada, 'Profile');
    await ada.getByLabel('Your name, as the others see it').fill('Ada');
    await ada.getByRole('button', { name: 'Save' }).click();
    await expect(ada.getByTestId('me')).toHaveAccessibleName('Ada: your own pages');
    await tells(ada, 'Users');
    await ada.getByRole('button', { name: 'New user' }).click();
    await ada.getByTestId('new-user').getByLabel('Name', { exact: true }).fill('Grace');
    await ada.getByTestId('new-user').getByRole('button', { name: 'Make the link' }).click();
    const box = ada.getByTestId('people-link');
    await expect(box).toContainText('works only on this computer');
    await expect(box).toContainText('let in only whom you trust');
    const link = await box.getByRole('textbox').inputValue();
    expect(link).toMatch(new RegExp(`^${address}/app/#welcome=[\\w-]{43}$`));
    await expect(list(ada).filter({ hasText: 'Grace' })).toContainText('has not signed in yet');

    const grace = await browserOf(browser), sockets: { closed: boolean }[] = [];
    grace.on('websocket', (ws) => { const s = { closed: false }; sockets.push(s); ws.on('close', () => { s.closed = true; }); });
    await grace.goto(link);
    await grace.getByRole('button', { name: 'Come in' }).click(); // her name is known
    await tells(grace, 'Profile');
    expect(grace.url()).not.toContain('welcome');
    await expect(grace.getByTestId('me')).toHaveAccessibleName('Grace: your own pages');
    await expect(grace.getByLabel('Your name, as the others see it')).toHaveValue('Grace');
    await tells(grace, 'Users');
    await expect(list(grace)).toHaveCount(2);
    await expect(grace.getByRole('button', { name: 'New user' })).toHaveCount(0);
    await list(grace).filter({ hasText: 'Ada' }).getByRole('link').click();
    await expect(grace.getByTestId('user').getByRole('button')).toHaveCount(0);
    // The page of the one who made the link says so by itself.
    await expect(list(ada).filter({ hasText: 'Grace' })).toContainText('last here', soon);
    await expect(box).toHaveCount(0);

    const eve = await browserOf(browser);
    await eve.goto(link);
    await eve.getByRole('button', { name: 'Come in' }).click();
    await expect(eve.getByRole('heading', { name: 'This link does not work any more' })).toBeVisible();
    await expect(list(ada)).toHaveCount(2);

    // A project is of whoever has begun it. She hears nothing of it until somebody lets her in.
    const asks = (token: string | null, path: string, init: RequestInit = {}) => fetch(address + '/api/v1' + path, { ...init, headers: { Authorization: 'Bearer ' + token } });
    expect((await asks(a.token, '/sessions', { method: 'POST', body: JSON.stringify({ name: 'keel', agent: 'sovereign-shell', team: 'boat', cwd: a.work }) })).status).toBe(201);
    const hers = await grace.evaluate(() => localStorage.getItem('chepherd-token'));
    const hears = async () => (await Promise.all(['/sessions', '/teams', '/chats', '/events?limit=80'].map((path) => asks(hers, path).then((r) => r.text())))).join(' ');
    expect(await hears()).not.toMatch(/keel|boat/);
    expect((await asks(hers, '/teams/boat/people')).status).toBe(404);
    const project = await browserOf(browser, a.token);
    await project.goto(address + '/app/?project=boat#/users');
    const people = project.getByTestId('project-people'), member = people.getByRole('list', { name: 'People' }).getByRole('listitem');
    await expect(member).toHaveText([/Ada.*Owner · you/], soon);
    await people.getByRole('button', { name: 'Let somebody in' }).click();
    await people.getByLabel('Who?').selectOption('Grace');
    await people.getByRole('radio', { name: 'Viewer' }).check();
    await people.getByRole('button', { name: 'Let in' }).click();
    await expect(people.getByRole('status')).toHaveText('Grace is in.');
    await expect(member).toHaveCount(2);
    // She looks at a terminal when she is taken out of the project, and then of Agenity.
    const looks = async () => {
      await grace.goto('about:blank'); // else only the end of the address changes
      await grace.goto(address + '/app/?project=boat#/watch/agents');
      await expect(grace.locator('.xterm-rows')).toBeVisible(soon);
      await expect.poll(() => sockets.some((s) => !s.closed), soon).toBe(true);
    };
    await looks();
    await member.filter({ hasText: 'Grace' }).getByRole('button', { name: 'Change what Grace may do here' }).click();
    await member.getByRole('button', { name: 'Take Grace out of this project' }).click();
    expect(sockets.some((s) => !s.closed), 'only a second yes takes her out').toBe(true);
    await member.getByRole('button', { name: 'Take out', exact: true }).click();
    await expect.poll(() => sockets.every((s) => s.closed), soon).toBe(true);
    await expect(member).toHaveCount(1);
    await expect.poll(hears, soon).not.toMatch(/keel|boat/);
    await expect(grace.getByText('keel')).toHaveCount(0, soon);
    const herself = (await (await asks(a.token, '/people')).json()).people.find((p: { name: string }) => p.name === 'Grace').id;
    expect((await asks(a.token, '/teams/boat/people', { method: 'POST', body: JSON.stringify({ who: herself, may: 'orders' }) })).status).toBe(200);
    await looks();
    await list(ada).filter({ hasText: 'Grace' }).getByRole('link').click();
    const removes = ada.getByTestId('user').getByRole('button', { name: 'Remove' }), sheetOut = ada.getByRole('dialog', { name: 'Remove Grace?' });
    await removes.click();
    await sheetOut.getByRole('button', { name: 'Cancel' }).click();
    await removes.click();
    expect(sockets.some((s) => !s.closed), 'only a second yes removes her').toBe(true);
    await sheetOut.getByRole('button', { name: 'Remove', exact: true }).click();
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
    await tells(grace, 'Users');
    await expect(grace.getByTestId('me')).toHaveAccessibleName('Grace: your own pages');
    await expect(list(ada).filter({ hasText: 'Grace' })).toContainText('last here', soon);
    await expect(list(ada, 'Not here any more')).toHaveCount(0);

    // What was given to her has ended, so she has the project again only when somebody lets her in.
    const session = await grace.evaluate(() => localStorage.getItem('chepherd-token'));
    expect((await asks(session, '/teams/boat/people')).status).toBe(404);
    expect((await asks(a.token, '/teams/boat/people', { method: 'POST', body: JSON.stringify({ who: herself, may: 'orders' }) })).status).toBe(200);

    // Who has a session needs another link after they sign out, and reads that before.
    await grace.goto('about:blank');
    await grace.goto(address + '/app/?project=boat#/watch/agents');
    await expect(grace.locator('.xterm-rows')).toBeVisible(soon);
    await signsOut(grace);
    const sure = grace.getByRole('dialog', { name: 'Sign out here?' });
    await expect(sure).toContainText('You need a new link to come in again');
    await sure.getByRole('button', { name: 'Cancel' }).click();
    await expect(grace.getByTestId('me'), 'nothing has ended yet').toHaveAccessibleName('Grace: your own pages');
    await signsOut(grace);
    await sure.getByRole('button', { name: 'Sign out all the same' }).click();
    await expect(grace.locator('.login')).toBeVisible();
    await expect.poll(() => fetch(address + '/api/v1/sessions', { headers: { Authorization: 'Bearer ' + session } }).then((r) => r.status), soon).toBe(401);
  });

  test('a role, a group and a user made on the page hold in the program at once, and so does what is taken from them', async ({ browser }) => {
    const a = await agenity('local'), address = `http://127.0.0.1:${a.port}`;
    const asks = (token: string | null, path: string, init: RequestInit = {}) => fetch(address + '/api/v1' + path, { ...init, headers: { Authorization: 'Bearer ' + token } });
    expect((await asks(a.token, '/sessions', { method: 'POST', body: JSON.stringify({ name: 'keel', agent: 'sovereign-shell', team: 'boat', cwd: a.work }) })).status).toBe(201);
    const ada = await browserOf(browser, a.token), opens = (at: string) => ada.goto(`${address}/app/#/users/${at}`);
    await opens('roles');
    await ada.getByRole('button', { name: 'New role' }).click();
    await ada.getByTestId('new-role').getByLabel('Name', { exact: true }).fill('Tester');
    await ada.getByTestId('new-role').getByLabel('Begins as').selectOption('A copy of Viewer');
    await ada.getByTestId('new-role').getByRole('button', { name: 'Make it' }).click();
    await expect(ada.getByTestId('role')).toContainText('Nobody has it.');
    const tester = ada.url().split('/').pop();

    await opens('groups');
    await ada.getByRole('button', { name: 'New group' }).click();
    await ada.getByTestId('new-group').getByLabel('Name', { exact: true }).fill('Testers');
    await ada.getByTestId('new-group').getByRole('button', { name: 'Make it' }).click();
    const group = ada.getByTestId('group');
    await group.getByRole('button', { name: 'Give a role' }).click();
    await group.getByLabel('Role').selectOption('Tester');
    await group.getByRole('button', { name: 'Give', exact: true }).click();
    await expect(group.getByRole('button', { name: 'Take it away: Tester in boat' })).toBeVisible();
    const testers = ada.url().split('/').pop();

    await opens('users');
    await ada.getByRole('button', { name: 'New user' }).click();
    const makes = ada.getByTestId('new-user');
    await makes.getByLabel('Name', { exact: true }).fill('Grace');
    await makes.getByRole('button', { name: /^Take it away/ }).click(); // all that she has comes from the group
    await makes.getByRole('checkbox', { name: 'Testers' }).check();
    await makes.getByRole('button', { name: 'Make the link' }).click();
    const grace = await browserOf(browser);
    await grace.goto(await ada.getByTestId('people-link').getByRole('textbox').inputValue());
    await grace.getByRole('button', { name: 'Come in' }).click();
    await expect(grace.getByTestId('me')).toHaveAccessibleName('Grace: your own pages');
    const hers = await grace.evaluate(() => localStorage.getItem('chepherd-token')), herself = (await (await asks(hers, '/people')).json()).me.id;
    const can = async () => (await (await asks(hers, '/access')).json()).projects;
    expect(await can()).toEqual([{ name: 'boat', can: ['project.see', 'history.read', 'project.comment'] }]);
    expect((await asks(hers, '/sessions', { method: 'POST', body: JSON.stringify({ name: 'mast', agent: 'sovereign-shell', team: 'boat', cwd: a.work }) })).status).toBe(403);

    // One switch less, and everybody who has the role has it no more.
    await opens(`roles/${tester}`);
    await ada.getByTestId('roles').getByRole('switch', { name: 'Tester: Read the agents', exact: true }).click();
    await expect.poll(can, soon).toEqual([{ name: 'boat', can: ['project.see'] }]);
    await expect(ada.getByTestId('roles').getByRole('switch', { name: 'Tester: Comment', exact: true })).not.toBeChecked();

    // A role that somebody has ends with another one in its place.
    await ada.getByTestId('role').getByRole('button', { name: 'Remove' }).click();
    const ends = ada.getByRole('dialog', { name: 'Remove the role Tester?' });
    await ends.getByLabel('Which role do they get in its place?').selectOption('Builder');
    await ends.getByRole('button', { name: 'Remove', exact: true }).click();
    await expect(ends).toHaveCount(0);
    expect((await can())[0].can).toContain('work.order');

    // Whoever owns it alone cannot let go of it, and the page says so in the words of the program.
    const mine = (await (await asks(a.token, '/people')).json()).me.id;
    await opens(`users/${mine}`);
    await ada.getByTestId('user').getByRole('button', { name: 'Take it away: Owner in boat' }).click();
    await expect(ada.getByTestId('given').getByRole('alert')).toContainText('owner');
    await expect(ada.getByTestId('given')).toContainText('Owner in boat');

    await opens(`users/${herself}`);
    await expect(ada.getByTestId('given')).toContainText('Builder in boat, by the group Testers');
    await ada.getByTestId('user').getByRole('button', { name: 'Block' }).click();
    const blocks = ada.getByRole('dialog', { name: 'Block Grace?' });
    await blocks.getByLabel('How long?').selectOption('For a week');
    await blocks.getByRole('button', { name: 'Block', exact: true }).click();
    await expect(grace.getByTestId('closed').getByRole('alert')).toContainText('You are blocked in this Agenity until', soon);
    expect((await asks(hers, '/access')).status).toBe(403);
    await expect(ada.getByTestId('user').getByRole('status')).toContainText('until');
    await ada.getByTestId('user').getByRole('button', { name: 'Let back in' }).click();
    await expect(ada.getByTestId('user').getByRole('button', { name: 'Block' })).toBeVisible();
    await expect(grace.getByTestId('me'), 'her page opens by itself').toHaveAccessibleName('Grace: your own pages', soon);

    await opens(`groups/${testers}`);
    await group.getByRole('button', { name: 'Remove', exact: true }).click();
    await ada.getByRole('dialog', { name: /Testers/ }).getByRole('button', { name: 'Remove', exact: true }).click();
    await expect.poll(async () => (await (await asks(a.token, `/access/of?kind=person&who=${herself}`)).json()).projects, soon).toEqual([]);
  });

  test('a link works as long as who made it could make it, and the page says when there has to be a new one', async ({ browser }) => {
    const a = await agenity('local'), address = `http://127.0.0.1:${a.port}`;
    const asks = (token: string | null, path: string, init: RequestInit = {}) => fetch(address + '/api/v1' + path, { ...init, headers: { Authorization: 'Bearer ' + token } });
    const posts = async (token: string | null, path: string, body: object) => (await asks(token, path, { method: 'POST', body: JSON.stringify(body) })).json();
    expect((await asks(a.token, '/sessions', { method: 'POST', body: JSON.stringify({ name: 'keel', agent: 'sovereign-shell', team: 'boat', cwd: a.work }) })).status).toBe(201);
    const keeps = await posts(a.token, '/access/roles', { name: 'Keeps the users', can: ['users.change'] });
    const made = await posts(a.token, '/people', { name: 'Grace', grants: [{ role: keeps.id, scope: 'all' }] }), { token } = await posts(null, '/people/come-in', { code: made.code });

    // Grace may change the users and is in no project. Her link lets Paul in, until he has one.
    const grace = await browserOf(browser, token), ada = await browserOf(browser, a.token), user = ada.getByTestId('user');
    await grace.goto(address + '/app/#/users');
    await grace.getByRole('button', { name: 'New user' }).click();
    await grace.getByTestId('new-user').getByLabel('Name', { exact: true }).fill('Paul');
    await grace.getByTestId('new-user').getByRole('button', { name: 'Make the link' }).click();
    const hers = await grace.getByTestId('people-link').getByRole('textbox').inputValue(), paul = (await (await asks(a.token, '/people')).json()).people.find((one: any) => one.name === 'Paul').id;
    await ada.goto(`${address}/app/#/users/users/${paul}`);
    await expect(user).toContainText('A link for them waits until');
    await user.getByRole('button', { name: 'Give a role' }).click();
    await user.getByLabel('Role').selectOption('Builder');
    await user.getByRole('button', { name: 'Give', exact: true }).click();
    await expect(user.getByRole('status')).toContainText('The link from before no longer works. Send a new one.');
    await expect(grace.getByTestId('people-link'), 'nobody sends it on').toHaveCount(0, soon);
    const other = await browserOf(browser);
    await other.goto(hers);
    await other.getByRole('button', { name: 'Come in' }).click();
    await expect(other.getByTestId('come-in')).toContainText('This link does not work any more');
    await expect(other.getByTestId('me')).toHaveCount(0);

    await user.getByRole('button', { name: 'New link' }).click();
    const his = await ada.getByTestId('people-link').getByRole('textbox').inputValue();
    await expect(user.getByText('The link from before no longer works')).toHaveCount(0);
    await other.goto('about:blank');
    await other.goto(his);
    await other.getByRole('button', { name: 'Come in' }).click();
    await expect(other.getByTestId('me')).toHaveAccessibleName('Paul: your own pages');
  });

  test('a link of before, without a name, asks for one', async ({ browser }) => {
    const a = await agenity('local'), address = `http://127.0.0.1:${a.port}`, asAda = { Authorization: 'Bearer ' + a.token };
    await fetch(address + '/api/v1/people/me', { method: 'PATCH', headers: asAda, body: JSON.stringify({ name: 'Ada' }) });
    const made = await (await fetch(address + '/api/v1/people/links', { method: 'POST', headers: asAda, body: '{}' })).json();
    const grace = await browserOf(browser), comeIn = grace.getByRole('button', { name: 'Come in' }), name = grace.getByLabel('Your name, as the others see it');
    await grace.goto(`${address}/app/#come-in=${made.code}`);
    await comeIn.click();
    await expect(grace.getByRole('alert')).toHaveText('What is your name? The others see it.');
    await name.fill('ada');
    await comeIn.click();
    await expect(grace.getByRole('alert')).toContainText('name'); // somebody else has it, and the link is still good
    await name.fill('Grace');
    await comeIn.click();
    await expect(grace.getByTestId('me')).toHaveAccessibleName('Grace: your own pages');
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
    await go(page, 'Users');
    await expect(content(page)).toContainText('Nobody signs in here');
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
    await page.goto(api.url + '/app/?project=shop&more=1#/');
    const yes = page.getByTestId('whose-yes');
    await expect(yes).toContainText('Grace said yes to the plan on');
    api.sessions[0].plan.by = undefined; // it was the first person
    await expect(yes).toContainText('You said yes to the plan on', { timeout: 6000 });
  });

  test('nobody can do anything with the subscription of somebody else', async ({ page }) => {
    api.claude = [{ id: 'work', label: 'work' }, { id: 'home', label: 'home' }, { id: 'hers', label: 'hers', ended: true, agents: ['ben'] }];
    api.vault = [{ id: 'k1', label: 'My key', provider: 'openrouter' }, { id: 'k2', label: 'Her key', provider: 'openrouter', owner: 'Grace' }];
    api.owners = { hers: 'Grace' };
    api.rules = false;
    api.people = { ...api.people, people: [{ ...ada, me: false }, person('p-3', 'Tim', { me: true })] };
    await page.goto(api.url + '/app/');
    await tells(page, 'My accounts');
    for (const name of ['work', 'home', 'My key']) await expect(account(page, name)).toBeVisible();
    await expect(page.getByTestId('accounts').locator('[data-kind=models]').getByRole('listitem'), 'of Grace nothing is here').toHaveCount(3);
    await expect((await opensAccount(page, 'My key')).getByRole('button', { name: /^(Remove|Sign in)/ })).toHaveText(['Remove']);
    const work = await opensAccount(page, 'work');
    await expect(work.getByRole('button', { name: /^(Remove|Sign in)/ })).toHaveText(['Sign in again', 'Remove']);
    await expect(work.getByRole('combobox')).toHaveCount(1);
    await expect(work.getByText('Ada has chosen that for everybody here')).toBeVisible(); // it is her Agenity
    await expect(work.getByRole('checkbox')).toHaveCount(0);
    expect(await paleTexts(page, '[data-testid="me-accounts"]')).toEqual([]);
    // What is of Grace stands with its service, on the page Connectors.
    await go(page, 'Connectors');
    const entry = (service: string, name: string) => aside(page, service).getByRole('listitem').filter({ has: page.locator('b', { hasText: new RegExp(`^${name}$`) }) });
    for (const [id, service, name] of [['anthropic', 'Anthropic', 'hers'], ['openrouter', 'OpenRouter', 'Her key']]) {
      await opensConnector(page, id);
      await expect(entry(service, name)).toContainText('of Grace');
      await expect(entry(service, name).locator('button, select, input'), `there is nothing to press on ${name}`).toHaveCount(0);
    }
    await opensConnector(page, 'anthropic');
    await expect(entry('Anthropic', 'hers')).toContainText('Only the work that Grace has ordered runs on it.');
    expect(await paleTexts(page, '#content')).toEqual([]);

    // What somebody has left who was taken out, the first person takes away. Nobody else could.
    api.rules = true; api.left = ['hers'];
    await page.reload();
    await expect(entry('Anthropic', 'hers')).toContainText('Grace is not here any more');
    await expect(entry('Anthropic', 'hers').getByRole('button')).toHaveText(['Remove']);
    await tells(page, 'My accounts');
    await expect((await opensAccount(page, 'work')).getByRole('checkbox')).toHaveCount(1);
  });

  test('who is alone here reads nothing of other people at the subscriptions', async ({ page }) => {
    api.people = { how: 'alone', people: [ada], me: ada };
    api.claude = [{ id: 'work', label: 'work' }, { id: 'home', label: 'home' }];
    api.raci.shop = { team: 'shop', lead: 'lead', goal: 'A shop', who: [{ name: 'person' }, { name: 'lead', leads: true }], rows: [] };
    await page.goto(api.url + '/app/?project=shop&more=1#/');
    await expect(page.getByTestId('project-page')).toContainText('A shop');
    await expect(page.getByTestId('faces')).toHaveCount(0);
    await tells(page, 'Users');
    await expect(page.getByTestId('users')).toBeVisible();
    await expect(page.getByTestId('project-people')).toHaveCount(0);
    await tells(page, 'My accounts');
    await expect((await opensAccount(page, 'work')).getByRole('checkbox')).toHaveCount(1);
    await expect(page.getByTestId('me-accounts')).not.toContainText(/lend|lent|same person/);
  });

  // Who is in the project "shop" (docs/adr/0062), as the daemon says it to Ada.
  const LOOKS = ['project.see', 'history.read', 'project.comment'], ORDERS = [...LOOKS, 'work.order'], OWNS = [...ORDERS, 'project.change', 'people.change'];
  function together(people: any[], more: any = {}) {
    const mine = people.find((p) => p.id === ada.id)?.may ?? '', can = ({ looks: LOOKS, orders: ORDERS, owns: OWNS } as Record<string, string[]>)[mine] ?? LOOKS.slice(0, 2);
    api.inProject.shop = { may: mine, can, how: 'choose', asked: [], ...(can.includes('people.change') ? { others: [], looks: [], changes: [] } : {}), people: people.map((p) => ({ since: at(90), by: p.id === ada.id ? '' : 'Ada', you: p.id === ada.id, ...p })), ...more };
    api.rights = { shop: { may: mine, can, people: people.map((p) => ({ name: p.name, may: p.may, ...(p.id === ada.id ? { you: true } : {}) })) } };
    api.raci.shop = { team: 'shop', lead: 'lead', goal: 'A shop', who: [{ name: 'person' }, { name: 'lead', leads: true }], rows: [] };
  }
  const inShop = (page: Page) => page.getByTestId('project-people');
  const members = (page: Page) => inShop(page).getByRole('list', { name: 'People' }).getByRole('listitem');

  test('whoever owns a project lets somebody in, changes what they may do, and takes them out', async ({ page }) => {
    together([{ ...ada, may: 'owns' }], { others: [grace, person('p-3', 'Tim')] });
    await page.goto(api.url + '/app/?project=shop#/users');
    await expect(members(page)).toHaveText([/^\s*A\s*Ada\s*Owner · you · since .*Change\s*$/]);
    await page.getByRole('button', { name: 'Who can come in, and on what their work runs' }).click();
    await expect(page.getByRole('dialog')).toHaveText(/Each piece of work runs on a subscription of whoever has ordered it\./);
    await expect(page.getByRole('dialog'), 'there is somebody who can come in').not.toContainText('Everybody who uses this Agenity');
    await page.keyboard.press('Escape');
    await inShop(page).getByRole('button', { name: 'Let somebody in' }).click();
    await inShop(page).getByLabel('Who?').selectOption('Grace');
    await expect(inShop(page).getByRole('radio', { name: 'Builder' })).toBeChecked();
    await expect(inShop(page).getByRole('radio', { name: 'Builder' })).toHaveAccessibleDescription(/It runs on their own subscriptions/);
    await inShop(page).getByRole('radio', { name: 'Viewer' }).check();
    expect(await paleTexts(page, '[data-testid="project-people"]')).toEqual([]);
    await inShop(page).getByRole('button', { name: 'Let in' }).click();
    await expect(inShop(page).getByRole('status')).toHaveText('Grace is in.');
    await expect(members(page).nth(1)).toHaveText(/^\s*G\s*Grace\s*Viewer · let in by Ada on .*Change\s*$/);

    const row = members(page).filter({ hasText: 'Grace' });
    await row.getByRole('button', { name: 'Change what Grace may do here' }).click();
    await expect(row.getByRole('radio', { name: 'Viewer' })).toBeChecked();
    await expect(row.getByRole('button', { name: 'Save' }), 'nothing is another one yet').toBeDisabled();
    await row.getByRole('radio', { name: 'Builder' }).check();
    expect(api.aboutPeople, 'to choose is not to save').toHaveLength(1);
    await row.getByRole('button', { name: 'Save' }).click();
    await expect(inShop(page).getByRole('status')).toHaveText('Grace: builder.');
    await expect(row).toContainText('Builder');

    await row.getByRole('button', { name: 'Change what Grace may do here' }).click();
    await row.getByRole('button', { name: 'Take Grace out of this project' }).click();
    await expect(row).toContainText('What they have open here ends at once.');
    await expect(row.getByRole('group', { name: /What they have open here ends at once/ }), 'the keyboard is at the question').toBeFocused();
    await row.getByRole('button', { name: 'Cancel' }).click();
    await expect(inShop(page).getByRole('heading', { name: 'In shop' })).toBeFocused();
    expect(api.aboutPeople).toHaveLength(2);
    await row.getByRole('button', { name: 'Change what Grace may do here' }).click();
    await row.getByRole('button', { name: 'Take Grace out of this project' }).click();
    await row.getByRole('button', { name: 'Take out', exact: true }).click();
    await expect(inShop(page).getByRole('status')).toHaveText('Grace is not in this project any more.');
    await expect(members(page)).toHaveCount(1);
    expect(api.aboutPeople).toEqual([['POST', 'shop', 'people', { who: 'p-2', may: 'looks' }], ['POST', 'shop', 'people', { who: 'p-2', may: 'orders' }], ['DELETE', 'shop', 'people', 'who=p-2']]);

    // What the daemon does not do, it says, and what they had chosen stays.
    api.inProjectNo = 'A project needs an owner. Make somebody else the owner first.';
    await members(page).getByRole('button', { name: 'Change what Ada may do here' }).click();
    await members(page).getByRole('button', { name: 'Leave this project' }).click();
    await members(page).getByRole('button', { name: 'Leave this project' }).click();
    await expect(inShop(page).getByRole('alert')).toHaveText(api.inProjectNo);
  });

  test('where a company signs people in, an address is let in and comes later', async ({ page }) => {
    together([{ ...ada, may: 'owns' }], { how: 'address' });
    await page.goto(api.url + '/app/?project=shop#/users');
    await inShop(page).getByRole('button', { name: 'Let somebody in' }).click();
    await inShop(page).getByLabel('Their address').fill('tim@example.org');
    await inShop(page).getByRole('button', { name: 'Let in' }).click();
    await expect(inShop(page).getByRole('status')).toHaveText('tim@example.org is in as soon as they sign in here.');
    await expect(members(page).nth(1)).toHaveText(/tim@example\.org\s*Builder · comes in when they sign in here\s+Take back/);
    await inShop(page).getByRole('button', { name: 'Do not let tim@example.org in' }).click();
    await expect(members(page)).toHaveCount(1);
    expect(api.aboutPeople).toEqual([['POST', 'shop', 'people', { mail: 'tim@example.org', may: 'orders' }], ['DELETE', 'shop', 'people', 'mail=tim%40example.org']]);
  });

  test('who came, went and looked into it stands there for the owner', async ({ page }) => {
    const did = (minutes: number, why: string, name: string, more: object = {}) => ({ name, who: '', person: '', mail: '', was: '', now: '', by: '', why, at: at(minutes), ...more });
    together([{ ...ada, may: 'owns' }], {
      looks: [{ name: 'Tim', person: 'p-3', why: 'The bill is too high', at: at(1), until: at(-59) }],
      changes: [did(90, 'begun', 'Ada', { now: 'owns' }), did(60, 'given', 'Grace', { who: 'Ada', now: 'looks' }), did(50, 'given', 'Grace', { who: 'Ada', was: 'looks', now: 'orders' }), did(40, 'taken', 'Grace', { who: 'Ada', was: 'orders' })],
    });
    await page.goto(api.url + '/app/?project=shop#/users');
    await inShop(page).getByRole('button', { name: /Who came, went and looked in/ }).click();
    await expect(inShop(page).getByRole('list', { name: 'Who came, went and looked in' }).getByRole('listitem')).toHaveText([
      /Tim looks into it for a while: The bill is too high/, /Ada takes Grace out/, /Ada changes what Grace may do: builder/, /Ada lets Grace in: viewer/, /Ada began the project/]);
  });

  test('who only looks has nobody to change, comments in the team room and can leave', async ({ page }) => {
    together([{ ...ada, may: 'looks' }, { ...grace, may: 'owns' }]);
    await page.goto(api.url + '/app/?project=shop#/users');
    await expect(members(page)).toHaveText([/Ada.*Leave this project/, /Grace.*Owner/]);
    await expect(inShop(page).getByRole('button', { name: /Change|Let somebody in/ })).toHaveCount(0);
    await page.goto(api.url + '/app/#/talk');
    const says = page.getByTestId('only-looks');
    await expect(says).toContainText('You look and comment here.');
    await expect(page.getByRole('textbox', { name: /lead/i }), 'the agent gets no work from them').toHaveCount(0);
    expect(await paleTexts(page, '[data-testid="only-looks"]')).toEqual([]);
    await says.getByRole('button', { name: 'Write a comment' }).click();
    const box = page.getByRole('textbox', { name: 'A comment in this project' });
    await expect(page.getByTestId('goes-to')).toHaveText('Everybody in the project reads it. It gives the agents no work.');
    await box.fill('The red is too red.');
    await box.press('Enter');
    await expect.poll(() => api.sent.map((m) => m.body)).toEqual(['The red is too red.']);
  });

  test('the work of somebody else is taken over with one press', async ({ page }) => {
    together([{ ...ada, may: 'orders' }, { ...grace, may: 'owns' }]);
    api.sessions = [{ ...api.sessions[0], works_for: 'Grace' }];
    await page.goto(api.url + '/app/#/talk');
    const offer = page.getByTestId('take-over');
    await expect(offer).toContainText('Tech Lead works for Grace, on what Grace has connected.');
    await expect(page.getByRole('textbox', { name: /lead/i })).toHaveCount(0);
    api.inProjectNo = 'Connect a subscription of your own first, under More, Accounts. The work goes on with that.';
    await offer.getByRole('button', { name: 'Take the work over' }).click();
    await expect(offer.getByRole('alert')).toHaveText(api.inProjectNo);
    api.inProjectNo = '';
    await offer.getByRole('button', { name: 'Take the work over' }).click();
    await expect(page.getByRole('textbox', { name: /lead/i })).toBeVisible();
    expect(api.aboutPeople.at(-1)).toEqual(['POST', 'lead', 'take-over', undefined]);

    // In the team room the agents that did not get it say why.
    api.refused = [{ agent: 'lead', says: 'lead works for Grace, on what Grace has connected.', take_over: true }];
    await show(page, 'Team room');
    const box = page.getByRole('textbox', { name: 'Message to the team' });
    await box.fill('Sell socks.');
    await box.press('Enter');
    await offer.getByRole('button', { name: 'Take the work over' }).click();
    await expect(offer).toContainText('It goes on with your subscription now.');
  });

  test('work that is for everybody, and has no subscription, is taken over too', async ({ page }) => {
    together([{ ...ada, may: 'orders' }, { ...grace, may: 'owns' }]);
    api.sessions = [{ ...api.sessions[0], works_for_all: true }];
    await page.goto(api.url + '/app/#/talk');
    const offer = page.getByTestId('take-over');
    await expect(offer).toContainText('Tech Lead works for everybody who orders work here, so it runs on no subscription of a single person.');
    await expect(page.getByRole('textbox', { name: /lead/i })).toHaveCount(0);
    await offer.getByRole('button', { name: 'Take the work over' }).click();
    await expect(page.getByRole('textbox', { name: /lead/i })).toBeVisible();
  });

  test('faces say who is in a project and lead to the people', async ({ page }) => {
    const many = ['Tim', 'Eve', 'Max', 'Zoe', 'Ina'].map((name, i) => ({ ...person(`p-${i + 3}`, name), may: 'looks' }));
    together([{ ...ada, may: 'owns' }, { ...grace, may: 'orders' }, ...many]);
    api.rights!.boat = { may: 'looks', can: LOOKS, people: [{ name: 'Grace', may: 'owns' }, { name: 'Ada', may: 'looks', you: true }] };
    await page.goto(api.url + '/app/?project=shop#/');
    const faces = page.getByTestId('home-page').getByTestId('faces');
    await expect(faces).toHaveAccessibleName('In this project: you, Grace, Tim, Eve, Max, Zoe, and Ina');
    await expect(faces).toHaveText(/A\s*G\s*T\s*E\s*\+3/);
    expect(await paleTexts(page, '[data-testid="faces"]')).toEqual([]);
    await faces.click();
    await expect(inShop(page).getByRole('heading', { name: 'In shop' })).toBeVisible();
    await expect(members(page)).toHaveCount(7);
    // With no project chosen everybody stands there who uses this Agenity.
    await ofProject(page);
    await expect(list(page)).toHaveText([/Ada/, /Grace/]);
    // A project into which somebody has let them stands in the list, also while no agent works in it.
    await page.goto(api.url + '/app/#/projects');
    const projects = page.getByRole('list', { name: 'Projects', exact: true }).getByRole('listitem');
    await expect(projects).toHaveText([/shop.*\+3/, /boat.*0 agents.*G\s*A/, /^\s*Who waits for whom/, /^\s*Projects with others/]);
    await expect(page.getByTestId('elsewhere')).toHaveCount(0);
  });

  test('the first person reads that there are other projects, and looks into one with a reason', async ({ page }) => {
    together([{ ...ada, may: 'owns' }]);
    api.elsewhere = [{ name: 'boat', owners: ['Grace'] }, { name: 'plane', owners: [], pass_on: true }];
    await page.goto(api.url + '/app/#/projects');
    const theirs = page.getByTestId('elsewhere').getByRole('listitem');
    await expect(theirs).toHaveText([/boat\s*Owned by Grace\s+Look into it/, /plane\s*Nobody owns it\s+Look into it\s+Choose an owner/]);
    expect(await paleTexts(page, '[data-testid="elsewhere"]')).toEqual([]);
    api.inProject.plane = { people: [], asked: [] };
    await theirs.nth(1).getByRole('button', { name: 'Choose an owner for plane' }).click();
    await theirs.nth(1).getByLabel('Who?').selectOption('Grace');
    await theirs.nth(1).getByRole('button', { name: 'Make them the owner' }).click();
    await expect.poll(() => api.aboutPeople).toEqual([['POST', 'plane', 'people', { who: 'p-2', may: 'owns' }]]);

    await theirs.nth(0).getByRole('button', { name: 'Look into boat' }).click();
    await theirs.nth(0).getByLabel('Why?').fill('The bill is too high');
    await theirs.nth(0).getByRole('button', { name: 'Look into it', exact: true }).last().click();
    await expect(page.getByTestId('home-page')).toContainText('You look into this project for a while. Its owners know that.');
    expect(page.url()).toContain('project=boat');
    await page.waitForTimeout(1500); // the daemon has said by then that nobody works there
    expect(page.url(), 'and the page stays with it').toContain('project=boat');
    expect(api.aboutPeople.at(-1)).toEqual(['POST', 'boat', 'open', { why: 'The bill is too high' }]);
  });

  test('a project that nobody owns any more stands on the page of the people, and gets an owner there', async ({ page }) => {
    together([{ ...ada, may: 'owns' }]);
    api.elsewhere = [{ name: 'boat', owners: ['Grace'] }, { name: 'plane', owners: [], pass_on: true }];
    api.inProject.plane = { people: [], asked: [] };
    await page.goto(api.url + '/app/#/people');
    const nobodys = page.getByTestId('nobodys'), one = nobodys.getByRole('listitem');
    await expect(nobodys.getByRole('heading')).toHaveText('Nobody owns these projects any more');
    await expect(one).toHaveText([/^\s*plane\s*Choose an owner\s*$/]);
    expect(await paleTexts(page, '[data-testid="nobodys"]')).toEqual([]);
    await one.getByRole('button', { name: 'Choose an owner for plane' }).focus();
    await page.keyboard.press('Enter');
    await one.getByLabel('Who?').selectOption('Grace');
    api.elsewhere = [{ name: 'boat', owners: ['Grace'] }, { name: 'plane', owners: ['Grace'] }];
    await one.getByRole('button', { name: 'Make them the owner' }).press('Enter');
    await expect.poll(() => api.aboutPeople).toEqual([['POST', 'plane', 'people', { who: 'p-2', may: 'owns' }]]);
    await expect(nobodys).toHaveCount(0);
  });

  test('Team says what is mine and how full it is, and of the others only whose it is', async ({ page }) => {
    api.claude = [{ id: 'hers', label: 'hers', week: { used: 91 }, agents: ['ben'] }, { id: 'spare', label: 'spare' }];
    api.owners = { hers: 'Grace', spare: 'Grace' };
    await page.goto(api.url + '/app/#/team/agents');
    const means = page.getByRole('region', { name: 'Subscriptions', exact: true });
    await expect(means).toContainText('You have connected none.');
    const others = means.getByRole('list', { name: 'Subscriptions of the others' }).getByRole('listitem');
    await expect(others).toHaveText([/^\s*hers\s*Connected by Grace\s*$/, /^\s*spare\s*Connected by Grace\s*$/]);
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
    await signsOut(page);
    await expect(page.locator('.login')).toBeVisible();
    await expect(page.getByText('Did somebody let you in? Then ask them for a new link.')).toBeVisible();
    expect(page.url()).toBe(api.url + '/app/?project=shop#/');
    api.people = { ...api.people, people: [{ ...ada, me: false }, { ...grace, me: true }], me: grace };
    await page.getByRole('textbox', { name: 'Sign-in token' }).fill('x');
    await page.getByRole('button', { name: 'Enter' }).click();
    await expect(page.locator('[data-place="home"]')).toBeVisible();
    await expect(page.getByTestId('me')).toHaveAccessibleName(/Grace/);
  });

  test('one more agent runs on mine, and never on hers', async ({ page }) => {
    api.sessions[0] = { ...api.sessions[0], repo_url: 'https://git.example/shop.git', cwd: '/work/shop' };
    api.claude = [{ id: 'hers', label: 'hers' }, { id: 'home', label: 'home' }, { id: 'work', label: 'work' }];
    api.owners = { hers: 'Grace' };
    await page.goto(api.url + '/app/#/watch/agents');
    await addAgent(page, 'shop');
    await sheet(page).getByRole('button', { name: 'Change the program and the model' }).click();
    const accounts = sheet(page).getByLabel('Account for this agent').locator('option');
    await expect(accounts.filter({ hasText: 'work' })).toHaveCount(1);
    await expect(accounts.filter({ hasText: 'hers' })).toHaveCount(0);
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
    const card = (n: number) => page.locator(`[data-ticket="${n}"]`);
    await page.goto(api.url + '/app/#/board');
    await expect(card(1)).toContainText('Waits for you');
    await expect(card(2)).not.toContainText('Waits for you'); // in the whole backlog neither
    await tab(page, 'Sprint').click();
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

  test('the profile says who one is once, in which projects, and makes the link for another device', async ({ page }) => {
    together([{ ...ada, may: 'owns' }, { ...grace, may: 'orders' }]);
    await page.goto(api.url + '/app/');
    await tells(page, 'Profile');
    await expect(content(page).getByText('ada@example.org')).toHaveCount(1);
    await expect(content(page)).toContainText('This Agenity is yours');
    await expect(content(page).getByRole('list', { name: 'My projects' }).getByRole('listitem')).toHaveText([/^\s*shop\s*Owner\s*$/]);
    await content(page).getByRole('button', { name: 'Sign in on another device' }).click();
    await expect(page.getByTestId('people-link').getByRole('textbox')).toHaveValue(/#/);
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
    await tells(page, 'Profile');
    const here = list(page, 'Where you are signed in');
    await expect(here).toHaveText([/^\s*Chrome on Windows.*with a link that Ada has made\s+Sign out there\s*$/, /^\s*Firefox on Linux\s*This is the one that you use now · Came in on [^·]*$/]);
    await here.first().getByRole('button', { name: 'Sign out in Chrome on Windows' }).click();
    await expect(here).toHaveCount(1);
    await expect(line).toHaveCount(0);
    api.people.browsers.unshift(b('three', 'Safari on an iPhone', { new: true, since: at(1) }));
    await page.reload();
    await expect(line).not.toContainText('with a link');
    await go(page, 'Board');
    await line.getByRole('link', { name: 'in your profile' }).click();
    await expect(here).toHaveCount(2);
    await line.getByRole('button', { name: 'It was me' }).click();
    await expect(line).toHaveCount(0);
  });

  test('Agenity says to somebody without a subscription what they need', async ({ page }) => {
    api.itself = { state: 'off', why: 'I answer you on a subscription of your own, and none is connected that I can use. Connect one under your picture, My accounts, and I answer what you have written.' };
    await page.goto(api.url + '/app/#/talk');
    await (await agentsList(page)).getByRole('link', { name: /Agenity.*cannot answer now/ }).click();
    await expect(page.getByTestId('conversation').getByRole('status')).toContainText('Connect one under your picture, My accounts');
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
    await tells(page, 'Users');
    await expect(list(page)).toHaveText([/Ada \(you\).*ada@example\.org.*Owner/, /Grace.*last here/]);
    await list(page).filter({ hasText: 'Grace' }).getByRole('link').click();
    await expect(page.getByText('The name and the address come from your sign-in.')).toBeVisible();
    await expect(page.getByRole('button', { name: /link|another device/i })).toHaveCount(0);
    await expect(page.getByLabel('Your name')).toHaveCount(0);
    expect(await paleTexts(page, '#content')).toEqual([]);
    expect(await paleTexts(page, '[data-testid="found-line"]')).toEqual([]);
    await found.getByRole('button', { name: 'I have read it' }).click();
    await expect(found).toHaveCount(0);
    await page.reload();
    await expect(content(page).getByRole('heading', { name: 'Users', level: 1 })).toBeVisible();
    await expect(found).toHaveCount(0);
  });

  for (const [width, theme] of [[1360, 'light'], [1360, 'dark'], [390, 'light'], [390, 'dark']] as const) {
    test(`who removes somebody says what stays of their connections, ${width} wide, ${theme}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height: 900 });
      await page.addInitScript((t) => localStorage.setItem('chepherd-theme', t), theme);
      api.gitOf = { 'p-2': [
        { id: 'app:https://github.com#agenity-acme-x1y2z', name: 'acme at github.com', app: true, organization: true, projects: ['shop', 'blog'], keep: true },
        { id: 'github-grace', name: 'grace at github.com', projects: [], keep: false },
      ] };
      await page.goto(api.url + '/app/');
      await tells(page, 'Users');
      await list(page).filter({ hasText: 'Grace' }).getByRole('link').click();
      await page.getByTestId('user').getByRole('button', { name: 'Remove' }).click();
      const hers = page.getByRole('dialog', { name: 'Remove Grace?' });
      await expect(hers).toContainText('What Grace connected at a Git server goes too, but for what you keep. What you keep is yours then.');
      const acme = hers.getByRole('checkbox', { name: /Keep acme at github\.com/ }), own = hers.getByRole('checkbox', { name: /Keep grace at github\.com/ });
      await expect(acme).toBeChecked();
      await expect(own).not.toBeChecked();
      await expect(hers).toContainText('Projects work with it: shop, blog.');
      await expect(hers).toContainText('No project works with it.');
      expect(await paleTexts(page, '[data-testid="user-out"]')).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      for (const line of await hers.locator('label').all()) expect((await line.boundingBox())!.height).toBeGreaterThanOrEqual(43.5);
      await page.screenshot({ path: info.outputPath(`people-out-${width}-${theme}.png`) });
      await acme.focus();
      await page.keyboard.press('Space');
      await own.check();
      await page.waitForTimeout(5500); // the list is read again meanwhile, and what is ticked stays
      await hers.getByRole('button', { name: 'Remove', exact: true }).click();
      await expect.poll(() => api.tookOut).toEqual({ id: 'p-2', owners: {}, git: { 'app:https://github.com#agenity-acme-x1y2z': 'away', 'github-grace': 'keep' } });
      await expect(list(page)).toHaveCount(1);
    });
  }

  test('nobody is removed unseen when Agenity cannot say what is theirs', async ({ page }) => {
    api.gitOf = null;
    await page.goto(api.url + '/app/');
    await tells(page, 'Users');
    await list(page).filter({ hasText: 'Grace' }).getByRole('link').click();
    await page.getByTestId('user').getByRole('button', { name: 'Remove' }).click();
    const out = page.getByRole('dialog', { name: 'Remove Grace?' });
    await expect(out.getByRole('alert')).toContainText('No answer about Grace');
    await expect(out.getByRole('button', { name: 'Remove', exact: true })).toBeDisabled();
    expect(api.tookOut).toBeNull();
  });

  test.describe('on a phone', () => {
    test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
    test('the closed door, the subscriptions and the people of a project fit', async ({ page }) => {
      const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
      const long = 'grace.with.a.long.address@example.org';
      api.claude = [{ id: 'work', label: 'work' }, { id: 'mine', label: long }];
      api.owners = { work: 'Grace' };
      together([{ ...ada, may: 'owns' }, { id: 'p-9', name: 'Grace with quite a long name that she wants the others to see', may: 'orders' }], { others: [grace], asked: [{ mail: long, may: 'looks', since: at(9), by: 'Ada' }] });
      api.raci.shop = { team: 'shop', lead: 'lead', goal: 'A shop', who: [{ name: 'person' }, { name: 'lead', leads: true }], rows: [] };
      await page.goto(api.url + '/app/#/state');
      expect((await page.getByTestId('faces').boundingBox())!.height).toBeGreaterThanOrEqual(44);
      expect(await fits()).toBe(true);
      await page.getByTestId('faces').click();
      const people = page.getByTestId('project-people');
      await expect(people.getByRole('listitem')).toHaveCount(3);
      expect(await fits()).toBe(true);
      await people.getByRole('button', { name: 'Change what Ada may do here' }).click();
      for (const what of [...await people.getByRole('button').all(), ...await people.locator('label').all()]) expect((await what.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      expect(await fits()).toBe(true);
      await tells(page, 'My accounts');
      await expect(account(page, long)).toBeVisible();
      expect(await fits()).toBe(true);
      await opensAccount(page, long);
      expect(await fits()).toBe(true);
      api.closed = { error: NOBODY, out: false };
      await page.reload();
      await expect(page.getByTestId('closed')).toBeVisible();
      expect(await fits()).toBe(true);
    });

    test('the list of people fits', async ({ page }) => {
      api.people.people = [ada, person('p-2', 'Grace with quite a long name that she wants the others to see', { mail: 'grace.with.a.long.address@example.org' })];
      await page.goto(api.url + '/app/');
      await tells(page, 'Users');
      await expect(list(page)).toHaveCount(2);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      for (const one of await list(page).getByRole('link').all()) expect((await one.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    });
  });
});
