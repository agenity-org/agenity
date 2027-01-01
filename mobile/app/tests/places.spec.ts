// The five places: Home, Board, Talk, Team, Library, and State below Home. Every number on them is one that the daemon has counted.
import type { Page } from '@playwright/test';
import { unpack } from '../../../web/src/lib/course.js';
import chatWords from '../../../web/src/words/chat.js';
import libraryWords from '../../../web/src/words/library.js';
import words from '../../../web/src/words/state.js';
import { speedOf, WORK } from '../../../web/tests/speed';
import { expect, test } from './agenity';
import { countedAt, courseOf, endOf, openOf, time, homes, long, memoryOf, sheetOf, THEN, toBar, toState } from './projects';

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
  await expect(page.getByRole('tab')).toHaveText([/Home$/, 'Board', 'Talk', 'Team', 'Library']);
});

test('State is the head of Home: a tap on its picture opens it, a finger that goes sideways goes back in time, and a link leads there', async ({ app, page }) => {
  await app('/');
  await page.getByTestId('project-row').filter({ hasText: 'bookshop' }).click();
  const burn = page.getByTestId('burn'), state = page.getByRole('heading', { name: 'State', exact: true });
  await burn.click({ position: { x: 130, y: 90 } });
  await expect(state).toBeVisible();
  await expect(page.getByTestId('questions'), 'with all that it answers').toBeVisible();
  await expect(page.getByTestId('past-bar'), 'the tap has opened it, and gone to no moment').toHaveCount(0);
  await toBar(page);
  const at = (await burn.boundingBox())!;
  await page.mouse.move(at.x + 200, at.y + 90);
  await page.mouse.down();
  for (let x = 190; x >= 90; x -= 10) await page.mouse.move(at.x + x, at.y + 90);
  await page.mouse.up();
  await expect(page.getByTestId('past-bar')).toBeVisible();
  await expect(state, 'who drags stays on Home').toHaveCount(0);
  await page.getByRole('button', { name: 'How far it is' }).click();
  await expect(state).toBeVisible();
  await expect(page.getByTestId('past-bar').last(), 'the moment goes along').toBeVisible();
  await page.getByTestId('burn').last().click({ position: { x: 60, y: 90 } });
  await expect(state, 'here a tap goes to that moment').toBeVisible();

  await app('/state'); // an address that somebody has kept
  await expect(page.getByTestId('questions')).toBeVisible();
  await toBar(page);
  await expect(page.getByRole('tab', { name: 'Home' })).toHaveAttribute('aria-selected', 'true');
});

test('Team shows who works on a project, and has a red dot only while an agent needs the person', async ({ app, agenity, page }) => {
  const chats = agenity.state.chats, agent = (name: string) => page.getByTestId('agent').filter({ hasText: name });
  agenity.state.raci.bookshop.who.find((x: { name: string }) => x.name === 'kim').program = 'codex';
  await app('/');
  await expect(place(page, 'Team')).toHaveText('Team');
  await expect(place(page, 'Team')).not.toHaveAccessibleName(/needs/);
  await place(page, 'Team').click();
  await expect(page.getByRole('heading', { name: 'Team', exact: true })).toBeVisible();
  await expect(agent('ada')).toContainText('Claude Opus 5.6');
  await expect(agent('kim')).toContainText('Kimi K2.5 · Works now');
  await expect(agent('Agenity')).toContainText('Above all your projects');
  await expect(page.getByTestId('needs')).toHaveCount(0);

  // The sign-in of kim ends. Agenity says it, and nothing else on the bar changes.
  Object.assign(chats.find((c) => c.name === 'kim'), { needs: 'sign_in', state: undefined });
  agenity.news();
  await expect(place(page, 'Team')).toHaveAccessibleName('Team, an agent needs you');
  await expect(place(page, 'Home')).toHaveAccessibleName(/2 things? wait/);
  await expect(page.getByTestId('needs')).toHaveText(/^Sign-in endedIts ChatGPT sign-in has ended\. The agent goes on after you sign in again\. You do that in Agenity on your computer\.$/);
  const tab = (name: string) => page.getByRole('tablist', { name: 'Project' }).getByRole('tab', { name });
  await expect(tab('bookshop')).toHaveAccessibleName('bookshop, an agent needs you');
  await expect(tab('garden-sensors')).toHaveAccessibleName('garden-sensors');

  // One in another project: the dot leads there.
  Object.assign(chats.find((c) => c.name === 'kim'), { needs: undefined });
  Object.assign(chats.find((c) => c.name === 'noor'), { needs: 'plan' });
  agenity.news();
  await expect(page.getByTestId('needs')).toHaveCount(0);
  await expect(tab('garden-sensors')).toHaveAccessibleName('garden-sensors, an agent needs you');
  await tab('garden-sensors').click();
  await expect(page.getByTestId('needs')).toContainText('Its subscription is refused');
  Object.assign(chats.find((c) => c.name === 'noor'), { needs: undefined });
  agenity.news();
  await expect(place(page, 'Team'), 'the dot goes by itself').toHaveAccessibleName('Team');

  // An agent without a project has its place there too, and Team does not go back in time.
  chats.push({ name: 'sol', team: '', unread: 0, needs: 'sign_in' });
  agenity.news();
  await expect(page.getByRole('heading', { name: 'Without a project' })).toBeVisible();
  await expect(page.getByTestId('needs')).toContainText('Sign-in ended');
  await agent('sol').click();
  await expect(page.getByTestId('chat-box')).toBeVisible();
});

test('Team shows who is there now, also while the app shows an earlier moment', async ({ app, page }) => {
  await app('/state');
  await page.getByTestId('burn').click({ position: { x: 130, y: 90 } });
  await toBar(page);
  await place(page, 'Team').click();
  await expect(page.getByText('Team shows who is there now.')).toBeVisible();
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
  const again = page.waitForResponse((r) => r.url().includes('/keep')).then(() => page.waitForResponse((r) => r.url().includes('/api/v1/home'))); // Home reads itself again
  await page.getByRole('button', { name: 'Keep for me' }).click();
  await expect.poll(() => agenity.state.answered.map((a) => [a.id, a.what])).toEqual([['d1', 'take-back'], ['l1', 'keep']]);
  await again;
  await expect(page.getByText('Kept for you. It stands in the library, with all that is yours.')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Keep for me' })).toHaveCount(0);
  await place(page, 'Board').click();
  await place(page, 'Home').click();
  await expect(page.getByTestId('look'), 'it is gone once they have been elsewhere').toHaveCount(0);
});

test('the point of the burn-down takes the numbers, the board and Home back, as the daemon has counted them', async ({ app, agenity }) => {
  const page = await app('/'), shop = courseOf('shop'), now = shop.moments.at(-1)!, stands = () => page.evaluate(() => (globalThis as any).momentTest as number);
  const waits = page.getByRole('img', { name: /waits? for you$/ });
  await expect(waits).not.toHaveCount(0);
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
  await expect(waits, 'a red number says what waits now').toHaveCount(0);

  const at = await stands(), then = countedAt(shop, at)!;
  expect(at).toBeLessThan(now.at);
  await toState(page);
  await expect(page.getByTestId('hero').last().getByRole('heading')).toHaveText(far(then.lines));
  await toBar(page);
  await place(page, 'Board').click();
  const open = (name: string) => page.getByRole('region', { name });
  const places = Object.fromEntries(words.columns as [string, string[]][]); // each column of the page, by its name
  for (const [name, all] of Object.entries(places)) await expect(open(name).getByRole('heading', { name }).locator('xpath=following-sibling::*'), name).toHaveText(String(all.reduce((n, p) => n + (then.where[p]?.[0] ?? 0), 0)));
  await page.getByRole('button', { name: 'Back to now' }).last().click();
  await expect(page.getByTestId('past-bar')).toHaveCount(0);
  await expect(open('Proven').getByRole('heading', { name: 'Proven' }).locator('xpath=following-sibling::*')).toHaveText(String(now.where.proven[0]));
});

test('when it is done stands there with how good such dates were, and only for now', async ({ app, agenity, page }) => {
  const is = agenity.state.courses.bookshop = { ...openOf('shop'), when: endOf() };
  await app('/state');
  const when = page.getByTestId('when'), burn = page.getByTestId('burn');
  await expect(when, 'as the page says it').toHaveText(words.done(unpack(is).when, Date.now()));
  await expect(when).toContainText(/tomorrow, 05:00.* 22:00.* 17 .*20/);
  await expect(burn).toHaveAttribute('aria-label', /Likely done on .*, safely by /);
  await expect(page.getByTestId('end')).toBeVisible();
  const before = (await burn.boundingBox())!, inside = async (name: string) => { const b = (await burn.getByText(name, { exact: true }).boundingBox())!; return b.x >= before.x && b.x + b.width <= before.x + before.width + 1; };
  expect([await inside('likely'), await inside('safe')], 'both words stand in the picture').toEqual([true, true]);
  await burn.click({ position: { x: 130, y: 90 } });
  await expect(when).toHaveText(words.fromNow);
  await expect(page.getByTestId('end')).toHaveCount(0);
  await expect(burn).not.toHaveAttribute('aria-label', /Likely/);
  expect(((await burn.boundingBox())!).height).toBe(before.height);
});

for (const [name, likely, safe] of [['about as long as it lasted', 0.7, 0.88], ['many times as long', 5, 8], ['for years', 150, 240]] as const) test(`what comes has room on the picture, and what was keeps half of it: ${name}`, async ({ app, agenity, page }) => {
  const open = openOf('shop'), now = Date.now(), lasted = now - open.course.from * 1000, after = (n: number) => new Date(now + n * lasted);
  agenity.state.courses.bookshop = { ...open, when: endOf(after(likely), after(safe)) };
  await app('/state');
  const all = (await page.getByTestId('burn').boundingBox())!, past = (await page.getByTestId('burn-slider').boundingBox())!;
  expect(Math.round(past.width)).toBe(Math.floor(all.width / 2));
  const bad = await page.getByTestId('burn').evaluate((e) => { // no word stands on another one, and none outside
    const all = e.getBoundingClientRect();
    const words = [...e.querySelectorAll('*')].filter((x) => x.childElementCount === 0 && x.textContent && !x.closest('svg')).map((x) => ({ says: x.textContent, at: x.getBoundingClientRect() }));
    return words.filter((a) => a.at.left < all.left - 1 || a.at.right > all.right + 1).map((a) => `outside: ${a.says}`).concat(words.flatMap((a, i) => words.slice(i + 1).filter((b) => a.at.left < b.at.right - 1 && b.at.left < a.at.right - 1 && a.at.top < b.at.bottom - 4 && b.at.top < a.at.bottom - 4).map((b) => `${a.says} | ${b.says}`)));
  });
  expect(bad).toEqual([]);
});

test('the picture stays under the finger, however many lines the words need', async ({ app, agenity, page }) => {
  agenity.state.courses.bookshop = { ...openOf('shop'), when: endOf() };
  const high = async () => (await page.getByTestId('when').boundingBox())!.height;
  let others = 0;
  for (const width of [320, 340, 360, 375, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await app('/state');
    const now = (await page.getByTestId('burn').boundingBox())!, before = await high();
    await page.mouse.move(now.x + 100, now.y + 90);
    await page.mouse.down();
    for (const x of [80, 60, 40]) await page.mouse.move(now.x + x, now.y + 90);
    await expect(page.getByTestId('when')).toHaveText(words.fromNow);
    expect(await page.getByTestId('burn').boundingBox(), `${width} wide`).toEqual(now);
    if (await high() !== before) others++;
    await page.mouse.up();
  }
  expect(others, 'on some of them the words for an earlier moment have fewer lines').toBeGreaterThan(0);
});

test('why nobody can say when it is done, and no old date after a cold start', async ({ app, agenity, page }) => {
  const is = agenity.state.courses.bookshop = { ...openOf('shop'), when: { no: 'early', hours: 5, day: 24, done: 2, need: 5 } };
  await app('/state');
  await expect(page.getByTestId('when')).toHaveText(words.done(unpack(is).when, Date.now()));
  await expect(page.getByTestId('when')).toContainText('19 more hours');
  await expect(page.getByTestId('end')).toHaveCount(0);
  await page.waitForTimeout(1300);
  await page.addInitScript(([likely, safe]) => { // the app writes down what it knows when it goes away, so this comes after it
    const last = JSON.parse(localStorage.getItem('last courses')!), part = last.bookshop.parts[0], is = JSON.parse(part.text);
    is.when = { likely, safe, held: 17, of: 20 }; part.text = JSON.stringify(is); localStorage.setItem('last courses', JSON.stringify(last));
  }, [time(-1, 5).toISOString(), time(2, 5).toISOString()]);
  agenity.away(true);
  await page.reload();
  await expect(page.getByTestId('burn'), 'what the phone knew stands there').toBeVisible();
  await expect(page.getByTestId('when'), 'but no time that is over as one that comes').toHaveCount(0);
  await expect(page.getByTestId('end')).toHaveCount(0);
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

test('a ticket has its words, what was seen, its changes and what was said, as they were at the moment that is shown', async ({ app, agenity, page }) => {
  agenity.state.sheets = { 2: { ...sheetOf(), asked: { to: 'person', by: { agent: 'ada' }, at: new Date().toISOString(), words: 'Look at the basket on a small phone.' } } };
  await app('/state');
  await expect(page.getByTestId('burn')).toBeVisible();
  await toBar(page);
  const opens = async () => {
    await page.getByRole('tab', { name: 'Board' }).click();
    await page.getByTestId('ticket').filter({ hasText: 'Piece 2' }).click();
    return page.getByRole('dialog', { name: 'Piece 2' });
  };
  const sheet = await opens();
  await expect(sheet).toContainText('Ticket 2, Bug');
  await expect(sheet).toContainText('Proven when: somebody sees the cost before they sign in');
  await expect(sheet).toContainText('What proves a bug: The case that failed works now where people use it');
  await expect(sheet).toContainText('ada asks you to look whether it works.');
  await expect(sheet).toContainText('Look at the basket on a small phone.');
  await expect(sheet.getByRole('listitem').filter({ hasText: 'It worked' })).toContainText('you · ');
  await expect(sheet.getByRole('listitem').filter({ hasText: 'It did not work' }), 'the model has its name').toContainText('noor, Kimi K2.5');
  await expect(sheet).toContainText('The cost is missing.');
  await expect(sheet.getByRole('link', { name: /The cost stands in the basket/ })).toContainText('Merged into main, 3 files · 41 lines new, 7 gone');
  await expect(sheet).toContainText('It counts for all countries.');
  await expect(sheet.getByRole('button', { name: 'Open it at Gitea' })).toBeVisible();

  // The picture comes over the line, and a tap shows it so large that one can read it.
  const picture = sheet.getByRole('button', { name: 'What you saw, as a picture' }), small = (await picture.boundingBox())!;
  expect(agenity.state.asked).toContain('GET /api/v1/teams/bookshop/tickets/2/pictures/p2');
  expect(await picture.locator('img').evaluate((e: HTMLImageElement) => e.naturalWidth)).toBeGreaterThan(100);
  expect(small.height).toBeLessThan(300);
  await picture.click();
  await expect.poll(async () => (await picture.boundingBox())!.width).toBeGreaterThan(2 * small.width);

  await sheet.getByRole('button', { name: 'Close' }).click();
  await expect(sheet).toHaveCount(0);
  await toState(page);
  await page.getByTestId('burn').last().click({ position: { x: 130, y: 90 } }); // it waits until the finger reaches it
  await expect(page.getByTestId('past-bar').last()).toBeVisible();
  await toBar(page);
  const then = await opens();
  await expect(then).toContainText('The cost is missing.');
  for (const later of ['I saw it in the basket.', 'It counts for all countries.', 'asks you to look', 'The cost stands in the basket']) await expect(then).not.toContainText(later);
});

test('where several people use one Agenity, nobody reads that they have seen what one of them has, or that it waits for them', async ({ app, agenity, page }) => {
  const is = sheetOf();
  agenity.state.sheets = { 2: { ...is, several: true, card: { ...is.card, waits_for: 'Grace' }, asked: { to: 'person', by: { agent: 'ada' }, at: new Date().toISOString(), words: 'Look at the basket on a small phone.' } } };
  await app('/board');
  await page.getByTestId('ticket').filter({ hasText: 'Piece 2' }).click();
  const sheet = page.getByRole('dialog', { name: 'Piece 2' });
  await expect(sheet.getByRole('listitem').filter({ hasText: 'It worked' })).toContainText('one of you · ');
  await expect(sheet).toContainText('Grace is asked to look whether it works, by ada.');
  await expect(sheet).toContainText('Look at the basket on a small phone.');
  await expect(sheet).not.toContainText('Waits for you');
});

test('a picture that is gone, and words that the Git server does not say, are named', async ({ app, agenity, page }) => {
  agenity.state.pictures = false;
  agenity.state.sheets = { 2: { ...sheetOf(), text: '', proven_when: '', talk: [], error: 'Gitea does not answer.' } };
  await app('/ticket?team=bookshop&number=2');
  await expect(page.getByText('The picture is not here any more.')).toBeVisible();
  await expect(page.getByText('Its text and what was said about it are missing: Gitea does not answer.')).toBeVisible();
  await expect(page.getByText('Nobody has said yet when it is proven.'), 'it is not known, and that is no lack of the ticket').toHaveCount(0);
});

test('the library answers with the places that say it, and says when nothing speaks of it', async ({ app, agenity, page }) => {
  const known = agenity.state.memory = memoryOf(), { paid, near, nothing } = known.places, { count } = known.library.sources[0];
  await page.clock.setFixedTime(THEN);
  await app('/library');
  await expect(page.getByText(`${count.decision} decisions, ${count.text} documents, ${count.commit} commits`)).toBeVisible();
  await expect(page.getByRole('listitem').filter({ hasText: 'Repository' })).toContainText('Read 20 minutes ago');
  const asks = async (q: string) => { await page.getByRole('textbox', { name: 'Ask the library' }).fill(q); await page.getByRole('button', { name: 'Send' }).click(); };
  await asks(paid);
  const hits = page.getByRole('list', { name: 'Answer' }).getByRole('listitem');
  await expect(hits, 'the places of one source stand together').toHaveCount(4);
  await expect(hits.first()).toContainText('0004: An order can be paid at the counter');
  await expect(hits.first()).toContainText('It is here because of this sentence: “Replaces 0001.”');
  await expect(hits.nth(1), 'what does not hold any more says so').toContainText('Replaced by 0004: An order can be paid at the counter');
  await expect(hits.first(), 'no sign of Markdown').not.toContainText('#');
  await asks(near);
  await expect(page.getByRole('heading', { name: 'I find nothing about this' })).toBeVisible();
  await expect(page.getByText('“cheque”, “instalments” stand nowhere in this project.')).toBeVisible();
  await page.getByRole('button', { name: 'Show what comes near' }).click();
  await expect(page.getByRole('heading', { name: 'This does not answer it, but it comes near' })).toBeVisible();
  await expect(page.getByTestId('hit').first()).toBeVisible();
  await asks(nothing);
  await expect(page.getByText('“airline”, “flies”, “Lisbon” stand nowhere in this project.')).toBeVisible();
  await expect(page.getByTestId('hit')).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Show what comes near' })).toHaveCount(0);
  await toState(page);
  await expect(page.getByTestId('burn').last()).toBeVisible();
});

test('what the library could not read is said, and nobody reads that something stands nowhere', async ({ app, agenity, page }) => {
  const known = agenity.state.memory = memoryOf(), { nothing } = known.places, why = 'GitHub does not answer.';
  await page.clock.setFixedTime(THEN);
  known.library.sources.find((s: { source: string }) => s.source === 'tickets').said = why;
  known.search[nothing].not_asked = [{ source: 'tickets', why }];
  await app('/library');
  const source = (name: string) => page.getByRole('listitem').filter({ hasText: name });
  await expect(source('Tickets'), 'what was read before, and why there is nothing newer').toContainText(/Read 20 minutes ago\s*GitHub does not answer\./);
  await expect(source('Repository')).not.toContainText(why);
  await page.getByRole('textbox', { name: 'Ask the library' }).fill(nothing);
  await page.getByRole('button', { name: 'Send' }).click();
  await expect(page.getByRole('heading', { name: 'I find nothing about this in what I could read' })).toBeVisible();
  await expect(page.getByText('Not everything was looked through: the tickets. GitHub does not answer.')).toBeVisible();
  await expect(page.getByText(/stand nowhere/)).toHaveCount(0);
});

test('the library does not go back in time, and says so', async ({ app, agenity, page }) => {
  agenity.state.memory = memoryOf();
  await app('/library');
  await expect(page.getByText('4 decisions')).toBeVisible();
  await toState(page);
  await page.getByTestId('burn').last().click({ position: { x: 130, y: 90 } }); // it waits until the finger reaches it
  await toBar(page);
  await page.getByRole('tab', { name: 'Library' }).click();
  await expect(page.getByText('The library shows what is known now.')).toBeVisible();
});

test('a source opens at its place, says whether it still holds, and leads on to what belongs to it', async ({ app, agenity, page }) => {
  const known = agenity.state.memory = memoryOf();
  await page.clock.setFixedTime(THEN);
  await app('/library');
  await page.getByRole('textbox', { name: 'Ask the library' }).fill(known.places.paid);
  await page.getByRole('button', { name: 'Send' }).click();
  await page.getByRole('button', { name: /An order counts only when it is paid/ }).click();
  const sheet = page.getByRole('dialog');
  await expect(sheet.getByRole('heading', { name: '0001: Every order is paid online' }).first()).toBeVisible();
  await expect(sheet.getByTestId('place')).toContainText('An order counts only when it is paid.');
  await expect(sheet.getByText('Replaced by', { exact: true })).toBeVisible();
  await expect(sheet.getByRole('button', { name: '0004: An order can be paid at the counter', exact: true })).toBeVisible();
  await expect(sheet.getByRole('button', { name: 'Open at GitHub' })).toBeVisible();
  const belongs = sheet.getByTestId('belongs').filter({ hasText: '0004' });
  await expect(belongs).toContainText('is replaced by: “Replaces 0001.”');
  await belongs.click();
  await expect(page.getByRole('dialog', { name: '0004: An order can be paid at the counter' })).toBeVisible();
  await expect(sheet.getByTestId('belongs').filter({ hasText: '0001' })).toContainText('replaces: “Replaces 0001.”');
  await sheet.getByRole('button', { name: 'Back to 0001: Every order is paid online' }).click();
  await expect(sheet.getByTestId('place')).toContainText('An order counts only when it is paid.');

  // A comment of a ticket, and a source that is gone.
  await app('/source?team=bookshop&id=' + encodeURIComponent('ticket:12#comment-20270105T141502'));
  await expect(sheet.getByTestId('place')).toContainText('Comment, ');
  await app('/source?team=bookshop&id=' + encodeURIComponent('file:docs/gone.md'));
  await expect(sheet.getByRole('alert')).toContainText('There is nothing at this place that you can read.');
});

test('in a long text the place that was asked for is in sight', async ({ app, agenity, page }) => {
  agenity.state.memory = memoryOf();
  for (const [name, line] of [['docs/long.md', (n: number) => `Paragraph ${n} says something.\n`], ['shop/long.js', (n: number) => `const line${n} = ${n};`]] as const) {
    const id = `file:${name}#L601-L602`, text = Array.from({ length: 800 }, (_, i) => line(i + 1)).join('\n');
    agenity.state.memory.open[id] = { id: `file:${name}`, title: name, kind: 'text', when: THEN.toISOString(), there: true, text, place: 'L601-L602', part: true, from: 1, state: 'current' };
    await app('/source?team=bookshop&id=' + encodeURIComponent(id));
    await expect(page.getByTestId('place'), name).toBeInViewport();
    await expect(page.getByText(libraryWords.partOf)).toBeAttached();
  }
});

test('while Agenity reads a project for the first time it says so, and shows what it has found', async ({ app, agenity, page }) => {
  const known = agenity.state.memory = memoryOf(), { sources, newest } = known.library;
  Object.assign(known.library, { newest: [], sources: [{ source: 'repository', count: {} }, { source: 'tickets', count: {} }] });
  await app('/library');
  await expect(page.getByRole('heading', { name: 'Agenity reads the repository' })).toBeVisible();
  Object.assign(known.library, { sources, newest });
  await expect(page.getByRole('heading', { name: 'Decided last' })).toBeVisible({ timeout: 8000 });
  await expect(page.getByRole('heading', { name: 'Agenity reads the repository' })).toHaveCount(0);
});

test('while the Git server starts nobody reads that there is nothing, and the answer comes by itself', async ({ app, agenity, page }) => {
  const known = agenity.state.memory = memoryOf(), { sources } = known.library, { paid } = known.places, whole = known.search[paid], why = 'The Git server of this project is starting. What it has is read in a moment.';
  Object.assign(known.library, { starts: true, sources: [], newest: [] });
  known.search[paid] = { results: [], unknown: ['paid'], not_asked: [{ source: 'repository', why }, { source: 'tickets', why }] };
  await app('/library');
  await expect(page.getByRole('heading', { name: libraryWords.starts })).toBeVisible();
  await page.getByRole('textbox', { name: 'Ask the library' }).fill(paid);
  await page.getByRole('button', { name: 'Send' }).click();
  await expect(page.getByRole('heading', { name: libraryWords.soon })).toBeVisible();
  await expect(page.getByText(libraryWords.soonStarts)).toBeVisible();
  await expect(page.getByText(/find nothing|nowhere|Not everything/)).toHaveCount(0);
  Object.assign(known.library, { starts: undefined, sources });
  known.search[paid] = whole;
  await expect(page.getByTestId('hit').first(), 'without a hand').toBeVisible({ timeout: 8000 });
  await expect(page.getByText(libraryWords.other), 'it is the first answer, not another one').toHaveCount(0);

  // What was read before the start is there all the while.
  known.library.starts = true;
  await app('/library');
  await expect(page.getByText(libraryWords.startsBefore)).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Sources' })).toBeVisible();
});

test('an answer belongs to what was read: it is asked again when more was read, and says when it is another one', async ({ app, agenity, page }) => {
  const known = agenity.state.memory = memoryOf(), { paid } = known.places, whole = known.search[paid];
  const reads = (minutes: number) => { const read = new Date(+THEN - minutes * 60_000).toISOString(); known.library.sources = known.library.sources.map((x: object) => ({ ...x, read })); for (const a of Object.values(known.search)) a.read = read; };
  await page.clock.install({ time: THEN });
  known.search[paid] = { results: [], unknown: ['paid'] };
  reads(20);
  await app('/library');
  await page.getByRole('textbox', { name: 'Ask the library' }).fill(paid);
  await page.getByRole('button', { name: 'Send' }).click();
  await expect(page.getByText(libraryWords.asOf('20 minutes ago'))).toBeVisible();
  reads(5);
  await page.clock.runFor(61_000);
  await expect(page.getByText(libraryWords.asOf('6 minutes ago'))).toBeVisible();
  await expect(page.getByText(libraryWords.other), 'the same answer is no news').toHaveCount(0);
  known.search[paid] = structuredClone(whole);
  reads(1);
  await page.clock.runFor(61_000);
  await expect(page.getByTestId('hit').first()).toBeVisible();
  await expect(page.getByText(libraryWords.other)).toBeVisible();
});

test('what an agent has shown opens in its parts, and leads to the message in which it did', async ({ app, agenity, page }) => {
  const known = agenity.state.memory = memoryOf(), [id, is] = Object.entries(known.open).find(([at, o]) => o.passages && o.part && o.shown && at.startsWith('file:'))!;
  const said = agenity.state.said.ada[0].id;
  agenity.state.said.ada.push(...Array.from({ length: 60 }, (_, i) => ({ id: `later${i}`, body: `Word ${i} after it.`, at: new Date(Date.now() - (60 - i) * 1000).toISOString() })));
  known.open[id] = { ...is, chat: 'ada', shown: { ...is.shown, message: `message:${said}` } };
  await app('/source?team=bookshop&id=' + encodeURIComponent(id));
  const sheet = page.getByRole('dialog');
  await expect(sheet.getByText(is.shown.quote)).toBeVisible();
  await expect(sheet.getByTestId('place')).toBeVisible();
  await expect(sheet.getByTestId('place')).not.toBeEmpty();
  await expect(sheet.getByText(libraryWords.partOf)).toBeAttached();
  await sheet.getByRole('button', { name: libraryWords.toMessage }).click();
  await expect(sheet).toHaveCount(0);
  await expect(page.getByText('Build a small shop for used books.', { exact: false }), 'it lies far above the end of the chat').toBeInViewport();
  await expect(page.getByText(chatWords.notThere)).toHaveCount(0);
  await app('/chat/ada?at=gone');
  await expect(page.getByText(chatWords.notThere)).toBeVisible();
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
  await page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('last ')).forEach((k) => localStorage.removeItem(k)));
  agenity.away(true);
  await page.reload();
  await expect(page.getByRole('alert')).toContainText('Your project cannot be shown now');
  const seen = (what: string) => page.getByText(what).filter({ visible: true }), again = page.getByRole('button', { name: 'Try again' });
  await expect(seen('Your Agenity does not answer.'), 'why, once').toHaveCount(1);
  await expect(seen('The line broke'), 'and not in other words again').toHaveCount(0);
  await expect(again, 'and one button for it').toHaveCount(1);
  agenity.away(false);
  await again.click();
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

test('with 500 tickets and 50,000 events a place stands at once, and the point follows the finger', async ({ app, agenity, page }) => {
  test.setTimeout(120_000);
  agenity.state.courses.bookshop = long(50_000, 500);
  const speed = await speedOf(page), best = (all: number[]) => Math.min(...all);
  const opens = async (name: string, ready: string) => page.evaluate(async ([name, ready]) => {
    const tab = [...document.querySelectorAll<HTMLElement>('[role=tab], [data-testid=project-row]')].find((e) => e.textContent?.includes(name))!, from = performance.now();
    tab.click();
    while (![...document.querySelectorAll(`[data-testid=${ready}]`)].some((e) => e.getBoundingClientRect().width > 0 && e.getBoundingClientRect().left >= -400 && e.getBoundingClientRect().left < 800)) await new Promise((go) => requestAnimationFrame(go));
    return Math.round(performance.now() - from);
  }, [name, ready] as const);
  // The Home of a project with its data, which nobody has asked for before. A slow app is slow each time, a busy machine is not: so the best of three starts counts.
  // Each start is like the first one: the app would begin in the project that was open, and with its data.
  await page.addInitScript(() => Object.keys(localStorage).filter((k) => k.startsWith('last ')).forEach((k) => localStorage.removeItem(k)));
  const work = { state: [] as number[], board: [] as number[] }, clock = { state: [] as number[], board: [] as number[] }, ms: number[] = [];
  for (let n = 0; n < 3; n++) {
    await app('/');
    speed.anew();
    await expect(page.getByTestId('project-row')).toHaveCount(2);
    for (const [place, name, ready] of [['state', 'bookshop', 'burn'], ['board', 'Board', 'ticket']] as const) {
      const { is, pieces, one } = await speed.weighs(() => opens(name, ready));
      work[place].push(pieces); clock[place].push(+(is / one).toFixed(1)); ms.push(is, Math.round(one));
    }
  }
  expect(await page.getByTestId('ticket').count(), 'only what one can see is drawn').toBeLessThan(80);
  await toState(page);
  const box = (await page.getByTestId('burn').last().boundingBox())!;
  await page.getByTestId('burn').last().evaluate((e) => { (globalThis as any).drawn = 0; new MutationObserver((all) => { (globalThis as any).drawn += all.length; }).observe(e, { subtree: true, attributes: true, attributeFilter: ['d'] }); });
  const longer: number[] = [];
  for (let n = 0; n < 3; n++) {
    const { is, one } = await speed.pace(async () => {
      await page.mouse.move(box.x + 250, box.y + 90);
      await page.mouse.down();
      for (let n = 0; n < 120; n++) await page.mouse.move(box.x + 250 - n * 1.5, box.y + 90);
      await page.mouse.up();
    });
    longer.push(+(is.a_picture / one).toFixed(2));
  }
  console.log(`fast: ${JSON.stringify({ work, clock, longer, ms })}`);
  // How many times a fixed piece of work (web/tests/speed.ts), the best of three: 3 to 5 for State and about 2 for the Board, on a full computer too.
  expect(best(work.state), 'the work until State stands').toBeLessThan(7 * WORK);
  expect(best(work.board), 'the work until the Board stands').toBeLessThan(3.5 * WORK);
  // By the clock: a piece takes about 33 ms on a computer that does nothing else, so this is 300 ms there.
  expect(best(clock.state), 'the time until State stands').toBeLessThan(9 * WORK);
  expect(best(clock.board), 'the time until the Board stands').toBeLessThan(9 * WORK);
  expect(best(longer), 'the time for a picture while the finger moves').toBeLessThan(1.25 * WORK);
  expect(await page.evaluate(() => (globalThis as any).drawn), 'the lines are drawn once').toBe(0);
});

test('where nothing has changed Home says so in one sentence, and has no heading for it', async ({ app, agenity, page }) => {
  agenity.state.homes!.all.news = [];
  await app('/home');
  await expect(page.getByText(/^Nothing has changed since /)).toHaveCount(1);
  await expect(page.getByRole('heading', { name: /^New since/ })).toHaveCount(0);
});

test('who rests stands on Home, with the reason and until when, instead of that the team goes on', async ({ app, agenity, page }) => {
  const until = new Date(Date.now() + 5 * 3_600_000).toISOString();
  Object.assign(agenity.state.homes!.all, { questions: [], for_you: 0, at_work: 0, work: [], all_rest: true, rest: ['ada', 'noor'].map((who) => ({ who, team: 'bookshop', why: 'rests', halt: 'day', of: 'Open models', most: 5, until })) });
  await app('/home');
  await expect(page.getByText('Nothing waits for you. The team rests.')).toBeVisible();
  await expect(page.getByTestId('rests')).toHaveText(/^The daily limit of Open models is used up, so .+ and .+ rest until (today|tomorrow), \d\d:\d\d\. They go on by themselves then\.$/);
  await expect(page.getByText('The team goes on')).toHaveCount(0);
});

test('an agent has one name in the whole app: the one that a person gave it, else what it is', async ({ app, agenity, page }) => {
  agenity.state.courses.bookshop = openOf('shop');
  agenity.state.chats.push({ name: 'lead-2', team: 'garden-sensors', lead: true, unread: 0, last: { text: 'I have read the plan.', at: new Date().toISOString() } });
  agenity.state.rooms.bookshop = [{ id: 'r9', author: 'lead-2', recipients: ['ada'], body: 'The sensors are ready.', created_at: new Date().toISOString() }];
  await app('/chats');
  await expect(page.getByTestId('chat-row').filter({ hasText: 'I have read the plan.' })).toContainText('Tech Lead');
  await expect(page.getByTestId('chat-row').filter({ hasText: 'Shall the shipping cost' })).toContainText('ada');
  await page.getByTestId('chat-row').filter({ hasText: 'I have read the plan.' }).click();
  await expect(page.getByRole('heading', { name: 'Tech Lead' })).toBeVisible();
  await expect(page.getByTestId('chat-box').last()).toHaveAttribute('placeholder', 'Message your Tech Lead');
  await app('/chat/ada');
  await expect(page.getByRole('heading', { name: 'ada' })).toBeVisible();
  await expect(page.getByTestId('chat-box').last()).toHaveAttribute('placeholder', 'Message ada');
  await app('/room/bookshop');
  await expect(page.getByText('The sensors are ready.')).toBeVisible();
  await expect(page.getByText('Tech Lead', { exact: true })).toBeVisible();
  await expect(page.getByText('lead-2')).toHaveCount(0);
});
