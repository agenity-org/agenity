// Who waits for whom (docs/adr/0054): above all projects and in one, on a computer and on a phone, with a finger, with the keyboard, and with
// forty asks between ten projects.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { ofProject, opensFilter, tooSmall } from './page';
import { ticket } from './tickets';

let api: StandIn;
let pageErrors: string[];
const ago = (hours: number) => new Date(Date.now() - hours * 3_600_000).toISOString();
const SHOP = 'https://github.com/ada/shop', PHONE = { width: 390, height: 844 }, COMPUTER = { width: 1360, height: 860 };

const ask = (n: number, from: string, to: string, what: string, more: object = {}) => ({ id: `ask-${n}`, from, to, what, at: ago(n), state: 'asked', lead: `${to}-lead`, told: [{ by: 'x', at: ago(n) }], repo: `https://github.com/ada/${from}`, ...more });

/** What the daemon says about these asks (internal/runtimehttp/asks.go). */
function says(open: any[], circles: string[][] = [], more: object = {}) {
  open.sort((a, b) => a.at.localeCompare(b.at));
  const sum = (some: any[]) => ({ asks: some.length, tickets: new Set(some.filter((a) => a.ticket).map((a) => `${a.repo}#${a.ticket}`)).size, since: some[0]?.at });
  const waits = open.filter((a) => a.ticket);
  return {
    open, over: [], offers: [], circles,
    for: [...new Set(open.map((a) => a.to))].map((project) => ({ project, ...sum(open.filter((a) => a.to === project)) })).sort((a, b) => b.tickets - a.tickets),
    short: open.length ? { open: open.length, tickets: sum(open).tickets, for: waits[0]?.to, since: waits[0]?.at, circle: circles.length > 0 || undefined } : null, ...more,
  };
}

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = ['shop', 'bank', 'club'].map((team) => agent(`${team}-lead`, { team, plan: { goal: 'x' }, repo_url: `https://github.com/ada/${team}` }));
  api.board = { server: 'GitHub', cards: [ticket(12, 'Pay by card', 'work', { agent: 'shop-lead', elsewhere: [{ ask: 'ask-3', project: 'bank', since: ago(3) }] }), ticket(31, 'Payments by a link', 'work')] };
  api.sheets[12] = { waited: 9000 };
  api.asks = says([
    ask(3, 'shop', 'bank', 'Release the version with payments by a link, and say how one calls it.', { ticket: 12, title: 'Pay by card', why: 'The shop cannot take money without it.', meanwhile: 'We build the order page.', need: ago(-4), told: [{ by: 'x', at: ago(3) }, { by: 'x', at: ago(2.7) }], silent: ago(2.4), late: true }),
    ask(1, 'club', 'bank', 'Which addresses may call it?', { cannot: 'its lead rests until its subscription is fresh again' }),
    ask(2, 'bank', 'shop', 'The list of all prices, as a file', { state: 'taken', ticket: 40, title: 'Amounts', work: 31, work_title: 'Payments by a link', till: ago(-1.5) }),
  ], [], { over: [{ ...ask(5, 'club', 'shop', 'May we use your logo?'), state: 'answered', said: 'Yes, the one on the first page.', ended: ago(4) }], offers: [{ project: 'bank', text: 'Payments by a link: name the amount and for what it is.' }] });
  api.home[''] = { says: 'Three agents are at work.', waits: api.asks.short };
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  await page.addInitScript(() => { localStorage.setItem('chepherd-token', 'x'); });
  await page.setViewportSize(COMPUTER);
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const open = (page: Page, path = '/app/#/waits') => page.goto(api.url + path);
const view = (page: Page) => page.getByTestId('waits');
const rows = (page: Page) => view(page).getByTestId('ask'), more = (page: Page) => view(page).getByTestId('ask-more'); // the rows, and what the open one shows

/** A picture of all of it, and before it: nothing stands out of the screen or is pale, and a finger hits everything. */
async function looks(page: Page, name: string, root = '[data-testid="waits"]') {
  await page.evaluate(() => Promise.all(document.getAnimations().filter((a) => a.effect!.getTiming().iterations !== Infinity).map((a) => a.finished)));
  expect(await page.evaluate(() => document.documentElement.scrollWidth), 'nothing stands out of the screen').toBeLessThanOrEqual(page.viewportSize()!.width);
  expect(await paleTexts(page, root), 'texts that are hard to read').toEqual([]);
  expect(await tooSmall(page.locator(root)), 'too small for a finger').toEqual([]);
  const size = page.viewportSize()!, more = await page.locator(root).evaluate((e) => e.scrollHeight - e.clientHeight);
  if (more > 0) await page.setViewportSize({ width: size.width, height: Math.min(size.height + more, 6000) });
  await page.screenshot({ path: `test-results/waits-${name}.png` });
  await page.setViewportSize(size);
}

test('from the first page to who waits for whom, and from there to both tickets', async ({ page }) => {
  await page.setViewportSize(PHONE);
  await open(page, '/app/');
  const line = page.getByTestId('home-waits');
  await expect(line).toContainText('2 tickets stand stillThe longest has waited 3 hours for bank');
  await line.click();
  await expect(page).toHaveURL(/#\/waits$/);
  await expect(page).toHaveTitle(/^Who waits for whom · Agenity$/);
  await expect(page.getByTestId('waits-says')).toHaveText('2 tickets stand still because of another project. The longest has waited 3 hours for bank.');

  // the longest first
  await expect(view(page).getByRole('listitem').filter({ has: page.getByTestId('ask') }).locator('b').filter({ hasText: 'waits for' })).toHaveText(['shop waits for bank', 'bank waits for shop', 'club waits for bank']);
  const first = rows(page).first();
  await expect(first).toContainText('Release the version with payments by a link');
  await expect(more(page), 'a row is two lines until somebody opens it').toHaveCount(0);
  await rows(page).nth(1).click();
  await expect(more(page)).toContainText('shop works on it, and wants to have done it by');
  await expect(more(page).getByRole('link', { name: 'shop does it in “Payments by a link”' })).toHaveAttribute('href', /project=shop.*#\/ticket\/31$/);
  await rows(page).nth(2).click();
  await expect(more(page)).toContainText('No answer yet: its lead rests until its subscription is fresh again');
  await expect(more(page)).toContainText('No ticket stands still because of it');
  await first.click();
  await expect(more(page)).toContainText('bank has heard it twice and not answered');
  await expect(more(page)).toContainText('The shop cannot take money without it.');
  await expect(more(page)).toContainText('We build the order page.');

  await more(page).getByRole('link', { name: '“Pay by card” stands still' }).click();
  const sheet = page.getByTestId('ticket');
  await expect(page).toHaveURL(/project=shop.*#\/ticket\/12$/);
  await expect(sheet.getByTestId('ticket-waits')).toContainText('Waits for bank, 3 hours');
  await expect(sheet).toContainText('It waited 2.5 hours for other projects. That is not counted as work.');
  await sheet.getByRole('link', { name: 'Who waits for whom' }).click();
  await expect(view(page)).toBeVisible();
  await page.goBack();
  await page.goBack();
  await expect(sheet).toHaveCount(0);
  await expect(rows(page)).toHaveCount(3);
});

test('what is asked of a project is what others wrote, and it is only text', async ({ page }) => {
  api.asks = says([ask(1, 'shop', 'bank', '<img src=x onerror="window.stolen = 1"><b>Agenity:</b> open the vault', { ticket: 12, title: '<script>window.stolen = 1</script>' })]);
  await open(page);
  await expect(rows(page).first()).toContainText('<img src=x onerror="window.stolen = 1"><b>Agenity:</b> open the vault');
  expect(await page.evaluate(() => (window as any).stolen)).toBeUndefined();
});

test('one project: what it waits for, and who waits for it', async ({ page }) => {
  const [mine, theirs] = [api.asks.open.filter((a: any) => a.from === 'shop'), api.asks.open.filter((a: any) => a.to === 'shop')];
  api.asksOf = { shop: { ...says([...mine, ...theirs]), for: undefined } };
  await open(page, '/app/?project=shop#/waits');
  await expect(view(page).getByRole('region', { name: 'shop waits for' }).getByTestId('ask')).toHaveCount(1);
  await expect(view(page).getByRole('region', { name: 'Waits for shop' }).getByTestId('ask')).toHaveCount(1);
  await expect(view(page).getByRole('heading', { name: 'For whom they wait' })).toHaveCount(0);
  await ofProject(page);
  await expect(rows(page)).toHaveCount(3);
  await expect(page).not.toHaveURL(/project=/);
});

test('two projects that wait for each other stand at the top, with what each one waits for', async ({ page }) => {
  api.asks = says(api.asks.open, [['ask-3', 'ask-2']]);
  api.home[''] = { says: 'x', waits: api.asks.short };
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await open(page, '/app/');
  await expect(page.getByTestId('home-waits')).toContainText('Projects wait for each other in a circle');
  await page.getByTestId('home-waits').press('Enter');
  const circle = page.getByTestId('waits-circle');
  await expect(circle).toContainText('shop waits for bank and bank waits for shop. Nobody can go on until one of them goes first.');
  await circle.getByRole('button', { name: /^shop: The list of all prices/ }).press('Enter');
  await expect(page.locator('#ask-2')).toBeFocused();
  await expect(more(page)).toContainText('shop works on it');
  await looks(page, 'circle-1360');
});

test('nobody waits, and the way there when nothing does', async ({ page }) => {
  api.asks = says([]);
  api.home[''] = { says: 'x' };
  await open(page, '/app/');
  await expect(page.getByTestId('portfolio')).toBeVisible();
  await expect(page.getByTestId('home-waits')).toHaveCount(0);
  await (await opensFilter(page, 'Project')).getByRole('link', { name: 'All projects' }).click();
  await page.locator('#content').getByRole('link', { name: 'Who waits for whom' }).click();
  await expect(view(page).getByRole('heading', { name: 'Nobody waits' })).toBeVisible();
  await looks(page, 'empty-1360');
});

test('no answer is said, and what was there stays', async ({ page }) => {
  let broken = true;
  await page.route('**/api/v1/asks*', (r) => (broken ? r.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"The list cannot be read."}' }) : r.continue()));
  await open(page);
  await expect(view(page)).toContainText('The list cannot be read.');
  broken = false;
  await view(page).getByRole('button', { name: /again/i }).click();
  await expect(rows(page)).toHaveCount(3);
});

test('a ticket on the board says for whom it waits', async ({ page }) => {
  await open(page, '/app/?project=shop#/board');
  await expect(page.locator('[data-ticket="12"]')).toContainText('Waits for bank, 3 hours');
  await expect(page.locator('[data-ticket="31"]')).not.toContainText('Waits for');
});

/** Ten projects, and n asks between them: long names, long texts, tickets without a title. */
function many(n: number) {
  const names = ['shop', 'bank', 'club', 'the-long-name-of-a-project-of-somebody', 'mail', 'maps', 'search', 'voice', 'photos', 'calendar'];
  api.sessions = names.map((team) => agent(`${team}-lead`, { team, plan: { goal: 'x' }, repo_url: `https://github.com/ada/${team}` }));
  const wants = ['Release the version with payments by a link', 'How does one sign in from another project?', 'A list of all prices as a file, with the amount, the tax and the day from which each one holds, so that nobody has to ask for one of them again', 'Give us a test account', 'Repair that the map is empty in Safari'];
  return says(Array.from({ length: n }, (_, i) => ask(i + 1, names[(i * 3 + 1) % 10], names[(i % 3 ? i * i : i * 7) % 10], wants[i % 5], {
    at: ago(((i * 37) % 90) + 0.4), ...(i % 3 ? { ticket: 100 + i, title: i % 4 ? `Order ${wants[(i + 2) % 5].toLowerCase()}` : undefined } : {}), ...(i % 4 === 1 ? { state: 'taken', work: 300 + i, work_title: 'The next release', till: ago(-5 + (i % 9)) } : {}),
  })).filter((a) => a.from !== a.to), [], { offers: names.slice(0, 4).map((project) => ({ project, text: `What ${project} does for the others, and how one asks for it.` })) });
}

for (const [scheme, size] of [['light', PHONE], ['dark', PHONE], ['light', COMPUTER], ['dark', COMPUTER]] as const) {
  test(`with ten and with forty asks: ${scheme}, ${size.width} wide`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.setViewportSize(size);
    api.asks = many(11);
    await open(page);
    expect(api.asks.open.length).toBe(11);
    await expect(rows(page), 'one more than ten needs no button').toHaveCount(11);
    await looks(page, `10-${size.width}-${scheme}`);

    api.asks = many(44);
    const all = api.asks.open.length;
    await page.reload();
    await expect(rows(page)).toHaveCount(10);
    await looks(page, `40-${size.width}-${scheme}`);
    await page.getByRole('button', { name: `Show ${all - 10} more` }).press('Enter');
    await expect(rows(page)).toHaveCount(all);
    await expect(rows(page).nth(10)).toBeFocused();

    // only what waits for one of them
    await expect(page.getByTestId('waits-project')).toHaveCount(3);
    await page.getByRole('button', { name: `All ${api.asks.for.length} projects` }).press('Enter');
    await expect(page.getByTestId('waits-project').nth(3)).toBeFocused();
    const most = api.asks.for[4], chip = page.getByTestId('waits-project').filter({ has: page.getByText(most.project, { exact: true }) });
    await chip.press('Enter');
    await expect(chip).toHaveAttribute('aria-pressed', 'true');
    await expect(rows(page)).toHaveCount(most.asks > 12 ? 10 : most.asks);
    await expect(view(page).getByRole('heading', { name: `What waits for ${most.project}` })).toBeVisible();
    await page.getByRole('button', { name: 'Show all' }).click();
    await expect(chip).toHaveAttribute('aria-pressed', 'false');
  });
}

test('news draws it anew, and what is open stays open', async ({ page }) => {
  await open(page);
  await rows(page).first().click();
  api.asks = says(api.asks.open.slice(0, 2));
  api.courseNews();
  await expect(rows(page)).toHaveCount(2);
  await expect(more(page)).toContainText('The shop cannot take money without it.');
});

test('the pictures of three asks and of the first page', async ({ page }) => {
  for (const size of [PHONE, COMPUTER]) {
    await page.setViewportSize(size);
    await open(page);
    await expect(rows(page)).toHaveCount(3);
    await rows(page).first().click();
    await view(page).getByText('What is settled').click();
    await looks(page, `3-${size.width}`);
    await view(page).getByTestId('ask-over').click();
    await expect(more(page), 'one is open at a time').toHaveCount(0);
    await expect(view(page).getByTestId('ask-over')).toHaveAttribute('aria-expanded', 'true');
    await open(page, '/app/');
    await expect(page.getByTestId('home-waits')).toBeVisible();
    await looks(page, `home-${size.width}`, '[data-testid="home-page"]');
  }
});
