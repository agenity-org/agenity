// The tab "Changes": what an agent changed and did not send yet, for a person who does not
// know git. The last test asks the real program (program.ts), the others a stand-in.
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { test, expect, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { agenity, dashboard, endAll, notBuilt, soon } from './program';
import { arrange, arrangements, bar, show } from './page';
import { agent, standIn, type StandIn } from './stand-in';

let api: StandIn;
let pageErrors: string[];

test.beforeEach(async ({ page }) => {
  api = await standIn();
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  await endAll();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const HTML = '<img src=x onerror="window.ran = true">';
const file = (path: string, is: string, extra = {}) => ({ id: Buffer.from(path).toString('base64url'), path, is, ...extra });
const clean = { repository: true, branch: 'main', files: [], remote: true, unsent: 0, commits: [], agents: ['one'] };
const CHANGED = file('src/a long name of a folder/main.js', 'changed'), ODD = file(HTML, 'new'), GONE = file('old.txt', 'gone');
const busy = {
  ...clean, files: [CHANGED, ODD, GONE, file('other/', 'new', { folder: true })], unsent: 2,
  commits: [{ id: 'b'.repeat(40), at: 1767225600, subject: 'the second ' + HTML }, { id: 'a'.repeat(40), at: 1767225500, subject: 'the first' }],
};
const files = {
  [CHANGED.id]: { parts: [{ from: 7, lines: [' the same', '-before', '+after ' + HTML, '+' + 'long'.repeat(200), ' '] }] },
  [ODD.id]: { parts: [{ from: 1, lines: ['+one'] }], cut: true, rights: true },
  [GONE.id]: { binary: true },
};

async function open(page: Page, theme = 'dark') {
  await page.addInitScript((t) => { if (window !== top) return; localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(api.url + '/app/#agents');
  await bar(page).waitFor();
  await show(page, 'Changes');
}
const pane = (page: Page) => page.locator('.changes');
const shows = (page: Page, ...texts: string[]) => Promise.all(texts.map((t) => expect(pane(page)).toContainText(t)));
const one = (page: Page) => page.getByRole('region', { name: 'What changed in the file' });
const asked = () => api.calls.filter((c) => c.endsWith('/changes')).length;
const refresh = (page: Page) => page.getByRole('button', { name: 'Refresh' }).click();

for (const theme of ['dark', 'light']) {
  test(`the files, the commits and the lines of one file can be read, ${theme}`, async ({ page }, info) => {
    api.sessions = [agent('one')];
    api.changes.one = { list: busy, files };
    await open(page, theme);
    await shows(page, '4 files changed since the last saved version.', 'Ask the agent to save and send its work, so that nothing is lost.', '2 saved versions are not sent yet.', 'the first');
    await expect(pane(page).locator('li')).toHaveText([/^changed\s*src\/a long name/, /^new\s*<img/, /^gone\s*old\.txt/, /^new\s*other\/.*another project in a folder of its own/, /^the second <img/, /^the first/]);
    await shows(page, 'Choose a file to see what changed in it.');

    await page.getByRole('button', { name: CHANGED.path }).click();
    await expect(one(page)).toContainText('Line 7');
    await expect(one(page).locator('.line')).toHaveText([' the same', '-before', '+after ' + HTML, '+' + 'long'.repeat(200), ' '], { useInnerText: false });
    await expect(page.getByRole('button', { name: 'All files' })).toBeHidden();
    await expect(pane(page).locator('li')).toHaveCount(6); // the list stays beside it
    await page.screenshot({ path: info.outputPath(theme + '.png') });
    expect(await paleTexts(page, '.changes')).toEqual([]);

    await page.getByRole('button', { name: HTML }).click();
    await expect(one(page)).toContainText('Only a part is shown.');
    await expect(one(page)).toContainText('Whether this file can be run as a program has changed.');
    await page.getByRole('button', { name: GONE.path }).click();
    await expect(one(page)).toContainText('This file is not text, or it is too big to show here.');
    await expect(pane(page).locator('img')).toHaveCount(0);
    expect(await page.evaluate(() => (window as any).ran)).toBeUndefined();
  });
}

test('on a phone it is the list or the file, and nothing sticks out', async ({ page }, info) => {
  await page.setViewportSize({ width: 390, height: 844 });
  api.sessions = [agent('one')];
  api.changes.one = { list: busy, files };
  await open(page);
  const chosen = page.getByRole('button', { name: CHANGED.path }), back = page.getByRole('button', { name: 'All files' });
  const wide = () => pane(page).evaluate((top) => [top, ...top.querySelectorAll('*')].filter((e) => e.scrollWidth > e.clientWidth + 1 && getComputedStyle(e).display !== 'inline').map((e) => e.className));
  await expect(chosen).toBeVisible();
  await page.screenshot({ path: info.outputPath('list.png') });
  expect(await wide()).toEqual([]);
  await chosen.press('Enter');
  await expect(one(page)).toContainText('before');
  await expect(chosen).toBeHidden();
  await expect(back).toBeFocused();
  await page.screenshot({ path: info.outputPath('file.png') });
  expect(await wide()).toEqual([]);
  const box = (await one(page).boundingBox())!;
  expect(box.x + box.width).toBeLessThanOrEqual(390);
  expect(box.width).toBeGreaterThan(300);
  await back.press('Enter');
  await expect(one(page)).toHaveCount(0);
  await expect(chosen).toBeFocused();
});

test('it says in plain words how it stands, and asks again with the button', async ({ page }) => {
  api.sessions = [agent('one')];
  const stands = async (list: object, texts: string[], not: string[] = []) => {
    api.changes.one = { list: { ...clean, ...list } };
    await refresh(page);
    await shows(page, ...texts);
    for (const t of not) await expect(pane(page)).not.toContainText(t);
  };
  api.changes.one = { list: clean };
  await open(page);
  await shows(page, 'Nothing changed since the last saved version.', 'Every saved version is sent.', 'As of ');
  await expect(pane(page)).not.toContainText('Ask the agent');
  const before = asked();
  await stands({ unsent: 1, commits: [busy.commits[1]] }, ['Nothing changed', '1 saved version is not sent yet. Ask the agent to send its work, so that nothing is lost.']);
  expect(asked(), 'one call for one press').toBe(before + 1);
  await stands({ unsent: 1001, commits: busy.commits }, ['More than 1000 saved versions are not sent yet.', 'And older ones that this list leaves out.']);
  await stands({ unsent: 3, not_noted: true, branch: 'a-task' }, ['3 saved versions may not be sent yet.', 'no note of what was sent for “a-task”', 'Ask the agent whether it sent them.'], ['Ask the agent to send']);
  await stands({ remote: false, files: [CHANGED] }, ['1 file changed since the last saved version.', 'Ask the agent to save its work, so that nothing is lost.', 'The saved versions are only here.'], ['send its work']);
  await stands({ files: [CHANGED], more_files: 1200 }, ['1201 files changed since the last saved version.', 'And 1200 more files that this list leaves out.']);
  await stands({ no_commit: true, files: [ODD] }, ['There is no saved version yet. Everything here is new.'], ['Every saved version is sent.']);
  await stands({ no_commit: true }, ['There is no saved version yet, and nothing to save.']);
  await stands({ not_counted: true }, ['It could not be found out which saved versions are not sent yet.'], ['Every saved version is sent.']);
  await stands({ agents: ['one', 'two', 'three'] }, ['one, two and three work in this folder. The list shows what they all changed.']);
  await stands({ repository: false }, ['The folder of this agent keeps no versions, so there is no list of its changes.']);
});

for (const wide of [true, false]) {
  test(`an agent without a repository shows what lies in its folder, ${wide ? 'wide' : 'on a phone'}`, async ({ page }, info) => {
    if (!wide) await page.setViewportSize({ width: 390, height: 844 });
    api.sessions = [agent('one', { cwd: '/data/workspaces/one.files', own_folder: true })];
    const own = { ...clean, repository: false, own: true, branch: '', remote: false };
    api.changes.one = { list: own };
    await open(page, wide ? 'dark' : 'light');
    await shows(page, 'No file lies in this folder yet.', 'one works without a repository', 'What it makes will stand here.');
    await expect(page.getByRole('button', { name: 'Download all' })).toHaveCount(0);

    const report = { id: Buffer.from('report.md').toString('base64url'), path: 'report.md' }, page1 = { id: Buffer.from('site/index.html').toString('base64url'), path: 'site/index.html' };
    api.changes.one = { list: { ...own, lying: [report, page1], files: [file('tool/', 'new', { folder: true })], agents: ['one', 'two'] }, whole: { [report.id]: { parts: [{ from: 1, lines: ['+# My report'] }] } }, saved: { [report.id]: '# My report' } };
    await refresh(page);
    await shows(page, '2 files lie in this folder.', '“Download all” saves the files on your computer.', 'one and two work in this folder. The list shows what they all made.', 'another project in a folder of its own');
    for (const not of ['saved version.', 'is sent', 'Ask the agent', 'keeps no versions']) await expect(pane(page)).not.toContainText(not);
    await expect(page.getByRole('button', { name: 'Download all' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'report.md' })).toBeVisible(); // the list is open
    await page.screenshot({ path: info.outputPath(wide ? 'own-folder.png' : 'own-folder-phone.png') });
    expect(await paleTexts(page, '.changes')).toEqual([]);
    await page.getByRole('button', { name: 'report.md' }).click();
    const read = page.getByRole('region', { name: 'What stands in the file' });
    await read.getByRole('radio', { name: 'Code' }).click();
    await expect(read).toContainText('# My report');
  });
}

test('a file that is as before when the list is made again is not shown any more', async ({ page }) => {
  api.sessions = [agent('one')];
  api.changes.one = { list: busy, files: { ...files } };
  await open(page);
  await page.getByRole('button', { name: CHANGED.path }).click();
  await expect(one(page)).toContainText('before');
  api.changes.one.files![CHANGED.id] = { parts: [{ from: 1, lines: ['+and more'] }] };
  await refresh(page);
  await expect(one(page)).toContainText('and more');
  delete api.changes.one.files![GONE.id];
  await page.getByRole('button', { name: GONE.path }).click();
  await expect(one(page)).toContainText('This file is not there any more. Refresh the list.');
  api.changes.one.list = { ...busy, files: [CHANGED] };
  await refresh(page);
  await expect(one(page)).toHaveCount(0);
});

test('it follows the agent that the person looks at, and says what to do when that one does not run', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.goto(api.url + '/app/#changes'); // nobody is there: then only an address leads to it
  await expect(page.getByTestId('ws-start')).toBeVisible();
  api.sessions = [agent('one'), agent('two', { live: false })];
  api.changes.one = { list: busy };
  await shows(page, '4 files changed');
  await show(page, 'Agents');
  await page.locator('.srow', { hasText: 'two' }).click();
  await show(page, 'Changes');
  await shows(page, 'Start the agent to see its changes.');
  await expect(pane(page)).not.toContainText('4 files');
  api.changes.two = { list: { ...clean, files: [ODD] } };
  api.sessions = [agent('one'), agent('two')]; // it runs again: nobody presses the button
  await shows(page, '1 file changed');
  await page.getByTitle('Choose which agent this list shows').click();
  await page.getByRole('menuitemcheckbox', { name: /^one/ }).click();
  await shows(page, '4 files changed');
});

test('it says when there is no answer', async ({ page }) => {
  api.sessions = [agent('one')];
  api.changes.one = { list: busy };
  await open(page);
  await shows(page, '4 files changed');
  const answers = [[504, {}, 'This took too long and was stopped. Try again.'], [404, {}, 'This agent is not there any more.'], [500, { error: 'fatal: bad object' }, 'The changes cannot be shown: fatal: bad object']] as const;
  for (const [status, json, text] of answers) {
    await page.route('**/changes', (r) => r.fulfill({ status, json }));
    await refresh(page);
    await expect(pane(page).getByRole('alert')).toHaveText(text);
  }
  await page.route('**/changes', (r) => r.abort());
  await refresh(page);
  await expect(pane(page).getByRole('alert')).toHaveText('Agenity does not answer. Try again.');
  await page.unrouteAll();
  await refresh(page);
  await shows(page, '4 files changed');
});

test('who has tabs of an earlier release gets this one once', async ({ page }) => {
  api.sessions = [agent('one')];
  const tab = (name: string, widget: string) => ({ id: name, name, layout: { kind: 'leaf', id: widget, widget, config: {} } });
  await page.goto(api.url + '/favicon.svg');
  await page.evaluate((w) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('ws-workspaces-v6', w); }, JSON.stringify([tab('Work', 'sessions'), tab('Talk', 'transcript'), tab('Mine', 'events')]));
  await page.goto(api.url + '/app/#agents');
  // The Team room was a view of its own then: today it is a place, and only what a person arranges is left here.
  expect(await arrangements(page)).toEqual(['Agents', 'Changes', 'Mine']);
  await arrange(page, 'Changes');
  await page.getByRole('button', { name: 'More for Changes' }).click();
  await page.getByRole('menuitem', { name: 'Delete' }).click();
  expect(await arrangements(page)).toEqual(['Agents', 'Mine']);
  await page.reload();
  expect(await arrangements(page)).toEqual(['Agents', 'Mine']);
});

test('what an agent has committed can still be read and downloaded', async ({ page }) => {
  const [REPORT, PICTURE, LINK, BIG] = ['docs/report.md', 'picture.png', 'link', 'big.bin'].map((path) => ({ id: file(path, '').id, path }));
  const whole = {
    [REPORT.id]: { parts: [{ from: 1, lines: ['+# The report ' + HTML, '+'] }] }, [PICTURE.id]: { binary: true },
    [LINK.id]: { link: true, parts: [{ from: 1, lines: ['+/etc/passwd'] }] }, [BIG.id]: { binary: true },
  };
  api.sessions = [agent('one')];
  api.changes.one = { list: { ...clean, lying: [REPORT, PICTURE, LINK, BIG], more_lying: 7 }, whole, saved: { all: 'a zip', [REPORT.id]: 'the report', [BIG.id]: 'too big', [PICTURE.id]: 'a picture' } };
  await open(page);
  await shows(page, 'Nothing changed since the last saved version.', 'All 11 files in this folder', 'And 7 more files that this list leaves out. “Download all” has them.', 'Choose a file to read it.');
  const file1 = page.getByRole('region', { name: 'What stands in the file' });
  await page.getByRole('button', { name: REPORT.path }).click();
  await file1.getByRole('radio', { name: 'Code' }).click(); // it opens with its preview: preview.spec.ts
  await expect(file1.locator('.line')).toHaveText(['# The report ' + HTML, ''], { useInnerText: false });
  await expect(file1.locator('.sign')).toHaveCount(0);
  expect(await paleTexts(page, '.changes')).toEqual([]);
  const saves = async (button: string, name: string, text: string) => {
    const [got] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: button, exact: true }).click()]);
    expect(got.suggestedFilename()).toBe(name);
    expect(readFileSync(await got.path(), 'utf8')).toBe(text);
  };
  await saves('Download', 'report.md', 'the report');
  await saves('Download all', 'one.zip', 'a zip');
  await page.getByRole('button', { name: LINK.path, exact: true }).click();
  await expect(file1).toContainText('This is a link.');
  await expect(file1.getByRole('button', { name: 'Download' })).toHaveCount(0); // there is nothing to give
  await page.getByRole('button', { name: BIG.path }).click();
  await expect(file1).toContainText('This file is not text, or it is too big to show here.');
  await file1.getByRole('button', { name: 'Download' }).click();
  await expect(pane(page).getByRole('alert')).toHaveText('It could not be downloaded: this file is too big to download here.');
  await page.getByRole('button', { name: PICTURE.path }).click();
  await expect(file1.locator('iframe')).toBeVisible(); // its preview is there, so only the download finds nothing
  await expect(pane(page).getByRole('alert')).toHaveCount(0);
  delete api.changes.one.saved![PICTURE.id];
  await file1.getByRole('button', { name: 'Download' }).click();
  await expect(pane(page).getByRole('alert')).toHaveText('This file is not there any more. Refresh the list.');
  expect(await page.evaluate(() => (window as any).ran)).toBeUndefined();

  // With changes the long list stays closed, and the lines of one file are its difference.
  api.changes.one.list = { ...clean, files: [ODD], lying: [ODD, REPORT] };
  api.changes.one.files = files;
  api.changes.one.saved = { [ODD.id]: 'odd' };
  await refresh(page);
  await expect(file1).toHaveCount(0);
  await expect(page.getByRole('button', { name: REPORT.path })).toBeHidden();
  await page.getByRole('button', { name: HTML }).click();
  await saves('Download', HTML.split('/').at(-1)!.replace(/["<>]/g, '_'), 'odd');
  await page.getByText('All 2 files in this folder').click();
  await expect(page.getByRole('button', { name: REPORT.path })).toBeVisible();
});

test('the real program shows what is in the folder of an agent', async ({ page }) => {
  test.skip(notBuilt, 'the program is not built');
  const a = await agenity('none');
  const git = (...args: string[]) => execFileSync('git', ['-c', 'user.name=me', '-c', 'user.email=me@example.com', ...args], { cwd: a.work });
  const write = (name: string, text: string) => writeFileSync(join(a.work, name), text);
  git('init', '-q', '-b', 'main');
  write('shop.txt', 'open\nfrom nine\n');
  git('add', '.');
  git('commit', '-qm', 'the shop');
  await dashboard(page, a, `http://localhost:${a.port}`);
  await show(page, 'Changes');
  await expect(pane(page)).toContainText('Nothing changed since the last saved version.', soon);
  await shows(page, 'The saved versions are only here.', '“Download all” saves the files on your computer.');
  write('shop.txt', 'open\nfrom ten\n');
  write(HTML, 'new\n');
  await refresh(page);
  await shows(page, '2 files changed since the last saved version.');
  await page.getByRole('button', { name: 'shop.txt' }).click();
  await expect(one(page).locator('.line')).toHaveText([' open', '-from nine', '+from ten'], { useInnerText: false });
  const [got] = await Promise.all([page.waitForEvent('download'), one(page).getByRole('button', { name: 'Download' }).click()]);
  expect(readFileSync(await got.path(), 'utf8')).toBe('open\nfrom ten\n');
  git('add', 'shop.txt', HTML);
  git('commit', '-qm', 'all of it');
  await refresh(page);
  await shows(page, 'Nothing changed since the last saved version.', 'All 3 files in this folder');
  await page.getByRole('button', { name: 'shop.txt' }).click();
  await expect(page.getByRole('region', { name: 'What stands in the file' }).locator('.line')).toHaveText(['open', 'from ten'], { useInnerText: false });
  const [all] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download all' }).click()]);
  expect(all.suggestedFilename()).toMatch(/\.zip$/);
  expect(readFileSync(await all.path()).subarray(0, 2).toString()).toBe('PK');
  await expect(pane(page).locator('img')).toHaveCount(0);
});
