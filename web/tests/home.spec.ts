// The first page, and the way of each kind of message to the person (docs/adr/0031). In a real browser
// with a stand-in for the daemon, on a computer and on a phone.
import { test, expect, type Locator, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { bar, go, place, show } from './page';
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
const home = (page: Page) => page.getByTestId('home');
/** Something new to read: a dot at Talk, and where the conversation stands beside the page at the way to all of them. */
const dot = (page: Page) => place(page, 'Talk').getByLabel('Something new').or(page.getByRole('button', { name: 'All conversations, something new' }));
/** It has come. Beside the page the person reads it at once. */
const comes = async (page: Page, words: string) => { if (page.viewportSize()!.width >= 1240) await expect(page.getByTestId('conversation')).toContainText(words); else await expect(dot(page)).toBeVisible(); };
const cards = (page: Page) => home(page).getByTestId('question');
const number = (page: Page) => place(page, 'Home').getByLabel(/waits? for you/);
const fits = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth), 'nothing stands out of the screen').toBeLessThanOrEqual(page.viewportSize()!.width);
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEElEQVR4nGP4z8AARAwQCgAf7gP9i18U1AAAAABJRU5ErkJggg==', 'base64');
const shows = () => {
  const files = { 'new/order.html': '<h1 style="color:#246">Order here</h1><p>Four cakes, and a box for each.</p><img src="img/cake.png" width="90" height="60"><script>top.stolen = 1</script>', 'new/img/cake.png': PNG, 'new/notes.txt': 'hello' };
  const it = api.tells('ann', 'look', 'The new drawing of the order page.', { at: ago(5), files: Object.entries(files).map(([name, f]) => ({ name, size: Buffer.byteLength(f) })) });
  api.shown[it.id] = files;
  return it;
};
const part = (page: Page, name: RegExp | string) => home(page).getByRole('region', { name });
/** All of Home in one picture, and before it: nothing stands outside or is pale, and a finger hits all of it. */
async function looks(page: Page, path: string, root = '[data-testid="home"]') {
  await page.evaluate(() => Promise.all(document.getAnimations().filter((a) => a.effect!.getTiming().iterations !== Infinity).map((a) => a.finished))); // a sheet comes up pale
  await fits(page);
  expect(await paleTexts(page, root), 'texts that are hard to read').toEqual([]);
  const mine = root.includes('conversation') ? '[data-testid=message] button' : 'button, a, select, summary'; // the head and the box of the chat are not of here
  expect(await page.locator(root).evaluate((top, mine) => [...top.querySelectorAll(mine)].filter((b) => { const r = b.getBoundingClientRect(); return r.width > 0 && r.height < 43.5; }).map((b) => b.textContent), mine), 'too small for a finger').toEqual([]);
  const size = page.viewportSize()!;
  const more = await page.locator(root).evaluate((e) => e.scrollHeight - e.clientHeight);
  if (more > 0) await page.setViewportSize({ width: size.width, height: size.height + more });
  await page.waitForTimeout(120);
  await page.screenshot({ path, animations: 'disabled' });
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
    await expect(page.getByTestId('home-says')).toHaveText('24 of 32 points are proven, and one agent is at work.');
    const far = home(page).getByRole('meter', { name: 'Points proven' });
    await expect(far).toHaveAttribute('aria-valuetext', '24 of 32');
    await expect(far).toHaveAttribute('aria-valuenow', '75');
    await expect(home(page)).toContainText('6 points are a guess: their tickets have no size yet.');
    // In this order, each with its number, and only that of the questions is red.
    await expect(home(page).getByRole('heading', { level: 2 })).toHaveText([/^For you\s*2$/, /^To look at\s*1$/, /^At work\s*1$/, /^New since /]);
    await expect(part(page, /^For you/).getByRole('img', { name: '2 things wait for you' })).toHaveText('2');
    await expect(cards(page).first().getByRole('button').first(), 'the first thing under the sentence, also on a phone').toBeInViewport();
    await expect(cards(page).first()).toContainText('ann · 20 minutes ago');
    await expect(cards(page).first().getByRole('heading')).toHaveText('Which bank account gets the payments?');
    await expect(cards(page).first()).toContainText('The contract with the bank is yours.');
    await expect(cards(page).first()).toContainText('Until then: All but the payment goes on.');
    await expect(cards(page).first().getByRole('button')).toHaveText(['The one of the shop', 'A new one', 'Something else …', 'You decide']);
    await expect(page.getByTestId('home-waited')).toHaveText('In the last 2 days you were asked 3 times. Something waited for you for 3.5 hours.');
    const works = part(page, /^At work/).getByRole('listitem');
    await expect(works).toContainText('bob');
    await expect(works).toContainText('Kimi K3.1 Pro');
    await expect(works.getByRole('link', { name: '#12 The order page' })).toHaveAttribute('href', '/app/?project=shop#/ticket/12');
    await expect(works).toContainText('The page is there, and I check it on a small phone. · 4 minutes ago');
    await expect(part(page, /^New since/).getByRole('listitem')).toHaveText([/^\s*Decided: Prices are shown with tax\..*Take back/s, /^\s*Finished: The menu is online\..*#11/s, /^\s*Done: The list of cakes.*#9/s]);
    await expect.poll(() => api.visits).toEqual(['shop']);
    // The number is on Home only, and it counts nothing else.
    await expect(number(page)).toHaveText('2');
    await comes(page, 'The menu is online.');
    await expect(bar(page)).not.toContainText(/[13-9]/);
    await expect(page).toHaveTitle('(2) Home · Agenity');
    await expect.poll(() => home(page).locator('iframe').contentFrame().locator('img').evaluate((e: HTMLImageElement) => e.naturalWidth)).toBe(2);
    await page.screenshot({ path: info.outputPath(`home-first-${width}-${theme}.png`) });
    await looks(page, info.outputPath(`home-${width}-${theme}.png`));
    // The same from right to left, with a title that nobody has made shorter.
    const long = 'Donaudampfschifffahrtsgesellschaftskapitän'.repeat(3) + ' orders bread for the whole crew, and nobody has thought of a title that is shorter than this one';
    api.home.shop.work[0].ticket.title = long;
    api.home.shop.news[2].text = long;
    api.tells('ann', 'question', long, { why: long, choices: [long], at: ago(1) });
    api.news();
    await expect(cards(page)).toHaveCount(3);
    await page.evaluate(() => { document.documentElement.dir = 'rtl'; });
    const outside = await home(page).evaluate((top) => { const box = top.getBoundingClientRect(); return [...top.querySelectorAll('*')].filter((e) => !e.closest('[inert]') && !e.classList.contains('heard')).filter((e) => { const r = e.getBoundingClientRect(); return r.width > 2 && (r.right > box.right + 1 || r.left < box.left - 1); }).map((e) => `${e.tagName} ${e.className} ${e.textContent!.slice(0, 40)}`); });
    expect(outside, 'from right to left something stands outside').toEqual([]);
    await looks(page, info.outputPath(`home-long-rtl-${width}-${theme}.png`));
  });
}

/** The lead of the shop wants more than it may, and Agenity has asked. */
function planWaits() {
  const at = ago(6);
  api.sessions[0].plan = { goal: 'Make the order page faster', state: 'waits', how: 'Two of them write, each a half of the page. The third one tries everything out on a small phone.', agents: [{ program: 'opencode', model: 'deepseek/deepseek-flash', does: 'writes the code' }], together: 3, usd: 18, at };
  return api.tells('ann', 'question', `Do you say yes to this plan? At most 3 helpers at the same time, and at most $18.00 in all.\n\n${api.sessions[0].plan.how}`, { plan: at, why: 'You want to be asked before bigger work.', meanwhile: 'nothing of it begins.', choices: ['Yes', 'No'], at });
}
// Work stands still until somebody says a word, so it waits where all that waits for them stands, and not in a grey line.
for (const theme of ['light', 'dark']) for (const [width, height] of WIDTHS) {
  test(`a plan that waits for a yes, ${width}, ${theme}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height });
    await keeps(page, { 'chepherd-theme': theme });
    planWaits();
    await open(page);
    await expect(number(page)).toHaveText('1');
    await expect(page.getByTestId('plan-line'), 'it is said once').toHaveCount(0);
    const card = cards(page);
    await expect(card.getByRole('heading')).toHaveText('Do you say yes to this plan? At most 3 helpers at the same time, and at most $18.00 in all.');
    await expect(card).toContainText('The third one tries everything out on a small phone.');
    await expect(card).toContainText('Until then: nothing of it begins.');
    await expect(card.getByRole('button')).toHaveText(['Yes', 'No', 'Something else …', 'Read the plan', 'You decide']);
    await expect(card.getByRole('button').first(), 'without a move on a phone too').toBeInViewport();
    await looks(page, info.outputPath(`plan-home-${width}-${theme}.png`));
    await card.getByRole('button', { name: 'Read the plan' }).click();
    const plan = page.getByRole('dialog', { name: 'The plan of ann' });
    await expect(plan).toContainText('writes the code');
    await page.screenshot({ path: info.outputPath(`plan-read-${width}-${theme}.png`), animations: 'disabled' });
    await plan.getByRole('button', { name: 'Close' }).click();
    await expect(card.getByRole('button', { name: 'Read the plan' })).toBeFocused();
    await open(page, '/app/?project=shop#/talk/ann');
    await page.reload(); // after the long picture the page takes a phone of its own height for one with its keyboard
    const said = page.getByTestId('conversation').getByTestId('question');
    await expect(said).toContainText('You want to be asked before bigger work.');
    await looks(page, info.outputPath(`plan-talk-${width}-${theme}.png`), '[data-testid="conversation"]');
    await said.getByRole('button', { name: 'Yes', exact: true }).click();
    await expect(page.getByTestId('question')).toHaveCount(0);
    await expect(number(page)).toHaveCount(0);
    expect(api.sent).toMatchObject([{ text: 'Yes' }]);
  });
}
test('a plan that waits for the yes of somebody else is no question here', async ({ page }) => {
  api.answered(planWaits().id, 'x'); // the daemon tells nobody what waits for another one
  await open(page);
  await expect(page.getByTestId('plan-line')).toContainText('ann has a plan. Say yes in the conversation, or what should be different.');
  await expect(cards(page)).toHaveCount(0);
  api.sessions[0].plan.heard = ago(0); // somebody has, and the lead reads it
  await expect(page.getByTestId('plan-line')).toHaveCount(0);
});

test.describe('with the conversation beside Home', () => {
  test.use({ viewport: { width: 1360, height: 620 } });
  const talk = (page: Page) => page.getByTestId('conversation');
  const its = (page: Page, text: string) => talk(page).getByTestId('message').filter({ hasText: text }).first();
  /** Holds each call to this address until it is let go, so that what the page says before the answer can be read. */
  async function holds(page: Page, address: string) { // once it goes, all of them go
    let go = () => {};
    const goes = new Promise<void>((is) => { go = is; });
    await page.route(address, async (r) => { await goes; await r.continue(); });
    return () => go();
  }

  test('a question and something to look at have one card, and the conversation leads to it', async ({ page }, info) => {
    for (const n of [1, 2, 3]) api.tells('bob', 'question', `Another one, ${n}`, { why: 'It is yours.', choices: ['Yes', 'No'], at: ago(60) });
    asks();
    shows();
    await keeps(page, { 'ws-chat': 'ann' });
    await open(page);
    const says = its(page, 'Which bank account'), card = cards(page).filter({ hasText: 'Which bank account' });
    await expect(says).toContainText('A question for you');
    await expect(says.getByRole('button')).toHaveText(['Answer it on Home']);
    await expect(page.getByRole('button', { name: 'The one of the shop' })).toHaveCount(1);
    await expect(card).not.toBeInViewport();
    await says.getByRole('button').click();
    await expect(card).toBeFocused();
    await expect(card).toBeInViewport({ ratio: 1 });
    await page.keyboard.press('Tab');
    await expect(card.getByRole('button', { name: 'The one of the shop' })).toBeFocused();
    await expect(its(page, 'The new drawing').getByRole('button')).toHaveText(['Look at it on Home']);
    await expect(page.getByRole('button', { name: 'Keep for me' })).toHaveCount(1);
    await its(page, 'The new drawing').getByRole('button').click();
    await expect(home(page).getByTestId('look')).toBeInViewport();
    await looks(page, info.outputPath('beside-home.png'), '[data-testid="conversation"]');
    await home(page).getByRole('button', { name: 'Keep for me' }).click();
    await expect(its(page, 'The new drawing')).toContainText('Kept for you. It stands in the library, under Mine.');
  });

  test('both say at once that it is answered, and both ask again when it did not go out', async ({ page }) => {
    asks();
    await keeps(page, { 'ws-chat': 'ann' });
    await open(page);
    const says = its(page, 'Which bank account');
    api.forYouNo = 'The answer could not be kept. The log says why.';
    let go = await holds(page, '**/for-you/*/answer');
    await cards(page).getByRole('button', { name: 'A new one' }).click();
    for (const at of [cards(page), says]) {
      await expect(at.getByRole('status')).toHaveText('Your answer: A new one');
      await expect(at.getByRole('button')).toHaveCount(0);
    }
    go();
    await expect(cards(page).getByRole('alert')).toHaveText(api.forYouNo);
    await expect(cards(page).getByRole('button', { name: 'A new one' })).toBeVisible();
    await expect(says.getByRole('button', { name: 'Answer it on Home' })).toBeVisible();
    // The same when they write the answer in the conversation.
    api.forYouNo = '';
    go = await holds(page, '**/chats/ann/messages');
    await page.getByTestId('chat-box').fill('That of the shop, please.');
    await page.getByTestId('chat-send').click();
    for (const at of [cards(page), says]) await expect(at.getByRole('status')).toHaveText('Your answer: That of the shop, please.');
    go();
    await expect(home(page)).toContainText('Nothing waits for you.');
    await expect(says.getByRole('button')).toHaveCount(0);
    await expect(talk(page).getByTestId('question')).toHaveCount(0);
  });

  test('where Home does not show it, the conversation keeps the card with its buttons', async ({ page }) => {
    api.sessions.push(agent('eva', { team: 'blog', plan: { goal: 'y' } }));
    asks();
    await keeps(page, { 'ws-chat': 'ann', 'ws-chat-with': 'blog' }); // they have opened it while the page was about the blog
    const card = talk(page).getByTestId('question'), four = ['The one of the shop', 'A new one', 'Something else …', 'You decide'];
    for (const path of ['/app/?project=blog#/', '/app/?project=shop#/board', '/app/?project=shop#/talk/ann', `/app/?project=shop&at=${ago(60)}#/`]) {
      await open(page, path);
      await expect(card.getByRole('button'), path).toHaveText(four);
    }
    await open(page, '/app/?project=shop#/');
    await expect(cards(page).getByRole('button')).toHaveText(four);
    await expect(card).toHaveCount(0);
    await page.evaluate(() => { location.hash = '#/talk/ann'; });
    await expect(card.getByRole('button')).toHaveText(four);
    // Home cannot be read, and the page knows nothing of it: then there is no other card.
    await page.route('**/api/v1/home?*', (r) => r.abort());
    await open(page, '/app/?project=shop#/');
    await page.reload();
    await expect(home(page).getByRole('alert')).toBeVisible();
    await card.getByRole('button', { name: 'A new one' }).click();
    await expect.poll(() => api.sent).toMatchObject([{ text: 'A new one' }]);
  });
});

for (const [screen, size] of Object.entries(SCREENS)) {
  test.describe(screen, () => {
    test.use({ viewport: size });

    test('question: one tap answers it, and it goes away everywhere', async ({ page, context }) => {
      asks();
      await open(page);
      const other = await context.newPage(); // another device of theirs
      await other.goto(api.url + '/app/');
      await expect(number(other)).toHaveText('1');
      await cards(page).getByRole('button', { name: 'The one of the shop' }).click();
      await expect(home(page)).toContainText('Nothing waits for you. The team goes on.');
      await expect(number(page)).toHaveCount(0);
      await expect(number(other)).toHaveCount(0);
      await expect(other.getByTestId('home')).toContainText('Nothing waits for you.');
      await expect(page).toHaveTitle('Home · Agenity');
      expect(api.sent).toMatchObject([{ text: 'The one of the shop' }]);
      expect(typeof api.sent[0].zone).toBe('number');
      await other.close();
    });

    test('question: with own words, and what did not go out can be tried again', async ({ page }) => {
      asks();
      await open(page);
      await cards(page).getByRole('button', { name: 'Something else …' }).click();
      const field = cards(page).getByLabel('Your answer');
      await expect(field).toBeFocused();
      api.forYouNo = 'The answer could not be kept. The log says why.';
      await field.fill('That of my wife.');
      await field.press('Enter');
      await expect(cards(page).getByRole('alert')).toHaveText(api.forYouNo);
      await expect(field).toHaveValue('That of my wife.');
      await fits(page);
      api.forYouNo = '';
      await cards(page).getByRole('button', { name: 'Send' }).click();
      await expect(cards(page)).toHaveCount(0);
      expect(api.sent).toMatchObject([{ text: 'That of my wife.' }]);
    });

    // The answer is the proof, so it is asked with what they saw when it does not work.
    test('question: whether a ticket works', async ({ page }, info) => {
      const proof = (number: number) => api.tells('ann', 'question', `Ticket ${number}, Order bread and choose a time: does it work?`, { proof: true, ticket: number, repo: 'https://git.example.org/ada/shop', why: 'Order a bread on your own phone, and look whether the bakery has it.', choices: ['It works', 'It does not work'], at: ago(20) });
      proof(7);
      await open(page);
      await expect(cards(page).getByRole('button')).toHaveText(['It works', 'It does not work', 'You decide']);
      await expect(cards(page).getByRole('link', { name: 'Open the ticket' })).toHaveAttribute('href', '/app/?project=shop#/ticket/7');
      await cards(page).getByRole('button', { name: 'It does not work' }).click();
      const field = cards(page).getByLabel('What did you see?');
      await expect(field).toBeFocused();
      await looks(page, info.outputPath(`home-proof-${screen}.png`), '[data-testid="home"] [data-testid="question"]');
      api.forYouNo = 'The Git server does not answer now.';
      await field.fill('The hour is wrong.');
      await field.press('Enter');
      await expect(cards(page).getByRole('alert')).toHaveText(api.forYouNo);
      await expect(field).toHaveValue('The hour is wrong.');
      api.forYouNo = '';
      await field.press('Enter');
      await expect(cards(page)).toHaveCount(0);
      proof(8);
      api.news();
      await cards(page).getByRole('button', { name: 'It works', exact: true }).click();
      await expect(cards(page)).toHaveCount(0);
      expect(api.sent.map((s: any) => s.text)).toEqual(['It does not work: The hour is wrong.', 'It works']);
    });

    // It stands on Home, in the chat, on the Board and in the sheet of its ticket, and an answer in one of them is the answer in all.
    test('question: whether a ticket works has one state in all places', async ({ page }, info) => {
      const repo = 'https://git.example.org/ada/shop', works = (name: string) => page.getByRole('dialog').getByRole('button', { name, exact: true });
      const talk = page.getByTestId('conversation'), buttons = talk.getByTestId('question').getByRole('button'), states = talk.getByTestId('answered');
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
      await expect(buttons.filter({ hasText: 'You decide' })).toHaveCount(3);
      await expect(number(page)).toHaveText('3');

      const sheetOf = async (n: number) => { await talk.getByTestId('message').filter({ hasText: `Ticket ${n},` }).getByRole('link', { name: 'Open the ticket' }).click(); await expect(works('It works')).toBeVisible(); };
      const closes = async () => { await page.keyboard.press('Escape'); await expect(page.getByRole('dialog')).toHaveCount(0); };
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
      await expect(buttons.filter({ hasText: 'You decide' })).toHaveCount(1);
      await expect(number(page)).toHaveText('1');

      await open(page, '/app/#/home');
      await expect(cards(page)).toHaveCount(1);
      await cards(page).getByRole('button', { name: 'It works', exact: true }).click();
      await expect(cards(page)).toHaveCount(0);
      await expect(number(page)).toHaveCount(0);
      await open(page, '/app/#/talk/ann');
      await expect(states).toHaveCount(3);
      await expect(buttons).toHaveCount(0);
      await looks(page, info.outputPath(`one-state-${screen}.png`), '[data-testid="conversation"]');
    });

    test('question: somebody else was faster', async ({ page }) => {
      const q = asks();
      await open(page);
      await expect(cards(page)).toBeVisible();
      Object.assign(q, { ended: ago(0), how: 'answered', said: 'A new one' }); // this page has not heard it yet
      await cards(page).getByRole('button', { name: 'You decide' }).click();
      await expect(cards(page).getByRole('alert').or(home(page).getByText('Nothing waits for you.'))).toBeVisible();
      await expect(home(page)).toContainText('Nothing waits for you.');
      expect(api.sent).toEqual([]);
    });

    test('question: it stands in the chat too, and an answer there says what it is about', async ({ page }, info) => {
      const q = asks();
      await keeps(page, { 'ws-chat': 'ann' });
      await open(page, '/app/#/talk/ann');
      const talk = page.getByTestId('conversation'), box = page.getByTestId('chat-box'), says = page.getByTestId('chat-answers');
      await expect(talk).toContainText('A question for you');
      await expect(talk.getByTestId('question')).toContainText('The contract with the bank is yours.');
      await expect(talk.getByTestId('question').getByRole('button')).toHaveText(['The one of the shop', 'A new one', 'Something else …', 'You decide']);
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
      await expect(talk.getByTestId('question')).toHaveCount(0);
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
      await comes(page, 'On Friday, when nothing comes between.');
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
      await expect(home(page)).toContainText(/Nothing has changed since (yesterday, )?\d\d:\d\d( [AP]M)?\./);
      await home(page).getByText('Decided for you before that: 1').click();
      await home(page).getByRole('button', { name: 'Take back' }).click();
      await expect.poll(() => d).toMatchObject({ how: 'taken back' });
    });

    test('look: it stands there as it looks, and says where it lies when it is kept for the project', async ({ page }, info) => {
      const it = shows();
      await open(page);
      const look = home(page).getByTestId('look'), waits = part(page, /^To look at/).getByRole('heading', { level: 2 });
      await expect(look).toContainText('The new drawing of the order page.');
      await expect(waits).toHaveText(/^To look at\s*1$/);
      await expect(number(page), 'it does not call').toHaveCount(0);
      const small = look.locator('iframe');
      await expect(small).toHaveAttribute('sandbox', '');
      await expect(small.contentFrame().getByRole('heading', { name: 'Order here', includeHidden: true })).toHaveCount(1);
      await look.getByRole('button', { name: 'See it large: new/order.html' }).click();
      const sheet = page.getByRole('dialog', { name: 'The new drawing of the order page.' });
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
      await expect(waits, 'it still waits').toHaveText(/1$/);
      api.forYouNo = '';
      await look.getByRole('button', { name: 'Keep for the project' }).click();
      await expect(look.getByRole('status')).toHaveText('Kept for the project: docs/kept/order.html in its repository.');
      expect(api.sent.at(-1)).toEqual({ for: 'project' });
      await expect(look.getByRole('link', { name: 'docs/kept/order.html' })).toHaveAttribute('href', 'https://git.example.org/ada/shop/blob/main/docs/kept/order.html');
      await expect(waits).toHaveText(/^To look at\s*$/);
      await page.waitForTimeout(3500); // the page has read all of it once more
      await expect(look.getByRole('status'), 'it goes away before they have read where it lies').toBeVisible();
      await expect(look.getByRole('button', { name: 'Keep for me' })).toHaveCount(0);
      await page.reload();
      await expect(home(page).getByRole('heading', { name: 'For you' })).toBeVisible();
      await expect(look).toHaveCount(0);
    });

    test('look: kept for the person it is theirs, and they can delete it', async ({ page }, info) => {
      shows();
      await keeps(page, { 'ws-chat': 'ann' });
      await open(page, '/app/#/talk/ann');
      const there = page.getByTestId('message').filter({ hasText: 'The new drawing' });
      await expect(there.getByRole('button', { name: /See it large/ })).toBeVisible();
      await looks(page, info.outputPath(`look-chat-${screen}.png`), '[data-testid="look"]');
      await there.getByRole('button', { name: 'Keep for me' }).click();
      await expect(there.getByRole('status')).toHaveText('Kept for you. It stands in the library, under Mine.');
      await go(page, 'Home');
      await expect(home(page).getByTestId('look')).toHaveCount(0);
      await home(page).getByRole('button', { name: 'Kept for you: 1' }).click();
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
      await expect(home(page).getByRole('button', { name: /Kept for you/ })).toHaveCount(0);
    });

    test('look: no, and another device that was faster', async ({ page }) => {
      const it = shows();
      api.tells('bob', 'look', 'How we name things: short words.');
      await open(page);
      const look = home(page).getByTestId('look');
      await expect(look).toHaveCount(2);
      const words = look.filter({ hasText: 'How we name things' });
      await expect(words.getByRole('button', { name: /large|file/ })).toHaveCount(0);
      await words.getByRole('button', { name: 'No', exact: true }).click();
      await expect(words.getByRole('status')).toHaveText('Not kept.');
      Object.assign(it, { ended: ago(0), how: 'kept for me', where: '' }); // the page does not know it yet
      const other = look.filter({ hasText: 'The new drawing' });
      await other.getByRole('button', { name: 'Keep for the project' }).click();
      await expect(other.getByRole('alert')).toHaveText('You have kept this already.');
      await expect(other.getByRole('status')).toContainText('Kept for you. It stands in the library');
      await expect(part(page, /^To look at/).getByRole('heading', { level: 2 })).toHaveText(/^To look at\s*$/);
    });

    test('finished, problem and progress: they raise nothing', async ({ page }) => {
      const done = api.tells('ann', 'finished', 'The menu is online.'), no = api.tells('ann', 'problem', 'The check of the form failed twice.');
      api.home.shop.news = [{ ...no, by: 'ann' }, { ...done, by: 'ann' }];
      await open(page);
      await expect(part(page, /^New/).getByRole('listitem')).toHaveText([/^\s*Finished: The menu/]);
      await expect(part(page, 'What went wrong').getByRole('listitem')).toHaveText([/^\s*The check of the form failed twice\./]);
      await expect(number(page)).toHaveCount(0);
      await expect(dot(page)).toHaveCount(0);
      await expect(part(page, 'For you')).toContainText('Nothing waits for you.');
    });

    test('what went wrong comes right after what waits, in short, and the first screen says that there is something', async ({ page }) => {
      for (let i = 0; i < 4; i++) api.tells('ann', 'question', `Question ${i}: which one is it?`, { choices: ['This one', 'That one'] });
      shows();
      const went = ['A card was charged twice.', 'The mail did not go out.', 'The copy of the night is missing.', 'A page was slow.'].map((text) => ({ ...api.tells('ann', 'problem', text), by: 'ann' }));
      api.home.shop.news = [...went, ...Array.from({ length: 12 }, (_, i) => ({ id: `f${i}`, kind: 'finished', team: 'shop', by: 'bob', text: `Piece ${i}`, at: ago(9) }))];
      await open(page);
      const wrong = part(page, 'What went wrong'), first = wrong.getByRole('listitem').first(), asked = cards(page).first(), leads = home(page).getByRole('button', { name: '4 went wrong' });
      await expect(first).toContainText('A card was charged twice.');
      await expect(asked, 'what is asked begins on the first screen').toBeInViewport();
      const heads = await home(page).getByRole('heading', { level: 2 }).allTextContents();
      expect(heads.map((h) => h.replace(/\s*\d+\s*$/, '')).slice(0, 2), 'who hears the page hears it in this order').toEqual(['For you', 'What went wrong']);
      const y = async (what: Locator) => (await what.boundingBox())!;
      const last = await y(cards(page).last()), at = await y(wrong), work = await y(part(page, /^At work/));
      expect(at.y, 'under the last question').toBeGreaterThanOrEqual(last.y + last.height);
      expect(at.y + at.height, 'and above all else').toBeLessThanOrEqual(work.y);
      await expect(leads, 'without a finger on the page').toBeInViewport({ ratio: 1 });
      await leads.click();
      await expect(first).toBeInViewport({ ratio: 1 });
      await expect(wrong.getByRole('heading')).toBeFocused();
      await expect(wrong.getByRole('heading'), 'whole, not cut by the edge').toBeInViewport({ ratio: 1 });
      if (screen === 'computer') {
        await page.setViewportSize({ width: 1720, height: 900 });
        await expect(leads, 'here it stands beside the questions').toHaveCount(0);
        await home(page).evaluate((e) => e.scrollTo(0, 0));
        await expect(first).toBeInViewport({ ratio: 1 });
        await page.setViewportSize({ width: 1360, height: 900 });
      }
      await expect(wrong.getByRole('listitem').filter({ visible: true })).toHaveCount(3);
      await wrong.getByText('And 1 more').click();
      await expect(wrong.getByRole('listitem').filter({ visible: true })).toHaveCount(4);
      await expect(part(page, /^New/)).not.toContainText('charged twice');
      await expect(number(page), 'it asks nothing of the person').toHaveAccessibleName(/^4 /);
      expect(await wrong.evaluate((e) => { const red = getComputedStyle(document.documentElement).getPropertyValue('--red').trim(); const probe = document.body.appendChild(Object.assign(document.createElement('i'), { style: `color:${red}` })); const is = getComputedStyle(probe).color; probe.remove(); return [e, ...e.querySelectorAll('*')].filter((x) => getComputedStyle(x).color === is).length; }), 'nothing of it is red').toBe(0);
      await first.getByRole('button').click();
      await expect(page.getByTestId('conversation')).toContainText('A card was charged twice.');
    });

    if (screen === 'phone') test('that something went wrong stands on the first screen of every phone, whatever else is there', async ({ page }) => {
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
      // A long name gives way, and the point under the picture does not move when it comes.
      const name = 'a-shop-with-a-name-that-nobody-can-read-on-a-phone';
      api.sessions = [agent('ann', { team: name, plan: { goal: 'x' } }), agent('bob', { team: 'blog' })];
      api.home[name] = { ...api.home.shop, news: went.map((n) => ({ ...n, team: name })) };
      await page.goto(`${api.url}/app/?project=${name}&load=long#/`);
      await expect(leads).toBeInViewport({ ratio: 1 });
      await fits(page);
      expect((await home(page).getByRole('combobox', { name: 'Project' }).boundingBox())!.width, 'enough of it can be read').toBeGreaterThan(120);
    });

    test('a message without a kind stands in the chat and raises no number', async ({ page }) => {
      await open(page);
      await expect(home(page)).toBeVisible();
      api.messages.push({ id: 'k1', author: 'ann', body: 'Thanks, it goes on.', created_at: ago(0) });
      api.news();
      await comes(page, 'Thanks, it goes on.');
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
      await expect(page.getByTestId('home-says')).toHaveText('One agent is at work in your 2 projects, and 2 questions wait for you.');
      await expect(part(page, /^For you/).getByRole('heading', { level: 2 })).toHaveText(/^For you\s*2$/);
      await expect(cards(page)).toHaveCount(2);
      await expect(cards(page).last()).toContainText('cem · blog');
      await expect(cards(page).last().getByRole('button')).toHaveText(['Answer …', 'You decide']);
      await expect(page.getByTestId('home-project')).toHaveCount(2);
      await page.getByTestId('home-project').filter({ hasText: 'blog' }).click();
      await expect(home(page).getByRole('heading', { level: 1 })).toHaveText('blog');
      await expect(cards(page)).toHaveCount(1);
      await expect(number(page)).toHaveText('2'); // it is that of all projects
      await page.reload();
      await expect(home(page).getByRole('heading', { level: 1 })).toHaveText('blog');
      await home(page).getByLabel('Project', { exact: true }).selectOption('All projects');
      await expect(cards(page)).toHaveCount(2);
      await looks(page, info.outputPath(`home-all-${screen}.png`));
    });

    test('while there is no project the page begins in the Chat with Agenity', async ({ page }, info) => {
      api.sessions = [];
      api.itself = {};
      await open(page);
      await expect(page.getByRole('heading', { name: 'What shall we do?' })).toBeVisible();
      await go(page, 'Home');
      await expect(home(page)).toContainText('There is no project yet');
      await expect(home(page).getByRole('heading', { level: 1 })).toHaveText('Home');
      await looks(page, info.outputPath(`home-none-${screen}.png`));
      await home(page).getByRole('button', { name: 'Say what you want' }).click();
      await expect(page.getByRole('heading', { name: 'What shall we do?' })).toBeVisible();
    });
  });
}

test('Home says when it cannot be read, and is there again by itself', async ({ page }, info) => {
  asks();
  let down = true;
  await page.route('**/api/v1/home*', (r) => (down ? r.abort() : r.fallback()));
  await open(page);
  const trouble = home(page).getByRole('alert');
  await expect(trouble).toContainText('Your project cannot be shown now');
  await expect(trouble).toContainText(/answer/i);
  await page.screenshot({ path: info.outputPath('trouble.png') });
  await trouble.getByRole('button', { name: 'Try again' }).click();
  await expect(trouble).toContainText(/answer/i);
  down = false;
  api.news();
  await expect(cards(page)).toHaveCount(1);
  await expect(trouble).toHaveCount(0);
  // What was there stays when the next answer does not come, and it says of when it is.
  down = true;
  api.news();
  await expect(trouble).toContainText('This is how it was just now');
  await expect(cards(page)).toHaveCount(1);
  await page.screenshot({ path: info.outputPath('trouble-old.png') });
});

test('Home waits for a slow daemon, and says that', async ({ page }, info) => {
  asks();
  await page.route('**/api/v1/home', async (r) => { await new Promise((done) => setTimeout(done, 7000)); await r.fallback(); });
  await open(page);
  await expect(home(page).getByRole('status')).toHaveText('Looking up your project …');
  await expect(home(page).getByRole('status')).toContainText('This takes longer than usual.', { timeout: 8000 });
  await page.screenshot({ path: info.outputPath('slow.png') });
  await expect(cards(page)).toHaveCount(1, { timeout: 10_000 });
  await expect(home(page).getByRole('status')).toHaveCount(0);
});

test('a ticket on Home opens over it, also over that of all projects, and the way back leads there', async ({ page }) => {
  api.sessions = [...api.sessions, agent('cem', { team: 'blog', plan: { goal: 'y' } }), agent('dee', { team: '' })].map((s: any) => ({ ...s, repo_url: 'https://git.example.org/ada/shop' }));
  api.board = { server: 'Gitea', cards: [ticket(12, 'The order page', 'work'), ticket(9, 'The list of cakes', 'proven'), ticket(3, 'A note', 'work')] };
  api.home.shop.news = [{ id: 'ticket 9 shop', kind: 'ticket', team: 'shop', text: 'The list of cakes', at: ago(200), ticket: { number: 9, title: 'The list of cakes', url: 'https://git.example.org/ada/shop/issues/9' } }];
  await open(page);
  await expect(page.getByTestId('home-project')).toHaveCount(2);
  const says = home(page).getByRole('combobox', { name: 'Project' }), sheet = (name: string) => page.getByRole('dialog', { name });
  await expect(says).toHaveValue('/');
  await home(page).getByRole('link', { name: '#12 The order page' }).click();
  await expect(sheet('The order page')).toBeVisible();
  await expect(sheet('The order page').getByRole('link', { name: 'Open it at Gitea' })).toHaveAttribute('href', 'https://git.example.org/ada/shop/issues/12');
  await expect(page).toHaveURL(/\?project=shop#\/ticket\/12$/);
  await page.keyboard.press('Escape');
  await expect(sheet('The order page')).toHaveCount(0);
  await expect(page).toHaveURL(/\/app\/#\/$/);
  await expect(says, 'it is still the Home of all projects').toHaveValue('/');
  // What is new without somebody who told it, too; and a project of its own stays as well.
  await page.goto(api.url + '/app/?project=shop#/');
  await part(page, /^New since/).getByRole('link', { name: /The list of cakes/ }).click();
  await expect(sheet('The list of cakes')).toBeVisible();
  await page.goBack();
  await expect(sheet('The list of cakes')).toHaveCount(0);
  await expect(says).toHaveValue('shop');
});

test('where nothing is new one line says so, and who is at work has the place', async ({ page }) => {
  await page.setViewportSize({ width: 1360, height: 860 });
  await open(page);
  const says = home(page).getByText(/^Nothing has changed since .+\.$/);
  await expect(says).toBeVisible();
  await expect(home(page).getByRole('heading', { name: /^New/ })).toHaveCount(0);
  const line = (await says.boundingBox())!, you = (await part(page, /^For you/).boundingBox())!, work = (await part(page, /^At work/).boundingBox())!;
  expect(line.height, 'one line').toBeLessThan(26);
  expect(line.y + line.height, 'under the head').toBeLessThanOrEqual(you.y);
  expect(work.x, 'beside what waits, not under it').toBeGreaterThan(you.x + you.width);
  expect(Math.abs(work.y - you.y)).toBeLessThan(2);
  // Something comes: it stands under the sentence that nothing waits, and who is at work stays where it is.
  api.home.shop.news = [{ id: 'ticket 9 shop', kind: 'ticket', team: 'shop', text: 'The list of cakes', at: ago(1), ticket: { number: 9, title: 'The list of cakes' } }];
  api.news();
  await expect(home(page).getByRole('heading', { name: /^New since/ })).toBeVisible();
  await expect(says).toHaveCount(0);
  expect((await part(page, /^At work/).boundingBox())!.x).toBe(work.x);
  const now = (await part(page, /^New since/).boundingBox())!, sentence = (await part(page, /^For you/).boundingBox())!;
  expect([now.x, now.y > sentence.y + sentence.height], 'no column is empty under one sentence').toEqual([sentence.x, true]);
  // On a phone it does not push the question down.
  await page.setViewportSize({ width: 390, height: 844 });
  api.home.shop.news = [];
  await page.reload();
  await expect(says).toBeVisible();
  expect((await says.boundingBox())!.y).toBeGreaterThan((await part(page, /^At work/).boundingBox())!.y);
});

test('a Git server that is silent and a project without a ticket are said', async ({ page }, info) => {
  Object.assign(api.home.shop, { tickets: 'old', tickets_read: ago(12) });
  await open(page);
  await expect(page.getByTestId('home-old')).toHaveText('The Git server does not answer. The tickets are as they were 12 minutes ago.');
  api.home.shop = { says: 'There is no ticket yet, and nobody is at work now.', lead: 'ann' };
  api.news();
  await expect(page.getByTestId('home-says')).toHaveText('There is no ticket yet, and nobody is at work now.');
  await expect(home(page).getByRole('meter')).toHaveCount(0);
  await expect(part(page, 'At work')).toContainText('Nobody is at work now.');
  await page.screenshot({ path: info.outputPath('no-ticket.png') });
});

// Each step of the way, on each width and in both looks: readable, large enough for a finger, nothing outside.
for (const theme of ['light', 'dark']) for (const [width, height] of WIDTHS) {
  test(`each step can be read, ${width}, ${theme}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height });
    await keeps(page, { 'chepherd-theme': theme, 'ws-chat': 'ann' });
    const picture = (step: string, root?: string) => looks(page, info.outputPath(`step-${step}-${width}-${theme}.png`), root);
    const talk = '[data-testid="conversation"]';
    const q = asks();
    api.messages.push({ id: 'q9', author: 'operator', body: 'How far is the order page?', created_at: ago(3), delivered: ['ann'], at_once: { text: 'The order page, #12, is in work, and its tests run.', by: 'Agenity', at: ago(3) } });
    api.tells('ann', 'decision', 'Prices are shown with tax.', { at: ago(2) });
    await open(page, '/app/#/talk/ann');
    await expect(page.getByTestId('at-once')).toBeVisible();
    await expect(page.getByTestId('conversation').getByRole('button', { name: 'Take back' })).toBeVisible();
    await picture('chat', talk);
    api.messages.push({ id: 'm9', author: 'ann', body: 'It is done.', created_at: ago(0), answers: 'q9' });
    const it = shows();
    api.news();
    await expect(page.getByTestId('look').getByRole('button', { name: /large/ })).toBeVisible();
    await picture('chat-answered-and-look', talk);

    await go(page, 'Home');
    await cards(page).getByRole('button', { name: 'Something else …' }).click();
    await cards(page).getByLabel('Your answer').fill('That of my wife.');
    await picture('own-answer');
    const look = home(page).getByTestId('look');
    await look.getByRole('button', { name: /large/ }).click();
    await expect(page.getByTestId('shown').locator('iframe').contentFrame().getByRole('heading', { name: 'Order here' })).toBeVisible();
    await picture('look-large', '[data-testid="shown"]');
    await page.keyboard.press('Escape');
    api.forYouNo = 'The main branch of this repository takes nothing without a pull request. Ask the lead to bring it in, or keep it for yourself.';
    await look.getByRole('button', { name: 'Keep for the project' }).click();
    await expect(look.getByRole('alert')).toBeVisible();
    await picture('look-refused');
    api.forYouNo = '';
    await look.getByRole('button', { name: 'Keep for the project' }).click();
    await expect(look.getByRole('status')).toBeVisible();
    api.kept = [{ ...it, id: 'k1', files: it.files, noted: ago(60) }, { ...it, id: 'k2', text: 'How we name things: short words, no numbers.', files: [], noted: ago(60 * 24 * 9) }];
    for (const [hours, says] of [[1 / 60, '1 minute'], [0.001, 'less than a minute'], [1, '1 hour']] as const) {
      api.home.shop.waited = [{ day: '2026-12-30', asked: 0, hours: 0 }, { day: '2026-12-31', asked: 1, hours }];
      await page.reload();
      await expect(page.getByTestId('home-waited')).toHaveText(`In the last 2 days you were asked once. Something waited for you for ${says}.`);
    }
    api.home.shop.waited = [];
    Object.assign(q, { ended: ago(0), how: 'answered' });
    api.news();
    await expect(home(page)).toContainText('Nothing waits for you.');
    await picture('kept-for-the-project');
    await home(page).getByRole('button', { name: 'Kept for you: 2' }).click();
    await expect(page.getByTestId('kept').getByRole('listitem')).toHaveCount(2);
    await picture('kept-for-me', '[data-testid="kept"]');
  });
}

test('Home fills the page: what waits has the room it needs, and nothing stands beside an empty column', async ({ page }, info) => {
  api.home.shop.waited = [{ day: '2026-12-31', asked: 1, hours: 0.01 }];
  api.home.shop.news = [1, 2, 3].map((n) => ({ id: 'ticket ' + n, kind: 'ticket', team: 'shop', text: 'The list of cakes', at: ago(n), ticket: { number: n, title: 'The list of cakes' } }));
  const laid = () => home(page).locator('.columns').evaluate((columns) => {
    const parts = [...columns.querySelectorAll('section, .charts')].map((e) => e.getBoundingClientRect()).filter((b) => b.height > 0);
    const starts = [...new Set(parts.map((b) => Math.round(b.left)))].sort((a, b) => a - b), all = columns.getBoundingClientRect();
    return { columns: starts.length, filled: parts.reduce((n, b) => n + b.width * b.height, 0) / (all.width * all.height) };
  });
  asks();
  shows();
  for (const width of [390, 720, 1100, 1360, 1700]) {
    await page.setViewportSize({ width, height: 900 });
    if (width === 390) await open(page);
    await expect(home(page).getByTestId('home-waited')).toHaveText('Today you were asked once. Something waited for you for less than a minute.');
    const now = await laid();
    await page.screenshot({ path: info.outputPath(`home-fills-${width}.png`) });
    expect(now.columns, `${width}: columns`).toBe(width < 720 ? 1 : 2);
    expect(now.filled, `${width}: how much of the page has something in it`).toBeGreaterThan(0.55);
    if (width < 720) continue;
    expect((await cards(page).first().boundingBox())!.width, `${width}: the room for a question`).toBeGreaterThan(460);
    const [keep, me, no] = await Promise.all(['Keep for the project', 'Keep for me', 'No'].map(async (name) => (await home(page).getByRole('button', { name, exact: true }).boundingBox())!.y));
    expect([me - keep, no - keep], `${width}: the answers stand beside each other`).toEqual([0, 0]);
  }
});

// Whoever shows the page of a moment that is over gives it that moment. It is all to read, and none to press.
test('a moment that is over shows what was then, and nothing can be answered there', async ({ page }, info) => {
  const q = asks();
  Object.assign(q, { ended: ago(0), how: 'answered', said: 'A new one' });
  api.home.shop = { ...api.home.shop, past: true, now: ago(60 * 26), says: '5 of 32 points were proven, 1 ticket was in work, and 1 question waited for you.', proven: 5,
    questions: [{ ...q, ended: undefined, at: ago(60 * 27) }], for_you: 1, look: [{ id: 'l', kind: 'look', team: 'shop', from: 'bob', text: 'A drawing.', at: ago(60 * 27) }], to_look_at: 1, work: [{ name: 'bob', team: 'shop', ticket: { number: 9, title: 'The list of cakes' }, since: ago(60 * 28) }],
    news: [{ id: 'x', kind: 'decision', team: 'shop', by: 'ann', text: 'Prices are shown with tax.', at: ago(60 * 27) }] };
  await open(page);
  await expect(home(page)).toContainText('How it was: ');
  await expect(home(page).getByRole('heading', { level: 2 })).toHaveText([/Waited for you then\s*1/, /To look at\s*1/, /In work then\s*1/, 'What was new then']);
  await expect(cards(page)).toContainText('The contract with the bank is yours.');
  await expect(cards(page).getByRole('button')).toHaveCount(0);
  await expect(page.getByTestId('look')).toContainText('A drawing.');
  await expect(page.getByTestId('look').getByRole('button', { name: /Keep|No/ })).toHaveCount(0);
  await expect(part(page, /^In work then/)).toContainText('#9 The list of cakes');
  await expect(part(page, /^In work then/)).toContainText('since');
  await expect(home(page).getByRole('button', { name: 'Take back' })).toHaveCount(0);
  await expect(number(page)).toHaveCount(0); // the red number is that of now
  await looks(page, info.outputPath('past.png'));
});

// The moment is that of the whole page (lib/moment.svelte.js). Whoever drags through the past asks for hundreds of them.
test('Home goes with the page through the past, and back to now', async ({ page }) => {
  asks();
  let asked = 0, slow = 0, most = 0, open4 = 0;
  await page.route('**/api/v1/home?*', async (r) => { asked++; most = Math.max(most, ++open4); await new Promise((done) => setTimeout(done, slow)); await r.fallback(); open4--; });
  api.homeThen = (at) => ({ says: `It was ${new Date(at).toISOString()}.` });
  const then = Date.parse('2026-12-29T06:30:00Z');
  await open(page, `/app/?at=${new Date(then).toISOString()}#home`);
  await expect(page.getByTestId('home-says')).toHaveText('It was 2026-12-29T06:30:00.000Z.');
  await expect(cards(page)).toHaveCount(0);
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
  await expect(page.getByTestId('home-says'), 'the last moment counts, not the last answer').toHaveText(`It was ${new Date(stops).toISOString()}.`);
  expect(most, 'one question after the other').toBe(1);
  expect(asked - before, 'it does not ask for each picture').toBeLessThan(100);
  expect(asked - before, 'but it moves with the finger').toBeGreaterThan(5);
  slow = 0;
  await page.getByRole('button', { name: 'Back to now' }).click();
  await expect(page.getByTestId('home-says')).toHaveText('24 of 32 points are proven, and one agent is at work.');
  await expect(cards(page)).toHaveCount(1);
  await expect.poll(() => api.visits).toEqual(['shop']);
});

test('news of the tickets shows by itself', async ({ page }) => {
  await open(page, '/app/#home');
  await expect(page.getByTestId('home-says')).toHaveText('24 of 32 points are proven, and one agent is at work.');
  Object.assign(api.home.shop, { says: '1 of 3 tickets are proven, and nobody is at work now.', proven: 1, of: 3, unit: 'tickets' });
  api.courseNews();
  await expect(page.getByTestId('home-says')).toHaveText('1 of 3 tickets are proven, and nobody is at work now.');
  await expect(home(page).getByRole('meter', { name: 'Tickets proven' })).toHaveAttribute('aria-valuetext', '1 of 3');
  Object.assign(api.home.shop, { tickets: 'old' });
  api.courseNews();
  await expect(page.getByTestId('home-old')).toHaveText('The Git server does not answer. The tickets are as Agenity knew them last.');
});

// The bar with the views makes room for the keyboard. What Home says stays.
test('while somebody writes on a phone Home stays as it is', async ({ page }) => {
  asks();
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page);
  const far = home(page).getByRole('meter', { name: 'Points proven' });
  await expect(far).toBeVisible();
  await cards(page).getByRole('button', { name: 'Something else …' }).click();
  await cards(page).getByLabel('Your answer').fill('That of my wife.');
  await page.setViewportSize({ width: 390, height: 460 }); // the keyboard is there
  await expect(page.getByRole('navigation', { name: 'Agenity' })).toBeHidden();
  await expect(far).toBeVisible();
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
