// What a person pastes into a terminal, in a real browser with the real program. The
// browser pastes by itself, and the page has a menu for it: each way has to bring the
// text once.
import { test, expect, type Page } from '@playwright/test';
import { agenity, dashboard, endAll, notBuilt, soon, types, type Agenity } from './program';

test.skip(notBuilt, 'the program is not built');
test.use({ permissions: ['clipboard-read', 'clipboard-write'] });
test.afterEach(endAll);

async function terminal(page: Page) {
  const a = await agenity('none');
  await dashboard(page, a, `http://localhost:${a.port}`);
  await types(page, a, 'first');
  await page.keyboard.type(`cat > ${a.work}/pasted\n`);
  await expect.poll(() => a.has('pasted'), soon).toBe(true);
  return a;
}
const copy = (page: Page, text: string) => page.evaluate((t) => navigator.clipboard.writeText(t), text);
/** Waits until this has arrived, and then whether more comes. */
async function arrived(page: Page, a: Agenity, lines: string[]) {
  await expect.poll(() => a.read('pasted').split('\n').length, soon).toBeGreaterThanOrEqual(lines.length);
  await page.waitForTimeout(700);
  expect(a.read('pasted')).toBe(lines.join('\n'));
}

test('what is pasted into a terminal arrives once, whatever way it comes', async ({ page }) => {
  const a = await terminal(page), lines: string[] = [];
  for (const keys of ['Control+v', 'Control+Shift+V', 'Shift+Insert', 'Meta+v']) {
    await copy(page, `with ${keys}\n`);
    await page.keyboard.press(keys);
    lines.push(`with ${keys}`);
    await arrived(page, a, lines);
  }
  await copy(page, 'with the menu\n');
  await page.locator('.term-body').click({ button: 'right' });
  // The pane opens a menu of its own above that of the terminal. Escape closes it, and is
  // not to reach the terminal here.
  await page.evaluate(() => (document.activeElement as HTMLElement).blur());
  await page.keyboard.press('Escape');
  await page.getByRole('menuitem', { name: 'Paste' }).click();
  lines.push('with the menu');
  await arrived(page, a, lines);

  // A picture has no text: nothing arrives, and the terminal goes on.
  await page.evaluate(async () => {
    const canvas = document.createElement('canvas');
    const picture = await new Promise<Blob>((done) => canvas.toBlob((b) => done(b!)));
    await navigator.clipboard.write([new ClipboardItem({ 'image/png': picture })]);
  });
  await page.locator('.xterm-helper-textarea').focus();
  await page.keyboard.press('Control+v');
  await page.keyboard.type('typed after a picture\n');
  lines.push('typed after a picture');
  await arrived(page, a, lines);
});

// On a Mac a browser pastes at Cmd+V and does nothing at Ctrl+V, elsewhere it is the other
// way round. The page does what the browser does not.
test('on a Mac, Ctrl+V pastes too, and Cmd+V is left to the browser', async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'platform', { get: () => 'MacIntel' });
    addEventListener('keydown', (e) => { if (e.ctrlKey && e.key === 'v') e.preventDefault(); }, true);
  });
  const a = await terminal(page);
  await copy(page, 'pasted\n');
  await page.keyboard.press('Meta+v'); // the browser of this test is on no Mac, so nobody pastes
  await page.waitForTimeout(700);
  expect(a.read('pasted')).toBe('');
  await page.keyboard.press('Control+v');
  await arrived(page, a, ['pasted']);
});
