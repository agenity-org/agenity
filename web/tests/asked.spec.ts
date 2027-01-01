// A ticket that waits for its proof always has somebody who is asked (docs/adr/0057): the person finds the question in the Inbox (docs/adr/0065), one for each
// ticket, and where an agent looks Home says which. In a real browser with a stand-in for the daemon.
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

async function open(page: Page, { size = SCREENS.computer, theme = 'light', to = '#/inbox' } = {}) {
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
const you = (page: Page) => page.getByTestId('home-page').getByRole('region', { name: 'What holds the work up' }), talk = (page: Page) => page.getByTestId('conversation');
const rows = (page: Page) => page.getByTestId('in-row'), item = (page: Page) => page.getByTestId('in-item'), form = (page: Page) => page.getByTestId('in-form');
const number = (page: Page) => place(page, 'Inbox').getByLabel(/waits? for you/);
async function good(page: Page, root: string) {
  expect(await paleTexts(page, root), 'texts that are hard to read').toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'it is as wide as the screen').toBe(true);
  expect(await page.locator(root).evaluate((top) => [...top.querySelectorAll('button, a')].filter((b) => { const r = b.getBoundingClientRect(); return r.width > 0 && r.height < 43.5; }).map((b) => b.textContent)), 'too small for a finger').toEqual([]);
}

for (const [screen, theme] of [['phone', 'light'], ['phone', 'dark'], ['tablet', 'light'], ['computer', 'light']] as const) {
  test(`one ticket: what to open, and the answer, ${screen}, ${theme}`, async ({ page }, info) => {
    const q = asks(2, 'Page with good morning in five languages');
    await open(page, { size: SCREENS[screen], theme });
    await expect(number(page)).toHaveText('1');
    await expect(rows(page)).toHaveCount(1);
    await rows(page).first().click();
    await expect(page.getByRole('heading', { name: 'Ticket 2, Page with good morning in five languages: does it work?' })).toBeVisible();
    await expect(item(page)).toContainText('Open index.html. It is proven when: the page shows it in five languages.');
    await expect(form(page).locator('.button')).toHaveText(['It works', 'It does not work', 'Open the ticket']);
    await good(page, '[data-testid="in-item"]');
    await page.screenshot({ path: info.outputPath(`asked-one-${screen}-${theme}.png`) });

    await item(page).getByRole('button', { name: 'Open index.html' }).click();
    await expect(page).toHaveURL(/#\/agent\/lead\/files/);
    await page.goBack();
    await form(page).getByRole('button', { name: 'It works', exact: true }).click();
    await expect(form(page)).toHaveCount(0);
    await expect(number(page)).toHaveCount(0);
    expect(api.items.find((i) => i.id === q.id)).toMatchObject({ how: 'answered', said: 'It works' });
  });
}

test('several tickets are one line each, and what is being written about one of them is not lost', async ({ page }) => {
  const door = asks(2, 'The door'), window_ = asks(3, 'The window', { with: door.id, opens: ['https://shop.example.org/window/'] }), roof = asks(4, 'The roof', { with: door.id, opens: ['http://127.0.0.1:3000/'] });
  const one = (title: string) => rows(page).filter({ hasText: title });
  await open(page);
  await expect(number(page), 'each ticket is a question').toHaveText('3');
  await expect(rows(page)).toHaveCount(3);
  await one('The roof').click();
  await expect(form(page)).toBeVisible();
  await expect(item(page).getByText('Open 127.0.0.1'), 'what only the computer of the agent reaches').toHaveCount(0);
  await one('The window').click();
  await expect(item(page).getByRole('link', { name: 'Open shop.example.org/window', exact: true })).toHaveAttribute('href', 'https://shop.example.org/window/');
  await form(page).getByRole('button', { name: 'It does not work' }).click();
  const field = page.getByLabel('What did you see?');
  await expect(field).toBeFocused();
  await page.keyboard.type('It opens to the');
  api.answered(roof.id, 'It works'); // on their phone
  await expect(rows(page)).toHaveCount(2);
  await expect(field).toBeFocused();
  await page.keyboard.type(' wrong side.');
  await expect(field).toHaveValue('It opens to the wrong side.');
  await page.keyboard.press('Enter');
  await expect.poll(() => api.items.find((i) => i.id === window_.id).said).toMatch(/^It does not work.*It opens to the wrong side\.$/);
  await expect(number(page), 'the first one still waits').toHaveText('1');
});

test('the conversation leads to each of them in the Inbox', async ({ page }) => {
  const door = asks(2, 'The door'), window_ = asks(3, 'The window', { with: door.id });
  await open(page, { size: SCREENS.phone, to: '#/talk/lead' });
  await expect(talk(page).getByTestId('message').filter({ hasText: 'Ticket 2, The door: does it work?' })).toHaveCount(1);
  await expect(talk(page).getByRole('button', { name: 'It works', exact: true }), 'the proof has its form in the Inbox').toHaveCount(0);
  await talk(page).getByRole('link', { name: 'Answer it in the Inbox' }).click();
  await form(page).getByRole('button', { name: 'It works', exact: true }).click();
  await expect.poll(() => api.items.find((i) => i.id === door.id).ended).toBeTruthy();
  await page.goto(`${api.url}/app/#/talk/lead`);
  await expect(talk(page).getByRole('link', { name: 'Answer it in the Inbox' }), 'the other one still waits').toHaveAttribute('href', new RegExp(`#/inbox/open/${window_.id}`));
});

// The number at Home says that a ticket waits: so it says with whom that is.
for (const [what, proofs, says] of [
  ['nobody was asked yet', [{ ticket: 2 }], 'Agenity sees to it that somebody looks whether ticket 2 works.'],
  ['an agent looks', [{ ticket: 2, who: 'eyes' }], 'eyes looks whether ticket 2 works.'],
  ['several', [{ ticket: 2, who: 'eyes' }, { ticket: 3 }, { ticket: 4 }, { ticket: 7 }, { ticket: 9, who: 'eyes' }], 'eyes looks whether tickets 2 and 9 work. Agenity sees to it that somebody looks whether tickets 3, 4 and 7 work.'],
  ['they have said something else', [{ ticket: 2, yours: true }], 'You can still say on the Board whether ticket 2 works.'],
  ['none', undefined, ''],
] as const) test(`Home says who looks: ${what}`, async ({ page }, info) => {
  Object.assign(api.home.shop, { says: '0 of 1 ticket proven, 1 waits for its proof, and nobody is at work.', proofs });
  await open(page, { to: '#/home' });
  await expect(page.getByTestId('numbers')).toBeVisible();
  if (says) await expect(you(page).locator('p')).toHaveText(says);
  else await expect(you(page), 'nothing holds the work up, and nothing says so').toHaveCount(0);
  await good(page, '[data-testid="home-page"]');
  if (what === 'several') await page.screenshot({ path: info.outputPath('asked-who-looks.png') });
});

test('above all projects it names no numbers', async ({ page }) => {
  api.sessions.push(agent('ben', { team: 'bakery', plan: { goal: 'y' } }));
  api.home[''] = { proofs: [{ ticket: 2 }, { ticket: 2, who: 'eyes' }, { ticket: 3 }] };
  await open(page, { to: '#/home' });
  await expect(you(page).locator('p')).toHaveText('eyes looks whether 1 ticket works. Agenity sees to it that somebody looks whether 2 tickets work.');
});
