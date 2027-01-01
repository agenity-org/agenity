// A limit that a person changes on the page holds for the next ticket, with the real program, its agents and its checks: internal/e2e/red_checks_test.go
// has a project whose first ticket went on after two red checks, and waits until somebody says on the page that two are enough.
import { execFileSync, spawn } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import { notBuilt, soon } from './program';

test.skip(notBuilt, 'the program is not built');

const from = (path: string) => fileURLToPath(new URL('../../' + path, import.meta.url));

test('two red checks in a row are enough, says a person, and the next ticket stands still after the second one', async ({ page }, info) => {
  test.setTimeout(420_000);
  const dir = mkdtempSync(join(tmpdir(), 'agenity-limits-')), tests = join(dir, 'tests'), at = join(dir, 'at');
  let said = '';
  try {
    execFileSync('go', ['test', '-c', '-o', tests, './internal/e2e'], { cwd: from('.') });
    const works = spawn(tests, ['-test.v', '-test.run', '^TestTheNextTicketGoesByTheLimitOfAPerson$', '-test.timeout', '6m'], {
      cwd: from('internal/e2e'), env: { ...process.env, AGENITY_TEST_PERSON_AT: at, AGENITY_TEST_PROGRAM: from('chepherd') }, stdio: ['ignore', 'pipe', 'pipe'],
    });
    for (const out of [works.stdout, works.stderr]) out.on('data', (text) => { said += text; });
    let code: number | null = null;
    const over = new Promise((done) => works.on('exit', (is) => { code = is ?? 1; done(code); }));
    try {
      await expect.poll(() => (code === null ? existsSync(at) : said), { message: 'the first ticket had two red checks', timeout: 180_000 }).toBe(true);
      const [address, token] = readFileSync(at, 'utf8').split(' ');
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.addInitScript((t) => localStorage.setItem('chepherd-token', t), token);
      await page.goto(`http://${address}/app/?project=crew#/rules/limits`);
      const row = page.getByTestId('limits').getByRole('listitem').filter({ hasText: 'Red checks in a row' });
      await expect(row.getByRole('spinbutton')).toHaveValue('3', soon);
      await row.getByRole('spinbutton').fill('2');
      await page.keyboard.press('Enter');
      await expect(row.getByRole('button', { name: 'Back to 3' })).toBeVisible(soon);
      await page.screenshot({ path: info.outputPath('program-limit.png') });

      // The next ticket: its card says it on the Board.
      await page.goto(`http://${address}/app/?project=crew#/board`);
      await expect(page.getByText(/Held: 2 red checks in a row\./).first()).toBeVisible({ timeout: 180_000 });
      await expect(page.getByText(/Held: /)).toHaveCount(await page.getByText(/Held: 2 red/).count());
      await page.screenshot({ path: info.outputPath('program-held.png') });
      rmSync(at);
      await over;
      expect(code, said).toBe(0);
    } finally { works.kill(); await over; }
  } finally { rmSync(dir, { recursive: true, force: true }); }
});
