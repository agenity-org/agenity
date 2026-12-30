// When the phone does not listen: each cause has its own words and the way out that helps, and what passes by itself is tried
// again without a word (docs/adr/0038). The names of the errors and the sentences are those of the recognizer's library.
import type { Page } from '@playwright/test';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { lackOf, THEIRS } from '../src/voice/lack';
import { expect, test } from './agenity';

const GONE: [string, string] = ['service-not-allowed', 'Recognizer is unavailable'], OFF: [string, string] = ['service-not-allowed', THEIRS.dictation];
const lacks = (page: Page, what: [string, string] | null) => page.evaluate((w) => { (globalThis as any).phoneTest.lacks = w ?? undefined; }, what);
const tries = (page: Page) => page.evaluate(() => (globalThis as any).phoneTest.tries as number[]);
const network = (page: Page, is: boolean) => page.evaluate((is) => { Object.defineProperty(navigator, 'onLine', { value: is, configurable: true }); dispatchEvent(new Event(is ? 'online' : 'offline')); return Date.now(); }, is);
const shows = (page: Page, is: 'hidden' | 'visible') => page.evaluate((v) => { Object.defineProperty(document, 'visibilityState', { value: v, configurable: true }); document.dispatchEvent(new Event('visibilitychange')); }, is);
const does = (page: Page) => page.getByTestId('live-does');
async function begins(page: Page, what: [string, string] | null, online = true) {
  await expect(page.getByTestId('chat-row').first()).toBeVisible();
  await lacks(page, what);
  if (!online) await network(page, false);
  await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
}

test('the sentences by which we tell the causes apart stand in the library as it is installed', () => {
  const root = join(__dirname, '../node_modules/expo-speech-recognition');
  const read = (folder: string) => (readdirSync(join(root, folder), { recursive: true }) as string[]).filter((f) => /\.(swift|kt)$/.test(f)).map((f) => readFileSync(join(root, folder, f), 'utf8')).join('\n');
  const ios = read('ios'), android = read('android');
  expect(ios).toContain(THEIRS.dictation);
  expect(ios, 'and the one for a moment is another one').toContain(GONE[1]);
  expect(android).toContain(THEIRS.rights);
  for (const sentence of THEIRS.microphone) expect(ios + android, sentence).toContain(sentence);
});

test('what the recognizers say is one of six things, or nothing', () => {
  const all: [string, string, boolean, ReturnType<typeof lackOf>][] = [
    ['not-allowed', '', true, 'forbidden'], ['service-not-allowed', THEIRS.rights, true, 'forbidden'], [...OFF, true, 'dictation'], [...OFF, false, 'dictation'], [...GONE, true, 'moment'], [...GONE, false, 'offline'],
    ['language-not-supported', '', true, 'language'], ['network', 'The process of the phone', true, 'moment'], ['network', '', false, 'offline'], ['interrupted', '', true, 'microphone'], ['audio-capture', THEIRS.microphone[0], true, 'microphone'],
    ['audio-capture', 'Something new', true, 'moment'], ['busy', '', true, 'moment'], ['too-many-requests', '', true, 'moment'], ['unknown', '', true, 'moment'],
    ['no-speech', '', true, null], ['speech-timeout', '', true, null], ['aborted', '', true, null], ['client', '', true, null],
  ];
  for (const [error, message, online, is] of all) expect(lackOf(error, message, online), `${error} ${message} ${online}`).toBe(is);
});

test('a recognizer that is not available for a moment is tried again without a word, and then it listens', async ({ app }) => {
  const page = await app();
  await begins(page, GONE);
  await expect(does(page)).toHaveText('One moment …');
  await expect.poll(async () => (await tries(page)).length, { message: 'it tries again by itself' }).toBe(3);
  expect(await page.getByRole('alert').count(), 'nobody is told of it').toBe(0);
  await expect(page.getByText(/dictation|cannot turn/i)).toHaveCount(0);
  await lacks(page, null);
  await expect(does(page), 'and nobody has tapped').toHaveText('Listening', { timeout: 4000 });
  const at = await tries(page), waited = at.slice(1).map((t, i) => t - at[i]);
  expect(waited[1], 'each time it waits longer').toBeGreaterThan(waited[0] * 1.5);
  await page.evaluate(() => (globalThis as any).phoneTest.heard('How far is the shop?', true));
  await expect(page.getByTestId('live-heard')).toHaveText('How far is the shop?');
});

test('when it lasts the app says so, goes on trying, and offers to write', async ({ app }) => {
  const page = await app();
  await begins(page, GONE);
  const says = page.getByText('This phone cannot turn speech into text right now');
  await page.waitForTimeout(3500);
  await expect(says).toHaveCount(0);
  await expect(says).toBeVisible({ timeout: 4500 });
  await expect(page.getByText(/dictation|in its settings/i), 'they have nothing to do with it').toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Open the settings' })).toHaveCount(0);
  const before = (await tries(page)).length;
  await expect.poll(async () => (await tries(page)).length, { timeout: 7000 }).toBeGreaterThan(before);
  await expect(says, 'the words do not blink at each try').toBeVisible();
  await page.getByRole('button', { name: 'Write instead' }).click();
  await expect(page).toHaveURL(/\/chat\/Agenity$/);
  const after = (await tries(page)).length;
  await page.waitForTimeout(5500);
  expect((await tries(page)).length, 'the microphone is left alone now').toBe(after);
});

test('dictation that is off: the way there, and it goes on when the person comes back', async ({ app }) => {
  const page = await app();
  await begins(page, OFF);
  const alert = page.getByRole('alert');
  await expect(alert).toContainText('Dictation is switched off');
  await expect(does(page), 'a tap on the wave does not help here').toHaveText('Not listening');
  await expect(alert).toContainText('Open Settings, then General, then Keyboard, and switch on “Enable Dictation”.');
  await page.waitForTimeout(1500);
  expect((await tries(page)).length, 'trying again would not help').toBe(1);
  await shows(page, 'hidden');
  await lacks(page, null);
  await page.waitForTimeout(300);
  expect((await tries(page)).length, 'nobody listens while the app is away').toBe(1);
  await shows(page, 'visible');
  await expect(does(page)).toHaveText('Listening');
  await expect(alert).toHaveCount(0);
});

test('not allowed: it names the two switches, and opens the settings of the app', async ({ app }) => {
  const page = await app();
  await expect(page.getByTestId('chat-row').first()).toBeVisible();
  await page.evaluate(() => { (globalThis as any).phoneTest.allowed = false; });
  await page.getByRole('button', { name: 'Talk with Agenity live' }).click();
  const alert = page.getByRole('alert');
  await expect(alert).toContainText('Agenity may not listen');
  await expect(alert).toContainText('Microphone and Speech Recognition');
  await expect(alert.getByRole('button', { name: 'Open the settings' })).toBeVisible();
  await expect(page.getByText(/dictation/i)).toHaveCount(0);
  await shows(page, 'hidden');
  await shows(page, 'visible');
  await expect(does(page)).toHaveText('Listening');
});

test('without a network it says so at once, and goes on the moment it is back', async ({ app }) => {
  const page = await app();
  await begins(page, ['network', 'No connection'], false);
  await expect(page.getByText('This phone has no network')).toBeVisible({ timeout: 1500 });
  await expect(page.getByRole('alert')).toHaveCount(0);
  await expect.poll(async () => (await tries(page)).length, { timeout: 9000 }).toBe(5); // from now on it tries every five seconds
  await lacks(page, null);
  const back = await network(page, true);
  await expect(does(page)).toHaveText('Listening');
  expect((await tries(page)).at(-1)! - back, 'it has not waited for its next turn').toBeLessThan(500);
  await expect(page.getByText('This phone has no network')).toHaveCount(0);
});

test('a language that the phone does not understand leads to the others', async ({ app }) => {
  const page = await app();
  await begins(page, ['language-not-supported', '']);
  await expect(page.getByRole('alert')).toContainText('This phone does not understand British English');
  await page.getByRole('button', { name: 'Choose a language' }).click();
  await expect(page.getByRole('radio', { name: /Deutsch/ }).first()).toBeVisible();
});

test('a muted microphone is not tried, its trouble is gone, and while Agenity speaks nobody reads that it is off', async ({ app, agenity }) => {
  const page = await app();
  await begins(page, OFF);
  await expect(page.getByRole('alert')).toBeVisible();
  await page.getByRole('button', { name: 'Mute the microphone' }).click();
  await expect(page.getByRole('alert')).toHaveCount(0);
  await expect(does(page)).toHaveText('Your microphone is off');
  agenity.answers('Agenity', 'It is at 23 of 40 points.');
  await expect(does(page)).toHaveText('Tap to interrupt');
});
