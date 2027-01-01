// What the Inbox says elsewhere on the page (docs/adr/0065): the strip at Home, the bell, the card when something comes, when to tell the person, and what of it a
// conversation shows. In a real browser with a stand-in for the daemon.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, chosen, go, opensFilter, place, withTalk } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { thing } from './stand-in/inbox';

const SCREENS = { phone: { width: 390, height: 844 }, middle: { width: 720, height: 1000 }, computer: { width: 1440, height: 900 } };
const REPO = 'https://git.example.org/ada/shop', ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

let api: StandIn;
let pageErrors: string[];
const its = () => api.of.inbox;

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('lead', { team: 'shop', repo_url: REPO, plan: { goal: 'x' } }), agent('reader-lead', { team: 'reader', repo_url: REPO, plan: { goal: 'x' } })];
  for (const name of ['shop', 'reader']) api.home[name] = { says: '4 of 9 points are proven.', lead: name === 'shop' ? 'lead' : 'reader-lead', proven: 4, of: 9 };
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

async function open(page: Page, { size = SCREENS.computer, theme = 'light', to = '' } = {}) {
  await page.setViewportSize(size);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); localStorage.setItem('ws-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await place(page, 'Home').waitFor();
}
const strip = (page: Page) => page.getByTestId('waits-for-you'), bell = (page: Page) => page.getByTestId('bell'), list = (page: Page) => page.getByTestId('bell-list'), notice = (page: Page) => page.getByTestId('in-notice');
/** The thing itself is open, with its form. */
async function shows(page: Page, title: string) { await expect(page.getByTestId('in-item')).toBeVisible(); await expect(page.getByRole('heading', { name: title, exact: true })).toBeVisible(); }
const comes = (kind: string, title: string, more: any = {}) => { const is = thing(kind, title, { ago: 0, ...more }); its().list.push(is); api.news(); return is; };
/** Nothing runs out of the page, is pale, or too small for a finger. */
async function isRight(page: Page, root: string) {
  await page.evaluate(() => Promise.all(document.getAnimations().filter((a) => a.effect!.getTiming().iterations !== Infinity).map((a) => a.finished)));
  expect(await page.evaluate(() => document.documentElement.scrollWidth), 'nothing stands out of the screen').toBeLessThanOrEqual(page.viewportSize()!.width);
  expect(await paleTexts(page, root), 'texts that are hard to read').toEqual([]);
  expect(await page.locator(root).evaluate((top) => [...top.querySelectorAll('button, a, label')].filter((b) => { const r = b.getBoundingClientRect(); return r.width > 0 && r.height < 43.5; }).map((b) => b.textContent)), 'too small for a finger').toEqual([]);
}
const LONG = 'Which of the two addresses do the letters go to, the one of the shop in the old town or the one of the store behind the station, where nobody is on Mondays?';
function day() {
  its().list = [
    thing('question', LONG, { form: 'one', choices: ['Shop', 'Store'], holds: { tickets: 2 }, ago: 20 }),
    thing('approval', 'Send the invitation to 214 readers', { project: 'reader', from: 'reader-lead', choices: ['Send it', 'Do not send it'], ago: 12 }),
    thing('task', 'Take a picture of the parcel', { form: 'file', ago: 70, unread: false }),
    thing('answer', 'When is the order page ready?', { text: 'Tomorrow at noon.', ago: 5 }),
    ...[1, 2, 3, 4, 5].map((n) => thing('news', `The epic number ${n} is done`, { ago: 200 + n, from: 'Agenity' })),
  ];
}

for (const [screen, theme] of [['phone', 'light'], ['phone', 'dark'], ['middle', 'light'], ['computer', 'light'], ['computer', 'dark']] as const) {
  test(`Home, the bell and the bar say the same number, ${screen}, ${theme}`, async ({ page }, info) => {
    day();
    await open(page, { size: SCREENS[screen], theme });
    // The first three of nine, what holds somebody up before all else, and the way to all.
    await expect(strip(page).getByRole('heading')).toHaveText('9 wait for you');
    await expect(strip(page).getByRole('listitem')).toHaveText([/Which of the two addresses/, /Send the invitation/, /Take a picture/]);
    await expect(strip(page)).toBeInViewport({ ratio: 1 });
    await expect(place(page, 'Inbox')).toHaveAccessibleName(/9/);
    await expect(bell(page)).toHaveAccessibleName('What is new: 9 things wait for you');
    await page.screenshot({ path: info.outputPath(`around-home-${screen}-${theme}.png`), animations: 'disabled' });
    await bell(page).click();
    await expect(list(page).getByRole('heading')).toHaveText('9 in your Inbox');
    await expect(list(page).getByTestId('bell-row'), 'the first seven').toHaveCount(7);
    await expect(list(page).getByTestId('bell-row').first()).toContainText('Which of the two addresses');
    await expect(list(page).getByTestId('bell-row').filter({ hasText: 'parcel' }).getByText('unread')).toHaveCount(0);
    await isRight(page, '[data-testid="bell-list"]');
    await page.screenshot({ path: info.outputPath(`around-bell-${screen}-${theme}.png`), animations: 'disabled' });
    await list(page).getByRole('link', { name: 'When to tell me' }).click();
    await expect(page).toHaveURL(/#\/me\/tell/);
    await expect(page.getByTestId('tells').getByRole('checkbox')).toHaveCount(18);
    await isRight(page, '#content');
    await page.screenshot({ path: info.outputPath(`around-tells-${screen}-${theme}.png`), animations: 'disabled' });
  });
}

test('from the bell and from Home one is at the thing itself with one tap', async ({ page }) => {
  day();
  await open(page);
  await bell(page).click();
  await list(page).getByRole('link', { name: /Send the invitation/ }).click();
  await expect(list(page)).toHaveCount(0);
  await shows(page, 'Send the invitation to 214 readers');
  await go(page, 'Home');
  await strip(page).getByRole('link', { name: /Take a picture/ }).click();
  await shows(page, 'Take a picture of the parcel');
  await go(page, 'Home');
  await bell(page).click();
  await list(page).getByRole('link', { name: 'To the Inbox' }).click();
  await expect(page.getByTestId('in-row')).toHaveCount(9);
});

test('one project alone says what waits in it, and its name says how much', async ({ page }) => {
  day();
  await open(page);
  const its = (await opensFilter(page)).getByRole('link', { name: /reader/i });
  await expect(its).toHaveAccessibleName(/1/);
  await its.click();
  await expect(chosen(page)).toHaveAccessibleName(/reader.*1/i);
  await expect(strip(page).getByRole('heading')).toHaveText('1 waits for you');
  await expect(strip(page).getByRole('listitem')).toHaveText([/Send the invitation/]);
});

test('nothing waits in the project that is chosen: the Inbox says where something does, and one tap shows it', async ({ page }) => {
  day();
  its().list = its().list.filter((i: any) => i.project !== 'reader');
  await open(page);
  await (await opensFilter(page)).getByRole('link', { name: /reader/i }).click();
  await place(page, 'Inbox').click();
  const none = page.getByTestId('inbox').locator('.empty');
  await expect(none.getByRole('heading')).toHaveText('Nothing waits for you in reader');
  await expect(none).toContainText('8 things wait in other projects.');
  await none.getByRole('link', { name: 'Show all projects' }).click();
  await expect(page.getByTestId('inbox').getByText('Take a picture of the parcel')).toBeVisible();
});

test('nothing waits: no strip and no number, and the bell says so', async ({ page }) => {
  await open(page);
  await expect(page.getByTestId('numbers')).toBeVisible();
  await expect(strip(page)).toHaveCount(0);
  await expect(bell(page)).toHaveAccessibleName('What is new');
  await bell(page).click();
  await expect(list(page).getByRole('heading')).toHaveText('Nothing waits for you');
  await expect(list(page).getByTestId('bell-row')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(bell(page), 'the keyboard is where it was').toBeFocused();
});

test('the daemon does not answer: the bell says it, and what stood at Home stays', async ({ page }) => {
  day();
  await open(page);
  await expect(strip(page)).toBeVisible();
  await page.route('**/api/v1/inbox?*', (r) => r.abort());
  await bell(page).click();
  await expect(list(page).getByRole('alert')).toBeVisible();
  await expect(strip(page).getByRole('listitem')).toHaveCount(3);
});

for (const screen of ['phone', 'computer'] as const) test(`something comes while one is elsewhere: a card says it once, ${screen}`, async ({ page }, info) => {
  day(); // waited before, and is no news
  await open(page, { size: SCREENS[screen], to: '?project=shop#/board' });
  await expect(bell(page)).toHaveAccessibleName(/9 things/);
  await expect(notice(page)).toHaveCount(0);
  const focus = await page.evaluate(() => document.activeElement?.tagName);
  comes('answer', 'What does the host cost in a month?', { project: 'reader', from: 'reader-lead', text: '5 euros.' });
  await expect(notice(page)).toContainText('What does the host cost in a month?');
  await expect(notice(page).locator('..'), 'and it is said aloud').toHaveRole('status');
  expect(await page.evaluate(() => document.activeElement?.tagName), 'it takes no keyboard').toBe(focus);
  await isRight(page, '[data-testid="in-notice"]');
  await page.screenshot({ path: info.outputPath(`around-notice-${screen}.png`), animations: 'disabled' });
  await notice(page).getByRole('link').click();
  await shows(page, 'What does the host cost in a month?');
  await expect(notice(page)).toHaveCount(0);
  comes('question', 'Red or blue?', { form: 'one', choices: ['Red', 'Blue'] });
  await expect(page.getByTestId('in-row').filter({ hasText: 'Red or blue?' }), 'in the Inbox it stands in the list').toHaveCount(1);
  await expect(bell(page)).toHaveAccessibleName(/1\d things/);
  await expect(notice(page)).toHaveCount(0);
});

test('the card goes by itself, waits under the hand, and can be put away', async ({ page }) => {
  await page.clock.install();
  await open(page, { to: '#/board' });
  await expect(bell(page)).toHaveAccessibleName('What is new');
  comes('question', 'Red or blue?', { form: 'one', choices: ['Red', 'Blue'] });
  await expect(notice(page)).toBeVisible();
  await notice(page).hover();
  await page.clock.runFor(30_000);
  await expect(notice(page), 'a hand is on it').toBeVisible();
  await page.mouse.move(5, 500);
  await page.clock.runFor(13_000);
  await expect(notice(page)).toHaveCount(0);
  its().list.at(-1).at = ago(1);
  comes('question', 'Round or square?', { form: 'one', choices: ['Round', 'Square'] });
  await notice(page).getByRole('button', { name: 'Close' }).click();
  await expect(notice(page)).toHaveCount(0);
  its().tells.news = { home: false, bell: false, phone: false };
  comes('news', 'The epic Settings is done');
  await expect(place(page, 'Inbox')).toHaveAccessibleName(/3/);
  await expect(notice(page), 'they do not want to be told of it').toHaveCount(0);
});

test('when to tell me: a tap holds at once, for each kind and each place alone', async ({ page }) => {
  day();
  await open(page, { to: '#/me/tell' });
  const box = (name: string) => page.getByRole('checkbox', { name });
  await expect(box('News: Bell')).toBeChecked();
  await expect(box('News: Phone rings')).not.toBeChecked();
  await expect(page.getByTestId('tells').getByRole('row')).toHaveCount(7);
  // With the keyboard alone.
  await box('News: Home').focus();
  await page.keyboard.press('Tab');
  await expect(box('News: Bell')).toBeFocused();
  await page.keyboard.press('Space');
  await expect(box('News: Bell')).not.toBeChecked();
  await expect(bell(page), 'five news less').toHaveAccessibleName(/4 things/);
  await expect(place(page, 'Inbox'), 'the Inbox holds all of it').toHaveAccessibleName(/9/);
  expect(its().tells.news).toEqual({ home: true, bell: false, phone: false });
  await page.reload();
  await expect(box('News: Bell')).not.toBeChecked();
  its().tellsNo = 'The disk is full.';
  await box('A question: Phone rings').click();
  await expect(page.getByRole('alert')).toHaveText('The disk is full.');
  await expect(box('A question: Phone rings'), 'it is as it was').toBeChecked();
});

test('the daemon hears which conversation is in front of the person, and when they have left it', async ({ page }) => {
  await page.clock.install();
  await open(page, { to: '#/chat/lead' });
  const last = () => its().here.at(-1)?.with;
  await expect.poll(last).toBe('lead');
  const said = its().here.length;
  await page.clock.runFor(45_000);
  await expect.poll(() => its().here.length, 'again and again, as long as it is so').toBeGreaterThan(said);
  expect(last()).toBe('lead');
  await page.clock.runFor(200_000); // nobody has touched it for more than three minutes
  await expect.poll(last).toBe('');
  await page.getByTestId('conversation').getByRole('textbox').click();
  await expect.poll(last, 'they are back').toBe('lead');
  await go(page, 'Board');
  await expect.poll(last).toBe('');
});

test('in the conversation stands what was said there; what came by itself stands in the Inbox alone', async ({ page }) => {
  api.tells('lead', 'question', 'Which bank account gets the payments?', { choices: ['The one of the shop', 'A new one'], at: ago(20), apart: true });
  const first = api.tells('lead', 'question', 'With tax or without?', { choices: ['With tax', 'Without'], at: ago(6) });
  const second = api.tells('lead', 'question', 'Shall the logo move to the left?', { choices: ['Left', 'Middle'], at: ago(2) });
  await open(page, { to: '#/chat/lead' });
  const talk = page.getByTestId('conversation');
  await expect(talk).toContainText('Shall the logo move to the left?');
  await expect(talk).not.toContainText('Which bank account');
  // The last one has its answers above the box: a tap is a message, and the answer to exactly that. The one before it has its form in the Inbox.
  await expect(talk.getByRole('link', { name: 'Answer it in the Inbox' })).toHaveCount(1);
  await expect(talk.getByRole('link', { name: 'Answer it in the Inbox' })).toHaveAttribute('href', new RegExp(`#/inbox/open/${first.id}`));
  await expect(talk.getByRole('button', { name: 'With tax', exact: true })).toHaveCount(0);
  await talk.getByRole('button', { name: 'Middle', exact: true }).click();
  await expect.poll(() => api.items.find((i: any) => i.id === second.id).said).toBe('Middle');
  await expect.poll(() => api.items.find((i: any) => i.id === first.id).ended, 'the other one still waits').toBeUndefined();
  await expect(talk.getByRole('button', { name: 'With tax', exact: true }), 'now it is the last').toBeVisible();
});

test('beside a page and in a pane the conversation has no card, and Home no form', async ({ page }) => {
  await withTalk(page);
  const it = api.tells('lead', 'question', 'With tax or without?', { choices: ['With tax', 'Without'], at: ago(6) });
  await open(page);
  await expect(strip(page).getByRole('heading')).toHaveText('1 waits for you');
  await expect(page.getByTestId('home-page').getByRole('button', { name: 'With tax' })).toHaveCount(0);
  await expect(bar(page)).toBeVisible();
  await strip(page).getByRole('link', { name: /With tax or without/ }).click();
  await shows(page, 'With tax or without?');
  await page.getByTestId('in-item').getByRole('button', { name: 'Without', exact: true }).click();
  await expect.poll(() => api.items.find((i: any) => i.id === it.id).ended).toBeTruthy();
  await go(page, 'Home');
  await expect(strip(page)).toHaveCount(0);
});
