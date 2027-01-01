// Home, and the way of each kind of message to the person (docs/adr/0031, 0064, 0065): the Inbox itself is in inbox-page.spec.ts. In a real browser
// with a stand-in for the daemon, on a computer and on a phone.
import { test, expect, type Locator, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { bar, go, place, show, withTalk } from './page';
import { ticket } from './tickets';

let api: StandIn;
let pageErrors: string[];
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
const SCREENS = { computer: { width: 1280, height: 860 }, phone: { width: 390, height: 780 } };
const WIDTHS = [[390, 844], [720, 1000], [1360, 860]] as const; // of the pictures

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop', plan: { goal: 'x' } }), agent('bob', { team: 'shop' })];
  api.home.shop = {
    says: '24 of 32 points are proven, and one agent is at work.', lead: 'ann', proven: 24, of: 32,
    work: [{ name: 'bob', team: 'shop', model: 'Kimi K3.1 Pro', ticket: { number: 12, title: 'The order page', url: 'https://git.example.org/ada/shop/issues/12' }, step: 'The page is there, and I check it on a small phone.', at: ago(4) }],
    waited: [{ day: '2026-12-30', asked: 2, hours: 3 }, { day: '2026-12-31', asked: 1, hours: 0.5 }],
  };
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  await keeps(page, { 'chepherd-token': 'x' });
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

/** What the browser has kept from the last time. Not in the frame of what an agent wrote: that one may keep nothing. */
const keeps = (page: Page, all: Record<string, string>) => page.addInitScript((all) => { if (window === top) for (const [k, v] of Object.entries(all)) { localStorage.setItem(k, v); if (k === 'ws-chat') sessionStorage.setItem(k, '1'); } }, all);
const open = (page: Page, path = '/app/') => page.goto(api.url + path);
/** The Inbox: what waits for the person. */
const inbox = (page: Page) => open(page, '/app/#/inbox');
/** What stands on the page of the two on which one is. */
const home = (page: Page) => page.getByTestId('home-page');
/** At Home: how much waits, and the way to it. */
const strip = (page: Page) => page.getByTestId('waits-for-you');
/** Something new to read: a dot at Chat, and where the conversation stands beside the page at the way to all of them. */
const dot = (page: Page) => place(page, 'Chat').getByLabel('Something new').or(page.getByRole('button', { name: 'All conversations, something new' }));
/** It has come: there is something to read. */
const comes = (page: Page) => expect(dot(page)).toBeVisible();
/** In the Inbox: its lines, and what is open of it. */
const rows = (page: Page) => page.getByTestId('in-row'), item = (page: Page) => page.getByTestId('in-item'), form = (page: Page) => page.getByTestId('in-form');
const opens = (page: Page, what: string) => rows(page).filter({ hasText: what }).first().click();
const number = (page: Page) => place(page, 'Inbox').getByLabel(/waits? for you/);
const fits = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth), 'nothing stands out of the screen').toBeLessThanOrEqual(page.viewportSize()!.width);
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEElEQVR4nGP4z8AARAwQCgAf7gP9i18U1AAAAABJRU5ErkJggg==', 'base64');
const shows = () => {
  const files = { 'new/order.html': '<h1 style="color:#246">Order here</h1><p>Four cakes, and a box for each.</p><img src="img/cake.png" width="90" height="60"><script>top.stolen = 1</script>', 'new/img/cake.png': PNG, 'new/notes.txt': 'hello' };
  const it = api.tells('ann', 'look', 'The new drawing of the order page.', { at: ago(5), files: Object.entries(files).map(([name, f]) => ({ name, size: Buffer.byteLength(f) })) });
  api.shown[it.id] = files;
  return it;
};
const part = (page: Page, name: RegExp | string) => home(page).getByRole('region', { name });
/** At the top: all projects again. On a phone they stand behind the name of the one that is shown. */
async function showsAll(page: Page) {
  if (page.viewportSize()!.width >= 960) return page.getByTestId('top-projects').getByRole('link', { name: 'All', exact: true }).click();
  await page.getByTestId('more-projects').click();
  await page.getByTestId('projects-list').getByRole('link', { name: 'All my work' }).click();
}
/** All of the page in one picture, and before it: nothing stands outside or is pale, and a finger hits all of it. */
async function looks(page: Page, path: string, root = '[data-testid="home-page"]') {
  await page.evaluate(() => Promise.all(document.getAnimations().filter((a) => a.effect!.getTiming().iterations !== Infinity).map((a) => a.finished))); // a sheet comes up pale
  await fits(page);
  expect(await paleTexts(page, root), 'texts that are hard to read').toEqual([]);
  const mine = root.includes('conversation') ? '[data-testid=message] button' : 'button, a, select, summary'; // the head and the box of the chat are not of here
  expect(await page.locator(root).evaluate((top, mine) => [...top.querySelectorAll(mine)].filter((b) => { const r = b.getBoundingClientRect(); return r.width > 0 && r.height < 43.5; }).map((b) => b.textContent), mine), 'too small for a finger').toEqual([]);
  const size = page.viewportSize()!;
  const more = await page.locator(root).evaluate((e) => { const s = e.closest('.page') ?? e; return s.scrollHeight - s.clientHeight; });
  if (more > 0) await page.setViewportSize({ width: size.width, height: size.height + more });
  await page.waitForTimeout(120);
  await page.screenshot({ path, animations: 'disabled' });
  if (more > 0) await page.setViewportSize({ width: size.width + 1, height: size.height }); // turned around, so that nobody takes what is lower now for a keyboard
  await page.setViewportSize(size);
}
const asks = () => api.tells('ann', 'question', 'Which bank account gets the payments?', { why: 'The contract with the bank is yours.', meanwhile: 'All but the payment goes on.', choices: ['The one of the shop', 'A new one'], at: ago(20) });

for (const theme of ['light', 'dark']) for (const [width, height] of WIDTHS) {
  test(`Home says how it stands and what waits, ${width}, ${theme}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height });
    await keeps(page, { 'chepherd-theme': theme });
    asks();
    api.tells('ann', 'question', 'Until when can people order for the next day?', { why: 'Your habit decides this, no document says it.', choices: ['18:00', '20:00'], at: ago(4) });
    shows().ticket = 12;
    api.tells('ann', 'decision', 'Prices are shown with tax.', { at: ago(90) });
    const done = api.tells('ann', 'finished', 'The menu is online.', { at: ago(60) });
    Object.assign(api.home.shop, { guessed: 6, news: [
      { id: 'msg-4', kind: 'decision', team: 'shop', by: 'ann', text: 'Prices are shown with tax.', at: ago(90) },
      { id: done.id, kind: 'finished', team: 'shop', by: 'ann', text: 'The menu is online.', at: done.at, ticket: { number: 11, title: 'Menu', url: 'https://git.example.org/ada/shop/issues/11' } },
      { id: 'ticket 9 shop', kind: 'ticket', team: 'shop', text: 'The list of cakes', at: ago(200), ticket: { number: 9, title: 'The list of cakes', url: 'https://git.example.org/ada/shop/issues/9' } },
    ] });
    await open(page);
    await expect(place(page, 'Home')).toHaveAttribute('aria-current', 'page');
    await expect(page).toHaveTitle('(3) Home · Agenity');
    await expect(page.getByTestId('numbers')).toBeVisible();
    await expect(part(page, 'What holds the work up').getByText(/^In the last/)).toHaveText('In the last 2 days you were asked 3 times. Something waited for you for 3.5 hours.');
    // What waits is one strip above all of it, and leads there.
    await expect(strip(page).getByRole('heading')).toHaveText('3 wait for you');
    await expect(strip(page).getByRole('listitem')).toHaveText([/Until when can people order for the next day\?/, /The new drawing of the order page/, /Which bank account gets the payments\?/]);
    await expect(strip(page), 'without a move on a phone too').toBeInViewport({ ratio: 1 });
    // A ticket that is done stands in the numbers, with all the others that were finished.
    await expect(part(page, /^New since/).getByRole('listitem')).toHaveText([/^\s*Decided: Prices are shown with tax\..*Take back/s, /^\s*Finished: The menu is online\..*#11/s]);
    await expect.poll(() => api.visits).toEqual(['shop']);
    // The number is at the Inbox only, and it counts nothing else.
    await expect(number(page)).toHaveText('3');
    await comes(page);
    await expect(bar(page)).not.toContainText(/[124-9]/);
    await page.screenshot({ path: info.outputPath(`home-first-${width}-${theme}.png`) });
    await looks(page, info.outputPath(`home-${width}-${theme}.png`));

    await strip(page).getByRole('link', { name: 'All in the Inbox' }).click();
    await expect(place(page, 'Inbox')).toHaveAttribute('aria-current', 'page');
    await expect(page).toHaveTitle('(3) Inbox · Agenity');
    await expect(rows(page)).toHaveCount(3);
    // The same from right to left, with a title that nobody has made shorter.
    const long = 'Donaudampfschifffahrtsgesellschaftskapitän'.repeat(3) + ' orders bread for the whole crew, and nobody has thought of a title that is shorter than this one';
    api.home.shop.news[1].text = long;
    api.tells('ann', 'question', long, { why: long, choices: [long], at: ago(1) });
    api.news();
    await expect(rows(page)).toHaveCount(4);
    await page.evaluate(() => { document.documentElement.dir = 'rtl'; });
    for (const at of ['Inbox', 'Home']) {
    await go(page, at);
    await expect(at === 'Inbox' ? rows(page).first() : part(page, /^New since/)).toBeVisible();
    const root = at === 'Inbox' ? 'inbox' : 'home-page';
    const outside = await page.getByTestId(root).evaluate((top) => { const box = top.getBoundingClientRect(); return [...top.querySelectorAll('*')].filter((e) => !e.closest('[inert]') && !e.classList.contains('heard')).filter((e) => { const r = e.getBoundingClientRect(); return r.width > 2 && (r.right > box.right + 1 || r.left < box.left - 1); }).map((e) => `${e.tagName} ${e.className} ${e.textContent!.slice(0, 40)}`); });
    expect(outside, `${at}: from right to left something stands outside`).toEqual([]);
    await looks(page, info.outputPath(`${at.toLowerCase()}-long-rtl-${width}-${theme}.png`), `[data-testid="${root}"]`);
    }
  });
}

/** The lead of the shop wants more than it may, and Agenity has asked. */
function planWaits() {
  const at = ago(6);
  api.sessions[0].plan = { goal: 'Make the order page faster', state: 'waits', how: 'Two of them write, each a half of the page. The third one tries everything out on a small phone.', agents: [{ program: 'opencode', model: 'deepseek/deepseek-flash', does: 'writes the code' }], together: 3, usd: 18, at };
  return api.tells('ann', 'question', `Do you say yes to this plan? At most 3 helpers at the same time, and at most $18.00 in all.\n\n${api.sessions[0].plan.how}`, { plan: at, why: 'You want to be asked before bigger work.', meanwhile: 'nothing of it begins.', choices: ['Yes', 'No'], at });
}
// Work stands still until somebody says a word, so it waits where all that waits for them stands, and not in a grey line.
for (const [width, height, theme] of [[390, 844, 'light'], [390, 844, 'dark'], [1360, 860, 'light']] as const) {
  test(`a plan that waits for a yes, ${width}, ${theme}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height });
    await keeps(page, { 'chepherd-theme': theme });
    planWaits();
    await inbox(page);
    await expect(number(page)).toHaveText('1');
    await expect(page.getByTestId('plan-line'), 'it is said once').toHaveCount(0);
    await opens(page, 'Do you say yes to this plan?');
    await expect(item(page)).toContainText('The third one tries everything out on a small phone.');
    await expect(item(page)).toContainText('Until then: nothing of it begins.');
    await expect(form(page).getByRole('button').first(), 'without a move on a phone too').toBeInViewport();
    await looks(page, info.outputPath(`plan-inbox-${width}-${theme}.png`), '[data-testid="in-item"]');
    await item(page).getByRole('button', { name: 'Read the plan' }).click();
    const plan = page.getByRole('dialog', { name: 'The plan of ann' });
    await expect(plan).toContainText('writes the code');
    await page.screenshot({ path: info.outputPath(`plan-read-${width}-${theme}.png`), animations: 'disabled' });
    await plan.getByRole('button', { name: 'Close' }).click();
    await expect(item(page).getByRole('button', { name: 'Read the plan' })).toBeFocused();
    await form(page).getByRole('button', { name: 'Yes', exact: true }).click();
    await expect(number(page)).toHaveCount(0);
    expect(api.sent).toMatchObject([{ text: 'Yes' }]);
  });
}
test('a plan that waits for the yes of somebody else is no question here', async ({ page }) => {
  api.answered(planWaits().id, 'x'); // the daemon tells nobody what waits for another one
  await open(page);
  await expect(page.getByTestId('plan-line')).toContainText('ann has a plan. Say yes in the conversation, or what should be different.');
  await expect(strip(page)).toHaveCount(0);
  api.sessions[0].plan.heard = ago(0); // somebody has, and the lead reads it
  await expect(page.getByTestId('plan-line')).toHaveCount(0);
});

for (const [screen, size] of Object.entries(SCREENS)) {
  test.describe(screen, () => {
    test.use({ viewport: size });

    test('question: one tap answers it, and it goes away everywhere', async ({ page, context }) => {
      asks();
      await inbox(page);
      const other = await context.newPage(); // another device of theirs
      await other.goto(api.url + '/app/#/inbox');
      await expect(number(other)).toHaveText('1');
      await opens(page, 'Which bank account');
      await form(page).getByRole('button', { name: 'The one of the shop' }).click();
      await expect(number(page)).toHaveCount(0);
      await expect(number(other)).toHaveCount(0);
      await expect(other.getByText('Nothing waits for you', { exact: true })).toBeVisible();
      await expect(page).toHaveTitle('Inbox · Agenity');
      expect(api.sent).toMatchObject([{ text: 'The one of the shop' }]);
      expect(typeof api.sent[0].zone).toBe('number');
      await other.close();
    });

    // It stands in the Inbox, in the chat, on the Board and in the sheet of its ticket, and an answer in one of them is the answer in all.
    test('question: whether a ticket works has one state in all places', async ({ page }, info) => {
      const repo = 'https://git.example.org/ada/shop', works = (name: string) => page.getByRole('dialog').getByRole('button', { name, exact: true });
      const talk = page.getByTestId('conversation'), waiting = talk.getByRole('link', { name: 'Answer it in the Inbox' }), states = talk.getByTestId('answered');
      for (const s of api.sessions) s.repo_url = repo;
      const waits = (number: number, title: string) => {
        api.board.cards.push(ticket(number, title, 'built', { points: 3, asked: 'person' }));
        api.sheets[number] = { asked: { to: 'person', by: { agent: 'ann' }, at: ago(20), words: 'Look at the bread.' } };
        return api.tells('ann', 'question', `Ticket ${number}, ${title}: does it work?`, { proof: true, ticket: number, repo, why: 'Look at the bread.', choices: ['It works', 'It does not work'], at: ago(20) });
      };
      api.board = { server: 'Gitea', cards: [] };
      waits(7, 'Order bread'); waits(8, 'Say thank you'); waits(9, 'A picture of each bread');
      api.tells('ann', 'finished', 'The menu is online.', { at: ago(10) }); // so no answer stands right under its question
      await keeps(page, { 'ws-chat': 'ann' });
      await open(page, '/app/#/talk/ann');
      await expect(waiting).toHaveCount(3);
      await expect(number(page)).toHaveText('3');

      const sheetOf = async (n: number) => { await page.goto(`${api.url}/app/?project=shop#/ticket/${n}`); await expect(works('It works')).toBeVisible(); };
      const closes = async () => { await page.keyboard.press('Escape'); await expect(page.getByRole('dialog')).toHaveCount(0); await page.goto(`${api.url}/app/?project=shop#/talk/ann`); };
      await sheetOf(7);
      await works('It works').click();
      await closes();
      await expect(states).toHaveText(['Your answer: It works']);
      await sheetOf(8);
      await works('It does not work').click();
      await page.getByRole('dialog').getByLabel('What did you see?').fill('It says goodbye.');
      await page.getByRole('dialog').getByRole('button', { name: 'Send it back' }).click();
      await closes();
      await expect(states).toHaveText(['Your answer: It works', 'Your answer: It does not work: It says goodbye.']);
      await expect(waiting).toHaveCount(1);
      await expect(number(page)).toHaveText('1');

      await inbox(page);
      await opens(page, 'A picture of each bread');
      await form(page).getByRole('button', { name: 'It works', exact: true }).click();
      await expect(number(page)).toHaveCount(0);
      await open(page, '/app/#/talk/ann');
      await expect(states).toHaveCount(3);
      await expect(waiting).toHaveCount(0);
      await looks(page, info.outputPath(`one-state-${screen}.png`), '[data-testid="conversation"]');
    });

    test('question: it stands in the chat too, and an answer there says what it is about', async ({ page }, info) => {
      const q = asks();
      await keeps(page, { 'ws-chat': 'ann' });
      await open(page, '/app/#/talk/ann');
      const talk = page.getByTestId('conversation'), box = page.getByTestId('chat-box'), says = page.getByTestId('chat-answers');
      await expect(talk).toContainText('A question for you');
      await expect(talk.getByRole('button', { name: 'The one of the shop' }), 'its answers stand above the box').toBeVisible();
      await expect(talk.getByRole('button', { name: 'A new one' })).toBeVisible();
      await expect(talk.getByRole('link', { name: 'Answer it in the Inbox' }), 'one way is enough').toHaveCount(0);
      await expect(says).toHaveCount(0);
      await box.fill('Is there another one?'); // they ask back
      await expect(says).toHaveText(/Does it answer a question\?/);
      await page.getByTestId('chat-send').click(); // they have not said it
      await expect(talk).toContainText('Is there another one?');
      await expect(number(page)).toHaveText('1');
      await box.fill('The blue one');
      await expect(says).toContainText('Answers: Which bank account gets the payments?');
      await fits(page);
      await page.screenshot({ path: info.outputPath(`question-chat-${screen}.png`) });
      await says.getByRole('button', { name: 'It does not answer this' }).click();
      await page.getByTestId('chat-send').click();
      await expect(talk).toContainText('The blue one');
      await expect(number(page)).toHaveText('1'); // it was about something else
      await box.fill('That of the shop, please.');
      await page.getByTestId('chat-send').click();
      await expect(number(page)).toHaveCount(0);
      await expect(talk.getByRole('button', { name: 'The one of the shop' })).toHaveCount(0);
      // null: nobody has said whether it is an answer, so Agenity does not show it to the others. []: it is none.
      expect(api.sent).toMatchObject([{ body: 'Is there another one?', answers: null }, { body: 'The blue one', answers: [] }, { body: 'That of the shop, please.', answers: [q.id] }]);
      // It does not stand right under the question, so it says to which one it belongs.
      await expect(page.getByTestId('message').last().getByRole('button', { name: 'Which bank account gets the payments?' })).toBeVisible();
    });

    test('question: nobody needs the answer any more, and it says why', async ({ page }) => {
      const q = asks();
      await keeps(page, { 'ws-chat': 'ann' });
      await open(page, '/app/#/talk/ann');
      await expect(number(page)).toHaveText('1');
      const said = 'Ticket #12 is closed, so nobody needs the answer any more.';
      Object.assign(q, { ended: ago(0), how: 'closed', said });
      api.home.shop.news = [{ id: q.id, kind: 'question', team: 'shop', by: 'ann', text: q.text, said, at: ago(0), how: 'closed' }];
      api.news();
      await expect(number(page)).toHaveCount(0);
      await expect(page.getByTestId('conversation')).toContainText(said);
      await go(page, 'Home');
      await expect(part(page, /^New/)).toContainText('Needs no answer any more: Which bank account gets the payments?');
      await expect(part(page, /^New/)).toContainText(said);
    });

    test('answer: whoever asks somebody at work reads at once what is known, and the answer comes under the same question', async ({ page }, info) => {
      api.messages = [
        { id: 'q1', author: 'operator', body: 'How far is the order page?', created_at: ago(3), delivered: ['ann'] },
        { id: 'q2', author: 'operator', body: 'And who pays?', created_at: ago(2), delivered: ['ann'] },
      ];
      await keeps(page, { 'ws-chat': 'ann' });
      await open(page, '/app/#/talk/ann');
      const asked = page.getByTestId('message').filter({ hasText: 'How far is the order page?' }).first();
      await expect(asked).toBeVisible();
      await expect(page.getByTestId('at-once')).toHaveCount(0);
      api.messages[0].at_once = { text: 'The order page, #12, is in work, and its tests run.', by: 'Agenity', at: ago(0) };
      api.messages[1].at_once = { text: 'Your Tech Lead is in the middle of a step and answers when this step is over.', at: ago(0) };
      api.news();
      const first = asked.getByTestId('at-once');
      await expect(first).toContainText('Agenity, for now');
      await expect(first).toContainText('The order page, #12, is in work, and its tests run.');
      await expect(first).toContainText('ann answers here when its step is over.');
      await expect(number(page)).toHaveCount(0);
      const plain = page.getByTestId('at-once').nth(1);
      await expect(plain.getByText('when its step is over'), 'it says that itself').toHaveCount(0);
      await fits(page);
      expect(await paleTexts(page, '[data-testid="conversation"]'), 'texts that are hard to read').toEqual([]);
      await page.screenshot({ path: info.outputPath(`at-once-${screen}.png`) });

      api.messages.push({ id: 'm3', author: 'ann', body: 'It is done.', created_at: ago(0), answers: 'q1' });
      api.news();
      const late = page.getByTestId('message').nth(1);
      await expect(late, 'under its question, not under the newer one').toContainText('It is done.');
      await expect(late).toContainText('ann, 3 minutes later');
      await expect(page.getByTestId('message').last()).toContainText('And who pays?');
      await expect(page.getByTestId('message').filter({ hasText: 'It is done.' }), 'it stands there once').toHaveCount(1);
      await expect(page.getByTestId('answered-above'), 'one line where it came').toHaveText(/^\s*ann has answered “How far is the order page\?”\s*$/);
      await expect(first).toContainText('Agenity, for now');
      await expect(first, 'it has answered').not.toContainText('when its step is over');
    });

    test('answer: it raises no number, and stands under what they asked', async ({ page }, info) => {
      api.messages = [
        { id: 'q1', author: 'operator', body: 'When is it ready?', created_at: ago(30), delivered: ['ann'] },
        { id: 'm2', author: 'ann', body: 'I look at it.', created_at: ago(28) },
        { id: 'q3', author: 'operator', body: 'And the menu?', created_at: ago(20), delivered: ['ann'] },
      ];
      await keeps(page, { 'ws-chat': 'ann' });
      await open(page);
      await expect(home(page)).toBeVisible();
      Object.assign(api.tells('ann', 'answer', 'On Friday, when nothing comes between.'), { ended: ago(0) });
      api.messages.at(-1).answers = 'q1';
      api.news();
      await comes(page);
      await expect(number(page)).toHaveCount(0);
      await show(page, 'Chat');
      const messages = page.getByTestId('message'), late = messages.filter({ hasText: 'On Friday, when nothing comes between.' });
      await expect(messages.nth(1), 'it stands under what they asked').toContainText('On Friday, when nothing comes between.');
      await expect(messages.first()).toContainText('When is it ready?');
      await page.getByTestId('answered-above').getByText('When is it ready?').click();
      await expect(late).toBeInViewport();
      await expect(late, 'who uses the keyboard is there too').toBeFocused();
      await expect(messages.first()).toBeInViewport();
      await fits(page);
      await page.screenshot({ path: info.outputPath(`answer-${screen}.png`) });
    });

    test('decision: a line, no number, and they can take it back', async ({ page }) => {
      const d = api.tells('ann', 'decision', 'Prices are shown with tax.', { at: ago(5) });
      api.home.shop.news = [{ id: d.id, kind: 'decision', team: 'shop', by: 'ann', text: d.text, at: d.at }];
      await open(page);
      const line = part(page, /^New/).getByRole('listitem');
      await expect(line).toContainText('Decided: Prices are shown with tax.');
      await expect(number(page)).toHaveCount(0);
      await expect(dot(page)).toHaveCount(0); // nobody has to read it
      await line.getByRole('button', { name: 'Take back' }).click();
      await expect(line).toContainText('Taken back.');
      expect(d).toMatchObject({ how: 'taken back' });
      await line.getByRole('button', { name: 'Prices are shown with tax.' }).click();
      await expect(page.getByTestId('conversation')).toContainText('Decided for you');
      await expect(page.getByTestId('conversation')).toContainText('You have taken this back.');
    });

    test('decision: an older one can be taken back too', async ({ page }) => {
      const d = api.tells('ann', 'decision', 'The shop has no sign-in.', { at: ago(60 * 24 * 3) });
      api.home.shop.since = ago(3);
      await open(page);
      await expect(part(page, 'Decided for you')).toBeVisible();
      await home(page).getByText('Decided for you before that: 1').click();
      await home(page).getByRole('button', { name: 'Take back' }).click();
      await expect.poll(() => d).toMatchObject({ how: 'taken back' });
    });

    test('look: it stands there as it looks, and says where it lies when it is kept for the project', async ({ page }, info) => {
      const it = shows();
      await inbox(page);
      await opens(page, 'The new drawing');
      const look = item(page).getByTestId('look');
      await expect(number(page)).toHaveText('1');
      const small = look.locator('iframe');
      await expect(small).toHaveAttribute('sandbox', '');
      await expect(small.contentFrame().getByRole('heading', { name: 'Order here', includeHidden: true })).toHaveCount(1);
      await look.getByRole('button', { name: 'See it large: new/order.html' }).click();
      const sheet = page.getByTestId('shown');
      const large = sheet.locator('iframe');
      await expect(large).toHaveAttribute('sandbox', '');
      await expect(large.contentFrame().getByRole('heading', { name: 'Order here' })).toBeVisible();
      await expect.poll(() => large.contentFrame().locator('img').evaluate((e: HTMLImageElement) => e.naturalWidth), 'the picture beside the page').toBe(2);
      expect(await page.evaluate(() => (window as any).stolen), 'what an agent wrote runs here').toBeUndefined();
      await expect(sheet.getByRole('link', { name: 'Download new/notes.txt, 5 bytes' })).toHaveAttribute('href', `/api/v1/for-you/${it.id}/files/2`);
      await looks(page, info.outputPath(`look-large-${screen}.png`), '[data-testid="shown"]');
      await sheet.getByRole('button', { name: 'new/img/cake.png' }).click();
      await expect(large).toHaveCount(1);
      await expect(large).toHaveAttribute('title', /cake\.png/);
      await page.keyboard.press('Escape');
      await expect(sheet).toHaveCount(0);

      api.forYouNo = 'The main branch of this repository takes nothing without a pull request.';
      await look.getByRole('button', { name: 'Keep for the project' }).click();
      await expect(look.getByRole('alert')).toHaveText(api.forYouNo);
      await expect(number(page), 'it still waits').toHaveText('1');
      api.forYouNo = '';
      await look.getByRole('button', { name: 'Keep for the project' }).click();
      await expect(look.getByRole('status')).toHaveText('Kept for the project: docs/kept/order.html in its repository.');
      expect(api.sent.at(-1)).toEqual({ for: 'project' });
      await expect(look.getByRole('link', { name: 'docs/kept/order.html' })).toHaveAttribute('href', 'https://git.example.org/ada/shop/blob/main/docs/kept/order.html');
      await expect(number(page)).toHaveCount(0);
      await page.waitForTimeout(3500); // the page has read all of it once more
      await expect(look.getByRole('status'), 'it goes away before they have read where it lies').toBeVisible();
      await expect(look.getByRole('button', { name: 'Keep for me' })).toHaveCount(0);
    });

    test('look: kept for the person it is theirs, and they can delete it', async ({ page }, info) => {
      shows();
      await keeps(page, { 'ws-chat': 'ann' });
      await open(page, '/app/#/talk/ann');
      const there = page.getByTestId('message').filter({ hasText: 'The new drawing' });
      await there.getByRole('link', { name: 'Look at it in the Inbox' }).click();
      await expect(item(page).getByRole('button', { name: /See it large/ })).toBeVisible();
      await looks(page, info.outputPath(`look-inbox-${screen}.png`), '[data-testid="look"]');
      await item(page).getByRole('button', { name: 'Keep for me' }).click();
      await expect(item(page).getByTestId('look').getByRole('status')).toHaveText('Kept for you. It stands in the library, with all that is yours.');
      await open(page, '/app/#/talk/ann');
      await expect(there).toContainText('You have kept it for yourself.');
      await open(page, '/app/#/inbox/done');
      await page.getByRole('button', { name: 'Kept for you' }).click();
      const kept = page.getByRole('dialog', { name: 'Kept for you' });
      await expect(kept).toContainText('Nobody else sees it here.');
      await expect(kept.getByRole('listitem')).toContainText('The new drawing of the order page.');
      await looks(page, info.outputPath(`kept-${screen}.png`), '[data-testid="kept"]');
      await kept.getByRole('button', { name: '3 files' }).click();
      const sheet = page.getByTestId('shown');
      await expect(sheet.locator('iframe').contentFrame().getByRole('heading', { name: 'Order here' })).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(sheet).toHaveCount(0);
      await expect(kept, 'only the upper one goes').toBeVisible();
      await kept.getByRole('button', { name: 'Delete' }).click();
      expect(api.kept.length, 'one press is not enough').toBe(1);
      await kept.getByRole('button', { name: 'Press again to delete it' }).click();
      await expect(kept, 'that was the last one').toHaveCount(0);
      expect(api.kept.length).toBe(0);
    });

    test('look: no, and another device that was faster', async ({ page }) => {
      const it = shows();
      api.tells('bob', 'look', 'How we name things: short words.');
      await inbox(page);
      const look = item(page).getByTestId('look'), is = (title: string) => expect(page.getByRole('heading', { name: title })).toBeVisible();
      await expect(rows(page)).toHaveCount(2);
      await opens(page, 'How we name things');
      await is('How we name things: short words.');
      await expect(look.getByRole('button', { name: 'No', exact: true })).toBeVisible();
      await expect(look.getByRole('button', { name: /large|file/ })).toHaveCount(0);
      await look.getByRole('button', { name: 'No', exact: true }).click();
      await expect(look.getByRole('status')).toHaveText('Not kept.');
      if (screen === 'phone') await page.getByRole('button', { name: 'Close' }).click();
      await opens(page, 'The new drawing');
      await is('The new drawing of the order page.');
      await expect(look.getByRole('button', { name: 'Keep for the project' })).toBeVisible();
      Object.assign(it, { ended: ago(0), how: 'kept for me', where: '' }); // the page does not know it yet
      await look.getByRole('button', { name: 'Keep for the project' }).click();
      await expect(look.getByRole('alert')).toHaveText('You have kept this already.');
      await expect(look.getByRole('status')).toContainText('Kept for you. It stands in the library');
    });

    test('finished, problem and progress: they raise nothing', async ({ page }) => {
      const done = api.tells('ann', 'finished', 'The menu is online.'), no = api.tells('ann', 'problem', 'The check of the form failed twice.');
      api.home.shop.news = [{ ...no, by: 'ann' }, { ...done, by: 'ann' }];
      await open(page);
      await expect(part(page, /^New/).getByRole('listitem')).toHaveText([/^\s*Finished: The menu/]);
      await expect(part(page, 'What went wrong').getByRole('listitem')).toHaveText([/^\s*The check of the form failed twice\./]);
      await expect(number(page)).toHaveCount(0);
      await expect(dot(page)).toHaveCount(0);
      await expect(strip(page)).toHaveCount(0);
      await go(page, 'Inbox');
      await expect(page.getByText('Nothing waits for you', { exact: true })).toBeVisible();
    });

    test('what went wrong stands below the numbers, in short, and the first screen says that there is something', async ({ page }) => {
      for (let i = 0; i < 4; i++) api.tells('ann', 'question', `Question ${i}: which one is it?`, { choices: ['This one', 'That one'] });
      shows();
      const went = ['A card was charged twice.', 'The mail did not go out.', 'The copy of the night is missing.', 'A page was slow.'].map((text) => ({ ...api.tells('ann', 'problem', text), by: 'ann' }));
      api.home.shop.news = [...went, ...Array.from({ length: 12 }, (_, i) => ({ id: `f${i}`, kind: 'finished', team: 'shop', by: 'bob', text: `Piece ${i}`, at: ago(9) }))];
      await open(page);
      const wrong = part(page, 'What went wrong'), first = wrong.getByRole('listitem').first(), leads = home(page).getByRole('button', { name: '4 went wrong' });
      await expect(first).toContainText('A card was charged twice.');
      await expect(strip(page), 'what is asked stands above all else').toBeInViewport({ ratio: 1 });
      await expect(leads, 'without a finger on the page').toBeInViewport({ ratio: 1 });
      await leads.click();
      await expect(first).toBeInViewport({ ratio: 1 });
      await expect(wrong.getByRole('heading')).toBeFocused();
      await expect(wrong.getByRole('heading'), 'whole, not cut by the edge').toBeInViewport({ ratio: 1 });
      await expect(wrong.getByRole('listitem').filter({ visible: true })).toHaveCount(3);
      await wrong.getByText('And 1 more').click();
      await expect(wrong.getByRole('listitem').filter({ visible: true })).toHaveCount(4);
      await expect(part(page, /^New/)).not.toContainText('charged twice');
      await expect(number(page), 'it asks nothing of the person').toHaveAccessibleName(/^5 /);
      expect(await wrong.evaluate((e) => { const red = getComputedStyle(document.documentElement).getPropertyValue('--red').trim(); const probe = document.body.appendChild(Object.assign(document.createElement('i'), { style: `color:${red}` })); const is = getComputedStyle(probe).color; probe.remove(); return [e, ...e.querySelectorAll('*')].filter((x) => getComputedStyle(x).color === is).length; }), 'nothing of it is red').toBe(0);
      await first.getByRole('button').click();
      await expect(page.getByTestId('conversation')).toContainText('A card was charged twice.');
    });

    if (screen === 'phone') test('that something went wrong stands on the first screen of every phone, whatever else is there', async ({ page }, info) => {
      test.setTimeout(90_000);
      const went = ['A card was charged twice.', 'The mail did not go out.'].map((text) => ({ ...api.tells('ann', 'problem', text), by: 'ann' }));
      api.home.shop.news = went;
      const plan = { goal: 'Make the page fast', state: 'approved', at: ago(3), how: 'One writes, I look at it.', together: 2, usd: 3, agents: [{ program: 'opencode', model: 'deepseek/deepseek-flash', does: 'writes the code' }] };
      const lead = api.sessions[0], leads = home(page).getByRole('button', { name: '2 went wrong' });
      for (const asked of [0, 4]) {
        for (let i = 0; i < asked; i++) api.tells('ann', 'question', `Question ${i}: which one is it, and what does a name have to be that is as long as this one?`, { choices: ['This one', 'That one'] });
        for (const has of [{ goal: 'x' }, plan, { ...plan, state: 'waits', before: undefined }]) {
          lead.plan = has;
          for (const [width, height] of [[390, 844], [360, 640]]) for (const past of [false, true]) {
            const what = `${asked} questions, plan ${(has as any).state ?? 'none'}, ${width}x${height}${past ? ', an earlier moment' : ''}`;
            await page.setViewportSize({ width, height });
            await page.goto(`${api.url}/app/?project=shop&load=${what.length}${past ? `&at=${encodeURIComponent(ago(1).replace(/\.\d+/, ''))}` : ''}#/`);
            await page.reload();
            await expect(leads, what).toBeInViewport({ ratio: 1 });
            const at = (await leads.boundingBox())!, below = (await bar(page).boundingBox())!;
            expect(at.y + at.height, `${what}: above the bar`).toBeLessThanOrEqual(below.y);
            expect(at.height, `${what}: a finger hits it`).toBeGreaterThanOrEqual(43.5);
            await fits(page);
            await leads.click();
            await expect(part(page, 'What went wrong').getByRole('listitem').first(), what).toBeInViewport({ ratio: 1 });
          }
        }
      }
      // Also with a name that nobody can read there.
      const name = 'a-shop-with-a-name-that-nobody-can-read-on-a-phone';
      api.sessions = [agent('ann', { team: name, plan: { goal: 'x' } }), agent('bob', { team: 'blog' })];
      api.home[name] = { ...api.home.shop, news: went.map((n) => ({ ...n, team: name })) };
      await page.goto(`${api.url}/app/?project=${name}&load=long#/`);
      await expect(leads).toBeInViewport({ ratio: 1 });
      await fits(page);
    });

    test('a message without a kind stands in the chat and raises no number', async ({ page }) => {
      await open(page);
      await expect(home(page)).toBeVisible();
      api.messages.push({ id: 'k1', author: 'ann', body: 'Thanks, it goes on.', created_at: ago(0) });
      api.news();
      await comes(page);
      await expect(number(page)).toHaveCount(0);
    });

    test('several projects have one page above them, with what waits in all of them', async ({ page }, info) => {
      api.sessions.push(agent('cem', { team: 'blog', plan: { goal: 'y' } }));
      Object.assign(api.home, {
        '': { says: 'One agent is at work in your 2 projects, and 2 questions wait for you.' },
        blog: { lead: 'cem', says: 'There is no ticket yet, and nobody is at work: one question waits for you.' },
      });
      asks();
      api.tells('cem', 'question', 'Who may write in the blog?', { why: 'These are people that you know.' });
      await open(page);
      await expect(strip(page).getByRole('heading')).toHaveText('2 wait for you');
      await expect(page.getByTestId('portfolio').getByRole('link')).toHaveText(['blog', 'shop']);
      await looks(page, info.outputPath(`home-all-${screen}.png`));
      await go(page, 'Inbox');
      await expect(rows(page)).toHaveCount(2);
      await expect(rows(page).filter({ hasText: 'Who may write in the blog?' })).toContainText('blog');
      await go(page, 'Home');
      await page.getByTestId('portfolio').getByRole('link', { name: 'blog' }).click();
      await expect(page).toHaveTitle('(2) Home · blog · Agenity');
      await expect(strip(page).getByRole('heading'), 'of this project alone').toHaveText('1 waits for you');
      await expect(number(page)).toHaveText('2'); // it is that of all projects
      await page.reload();
      await expect(home(page).getByRole('heading', { level: 1 })).toHaveText('blog');
      await go(page, 'Inbox');
      await expect(rows(page)).toHaveCount(1);
      await showsAll(page);
      await expect(rows(page)).toHaveCount(2);
    });

    test('while there is no project the page begins in the Chat with Agenity', async ({ page }, info) => {
      api.sessions = [];
      api.itself = {};
      await open(page);
      await expect(page.getByRole('heading', { name: 'What shall we do?' })).toBeVisible();
      await go(page, 'Home');
      await expect(home(page).getByRole('heading', { name: 'There is no project yet' })).toBeVisible();
      await expect(home(page).getByRole('button', { name: 'New work' }), 'one way to begin').toHaveCount(1);
      await looks(page, info.outputPath(`home-none-${screen}.png`));
    });
  });
}

test('Home says when what is new cannot be read, and it is there again by itself', async ({ page }, info) => {
  asks();
  let down = true;
  await page.route('**/api/v1/home*', (r) => (down ? r.abort() : r.fallback()));
  await open(page, '/app/#/home');
  const trouble = home(page).getByRole('alert'), shown = page.getByTestId('home-is-new');
  await expect(trouble).toContainText('What is new cannot be shown now');
  await expect(page.getByTestId('numbers'), 'the numbers are there').toBeVisible();
  await expect(trouble).toContainText(/answer/i);
  await page.screenshot({ path: info.outputPath('trouble-home.png') });
  await trouble.getByRole('button', { name: 'Try again' }).click();
  await expect(trouble).toContainText(/answer/i);
  down = false;
  api.news();
  await expect(shown).toHaveCount(1);
  await expect(trouble).toHaveCount(0);
  // What was there stays when the next answer does not come, and it says of when it is.
  down = true;
  api.news();
  await expect(trouble).toContainText('This is how it was just now');
  await expect(shown).toHaveCount(1);
  await page.screenshot({ path: info.outputPath('trouble-old-home.png') });
});

test('Home waits for a slow daemon, and says that', async ({ page }, info) => {
  asks();
  await page.route('**/api/v1/home?*', async (r) => { await new Promise((done) => setTimeout(done, 7000)); await r.fallback(); });
  await open(page, '/app/#/home');
  await expect(page.getByTestId('one-project'), 'the numbers are there at once').toBeVisible();
  const status = home(page).getByRole('status').filter({ hasText: 'Looking up' });
  await expect(status).toHaveText('Looking up what is new …');
  await expect(status).toContainText('This takes longer than usual.', { timeout: 8000 });
  await page.screenshot({ path: info.outputPath('slow-home.png') });
  await expect(part(page, 'What holds the work up')).toBeVisible({ timeout: 10_000 });
  await expect(status).toHaveCount(0);
});

test('a ticket on Home opens over it, and the way back leads there', async ({ page }) => {
  api.sessions = [...api.sessions, agent('cem', { team: 'blog', plan: { goal: 'y' } }), agent('dee', { team: '' })].map((s: any) => ({ ...s, repo_url: 'https://git.example.org/ada/shop' }));
  api.board = { server: 'Gitea', cards: [ticket(12, 'The order page', 'work'), ticket(9, 'The list of cakes', 'proven'), ticket(3, 'A note', 'work')] };
  api.home[''] = {}; api.home[''].news = api.home.shop.news = [{ id: 'ticket 9 shop', kind: 'finished', team: 'shop', text: 'The list of cakes', at: ago(200), ticket: { number: 9, title: 'The list of cakes', url: 'https://git.example.org/ada/shop/issues/9' } }];
  await open(page);
  await expect(page.getByTestId('portfolio').getByRole('link')).toHaveCount(2);
  const shown = page.getByTestId('top-projects').locator('[aria-current]'), sheet = (name: string) => page.getByRole('dialog', { name });
  await expect(shown).toHaveText('All');
  await part(page, /^New/).getByRole('link', { name: /The list of cakes/ }).click();
  await expect(sheet('The list of cakes')).toBeVisible();
  await expect(sheet('The list of cakes').getByRole('link', { name: 'Open it at Gitea' })).toHaveAttribute('href', 'https://git.example.org/ada/shop/issues/9');
  await expect(page).toHaveURL(/\?project=shop#\/ticket\/9$/);
  await page.keyboard.press('Escape');
  await expect(sheet('The list of cakes')).toHaveCount(0);
  await expect(page).toHaveURL(/\/app\/#\/$/);
  await expect(shown, 'it is still the Home of all projects').toHaveText('All');
  // What is new without somebody who told it, too; and a project of its own stays as well.
  await page.goto(api.url + '/app/?project=shop#/');
  await part(page, /^New/).getByRole('link', { name: /The list of cakes/ }).click();
  await expect(sheet('The list of cakes')).toBeVisible();
  await page.goBack();
  await expect(sheet('The list of cakes')).toHaveCount(0);
  await expect(shown).toContainText('shop');
});

test('a Git server that is silent and a project without a ticket are said', async ({ page }, info) => {
  Object.assign(api.home.shop, { tickets: 'old', tickets_read: ago(12) });
  await open(page);
  await expect(part(page, 'What holds the work up')).toContainText('The Git server does not answer. The tickets are as they were 12 minutes ago.');
  Object.assign(api.home.shop, { tickets_read: undefined });
  api.courseNews();
  await expect(part(page, 'What holds the work up'), 'by itself').toContainText('The Git server does not answer. The tickets are as Agenity knew them last.');
  api.home.shop = { says: 'There is no ticket yet, and nobody is at work now.', lead: 'ann' };
  api.course.shop = { cards: [], course: { at: [], lines: {}, ways: [] } } as any;
  await page.reload();
  await expect(home(page)).toContainText('No tickets here');
  await expect(part(page, 'What holds the work up')).toHaveCount(0);
  await page.screenshot({ path: info.outputPath('no-ticket.png') });
});

// Each step of the way, on each width and in both looks: readable, large enough for a finger, nothing outside.
for (const theme of ['light', 'dark']) for (const [width, height] of WIDTHS) {
  test(`each step can be read, ${width}, ${theme}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height });
    await keeps(page, { 'chepherd-theme': theme, 'ws-chat': 'ann' });
    const picture = (step: string, root?: string) => looks(page, info.outputPath(`step-${step}-${width}-${theme}.png`), root);
    const talk = '[data-testid="conversation"]';
    asks();
    api.messages.push({ id: 'q9', author: 'operator', body: 'How far is the order page?', created_at: ago(3), delivered: ['ann'], at_once: { text: 'The order page, #12, is in work, and its tests run.', by: 'Agenity', at: ago(3) } });
    api.tells('ann', 'decision', 'Prices are shown with tax.', { at: ago(2) });
    await open(page, '/app/#/talk/ann');
    await expect(page.getByTestId('at-once')).toBeVisible();
    await expect(page.getByTestId('conversation').getByRole('button', { name: 'Take back' })).toBeVisible();
    await picture('chat', talk);
    api.messages.push({ id: 'm9', author: 'ann', body: 'It is done.', created_at: ago(0), answers: 'q9' });
    const it = shows();
    api.news();
    await expect(page.getByTestId('conversation').getByRole('link', { name: 'Look at it in the Inbox' })).toBeVisible();
    await picture('chat-answered-and-look', talk);

    await go(page, 'Home');
    api.kept = [{ ...it, id: 'k1', files: it.files, noted: ago(60) }, { ...it, id: 'k2', text: 'How we name things: short words, no numbers.', files: [], noted: ago(60 * 24 * 9) }];
    for (const [hours, says] of [[1 / 60, '1 minute'], [0.001, 'less than a minute'], [1, '1 hour']] as const) {
      api.home.shop.waited = [{ day: '2026-12-30', asked: 0, hours: 0 }, { day: '2026-12-31', asked: 1, hours }];
      await page.reload();
      await expect(part(page, 'What holds the work up').getByText(/^In the last/)).toHaveText(`In the last 2 days you were asked once. Something waited for you for ${says}.`);
    }
    await picture('home');
    await open(page, '/app/#/inbox/done');
    await page.getByRole('button', { name: 'Kept for you' }).click();
    await expect(page.getByTestId('kept').getByRole('listitem')).toHaveCount(2);
    await picture('kept-for-me', '[data-testid="kept"]');
  });
}

// Whoever shows the page of a moment that is over gives it that moment. It is all to read, and none to press.
test('a moment that is over shows what was then, and nothing can be answered there', async ({ page }, info) => {
  const q = asks();
  Object.assign(q, { ended: ago(0), how: 'answered', said: 'A new one' });
  api.home.shop = { ...api.home.shop, past: true, now: ago(60 * 26), says: '5 of 32 points were proven, 1 ticket was in work, and 1 question waited for you.', proven: 5,
    questions: [{ ...q, ended: undefined, at: ago(60 * 27) }], for_you: 1, look: [{ id: 'l', kind: 'look', team: 'shop', from: 'bob', text: 'A drawing.', at: ago(60 * 27) }], to_look_at: 1, work: [{ name: 'bob', team: 'shop', ticket: { number: 9, title: 'The list of cakes' }, since: ago(60 * 28) }],
    news: [{ id: 'x', kind: 'decision', team: 'shop', by: 'ann', text: 'Prices are shown with tax.', at: ago(60 * 27) }] };
  await open(page);
  await expect(home(page).getByRole('heading', { level: 2 })).toContainText(['What held the work up', 'What was new then']);
  await expect(home(page)).toContainText('One question waited for you then.');
  await expect(strip(page), 'what waits now is not of then').toHaveCount(0);
  await expect(home(page).getByRole('button', { name: 'Take back' })).toHaveCount(0);
  await looks(page, info.outputPath('past.png'));
  await expect(number(page)).toHaveCount(0); // the red number is that of now
});

// The moment is that of the whole page (lib/moment.svelte.js). Whoever drags through the past asks for hundreds of them.
test('Home goes with the page through the past, and back to now', async ({ page }) => {
  asks();
  let asked = 0, slow = 0, most = 0, open4 = 0;
  await page.route('**/api/v1/home?*', async (r) => { asked++; most = Math.max(most, ++open4); await new Promise((done) => setTimeout(done, slow)); await r.fallback(); open4--; });
  api.homeThen = (at) => ({ news: [{ id: 'n', kind: 'finished', team: 'shop', by: 'ann', text: `It was ${new Date(at).toISOString()}.`, at: new Date(at).toISOString() }] });
  const says = page.getByTestId('home-news');
  const then = Date.parse('2026-12-29T06:30:00Z');
  await open(page, `/app/?at=${new Date(then).toISOString()}#home`);
  await expect(says).toContainText('It was 2026-12-29T06:30:00.000Z.');
  await expect(strip(page), 'what waits is that of now').toHaveCount(0);
  expect(api.visits, 'who looks at the past has not seen what is new').toEqual([]);
  // What is new now does not come into the past.
  const before = asked;
  api.news();
  api.courseNews();
  await page.waitForTimeout(3500);
  expect(asked).toBe(before);

  slow = 60;
  const stops = then + 199 * 60_000;
  await page.evaluate(async (then) => {
    for (let i = 0; i < 200; i++) {
      history.replaceState(null, '', `?at=${new Date(then + i * 60_000).toISOString()}`);
      dispatchEvent(new PopStateEvent('popstate'));
      await new Promise((done) => requestAnimationFrame(done));
    }
  }, then);
  await expect(says, 'the last moment counts, not the last answer').toContainText(`It was ${new Date(stops).toISOString()}.`);
  expect(most, 'one question after the other').toBe(1);
  expect(asked - before, 'it does not ask for each picture').toBeLessThan(100);
  expect(asked - before, 'but it moves with the finger').toBeGreaterThan(5);
  slow = 0;
  await page.getByRole('button', { name: 'Back to now' }).click();
  await expect(says).toHaveCount(0);
  await expect(strip(page)).toBeVisible();
  await expect.poll(() => api.visits).toEqual(['shop']);
});

// The bar with the views makes room for the keyboard. What the Inbox says stays.
test('while somebody writes on a phone the Inbox stays as it is', async ({ page }) => {
  asks();
  await page.setViewportSize({ width: 390, height: 844 });
  await inbox(page);
  await opens(page, 'Which bank account');
  const box = page.getByTestId('in-say-box').getByRole('textbox').or(page.getByRole('textbox').and(page.getByTestId('in-say-box')));
  await box.fill('That of my wife.');
  await page.setViewportSize({ width: 390, height: 460 }); // the keyboard is there
  await expect(page.getByRole('navigation', { name: 'Agenity' })).toBeHidden();
  await expect(box).toBeInViewport({ ratio: 1 });
  await expect(box).toHaveValue('That of my wife.');
});

// Two notices of a project that nobody looked at took a third of a phone. Each stands with its own project, and over the others there is one line.
for (const [width, theme] of [[390, 'light'], [390, 'dark'], [1360, 'light'], [1360, 'dark']] as const) test(`what waits in other projects is one line, and leads there, ${width} wide, ${theme}`, async ({ page }, info) => {
  const plan = { goal: 'x', how: 'One writes, I look at it.', state: 'approved', at: '2026-12-31T08:00:00Z' };
  api.sessions = [agent('ann', { team: 'shop', plan: { goal: 'x' } }), agent('cem', { team: 'blog', plan, stat_sheet: { token_budget_usd: 0.1 }, spent: { usd: 0.1 } }), agent('eva', { team: 'band', plan: { ...plan, state: 'waits' } })];
  api.home.blog = { ...api.home.shop, lead: 'cem', work: [] };
  api.home.band = { ...api.home.shop, lead: 'eva', work: [] };
  await keeps(page, { 'chepherd-theme': theme });
  await page.setViewportSize({ width, height: width === 390 ? 780 : 860 });
  const whole = page.getByTestId('money-line').or(page.getByTestId('plan-line')).or(page.getByTestId('plan-begun')), line = page.getByTestId('elsewhere-line');
  for (const at of ['/app/?project=shop#/', '/app/#/', '/app/#/team']) {
    await open(page, at);
    await expect(line).toHaveText(at.includes('shop') ? /^\s*2 agents of other projects need you\.\s*Show\s*$/ : /^\s*2 agents need you\.\s*Show\s*$/);
    await expect(whole).toHaveCount(0);
    expect((await line.boundingBox())!.height, 'one line').toBeLessThan(50);
    expect(await paleTexts(page, '[data-testid="elsewhere-line"]')).toEqual([]);
    await fits(page);
    await page.screenshot({ path: info.outputPath(`elsewhere-${at.includes('shop') ? 'other' : at.endsWith('team') ? 'team' : 'all'}-${width}-${theme}.png`) });
  }
  await line.getByRole('button', { name: 'Show' }).click();
  const who = page.getByRole('dialog', { name: 'Who needs you' });
  await expect(who.getByRole('listitem')).toHaveText([/cem · blog\s*needs more money\./, /eva · band\s*has a plan\./]);
  await who.getByRole('button', { name: /blog/ }).click();
  await expect(page).toHaveURL(/project=blog#\/$/);
  await expect(page.getByTestId('money-line')).toContainText('has used its $0.10 and waits.');
  await expect(page.getByTestId('plan-begun')).toBeVisible();
  await expect(line).toHaveText(/eva · band has a plan\.\s*Show/);
  await page.screenshot({ path: info.outputPath(`elsewhere-own-${width}-${theme}.png`) });
  await line.getByRole('button', { name: 'Show' }).click();
  await expect(page).toHaveURL(/project=band#\/$/);
  await expect(page.getByTestId('plan-line')).toHaveCount(1);
  await expect(line).toHaveText(/cem · blog needs more money\.\s*Show/);
});
