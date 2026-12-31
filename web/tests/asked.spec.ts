// A ticket that waits for its proof always has somebody who is asked (docs/adr/0052): the person finds the question on Home, one card for all tickets of a
// project, and where nothing waits for them Home says who looks. In a real browser with a stand-in for the daemon.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { place } from './page';
import { agent, standIn, type StandIn } from './stand-in';

const SCREENS = { phone: { width: 390, height: 844 }, tablet: { width: 720, height: 1000 }, computer: { width: 1360, height: 860 } };
const REPO = 'https://git.example.org/ada/shop';
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

let api: StandIn;
let pageErrors: string[];

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('lead', { team: 'shop', repo_url: REPO, plan: { goal: 'x' } })];
  api.home.shop = { says: '0 of 1 ticket proven, 1 waits for its proof, and nobody is at work: one question waits for you.', lead: 'lead', unit: 'tickets', proven: 0, of: 1 };
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

async function open(page: Page, { size = SCREENS.computer, theme = 'light', to = '' } = {}) {
  await page.setViewportSize(size);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); localStorage.setItem('ws-theme', t); if (!localStorage.getItem('ws-chat')) localStorage.setItem('ws-chat', 'lead'); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await place(page, 'Home').waitFor();
}
/** As Agenity asks in the place of the one who leads: all but the first stand on its card and have no message of their own. */
const asks = (number: number, title: string, more: any = {}) => api.tells('lead', 'question', `Ticket ${number}, ${title}: does it work?`, {
  by: 'Agenity', proof: true, ticket: number, repo: REPO, at: ago(3), choices: ['It works', 'It does not work'], opens: ['index.html'],
  why: 'Open index.html. It is proven when: the page shows it in five languages.', ...more,
});
const home = (page: Page) => page.getByTestId('home'), you = (page: Page) => home(page).locator('.you'), talk = (page: Page) => page.getByTestId('conversation');
const card = (page: Page) => home(page).getByTestId('proofs'), lines = (page: Page) => card(page).getByTestId('question');
const number = (page: Page) => place(page, 'Home').getByLabel(/waits? for you/);
async function good(page: Page, root: string) {
  expect(await paleTexts(page, root), 'texts that are hard to read').toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'it is as wide as the screen').toBe(true);
  expect(await page.locator(root).evaluate((top) => [...top.querySelectorAll('button, a')].filter((b) => { const r = b.getBoundingClientRect(); return r.width > 0 && r.height < 43.5; }).map((b) => b.textContent)), 'too small for a finger').toEqual([]);
}

for (const [screen, size] of Object.entries(SCREENS)) for (const theme of ['light', 'dark']) {
  test(`one ticket: what to open, and the answer, ${screen}, ${theme}`, async ({ page }, info) => {
    const q = asks(2, 'Page with good morning in five languages');
    await open(page, { size, theme });
    await expect(page.getByTestId('home-says')).toHaveText('0 of 1 ticket proven, 1 waits for its proof, and nobody is at work: one question waits for you.');
    await expect(you(page)).not.toContainText('Nothing waits for you');
    await expect(number(page)).toHaveText('1');
    await expect(card(page)).toHaveCount(1);
    await expect(card(page)).toContainText('Tech Lead · 3 minutes ago');
    await expect(card(page).getByRole('heading')).toHaveText(['Ticket 2, Page with good morning in five languages: does it work?']);
    await expect(card(page)).toContainText('Open index.html. It is proven when: the page shows it in five languages.');
    await expect(card(page).locator('.button')).toHaveText(['Open index.html', 'It works', 'It does not work', 'Open the ticket', 'You decide']);
    await good(page, '[data-testid="proofs"]');
    await page.screenshot({ path: info.outputPath(`asked-one-${screen}-${theme}.png`) });

    await card(page).getByRole('button', { name: 'Open index.html' }).click();
    await expect(page).toHaveURL(/#\/agent\/lead\/files/);
    await page.goBack();
    await card(page).getByRole('button', { name: 'It works', exact: true }).click();
    await expect(card(page)).toHaveCount(0);
    await expect(you(page)).toContainText('Nothing waits for you.');
    await expect(number(page)).toHaveCount(0);
    expect(api.items.find((i) => i.id === q.id)).toMatchObject({ how: 'answered', said: 'It works' });
  });

  test(`several tickets are one card, ${screen}, ${theme}`, async ({ page }, info) => {
    Object.assign(api.home.shop, { says: '0 of 5 tickets proven, 5 wait for their proof, and nobody is at work: 5 questions wait for you.', of: 5 });
    const first = asks(2, 'The door', { why: 'Open index.html. It is proven when: the door opens.' });
    for (const [n, title, at] of [[3, 'The window', 'https://shop.example.org/window/'], [4, 'The roof', 'http://127.0.0.1:3000/'], [5, 'The floor', ''], [6, 'The lamp', '']] as const) {
      asks(n, title, { with: first.id, opens: at ? [at] : undefined, why: `${at ? `Open ${at}.` : 'Nobody has said what to open. What was done stands in the ticket.'} It is proven when: somebody sees ${title.toLowerCase()}.` });
    }
    await open(page, { size, theme });
    await expect(card(page)).toHaveCount(1);
    await expect(number(page), 'each ticket is a question').toHaveText('5');
    await expect(card(page).getByRole('heading', { level: 3 })).toHaveText('5 tickets are built. Do they work?');
    await expect(card(page).getByRole('heading', { level: 4 })).toHaveText(['Ticket 2, The door: does it work?', 'Ticket 3, The window: does it work?', 'Ticket 4, The roof: does it work?']);
    await expect(lines(page).nth(1).getByRole('link', { name: 'Open shop.example.org/window', exact: true })).toHaveAttribute('href', 'https://shop.example.org/window/');
    await expect(lines(page).nth(2).locator('.button'), 'what only the computer of the agent reaches').toHaveText(['It works', 'It does not work', 'Open the ticket', 'You decide']);
    await good(page, '[data-testid="proofs"]');
    await page.locator(screen === 'computer' ? '[data-testid="home"]' : 'body').screenshot({ path: info.outputPath(`asked-several-${screen}-${theme}.png`) });

    // With the keyboard alone: the others come, and it goes on at the first of them.
    await card(page).getByRole('button', { name: 'Show 2 more' }).focus();
    await page.keyboard.press('Enter');
    await expect(card(page).getByRole('heading', { level: 4 })).toHaveCount(5);
    await expect(lines(page).nth(3)).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(lines(page).nth(3).getByRole('button', { name: 'It works', exact: true })).toBeFocused();
  });
}

test('they are answered one after the other, and nothing that is being written is lost', async ({ page }) => {
  const first = asks(2, 'The door'), second = asks(3, 'The window', { with: first.id }), third = asks(4, 'The roof', { with: first.id }), fourth = asks(5, 'The lamp', { with: first.id });
  await open(page);
  await expect(card(page).getByRole('heading', { level: 4 })).toHaveCount(3);
  await lines(page).nth(0).getByRole('button', { name: 'It works', exact: true }).click();
  await expect(card(page).getByRole('heading', { level: 4 }), 'the next one takes its place').toHaveText([/^Ticket 3,/, /^Ticket 4,/, /^Ticket 5,/]);
  await lines(page).nth(0).getByRole('button', { name: 'It does not work' }).click();
  const field = card(page).getByLabel('What did you see?');
  await expect(field).toBeFocused();
  await page.keyboard.type('It opens to the');
  api.answered(third.id, 'It works'); // on their phone
  await expect(card(page).getByRole('heading', { level: 4 })).toHaveText(['Ticket 3, The window: does it work?', 'Ticket 5, The lamp: does it work?']);
  await expect(field).toBeFocused();
  await page.keyboard.type(' wrong side.');
  await expect(field).toHaveValue('It opens to the wrong side.');
  api.answered(fourth.id, 'It works');
  await expect(lines(page)).toHaveCount(1);
  await expect(field, 'also when it is the last one').toBeFocused();
  await page.keyboard.press('Enter');
  await expect(card(page)).toHaveCount(0);
  await expect(you(page)).toContainText('Nothing waits for you.');
  expect(api.items.filter((i) => i.kind === 'question').map((i) => i.said)).toEqual(['It works', 'It does not work: It opens to the wrong side.', 'It works', 'It works']);
  expect(second.with).toBe(first.id);
});

test('on a phone the conversation has all of them too', async ({ page }, info) => {
  const first = asks(2, 'The door'), second = asks(3, 'The window', { with: first.id }), other = asks(4, 'The roof', { with: first.id });
  await open(page, { size: SCREENS.phone, to: '#/talk/lead' });
  await expect(talk(page).getByTestId('message').filter({ hasText: 'Ticket 2, The door: does it work?' })).toHaveCount(1);
  await expect(talk(page).getByTestId('proofs')).toContainText('And 2 more tickets:');
  await expect(talk(page).getByTestId('proofs').getByRole('heading', { level: 4 })).toHaveText(['Ticket 3, The window: does it work?', 'Ticket 4, The roof: does it work?']);
  await good(page, '[data-testid="proofs"]');
  await page.screenshot({ path: info.outputPath('asked-talk-phone.png') });
  await talk(page).getByTestId('proofs').getByRole('button', { name: 'It works', exact: true }).first().click();
  await expect(talk(page).getByTestId('proofs')).toContainText('And one more ticket:');
  await talk(page).getByTestId('question').first().getByRole('button', { name: 'It works', exact: true }).click();
  await expect(talk(page).getByTestId('proofs'), 'the first one is answered, and the other one still waits').toContainText('Ticket 4, The roof: does it work?');
  expect([first, second, other].map((q) => q.said)).toEqual(['It works', 'It works', undefined]);
});

test('beside Home the conversation leads to the card', async ({ page }) => {
  const first = asks(2, 'The door');
  asks(3, 'The window', { with: first.id });
  await open(page);
  await expect(talk(page).getByTestId('question')).toHaveCount(0);
  await talk(page).getByRole('button', { name: 'Answer it on Home' }).click();
  await expect(lines(page).nth(0)).toBeFocused();
  await lines(page).nth(0).getByRole('button', { name: 'It works', exact: true }).click();
  await expect(lines(page)).toHaveCount(1);
  await talk(page).getByRole('button', { name: 'Answer it on Home' }).click();
  await expect(lines(page).nth(0)).toBeFocused();
  await expect(lines(page).nth(0)).toContainText('Ticket 3, The window: does it work?');
});

// Nothing waits for them, and the number above it says that a ticket waits: so it says with whom that is.
for (const [what, proofs, says] of [
  ['nobody was asked yet', [{ ticket: 2 }], 'Nothing waits for you. Agenity sees to it that somebody looks whether ticket 2 works.'],
  ['an agent looks', [{ ticket: 2, who: 'eyes' }], 'Nothing waits for you. eyes looks whether ticket 2 works.'],
  ['several', [{ ticket: 2, who: 'eyes' }, { ticket: 3 }, { ticket: 4 }, { ticket: 7 }, { ticket: 9, who: 'eyes' }], 'Nothing waits for you. eyes looks whether tickets 2 and 9 work. Agenity sees to it that somebody looks whether tickets 3, 4 and 7 work.'],
  ['they have said something else', [{ ticket: 2, yours: true }], 'Nothing waits for you. You can still say on the Board whether ticket 2 works.'],
  ['none', undefined, 'Nothing waits for you.'],
] as const) test(`Home says who looks: ${what}`, async ({ page }, info) => {
  Object.assign(api.home.shop, { says: '0 of 1 ticket proven, 1 waits for its proof, and nobody is at work.', proofs });
  await open(page);
  await expect(you(page).locator('p').first()).toHaveText(says);
  await good(page, '[data-testid="home"]');
  if (what === 'several') await page.screenshot({ path: info.outputPath('asked-who-looks.png') });
});

test('above all projects it names no numbers', async ({ page }) => {
  api.sessions.push(agent('ben', { team: 'bakery', plan: { goal: 'y' } }));
  api.home[''] = { proofs: [{ ticket: 2 }, { ticket: 2, who: 'eyes' }, { ticket: 3 }] };
  await open(page);
  await expect(you(page).locator('p').first()).toHaveText('Nothing waits for you. eyes looks whether 1 ticket works. Agenity sees to it that somebody looks whether 2 tickets work.');
});
