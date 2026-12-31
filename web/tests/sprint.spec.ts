// The sprints of a project on State and on its Board: stretches of the clock, and nothing waits for them (docs/adr/0035).
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { small } from './courses';
import { paleTexts } from './contrast';
import { bar, go, show, tab } from './page';
import { unpack } from '../src/lib/course.js';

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

const at = (h: number, m = 0) => Date.UTC(2027, 0, 11, h - 4, m); // by the clock in Muscat
const iso = (t: number) => new Date(t).toISOString();
const TITLES = ['Order bread', 'Pay with a card', 'Call me when it is ready', 'The door opens by itself', 'A list of what is sold out', 'Bread for a guest who has an allergy and wants to know what is in it', 'Look why the oven list is late', 'A copy of each order', 'Sundays are closed'];

/** A morning: a first sprint, one that kept its promise only in part, and one that runs since noon. */
function morning(more: object = {}) {
  const made = TITLES.map((_, i) => [i ? 0 : 0, 'ticket.created', i + 1, 'ready', 3] as [number, string, number, string, number]);
  const answer = small(at(3), [
    ...made,
    [70, 'work.started', 1, 'work', 3], [60, 'proof.passed', 1, 'proven', 3], // 04:10, 05:10
    [10, 'work.started', 2, 'work', 3], [70, 'proof.passed', 2, 'proven', 3], // 05:20, 06:30
    [120, 'work.started', 3, 'work', 3], [60, 'proof.passed', 3, 'proven', 3], // 08:30, 09:30
    [20, 'work.started', 7, 'work', 3], [50, 'proof.passed', 7, 'proven', 3], // 09:50, 10:40
    [20, 'proof.failed', 1, 'work', 3], // 11:00
    [80, 'work.started', 4, 'work', 3], [30, 'proof.passed', 4, 'proven', 3], // 12:20, 12:50
  ]);
  answer.cards.forEach((c: any) => { c.title = TITLES[c.number - 1]; });
  const none = { kept: 0, promise: 0, added_points: 0, back_points: 0, new: 0, keep: 0, repair: 0, learn: 0, proven: 0, net: 0 };
  answer.sprints = {
    hours: 4, zone: 'Asia/Muscat', all: [
      { ...none, from: iso(at(4)), until: iso(at(8)), over: true, hours: 4, new: 3, keep: 2, repair: 1, proven: 6, net: 6 },
      { ...none, from: iso(at(8)), until: iso(at(12)), over: true, hours: 4, goal: 5, promised: [3, 5], promise: 6, kept: 3, added: [7], added_points: 3, back: [1], back_points: 3, new: 3, learn: 3, proven: 6, net: 3, held: 'ready', held_for: 9000, change: 9, reviewed: true },
      { ...none, from: iso(at(12)), until: iso(at(16)), hours: 4, goal: 5, promised: [1, 4, 5], promise: 9, kept: 3, new: 3, proven: 3, net: 3 },
    ], ...more,
  };
  return answer;
}
function project(answer: any) {
  const repo_url = 'https://github.com/example/app';
  api.sessions = [agent('lead', { team: 'shop', repo_url, plan: { goal: 'A shop' } })];
  api.raci.shop = { team: 'shop', lead: 'lead', goal: 'Build the shop.', who: [{ name: 'person' }, { name: 'lead', program: 'claude-code', leads: true }], rows: [] };
  api.progress.shop = { repo: repo_url, server: 'GitHub', tickets: [], agents: [] };
  api.course.shop = answer;
}
async function open(page: Page, { theme = 'light', now = at(13) } = {}) {
  await page.clock.setFixedTime(now);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/#agents`);
  await expect(bar(page)).toBeVisible();
  await show(page, 'State');
  await expect(section(page)).toBeVisible();
}
const section = (page: Page) => page.getByTestId('q-sprint');
const past = (page: Page) => section(page).getByRole('list', { name: 'What the last ones brought' }).getByRole('listitem');

for (const [width, height] of [[390, 844], [720, 1000], [1360, 860]])
  for (const theme of ['light', 'dark'])
    test(`what the sprint promises and what the last ones brought, ${width} wide, ${theme}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height });
      project(morning());
      await open(page, { theme });
      await expect(section(page).locator('p').first()).toHaveText('This one runs until 16:00. It promises 9 points, and 3 of them are proven. What is not proven by then goes on in the next one.');
      const promised = section(page).getByRole('list', { name: 'What it promises' });
      await expect(promised.getByRole('button')).toHaveText(['A list of what is sold outIts goal · Not begun', 'Order breadIn work', 'The door opens by itselfProven']);
      await expect(past(page)).toHaveCount(2);
      await expect(past(page).first()).toContainText('08:00 to 12:00');
      await expect(past(page).first()).toContainText('3 new and 3 learn · 3 of 6 points kept · 1 came in between · 1 came back, so 3 in all');
      await expect(past(page).first().locator('.parts i')).toHaveCount(2);
      await expect(section(page).locator('.kinds')).toHaveText('NewKeep it runningRepairLearn');
      await expect(past(page).last()).toContainText('3 new, 2 keep it running and 1 repair');
      const looks = (i: any) => { const is = getComputedStyle(i); return [i.className.split(' ')[0], is.backgroundColor, is.backgroundImage, is.boxShadow].join(); };
      const bars = await past(page).locator('.parts i').evaluateAll((all, looks) => [...new Set(all.map(eval(looks) as any))], looks.toString());
      expect(bars.sort(), 'what a pattern means is said with the same one').toEqual((await section(page).locator('.kinds i').evaluateAll((all, looks) => all.map(eval(looks) as any), looks.toString())).sort());
      expect(new Set(bars.map((b) => (b as string).slice((b as string).indexOf(',')))).size, 'and each kind has its own').toBe(4);
      expect(await paleTexts(page, '[data-testid="q-sprint"]')).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
      for (const b of await section(page).getByRole('button').all()) expect((await b.boundingBox())!.height, await b.innerText()).toBeGreaterThanOrEqual(44);
      await section(page).evaluate((el) => el.scrollIntoView());
      await page.screenshot({ path: info.outputPath(`sprint-state-${width}-${theme}.png`) });

      await past(page).first().getByRole('button').click();
      const sheet = page.getByTestId('sprint-sheet');
      await expect(sheet.getByRole('heading', { level: 3 })).toHaveText(['Was its goal reached?', 'What was promised, and what was kept?', 'What came in between?', 'What came back?', 'What held it up most?', 'What is done in another way since then?']);
      await expect(sheet).toContainText('No. “A list of what is sold out” was not proven when it ended.');
      await expect(sheet).toContainText('6 points in 2 tickets, and 3 are proven.');
      await expect(sheet.getByRole('listitem')).toHaveText(['Call me when it is readyProven', 'A list of what is sold outNot begun', 'Look why the oven list is lateProven', 'Order bread', 'Sundays are closed']);
      await expect(sheet).toContainText('Its tickets lay the longest while nobody had begun them: 2.5 hours, all of them together.');
      await expect(sheet).toContainText('One thing, and this is its ticket.');
      await sheet.evaluate((el) => Promise.all(el.getAnimations({ subtree: true }).map((a) => a.finished)));
      expect(await paleTexts(page, '[data-testid="sprint-sheet"]')).toEqual([]);
      await page.screenshot({ path: info.outputPath(`sprint-sheet-${width}-${theme}.png`) });
      await page.keyboard.press('Escape');
      await expect(sheet).toHaveCount(0);

      await section(page).getByRole('button', { name: 'Change' }).click();
      const choice = page.getByTestId('sprint-choice');
      await expect(choice.getByRole('radio', { name: '4 hours' })).toBeChecked();
      await expect(choice).toContainText('After three sprints and 20 proven tickets this says which length fits');
      await choice.evaluate((el) => Promise.all(el.getAnimations({ subtree: true }).map((a) => a.finished)));
      expect(await paleTexts(page, '[data-testid="sprint-choice"]')).toEqual([]);
      await page.screenshot({ path: info.outputPath(`sprint-choice-${width}-${theme}.png`) });
    });

test('the person chooses another length, or none, and nothing else of the project changes', async ({ page }) => {
  project(morning({ fits: 2 }));
  await open(page);
  const head = await page.getByTestId('hero').getByRole('heading').textContent();
  const daily = await page.getByTestId('q-daily').innerText();
  const choice = page.getByTestId('sprint-choice');
  await section(page).getByRole('button', { name: 'Change' }).click();
  await expect(choice).toContainText('Measured here, two hours fit best: 85 of 100 tickets are proven within that time.');
  await choice.getByRole('radio', { name: '4 hours' }).press('ArrowUp');
  await expect(choice.getByRole('radio', { name: '2 hours' })).toBeChecked();
  await choice.getByRole('button', { name: 'Save' }).click();
  await expect(choice).toHaveCount(0);
  expect(api.flows).toEqual([{ hours: 2, zone: 'Asia/Muscat' }]);
  await expect(page.getByText('A sprint lasts two hours from now on.')).toBeVisible();

  await section(page).getByRole('button', { name: 'Change' }).click();
  await choice.getByRole('radio', { name: 'No sprints' }).check();
  api.flowNo = 'The log cannot be written now.';
  await choice.getByRole('button', { name: 'Save' }).click();
  await expect(choice.getByRole('alert')).toContainText('The log cannot be written now.');
  api.flowNo = '';
  await choice.getByRole('button', { name: 'Save' }).click();
  expect(api.flows.at(-1)).toEqual({ off: true });
  await expect(section(page).locator('p').first()).toHaveText('Sprints are off for this project. Points, burn-down and the date of the end do without them.');
  await expect(past(page), 'what was is still there').toHaveCount(2);
  await expect(page.getByTestId('hero').getByRole('heading')).toHaveText(head!);
  expect(await page.getByTestId('q-daily').innerText()).toBe(daily);
  await section(page).getByRole('button', { name: 'Switch on' }).click();
  await expect(choice.getByRole('radio', { name: '2 hours' }), 'as it was before').toBeChecked();
  await choice.getByRole('button', { name: 'Save' }).click();
  expect(api.flows.at(-1)).toEqual({ hours: 2, zone: 'Asia/Muscat' });
});

test('before the first one the page says what is missing, and the first one promises nothing', async ({ page }) => {
  project(morning({ all: [] }));
  await open(page);
  await expect(section(page).locator('p')).toHaveText(['None runs now. One begins by itself when 8 tickets are open and somebody works at one of them. 5 are open now.']);
  const first = morning();
  first.sprints.all = [{ ...first.sprints.all[0], over: false }];
  project(first);
  await page.reload();
  await expect(section(page).locator('p').first()).toHaveText('This one runs until 08:00 and promises nothing: it shows what four hours bring here. Until now 6 points are proven. What is not proven by then goes on in the next one.');
});

test('in the past stand those that were over by then, and nobody changes them there', async ({ page }) => {
  project(morning());
  await open(page);
  const url = new URL(page.url());
  url.searchParams.set('at', iso(at(9)));
  await page.goto(url.href);
  await expect(past(page)).toHaveCount(1);
  await expect(past(page)).toContainText('04:00 to 08:00');
  await expect(section(page).getByRole('button', { name: 'Change' })).toHaveCount(0);
  await expect(section(page)).not.toContainText('This one runs');
  url.searchParams.set('at', iso(at(7)));
  await page.goto(url.href);
  await expect(section(page).locator('p')).toHaveText(['None was over by then.']);
});

test('news of the project bring the sprints only when they are others, and else they stay', () => {
  const had = unpack({ ...morning(), mark: 'a' }), news = { mark: 'b', after: 'a', cards: [], course: { at: [], lines: {}, ways: [] } };
  expect(had.sprints!.all).toHaveLength(3);
  expect(unpack(news, had).sprints).toBe(had.sprints);
  expect(unpack({ ...news, sprints: { off: true, hours: 4, all: [] } }, had).sprints).toMatchObject({ off: true, all: [] });
});

test('the Board says until when the sprint runs and how much of it is proven', async ({ page }) => {
  project(morning());
  api.board.sprint = { from: iso(at(12)), until: iso(at(16)), promise: 9, kept: 3 };
  await open(page);
  await go(page, 'Board');
  await tab(page, 'Sprint').click();
  await expect(page.getByTestId('sprint')).toContainText('This sprint, until 16:00');
  await expect(page.getByTestId('sprint').getByText('3 of 9 points proven')).toBeVisible();
});
