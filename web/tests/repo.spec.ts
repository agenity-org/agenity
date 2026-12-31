// A repository by its address, and the Board of a repository.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { ticket } from './tickets';
import { paleTexts } from './contrast';
import { bar } from './page';

let api: StandIn;
let pageErrors: string[];

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.claude = [{ id: 'a', label: 'A' }];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

async function open(page: Page, theme: 'dark' | 'light' = 'dark') {
  await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(api.url + '/app/#agents');
  await expect(bar(page)).toBeVisible();
}

test('an address that cannot be used says why, and what was typed stays', async ({ page }, info) => {
  api.addresses = {
    'https://github.com/example/private': { error: 'This repository is private, or there is none at this address.' },
    'git@github.com:example/mine.git': { error: 'This address needs an ssh key, which Agenity does not have.', meant: 'https://github.com/example/mine.git' },
    'https://github.com/example/mine.git': { address: 'https://github.com/example/mine.git', provider_id: 'github-1' },
  };
  await open(page, 'light');
  const start = page.getByTestId('ws-start'), picker = page.getByTestId('project-picker'), address = picker.getByLabel('Address of the project');
  await start.getByRole('button', { name: 'Change the project' }).click();
  await picker.getByRole('button', { name: 'Another project, by its address' }).click();
  await address.fill('https://github.com/example/private');
  await picker.getByRole('button', { name: 'Use this address' }).click();
  await expect(picker.getByRole('alert')).toContainText('This repository is private');
  await expect(address).toHaveValue('https://github.com/example/private');
  await expect(start.locator('.project')).toContainText('A new project');

  await address.fill('git@github.com:example/mine.git');
  await expect(picker.getByRole('alert')).toHaveCount(0);
  await address.press('Enter');
  await expect(picker.getByRole('alert')).toContainText('ssh key');
  await page.screenshot({ path: info.outputPath('address.png') });
  expect(await paleTexts(page, '[data-testid="ws-start"]')).toEqual([]);
  await picker.getByRole('button', { name: 'Take https://github.com/example/mine.git' }).click();
  await expect(start.locator('.project')).toContainText('Project example/mine');
  await start.getByRole('textbox').first().fill('Repair the login');
  await start.getByRole('button', { name: 'Send' }).click();
  await expect.poll(() => api.launched.length).toBe(1);
  expect(api.launched[0]).toMatchObject({ provider_id: 'github-1', clone_url: 'https://github.com/example/mine.git' });
});

// The first words of a person must not wait behind a question that the program can answer itself.
test('new work takes the subscription with the most room, and the person can change it', async ({ page }) => {
  api.claude = [
    { id: 'full', label: 'Full', use: '', five_hours: { used: 91 }, week: { used: 40 } },
    { id: 'free', label: 'Free', use: '', five_hours: { used: 12 }, week: { used: 30 } },
    { id: 'mine', label: 'Of Agenity itself', use: 'itself', five_hours: { used: 1 }, week: { used: 1 } },
  ] as any;
  await open(page);
  const start = page.getByTestId('ws-start');
  await expect(start.locator('.runs')).toContainText('Your lead is Claude Code');
  await expect(start.getByText('First connect your account')).toBeHidden();
  await start.getByRole('textbox').first().fill('A shop for socks');
  await start.getByRole('button', { name: 'Send' }).click();
  await expect.poll(() => api.launched.length).toBe(1);
  expect(api.launched[0]).toMatchObject({ account_id: 'free' });
});

test('the Board shows the issues, or what to connect', async ({ page }) => {
  api.sessions = [agent('dev', { github_url: 'https://github.com/example/one' })];
  api.views = { mine: [{ id: 'mine', name: 'My own', layout: { kind: 'leaf', id: 'a', widget: 'kanban', config: {} } }] };
  api.boardError = 'Connect your GitHub account to see the issues of example/one.';
  await page.addInitScript(() => localStorage.setItem('ws-default-view-v4', 'mine'));
  await open(page);
  await expect(page.getByText(api.boardError)).toBeVisible();
  api.boardError = '';
  await page.reload();
  await expect(page.getByText('The first issue')).toBeVisible();
});

for (const [server, repo, team, name] of [
  ['Gitea at git.example.org', 'https://git.example.org:3000/ada/app.git', 'shop', 'shop'],
  ['GitLab', 'https://gitlab.com/group/team/app', 'default', 'app'], // the agent is in no project
]) {
  test(`a card stays where it was put on ${server}, also while no newer board comes`, async ({ page }) => {
    api.sessions = [agent('dev', { repo_url: repo, team })];
    api.views = { mine: [{ id: 'mine', name: 'My own', layout: { kind: 'leaf', id: 'a', widget: 'kanban', config: {} } }] };
    api.board = { server, cards: [ticket(4, 'The door does not open', 'built'), ticket(5, 'Oil the door', 'ready')] };
    await page.addInitScript(() => localStorage.setItem('ws-default-view-v4', 'mine'));
    let fails = false;
    await page.route('**/api/v1/kanban?*', (r) => (fails ? r.fulfill({ status: 502, json: { error: 'The Git server gives no answer.' } }) : r.fallback()));
    await open(page);
    const column = (id: string) => page.locator(`[data-column="${id}"]`), door = page.locator('[data-ticket="4"]');
    await expect(column('built').getByText('The door does not open')).toBeVisible();
    fails = true;
    await door.dragTo(column('work'));
    await expect(page.getByTestId('board').getByText('Agenity does not answer now.', { exact: false })).toBeVisible();
    await expect(column('work').getByText('The door does not open')).toBeVisible();
    api.boardError = 'The account may not change it.'; // and what is refused then goes back to where it lay, not to the old board
    await door.dragTo(column('ready'));
    await expect(page.getByRole('alert')).toContainText(api.boardError);
    await expect(column('work').getByText('The door does not open')).toBeVisible();
    api.boardError = '';
    api.board.cards[0].column = 'parked'; // somebody else has moved it: a new board counts, and nothing that was put
    fails = false;
    await expect(column('parked').getByText('The door does not open')).toBeVisible({ timeout: 15_000 });
  });

  test(`the Board moves the issues of a repository on ${server}`, async ({ page }) => {
    api.sessions = [agent('dev', { repo_url: repo, team })]; // as the daemon says it: github_url is only for GitHub
    api.views = { mine: [{ id: 'mine', name: 'My own', layout: { kind: 'leaf', id: 'a', widget: 'kanban', config: {} } }] };
    api.board = { server, cards: [ticket(4, 'The door does not open', 'built', { type: 'bug', points: 5 }), ticket(5, 'Oil the door', 'ready', { type: 'chore', points: 1 })] };
    await page.addInitScript(() => localStorage.setItem('ws-default-view-v4', 'mine'));
    await open(page);
    const column = (id: string) => page.locator(`[data-column="${id}"]`), door = page.locator('[data-ticket="4"]');
    await expect(column('built').getByTestId('ticket-card')).toHaveText(/The door does not open\s*Bug\s*#4\s*5 points/);
    await expect(column('ready').getByText('Oil the door')).toBeVisible();
    await expect(page.getByTestId('board').getByRole('heading', { level: 2 })).toHaveText(name);

    await door.dragTo(column('built').getByRole('heading')); // where it is already
    await door.dragTo(column('work'));
    await expect(column('work').getByText('The door does not open')).toBeVisible();
    await expect(column('built').getByTestId('ticket-card')).toHaveCount(0);
    expect(api.moved).toEqual([{ repo, number: 4, to: 'work', said: '' }]);

    // A refusal says why, and the card stays where it was.
    api.boardError = `The connected account at ${server} (Ada) may not change the issues of this repository.`;
    await door.dragTo(column('ready'));
    await expect(page.getByRole('alert')).toContainText(api.boardError);
    await expect(column('work').getByText('The door does not open')).toBeVisible();
    expect(api.moved[1]).toEqual({ repo, number: 4, to: 'ready', said: '' });
  });
}
