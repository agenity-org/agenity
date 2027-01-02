// Home as the page shows it (docs/adr/0066, 0089): every number beside its whole, of all projects or of the one that the filter has.
import type { Page } from '@playwright/test';
import { expect, test, type Agenity } from './agenity';
import { counts, NOW } from './numbers';
import { choose, front } from './projects';

type Opens = (path?: string) => Promise<Page>;
async function home(app: Opens, page: Page, { state }: Agenity, project = '', names?: string[]) {
  counts(state, names);
  await page.clock.setFixedTime(NOW);
  await app('/home');
  if (project) await choose(page, 'Project', project);
  await expect(front(page, project ? 'one-project' : 'portfolio')).toBeVisible();
}
const row = (page: Page, name: string) => front(page, 'project-row').filter({ has: page.getByText(name, { exact: true }) });
const shows = (page: Page, name: string) => page.getByRole('radio', { name, exact: true }).or(page.getByRole('tab', { name, exact: true })).filter({ visible: true }).click();

test('all projects: each has its numbers with their whole, and a tap shows it alone', async ({ app, agenity, page }) => {
  await home(app, page, agenity);
  await expect(page.getByRole('heading', { name: 'How the work stands' })).toBeVisible();
  for (const says of ['288 points', '122 of 410', '29%', '4 done', '9 came in', 'No end at this pace']) await expect(row(page, 'contract')).toContainText(says);
  await expect(row(page, 'website')).toContainText('8 of 19');
  await expect(row(page, 'website')).toContainText('1 day before the first plan');
  await expect(row(page, 'reader')).toContainText('3 days after the new plan');
  await expect(row(page, 'notes')).toContainText('7 tickets');
  await expect(front(page, 'together')).toContainText('All together');
  await expect(front(page, 'portfolio')).toContainText('One project is not in the last line');
  await expect(row(page, 'contract').getByRole('img', { name: /^From \d+ points on .* to 288$/ })).toBeVisible();
  await row(page, 'contract').click();
  await expect(page.getByRole('heading', { name: 'contract', exact: true })).toBeVisible();
  await expect(front(page, 'one-project')).toBeVisible();
  await expect(front(page, 'filter-by'), 'as the filter says it').toContainText('contract');
});

test('whoever chooses since when they look sees other numbers, another part of the picture and another list', async ({ app, agenity, page }) => {
  await home(app, page, agenity, 'reader');
  const { visit, today, week } = agenity.state.numbers!.projects.reader.moved, says = front(page, 'band'), wide: number[] = [], many: string[] = [];
  for (const [name, m] of [['Last visit', visit], ['Today', today], ['7 days', week]]) {
    await shows(page, name);
    await expect(says).toContainText(new RegExp(`${m.done} points done, ${m.came} came in, ${-m.left} fewer left`));
    wide.push((await front(page, 'ground').locator('rect').boundingBox())!.width);
    many.push((await front(page, 'finished').getByRole('heading').locator('..').innerText()).match(/(\d+) ticket/)![1]);
  }
  await expect(says, 'and they add up').toContainText('3 points went out with a ticket that was dropped or set aside. Other sizes made it 2 more.');
  expect(wide[2]).toBeGreaterThan(wide[0]);
  expect(new Set(many).size).toBe(3);
});

test('one project: the plans and how it goes on are lines with their dates, and it goes up when one wants it to', async ({ app, agenity, page }) => {
  await home(app, page, agenity, 'reader');
  const one = front(page, 'one-project'), hero = front(page, 'hero');
  await expect(front(page, 'verdict')).toHaveText('3 days after the new plan');
  for (const says of [/first plan \d+ \w{3}/, /new plan \d+ \w{3}/, /likely done \d+ \w{3}/]) await expect(hero).toContainText(says);
  await expect(hero.getByRole('img', { name: /^Burn-down since/ })).toBeVisible();
  await shows(page, 'Burn-up');
  await expect(hero.getByRole('img', { name: /^Burn-up since .* proven, \S+ left of/ })).toBeVisible();
  await expect(hero).toContainText('all there is to do');
  for (const [id, says] of [['came', '92 points'], ['came', 'Bugs'], ['sprint', '8 behind'], ['sprint', '13 of 39 points proven. At an even pace it would be 21 now.'], ['velocity', 'The plan needs 11.2 points a sprint. That is more than it brings now.'], ['shrinks', 'Yes']]) await expect(one.getByTestId(id)).toContainText(says);
  agenity.state.numbers!.projects.reader.plans.push({ nr: 3, state: 'asked', at: new Date(NOW).toISOString(), of: 1, left: 1, tickets: 1, ends: new Date(NOW).toISOString() });
  agenity.news();
  await expect(hero).toContainText('A new one waits for your yes.', { timeout: 9000 });
  await hero.getByRole('button', { name: 'See it in the Inbox' }).click();
  await expect(page.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();
});

test('where more comes in than is done it says that there is no end, and why', async ({ app, agenity, page }) => {
  await home(app, page, agenity);
  agenity.state.courses.contract = { ...agenity.state.courses.reader, when: { at: new Date(NOW).toISOString(), no: 'grows' } };
  await row(page, 'contract').click();
  await expect(front(page, 'verdict')).toHaveText('No date');
  await expect(front(page, 'grows-says')).toHaveText('In the last 7 days 96 points came in and 38 were done, so the backlog does not shrink. At this pace the work does not end.');
  await expect(front(page, 'shrinks')).toContainText('No');
});

test('what was finished stands below, a few of it, more in the same place, and a tap opens the ticket', async ({ app, agenity, page }) => {
  await home(app, page, agenity, 'reader');
  await shows(page, '7 days');
  const list = front(page, 'finished');
  await expect(list.getByRole('listitem')).toHaveCount(6);
  await expect(list.getByRole('img', { name: 'Story' }).or(list.getByRole('img', { name: 'User story' })).first()).toBeVisible();
  await list.getByRole('button', { name: 'Show 24 more' }).click();
  await expect(list.getByRole('listitem')).toHaveCount(30);
  await list.getByText('#900 Fast search over papers').click();
  await expect(page).toHaveURL(/ticket\?team=reader&number=900/);
});

test('an earlier moment says how it was then, and has no last visit', async ({ app, agenity, page }) => {
  await home(app, page, agenity, 'reader');
  agenity.state.numbers!.then = () => ({ projects: { reader: { moved: { today: { done: 4, came: 1, left: -3 }, week: { done: 50, came: 2, left: -48 } }, sprint: undefined } } });
  const box = (await front(page, 'hero').getByRole('img', { name: /^Burn-down since/ }).boundingBox())!;
  await page.mouse.move(box.x + 180, box.y + 60); await page.mouse.down(); await page.mouse.move(box.x + 100, box.y + 62, { steps: 8 }); await page.mouse.up();
  const says = front(page, 'band');
  await expect(says).toContainText('4 points done');
  await expect(says).toContainText('on that day');
  await expect(says).not.toContainText('Last visit');
  await shows(page, '7 days');
  await expect(says).toContainText('50 points done');
  await expect(front(page, 'sprint')).toContainText('No sprint with a promise runs now.');
});

test('a project without a ticket says that, and what the Git server has not told is no zero', async ({ app, agenity, page }) => {
  await home(app, page, agenity);
  const { projects } = agenity.state.numbers!, nothing = async () => { for (const id of ['band', 'sprint', 'velocity', 'shrinks', 'came', 'finished']) await expect(front(page, id), 'one sentence says it').toHaveCount(0); };
  projects.notes = { name: 'notes', unit: 'points', trouble: 'none', of: 0, done: 0, left: 0, tickets: [0, 0] };
  await row(page, 'notes').click();
  await expect(front(page, 'one-project')).toContainText(/no ticket/i);
  await nothing();
  projects.website = { name: 'website', unit: 'points', trouble: 'unread' };
  agenity.state.courses.website = { repo: 'https://git.example/ada/website', server: 'Gitea', error: 'Gitea does not answer. Try again in a few minutes.', cards: [], course: { at: [], lines: {}, ways: [] } };
  await choose(page, 'Project', 'website');
  await expect(front(page, 'one-project')).toContainText('The tickets cannot be read now');
  await expect(front(page, 'one-project')).not.toContainText(/No tickets yet|0 of 0|0%/);
  await nothing();
});

test('the quality of every project is a shape, and of one a list that says why', async ({ app, agenity, page }) => {
  await home(app, page, agenity);
  await shows(page, 'Quality');
  const shapes = front(page, 'shapes');
  await expect(shapes.getByTestId('spider')).toHaveCount(3);
  await expect(shapes.getByRole('img', { name: /Security: 100/ })).toHaveCount(1);
  await expect(shapes.getByRole('region', { name: 'notes' })).toContainText('Too little has happened');
  await choose(page, 'Project', 'reader');
  const scores = front(page, 'scores');
  await expect(scores.getByTestId('spider')).toBeVisible();
  await expect(scores.getByTestId(/^score-/)).toHaveCount(6);
  await scores.getByTestId('score-security').click();
  await expect(scores.getByTestId('made-of')).toContainText('It knows what programs can find. 100 does not mean that nobody can break in.');
  await expect(scores.getByTestId('made-of')).toContainText(/Weight \d+ of 100/);
  await expect(front(page, 'band'), 'the other part of Home is not there').toHaveCount(0);
});

test('speed and cost says how fast, what a point took, what was done again and whose subscription worked', async ({ app, agenity, page }) => {
  await home(app, page, agenity);
  await shows(page, 'Speed and cost');
  const speed = front(page, 'speed');
  await expect(speed.getByTestId('velocity')).toContainText('9 a sprint');
  await expect(speed.getByTestId('velocity')).toContainText('1.5 a day');
  await expect(speed.getByTestId('price')).toContainText(/reader.*400/s);
  await expect(speed.getByTestId('took')).toContainText(/Research.*too few yet/s);
  for (const says of ['Claude, of Ada', 'One that is not here any more', 'Before Agenity noted whose it was']) await expect(speed.getByTestId('whose')).toContainText(says);
  await expect(speed.getByTestId('looks')).toContainText('31');
  await choose(page, 'Project', 'reader');
  await expect(speed.getByTestId('once').getByRole('img')).toHaveAccessibleName(/In one go|first|again/i);
  await expect(speed.getByTestId('repeats')).toContainText('#141 Sign in with a link');
  await expect(speed.getByTestId('repeats').getByRole('listitem')).toHaveCount(6);
  await front(page, 'more-of-it').click();
  await expect(page).toHaveURL(/state\?part=cost/);
  await expect(page.getByTestId('hero').filter({ visible: true }), 'only what belongs to it').toHaveCount(0);
});

test('without an answer it says so and asks again, and what was known stands there at once the next time', async ({ app, agenity, page }) => {
  counts(agenity.state);
  agenity.state.numbers!.fails = 503;
  await page.clock.setFixedTime(NOW);
  await app('/home');
  await expect(page.getByText('The numbers cannot be shown now')).toBeVisible();
  agenity.state.numbers!.fails = 0;
  await page.getByRole('button', { name: /again/i }).first().click();
  await expect(front(page, 'portfolio')).toBeVisible();
  agenity.state.slow = 4000;
  await page.reload();
  await expect(front(page, 'portfolio'), 'before anybody has answered').toContainText('122 of 410', { timeout: 3000 });
});

test('an Agenity that does not count the numbers yet gives the Home from before them, also without a network', async ({ app, agenity, page }) => {
  await app('/home');
  await expect(front(page, 'home-says')).toBeVisible();
  await expect(page.getByRole('tab', { name: 'Quality' })).toHaveCount(0);
  const known = await page.evaluate(() => localStorage.getItem('last numbers'));
  expect(known, 'the phone remembers that, so the next start does not wait for numbers').toBe('{"old":true}');
});

test('the only project is always chosen, and a very long name stays in its place', async ({ app, agenity, page }) => {
  await home(app, page, agenity, '', ['website', 'notes']);
  const long = 'a-project-with-a-name-that-nobody-would-want-to-read-to-its-end-on-a-phone', { projects } = agenity.state.numbers!;
  projects[long] = { ...projects.website, name: long };
  agenity.news();
  await expect(row(page, long)).toBeVisible({ timeout: 9000 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width);
});
