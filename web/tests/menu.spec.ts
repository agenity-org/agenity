// The frame of the page (docs/adr/0064): the menu, the organization below it, the projects at the top, the bell, the person's own pages behind their
// picture, the field at the bottom, and the phone's bar. The answers of the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { at, bar, beside, chosen, field, filter, go, ofProject, opensFilter, own, place, tab } from './page';
import { agent, standIn, type StandIn } from './stand-in';

let api: StandIn;
let pageErrors: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  const shop = { team: 'shop', repo_url: 'https://github.com/example/shop' }, blog = { team: 'blog', repo_url: 'https://github.com/example/blog' };
  api.sessions = [agent('shop-lead', { ...shop, plan: { goal: 'A shop' } }), agent('ben', shop), agent('blog-lead', { ...blog, plan: { goal: 'A blog' } })];
  api.itself = { program: 'Claude Code', model: 'Opus 5.6', account: 'work', used: 34 };
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});
async function open(page: Page, to = '', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); if (!localStorage.getItem('chepherd-theme')) localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const content = (page: Page) => page.locator('#content');
const lit = (page: Page) => bar(page).locator('[aria-current="page"]');
const head = (page: Page) => content(page).getByRole('heading', { level: 1 });
/** What stands over a page. Home says what it answers, and of one project its name. */
const titled = (name: string, project = '') => (name === 'Home' ? project || 'How the work stands' : name);
const PAGES = ['Home', 'Inbox', 'Agents', 'Board', 'Library'], ORGANIZATION = ['Users', 'Connectors', 'Rules', 'Records'];

test('the menu has five pages and the five of the organization, and each opens with one tap and says what it is for', async ({ page }) => {
  await open(page);
  await expect(bar(page).getByRole('link')).toHaveText(['Agenity', ...PAGES, ...ORGANIZATION]);
  await expect(bar(page).getByRole('group', { name: 'Your organization' }).getByRole('link')).toHaveText(ORGANIZATION);
  for (const name of [...PAGES, ...ORGANIZATION]) {
    await go(page, name);
    await expect(lit(page)).toHaveText(name);
    await expect(page).toHaveTitle(new RegExp(`${name}.* · Agenity$`));
    await expect(head(page), name).toHaveText(titled(name));
    await expect(content(page).getByRole('heading', { level: 1 }), 'one page has one head').toHaveCount(1);
  }
});

test('the way back and a reload lead where one was, and the keys go through the menu', async ({ page }) => {
  await open(page);
  await place(page, 'Board').focus();
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('board-page')).toBeVisible();
  await page.keyboard.press('Tab');
  await expect(place(page, 'Library')).toBeFocused();
  await page.reload();
  await expect(page.getByTestId('board-page')).toBeVisible();
  await page.goBack();
  await expect(lit(page)).toHaveText('Home');
  for (const [i, name] of PAGES.entries()) { await page.keyboard.press(`Control+${i + 1}`); await expect(lit(page)).toHaveText(name); }
});

test('Home has its tabs, and no page has a menu inside of it', async ({ page }) => {
  await open(page);
  for (const [name, address] of [['Quality', '#/home/quality'], ['Speed and cost', '#/home/cost'], ['Progress', '#/']]) {
    await tab(page, name).click();
    await expect(tab(page, name)).toHaveAttribute('aria-current', 'page');
    expect(new URL(page.url()).hash).toBe(address);
  }
  for (const to of ['#/', '#/users', '#/connectors', '#/me/about', '#/rules', '#/records', '#/me', '#/me/appearance', '#/board?', '#/agents', '#/agents/terminal', '#/library']) {
    await page.goto(`${api.url}/app/${to}`);
    await expect(head(page)).toBeVisible();
    expect(await content(page).getByRole('navigation').count(), `rows of tabs at ${to}`).toBeLessThanOrEqual(['#/library', '#/agents'].includes(to) ? 2 : 1); // there one also says whose it is, and who the agents are
  }
});

test('what stood under More has a place of its own, and the addresses of before lead there', async ({ page }) => {
  await open(page);
  const now: [string, string, string][] = [
    ['#/settings/accounts', 'My accounts', '#/me/accounts'], ['#/me/subscriptions', 'My accounts', '#/me/accounts'], ['#/settings/appearance', 'Appearance', '#/me/appearance'], ['#/settings/voice', 'Voice', '#/me/voice'], ['#/settings/phones', 'My devices', '#/me/devices'],
    ['#/settings/people', 'Users', '#/users'], ['#/people', 'Users', '#/users'], ['#/settings/roles', 'Rules', '#/rules/roles'], ['#/people/roles', 'Rules', '#/rules/roles'], ['#/settings/runtime', 'Rules', '#/rules/limits'], ['#/places/agents', 'Rules', '#/rules/limits'], ['#/settings/skills', 'Rules', '#/rules/skills'], ['#/places/skills', 'Rules', '#/rules/skills'],
    ['#/settings/about', 'About Agenity', '#/me/about'], ['#/places/about', 'About Agenity', '#/me/about'], ['#/settings/checks', 'Connectors', '#/connectors/job/checks'], ['#/places', 'Connectors', '#/connectors'], ['#/places/all/git', 'Connectors', '#/connectors/job/code'], ['#/settings/costs', 'How the work stands', '#/home/cost'], ['#/state', 'How the work stands', '#/'], ['#/mine', 'Library', '#/library/memory'],
  ];
  for (const [old, title, address] of now) {
    await page.goto(`${api.url}/app/${old}`);
    await expect(head(page), old).toHaveText(titled(title));
    expect(new URL(page.url()).hash, old).toBe(address);
  }
  await page.goto(`${api.url}/app/?settings=accounts&git=refused`); // back from a Git server
  await expect(head(page)).toHaveText('Connectors');
});

test('the projects with a star stand first in the filter, and a star is seen at once and kept for this person', async ({ page }) => {
  await open(page);
  const list = await opensFilter(page), first = list.getByRole('list').first().getByRole('link');
  await expect(first).toHaveText(['shop', 'blog']);
  await list.getByRole('button', { name: /^Project\b/ }).click();
  await list.getByRole('button', { name: 'Keep blog at the top' }).click();
  await expect(list.getByRole('button', { name: 'Keep blog at the top' })).toHaveAttribute('aria-pressed', 'false');
  await expect.poll(() => api.stars).toEqual(['shop']);
  await page.reload();
  await opensFilter(page);
  await expect(first).toHaveText(['shop']);
  // A project without a star is in the list of all of them, and then it is one of those that were used last.
  await list.getByRole('button', { name: /^Project\b/ }).click();
  await list.getByRole('link', { name: 'blog' }).click();
  await expect(chosen(page)).toHaveText('blog');
  expect(new URL(page.url()).search).toBe('?project=blog');
  await ofProject(page, 'shop');
  await opensFilter(page);
  await expect(list.getByRole('heading', { name: 'Last used' })).toBeVisible();
  await expect(first).toHaveText(['blog']);
  // It could not be kept: it is as before, and the page says why.
  api.starsNo = 'This cannot be kept now.';
  await list.getByRole('button', { name: /^Project\b/ }).click();
  await list.getByRole('button', { name: 'Keep blog at the top' }).click();
  await expect(page.getByText('This cannot be kept now.')).toBeVisible();
  await expect(list.getByRole('button', { name: 'Keep blog at the top' })).toHaveAttribute('aria-pressed', 'false');
});

test('a project stays chosen from page to page, and All leads to all of them', async ({ page }) => {
  await open(page);
  await ofProject(page, 'shop');
  for (const name of ['Board', 'Agents', 'Library', 'Users', 'Connectors', 'Records', 'Home']) {
    await go(page, name);
    expect(new URL(page.url()).searchParams.get('project'), name).toBe('shop');
    await expect(chosen(page), name).toHaveText('shop');
  }
  await go(page, 'Board');
  await expect(filter(page).getByRole('button', { name: /^Take/ }), 'the Board is of one project').toHaveCount(0);
  await ofProject(page);
  await expect(lit(page)).toHaveText('Home');
  expect(new URL(page.url()).search).toBe('');
  await ofProject(page, 'shop');
  await filter(page).getByRole('button', { name: 'Take shop out of the filter' }).click();
  await expect(filter(page)).toContainText('All projects');
  expect(new URL(page.url()).search).toBe('');
});

test('what waits stands at the Inbox, at its project and at the bell, and the bell leads to it', async ({ page }) => {
  api.tells('shop-lead', 'question', 'Which bank account gets the payments?', { why: 'The contract is yours.', choices: ['The one of the shop', 'A new one'] });
  await open(page);
  await expect(place(page, 'Inbox')).toContainText('1');
  await expect((await opensFilter(page)).getByRole('link', { name: 'shop, 1 thing waits for you' })).toBeVisible();
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'What is new: 1 thing waits for you' }).click();
  await page.getByTestId('bell-list').getByRole('link', { name: /Which bank account/ }).click();
  await expect(page.getByTestId('bell-list')).toHaveCount(0);
  await expect(lit(page)).toContainText('Inbox');
  await expect(content(page).getByText('Which bank account gets the payments?').first()).toBeVisible();
  await expect(beside(page), 'nothing of the Inbox jumps into a conversation').toHaveCount(0);
  await page.getByTestId('bell').click();
  await expect(page.getByTestId('bell-list')).toBeVisible();
  await page.goBack();
  await expect(lit(page)).toHaveText('Home');
  await expect(page.getByTestId('bell-list'), 'the list does not stay over another page').toHaveCount(0);
});

test('behind the picture are the person\'s own pages, and an account of a service never looks like the sign-in to Agenity', async ({ page }) => {
  await open(page);
  await page.getByTestId('me').click();
  await expect(page.getByTestId('own-pages').getByRole('link')).toHaveText(['Profile', 'My accounts', 'When to tell me', 'Appearance', 'Voice', 'My devices', 'About Agenity']);
  await expect(page.getByTestId('own-pages').getByRole('button', { name: 'Sign out' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('own-pages')).toHaveCount(0);
  await expect(page.getByTestId('me')).toBeFocused();
  for (const name of ['Profile', 'My accounts', 'When to tell me', 'Appearance', 'Voice', 'My devices', 'About Agenity']) {
    await own(page, name);
    await expect(head(page)).toHaveText(name);
    await expect(page.getByTestId('own-pages')).toHaveCount(0);
    await expect(lit(page), 'no name of the menu is lit for them').toHaveCount(0);
  }
  await own(page, 'My accounts');
  await expect(content(page)).toContainText('They have nothing to do with how you sign in to Agenity.');
});

test('the field at the bottom says with whom one speaks, and what one sends goes on beside the page', async ({ page }) => {
  await open(page, '#/board');
  await expect(beside(page), 'there is none until one has begun it').toHaveCount(0);
  await expect(field(page).getByRole('button', { name: /^You speak with Agenity/ })).toBeVisible();
  await field(page).getByRole('button', { name: /^You speak with/ }).click();
  await page.getByRole('menu', { name: 'With whom' }).getByRole('menuitemcheckbox', { name: /shop/i }).first().click();
  await field(page).getByRole('textbox').fill('How far is the shop?');
  await page.keyboard.press('Enter');
  await expect(beside(page)).toBeVisible();
  await expect(beside(page).getByText('How far is the shop?')).toBeVisible();
  expect(await at(page), 'the page stays').toBe('board');
  await expect(field(page), 'the conversation has a field of its own').toHaveCount(0);
  await expect.poll(() => api.sent.map((m) => m.body).join()).toContain('How far is the shop?');
  await go(page, 'Library');
  await expect(beside(page), 'it goes along from page to page').toBeVisible();
  await beside(page).getByRole('button', { name: 'Close the conversation' }).click();
  await expect(beside(page)).toHaveCount(0);
  await expect(field(page)).toBeVisible();
  for (const name of ['Agents', 'Inbox']) { await go(page, name); await expect(field(page), name).toHaveCount(0); }
});

for (const [width, height] of [[390, 780], [1440, 900]]) test(`the field stands where the work is, and not where one sets something up, ${width} wide`, async ({ page }) => {
  await open(page, '#/', { width, height });
  for (const [to, stands] of [['#/', true], ['#/rules', false], ['#/board', true], ['#/connectors', false], ['#/library', true], ['#/users', false], ['#/agents/list', true], ['#/records', false], ['#/me', false]] as const) {
    await page.goto(`${api.url}/app/${to}`);
    await expect(content(page)).toHaveAttribute('data-place', to.split('/')[1] || 'home');
    await expect(field(page), to).toHaveCount(stands ? 1 : 0);
  }
});

test('the field says of which project the Tech Lead is, unless it is the one at the top', async ({ page }) => {
  await open(page, '#/team');
  await field(page).getByRole('button', { name: /^You speak with/ }).click();
  await page.getByRole('menu', { name: 'With whom' }).getByRole('menuitemcheckbox', { name: /shop/i }).first().click();
  const whom = page.getByTestId('field-whom');
  await expect(whom).toHaveText(/^Tech Lead\s*shop$/);
  await expect(whom).toHaveAccessibleName('You speak with Tech Lead of shop. Choose somebody else');
  await whom.click();
  await page.getByRole('menu', { name: 'With whom' }).getByRole('menuitemcheckbox', { name: /blog/i }).first().click();
  await expect(whom).toHaveText(/^Tech Lead\s*blog$/);
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(whom, 'also on a phone').toHaveText(/^Tech Lead\s*blog$/);
  expect(await whom.locator('span').evaluate((e) => e.scrollWidth <= e.clientWidth), 'nothing of it is cut off').toBe(true);
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`${api.url}/app/?project=blog#/board`);
  await expect(whom).toHaveText('Tech Lead');
  await whom.click();
  await page.getByRole('menu', { name: 'With whom' }).getByRole('menuitemcheckbox', { name: /shop/i }).first().click();
  await expect(whom, 'blog stands at the top, and one speaks with shop').toHaveText(/^Tech Lead\s*shop$/);
});

test('the Team room says the day and the time as a chat does', async ({ page }) => {
  const said = (body: string, days: number) => ({ id: `m${days}`, author: 'shop-lead', delivered: ['ben'], body, created_at: new Date(new Date().setHours(9, 5, 0, 0) - days * 86_400_000).toISOString(), team: 'shop' });
  api.messages = [said('Please try the page', 1), said('It works on a phone too', 0)];
  await open(page, '?project=shop#/room');
  const room = page.getByTestId('team-transcript');
  await expect(room).toContainText('It works on a phone too');
  await expect(room.getByText('Today', { exact: true })).toBeVisible();
  await expect(room.getByText('Yesterday', { exact: true })).toBeVisible();
  const clock = await page.evaluate(() => new Date(new Date().setHours(9, 5, 0, 0)).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }));
  await expect(room.getByText(clock)).toHaveCount(2);
});

test('what is begun in the field is still there when the conversation opens', async ({ page }) => {
  await open(page);
  await field(page).getByRole('textbox').fill('Half a sentence');
  await go(page, 'Agents');
  await expect(content(page).getByRole('textbox', { name: /^Message to/ })).toHaveValue('Half a sentence');
});

test('on a phone five pages and More are below, and everything else is one tap behind More', async ({ page }) => {
  await open(page, '#/', { width: 390, height: 780 });
  await expect(bar(page).getByRole('link')).toHaveText(['Home', 'Inbox', 'Agents', 'Board', 'Library', 'More']);
  for (const name of ['Inbox', 'Board', 'Library', 'Home']) { await go(page, name); await expect(lit(page)).toHaveText(name); await expect(head(page)).toHaveText(titled(name, 'shop')); }
  for (const name of ORGANIZATION) {
    await go(page, name);
    await expect(head(page)).toHaveText(name);
    await expect(lit(page)).toHaveText('More');
    await place(page, 'More').click();
  }
  await expect(page.getByTestId('more').getByRole('link', { name: /^Projects/ })).toHaveCount(1);
  await expect(page.getByTestId('more').getByRole('link', { name: /^(Library|Agents|Team room|Side by side)/ }), 'what has its place already').toHaveCount(0);
  await own(page, 'Appearance');
  await expect(head(page)).toHaveText('Appearance');
  await go(page, 'Home');
  await field(page).getByRole('textbox').fill('Good morning');
  await field(page).getByRole('button', { name: 'Send' }).click();
  await expect(lit(page), 'on a phone it leads into the conversation').toHaveText('Agents');
  await expect(content(page).getByText('Good morning')).toBeVisible();
});

const PLACES = ['', '#/home/quality', '#/home/cost', '#/inbox', '#/board', '#/agents', '#/agents/terminal', '#/agents/list', '#/library', '#/users', '#/users/groups', '#/users/roles', '#/rules/roles', '#/connectors', '#/me/about', '#/records', '#/records/storage', '#/me', '#/me/accounts', '#/me/tell', '#/me/appearance', '#/me/voice', '#/projects'];
for (const [width, height] of [[390, 780], [720, 1000], [1440, 900]]) for (const theme of ['light', 'dark']) test(`each page can be read and tapped, ${width} wide, ${theme}`, async ({ page }) => {
  test.slow();
  api.tells('shop-lead', 'question', 'Which bank account gets the payments?', { choices: ['The one of the shop', 'A new one'] });
  await open(page, '', { width, height, theme });
  for (const to of [...PLACES, ...(width < 960 ? ['#/more'] : [])]) {
    await page.goto(`${api.url}/app/${to}`);
    await head(page).waitFor();
    await page.waitForLoadState('networkidle');
    expect(await paleTexts(page, '.frame'), `pale at ${to}`).toEqual([]);
    const wrong = await page.evaluate(() => {
      const no: string[] = [], seen = (e: Element) => { const r = e.getBoundingClientRect(); return r.width > 1 && r.height > 1 && getComputedStyle(e).visibility === 'visible'; };
      const called = (e: Element) => `${e.tagName} ${(e.getAttribute('aria-label') || e.textContent || '').trim().slice(0, 40)}`;
      if (document.scrollingElement!.scrollWidth > innerWidth) no.push('the page is wider than the screen');
      for (const e of document.querySelectorAll('.frame :is(button, select, a[href])')) if (seen(e) && !e.closest('p, .skip, .home, [data-testid=board], .prose')) {
        const r = e.getBoundingClientRect();
        const need = innerWidth < 720 ? 43.5 : e.closest('.page header .tabs') ? 27.5 : e.closest('.top, .page header') ? 33.5 : 43.5; // a mouse finds what is smaller in the bar and at the head of a page
        if (r.height < need || r.width < need) no.push(`${called(e)} is ${Math.round(r.width)} by ${Math.round(r.height)}`);
      }
      for (const e of document.querySelectorAll('.top *, #content h1, #content h1 + *')) if (seen(e) && e.getBoundingClientRect().right > innerWidth + 1) no.push(`${called(e)} stands outside`);
      const ids = [...document.querySelectorAll('[id]')].map((e) => e.id), twice = ids.filter((id, i) => ids.indexOf(id) !== i);
      if (twice.length) no.push(`the same id twice: ${twice}`);
      for (const e of document.querySelectorAll('.frame :is(button, a[href], input, textarea, select)')) if (seen(e) && !((e as any).labels?.length || (e.getAttribute('aria-label') || e.getAttribute('aria-labelledby') || e.getAttribute('title') || e.textContent || '').trim())) no.push(`no name: ${e.outerHTML.slice(0, 90)}`);
      return no;
    });
    expect(wrong, `at ${to}`).toEqual([]);
  }
});

test('with nothing in it each page says what it is for', async ({ page }) => {
  api.sessions = [];
  await open(page);
  await expect(bar(page).getByRole('link', { name: 'Home' })).toBeVisible();
  for (const to of ['#/users', '#/connectors', '#/me/about', '#/records', '#/me']) { await page.goto(`${api.url}/app/${to}`); await expect(head(page)).toBeVisible(); }
});

for (const [width, height] of [[390, 780], [1440, 900]]) test(`a daemon that takes six seconds: the frame stands at once, says that it is on its way, and nothing moves away when it comes, ${width} wide`, async ({ page }) => {
  await open(page, '#/users', { width, height });
  await expect(head(page)).toBeVisible();
  const held: (() => void)[] = [];
  let holds = true;
  await page.route('**/api/v1/**', async (route) => { if (holds) await new Promise<void>((go) => held.push(go)); await route.continue().catch(() => {}); });
  for (const [name, to] of [['Home', ''], ['Agents', '#/agents/terminal'], ['Connectors', '#/connectors'], ['Records', '#/records']]) {
    holds = true;
    await page.goto(`${api.url}/app/${to}`);
    const began = Date.now();
    await page.reload();
    await expect(bar(page).getByRole('link', { name: 'Home', exact: true }), name).toBeVisible({ timeout: 2000 });
    await expect(head(page), name).toHaveText(titled(name));
    await expect(content(page).getByRole('status').filter({ hasText: /\w/ }).first(), `${name}: it says that it is on its way`).toBeVisible({ timeout: 2000 });
    if (name === 'Home') {
      await page.waitForTimeout(Math.max(0, 6000 - (Date.now() - began)));
      await expect(content(page).getByRole('status').filter({ hasText: 'longer than usual' }).first(), 'and after five seconds that this is long').toBeVisible();
    }
    const stands = async () => { const { x, y } = (await head(page).boundingBox())!; return { x, y }; }, at = await stands();
    holds = false;
    held.splice(0).forEach((go) => go());
    await expect(content(page).getByRole('status').filter({ hasText: /^Looking up|longer than usual/ }), `${name}: and then it is there by itself`).toHaveCount(0);
    expect(await stands(), `${name}: its head stands where it stood`).toEqual(at);
  }
});

test('a page whose own file does not come says so, and the rest goes on', async ({ page }) => {
  await page.addInitScript(() => { (window as any).requestIdleCallback = () => 0; }); // nothing is fetched before somebody goes there
  await open(page);
  await expect(head(page)).toHaveText(titled('Home'));
  await page.route('**/*.js', (route) => route.abort());
  await go(page, 'Users');
  await expect(content(page).getByRole('alert')).toContainText('did not load');
  await go(page, 'Board');
  await expect(head(page)).toHaveText('Board');
  await page.unrouteAll();
  await go(page, 'Users');
  await content(page).getByRole('button', { name: 'Try again' }).click();
  await expect(head(page)).toHaveText('Users');
});

test('names of any length and many projects break nothing, on a phone, a tablet and a wide page', async ({ page }) => {
  const long = 'donaudampfschifffahrtsgesellschaftskapitaensmuetze-and-everything-else-of-the-shop';
  api.sessions = [long, ...Array.from({ length: 14 }, (_, i) => `project-${i + 1}`)].flatMap((team) => [agent(`${team.slice(0, 20)}-lead`, { team, repo_url: `https://github.com/example/${team}`, plan: { goal: long } })]);
  api.tells(api.sessions[0].name, 'question', long.repeat(3), { choices: [long] });
  await open(page);
  for (const [width, height] of [[390, 780], [720, 1000], [1000, 800], [1440, 900]]) {
    await page.setViewportSize({ width, height });
    for (const to of ['#/', '#/inbox', '#/board', '#/agents', '#/agents/terminal', '#/agents/list']) {
      await page.goto(`${api.url}/app/?project=${long}${to}`);
      await expect(head(page)).toBeVisible();
      await expect(page.getByTestId('filter-by')).toBeInViewport({ ratio: 1 });
      await expect(page.getByTestId('me')).toBeInViewport({ ratio: 1 });
      expect(await page.evaluate(() => {
        const no: string[] = [];
        if (document.scrollingElement!.scrollWidth > innerWidth) no.push('the page is wider than the screen');
        const top = document.querySelector('.top')!;
        if (top.scrollWidth > top.clientWidth + 1) no.push('the top is wider than the screen');
        for (const e of top.querySelectorAll('a, button')) { const r = e.getBoundingClientRect(); if (r.width && (r.left < -1 || r.right > innerWidth + 1)) no.push(`${(e.textContent || '').trim().slice(0, 30)} stands outside`); }
        const names = [...top.querySelectorAll('a, button')].map((e) => e.getBoundingClientRect()).filter((r) => r.width > 0).sort((a, b) => a.left - b.left);
        for (let i = 1; i < names.length; i++) if (names[i].left < names[i - 1].right - 1) no.push('one name lies over another');
        const page = document.querySelector('.page');
        if (page && page.scrollWidth > page.clientWidth + 1) no.push('what stands on the page is wider than it');
        return no;
      }), `${to}, ${width} wide`).toEqual([]);
    }
  }
  // All of them are behind one button, and a few letters find one.
  const list = await opensFilter(page);
  await list.getByRole('searchbox').fill('project-14');
  await expect(list.getByRole('list').first().getByRole('link')).toHaveText([/project-14/]);
});

test('a window that somebody makes lower keeps its names; only the keyboard of a phone takes their place', async ({ page }) => {
  await open(page, '#/board', { width: 800, height: 1000 });
  await expect(head(page)).toBeVisible();
  await page.setViewportSize({ width: 800, height: 600 });
  await page.waitForTimeout(200);
  await expect(bar(page), 'nobody writes').toBeVisible();
  await page.setViewportSize({ width: 800, height: 1000 });
  // Who writes has the room, and the finger that goes from the field to a button finds it where it was.
  await field(page).getByRole('textbox').click();
  await page.setViewportSize({ width: 800, height: 600 });
  await expect(bar(page)).toBeHidden();
  const button = field(page).getByRole('button').first(), was = await button.boundingBox();
  await button.focus();
  await page.waitForTimeout(100);
  expect(await button.boundingBox()).toEqual(was);
  await expect(bar(page)).toBeHidden();
  await page.setViewportSize({ width: 800, height: 1000 });
  await expect(bar(page)).toBeVisible();
});

test('pictures of the frame', async ({ page }, info) => {
  test.skip(!process.env.PICTURES_OF, 'only to look at');
  api.tells('shop-lead', 'question', 'Which bank account gets the payments?', { choices: ['The one of the shop', 'A new one'] });
  for (const [size, width, height] of [['wide', 1440, 900], ['phone', 390, 780]] as const) for (const one of process.env.PICTURES_OF!.split(',')) {
    const [to, theme = 'light', does = ''] = one.split('@');
    await page.setViewportSize({ width, height });
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.goto(`${api.url}/app/`);
    await page.evaluate((t) => localStorage.setItem('chepherd-theme', t), theme);
    await page.goto(`${api.url}/app/${to}`);
    await page.reload();
    await bar(page).waitFor();
    await page.waitForLoadState('networkidle');
    if (does) await page.getByTestId(does).click();
    await page.waitForTimeout(500);
    await page.screenshot({ path: info.outputPath(`pic-${size}-${to.replace(/\W+/g, '-')}${theme === 'dark' ? '-dark' : ''}${does}.png`) });
  }
});
