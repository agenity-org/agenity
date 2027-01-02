// The clusters somewhere else that call this Agenity: one command for a new one, how its line is, and away with one.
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

async function opened(page: Page, theme = 'light') {
  await page.addInitScript((theme) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', theme); }, theme);
  await page.goto(api.url + '/app/');
  await tells(page, 'Clusters');
  return page.getByRole('region', { name: 'Your clusters', exact: true });
}
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

for (const theme of ['light', 'dark']) {
  for (const [name, width] of Object.entries({ narrow: 360, phone: 390, tablet: 720, desk: 1360 })) {
    test(`the clusters, and the command for a new one (${name}, ${theme})`, async ({ page }, info) => {
      api.clusters.clusters = [
        { id: 'c-1', name: 'Our building', state: 'here', since: ago(3) },
        { id: 'c-2', name: 'The branch in the north, with a name that is long', state: 'silent', since: ago(3000), refused: 'its key is another one than the one that Agenity knows' },
      ];
      Object.assign(api.rounds, { clusters: [{ id: 'c-1', name: 'Our building' }], settings: { at: 'c-1' }, where: inCluster({ name: 'Our building' }) });
      await page.setViewportSize({ width, height: 900 });
      const it = await opened(page, theme);
      await expect(it.getByTestId('clusters')).toContainText(/Our building\s*Connected since \d\d:\d\d\s*It is chosen for the checks of your projects\./);
      await expect(it.getByTestId('clusters')).toContainText(/Its line has been down since \w+ \d+ \w+, \d\d:\d\d\. It calls again by itself/);
      await it.getByLabel('The name that you give it').fill('Cellar');
      await it.getByRole('button', { name: 'Get the command' }).click();
      await expect(it.getByTestId('cluster-command')).toContainText('--set-string home.line=');
      await page.mouse.move(0, 0); // a button under the mouse has a colour of its own for a moment
      await page.waitForTimeout(400);
      expect(await paleTexts(page, '#content')).toEqual([]);
      expect(await page.evaluate(() => document.querySelector('#content')!.scrollWidth - document.querySelector('#content')!.clientWidth)).toBeLessThanOrEqual(0);
      for (const one of await it.locator(':is(a, button, input):visible').all()) expect((await one.boundingBox())!.height).toBeGreaterThanOrEqual(43.5);
      await page.screenshot({ path: info.outputPath(`clusters-${name}-${theme}.png`) });
      await it.getByLabel('The name that you give it').scrollIntoViewIfNeeded();
      await page.screenshot({ path: info.outputPath(`clusters-list-${name}-${theme}.png`) });
    });
  }
}

test('one command connects a cluster, and the page says so by itself', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const it = await opened(page);
  await expect(it).toContainText('No cluster is connected yet.');
  await it.getByLabel('The name that you give it').fill('Cellar');
  await page.keyboard.press('Enter');
  const command = it.getByTestId('cluster-command');
  await expect(command).toContainText('Connect Cellar');
  await expect(command.getByRole('region')).toBeFocused(); // whoever does not see it hears it now
  await expect(command).toContainText('a way out to agenity.example.org:443 and to ghcr.io, where the images are.');
  await expect(command.getByRole('link')).toHaveCount(0); // Helm fetches the chart itself
  await command.getByRole('button', { name: 'Copy the command' }).click();
  await expect(it.getByRole('status')).toHaveText('Copied');
  expect(await page.evaluate(() => navigator.clipboard.readText())).toMatch(/^helm upgrade --install agenity-c-9 https:\/\/agenity\.example\.org\/building\/agenity-[\d.]+\.tgz --namespace agenity --create-namespace --reset-then-reuse-values --set-string home\.line=[\w-]+$/);
  await expect(it.getByTestId('clusters')).toContainText(/It has not called yet\. Its command counts until (\w+ \d+ \w+, )?\d\d:\d\d\./); // with the day when that is tomorrow
  Object.assign(api.clusters.clusters[0], { state: 'here', since: ago(0), awaited: false });
  await expect(it.getByRole('status')).toHaveText('Cellar is connected.');
  await expect(it.getByRole('button', { name: 'Choose where the checks run' })).toHaveCount(1);
  await expect(command).toHaveCount(0); // it counts once, so it goes
  await expect(it.getByTestId('clusters')).toContainText('Connected since');
});

test('one that is connected gets a new command, and works on until somebody types that', async ({ page }) => {
  api.clusters.clusters = [{ id: 'c-1', name: 'Our building', state: 'here', since: ago(3), version: '0.35.0', other: true }];
  const it = await opened(page);
  await expect(it.getByTestId('clusters')).toContainText('What Agenity has installed there is of version 0.35.0, and this Agenity is 0.36.0. A new command brings it up to date.');
  await it.getByRole('button', { name: 'A new command for Our building' }).click();
  await expect(it.getByTestId('cluster-command')).toContainText('Connect Our building');
  await page.waitForTimeout(5000); // the page has asked again meanwhile
  await expect(it.getByTestId('cluster-command')).toBeVisible();
  await expect(it.getByTestId('clusters')).toContainText('It works on as it is until somebody types that.');
  await it.getByRole('button', { name: 'Close' }).last().click();
  await expect(it.getByTestId('cluster-command')).toHaveCount(0);
  await it.getByRole('button', { name: 'A new command for Our building' }).click();
  await expect(it.getByTestId('cluster-command')).toBeVisible();
  Object.assign(api.clusters.clusters[0], { awaited: false, version: '0.36.0', other: false });
  await expect(it.getByRole('status')).toHaveText('Our building is connected.');
  await expect(it.getByTestId('cluster-command')).toHaveCount(0);
  await expect(it.getByTestId('clusters')).not.toContainText('is of version');
  expect(api.calls).toContain('POST /api/v1/clusters/c-1/again');
});

for (const [theme, width] of [['light', 390], ['dark', 720]] as const) {
  test(`what can stand in the way, and what to add then (${width}, ${theme})`, async ({ page }, info) => {
    await page.setViewportSize({ width, height: 900 });
    const it = await opened(page, theme);
    await it.getByLabel('The name that you give it').fill('Cellar');
    await it.getByRole('button', { name: 'Get the command' }).click();
    const all = it.getByTestId('cluster-hurdles');
    await expect(all).not.toContainText('home.proxy');
    await all.getByRole('button', { name: /When something stands in the way/ }).focus();
    await page.keyboard.press('Enter');
    for (const one of ['--set elsewhere.kubernetes.admissionPolicy=false', '--set-string home.proxy=http://proxy.example.org:3128', '--set-file home.ca=ca.pem',
      'Copy ghcr.io/agenity-org/agenity:v0.36.0 and ghcr.io/agenity-org/agenity-agent:v0.36.0 there', 'kubectl --namespace agenity logs deployment/agenity-c-9-pods']) await expect(all).toContainText(one);
    await page.waitForTimeout(400);
    expect(await paleTexts(page, '#content')).toEqual([]);
    expect(await page.evaluate(() => document.querySelector('#content')!.scrollWidth - document.querySelector('#content')!.clientWidth)).toBeLessThanOrEqual(0);
    await all.scrollIntoViewIfNeeded();
    await all.evaluate((e) => e.scrollIntoView({ block: 'start' }));
    await page.screenshot({ path: info.outputPath(`clusters-hurdles-${width}-${theme}.png`) });
  });
}

test('over a hub the person takes the chart from the page first', async ({ page }, info) => {
  Object.assign(api, { newCluster: { file: '/building/agenity-0.36.0.tgz' } });
  Object.assign(api.clusters, { to: 'hub.example.org:443', from: ['registry.example.org:5000', 'docker.io'] });
  await page.setViewportSize({ width: 360, height: 900 });
  const it = await opened(page);
  await it.getByLabel('The name that you give it').fill('Cellar');
  await it.getByRole('button', { name: 'Get the command' }).click();
  const command = it.getByTestId('cluster-command');
  await expect(command.getByRole('link', { name: 'Download agenity-0.36.0.tgz' })).toHaveAttribute('href', '/building/agenity-0.36.0.tgz');
  await expect(command).toContainText(' ./agenity-0.36.0.tgz ');
  await expect(command).toContainText('a way out to hub.example.org:443 and to registry.example.org:5000 and docker.io, where the images are.');
  await page.screenshot({ path: info.outputPath('clusters-hub-360-light.png') });
});

test('an address that Agenity itself does not reach stands beside the command', async ({ page }, info) => {
  Object.assign(api, { newCluster: { unseen: 'Agenity itself does not reach its address agenity.example.org:443 (dial tcp: i/o timeout). So it has not seen whether a cluster does.' } });
  await page.setViewportSize({ width: 390, height: 900 });
  const it = await opened(page, 'dark');
  await it.getByLabel('The name that you give it').fill('Cellar');
  await it.getByRole('button', { name: 'Get the command' }).click();
  await expect(it.getByTestId('cluster-unseen')).toContainText('So it has not seen whether a cluster does.');
  await expect(it.getByTestId('cluster-command')).toContainText('home.line=');
  expect(await paleTexts(page, '#content')).toEqual([]);
  await page.screenshot({ path: info.outputPath('clusters-unseen-390-dark.png') });
});

test('one goes only after a second question', async ({ page }) => {
  api.clusters.clusters = [{ id: 'c-1', name: 'Old building', state: 'late', since: ago(300) }];
  const it = await opened(page);
  await expect(it.getByTestId('clusters')).toContainText('It did not call in time. It needs a new command.');
  await it.getByRole('button', { name: 'Take Old building out' }).click();
  await expect(it.getByTestId('clusters')).toContainText('helm uninstall agenity-c-1 --namespace agenity');
  await it.getByRole('button', { name: 'Keep it' }).click();
  expect(api.calls).not.toContain('DELETE /api/v1/clusters/c-1');
  await it.getByRole('button', { name: 'Take Old building out' }).click();
  await it.getByRole('button', { name: 'Take Old building out' }).click();
  await expect(it).toContainText('No cluster is connected yet.');
  expect(api.calls).toContain('DELETE /api/v1/clusters/c-1');
});

test('the one that runs the checks says so, and what comes of it when it goes', async ({ page }) => {
  const [mine, other] = [{ id: 'c-1', name: 'Our building' }, { id: 'c-2', name: 'Cellar' }];
  api.clusters.clusters = [mine, other].map((c) => ({ ...c, state: 'here', since: ago(300) }));
  Object.assign(api.rounds, { clusters: [mine, other], settings: { at: 'c-1' }, where: inCluster(mine) });
  const it = await opened(page);
  await expect(it.getByRole('listitem').filter({ hasText: 'Our building' })).toContainText('It is chosen for the checks of your projects.');
  await expect(it.getByRole('listitem').filter({ hasText: 'Cellar' })).not.toContainText('chosen');
  await it.getByRole('button', { name: 'Take Cellar out' }).click();
  await expect(it).not.toContainText('The checks wait');
  await it.getByRole('button', { name: 'Keep it' }).click();
  await it.getByRole('button', { name: 'Take Our building out' }).click();
  await expect(it).toContainText('The checks wait from then on, until you choose another place for them.');
  await it.getByRole('button', { name: 'Choose where the checks run' }).click();
  await expect(page.getByRole('region', { name: 'Builds and checks', exact: true }).getByRole('radio', { name: /Our building/ })).toBeChecked();
});

test('what the daemon does not take is said at the field, and what is typed stays', async ({ page }) => {
  const it = await opened(page);
  await it.getByLabel('The name that you give it').fill('a/b');
  await it.getByRole('button', { name: 'Get the command' }).click();
  await expect(it.getByRole('alert')).toHaveText(/A name has up to 40/);
  await expect(it.getByLabel('The name that you give it')).toHaveValue('a/b');
});

test('an Agenity that nobody outside can reach says so, and asks for no name', async ({ page }) => {
  api.clusters = { clusters: [], why: 'Only this computer reaches this Agenity. Start it with --public-url and the address at which others reach it.' };
  const it = await opened(page);
  await expect(it).toContainText('--public-url');
  await expect(it.getByLabel('The name that you give it')).toHaveCount(0);
});
