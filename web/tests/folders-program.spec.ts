// Folders of a service that a person has connected are read into the Library (docs/adr/0086), from end to end: the real program, the page that it serves, and a
// small server of files. Somebody chooses a folder, asks, opens what is found, moves a file there, loses the folder, and takes the connector away.
import { test, expect, type Page } from '@playwright/test';
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { GITEA, ownGit } from './own-git';
import { bar, tab, tooSmall } from './page';
import { endAll, listening, notBuilt, program, soon } from './program';

test.skip(notBuilt, 'the program is not built');
let bin = '';
test.beforeEach(() => { bin = mkdtempSync(join(tmpdir(), 'agenity-folders-')); writeFileSync(join(bin, 'gitea'), GITEA); chmodSync(join(bin, 'gitea'), 0o755); });
test.afterEach(async () => { await endAll(); rmSync(bin, { recursive: true, force: true }); });

const KEY = 'ann:the-key-of-the-meadow';
/** A server of files that opens with this account alone. */
async function meadow() {
  const files = new Map([
    ['/plans/Flour agreement.md', '# Agreement for flour\n\n## 4. Price\n\nThe heliotrope flour costs 41 dirhams.\n'],
    ['/plans/2027/Awning.md', '# The awning\n\nThe tuberose awning is rented until May.\n'],
    ['/private/Diary.md', '# Diary\n\nThe wisteria is mine.\n'],
  ]);
  const below = (folder: string) => [...files.keys()].filter((f) => f.startsWith(folder));
  const row = (path: string) => {
    const text = files.get(path), is = text === undefined ? '<d:resourcetype><d:collection/></d:resourcetype>' : `<d:resourcetype/><d:getetag>"${text.length}-${path.length}"</d:getetag><d:getcontentlength>${Buffer.byteLength(text)}</d:getcontentlength>`;
    return `<d:response><d:href>${encodeURI(`/files${path}`)}</d:href><d:propstat><d:prop>${is}</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`;
  };
  const port = await listening(createServer((req, res) => {
    if (req.headers.authorization !== `Basic ${Buffer.from(KEY).toString('base64')}`) { res.writeHead(401).end(); return; }
    const path = decodeURIComponent(new URL(req.url!, 'http://here').pathname).slice('/files'.length) || '/';
    if (req.method === 'PROPFIND') {
      const at = path.endsWith('/') ? path : `${path}/`, its = below(at);
      if (!its.length) { res.writeHead(404).end(); return; }
      const rows = new Set([at, ...its.map((f) => { const [name, ...more] = f.slice(at.length).split('/'); return at + name + (more.length ? '/' : ''); })]);
      res.writeHead(207, { 'content-type': 'application/xml' }).end(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:">${[...rows].map(row).join('')}</d:multistatus>`);
      return;
    }
    const text = files.get(path);
    if (text === undefined) { res.writeHead(404).end(); return; }
    res.writeHead(200, { 'content-length': Buffer.byteLength(text) }).end(req.method === 'HEAD' ? undefined : text);
  }));
  const move = (from: string, to: string) => { for (const f of below(from)) { files.set(to + f.slice(from.length), files.get(f)!); files.delete(f); } };
  return { at: `http://127.0.0.1:${port}/files`, move };
}

const section = (page: Page) => page.getByTestId('library-elsewhere');
const sheet = (page: Page) => page.getByRole('complementary', { name: 'Meadow' }).or(page.getByRole('dialog', { name: 'Meadow' }));
const choose = (page: Page) => page.getByTestId('source-choose');

for (const [screen, size] of [['phone', { width: 390, height: 844 }], ['computer', { width: 1440, height: 900 }]] as const) test(`folders of a connected service are found in the Library, ${screen}`, async ({ page }, info) => {
  test.setTimeout(240_000);
  const errors: string[] = [], there = await meadow();
  page.on('pageerror', (e) => errors.push(e.message));
  const a = await program('none', { PATH: `${bin}:${process.env.PATH}` }), at = `http://localhost:${a.port}/app/`;
  const looks = (name: string) => page.screenshot({ path: info.outputPath(`used-${name}-${screen}.png`), animations: 'disabled' });
  const ask = async (path: string, body: unknown) => {
    const r = await fetch(`http://127.0.0.1:${a.port}/api/v1${path}`, { method: 'POST', body: JSON.stringify(body) }), text = await r.text();
    expect(r.ok, `${path}: ${r.status} ${text}`).toBe(true);
    return JSON.parse(text);
  };
  const shop = await ownGit(a, { 'docs/orders.md': '# Orders\n\nOrders close at 18:00.\n' });
  await ask('/sessions', { name: 'mine', agent: 'sovereign-shell', cwd: shop });
  const folder = { 'connector.yaml': Buffer.from(`version: agenity.org/v1
kind: connector
id: meadow
name: Meadow
about: A server of files, made up for a test.
gives:
  - {kind: documents, form: webdav, address: "${there.at}"}
asks:
  - {id: account, name: Meadow account, fields: [{id: key, name: Key, secret: true}]}
`).toString('base64') };
  const { sum } = await ask('/connectors/read', { files: folder });
  await ask('/connectors', { sum, files: folder, accounts: { 'meadow.account': { key: KEY } } });
  const answer = page.getByTestId('library-answer');
  const sources = () => tab(page, 'Sources').click();
  const find = async (words: string) => { await tab(page, 'Files').click(); await page.getByTestId('library-box').fill(words); await page.getByTestId('library-box').press('Enter'); };
  const finds = async (words: string, text: string) => { await find(words); await expect(async () => { await page.reload(); await expect(answer).toContainText(text, { timeout: 2000 }); }).toPass(soon); };
  await page.setViewportSize(size);
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));

  await test.step('the sheet of the connector leads to the folders, and a folder is taken', async () => {
    await page.goto(`${at}#/connectors/meadow`);
    await expect(bar(page)).toBeVisible(soon);
    await sheet(page).getByRole('link', { name: 'Choose folders for the Library' }).click(soon);
    await section(page).getByRole('button', { name: 'Connect Meadow' }).click(soon);
    await expect(choose(page).getByRole('button', { name: 'Take all of “Meadow”' })).toBeVisible(soon);
    await looks('folders-choose');
    expect(await tooSmall(choose(page), 'button')).toEqual([]);
    await choose(page).getByRole('button', { name: /^plans/ }).click();
    await choose(page).getByRole('button', { name: 'Take “plans”' }).click();
    await expect(section(page).getByTestId('folders').getByRole('listitem')).toContainText('plans2 documents', soon);
    await section(page).evaluate((e) => e.scrollIntoView({ block: 'start' }));
    await looks('folders-read');
  });

  await test.step('what lies in it is found and opens, and what lies beside it is not', async () => {
    await finds('What does the heliotrope flour cost?', 'costs 41 dirhams');
    await looks('folders-answer');
    await answer.locator('.text').first().click();
    await expect(page.getByTestId('library-source').locator('.place')).toContainText('The heliotrope flour costs 41 dirhams');
    await expect(page.getByTestId('library-source').locator('.kicker')).toHaveText('Document'); // this server does not say since when it is so
    await looks('folders-opened');
    await page.keyboard.press('Escape');
    await find('wisteria');
    await expect(answer).toContainText('“wisteria” stands nowhere in this project.');
  });

  await test.step('a file that is moved there is found where it is now', async () => {
    there.move('/plans/Flour agreement.md', '/plans/2027/Flour agreement.md');
    await sources();
    await section(page).getByRole('button', { name: /^Meadow/ }).click(); // its row opens what else one can do there
    await section(page).getByRole('button', { name: 'Look now at what Meadow has connected' }).click();
    await finds('What does the heliotrope flour cost?', 'costs 41 dirhams');
  });

  await test.step('a folder that is gone there is a question, and nothing of it is found', async () => {
    there.move('/plans/', '/old/');
    await sources();
    await section(page).getByRole('button', { name: /^Meadow/ }).click(); // its row opens what else one can do there
    await section(page).getByRole('button', { name: 'Look now at what Meadow has connected' }).click();
    await expect(section(page).getByTestId('folders').getByRole('listitem')).toContainText('This folder is not at Meadow any more', soon);
    await section(page).evaluate((e) => e.scrollIntoView({ block: 'start' }));
    await looks('folders-gone');
    await find('What does the heliotrope flour cost?');
    await expect(answer).not.toContainText('41 dirhams');
    there.move('/old/', '/plans/');
    await sources();
    await section(page).getByRole('button', { name: 'Look again' }).click();
    await finds('What does the heliotrope flour cost?', 'costs 41 dirhams');
  });

  await test.step('whoever takes the connector away reads what goes with it', async () => {
    await page.goto(`${at}#/connectors/meadow`);
    await sheet(page).getByRole('button', { name: 'Take the whole connector away' }).click(soon);
    await expect(page.getByText('Your folders in the Library: what was read there goes out of the Library.')).toBeVisible(soon);
    await looks('folders-away');
    await page.getByRole('button', { name: 'Take it away' }).click();
    await expect(sheet(page)).toBeHidden(soon);
    await page.goto(`${at}#/library/sources`);
    await expect(section(page)).toContainText('No place of documents is connected', soon);
    await find('What does the heliotrope flour cost?');
    await expect(answer).toContainText('I find nothing about this', soon);
  });
  expect(errors, 'errors on the page').toEqual([]);
  expect(a.said).not.toMatch(/heliotrope|Flour agreement|the-key-of-the-meadow/); // its log has no name and no key
});
