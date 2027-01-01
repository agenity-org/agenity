// What a person does with an agent (restart, start fresh, stop, start, delete, rename),
// in a real browser. The first part needs only the built page, the second the real
// program (program.ts).
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { agenity, endAll, notBuilt, soon } from './program';
import { show } from './page';

const row = (page: Page, name: string) => page.locator('.srow', { has: page.getByText(name, { exact: true }) });
const pane = (page: Page, name: string) => page.locator(`.term-pane[data-agent="${name}"]`);
const question = (page: Page) => page.getByRole('dialog');
const entries = (page: Page) => page.getByRole('menu').getByRole('menuitem').allInnerTexts();
async function pick(page: Page, name: string, entry: string) {
  await row(page, name).click({ button: 'right' });
  await page.getByRole('menuitem', { name: entry, exact: true }).click();
}

test.describe('with a stand-in for the daemon', () => {
  let api: StandIn;
  let typed: Record<string, string>; // what arrived, by agent
  let pageErrors: string[];
  const calls = () => api.calls.filter((c) => /^(POST|DELETE) .*\/sessions/.test(c));

  test.beforeEach(async ({ page }) => {
    api = await standIn();
    typed = {};
    pageErrors = [];
    page.on('pageerror', (e) => pageErrors.push(e.message));
    await page.routeWebSocket(/\/attach/, (ws) => {
      const url = new URL(ws.url()), name = url.pathname.split('/').at(-2)!;
      ws.send(JSON.stringify({ type: 'from', run: url.searchParams.get('run'), at: 0 }));
      ws.send(Buffer.from(`I am ${name}, ${url.searchParams.get('run')}\r\n`));
      ws.onMessage((m) => { if (!String(m).startsWith('{')) typed[name] = (typed[name] || '') + m; });
      ws.onClose(() => ws.close());
    });
  });
  test.afterEach(async () => {
    await api.close();
    expect(pageErrors, 'errors on the page').toEqual([]);
  });
  async function open(page: Page) {
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.goto(api.url + '/app/#agents');
    await expect(page.locator('.srow')).toHaveCount(api.sessions.length);
  }

  test('a stopped agent for which there is no memory', async ({ page }) => {
    const says = 'This installation is too small for one more agent, because all its agents share one memory. Six agents run, and 210 MB of memory are left beside what they need. One more needs 370 MB.';
    api.sessions = [agent('one', { live: false, coming_back: { state: 'stopped' } }), agent('three')];
    api.noMemory = { error: `${says} Until then, stop one that has finished and start this one.`, anyway: false };
    api.memoryLow = 'The memory here is nearly used up.';
    await open(page);
    await expect(page.getByRole('status').filter({ hasText: 'The memory here is nearly used up.' })).toBeVisible();
    await pick(page, 'one', 'Start');
    await expect(page.getByRole('status').filter({ hasText: says })).toBeVisible();
    await expect(question(page)).toHaveCount(0);

    api.noMemory = { error: `${says} Until then, stop one that has finished, or start this one all the same: then all of them get slower.`, anyway: true };
    api.memoryLow = '';
    await pick(page, 'one', 'Start');
    await expect(question(page)).toContainText('then all of them get slower');
    await question(page).getByRole('button', { name: 'Cancel' }).click();
    await expect(row(page, 'one')).toContainText('Stopped');
    await pick(page, 'one', 'Start');
    await question(page).getByRole('button', { name: 'Start it anyway' }).click();
    await expect(row(page, 'one')).not.toContainText('Stopped');
    await expect(page.getByText('The memory here is nearly used up.')).toHaveCount(0);
    const start = 'POST /api/v1/sessions/one/start';
    expect(calls()).toEqual([start, start, start, start]);
    expect(api.asked.filter((a) => a.endsWith('/sessions/one/start?anyway=true'))).toHaveLength(1);
  });

  test('what a person wants all the same goes out by its name', async ({ page }) => {
    api.sessions = [agent('one', { live: false, coming_back: { state: 'stopped' } }), agent('three')];
    api.noMemory = { error: 'This agent would run in the container of Agenity itself, and it could read the keys of steps. You can start it here all the same.', anyway: 'reads' };
    await open(page);
    await pick(page, 'one', 'Start');
    await expect(question(page)).toContainText('it could read the keys of steps');
    await question(page).getByRole('button', { name: 'Start it anyway' }).click();
    await expect(row(page, 'one')).not.toContainText('Stopped');
    expect(api.asked.filter((a) => a.includes('/sessions/one/start')).at(-1)).toMatch(/\/start\?anyway=reads$/);
  });

  test('a stopped agent stays in the list, grey, and is started again', async ({ page }) => {
    api.sessions = [agent('one'), agent('three')];
    await open(page);
    await expect(row(page, 'one')).not.toContainText('Stopped');
    await row(page, 'one').click({ button: 'right' });
    expect(await entries(page)).toEqual(['Continue with …', 'Restart', 'Start fresh', 'Stop', 'Delete', 'Agent settings', 'Team settings']);
    await page.getByRole('menuitem', { name: 'Stop', exact: true }).click();
    await expect(page.getByText('one is stopped.')).toBeVisible();
    await expect(row(page, 'one')).toContainText('Stopped');
    await expect(row(page, 'one')).toHaveClass(/\boff\b/);
    await expect(pane(page, 'one')).toHaveCount(0);
    expect(calls()).toEqual(['POST /api/v1/sessions/one/stop']);

    await row(page, 'one').click({ button: 'right' });
    expect(await entries(page)).toEqual(['Continue with …', 'Start', 'Start fresh', 'Delete', 'Agent settings', 'Team settings']);
    await page.getByRole('menuitem', { name: 'Start', exact: true }).click();
    await expect(pane(page, 'one')).toContainText('I am one');
    await expect(row(page, 'one')).not.toContainText('Stopped');
    expect(calls().slice(1)).toEqual(['POST /api/v1/sessions/one/start']);
  });

  test('before an agent without a repository is deleted, the question says where its files are', async ({ page }, info) => {
    const cwd = '/data/workspaces/one.files';
    api.sessions = [agent('one', { cwd, own_folder: true }), agent('three', { repo_url: 'https://git.example.org/ann/page' })];
    await open(page);
    await pick(page, 'one', 'Delete');
    await expect(question(page)).toContainText(`The files it made stay in ${cwd}, where Agenity runs. To have them on your computer, use “Download all” under Changes first.`);
    await page.screenshot({ path: info.outputPath('delete.png') });
    await page.keyboard.press('Escape');
    await pick(page, 'three', 'Delete');
    await expect(question(page)).toContainText('The files it worked on stay.');
    await expect(question(page)).not.toContainText('Download all');
    await page.keyboard.press('Escape');
    await row(page, 'three').click();
    await expect(page.locator('.fact', { hasText: 'Folder' })).toHaveCount(0); // this one has a repository
    await row(page, 'one').click();
    await expect(page.locator('.fact', { hasText: 'Folder' })).toHaveText('Folder' + cwd);
    await page.screenshot({ path: info.outputPath('facts.png') });
  });

  test('a click on a stopped agent takes the pane of no other one', async ({ page }) => {
    api.sessions = [agent('one'), agent('three')];
    await open(page);
    await pick(page, 'three', 'Stop');
    await expect(row(page, 'three')).toContainText('Stopped');
    await expect(pane(page, 'three')).toHaveCount(0);
    await row(page, 'three').click();
    await expect(page.getByText('three is stopped. Choose Start in its menu')).toBeVisible();
    await expect(row(page, 'three')).toHaveClass(/is-sel/);
    await expect(pane(page, 'one')).toContainText('I am one');
    await pick(page, 'three', 'Start');
    await expect(pane(page, 'three')).toContainText('I am three');
    await expect(pane(page, 'one')).toContainText('I am one');
  });

  test('a restart asks nothing, a new beginning and the end for good ask first', async ({ page }) => {
    api.sessions = [agent('one'), agent('three')];
    await open(page);
    await pick(page, 'one', 'Restart');
    await expect(page.getByText('one is restarted.')).toBeVisible();
    await expect(question(page)).toHaveCount(0);
    expect(calls()).toEqual(['POST /api/v1/sessions/one/restart']);

    for (const no of ['Cancel', 'Escape']) {
      for (const [entry, says] of [['Start fresh', 'forgets this conversation'], ['Delete', 'out of the list']]) {
        await pick(page, 'one', entry);
        await expect(question(page)).toContainText(says);
        await expect(question(page)).toContainText('stay.');
        const box = (await question(page).boundingBox())!, size = page.viewportSize()!;
        expect(Math.abs(box.x + box.width / 2 - size.width / 2)).toBeLessThan(10); // in the middle
        expect(Math.abs(box.y + box.height / 2 - size.height / 2)).toBeLessThan(10);
        await expect(question(page).getByRole('button', { name: 'Cancel' })).toBeFocused();
        if (no === 'Cancel') await question(page).getByRole('button', { name: no }).click(); else await page.keyboard.press(no);
        await expect(question(page)).toHaveCount(0);
      }
    }
    expect(calls()).toHaveLength(1);

    await pick(page, 'one', 'Start fresh');
    await question(page).getByRole('button', { name: 'Start fresh' }).click();
    await expect(page.getByText('one begins anew.')).toBeVisible();
    await pick(page, 'one', 'Delete');
    await question(page).getByRole('button', { name: 'Delete' }).click();
    await expect(row(page, 'one')).toHaveCount(0);
    expect(calls().slice(1)).toEqual(['POST /api/v1/sessions/one/start-fresh', 'DELETE /api/v1/sessions/one']);
  });

  test('an agent that cannot go on with its conversation is asked about', async ({ page }) => {
    api.sessions = [agent('one', { agent: 'codex' })];
    await open(page);
    for (const entry of ['Restart', 'Stop']) {
      await pick(page, 'one', entry);
      await expect(question(page)).toContainText('one cannot go on with its conversation');
      await page.keyboard.press('Escape');
    }
    expect(calls()).toEqual([]);
  });

  test('an agent in a container of its own whose work cannot be saved goes on, until the person says it may be lost', async ({ page }) => {
    api.sessions = [agent('one', { where: 'kubernetes', team: 'solo' }), agent('two', { team: 'solo' }), agent('three')];
    api.notKept = 'one goes on, because its work could not be saved and would end with its container: the Git server does not answer';
    await open(page);
    for (const [entry, yes, not, call] of [['Stop', 'Stop it anyway', 'was not stopped', 'POST /api/v1/sessions/one/stop'], ['Restart', 'Restart it anyway', 'was not restarted', 'POST /api/v1/sessions/one/restart']]) {
      const before = calls().length;
      await pick(page, 'one', entry);
      await expect(question(page)).toContainText(`${entry} one anyway?`);
      await expect(question(page)).toContainText('One goes on, because its work could not be saved and would end with its container: the Git server does not answer.');
      await expect(page.getByText(`one ${not}.`)).toBeVisible();
      await question(page).getByRole('button', { name: 'Cancel' }).click();
      expect(calls().slice(before)).toEqual([call]);
      expect(yes).toBeTruthy();
    }
    await pick(page, 'one', 'Restart');
    await question(page).getByRole('button', { name: 'Restart it anyway' }).click();
    await expect(page.getByText('one is restarted.')).toBeVisible();

    api.notKept = 'this of one is nowhere else, and it goes away with the agent: late.go, .env';
    await pick(page, 'one', 'Delete');
    await expect(question(page)).toContainText('Its commits stay at the Git server.');
    await expect(question(page)).not.toContainText('The files it worked on stay.');
    await question(page).getByRole('button', { name: 'Delete' }).click();
    await expect(question(page)).toContainText('Delete one anyway?');
    await expect(question(page)).toContainText('This of one is nowhere else, and it goes away with the agent: late.go, .env.');
    await question(page).getByRole('button', { name: 'Cancel' }).click();
    await expect(row(page, 'one')).toHaveCount(1);

    // The same with its team.
    await page.locator('.team-row', { hasText: 'solo' }).locator('.team-label').click({ button: 'right' });
    await page.getByRole('menuitem', { name: 'Delete team', exact: true }).click();
    await expect(page.getByTestId('team-delete-question')).toContainText('Of an agent in a container of its own the commits stay, and you read first what else goes away.');
    await page.getByRole('dialog').getByRole('button', { name: 'Delete team', exact: true }).click();
    await expect(page.getByRole('dialog')).toContainText('one: This of one is nowhere else, and it goes away with the agent: late.go, .env.');
    await expect(row(page, 'one')).toHaveCount(1);
    await expect(row(page, 'two')).toHaveCount(0);
    await page.getByRole('dialog').getByRole('button', { name: 'Delete team anyway' }).click();
    await expect(row(page, 'one')).toHaveCount(0);
  });

  test('Details offers the same', async ({ page }) => {
    api.sessions = [agent('one'), agent('three')];
    await open(page);
    await row(page, 'one').click();
    const details = page.locator('.inspector');
    await details.getByRole('button', { name: 'Stop', exact: true }).click();
    await expect(details.locator('.state')).toHaveText('stopped');
    await expect(details).toContainText('It is stopped. Start it to go on.');
    await details.getByRole('button', { name: 'Start', exact: true }).click();
    await expect(details.locator('.state')).toHaveText('live');
    await details.getByRole('button', { name: 'Restart', exact: true }).click();
    await expect.poll(calls).toHaveLength(3);
    await details.getByRole('button', { name: 'Delete', exact: true }).click();
    await question(page).getByRole('button', { name: 'Cancel' }).click();
    expect(calls()).toEqual(['stop', 'start', 'restart'].map((what) => `POST /api/v1/sessions/one/${what}`));
    await expect(page.getByRole('button', { name: 'Pause' })).toHaveCount(0);
  });

  test('one that ended by itself is a stopped one, and says why', async ({ page }) => {
    const ended = { live: false, coming_back: { state: 'stopped', reason: 'it ended by itself. Start it to go on.' } };
    api.sessions = [agent('one', ended), agent('three')];
    await open(page);
    await expect(row(page, 'one')).toContainText('Stopped');
    await row(page, 'one').click();
    const details = page.locator('.inspector');
    await expect(details.locator('.state')).toHaveText('stopped');
    await expect(details).toContainText('It is stopped: it ended by itself. Start it to go on.');
    await details.getByRole('button', { name: 'Start', exact: true }).click();
    await expect(pane(page, 'one')).toContainText('I am one');
    await expect(details.locator('.state')).toHaveText('live');
    expect(calls()).toEqual(['POST /api/v1/sessions/one/start']);
  });

  test('one whose program ended with an error can be started, started fresh and deleted', async ({ page }) => {
    api.sessions = [agent('one', { exited: true }), agent('three')];
    await open(page);
    await row(page, 'one').click({ button: 'right' });
    expect(await entries(page)).toEqual(['Continue with …', 'Start', 'Start fresh', 'Delete', 'Agent settings', 'Team settings']);
    for (const name of ['Start fresh', 'Delete']) await expect(page.getByRole('menuitem', { name, exact: true })).toBeEnabled();
    await page.getByRole('menuitem', { name: 'Start', exact: true }).click();
    await expect(pane(page, 'one')).toContainText('I am one');
    expect(calls()).toEqual(['POST /api/v1/sessions/one/start']);
    await row(page, 'one').click({ button: 'right' });
    expect((await entries(page)).slice(1, 4)).toEqual(['Restart', 'Start fresh', 'Stop']);
  });

  test('what the daemon refuses is said', async ({ page }) => {
    api.sessions = [agent('one')];
    await open(page);
    api.refuses = { code: 409, error: 'one is just being started. Try again in a moment' };
    await pick(page, 'one', 'Stop');
    await expect(page.getByText('One is just being started. Try again in a moment.')).toBeVisible();
    await expect(row(page, 'one')).not.toContainText('Stopped');
  });

  test('a restarted agent keeps its pane, and the person writes on to it', async ({ page }) => {
    const age = (name: string, second: number) => agent(name, { agent_created_at: `2026-01-01T00:00:0${second}Z` });
    api.sessions = [age('first', 1), age('second', 2), age('third', 3)];
    api.startTakes = 3500; // so long that the page asks for the list meanwhile
    await page.setViewportSize({ width: 1920, height: 1080 }); // room for three that one can read
    await open(page);
    await expect(page.locator('.term-pane .xterm')).toHaveCount(3);
    const places = () => page.locator('.term-pane').evaluateAll((all) => all.map((x) => {
      const box = x.getBoundingClientRect();
      return [(x as HTMLElement).dataset.agent, Math.round(box.x), Math.round(box.y)];
    }));
    const before = await places();
    expect(before.map(([name]) => name)).toEqual(['first', 'second', 'third']);
    await pane(page, 'second').locator('.xterm').click(); // the keyboard was elsewhere

    await pick(page, 'first', 'Restart');
    const inFirst = pane(page, 'first').locator('.xterm-helper-textarea');
    await expect.poll(() => api.sessions[0].coming_back?.state).toBe('starting');
    for (let i = 0; i < 6; i++) {
      await page.waitForTimeout(500);
      await expect(inFirst).toBeFocused();
      expect(await places()).toEqual(before);
    }
    await expect(page.getByText('first is restarted.')).toBeVisible();
    await expect(pane(page, 'first')).toContainText('I am first, first-2');
    await expect(inFirst).toBeFocused();
    await page.keyboard.type('what did i say');
    await expect.poll(() => typed.first).toContain('what did i say');
    expect(typed.second || '').not.toContain('what');
    expect(typed.third || '').not.toContain('what');
    expect(await places()).toEqual(before);
    // The list keeps its order too.
    expect(await page.locator('.srow .srow-name').allTextContents()).toEqual(['first', 'second', 'third']);
  });

});

test.describe('with the real program', () => {
  test.skip(notBuilt, 'the program is not built');
  test.afterEach(endAll);

  async function started(page: Page) {
    const a = await agenity('none'), url = `http://localhost:${a.port}`;
    const second = await fetch(`${url}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'other', agent: 'sovereign-shell', cwd: a.work }) });
    expect(second.status, await second.text()).toBe(201);
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.goto(url + '/app/#agents');
    await expect(page.locator('.xterm-rows')).toHaveCount(2, soon);
    return a;
  }

  test('an agent is stopped, stays, says so in the Team room, and runs again', async ({ page }) => {
    const a = await started(page);
    await pick(page, 'mine', 'Stop');
    await question(page).getByRole('button', { name: 'Stop' }).click(); // a shell has no conversation to go on with
    await expect(page.getByText('mine is stopped.')).toBeVisible(soon);
    await expect(row(page, 'mine')).toContainText('Stopped', soon);
    expect(await a.names()).toEqual(['mine', 'other']);

    await show(page, 'Team room');
    await page.getByTestId('transcript-compose').fill('@mine go on');
    await page.getByTestId('transcript-compose').press('Enter');
    await expect(page.getByText('mine is stopped. Start it, then write again.')).toBeVisible(soon);

    await show(page, 'Agents');
    await pick(page, 'mine', 'Start');
    await expect(row(page, 'mine')).not.toContainText('Stopped', soon);
    await expect(pane(page, 'mine').locator('.xterm-rows')).toBeVisible(soon);
    await pane(page, 'mine').locator('.xterm').click();
    await page.keyboard.type(`echo here > ${a.work}/again\n`);
    await expect.poll(() => a.has('again'), soon).toBe(true);

    await page.keyboard.type('exit\n'); // whoever leaves the program does not lose the agent
    await expect(row(page, 'mine')).toContainText('Stopped', soon);
    await row(page, 'mine').click();
    await expect(page.locator('.inspector')).toContainText('It is stopped: it ended by itself. Start it to go on.', soon);
    expect(await a.names()).toEqual(['mine', 'other']);
    await pick(page, 'mine', 'Start');
    await expect(row(page, 'mine')).not.toContainText('Stopped', soon);
  });

  test('a name that an agent cannot have is refused, and the form says why', async ({ page }) => {
    const a = await started(page);
    await row(page, 'mine').click(); // from now on the panes are the person's, not the page's
    await pick(page, 'mine', 'Agent settings');
    await page.getByRole('button', { name: 'Its name' }).click();
    const name = page.getByLabel('New name'), does = page.getByRole('button', { name: 'Rename', exact: true });
    for (const [wrong, says] of [
      ['other', 'The name "other" is taken. Choose another one.'],
      ['my agent', 'A name cannot have a space in it. Try "my-agent".'],
      ['web/api', '/'],
    ]) {
      await name.fill(wrong);
      await does.click();
      await expect(page.getByRole('alert').filter({ hasText: says })).toBeVisible(soon);
      await expect(name).toHaveValue(wrong);
    }
    await name.fill('leader');
    await does.click();
    await expect(name).toHaveCount(0);
    await expect(row(page, 'leader')).toBeVisible(soon);
    expect(await a.names()).toEqual(['leader', 'other']);
    await expect(pane(page, 'leader')).toHaveCount(1); // the pane goes with its agent
    await expect(pane(page, 'mine')).toHaveCount(0);
  });
});
