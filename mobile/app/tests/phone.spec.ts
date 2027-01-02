// What only a phone does (docs/adr/0038, points 11 to 15): the conversation while nobody sees the app, what calls the person
// meanwhile, and Home that stands before Agenity has answered. What a note says is tested in mobile/core/waiting_test.go.
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { Page } from '@playwright/test';
import { expect, test } from './agenity';
import { long, toBar, toState } from './projects';
import { speedOf, WORK } from '../../../web/tests/speed';

const shows = (page: Page, is: 'hidden' | 'visible') => page.evaluate((v) => { Object.defineProperty(document, 'visibilityState', { value: v, configurable: true }); document.dispatchEvent(new Event('visibilitychange')); }, is);
const phone = <T>(page: Page, what: string) => page.evaluate((what) => (globalThis as any).phoneTest[what], what) as Promise<T>;
const closed = (page: Page) => page.evaluate(() => { const { ends, ...is } = (globalThis as any).closedTest; return JSON.parse(JSON.stringify(is)); }) as Promise<{ count: number; stays: null | { title: string; newest: string }; heard: { chats: string; partner: string }[] }>;
const does = (page: Page) => page.getByTestId('live-does');
const hears = (page: Page) => page.evaluate(() => !!(globalThis as any).phoneTest.heard);
const says = (page: Page, words: string) => page.evaluate((w) => (globalThis as any).phoneTest.heard(w, true), words);
/** What somebody sees must not be needed: nothing of it is asked for while the app is away. */
async function speaks(page: Page) {
  await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
  await expect(does(page)).toHaveText('Listening');
}

test.describe('behind a dark screen', () => {
  test('one speaks on, hears the answer, and a question of somebody else calls', async ({ app, agenity }) => {
    const page = await app();
    await speaks(page);
    await shows(page, 'hidden');
    expect((await closed(page)).stays, 'the note says with whom, and what they have seen').toEqual({ title: 'Agenity', newest: agenity.state.chats[1].last.at });
    await page.waitForTimeout(800);
    expect(await hears(page), 'it hears on').toBe(true);
    await says(page, 'How far is the shop?');
    await expect.poll(() => agenity.state.said.Agenity.at(-1).body).toBe('How far is the shop?');
    agenity.answers('Agenity', 'It is at 23 of 40 points.');
    await expect.poll(() => phone(page, 'said')).toEqual(['It is at 23 of 40 points.']);

    // The whole list goes to the core, which knows what is new. It does not say what the partner says.
    const { heard } = await closed(page);
    expect(heard.length).toBeGreaterThan(0);
    expect(heard.at(-1)!.partner).toBe('Agenity');
    const list = JSON.parse(heard.at(-1)!.chats);
    expect(list.for_you).toBe(2);
    expect(list.chats.map((c: any) => c.name)).toEqual(agenity.state.chats.map((c) => c.name));

    await page.evaluate(() => (globalThis as any).phoneTest.ends());
    await shows(page, 'visible');
    await expect(does(page), 'and it is the same conversation').toHaveText('Listening');
    const before = (await closed(page)).heard.length;
    agenity.answers('kim', 'Something new.');
    await page.waitForTimeout(700);
    expect((await closed(page)).heard.length, 'the app says it itself again').toBe(before);
  });

  test('“End” on its note ends it, and the line sleeps', async ({ app, agenity }) => {
    const page = await app();
    await speaks(page);
    await shows(page, 'hidden');
    await says(page, 'And tell Ada about it');
    await page.evaluate(() => (globalThis as any).closedTest.ends());
    expect(await hears(page)).toBe(false);
    await expect.poll(() => agenity.state.said.Agenity.at(-1).body, 'what was said is sent').toBe('And tell Ada about it');
    let asked = -1; // what it asked for with its last words can still be under way
    await expect.poll(() => asked === (asked = agenity.state.asked.length), { intervals: [700] }).toBe(true);
    agenity.answers('kim', 'Something new.');
    await page.waitForTimeout(6000);
    expect(agenity.state.asked.slice(asked), 'a phone in the pocket asks for nothing').toEqual([]);
    await shows(page, 'visible');
    await expect(does(page)).toHaveCount(0);
    await expect(page.getByTestId('chat-row').first()).toBeVisible();
  });

  test('when it cannot hear any more it says so aloud, and ends', async ({ app }) => {
    const page = await app();
    await speaks(page);
    await shows(page, 'hidden');
    await page.evaluate(() => { const t = (globalThis as any).phoneTest; t.lacks = ['service-not-allowed', 'Recognizer is unavailable']; t.over(); });
    await page.waitForTimeout(3000);
    expect(await phone(page, 'said'), 'what passes at once needs no word').toEqual([]);
    await expect.poll(() => phone(page, 'said'), { timeout: 8000 }).toEqual(['I cannot hear you now. Open Agenity to go on.']);
    const tries = (await phone<number[]>(page, 'tries')).length;
    await page.evaluate(() => (globalThis as any).phoneTest.ends());
    await page.waitForTimeout(5500);
    expect((await phone<number[]>(page, 'tries')).length, 'and nobody tries it in secret').toBe(tries);
    await shows(page, 'visible');
    await expect(does(page)).toHaveCount(0);
  });

  test('after a minute and a half without a word it says so, and ends', async ({ app, page }) => {
    await page.clock.install();
    await app();
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await page.clock.runFor(1000);
    await expect(does(page)).toHaveText('Listening');
    await shows(page, 'hidden');
    await page.clock.runFor(80_000);
    expect(await phone(page, 'said')).toEqual([]);
    await page.clock.runFor(12_000);
    await expect.poll(() => phone(page, 'said')).toEqual(['I do not listen any more. Open Agenity when you want to go on.']);
    await page.evaluate(() => (globalThis as any).phoneTest.ends());
    await expect.poll(() => hears(page)).toBe(false);
  });

  test('muted, or on a phone that does not let it hear there, it ends with the app', async ({ app }) => {
    const page = await app();
    await speaks(page);
    await page.getByRole('button', { name: 'Mute the microphone' }).click();
    await shows(page, 'hidden');
    expect((await closed(page)).stays).toBeNull();
    await shows(page, 'visible');
    await expect(does(page)).toHaveCount(0);
    await page.evaluate(() => { (globalThis as any).phoneTest.unseen = false; });
    await speaks(page);
    await shows(page, 'hidden');
    expect(await hears(page)).toBe(false);
    expect((await closed(page)).stays).toBeNull();
  });
});

test('the icon has the number of the Inbox, as the daemon counts it', async ({ app, agenity, page }) => {
  await app('/');
  await expect.poll(async () => (await closed(page)).count).toBe(3);
  await page.getByTestId('waits-for-you').getByRole('listitem').first().getByRole('button').click();
  await page.getByTestId('in-item').getByRole('button', { name: 'Before' }).click();
  await expect.poll(async () => (await closed(page)).count).toBe(2);
  expect(agenity.state.homes.all.questions.length).toBe(1);
});

test('each page that a note opens is a screen of the app, and an address that is gone leads to the start', async ({ app, page }) => {
  const at = (file: string) => join(__dirname, '..', file), opens = [...readFileSync(at('../core/waiting.go'), 'utf8').matchAll(/^\topens\w+ += "([^"]+)"/gm)].map(([, is]) => is);
  expect(opens).toEqual(['agents', 'chat/', 'inbox', 'inbox/']);
  const screens = readdirSync(at('src/app'), { recursive: true, encoding: 'utf8' }).map((f) => f.replace(/^\(tabs\)\//, '').replace(/\[\w+\]/, '').replace(/\.tsx$/, ''));
  for (const is of opens) expect(screens, `a note opens ${is}`).toContain(is);
  await app('/chats');
  await expect(page).toHaveURL(/\/home$/);
  await expect(page.getByTestId('waits-for-you')).toBeVisible();
});

test('a phone that cannot ring at once says so before anybody relies on it', async ({ app, page }) => {
  await page.addInitScript(() => { localStorage.setItem('liked', '{}'); let does: any; Object.defineProperty(globalThis, 'closedTest', { get: () => does, set: (is) => { does = is; does.atOnce = false; } }); });
  await app('/');
  await expect(page.getByTestId('offer')).toContainText('an iPhone lets it look only now and then');
  await app('/settings/tell');
  await expect(page.getByText('a question can come minutes or hours after it was asked')).toBeVisible();
});

test('an app that the phone has started for an answer opens no line of its own until somebody sees it', async ({ app, agenity, page }) => {
  await page.addInitScript(() => { Object.defineProperty(document, 'visibilityState', { value: 'hidden', configurable: true }); });
  await app('/');
  await page.waitForTimeout(6000);
  expect(agenity.state.asked).toEqual([]);
  await shows(page, 'visible');
  await expect(page.getByTestId('waits-for-you')).toContainText('3 wait for you');
});

test('after a cold start Home and State stand at once with their time, and then become the present', async ({ app, agenity, page }) => {
  test.setTimeout(60_000);
  agenity.state.courses.bookshop = long(50_000, 500);
  const speed = await speedOf(page);
  await app('/');
  await page.getByTestId('project-row').filter({ hasText: 'bookshop' }).click();
  await expect(page.getByTestId('burn')).toBeVisible();
  await expect(page.getByTestId('waits-for-you')).toContainText('2 wait for you');
  await expect(page.getByTestId('as-of'), 'it is the present').toHaveCount(0);
  await page.waitForTimeout(1300);
  const { one } = await speed.weighs(async () => {}); // before the start: after it there is no time, what is new comes soon
  await page.evaluate(() => { const last = JSON.parse(localStorage.getItem('last home')!); last.at -= 3 * 60_000; localStorage.setItem('last home', JSON.stringify(last)); });

  // Agenity takes four seconds, and meanwhile the question has been answered elsewhere.
  for (const home of Object.values(agenity.state.homes)) home.questions = [];
  agenity.state.slow = 4000;
  await page.addInitScript(() => {
    const look = () => { const all = ['burn', 'waits-for-you', 'as-of'].every((id) => document.querySelector(`[data-testid=${id}]`)); if (all) (globalThis as any).stood = performance.now(); else requestAnimationFrame(look); };
    requestAnimationFrame(look);
  });
  await page.reload();
  await expect.poll(() => page.evaluate(() => !!(globalThis as any).stood)).toBe(true);
  const stood = await page.evaluate(() => Math.round((globalThis as any).stood));
  console.log(`cold start: Home of 500 tickets and 50,000 events stands after ${stood} ms, ${(stood / one).toFixed(1)} pieces`);
  expect(stood / one, 'by the clock: a piece of work takes 17 to 28 ms there, so this is at most a second').toBeLessThan(36 * WORK);
  await expect(page.getByTestId('as-of')).toHaveText('This is how it was 3 minutes ago. What is new comes in a moment.');
  await toState(page);
  await expect(page.getByTestId('as-of').filter({ hasNotText: '3 minutes ago' }), 'State says it itself, with the time of its own').toHaveCount(1);
  await toBar(page);
  await expect(page.getByTestId('waits-for-you'), 'then it is the present').toContainText('1 waits for you', { timeout: 12_000 });
  await expect(page.getByTestId('as-of')).toHaveCount(0);
});

test('without a network what the phone knew stands there, and does not promise anything', async ({ app, agenity, page }) => {
  await app('/');
  await expect(page.getByTestId('waits-for-you')).toContainText('3 wait for you');
  await page.waitForTimeout(1300);
  agenity.away(true);
  await page.reload();
  await expect(page.getByTestId('waits-for-you')).toContainText('3 wait for you');
  await expect(page.getByTestId('as-of')).toHaveText(/^This is how it was [^.]+\.$/);
  await expect(page.getByRole('alert'), 'what stands there is no fault').toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Try again' })).toHaveCount(1);
  await expect(page.getByText('What is new comes in a moment')).toHaveCount(0);
  await expect(page.getByText('Your Agenity does not answer.').first()).toBeVisible();
});

test('the chat shows a question with its answers, a decision, and the first word of who is at work', async ({ app, agenity }) => {
  const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
  agenity.state.said.ada = [
    { id: 'm1', by_person: true, body: 'Do we show the tax?', at: ago(30), at_once: { text: 'Ada is on the basket. It is likely the price with tax.', by: 'Agenity', at: ago(30) } },
    { id: 'd1', body: 'Prices always with tax.', at: ago(20), kind: 'decision', item: { id: 'd1', kind: 'decision', team: 'bookshop', from: 'ada', text: 'Prices always with tax.', at: ago(20) } },
    { id: 'x1', body: 'Which bank?', at: ago(15), kind: 'question', item: { id: 'x1', kind: 'question', team: 'bookshop', from: 'ada', text: 'Which bank?', at: ago(15), ended: ago(9), how: 'found' } },
    { id: 'q1', body: 'Shall the shipping cost be shown before the sign-in?', at: ago(2), kind: 'question', item: agenity.state.homes.bookshop.questions[0] },
  ];
  const page = await app('/chat/ada'), message = (text: string) => page.getByTestId('message').filter({ hasText: text });
  await expect(message('Do we show the tax?').getByTestId('at-once')).toContainText('It is likely the price with tax.');
  await expect(message('Do we show the tax?').getByTestId('at-once')).toContainText('answers here when its step is over');
  await expect(message('Which bank?')).toContainText('It needs no answer any more.');
  await expect(message('Which bank?').getByRole('button', { name: 'You decide' })).toHaveCount(0);
  await message('Prices always with tax.').getByRole('button', { name: 'Take back' }).click();
  await expect(page.getByRole('button', { name: 'Yes', exact: true }), 'the answers are those of the question').toHaveCount(0);
  await message('shipping cost').getByRole('button', { name: 'In the basket' }).click();
  await expect.poll(() => agenity.state.answered).toMatchObject([{ id: 'd1', what: 'take-back' }, { id: 'q1', what: 'answer', text: 'In the basket' }]);
  await expect(message('shipping cost')).toContainText('In the basket');
});

test('the first word of who is at work is read aloud as well', async ({ app, agenity }) => {
  const page = await app();
  await speaks(page);
  await says(page, 'Ask Ada about the tax');
  await expect.poll(() => agenity.state.said.Agenity.at(-1).body).toBe('Ask Ada about the tax');
  agenity.state.said.Agenity.at(-1).at_once = { text: 'She is on the basket.', at: new Date().toISOString() };
  agenity.news();
  await expect.poll(() => phone(page, 'said')).toEqual(['She is on the basket.']);
});
