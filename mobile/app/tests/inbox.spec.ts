// The Inbox (docs/adr/0065, 0089): what waits for the person, what they have asked and what is over, apart from the chat. The app
// shows what Agenity says, answers in each form that there is, and keeps an answer until there is a line.
import type { Page } from '@playwright/test';
import filter from '../../../web/src/words/filter.js';
import home from '../../../web/src/words/home.js';
import t from '../../../web/src/words/inbox.js';
import parts from '../../../web/src/words/parts.js';
import { expect, test, type Agenity } from './agenity';
import { front, toBar } from './projects';

const bar = (page: Page) => page.getByRole('tab', { name: /^Inbox/ }), rows = (page: Page) => front(page, 'in-row'), item = (page: Page) => page.getByTestId('in-item').last();
const list = (page: Page, name: string) => page.getByRole('tablist', { name: t.title }).getByRole('tab', { name });
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
const one = (id: string, more: object) => ({ id, kind: 'question', form: 'text', project: 'bookshop', from: 'ada', title: 'What shall it be?', text: 'What shall it be?', shown: `as-${id}`, acts: true, back: true, group: 'time', at: ago(30), ...more });
const lay = ({ state }: Agenity, ...all: any[]) => { state.inbox.push(...all); };

test('what waits stands in the order of Agenity, with the number at the bar, and the way there from Home', async ({ app, agenity }) => {
  lay(agenity, one('n1', { kind: 'news', form: '', title: 'The epic Search is done.', group: 'read', acts: false, unread: true, at: ago(200) }), one('w1', { title: 'Later, please', group: 'later', later: new Date(Date.now() + 9e7).toISOString() }));
  const page = await app('/');
  await expect(bar(page)).toHaveAccessibleName(/4 things wait/);
  const strip = page.getByTestId('waits-for-you');
  await expect(strip.getByRole('listitem')).toHaveCount(3);
  await strip.getByRole('button', { name: parts.allInInbox }).click();
  await expect(rows(page)).toHaveCount(5);
  await expect(rows(page).first()).toContainText('Shall the shipping cost be shown before the sign-in?');
  await expect(rows(page).first()).toContainText(t.holds(1));
  for (const name of [t.groups.waits, t.groups.time, t.groups.read, t.groups.later]) await expect(page.getByRole('list', { name })).toBeVisible();
  await expect(list(page, t.tabs.open)).toHaveText(`${t.tabs.open}4`);
  await expect(page.getByTestId('question'), 'a question has one place, and that is here').toHaveCount(0);
});

test('a question is answered with one tap, the number falls, and it stands in Done', async ({ app, agenity }) => {
  const page = await app('/inbox');
  await rows(page).first().click();
  await expect(item(page)).toContainText('You know what your customers complain about.');
  await expect(item(page)).toContainText('It is shown in the basket.');
  await expect(item(page)).toContainText(t.waits(1, 3));
  agenity.state.refuses = 'The agent that wrote this is gone.';
  await item(page).getByRole('button', { name: 'Before' }).click();
  await expect(item(page).getByRole('alert')).toHaveText('The agent that wrote this is gone.');
  agenity.state.refuses = '';
  await item(page).getByRole('button', { name: 'Before' }).click();
  await expect(item(page).getByText(t.youSaid('Before'))).toBeVisible();
  expect(agenity.state.gave.at(-1)).toEqual({ id: 'q1', choices: ['Before'], shown: 'as-q1' });
  await toBack(page);
  await expect(bar(page)).toHaveAccessibleName(/2 things wait/);
  await expect(rows(page)).toHaveCount(2);
  await list(page, t.tabs.done).click();
  await expect(rows(page)).toHaveCount(1);
  await expect(rows(page)).toContainText(t.youSaid('Before'));
  await rows(page).click();
  await expect(item(page)).toContainText(t.youSaid('Before'));
  await expect(item(page).getByRole('button', { name: 'Before' })).toHaveCount(0);
});
const toBack = (page: Page) => page.getByRole('button', { name: 'Back', exact: true }).last().click();

test('news can offer something, and nothing waits for it', async ({ app, agenity }) => {
  lay(agenity, one('moved', { kind: 'news', form: 'yes', acts: false, back: false, over: 'rule', group: 'read', unread: true, title: 'The end of the bookshop has moved', text: 'The end of the bookshop has moved', choices: ['Draw the new plan'] }));
  const page = await app('/inbox');
  await rows(page).filter({ hasText: 'has moved' }).click();
  await expect(item(page).getByRole('group', { name: t.ifYouWant })).toBeVisible();
  await expect(item(page)).not.toContainText(t.waitsNot);
  await item(page).getByRole('button', { name: 'Draw the new plan' }).click();
  await expect(page.getByTestId('in-said')).toContainText(t.isBeingDone);
  expect(agenity.state.gave.at(-1)).toEqual({ id: 'moved', choices: ['Draw the new plan'], shown: 'as-moved' });
});

test('each form gives exactly what it asks for', async ({ app, agenity }) => {
  lay(agenity, one('many', { form: 'many', choices: ['By post', 'By bike', 'By hand'] }), one('number', { form: 'number', number: { is: 5, from: 1, to: 6, unit: 'minutes' } }), one('date', { form: 'date' }), one('works', { kind: 'task', form: 'proof', choices: ['It works', 'It does not work'] }), one('words', {}), one('file', { kind: 'task', form: 'file' }));
  const page = await app('/inbox/many'), gave = () => agenity.state.gave.at(-1);
  await expect(item(page).getByRole('button', { name: t.send })).toBeDisabled();
  await item(page).getByRole('checkbox', { name: 'By hand' }).click();
  await item(page).getByRole('checkbox', { name: 'By post' }).click();
  await item(page).getByRole('button', { name: t.send }).click();
  await expect.poll(gave).toEqual({ id: 'many', choices: ['By post', 'By hand'], shown: 'as-many' });

  await app('/inbox/number');
  await expect(item(page)).toContainText(t.range(1, 6, 'minutes'));
  await item(page).getByRole('button', { name: t.more, exact: true }).click();
  await expect(item(page).getByRole('button', { name: t.more, exact: true }), 'not more than it may be').toBeDisabled();
  await item(page).getByRole('textbox', { name: t.form.number }).fill('9');
  await expect(item(page).getByRole('button', { name: t.send })).toBeDisabled();
  await item(page).getByRole('textbox', { name: t.form.number }).fill('3');
  await item(page).getByRole('button', { name: t.send }).click();
  await expect.poll(gave).toEqual({ id: 'number', number: 3, shown: 'as-number' });

  await app('/inbox/date');
  await item(page).getByRole('button', { name: 'The day after' }).click();
  await item(page).getByRole('button', { name: '7 days later' }).click();
  const day = await page.evaluate(() => { const d = new Date(); d.setHours(12); d.setDate(d.getDate() + 9); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; });
  await item(page).getByRole('button', { name: t.send }).click();
  await expect.poll(gave).toEqual({ id: 'date', date: day, shown: 'as-date' });

  await app('/inbox/works');
  await item(page).getByRole('button', { name: 'It does not work' }).click();
  await item(page).getByTestId('in-because').fill('The page stays white.');
  await item(page).getByRole('button', { name: 'Send' }).click();
  await expect.poll(gave).toEqual({ id: 'works', choices: ['It does not work'], text: 'The page stays white.', shown: 'as-works' });

  await app('/inbox/words');
  await item(page).getByTestId('in-own').fill('A green one');
  await item(page).getByRole('button', { name: 'Send' }).click();
  await expect.poll(gave).toEqual({ id: 'words', text: 'A green one', shown: 'as-words' });

  await app('/inbox/file'); // the app has no files: it says where, and nothing that does nothing
  await expect(item(page)).toContainText('You give files in Agenity on your computer.');
});

test('what a yes sends stands there one by one, how long it lasts, and what came of it', async ({ app, agenity }) => {
  const nested = '{\n  "harbour": "North",\n  "days": [\n    1,\n    2\n  ]\n}', choices = ['Always here', 'Only this time', 'No'], lasts = '"Always here" lets each agent of this project use it until you take it back under Connectors.';
  const boat = { kind: 'approval', form: 'yes', over: 'rule', title: 'Use rent_boat of Lake?', choices, lasts, facts: [{ name: 'Tool', text: 'rent_boat' }, { name: 'With', text: '{"boat":"Anna"}', rows: [{ name: 'boat', text: 'Anna  the\n  second' }, { name: 'hours', text: '4' }, { name: 'where_it_is_given_back', text: nested }] }] };
  lay(agenity, one('boat', boat));
  const page = await app('/inbox/boat'), pairs = item(page).getByTestId('in-pair');
  await expect(pairs).toHaveCount(3);
  expect(await pairs.evaluateAll((all) => all.map((p) => [...p.children].map((c) => (c as HTMLElement).innerText))), 'each space and each line').toEqual([['boat', 'Anna  the\n  second'], ['hours', '4'], ['where_it_is_given_back', nested]]);
  await expect(item(page), 'and not once more as it is sent').not.toContainText('{"boat"');
  await expect(item(page).getByTestId('in-form')).toContainText(lasts);
  await expect(item(page).getByTestId('in-form')).not.toContainText(t.counts);
  await item(page).getByRole('button', { name: 'Only this time' }).click();
  await expect.poll(() => agenity.state.gave.at(-1)).toEqual({ id: 'boat', choices: ['Only this time'], shown: 'as-boat' });
  await expect(item(page).getByTestId('in-said'), 'the second answer is a yes too').toContainText(t.isBeingDone);
  Object.assign(agenity.state.done.find((d: any) => d.id === 'boat')!, { came: 'The boat is yours until six.' });
  await app('/inbox/boat');
  await expect(item(page).getByTestId('in-said')).toContainText('The boat is yours until six.');
});

test('they can ask back, and it stays open; or put it off until tomorrow, and bring it back', async ({ app, agenity }) => {
  const page = await app('/inbox/q1');
  await item(page).getByTestId('in-say').fill('What did it cost before?');
  await item(page).getByRole('button', { name: 'Send' }).click();
  await expect(item(page).getByTestId('in-thread')).toContainText('What did it cost before?');
  expect(agenity.state.gave.at(-1)).toMatchObject({ id: 'q1', what: 'say', text: 'What did it cost before?' });
  await expect(item(page).getByRole('button', { name: 'Before', exact: true }), 'it is still open').toBeVisible();
  await expect(item(page).getByText('What did it cost before?'), 'and stands there once').toHaveCount(1);
  // Words that are no question are the answer.
  await item(page).getByRole('button', { name: t.laterUntil(t.tomorrow8) }).click();
  await expect(item(page).getByText(/It comes back tomorrow/)).toBeVisible();
  const until = new Date(agenity.state.gave.at(-1).until);
  expect([(until.getUTCHours() + 4) % 24, until.getTime() > Date.now()]).toEqual([8, true]);
  await item(page).getByRole('button', { name: t.now }).click();
  await expect(item(page).getByRole('button', { name: t.laterUntil(t.tomorrow8) })).toBeVisible();
  expect(agenity.state.gave.at(-1)).toMatchObject({ id: 'q1', what: 'later', until: '' });
  await item(page).getByTestId('in-say').fill('Before, and in bold.');
  await item(page).getByRole('button', { name: 'Send' }).click();
  await expect.poll(() => agenity.state.gave.at(-1)).toEqual({ id: 'q1', text: 'Before, and in bold.', shown: 'as-q1' });
});

test('without a line an answer waits, and goes out by itself', async ({ app, agenity }) => {
  const page = await app('/inbox/q1');
  await expect(item(page).getByRole('button', { name: 'Before' })).toBeVisible();
  agenity.away(true);
  await item(page).getByRole('button', { name: 'Before' }).click();
  await expect(item(page).getByText(t.noLine)).toBeVisible();
  await expect(item(page).getByText(t.youSaid('Before'))).toBeVisible();
  agenity.away(false);
  await expect.poll(() => agenity.state.gave.length, { timeout: 20_000 }).toBe(1);
  await expect(item(page).getByText(t.noLine)).toHaveCount(0);
});

test('what they have asked says where it is now, and its answer is read there', async ({ app, agenity }) => {
  lay(agenity, one('b1', { kind: 'asked', to: 'ada', from: 'you', title: 'What would a second shop cost?', text: 'What would a second shop cost?', state: 'works', on: { ticket: 6, title: 'Piece 6' }, acts: false, group: undefined }),
    one('b2', { kind: 'asked', to: 'kim', from: 'you', title: 'Which letters are these?', text: 'Archivo, in three weights.', question: 'Which letters are these?', state: 'answered', answer: { text: 'Archivo, in three weights.', at: ago(4), unread: true }, acts: false, group: undefined, at: ago(60) }));
  const page = await app('/inbox');
  await list(page, t.tabs.asked).click();
  await expect(rows(page)).toHaveCount(2);
  await expect(rows(page).first()).toContainText(t.worksOn(t.ticket(6), 'Piece 6'));
  await expect(rows(page).last()).toContainText('Archivo, in three weights.');
  await rows(page).last().click();
  await expect(item(page).getByRole('heading', { name: t.theAnswer })).toBeVisible();
  await expect(item(page)).toContainText('Archivo, in three weights.');
});

test('a page is looked at and kept, and what is gone is said', async ({ app, agenity }) => {
  const page = await app('/inbox/l1');
  await expect(item(page)).toContainText('One file belongs to it. Open Agenity on your computer to look at it.');
  await item(page).getByRole('button', { name: 'Keep for me' }).click();
  await expect.poll(() => agenity.state.answered.map((a) => [a.id, a.what])).toEqual([['l1', 'keep']]);
  await app('/inbox/never');
  await expect(page.getByRole('heading', { name: t.gone })).toBeVisible();
  await page.getByRole('button', { name: t.toList }).click();
  await expect(page).toHaveURL(/\/inbox$/);
});

test('the one filter: a project, a kind, the same on every place, and also after a start', async ({ app, agenity }) => {
  const page = await app('/inbox'), by = front(page, 'filter-by');
  await expect(rows(page)).toHaveCount(3);
  await front(page, 'filter').click();
  const options = page.getByTestId('filter-list');
  await options.getByRole('button', { name: /^Project/ }).click();
  await options.getByRole('button', { name: /garden-sensors/ }).click();
  await expect(by).toHaveText('garden-sensors');
  await expect(rows(page)).toHaveCount(1);
  await front(page, 'filter').click();
  await options.getByRole('button', { name: new RegExp(`^${t.kind}`) }).click();
  await options.getByRole('button', { name: t.kinds.look }).click();
  await expect(page.getByRole('heading', { name: t.noneOf })).toBeVisible();
  await expect(page.getByRole('button', { name: filter.more }), 'one more kind is chosen').toHaveText(/\+1/);

  await page.getByRole('tab', { name: 'Agents' }).click();
  await expect(by, 'the project holds there too').toHaveText('garden-sensors');
  await expect(front(page, 'chat-row')).toHaveCount(2); // Agenity itself, and noor
  await page.getByRole('tab', { name: 'Home' }).click();
  await expect(page.getByRole('heading', { name: home.called('garden-sensors') })).toBeVisible();
  await page.waitForTimeout(600);
  await page.goto(agenity.at + '/inbox');
  await expect(by, 'after a start too').toHaveText('garden-sensors');
  await expect(page.getByRole('heading', { name: t.noneOf })).toBeVisible();
  await by.getByRole('button', { name: filter.out('garden-sensors') }).click();
  await expect(rows(page), 'of all projects, and still of that kind').toHaveCount(1);
  await expect(rows(page)).toContainText('New drawing of the order page');
});

test('a place of one project has no way to take the project out, and the last used stands on top', async ({ app }) => {
  const page = await app('/board'), by = front(page, 'filter-by');
  await expect(by).toHaveText('bookshop');
  await expect(by.getByRole('button', { name: filter.out('bookshop') })).toHaveCount(0);
  await by.getByRole('button').click();
  await page.getByTestId('filter-list').getByRole('button', { name: /garden-sensors/ }).click();
  await expect(by).toHaveText('garden-sensors');
  await by.getByRole('button').click();
  await page.getByTestId('filter-list').getByRole('button', { name: /bookshop/ }).click();
  await expect(by).toHaveText('bookshop');
  await front(page, 'filter').click();
  await expect(page.getByTestId('filter-list').getByText(filter.lastUsed)).toBeVisible();
  await expect(page.getByTestId('filter-row').first()).toContainText('garden-sensors');
});

test('Chat or Inbox? says the rule, and the Inbox shows what waits now also while the app shows an earlier moment', async ({ app }) => {
  const page = await app('/state');
  await page.getByTestId('burn').click({ position: { x: 130, y: 90 } });
  await toBar(page);
  await bar(page).click();
  await expect(page.getByText('The Inbox shows what waits now.')).toBeVisible();
  await expect(rows(page)).toHaveCount(3);
  await page.getByRole('button', { name: t.how.ask }).click();
  await expect(page.getByTestId('in-how')).toContainText(t.how.first.asks);
  await expect(page.getByTestId('in-how').getByRole('listitem')).toHaveCount(t.how.examples.length);
  await page.getByRole('button', { name: t.how.close }).click();
  await expect(page.getByTestId('in-how')).toHaveCount(0);
});

test('an Agenity without an Inbox shows the questions, the approvals and what there is to look at, as its Home says them', async ({ app, agenity }) => {
  agenity.state.before = true;
  const page = await app('/');
  await expect(bar(page)).toHaveAccessibleName(/2 things wait/);
  await expect(page.getByTestId('waits-for-you')).toContainText(parts.waitForYou(3));
  await page.getByTestId('waits-for-you').getByRole('button', { name: parts.allInInbox }).click();
  const first = page.getByTestId('question').first();
  await expect(first).toContainText('You know what your customers complain about.');
  await first.getByRole('button', { name: 'Before' }).click();
  await expect(page.getByTestId('question')).toHaveCount(1);
  expect(agenity.state.answered).toEqual([{ id: 'q1', what: 'answer', text: 'Before', zone: 240 }]);
  await page.getByRole('button', { name: 'Keep for me' }).click();
  await expect(page.getByText('Kept for you. It stands in the library, with all that is yours.')).toBeVisible();
});
