// The page Users (docs/adr/0076): users, their groups and their roles, with a stand-in for the daemon. What the daemon refuses is proven there.
import { test, expect, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { chooses, content, tab, tooSmall, writes } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import type { Grant } from './stand-in/users';

const SINCE = '2026-12-01T09:00:00Z';
const person = (id: string, name: string, more: object = {}) => ({ id, name, mail: `${name.toLowerCase()}@example.org`, shown: name, first: false, me: false, out: false, seen: new Date().toISOString(), since: SINCE, ...more });
const given = (id: string, who: string, role: string, project = '', more: object = {}) => ({ id, kind: 'person', who, role, scope: project ? 'project' : 'all', ...(project && { project }), since: SINCE, by: 'Ada', ...more }) as Grant;
const OWNS = ['project.see', 'history.read', 'project.comment', 'work.order', 'project.change', 'people.change'];
const ada = person('p-1', 'Ada', { first: true, me: true }), grace = person('p-2', 'Grace'), tim = person('p-3', 'Tim'), eve = person('p-4', 'Eve');

let api: StandIn, errors: string[];
test.beforeEach(async ({ page }) => {
  errors = [];
  api = await standIn();
  api.sessions = [agent('lead', { team: 'shop' }), agent('sails', { team: 'boat' })];
  api.people = { how: 'link', me: ada, people: [ada, grace, tim, eve], links: [], address: '', found: false, token: true, lets_in: true };
  api.rights = Object.fromEntries(['shop', 'boat'].map((name) => [name, { may: 'owns', can: OWNS, people: [{ name: 'Ada', may: 'owns', you: true }] }]));
  Object.assign(api.of.users, {
    grants: [given('g1', 'p-1', 'owns', 'shop'), given('g2', 'p-2', 'orders', 'shop'), given('g3', 'p-2', 'looks', 'boat', { until: '2030-01-31T20:59:00Z' }), given('g4', 'p-3', 'owns', 'boat'), given('g5', 'group-a', 'looks', 'shop', { kind: 'group' })],
    groups: [{ id: 'group-a', name: 'Testers', source: 'here', members: ['p-3'] }, { id: 'group-b', name: 'platform', source: 'sign-in', members: ['p-2'] }, { id: 'group-c', name: 'quality', source: 'sign-in', away: true, members: [] }],
    devices: { 'p-2': [{ what: 'Firefox on Linux', since: SINCE, seen: new Date().toISOString() }, { phone: true, since: SINCE }] },
  });
  page.on('pageerror', (e) => errors.push(e.message));
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
});
test.afterEach(async () => { await api.close(); expect(errors, 'errors on the page').toEqual([]); });

const open = (page: Page, at = '') => page.goto(`${api.url}/app/#/users${at}`);
const rows = (page: Page) => page.getByRole('list', { name: 'Users', exact: true }).getByRole('listitem');
const user = (page: Page) => page.getByTestId('user'), told = () => api.of.users.told, last = () => told().at(-1);
const comes = (page: Page, right: string) => page.getByTestId('comes').locator('dl > div').filter({ has: page.locator('dt', { hasText: new RegExp(`^${right}$`) }) }).locator('dd');

test('the list says who is here and what they may most, and a role chosen in the filter sifts it', async ({ page }) => {
  await open(page);
  await expect(rows(page)).toHaveText([/Ada \(you\).*Owner/, /Grace.*Builder\s*\+1/, /Tim.*Owner\s*\+1/, /Eve.*nothing given yet/]);
  await chooses(page, 'Role', 'Builder');
  await expect(rows(page)).toHaveText([/Grace/]);
  expect(page.url()).toContain('role=orders');
  await page.goto(`${api.url}/app/?state=none#/users`);
  await expect(rows(page)).toHaveText([/Eve/]);
  await page.goto(`${api.url}/app/#/users`);
  await writes(page, 'testers');
  await expect(rows(page), 'also by the name of a group').toHaveText([/Tim/]);
  await writes(page, 'nobody has this');
  await expect(content(page).getByText('Nobody fits the filter')).toBeVisible();
});

test('a right is changed where it stands, holds at once, and what comes out of it says so', async ({ page }) => {
  await open(page);
  await rows(page).filter({ hasText: 'Grace' }).getByRole('link').click();
  expect(page.url()).toContain('#/users/users/p-2');
  await expect(page.getByTestId('devices').getByRole('listitem')).toHaveText([/Firefox on Linux/, /Phone/]);
  await expect(comes(page, 'Order work')).toHaveText(/^\s*shop\s*$/);
  await expect(comes(page, 'Read the agents')).toHaveText('all projects');
  await expect(comes(page, 'Say who is in it')).toHaveText('nowhere');
  await expect(comes(page, 'Change users')).toHaveText('no');

  const given = page.getByTestId('given'), role = given.getByLabel('Role'), where = given.getByLabel('Where');
  await expect(where.nth(0)).toHaveValue('boat');
  await expect(where.nth(1)).toHaveValue('shop');
  await role.nth(1).selectOption('Owner');
  await expect.poll(last).toEqual(['POST', '/access/grants', { kind: 'person', who: 'p-2', role: 'owns', scope: 'project', project: 'shop', instead: 'g2' }]);
  await expect(comes(page, 'Say who is in it')).toHaveText(/^\s*shop\s*$/);
  // Another end is a day, the last moment of it.
  await given.getByLabel('Until when').nth(1).focus();
  await given.getByLabel('Until when').nth(1).selectOption('For a week');
  await expect.poll(() => last()[2].until).toMatch(/T\d\d:59:00\.000Z$/);
  await expect(given.getByLabel('Until when').nth(1).locator('option:checked')).toHaveText(/^Until \d+ \w+|^Until \w+ \d+/);
  await expect(given.getByLabel('Until when').nth(1), 'the keyboard is where it was').toBeFocused();

  // What is not taken stays as it was, and the page says why.
  api.of.users.no = 'Nobody gives a right that they do not have themselves.';
  await where.nth(0).selectOption('All projects');
  await expect(page.getByRole('alert')).toHaveText('Nobody gives a right that they do not have themselves.');
  await expect(where.nth(0)).toHaveValue('boat');

  await given.getByRole('button', { name: 'Another right' }).click();
  await expect(given.getByLabel('Role')).toHaveCount(3);
  const count = told().length;
  await given.getByLabel('Role').last().selectOption('Viewer');
  await given.getByLabel('Where').last().selectOption('All projects');
  expect(told().length, 'to choose is not to give').toBe(count);
  await given.getByRole('button', { name: 'Give', exact: true }).click();
  await expect.poll(last).toEqual(['POST', '/access/grants', { kind: 'person', who: 'p-2', role: 'looks', scope: 'all', project: '' }]);
  await given.getByRole('button', { name: /^Take it away: Viewer in all projects/ }).click();
  await expect.poll(() => last()[0]).toBe('DELETE');
  await expect(given.getByLabel('Role')).toHaveCount(2);
});

test('a new user comes in by a link of their own, with all that they begin with', async ({ page }) => {
  await open(page);
  await page.getByRole('button', { name: 'New user' }).click();
  const sheet = page.getByRole('dialog', { name: 'New user' }), makes = sheet.getByRole('button', { name: 'Make the link' });
  await expect(makes).toBeDisabled();
  await sheet.getByLabel('Name', { exact: true }).fill('Zoe');
  await sheet.getByLabel('E-mail').fill('zoe@example.org');
  await expect(sheet.getByLabel('Role'), 'of two projects none is meant by itself').toHaveCount(0);
  await sheet.getByRole('button', { name: 'Give a role' }).click();
  await sheet.getByLabel('Role').selectOption('Viewer');
  await sheet.getByLabel('Where').selectOption('shop');
  await sheet.getByRole('checkbox', { name: 'Testers' }).check();
  await expect(sheet.getByRole('checkbox'), 'nobody is put into a group of the sign-in').toHaveCount(1);
  await makes.click();
  await expect.poll(last).toEqual(['POST', '/people', { name: 'Zoe', mail: 'zoe@example.org', grants: [{ role: 'looks', scope: 'project', project: 'shop' }], groups: ['group-a'] }]);
  await expect(sheet).toHaveCount(0);
  await expect(page.getByTestId('people-link')).toContainText('Send this to Zoe');
  await expect(page.getByTestId('people-link').getByRole('textbox')).toHaveValue(/#welcome=opens-once$/);
  await expect(rows(page).filter({ hasText: 'Zoe' })).toContainText('has not signed in yet');
  await expect(user(page)).toContainText('All of this holds as soon as they use their link.');
  // Somebody uses it, and it goes from the page by itself.
  api.people.links = [];
  api.people.people = api.people.people.map((p: any) => (p.name === 'Zoe' ? { ...p, out: false, awaited: false } : p));
  await expect(page.getByTestId('people-link')).toHaveCount(0, { timeout: 15_000 });
});

test('somebody who has not come yet needs a new link once the one from before lets nobody in', async ({ page }) => {
  const paul = person('p-5', 'Paul', { out: true, awaited: true, seen: undefined }), until = new Date(Date.now() + 3_600_000).toISOString(), over = 'The link from before no longer works. Send a new one.';
  const link = { id: 'l-1', for: 'p-5', until };
  Object.assign(api.people, { people: [...api.people.people, paul], links: [link] });
  api.of.users.groups[0].members.push('p-5');
  await open(page, '/users/p-5');
  await expect(user(page)).toContainText('A link for them waits until');
  await expect(user(page)).not.toContainText(over);

  api.people = { ...api.people, links: [{ ...link, stale: true }] };
  await expect(user(page).getByRole('status')).toContainText(over, { timeout: 15_000 });
  await expect(user(page)).not.toContainText('A link for them waits until');
  await expect(user(page).getByRole('button', { name: 'New link' }), 'one button for it').toHaveCount(1);
  expect(await paleTexts(page, '[data-testid="user"]')).toEqual([]);
  await open(page, '/groups/group-a');
  await expect(page.getByTestId('group').getByRole('listitem').filter({ hasText: 'Paul' })).toContainText(over);

  // Who can make no link is not asked for one.
  api.people = { ...api.people, lets_in: false };
  await page.goto(`${api.url}/app/?state=all#/users/users/p-5`);
  await expect(user(page).getByLabel('Name')).toHaveValue('Paul');
  await expect(user(page)).not.toContainText(over);
});

test('what somebody gives to a group that they are in does not count for themselves, and the page says so', async ({ page }) => {
  api.of.users.groups[0].members.push('p-1');
  api.of.users.grants.push(given('g6', 'group-a', 'orders', 'boat', { kind: 'group' }));
  await open(page, '/groups/group-a');
  await expect(page.getByTestId('given')).toContainText('You gave it, so it does not count for you.');
  await open(page, '/users/p-1');
  await expect(page.getByTestId('given')).toContainText('Owner in shop');
  await expect(page.getByTestId('given')).not.toContainText('by the group');
  await open(page, '/users/p-3');
  await expect(page.getByTestId('given')).toContainText('Builder in boat, by the group Testers');
});

test('where a company signs people in, an address is prepared, and the page says what it waits for', async ({ page }) => {
  api.people = { ...api.people, how: 'company', token: false };
  await open(page);
  await page.getByRole('button', { name: 'New user' }).click();
  const sheet = page.getByRole('dialog', { name: 'New user' });
  await expect(sheet.getByLabel('Name', { exact: true })).toHaveCount(0);
  await expect(sheet).toContainText('All of this waits for it.');
  await sheet.getByLabel('E-mail').fill('zoe@example.org');
  await expect(sheet.getByRole('button', { name: 'Prepare it' }), 'an address without a right waits for nothing').toBeDisabled();
  await sheet.getByRole('button', { name: 'Give a role' }).click();
  await sheet.getByLabel('Where').selectOption('boat');
  await sheet.getByRole('button', { name: 'Prepare it' }).click();
  await expect.poll(last).toEqual(['POST', '/people', { mail: 'zoe@example.org', grants: [{ role: 'orders', scope: 'project', project: 'boat' }] }]);
  await expect(user(page)).toContainText('All of this holds as soon as somebody signs in with this address.');
  await expect(page.getByTestId('people-link')).toHaveCount(0);
  await expect(comes(page, 'Order work')).toHaveText(/^\s*boat\s*$/);
  // In the project they stand once among those who are in, and in another project they do not.
  for (const name of ['boat', 'shop']) api.inProject[name] = { may: 'owns', can: ['people.change'], how: 'address', asked: [], others: [], looks: [], changes: [], people: [] };
  const inProject = page.getByTestId('project-people'), there = inProject.getByRole('listitem').filter({ hasText: /@example\.org/ });
  await page.goto(`${api.url}/app/?project=shop#/users`);
  await expect(inProject.getByRole('heading')).toHaveText('In shop');
  await expect(there).toHaveCount(0);
  await page.goto(`${api.url}/app/?project=boat#/users`);
  await expect(there).toHaveText([/zoe@example\.org.*Builder/]);
  await expect(content(page).getByText('zoe@example.org')).toHaveCount(1);
  // Who is prepared while the project is chosen stands there at once.
  await page.getByRole('button', { name: 'New user' }).click();
  await sheet.getByLabel('E-mail').fill('paul@example.org');
  if (await sheet.getByRole('button', { name: 'Prepare it' }).isDisabled()) await sheet.getByRole('button', { name: 'Give a role' }).click();
  await sheet.getByRole('button', { name: 'Prepare it' }).click();
  await expect(there).toHaveCount(2, { timeout: 4_000 });
  await there.filter({ hasText: 'paul' }).getByRole('link').click();
  await user(page).getByRole('button', { name: 'Remove' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Remove' }).click();
  await expect(there).toHaveCount(1, { timeout: 4_000 });
  await there.getByRole('link').click();
  await user(page).getByRole('button', { name: 'Remove' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Remove' }).click();
  await expect.poll(last).toEqual(['DELETE', '/access/mail/zoe%40example.org', {}]);
  await expect(there).toHaveCount(0);
  await page.goto(`${api.url}/app/?#/users`);
  await expect(rows(page)).toHaveCount(4);
  // The name and the address come from the sign-in there.
  await rows(page).filter({ hasText: 'Grace' }).getByRole('link').click();
  await expect(user(page)).toContainText('The name and the address come from your sign-in.');
  await expect(user(page).getByLabel('E-mail')).toHaveCount(0);
  await expect(user(page).getByRole('button', { name: /link/i })).toHaveCount(0);
});

test('who is blocked comes back with all that they had', async ({ page }) => {
  await open(page, '/users/p-2');
  await user(page).getByRole('button', { name: 'Block' }).click();
  const asks = page.getByRole('dialog', { name: 'Block Grace?' });
  await asks.getByLabel('How long?').selectOption('For a week');
  await asks.getByRole('button', { name: 'Block', exact: true }).click();
  await expect.poll(() => last()[1]).toBe('/people/p-2/block');
  await expect(user(page)).toContainText('What is given stays and does not count until then.');
  await expect(rows(page).filter({ hasText: 'Grace' })).toContainText('blocked until');
  await user(page).getByRole('button', { name: 'Let back in' }).click();
  await expect(rows(page).filter({ hasText: 'Grace' })).not.toContainText('blocked');
  await expect(page.getByTestId('given').getByLabel('Role')).toHaveCount(2);
});

test('nobody is removed before the project that they alone own has another owner', async ({ page }) => {
  await open(page, '/users/p-3');
  await user(page).getByRole('button', { name: 'Remove' }).click();
  const asks = page.getByRole('dialog', { name: 'Remove Tim?' }), yes = asks.getByRole('button', { name: 'Remove', exact: true });
  await expect(asks).toContainText('They alone own this. Who owns it from now on?');
  await expect(yes).toBeDisabled();
  await asks.getByLabel('Who owns boat from now on?').selectOption('Grace');
  await yes.click();
  await expect.poll(() => api.tookOut).toEqual({ id: 'p-3', owners: { boat: 'p-2' }, git: {} });
  await expect(rows(page)).toHaveCount(3);
  await expect(page.getByRole('list', { name: 'Not here any more' }).getByRole('listitem')).toHaveText([/Tim/]);
});

test('nothing is taken from the first person, and nobody gives themselves more', async ({ page }) => {
  await open(page, '/users/p-1');
  await expect(user(page)).toContainText('This Agenity belongs to you');
  await expect(user(page).getByRole('button', { name: /Block|Remove|right|Give/ })).toHaveCount(0);
  await expect(user(page).getByRole('group', { name: 'Groups' }), 'no heading over nothing').toHaveCount(0);

  // Somebody else who may change users: their own roles they can only give away.
  api.people = { ...api.people, me: { ...grace, me: true }, people: [{ ...ada, me: false }, { ...grace, me: true }, tim, eve] };
  api.of.users.can = ['users.change'];
  await page.reload();
  await expect(user(page)).toContainText('This Agenity belongs to them');
  await open(page, '/users/p-2');
  await expect(user(page).getByLabel('Role')).toHaveCount(0);
  await expect(user(page)).toContainText('Nobody gives themselves more.');
  await user(page).getByRole('button', { name: 'Take it away: Builder in shop' }).click();
  await expect.poll(last).toEqual(['DELETE', '/access/grants/g2', {}]);
});

test('who may not change users reads what they may know, and nothing is offered', async ({ page }) => {
  api.people = { ...api.people, me: { ...grace, me: true }, people: [{ ...ada, me: false }, { ...grace, me: true }, tim, eve] };
  api.of.users.can = [];
  api.rights = { shop: { may: 'orders', can: OWNS.slice(0, 4), people: [] } };
  await open(page);
  await expect(rows(page)).toHaveCount(4);
  await expect(rows(page).filter({ hasText: 'Eve' }), 'the page does not say what it does not know').not.toContainText('nothing given yet');
  await expect(content(page).getByRole('button', { name: /New|Block|Remove/ })).toHaveCount(0);
  await open(page, '/users/p-3');
  await expect(user(page)).toContainText('Owner in boat');
  await expect(user(page).getByRole('combobox')).toHaveCount(0);
  await expect(page.getByTestId('comes')).toHaveCount(0);
  await open(page, '/roles');
  await expect(page.getByTestId('roles').getByRole('switch').first()).toHaveAttribute('aria-disabled', 'true');
});

test('a group gives its role to its members, and one of the sign-in says that it is', async ({ page }) => {
  await open(page, '/groups');
  await expect(page.getByTestId('groups').getByRole('listitem')).toHaveText([/Testers\s*1 member · kept here\s*Viewer/, /platform\s*1 member · named by your sign-in\s*nothing given yet/, /quality\s*0 members · of another sign-in\s*nothing given yet/]);
  await page.getByRole('button', { name: 'New group' }).click();
  const sheet = page.getByRole('dialog', { name: 'New group' });
  await sheet.getByLabel('Name', { exact: true }).fill('Designers');
  await sheet.getByRole('checkbox', { name: 'Eve' }).check();
  await sheet.getByRole('button', { name: 'Make it' }).click();
  await expect.poll(last).toEqual(['POST', '/access/groups', { name: 'Designers', members: ['p-4'] }]);
  const group = page.getByTestId('group');
  await expect(group.getByRole('list', { name: 'Members' }).getByRole('listitem')).toHaveText([/Eve/]);
  await group.getByLabel('Add somebody').selectOption('Grace');
  await expect(group.getByRole('list', { name: 'Members' }).getByRole('listitem')).toHaveCount(2);
  await group.getByRole('button', { name: 'Take Eve out of the group' }).click();
  await expect.poll(last).toEqual(['PATCH', `/access/groups/${page.url().split('/').pop()}`, { out: ['p-4'] }]);
  await group.getByRole('button', { name: 'Give a role' }).click();
  await group.getByRole('button', { name: 'Give', exact: true }).click();
  await expect(comes(page, 'Order work')).toHaveText(/^\s*boat\s*$/);
  // With the user it stands by its name, and is changed here.
  await open(page, '/users/p-2');
  await expect(page.getByTestId('given')).toContainText('Builder in boat, by the group Designers');
  await page.getByTestId('given').getByRole('link', { name: 'Designers' }).click();
  await group.getByRole('button', { name: 'Remove' }).click();
  await expect(page.getByRole('dialog')).toContainText('Its members lose only what the group gave them.');
  await page.getByRole('dialog').getByRole('button', { name: 'Remove' }).click();
  await expect(page.getByTestId('groups').getByRole('listitem')).toHaveCount(3);

  await open(page, '/groups/group-b');
  await expect(group).toContainText('Your sign-in says who is in this group');
  await expect(group.getByLabel('Name', { exact: true })).toHaveCount(0);
  await expect(group.getByRole('button', { name: /Take|Remove/ })).toHaveCount(0);
  await expect(group.getByRole('button', { name: 'Give a role' })).toBeVisible();
});

test('whom a sign-in service sends is changed there: here stands where the name and the address come from', async ({ page }, info) => {
  const zoe = person('p-5', 'Zoe', { there: true, awaited: true, out: true, seen: undefined });
  api.people = { ...api.people, service: 'Our company', people: [ada, { ...grace, there: true }, tim, eve, zoe] };
  for (const [id, name] of [['p-2', 'Grace'], ['p-5', 'Zoe']]) {
    await open(page, `/users/${id}`);
    await expect(user(page).getByTestId('comes-from')).toHaveText('Name and address come from Our company, and are changed there. Whoever is taken out there is out here too.');
    await expect(user(page).getByRole('textbox')).toHaveCount(0);
    await expect(user(page).getByRole('button', { name: 'New link' }), 'no link lets them in').toHaveCount(0);
    await expect(user(page)).not.toContainText('by a link');
    await expect(page.getByRole('complementary', { name }).or(page.getByRole('dialog', { name }))).toContainText(`${name.toLowerCase()}@example.org`);
    await expect(user(page).getByRole('button', { name: 'Remove' })).toBeVisible();
  }
  await expect(user(page)).toContainText('They have not come in yet. All of this holds as soon as they sign in with Our company.');
  await expect(user(page)).not.toContainText('The link from before no longer works');
  for (const [width, height] of [[1440, 900], [390, 844]] as const) for (const look of ['light', 'dark'] as const) {
    await page.setViewportSize({ width, height });
    await page.addInitScript((t) => localStorage.setItem('chepherd-theme', t), look);
    await open(page, '/users/p-2');
    await page.reload();
    await expect(user(page).getByTestId('comes-from')).toBeVisible();
    expect(await paleTexts(page, '[data-testid="user"]'), `${width}, ${look}`).toEqual([]);
    await page.screenshot({ path: info.outputPath(`signin-user-${width}-${look}.png`) });
  }
  // Who came by a link goes on being described here.
  await open(page, '/users/p-3');
  await expect(user(page).getByLabel('Name', { exact: true })).toHaveValue('Tim');
  await expect(user(page)).toContainText('They come in by a link that somebody here has made.');
});

test('a role is made as a copy, a switch holds at once with what it needs, and its end asks for another one', async ({ page }) => {
  await open(page, '/roles');
  const table = page.getByTestId('roles'), turn = (role: string, right: string) => table.getByRole('switch', { name: `${role}: ${right}`, exact: true });
  await expect(table.getByRole('columnheader')).toHaveText(['Right', 'Owner', 'Builder', 'Viewer']);
  await expect(turn('Viewer', 'Order work')).not.toBeChecked();
  await turn('Viewer', 'Order work').click({ force: true });
  await expect(turn('Viewer', 'Order work'), 'what comes with Agenity stays as it is').not.toBeChecked();
  expect(told()).toHaveLength(0);

  await page.getByRole('button', { name: 'New role' }).click();
  const sheet = page.getByRole('dialog', { name: 'New role' });
  await sheet.getByLabel('Name', { exact: true }).fill('Tester');
  await sheet.getByLabel('Begins as').selectOption('A copy of Viewer');
  await expect(sheet.getByRole('checkbox', { name: /^Comment/ })).toBeChecked();
  await sheet.getByRole('button', { name: 'Make it' }).click();
  await expect.poll(last).toEqual(['POST', '/access/roles', { name: 'Tester', can: OWNS.slice(0, 3) }]);
  await expect(page.getByTestId('role')).toContainText('Nobody has it.');
  await expect(table.getByRole('columnheader', { name: 'Tester' }), 'its switches are in sight beside what is open').toBeInViewport({ ratio: 1 });
  await turn('Tester', 'Read the agents').click();
  await expect.poll(() => last()[2], 'what needs it goes with it').toEqual({ can: ['project.see'] });
  await turn('Tester', 'Order work').click();
  await expect.poll(() => last()[2], 'what it needs comes with it').toEqual({ can: OWNS.slice(0, 4) });
  await expect(turn('Tester', 'Comment')).toBeChecked();
  // One stop of the Tab key, and the arrows go through it.
  await turn('Tester', 'Order work').focus();
  await page.keyboard.press('ArrowUp');
  await expect(turn('Tester', 'Comment')).toBeFocused();
  await expect(table.locator('input[tabindex="0"]')).toHaveCount(1);

  api.of.users.grants.push(given('g9', 'p-4', api.of.users.roles.at(-1)!.id, 'shop'));
  await expect(page.getByTestId('role').getByRole('list', { name: 'Who has it' })).toContainText('Tester in shop', { timeout: 15_000 });
  await page.getByTestId('role').getByRole('button', { name: 'Remove' }).click();
  const asks = page.getByRole('dialog', { name: 'Remove the role Tester?' });
  await expect(asks.getByRole('button', { name: 'Remove', exact: true })).toBeDisabled();
  await asks.getByLabel('Which role do they get in its place?').selectOption('Viewer');
  await asks.getByRole('button', { name: 'Remove', exact: true }).click();
  await expect.poll(() => last()[2]).toEqual({ instead: 'looks' });
  await expect(table.getByRole('columnheader')).toHaveCount(4);
});

test('with a project chosen the page tells who is in it, and one of them opens all the same', async ({ page }) => {
  const inside = (one: any, may: string, more: object = {}) => ({ id: one.id, name: one.name, may, can: OWNS, since: SINCE, by: 'Ada', you: one.me, ...more });
  api.inProject.shop = { may: 'owns', can: OWNS, how: 'choose', asked: [], others: [], looks: [], changes: [], people: [inside(ada, 'owns'), inside(grace, 'orders'), inside(tim, '', { also: [{ role: 'Viewer', group: 'Testers' }] })] };
  await page.goto(`${api.url}/app/?project=shop#/people`);
  const inShop = page.getByTestId('project-people');
  await expect(inShop.getByRole('list', { name: 'People' }).getByRole('listitem').nth(2)).toContainText('Viewer by the group Testers');
  await expect(inShop.getByRole('button', { name: 'Change what Tim may do here' }), 'that is changed at the group').toHaveCount(0);
  await inShop.getByRole('link', { name: /Grace/ }).click();
  await expect(page.getByTestId('given').getByLabel('Role')).toHaveCount(2);
  await expect(inShop).toBeVisible();
  // What counts for everybody in it is behind the sign.
  await page.getByRole('button', { name: 'Who can come in, and on what their work runs' }).click();
  const tells = page.getByRole('dialog', { name: 'Who can come in, and on what their work runs' });
  await expect(tells).toContainText('Everybody who uses this Agenity is in this project already. Make a new user first.');
  await expect(tells).toContainText('Each piece of work runs on a subscription of whoever has ordered it.');
  await page.keyboard.press('Escape');
  await expect(inShop.getByRole('button', { name: 'Let somebody in' })).toHaveCount(0);
  await page.getByRole('link', { name: 'All users of this Agenity' }).click();
  await expect(rows(page)).toHaveCount(4);
});

test('what was there before still leads here, and where nobody is told apart the page says so', async ({ page }) => {
  await page.goto(`${api.url}/app/#/people`);
  await expect(content(page).getByRole('heading', { name: 'Users', level: 1 })).toBeVisible();
  await expect(rows(page)).toHaveCount(4);
  await expect(content(page).getByRole('link', { name: 'Who changed what, and when' })).toHaveAttribute('href', /kind=people/);
  api.of.users.closed = 'No answer.';
  api.people = null;
  await page.reload();
  await expect(content(page).getByRole('alert').or(content(page).getByText('No answer.')).first()).toBeVisible();
  api.of.users.closed = '';
  await page.getByRole('button', { name: 'Try again' }).click();
  await expect(content(page)).toContainText('Nobody signs in here');
  await expect(page.getByRole('button', { name: /^New / })).toHaveCount(0);
});

for (const [width, height] of [[1440, 900], [390, 844]] as const) for (const look of ['light', 'dark'] as const) {
  test(`everything on it can be read and hit, ${width} wide, ${look}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height });
    await page.addInitScript((t) => localStorage.setItem('chepherd-theme', t), look);
    api.of.users.roles.push({ id: 'role-1', name: 'Tester with a long name', can: OWNS.slice(0, 3), by: 'Ada' });
    api.people.people = api.people.people.map((p: any) => (p.id === 'p-4' ? { ...p, shown: 'Eve with quite a long name that she wants the others to see', mail: 'eve.with.a.long.address.at.work@example.org' } : p));
    for (const [name, at, waits] of [['list', '', 'users-list'], ['user', '/users/p-2', 'devices'], ['groups', '/groups', 'groups'], ['group', '/groups/group-a', 'comes'], ['roles', '/roles', 'roles'], ['role', '/roles/role-1', 'role']]) {
      await open(page, at);
      await expect(page.getByTestId(waits)).toBeVisible();
      const where = (await page.getByRole('dialog').count()) ? 'dialog' : '#content';
      expect(await paleTexts(page, where), name).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${name} is not wider than the page`).toBe(true);
      expect(await tooSmall(page.locator(where), 'button, a, select, label'), name).toEqual([]);
      await page.screenshot({ path: info.outputPath(`${name}-${width}-${look}.png`) });
    }
    await open(page);
    await page.getByRole('button', { name: 'New user' }).click();
    await expect(page.getByRole('dialog', { name: 'New user' })).toBeVisible();
    expect(await paleTexts(page, 'dialog')).toEqual([]);
    await page.screenshot({ path: info.outputPath(`new-${width}-${look}.png`) });
  });
}

test('the tabs are three, and each has its own address', async ({ page }) => {
  await open(page);
  for (const [name, at] of [['Groups', '#/users/groups'], ['Roles', '#/users/roles'], ['Users', '#/users']]) {
    await tab(page, name).click();
    await expect(tab(page, name)).toHaveAttribute('aria-current', 'page');
    expect(page.url().endsWith(at)).toBe(true);
  }
});
