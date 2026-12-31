import { expect, type Page } from '@playwright/test';

/** The sheet for one more agent in a team. */
export const sheet = (page: Page) => page.getByTestId('add-agent');

/** Opens it from the menu of the team. */
export async function addAgent(page: Page, team = 'default') {
  const more = page.getByLabel(team === 'default' ? 'More for the agents without a project' : `More for team ${team}`), agents = page.getByTestId('phone-tabs').getByRole('tab', { name: 'Agents' });
  await expect(more.or(agents).first()).toBeVisible();
  if (!(await more.isVisible())) await agents.click();
  await more.click();
  await page.getByRole('menuitem', { name: 'Add an agent' }).click();
  await expect(sheet(page)).toBeVisible();
}
