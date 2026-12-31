// GitHub from the first click to the first push, with the real program and a GitHub that refuses what the real one
// refuses (internal/githubapp/githubapptest). The page and the program have to mean the same with each word between them.
import { execFileSync, spawn } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { test, expect } from '@playwright/test';
import { endAll, notBuilt, program, soon } from './program';
import { bar, openSettings } from './page';

test.skip(notBuilt, 'the program is not built');
test.describe.configure({ timeout: 240_000 });
test.afterEach(endAll);

// What the agent does first, in the clone of its project: it pushes, and tries the repository beside it.
const WORK = `if git rev-parse --git-dir > /dev/null 2>&1 && [ ! -e "$HOME/did" ]; then
  export GIT_TERMINAL_PROMPT=0
  git -c user.name=a -c user.email=a@example.org commit -q --allow-empty -m first > "$HOME/said" 2>&1
  git push -q origin HEAD:refs/heads/first >> "$HOME/said" 2>&1; echo "push $?" >> "$HOME/said"
  git ls-remote --heads origin >> "$HOME/said" 2>&1
  git ls-remote "$(git remote get-url origin | sed s/shop/bank/)" >> "$HOME/said" 2>&1; echo "other $?" >> "$HOME/said"
  mv "$HOME/said" "$HOME/did"
fi
`;

test('a person connects an organization, and an agent there pushes with a login for its own repository', async ({ page }, info) => {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(e.message));
  const a = await program('none', {}, WORK);
  const there = join(a.home, 'github'), at = join(a.home, 'github.at');
  execFileSync('go', ['test', '-c', '-o', there, './internal/githubapp'], { cwd: fileURLToPath(new URL('../..', import.meta.url)) });
  const hub = spawn(there, ['-test.run', 'TestGitHubForABrowser', '-test.timeout', '10m'], { env: { ...process.env, AGENITY_TEST_GITHUB_AT: at }, stdio: 'ignore' });
  try {
    await expect.poll(() => existsSync(at) && readFileSync(at, 'utf8'), soon).toMatch(/^http/);
    const hubAt = readFileSync(at, 'utf8'), host = new URL(hubAt).host;

    await page.goto(`http://127.0.0.1:${a.port}/app/`);
    await expect(bar(page)).toBeVisible(soon);
    await openSettings(page, 'Accounts');
    const git = page.getByTestId('setup-git');
    if (await git.getByRole('button', { name: 'Add a Git account' }).isVisible()) await git.getByRole('button', { name: 'Add a Git account' }).click();
    await git.getByRole('group').getByRole('button', { name: 'GitHub' }).click();
    await git.getByRole('radio', { name: 'Those of an organization' }).check();
    await git.getByLabel('Name of the organization').fill('acme');
    await git.getByLabel('Address of your server, if it is not github.com').fill(hubAt);
    await git.getByRole('button', { name: 'Go to GitHub' }).click();
    await page.getByRole('link', { name: 'Create' }).click(soon);
    await page.getByRole('link', { name: 'Install for acme/shop' }).click(soon);

    const row = git.getByRole('listitem').filter({ hasText: `acme at ${host}` }).first();
    await expect(row).toContainText('Agenity may work in one repository of acme.', soon);
    await expect(git.getByRole('status')).toHaveText('GitHub is connected.');
    await expect(row.getByRole('link', { name: 'acme/shop' })).toHaveAttribute('href', `${hubAt}/acme/shop`);
    await expect(row.getByRole('link', { name: `Add or take away at ${host}` })).toHaveAttribute('href', new RegExp(`^${hubAt}/organizations/acme/settings/installations/\\d+$`));
    await expect(row.locator('.bad')).toHaveCount(0);
    for (const width of [1360, 390]) {
      await page.setViewportSize({ width, height: 860 });
      await row.scrollIntoViewIfNeeded();
      await page.screenshot({ path: info.outputPath(`github-real-${width}.png`) });
    }

    const { apps } = await (await fetch(`http://127.0.0.1:${a.port}/api/v1/git-apps`)).json();
    const started = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'mine', agent: 'sovereign-shell', provider_id: apps[0].id, clone_url: `${hubAt}/acme/shop.git`, team: 'shop' }) });
    expect(started.status, await started.text()).toBe(201);
    await expect.poll(() => existsSync(join(a.home, 'did')), { timeout: 60_000 }).toBe(true);
    const did = readFileSync(join(a.home, 'did'), 'utf8');
    expect(did).toContain('push 0');
    expect(did).toMatch(/[0-9a-f]{40}\s+refs\/heads\/first/);
    expect(did).not.toContain('other 0');

    await row.getByRole('button', { name: 'Look again at acme' }).click();
    await expect(row.getByRole('list', { name: 'Repositories of acme' }).getByRole('listitem').filter({ hasText: 'acme/shop' })).toContainText('a project here', soon);
    await expect(row.getByRole('link', { name: 'Make the rule for acme/shop' })).toHaveAttribute('href', `${hubAt}/acme/shop/settings/rules`);
    await row.getByRole('checkbox', { name: /Agents may change workflows/ }).check();
    await expect.poll(async () => (await (await fetch(`http://127.0.0.1:${a.port}/api/v1/git-apps`)).json()).apps[0].workflows).toBe(true);
    expect(errors, 'errors on the page').toEqual([]);
  } finally { hub.kill(); }
});
