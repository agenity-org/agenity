// The pictures on the pages for visitors (src/pictures): the page itself, with a project that is made up. Nobody draws them. After the page has changed, or the
// colours of who has chosen none, take them again: PICTURES=1 npx playwright test -c playwright.page.config.ts pictures
import { test, expect, type Page } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { LOOKS } from '../src/lib/look.js';
import { agent, standIn } from './stand-in';
import { ticket } from './tickets';

const NOW = '2026-03-10T12:30:00Z', url = 'https://github.com/example/bakery';
const day = (n: number, h = 8) => new Date(Date.UTC(2026, 2, n, h)).toISOString(), ago = (minutes: number) => new Date(+new Date(NOW) - minutes * 60_000).toISOString();
const kept = (name: string) => fileURLToPath(new URL(`../src/pictures/${name}.png`, import.meta.url));
test.use({ timezoneId: 'UTC', locale: 'en-GB' });

async function world() {
  const api = await standIn(), at = { team: 'bakery', repo_url: url };
  api.sessions = [
    agent('bakery-lead', { ...at, plan: { goal: 'A shop' }, model: 'claude-opus-5-6', idle_seconds: 400 }), agent('builder', { ...at, agent: 'codex', model: 'gpt-5.5', idle_seconds: 1, bytes_5m: 4000 }),
    agent('tester', { ...at, agent: 'opencode', idle_seconds: 90 }), agent('blog-lead', { team: 'blog', repo_url: 'https://github.com/example/blog', plan: { goal: 'A blog' }, model: 'claude-opus-5-6', idle_seconds: 2000 }),
  ];
  api.itself = { program: 'Claude Code', model: 'Opus 5.6', account: 'work', used: 34 };
  api.board = { server: 'GitHub', cards: ([
    [1, 'Order bread and choose a time', 8, 'proven'], [2, 'The list of all products', 3, 'proven'], [3, 'Opening hours and closed days', 3, 'proven'], [4, 'Noon is shown as midnight', 2, 'proven', 'bug'],
    [5, 'Allergens before one pays', 3, 'work'], [6, 'The orders of the day for the baker', 5, 'work'], [8, 'The menu in Arabic and English', 5, 'built'], [9, 'Pay by card', 5, 'parked'],
    [10, 'A reminder before pick-up', 3, 'ready'], [11, 'One place for all prices', 2, 'ready', 'debt'], [12, 'Order again with one tap', 3, 'wishes'],
  ] as [number, string, number, string, string?][]).map(([number, title, points, column, type = 'story']) => ticket(number, title, column, { type, points, ...(column === 'work' ? { agent: number === 5 ? 'builder' : 'tester' } : {}), ...(number === 8 ? { asked: 'person' } : {}) })) };
  const by = (name: string) => ({ agent: name, model: '' });
  api.sheets[8] = {
    text: 'A guest reads the menu in Arabic or in English, and the page remembers which.', proven_when: 'A guest who reads Arabic orders without help.',
    way: [{ step: 'ready', at: day(4), by: by('bakery-lead') }, { step: 'work', at: day(8), by: by('builder') }, { step: 'review', at: day(9, 7), by: by('builder') }, { step: 'merged', at: day(9, 9), by: by('bakery-lead') }, { step: 'built', at: day(9, 9), by: by('bakery-lead') }],
    hands: [], models: {}, asked: { to: 'person', by: by('bakery-lead'), at: day(10), words: 'Read the menu in Arabic **on your phone**: I cannot judge the words.' }, talk: [],
  };
  api.home[''] = { says: 'Two agents are at work in “bakery”, and one question waits for you.' };
  api.home.blog = { says: 'Finished: all 9 points are proven.', lead: 'blog-lead', proven: 9, of: 9 };
  api.home.bakery = { says: '16 of 42 points are proven, two agents are at work, and one question waits for you.', lead: 'bakery-lead', proven: 16, of: 42 };
  api.messages = [
    { id: 'm1', author: 'operator', body: 'How far is the bakery?', created_at: ago(31), delivered: ['Agenity'] },
    { id: 'm2', author: 'Agenity', body: '16 of 42 points are proven. Two agents are at work: one on the allergens, one on the orders of the day.\n\nThe menu in Arabic waits for you. Please read it **on your phone**.', created_at: ago(30) },
  ] as any;
  api.tells('bakery-lead', 'question', 'Which bank account gets the payments?', { why: 'The contract with the bank is yours.', meanwhile: 'All but the payment goes on.', choices: ['The one of the shop', 'A new one'], at: ago(20) });
  api.vault = [{ id: 'k', provider: 'claude-oauth', label: 'Work' }];
  return api;
}

const SHOTS: Record<string, { size: [number, number]; at: string; shows: (page: Page) => Promise<unknown> }> = {
  board: { size: [1360, 860], at: '?project=bakery#/board', shows: async (page) => { await expect(page.getByText('Waits for you').filter({ visible: true }).first()).toBeVisible(); await expect(page.getByRole('navigation', { name: 'Agenity' }).getByRole('link', { name: 'Library' })).toBeVisible(); } },
  inbox: { size: [390, 844], at: '#/inbox', shows: async (page) => { await page.getByTestId('in-row').filter({ hasText: 'Which bank account gets the payments?' }).click(); await expect(page.getByRole('button', { name: 'A new one' })).toBeVisible(); await expect(page.getByText('All but the payment goes on.')).toBeVisible(); } },
  ticket: { size: [390, 844], at: '?project=bakery#/ticket/8', shows: async (page) => { await expect(page.getByRole('button', { name: 'It works' })).toBeVisible(); await expect(page.getByText('A guest who reads Arabic orders without help.')).toBeVisible(); } },
  'new-work': { size: [390, 844], at: '#/new', shows: async (page) => { await page.getByRole('dialog').getByRole('textbox').first().fill('The bakery also sells cakes for birthdays. A guest chooses one, writes a name on it, and says when to pick it up.'); await expect(page.getByRole('dialog').getByRole('button', { name: 'Send' })).toBeEnabled(); } },
};

for (const look of ['light', 'dark'] as const) for (const [name, { size: [width, height], at, shows }] of Object.entries(SHOTS)) test(`the picture "${name}" is the page itself, ${look}`, async ({ page }, info) => {
  const api = await world();
  try {
    await page.setViewportSize({ width, height });
    await page.clock.setFixedTime(NOW);
    await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, look);
    await page.goto(`${api.url}/app/${at}`);
    await shows(page);
    await page.evaluate(() => document.fonts.ready);
    await page.waitForTimeout(600);
    const file = process.env.PICTURES ? kept(`${name}-${look}`) : info.outputPath(`${name}-${look}.png`);
    await page.screenshot({ path: file, animations: 'disabled', caret: 'hide' });
    // How often each colour of the look is in it: whoever changes the colours and leaves the pictures of before sees it here.
    const count = (of: string) => page.evaluate(async ([data, colours]) => {
      const img = new Image();
      img.src = `data:image/png;base64,${data}`;
      await img.decode();
      const c = Object.assign(document.createElement('canvas'), { width: img.width, height: img.height }).getContext('2d', { colorSpace: 'srgb' })!;
      c.drawImage(img, 0, 0);
      const d = c.getImageData(0, 0, img.width, img.height).data, found: Record<string, number> = {};
      for (let i = 0; i < d.length; i += 4) { const hex = `#${((1 << 24) | (d[i] << 16) | (d[i + 1] << 8) | d[i + 2]).toString(16).slice(1)}`; found[hex] = (found[hex] ?? 0) + 1; }
      return { size: [img.width, img.height], has: Object.fromEntries(Object.entries(colours as Record<string, string>).map(([n, hex]) => [n, (found[hex] ?? 0) > 100])) };
    }, [readFileSync(of).toString('base64'), LOOKS[look]] as const);
    const now = await count(file);
    expect(now, 'the page as it is').toMatchObject({ size: [width, height], has: { ink: true, ...(name === 'inbox' ? {} : { sun: true }) } }) // no choice of a question looks chosen;
    expect(await count(kept(`${name}-${look}`)), 'the one that visitors see: take the pictures again, as the first lines of this file say').toEqual(now);
  } finally { await api.close(); }
});
