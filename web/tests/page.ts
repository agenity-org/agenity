// What a person does on every page: the menu, the settings, the panes. The same for all page tests.
import { type Locator, type Page } from '@playwright/test';

/** The bar with the views: on the left, on a phone below. */
export const bar = (page: Page) => page.getByRole('navigation', { name: 'Agenity' });
export const view = (page: Page, name: string) => page.getByRole('tablist', { name: 'Views' }).getByRole('tab', { name });

/** Opens the menu, or chooses something in it. */
export async function menu(page: Page, name?: string) {
  await bar(page).getByRole('button', { name: 'Menu', exact: true }).click();
  if (name) await page.getByRole('menuitem', { name, exact: true }).click();
}

/** Opens the settings, in a section. On a phone they stand in the menu. */
export async function openSettings(page: Page, section?: string) {
  await bar(page).getByRole('button', { name: 'Menu', exact: true }).waitFor();
  const button = bar(page).getByRole('button', { name: 'Settings', exact: true });
  if (await button.isVisible()) await button.click();
  else await menu(page, 'Settings');
  if (section) await page.getByRole('dialog', { name: 'Settings' }).getByRole('button', { name: section, exact: true }).click();
}

/** What the menu of a pane does: 'Close pane', 'Split right'. */
export async function inPane(pane: Locator, name: string) {
  await pane.getByRole('button', { name: /^More for the pane/ }).click();
  await pane.page().getByRole('menuitem', { name, exact: true }).click();
}
