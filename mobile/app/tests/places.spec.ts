// The five places: Home, State, Talk, Board, Library. Every number on them is one that the daemon has counted.
import type { Page } from '@playwright/test';
import words from '../../../web/src/words/state.js';
import { expect, test } from './agenity';
import { countedAt, courseOf, homes, long, memoryOf, sheetOf } from './projects';

const place = (page: Page, name: string) => page.getByRole('tab', { name });
const far = (l: Record<string, number>) => (l.left ? `${l.proven} of ${l.scope} points proven` : `All ${l.scope} points proven`);

test('Home of all projects: how they stand, and only what waits for the person has a number', async ({ app, agenity }) => {
  const page = await app('/');
  await expect(page.getByTestId('home-says')).toHaveText('2 agents are at work in your 2 projects, and 2 questions wait for you.');
  await expect(page.getByTestId('question')).toHaveCount(2);
  await expect(page.getByTestId('project-row')).toHaveCount(2);
  // One message is unread, two questions wait: the number is that of the questions, and no other place has one.
  await expect(place(page, 'Home')).toHaveAccessibleName(/2 things? wait/);
  agenity.answers('kim', 'I have begun with the search.');
  agenity.answers('kim', 'It goes on.');
  await page.waitForTimeout(700);
  await expect(place(page, 'Home')).toHaveAccessibleName(/2 things? wait/);
  for (const name of ['State', 'Talk', 'Board', 'Library']) await expect(place(page, name)).toHaveText(name);
});

test('a question is answered with one tap, and the number falls', async ({ app, agenity }) => {
  const page = await app('/'), first = page.getByTestId('question').first();
  await expect(first).toContainText('You know what your customers complain about.');
  await expect(first).toContainText('Until then: It is shown in the basket.');
  agenity.state.refuses = 'The agent that wrote this is gone.';
  await first.getByRole('button', { name: 'Before' }).click();
  await expect(first.getByRole('alert')).toHaveText('The agent that wrote this is gone.');
  await expect(first.getByRole('button', { name: 'Before' }), 'it can be tried again').toBeVisible();
  agenity.state.refuses = '';
  await first.getByRole('button', { name: 'Before' }).click();
  await expect(page.getByTestId('question')).toHaveCount(1);
  await expect(place(page, 'Home')).toHaveAccessibleName(/1 thing waits/);
  expect(agenity.state.answered).toEqual([{ id: 'q1', what: 'answer', text: 'Before', zone: 240 }]);

  const other = page.getByTestId('question');
  await other.getByRole('button', { name: 'Answer …' }).click();
  await other.getByRole('textbox', { name: 'Your answer' }).fill('Each ten minutes');
  await other.getByRole('button', { name: 'Send' }).click();
  await expect(page.getByText('Nothing waits for you. The team goes on.')).toBeVisible();
  expect(agenity.state.answered.at(-1)).toMatchObject({ id: 'q2', text: 'Each ten minutes' });
  await expect(place(page, 'Home')).toHaveText('Home');
});

test('a decision is taken back, and something to look at is kept', async ({ app, agenity }) => {
  const page = await app('/');
  await page.getByRole('button', { name: 'Take back' }).click();
  await expect(page.getByText('Taken back. The agent undoes it where that is possible.')).toBeVisible();
  await expect(page.getByTestId('look')).toContainText('order.html. One file belongs to it. Open Agenity on your computer to look at it.');
  await page.getByRole('button', { name: 'Keep for me' }).click();
  await expect.poll(() => agenity.state.answered.map((a) => [a.id, a.what])).toEqual([['d1', 'take-back'], ['l1', 'keep']]);
});

test('the point of the burn-down takes the numbers, the board and Home back, as the daemon has counted them', async ({ app, agenity }) => {
  const page = await app('/'), shop = courseOf('shop'), now = shop.moments.at(-1)!, stands = () => page.evaluate(() => (globalThis as any).momentTest as number);
  await page.getByTestId('project-row').filter({ hasText: 'bookshop' }).click();
  await expect(page.getByTestId('hero').getByRole('heading')).toHaveText(far(now.lines));
  const picture = (await page.getByTestId('burn').boundingBox())!;
  await page.mouse.move(picture.x + 200, picture.y + 90);
  await page.mouse.down();
  const seen = new Set<string>();
  for (let x = 190; x >= 90; x -= 10) { await page.mouse.move(picture.x + x, picture.y + 90); seen.add(await page.getByTestId('hero').getByRole('heading').innerText()); }
  // On to a point for which the daemon has counted: that is what every place has to show.
  for (let x = 89; x > 40 && !countedAt(shop, await stands()); x--) await page.mouse.move(picture.x + x, picture.y + 90);
  const asks = () => agenity.state.asked.filter((a) => a.startsWith('GET /api/v1/home?') && a.includes('at=')).length;
  expect(seen.size, 'the numbers go with the finger').toBeGreaterThan(3);
  await expect(page.getByTestId('past-bar'), 'nothing comes above the finger').toHaveCount(0);
  expect(await page.getByTestId('burn').boundingBox(), 'and nothing jumps').toEqual(picture);
  expect(asks()).toBe(0);
  await page.mouse.up();
  await expect(page.getByTestId('past-bar')).toContainText('Nothing changes in it.');
  await expect.poll(asks, 'Home asks how it was then').toBe(1);
  await expect(page.getByRole('heading', { name: 'Waited for you then' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Before' }), 'nothing can be answered in the past').toHaveCount(0);

  const at = await stands(), then = countedAt(shop, at)!;
  expect(at).toBeLessThan(now.at);
  await place(page, 'State').click();
  await expect(page.getByTestId('hero').last().getByRole('heading')).toHaveText(far(then.lines));
  await place(page, 'Board').click();
  const open = (name: string) => page.getByRole('region', { name });
  const places = Object.fromEntries(words.columns as [string, string[]][]); // each column of the page, by its name
  for (const [name, all] of Object.entries(places)) await expect(open(name).getByRole('heading', { name }).locator('xpath=following-sibling::*'), name).toHaveText(String(all.reduce((n, p) => n + (then.where[p]?.[0] ?? 0), 0)));
  await page.getByRole('button', { name: 'Back to now' }).last().click();
  await expect(page.getByTestId('past-bar')).toHaveCount(0);
  await expect(open('Proven').getByRole('heading', { name: 'Proven' }).locator('xpath=following-sibling::*')).toHaveText(String(now.where.proven[0]));
});

test('the slider goes from one moment to the next for whoever cannot drag, and the film can be stopped', async ({ app, page }) => {
  await app('/state');
  await expect(page.getByTestId('burn-slider')).toHaveAttribute('aria-valuetext', /^Now: \d+ of \d+ points proven/);
  await page.getByRole('button', { name: 'Replay' }).click();
  await expect(page.getByTestId('burn-slider')).toHaveAttribute('aria-valuetext', /^(?!Now)/);
  await expect(page.getByTestId('past-bar'), 'nothing jumps while it runs').toHaveCount(0);
  await page.getByRole('button', { name: 'Stop' }).click();
  await expect(page.getByTestId('past-bar')).toBeVisible();
  const stands = await page.getByTestId('burn-slider').getAttribute('aria-valuetext');
  await page.waitForTimeout(400);
  expect(await page.getByTestId('burn-slider').getAttribute('aria-valuetext')).toBe(stands);
});

test('the board: what waits for the person is red, and a ticket tells its way', async ({ app, page }) => {
  await app('/board');
  const waits = page.getByTestId('ticket').filter({ hasText: 'Waits for you' });
  await expect(waits).toHaveCount(1);
  await expect(waits).toContainText('Piece 2');
  await expect(waits, 'nothing is in work, so it opens where the tickets are').toBeInViewport();
  await waits.click();
  const sheet = page.getByRole('dialog', { name: 'Piece 2' });
  await expect(sheet).toContainText('“Piece 2” came on the board');
  await expect(sheet.getByRole('button', { name: 'Open it at the Git server' })).toBeVisible();
  await sheet.getByRole('button', { name: 'Close' }).click();
  await expect(sheet).toHaveCount(0);
});

test('the board opens at what is in work, and has the columns and the words of the page', async ({ app, agenity, page }) => {
  const column = page.getByRole('region', { name: 'In work' });
  agenity.state.courses.bookshop = long(9, 5); // one is ready, four are in work
  await app('/board');
  await expect(page.getByRole('region', { name: 'Ready' }).getByTestId('ticket')).toHaveCount(1);
  await expect(column.getByTestId('ticket')).toHaveCount(4);
  await expect(column, 'the whole of it is in sight').toBeInViewport({ ratio: 0.99 });
  agenity.state.courses.bookshop = long(10, 4); // two are in work, and two are handed in
  await app('/board');
  await expect(column.getByTestId('ticket').filter({ hasText: words.handedIn })).toHaveCount(2);
  expect(await page.getByRole('region').evaluateAll((all) => all.map((e) => e.getAttribute('aria-label')))).toEqual(words.columns.map(([name]) => name));
  await column.getByTestId('ticket').filter({ hasText: words.handedIn }).first().click();
  await expect(page.getByRole('dialog')).toContainText(`In work, ${words.handedIn}`);
});

test('a ticket has its words, who has looked and what was said, as they were at the moment that is shown', async ({ app, agenity, page }) => {
  agenity.state.sheets = { 2: sheetOf() };
  await app('/state');
  await expect(page.getByTestId('burn')).toBeVisible();
  const opens = async () => {
    await page.getByRole('tab', { name: 'Board' }).click();
    await page.getByTestId('ticket').filter({ hasText: 'Piece 2' }).click();
    return page.getByRole('dialog', { name: 'Piece 2' });
  };
  const sheet = await opens();
  await expect(sheet).toContainText('Proven when: somebody sees the cost before they sign in');
  await expect(sheet.getByRole('listitem').filter({ hasText: 'It works' })).toContainText('You · ');
  await expect(sheet).toContainText('The cost is missing.');
  await expect(sheet).toContainText('It counts for all countries.');
  await sheet.getByRole('button', { name: 'Close' }).click();
  await page.getByRole('tab', { name: 'State' }).click();
  const slider = (await page.getByTestId('burn').boundingBox())!;
  await page.mouse.click(slider.x + 130, slider.y + 90);
  await expect(page.getByTestId('past-bar').first()).toBeVisible();
  const then = await opens();
  await expect(then).toContainText('The cost is missing.');
  await expect(then).not.toContainText('I saw it in the basket.');
  await expect(then).not.toContainText('It counts for all countries.');
});

test('where several people use one Agenity, nobody reads that they have seen what one of them has', async ({ app, agenity, page }) => {
  agenity.state.sheets = { 2: { ...sheetOf(), several: true } };
  await app('/state');
  await page.getByRole('tab', { name: 'Board' }).click();
  await page.getByTestId('ticket').filter({ hasText: 'Piece 2' }).click();
  await expect(page.getByRole('dialog', { name: 'Piece 2' }).getByRole('listitem').filter({ hasText: 'It works' })).toContainText('One of you · ');
});

test('the library answers with the words of the project and their source, and says when nothing speaks of it', async ({ app, agenity, page }) => {
  agenity.state.memory = memoryOf();
  await app('/library');
  await expect(page.getByText('3 decisions, 41 commits')).toBeVisible();
  const ask = page.getByRole('textbox', { name: 'Ask what the project knows' });
  await ask.fill('tax');
  await page.getByRole('button', { name: 'Send' }).click();
  await expect(page.getByTestId('hit')).toHaveCount(1);
  await expect(page.getByText('Every price stands there with its tax.')).toBeVisible();
  await ask.fill('refund');
  await page.getByRole('button', { name: 'Send' }).click();
  await expect(page.getByRole('heading', { name: 'Nothing speaks of this' })).toBeVisible();
  await expect(page.getByText('No text of this project has “refund”.')).toBeVisible();
  await expect(page.getByTestId('hit')).toHaveCount(0);
  await page.getByRole('tab', { name: 'State' }).click();
  const burn = (await page.getByTestId('burn').boundingBox())!;
  await page.mouse.click(burn.x + 130, burn.y + 90);
  await page.getByRole('tab', { name: 'Library' }).click();
  await expect(page.getByText('The library shows what is known now.'), 'it does not go back in time, and says so').toBeVisible();
});

test('the team of a project has no number that the app has counted', async ({ app, page }) => {
  await app('/project/bookshop');
  await expect(page.getByText('A small shop for used books')).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Team' })).toBeVisible();
  await page.waitForTimeout(500);
  await expect(page.getByText(/points done/)).toHaveCount(0);
  await expect(page.getByTestId('ticket')).toHaveCount(0);
});

test('Talk is Agenity itself, with the way to the chats of the agents', async ({ app, agenity, page }) => {
  await app('/');
  await place(page, 'Talk').click();
  await expect(page.getByTestId('message').filter({ hasText: 'How far is the bookshop?' })).toBeVisible();
  await page.getByRole('button', { name: '1 new' }).click();
  await expect(page.getByTestId('chat-row')).toHaveCount(4);
  agenity.state.chats = agenity.state.chats.filter((c) => !c.itself); // it has no model yet
  await app('/talk');
  await expect(page.getByTestId('chat-row')).toHaveCount(3);
});

test('an Agenity of 0.35.2 shows what it has, and the app asks it for nothing over and over', async ({ app, agenity, page }) => {
  agenity.state.old = true;
  await app('/');
  await expect(page.getByText('Your Agenity is older than this app.')).toBeVisible();
  await expect(page.getByTestId('project-card')).toHaveCount(2);
  await expect(place(page, 'Home'), 'it does not say what waits, so there is no number').toHaveText('Home');
  await page.getByTestId('project-card').filter({ hasText: 'bookshop' }).click();
  await expect(page.getByText('A small shop for used books')).toBeVisible();
  await app('/state');
  await expect(page.getByText(/^23 of 40 points done$/).last()).toBeVisible();
  await app('/board');
  await expect(page.getByRole('region', { name: 'Done' }).getByRole('heading', { name: 'Done' }).locator('xpath=following-sibling::*')).toHaveText('8');
  await page.getByTestId('ticket').first().click();
  await expect(page.getByRole('dialog')).toContainText('In progress');
  await app('/library');
  await expect(page.getByRole('heading', { name: 'Not here yet' })).toBeVisible();
  agenity.state.asked.length = 0;
  await app('/');
  await expect(page.getByTestId('project-card')).toHaveCount(2);
  const asked = () => agenity.state.asked.filter((a) => a.startsWith('GET /api/v1/home')).length, before = asked();
  for (let n = 0; n < 4; n++) { agenity.answers('kim', `Step ${n}`); await page.waitForTimeout(1000); }
  expect(asked(), 'it has said that it has no Home').toBe(before);
});

test('without a network each place says so, and stands again when it is back', async ({ app, agenity, page }) => {
  await app('/');
  await expect(page.getByTestId('question')).toHaveCount(2);
  await page.evaluate(() => localStorage.removeItem('last'));
  agenity.away(true);
  await page.reload();
  await expect(page.getByRole('alert')).toContainText('Your project cannot be shown now');
  agenity.away(false);
  await page.getByRole('alert').getByRole('button', { name: 'Try again' }).click();
  await expect(page.getByTestId('question')).toHaveCount(2);
});

test('nothing yet: each place says what comes there', async ({ app, agenity, page }) => {
  agenity.state.chats = agenity.state.chats.filter((c) => c.itself);
  agenity.state.homes = { all: { ...homes().all, names: [], projects: [], questions: [], look: [], work: [], news: [] } };
  await app('/');
  await expect(page.getByRole('heading', { name: 'There is no project yet' })).toBeVisible();
  for (const path of ['/state', '/board', '/library']) { await app(path); await expect(page.getByRole('heading', { name: 'No project yet' }), path).toBeVisible(); }
  await page.getByRole('button', { name: 'Talk to Agenity' }).click();
  await expect(page.getByTestId('chat-box')).toBeVisible();
});

test('with 500 tickets and 50,000 events a place stands within 300 ms, and the point follows the finger', async ({ app, agenity, page }) => {
  agenity.state.courses.bookshop = long(50_000, 500);
  await app('/');
  await expect(page.getByTestId('project-row')).toHaveCount(2);
  const opens = async (name: string, ready: string) => page.evaluate(async ([name, ready]) => {
    const tab = [...document.querySelectorAll<HTMLElement>('[role=tab]')].find((e) => e.textContent?.includes(name))!, from = performance.now();
    tab.click();
    while (![...document.querySelectorAll(`[data-testid=${ready}]`)].some((e) => e.getBoundingClientRect().width > 0 && e.getBoundingClientRect().left >= -400 && e.getBoundingClientRect().left < 800)) await new Promise((go) => requestAnimationFrame(go));
    return Math.round(performance.now() - from);
  }, [name, ready] as const);
  const state = await opens('State', 'burn'), board = await opens('Board', 'ticket'); // State with its data, which nobody has asked for before
  expect(await page.getByTestId('ticket').count(), 'only what one can see is drawn').toBeLessThan(80);
  await place(page, 'State').click();
  const box = (await page.getByTestId('burn').boundingBox())!;
  await page.getByTestId('burn').evaluate((e) => { (globalThis as any).drawn = 0; new MutationObserver((all) => { (globalThis as any).drawn += all.length; }).observe(e, { subtree: true, attributes: true, attributeFilter: ['d'] }); });
  await page.evaluate(() => { const all: number[] = ((globalThis as any).pictures = []); const next = (t: number) => { all.push(t); requestAnimationFrame(next); }; requestAnimationFrame(next); });
  await page.mouse.move(box.x + 250, box.y + 90);
  await page.mouse.down();
  for (let n = 0; n < 120; n++) await page.mouse.move(box.x + 250 - n * 1.5, box.y + 90);
  await page.mouse.up();
  const rate = await page.evaluate(() => { const all = (globalThis as any).pictures as number[]; return Math.round(((all.length - 1) * 1000) / (all.at(-1)! - all[0])); });
  console.log(`fast: board ${board} ms, state ${state} ms, ${rate} pictures a second`);
  expect(board).toBeLessThan(300);
  expect(state).toBeLessThan(300);
  expect(rate).toBeGreaterThan(50);
  expect(await page.evaluate(() => (globalThis as any).drawn), 'the lines are drawn once').toBe(0);
});
