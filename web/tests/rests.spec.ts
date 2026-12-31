// An agent that cannot go on now (docs/adr/0048): Home, Team, State and its conversation say the same sentence about it, with one
// thing that the person can do. When it goes on, all of that is gone by itself. In a real browser with a stand-in for the daemon.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { courseOf } from './courses';
import { beside, go, place, show } from './page';
import { agent, standIn, type StandIn } from './stand-in';

const SCREENS = { phone: { width: 390, height: 844 }, computer: { width: 1360, height: 860 } };
const NOW = Date.parse('2027-01-16T16:00:00Z'); // eight in the evening where the person is
test.use({ timezoneId: 'Asia/Dubai' });

const DAY = { kind: 'day', of: 'Open models', most: 5, until: '2027-01-17T00:00:00Z', answered: '2027-01-16T15:00:00Z' };
const THE_DAY = 'The daily limit of Open models is used up, so Tech Lead rests until tomorrow, 04:00. It goes on by itself then.';
const MOVES = { idle_seconds: 1, bytes_5m: 400 }; // its screen moves: what its program prints there is that it was refused
const WORKS = { name: 'shop-lead', team: 'shop', lead: true, model: 'DeepSeek V4.1 Flash' };

const SOON = { timeout: 15_000 }; // the page asks every 2.5 seconds who is there

let api: StandIn;
let pageErrors: string[];
let n = 0;
const from = (author: string, body: string, minutes = 0, more: object = {}) => ({ id: `r${++n}`, author, body, created_at: new Date(NOW - minutes * 60_000).toISOString(), ...more });

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('shop-lead', { team: 'shop', repo_url: 'https://github.com/example/shop', plan: { goal: 'x' }, halt: DAY, ...MOVES })];
  api.course = { shop: courseOf('shop', NOW) };
  api.messages = [from('shop-lead', 'Shall I begin with the list?', 40), from('operator', 'Please make a page for the shop, with a list of all products.', 1, { delivered: ['shop-lead'] })];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  await page.clock.setFixedTime(NOW);
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

async function open(page: Page, { to = '', theme = 'light', size = SCREENS.computer, talk = 'shop-lead' } = {}) {
  await page.setViewportSize(size);
  await page.addInitScript(([t, chat]) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); localStorage.setItem('ws-theme', t); if (!localStorage.getItem('ws-chat')) localStorage.setItem('ws-chat', chat); }, [theme, talk]);
  await page.goto(`${api.url}/app/${to}`);
  await place(page, 'Home').waitFor();
}
const home = (page: Page) => page.getByTestId('home'), state = (page: Page) => page.getByTestId('project-page'), talk = (page: Page) => page.getByTestId('conversation');
const row = (page: Page, name: string) => page.locator(`[data-testid="agent"][data-agent="${name}"]`);
/** What stands there about agents that rest: each sentence with its button. */
const rests = (page: Page, where: 'home' | 'project-page' | 'conversation') => page.getByTestId(where).getByTestId('rests');
const kept = (page: Page) => talk(page).getByTestId('kept');
async function toTalk(page: Page, name = 'shop-lead') {
  await page.goto(`${api.url}/app/#/talk/${name}`);
  await expect(talk(page)).toBeVisible();
}

for (const [screen, size] of Object.entries(SCREENS)) for (const theme of ['light', 'dark']) {
  test(`all four places say the same, once, ${screen}, ${theme}`, async ({ page }, info) => {
    await open(page, { size, theme });
    const good = async (root: string, name: string) => {
      expect(await paleTexts(page, root), name).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${name} is as wide as the screen`).toBe(true);
      await page.screenshot({ path: info.outputPath(`${name}-${screen}-${theme}.png`) });
    };
    await expect(home(page).locator('.you')).toContainText('Nothing waits for you. The team rests.');
    await expect(home(page)).not.toContainText('goes on.');
    await expect(rests(page, 'home').locator('p')).toHaveText(THE_DAY);
    await expect(home(page).locator('.work')).toHaveText(/^\s*At work\s*Nobody is at work now\.\s*$/);
    for (let i = 0; i < 3; i++) api.news(); // whatever happens meanwhile, it stands there once and calls nobody
    await expect(rests(page, 'home')).toHaveCount(1);
    await expect(place(page, 'Home')).toHaveAccessibleName('Home');
    const on = rests(page, 'home').getByRole('button', { name: 'Continue with …' });
    expect((await on.boundingBox())!.height, 'a finger finds it').toBeGreaterThanOrEqual(44);
    await good('[data-testid="home"]', 'home');
    await on.focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('dialog')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toHaveCount(0);

    await go(page, 'Team');
    await expect(row(page, 'shop-lead').locator('.now')).toContainText(THE_DAY);
    await expect(row(page, 'shop-lead')).not.toContainText('Works now');
    await expect(row(page, 'shop-lead').getByRole('button', { name: 'Continue with …' })).toBeVisible();
    await good('.team', 'team');

    await show(page, 'State');
    await expect(rests(page, 'project-page').locator('p')).toHaveText(THE_DAY);
    await expect(rests(page, 'project-page').getByRole('button', { name: 'Continue with …' })).toBeVisible();
    await good('[data-testid="project-page"]', 'state');

    if (screen === 'phone') await toTalk(page);
    await expect(kept(page)).toContainText('Your message is kept and waits.');
    await expect(kept(page).getByTestId('rests').locator('p')).toHaveText(THE_DAY);
    await expect(rests(page, 'conversation'), 'once').toHaveCount(1);
    await expect(talk(page).getByTestId('at-work')).toHaveCount(0);
    await expect(talk(page)).not.toContainText('Working on it');
    await good('[data-testid="conversation"]', 'talk');
  });
}

for (const [screen, size] of Object.entries(SCREENS)) {
  test(`when it goes on nothing of that is left, and nobody had to press anything, ${screen}`, async ({ page }) => {
    const goesOn = () => { Object.assign(api.sessions[0], { halt: undefined, ...MOVES }); api.home.shop = { work: [WORKS] }; };
    const rest = () => { Object.assign(api.sessions[0], { halt: DAY }); delete api.home.shop; };
    await open(page, { size });
    await expect(rests(page, 'home')).toHaveCount(1);
    goesOn(); // the new day has begun. No word of it comes: the page asks by itself
    await expect(home(page)).toContainText('Nothing waits for you. The team goes on.', SOON);
    await expect(rests(page, 'home')).toHaveCount(0);
    await expect(home(page).getByTestId('home-works')).toHaveCount(1);

    rest();
    await toTalk(page);
    await expect(kept(page)).toBeVisible(SOON);
    goesOn();
    await expect(talk(page).getByTestId('at-work')).toHaveText(/Working on it/, SOON);
    await expect(kept(page)).toHaveCount(0);
    api.messages.push(from('shop-lead', 'The page is ready.'));
    api.news();
    await expect(talk(page)).toContainText('The page is ready.');
    expect(api.sent, 'the message went out once, before all this').toEqual([]);

    rest();
    await go(page, 'Team');
    await expect(row(page, 'shop-lead')).toContainText('daily limit', SOON);
    goesOn();
    await expect(row(page, 'shop-lead')).toContainText('Works now', SOON);
    await expect(row(page, 'shop-lead')).not.toContainText('daily limit');
    await expect(row(page, 'shop-lead').getByRole('button', { name: 'Continue with …' })).toHaveCount(0);

    rest();
    await show(page, 'State');
    await expect(rests(page, 'project-page')).toHaveCount(1, SOON);
    goesOn();
    await expect(rests(page, 'project-page')).toHaveCount(0, SOON);
  });

  test(`of two projects only one rests, ${screen}`, async ({ page }, info) => {
    api.sessions.push(agent('blog-lead', { team: 'blog', repo_url: 'https://github.com/example/blog', plan: { goal: 'y' }, ...MOVES }));
    api.home.blog = { lead: 'blog-lead', work: [{ name: 'blog-lead', team: 'blog', lead: true, model: 'Opus 5.6' }] };
    api.home.shop = { says: 'There is no ticket yet, and its agent rests until tomorrow, 04:00.' };
    api.messages.push(from('operator', 'Please write the first post.', 1, { delivered: ['blog-lead'] }));
    await open(page, { size });
    await expect(home(page)).toContainText('Nothing waits for you. The team goes on.');
    await expect(rests(page, 'home').locator('p')).toHaveText(THE_DAY.replace('Tech Lead', 'Tech Lead · shop'));
    await expect(home(page).getByTestId('home-works')).toHaveText(/Tech Lead · blog/);
    await page.screenshot({ path: info.outputPath(`all-${screen}.png`) });

    await page.goto(`${api.url}/app/?project=blog#/`);
    await expect(home(page)).toContainText('Nothing waits for you. The team goes on.');
    await expect(rests(page, 'home')).toHaveCount(0);
    await page.goto(`${api.url}/app/?project=blog#/state`);
    await expect(state(page)).toBeVisible();
    await expect(rests(page, 'project-page')).toHaveCount(0);
    await toTalk(page, 'blog-lead');
    await expect(talk(page).getByTestId('at-work')).toHaveText(/Working on it/);
    await expect(kept(page)).toHaveCount(0);

    await page.goto(`${api.url}/app/?project=shop#/`);
    await expect(home(page)).toContainText('Nothing waits for you. The team rests.');
    await expect(rests(page, 'home').locator('p')).toHaveText(THE_DAY);
    await go(page, 'Team');
    await expect(row(page, 'shop-lead')).toContainText('daily limit');
    await expect(row(page, 'blog-lead')).toContainText('Works now');
  });
}

const CONTINUE = 'Continue with …';
const REASONS: Record<string, { is: object; also?: object; says: string; does?: string; needs?: boolean }> = {
  'its subscription is used up': { is: { kind: 'limit', until: '2027-01-16T17:30:00Z' }, says: 'The subscription of Tech Lead is used up until today, 21:30. It goes on by itself then.' },
  'its sign-in has ended': { is: { kind: 'sign_in' }, says: 'The sign-in of Tech Lead has ended. It goes on after a new one.', needs: true },
  'its model is not there': { is: { kind: 'model' }, says: 'The model of Tech Lead is not there. It goes on with another one.', needs: true },
  'its subscription is refused': { is: { kind: 'plan' }, says: 'The subscription of Tech Lead is refused: it has ended, or a payment is due. It goes on with another one.', needs: true },
  'its money is used up': { is: { kind: 'money', of: 'shop-lead', most: 0.1 }, also: { stat_sheet: { token_budget_usd: 0.1 }, spent: { usd: 0.1 } }, says: 'Tech Lead has used its $0.10 and waits. It goes on when you give it more.', does: 'Give more money', needs: true },
};
for (const [name, one] of Object.entries(REASONS)) test(`${name}: the same everywhere, with what one can do`, async ({ page }) => {
  Object.assign(api.sessions[0], { halt: one.is, ...one.also });
  await open(page);
  await expect(rests(page, 'home').locator('p')).toHaveText(one.says);
  await expect(home(page).locator('.you > .soft').first()).toHaveText(one.needs ? 'The team rests.' : 'Nothing waits for you. The team rests.');
  await expect(kept(page).getByTestId('rests').locator('p')).toHaveText(one.says);
  await expect(kept(page).getByRole('button')).toHaveText(one.does ?? CONTINUE);
  await rests(page, 'home').getByRole('button', { name: one.does ?? CONTINUE }).click();
  if (one.does) await expect(page.getByTestId('money-line').getByRole('spinbutton'), 'the sum is asked over the page').toBeFocused();
  else { await expect(page.getByRole('dialog')).toBeVisible(); await page.keyboard.press('Escape'); }
  await go(page, 'Team');
  await expect(row(page, 'shop-lead').locator('.now')).toContainText(one.says);
  await expect(row(page, 'shop-lead').getByRole('button', { name: one.does ?? CONTINUE })).toBeVisible();
  await show(page, 'State');
  await expect(rests(page, 'project-page').locator('p')).toHaveText(one.says);
});

test('those who rest for one reason stand in one sentence, and Team has a way on for each', async ({ page }) => {
  api.sessions.push(...['ada', 'ben'].map((name) => agent(name, { team: 'shop', halt: DAY })), agent('cem', { team: 'shop', halt: { kind: 'money', of: 'shop-lead', most: 2 } }));
  await open(page);
  await expect(rests(page, 'home').locator('p')).toHaveText([
    'The daily limit of Open models is used up, so Tech Lead, ada and ben rest until tomorrow, 04:00. They go on by themselves then.',
    'The money of Tech Lead is used up, so cem waits. It goes on when you give more.',
  ]);
  await rests(page, 'home').getByRole('link', { name: 'Choose other models' }).click();
  await expect(row(page, 'ada').getByRole('button', { name: CONTINUE })).toBeVisible();
  await expect(row(page, 'ben').getByRole('button', { name: CONTINUE })).toBeVisible();
  api.sessions.push(...['dan', 'eve'].map((name) => agent(name, { team: 'shop', halt: DAY })));
  await go(page, 'Home');
  await expect(rests(page, 'home').first().locator('p')).toContainText('so Tech Lead, ada and 3 more rest until', SOON);
});

test('a helper rests, and the others go on', async ({ page }) => {
  delete api.sessions[0].halt;
  api.sessions.push(agent('ben', { team: 'shop', halt: DAY }));
  api.home.shop = { work: [WORKS] };
  await open(page);
  await expect(home(page)).toContainText('Nothing waits for you. The team goes on.');
  await expect(rests(page, 'home').locator('p')).toHaveText(THE_DAY.replace('Tech Lead', 'ben'));
  await expect(talk(page).getByTestId('at-work'), 'the lead works on what it was told').toBeVisible();
  await expect(kept(page)).toHaveCount(0);
  api.sessions[1].halt = { kind: 'sign_in' };
  api.news();
  await expect(rests(page, 'home').locator('p')).toHaveText('The sign-in of ben has ended. It goes on after a new one.', SOON);
  await expect(home(page), 'something does wait for them').not.toContainText('Nothing waits for you');
});

test('after its last word the conversation says why nothing comes, and nothing is kept', async ({ page }) => {
  api.messages.push(from('shop-lead', 'I begin.'));
  await open(page);
  await expect(beside(page).getByTestId('rests').locator('p')).toHaveText(THE_DAY);
  await expect(kept(page)).toHaveCount(0);
  await talk(page).getByTestId('chat-box').fill('And the prices too, please.');
  await page.keyboard.press('Enter');
  await expect(kept(page)).toContainText('Your message is kept and waits.');
  await expect(rests(page, 'conversation'), 'it stands there once').toHaveCount(1);
  expect(api.sent).toMatchObject([{ body: 'And the prices too, please.' }]);
});

test('at an earlier moment nobody rests: that is of now', async ({ page }) => {
  await open(page, { to: `?project=shop&at=${new Date(NOW - 36e5).toISOString()}#/state` });
  await expect(state(page)).toBeVisible();
  await expect(rests(page, 'project-page')).toHaveCount(0);
});
