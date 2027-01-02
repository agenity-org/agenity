// The Inbox (docs/adr/0065): what waits for the person, with a form for each kind of answer; what they have asked; and what is over. In a real browser with a
// stand-in for the daemon.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { chooses, go, tab, withoutLine } from './page';
import { LARGE, speedOf, WORK } from './speed';
import { agent, standIn, type StandIn } from './stand-in';
import { thing } from './stand-in/inbox';

const SCREENS = { phone: { width: 390, height: 844 }, middle: { width: 720, height: 1000 }, computer: { width: 1440, height: 900 } };
const REPO = 'https://git.example.org/ada/shop', soon = (minutes: number) => new Date(Date.now() + minutes * 60_000).toISOString(), ago = (minutes: number) => soon(-minutes);

let api: StandIn;
let pageErrors: string[];
const its = () => api.of.inbox;
const sent = () => its().sent;

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('lead', { team: 'shop', repo_url: REPO, plan: { goal: 'x' } }), agent('reader-lead', { team: 'reader', repo_url: REPO, plan: { goal: 'x' } })];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

async function open(page: Page, { size = SCREENS.computer, theme = 'light', to = '#/inbox' } = {}) {
  await page.setViewportSize(size);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); localStorage.setItem('ws-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
}
const rows = (page: Page) => page.getByTestId('in-row');
const row = (page: Page, title: string) => rows(page).filter({ hasText: title });
const item = (page: Page) => page.getByTestId('in-item');
const form = (page: Page) => page.getByTestId('in-form');
const says = (page: Page) => page.getByTestId('in-say-box');

test('who answers while the first agent has only just begun keeps what they have ticked', async ({ page }) => {
  await page.route('**/api/v1/sessions', (r) => r.fulfill({ json: { sessions: [] } })); // the list does not name it yet
  its().list = [thing('question', 'On which evenings is the kitchen open?', { form: 'many', choices: ['Monday', 'Tuesday', 'Wednesday'] })];
  api.itself = { state: 'starts' };
  await open(page, { size: SCREENS.phone });
  await row(page, 'On which evenings').click();
  await form(page).getByLabel('Monday').check();
  api.itself = { state: 'off' };
  const asked = page.waitForResponse('**/api/v1/chats');
  api.news();
  await asked;
  await form(page).getByLabel('Wednesday').check();
  await form(page).getByRole('button', { name: 'Send the answer' }).click();
  await expect(page.getByTestId('in-said')).toContainText('You said: Monday, Wednesday');
});

/** What an ordinary day lays there. */
function day() {
  const list = [
    thing('question', 'Which bank account gets the payments of the shop?', { form: 'one', choices: ['The one of the company', 'A new one'], holds: { tickets: 2, points: 8 }, ticket: 41, ticket_title: 'Pay with a card', due: soon(240), why: 'Only you know the accounts.', meanwhile: 'I go on with the order page.', ago: 20 }),
    thing('approval', 'Send the invitation to 214 readers', { project: 'reader', from: 'reader-lead', choices: ['Send it', 'Do not send it'], facts: [{ name: 'Reaches', text: '214 people' }, { name: 'With', text: 'The mail account of the project' }], shown: 'abc', holds: { tickets: 1 }, ago: 12 }),
    thing('task', 'Take a picture of the parcel with your phone', { form: 'file', due: soon(60 * 30), ago: 70 }),
    thing('look', 'The order page is ready', { files: [{ name: 'order.html', size: 900 }], ago: 90 }),
    thing('answer', 'When is the order page ready?', { question: 'When is the order page ready?', asked: ago(60), text: 'Tomorrow at noon. The form is there, the check of the card is missing.', says: 'Tomorrow at noon. The form is there, the check of the card is missing.', ago: 5 }),
    thing('news', 'The epic Settings is done, 33 tickets', { ago: 200, from: 'Agenity' }),
    thing('question', 'Shall the logo move to the left?', { form: 'one', choices: ['Left', 'Middle'], later: soon(60 * 20), unread: false, ago: 300 }),
    thing('answer', 'Which tickets are open for the release?', { to: 'lead', state: 'works', got: ago(3), on: { ticket: 12, title: 'Count what is open' }, about: soon(20), ago: 4, unread: false }),
    thing('answer', 'What does the host cost in a month?', { to: 'reader-lead', from: 'reader-lead', project: 'reader', state: 'answered', answer: { text: 'It costs 5 euros.', at: ago(30), unread: true }, text: 'It costs 5 euros.', question: 'What does the host cost in a month?', asked: ago(80), ago: 80, unread: false }),
  ];
  its().list = list;
  return list;
}

for (const [screen, theme] of [['phone', 'light'], ['phone', 'dark'], ['middle', 'light'], ['computer', 'light'], ['computer', 'dark']] as const) {
  test(`the Inbox of an ordinary day, ${screen}, ${theme}`, async ({ page }, info) => {
    day();
    await open(page, { size: SCREENS[screen], theme });
    // What holds somebody up stands first, and each group says how many there are.
    await expect(page.getByTestId('inbox').getByRole('heading', { level: 2 })).toHaveText(['Somebody waits for you2', 'Has time2', 'To read2', 'Later1']);
    await expect(rows(page)).toHaveCount(7);
    await expect(row(page, 'Which bank account')).toContainText('2 tickets wait');
    await expect(row(page, 'Which bank account').getByText('New to you.')).toBeAttached();
    await expect(row(page, 'Shall the logo').getByText('New to you.')).toHaveCount(0);
    await expect(tab(page, 'For me')).toHaveText(/6/); // the number is that of the daemon: what was put off does not count
    expect(await paleTexts(page, '#content')).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: info.outputPath(`in-list-${screen}-${theme}.png`) });

    await row(page, 'Send the invitation').click();
    await expect(page.getByRole('heading', { name: 'Send the invitation to 214 readers' })).toBeFocused();
    await expect(form(page).getByRole('button')).toHaveText(['Send it', 'Do not send it']);
    await expect(item(page)).toContainText('214 people');
    expect(await paleTexts(page, screen === 'phone' || screen === 'middle' ? '.sheet' : '.side')).toEqual([]);
    const small = await item(page).locator('button, a, input, textarea').evaluateAll((all) => all.filter((e) => { const r = e.getBoundingClientRect(); return r.width && r.height && r.height < 44 && !e.closest('.words'); }).map((e) => `${e.textContent} ${e.getBoundingClientRect().height}`));
    expect(small, 'a finger finds each of them').toEqual([]);
    await page.waitForTimeout(300); // the sheet has come up
    await page.screenshot({ path: info.outputPath(`in-item-${screen}-${theme}.png`) });
  });
}

test('one opens it, answers it with a tap, and it stays there until one leaves it', async ({ page }) => {
  const [bank] = day();
  await open(page);
  await row(page, 'Which bank account').click();
  await expect(page).toHaveURL(/#\/inbox\/open\/in-/);
  await expect.poll(() => bank.unread).toBe(false); // whoever has it open has read it
  await expect(item(page)).toContainText('2 tickets (8 points) wait for it. Everything else goes on.');
  await expect(item(page)).toContainText('Until then: I go on with the order page.');
  await expect(item(page).getByRole('link', { name: '#41' })).toBeVisible();
  await form(page).getByRole('button', { name: 'The one of the company' }).click();
  await expect(page.getByTestId('in-said')).toContainText('You said: The one of the company');
  expect(sent()).toMatchObject([{ of: bank.id, does: 'answer', choices: ['The one of the company'] }]);
  expect(await page.evaluate(() => document.activeElement?.closest('.side') !== null), 'the keyboard is not lost with the button').toBe(true);
  await expect(row(page, 'Which bank account')).toBeVisible();
  await expect(tab(page, 'For me')).toHaveText(/5/);
  await page.keyboard.press('Escape');
  await expect(item(page)).toHaveCount(0);
  await expect(row(page, 'Which bank account')).toHaveCount(0);
  await tab(page, 'Done').click();
  await expect(row(page, 'Which bank account')).toBeVisible();
});

test('with the keyboard alone: to one, its answer, and back to where one was', async ({ page }) => {
  day();
  await open(page);
  await expect(rows(page)).toHaveCount(7);
  await row(page, 'Send the invitation').focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { name: 'Send the invitation to 214 readers' })).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(item(page)).toHaveCount(0);
  await expect(row(page, 'Send the invitation')).toBeFocused();
});

test('each kind of answer has its form, and gives exactly that', async ({ page }) => {
  const all = [
    thing('question', 'Which languages come first?', { form: 'many', choices: ['English', 'German', 'French'], ago: 1 }),
    thing('question', 'How many days may it take?', { form: 'number', number: { is: 3, step: 1, from: 1, to: 5, unit: 'days' }, ago: 2 }),
    thing('question', 'When does the shop open?', { form: 'date', ago: 3 }),
    thing('task', 'Give me the price list', { form: 'file', ago: 4 }),
    thing('question', 'What is the shop called?', { form: 'text', ago: 5 }),
    thing('approval', 'Does the card payment work?', { form: 'proof', proof: true, choices: ['It works', 'Not yet'], ticket: 7, ago: 6 }),
    thing('approval', 'Delete the old pictures', { choices: ['Delete them', 'Keep them'], shown: 'sign-1', over: 'acp', ago: 7 }),
  ];
  its().list = all;
  await open(page);
  const opens = (title: string) => row(page, title).click();

  await opens('Which languages');
  await expect(form(page).getByRole('button', { name: 'Send the answer' })).toBeDisabled();
  await form(page).getByLabel('French').check();
  await form(page).getByLabel('English').check();
  await form(page).getByRole('button', { name: 'Send the answer' }).click();
  await expect(page.getByTestId('in-said')).toContainText('You said: English, French');

  await opens('How many days');
  await expect(form(page)).toContainText('From 1 to 5 days');
  await form(page).getByRole('button', { name: 'One more' }).click();
  await form(page).getByRole('button', { name: 'Send the answer' }).click();
  await expect(page.getByTestId('in-said')).toContainText('You said: 4 days');

  await opens('When does the shop');
  await form(page).getByLabel('Which day').fill('2027-01-08');
  await form(page).getByRole('button', { name: 'Send the answer' }).click();
  await expect(page.getByTestId('in-said')).toContainText('2027-01-08');

  await opens('Give me the price list');
  await page.getByTestId('in-files').setInputFiles({ name: 'prices.csv', mimeType: 'text/csv', buffer: Buffer.from('a;1') });
  await expect(form(page)).toContainText('prices.csv, 3 bytes');
  await form(page).getByRole('button', { name: 'Send the answer' }).click();
  await expect(page.getByTestId('in-said')).toContainText('prices.csv');

  await opens('What is the shop called');
  await page.getByTestId('in-own-box').fill('The Bakery');
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('in-said')).toContainText('You said: The Bakery');

  await opens('Does the card payment work');
  await form(page).getByRole('button', { name: 'Not yet' }).click();
  await page.getByTestId('in-own-box').fill('The card is refused');
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('in-said')).toContainText('The card is refused');

  await opens('Delete the old pictures');
  await expect(form(page)).toContainText('Your yes counts once, for exactly what stands here.');
  await expect(item(page)).toContainText('stands still until you answer');
  await form(page).getByRole('button', { name: 'Delete them' }).click();
  await expect(page.getByTestId('in-said')).toContainText('You said: Delete them');

  expect(sent().map(({ of, id, by, zone, ...rest }: any) => rest)).toEqual([
    { does: 'answer', choices: ['English', 'French'] }, { does: 'answer', number: 4 }, { does: 'answer', date: '2027-01-08' }, { does: 'answer', files: [{ name: 'prices.csv', data: Buffer.from('a;1').toString('base64') }] },
    { does: 'answer', text: 'The Bakery' }, { does: 'answer', choices: ['Not yet'], text: 'The card is refused' }, { does: 'answer', choices: ['Delete them'], shown: 'sign-1' },
  ]);
});

test('news can offer something, and nothing waits for it', async ({ page }, info) => {
  its().list = [thing('news', 'The end of shop has moved', { form: 'yes', over: 'rule', from: 'Agenity', back: false, shown: 'sign-9', text: 'The work left now ends 3 days after the plan. Nothing waits for you: the plan stays until you draw a new one.', choices: ['Draw the new plan'] })];
  await open(page);
  await row(page, 'The end of shop').click();
  await expect(form(page)).toContainText('If you want');
  await expect(item(page)).not.toContainText('Tomorrow');
  await expect(item(page)).not.toContainText('Your yes');
  await page.screenshot({ path: info.outputPath('asked-news-1440.png') });
  await page.setViewportSize(SCREENS.phone);
  await page.screenshot({ path: info.outputPath('asked-news-390.png'), animations: 'disabled' });
  await expect(says(page)).toHaveCount(0);
  await form(page).getByRole('button', { name: 'Draw the new plan' }).click();
  await expect(page.getByTestId('in-said')).toContainText('It is being done now.');
  expect(sent().map(({ choices, shown }) => ({ choices, shown }))).toEqual([{ choices: ['Draw the new plan'], shown: 'sign-9' }]);
});

test('one can ask back, and it stays open; own words are an answer', async ({ page }) => {
  const [bank] = day();
  await open(page);
  await row(page, 'Which bank account').click();
  await says(page).fill('Which ones are there?');
  await page.keyboard.press('Enter');
  await expect(item(page).getByRole('region', { name: 'What was said about it' })).toContainText('Which ones are there?');
  await expect(form(page)).toBeVisible();
  await expect.poll(() => sent()[0] ?? {}).toMatchObject({ does: 'say', text: 'Which ones are there?' }); // it stands there before the daemon has it
  bank.thread.push({ id: 'm-1', from: 'lead', text: 'One of the company and one of yours.', at: ago(0) });
  api.news();
  await expect(item(page)).toContainText('One of the company and one of yours.');
  await says(page).fill('Take the one that has less in it');
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('in-said')).toContainText('You said: Take the one that has less in it');
  // Whoever is gone cannot be asked back, and it says so.
  its().list.push(thing('approval', 'Close the old shop', { choices: ['Close it', 'Leave it'], back: false }));
  api.news();
  await row(page, 'Close the old shop').click();
  await expect(item(page)).toContainText('Nobody is there any more whom you could ask back.');
  await expect(says(page)).toHaveCount(0);
});

test('not now: it comes back tomorrow, and can be brought back at once', async ({ page }) => {
  const [bank] = day();
  await open(page);
  await row(page, 'Which bank account').click();
  await item(page).getByRole('button', { name: 'Come back Tomorrow 08:00' }).click();
  await expect(item(page)).toContainText('It comes back tomorrow 08:00');
  await expect(page.getByRole('heading', { name: 'Later 2' })).toBeVisible();
  expect(new Date(bank.later).getHours()).toBe(8);
  await item(page).getByRole('button', { name: 'Bring it back now' }).click();
  await expect(page.getByRole('heading', { name: 'Later 1' })).toBeVisible();
});

test('what one has asked says who has it and by when, and the answer stands below the question', async ({ page }, info) => {
  day();
  await open(page, { to: '#/inbox/asked' });
  await expect(rows(page)).toHaveCount(2);
  await expect(row(page, 'Which tickets are open')).toContainText('Works on #12, Count what is open');
  await expect(row(page, 'Which tickets are open').locator('time')).toHaveText(/^about /);
  await expect(row(page, 'What does the host cost')).toContainText('It costs 5 euros.');
  await expect(row(page, 'What does the host cost')).toContainText('You have not read it yet');
  await page.screenshot({ path: info.outputPath('in-asked-computer.png') });
  await row(page, 'Which tickets are open').click();
  await expect(item(page)).toContainText('The answer will stand here, below your question.');
  await expect(item(page)).toContainText('The answer is there about');
  await page.screenshot({ path: info.outputPath('in-asked-one-computer.png') });
  await row(page, 'What does the host cost').click();
  await expect(item(page).getByRole('heading', { name: 'The answer' })).toBeVisible();
  await expect(item(page)).toContainText('It costs 5 euros.');
  await expect(row(page, 'What does the host cost')).toContainText('You have read it');
  // Nobody has measured it: then it says that, and no hour.
  its().list.push(thing('answer', 'Is the backup there?', { to: 'lead', state: 'works', ago: 1, unread: false }));
  api.news();
  await row(page, 'Is the backup there').click();
  await expect(item(page)).toContainText('How long it takes is not known.');
  await expect(row(page, 'Is the backup there').locator('time')).not.toHaveText(/about/);
});

test('one kind alone, one project alone, and the numbers are those of the daemon', async ({ page }) => {
  day();
  await open(page);
  await chooses(page, 'Kind', 'Approvals');
  await expect(rows(page)).toHaveCount(1);
  await expect(page).toHaveURL(/kind=approval/);
  await chooses(page, 'Kind', 'News');
  await expect(rows(page)).toHaveText([/The epic Settings is done/]);
  await page.goto(`${api.url}/app/?project=reader#/inbox`);
  await expect(rows(page)).toHaveCount(1);
  await expect(tab(page, 'For me')).toHaveText(/1/);
  await page.goto(`${api.url}/app/?project=reader&kind=task#/inbox`);
  await expect(page.getByText('Nothing of this kind')).toBeVisible();
  await page.getByRole('button', { name: 'Show every kind' }).click();
  await expect(rows(page)).toHaveCount(1);
});

test('the rule can be read: chat or Inbox, with an example of each', async ({ page }, info) => {
  day();
  await open(page);
  await page.getByRole('button', { name: 'Chat or Inbox?' }).click();
  await expect(page.getByTestId('in-how').getByRole('row')).toHaveCount(12);
  expect(await paleTexts(page, '#content')).toEqual([]);
  await page.screenshot({ path: info.outputPath('in-how-computer.png'), fullPage: true });
  await page.getByRole('button', { name: 'Back to the Inbox' }).click();
  await expect(rows(page)).toHaveCount(7);
  await row(page, 'Which bank account').click();
  await item(page).getByRole('button', { name: 'How did this get here?' }).click();
  await expect(item(page)).toContainText('It stands here because only you can answer it');
});

test('what is over is there page by page, with what one has kept', async ({ page }) => {
  its().list = Array.from({ length: 130 }, (_, n) => thing('question', `Question ${n + 1} of old`, { ended: ago(100 + n), how: 'answered', said: 'Yes', acts: true, unread: false }));
  its().list.push(thing('question', 'Nobody needs it', { ended: ago(50), how: 'closed', unread: false }));
  await open(page, { to: '#/inbox/done' });
  await expect(rows(page)).toHaveCount(100);
  await page.getByRole('button', { name: 'Show older ones' }).click();
  await expect(rows(page)).toHaveCount(131);
  await expect(page.getByRole('button', { name: 'Show older ones' })).toHaveCount(0);
  await expect(row(page, 'Question 1 of old').first(), 'what one has said is seen without opening it').toContainText('You said: Yes');
  await expect(row(page, 'Nobody needs it')).not.toContainText('You said');
  await row(page, 'Nobody needs it').click();
  await expect(page.getByTestId('in-said')).toContainText('Nobody needs it any more.');
  await expect(page.getByRole('button', { name: 'Kept for you' })).toBeVisible();
});

test('what one has chosen and what one wrote to it are two sentences', async ({ page }) => {
  its().list = [thing('question', 'Does it work?', { ended: ago(5), how: 'answered', said: 'It does not work\nIt says Done, and the list is empty.', acts: true, unread: false })];
  await open(page, { to: '#/inbox/done' });
  await row(page, 'Does it work?').click();
  await expect(page.getByTestId('in-said')).toContainText('You said: It does not work. It says Done, and the list is empty.');
});

// ─── when it does not go as it should ───

test('an empty Inbox says what will stand there', async ({ page }, info) => {
  await open(page, { size: SCREENS.phone });
  await expect(page.getByText('Nothing waits for you', { exact: true })).toBeVisible();
  await page.screenshot({ path: info.outputPath('in-empty-phone.png') });
  await tab(page, 'I asked').click();
  await expect(page.getByText('You have not asked anything yet')).toBeVisible();
});

test('without a line the answer waits and goes out by itself, once', async ({ page, context }) => {
  const [bank] = day();
  await open(page);
  await row(page, 'Which bank account').click();
  await expect(form(page)).toBeVisible();
  await withoutLine(page);
  await form(page).getByRole('button', { name: 'A new one' }).click();
  await expect(item(page)).toContainText('It waits for the line and goes out by itself.');
  expect(bank.ended).toBeUndefined();
  await context.setOffline(false);
  await expect(page.getByTestId('in-said')).toContainText('You said: A new one', { timeout: 15_000 });
  expect(sent()).toHaveLength(1);
});

test('the line goes when the answer has just arrived: the question does not come back', async ({ page, context }) => {
  const [bank] = day();
  await open(page);
  await row(page, 'Which bank account').click();
  await expect(form(page)).toBeVisible();
  await page.route('**/inbox/*/answer', async (route) => { const response = await route.fetch(); await withoutLine(page); await route.fulfill({ response }); });
  await form(page).getByRole('button', { name: 'A new one' }).click();
  await expect(page.getByTestId('no-line')).toBeVisible(); // the page knows that there is no line, and what it asked again meanwhile was answered with what it knew
  expect(bank.ended).toBeTruthy();
  await page.waitForTimeout(300);
  await expect(item(page)).toContainText('You said: A new one', { timeout: 1 });
  await expect(form(page)).toHaveCount(0, { timeout: 1 });
  await context.setOffline(false);
  await expect(page.getByTestId('in-said')).toContainText('You said: A new one', { timeout: 15_000 });
  expect(sent()).toHaveLength(1);
});

test('what the daemon does not take stands in the box again, with the reason', async ({ page }) => {
  day();
  await open(page);
  await row(page, 'Which bank account').click();
  its().no = 'This has changed since you saw it.';
  await says(page).fill('The one in the north');
  await page.keyboard.press('Enter');
  await expect(item(page).getByRole('alert')).toHaveText('This has changed since you saw it.');
  await expect(says(page)).toHaveValue('The one in the north');
  its().no = '';
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('in-said')).toContainText('You said: The one in the north');
  // Another device was faster: it says what was answered there.
  const late = thing('question', 'Blue or green?', { form: 'one', choices: ['Blue', 'Green'] });
  its().list.push(late);
  api.news();
  await row(page, 'Blue or green?').click();
  await expect(form(page)).toBeVisible();
  Object.assign(late, { ended: ago(0), how: 'answered', said: 'Green', chose: ['Green'] });
  await form(page).getByRole('button', { name: 'Blue' }).click();
  await expect(page.getByTestId('in-said')).toContainText('You said: Green');
  await page.goto(`${api.url}/app/#/inbox/open/nothing`);
  await expect(page.getByText('This is not there any more')).toBeVisible();
});

test('the daemon takes five seconds: it says that it loads, and what was known stands there at once', async ({ page }) => {
  day();
  await open(page);
  await expect(rows(page)).toHaveCount(7);
  await page.route('**/api/v1/inbox?*', async (route) => { await new Promise((r) => setTimeout(r, 5000)); await route.continue(); });
  await tab(page, 'I asked').click();
  await expect(page.getByText('Looking up your Inbox …')).toBeVisible();
  await tab(page, 'For me').click();
  await expect(rows(page)).toHaveCount(7, { timeout: 1000 });
  await page.unroute('**/api/v1/inbox?*');
});

test('500 things and a very long title: it is there at once, and nothing runs out of the page', async ({ page }) => {
  its().list = Array.from({ length: 500 }, (_, n) => thing(['question', 'task', 'approval', 'look', 'news'][n % 5], n === 3 ? `${'Avery'.repeat(60)} ${'long title '.repeat(20)}` : `Thing ${n}`, { ago: n + 1, holds: n % 7 === 0 ? { tickets: 1 } : undefined }));
  const speed = await speedOf(page);
  await open(page, { size: SCREENS.phone, to: '#/library' });
  await expect(page.locator('#content')).toHaveAttribute('data-place', 'library');
  await go(page, 'Inbox');
  await expect(rows(page)).toHaveCount(500);
  await page.evaluate(() => { location.hash = '#/inbox/done'; });
  await expect(rows(page)).toHaveCount(0);
  const { is, pieces, one } = await speed.weighs(() => page.evaluate(async () => {
    const w = window as any, from = performance.now();
    location.hash = '#/inbox/open';
    do await w.picture(); while (document.querySelectorAll('[data-testid="in-row"]').length !== 500 && performance.now() - from < 10_000);
    w.still = true;
    return performance.now() - from;
  }), LARGE);
  console.log(`MEASURED ${JSON.stringify({ inbox: { ms: Math.round(is), pieces, clock: +(is / one).toFixed(1) } })}`);
  // Measured 30 times: at most 1.75 pieces, and 2.3 by the clock; with the page there twice at least 2.3 and 2.4.
  expect(pieces, 'how much work 500 things are').toBeLessThan(2 * WORK);
  expect(is / one, 'and by the clock').toBeLessThan(4 * WORK);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
  const long = await row(page, 'AveryAvery').boundingBox();
  expect(long!.height).toBeLessThan(200);
});

test('what an agent wrote runs nothing here', async ({ page }) => {
  its().list = [thing('question', 'Is <img src=x onerror="window.ran=1"> good?', { text: '<script>window.ran=1</script> [press](javascript:window.ran=1) <b onclick="window.ran=1">this</b>', facts: [{ name: '<i>What</i>', text: '<img src=x onerror="window.ran=1">' }] })];
  await open(page);
  await row(page, 'Is <img').click();
  await expect(item(page)).toContainText('<i>What</i>');
  expect(await page.evaluate(() => (window as any).ran)).toBeUndefined();
  expect(await item(page).locator('a[href^="javascript"]').count()).toBe(0);
});

for (const [screen, theme] of [['phone', 'dark'], ['computer', 'light']] as const) test(`what a yes sends stands there one by one, ${screen}, ${theme}`, async ({ page }, info) => {
  const nested = '{\n  "harbour": "North",\n  "days": [\n    1,\n    2\n  ]\n}';
  its().list = [thing('approval', 'Use rent_boat of Lake?', { choices: ['Always here', 'Only this time', 'No'], facts: [{ name: 'Tool', text: 'rent_boat' }, { name: 'With', text: '{}', rows: [{ name: 'boat', text: 'Anna  the\n  second' }, { name: 'hours', text: '4' }, { name: 'where_it_is_given_back', text: nested }] }, { name: 'What Lake says of it', text: 'Rent a boat for some hours.' }] })];
  await open(page, { size: SCREENS[screen], theme });
  await row(page, 'Use rent_boat').click();
  const all = item(page).getByLabel('What it means');
  const names = all.locator('dl dt'), values = all.locator('dl dd');
  await expect(names).toHaveText(['boat', 'hours', 'where_it_is_given_back']);
  expect(await values.evaluateAll((those) => those.map((one) => (one as HTMLElement).innerText)), 'each space and each line').toEqual(['Anna  the\n  second', '4', nested]);
  expect(await item(page).evaluate((one) => one.scrollWidth - one.clientWidth), 'nothing beside the sheet').toBeLessThanOrEqual(0);
  expect(await paleTexts(page, '[data-testid="in-item"]')).toEqual([]);
  await page.screenshot({ path: info.outputPath(`used-rows-${screen}-${theme}.png`) });
});
