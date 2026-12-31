// What somebody wrote stays until it is sent or they throw it away: through another conversation, a closed sheet, a reload, a line that is cut and a sign-in that
// ends. What they sent goes out by itself when there is a line again, once and in its order, and never by somebody else who uses the same browser after them.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, go, more } from './page';
import { endAll, notBuilt, program, soon } from './program';
import { agent, standIn, type StandIn } from './stand-in';
import { ticket } from './tickets';

const BAKERY = 'https://github.com/ada/bakery';
const person = (id: string, name: string, extra: object = {}) => ({ id, name, shown: name, first: false, me: false, out: false, seen: new Date().toISOString(), ...extra });
const ada = person('p-1', 'Ada', { first: true, me: true }), grace = person('p-2', 'Grace', { me: true });
const here = (me: typeof ada) => ({ how: 'token', me, people: [ada, grace].map((p) => ({ ...p, me: p.id === me.id })), links: [], address: '', found: false, token: true });

let api: StandIn, pageErrors: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.people = here(ada);
  api.claude = [{ id: 'c1', label: 'my account' }];
  api.providers = [{ id: 'github-ada', kind: 'github', repo_url: 'https://github.com', login: 'ada', display_name: 'ada at github.com', registered_at: '2026-01-01T00:00:00Z' }];
  api.sessions = [agent('lead', { team: 'shop', repo_url: BAKERY, plan: { goal: 'A bakery' } }), agent('ann', { team: 'shop', repo_url: BAKERY })];
  api.earlier = [{ account: 'github-ada', address: BAKERY + '.git', folder: 'bakery' }];
  api.board = { server: 'GitHub', cards: [ticket(9, 'Choose a time to collect', 'built', { points: 5, agent: 'ann' })] };
  api.messages = [{ id: 'm1', author: 'operator', body: '@lead Bake bread', created_at: new Date().toISOString() }];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  await page.addInitScript(() => { if (!localStorage.getItem('was-here')) { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('was-here', '1'); } });
});
test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await api.close();
  await endAll();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const cut = () => { api.instead = (res) => { res.destroy(); }; };
const back = () => { api.instead = null; };
const talk = (page: Page) => page.getByTestId('conversation'), box = (page: Page) => page.getByTestId('chat-box');
const says = (page: Page, text: string) => talk(page).getByTestId('message').filter({ hasText: text });
const bodies = () => api.sent.map((m: any) => m.body ?? m.text);
const WAITS = 'It waits for the line';
/** Everything that this browser keeps of what somebody wrote. */
const kept = (page: Page) => page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('agenity-written/')));
const lies = (page: Page) => page.evaluate(() => JSON.stringify({ ...localStorage }));
const opens = async (page: Page, name = 'lead') => { await page.goto(`${api.url}/app/?project=shop#/talk/${name}`); await expect(box(page)).toBeVisible(); };
const turnsTo = async (page: Page, name: string) => { await page.evaluate((n) => { location.hash = `#/talk/${n}`; }, name); await expect(talk(page)).toHaveAccessibleName(new RegExp(name === 'lead' ? 'Lead|lead' : name)); };
async function write(page: Page, text: string) { await box(page).fill(text); await box(page).press('Enter'); }
async function newWork(page: Page) {
  if (page.viewportSize()!.width < 960) await more(page, 'New work'); else await bar(page).getByRole('button', { name: 'New work' }).click();
  const sheet = page.getByRole('dialog', { name: 'New work' });
  return { sheet, field: sheet.getByRole('textbox', { name: 'What do you want to get done?' }) };
}

for (const [width, height] of [[1360, 860], [390, 780]]) test.describe(`${width} wide`, () => {
  test.use({ viewport: { width, height } });

  test('without a line it waits, also through another conversation and a reload, and then all of it goes out once and in its order', async ({ page }, info) => {
    await opens(page);
    await write(page, 'And rolls');
    await expect.poll(bodies).toEqual(['And rolls']);
    cut();
    await write(page, 'The rolls with seeds');
    await write(page, 'Not with sesame');
    await expect(says(page, 'The rolls with seeds')).toContainText(WAITS);
    await expect(says(page, 'Not with sesame')).toContainText(WAITS);
    await expect(says(page, 'And rolls')).not.toContainText(WAITS);
    await expect(box(page)).toHaveValue('');
    await expect(page.getByTestId('no-line')).toBeVisible();
    await page.screenshot({ path: info.outputPath('waits.png') });
    expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);
    await turnsTo(page, 'ann');
    await write(page, 'Look at the oven');
    await expect(says(page, 'Look at the oven')).toContainText(WAITS);
    await turnsTo(page, 'lead');
    await expect(says(page, 'Not with sesame'), 'it is still there').toContainText(WAITS);

    await page.reload();
    await page.waitForTimeout(1500);
    expect(bodies(), 'nobody has heard them').toEqual(['And rolls']);
    back();
    await expect(says(page, 'Not with sesame')).toBeVisible(soon);
    await expect.poll(() => bodies().length, soon).toBe(4);
    expect(bodies().filter((b) => b !== 'Look at the oven')).toEqual(['And rolls', 'The rolls with seeds', 'Not with sesame']);
    await expect(says(page, 'The rolls with seeds')).not.toContainText(WAITS);
    await expect(talk(page).getByTestId('message')).toHaveCount(4);
    await page.waitForTimeout(1500);
    expect(api.sent, 'and never a second time').toHaveLength(4);
    expect(await kept(page)).toEqual([]);
  });

  test('what somebody began stays through another conversation, a closed sheet and a reload, and each at its place', async ({ page }, info) => {
    await opens(page);
    await box(page).fill('Half a tho');
    await turnsTo(page, 'ann');
    await expect(box(page)).toHaveValue('');
    await box(page).fill('For ann');
    let { sheet, field } = await newWork(page);
    await field.fill('Bread for the weekend');
    await page.keyboard.press('Escape');
    await expect(sheet).toHaveCount(0);
    ({ sheet, field } = await newWork(page));
    await expect(field, 'closed and opened again').toHaveValue('Bread for the weekend');
    await page.reload();
    await opens(page);
    await expect(box(page)).toHaveValue('Half a tho');
    await turnsTo(page, 'ann');
    await expect(box(page)).toHaveValue('For ann');
    ({ sheet, field } = await newWork(page));
    await expect(field, 'after a reload').toHaveValue('Bread for the weekend');
    await expect(sheet.locator('.project')).toContainText('Project ada/bakery');
    await page.waitForTimeout(400); // the sheet has come
    await page.screenshot({ path: info.outputPath('began.png') });
    expect(bodies(), 'what is half written goes to nobody').toEqual([]);

    // It is sent, and then nothing of it is left.
    await field.press('Enter');
    await expect.poll(bodies).toEqual(['Bread for the weekend']);
    await expect(sheet).toHaveCount(0);
    ({ sheet, field } = await newWork(page));
    await expect(field).toHaveValue('');
  });

  test('what somebody saw of a ticket is not lost with its sheet', async ({ page }) => {
    await page.goto(`${api.url}/app/?project=shop#/ticket/9`);
    const it = page.getByRole('dialog'), field = it.getByLabel('What did you see?');
    await it.getByRole('button', { name: 'It does not work' }).click();
    await field.fill('No mail came.');
    await page.keyboard.press('Escape');
    if (await it.count()) await page.keyboard.press('Escape');
    await expect(it).toHaveCount(0);
    await page.reload();
    await page.evaluate(() => { location.hash = '#/ticket/9'; });
    await expect(field, 'the words stand open').toHaveValue('No mail came.');
    await it.getByRole('button', { name: 'Delete', exact: true }).click();
    await expect(field).toHaveCount(0);
    expect(await kept(page)).toEqual([]);
  });

  test('an answer on Home waits for the line too, and goes out by itself', async ({ page }, info) => {
    const q = api.tells('ann', 'question', 'Until when can people order?', { choices: ['18:00', '20:00'] });
    await page.goto(`${api.url}/app/?project=shop#/home`);
    const card = page.getByTestId('home').getByTestId('question');
    await card.getByRole('button', { name: 'Something else' }).click();
    await card.getByRole('textbox').fill('Until nine');
    await page.reload();
    await expect(card.getByRole('textbox'), 'half an answer stands open').toHaveValue('Until nine');
    cut();
    await card.getByRole('textbox').press('Enter');
    await expect(card).toContainText('Until nine');
    await expect(card).toContainText(WAITS);
    await expect(card.getByRole('button', { name: '18:00' }), 'nobody is asked twice').toHaveCount(0);
    await page.screenshot({ path: info.outputPath('answer-waits.png') });
    await page.reload();
    back();
    await expect.poll(() => api.items.find((i) => i.id === q.id).said, soon).toBe('Until nine');
    await page.waitForTimeout(1500);
    expect(bodies()).toEqual(['Until nine']);
    expect(await kept(page)).toEqual([]);
  });

  test('what Agenity does not take waits for a decision, and says so wherever they are', async ({ page }, info) => {
    await opens(page);
    await page.route('**/api/v1/chats/lead/messages', (r) => (r.request().method() === 'POST' ? r.fulfill({ status: 500, json: { error: 'The disk is full.' } }) : r.fallback()));
    await write(page, 'And rolls');
    const it = says(page, 'And rolls');
    await expect(it).toContainText('Not sent. The disk is full.');
    const line = page.getByTestId('not-sent');
    await expect(line, 'it stands there once').toHaveCount(0);
    await page.reload();
    await expect(it, 'also after a reload').toContainText('Not sent. The disk is full.');
    await turnsTo(page, 'ann');
    await expect(line).toContainText('The disk is full.');
    await expect(line).toContainText('was not sent');
    await page.screenshot({ path: info.outputPath('not-taken.png') });
    await line.getByRole('button', { name: 'Look at it' }).click();
    await expect(it).toBeVisible();
    await expect(line).toHaveCount(0);
    await it.getByRole('button', { name: 'Delete' }).click();
    await expect(it).toHaveCount(0);
    if (width > 960) await expect(box(page), 'the keyboard stays there').toBeFocused();
    await write(page, 'And croissants');
    await expect(says(page, 'And croissants')).toContainText('Not sent.');
    await page.unrouteAll({ behavior: 'ignoreErrors' });
    await says(page, 'And croissants').getByRole('button', { name: 'Send it again' }).press('Enter');
    await expect(says(page, 'And croissants')).not.toContainText('Not sent.');
    await expect.poll(bodies).toEqual(['And croissants']);
  });

  test('work that has to begin first waits in its sheet, and begins once', async ({ page }, info) => {
    api.sessions = [];
    await page.goto(`${api.url}/app/#/home`);
    // Without an agent the form stands on Home too; on a phone that is the one they use.
    const { sheet, field } = width > 960 ? await newWork(page) : { sheet: page.getByTestId('ws-start'), field: page.getByTestId('ws-start').getByRole('textbox') };
    await field.fill('Bread for the weekend');
    await expect(sheet.locator('.project')).toContainText('ada/bakery');
    await expect(sheet.getByRole('button', { name: 'Send' })).toBeEnabled();
    cut();
    await field.press('Enter');
    await expect(sheet.getByTestId('held')).toContainText('goes out by itself', soon);
    await expect(sheet.getByRole('alert')).toHaveCount(0);
    await expect(field).toHaveValue('Bread for the weekend');
    await page.waitForTimeout(1500);
    await expect(sheet.getByTestId('held'), 'as long as nobody answers').toContainText('goes out by itself');
    expect((await sheet.getByTestId('held').boundingBox())!.width, 'it can be seen, and not only heard').toBeGreaterThan(200);
    await page.screenshot({ path: info.outputPath('held.png') });
    expect(await paleTexts(page, width > 960 ? 'dialog' : '[data-testid="ws-start"]')).toEqual([]);
    expect(api.launched).toEqual([]);
    back();
    await expect.poll(() => api.launched, soon).toMatchObject([{ goal: 'Bread for the weekend' }]);
    expect(api.launched[0].said).toMatch(/^[0-9a-f-]{36}$/);
    await expect(sheet).toHaveCount(0, soon);
    expect(api.launched).toHaveLength(1);
    expect(await kept(page)).toEqual([]);
  });
});

test.describe('one browser', () => {
  test.use({ viewport: { width: 1360, height: 860 } });

  test('when only the answer is lost, nobody hears it twice', async ({ page }) => {
    await opens(page);
    const ids: string[] = [];
    await page.route('**/api/v1/chats/lead/messages', async (r) => {
      if (r.request().method() !== 'POST') return r.fallback();
      ids.push(r.request().postDataJSON().id);
      if (ids.length > 1) return r.fallback();
      await r.fetch(); // Agenity has it
      await r.abort();
    });
    await write(page, 'And rolls');
    await expect.poll(() => ids.length, soon).toBe(2);
    expect(ids[1]).toBe(ids[0]);
    await expect(says(page, 'And rolls')).not.toContainText(WAITS);
    expect(bodies()).toEqual(['And rolls']);
    await expect(says(page, 'And rolls')).toHaveCount(1);
    expect(await kept(page)).toEqual([]);
  });

  test('the same for more work: a second press is the same wish', async ({ page }) => {
    api.sessions = [];
    await page.goto(`${api.url}/app/#/home`);
    const { sheet, field } = await newWork(page);
    await field.fill('Bread for the weekend');
    await expect(sheet.getByRole('button', { name: 'Send' })).toBeEnabled();
    let first = true;
    await page.route('**/api/v1/sessions', async (r) => {
      if (r.request().method() !== 'POST' || !first) return r.fallback();
      first = false;
      await r.fetch();
      await r.abort();
    });
    await field.press('Enter');
    await expect(sheet.getByRole('alert')).toBeVisible();
    await expect(field).toHaveValue('Bread for the weekend');
    api.sessions = api.sessions.map((s) => ({ ...s, repo_url: BAKERY })); // as it is there now
    await sheet.getByRole('button', { name: 'Send' }).click();
    await expect(sheet).toHaveCount(0);
    expect(api.launched).toHaveLength(1);
    expect([...bodies(), ...api.messages.map((m: any) => m.body)].filter((b) => /Bread for the weekend/.test(b)), 'one wish').toHaveLength(1);
  });

  for (const comes of [ada, grace]) test(`the sign-in ends while somebody writes: ${comes === ada ? 'nothing is lost when they come back' : 'nobody else sees it or sends it, and it is gone'}`, async ({ page }) => {
    await opens(page);
    cut();
    await write(page, 'The key lies under the mat');
    await expect(says(page, 'The key lies under the mat')).toContainText(WAITS);
    await box(page).fill('Half a tho');
    api.instead = (res) => { res.writeHead(401, { 'content-type': 'application/json' }); res.end('{"error":"no session"}'); };
    const enter = async () => { await page.locator('.login textarea').fill('x'); await page.getByRole('button', { name: 'Enter' }).click(); };
    await expect(page.locator('.login')).toBeVisible(soon);
    await expect(page.locator('body')).not.toContainText('under the mat');

    api.people = here(comes);
    back();
    await enter();
    await opens(page);
    if (comes === ada) {
      await expect.poll(bodies, soon).toEqual(['The key lies under the mat']);
      expect(api.sent.at(-1)).toMatchObject({ by: 'p-1' });
      await expect(box(page)).toHaveValue('Half a tho');
      return;
    }
    // Grace came in, in the same browser.
    await page.waitForTimeout(2000);
    await expect(page.locator('body')).not.toContainText('under the mat');
    await expect(box(page)).toHaveValue('');
    expect(bodies()).toEqual([]);
    await write(page, 'I am Grace');
    await expect.poll(bodies).toEqual(['I am Grace']);

    expect(await lies(page), 'nor does it lie there for whoever looks').not.toMatch(/under the mat|Half a tho/);

    // And then Ada again.
    api.people = here(ada);
    await page.reload();
    await expect(box(page)).toHaveValue('');
    await page.waitForTimeout(1500);
    expect(bodies()).toEqual(['I am Grace']);
  });

  test('somebody else signs in behind the open page: nothing goes out in their name', async ({ page }) => {
    await opens(page);
    await box(page).fill('Half a tho');
    cut();
    await write(page, 'The key lies under the mat');
    await expect(says(page, 'The key lies under the mat')).toContainText(WAITS);
    await box(page).fill('Half a tho');
    api.people = here(grace); // a gate in front has another one now, and the page does not know
    back();
    await expect(page.locator('body')).not.toContainText('under the mat', soon);
    await expect(box(page)).toHaveValue('');
    await page.waitForTimeout(1500);
    expect(bodies()).toEqual([]);
    expect(await lies(page)).not.toMatch(/under the mat|Half a tho/);
  });

  test('a sign-out takes it along, and says so before', async ({ page }, info) => {
    await opens(page);
    await box(page).fill('Half a tho');
    await page.route('**/api/v1/chats/ann/messages', (r) => (r.request().method() === 'POST' ? r.abort() : r.fallback()));
    await turnsTo(page, 'ann');
    await write(page, 'Look at the oven');
    await expect(says(page, 'Look at the oven')).toContainText(WAITS);
    await more(page, 'Sign out');
    const sure = page.getByRole('dialog', { name: 'Sign out here?' });
    await expect(sure).toContainText('A message that you wrote has not been sent yet. It is deleted when you sign out.');
    await page.waitForTimeout(400); // the sheet has come
    await page.screenshot({ path: info.outputPath('sign-out.png') });
    await sure.getByRole('button', { name: 'Cancel' }).click();
    expect((await kept(page)).length).toBe(2);
    await more(page, 'Sign out');
    await sure.getByRole('button', { name: 'Sign out all the same' }).click();
    await expect(page.locator('.login')).toBeVisible();
    expect(await kept(page)).toEqual([]);
  });

  test('two tabs of one person send it once', async ({ page, context }) => {
    await opens(page);
    cut();
    await write(page, 'And rolls');
    await expect(says(page, 'And rolls')).toContainText(WAITS);
    const other = await context.newPage();
    await other.goto(`${api.url}/app/?project=shop#/talk/lead`);
    back();
    await expect(says(other, 'And rolls')).toBeVisible(soon);
    await expect(says(page, 'And rolls')).not.toContainText(WAITS, soon);
    await page.waitForTimeout(2000);
    expect(bodies()).toEqual(['And rolls']);
    await expect(says(page, 'And rolls')).toHaveCount(1);
    await expect(says(other, 'And rolls')).toHaveCount(1);
    await expect(says(other, 'And rolls')).not.toContainText(WAITS);
    await other.close();
  });

  test('without a place to keep it, writing works all the same', async ({ page }) => {
    await page.addInitScript(() => { const set = Storage.prototype.setItem; Storage.prototype.setItem = function (k, v) { if (k.startsWith('agenity-written/')) throw new DOMException('full', 'QuotaExceededError'); set.call(this, k, v); }; });
    await opens(page);
    cut();
    await write(page, 'And rolls');
    await expect(says(page, 'And rolls')).toContainText(WAITS);
    back();
    await expect.poll(bodies, soon).toEqual(['And rolls']);
  });

  test('what was written to an agent that is gone can still be read', async ({ page }) => {
    await opens(page, 'ann');
    cut();
    await write(page, 'Look at the oven, it smokes');
    await expect(says(page, 'Look at the oven, it smokes')).toContainText(WAITS);
    await turnsTo(page, 'lead');
    api.sessions = api.sessions.filter((s) => s.name !== 'ann');
    back();
    const line = page.getByTestId('not-sent');
    await expect(line).toContainText('Look at the oven, it smokes', soon);
    await expect(line).toContainText('There is no agent with the name "ann" any more.');
    await line.getByRole('button', { name: 'Delete' }).click();
    await expect(line).toHaveCount(0);
  });
});

test.describe('with the program', () => {
  test.skip(notBuilt, 'the program is not built');
  test('it stops while somebody writes and starts again: all of it arrives, once and in its order', async ({ page }) => {
    test.setTimeout(120_000);
    const a = await program('local'), address = `http://127.0.0.1:${a.port}`;
    const call = async (path: string, body?: object) => (await fetch(`${address}/api/v1${path}`, { method: body ? 'POST' : 'GET', headers: { authorization: `Bearer ${a.token}`, 'content-type': 'application/json' }, body: body && JSON.stringify(body) })).json();
    await call('/sessions', { name: 'ann', agent: 'sovereign-shell', team: 'shop', cwd: a.work });
    const heard = async () => (await call('/chats/ann/messages')).messages.filter((m: any) => m.by_person).map((m: any) => m.body);
    await page.setViewportSize({ width: 1360, height: 860 });
    await page.addInitScript((t) => localStorage.setItem('chepherd-token', t), a.token);
    await page.goto(`${address}/app/?project=shop#/talk/ann`);
    await write(page, 'The first');
    await expect.poll(heard, soon).toEqual(['The first']);
    await a.restart('SIGKILL', async () => {
      await write(page, 'The second');
      await write(page, 'The third');
      await expect(says(page, 'The third')).toContainText(WAITS);
      await box(page).fill('Half a tho');
    });
    await expect.poll(heard, soon).toEqual(['The first', 'The second', 'The third']);
    await expect(says(page, 'The third')).not.toContainText(WAITS, soon);
    await expect(talk(page).getByTestId('message')).toHaveCount(3);
    await expect(box(page)).toHaveValue('Half a tho');

    // Only the answer is lost, and then the program is another one: it still knows the message.
    const ids: string[] = [], later: string[] = [];
    let took = 0, again = false;
    await page.route('**/api/v1/chats/ann/messages', async (r) => {
      if (r.request().method() !== 'POST') return r.fallback();
      (again ? later : ids).push(r.request().postDataJSON().id);
      if (again) return r.fallback();
      if (ids.length === 1) took = (await r.fetch()).status();
      return r.abort();
    });
    await write(page, 'The fourth');
    await expect.poll(() => took, soon).toBe(201);
    await a.restart('SIGTERM');
    again = true;
    await expect.poll(() => later.length, soon).toBeGreaterThan(0);
    expect(new Set([...ids, ...later]).size, 'it is the same message each time').toBe(1);
    await expect(says(page, 'The fourth')).not.toContainText(WAITS, soon);
    expect(await heard()).toEqual(['The first', 'The second', 'The third', 'The fourth']);
    expect(await kept(page)).toEqual([]);
  });
});
