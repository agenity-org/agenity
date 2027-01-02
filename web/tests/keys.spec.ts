// The tab Keys of the page Rules (docs/adr/0080): a person sees which steps get a key, says which agents may ask for one, and whether anybody is asked before it
// runs. Whoever lets one loose reads first what that means. How a step is made, read and run is in steps.spec.ts. The answers of the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar } from './page';
import { agent, standIn, type StandIn } from './stand-in';

const SHOP = 'https://git.example.org/ada/shop', BLOG = 'https://git.example.org/ada/blog';
const ago = (minutes: number) => ({ wall: new Date(Date.now() - minutes * 60_000).toISOString() });
const step = (repo: string, name: string, does: string, more: object = {}) => ({
  repo, name, does, program: { text: 'set -eu\nrelease "$APP_VERSION"\n' }, values: [{ name: 'APP_VERSION', about: 'Version', kind: 'version' }, { name: 'TARGET', about: 'For whom', kind: 'list', of: ['testers', 'everybody'] }],
  keys: [{ name: 'TOKEN', from: { kind: 'vault', id: 'k1' } }], hosts: ['git.example.org'], minutes: 10, accepted: { person: '', at: ago(9000) }, ...more,
});
let api: StandIn, wrong: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('lea', { team: 'shop', repo_url: SHOP, plan: { goal: 'A shop' } }), agent('eve', { team: 'blog', repo_url: BLOG })];
  Object.assign(api.steps, {
    keys: [{ id: 'k1', label: 'web-deploy' }, { id: 'k2', label: 'test-shop' }], templates: [{ title: 'Run a command on a server', key: 'A key of its own.', step: { name: 'run-on-server', does: 'Runs one command.', program: { text: 'ssh\n' } } }],
    steps: [
      step(SHOP, 'put-live', 'Puts the site live.', { each: true }), step(SHOP, 'fill-test-shop', 'Fills the test shop with data.', { starts: 'lead', keys: [{ name: 'TOKEN', from: { kind: 'vault', id: 'k2' } }], standing: [{ sum: 'x', choices: { TARGET: 'testers' }, a_day: 5, from: 8, to: 18, zone: 'UTC', since: ago(60), person: '' }] }),
      step(BLOG, 'send-letter', 'Sends the letter.', { never: true, keys: [{ name: 'MAIL', from: { kind: 'mounted', id: 'mail-key' } }] }),
    ],
    runs: [{ id: 'r1', repo: SHOP, step: 'put-live', values: { APP_VERSION: '1.4.1' }, agent: 'lea', state: 'failed', words: 'It ended with 4.', asked: ago(70), began: ago(66), over: ago(65) }],
  });
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(wrong, 'errors on the page').toEqual([]);
});
async function open(page: Page, to = '#/rules/keys', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const row = (page: Page, name: string) => page.getByTestId('key').filter({ has: page.getByRole('link', { name, exact: true }) });
const who = (page: Page, name: string) => page.getByLabel(`Who starts it: ${name}`), before = (page: Page, name: string) => page.getByLabel(`Before it runs: ${name}`);
const sets = (page: Page) => page.getByTestId('key-sets'), opens = (page: Page, name: string) => row(page, name).getByRole('link').click();
const last = () => api.stepSaid.at(-1);

test('a person says which agents may ask for a step, and reads what it means to open it', async ({ page }) => {
  await open(page, '#/rules');
  await page.getByRole('link', { name: 'Keys', exact: true }).click();
  await expect(page.getByTestId('key').getByRole('link')).toHaveText(['put-live', 'fill-test-shop', 'send-letter']);
  await expect(row(page, 'put-live')).toContainText('web-deploy');
  await expect(row(page, 'put-live')).toContainText('shop');
  await expect(row(page, 'put-live')).toContainText('failed');
  await expect(row(page, 'send-letter')).toContainText('mail-key');
  await expect(row(page, 'send-letter')).toContainText('never');
  await expect(row(page, 'put-live')).toContainText('Lea, by Who does what');
  await expect(row(page, 'send-letter')).toContainText('You run it yourself');
  await expect(page.getByTestId('keys').getByRole('combobox'), 'a row is to be read').toHaveCount(0);
  await expect(page.getByTestId('keys')).toContainText('An agent never sees a key.');
  await opens(page, 'put-live');
  await expect(sets(page)).toContainText('web-deploy');
  await expect(who(page, 'put-live').locator('option')).toHaveText(['Lea, by Who does what', 'The lead', 'Every agent', 'Only you']);

  await who(page, 'put-live').selectOption({ label: 'Every agent' });
  await expect(sets(page).getByRole('alert')).toContainText('also one that has read pages from outside');
  await expect(who(page, 'put-live')).toHaveValue('rules'); // nothing has changed yet
  await expect(page.getByRole('button', { name: 'Set it to Every agent' })).toBeFocused();
  await page.getByRole('button', { name: 'Leave it' }).click();
  await expect(who(page, 'put-live')).toBeFocused();
  await who(page, 'put-live').selectOption({ label: 'Every agent' });
  await page.getByRole('button', { name: 'Set it to Every agent' }).click();
  await expect(who(page, 'put-live')).toHaveValue('every');
  await expect(row(page, 'put-live')).toContainText('Every agent');
  expect(last()).toEqual(['/starts', { repo: SHOP, name: 'put-live', who: 'every', known: true }]);
  await expect(page.getByRole('status').filter({ hasText: 'put-live: Every agent' })).toHaveCount(1);

  await who(page, 'put-live').selectOption({ label: 'Only you' }); // to take it back needs no word
  await expect(row(page, 'put-live')).toContainText('You run it yourself');
  await expect(before(page, 'put-live')).toHaveCount(0);
  api.stepNo = 'Only the person who has accepted this step can change it.';
  await who(page, 'put-live').selectOption({ label: 'The lead' });
  await expect(sets(page).getByRole('alert')).toHaveText('Only the person who has accepted this step can change it.');
  await expect(who(page, 'put-live')).toHaveValue('person');
  await opens(page, 'fill-test-shop');
  await expect(who(page, 'fill-test-shop')).toHaveValue('lead');
  await expect(sets(page).getByRole('alert'), 'it was about the other step').toHaveCount(0);
});

test('nobody is asked only within limits, and asking comes back at once', async ({ page }) => {
  await open(page, '?project=shop#/rules/keys');
  await expect(page.getByTestId('key')).toHaveCount(2);
  await expect(row(page, 'fill-test-shop')).toContainText('Nobody is asked');
  await expect(row(page, 'fill-test-shop')).toContainText('for testers, up to 5 times a day, 8:00 to 18:00');
  await opens(page, 'fill-test-shop');
  await expect(before(page, 'fill-test-shop')).toHaveValue('nobody');
  await before(page, 'fill-test-shop').selectOption({ label: 'You are asked' });
  await expect(before(page, 'fill-test-shop')).toHaveValue('asked');
  expect(last()).toEqual(['/allow', { repo: SHOP, name: 'fill-test-shop', never: false }]);

  await opens(page, 'put-live');
  await before(page, 'put-live').selectOption({ label: 'Nobody is asked' });
  const form = page.getByTestId('key-yes');
  await expect(form).toContainText('It runs without asking you when it is for testers, as long as the step stays as it is and its last run ended well. The agent chooses each time: Version.');
  await expect(before(page, 'put-live')).toHaveValue('asked'); // not yet
  await form.getByRole('button', { name: 'Ask me each time' }).click();
  await expect(form).toHaveCount(0);
  await page.getByTestId('key-step').getByRole('button', { name: 'Yes from now on…' }).click();
  await form.getByLabel('For whom').selectOption('everybody');
  await form.getByLabel('Times a day, at most').fill('2');
  await form.getByRole('button', { name: 'Yes, within these limits' }).click();
  await expect(form).toHaveCount(0);
  const [path, said] = last();
  expect(path).toBe('/stands');
  expect(said).toMatchObject({ repo: SHOP, name: 'put-live', sum: 'sum-put-live', choices: { TARGET: 'everybody' }, from: { a_day: 2, from: 8, to: 18 } });
  expect(said.from.zone).toBeTruthy();
  await expect(before(page, 'put-live')).toHaveValue('nobody');
  await expect(row(page, 'put-live')).toContainText('for everybody, up to 2 times a day');
});

test('a step opens beside the list, with its program, its runs and what one does with it', async ({ page }) => {
  await open(page);
  await row(page, 'put-live').getByRole('link').click();
  await expect(page).toHaveURL(/#\/rules\/keys\/put-live%40shop$/);
  const beside = page.getByTestId('key-step');
  await expect(beside).toContainText('Puts the site live.');
  await expect(beside.getByTestId('step-runs')).toContainText('It ended with 4.');
  await beside.getByRole('button', { name: 'The program' }).click();
  await expect(beside.getByRole('region', { name: 'The program' })).toContainText('release "$APP_VERSION"');
  await beside.getByRole('button', { name: 'Run', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByLabel('Version').fill('1.4.2');
  await dialog.getByRole('button', { name: 'Run it now' }).click();
  await expect.poll(last).toEqual(['/run', { repo: SHOP, name: 'put-live', values: { APP_VERSION: '1.4.2', TARGET: 'testers' } }]);
  await beside.getByRole('button', { name: 'Take away' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Take away' }).click();
  await expect.poll(last).toEqual(['/drop', { repo: SHOP, name: 'put-live' }]);
  await expect(beside).toHaveCount(0);
});

test('a new step asks for its project where several are shown', async ({ page }) => {
  await open(page);
  await page.getByRole('link', { name: 'New step' }).click();
  await page.getByRole('dialog', { name: 'In which project?' }).getByRole('link', { name: 'blog' }).click();
  await expect(page).toHaveURL(/project=blog.*#\/rules\/keys\/new$/);
  await page.getByRole('dialog', { name: 'What shall it do?' }).getByRole('button', { name: 'Run a command on a server' }).click();
  await page.getByRole('button', { name: 'I have read it, accept' }).click();
  await expect.poll(() => last()?.[1]).toMatchObject({ repo: BLOG, name: 'run-on-server' });
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('a step of somebody else is there to be read', async ({ page }) => {
  Object.assign(api.of.keys, { asks: 'Grace', may: false });
  await open(page);
  await expect(row(page, 'put-live')).toContainText('Lea, by Who does what');
  await expect(row(page, 'put-live')).toContainText('Grace is asked');
  await expect(row(page, 'send-letter')).toContainText('Only Grace');
  await expect(page.getByRole('link', { name: 'New step' })).toHaveCount(0);
  await opens(page, 'put-live');
  await expect(sets(page)).toContainText('Grace is asked');
  await expect(sets(page).getByRole('combobox')).toHaveCount(0);
  await expect(page.getByTestId('key-step')).toContainText('Puts the site live.');
  await expect(page.getByTestId('key-step').getByRole('button', { name: 'Change' })).toHaveCount(0);
});

for (const theme of ['light', 'dark']) {
  for (const width of [390, 1440]) {
    test(`every word of it is readable and reachable (${width}, ${theme})`, async ({ page }, info) => {
      api.steps.proposals = [step(SHOP, 'take-back', 'Takes a version back.', { accepted: undefined, proposed: { agent: 'lea', why: 'We need a way back.', at: ago(5) } })];
      await open(page, '#/rules/keys', { width, theme });
      await expect(page.getByTestId('key-offer')).toContainText('Lea proposes it.');
      const fits = async (what: string) => {
        expect(await paleTexts(page, `[data-testid=${what}]`)).toEqual([]);
        expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
        if (width === 390) for (const one of await page.getByTestId(what).locator('select, button, a').all()) expect((await one.boundingBox())!.height).toBeGreaterThanOrEqual(43.5);
        await page.screenshot({ path: info.outputPath(`${what}-${width}-${theme}.png`) });
      };
      await fits('keys');
      await opens(page, 'put-live');
      await who(page, 'put-live').selectOption({ label: 'Every agent' });
      await expect(page.getByRole('button', { name: 'Set it to Every agent' })).toBeVisible();
      await fits('key-sets');
    });
  }
}
