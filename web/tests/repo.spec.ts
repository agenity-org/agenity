// "Where's the code?" and what follows from it: accounts, addresses, a folder that
// others work in, a launch that takes long, and the Board of a repository.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { teamByHand } from './start';
import { paleTexts } from './contrast';

let api: StandIn;
let pageErrors: string[];

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.vault = [{ id: 'a', label: 'A', provider: 'claude-oauth' }];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

async function open(page: Page, theme: 'dark' | 'light' = 'dark') {
  await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(api.url + '/app/');
  await expect(page.locator('.topbar')).toBeVisible();
}
const card = (page: Page, name: string) => page.locator('.card', { hasText: name });
const nextButton = (page: Page) => page.getByRole('button', { name: 'Next →' });
const back = (page: Page) => page.getByRole('button', { name: '← Back' });
const address = (page: Page) => page.getByLabel('Address of the repository');
async function toRepo(page: Page, shape = 'Solo') {
  await teamByHand(page);
  await card(page, shape).click();
  await nextButton(page).click();
}
/** From the repository that is chosen to the last step. */
async function toLaunch(page: Page) {
  await nextButton(page).click();
  await expect(page.locator('.skills-grid')).toBeVisible();
  await nextButton(page).click();
  await nextButton(page).click();
  await expect(page.locator('.state.ok')).toBeVisible();
  await nextButton(page).click();
  await expect(page.locator('.agents-table')).toBeVisible();
}

test('a public repository is opened by its address, without an account', async ({ page }) => {
  await open(page);
  await toRepo(page);
  await card(page, 'By address').click();
  await address(page).fill('https://github.com/example/public');
  await expect(nextButton(page)).toBeDisabled();
  await address(page).press('Enter');
  await expect(page.locator('.picked')).toHaveText('Selected: example/public');
  await expect(page.locator('.below')).toContainText('To push changes, choose the service above and connect your account.');
  await toLaunch(page);
  await expect(page.locator('.th-meta')).toContainText('example/public');
  await page.locator('.next.launch').click();
  await expect(page.locator('.wiz')).toHaveCount(0);
  expect(api.launched[0]).toMatchObject({ clone_url: 'https://github.com/example/public', provider_id: '' });
});

test('an address that cannot be used says why, and what was typed stays', async ({ page }) => {
  api.addresses = {
    'https://github.com/example/private': { error: 'This repository is private, or there is none at this address.' },
    'git@github.com:example/mine.git': { error: 'This address needs an ssh key, which Agenity does not have.', meant: 'https://github.com/example/mine.git' },
    'https://github.com/example/mine.git': { address: 'https://github.com/example/mine.git', provider_id: 'github-1' },
  };
  await open(page);
  await toRepo(page);
  await card(page, 'By address').click();
  await address(page).fill('https://github.com/example/private');
  await page.getByRole('button', { name: 'Use this address' }).click();
  await expect(page.getByRole('alert')).toContainText('This repository is private');
  await expect(address(page)).toHaveValue('https://github.com/example/private');
  await expect(nextButton(page)).toBeDisabled();

  await address(page).fill('git@github.com:example/mine.git');
  await expect(page.getByRole('alert')).toHaveCount(0);
  await page.getByRole('button', { name: 'Use this address' }).click();
  await expect(page.getByRole('alert')).toContainText('ssh key');
  await page.getByRole('button', { name: 'Take https://github.com/example/mine.git' }).click();
  await expect(page.locator('.picked')).toHaveText('Selected: example/mine');
  await expect(page.locator('.below')).toContainText('Your connected account is used for it.');
  await expect(nextButton(page)).toBeEnabled();

  // Another letter is another address, and the choice is shown again on return.
  await nextButton(page).click();
  await back(page).click();
  await expect(address(page)).toHaveValue('https://github.com/example/mine.git');
  await expect(nextButton(page)).toBeEnabled();
  await address(page).press('End');
  await address(page).press('x');
  await expect(nextButton(page)).toBeDisabled();
});

test('a server of one\'s own is connected by its address, and its repositories are shown', async ({ page }) => {
  await open(page);
  await toRepo(page);
  await card(page, 'Gitea').click();
  const server = page.getByLabel('Address of your server');
  const token = page.getByPlaceholder('paste here');
  const save = page.getByRole('button', { name: 'Save + Connect' });
  await token.fill('good');
  await save.click();
  await expect(page.getByRole('alert')).toContainText('Type the address of your server first.');
  await server.fill('https://nowhere.example.com');
  await save.click();
  await expect(page.getByRole('alert')).toHaveText('nowhere.example.com does not answer.');
  await expect(server).toHaveValue('https://nowhere.example.com');
  await expect(token).toHaveValue('good');
  await server.fill('https://gitea.example.com');
  await save.click();
  await expect(page.locator('.connected')).toContainText('ada at gitea.example.com');
  await page.locator('.repo', { hasText: 'two' }).click();
  await expect(page.locator('.below')).toContainText('Commits carry the name Ada Lovelace');

  // A second server is a second account, and both can be used.
  await page.getByRole('button', { name: 'Another account, or a new token' }).click();
  await expect(server).toHaveValue('https://gitea.example.com');
  await server.fill('https://git.example.com');
  await token.fill('good');
  await save.click();
  await expect(page.locator('.connected')).toContainText('ada at git.example.com');
  await expect(nextButton(page)).toBeDisabled();
  await page.getByRole('group', { name: 'Connected accounts' }).getByRole('button', { name: 'ada at gitea.example.com' }).click();
  await expect(page.locator('.connected')).toContainText('ada at gitea.example.com');
  await page.locator('.repo', { hasText: 'two' }).click();
  await toLaunch(page);
  await page.locator('.next.launch').click();
  await expect(page.locator('.wiz')).toHaveCount(0);
  expect(api.launched[0]).toMatchObject({ provider_id: 'gitea-2', clone_url: 'https://git.example.org/two.git' });
});

test('the last step names the agents that work in the same folder', async ({ page }) => {
  api.sessions = [
    agent('reviewer', { cwd: '/state/workspaces/https---git-example-org-two-git' }),
    agent('gone', { cwd: '/state/workspaces/https---git-example-org-two-git', live: false, exited: true }),
    agent('elsewhere', { cwd: '/state/workspaces/https---git-example-org-one-git' }),
  ];
  await open(page);
  await toRepo(page);
  await card(page, 'GitHub').click();
  await page.locator('.repo', { hasText: 'two' }).click();
  await toLaunch(page);
  await expect(page.locator('.same-folder')).toHaveText('reviewer works in this folder too: they share the files and the branch.');
  await page.getByRole('button', { name: 'Repo' }).click();
  await card(page, 'Built-in').click();
  await page.locator('#new-sb').fill('my-sandbox');
  await toLaunch(page);
  await page.waitForTimeout(300);
  await expect(page.locator('.same-folder')).toHaveCount(0);
});

test('a person can go back while the agents start, and no other one starts then', async ({ page }) => {
  api.launchTakes = 1500;
  await open(page);
  await toRepo(page, 'Trio');
  await card(page, 'GitHub').click();
  await page.locator('.repo', { hasText: 'two' }).click();
  await toLaunch(page);
  await page.locator('.next.launch').click();
  await expect.poll(() => api.launched.length).toBe(1);
  await back(page).click();
  await expect(page.locator('.stage4')).toBeVisible();
  await page.waitForTimeout(2200);
  expect(api.launched.length).toBe(1);
  expect(api.sessions).toEqual([]);
  await expect(page.locator('.wiz')).toHaveCount(1);
  await page.getByRole('button', { name: 'Repo' }).click(); // and further back
  await expect(page.locator('.repo.selected')).toContainText('two');
  api.launchTakes = 0;
  await toLaunch(page);
  await page.locator('.next.launch').click();
  await expect(page.locator('.wiz')).toHaveCount(0);
  expect(api.launched.length).toBe(4);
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

for (const [server, repo, name] of [
  ['Gitea at git.example.org', 'https://git.example.org/ada/app.git', 'git.example.org/ada/app'],
  ['GitLab', 'https://gitlab.com/group/team/app', 'gitlab.com/group/team/app'],
]) {
  test(`the Board moves the issues of a repository on ${server}`, async ({ page }) => {
    api.sessions = [agent('dev', { repo_url: repo })]; // as the daemon says it: github_url is only for GitHub
    api.views = { mine: [{ id: 'mine', name: 'My own', layout: { kind: 'leaf', id: 'a', widget: 'kanban', config: {} } }] };
    api.board = { server, more: true, issues: [
      { number: 4, title: 'The door does not open', column: 'uat', labels: [{ name: 'status/uat' }, { name: 'bug', color: '00aabb' }, { name: 'plain' }] },
      { number: 5, title: 'Oil the door', column: 'backlog', labels: [] },
    ] };
    await page.addInitScript(() => localStorage.setItem('ws-default-view-v4', 'mine'));
    await open(page);
    const column = (title: string) => page.locator('.kanban .col').filter({ has: page.locator('.col-label', { hasText: new RegExp(`^${title}$`) }) });
    const door = page.getByTestId('kanban-card').filter({ hasText: 'The door does not open' });
    await expect(column('UAT').getByTestId('kanban-card')).toHaveText(/The door does not open\s*#4\s*bug\s*plain/);
    await expect(column('Backlog').getByText('Oil the door')).toBeVisible();
    await expect(page.locator('.repo-hint')).toHaveText(name);
    await expect(page.getByTestId('kanban-more')).toHaveText(`These are the newest 2 open issues. The older ones are only at ${server}.`);

    await door.dragTo(column('UAT').locator('.col-head')); // where it is already
    await door.dragTo(column('In Progress'));
    await expect(column('In Progress').getByText('The door does not open')).toBeVisible();
    await expect(column('UAT').getByTestId('kanban-card')).toHaveCount(0);
    expect(api.moved).toEqual([{ repo, issue_number: 4, status_label: 'status/in-progress' }]);

    // A refusal says why, and the card stays where it was.
    api.boardError = `The connected account at ${server} (Ada) may not change the issues of this repository.`;
    await door.dragTo(column('Backlog'));
    await expect(page.getByTestId('kanban-error')).toHaveText(api.boardError);
    await expect(column('In Progress').getByText('The door does not open')).toBeVisible();
    expect(api.moved[1]).toEqual({ repo, issue_number: 4, status_label: null });
  });
}

for (const theme of ['dark', 'light'] as const) {
  test(`the words about a repository can be read in the ${theme} theme`, async ({ page }, info) => {
    api.addresses = { 'git@github.com:example/mine.git': { error: 'This address needs an ssh key.', meant: 'https://github.com/example/mine.git' } };
    api.sessions = [agent('reviewer', { cwd: '/state/workspaces/https---github-com-example-mine-git' })];
    const pale: string[] = [];
    const look = async (what: string) => {
      await page.mouse.move(0, 0);
      await page.waitForTimeout(150);
      await page.screenshot({ path: info.outputPath(`${theme}-${what}.png`) });
      pale.push(...(await paleTexts(page, '.wiz')).map((t) => `${what}: ${t}`));
    };
    await open(page, theme);
    await toRepo(page);
    await card(page, 'Gitea').click();
    await look('gitea');
    await card(page, 'By address').click();
    await address(page).fill('git@github.com:example/mine.git');
    await address(page).press('Enter');
    await expect(page.getByRole('alert')).toBeVisible();
    await look('ssh');
    await page.getByRole('button', { name: 'Take ' }).click();
    await expect(page.locator('.picked')).toBeVisible();
    await look('taken');
    await toLaunch(page);
    await expect(page.locator('.same-folder')).toBeVisible();
    await look('same-folder');
    expect(pale).toEqual([]);
  });
}
