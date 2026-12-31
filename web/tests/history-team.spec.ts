// The page Team (docs/adr/0069): who works at this moment and on what, one agent while it works and after its end, what comes by the clock, with an
// event or from others, and the search in what the finished ones did. The answers of the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, field, place, tab } from './page';
import { speedOf, WORK } from './speed';
import { agent, standIn, type StandIn } from './stand-in';
import { ago, gone, step, work } from './stand-in/history';

let api: StandIn, wrong: string[], outside: string[];
const LONG = 'A title that does not end, because somebody has written the whole story of the order page into it, with all the cakes, the pictures of the cakes and the prices '.repeat(3);
const shop = { team: 'shop', agent_slug: 'claude-code', model_name: 'Opus 5.6', idle_seconds: 1, bytes_5m: 900 };
const STOPPED = { live: false, exited: true, coming_back: { state: 'stopped' } };

test.beforeEach(async ({ page }) => {
  api = await standIn();
  wrong = []; outside = [];
  page.on('pageerror', (e) => wrong.push(e.message));
  page.on('request', (r) => { if (/^https?:/.test(r.url()) && !r.url().startsWith(api.url)) outside.push(r.url()); });
});
test.afterEach(async () => {
  await api.close();
  expect(wrong, 'errors on the page').toEqual([]);
  expect(outside, 'nothing is asked from outside').toEqual([]);
});

/** Three at work, and one that is stopped. */
function atWork() {
  api.sessions = [
    agent('lead', shop), agent('ann', { ...shop, crew: { ticket: { number: 7, title: 'The order page shows all cakes' } } }), agent('ben', { ...shop, agent_slug: 'codex', model_name: 'GPT 5.4' }), agent('eve', { ...shop, ...STOPPED }),
  ];
  api.of.history.steps['ann-1'] = work(7);
  api.of.history.steps['lead-1'] = work(3).slice(0, 2);
}
async function open(page: Page, to = '#/team', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const content = (page: Page) => page.locator('#content');
const tile = (page: Page, id: string) => page.locator(`[data-testid="agent-tile"][data-agent="${id}"]`);
const one = (page: Page) => page.getByTestId('one-agent');
const steps = (page: Page) => page.getByTestId('steps');
const shows = (page: Page, how: string) => page.getByTestId('team-shows').getByText(how, { exact: true }).click();
/** The page is as wide as the screen and not a letter wider. */
const fits = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

test('everybody at work is a tile with what they did last, whatever program they are, and a new step comes by itself', async ({ page }) => {
  atWork();
  api.of.history.comes(); // two of them have a run that goes on
  await open(page);
  await expect(page.getByTestId('agent-tile')).toHaveCount(5);
  await expect(tile(page, 'eve-1'), 'one that is stopped is not at work').toHaveCount(0);
  await expect(tile(page, 'ann-1')).toContainText('#7 The order page shows all cakes');
  await expect(tile(page, 'ann-1').getByRole('listitem'), 'the last three').toHaveCount(3);
  await expect(tile(page, 'ann-1')).toContainText('The order page shows all cakes now, also those without a picture.');
  await expect(tile(page, 'lead-1')).toContainText('Find why the list is short');
  await expect(tile(page, 'ben-1'), 'nothing is made up for one that has said nothing').toContainText('Nothing yet');
  await expect(tile(page, 'run-0193-1-5'), 'what comes by itself stands here while it works').toContainText('Morning look');

  api.of.history.does('ben-1', step(0, 'thought', { title: 'The cakes have no prices' }));
  await expect(tile(page, 'ben-1')).toContainText('The cakes have no prices');
  api.of.history.does('ben-1', step(1, 'made', { of: 'file', title: 'web/src/Price.svelte', added: 5 }));
  await expect(tile(page, 'ben-1').getByRole('listitem').last()).toContainText('Changed web/src/Price.svelte');
  // Somebody new comes, and somebody goes.
  api.sessions = [...api.sessions.filter((s: any) => s.name !== 'ben'), agent('kai', shop)];
  await expect(tile(page, 'kai-1')).toBeVisible();
  await expect(tile(page, 'ben-1')).toHaveCount(0);
  api.of.history.does('kai-1', work(9)[2]);
  await expect(tile(page, 'kai-1')).toContainText('The page asks for ten cakes at once');
});

test('steps, terminals or a list: each shows the same agents, and what one chose is there the next time', async ({ page }) => {
  atWork();
  await open(page);
  await expect(page.getByTestId('agent-tile')).toHaveCount(3);
  await shows(page, 'List');
  await expect(page.getByTestId('agent-tile')).toHaveCount(0);
  const list = content(page).getByRole('list', { name: 'At work' });
  await expect(list.locator('[data-line]')).toHaveCount(3);
  await expect(list.locator('[data-line="ann-1"]')).toContainText('#7 The order page shows all cakes');
  await page.reload();
  await expect(list.locator('[data-line]')).toHaveCount(3);
  await shows(page, 'Terminals');
  await expect(page).toHaveURL(/#\/watch/);
  await expect(content(page).locator('.xterm').first()).toBeVisible();
  await shows(page, 'Steps');
  await expect(page.getByTestId('agent-tile')).toHaveCount(3);
});

test('one agent opens beside the others: its steps, what it made and called, what its program wrote, and the way to its terminal', async ({ page }) => {
  atWork();
  api.of.history.raw['ann-1'] = '{"type":"user","message":"Take ticket 7"}\n{"type":"assistant","message":"I look."}\n';
  await open(page);
  await tile(page, 'ann-1').getByRole('link').click();
  await expect(page).toHaveURL(/#\/team\/now\/ann-1/);
  await expect(one(page)).toHaveAttribute('data-agent', 'ann-1');
  await expect(page.getByTestId('agent-tile'), 'the others stay').toHaveCount(3);
  await expect(steps(page).getByRole('heading')).toHaveText('Take ticket 7 and see that the order page shows all cakes');
  // Ten steps: what it was told stands above, and of the other nine none is hidden for one line more.
  await expect(steps(page).locator('li[data-kind]')).toHaveCount(9);
  const failed = steps(page).locator('li[data-kind="called"]').first();
  await expect(failed).toHaveClass(/wrong/);
  await expect(failed).toContainText('1 failed: the last cake has no picture');
  await expect(steps(page).locator('li[data-kind="thought"]').nth(1)).toContainText('Thought');

  api.of.history.does('ann-1', step(10, 'asked', { title: 'Shall a cake without a picture be shown?' }));
  await expect(steps(page).locator('li[data-kind="asked"]')).toContainText('Shall a cake without a picture be shown?');

  const what = page.getByRole('radiogroup', { name: 'What of it' });
  await what.getByText('Made 2').click();
  await expect(one(page).getByRole('list', { name: 'Made 2' })).toContainText('web/src/Cakes.svelte');
  await expect(one(page).getByRole('list', { name: 'Made 2' })).toContainText('+12 -3');
  await what.getByText('Called 2').click();
  await expect(one(page).getByRole('list', { name: 'Called 2' })).toContainText('3 times · 1 failed');
  await what.getByText('Raw').click();
  await expect(one(page).getByRole('region', { name: 'Raw' })).toContainText('"message":"I look."');
  const file = page.waitForEvent('download');
  await one(page).getByRole('button', { name: 'Load the file' }).click();
  expect((await file).suggestedFilename()).toBe('ann.jsonl');
  await one(page).getByRole('link', { name: 'Terminal' }).click();
  await expect(page).toHaveURL(/#\/agent\/ann$/);
  await content(page).getByRole('link', { name: 'Steps' }).click();
  await expect(one(page), 'and back from there').toHaveAttribute('data-agent', 'ann-1');
});

test('what one writes at the bottom goes to the agent that is open, and it can be interrupted', async ({ page }) => {
  atWork();
  await open(page, '#/team/now/ann-1');
  await expect(field(page).getByRole('button', { name: /^You speak with ann/i })).toBeVisible();
  await field(page).getByRole('textbox').fill('Show those without a picture too');
  await page.keyboard.press('Enter');
  await expect.poll(() => api.messages.filter((m: any) => m.author === 'operator').map((m: any) => [m.body, m.delivered])).toEqual([['Show those without a picture too', ['ann']]]);
  await expect(one(page), 'the agent stays open').toBeVisible();
  await one(page).getByRole('button', { name: 'Interrupt' }).click();
  await expect(one(page).getByRole('status')).toHaveText('It was told to stop what it does. It waits for your word now.');
  expect(api.of.history.interrupted).toEqual(['ann']);
});

test('whoever closes an agent speaks with the same one as before, unless they wrote to it', async ({ page }) => {
  atWork();
  await open(page, '#/team/now');
  const speaks = (name: string) => expect(page.getByTestId('field-whom')).toHaveAccessibleName(`You speak with ${name}. Choose somebody else`);
  await speaks('Tech Lead');
  await tile(page, 'ann-1').getByRole('link').first().click();
  await expect(one(page)).toBeVisible();
  await speaks('ann');
  await place(page, 'Library').click();
  await expect(one(page)).toHaveCount(0);
  await speaks('Tech Lead');
  await open(page, '#/team/now/ann-1');
  await field(page).getByRole('textbox').fill('Show those too');
  await page.keyboard.press('Enter');
  await expect.poll(() => api.messages.filter((m: any) => m.author === 'operator').map((m: any) => m.delivered)).toEqual([['ann']]);
  await place(page, 'Library').click();
  await page.getByRole('button', { name: 'Close the conversation' }).click();
  await speaks('ann');
});

test('after its end an agent has the same page as before, with who it was and what came of it', async ({ page }) => {
  atWork();
  await open(page, '#/team/now/ann-1');
  await expect(steps(page).locator('li[data-kind]')).toHaveCount(9);
  api.of.history.past = [gone('ann-1', { name: 'ann', by: 'Grace', account_of: 'Ben', next: 'ann-2' }), gone('ann-2', { name: 'ann', from: 'ann-1' })];
  api.of.history.parts['ann-1'] = { left: 1200 };
  api.sessions = api.sessions.filter((s: any) => s.name !== 'ann');
  await expect(one(page).getByRole('link', { name: 'Terminal' }), 'nothing is offered that is over').toHaveCount(0);
  await expect(one(page)).toContainText('Deleted: The order page shows all cakes now.');
  await expect(steps(page).locator('li[data-kind]')).toHaveCount(9);
  await expect(steps(page)).toContainText('1200 steps in the middle are not here any more. The raw record has them.');
  for (const [label, value] of [['Ordered by', 'Grace'], ['Subscription', 'That of Ben'], ['Program', 'Claude Code · Sonnet 5.2'], ['Tokens', '1.8M'], ['Took', '2 h']]) await expect(one(page).locator('dl > div').filter({ hasText: label }).locator('dd')).toContainText(value);
  await one(page).getByRole('link', { name: 'The one after' }).click();
  await expect(one(page)).toHaveAttribute('data-agent', 'ann-2');
});

test('several persons in one project: each tile says who has ordered the agent and on whose subscription it works', async ({ page }) => {
  atWork();
  api.of.history.parts['lead-1'] = { agent: { by: 'Ben' } };
  await open(page);
  await expect(tile(page, 'lead-1')).toContainText('Ordered by Ben');
  await expect(tile(page, 'ann-1')).not.toContainText('Ordered by Ben');
  await shows(page, 'List');
  await expect(content(page).locator('[data-line="lead-1"]')).toContainText('Ordered by Ben');
  await expect(content(page).locator('[data-line="ann-1"]')).toContainText('Ordered by you');
});

test('an agent that has read what this person may not open says who reads it, and nothing of what it did', async ({ page }) => {
  atWork();
  const why = 'This agent has read documents that not everybody here may open. Only Grace reads it.';
  await open(page, '#/team/now/ann-1');
  await expect(steps(page)).toContainText('The order page shows all cakes now');
  // It reads such a document while one looks: from then on nothing of it is there.
  api.of.history.parts['ann-1'] = { agent: { theirs: why, steps: 0, made: 0, called: 0, raw: false }, made: [], called: [] };
  api.of.history.steps['ann-1'] = [];
  api.of.history.does('ann-1', step(11, 'said', { title: 'Secret' }));
  api.of.history.steps['ann-1'] = [];
  await expect(one(page)).toContainText(why);
  await expect(one(page), 'who it is and how it does stays').toContainText('Claude Code · Opus 5.6');
  await expect(steps(page)).toHaveCount(0);
  await expect(one(page).getByRole('radio')).toHaveCount(0);
  await expect(tile(page, 'ann-1')).toContainText(why);
  await expect(tile(page, 'ann-1')).not.toContainText('Runs the tests');
  await expect(tile(page, 'lead-1'), 'the others stay as they are').toContainText('Take ticket 3');
  await shows(page, 'List');
  await expect(content(page).locator('[data-line="ann-1"]')).toContainText(why);
  await expect(page.locator('body')).not.toContainText('Secret');
});

test('nobody at work says so and leads to those that are stopped, and an unknown agent is one that is not there', async ({ page }) => {
  api.sessions = [agent('ann', { ...shop, ...STOPPED })];
  await open(page);
  await expect(content(page)).toContainText('Nobody works now');
  await expect(content(page)).toContainText('1 agent is stopped. Start it under Agents.');
  await content(page).getByRole('link', { name: 'To the agents' }).click();
  await expect(content(page).getByRole('link', { name: 'ann' }).first()).toBeVisible();
  await page.goto(`${api.url}/app/#/team/finished/nobody`);
  await expect(page.getByRole('heading', { name: 'There is no such agent' })).toBeVisible();
  await expect(one(page)).toContainText('It was deleted together with its project, or you may not see it.');
});

test('foreign words are words: nothing of what an agent wrote becomes a part of the page', async ({ page }) => {
  atWork();
  const bad = '<img src=x onerror="window.hurt=1"><script>window.hurt=1</script>[a](javascript:window.hurt=1)';
  api.of.history.steps['ann-1'] = [step(0, 'told', { of: 'agent', by: bad, title: bad }), step(1, 'thought', { title: bad, more: bad }), step(2, 'called', { of: 'command', title: bad, ok: false, why: bad }), step(3, 'made', { of: 'file', title: bad })];
  api.of.history.parts['ann-1'] = { made: [{ of: 'file', title: bad, at: ago(1) }], called: [{ of: 'tool', title: bad, count: 1, at: ago(1) }] };
  api.of.history.raw['ann-1'] = bad;
  api.of.history.past = [gone('p1', { name: bad, says: bad })];
  await open(page, '#/team/now/ann-1');
  await expect(steps(page)).toContainText('<img src=x');
  const what = page.getByRole('radiogroup', { name: 'What of it' });
  for (const part of ['Made 1', 'Called 1', 'Raw']) { await what.getByText(part).click(); await expect(one(page)).toContainText('<img src=x'); }
  await tab(page, 'Finished').click();
  await expect(page.getByTestId('finished')).toContainText('<img src=x');
  expect(await page.evaluate(() => [(window as any).hurt, document.querySelectorAll('#content img[src="x"], #content script, #content a[href^="javascript"]').length])).toEqual([undefined, 0]);
});

test('the finished ones are found by words, by kind and by time, the address carries the search, and earlier ones come when one asks', async ({ page }) => {
  api.sessions = [agent('lead', shop)];
  api.of.history.past = [
    gone('p1', { name: 'dev-4', says: 'The settings survive an update now.', by: 'Grace', by_id: 'p-2' }), gone('p2', { name: 'Morning look', kind: 'scheduled', says: 'Two tickets wait.', tickets: [], how: 'done' }), gone('p3', { name: 'old', steps: 1, ended: ago(60 * 24 * 12) }),
    ...Array.from({ length: 60 }, (_, i) => gone(`x${i}`, { name: `dev-x${i}`, ended: ago(60 * 24 * 40 + i) })),
  ];
  api.of.history.people = [{ id: 'p-1', name: 'Ada', me: true }, { id: 'p-2', name: 'Grace' }];
  api.of.history.steps['p1'] = work(20);
  await open(page, '#/team');
  await tab(page, 'Finished').click();
  const rows = page.getByTestId('finished').locator('[data-agent]'), find = content(page).getByRole('searchbox', { name: 'Find in what they did' });
  await expect(rows).toHaveCount(50);
  await expect(rows.first(), 'what came of it stands there without opening it').toContainText('The settings survive an update now.');
  await expect(rows.nth(2)).toContainText(' 1 step ·');
  await content(page).getByRole('button', { name: 'Show earlier ones' }).click();
  await expect(rows).toHaveCount(63);
  // One more is gone meanwhile: it stands above, and what one has opened stays.
  api.of.history.past.unshift(gone('kai-1', { name: 'kai', ended: ago(1) }));
  api.sessions = [...api.sessions, agent('new-one', shop)];
  await expect(rows).toHaveCount(64);
  await expect(rows.first()).toContainText('kai');
  await expect(content(page).getByRole('button', { name: 'Show earlier ones' }), 'there are no more').toHaveCount(0);
  await find.fill('survive an update');
  await expect(rows).toHaveCount(1);
  await expect(page).toHaveURL(/q=survive/);
  await rows.first().click();
  await expect(one(page)).toHaveAttribute('data-agent', 'p1');
  await expect(rows, 'the search stays while one reads').toHaveCount(1);
  await page.reload();
  await expect(find).toHaveValue('survive an update');
  await expect(rows).toHaveCount(1);
  await find.fill('');
  await content(page).getByRole('combobox', { name: 'What kind' }).selectOption({ label: 'What came by itself' });
  await expect(rows).toHaveText([/Morning look/]);
  await content(page).getByRole('combobox', { name: 'What kind' }).selectOption({ label: 'All kinds' });
  await content(page).getByRole('combobox', { name: 'Since' }).selectOption({ label: '30 days' });
  await expect(rows).toHaveCount(4);
  await content(page).getByRole('combobox', { name: 'Whose' }).selectOption({ label: 'Grace' });
  await expect(rows).toHaveText([/dev-4/]);
  await find.fill('nothing like it');
  await expect(content(page)).toContainText('Nobody fits what you look for');
});

test('what comes by the clock: one sees when and what came of it, runs it, stops it, switches it off, changes it and deletes it', async ({ page }) => {
  api.sessions = [agent('lead', shop)];
  api.of.history.comes();
  await open(page, '#/team/scheduled');
  await expect(page.getByTestId('automations').locator('[data-line="auto-1"]')).toContainText('Every working day at 08:00');
  await page.getByTestId('automations').getByRole('link', { name: 'Morning look' }).click();
  const it = page.getByTestId('one-automation');
  await expect(it).toHaveAttribute('data-automation', 'auto-1');
  await expect(it.locator('[data-run]').nth(1)).toContainText('Two tickets wait for longer than two days');
  await it.getByRole('button', { name: 'Stop' }).click();
  await expect(it.locator('[data-run]').first()).toContainText('Stopped');
  expect((await it.locator('[data-run]').first().innerText()).match(/Stopped/g), 'and it says so once').toHaveLength(1);
  await it.getByRole('button', { name: 'Run now' }).click();
  await expect(it.locator('[data-run]')).toHaveCount(4);
  await it.locator('a[data-run]').first().click();
  await expect(one(page), 'a run is an agent as every other one').toHaveAttribute('data-agent', /^run-/);
  await expect(steps(page).getByRole('heading')).toHaveText('Look which tickets wait for longer than two days, and tell the lead.');
  await page.goBack();
  await it.getByRole('button', { name: 'Switch off' }).click();
  await expect(it).toContainText('It is off');
  await it.getByRole('button', { name: 'Switch on' }).click();
  await it.getByRole('button', { name: 'Change' }).click();
  const form = page.getByTestId('new-agent');
  await expect(form.getByLabel('Name')).toHaveValue('Morning look');
  await expect(form.getByLabel('At', { exact: true })).toHaveValue('08:00');
  await form.getByLabel('At', { exact: true }).fill('07:30');
  await form.getByRole('button', { name: 'Save' }).click();
  await expect(form).toHaveCount(0);
  expect(api.of.history.told.at(-1)).toMatchObject({ name: 'Morning look', when: { zone: 'Asia/Muscat', clock: { at: '07:30', days: ['mon', 'tue', 'wed', 'thu', 'fri'] } }, limits: { minutes: 10, usd: 0.5 } });
  await it.getByRole('button', { name: 'Delete' }).click();
  await page.getByRole('dialog', { name: 'Delete Morning look?' }).getByRole('button', { name: 'Delete' }).click();
  await expect(page.locator('[data-line="auto-1"]')).toHaveCount(0);
});

for (const [here, reads] of [['Asia/Muscat', 'Every working day at 08:00'], ['Europe/Berlin', 'Every working day at 08:00, time of Muscat']]) test.describe(`in ${here}`, () => {
  test.use({ timezoneId: here });
  test('an hour says whose it is where the clock shows another one', async ({ page }) => {
    api.sessions = [agent('lead', shop)];
    api.of.history.comes();
    await open(page, '#/team/scheduled/auto-1');
    await expect(page.getByTestId('one-automation').getByText('Every working day at').first()).toHaveText(reads);
    await expect(page.getByTestId('automations').locator('[data-line="auto-1"]')).toContainText(reads + 'Look which tickets');
  });
});

test('one that is only proposed begins with a yes to what one sees, and not to what it has become meanwhile', async ({ page }) => {
  api.sessions = [agent('lead', shop)];
  api.of.history.comes();
  const it = api.of.history.automations[0];
  Object.assign(it, { proposed: 'ann', active: false, works: false, version: 'v1' });
  await open(page, `#/team/scheduled/${it.id}`);
  const view = page.getByTestId('one-automation');
  await expect(view).toContainText('ann proposes it');
  Object.assign(it, { does: 'Look at every price, and tell the lead.', version: 'v2' }); // somebody has changed it
  await view.getByRole('button', { name: 'Switch on' }).click();
  await expect(view.getByRole('alert')).toContainText('Look at it as it is now');
  await expect(view, 'and that stands there now').toContainText('Look at every price');
  await view.getByRole('button', { name: 'Switch on' }).click();
  await expect(view.getByRole('button', { name: 'Switch off' })).toBeVisible();
  await expect(view.getByRole('alert')).toHaveCount(0);
});

test('a new one: by the clock, with an event with a secret that is shown once, and one of others', async ({ page }) => {
  api.sessions = [agent('lead', shop)];
  await open(page, '#/team/scheduled');
  await expect(content(page)).toContainText('Nothing comes by the clock');
  await page.getByRole('button', { name: 'New agent' }).click();
  const form = page.getByTestId('new-agent');
  await form.getByRole('button', { name: 'Create' }).click();
  await expect(form).toContainText('Give it a name.');
  await expect(form).toContainText('Say what it does.');
  expect(api.of.history.told, 'nothing goes out before it is whole').toEqual([]);
  await form.getByLabel('Name').fill('Evening look');
  await form.getByLabel('What it does').fill('Say what was done today.');
  await form.getByLabel('At', { exact: true }).fill('18:00');
  await form.getByRole('button', { name: 'Create' }).click();
  await expect(page.getByTestId('one-automation')).toContainText('Say what was done today.');
  expect(api.of.history.told[0]).toMatchObject({ team: 'shop', name: 'Evening look', active: true, may: ['lead'], on: {}, when: { clock: { at: '18:00' } } });

  await tab(page, 'kagent').click();
  await page.getByRole('button', { name: 'New agent' }).click();
  await form.getByLabel('Name').fill('Looks at the cluster');
  await form.getByLabel('What it does').fill('Say what is red.');
  await form.getByRole('button', { name: 'Create' }).click();
  await expect(form).toContainText('It needs the address of the card.');
  await form.getByLabel('Address of its card').fill('https://kagent.example.org/api/a2a/crew/looks/.well-known/agent-card.json');
  await form.getByText('A call from outside').click();
  await form.getByRole('button', { name: 'Create' }).click();
  await expect(page.getByTestId('one-automation')).toContainText('Say what is red.');
  expect(api.of.history.told[1]).toMatchObject({ when: { call: true }, on: { agent: { card: 'https://kagent.example.org/api/a2a/crew/looks/.well-known/agent-card.json' } } });
  expect(api.of.history.told[1]).not.toHaveProperty('agent_key');
});

test('somebody else\'s stands there to be seen, and cannot be changed', async ({ page }) => {
  api.sessions = [agent('lead', shop)];
  api.of.history.comes();
  await open(page, '#/team/events/auto-2');
  const it = page.getByTestId('one-automation');
  await expect(it).toContainText('Only Grace can change it.');
  for (const name of ['Run now', 'Switch off', 'Change', 'Delete']) await expect(it.getByRole('button', { name })).toHaveCount(0);
  await expect(it.locator('[data-run]').first(), 'one that was left out did nothing to look at').toContainText('Left out');
  await expect(it.locator('a[data-run]')).toHaveCount(2);
});

test('with the keyboard alone: into a tile, through what there is of it, and back to where one was', async ({ page }) => {
  atWork();
  await open(page);
  const link = tile(page, 'ann-1').getByRole('link');
  await link.focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { name: 'ann', exact: true })).toBeFocused();
  await expect(steps(page)).toBeVisible();
  await page.getByRole('radiogroup', { name: 'What of it' }).getByRole('radio', { name: 'Steps' }).focus();
  await page.keyboard.press('ArrowRight');
  await expect(page.getByRole('radio', { name: 'Made 2' })).toBeChecked();
  await expect(one(page).getByRole('list', { name: 'Made 2' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(one(page)).toHaveCount(0);
  await expect(link).toBeFocused();
});

test('an answer that takes long says so, one that fails says why and is tried again, and what one saw stays', async ({ page }) => {
  atWork();
  api.of.history.past = [gone('p1', { name: 'dev-4' })];
  api.of.history.takes = 5600;
  await open(page, '#/team/finished');
  await expect(content(page).getByRole('status').filter({ hasText: 'finished agents' })).toBeVisible();
  await expect(content(page).locator('.waiting')).toHaveAttribute('data-since', '2');
  await expect(page.getByTestId('finished')).toContainText('dev-4');
  api.of.history.takes = 0;
  api.of.history.no = 'The disk is full.';
  await page.reload();
  await expect(content(page).getByRole('alert')).toContainText('The finished agents cannot be read now');
  await expect(content(page).getByRole('alert')).toContainText('The disk is full.');
  api.of.history.no = '';
  await content(page).getByRole('button', { name: 'Try again' }).click();
  await expect(page.getByTestId('finished')).toContainText('dev-4');
  api.of.history.no = 'The disk is full.';
  await page.getByTestId('finished').getByRole('link', { name: 'dev-4' }).click();
  await expect(one(page).or(page.locator('aside.side')).getByRole('alert')).toContainText('What it did cannot be read now');
  await expect(page.getByTestId('finished'), 'the list stays').toContainText('dev-4');
});

test('sixty at work, a title without an end and a thousand steps: it stands at once, and nothing is wider than the screen', async ({ page }) => {
  api.sessions = Array.from({ length: 60 }, (_, i) => agent(`dev-${i}`, { ...shop, crew: { ticket: { number: i + 1, title: i ? 'The order page' : LONG } } }));
  for (let i = 0; i < 60; i++) api.of.history.steps[`dev-${i}-1`] = work(i + 1);
  api.of.history.steps['dev-0-1'] = Array.from({ length: 1000 }, (_, i) => (i % 40 ? step(i, i % 3 ? 'called' : 'made', { of: i % 3 ? 'command' : 'file', title: i % 7 ? `Step ${i}` : LONG }) : step(i, 'told', { of: 'agent', by: 'lead', title: `Part ${i / 40} ${LONG}` })));
  const speed = await speedOf(page);
  await open(page);
  await expect(page.getByTestId('agent-tile')).toHaveCount(60);
  expect(await fits(page)).toBeLessThanOrEqual(0);
  const { is, pieces, one } = await speed.weighs(() => page.evaluate(async () => {
    const w = window as any, from = performance.now();
    location.hash = '#/team/now/dev-0-1';
    do await w.picture(); while (!document.querySelector('[data-testid="steps"] li') && performance.now() - from < 10_000);
    w.still = true;
    return performance.now() - from;
  }));
  console.log(`MEASURED ${JSON.stringify({ steps: { ms: Math.round(is), pieces, clock: +(is / one).toFixed(1) } })}`);
  // Measured 30 times: at most 4.2 pieces, and 6.2 by the clock; with the page there twice 29 of 30 times at least 4.5.
  expect(pieces, 'how much work it is until its steps stand there').toBeLessThan(4.4 * WORK);
  expect(is / one, 'and by the clock').toBeLessThan(10 * WORK);
  await expect(steps(page).getByRole('heading')).toHaveCount(4);
  expect(await steps(page).locator('li[data-kind]').count(), 'only what one reads is drawn').toBeLessThan(40);
  await steps(page).getByRole('button', { name: '31 steps before' }).first().click();
  await expect(steps(page).locator('section').first().locator('li[data-kind]')).toHaveCount(39);
  expect(await fits(page)).toBeLessThanOrEqual(0);
});

for (const [size, width, height, theme] of [['a phone', 390, 844, 'light'], ['a phone at night', 390, 844, 'dark'], ['a small window', 720, 1000, 'light'], ['a wide window at night', 1440, 900, 'dark']] as const) {
  test(`on ${size} everything fits, can be read and can be tapped`, async ({ page }) => {
    atWork();
    api.of.history.steps['ann-1'].push(step(11, 'made', { of: 'file', title: `web/src/${'a-folder-without-an-end/'.repeat(6)}Card.svelte`, added: 4 }), step(12, 'asked', { title: LONG }));
    api.of.history.past = [gone('p1', { name: 'dev-4', how: 'failed', says: LONG, from: 'p2', next: 'p2' }), gone('p2', { name: LONG.slice(0, 80), kind: 'event' })];
    api.of.history.steps['p1'] = work(4);
    api.of.history.comes();
    await open(page, '#/team', { width, height, theme });
    for (const to of ['now', 'now/ann-1', 'agents', 'scheduled', 'scheduled/auto-1', 'events/auto-2', 'kagent', 'finished', 'finished/p1']) {
      await page.goto(`${api.url}/app/#/team/${to}`);
      const at = to.includes('/') ? page.locator('[data-testid="one-agent"], [data-testid="one-automation"]') : content(page);
      await expect(at.first()).toBeVisible();
      if (/ann|p1/.test(to)) await expect(steps(page)).toBeVisible();
      if (/auto/.test(to)) await expect(at.locator('[data-run]').first()).toBeVisible();
      expect(await fits(page), `${to}: wider than the screen`).toBeLessThanOrEqual(0);
      const root = to.includes('/') ? (width < 900 ? 'dialog[open]' : 'aside.side') : '#content';
      expect(await paleTexts(page, root), `${to}: too pale`).toEqual([]);
      if (width > 700) continue;
      const small = await page.locator(root).evaluate((root) => [...root.querySelectorAll<HTMLElement>('button, a[href], select, input, [role="radio"]')].filter((e) => e.checkVisibility()).flatMap((e) => {
        const box = (e.closest('label') ?? e).getBoundingClientRect(), row = e.closest('[data-line], [data-agent] li, li')?.getBoundingClientRect();
        const high = Math.max(box.height, getComputedStyle(e, '::after').position === 'absolute' || getComputedStyle(e, '::before').position === 'absolute' ? row?.height ?? 0 : 0);
        return high && high < 43.5 ? [`${(e.getAttribute('aria-label') || e.textContent || '').trim().slice(0, 40)}: ${Math.round(high)}`] : [];
      }));
      expect(small, `${to}: too small for a finger`).toEqual([]);
    }
  });
}
