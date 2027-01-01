// The settings of the checks after each push: where they run and why, how much each may use, what it reaches.
import { expect, test, type Page } from '@playwright/test';
import { agent, inCluster, standIn, type StandIn } from './stand-in';
import { tells } from './page';
import { paleTexts } from './contrast';

let api: StandIn;
test.beforeEach(async () => {
  api = await standIn();
  api.sessions = [agent('lead', { role: 'orchestrator' })];
});
test.afterEach(() => api.close());

async function opened(page: Page, theme: string) {
  await page.addInitScript((theme) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', theme); }, theme);
  await page.goto(api.url + '/app/');
  await tells(page, 'Checks');
  return page.getByRole('region', { name: 'Checks', exact: true });
}
/** With what a box may use and what it reaches: both are closed, and their rows say how it is now. */
async function unfolded(page: Page, theme: string) {
  const settings = await opened(page, theme);
  for (const name of ['What a box may use', 'What a box reaches']) if ((await settings.getByRole('button', { name }).getAttribute('aria-expanded')) === 'false') await settings.getByRole('button', { name }).click();
  return settings;
}

const WIDTHS = { phone: 390, tablet: 720, desk: 1360 };

for (const theme of ['light', 'dark']) {
  for (const [name, width] of Object.entries(WIDTHS)) {
    test(`the checks in the settings (${name}, ${theme})`, async ({ page }, info) => {
      api.rounds.rounds = [{ id: 'r2', state: 'waits' }, { id: 'r1', state: 'runs' }];
      api.rounds.settings = { hosts: ['npm.example.org'], hosts_of: { 'https://git.example.org/ada/a-shop-with-a-long-name-for-a-narrow-screen': ['registry.example.org'] } };
      await page.setViewportSize({ width, height: 900 });
      const settings = await unfolded(page, theme);
      await expect(settings.getByTestId('checks-where')).toHaveText('Each check runs in a box of its own on this computer, because podman is here.');
      await expect(settings).toContainText('Now 1 check runs and 1 waits.');
      await expect(settings.getByLabel('Processors')).toHaveValue('4');
      await expect(settings).toContainText('This computer has 8.');
      await expect(settings.getByLabel('Commands of agents at once')).toHaveValue('4');
      await expect(settings.getByLabel('Minutes for a check')).toHaveValue('10');
      await expect(settings).toContainText('Only for ada/a-shop-with-a-long-name');
      await expect(settings.getByLabel('Memory, in GB')).toHaveValue('4');
      await expect(settings).toContainText('This computer has 16 GB.');
      expect(await paleTexts(page, '#content')).toEqual([]);
      expect(await page.evaluate(() => document.querySelector('#content')!.scrollWidth - document.querySelector('#content')!.clientWidth)).toBeLessThanOrEqual(0);
      for (const it of await settings.locator(':is(button, input)').all()) expect((await it.boundingBox())!.height).toBeGreaterThanOrEqual(43.5);
      await page.screenshot({ path: info.outputPath(`checks-${name}-${theme}.png`) });
      await settings.getByLabel('Another host').scrollIntoViewIfNeeded();
      await page.screenshot({ path: info.outputPath(`checks-hosts-${name}-${theme}.png`) });
    });
  }
}

test('what one seldom changes is closed, and its row says how it is', async ({ page }) => {
  const settings = await opened(page, 'light');
  await expect(settings.getByRole('button', { name: 'What a box may use' })).toContainText('4 processors, 4 GB of memory, 10 minutes, 2 checks at once');
  await expect(settings.getByRole('button', { name: 'What a box reaches' })).toContainText(/\d hosts, and nothing else/);
  await expect(settings.locator('input:visible')).toHaveCount(0);
  await page.goto(`${api.url}/app/#/places/all/checks`);
  await page.reload();
  await expect(settings.getByLabel('Processors'), 'a link leads to it').toBeVisible();
});

test('a person sets how much a box may use, and Agenity chooses again', async ({ page }) => {
  const settings = await unfolded(page, 'light');
  const memory = settings.getByLabel('Memory, in GB');
  await expect(settings.getByRole('button', { name: 'Let Agenity choose' })).toHaveCount(0);
  await memory.fill('6');
  await memory.press('Tab');
  await expect(settings).toContainText('Saved. It holds from the next check on, and what a lower limit has ended is checked again.');
  expect(api.rounds.settings).toEqual({ memory_mib: 6144 });
  await settings.getByLabel('Checks at once').fill('3');
  await settings.getByLabel('Checks at once').press('Tab');
  await expect.poll(() => api.rounds.settings).toEqual({ memory_mib: 6144, at_once: 3 });
  await settings.getByLabel('Minutes for a check').fill('25');
  await settings.getByLabel('Minutes for a check').press('Tab');
  await expect.poll(() => api.rounds.settings).toEqual({ memory_mib: 6144, at_once: 3, minutes: 25 });
  await settings.getByRole('button', { name: 'Let Agenity choose' }).click();
  await expect(settings.getByLabel('Minutes for a check')).toHaveValue('10');
  await expect(memory).toHaveValue('4');
  await expect(settings.getByLabel('Checks at once')).toHaveValue('2');
  for (const [field, name, value, before] of [['Processors', 'cores', 6, '4'], ['Commands of agents at once', 'tries', 9, '4']] as const) {
    await settings.getByLabel(field).fill(String(value));
    await settings.getByLabel(field).press('Tab');
    await expect.poll(() => api.rounds.settings[name]).toBe(value);
    await settings.getByRole('button', { name: 'Let Agenity choose' }).click();
    await expect(settings.getByLabel(field)).toHaveValue(before);
  }
});

test('two changes one right after the other both hold, however late the first answer comes', async ({ page }) => {
  api.rounds.settings = { hosts: ['a.example.org', 'b.example.org', 'c.example.org'] };
  const settings = await unfolded(page, 'light');
  await page.route('**/rounds/settings', async (route) => { await new Promise((r) => setTimeout(r, 400)); await route.continue(); });
  for (const [field, value] of [['Memory, in GB', '6'], ['Checks at once', '3']]) {
    await settings.getByLabel(field).fill(value);
    await settings.getByLabel(field).press('Tab');
  }
  for (const host of ['a', 'b']) await settings.getByRole('button', { name: `Remove ${host}.example.org` }).click();
  await expect(settings.getByTestId('checks-hosts').getByRole('listitem')).toHaveText(['c.example.org']);
  expect(api.rounds.settings).toEqual({ memory_mib: 6144, at_once: 3, hosts: ['c.example.org'] });
});

test('a host comes in, a wrong one is refused in words, and one goes', async ({ page }) => {
  const settings = await unfolded(page, 'light');
  const field = settings.getByLabel('Another host');
  await field.fill('https://npm.example.org/a/b');
  await field.press('Enter');
  await expect(settings).toContainText('is no name of a host. Write it like registry.example.org');
  await expect(field).toHaveValue('https://npm.example.org/a/b');
  await field.fill('npm.example.org');
  await settings.getByRole('button', { name: 'Add', exact: true }).click();
  const hosts = settings.getByTestId('checks-hosts').getByRole('listitem');
  await expect(hosts).toHaveText(['npm.example.org']);
  await expect(field).toHaveValue('');
  await settings.getByRole('button', { name: 'Remove npm.example.org' }).click();
  await expect(hosts).toHaveCount(0);
  expect(api.rounds.settings).toEqual({ hosts: [] });
});

for (const theme of ['light', 'dark']) {
  test(`in a cluster the numbers are what the cluster gives (${theme})`, async ({ page }, info) => {
    const place = 'in the cluster, because Agenity itself runs there';
    api.rounds.where = { place: 'box', kind: 'cluster', words: `Each check runs in a box of its own ${place}.`, cores: 4, most_cores: 8, tries: 4, memory_mib: 4096, disk_mib: 10240, at_once: 2, minutes: 10, most_mib: 8192, most_disk_mib: 20480 };
    api.rounds.open = ['how many processes a check starts'];
    const settings = await unfolded(page, theme);
    await expect(settings.getByTestId('checks-where')).toHaveText(`Each check runs in a box of its own ${place}.`);
    await expect(settings).toContainText('The cluster gives a box at most 8 GB. A check waits until a computer there has so much free.');
    await expect(settings).toContainText('The cluster gives a box at most 8.');
    await expect(settings).toContainText('A check that writes more is ended. The cluster gives a box at most 20 GB.');
    await expect(settings).toContainText('Agenity cannot limit in a cluster how many processes a check starts. Whoever runs the cluster can (podPidsLimit).');
    await expect(settings).not.toContainText('This computer');
    expect(await paleTexts(page, '#content')).toEqual([]);
    await page.screenshot({ path: info.outputPath(`checks-cluster-${theme}.png`) });
  });
}

const BUILDING = { id: 'c-1', name: 'Our building' };
const NORTH = { id: 'c-2', name: 'The branch in the north, with a name that is long', away: 'The cluster The branch in the north, with a name that is long has not called for 12 minutes.' };

for (const theme of ['light', 'dark']) {
  for (const [name, width] of Object.entries(WIDTHS)) {
    test(`the choice of the place (${name}, ${theme})`, async ({ page }, info) => {
      api.rounds.clusters = [BUILDING, NORTH];
      api.rounds.settings = { at: 'c-2' };
      api.rounds.where = inCluster(NORTH);
      api.rounds.rounds = [{ id: 'r2', state: 'waits' }];
      await page.setViewportSize({ width, height: 900 });
      const settings = await opened(page, theme);
      const places = settings.getByRole('radiogroup', { name: 'Where they run' });
      await expect(places.getByRole('radio')).toHaveCount(3);
      await expect(places.getByRole('radio', { name: /The branch in the north/ })).toBeChecked();
      await expect(settings.getByTestId('checks-where')).toHaveText(/^The checks wait\. The cluster The branch in the north, .* has not called for 12 minutes\. Look whether the cluster runs/);
      await expect(settings.getByLabel('Memory, in GB')).toHaveCount(0); // nobody knows now what it has
      await page.mouse.move(0, 0);
      expect(await paleTexts(page, '#content')).toEqual([]);
      expect(await page.evaluate(() => document.querySelector('#content')!.scrollWidth - document.querySelector('#content')!.clientWidth)).toBeLessThanOrEqual(0);
      for (const it of await settings.locator(':is(a, button, label:has([type=radio]))').all()) expect((await it.boundingBox())!.height).toBeGreaterThanOrEqual(43.5);
      await page.screenshot({ path: info.outputPath(`checks-place-${name}-${theme}.png`) });
      await places.getByText('Our building').click();
      await expect(settings.getByTestId('checks-where')).toHaveText('Each check runs in a box of its own in the cluster Our building, because you chose it.');
      await page.mouse.move(0, 0);
      await page.screenshot({ path: info.outputPath(`checks-chosen-${name}-${theme}.png`) });
    });
  }
}

test('a person chooses their own cluster for the checks, and goes back', async ({ page }) => {
  api.rounds.clusters = [BUILDING];
  api.rounds.settings = { minutes: 25, hosts: ['npm.example.org'] };
  const settings = await unfolded(page, 'light');
  const own = settings.getByRole('radio', { name: /Where Agenity proposes it/ });
  await expect(own).toBeChecked();
  await expect(settings).toContainText('In boxes on the computer on which Agenity runs');
  await own.focus();
  await page.keyboard.press('ArrowDown');
  await expect(settings.getByRole('radio', { name: /Our building Connected/ })).toBeChecked();
  await expect(settings.getByRole('status').filter({ hasText: 'Saved.' })).toHaveText('Saved. The checks that wait go there now. One that runs ends where it is.');
  await expect(settings.getByTestId('checks-where')).toContainText('in the cluster Our building, because you chose it.');
  await expect(settings).toContainText('The cluster gives a box at most 8 GB. A check waits until a computer there has so much free.');
  expect(api.rounds.settings).toEqual({ at: 'c-1', minutes: 25, hosts: ['npm.example.org'] });
  await settings.getByLabel('Memory, in GB').fill('6');
  await settings.getByLabel('Memory, in GB').press('Tab');
  await expect.poll(() => api.rounds.settings).toEqual({ at: 'c-1', minutes: 25, memory_mib: 6144, hosts: ['npm.example.org'] });
  await settings.getByText('Where Agenity proposes it').click();
  await expect(settings.getByTestId('checks-where')).toContainText('on this computer, because podman is here.');
  expect(api.rounds.settings.at).toBe('');
});

test('the line of the chosen cluster goes down, and the page says so by itself', async ({ page }) => {
  api.rounds.clusters = [BUILDING];
  api.rounds.settings = { at: 'c-1' };
  api.rounds.where = inCluster(BUILDING);
  const settings = await opened(page, 'light');
  await expect(settings.getByTestId('checks-where')).toContainText('because you chose it.');
  const away = 'The cluster Our building has not called for 12 minutes.';
  Object.assign(api.rounds, { clusters: [{ ...BUILDING, away }], where: inCluster({ ...BUILDING, away }) });
  await expect(settings.getByTestId('checks-where')).toContainText(`The checks wait. ${away}`, { timeout: 15_000 });
  await expect(settings.getByRole('radio', { name: /Our building/ })).toBeChecked(); // it stays chosen
});

test('what the page asked before a change does not take the change back', async ({ page }) => {
  api.rounds.clusters = [BUILDING];
  const settings = await opened(page, 'light');
  const old = JSON.stringify(api.rounds);
  await page.route('**/api/v1/rounds', async (route) => { // its answer comes long after the change
    await new Promise((r) => setTimeout(r, 1500));
    await route.fulfill({ contentType: 'application/json', body: old });
  });
  await page.waitForRequest('**/api/v1/rounds', { timeout: 15_000 });
  await settings.getByText('Our building').click();
  await expect(settings.getByTestId('checks-where')).toContainText('because you chose it.');
  await page.waitForTimeout(2500);
  await expect(settings.getByRole('radio', { name: /Our building/ })).toBeChecked();
});

test('a cluster that is gone meanwhile is not chosen, and the page says why', async ({ page }) => {
  api.rounds.clusters = [BUILDING];
  const settings = await opened(page, 'light');
  await expect(settings.getByRole('radio')).toHaveCount(2);
  api.rounds.clusters = [];
  await settings.getByText('Our building').click();
  await expect(settings).toContainText('There is no such cluster (any more).');
  await expect(settings.getByRole('radio', { name: /Where Agenity proposes it/ })).toBeChecked();
});

test('without a cluster there is no choice, but the way to one', async ({ page }) => {
  const settings = await opened(page, 'light');
  await expect(settings.getByRole('radio')).toHaveCount(0);
  await settings.getByRole('link', { name: 'Run them in a cluster of your own' }).click();
  await expect(page.getByRole('heading', { name: 'Clusters', exact: true })).toBeInViewport();
});

test('a host that one project was allowed stands with that project, and goes alone', async ({ page }) => {
  const [shop, blog] = ['https://git.example.org/ada/shop', 'https://git.example.org/ada/blog'];
  api.rounds.settings = { hosts: ['npm.example.org'], hosts_of: { [shop]: ['registry.example.org'], [blog]: ['registry.example.org'] } };
  const settings = await unfolded(page, 'light');
  await expect(settings.getByTestId('checks-hosts').getByRole('listitem')).toHaveText(['npm.example.org']);
  await settings.getByRole('button', { name: 'Remove registry.example.org for ada/shop' }).click();
  await expect(settings.getByText('Only for ada/shop')).toHaveCount(0);
  await expect(settings.getByText('Only for ada/blog')).toBeVisible();
  expect(api.rounds.settings).toEqual({ hosts: ['npm.example.org'], hosts_of: { [blog]: ['registry.example.org'] } });
});

test('without a box it says why, and offers nothing that changes nothing', async ({ page }) => {
  api.rounds.where = { place: 'beside', words: 'The checks run beside Agenity, one after the other, because there is no podman on this computer.', at_once: 1, minutes: 10 };
  api.rounds.open = ['the ports of Agenity'];
  const settings = await opened(page, 'light');
  await expect(settings).toContainText('because there is no podman on this computer.');
  await expect(settings).toContainText('here it is not kept from: the ports of Agenity.');
  await expect(settings.locator('input')).toHaveCount(1); // the time holds there too
  await expect(settings.getByLabel('Minutes for a check')).toHaveValue('10');
});

test('the name of Places and its tabs share one row, and it stays where it is', async ({ page }) => {
  await opened(page, 'light');
  const head = page.getByTestId('places').getByRole('heading', { level: 1 }), all = [];
  for (const tab of ['', '/skills', '/rules', '/about']) {
    await page.goto(`${api.url}/app/#/places${tab}`);
    await expect(head).toHaveText('Places');
    await expect(page.getByTestId('places').locator('header p')).toHaveCount(0);
    const tabs = (await page.getByRole('navigation', { name: 'Places' }).boundingBox())!, name = (await head.boundingBox())!;
    expect(Math.abs(tabs.y + tabs.height / 2 - name.y - name.height / 2), 'one row').toBeLessThan(3);
    all.push(tabs.y);
  }
  expect(new Set(all).size, 'the tabs stay where they are').toBe(1);
});
