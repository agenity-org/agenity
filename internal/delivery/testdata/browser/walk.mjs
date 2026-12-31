// Opens a page in a real browser that has the extension, and sees what the extension wrote there.
// WINDOW=no: without a window. WINDOW=small: the small Chromium for tests without one, which takes no extension.
import { mkdtempSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { chromium } from 'playwright';

const way = process.env.WINDOW ?? 'yes', extension = join(import.meta.dirname, 'extension');
const server = createServer((_, page) => page.setHeader('content-type', 'text/html').end('<title>Harbour</title><p>one two three four'));
await new Promise((ready) => server.listen(0, '127.0.0.1', ready));
const browser = await chromium.launchPersistentContext(mkdtempSync(join(tmpdir(), 'profile-')), {
  headless: way !== 'yes',
  ...(way === 'no' && { channel: 'chromium' }),
  args: way === 'small' ? [] : [`--disable-extensions-except=${extension}`, `--load-extension=${extension}`],
});
const page = browser.pages()[0] ?? await browser.newPage();
await page.goto(`http://127.0.0.1:${server.address().port}/`);
if (way !== 'small') await page.waitForFunction(() => document.documentElement.dataset.words, null, { timeout: 5000 });
const [title, words] = await page.evaluate(() => [document.title, document.documentElement.dataset.words ?? 'no']);
const wide = await page.evaluate(() => document.querySelector('p').getClientRects().length && document.createRange && (() => { const r = document.createRange(); r.selectNodeContents(document.querySelector('p')); return r.getBoundingClientRect().width; })());
await browser.close();
server.close();
console.log(`${title}: ${words} words, drawn ${wide > 40 ? 'with letters' : 'without letters'}`);
if (title !== 'Harbour' || (way !== 'small' && words !== '4')) process.exit(1);
