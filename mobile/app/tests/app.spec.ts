import type { Page } from '@playwright/test';
import { beginning } from '../src/voice/beginning';
import { expect, NATURAL, test, type State } from './agenity';
import { memoryOf, sheetOf } from './projects';

const CODE = 'https://hub.example/phone#' + 'A'.repeat(60);
const box = 'chat-box';

test('a new phone comes in with the link behind the code', async ({ page, agenity, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: agenity.at });
  await page.goto(agenity.at);
  await expect(page.getByRole('heading', { name: 'Your agents, wherever you are' })).toBeVisible();
  await page.evaluate(() => navigator.clipboard.writeText('hello'));
  await page.getByRole('button', { name: 'Paste the link' }).click();
  await expect(page.getByRole('alert')).toHaveText('This is not a code of Agenity.');
  await page.evaluate((c) => navigator.clipboard.writeText(c), CODE);
  await page.getByRole('button', { name: 'Paste the link' }).click();
  await expect(page.getByTestId('home-says'), 'the first page is Home').toContainText('2 questions wait for you.');
  expect(agenity.state.named).not.toBe('');
  await page.reload(); // it stays connected
  await expect(page.getByTestId('project-row')).toHaveCount(2);
});

test('a code that does not work any more says why, and one can try again', async ({ page, agenity }) => {
  agenity.state.refuses = 'This code is not valid any more. Make a new one on the page.';
  await page.goto(`${agenity.at}/phone#${'A'.repeat(60)}`); // the link was tapped on the phone
  await expect(page.getByRole('alert')).toHaveText(agenity.state.refuses);
  await expect(page.getByRole('button', { name: 'Scan the code' })).toBeVisible();
});

// ---- The connecting has many ends, and after each of them one can go on ----

const connecting = (page: Page) => page.getByRole('status').filter({ hasText: 'Connecting with your Agenity …' });
const tries = (agenity: { state: State }) => agenity.state.asked.filter((a) => a === 'PUT /api/v1/phone').length;
/** What the system says when somebody taps the link with which the app has been opened. */
const tapAgain = (page: Page) => page.evaluate(() => window.postMessage('the link', '*'));
/** The first page is there, and a good code comes in. */
async function goesOn(page: Page) {
  await expect(page.getByRole('button', { name: 'Scan the code' })).toBeVisible();
  await page.evaluate((c) => { navigator.clipboard.readText = async () => c; }, CODE);
  await page.getByRole('button', { name: 'Paste the link' }).click();
  await expect(page.getByTestId('project-row')).toHaveCount(2);
}

test('the same link tapped again is tried again, and the page says so', async ({ page, agenity }) => {
  const why = agenity.state.refuses = 'Your Agenity does not answer. Is it running?';
  await page.goto(`${agenity.at}/phone#${'A'.repeat(60)}`);
  await expect(page.getByRole('alert')).toHaveText(why);
  expect(tries(agenity)).toBe(1);
  await tapAgain(page);
  await expect(page.getByRole('status').filter({ hasText: 'Trying it again …' })).toBeVisible();
  await expect(page.getByRole('alert')).toHaveText('Tried again. ' + why);
  expect(tries(agenity)).toBe(2);
  agenity.state.refuses = '';
  await tapAgain(page);
  await expect(page.getByTestId('project-row')).toHaveCount(2);
  expect(tries(agenity)).toBe(3);
});

test('a tap that the system tells twice is one try', async ({ page, agenity }) => {
  agenity.state.held = [];
  await page.goto(`${agenity.at}/phone#${'A'.repeat(60)}`);
  await expect(connecting(page)).toBeVisible();
  await tapAgain(page);
  await page.waitForTimeout(300);
  expect(agenity.state.held).toHaveLength(1);
});

test('when the phone does not let the app read what is copied, the page says that', async ({ page, agenity }) => {
  await page.goto(agenity.at);
  const paste = page.getByRole('button', { name: 'Paste the link' });
  // As an iPhone does it: nothing comes, and that there is a text it says all the same.
  await page.evaluate(() => { navigator.clipboard.readText = async () => ''; navigator.clipboard.read = async () => [{ types: ['text/plain'], getType: async () => new Blob([]) }] as any; });
  await paste.click();
  await expect(page.getByRole('alert')).toHaveText('The phone did not let the app read what you copied. Tap “Paste the link” again and allow it, or scan the code.');
  await page.evaluate(() => { navigator.clipboard.read = async () => []; });
  await paste.click();
  await expect(page.getByRole('alert')).toHaveText('No link is copied. Copy the one below the code first.');
  // As a browser does it.
  await page.evaluate(() => { navigator.clipboard.readText = navigator.clipboard.read = async () => { throw new DOMException('no', 'NotAllowedError'); }; });
  await paste.click();
  await expect(page.getByRole('alert')).toContainText('did not let the app read');
  expect(tries(agenity)).toBe(0);
  await goesOn(page);
});

test('the connecting can be cancelled, and an answer that comes after that changes nothing', async ({ page, agenity }) => {
  const held: (() => void)[] = agenity.state.held = [];
  await page.goto(`${agenity.at}/phone#${'A'.repeat(60)}`);
  await expect(connecting(page)).toBeVisible();
  await expect.poll(() => held.length).toBe(1);
  await page.getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByRole('button', { name: 'Scan the code' })).toBeVisible();
  await expect(page.getByRole('alert')).toHaveCount(0);
  held[0]();
  await page.waitForTimeout(1000);
  await expect(page.getByRole('button', { name: 'Scan the code' })).toBeVisible();
  expect(await page.evaluate(() => localStorage.getItem('connection'))).toBeNull();
  // The same link is as good as before, and the answer to the first try does not end the second one.
  await tapAgain(page);
  await expect.poll(() => held.length).toBe(2);
  await expect(connecting(page)).toBeVisible();
  held[1]();
  await expect(page.getByTestId('project-row')).toHaveCount(2);
});

test('a phone that is connected keeps its Agenity when another code is cancelled or does not work', async ({ app, agenity }) => {
  const page = await app('/phone');
  const held: (() => void)[] = agenity.state.held = [];
  await page.evaluate((c) => { navigator.clipboard.readText = async () => c; }, CODE);
  await page.getByRole('button', { name: 'Paste the link' }).click();
  await expect.poll(() => held.length).toBe(1);
  await page.getByRole('button', { name: 'Cancel' }).click();
  held[0]();
  await page.waitForTimeout(500);
  expect(await page.evaluate(() => localStorage.getItem('connection'))).toBe('{"connected":"test"}');
  agenity.state.held = null; agenity.state.refuses = 'This code has been used already.';
  await page.getByRole('button', { name: 'Paste the link' }).click();
  await expect(page.getByRole('alert')).toHaveText(agenity.state.refuses);
  await page.getByRole('button', { name: 'Close' }).click();
  await expect(page.getByTestId('project-row')).toHaveCount(2);
});

const TAPPED = `/phone#${'A'.repeat(60)}`;
type Stage = { page: Page; agenity: { at: string; state: State; away(is: boolean): void } };
const ENDS: Record<string, (on: Stage) => Promise<void>> = {
  async 'refused'({ page, agenity }) {
    agenity.state.refuses = 'No.';
    await page.goto(agenity.at + TAPPED);
    await expect(page.getByRole('alert')).toHaveText('No.');
    agenity.state.refuses = '';
  },
  async 'no answer'({ page, agenity }) {
    agenity.state.held = [];
    await page.goto(agenity.at + TAPPED);
    await expect(connecting(page)).toBeVisible();
    agenity.away(true);
    await expect(page.getByRole('alert')).not.toBeEmpty();
    agenity.away(false);
  },
  async 'a wrong link'({ page, agenity }) {
    await page.goto(agenity.at + '/phone#abc');
    await expect(page.getByRole('alert')).toHaveText('This is not a code of Agenity.');
  },
  async 'cancelled'({ page, agenity }) {
    agenity.state.held = [];
    await page.goto(agenity.at + TAPPED);
    await page.getByRole('button', { name: 'Cancel' }).click();
  },
  async 'cancelled after the app was away'({ page, agenity }) {
    agenity.state.held = [];
    await page.goto(agenity.at + TAPPED);
    await expect(connecting(page)).toBeVisible();
    for (const is of ['hidden', 'visible']) await page.evaluate((is) => { Object.defineProperty(document, 'visibilityState', { value: is, configurable: true }); document.dispatchEvent(new Event('visibilitychange')); }, is);
    await expect(connecting(page)).toBeVisible();
    await page.getByRole('button', { name: 'Cancel' }).click();
  },
};
for (const [how, ended] of Object.entries(ENDS)) test(`one can go on after the connecting has ended: ${how}`, async ({ page, agenity }) => {
  await ended({ page, agenity });
  agenity.state.held = null;
  await goesOn(page);
});

test('before the phone is connected a link to another page leads to the first page', async ({ page, agenity }) => {
  await page.goto(`${agenity.at}/phone`);
  const first = page.getByRole('heading', { name: 'Your agents, wherever you are' });
  await expect(first).toBeVisible();
  await page.evaluate(() => { history.pushState({}, '', '/settings'); window.dispatchEvent(new PopStateEvent('popstate', { state: {} })); });
  await expect(page).toHaveURL(/\/phone$/);
  await expect(first).toBeVisible();
});

test('the agents: Agenity itself is the first, and one sees who works and what is new', async ({ app, agenity }) => {
  const page = await app();
  const rows = page.getByTestId('chat-row');
  await expect(rows).toHaveCount(4);
  await expect(rows.nth(0)).toContainText('Agenity');
  await expect(rows.nth(1)).toContainText('ada');
  await expect(rows.nth(1)).toHaveAccessibleName(/bookshop/);
  await expect(rows.nth(1)).toHaveAccessibleName(/1 new/);
  await expect(rows.nth(2)).toContainText('Works now · #6 Piece 6');
  agenity.answers('noor', 'The second sensor sends too.');
  await expect(rows.nth(3)).toContainText('The second sensor sends too.');
});

test('a conversation: who said what, and an answer comes in by itself', async ({ app, agenity }) => {
  const page = await app();
  await page.getByTestId('chat-row').nth(1).click();
  const messages = page.getByTestId('message');
  await expect(messages.filter({ hasText: 'Catalog' })).toBeVisible();
  await expect(page.getByText('Work goes on from the plan “Claude 2”.')).toBeVisible();
  await expect(page.getByText('**Catalog**')).toHaveCount(0);
  await expect.poll(() => agenity.state.read.ada, { message: 'it is marked as read' }).toBeTruthy();
  await page.getByTestId(box).fill('Show it at once, please.');
  const goes = page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith('/messages'));
  await page.getByRole('button', { name: 'Send' }).click();
  expect((await goes).postDataJSON(), 'the clock of the phone goes with it').toEqual({ body: 'Show it at once, please.', zone: 240, place: { place: 'agents', before: true } });
  await expect(messages.filter({ hasText: 'Show it at once, please.' })).toHaveCount(1);
  await expect(page.getByTestId(box)).toHaveValue('');
  agenity.answers('ada', 'It is shown at once now.');
  await expect(messages.filter({ hasText: 'It is shown at once now.' })).toBeVisible();
  await expect(messages.filter({ hasText: 'Show it at once, please.' })).toHaveCount(1);
});

test('an answer that comes into an open conversation is read, also when the list of chats comes after it', async ({ app, agenity }) => {
  const page = await app(), ada = agenity.state.chats.find((c) => c.name === 'ada');
  await page.getByTestId('chat-row').nth(1).click();
  await expect.poll(() => ada.unread).toBe(0);
  await page.route('**/api/v1/chats', async (route) => { const list = await route.fetch(); await new Promise((go) => setTimeout(go, 400)); await route.fulfill({ response: list }); });
  agenity.answers('ada', 'It is shown at once now.');
  await expect(page.getByTestId('message').filter({ hasText: 'It is shown at once now.' })).toBeVisible();
  await expect.poll(() => ada.unread, { message: 'Agenity knows that it is read' }).toBe(0);
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await page.goto(agenity.at + '/agents');
  await expect(page.getByTestId('chat-row').nth(1)).toContainText('It is shown at once now.');
  await expect(page.getByTestId('chat-row').nth(1)).not.toHaveAccessibleName(/new\./);
});

test('a question is answered with one tap', async ({ app, agenity }) => {
  const page = await app('/chat/ada');
  await page.getByRole('button', { name: 'Yes', exact: true }).click();
  await expect(page.getByTestId('message').filter({ hasText: 'Yes.' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Yes', exact: true })).toHaveCount(0);
  expect(agenity.state.said.ada.at(-1)).toMatchObject({ by_person: true, body: 'Yes.' });
});

test('Agenity hears which conversation is on the screen, and that nobody looks at it any more', async ({ app, agenity }) => {
  const page = await app('/chat/ada'), here = () => agenity.state.here.at(-1);
  await expect.poll(here).toBe('ada');
  const put = (is: string) => page.evaluate((is) => { Object.defineProperty(document, 'visibilityState', { value: is, configurable: true }); document.dispatchEvent(new Event('visibilitychange')); }, is);
  await put('hidden');
  await expect.poll(here).toBe('');
  await put('visible');
  await expect.poll(here).toBe('ada');
});

test('without the line one still reads, and what one writes goes out when it is back', async ({ app, agenity }) => {
  const page = await app('/chat/ada');
  await expect(page.getByTestId('message').filter({ hasText: 'Catalog' })).toBeVisible();
  await page.waitForTimeout(1300); // the phone notes what it knows
  agenity.away(true);
  await expect(page.getByRole('status').filter({ hasText: 'does not answer' })).toBeVisible();
  await page.getByTestId(box).fill('From the train');
  await page.getByRole('button', { name: 'Send' }).click();
  await expect(page.getByText('It waits for the line')).toBeVisible();
  agenity.away(false);
  await expect(page.getByText('It waits for the line')).toHaveCount(0, { timeout: 15_000 });
  await expect(page.getByTestId('message').filter({ hasText: 'From the train' })).toHaveCount(1);
  expect(agenity.state.said.ada.filter((m) => m.body === 'From the train')).toHaveLength(1);
});

test('at the next start the chats are there before Agenity has answered', async ({ app, agenity }) => {
  const page = await app('/chat/ada');
  await expect(page.getByTestId('message').filter({ hasText: 'Catalog' })).toBeVisible();
  await page.waitForTimeout(1300);
  agenity.away(true);
  await page.reload();
  await expect(page.getByTestId('message').filter({ hasText: 'Catalog' })).toBeVisible();
});

test('a message that Agenity refuses says why, and goes out again by hand', async ({ app, agenity }) => {
  const page = await app('/chat/ada');
  agenity.state.refuses = 'This message is too long.';
  await page.getByTestId(box).fill('Hello');
  await page.getByRole('button', { name: 'Send' }).click();
  await expect(page.getByText('Not sent. This message is too long.')).toBeVisible();
  agenity.state.refuses = '';
  await page.getByRole('button', { name: 'Send it again' }).click();
  await expect(page.getByText('Not sent.')).toHaveCount(0);
  expect(agenity.state.said.ada.filter((m) => m.body === 'Hello')).toHaveLength(1);
});

test('a project: how far it is, its tickets, who does what, and the way to its agents', async ({ app, agenity }) => {
  agenity.state.old = true; // a newer one says on State and Board how far it is
  const page = await app('/');
  await page.getByTestId('project-card').filter({ hasText: 'bookshop' }).click();
  await expect(page.getByText('A small shop for used books')).toBeVisible();
  await expect(page.getByText(/^23 of 40 points done$/).last()).toBeVisible();
  await expect(page.getByTestId('ticket')).toHaveCount(2); // those in work come first
  await page.getByRole('tab', { name: 'Done 8' }).click();
  await expect(page.getByTestId('ticket')).toHaveCount(6);
  await page.getByRole('button', { name: 'All 8' }).click();
  await expect(page.getByTestId('ticket')).toHaveCount(8);
  await expect(page.getByText('Kim does it, ada answers for it.')).toBeVisible();
  await expect(page.getByText('Ada does it, you answer for it, kim is asked.')).toBeVisible();
  await expect(page.getByText('Ada does it and answers for it, you are told.')).toBeVisible();
  await expect(page.getByText('$0.82')).toBeVisible();
  await expect(page.getByText(/^Kimi K2\.5( ·|$)/), 'what kim runs on, for a person').toBeVisible();
  await page.getByRole('button', { name: /Team room/ }).click();
  await expect(page.getByText('The search answers in 40 ms.')).toBeVisible();
  await expect(page.getByText('to kim')).toBeVisible();
});

test('the app asks once whether it tells what is new while it is closed', async ({ app, agenity, page }) => {
  await page.addInitScript(() => { if (!localStorage.getItem('begun')) { localStorage.setItem('begun', '1'); localStorage.setItem('liked', '{}'); } });
  await app('/inbox');
  const does = () => page.evaluate(() => (globalThis as any).closedTest), offer = page.getByTestId('offer');
  await expect(offer).toBeVisible();
  agenity.state.old = true;
  await offer.getByRole('button', { name: 'Yes, tell me' }).click();
  await expect(offer.getByRole('alert')).toContainText('older than 0.35');
  expect((await does()).on).toBeNull();
  agenity.state.old = false;
  await offer.getByRole('button', { name: 'Yes, tell me' }).click();
  await expect(offer).toHaveCount(0);
  expect(agenity.state.rings).toBe(true);
  expect(await does()).toMatchObject({ on: { quiet: false }, awake: true });
  await page.reload(); // it goes on after a start of the app
  await expect(page.getByTestId('in-row')).toHaveCount(3);
  await expect(offer).toHaveCount(0);
  expect((await does()).on).toEqual({ quiet: false });

  await page.goto(agenity.at + '/settings/tell');
  const turn = page.getByRole('switch', { name: 'Tell me while the app is closed' });
  await expect(turn).toBeChecked();
  await turn.click();
  await expect(turn).not.toBeChecked();
  await expect.poll(() => agenity.state.rings).toBe(false);
  expect((await does()).on).toBeNull();
  await page.evaluate(() => { (globalThis as any).closedTest.may = false; });
  await turn.click();
  await expect(page.getByText('under Apps, Agenity')).toBeVisible();
  await expect(turn).not.toBeChecked();
});

test.describe('aloud', () => {
  const says = (page: any, words: string) => page.evaluate((w: string) => (globalThis as any).phoneTest.heard(w, true), words);
  const said = (page: any) => page.evaluate(() => (globalThis as any).phoneTest.said as string[]);
  const ends = (page: any) => page.evaluate(() => (globalThis as any).phoneTest.ends());

  test('the wave speaks with Agenity itself, and whoever speaks into an answer ends it', async ({ app, agenity }) => {
    const page = await app();
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    expect(await said(page), 'what was there before is not read').toEqual([]);
    await says(page, 'How far is the shop?');
    await expect.poll(() => agenity.state.said.Agenity.at(-1).body).toBe('How far is the shop?');
    await expect(page.getByTestId('live-does')).toHaveText('Thinking');
    agenity.answers('Agenity', 'It is at 23 of 40 points. **Two** tickets are in work.');
    await expect.poll(() => said(page)).toEqual(['It is at 23 of 40 points.']);
    await expect(page.getByTestId('live-does')).toHaveText('Tap to interrupt');
    await ends(page);
    await expect.poll(() => said(page)).toEqual(['It is at 23 of 40 points.', 'Two tickets are in work.']);
    await says(page, 'Stop, that is enough');
    await expect(page.getByTestId('live-does')).not.toHaveText('Tap to interrupt');
    await expect.poll(() => agenity.state.said.Agenity.at(-1).body).toBe('Stop, that is enough');
    await page.getByRole('button', { name: 'End the conversation' }).click();
    await expect(page.getByTestId('chat-row').first()).toBeVisible();
    expect(await page.evaluate(() => !!(globalThis as any).phoneTest.heard), 'nobody listens any more').toBe(false);
  });

  test('Agenity connects with a lead, and one comes back', async ({ app, agenity }) => {
    const page = await app();
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    agenity.news('connect', { meta: { agent: 'ada' } });
    agenity.answers('Agenity', 'I connect you.');
    await expect.poll(() => said(page)).toEqual(['I connect you.']);
    await ends(page);
    await expect(page.getByRole('heading', { name: 'ada · bookshop' })).toBeVisible();
    await says(page, 'Hello Ada');
    await expect.poll(() => agenity.state.said.ada.at(-1).body).toBe('Hello Ada');
    await page.getByRole('button', { name: 'Back to Agenity' }).click();
    await expect(page.getByRole('heading', { name: 'Agenity' })).toBeVisible();
  });

  test('the microphone in a chat speaks with that agent', async ({ app, agenity }) => {
    const page = await app('/chat/ada');
    await page.getByRole('button', { name: 'Speak with your lead' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    await says(page, 'Go on');
    await expect.poll(() => agenity.state.said.ada.at(-1).body).toBe('Go on');
  });

  const made = (agenity: any) => agenity.state.made.map((m: any) => m.text);
  const played = (page: any) => page.evaluate(() => ((globalThis as any).phoneTest.played ?? []).map((p: any) => p.text) as string[]);

  test('the natural voice of Agenity reads by itself, and the next sentence is made while one is heard', async ({ app, agenity }) => {
    agenity.state.speech.speak = NATURAL;
    const page = await app();
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    agenity.answers('Agenity', 'It is at 23 of 40 points. **Two** tickets are in work. Kim takes the search.');
    await expect.poll(() => played(page)).toEqual(['It is at 23 of 40 points.']);
    await expect(page.getByTestId('live-does')).toHaveText('Tap to interrupt');
    await expect.poll(() => made(agenity)).toEqual(['It is at 23 of 40 points.', 'Two tickets are in work.']);
    expect(await page.evaluate(() => (globalThis as any).phoneTest.played[0]), 'the head is right, and one hears it well').toMatchObject({ whole: true, loud: true });
    // What comes in meanwhile is read after it.
    agenity.answers('Agenity', 'The basket is done.');
    await ends(page);
    await expect.poll(() => played(page)).toEqual(['It is at 23 of 40 points.', 'Two tickets are in work.']);
    await ends(page);
    await expect.poll(() => played(page)).toHaveLength(3);
    await ends(page);
    await expect.poll(async () => (await played(page)).at(-1)).toBe('The basket is done.');
    await says(page, 'Stop, that is enough');
    await expect(page.getByTestId('live-does')).not.toHaveText('Tap to interrupt');
    expect(await page.evaluate(() => (globalThis as any).phoneTest.speaks), 'whoever speaks into it ends it').toBe(false);
    expect(await said(page), 'the voice of the phone is not heard').toEqual([]);
  });

  for (const fails of ['busy', 'silent'] as const) test(`a sentence that the natural voice does not make is read by the phone: ${fails}`, async ({ app, agenity }) => {
    agenity.state.speech.speak = NATURAL;
    const page = await app();
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    agenity.answers('Agenity', 'It is at 23 of 40 points.');
    await expect.poll(() => played(page)).toEqual(['It is at 23 of 40 points.']);
    agenity.state.fails = fails;
    agenity.answers('Agenity', 'Two tickets are in work.');
    await ends(page);
    await expect.poll(() => said(page), { timeout: 12_000 }).toEqual(['Two tickets are in work.']);
    await expect(page.getByText('Agenity’s natural voice does not answer, so this phone speaks for now.')).toHaveCount(1);
    await expect(page.getByRole('alert'), 'nothing is wrong').toHaveCount(0);
    expect(made(agenity), 'it was asked once more').toEqual(['It is at 23 of 40 points.', 'Two tickets are in work.', 'Two tickets are in work.']);
    await ends(page);
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
  });

  test('the phone reads an answer to its end, and the next one begins with the natural voice again', async ({ app, agenity }) => {
    agenity.state.speech.speak = NATURAL;
    const page = await app(), line = page.getByText('so this phone speaks for now.');
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    agenity.state.fails = 'busy';
    agenity.answers('Agenity', 'It is at 23 of 40 points. Two tickets are in work.');
    await expect.poll(() => said(page)).toEqual(['It is at 23 of 40 points.']);
    agenity.state.fails = null;
    await ends(page);
    await expect.poll(() => said(page), { message: 'one answer has one voice' }).toEqual(['It is at 23 of 40 points.', 'Two tickets are in work.']);
    await expect(line).toHaveCount(1);
    agenity.answers('Agenity', 'The basket is done.');
    await ends(page);
    await expect.poll(() => played(page)).toEqual(['The basket is done.']);
    await expect(line).toHaveCount(0);
  });

  test('a sound that the phone does not play is played once more, and no line blames the service', async ({ app, agenity }) => {
    agenity.state.speech.speak = NATURAL;
    const page = await app(), mute = (sounds: number) => page.evaluate((n) => { (globalThis as any).phoneTest.mute = n; }, sounds);
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    await mute(1);
    agenity.answers('Agenity', 'It is at 23 of 40 points.');
    await expect.poll(() => played(page)).toEqual(['It is at 23 of 40 points.', 'It is at 23 of 40 points.']);
    await expect(page.getByTestId('live-does')).toHaveText('Tap to interrupt');
    await ends(page);
    expect(await said(page), 'the voice of the phone is not heard').toEqual([]);
    expect(made(agenity), 'the sound was there').toHaveLength(1);
    await mute(2);
    agenity.answers('Agenity', 'Two tickets are in work.');
    await expect.poll(() => said(page)).toEqual(['Two tickets are in work.']);
    await expect(page.getByText('so this phone speaks for now.')).toHaveCount(0);
    await ends(page);
    agenity.answers('Agenity', 'The basket is done.');
    await expect.poll(async () => (await played(page)).at(-1)).toBe('The basket is done.');
  });

  test('in a language that the natural voice does not speak the phone does', async ({ app, agenity, page }) => {
    agenity.state.speech.speak = NATURAL;
    await page.addInitScript(() => localStorage.setItem('liked', '{"tells":false,"language":"tr-TR"}'));
    await app();
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    agenity.answers('Agenity', 'İki bilet kaldı.');
    await expect.poll(() => said(page)).toEqual(['İki bilet kaldı.']);
    expect(agenity.state.asked).toContain('GET /api/v1/speech');
    expect(made(agenity)).toEqual([]);
    await expect(page.getByText('so this phone speaks')).toHaveCount(0);
  });

  const hears = (page: any, words: string, final = false) => page.evaluate(([w, f]: [string, boolean]) => (globalThis as any).phoneTest.heard(w, f), [words, final] as [string, boolean]);
  const sent = (agenity: any, to = 'Agenity') => agenity.state.said[to].filter((m: any) => m.by_person && m.id.startsWith('p')).map((m: any) => m.body);

  test('the words stand there while one speaks, and what Agenity has understood goes out', async ({ app, agenity }) => {
    agenity.state.speech.listen = NATURAL;
    let answer = (_text: string) => {};
    agenity.state.understands = [new Promise<string>((done) => { answer = done; }), 'And the garden?'];
    const page = await app(), live = page.getByTestId('live-heard');
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    await page.waitForTimeout(1500); // nobody speaks yet
    await hears(page, 'What does');
    await expect(live).toHaveText('What does');
    await expect(live, 'paler, because it is not sent yet').toHaveCSS('opacity', '0.65');
    await hears(page, 'What does the book chop need');
    await expect(live).toHaveText('What does the book chop need');
    await expect.poll(() => agenity.state.sounds).toHaveLength(1);
    const { language, before, kind, quiet, loud } = agenity.state.sounds[0];
    expect({ language, before, kind }).toEqual({ language: 'en', before: '', kind: 'audio/wav' });
    expect(quiet, 'the silence before the sentence is not sent').toBeLessThan(0.5);
    expect(loud, 'and the sentence is').toBeGreaterThan(0.5);
    expect(sent(agenity), 'nothing goes out before it is understood').toEqual([]);
    await expect(live).toHaveCSS('opacity', '0.65');

    // Who goes on meanwhile is heard, and it goes out in its order.
    await hears(page, 'and the garden');
    answer('What does the bookshop need?');
    await expect.poll(() => sent(agenity)).toEqual(['What does the bookshop need?', 'And the garden?']);
    expect(agenity.state.sounds[1].before, 'it helps to know what came before').toBe('What does the bookshop need?');
    await expect(live).toHaveText('And the garden?');
    await expect(live).toHaveCSS('opacity', '1');
    await page.getByRole('button', { name: 'End the conversation' }).click();
    await page.getByTestId('chat-row').first().click();
    await expect(page.getByLabel('You: What does the bookshop need?')).toHaveCount(1);
    await expect(page.getByLabel('You: What does the book chop need')).toHaveCount(0);
  });

  for (const fails of ['busy', 'silent', 'nothing'] as const) test(`what Agenity does not understand goes out as the phone has understood it: ${fails}`, async ({ app, agenity }) => {
    agenity.state.speech.listen = NATURAL;
    agenity.state.fails = fails === 'nothing' ? null : fails;
    const page = await app();
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    await says(page, 'How far is the shop?');
    await expect.poll(() => sent(agenity), { timeout: 12_000 }).toEqual(['How far is the shop?']);
    await expect(page.getByText('Agenity’s natural voice does not answer, so this phone listens for now.')).toHaveCount(fails === 'nothing' ? 0 : 1);
    await expect(page.getByRole('alert'), 'nothing is wrong').toHaveCount(0);
  });

  const BETTER = 'How far is the bookshop?', ITS = 'How far is the book chop';
  for (const [when, after, answer, stays] of [['at once', 0, BETTER, BETTER], ['after 3 seconds', 3, BETTER, BETTER], ['after 10 seconds', 10, BETTER, ITS],
    ['never', -1, '', ITS], ['with nothing', 0, '', ITS], ['with a mark', 0, '…', ITS], ['with a sign that nobody sees', 0, '\u200b', ITS]] as [string, number, string, string][]) {
    test(`the bubble is never empty while Agenity listens to the sound: it answers ${when}`, async ({ app, agenity }) => {
      agenity.state.speech.listen = NATURAL;
      let go = () => {};
      agenity.state.understands = [new Promise<string>((done) => { go = () => { if (after >= 0) setTimeout(() => done(answer), after * 1000); }; })];
      const page = await app();
      await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
      await expect(page.getByTestId('live-does')).toHaveText('Listening');
      await page.evaluate(() => { // each state of the bubble, null when it is not there
        const seen: (string | null)[] = (globalThis as any).bubble = [];
        const look = () => { const text = document.querySelector('[data-testid="live-heard"]')?.textContent ?? null; if (!seen.length || seen.at(-1) !== text) seen.push(text); };
        new MutationObserver(look).observe(document.body, { subtree: true, childList: true, characterData: true });
        look();
      });
      await hears(page, 'How far is');
      await expect(page.getByTestId('live-heard')).toHaveText('How far is');
      await hears(page, ITS);
      await expect.poll(() => agenity.state.sounds).toHaveLength(1);
      go();
      await expect.poll(() => sent(agenity), { timeout: 12_000 }).toEqual([stays]);
      if (after === 10) await page.waitForTimeout(6000); // the answer comes now, and nobody waits for it any more
      await expect(page.getByTestId('live-heard')).toHaveText(stays);
      expect(await page.evaluate(() => (globalThis as any).bubble)).toEqual([null, 'How far is', ITS, ...(stays === ITS ? [] : [stays])]);
      expect(sent(agenity)).toEqual([stays]);
    });
  }

  // An iPhone ends after six quiet seconds, also when somebody just begins to speak, and its recognizer begins anew.
  const MOMENTS: [string, number, number, boolean, number, number][] = [ // from when somebody speaks and for how long, whether what the phone heard before is there, and the seconds of voice that go out
    ['half a second before it', -500, 1100, true, 1.05, 1.2],
    ['just before it', -120, 900, true, 0.85, 1],
    ['just after it', 60, 900, true, 0.85, 1],
    ['a while after it', 1200, 900, true, 0.85, 1],
    ['before it, and the phone has lost that recording', -500, 1100, false, 0.55, 0.7],
  ];
  for (const [when, from, long, is, least, most] of MOMENTS) test(`no sound of a sentence is lost when the phone begins to listen anew: somebody speaks ${when}`, async ({ app, agenity }) => {
    agenity.state.speech.listen = NATURAL;
    agenity.state.understands = ['Hello, how far is the shop?'];
    const page = await app();
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    await page.waitForTimeout(1500);
    await page.evaluate(async ([from, long, is]: [number, number, boolean]) => {
      const t = (globalThis as any).phoneTest, wait = (ms: number) => new Promise((done) => { setTimeout(done, ms); });
      const anew = Date.now() + 700;
      t.voice.push([anew + from, anew + from + long]);
      await wait(anew - Date.now());
      t.records = is; t.over(); t.records = true;
      await wait(anew + from + long - Date.now());
      t.words('how far is the shop', false); // the words of the phone begin where it has begun anew
    }, [from, long, is] as [number, number, boolean]);
    await expect.poll(() => sent(agenity)).toEqual(['Hello, how far is the shop?']);
    expect(agenity.state.sounds).toHaveLength(1);
    const { loud, quiet } = agenity.state.sounds[0];
    expect(loud, 'all that was said, from its beginning').toBeGreaterThan(least);
    expect(loud).toBeLessThan(most);
    expect(quiet, 'and not the silence before it').toBeLessThan(0.5);
    await expect(page.getByText('got no recording')).toHaveCount(0);
  });

  // What somebody says, by the seconds: [when a word is known, the words so far] and [from, to] when they are loud. Then how many messages it
  // is, and how long after the last sound the last one goes out.
  const SPOKEN: [string, [number, string][], [number, number][], number, number, number, number][] = [
    ['the phone says the last words once more', [[0.5, 'Put it online'], [1.5, 'Put it online.'], [2.3, 'Put it online.']], [[0, 0.5]], 0.1, 1, 1.8, 2.3],
    ['a pause to think of one and a half seconds', [[0.5, 'Put it online'], [2.9, 'Put it online this afternoon']], [[0, 0.5], [2, 2.9]], 0.1, 1, 1.8, 2.3],
    ['who goes on just before the two seconds are over', [[0.5, 'Put it online'], [3.2, 'Put it online this afternoon']], [[0, 0.5], [2.3, 3.2]], 0.1, 1, 1.8, 2.3],
    ['a room that is never quiet', [[0.5, 'Put it online']], [[0, 0.5]], 0.6, 1, 2.8, 3.4],
    ['somebody who has said all', [[0.5, 'Put it online'], [3.6, 'Thank you']], [[0, 0.5], [3.2, 3.6]], 0.1, 2, 1.8, 2.3],
  ];
  for (const [who, words, loud, room, messages, least, most] of SPOKEN) test(`a sentence goes out when it was all, and not in a pause: ${who}`, async ({ app, agenity }) => {
    agenity.state.speech.listen = NATURAL; // it finds nothing, so the words of the phone go out
    const page = await app();
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    const from = await page.evaluate(async ([words, loud, room]: [[number, string][], [number, number][], number]) => {
      const t = (globalThis as any).phoneTest, from = Date.now() + 100;
      t.room = room;
      t.voice.push(...loud.map(([a, b]) => [from + a * 1000, from + b * 1000]));
      for (const [at, w] of words) { await new Promise((done) => { setTimeout(done, from + at * 1000 - Date.now()); }); t.words(w, false); }
      return from;
    }, [words, loud, room] as [[number, string][], [number, number][], number]);
    await page.waitForTimeout(3800);
    expect(sent(agenity)).toHaveLength(messages);
    expect(agenity.state.sounds).toHaveLength(messages);
    const after = (agenity.state.sounds.at(-1)!.at - from) / 1000 - loud.at(-1)![1];
    expect(after, 'seconds after the last sound').toBeGreaterThan(least);
    expect(after).toBeLessThan(most);
  });

  test('a phone that keeps no recording says that it has listened itself', async ({ app, agenity }) => {
    agenity.state.speech.listen = NATURAL;
    const page = await app();
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    await page.evaluate(() => { (globalThis as any).phoneTest.records = false; });
    await says(page, 'How far is the shop?');
    await expect.poll(() => sent(agenity)).toEqual(['How far is the shop?']);
    await expect(page.getByText('Agenity’s natural voice got no recording of that, so this phone listened.')).toBeVisible();
    expect(agenity.state.sounds).toEqual([]);
  });

  test('a phone that begins its words anew after a pause loses none of them', async ({ app, agenity }) => {
    const page = await app();
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    await hears(page, 'I want tea', true);
    await hears(page, 'I want tea.', true); // the same once more
    await hears(page, 'and');
    await hears(page, 'and milk');
    await expect(page.getByTestId('live-heard')).toHaveText('I want tea. and milk');
    await expect.poll(() => sent(agenity)).toEqual(['I want tea. and milk']);
  });

  test('who ends it in the middle of a sentence has said it, and who turns the microphone off has not', async ({ app, agenity }) => {
    agenity.state.speech.listen = NATURAL;
    agenity.state.understands = ['Tell Ada that I like it.'];
    const page = await app();
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    await hears(page, 'Delete');
    await page.getByRole('button', { name: 'Mute the microphone' }).click();
    await expect(page.getByText('What you had begun to say was not sent. It stands in the chat.')).toBeVisible();
    await page.getByRole('button', { name: 'Unmute the microphone' }).click();
    await expect.poll(() => page.evaluate(() => !!(globalThis as any).phoneTest.heard)).toBe(true);
    await hears(page, 'Tell Ada I like it');
    await page.getByRole('button', { name: 'End the conversation' }).click();
    await expect.poll(() => sent(agenity)).toEqual(['Tell Ada that I like it.']);
    await page.getByTestId('chat-row').first().click();
    await expect(page.getByText('Not sent. You turned the microphone off while you spoke.')).toBeVisible();
    await page.getByRole('button', { name: 'Send it again' }).click();
    await expect.poll(() => sent(agenity)).toEqual(['Tell Ada that I like it.', 'Delete']);
  });

  test('a sentence begins where somebody begins to speak, not where the phone began to listen', () => {
    const rate = 16000, quiet = (s: number) => Array.from({ length: s * rate }, (_, i) => Math.sin(i) * 30), loud = (s: number, most = 9000) => Array.from({ length: s * rate }, (_, i) => Math.sin(i / 7) * most);
    const at = (parts: number[][], known: number) => beginning(Int16Array.from(parts.flat()), rate, known * rate) / rate;
    expect(at([quiet(20), loud(3), quiet(1)], 21), 'after a long silence').toBeCloseTo(19.6, 0);
    expect(at([quiet(5), loud(0.4), quiet(1.4)], 6.4), 'one short word, known a second later').toBeCloseTo(4.6, 0);
    expect(at([loud(2), quiet(1)], 0.7), 'at once').toBe(0);
    expect(at([loud(6, 900), loud(2)], 7), 'what is left of the voice of Agenity is no person').toBeCloseTo(5.6, 0);
    expect(at([quiet(1), loud(1), quiet(0.3), loud(2)], 2.9), 'a short pause belongs to it').toBeCloseTo(0.6, 0);
    expect(at([quiet(3)], 2), 'nobody is loud').toBe(0);
  });

  test('a conversation that begins on another device ends this one, and a tap brings it back', async ({ app, agenity }) => {
    const page = await app(), quiet = page.getByText('You speak on another device now, so this one is quiet.');
    const listens = () => page.evaluate(() => !!(globalThis as any).phoneTest.heard);
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect.poll(() => agenity.state.talks).toBe(1);
    // Agenity connects them with somebody: that is the same conversation.
    agenity.news('connect', { meta: { agent: 'ada' } });
    agenity.answers('Agenity', 'I connect you.');
    await expect.poll(() => said(page)).toEqual(['I connect you.']);
    await ends(page);
    await expect(page.getByRole('heading', { name: 'ada · bookshop' })).toBeVisible();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    expect(agenity.state.talks).toBe(1);

    agenity.state.talks = 2;
    agenity.news();
    await expect(quiet).toBeVisible();
    await expect.poll(listens, { message: 'nobody listens here any more' }).toBe(false);
    agenity.answers('ada', 'The other device reads this.');
    await page.waitForTimeout(700);
    expect(await said(page)).toEqual(['I connect you.']);

    await page.getByRole('button', { name: 'Listen again' }).click();
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    await expect(quiet).toBeHidden();
    await expect.poll(() => agenity.state.talks, { message: 'now the other device gives way' }).toBe(3);
    await expect.poll(listens).toBe(true);
    await page.getByRole('button', { name: 'End the conversation' }).click();

    // An older Agenity does not know this, and nothing ends.
    agenity.state.old = true;
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect.poll(() => agenity.state.asked.filter((a) => a === 'POST /api/v1/speech/begin').length).toBe(3);
    agenity.news();
    await page.waitForTimeout(700);
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
  });

  // Android shows its question over the app, and the app is in the background as long as it stands there.
  test('the question of the phone for the microphone does not end it, going away does', async ({ app }) => {
    const page = await app();
    await page.evaluate(() => { (globalThis as any).phoneTest.unseen = false; });
    await expect(page.getByTestId('chat-row').first()).toBeVisible();
    const shows = (is: string) => page.evaluate((v: string) => {
      Object.defineProperty(document, 'visibilityState', { value: v, configurable: true });
      document.dispatchEvent(new Event('visibilitychange'));
    }, is);
    await page.evaluate(() => { const t = (globalThis as any).phoneTest; t.allowed = new Promise((yes) => { t.answer = yes; }); });
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByTestId('live-does')).toBeVisible();
    await shows('hidden');
    await page.evaluate(() => (globalThis as any).phoneTest.answer(true));
    await shows('visible');
    await expect(page.getByTestId('live-does')).toHaveText('Listening');
    await expect.poll(() => page.evaluate(() => !!(globalThis as any).phoneTest.heard)).toBe(true);
    await shows('hidden');
    await expect(page.getByTestId('live-does')).toBeHidden();
    expect(await page.evaluate(() => !!(globalThis as any).phoneTest.heard), 'nobody listens any more').toBe(false);
  });

});

test('the settings: language, speed, and out again', async ({ app }) => {
  const page = await app('/settings/speech');
  await page.getByRole('button', { name: /^Language/ }).click();
  await expect(page.getByRole('radio', { name: /Deutsch \(Deutschland\)\s*German \(Germany\)/ })).toBeVisible();
  await page.getByRole('radio', { name: /Türkçe/ }).click();
  await expect(page.getByRole('button', { name: /^Language.*Türkçe/ })).toBeVisible();
  await page.getByRole('radio', { name: 'Fast' }).click();
  await expect(page.getByRole('radio', { name: 'Fast' })).toBeChecked();
  await app('/settings');
  await expect(page.getByText('Connected')).toBeVisible();
  await page.evaluate(() => localStorage.setItem('left', '1'));
  await page.getByRole('button', { name: 'Disconnect this phone' }).click();
  await expect(page.getByRole('heading', { name: 'Your agents, wherever you are' })).toBeVisible();
  expect(await page.evaluate(() => Object.keys(localStorage).filter((k) => k === 'connection' || k.startsWith('last')))).toEqual([]);
});

test('the settings say who speaks, and offer the voices of who does', async ({ app, agenity }) => {
  const page = await app('/settings/speech');
  await expect(page.getByText('The voice of this phone')).toBeVisible();
  await expect(page.getByText('This phone', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: /^Voice/ }).click();
  await expect(page.getByRole('radio', { name: /Anna/ })).toBeVisible();

  agenity.state.speech.speak = agenity.state.speech.listen = NATURAL;
  await app('/settings/speech');
  await expect(page.getByText('Agenity’s natural voice')).toHaveCount(2);
  await page.getByRole('button', { name: /^Voice\s*Savannah/ }).click();
  await expect(page.getByRole('radio', { name: 'Savannah' })).toBeChecked();
  await expect(page.getByRole('radio', { name: /Anna/ }), 'the phone does not speak').toHaveCount(0);
  await page.getByRole('radio', { name: 'Wyatt' }).click();
  await expect(page.getByRole('button', { name: /^Voice\s*Wyatt/ })).toBeVisible();
  await expect.poll(() => agenity.state.made, 'one hears how it sounds').toEqual([{ text: 'Hello, this is how I sound.', voice: 'wyatt' }]);
});

for (const width of [320, 390]) {
  test(`nothing is wider than a phone of ${width}`, async ({ app, agenity, page }) => {
    agenity.state.memory = memoryOf(); agenity.state.sheets = { 2: sheetOf() };
    await page.setViewportSize({ width, height: 700 });
    for (const path of ['/agents', '/chat/ada', '/chat/Agenity', '/', '/state', '/inbox', '/inbox/q1', '/filter', '/whom', '/more', '/settings', '/settings/speech', '/settings/tell', '/settings/look', '/board', '/library', '/library?whose=mine', '/sentence', '/ticket?team=bookshop&number=2', '/source?team=bookshop&id=ticket:12%23comment-20270105T141502', '/project/bookshop', '/room/bookshop', '/settings']) {
      await app(path);
      await page.waitForTimeout(400);
      expect(await page.evaluate(() => document.documentElement.scrollWidth), path).toBeLessThanOrEqual(width);
    }
  });
}
