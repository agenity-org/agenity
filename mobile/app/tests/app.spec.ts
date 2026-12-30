import { expect, test } from './agenity';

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
  await expect(page.getByTestId('chat-row').first()).toContainText('Agenity');
  expect(agenity.state.named).not.toBe('');
  await page.reload(); // it stays connected
  await expect(page.getByTestId('chat-row')).toHaveCount(4);
});

test('a code that does not work any more says why, and one can try again', async ({ page, agenity }) => {
  agenity.state.refuses = 'This code is not valid any more. Make a new one on the page.';
  await page.goto(`${agenity.at}/phone#${'A'.repeat(60)}`); // the link was tapped on the phone
  await expect(page.getByRole('alert')).toHaveText(agenity.state.refuses);
  await expect(page.getByRole('button', { name: 'Scan the code' })).toBeVisible();
});

test('the chats: Agenity itself is the first, and one sees who works and what is new', async ({ app, agenity }) => {
  const page = await app();
  const rows = page.getByTestId('chat-row');
  await expect(rows).toHaveCount(4);
  await expect(rows.nth(0)).toContainText('Agenity');
  await expect(rows.nth(1)).toContainText('Tech Lead');
  await expect(rows.nth(1)).toContainText('bookshop');
  await expect(rows.nth(1)).toHaveAccessibleName(/1 new/);
  await expect(rows.nth(2)).toContainText('Working on it…');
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
  await page.getByRole('button', { name: 'Send' }).click();
  await expect(messages.filter({ hasText: 'Show it at once, please.' })).toHaveCount(1);
  await expect(page.getByTestId(box)).toHaveValue('');
  agenity.answers('ada', 'It is shown at once now.');
  await expect(messages.filter({ hasText: 'It is shown at once now.' })).toBeVisible();
  await expect(messages.filter({ hasText: 'Show it at once, please.' })).toHaveCount(1);
});

test('a question is answered with one tap', async ({ app, agenity }) => {
  const page = await app('/chat/ada');
  await page.getByRole('button', { name: 'Yes', exact: true }).click();
  await expect(page.getByTestId('message').filter({ hasText: 'Yes.' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Yes', exact: true })).toHaveCount(0);
  expect(agenity.state.said.ada.at(-1)).toMatchObject({ by_person: true, body: 'Yes.' });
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

test('a project: how far it is, its tickets, who does what, and the way to its agents', async ({ app }) => {
  const page = await app('/projects');
  await page.getByTestId('project-card').filter({ hasText: 'bookshop' }).click();
  await expect(page.getByText('A small shop for used books')).toBeVisible();
  await expect(page.getByText(/^23 of 40 points done$/)).toBeVisible();
  await expect(page.getByTestId('ticket')).toHaveCount(2); // those in work come first
  await page.getByRole('tab', { name: 'Done 8' }).click();
  await expect(page.getByTestId('ticket')).toHaveCount(6);
  await page.getByRole('button', { name: 'All 8' }).click();
  await expect(page.getByTestId('ticket')).toHaveCount(8);
  await expect(page.getByText('Kim does it, the Tech Lead has the last word.')).toBeVisible();
  await expect(page.getByText('The Tech Lead does it, you have the last word, asked before: kim.')).toBeVisible();
  await expect(page.getByText('The Tech Lead does it and has the last word, told afterwards: you.')).toBeVisible();
  await expect(page.getByText('$0.82')).toBeVisible();
  await page.getByRole('button', { name: /Team room/ }).click();
  await expect(page.getByText('The search answers in 40 ms.')).toBeVisible();
  await expect(page.getByText('to kim')).toBeVisible();
});

test('the app asks once whether it tells what is new while it is closed', async ({ app, agenity, page }) => {
  await page.addInitScript(() => { if (!localStorage.getItem('begun')) { localStorage.setItem('begun', '1'); localStorage.setItem('liked', '{}'); } });
  await app();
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
  await expect(page.getByTestId('chat-row')).toHaveCount(4);
  await expect(offer).toHaveCount(0);
  expect((await does()).on).toEqual({ quiet: false });

  await page.goto(agenity.at + '/settings');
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
    await expect(page.getByRole('heading', { name: 'Tech Lead · bookshop' })).toBeVisible();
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

  // Android shows its question over the app, and the app is in the background as long as it stands there.
  test('the question of the phone for the microphone does not end it, going away does', async ({ app }) => {
    const page = await app();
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

  test('without the microphone it says what to do', async ({ app }) => {
    const page = await app();
    await expect(page.getByTestId('chat-row').first()).toBeVisible();
    await page.evaluate(() => { (globalThis as any).phoneTest.allowed = false; });
    await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
    await expect(page.getByRole('alert')).toContainText('Allow it in the settings of the phone');
  });
});

test('the settings: language, speed, and out again', async ({ app }) => {
  const page = await app('/settings');
  await expect(page.getByText('Connected')).toBeVisible();
  await page.getByRole('button', { name: /^Language/ }).click();
  await expect(page.getByRole('radio', { name: /Deutsch \(Deutschland\)\s*German \(Germany\)/ })).toBeVisible();
  await page.getByRole('radio', { name: /Türkçe/ }).click();
  await expect(page.getByRole('button', { name: /^Language.*Türkçe/ })).toBeVisible();
  await page.getByRole('radio', { name: 'Fast' }).click();
  await expect(page.getByRole('radio', { name: 'Fast' })).toBeChecked();
  await page.evaluate(() => localStorage.setItem('left', '1'));
  await page.getByRole('button', { name: 'Disconnect this phone' }).click();
  await expect(page.getByRole('heading', { name: 'Your agents, wherever you are' })).toBeVisible();
  expect(await page.evaluate(() => [localStorage.getItem('connection'), localStorage.getItem('last')])).toEqual([null, null]);
});

for (const width of [320, 390]) {
  test(`nothing is wider than a phone of ${width}`, async ({ app, page }) => {
    await page.setViewportSize({ width, height: 700 });
    for (const path of ['/chats', '/chat/ada', '/chat/Agenity', '/projects', '/project/bookshop', '/room/bookshop', '/settings']) {
      await app(path);
      await page.waitForTimeout(400);
      expect(await page.evaluate(() => document.documentElement.scrollWidth), path).toBeLessThanOrEqual(width);
    }
  });
}
