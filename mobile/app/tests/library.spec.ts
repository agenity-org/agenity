// Library as the page shows it (docs/adr/0068, 0089): what agents made for a person, the files, the lessons, and where all of it comes from.
// One reads it on a phone, and what an agent made is never run there.
import type { Page } from '@playwright/test';
import filter from '../../../web/src/words/filter.js';
import inbox from '../../../web/src/words/inbox.js';
import library from '../../../web/src/words/library.js';
import mine from '../../../web/src/words/mine.js';
import t from '../../../web/src/words/artifacts.js';
import { expect, test, type Agenity } from './agenity';
import { choose, front, memoryOf, sheetOf, THEN } from './projects';
import { account, folder, made, shelves, version, type Shelves } from './shelves';

type Opens = (path?: string) => Promise<Page>;
async function opens(app: Opens, page: Page, { state }: Agenity, part = '', more: (is: Shelves) => void = () => {}) {
  const is = shelves(state);
  more(is);
  await page.clock.setFixedTime(THEN);
  await app(`/library${part && `?part=${part}`}`);
  return is;
}
const tile = (page: Page, title = '') => front(page, 'artifact').filter({ hasText: title });
const tabs = (page: Page) => page.getByRole('radiogroup', { name: t.title }).or(page.getByRole('tablist', { name: t.title })).filter({ visible: true });
const named = (page: Page, name: string | RegExp) => page.getByRole('heading', { name }).filter({ visible: true });
/** One of several that stand in one row: a part, a version, a file. */
const pick = (page: Page, name: string) => page.getByRole('radio', { name, exact: true }).or(page.getByRole('tab', { name, exact: true })).filter({ visible: true });

test('what agents made stands in tiles, the newest first, and says who made it and what waits', async ({ app, agenity, page }) => {
  await opens(app, page, agenity);
  await expect(tile(page)).toHaveCount(6);
  await expect(page.getByText(t.list(6)).filter({ visible: true }), 'how many there are').toBeVisible();
  await expect(tile(page).first()).toContainText('What the front page could look like');
  await expect(tile(page).first()).toContainText(t.by('page', 'Claude Code', 2));
  await expect(tile(page).first()).toContainText(t.waits);
  await expect(tile(page, 'Prices of the flour mills'), 'the first rows of a table').toContainText('Stone mill');
  await expect(tile(page, 'What the check of the ovens found'), 'an agent of others has its own name').toContainText('Oven watch');
  await expect(tile(page, 'What I say at the opening'), 'what is mine alone is not of the project').toHaveCount(0);
  for (const name of [t.tabs.artifacts, t.tabs.files, t.tabs.memory, t.tabs.sources]) await expect(pick(page, name)).toBeVisible();
});

test('whose it is, the kind, the program and the name are in the one filter', async ({ app, agenity, page }) => {
  await opens(app, page, agenity);
  await choose(page, t.kindLabel, 'Table');
  await expect(tile(page)).toHaveCount(1);
  await expect(front(page, 'filter-by'), 'the bar says what is chosen').toContainText('Table');
  await choose(page, t.kindLabel, t.everyKind);
  await choose(page, t.programLabel, 'Codex');
  await expect(tile(page)).toHaveCount(2);
  await front(page, 'filter').click();
  await page.getByTestId('filter-list').getByRole('button', { name: filter.clear }).click();
  await expect(tile(page)).toHaveCount(6);
  await front(page, 'filter').click();
  await page.getByTestId('filter-row').filter({ hasText: filter.word }).click();
  await page.getByRole('textbox', { name: filter.word }).fill('steam engine');
  await page.getByRole('textbox', { name: filter.word }).press('Enter');
  await expect(named(page, t.noneSuch)).toBeVisible();
  await page.getByRole('button', { name: t.all, exact: true }).filter({ visible: true }).click();
  await expect(tile(page)).toHaveCount(6);
  await choose(page, t.levels, t.level.mine);
  await expect(tile(page)).toHaveCount(1);
  await expect(tile(page, 'What I say at the opening')).toBeVisible();
  await expect(pick(page, t.tabs.memory), 'what is mine has a memory, and no files of a project').toBeVisible();
  await expect(pick(page, t.tabs.files)).toHaveCount(0);
  await choose(page, t.levels, t.level.organization);
  await expect(tile(page)).toHaveCount(1);
  await expect(tile(page, 'How an order goes through the shop'), 'of everybody: so it says from which project').toContainText('bookshop');
  await page.reload();
  await expect(tile(page, 'How an order goes through the shop'), 'it has an address').toBeVisible();
});

test('so many at a time, and more when one asks for them; what fails says so', async ({ app, agenity, page }) => {
  const is = await opens(app, page, agenity, '', ({ made: has }) => {
    has.has = Array.from({ length: 30 }, (_, i) => made(`art-${i}`, `List ${i + 1}`, 'document', [version(1, [{ name: 'list.md', content: `List number ${i + 1}.` }], { at: new Date(+THEN - i * 60_000).toISOString() })], { team: 'bookshop' }));
  });
  await expect(tile(page)).toHaveCount(24);
  await page.getByRole('button', { name: t.more }).filter({ visible: true }).click();
  await expect(tile(page)).toHaveCount(30);
  await expect(page.getByRole('button', { name: t.more }).filter({ visible: true })).toHaveCount(0);
  is.made.has = [];
  await page.reload();
  await expect(named(page, t.none)).toBeVisible();
  await expect(page.getByText(t.noneWhy.project).filter({ visible: true })).toBeVisible();
  is.made.fails = 'The disk of this Agenity is full.';
  await page.reload();
  await expect(page.getByText(is.made.fails).filter({ visible: true })).toBeVisible();
});

test('one of them: its versions, its files, where it is used and how it came; a page is looked at on the page', async ({ app, agenity, page }) => {
  agenity.state.sheets = { 7: { ...sheetOf(), number: 7 } };
  const is = await opens(app, page, agenity);
  await tile(page, 'What the front page could look like').click();
  const one = front(page, 'artifact-one'), look = front(page, 'artifact-look');
  await expect(named(page, 'What the front page could look like')).toBeVisible();
  await expect(one).toContainText('Page by Dev-1 (Claude Code)');
  await expect(named(page, t.stays.ask)).toBeVisible();
  await expect(one.getByRole('button', { name: t.stays.project }), 'where it stays is not said here').toHaveCount(0);
  await expect(look).toContainText('You look at it as a page in Agenity on your computer.');
  await expect(look, 'its words, and nothing of it is run').toContainText('Bread of today, from the oven at six');
  await expect(page.locator('iframe')).toHaveCount(0);
  await expect(page.getByText('The colours of the oven instead of the crust.')).toBeVisible();
  await pick(page, 'colours.csv').click();
  await expect(look).toContainText('#0b6b73');
  await pick(page, t.versionIs(1, false)).click();
  await expect(pick(page, 'colours.csv'), 'the first version had one file').toHaveCount(0);
  await expect(page.getByText(t.came.tool[1][0]).filter({ visible: true })).toBeVisible();
  await expect(page.getByText(t.cameAsked).filter({ visible: true })).toBeVisible();
  await page.getByRole('button', { name: t.ticket(7) }).filter({ visible: true }).first().click();
  await expect(page.getByRole('dialog')).toBeVisible();
  expect(is.made.did, 'a phone changes nothing of it').toEqual([]);
});

test('a table, a text, a picture and a drawing, each as a phone can show it', async ({ app, agenity, page }) => {
  await opens(app, page, agenity);
  const look = front(page, 'artifact-look');
  await app('/artifact/art-flour');
  await expect(look.getByRole('region', { name: 'flour.csv' })).toContainText('Valley mill');
  await expect(look).toContainText('18,40');
  await expect(page.getByText('There it was reports/flour.csv.').filter({ visible: true })).toBeVisible();
  await app('/artifact/art-hours');
  await expect(look.getByText('Opening hours in winter')).toBeVisible();
  await expect(look).toContainText('Saturday: 7 to 14');
  await expect(look, 'the signs of Markdown are not shown').not.toContainText('# Opening');
  await app('/artifact/art-check');
  await expect(look).toContainText('Both ovens are fine.');
  await app('/artifact/art-counter');
  await expect(look.getByTestId('picture')).toHaveAccessibleName('counter.png');
  await app('/artifact/art-order');
  await expect(look).toContainText('You look at it as a page in Agenity on your computer.');
  await expect(page.getByText('docs/kept/order.svg').filter({ visible: true }).first()).toBeVisible();
  await app('/artifact/away');
  await expect(named(page, t.gone)).toBeVisible();
  await page.getByRole('button', { name: t.back }).click();
  await expect(tile(page)).toHaveCount(6);
});

test('what came with a message of the Inbox opens from there', async ({ app, agenity, page }) => {
  shelves(agenity.state);
  const at = new Date(+THEN - 600_000).toISOString();
  agenity.state.inbox = [{ id: 'look', kind: 'look', form: 'look', project: 'bookshop', from: 'ada', title: 'Prices of the flour mills', text: 'Here they are.', shown: 's', back: true, group: 'time', at, artifact: { id: 'art-flour' } }];
  await page.clock.setFixedTime(THEN);
  await app('/inbox/look');
  await page.getByRole('button', { name: inbox.inLibrary }).click();
  await expect(front(page, 'artifact-look')).toContainText('River mill');
});

test('the files of a project: how many, by kind, by name, and each opens', async ({ app, agenity, page }) => {
  await opens(app, page, agenity, 'files');
  await expect(front(page, 'file')).toHaveCount(6);
  await expect(page.getByText(library.counted('text', 6, '6')).filter({ visible: true }).first()).toBeVisible();
  await choose(page, t.kindLabel, library.kind('text'));
  await expect(front(page, 'file')).toHaveCount(2);
  await expect(front(page, 'file').filter({ hasText: 'Opening hours' })).toContainText('docs/hours.md');
  await choose(page, t.kindLabel, t.everyKind);
  await front(page, 'filter').click();
  await page.getByTestId('filter-row').filter({ hasText: filter.word }).click();
  await page.getByRole('textbox', { name: filter.word }).fill('counter');
  await page.getByRole('textbox', { name: filter.word }).press('Enter');
  await expect(front(page, 'file')).toHaveCount(1);
  agenity.state.memory!.open[agenity.state.memory!.library.newest[0].id] = { id: 'x', title: '0004: An order can be paid at the counter', kind: 'decision', when: THEN.toISOString(), there: true, text: 'It can.', state: 'current' };
  await front(page, 'file').click();
  await expect(page.getByRole('dialog', { name: /0004: An order can be paid at the counter/ })).toBeVisible();
});

test('what the agents have learned: what nobody has confirmed stands apart, and one reads it here', async ({ app, agenity, page }) => {
  await opens(app, page, agenity, 'memory&whose=project');
  await expect(front(page, 'lesson')).toHaveCount(3);
  await expect(named(page, t.lessons.draft)).toBeVisible();
  const lesson = (title: string) => front(page, 'lesson').filter({ hasText: title });
  await expect(lesson('The till needs a moment')).toContainText('by ada');
  for (const says of ['Rests on shop/pay.js', t.lessons.strange, t.lessons.moved]) await expect(lesson('The till needs a moment')).toContainText(says);
  await expect(lesson('Prices have no cents')).toContainText('Went along with 3 tickets, helped with 2');
  await expect(lesson('Prices have no cents')).toContainText(t.lessons.state.confirmed);
  await expect(lesson('The list of the publishers')).toContainText('It is read when somebody opens it.');
  for (const name of [t.lessons.right, t.lessons.wrong, t.lessons.no]) await expect(page.getByRole('button', { name })).toHaveCount(0);
  agenity.state.library!.made.lessons.bookshop = [];
  await page.reload();
  await expect(named(page, t.lessons.none)).toBeVisible();
});

test('where it comes from: the sources, the pages that are pictures, the folders elsewhere, and the databases that help', async ({ app, agenity, page }) => {
  const is = await opens(app, page, agenity, 'sources', () => { agenity.state.memory!.library.scans = { files: 2, pages: 12, waiting: 9, here: true }; });
  await expect(front(page, 'source').filter({ hasText: 'Repository' })).toContainText(/4 decisions, 9 documents, 7 commits\s*Read 20 minutes ago/);
  await expect(named(page, library.scans.title)).toBeVisible();
  await expect(page.getByText(library.scans.says('3', '12')).filter({ visible: true })).toBeVisible();
  const connection = front(page, 'connection');
  await expect(connection).toContainText('ann@bakery.example');
  await expect(connection.getByTestId('folder').filter({ hasText: 'Suppliers' })).toContainText('41 documents, 3 of them still to be read');
  await expect(connection.getByTestId('folder').filter({ hasText: 'Awnings' }), 'what lies beside it in another project').toContainText('git.example/ann/kiosk');
  await expect(front(page, 'store').filter({ hasText: 'Neo4j' })).toContainText('Connected.');
  await expect(front(page, 'store').filter({ hasText: 'pgvector' })).toContainText('1,240 texts are still to come.');
  for (const name of [/Disconnect/, /^Add a folder/, /^Look now/]) await expect(page.getByRole('button', { name }), 'one connects on the page').toHaveCount(0);

  is.sources.connections = [account({ state: 'signed_out', places: [folder({ state: 'many', goes: 30, of: 41 })] })];
  is.stores = [];
  agenity.state.memory!.library.scans!.nobody = 'it is switched off';
  await page.reload();
  await expect(page.getByText(library.scans.nobody('it is switched off')).filter({ visible: true })).toBeVisible();
  await expect(connection).toContainText('wants you to sign in again.');
  await expect(connection).toContainText('30 of 41 documents are not there any more.');
  await expect(front(page, 'store').filter({ hasText: 'Copy of the relations' })).toContainText('Nobody does it here.');
  is.sources.connections = [];
  await page.reload();
  await expect(page.getByText('No place of documents is connected').filter({ visible: true })).toBeVisible();
});

test('an older Agenity has the files that it can name, and says what it cannot', async ({ app, agenity, page }) => {
  agenity.state.memory = memoryOf();
  await page.clock.setFixedTime(THEN);
  await app('/library');
  await expect(named(page, library.newest)).toBeVisible();
  await expect(page.getByText('This Agenity cannot list the files for a phone. You can ask for what stands in them.').filter({ visible: true })).toBeVisible();
  await expect(tabs(page)).toBeVisible();
  await expect(pick(page, t.tabs.artifacts)).toHaveCount(0);
  await front(page, 'filter').click();
  await page.getByTestId('filter-row').filter({ hasText: t.levels }).click();
  await expect(page.getByTestId('filter-row').filter({ hasText: t.level.mine })).toBeVisible();
  await expect(page.getByTestId('filter-row').filter({ hasText: t.level.organization })).toHaveCount(0);
  await page.getByTestId('filter-row').filter({ hasText: t.level.mine }).click();
  await expect(named(page, mine.title)).toBeVisible();
  await choose(page, t.levels, t.level.project);
  await pick(page, t.tabs.files).click();
  await expect(named(page, library.newest)).toBeVisible();
  shelves(agenity.state);
  agenity.news();
  await expect(pick(page, t.tabs.artifacts), 'as soon as it has them they are there').toBeVisible();
});
