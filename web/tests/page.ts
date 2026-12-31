// What a person does on every page: the places, what stands in More, the settings, the panes. The same for all page tests.
import { expect, type Locator, type Page } from '@playwright/test';

/** The names of the places: at the left, on a phone below. */
export const bar = (page: Page) => page.getByRole('navigation', { name: 'Agenity' });
/** One of them. Behind its name can stand how much is new there. */
export const place = (page: Page, name: string) => bar(page).getByRole('link', { name: new RegExp(`^${name}( \\d.*| Something new| An agent needs you)?$`) });
/** Which place fills the page, by its address: 'board', 'agent'. */
export const at = (page: Page) => page.locator('#content').getAttribute('data-place');

const wide = (page: Page) => (page.viewportSize()?.width ?? 1280) >= 960;
/** The conversation stands beside the place, or it is one. */
export const beside = (page: Page) => page.getByRole('complementary', { name: 'Conversation' });

/** Goes to a place in the bar. On a phone the first tap leads to where one was in it, the second one to its beginning. */
export async function go(page: Page, name: string) {
  await place(page, name).click();
  if (name === 'Team' && !wide(page)) { if (await at(page) !== 'team') await place(page, name).click(); await expect(page.locator('[data-place="team"]')).toBeVisible(); }
}

/** Goes to a view as a person does it. Arrangements of panes stand under Team, side by side. */
export async function show(page: Page, name: string) {
  if (name === 'Chat') { await beside(page).or(place(page, 'Talk')).first().waitFor(); if (!(await beside(page).count())) await go(page, 'Talk'); return; }
  if (name === 'State') { if (wide(page)) await go(page, 'State'); else await more(page, 'State'); return; }
  if (name === 'Team room' && !wide(page)) { await more(page, name); return; }
  if (name === 'Team room') { await go(page, 'Team'); await page.locator('#content').getByRole('link', { name: 'Team room' }).click(); return; }
  if (['Home', 'Board', 'Team', 'Library'].includes(name)) { await go(page, name); return; }
  await go(page, 'Team');
  await page.locator('#content').getByRole('link', { name: 'Side by side' }).click();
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

/** Opens More, or chooses something in it. */
export async function more(page: Page, name?: string) {
  if (wide(page)) await place(page, 'More').click();
  else if (!['more', 'settings'].includes((await at(page))!)) {
    const sign = page.getByRole('link', { name: 'More', exact: true });
    if (await at(page) === 'talk' && !(await sign.count())) await place(page, 'Talk').click(); // from a conversation to all of them
    await sign.click();
  }
  else if (await at(page) === 'settings') await settings(page).getByRole('link', { name: 'More' }).click();
  await settings(page).waitFor();
  if (name) await settings(page).getByRole('button', { name, exact: true }).or(settings(page).getByRole('link', { name, exact: true })).click();
}

/** The projects on which other people work too. */
export async function withOthers(page: Page) {
  if (wide(page)) await place(page, 'Projects').click(); else await more(page, 'Projects');
  await page.getByRole('region', { name: 'Projects with others' }).getByRole('button', { name: 'Open' }).click();
}

export const settings = (page: Page) => page.getByRole('region', { name: 'Settings' });
/** Opens the settings, in a section. */
export async function openSettings(page: Page, section?: string) { await more(page, section); }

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
