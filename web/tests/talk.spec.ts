// What a person writes in Talk, in a real browser with the real program (program.ts): each
// message stands there once, and says by name whom it has reached and whom it has not.
import { test, expect, type Page } from '@playwright/test';
import { agenity, dashboard, endAll, notBuilt, soon } from './program';
import { paleTexts } from './contrast';
import { own, ownPages, show } from './page';

test.skip(notBuilt, 'the program is not built');
test.afterEach(endAll);

const talk = (page: Page) => show(page, 'Team room');
const row = (page: Page, text: string) => page.getByTestId('transcript-row').filter({ hasText: text });
async function writes(page: Page, text: string) {
  await page.getByTestId('transcript-compose').fill(text);
  await page.getByTestId('transcript-compose').press('Enter');
}

test('Talk shows a message once, and says when it has not arrived', async ({ page }) => {
  const a = await agenity('none');
  await dashboard(page, a, `http://localhost:${a.port}`);
  await talk(page);
  const messages = {
    'for the lead': ['delivered to mine'],
    '@zoe are you there?': ['not delivered to zoe'],
    '@mine and @zoe go on': ['not delivered to zoe', 'delivered to mine'],
    'is anybody there?': ['reached nobody: no agent was there to get it'],
  };
  // The page may show a message while it is still on its way to the second name.
  const stands = async (text: string, became: string[]) => {
    await expect(row(page, text).getByTestId('became'), text).toHaveText(became, soon);
    await expect(row(page, text), text).toHaveCount(1);
  };
  for (const [text, became] of Object.entries(messages)) {
    if (text === 'is anybody there?') { // a person takes the agent out of its team
      const left = await fetch(`http://localhost:${a.port}/api/v1/memberships?agent=mine&team=default`, { method: 'DELETE' });
      expect(await left.json()).toEqual({ removed: true });
    }
    await writes(page, text);
    await stands(text, became);
  }
  await page.reload();
  await talk(page);
  for (const [text, became] of Object.entries(messages)) await stands(text, became);

  // It can be read in both themes, whatever the colours of the names.
  const names = ['ada', 'ben', 'cem', 'dora', 'eve', 'finn', 'gul', 'hugo', 'ines', 'jan', 'kim', 'lea'].map((n) => '@' + n).join(' ');
  await writes(page, names);
  await expect(row(page, names)).toHaveCount(1);
  for (const theme of ['first', 'other']) {
    await page.mouse.move(0, 0);
    expect(await paleTexts(page, '[data-testid="team-transcript"]'), theme).toEqual([]);
    await own(page);
    await ownPages(page).getByRole('radio', { name: theme === 'first' ? 'Dark' : 'Light', exact: true }).check({ force: true });
    await page.keyboard.press('Escape');
    await talk(page);
    await expect(row(page, names)).toHaveCount(1);
    await page.waitForTimeout(200);
  }
});
