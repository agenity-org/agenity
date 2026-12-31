// State answers what a person asks of a project. The project is the one with which the page is tested (web/tests/questions.spec.ts),
// at its own time, and its numbers were counted by hand there.
import type { Page } from '@playwright/test';
import homeWords from '../../../web/src/words/home.js';
import words from '../../../web/src/words/state.js';
import { expect, test } from './agenity';
import { countedOf, openOf, time } from './projects';

const q = (page: Page, id: string) => page.getByTestId(`q-${id}`);
const titles = (page: Page) => page.getByTestId('questions').getByRole('heading');
const rows = (page: Page, id: string, name: RegExp | string) => q(page, id).getByRole('list', { name }).getByRole('listitem');

test('each question has its answer, and its numbers are those of the example', async ({ app, agenity, page }) => {
  const { answer, now } = countedOf('shop');
  agenity.state.courses.bookshop = answer;
  agenity.state.waited = { open: 1, days: ['13', '14', '15', '16', '17', '18', '19'].map((d, i) => ({ day: `2027-01-${d}`, asked: i === 5 ? 2 : 0, hours: i === 5 ? 3 : i === 6 ? 1.5 : 0 })) };
  await page.clock.setFixedTime(now);
  await app('/state');
  await expect(titles(page)).toHaveText([words.daily, words.still, words.good, words.costs, words.forMe, words.pile, words.whoDid, words.howLong]); // all is proven, so there is no date
  await expect(q(page, 'daily')).toContainText('34 points proven in 10 days.');
  await expect(rows(page, 'daily', /each day/)).toHaveCount(10);
  await expect(q(page, 'daily').getByRole('listitem', { name: /came back on/ }), 'a day on which more came back than was proven').toHaveCount(answer.days.filter((d: any, i: number) => d.proven < (answer.days[i - 1]?.proven ?? 0)).length);
  await expect(q(page, 'still')).toContainText('Nothing is in work.');
  await expect(q(page, 'good')).toContainText('8 of 11 proven tickets were right at the first try. Each square is one of them, and a hollow one came back.');
  await expect(rows(page, 'good', /The proven tickets/)).toHaveCount(11);
  await expect(q(page, 'good').getByRole('button', { name: /came back/ })).toHaveCount(3);
  await expect(q(page, 'good')).toContainText('9 of 13 were right at the first try. Where a check stopped a push:');
  await expect(rows(page, 'good', /each step/)).toHaveText([/Check\s*2/, /Walk\s*2/]);
  await expect(q(page, 'cost')).toContainText('A proven point took 333 thousand tokens. That is counted from 30 of 34 points, because of the others nobody knows it.');
  await expect(rows(page, 'cost', /by the model/)).toHaveText([/GLM 5.2\s*200 thousand\s*12 points/, /Opus 5.5\s*343 thousand\s*7 points/, /Kimi K2.5\s*367 thousand\s*6 points/, /Several models together\s*600 thousand\s*5 points/]);
  await expect(q(page, 'cost')).toContainText('In all it took 10.4 million tokens. Of these, 360 thousand into planning and talking. Of 100 tokens, 80 were only read again');
  await expect(rows(page, 'cost', /used for/)).toHaveText([/Building\s*7 million/, /Repairing\s*3 million/, /Planning and talking\s*360 thousand/]);
  await expect(q(page, 'me')).toContainText(`One question waits for you. ${homeWords.waited(7, 2, 4.5)}`);
  await expect(rows(page, 'me', words.waitedLabel).nth(5)).toHaveText(/Mon 18\s*3 hours/);
  await expect(q(page, 'pile')).toContainText('Nothing is begun and not proven.');
  await expect(rows(page, 'pile', /stands where/)).toHaveText(['Proven 34', 'Waits for proof 0', 'In work 0', 'Not begun 0']);
  await expect(q(page, 'who')).toContainText('A ticket went over to another agent once, because a subscription was used up.');
  await expect(q(page, 'long')).toContainText('counted from all 11 proven tickets.');
  await expect(rows(page, 'long', /took how long/)).toHaveText([/Up to 1 hour\s*1/, /1 to 4 hours\s*1/, /4 to 8 hours\s*1/, /8 to 24 hours\s*0/, /1 to 2 days\s*5/, /2 to 3 days\s*2/, /3 to 7 days\s*1/]);
  await expect(q(page, 'long')).toContainText('Bigger tickets take longer here');
  await expect(rows(page, 'long', /each size/)).toHaveText([/2 points\s*25 hours\s*3 tickets/, /5 points\s*2 days\s*4 tickets/]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth), 'nothing is wider than the phone').toBeLessThanOrEqual(await page.evaluate(() => innerWidth));

  await q(page, 'good').getByRole('button').first().click(); // each leads to its ticket
  await expect(page.getByRole('dialog', { name: 'Piece 3' })).toBeVisible();
});

test('a ticket in work on which nobody works stands above everything, and what waits for the person is red', async ({ app, agenity, page }) => {
  const then = Date.UTC(2027, 0, 16, 14), { answer } = countedOf('shop', then); // more than one ticket is begun
  const stands = (alone: object[]) => { agenity.state.courses.bookshop = { ...answer, alone }; };
  await page.clock.setFixedTime(then);
  stands([]);
  await app('/state');
  await expect(titles(page).first(), 'an agent works on each').toHaveText(words.daily);
  const all = q(page, 'still').getByRole('listitem'), oldest = (await all.first().innerText()).split('\n')[0], last = +/Piece (\d+)/.exec(await all.last().innerText())![1];
  expect(await all.count()).toBeGreaterThan(1);
  stands([{ ticket: last, who: 'ada', why: 'waits', since: new Date(then - 3 * 3_600_000).toISOString(), needs: true }]);
  agenity.news('course');
  await expect(titles(page).first()).toHaveText(words.still);
  await expect(q(page, 'still')).toContainText('Nobody works on 1 ticket that is in work.');
  const row = all.first(), colour = () => row.getByTestId('bar').locator('div').first().evaluate((e) => getComputedStyle(e).backgroundColor);
  await expect(row, 'it stands above an older one').toContainText(`Piece ${last}`);
  await expect(all.nth(1)).toContainText(oldest);
  await expect(row).toContainText('ada asked you 3 hours ago and waits for your answer.');
  await expect(row.getByRole('button', { name: 'Show ada' })).toHaveCount(0); // the question is the way to it
  const red = await colour();
  stands([{ ticket: last, who: 'ada', why: 'stopped' }]);
  agenity.news('course');
  await expect(row).toContainText('ada is stopped.');
  expect(await colour(), 'red is only what needs the person').not.toBe(red);
  await row.getByRole('button', { name: 'Show ada' }).click();
  await expect(page).toHaveURL(/chat\/ada/);
});

test('a year has a column for each day too, and nothing is lost in the gaps', async ({ app, agenity, page }) => {
  const { answer, now } = countedOf('year');
  agenity.state.courses.bookshop = answer;
  await page.clock.setFixedTime(now);
  await app('/state');
  const days = rows(page, 'daily', /each day/);
  await expect(days).toHaveCount(answer.days.length);
  const wide = await days.evaluateAll((all) => all.map((e) => e.firstElementChild?.getBoundingClientRect().width ?? null).filter((w) => w !== null));
  expect(wide.length).toBeGreaterThan(5);
  expect(Math.min(...wide)).toBeGreaterThan(1);
});

test('an agent opens and names its tickets, each of which leads to it', async ({ app, agenity, page }) => {
  const { answer, now } = countedOf('shop');
  agenity.state.courses.bookshop = answer;
  await page.clock.setFixedTime(now);
  await app('/state');
  await expect(q(page, 'who')).toContainText('tap an agent to see its tickets');
  const lane = q(page, 'who').getByRole('button').first(), many = await q(page, 'who').getByTestId('lane').first().locator('> div').count();
  await lane.click();
  await expect(lane).toHaveAttribute('aria-expanded', 'true');
  const tickets = q(page, 'who').getByRole('button', { name: /^“Piece \d+”, / });
  await expect(tickets, 'one for each bar').toHaveCount(many);
  const name = /“(.+?)”/.exec((await tickets.first().textContent())!)![1];
  await tickets.first().click();
  await expect(page.getByRole('dialog', { name })).toBeVisible();
});

test('when it is done has its picture, and at an earlier moment the answers are of that moment', async ({ app, agenity, page }) => {
  agenity.state.courses.bookshop = openOf('shop');
  agenity.state.waited = { open: 2, days: [{ day: '2027-01-19', asked: 0, hours: 0 }] };
  await app('/state');
  await expect(q(page, 'when')).toContainText('The date above is counted from 200 possible courses.');
  await expect(q(page, 'when').getByTestId('ends')).toHaveAttribute('aria-label', /^When 200 possible courses end: likely /);
  await expect(q(page, 'me')).toContainText(`2 questions wait for you. ${words.notAsked(1)}`);
  const pile = rows(page, 'pile', /stands where/), now = await pile.allTextContents();
  await page.getByTestId('burn').click({ position: { x: 40, y: 90 } }); // it waits until the finger reaches it
  await expect(page.getByTestId('past-bar').first()).toBeVisible();
  await expect(q(page, 'when'), 'a date is counted from now only').toHaveCount(0);
  await expect.poll(() => pile.allTextContents()).not.toEqual(now);
  await expect(q(page, 'me')).toContainText('2 questions waited for you.');
  expect(agenity.state.asked.some((a) => /teams\/bookshop\/waited\?at=/.test(a)), 'how much the person was needed is asked for that moment').toBe(true);
});

test('what the project does not know is said so, and an Agenity that does not know who was asked takes nothing else away', async ({ app, agenity, page }) => {
  const course = openOf('shop');
  agenity.state.courses.bookshop = { ...course, cards: [], cost: undefined, checks: undefined, took: undefined, when: { no: 'quiet', at: time(0, 0).toISOString() } };
  await app('/state');
  await expect(q(page, 'cost')).toContainText(words.noTokens);
  await expect(q(page, 'still').getByRole('listitem').first(), 'a ticket whose title nobody has read').toContainText(/^Ticket \d+/);
  await expect(q(page, 'good')).not.toContainText('Agenity checks what the agents push');
  await expect(q(page, 'pile')).toBeVisible();
  for (const id of ['when', 'long', 'me']) await expect(q(page, id), id).toHaveCount(0);
});
