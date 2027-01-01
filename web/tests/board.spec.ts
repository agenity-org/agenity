// The board of a project and the sheet of a ticket: what they say, moving a ticket by hand, by key and out of the
// sheet, the addresses, and what they say when something is missing, slow or very much.
import { test, expect, type Page } from '@playwright/test';
import { place, theRed } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { LARGE, WORK, middle, paceOf, speedOf } from './speed';
import { ticket } from './tickets';

let api: StandIn;
let pageErrors: string[];

test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const NOW = '2026-12-29T10:30:00Z';
const REPO = 'https://github.com/example/bakery';
const at = (day: number, hour: number, minute = 0) => new Date(Date.UTC(2026, 11, day, hour - 4, minute)).toISOString(); // in Muscat
const person = { person: true }, by = (name: string, model = '') => ({ agent: name, id: `${name}-1`, model });

/** A bakery that takes orders: one ticket of each kind of place, and one that waits for the person. */
function bakery() {
  api.sessions = [agent('lead', { team: 'bakery', repo_url: REPO, plan: { goal: 'Take orders for bread' } }), agent('ann', { team: 'bakery', repo_url: REPO }), agent('eyes', { team: 'bakery', repo_url: REPO })];
  api.board = {
    server: 'GitHub', cards: [
      ticket(12, 'Guests see which bread is sold out', 'wishes', { named: false, guessed: true, points: 5 }),
      ticket(11, 'Pay with a card', 'ready', { points: 8 }),
      ticket(10, 'Which mail service costs least', 'ready', { type: 'spike', points: 2 }),
      ticket(9, 'Choose a time to collect', 'work', { points: 5, agent: 'ann' }),
      ticket(8, 'The list of orders loads twice', 'work', { type: 'bug', points: 3, handed: true }),
      ticket(7, 'Order bread and choose a time', 'built', { points: 8, asked: 'person', back: 1, updated: at(29, 9, 40) }),
      ticket(6, 'A mail when the bread is ready', 'built', { points: 3, asked: 'eyes' }),
      ticket(3, 'The door says when it is open', 'proven', { points: 3, updated: at(28, 9) }),
      ticket(2, 'The page of the bakery', 'proven', { points: 5, back: 1, updated: at(29, 7) }),
    ],
  };
  api.sheets[7] = {
    text: 'A guest chooses a bread, says how many, and **chooses a time** to collect it.\n\n- No account is needed\n- The bakery sees the order at once',
    proven_when: 'A guest orders a bread on their phone, and the bakery sees the order with its time.',
    way: [
      { step: 'wishes', at: at(28, 9), by: by('lead') }, { step: 'ready', at: at(28, 9, 20), by: by('lead') }, { step: 'work', at: at(28, 13), by: by('ann') },
      { step: 'review', at: at(28, 16), by: by('ann') }, { step: 'returned', at: at(28, 17), by: by('lead'), how: 'review.returned' }, { step: 'work', at: at(28, 17, 5), by: by('ann') },
      { step: 'review', at: at(28, 19), by: by('ann') }, { step: 'checked', at: at(28, 19, 6), by: {} }, { step: 'read', at: at(28, 20), by: by('lead', 'some-model') },
      { step: 'merged', at: at(28, 20, 10), by: by('lead') }, { step: 'built', at: at(28, 20, 10), by: by('lead') },
    ],
    hands: [
      { ...by('ann', 'gpt-5.5'), built: true, since: at(28, 13), until: at(28, 19), tokens: 930_400, uses: [{ activity: 'build', in: 700_000, out: 30_400 }, { activity: 'rework', in: 190_000, out: 10_000 }] },
      { ...by('lead', 'some-model'), role: 'tech-lead', since: at(28, 19, 30), until: at(28, 20), tokens: 61_000, uses: [{ activity: 'review', in: 60_000, out: 1000 }] },
    ],
    models: { 'gpt-5.5': 'GPT 5.5', 'some-model': 'Some Model' }, roles: { 'tech-lead': 'Tech Lead' },
    asked: { to: 'person', by: by('lead'), at: at(29, 9, 40), words: 'Order a bread **on your phone**, and look whether the bakery has it: the red one is what I could not see.' },
    poker: {
      at: at(28, 9, 20), points: 8, cards: [
        { question: 'count', model: 'Opus 5.6', card: '3', round: 1, because: 'One page and a list.' }, { question: 'compare', model: 'GPT 5.5', card: '8', round: 1, because: 'Nobody has chosen a time here yet, so it is just above the page of the bakery.' },
        { question: 'count', model: 'Opus 5.6', card: '5', round: 2, because: 'The hours of the bakery were not in my count.' }, { question: 'compare', model: 'GPT 5.5', card: '8', round: 2, because: 'It is still above the page of the bakery.' }, { question: 'risk', model: 'Kimi K2.5', card: '8', round: 2, because: 'Two guests can take the last bread at the same time.' },
      ],
    },
    pulls: [{ number: 21, url: `${REPO}/pull/21`, commit: 'abc', into: 'main', merged: true, title: 'Orders with a time', files: '7', added: 210, removed: 34 }],
    talk: [{ id: 1, at: at(28, 12), agent: 'lead', text: 'The times come from the hours of the bakery.' }, { id: 2, at: at(28, 17), agent: 'lead', text: 'On a small phone the times lie over each other.' }],
  };
  api.sheets[2] = {
    text: '', way: [{ step: 'work', at: at(28, 9), by: by('ann') }, { step: 'merged', at: at(28, 12), by: {} }, { step: 'built', at: at(28, 12), by: {} }, { step: 'returned', at: at(28, 14), by: by('eyes'), how: 'proof.failed' },
      { step: 'work', at: at(28, 14), by: by('ann') }, { step: 'built', at: at(28, 18), by: {} }, { step: 'proven', at: at(29, 7), by: by('eyes'), how: 'seen' }],
    proofs: [
      { id: 'own:2:b', at: at(29, 7), by: by('eyes', 'some-model'), passed: true, how: 'seen', shown: 'picture', words: 'I opened the page on a phone and read the hours.' },
      { id: 'own:2:a', at: at(28, 14), by: by('eyes', 'some-model'), passed: false, how: 'seen', words: 'On a phone the hours stand outside of the page.' },
    ],
    models: { 'some-model': 'Some Model' }, hands: [{ ...by('ann'), built: true, since: at(28, 9), until: at(28, 18) }],
  };
  api.named = { '#7': 4 };
}

async function open(page: Page, { theme = 'light', where = '' } = {}) {
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${where || '#/board/sprint'}`);
}
const board = (page: Page) => page.getByTestId('board');
const column = (page: Page, id: string) => page.locator(`[data-column="${id}"]`);
const card = (page: Page, number: number) => page.locator(`[data-ticket="${number}"]`);
/** What stands under the name of a column. */
const head = (page: Page, id = '') => page.locator(`[data-column${id && `="${id}"`}] .head p`);
const sheet = (page: Page, name?: string) => page.getByRole('dialog', name ? { name } : {});
/** The steps of the ticket that is open, each with what its sheet says of it. */
const theWay = (page: Page) => sheet(page).getByTestId('way').locator('.row').evaluateAll((all) => all.map((e) => `${e.querySelector('b')!.textContent}: ${e.querySelector('.fact')!.textContent}`));

test('each column says what is in it and how many points that is, and what waits for the person stands out', async ({ page }) => {
  bakery();
  await open(page);
  await expect(board(page).getByRole('heading', { level: 3 })).toHaveText(['Wishes', 'Ready', 'In work', 'Waits for proof', 'Proven']); // nothing is set aside, so nothing says so
  // A number says what it counts, and a ticket without a size has none that looks like one.
  await expect(head(page)).toHaveText(['1 without a size', '10 points', '8 points', '11 points', '8 points']);
  await expect(board(page).getByRole('region', { name: 'Waits for proof, 11 points in 2 tickets' })).toBeVisible();
  await expect(card(page, 7)).toContainText('Waits for you');
  await expect(card(page, 6)).toContainText('eyes looks whether it works');
  await expect(card(page, 9)).toContainText('ann works on it');
  await expect(card(page, 8)).toContainText('Handed in');
  await expect(card(page, 12)).toContainText('No size yet');
  await expect(card(page, 10)).toContainText('Research');
  await expect(board(page).getByText('Waits for you')).toHaveCount(1);
  // It is red because the person has to do something, and nothing else is.
  const is = await theRed(page), red = (n: number) => card(page, n).evaluate((e, is) => getComputedStyle(e).boxShadow.includes(is), is);
  expect([await red(7), await red(6)]).toEqual([true, false]);
  await expect(column(page, 'proven').getByTestId('ticket-card').first()).toContainText('The page of the bakery'); // the newest first
});

test('the ticket that Agenity itself has put there says so, and moves no points', async ({ page }) => {
  bakery();
  api.board.cards.push(ticket(20, 'Each change is tried out by itself before it counts', 'ready', { type: 'chore', points: 2, own: true }));
  await open(page);
  await expect(head(page)).toHaveText(['1 without a size', '10 points', '8 points', '11 points', '8 points']);
  await expect(card(page, 20)).toContainText('Agenity’s own');
  await expect(card(page, 20)).not.toContainText('2 points');
  await card(page, 20).click();
  await expect(sheet(page, 'Each change is tried out by itself before it counts')).toContainText('chore, 2 points. Agenity itself has put it there, and it counts apart');
});

test('a ticket that stands still after red checks says so in one line, and who decides', async ({ page }) => {
  bakery();
  api.board.cards.push(ticket(21, 'Pay by card', 'work', { agent: 'ben', held: { reds: 3, by: 'lead' } }), ticket(22, 'Pay by link', 'work', { agent: 'ben', held: { reds: 5 } }));
  await open(page);
  await expect(card(page, 21)).toContainText(/Held: 3 red checks in a row\. .+ decides how it goes on/);
  await expect(card(page, 22)).toContainText('Held: 5 red checks in a row. It waits in the Inbox');
  await card(page, 22).click();
  await expect(sheet(page, 'Pay by link').getByTestId('ticket-held')).toHaveText('Held: 5 red checks in a row. It waits in the Inbox');
});

test('before a ticket is built its card says who writes its test', async ({ page }) => {
  bakery();
  api.board.cards.push(ticket(21, 'Pay by card', 'work', { agent: 'ben', held: { reds: 0, test: 'lead' } }), ticket(22, 'Pay by link', 'work', { agent: 'ben', held: { reds: 0, no_test: true } }));
  await open(page);
  await expect(card(page, 21)).toContainText(/\S+ writes its test first/);
  await expect(card(page, 22)).not.toContainText('Held');
  await card(page, 22).click();
  await expect(sheet(page, 'Pay by link').getByTestId('ticket-test')).toHaveText('It is built without a test of its own');
});

test('news of the daemon stands on the board without a hand', async ({ page }) => {
  bakery();
  await open(page);
  await expect(card(page, 9)).toBeVisible();
  const before = api.calls.filter((c) => c === 'GET /api/v1/kanban').length;
  Object.assign(api.board.cards.find((c: any) => c.number === 9), { column: 'built', agent: undefined });
  for (let i = 0; i < 20; i++) api.courseNews(); // news comes in heaps
  await expect(column(page, 'built').locator('[data-ticket="9"]')).toBeVisible();
  await expect(head(page, 'work')).toHaveText('3 points');
  await page.waitForTimeout(700);
  expect(api.calls.filter((c) => c === 'GET /api/v1/kanban').length - before).toBeLessThanOrEqual(2);
});

test('a ticket is moved by hand: it lies there at once, and a refusal brings it back with the reason', async ({ page }) => {
  bakery();
  let go = () => {};
  await page.route('**/api/v1/kanban/move', async (route) => { await new Promise<void>((r) => { go = r; }); await route.continue(); });
  await page.setViewportSize({ width: 1800, height: 900 }); // all columns in sight, with the conversation beside them
  await open(page);
  await card(page, 11).dragTo(column(page, 'work'));
  await expect(column(page, 'work').locator('[data-ticket="11"]')).toContainText('Is being moved'); // the daemon has not answered yet
  await expect(head(page, 'work')).toHaveText('16 points');
  await expect(head(page, 'ready')).toHaveText('2 points');
  await expect.poll(() => { go(); return api.moved.length; }).toBe(1);
  await expect(page.getByRole('status').filter({ hasText: '“Pay with a card” lies under “In work” now.' })).toBeVisible();
  await expect(card(page, 11)).not.toContainText('Is being moved');
  expect(api.moved).toEqual([{ repo: REPO, number: 11, to: 'work', said: '' }]);

  // Where it lies is decided by what the ticket says, and the page says so.
  api.lands[11] = 'wishes';
  await card(page, 11).dragTo(column(page, 'ready'));
  await expect.poll(() => { go(); return api.moved.length; }).toBe(2);
  await expect(page.getByRole('status').filter({ hasText: '“Pay with a card” lies under “Wishes” until it says when it is proven and how big it is.' })).toBeVisible();
  await expect(column(page, 'wishes').locator('[data-ticket="11"]')).toBeVisible();

  // To set it aside there is a place while it is in the hand, and nothing else moves for it.
  const box = async () => (await column(page, 'proven').boundingBox())!, before = await box();
  await card(page, 10).hover();
  await page.mouse.down();
  await column(page, 'work').hover();
  await column(page, 'work').hover();
  await expect(page.getByTestId('set-aside')).toBeVisible();
  expect(await box()).toEqual(before);
  await page.getByTestId('set-aside').hover();
  await page.mouse.up();
  await expect.poll(() => { go(); return api.moved.length; }).toBe(3);
  await expect(column(page, 'parked').locator('[data-ticket="10"]')).toBeVisible();
  await expect(page.getByTestId('set-aside')).toHaveCount(0);

  api.boardError = 'The connected account at GitHub (Ada) may not change the issues of this repository.';
  await card(page, 9).dragTo(column(page, 'proven'));
  await expect.poll(() => { go(); return api.moved.length; }).toBe(4);
  await expect(page.getByRole('alert')).toContainText('“Choose a time to collect” could not be moved');
  await expect(page.getByRole('alert')).toContainText(api.boardError);
  await expect(column(page, 'work').locator('[data-ticket="9"]')).toBeVisible();
});

test('the keyboard alone moves a ticket, opens it and comes back to it', async ({ page }) => {
  bakery();
  await open(page);
  await card(page, 9).focus();
  await page.keyboard.press('Shift+F10');
  const menu = page.getByRole('menu', { name: 'Move “Choose a time to collect”' });
  await expect(menu.getByRole('menuitem')).toHaveText(['Open it', 'To “Ready”', 'To “Waits for proof”', 'To “Proven”', 'To “Set aside”']); // a wish is what a ticket is by itself, and no place to put it
  await page.keyboard.press('End');
  await page.keyboard.press('Enter');
  await expect(column(page, 'parked').locator('[data-ticket="9"]')).toBeFocused(); // the column is there now
  expect(api.moved).toEqual([{ repo: REPO, number: 9, to: 'parked', said: '' }]);
  await page.keyboard.press('Enter');
  await expect(sheet(page, 'Choose a time to collect')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(sheet(page)).toHaveCount(0);
  await expect(card(page, 9)).toBeFocused();
});

test('no short word is parted on a card, however narrow it is', async ({ page }) => {
  bakery();
  api.board.cards.push(ticket(20, 'Look after the order after a week, or after two', 'ready'));
  await open(page);
  for (const width of [761, 800, 860, 940, 1020, 1100, 1240, 1300, 1360]) {
    await page.setViewportSize({ width, height: 860 });
    const parted = await card(page, 20).evaluate((e) => {
      const all: string[] = [], walk = document.createTreeWalker(e, NodeFilter.SHOW_TEXT);
      for (let n = walk.nextNode(); n; n = walk.nextNode()) for (const m of n.textContent!.matchAll(/[A-Za-z]+/g)) {
        const r = document.createRange();
        r.setStart(n, m.index!); r.setEnd(n, m.index! + m[0].length);
        if (r.getClientRects().length > 1) all.push(m[0]);
      }
      return all;
    });
    expect(parted, `${width} wide`).toEqual([]);
  }
});

test('the sheet of a ticket says all that is known of it', async ({ page }) => {
  bakery();
  await open(page);
  await card(page, 7).click();
  const it = sheet(page, 'Order bread and choose a time');
  await expect(it).toContainText('Ticket 7 of bakery, story, 8 points');
  await expect(it).toContainText('Proven when: A guest orders a bread on their phone, and the bakery sees the order with its time.');
  await expect(it).toContainText('What proves a story: Somebody has used it as the one it is made for, and it worked.');
  await expect(it.getByTestId('ticket-ask')).toContainText('Tech Lead asks you to look whether it works.');
  await expect(it.getByTestId('ticket-ask').locator('strong, b').filter({ hasText: 'on your phone' })).toBeVisible();
  await expect(it).toContainText('It is in. Nobody who did not build it has seen it work yet, so its points do not count. It came back once.');
  expect(await theWay(page)).toEqual(['Built: Mon 28 Dec, 19:00', 'Checks: Mon 28 Dec, 19:06', 'Security: no security yet', 'Second reader: Mon 28 Dec, 20:00', 'Merged: Mon 28 Dec, 20:10', 'Test place: no test place yet', 'Proven: waits for you', 'Released: no release yet']);
  await it.getByText('Each step with its time').click();
  await expect(it.getByRole('listitem').filter({ hasText: 'It came back from its review' })).toContainText('28 Dec');
  await expect(it.getByRole('listitem').filter({ hasText: 'Somebody else had read it' })).toContainText('Tech Lead, Some Model');
  await expect(it).toContainText('GPT 5.5, 930 thousand tokens, begun Mon 28 Dec, 13:00');
  await expect(it).toContainText('building: 730 thousand, repairing: 200 thousand');
  await expect(it).toContainText('Some Model because of the role Tech Lead, 61 thousand tokens, looked at it Mon 28 Dec, 19:30');
  await expect(it).not.toContainText('at it now'); // it is in
  await expect(it.getByRole('link', { name: /Orders with a time/ })).toHaveAttribute('href', `${REPO}/pull/21`);
  await expect(it).toContainText('Merged into main, 7 files');
  await expect(it).toContainText('+210 −34');
  await expect(it).toContainText('On a small phone the times lie over each other.');
  await expect(it.getByRole('link', { name: 'Open it at GitHub' })).toHaveAttribute('href', `${REPO}/issues/7`);
  await expect(it).not.toContainText(/sprint/i); // what is not there yet leaves no empty place
  await it.getByRole('button', { name: '4 messages in the team room name it' }).click();
  await expect(sheet(page)).toHaveCount(0);
  await expect(page.getByText('Only what names #7')).toBeVisible();
});

test('the sheet has the cards with their reasons, and who has not said it yet', async ({ page }) => {
  bakery();
  const poker = page.getByTestId('poker'), goes = async (n: number) => { await open(page, { where: `?project=bakery#/ticket/${n}` }); await page.reload(); await expect(poker).toBeVisible(); };
  await goes(7);
  await expect(poker.getByRole('heading', { name: 'Poker: 8 points' })).toBeVisible();
  await expect(poker.getByRole('listitem').filter({ visible: true })).toHaveText([/Card 5\s*How much changes\? The hours of the bakery were not in my count\.\s*Opus 5\.6/, /Card 8\s*Which proven ticket is like it\?.*GPT 5\.5/, /Card 8\s*What can go wrong\? Two guests.*Kimi K2\.5/]);
  await expect(poker).toContainText('The first cards were far apart: 3 and 8. So a third agent came, and each has read the two reasons and said it once more. The middle card counts.');
  await poker.getByText('The first cards and their reasons').click();
  await expect(poker.getByText('One page and a list.')).toBeVisible();

  // Two that agree, or nearly; one alone; one that nobody could size; and what it was like in the end.
  const two = (a: string, b: string) => [{ question: 'count', model: 'Opus 5.6', card: a, round: 1, because: 'One.' }, { question: 'compare', model: 'GPT 5.5', card: b, round: 1, because: 'Two.' }];
  api.sheets[11] = { poker: { at: at(28, 9), points: 8, cards: two('8', '8') } };
  await goes(11);
  await expect(poker).toContainText('Two agents have said it, and neither has seen the card of the other. Both say the same.');
  api.sheets[11] = { poker: { at: at(28, 9), points: 8, cards: two('5', '8') } };
  await goes(11);
  await expect(poker).toContainText('The higher one counts.');
  api.sheets[11] = { poker: { at: at(28, 9), points: 8, cards: two('8', '8').slice(1) } };
  await goes(11);
  await expect(poker).toContainText('One agent has said it.');
  api.sheets[11] = { poker: { at: at(28, 9), points: 3, cards: two('3', '3') } };
  await goes(11);
  await expect(poker.getByRole('heading', { name: 'Size: 8 points' })).toBeVisible();
  await expect(poker).toContainText('The cards said 3 points. Somebody has given it another size since then.');
  Object.assign(api.board.cards.find((c: any) => c.number === 12), { named: true });
  api.sheets[12] = { poker: { at: at(28, 9), points: 0, cards: two('?', '13'), missing: ['Say how many breads there are.'] } };
  await goes(12);
  await expect(poker.getByRole('heading', { name: 'Poker: no size' })).toBeVisible();
  await expect(poker).toContainText('What is missing before it can be sized: Say how many breads there are.');
  await expect(poker).toContainText('They vote again by themselves when its text has changed.');
  api.sheets[2] = { ...api.sheets[2], poker: { at: at(28, 9), points: 5, cards: two('5', '5'), like: 8 } };
  await goes(2);
  await expect(poker).toContainText('In the end it was like a ticket of 8 points here, by the tokens that it took to build it.');
  await expect(poker.getByRole('button')).toHaveCount(0); // its points are counted

  // Nobody has said it: it says who will, and why nobody does.
  for (const [voices, more, says] of [
    [2, {}, 'Two agents say it in a few minutes, and neither sees the card of the other.'], [1, {}, 'One agent says it in a few minutes: there is room for one voice only.'],
    [0, {}, 'No subscription has room now to say how big it is. You can say it.'], [2, { named: false }, 'It gets a size when it says when it is proven.'],
    [2, { type: 'incident', column: 'work' }, 'It is repaired first, and gets its size when it works again.'], [2, { column: 'parked' }, 'It gets a size when somebody takes it up.'],
  ] as const) {
    Object.assign(api.board.cards.find((c: any) => c.number === 12), { named: true, column: 'wishes', type: '' }, more);
    api.sheets[12] = { voices };
    await goes(12);
    await expect(poker.getByRole('heading', { name: 'Size: not known yet' })).toBeVisible();
    await expect(poker).toContainText(says);
  }
});

test('the person says how big a ticket is, and the cards of the others stay beside it', async ({ page }) => {
  bakery();
  await open(page, { where: '?project=bakery#/ticket/7' });
  const it = sheet(page), poker = page.getByTestId('poker');
  await poker.getByRole('button', { name: 'Say it yourself' }).focus();
  await page.keyboard.press('Enter');
  const mine = poker.getByRole('group', { name: 'How big do you say it is?' });
  await expect(mine.getByRole('button')).toHaveText(['1', '2', '3', '5', '8', 'Cancel']);
  await expect(mine.getByRole('button', { name: '1 point', exact: true })).toBeFocused();
  await page.keyboard.press('Tab');
  await page.keyboard.press('Tab');
  await page.keyboard.press('Enter');
  await expect(it.getByRole('status').filter({ hasText: 'Ticket 7 has 3 points now, by your word.' })).toBeVisible();
  await expect(mine).toHaveCount(0);
  await expect(poker.getByRole('button', { name: 'Say it again' })).toBeFocused();
  await expect(poker.getByRole('heading', { name: 'Size: 3 points, by your word' })).toBeVisible();
  await expect(poker).toContainText('The agents have said 8 points. Your word counts.');
  await expect(poker.getByText('Two guests can take the last bread at the same time.')).toBeVisible();
  expect(api.sized).toEqual([{ repo: REPO, number: 7, points: 3 }]);

  // What is refused is said there, and the cards stay to be chosen.
  api.boardError = 'GitHub does not answer now.';
  await poker.getByRole('button', { name: 'Say it again' }).click();
  await expect(mine.getByRole('button', { name: '3 points' })).toHaveAttribute('aria-pressed', 'true');
  await mine.getByRole('button', { name: '5 points' }).click();
  await expect(it.getByRole('alert')).toContainText('“Order bread and choose a time” did not get your size');
  await expect(it.getByRole('alert')).toContainText('GitHub does not answer now.');
  await expect(mine).toBeVisible();
  api.boardError = '';
  await mine.getByRole('button', { name: 'Cancel' }).click();
  await expect(poker.getByRole('button', { name: 'Say it again' })).toBeFocused();

  // Before anybody has voted: then it is ready at once, and nobody else is asked.
  Object.assign(api.board.cards.find((c: any) => c.number === 12), { named: true });
  await open(page, { where: '?project=bakery#/ticket/12' });
  await poker.getByRole('button', { name: 'Say it yourself' }).click();
  await mine.getByRole('button', { name: '2 points' }).click();
  await expect(poker).toContainText('You have said it, so nobody else was asked.');
  await page.keyboard.press('Escape');
  await expect(card(page, 12)).toContainText('2 points'); // in the backlog, which is behind the ticket
});

test('the sheet says how each of the eight steps is, and only what its project has can be opened', async ({ page }) => {
  bakery();
  const names = async (number: number) => { await open(page, { where: `?project=bakery#/ticket/${number}` }); await expect(sheet(page).getByTestId('way')).toBeVisible(); return theWay(page); };
  const none = { safe: 'Security: no security yet', tried: 'Test place: no test place yet', out: 'Released: no release yet' }, not = (...names: string[]) => names.map((n) => `${n}: not yet`);
  await expect.poll(() => names(12)).toEqual([...not('Built', 'Checks'), none.safe, ...not('Second reader', 'Merged'), none.tried, ...not('Proven'), none.out]);
  await expect.poll(() => names(9)).toEqual(['Built: now', ...not('Checks'), none.safe, ...not('Second reader', 'Merged'), none.tried, ...not('Proven'), none.out]);
  await expect.poll(() => names(8)).toEqual(['Built: done', ...not('Checks'), none.safe, 'Second reader: now', ...not('Merged'), none.tried, ...not('Proven'), none.out]);
  await expect.poll(() => names(2)).toEqual(['Built: done', 'Checks: went on without it', none.safe, 'Second reader: went on without it', 'Merged: went on without it', none.tried, 'Proven: Tue 29 Dec, 07:00', none.out]);
  await expect(sheet(page).getByTestId('way').locator('details')).toHaveCount(5);
  // A project in which nobody runs checks and nobody merges.
  api.sheets[8] = { steps: ['wishes', 'ready', 'work', 'proven'] };
  await expect.poll(() => names(8)).toEqual(['Built: done', 'Checks: no checks yet', none.safe, 'Second reader: no reader yet', 'Merged: no merge yet', none.tried, 'Proven: now', none.out]);
  await expect(sheet(page).getByTestId('way').locator('details')).toHaveCount(2);
  await expect(sheet(page)).toContainText('Whoever built it has handed it in. ');
  await expect(sheet(page)).not.toContainText('somebody else reads it');
});

test('the proofs stand there with who saw what, and the picture', async ({ page }) => {
  bakery();
  await open(page);
  await card(page, 2).click();
  const it = sheet(page, 'The page of the bakery');
  await expect(it).toContainText('Proven on Tue 29 Dec, 07:00, by eyes. It came back once. It was repaired.');
  await expect(it.getByRole('article')).toHaveText([/It worked eyes, Some Model, .*I opened the page on a phone and read the hours\./, /It did not work eyes, Some Model, .*outside of the page\./]);
  const picture = it.getByRole('img', { name: 'What eyes, Some Model saw, as a picture' });
  await expect(picture).toBeVisible();
  expect(await picture.evaluate((i: HTMLImageElement) => [i.src.startsWith('blob:'), i.naturalWidth])).toEqual([true, 1]);
  expect(api.asked.filter((a) => a.includes('/pictures/') && /token/.test(a))).toEqual([]); // the sign-in stands in no address
  await expect(it).toContainText('nobody knows how many tokens');
  // The next answer is about the same proof: its picture is not asked for again.
  const asked = api.asked.filter((a) => a.includes('/pictures/')).length;
  api.sheets[2].text = 'Something new.';
  api.courseNews();
  await expect(it).toContainText('Something new.');
  expect(api.asked.filter((a) => a.includes('/pictures/')).length).toBe(asked);
});

test('the person says that it works, or what they saw when it does not', async ({ page }) => {
  bakery();
  api.told = 'ann';
  await open(page);
  await card(page, 7).click();
  let it = sheet(page, 'Order bread and choose a time');
  await it.getByRole('button', { name: 'It does not work' }).click();
  await expect(it.getByLabel('What did you see?')).toBeFocused();
  await expect(it.getByRole('button', { name: 'Send it back' })).toBeDisabled(); // whoever repairs it has to know what is wrong
  await page.keyboard.type('At 390 wide the button is under the clock.');
  await page.mouse.click(5, 5); // a tap beside it does not throw away what is written
  await it.getByRole('button', { name: 'Send it back' }).click();
  await expect(it.getByRole('status').filter({ hasText: 'Ticket 7 is in work again. ann has what you wrote.' })).toBeVisible();
  expect(api.moved).toEqual([{ repo: REPO, number: 7, to: 'work', said: 'At 390 wide the button is under the clock.' }]);
  await page.keyboard.press('Escape');
  await expect(column(page, 'work').locator('[data-ticket="7"]')).toBeVisible();

  await card(page, 6).click();
  it = sheet(page, 'A mail when the bread is ready');
  await expect(it).toContainText('eyes is asked to look whether it works');
  await it.getByRole('button', { name: 'It works', exact: true }).click();
  await expect(it.getByRole('status').filter({ hasText: 'Ticket 6 is proven, by your word.' })).toBeVisible();
  expect(api.moved[1]).toEqual({ repo: REPO, number: 6, to: 'proven', said: '' });
  await expect(it.getByRole('button', { name: 'It works', exact: true })).toHaveCount(0);

  // What is refused is said there, and what was written stays.
  await it.getByRole('button', { name: 'It does not work' }).click();
  await it.getByLabel('What did you see?').fill('No mail came.');
  api.boardError = 'GitHub does not answer now.';
  await it.getByRole('button', { name: 'Send it back' }).click();
  await expect(it.getByRole('alert')).toContainText('GitHub does not answer now.');
  await expect(it.getByLabel('What did you see?')).toHaveValue('No mail came.');
});

test('a ticket that is proven does not say that nobody has begun it', async ({ page }) => {
  bakery();
  await open(page, { where: '?project=bakery#/ticket/3' });
  api.sheets[3] = { hands: [] };
  await page.reload();
  await expect(sheet(page)).toContainText('Agenity knows of no agent that worked at it.');
  await expect(sheet(page)).not.toContainText('Nobody has begun');
});

test('what a person has seen is "you" only where there is one', async ({ page }) => {
  bakery();
  api.sheets[3] = { proofs: [{ id: 'own:3:a', at: at(28, 9), by: { person: true }, passed: true, how: 'person', words: 'I stood at the door.' }], way: [{ step: 'proven', at: at(28, 9), by: { person: true }, how: 'person' }], hands: [{ person: true, built: true, since: at(28, 8), until: at(28, 9) }] };
  await open(page, { where: '?project=bakery#/ticket/3' });
  const it = sheet(page, 'The door says when it is open');
  await expect(it).toContainText('by you');
  await expect(it).not.toContainText('one of you');
  api.sheets[3].several = true; // the log says only that it was a person
  await page.reload();
  await expect(it).toContainText('by one of you');
  await expect(it).not.toContainText('by you');
  await expect(it.getByRole('listitem').filter({ hasText: 'begun Mon 28 Dec' })).toContainText('one of you');

  // So it is with the size that a person has given.
  api.sheets[11] = { several: true, yours: true };
  await page.goto(`${api.url}/app/?project=bakery#/ticket/11`);
  await page.reload();
  await expect(sheet(page).getByTestId('poker')).toContainText('by the word of one of you');
  await expect(sheet(page).getByTestId('poker')).toContainText('One of you has said it');
});

test('a ticket has an address: it opens there, and the way back leads to where one was', async ({ page }) => {
  bakery();
  await open(page, { where: '?project=bakery#/ticket/2' });
  await expect(sheet(page, 'The page of the bakery')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(sheet(page)).toHaveCount(0);
  await expect(page).not.toHaveURL(/ticket/);

  await place(page, 'Board').click();
  await card(page, 11).click();
  await expect(page).toHaveURL(/\/app\/\?project=bakery#\/ticket\/11$/);
  await expect(sheet(page, 'Pay with a card')).toBeVisible();
  await page.goBack();
  await expect(sheet(page)).toHaveCount(0);
  await expect(page.getByTestId('backlog')).toBeVisible();
  await page.goForward();
  await expect(sheet(page, 'Pay with a card')).toBeVisible();
  await page.reload();
  await expect(sheet(page, 'Pay with a card')).toBeVisible();

  // One that is not there says so, and nothing else.
  await page.goto(`${api.url}/app/?project=bakery#/ticket/99`);
  await expect(sheet(page).getByRole('alert')).toContainText('There is no issue #99.');
  await expect(sheet(page).getByRole('button', { name: 'Move it' })).toHaveCount(0);
});

test('an agent without a project has a board and sheets too, those of its own repository', async ({ page }) => {
  bakery();
  api.sessions = [agent('ada', { repo_url: 'https://github.com/example/other' }), agent('solo', { repo_url: REPO, github_url: REPO })];
  await open(page);
  await expect(board(page)).toBeVisible();
  await card(page, 11).click();
  await expect(sheet(page, 'Pay with a card')).toBeVisible();
  await expect.poll(() => api.asked.some((a) => /\/api\/v1\/teams\/default\/tickets\/11\?agent=(ada|solo)$/.test(a))).toBe(true);
});

test('it says what is missing: no tickets, no server, no answer, and a slow one', async ({ page }) => {
  bakery();
  const board = (page: Page) => page.getByTestId('board-page');
  const all = api.board.cards;
  api.board.cards = [];
  await open(page);
  await expect(board(page).getByRole('heading', { name: 'No tickets yet' })).toBeVisible();
  await expect(board(page).getByRole('navigation').getByRole('link'), 'the others would all say the same').toHaveText(['Backlog0', 'Pipeline']);
  await expect(column(page, 'ready')).toHaveCount(0);

  api.board = { server: 'GitHub', cards: [all[1]], error: 'It says 502.', as_of: at(29, 13) }; // one ticket, and it is from before
  api.courseNews();
  await expect(card(page, 11)).toBeVisible();
  await expect(board(page).getByRole('status')).toContainText('GitHub does not answer now. The tickets are as they were on Tue 29 Dec, 13:00. It says 502.');
  api.board.error = 'GitHub does not answer. Try again in a few minutes.';
  api.courseNews();
  await expect(board(page).getByRole('status'), 'it is said once').toHaveText('GitHub does not answer. Try again in a few minutes. The tickets are as they were on Tue 29 Dec, 13:00.');
  await expect(column(page, 'work')).toContainText('Empty');

  // Without an answer the board of before stays, and says from when it is.
  await page.route('**/api/v1/kanban?*', (route) => route.abort());
  api.courseNews();
  await expect(board(page).getByRole('status')).toContainText('Agenity does not answer now. This is the board from Tue 29 Dec, 14:30');
  await expect(card(page, 11)).toBeVisible();

  // Before the first answer there is no board, and never an empty one.
  let go = () => {};
  await page.unroute('**/api/v1/kanban?*');
  await page.route('**/api/v1/kanban?*', async (route) => { await new Promise<void>((r) => { go = r; }); await route.continue(); });
  await page.reload();
  await expect(board(page).getByRole('status').filter({ hasText: 'the board' })).toBeAttached();
  await expect(board(page)).not.toContainText('No tickets yet');
  await expect(column(page, 'ready')).toHaveCount(0);
  go();
  await expect(card(page, 11)).toBeVisible();

  await page.unroute('**/api/v1/kanban?*');
  await page.route('**/api/v1/kanban?*', (route) => route.abort());
  await page.reload();
  await expect(board(page).getByRole('alert')).toContainText('The board could not be shown');
  await page.unroute('**/api/v1/kanban?*');
  await board(page).getByRole('button', { name: 'Try again' }).click();
  await expect(card(page, 11)).toBeVisible();
});

test('news that comes while the board is on its way is not lost', async ({ page }) => {
  bakery();
  await open(page);
  await expect(card(page, 12)).toBeVisible();
  let gone = false, go = () => {}, comes = () => {};
  const held = new Promise<void>((r) => (go = () => { gone = true; r(); })), first = new Promise<void>((r) => (comes = r));
  await page.route('**/api/v1/kanban?*', async (route) => {
    if (gone) return route.continue();
    const old = await route.fetch(); // as it was before the news
    comes();
    await held;
    await route.fulfill({ response: old });
  });
  api.courseNews();
  await first;
  api.board = { ...api.board, cards: api.board.cards.filter((c: any) => c.number !== 12) };
  api.courseNews();
  await page.waitForTimeout(50);
  go();
  await expect(card(page, 12)).toHaveCount(0);
  await expect(card(page, 11)).toBeVisible();
});

test('the sheet stands at once with what the board knows, and says what its server does not', async ({ page }) => {
  bakery();
  let go = () => {};
  await page.route('**/tickets/7', async (route) => { await new Promise<void>((r) => { go = r; }); await route.continue(); });
  await open(page);
  await card(page, 7).click();
  await expect(sheet(page, 'Order bread and choose a time')).toBeVisible();
  await expect(sheet(page).getByRole('button', { name: 'It works' })).toHaveCount(0); // nobody says so before they have read it
  Object.assign(api.sheets[7], { error: 'GitHub does not answer now.', text: '', talk: [], pulls: [], no_pulls: 'GitHub does not answer now.' });
  await expect.poll(() => { go(); return sheet(page).getByText('Its text and what was said about it are missing').count(); }).toBe(1);
  await expect(sheet(page)).toContainText('Its changes are missing: GitHub does not answer now.');
  await expect(sheet(page)).not.toContainText('It has no text.');
  await expect(sheet(page)).toContainText('GPT 5.5, 930 thousand tokens'); // the log knows it
});

const LONG = 'The very long wish of a guest who wrote down everything that came to their mind while they waited for the bread, with Donaudampfschifffahrtsgesellschaftskapitänsmützenabzeichenverordnung in it';
for (const [width, height] of [[390, 844], [720, 1000], [1360, 860]]) {
  for (const theme of ['light', 'dark']) {
    test(`it fits and can be read, ${width} wide, ${theme}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height });
      bakery();
      api.board.cards.push(ticket(13, LONG, 'ready', { points: 1 }));
      await open(page, { theme });
      const shoot = async (name: string, root: string) => {
        await page.mouse.move(width - 1, 1); // what is under it has another colour, and changes to it
        await page.waitForTimeout(250);
        expect(await paleTexts(page, root), name).toEqual([]);
        expect(await page.evaluate(() => document.documentElement.scrollWidth), name).toBeLessThanOrEqual(width);
        await page.screenshot({ path: info.outputPath(`${name}-${width}-${theme}.png`) });
      };
      const small = (root: string) => page.evaluate((r) => [...document.querySelectorAll(`${r} :is(a, button, summary)`)].filter((e) => { const b = e.getBoundingClientRect(); return b.width > 2 && b.height < 43.5 && !e.closest('.words'); }).map((e) => `${e.tagName} ${e.textContent!.trim().slice(0, 30)}`), root);
      await expect(card(page, 7)).toBeVisible();
      await shoot('board', '[data-testid=board]');
      expect(await small('[data-testid=board]')).toEqual([]);
      if (width === 390) {
        await card(page, 7).scrollIntoViewIfNeeded();
        await page.waitForTimeout(300);
        await shoot('board-proof', '[data-testid=board]');
      }
      await page.evaluate(() => { document.documentElement.dir = 'rtl'; });
      await shoot('board-rtl', '[data-testid=board]');
      await page.evaluate(() => { document.documentElement.dir = ''; });
      await card(page, 7).click();
      await expect(sheet(page).getByTestId('ticket-ask')).toBeVisible();
      await page.waitForTimeout(350);
      await shoot('ticket', 'dialog');
      expect(await small('dialog')).toEqual([]);
      const poker = page.getByTestId('poker'), inside = sheet(page).locator('.sheet > .in');
      await inside.evaluate((all) => { all.scrollTop += all.querySelector('[data-testid=poker]')!.getBoundingClientRect().top - all.getBoundingClientRect().top; });
      await shoot('ticket-poker', 'dialog');
      await inside.evaluate((all) => { const b = [...all.querySelectorAll('[data-testid=poker] button')].at(-1)!; all.scrollTop += b.getBoundingClientRect().bottom - all.getBoundingClientRect().bottom; }); // the button is the last thing in sight
      await poker.getByRole('button', { name: 'Say it yourself' }).click();
      await expect(poker.getByRole('button', { name: '1 point', exact: true })).toBeFocused();
      expect(await sheet(page).locator('.sheet').evaluate((s) => s.scrollTop), 'only what is inside of the sheet moves').toBe(0);
      await expect(poker.getByRole('button', { name: '8 points' })).toBeInViewport({ ratio: 1 });
      await shoot('ticket-poker-yours', 'dialog');
      expect(await small('dialog')).toEqual([]);
      await page.getByTestId('poker').getByRole('button', { name: 'Cancel' }).click();
      await sheet(page).locator('.sheet > .in').evaluate((e) => { e.scrollTop = e.scrollHeight; });
      await shoot('ticket-below', 'dialog');
      await sheet(page).getByRole('button', { name: 'It does not work' }).click();
      await shoot('ticket-not', 'dialog');
      await page.goto(`${api.url}/app/?project=bakery#/ticket/2`);
      await expect(sheet(page).getByRole('img')).toBeVisible();
      await page.waitForTimeout(350);
      await shoot('ticket-proven', 'dialog');
      await page.goto(`${api.url}/app/?project=bakery#/ticket/13`);
      await expect(sheet(page)).toContainText('Donau');
      await page.waitForTimeout(350);
      await shoot('ticket-long', 'dialog');
    });
  }
}

// What waits for the person, and what is proven, is never out of sight.
test('all five columns stand side by side from a tablet on', async ({ page }) => {
  bakery();
  for (const width of [720, 960, 1100, 1240, 1280, 1360, 1600]) {
    await page.setViewportSize({ width, height: 860 });
    await open(page);
    await expect(column(page, 'proven').getByTestId('ticket-card').first()).toBeVisible();
    const cut = await page.getByTestId('board').evaluate((all) => {
      const room = all.getBoundingClientRect();
      const out = [...all.querySelectorAll('[data-column]')].filter((c) => { const b = c.getBoundingClientRect(); return b.left < room.left || b.right > room.right + 0.5; }).map((c) => (c as HTMLElement).dataset.column);
      const words = [...all.querySelectorAll('[data-column] .head h3, .card, .card .line')].filter((e) => e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent);
      return [...out, ...words];
    });
    expect(cut, `${width} wide`).toEqual([]);
  }
});

test('a phone opens the board where something waits for the person, and stays where they go', async ({ page }) => {
  bakery();
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page);
  await expect(card(page, 7)).toBeInViewport({ ratio: 1 });
  await board(page).locator('.board').evaluate((b) => { b.scrollLeft = 0; });
  await expect(card(page, 12)).toBeInViewport({ ratio: 1 });
  Object.assign(api.board.cards.find((c: any) => c.number === 8), { column: 'built', asked: 'person' }); // one more, while they read
  api.courseNews();
  await expect(column(page, 'built').locator('[data-ticket="8"]')).toBeAttached();
  await expect(card(page, 12)).toBeInViewport({ ratio: 1 });

  for (const c of api.board.cards) if (c.asked === 'person') delete c.asked; // nothing waits
  await open(page);
  await expect(card(page, 12)).toBeInViewport({ ratio: 1 });
});

test('of 500 tickets a phone lays out those that one sees, and one that somebody is led to does not wait for its turn', async ({ page }) => {
  bakery();
  api.board.cards = Array.from({ length: 500 }, (_, i) => ticket(i + 1, `Piece ${i + 1} of what the bakery wants to have`, ['wishes', 'ready', 'work', 'built', 'proven'][i % 5], { points: 3 }));
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page, { where: '#/library' });
  await expect(place(page, 'Board')).toBeVisible();
  const { stood, there } = await page.evaluate(async () => {
    const cards = () => document.querySelectorAll('[data-testid=ticket-card]').length;
    location.hash = '#/board/sprint';
    while (!cards()) await new Promise((r) => requestAnimationFrame(() => setTimeout(r)));
    const stood = cards(), there = !!document.querySelector('[data-ticket="254"]');
    window.dispatchEvent(new CustomEvent('chepherd-ticket-focus', { detail: { num: 254 } }));
    return { stood, there };
  });
  expect(there, 'the ticket is far down in a column that one does not see').toBe(false);
  expect(stood).toBeLessThan(40);
  await expect(card(page, 254)).toBeInViewport({ ratio: 1 });
  await expect(page.getByTestId('ticket-card')).toHaveCount(500); // and all of them come
  await expect(card(page, 254)).toBeInViewport({ ratio: 1 });
});

test('500 tickets: how fast they stand, and how many pictures while a card is dragged', async ({ browser }, info) => {
  test.setTimeout(180_000);
  bakery();
  api.board.cards = Array.from({ length: 500 }, (_, i) => ticket(i + 1, `Piece ${i + 1} of what the bakery wants to have`, ['wishes', 'ready', 'ready', 'work', 'built', 'proven', 'proven', 'proven', 'proven', 'proven'][i % 10], { points: [1, 2, 3, 5, 8][i % 5] }));
  const stands: number[] = [], again: number[] = [], clocks: number[] = [], drags: number[] = [], longer: number[] = [];
  let page!: Page;
  // Three times, and up to six where the machine has others to do: what is slow by itself is slow each time.
  const calm = () => Math.min(...stands) < 1.35 && Math.min(...again) < 1.06;
  for (let n = 0; n < 3 || (n < 6 && !calm()); n++) {
    await page?.close();
    page = await browser.newPage({ viewport: { width: 1360, height: 860 }, timezoneId: 'Asia/Muscat', locale: 'en-GB' });
    const speed = await speedOf(page);
    await open(page, { where: '#/board/backlog' });
    await expect(page.getByTestId('ticket-row').first()).toBeVisible();
    const stood = await speed.weighs(() => speed.tap('Sprint', '[data-testid=ticket-card]', 350), LARGE);
    expect(stood.is.stands).toBe(true);
    stands.push(stood.pieces);
    clocks.push(+(stood.is.clock / stood.one).toFixed(1));
    for (let more = 0; more < 2; more++) {
      expect((await speed.tap('Backlog', '[data-testid=ticket-row]')).stands).toBe(true);
      await page.evaluate(() => (window as any).goesOn());
      const { is, pieces } = await speed.weighs(() => speed.tap('Sprint', '[data-testid=ticket-card]', 350), LARGE);
      expect(is.stands).toBe(true);
      again.push(pieces);
    }
    await expect(column(page, 'proven')).toContainText('150 older ones are not shown.');
    await expect(head(page, 'proven')).toHaveText('950 points');

    // A card in the hand, over one column after the other.
    const from = (await card(page, 4).boundingBox())!;
    await page.mouse.move(from.x + 20, from.y + 20);
    await page.mouse.down();
    await page.mouse.move(from.x + 40, from.y + 30, { steps: 4 });
    const drag = await speed.weighs(async () => {
      const gaps = page.evaluate(() => new Promise<number[]>((done) => {
        const all: number[] = []; let last = performance.now(); const end = last + 1500;
        const next = (t: number) => { all.push(t - last); last = t; if (t < end) requestAnimationFrame(next); else done(all.slice(1)); };
        requestAnimationFrame(next);
      }));
      for (let i = 0; i < 60; i++) await page.mouse.move(300 + ((i * 37) % 1000), 300 + ((i * 13) % 300));
      return paceOf(await gaps);
    }, 40);
    await page.mouse.up();
    drags.push(drag.pieces);
    longer.push(+(drag.is.a_picture / drag.one).toFixed(2));
  }
  const measured = { stands, again, clocks, drags, longer };
  console.log(`MEASURED ${JSON.stringify({ board: measured })}`);
  await info.attach('measured', { body: JSON.stringify(measured) });
  expect(Math.min(...stands), 'the work until 500 tickets stand').toBeLessThan(1.35); // 0.7 to 1.24
  expect(Math.min(...again), 'the work until they stand again').toBeLessThan(1.06); // 0.55 to 0.96, and 1.17 to 1.68 when the board is there twice: no more room at GitHub, as that would hide it there
  expect(middle(drags), 'the work while a card goes over the columns').toBeLessThan(1 * WORK); // 0.6; 1.5 when each step lays out the board
  // By the clock, the best of three. Of the large piece they take 0.5 to 1.8.
  expect(Math.min(...clocks), 'the time until they stand').toBeLessThan(2.5 * WORK);
  expect(Math.min(...longer), 'the time for a picture while a card is dragged').toBeLessThan(1.25 * WORK);

  await column(page, 'proven').getByRole('button', { name: 'Show all' }).click();
  await expect(column(page, 'proven').getByTestId('ticket-card')).toHaveCount(250);
  await expect(column(page, 'proven').getByRole('button', { name: 'Show all' })).toHaveCount(0);
  await page.close();
});

test('before somebody says that it works they read that the main branch does not have it', async ({ page }) => {
  bakery();
  const counts = 'Its change is not in the main branch yet: it lies on “feat/bread”. If you say that it works, the ticket counts as proven, and the lead is told to take the change in.';
  api.sheets[7] = { ...api.sheets[7], counts };
  await open(page);
  await card(page, 7).click();
  const said = sheet(page).getByTestId('ticket-counts'), works = sheet(page).getByRole('button', { name: 'It works', exact: true });
  await expect(said).toHaveText(counts);
  await expect(works).toBeVisible();
  for (const width of [390, 720, 1360]) {
    await page.setViewportSize({ width, height: 900 });
    expect(await said.evaluate((p) => p.scrollWidth <= p.clientWidth), `${width} wide`).toBe(true);
  }
});

test('no more moves than the device wants', async ({ page }) => {
  bakery();
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await open(page);
  await card(page, 7).click();
  expect(await sheet(page).evaluate((d) => parseFloat(getComputedStyle(d).animationDuration))).toBeLessThan(0.02);
});
