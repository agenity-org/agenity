// The window with the settings of a team, in a real browser with the real program
// (program.ts): a change that is refused leaves it open and says why.
import { test, expect } from '@playwright/test';
import { agenity, dashboard, endAll, notBuilt } from './program';

test.skip(notBuilt, 'the program is not built');
test.afterEach(endAll);

test('a name that another team has is refused, and the window says so', async ({ page }) => {
  const a = await agenity('none');
  const url = `http://localhost:${a.port}`;
  const post = async (path: string, body: object) => {
    const r = await fetch(`${url}/api/v1/${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    expect(r.ok, await r.text()).toBe(true);
  };
  await post('teams', { name: 'other', topology: 'hub' });
  await post('teams', { name: 'default', topology: 'hub' });
  await dashboard(page, a, url);
  await page.locator('.team-label', { hasText: 'Without a project' }).click({ button: 'right' });
  await page.getByText('Team settings').click();
  const window = page.getByRole('dialog');
  await window.getByRole('button', { name: 'Its name and how its agents talk' }).click();
  await window.getByLabel('Team name').fill('other');
  await window.getByRole('button', { name: 'Save' }).click();
  await expect(window.getByRole('alert')).toContainText('other');
  await window.getByLabel('Team name').fill('mine-now');
  await window.getByRole('button', { name: 'Save' }).click();
  await expect(window).toHaveCount(0);
  await expect(page.getByText('mine-now').first()).toBeVisible();
});
