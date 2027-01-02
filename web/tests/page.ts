// What a person does on every page (docs/adr/0064): the menu, the tabs, the person's own pages, the panes. The same for all page tests.
import { expect, type Locator, type Page } from '@playwright/test';

/** The menu: at the left, on a phone below. */
export const bar = (page: Page) => page.getByRole('navigation', { name: 'Agenity', exact: true });
/** One name in it. Behind it can stand how much is new there. */
export const place = (page: Page, name: string) => bar(page).getByRole('link', { name: new RegExp(`^${name}( \\d.*| Something new| An agent needs you)?$`) });
/** Which place fills the page, by its address: 'board', 'agent'. */
export const at = (page: Page) => page.locator('#content').getAttribute('data-place');

const wide = (page: Page) => (page.viewportSize()?.width ?? 1280) >= 960;
/** The conversation beside the page: there once one has begun it. */
export const beside = (page: Page) => page.getByRole('complementary', { name: 'Conversation' });
/** The person has begun a conversation beside the page already, before this one was loaded. */
export const withTalk = (page: Page) => page.addInitScript(() => { if (self.origin === 'null') return; if (!sessionStorage.getItem('test-talk')) { sessionStorage.setItem('test-talk', '1'); sessionStorage.setItem('ws-beside', '1'); } });
/** The field at the bottom of a page: with whom one speaks, and what one says. */
export const field = (page: Page) => page.getByTestId('field');

const MORE = ['Users', 'Connectors', 'Rules', 'Records', 'Projects'];
/** Goes to a page of the menu. On a phone some of them stand behind More. */
export async function go(page: Page, name: string) {
  if (wide(page) || !MORE.includes(name)) { await place(page, name).click(); return; }
  if (await at(page) !== 'more') await place(page, 'More').click();
  await page.getByTestId('more').getByRole('link', { name: new RegExp(`^${name}\\b`) }).click();
}
/** Whose things a page of the library shows: 'Mine', 'Projects', 'Organization'. */
export const whose = (page: Page, name: string) => chooses(page, 'Whose', name);
/** A tab of the page. */
export const tab = (page: Page, name: string) => page.locator('#content').getByRole('navigation').getByRole('link', { name: new RegExp(`^${name}( \\d+)?$`) });

/** What is too small to be hit: a finger needs 44 pixels, a mouse finds what is smaller in the bar and at the head of a page. */
export const tooSmall = (of: Locator, what = 'button, a, select, summary') => of.evaluate((top, what) => [...top.querySelectorAll<HTMLElement>(what)].filter((e) => {
  const r = ((e.matches('input') && e.closest('label')) || e).getBoundingClientRect();
  const need = innerWidth < 720 ? 43.5 : e.closest('.page header .tabs') ? 27.5 : e.closest('.top, .page header') ? 33.5 : 43.5;
  return r.width > 2 && r.height < need && !e.closest('.words');
}).map((e) => `${e.tagName} ${(e.textContent || e.getAttribute('aria-label') || '').trim().slice(0, 30)}`), what);

// ---- the one filter at the top (docs/adr/0074) ----
/** What is chosen stands in it, each with a cross. */
export const filter = (page: Page) => page.getByTestId('filter');
/** What is chosen of one kind, by its name in the address: 'project', 'kind'. */
export const chosen = (page: Page, kind = 'project') => filter(page).locator(`[data-kind="${kind}"] .value`);
const starts = (name: string) => new RegExp(`^${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}( [\\d.,]+)?$`);
/** Opens what there is to choose, or all of one kind: 'Project', 'Kind'. */
export async function opensFilter(page: Page, kind?: string) {
  await page.locator('.frame').waitFor();
  if (!(await filter(page).isVisible())) await go(page, 'Home'); // a conversation and a terminal fill a phone
  await page.getByTestId('filter-by').click();
  const list = page.getByTestId('filter-list');
  if (kind) await list.getByRole('button', { name: new RegExp(`^${kind}\\b`) }).click();
  return list;
}
/** Chooses one of a kind: chooses(page, 'Kind', 'Document'). */
export async function chooses(page: Page, kind: string, name: string) {
  await (await opensFilter(page, kind)).getByRole('button', { name: starts(name) }).click();
  await expect(page.getByTestId('filter-list')).toHaveCount(0);
}
/** In which order things stand. */
export const ordersBy = async (page: Page, name: string) => (await opensFilter(page)).getByRole('button', { name, exact: true }).click();
/** Writes the word that has to stand in it; '' for none. */
export async function writes(page: Page, text: string) {
  const field = (await opensFilter(page, 'Word in it')).getByRole('searchbox');
  await field.fill(text);
  await field.press('Enter');
  await expect(page.getByTestId('filter-list')).toHaveCount(0);
}
/** The same page for another project, without a name for all of them. */
export async function ofProject(page: Page, name = '') {
  await (await opensFilter(page, 'Project')).getByRole('link', { name: name ? new RegExp(`^${name}(, \\d+ things? waits? for you)?$`) : 'All my work' }).click();
}

/** The person's own pages, behind their picture: 'Appearance', 'My accounts'. */
export async function own(page: Page, name?: string) {
  if (!wide(page) && !(await page.getByTestId('me').isVisible())) await go(page, 'Home'); // a conversation and a terminal fill a phone
  if (!(await ownPages(page).isVisible())) await page.getByTestId('me').click();
  if (name) await page.getByTestId('own-pages').getByRole('link', { name: new RegExp(`^${name}\\b`) }).click();
}
/** One of the four pages of the organization, or a tab in it. */
export async function organization(page: Page, name: string, itsTab?: string) { await go(page, name); if (itsTab) await tab(page, itsTab).click(); }

// Where each thing that Agenity can be told to do stands.
const OWN = ['Profile', 'My accounts', 'When to tell me', 'Appearance', 'Voice', 'My devices', 'About Agenity'];
const TOLD: Record<string, [string, string?]> = {
  Users: ['Users'], Roles: ['Rules', 'Roles'], 'Git accounts': ['Connectors'], Models: ['Connectors'], Places: ['Connectors'], Checks: ['Connectors'], Clusters: ['Connectors'], Skills: ['Rules', 'Skills'],
};
/** Goes to where this is told: 'Appearance' of the person's own pages, 'Skills' of the organization, 'Costs and limits' at Home. */
export async function tells(page: Page, name: string, connector = 'github') {
  if (OWN.includes(name)) return own(page, name);
  if (name === 'Costs and limits') { await go(page, 'Home'); return tab(page, 'Speed and cost').click(); }
  await organization(page, ...TOLD[name]);
  if (name === 'Git accounts') await opensConnector(page, connector);
  // Where a part of the work runs is a job of Connectors, and the clusters stand with the checks.
  const job = { Models: 'models', Places: 'place', Checks: 'checks', Clusters: 'checks' }[name];
  if (job) await opensJob(page, job);
}
/** The row of an account on the page My accounts. */
export const account = (page: Page, name: string) => page.getByTestId('accounts').getByRole('listitem').filter({ has: page.locator('b').getByText(name, { exact: true }) });
/** What is open beside a page, by its name. */
export const aside = (page: Page, name: string | RegExp) => page.getByRole('complementary', { name }).or(page.getByRole('dialog', { name }));
/** Opens an account beside the page My accounts. */
export async function opensAccount(page: Page, name: string) {
  await account(page, name).getByRole('link', { name: `Change ${name}` }).click();
  await aside(page, name).waitFor();
  return aside(page, name);
}
/** Another account on the page My accounts: of this kind, 'AI', at this service. */
export async function addsAccount(page: Page, kind: string, service: string) {
  await page.getByRole('link', { name: 'Add an account' }).click();
  await aside(page, 'Add an account').getByRole('link', { name: new RegExp(`^${kind}\\b`) }).click();
  await aside(page, 'Which service?').getByRole('link', { name: new RegExp(`^${service}\\b`) }).click();
  await aside(page, service).waitFor();
  return aside(page, service);
}
/** The line of a job on the page Connectors. */
export const job = (page: Page, id: string) => page.getByTestId('jobs').locator(`[data-job="${id}"]`);
/** Opens a job of the page Connectors beside it: by its line, or by its name where nothing is set up for it. */
export const opensJob = (page: Page, id: string) => page.getByTestId('connectors').locator(`a[href$="#/connectors/job/${id}"]`).first().click();
/** Opens one of the connectors beside the page Connectors: what it is connected with stands there. */
export async function opensConnector(page: Page, id: string) {
  await page.getByTestId('jobs').waitFor();
  await page.evaluate((to) => { location.hash = to; }, `#/connectors/${id}`);
  await page.getByTestId('connector-state').or(page.getByTestId('setup-git')).first().waitFor();
  await asksForCode(page);
}
/** Where a connector has more than one kind of account and none is there yet, it asks which one: here that of a Git server. */
export async function asksForCode(page: Page) {
  const code = page.getByRole('group', { name: 'What do you want to connect?' }).getByRole('button', { name: 'Code', exact: true });
  if (await code.isVisible()) await code.click();
}
/** What opens at the person's picture. */
export const ownPages = (page: Page) => page.getByTestId('own-pages');
/** Begins new work: at Home, at the projects, on a phone also behind More. */
export async function newWork(page: Page) {
  const button = page.locator('#content').getByRole('button', { name: 'New work', exact: true }), begins = page.locator('#content').getByTestId('ws-start');
  if (!(await button.or(begins).count())) await go(page, 'Home');
  // Where nobody is at work yet the page itself asks what there is to do, as soon as the daemon has said so.
  // On a full computer a click can open it and not say so within the second.
  const opened = begins.or(page.getByRole('dialog', { name: 'New work' }));
  await expect(async () => { if (!(await opened.count())) await button.first().click({ timeout: 1000 }); }).toPass();
}
/** What fills the page. */
export const content = (page: Page) => page.locator('#content');
/** Signs out, behind the person's picture. */
export async function signsOut(page: Page) { await own(page); await page.getByTestId('own-pages').getByRole('button', { name: 'Sign out' }).click(); }

/** Opens what Home has of one project below its numbers. */
export async function unfolds(page: Page) {
  await expect(page.getByTestId('numbers')).toBeVisible();
  const fold = page.getByTestId('more').getByRole('button').first();
  if ((await fold.count()) && (await fold.getAttribute('aria-expanded')) === 'false') await fold.click();
}

/** The list of the page Agents (docs/adr/0078): at the right, on a phone behind the name in the head. */
export async function agentsList(page: Page) {
  const list = page.getByTestId('agents-list'), head = page.getByRole('button', { name: /Choose somebody else$/ });
  await list.or(head).first().waitFor();
  if (!(await list.count())) await head.click();
  return list;
}
/** Goes to a view as a person does it. 'Chat', 'Terminals', 'Team room' and 'All agents' are views of the page Agents. An arrangement of panes has an address and no name in the menu. */
export async function show(page: Page, name: string) {
  if (name === 'State') { await go(page, 'Home'); await unfolds(page); return; }
  if (name === 'Chat') { await go(page, 'Agents'); return; }
  if (name === 'Terminals') { await go(page, 'Agents'); await tab(page, 'Terminal').click(); return; }
  if (name === 'Team room') { await go(page, 'Agents'); await (await agentsList(page)).getByTestId('room-row').click(); return; }
  if (name === 'All agents') { await go(page, 'Agents'); await (await agentsList(page)).getByRole('link', { name: /^All of them in full/ }).click(); return; }
  if (['Home', 'Inbox', 'Board', 'Library', 'Users', 'Connectors', 'Records'].includes(name)) { await go(page, name); return; }
  await page.locator('.frame').waitFor();
  await page.evaluate(() => { if (!location.hash.startsWith('#/watch/')) location.hash = '#/watch/mine'; });
  await arrange(page, name);
}
/** The arrangement that is shown, and all of them. */
export const arrangement = (page: Page) => page.getByRole('button', { name: /^Arrangement / });
export async function arrangements(page: Page) {
  await arrangement(page).click();
  const names = await page.getByRole('menuitemcheckbox').allInnerTexts();
  await page.keyboard.press('Escape');
  return names.map((n) => n.trim());
}
export async function arrange(page: Page, name: string) {
  await arrangement(page).click();
  await page.getByRole('menuitemcheckbox', { name, exact: true }).click();
  await expect(arrangement(page)).toContainText(name);
}

/** A new arrangement of one's own, with the list of the agents and a terminal. */
export async function newArrangement(page: Page) {
  await arrangement(page).click();
  await page.getByRole('menuitem', { name: 'New one', exact: true }).click();
  await expect(arrangement(page)).toContainText(/Arrangement \d/);
}

/** The projects on which other people work too. */
export async function withOthers(page: Page) {
  await (await opensFilter(page, 'Project')).getByRole('link', { name: 'All projects' }).click();
  await page.getByRole('region', { name: 'Projects with others' }).getByRole('button', { name: 'Open' }).click();
}

/** Takes the line away, and waits until nothing gets through any more: on a full computer the browser still lets a call through for a moment. */
export async function withoutLine(page: Page) {
  await page.context().setOffline(true);
  await expect.poll(() => page.evaluate(() => new Promise<boolean>((gets) => {
    const call = new XMLHttpRequest(); // the page counts its own calls by fetch, and shall find out by itself
    call.onload = () => gets(true); call.onerror = () => gets(false);
    call.open('HEAD', `/app/?${Math.random()}`); call.send();
  })), { message: 'something gets through', intervals: [20, 50, 100] }).toBe(false);
}

/** Where something stands once it has come to rest: a sheet slides in from below on a phone. */
export async function restsAt(it: Locator) {
  await it.evaluate((e) => Promise.all(e.getAnimations().map((a) => a.finished)));
  return (await it.boundingBox())!;
}

/** What the menu of a pane does: 'Close pane', 'Split right'. */
export async function inPane(pane: Locator, name: string) {
  await pane.getByRole('button', { name: /^More for the pane/ }).click();
  await pane.page().getByRole('menuitem', { name, exact: true }).click();
}

/** The red of the scheme that is on, as the browser says a colour. */
export const theRed = (page: Page) => page.evaluate(() => {
  const one = document.body.appendChild(document.createElement('i'));
  one.style.color = 'var(--red)';
  const says = getComputedStyle(one).color;
  one.remove();
  return says;
});
