// Agents in containers of their own: the question for a sign-in in the cluster, who moves there, and
// what a person can say to it. At the width of a phone and of a screen.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { claudeCode, signInWindow, typesCode } from './claude';
import { paleTexts } from './contrast';
import { bar, content, place, tells } from './page';

let api: StandIn;
let pageErrors: string[];

test.beforeEach(async ({ page }) => {
  api = await standIn();
  await claudeCode(page, api);
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  api.claude = [{ id: 'work', label: 'ann@example.org' }, { id: 'spare', label: 'Spare' }];
  api.ownPlaces = [{ id: 'cluster', name: 'Our cluster', about: 'Each agent has a container of its own.', trust: 'own', ready: true, by_itself: 'New agents go there by themselves.' }];
  api.chosen.places = ['here', 'cluster'];
  api.sessions = [agent('boss', { role: 'orchestrator', claude_account: 'work' }), agent('ada', { claude_account: 'work' })];
  api.asksThere = [{ account: 'work', label: 'ann@example.org', place: 'cluster', kind: 'claude-oauth', agents: ['ada', 'boss'] }, { account: 'chatgpt-1', label: 'Spare', place: 'cluster', kind: 'chatgpt' }];
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

async function open(page: Page, theme: 'dark' | 'light', view = '') {
  await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(api.url + '/app/' + view);
  await expect(bar(page)).toBeVisible();
}
const asks = (page: Page) => page.getByTestId('sign-in-there');
const WORK = 'Agents on ann@example.org share one container and its memory. Give each its own: that needs one more sign-in with Claude, once.';
const SPARE = 'Agents on Spare share one container and its memory. Give each its own: that needs one more sign-in with ChatGPT, once.';
const wide = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

for (const [size, theme] of [[{ width: 1280, height: 800 }, 'dark'], [{ width: 390, height: 700 }, 'light']] as const) {
  test(`the settings ask once for each account, and the answer is a sign-in in the cluster, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    await open(page, theme);
    // Its agents work, so nothing above the page and nothing in the Inbox asks.
    await place(page, 'Inbox').click();
    await expect(page.locator('#content')).toContainText('Nothing waits for you');
    await page.waitForTimeout(500);
    await expect(asks(page)).toHaveCount(0);

    await tells(page, 'Places');
    const settings = content(page);
    await expect(settings.getByTestId('sign-in-there')).toHaveText([new RegExp(WORK.replaceAll('.', '\\.')), new RegExp(SPARE.replaceAll('.', '\\.'))]);
    await settings.getByTestId('sign-in-there').first().scrollIntoViewIfNeeded();
    expect(await paleTexts(page, '[data-testid="sign-in-there"]')).toEqual([]);
    expect(await wide(page)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: info.outputPath(`share-settings-${size.width}-${theme}.png`) });

    // A wrong code changes nothing. The right one takes the question away, in both places.
    await settings.getByRole('button', { name: 'Sign in with Claude for ann@example.org' }).click();
    await expect(signInWindow(page)).toContainText('Sign in to Claude in your cluster');
    await expect(signInWindow(page)).toContainText('This window runs in a small container of your cluster');
    await page.screenshot({ path: info.outputPath('window.png') });
    await typesCode(page, 'bad');
    await expect(signInWindow(page).getByRole('alert')).toContainText('Nobody is signed in.');
    await signInWindow(page).getByRole('button', { name: 'Try again' }).click();
    await typesCode(page, 'good');
    await expect(signInWindow(page)).toHaveCount(0);
    expect(api.logins.map((l) => [l.account, l.there, l.signed_in])).toEqual([['work', true, false], ['work', true, true]]);
    await expect(settings.getByTestId('sign-in-there')).toHaveCount(1);
    await expect(settings.getByTestId('sign-in-there')).toContainText(SPARE);
    // That of another maker opens the window of its own program.
    await settings.getByRole('button', { name: 'Sign in with ChatGPT for Spare' }).click();
    await expect(signInWindow(page)).toContainText('Sign in to ChatGPT in your cluster');
    await expect(signInWindow(page)).toContainText('This is Codex itself.');
    await page.screenshot({ path: info.outputPath(`window-chatgpt-${size.width}-${theme}.png`) });
    await signInWindow(page).getByRole('button', { name: 'Cancel' }).click();
    expect(api.logins.at(-1)).toMatchObject({ kind: 'chatgpt', account: 'chatgpt-1', there: true });
    await page.keyboard.press('Escape'); // on a phone the sheet lies over the bar
    await place(page, 'Home').click();
    await expect(asks(page)).toHaveCount(0);
    expect(api.claude, 'the account here is as it was').toEqual([{ id: 'work', label: 'ann@example.org' }, { id: 'spare', label: 'Spare' }]);
  });
}

// ada worked there until its sign-in ended, and its new container waits for one: the daemon says both of it.
for (const [width, theme] of [[390, 'light'], [390, 'dark'], [1360, 'light'], [1360, 'dark']] as const) {
  test(`only an agent that does nothing before the sign-in is said at Home, under what holds the work up, ${width} ${theme}`, async ({ page }, info) => {
    api.asksThere[0].waits = ['ada'];
    api.sessions = ['boss', 'ada', 'cem'].map((name) => agent(name, { team: 'shop', claude_account: 'work', ...(name === 'boss' && { role: 'orchestrator' }), ...(name === 'ada' && { where: 'cluster', far: { place: 'Our cluster', state: 'sign_in' }, halt: { kind: 'sign_in' } }) }));
    api.home.shop = { says: 'It goes on.', lead: 'boss', proven: 1, of: 2, work: [], news: [], rest: [{ who: 'ada', team: 'shop', why: 'halted', halt: 'sign_in' }] };
    api.home.blog = { says: 'It goes on.', lead: 'dora', proven: 1, of: 2, work: [], news: [] };
    api.sessions.push(agent('dora', { team: 'blog', role: 'orchestrator' }));
    await page.setViewportSize({ width, height: 800 });
    await open(page, theme, '?project=shop#/home');
    const you = page.getByRole('region', { name: 'What holds the work up' });
    await expect(you.getByTestId('sign-in-there')).toContainText('ann@example.org: ada waits until you sign in with Claude in your cluster, once.');
    await expect(asks(page), 'and nowhere else, also not above the page').toHaveCount(1);
    await expect(you, 'it is said once').not.toContainText('cannot go on');
    await expect(page.locator('.notice'), 'no line above the page').toHaveCount(0);
    expect(await paleTexts(page, '[data-testid="sign-in-there"]')).toEqual([]);
    expect(await wide(page)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: info.outputPath(`share-home-${width}-${theme}.png`) });
    await page.goto(api.url + '/app/?project=blog#/home');
    await expect(page.getByTestId('numbers')).toBeVisible();
    await expect(you).toHaveCount(0);
    await expect(asks(page), 'the other project has nothing to do with it').toHaveCount(0);

    await page.goto(api.url + '/app/?project=shop#/home');
    await you.getByRole('button', { name: 'Sign in with Claude for ann@example.org' }).click();
    await expect(signInWindow(page)).toContainText('Sign in to Claude in your cluster');
    api.home.shop.rest = [];
    await typesCode(page, 'good');
    await expect(signInWindow(page)).toHaveCount(0);
    changes('ada', { halt: undefined, far: { place: 'Our cluster', state: 'runs' } });
    await expect(asks(page)).toHaveCount(0);
  });
}

const row = (page: Page, name: string) => page.locator('.srow', { has: page.getByText(name, { exact: true }) });
const STAYS = 'What it has changed is saved on its branch first. A program that it has started ends, and files outside of its repository stay in this installation.';
const changes = (name: string, to: object) => { api.sessions = api.sessions.map((s) => (s.name === name ? { ...s, ...to } : s)); api.news(); };

for (const [size, theme] of [[{ width: 1280, height: 800 }, 'dark'], [{ width: 390, height: 700 }, 'light']] as const) {
  test(`a person moves one agent, and can take it back, ${size.width} wide`, async ({ page }, info) => {
    const runs = { program: 'claude-code', model: 'claude-sonnet-5-6', account: 'work', name: 'claude-sonnet-5-6', runs: 'Claude Code', from: 'ann@example.org', now: true };
    const here = { id: 'here', name: 'In this installation, with the others' }, own = { id: 'cluster', name: 'In a container of its own' };
    api.asksThere = [];
    api.onto.ada = { now: runs, options: [runs], places: [{ ...here, now: true }, { ...own, stays: STAYS }] };
    api.onto.boss = { now: runs, options: [runs], places: [{ ...here, now: true }, { ...own, why: 'It has no repository, so nothing would be left of its work.' }] };
    await page.setViewportSize(size);
    await open(page, theme, '#agents');
    const asksOnto = async (name: string) => {
      await page.getByRole('button', { name: `More for ${name}`, exact: true }).click();
      await page.getByRole('menuitem', { name: 'Continue with …' }).click();
      return page.getByRole('dialog', { name: `Continue ${name} with …` });
    };

    const no = await asksOnto('boss');
    await expect(no.getByRole('radio', { name: /In a container of its own/ })).toBeDisabled();
    await expect(no).toContainText('It has no repository, so nothing would be left of its work.');
    await no.getByRole('button', { name: 'Cancel' }).click();

    const ask = await asksOnto('ada');
    const places = ask.getByRole('group', { name: 'The same model, somewhere else' });
    await expect(places.getByRole('radio')).toHaveCount(2);
    await expect(ask.getByRole('radio', { name: /sonnet/ }), 'nothing is chosen for the person').toBeChecked();
    await places.getByRole('radio', { name: /In this installation.*it runs here now/ }).check();
    await expect(ask.getByRole('button', { name: 'Stay there' })).toBeDisabled();
    await places.getByRole('radio', { name: /In a container of its own/ }).check();
    await expect(ask).toContainText(`ada finishes what it is doing and goes on there, with the same model, tickets and chat. ${STAYS} If it does not start there, it goes on where it is.`);
    expect(await wide(page)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: info.outputPath('move.png') });
    api.continueNo = 'It cannot move now. The cluster is full.';
    await ask.getByRole('button', { name: 'Move it there' }).click();
    await expect(ask.getByRole('alert')).toHaveText(api.continueNo);
    api.continueNo = '';
    await ask.getByRole('button', { name: 'Move it there' }).click();
    await expect(ask).toHaveCount(0);
    await expect(page.getByText('ada moves soon.')).toBeVisible();
    expect(api.continued.at(-1)).toEqual(['ada', { place: 'cluster' }]);

    for (const [step, place, words] of [
      ['waits', 'cluster', 'Gets a container of its own when it has nothing to do'], ['note', 'cluster', 'Writes its note, then moves into a container of its own'],
      ['starts', 'cluster', 'Moves into a container of its own now'], ['waits', 'here', 'Comes back into this installation when it has nothing to do'],
    ]) {
      changes('ada', { continues: { step, place, with: 'claude-sonnet-5-6' } });
      await expect(row(page, 'ada')).toContainText(words);
    }
    changes('ada', { continues: { step: 'waits', place: 'cluster', with: 'claude-sonnet-5-6' } });
    const back = await asksOnto('ada');
    await back.getByRole('radio', { name: /In this installation/ }).check();
    await expect(back).toContainText('ada stays where it is and goes on with its work.');
    await back.getByRole('button', { name: 'Stay there' }).click();
    await expect(back).toHaveCount(0);
    expect(api.continued.at(-1)).toEqual(['ada', { place: 'here' }]);
  });

  test(`the settings say how many share one container, and a person can leave it so, ${size.width} wide`, async ({ page }, info) => {
    api.asksThere = [];
    api.moves = { place: 'cluster', on: true, share: 3 };
    await page.setViewportSize(size);
    await open(page, theme);
    await tells(page, 'Places');
    const settings = content(page), moves = settings.getByTestId('moves');
    await expect(moves).toHaveCount(1);
    await expect(moves).toContainText('3 agents still share the one container of this installation, and its memory.');
    const itself = moves.getByRole('checkbox', { name: 'Each gets a container of its own when it has nothing to do' });
    await expect(itself).toBeChecked();
    await moves.scrollIntoViewIfNeeded();
    expect(await wide(page)).toBeLessThanOrEqual(0);
    expect(await paleTexts(page, '[data-testid="moves"]')).toEqual([]);
    await page.screenshot({ path: info.outputPath('moves.png') });
    await itself.click();
    await expect(itself).not.toBeChecked();
    expect(api.moves).toEqual({ place: 'cluster', on: false, share: 3 });
    expect(api.chosen.places, 'the places are as they were').toEqual(['here', 'cluster']);
    await itself.click();
    await expect(itself).toBeChecked();
    expect(api.moves.on).toBe(true);
    await page.keyboard.press('Escape');
    await place(page, 'Home').click();

    for (const [share, words] of [[1, 'One agent still runs in the one container of this installation.'], [0, 'No agent is in the one container of this installation any more.']] as const) {
      api.moves = { place: 'cluster', on: true, share };
      await tells(page, 'Places');
      await expect(moves).toContainText(words);
      await page.keyboard.press('Escape');
      await place(page, 'Home').click();
    }
  });
}
