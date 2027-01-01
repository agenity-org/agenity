// The teams of a person, in a real browser with the real program (program.ts): Talk stays on
// the team one has chosen, a team is deleted with its agents, an agent is added to the team
// one asked it for, and every agent can be seen.
import { test, expect, type Page } from '@playwright/test';
import { addAgent, sheet } from './start';
import { ofProject, show } from './page';
import { agenity, endAll, notBuilt, soon, type Agenity } from './program';

test.skip(notBuilt, 'the program is not built');
test.afterEach(endAll);

const at = (a: Agenity) => `http://localhost:${a.port}`;
async function call(a: Agenity, method: string, path: string, body?: object) {
  const r = await fetch(`${at(a)}/api/v1/${path}`, { method, body: body && JSON.stringify(body) });
  expect(r.ok, await r.text()).toBe(true);
}
const joins = (a: Agenity, name: string, team: string) => call(a, 'POST', 'sessions', { name, team, agent: 'sovereign-shell', cwd: a.work });
async function opens(page: Page, a: Agenity) {
  await page.goto(at(a) + '/app/#agents');
  await expect(page.locator('.xterm-rows').first()).toBeVisible(soon);
}
/** The Team room, which says of which project it is. */
const room = (page: Page) => page.getByTestId('team-transcript');
const picks = (page: Page, label: string) => page.getByRole('menuitem', { name: label, exact: true }).click();

test('the Team room stays with the project that the person chose last', async ({ page }) => {
  const a = await agenity('none');
  await call(a, 'POST', 'teams', { name: 'empty', topology: 'hub' });
  await joins(a, 'ann', 'solo');
  await joins(a, 'tim', 'trio');
  await opens(page, a);
  await show(page, 'Team room');
  await expect(room(page), 'a project comes before the agents without one').toHaveAttribute('data-team', 'solo');
  for (const team of ['trio', 'solo']) {
    await ofProject(page, team);
    await show(page, 'Agents');
    await expect(room(page)).toHaveCount(0);
    await show(page, 'Team room');
    await expect(room(page)).toHaveAttribute('data-team', team);
    await page.reload();
    await show(page, 'Team room');
    await expect(room(page)).toHaveAttribute('data-team', team);
  }
  // It is gone: the first team that has agents, and not the empty one.
  await call(a, 'DELETE', 'sessions/ann');
  await call(a, 'DELETE', 'teams/solo');
  await page.reload();
  await show(page, 'Team room');
  await expect(room(page)).toHaveAttribute('data-team', 'trio');
});

test('a team is deleted with its agents, after one question that says so', async ({ page }) => {
  const a = await agenity('none');
  await joins(a, 'ann', 'solo');
  await joins(a, 'bob', 'solo');
  await call(a, 'POST', 'teams', { name: 'empty', topology: 'hub' });
  await opens(page, a);
  const row = (team: string) => page.locator('.team-row', { hasText: team });
  const question = page.getByTestId('team-delete-question');

  // An empty team stands in the list too, so that it can be deleted.
  await row('empty').getByLabel('More for team empty').click();
  await picks(page, 'Delete team');
  await expect(question).toContainText('No agent is in it');
  await page.getByRole('dialog').getByRole('button', { name: 'Delete team' }).click();
  await expect(row('empty')).toHaveCount(0);

  await row('solo').locator('.team-label').click({ button: 'right' });
  await picks(page, 'Delete team');
  await expect(question).toContainText('This ends its 2 agents: ann, bob.');
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
  expect(await a.names()).toEqual(['ann', 'bob', 'mine']);
  await page.getByRole('dialog').getByRole('button', { name: 'Delete the team' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete team' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0, soon);
  await expect(row('solo')).toHaveCount(0);
  expect(await a.names()).toEqual(['mine']);
  await show(page, 'Team room');
  await expect(room(page)).toHaveAttribute('data-team', 'default');
});

test('an agent is added to the team one asked it for', async ({ page }) => {
  const a = await agenity('none');
  await joins(a, 'ann', 'solo');
  await opens(page, a);
  await page.getByLabel('More for team solo').click();
  await picks(page, 'Team settings');
  await page.getByRole('dialog').getByRole('button', { name: 'Add an agent' }).click();
  await expect(sheet(page).getByRole('heading', { level: 2 })).toHaveText('Add an agent to solo');
  await expect(sheet(page).getByRole('checkbox', { name: 'Finance Manager' })).toBeVisible(); // what the daemon says
  await sheet(page).getByLabel('close').click();
  await expect(sheet(page)).toHaveCount(0);
  // The next time it opens for the team that was asked.
  await addAgent(page);
  await expect(sheet(page).getByRole('heading', { level: 2 })).toHaveText('Add an agent');
  const r = await fetch(`http://localhost:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'bob', agent: 'sovereign-shell', team: 'solo', roles: ['qa-engineer'], beside: 'ann' }) });
  expect(r.status, await r.clone().text()).toBe(201);
  expect(await r.json()).toMatchObject({ team: 'solo', role: 'qa-engineer', cwd: a.work });
  const { agents } = await (await fetch(`http://localhost:${a.port}/api/v1/economy`)).json();
  expect(agents.find((one: any) => one.name === 'bob')).toMatchObject({ roles: ['qa-engineer'] });
});

test('a fifth agent is shown by a click on its name', async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 }); // room for four that one can read
  const a = await agenity('none');
  for (const name of ['ann', 'bob', 'cat', 'dan']) await joins(a, name, 'default');
  await opens(page, a);
  const panes = page.locator('.leaf .agent-pill');
  await expect(panes).toHaveCount(4, soon);
  const shown = async () => (await panes.allInnerTexts()).join(' ');
  const all = ['ann', 'bob', 'cat', 'dan', 'mine'];
  const before = await shown();
  const fifth = all.find((name) => !before.includes(name))!;
  await page.locator('.srow', { hasText: fifth }).click();
  await expect.poll(shown).toContain(fifth);
  await expect(panes).toHaveCount(4);
  await expect(page.getByRole('status').filter({ hasText: /./ })).toHaveText(new RegExp(`^${fifth} is shown in place of `));
  // The one that went comes back the same way, and nobody stands there twice.
  const now = await shown();
  const gone = all.find((name) => !now.includes(name))!;
  await page.locator('.srow', { hasText: gone }).click();
  await expect.poll(shown).toContain(gone);
  expect(await shown()).toContain(fifth);
});

test('Talk says who gets the message before it is sent', async ({ page }) => {
  const a = await agenity('none');
  await joins(a, 'ann', 'solo');
  await joins(a, 'bob', 'solo');
  await opens(page, a);
  await ofProject(page, 'solo');
  await show(page, 'Team room');
  const compose = page.getByTestId('transcript-compose'), to = page.getByTestId('goes-to');
  await compose.fill('@everyone hello');
  await expect(to).toHaveText('→ @ann, @bob');
  await compose.fill('@bob hello');
  await expect(to).toHaveText('→ @bob');
  await compose.fill('@zoe hello');
  await expect(to).toHaveText('No agent has the name @zoe.');
  await expect(page.getByText('Will wake')).toHaveCount(0);
  await joins(a, 'cid', 'others');
  await compose.fill('');
  await expect(async () => { // the page hears of the third one a moment later
    await compose.press('Control+A');
    await compose.pressSequentially('@');
    await expect(page.getByTestId('mention-item')).toHaveText(['@ann', '@bob', '@everyone', '@mine', '@cid'], { timeout: 500 });
  }).toPass(soon);
});
