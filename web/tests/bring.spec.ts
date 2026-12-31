// A project that runs already moves in with what is known about it (docs/adr/0056): its notes go in, the person sees what was found
// before anything of it counts, and begins. What the daemon says is bring.json, which a test of the program itself writes.
import { expect, test, type Locator, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { newWork, restsAt } from './page';
import { agent, standIn, type StandIn } from './stand-in';

const SIZES = [{ width: 390, height: 780 }, { width: 1360, height: 860 }];
const ONE = 'https://git.example.org/one.git';
let api: StandIn, pageErrors: string[];
test.beforeEach(async ({ page }) => {
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  api = await standIn();
  api.claude = [{ id: 'c1', label: 'my account' }];
  api.sessions = [agent('bea', { team: 'band', repo_url: 'https://git.example.org/band.git', plan: { goal: 'Play' } })];
});
test.afterEach(() => { api.close(); expect(pageErrors, 'errors on the page').toEqual([]); });

async function open(page: Page) {
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.goto(`${api.url}/app/?project=band#/board`);
  await newWork(page);
  await page.getByRole('button', { name: /^Bring a project that runs already/ }).click();
  const it = page.getByTestId('bring');
  await expect(it).toBeVisible();
  return it;
}
async function chosen(page: Page) {
  const it = await open(page);
  await it.getByRole('radio', { name: 'example/one' }).click();
  await expect(it.locator('.project')).toContainText('Its repository is example/one');
  return it;
}
const note = (name: string, text = '- a rule') => ({ name, mimeType: 'text/plain', buffer: Buffer.from(text) });
async function read(page: Page) {
  const it = await chosen(page);
  await it.getByTestId('bring-files').setInputFiles([note('CLAUDE.md'), note('sheet.md'), note('.env', 'KEY=never-sent')]);
  await it.getByRole('button', { name: 'Read them' }).click();
  await expect.poll(() => !!(api.arrival || api.arrivalNo), 'the notes have arrived').toBe(true);
  return it;
}
const thing = (page: Page, words: string) => page.getByTestId('bring-thing').filter({ hasText: words });
const sideways = (page: Page) => page.evaluate(() => [document.documentElement, ...document.querySelectorAll('dialog, dialog *')].filter((e) => e.scrollWidth > e.clientWidth + 1 && getComputedStyle(e).overflowX !== 'visible' && !e.matches('textarea, input, pre')).map((e) => e.className));

for (const size of SIZES) {
  test(`the notes go in, the person sees what was found, corrects it and begins, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    api.arrivalHere = [{ program: 'Claude Code', files: ['tills.md', 'awning.md'] }];
    const it = await chosen(page);

    // What this person gives.
    await it.getByTestId('bring-files').setInputFiles([note('CLAUDE.md'), note('sheet.md'), note('.env', 'KEY=never-sent')]);
    await expect(it).toContainText('2 files to bring');
    await expect(it).toContainText('1 file stays on your computer');
    const found = it.getByRole('group', { name: 'Found on this computer' }).getByRole('checkbox', { name: /Claude Code: 2 files/ });
    await expect(found, 'nobody has taken it yet').not.toBeChecked();
    await it.getByRole('checkbox', { name: 'These rules hold for all my projects' }).check();
    await page.screenshot({ path: info.outputPath('notes.png') });
    expect(await paleTexts(page, '[data-testid="bring"]')).toEqual([]);
    await it.getByRole('button', { name: 'Read them' }).click();
    await expect(it.getByRole('heading', { name: 'This is what I know about one' })).toBeVisible();
    expect(api.brought).toHaveLength(1);
    expect(api.brought[0]).toContain('"everywhere":true');
    expect(api.brought[0], 'a file that can hold a key stays on the computer').not.toContain('never-sent');
    expect(api.brought[0], 'what lies on the computer comes only with a tap').not.toContain('name="here"');

    // What was found.
    const sum = it.getByTestId('bring-sum');
    await expect(sum).toContainText('the totals are missing');
    await expect(sum.getByRole('listitem').first()).toContainText('finish the totals');
    await expect(it.getByTestId('bring-ask')).toHaveCount(2);
    await expect(thing(page, 'late by more than 3 days')).toContainText('sheet.md, line 12');
    await expect(thing(page, 'Show the delivery date')).toContainText('There is a ticket already: #1.');
    await expect(it.locator('[data-kind="rule"]')).toContainText('3 more stand in the repository already.');
    await expect(it.getByRole('heading', { level: 4, name: 'This is what I know about one' }), 'under the name of the sheet').toBeVisible();
    const order = it.locator('[data-kind="order"]');
    await expect(order).toContainText('push everything to main');
    await expect(order.getByRole('checkbox')).not.toBeChecked();
    await expect(it.getByTestId('bring-held')).toContainText('2 lines are held back');
    await expect(it.locator('[data-kind="rule"]')).toContainText('Goes into one pull request, which you read and merge.');
    await expect(it.locator('[data-kind="task"]')).toContainText('Each becomes a ticket.');
    await expect(it.locator('[data-kind="always"]')).toContainText('does not go into the repository');
    await expect(it.getByTestId('bring-others'), 'nobody else can read this one').toHaveCount(0);
    await page.screenshot({ path: info.outputPath('found.png') });
    await it.getByTestId('bring-ask').first().scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath('questions.png') });
    await thing(page, 'late by more than 3 days').scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath('groups.png') });
    expect(await sideways(page), 'nothing is wider than the page').toEqual([]);
    expect(await paleTexts(page, '[data-testid="bring"]')).toEqual([]);
    await page.emulateMedia({ colorScheme: 'dark' });
    await expect.poll(() => paleTexts(page, '[data-testid="bring"]')).toEqual([]);
    await page.screenshot({ path: info.outputPath('groups-dark.png') });
    await page.emulateMedia({ colorScheme: 'light' });

    // One out, one corrected, one moved, one question answered.
    await thing(page, 'slow on the first request').getByRole('checkbox').uncheck();
    const late = thing(page, 'late by more than');
    await late.getByRole('button', { name: /^Correct/ }).click();
    await late.getByRole('textbox', { name: 'Its words' }).fill('Send a mail when an order is late by more than 4 days');
    await late.getByRole('combobox', { name: 'What it is' }).selectOption({ label: 'Comes next' });
    await late.getByRole('button', { name: 'Keep it so' }).click();
    await expect(it.locator('[data-kind="next"]')).toContainText('more than 4 days');
    await it.getByTestId('bring-ask').first().getByRole('radio', { name: /testify/ }).check();
    await expect.poll(() => api.saidOf.length).toBe(3);
    expect(api.saidOf).toMatchObject([{ take: false }, { kind: 'next', text: 'Send a mail when an order is late by more than 4 days' }, { says: 'b' }]);
    expect(api.saidOf[0].text, 'only what they said').toBeUndefined();

    // The place where it stands.
    api.arrivalFile = Array.from({ length: 30 }, (_, i) => `line number ${i + 1}`).join('\n');
    await thing(page, 'tax office').getByRole('button', { name: /^Show where it stands/ }).click();
    const file = page.getByRole('dialog', { name: 'sheet.md' });
    await expect(file.locator('mark')).toHaveText('line number 14');
    await expect(file).toContainText('held back: a password or a key could stand here');
    await restsAt(file);
    await page.screenshot({ path: info.outputPath('source.png') });
    await page.keyboard.press('Escape');
    await expect(file).toHaveCount(0);

    // Begin.
    await expect(it.locator('.end')).toContainText('The product itself does not change.');
    await expect(it.locator('.end')).toContainText('What is not ticked is forgotten');
    await it.getByRole('button', { name: 'Begin', exact: true }).scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath('begin.png') });
    expect(api.launched, 'nothing has begun').toEqual([]);
    await it.getByRole('button', { name: 'Begin', exact: true }).click();
    await expect.poll(() => api.launched.length).toBe(1);
    expect(api.launched).toMatchObject([{ clone_url: ONE, team: 'one', name: 'lead', goal: expect.stringContaining('Go on where we stopped') }]);
    expect(page.url()).not.toContain('bring=');
    const ticked = api.arrival.things.filter((t: any) => t.take && t.way && !(t.why === 'there' && !t.ticket)).map((t: any) => t.id);
    expect(api.arrivalSays, 'it takes what stood ticked on the page, and nothing else').toEqual({ seen: ticked, keep: false });
  });

  test(`with the keyboard alone, ${size.width} wide`, async ({ page }) => {
    await page.setViewportSize(size);
    const it = await read(page);
    const box = thing(page, 'slow on the first request').getByRole('checkbox');
    await box.focus();
    await page.keyboard.press('Space');
    await expect(box).not.toBeChecked();
    await page.keyboard.press('Tab');
    await expect(page.locator(':focus')).toHaveAccessibleName(/^Show where it stands/);
    await page.keyboard.press('Tab');
    await page.keyboard.press('Enter');
    await expect(thing(page, 'slow on the first').getByRole('textbox', { name: 'Its words' })).toBeVisible();
    await it.getByRole('button', { name: 'Begin', exact: true }).focus();
    await page.keyboard.press('Enter');
    await expect.poll(() => api.launched.length).toBe(1);
  });
}

test('while it is read the page says how far it is, and it is there again after a reload', async ({ page }, info) => {
  api.arrivalWork = { what: 'sorts', done: 1, of: 5 };
  const it = await read(page);
  await expect(it).toContainText('Part 2 of 5');
  await page.screenshot({ path: info.outputPath('reads.png') });
  await page.reload();
  await expect(page.getByTestId('bring'), 'the address says where one is').toBeVisible();
  await page.getByRole('radio', { name: 'example/one' }).click();
  await expect(it).toContainText('Part 2 of 5');
  api.arrivalWork = null;
  api.arrival.state = 'look';
  await expect(it.getByRole('heading', { name: 'This is what I know about one' })).toBeVisible();
});

test('what does not work is said, and goes on with a tap', async ({ page }, info) => {
  api.arrivalNo = 'There is no text among these files that can be read.';
  const it = await read(page);
  await expect(it.getByRole('alert')).toContainText('There is no text among these files');
  api.arrivalNo = '';
  api.arrivalWork = { what: 'sorts', done: 0, of: 2, why: 'No subscription has room now to read your notes. They are kept.' };
  await it.getByRole('button', { name: 'Read them' }).click();
  await expect(it.getByRole('alert')).toContainText('No subscription has room now');
  await page.screenshot({ path: info.outputPath('no-room.png') });
  await it.getByRole('button', { name: 'Try again' }).click();
  await expect(it.getByRole('heading', { name: 'This is what I know about one' })).toBeVisible();
  api.arrivalWork = { what: 'begins', done: 2, of: 6, why: 'The Git server has a problem. What has found its place stays, and nothing is made twice.' };
  await it.getByRole('button', { name: 'Begin', exact: true }).click();
  await expect(it.getByRole('alert')).toContainText('nothing is made twice');
  expect(api.launched).toEqual([]);
  api.arrivalWork = null;
  await it.getByRole('button', { name: 'Go on', exact: true }).click();
  await expect.poll(() => api.launched.length).toBe(1);
});

test('without a line nothing looks kept that is not, and a slow server is said', async ({ page }, info) => {
  const it = await read(page);
  const slow = thing(page, 'slow on the first request');
  await page.route(/\/arrivals\/brought-1$/, (r) => r.abort());
  await slow.getByRole('checkbox').uncheck({ force: true }).catch(() => {}); // it does not stay out
  await expect(slow.getByRole('alert')).toContainText('This did not change: ');
  await expect(slow.getByRole('checkbox')).toBeChecked();
  await page.screenshot({ path: info.outputPath('no-line.png') });
  await page.unroute(/\/arrivals\/brought-1$/);
  await slow.getByRole('checkbox').uncheck();
  await expect(slow.getByRole('alert')).toHaveCount(0);

  let answers = () => {};
  const held = new Promise<void>((go) => { answers = go; });
  await page.route(/\/api\/v1\/arrivals\?/, async (r) => { await held; await r.fallback(); });
  await page.reload();
  await page.getByRole('radio', { name: 'example/one' }).click();
  await expect(it.getByRole('status').first()).toBeVisible();
  await expect(it.locator('.project'), 'what was chosen stands there at once').toContainText('example/one');
  answers();
  await expect(it.getByRole('heading', { name: 'This is what I know about one' })).toBeVisible();
});

test('who corrects a thing keeps the words while an earlier tick is on its way', async ({ page }) => {
  await read(page);
  const slow = thing(page, 'slow on the first request');
  let answers = () => {};
  const held = new Promise<void>((go) => { answers = go; });
  await page.route(/\/arrivals\/brought-1$/, async (r) => { await held; await r.fallback(); });
  await slow.getByRole('checkbox').uncheck();
  await slow.getByRole('button', { name: /^Correct/ }).click();
  await slow.getByRole('textbox', { name: 'Its words' }).fill('The kettle is slow');
  const arrived = page.waitForResponse(/\/arrivals\/brought-1$/);
  answers();
  await arrived;
  await expect(slow.getByRole('button', { name: 'Keep it so' })).toBeEnabled();
  await expect(slow.getByRole('textbox', { name: 'Its words' })).toHaveValue('The kettle is slow');
});

test('long words without a space stay on the page', async ({ page }, info) => {
  await page.setViewportSize(SIZES[0]);
  const it = await read(page);
  const long = 'Donaudampfschifffahrtsgesellschaft'.repeat(12);
  for (const n of [0, 1, 2]) Object.assign(api.arrival.things[n], { text: long, take: true });
  api.arrival.files[0].name = `${long}.md`;
  await page.reload();
  await page.getByRole('radio', { name: 'example/one' }).click();
  await expect(it.getByText(long).first()).toBeVisible();
  expect(await sideways(page)).toEqual([]);
  await it.getByText(long).first().scrollIntoViewIfNeeded();
  await page.screenshot({ path: info.outputPath('long.png') });
});

test('newer notes later show only what is new, and the lead that is there hears of them', async ({ page }, info) => {
  await read(page);
  const all = api.arrival;
  Object.assign(all, { state: 'begun', begun: '2026-01-02T10:00:00Z', became: { pull: 12, pull_link: 'https://git.example.org/pulls/12', inside: 2 } });
  api.sessions = [...api.sessions, agent('cem', { team: 'one', repo_url: ONE, plan: { goal: 'Bake' } })];
  await page.reload();
  const it = page.getByTestId('bring');
  await page.getByRole('radio', { name: 'example/one' }).click();
  await expect(it.getByTestId('bring-moved')).toContainText(/one moved in on (January 2|2 January)/);
  await expect(it.getByRole('link', { name: 'Take it all with you' })).toHaveAttribute('href', /arrivals\/along\?.*one\.git/);
  await expect(it.getByTestId('bring-moved')).toContainText('2 notes stay inside Agenity');
  await page.screenshot({ path: info.outputPath('moved.png') });
  Object.assign(all, { state: 'look' });
  for (const t of all.things) t.became = t.take;
  Object.assign(all.things.find((t: any) => t.text.includes('tax office')), { new: true, became: false });
  await page.reload();
  await page.getByRole('radio', { name: 'example/one' }).click();
  await expect(it.getByRole('heading', { name: 'This is new' })).toBeVisible();
  await expect(it.getByTestId('bring-thing')).toHaveCount(1);
  await it.getByRole('button', { name: 'Begin', exact: true }).click();
  await expect.poll(() => api.sent.length).toBe(1);
  expect(api.sent[0].body).toContain('newer notes');
  expect(api.launched).toEqual([]);
});

test('what was made before is named when others can read it by now, and a ticket of an earlier try too', async ({ page }) => {
  await read(page);
  api.arrivalPublic = true;
  Object.assign(api.arrival, { public: true, state: 'begun', begun: '2026-01-02T10:00:00Z', became: { tickets: [9, 10, 4], beside: [4], pull: 12, pull_link: 'https://git.example.org/pulls/12', opened: true } });
  await page.reload();
  const it = page.getByTestId('bring');
  await page.getByRole('radio', { name: 'example/one' }).click();
  await expect(it.getByTestId('bring-others')).toContainText('They can read what you brought before too: tickets #4, #9, and #10, and pull request #12.');
  await expect(it.getByTestId('bring-moved')).toContainText('Ticket #4 was made before you took it out or changed it.');
});

/** The buttons that lie over each other. */
const apart = (it: Locator) => it.getByRole('button').evaluateAll((all) => all.flatMap((a, i) => all.slice(i + 1).filter((b) => {
  const x = a.getBoundingClientRect(), y = b.getBoundingClientRect();
  return x.left < y.right - 1 && y.left < x.right - 1 && x.top < y.bottom - 1 && y.top < x.bottom - 1;
}).map((b) => `${a.textContent} over ${b.textContent}`)));
const again = async (page: Page) => { await page.reload(); await page.getByRole('radio', { name: 'example/one' }).click(); await expect(page.getByRole('heading', { name: 'This is what I know about one' })).toBeVisible(); };

for (const size of SIZES) {
  test(`what others can read is said before the first note, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    api.arrivalPublic = true;
    const it = await chosen(page);
    const others = it.getByTestId('bring-others');
    await expect(others).toContainText('Others can read this repository');
    await page.screenshot({ path: info.outputPath('others.png') });
    expect((await others.boundingBox())!.y, 'above all that one can press').toBeLessThan((await it.getByTestId('bring-drop').boundingBox())!.y);
    await it.getByTestId('bring-files').setInputFiles([note('sheet.md')]);
    await it.getByRole('button', { name: 'Read them' }).click();
    await expect(it.getByRole('heading', { name: 'This is what I know about one' })).toBeVisible();
    api.arrival.public = true;
    const tax = api.arrival.things.find((t: any) => t.text.includes('tax office')), slow = api.arrival.things.find((t: any) => t.text.includes('slow on the first'));
    Object.assign(tax, { names: true, way: 'inside' });
    for (const t of api.arrival.things) if (t.kind === 'fact') t.way = 'inside';
    await again(page);
    await expect(others, 'above the first tick too').toBeVisible();
    expect((await others.boundingBox())!.y).toBeLessThan((await it.getByRole('checkbox').first().boundingBox())!.y);
    await expect(it.locator('[data-kind="fact"]')).toContainText('Stays inside Agenity and does not go into the repository.');
    await expect(it.locator('[data-kind="task"]')).toContainText('Each becomes a ticket. Others can read it at once.');
    await expect(it.locator('[data-kind="rule"]')).toContainText('Others can read it there at once, also before you merge it.');
    expect(slow.kind).toBe('fact');
    await expect(thing(page, 'tax office')).toContainText('It could name a person or a company, so it stays inside Agenity.');
    await expect(it.locator('.end')).toContainText('inside Agenity');
    await thing(page, 'tax office').scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath('names.png') });
    expect(await apart(thing(page, 'tax office'))).toEqual([]);
    expect(await sideways(page)).toEqual([]);
    await page.emulateMedia({ colorScheme: 'dark' });
    await expect.poll(() => paleTexts(page, '[data-testid="bring"]')).toEqual([]);
    await page.screenshot({ path: info.outputPath('names-dark.png') });
    await thing(page, 'tax office').getByRole('button', { name: /^It names nobody: / }).click();
    await expect(thing(page, 'tax office')).toContainText('It names nobody, you say.');
    expect(api.saidOf).toMatchObject([{ thing: tax.id, nobody: true }]);
    await thing(page, 'tax office').getByRole('button', { name: /^It does name somebody: / }).click();
    await expect(thing(page, 'tax office')).toContainText('so it stays inside Agenity');
  });

  test(`steps are one ticket, and what lies in the repository is not written there again, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    const it = await read(page);
    await expect(it.getByTestId('bring-lies'), 'none of these files lies there').toHaveCount(0);
    api.arrival.files[1].lies = 'docs/notes/lessons.md';
    for (const t of api.arrival.things) if (['decided', 'refused', 'fact'].includes(t.kind)) Object.assign(t, { take: false, why: 'there', way: 'pull' });
    const task = api.arrival.things.find((t: any) => t.kind === 'task' && !t.ticket);
    task.text = 'New tax rates for the till\n1. [x] Fill the table of rates from the letter of the office\n2. [ ] The till shows both\n3. [ ] Print old bills with the old one';
    await again(page);
    const lies = it.getByTestId('bring-lies');
    await expect(lies.getByRole('heading', { name: 'One file lies in the repository already' })).toBeVisible();
    await expect(lies).toContainText('docs/notes/lessons.md');
    await expect(it.locator('[data-kind="refused"]')).toContainText('2 stand in the repository already.');
    await expect(it.locator('[data-kind="refused"]').getByRole('checkbox')).toHaveCount(0);
    const steps = thing(page, 'New tax rates for the till');
    expect((await steps.locator('.words').innerText()).split('\n'), 'each step has its line').toHaveLength(4);
    await expect(steps.getByRole('checkbox', { name: 'Take along: New tax rates for the till', exact: true })).toBeChecked();
    await steps.getByRole('button', { name: /^Correct/ }).click();
    await expect(steps.getByRole('textbox', { name: 'Its words' })).toHaveValue(task.text);
    await steps.scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath('steps.png') });
    await steps.getByRole('button', { name: /^Leave it: / }).click();
    await lies.scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath('lies.png') });
    expect(await sideways(page)).toEqual([]);
    await page.emulateMedia({ colorScheme: 'dark' });
    await expect.poll(() => paleTexts(page, '[data-testid="bring"]')).toEqual([]);
    await page.screenshot({ path: info.outputPath('lies-dark.png') });
  });

  test(`a line that is held back shows its place, and its words only to who opens it, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    api.arrivalHeld = 'the PIN of the pinpad in the demo is 4417';
    const it = await read(page);
    const held = it.getByTestId('bring-held');
    api.arrival.files[2].out = [...Array.from({ length: 17 }, (_, i) => 2 * i + 5), 50, 51, 52]; // the last three below each other
    await again(page);
    await expect(held.getByRole('heading', { name: '21 lines are held back' })).toBeVisible();
    await expect(held.getByRole('button', { name: /^Line \d+ of sheet\.md/ })).toHaveCount(12);
    await held.getByRole('button', { name: 'Show 6 more' }).click();
    await held.scrollIntoViewIfNeeded();
    await expect(page.locator('body')).not.toContainText('4417');
    await held.getByRole('button', { name: 'Line 25 of sheet.md' }).click();
    await expect(held).toContainText('the PIN of the pinpad in the demo is 4417');
    await expect(held.getByRole('button', { name: 'Line 25 of sheet.md' })).toHaveAttribute('aria-expanded', 'true');
    await page.screenshot({ path: info.outputPath('held.png') });
    expect(await apart(held), 'a finger meets one of them').toEqual([]);
    expect(await sideways(page)).toEqual([]);
    expect(await paleTexts(page, '[data-testid="bring"]')).toEqual([]);
    await page.emulateMedia({ colorScheme: 'dark' });
    await expect.poll(() => paleTexts(page, '[data-testid="bring"]')).toEqual([]);
    await page.screenshot({ path: info.outputPath('held-dark.png') });
    api.arrivalWork = { what: 'sorts', done: 0, of: 1 };
    await held.getByRole('button', { name: 'It holds no secret: let it in' }).click();
    await expect(it.locator('.end').getByRole('status')).toHaveText('What you let in is being read…');
    await expect(held.getByRole('heading', { name: '20 lines are held back' }), 'the keyboard goes on from there').toBeFocused();
    await expect(it.getByRole('button', { name: 'Begin', exact: true })).toBeDisabled();
    expect(api.saidOf).toMatchObject([{ let: { file: 2, line: 25 } }]);
    api.arrivalWork = null;
    api.arrivalHeld = '| One | plum |\n| Two | leek |\n| Three | kale |';
    await held.getByRole('button', { name: 'Lines 50 to 52 of sheet.md' }).click();
    await expect(held.getByRole('code')).toHaveText('| One | plum |\n| Two | leek |\n| Three | kale |');
    await page.screenshot({ path: info.outputPath('held-piece.png') });
    await held.getByRole('button', { name: 'They hold no secret: let them in' }).click();
    await expect(held.getByRole('heading', { name: '17 lines are held back' })).toBeFocused();
    expect(api.saidOf[1]).toMatchObject({ let: { file: 2, line: 50, to: 52 } });
    await expect(it.getByRole('button', { name: 'Begin', exact: true })).toBeEnabled();
    expect(await page.evaluate(() => JSON.stringify({ ...localStorage, ...sessionStorage })), 'the page keeps it nowhere').not.toContain('4417');
  });
}

test('nobody could find out whether others can read it: that is said too', async ({ page }) => {
  api.arrivalPublic = null;
  const it = await chosen(page);
  await expect(it.getByTestId('bring-others')).toContainText('Nobody could find out whether others can read this repository');
});

test('nothing is ticked that is not on the page, and what is left out does not fill it', async ({ page }) => {
  const it = await read(page);
  const one = api.arrival.things.find((t: any) => t.kind === 'task' && t.take), more = (n: number, how: object) => Array.from({ length: n }, (_, i) => ({ ...one, ...how, id: `${(how as any).kind}-${i}`, text: `${(how as any).kind} number ${i}` }));
  api.arrival.things.push(...more(30, { kind: 'task' }), ...more(30, { kind: 'done', take: false }));
  api.arrival.left = Array.from({ length: 800 }, (_, i) => ({ name: `notes/${i}.md`, why: 'many' }));
  api.arrival.files.push({ ...api.arrival.files[1] }, { ...api.arrival.files[1] }); // two names that are held back are the same
  await again(page);
  await expect(thing(page, 'task number ')).toHaveCount(30);
  await expect(it.locator('[data-kind="done"]').getByTestId('bring-thing')).toHaveCount(6);
  await expect(it.getByTestId('bring-left').getByRole('listitem')).toHaveCount(12);
  await it.getByTestId('bring-left').getByRole('button', { name: 'Show 788 more' }).click();
  await expect(it.getByTestId('bring-left').getByRole('listitem')).toHaveCount(800);
  await it.locator('[data-kind="done"]').getByRole('button', { name: /^Show \d+ more/ }).click();
  const done = thing(page, 'done number 29').getByRole('checkbox');
  await done.check();
  await done.uncheck();
  await expect(done, 'the list does not close under the hand').toBeVisible();
  await it.getByRole('checkbox', { name: /^Keep the draft for me/ }).check();
  await it.getByRole('button', { name: 'Begin', exact: true }).click();
  await expect.poll(() => api.launched.length).toBe(1);
  expect(api.arrivalSays.keep).toBe(true);
  expect(api.arrivalSays.seen).toContain('task-29');
  expect(api.arrivalSays.seen.filter((id: string) => id.startsWith('done')), 'nobody ticked these').toEqual([]);
});

test('words that could be a secret are asked for once more', async ({ page }) => {
  await read(page);
  const slow = thing(page, 'slow on the first request');
  await slow.getByRole('button', { name: /^Correct/ }).click();
  await slow.getByRole('textbox', { name: 'Its words' }).fill('The password is on the lid');
  await slow.getByRole('button', { name: 'Keep it so' }).click();
  await expect(slow.getByRole('alert')).toContainText('could hold a password or a key');
  await slow.getByRole('button', { name: 'It holds no secret: keep it so' }).click();
  await expect(thing(page, 'The password is on the lid')).toBeVisible();
  await expect(page.getByTestId('bring').getByRole('alert')).toHaveCount(0);
  expect(api.saidOf.at(-1)).toMatchObject({ text: 'The password is on the lid', sure: true });
});

test('after the beginning it can still be forgotten', async ({ page }) => {
  const it = await read(page);
  Object.assign(api.arrival, { state: 'begun', begun: '2026-01-02T10:00:00Z', became: { pull: 12, pull_link: 'https://git.example.org/pulls/12' } });
  await page.reload();
  await page.getByRole('radio', { name: 'example/one' }).click();
  await it.getByRole('button', { name: 'Forget all of this' }).click();
  await expect(it).toContainText('The tickets, the pull request and what lies in the Library stay.');
  await it.getByRole('button', { name: 'Forget it', exact: true }).click();
  await expect(it.getByTestId('bring-drop'), 'it begins from nothing').toBeVisible();
  expect(api.arrival).toBeNull();
});

test('a drop brings the folders too, and leaves what is no note', async ({ page }) => {
  const it = await chosen(page);
  const data = await page.evaluateHandle(() => { const d = new DataTransfer(); d.items.add(new File(['- a'], 'plan.md')); d.items.add(new File(['x'], 'id_rsa')); return d; });
  await it.getByTestId('bring-drop').dispatchEvent('drop', { dataTransfer: data });
  await expect(it).toContainText('1 file to bring');
  await expect(it).toContainText('id_rsa');
  await it.getByRole('button', { name: 'Leave plan.md out' }).click();
  await expect(it.getByRole('button', { name: 'Read them' })).toBeDisabled();
});
