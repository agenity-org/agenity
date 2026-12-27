// A person signs in to Claude in a window with Claude Code itself: the real one, in the real
// program, up to the point where it asks for the code. Nobody signs in here.
import { execFileSync } from 'node:child_process';
import { test, expect } from '@playwright/test';
import { agenity, dashboard, endAll, notBuilt, soon } from './program';
import { signInWindow } from './claude';

const installed = () => { try { return /Claude Code/.test(execFileSync('claude', ['--version'], { encoding: 'utf8' })); } catch { return false; } };

test.skip(notBuilt, 'the program is not built');
test.skip(!installed(), 'Claude Code is not installed');
test.afterEach(endAll);

for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
  test(`the real Claude Code shows its link in the window and asks for the code, ${size.width} wide`, async ({ page, context }, info) => {
    test.slow();
    await context.grantPermissions(['clipboard-read', 'clipboard-write']);
    const a = await agenity('none', { HTTPS_PROXY: 'http://127.0.0.1:9' }); // it reaches nobody
    const address = `http://localhost:${a.port}`;
    const accounts = async () => (await (await page.request.get(address + '/api/v1/claude-accounts')).json()).accounts;
    await page.setViewportSize({ width: 1280, height: 800 });
    await dashboard(page, a, address);
    await page.getByLabel('Account menu').click();
    await page.getByRole('menuitem', { name: 'Settings' }).click();
    await page.getByRole('button', { name: 'Accounts & Providers' }).click();
    await page.setViewportSize(size);
    await page.getByRole('region', { name: 'Subscriptions' }).getByRole('button', { name: 'Claude' }).click();

    const shown = signInWindow(page).locator('.xterm-rows');
    await expect(shown).toContainText('Paste code here if prompted >', soon);
    await page.screenshot({ path: info.outputPath('window.png') });
    // A click on its link opens Anthropic's page.
    await context.route(/^https:\/\/claude\./, (route) => route.fulfill({ body: 'the page of Anthropic' }));
    const opens = context.waitForEvent('page');
    await shown.locator('> div', { hasText: 'https://claude.' }).first().click({ position: { x: 60, y: 5 } });
    expect((await opens).url()).toMatch(/^https:\/\/claude\.(ai|com)\/.*oauth\/authorize\?/);

    // What is pasted goes to Claude Code. It sees at once that this is no whole code.
    await page.bringToFront();
    await page.evaluate(() => navigator.clipboard.writeText('no code'));
    await page.getByRole('button', { name: 'Paste the code' }).click();
    await expect(shown).toContainText('no code', soon);
    await page.keyboard.press('Enter');
    await expect(shown).toContainText("doesn't look like the full code", soon);
    await page.screenshot({ path: info.outputPath('wrong.png') });

    await signInWindow(page).getByRole('button', { name: 'Cancel' }).click();
    await expect(signInWindow(page)).toHaveCount(0);
    await expect.poll(accounts, soon).toEqual([]);
  });
}
