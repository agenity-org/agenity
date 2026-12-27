import { expect, type Page } from '@playwright/test';

/** Opens the wizard, in which a person puts a team together without a lead. */
export async function teamByHand(page: Page) {
  const own = page.getByRole('button', { name: 'Put a team together yourself' }), more = page.getByRole('button', { name: '✦ New work' });
  await expect(own.or(more).first()).toBeVisible();
  if (!(await own.isVisible())) await more.click();
  await own.click();
}
