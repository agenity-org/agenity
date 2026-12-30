// The frame of the page: the bar with the views, the menu, the settings. The answers of the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, inPane, menu, openSettings, view } from './page';
import { agent, standIn, type StandIn } from './stand-in';

let api: StandIn;
let pageErrors: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop', repo_url: 'https://github.com/example/app' }), agent('ben', { team: 'shop' })];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});
async function open(page: Page, theme = 'light', phone = false) {
  if (phone) await page.setViewportSize({ width: 390, height: 780 });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(api.url + '/app/');
  await bar(page).waitFor();
}
const names = (page: Page) => page.getByRole('tablist', { name: 'Views' }).getByRole('tab');
const settings = (page: Page) => page.getByRole('dialog', { name: 'Settings' });

test('the views stand on the left, for every day first, and the keys go through them', async ({ page }) => {
  await open(page);
  await expect(names(page)).toHaveText(['Home', 'Chat', 'Project', 'Team room', 'Board', 'Agents', 'Terminal', 'Changes'].map((name) => new RegExp(`^\\s*${name}\\s*$`)));
  await expect(view(page, 'Home')).toHaveAttribute('aria-selected', 'true');
  await view(page, 'Chat').focus();
  await page.keyboard.press('ArrowDown');
  await expect(view(page, 'Project')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(view(page, 'Project')).toHaveAttribute('aria-selected', 'true');
  // Only the signs: the names are still there for who does not see them, and it stays so.
  await page.getByRole('button', { name: 'Only the signs' }).click();
  expect((await bar(page).boundingBox())!.width).toBeLessThan(70);
  await page.reload();
  await expect(page.getByRole('button', { name: 'Show the names' })).toBeVisible();
  await view(page, 'Board').click();
  await expect(page.getByTestId('board')).toBeVisible();
});

test('a view can be added, named, deleted, and the usual ones come back', async ({ page }) => {
  await open(page);
  await page.getByRole('button', { name: 'Add a view' }).click();
  await expect(names(page)).toHaveCount(9);
  await names(page).last().dblclick();
  await page.keyboard.press('ControlOrMeta+a');
  await page.keyboard.type('Mine');
  await page.keyboard.press('Enter');
  await expect(names(page).last()).toHaveText('Mine');
  await view(page, 'Board').click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Delete' }).click();
  await expect(view(page, 'Board')).toHaveCount(0);
  await menu(page, 'The usual views');
  await expect(view(page, 'Board')).toHaveCount(1);
  await expect(view(page, 'Mine')).toHaveCount(1); // what a person made stays
});

test('what a person had before 0.32 stands in the new order, with what they changed', async ({ page }) => {
  const pane = (widget: string) => ({ kind: 'leaf', id: widget, widget, config: {} });
  const two = (kind: string, a: object, b: object) => ({ kind, id: kind + Math.random(), ratio: 0.3, a, b });
  const old = [
    { id: 'a', name: 'Chat', layout: pane('chat') }, { id: 'b', name: 'Work', layout: two('h', pane('sessions'), pane('inspector')) },
    { id: 'c', name: 'Team room', layout: two('h', pane('sessions'), pane('transcript')) }, { id: 'd', name: 'Board', layout: two('h', pane('kanban'), pane('sessions')) },
    { id: 'e', name: 'My corner', layout: pane('events') },
  ];
  await page.addInitScript((w) => { if (localStorage.getItem('ws-workspaces-v6')) return; for (const k of ['changes', 'project', 'chat']) localStorage.setItem(`ws-${k}-tab`, 'added'); localStorage.setItem('ws-workspaces-v6', w); }, JSON.stringify(old));
  await open(page);
  await expect(names(page)).toHaveText(['Home', 'Chat', 'Team room', 'Board', 'Agents', 'My corner']);
  await view(page, 'Team room').click();
  await expect(page.locator('.leaf')).toHaveCount(1); // nobody had changed it
  await view(page, 'Board').click();
  await expect(page.locator('.leaf')).toHaveCount(2); // the person's own arrangement
});

test('on a phone the views are below, and the menu holds the others', async ({ page }) => {
  await open(page, 'light', true);
  await expect(names(page)).toHaveText(['Home', 'Chat', 'Project', 'Team room', 'Board']);
  const b = (await bar(page).boundingBox())!;
  expect(Math.round(b.y + b.height)).toBe(780);
  for (const t of await names(page).all()) expect((await t.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await menu(page, 'Agents');
  await expect(page.locator('.srow')).toHaveCount(2);
  await menu(page, 'New work');
  await expect(page.getByTestId('ws-start')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
});

test('a phone opens on the Chat when the view of last time has nothing to show', async ({ page }, info) => {
  const last = async (name: string) => { // opened, and then the page is loaded again
    if (await view(page, name).count()) await view(page, name).click(); else await menu(page, name);
    await expect(page.getByTestId('chat')).toHaveCount(0);
    await page.reload();
    await bar(page).waitFor();
  };
  await open(page, 'light', true);
  // There is something to see: the page stays where the person was.
  await last('Terminal');
  await expect(page.locator('.leaf .agent-pill')).toContainText('ann');
  await last('Board');
  await expect(page.getByText('The first issue')).toBeVisible();

  // The agents have stopped, and a terminal has nobody to show.
  api.sessions = api.sessions.map((s) => ({ ...s, live: false, coming_back: { state: 'stopped' } }));
  for (const name of ['Terminal', 'Changes']) {
    await last(name);
    await expect(page.getByTestId('chat'), name).toBeVisible();
  }
  await expect(view(page, 'Chat')).toHaveAttribute('aria-selected', 'true');
  await page.screenshot({ path: info.outputPath('phone-opens.png') });
  await last('Agents'); // it lists them, and there they are started again
  await expect(page.locator('.srow')).toHaveCount(2);

  // Nobody is there any more but Agenity itself.
  api.sessions = [];
  api.itself = {};
  for (const name of ['Agents', 'Project', 'Board', 'Team room']) {
    await last(name);
    await expect(page.getByTestId('chat'), name).toBeVisible();
  }
  // Who asks for a view by its address or in the bar gets it.
  await page.goto(api.url + '/favicon.svg');
  await page.goto(api.url + '/app/#project');
  await expect(page.getByTestId('project-page')).toBeVisible();
  // A wide page stays where it was.
  await page.setViewportSize({ width: 1400, height: 900 });
  await page.reload();
  await expect(page.getByTestId('project-page')).toBeVisible();
  await page.waitForTimeout(1000);
  await expect(page.getByTestId('project-page')).toBeVisible();
});

test('on a phone the settings are a list, and each section has the whole screen', async ({ page }) => {
  await open(page, 'dark', true);
  await openSettings(page);
  await expect(settings(page).getByRole('button', { name: 'Roles' })).toBeVisible();
  await expect(settings(page).getByRole('heading', { name: 'Appearance' })).toBeHidden();
  await settings(page).getByRole('button', { name: 'Appearance' }).click();
  await expect(settings(page).getByRole('heading', { name: 'Appearance' })).toBeVisible();
  await expect(settings(page).getByRole('button', { name: 'Roles' })).toBeHidden();
  await settings(page).getByRole('button', { name: 'Settings', exact: true }).click();
  await settings(page).getByRole('button', { name: 'Close the settings' }).click();
  await expect(settings(page)).toHaveCount(0);
});

test('a role takes and gives up a skill, and a refusal is said', async ({ page }) => {
  let refuse = false; const saved: object[] = [];
  const skills = [{ id: 'tests', name: 'Tests first', description: 'x', sort_order: 1 }, { id: 'review', name: 'Review', description: 'y', sort_order: 2 }];
  await page.route('**/api/v1/skills', (r) => r.fulfill({ json: skills }));
  await page.route('**/api/v1/roles', (r) => r.fulfill({ json: [{ id: 'qa', name: 'QA Engineer', category: 'quality', description: 'Finds what is wrong.', default_skills: ['tests'], sort_order: 1 }] }));
  await page.route('**/api/v1/roles/qa', (r) => { if (refuse) return r.fulfill({ status: 409, json: { error: 'The role is in use.' } }); saved.push(r.request().postDataJSON()); return r.fulfill({ json: {} }); });
  await open(page);
  await openSettings(page, 'Roles');
  const role = settings(page).locator('details');
  await expect(role).toContainText('Tests first');
  await role.locator('summary').click();
  await role.getByLabel('Review').check();
  await expect(role.locator('summary')).toContainText('Tests first, Review');
  await role.getByLabel('Tests first').uncheck();
  await expect.poll(() => saved).toEqual([{ default_skills: ['tests', 'review'] }, { default_skills: ['review'] }]);
  refuse = true;
  await role.getByLabel('Tests first').click();
  await expect(settings(page).getByRole('alert')).toContainText('The role is in use.');
  await expect(role.locator('summary')).not.toContainText('Tests first');
});

test('the rules of a project are read, changed and saved', async ({ page }) => {
  let rules = 'Write tests first.';
  await page.route('**/api/v1/teams/shop/canon', (r) => { if (r.request().method() === 'PUT') rules = r.request().postDataJSON().body; return r.fulfill({ json: { body: rules } }); });
  api.teams = [{ name: 'shop' }] as any;
  await open(page);
  await openSettings(page, 'Project rules');
  const text = settings(page).getByRole('textbox', { name: 'Rules of shop' });
  await expect(text).toHaveValue('Write tests first.');
  await expect(settings(page).getByRole('button', { name: 'Save' })).toBeDisabled();
  await text.fill('Ask before you change a price.');
  await settings(page).getByRole('button', { name: 'Save' }).click();
  await expect(settings(page).getByRole('status')).toContainText('Saved.');
  expect(rules).toBe('Ask before you change a price.');
});

for (const theme of ['light', 'dark']) test(`every view and every section can be read, ${theme}`, async ({ page }) => {
  test.slow();
  await open(page, theme);
  for (const t of await names(page).all()) { await t.click(); await page.mouse.move(700, 5); await page.waitForTimeout(250); for (const part of ['.rail', '.page']) expect(await paleTexts(page, part), await t.innerText()).toEqual([]); }
  await openSettings(page);
  for (const part of await settings(page).locator('.nav-item').all()) { await part.click(); await page.waitForTimeout(250); expect(await paleTexts(page, '.settings-overlay'), await part.innerText()).toEqual([]); }
});

test('a pane has one menu, and the last one of a view cannot be closed', async ({ page }) => {
  await open(page);
  await view(page, 'Terminal').click();
  await expect(page.locator('.leaf')).toHaveCount(2);
  await inPane(page.locator('.leaf').first(), 'Close pane');
  await expect(page.locator('.leaf')).toHaveCount(1);
  await page.locator('.leaf').getByRole('button', { name: /^More for the pane/ }).click();
  await expect(page.getByRole('menuitem', { name: 'Close pane' })).toBeDisabled();
});

test('while it is set up for the first time, the bar has no views', async ({ page }) => {
  api.sessions = [];
  api.isNew = true;
  api.providers = [];
  await open(page);
  await expect(page.getByTestId('setup')).toBeVisible();
  await expect(names(page)).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'New work' })).toHaveCount(0);
  await openSettings(page); // these are there from the beginning
  await expect(settings(page)).toBeVisible();
});
for (const phone of [false, true]) {
  test(`Agenity itself is there to speak with, also when the only Git account is gone, ${phone ? 'on a phone' : 'on a wide page'}`, async ({ page }) => {
    api.sessions = [];
    api.isNew = true;
    api.builtin = false;
    api.providers = [];
    api.claude = [{ id: 'c1', label: 'my account' }];
    api.chosen.finished = true;
    api.itself = { state: 'works' };
    await open(page, 'light', phone);
    await expect(page.getByTestId('chat-box')).toBeVisible();
    // A view of the agents, of which there are none, asks for what is missing. The way back stays, also after a reload.
    if (phone) await menu(page, 'Agents');
    else await view(page, 'Agents').click();
    await expect(page.getByTestId('setup')).toBeVisible();
    await page.reload();
    await expect(page.getByTestId('setup')).toBeVisible();
    await view(page, 'Chat').click();
    await expect(page.getByTestId('chat-box')).toBeVisible();
    await expect(page.getByTestId('setup')).toHaveCount(0);
  });
}
