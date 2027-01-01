// One agent has one name, on every page: a lead that nobody named is the Tech Lead, and what the others write to it stands under "About".
// And the agents without a project are never in a project called "default".
import { test, expect, type Page } from '@playwright/test';
import { agentsList } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { courseOf, nowOf } from './courses';
import { ticket } from './tickets';

let api: StandIn;
let pageErrors: string[];
const NOW = nowOf('shop'), REPO = 'https://github.com/example/shop';

test.beforeEach(async ({ page }) => {
  api = await standIn();
  const at = (minutes: number) => new Date(+new Date(NOW) - minutes * 60_000).toISOString();
  // Nobody gave the leads a name. In the log the lead of the shop is the one that had four tickets; max belongs to no project.
  const of = (name: string, team: string, more = {}) => agent(name, { team, repo_url: `https://github.com/example/${team}`, ...more });
  api.sessions = [of('lead', 'shop', { plan: { goal: 'A shop' } }), of('ada', 'shop'), of('ben', 'shop'), of('lead-2', 'blog', { plan: { goal: 'A blog' } }), agent('max', { team: 'default' })];
  api.course.shop = JSON.parse(JSON.stringify(courseOf('shop')).replaceAll('"ben"', '"lead"'));
  api.raci.shop = { team: 'shop', lead: 'lead', goal: 'Build the shop.', who: [{ name: 'person' }, { name: 'lead', leads: true }, { name: 'ada' }, { name: 'ben' }], rows: [{ role: 'tests', name: 'Tests', what: 'Tests it', parts: { lead: 'A', ada: 'R' } }] };
  api.progress.shop = { repo: REPO, server: 'GitHub', tickets: [], agents: [] };
  api.board = { server: 'GitHub', cards: [ticket(9, 'Choose a time to collect', 'work', { agent: 'lead' }), ticket(6, 'A mail when it is ready', 'built', { asked: 'lead' })] };
  const by = { agent: 'lead', id: 'lead-1', model: '' };
  api.sheets[9] = { way: [{ step: 'work', at: at(50), by }], hands: [{ ...by, since: at(50), tokens: 1000 }], talk: [{ id: 1, at: at(20), agent: 'lead', text: 'The times come from the hours.' }] };
  api.home.shop = { lead: 'lead', says: 'One agent is at work.', work: [{ name: 'lead', team: 'shop', lead: true, model: 'Opus 5.6', step: 'It reads.', at: at(1) }] };
  api.home.blog = { lead: 'lead-2', says: 'Nobody is at work.' };
  api.home.default = { says: 'One agent is at work.', work: [{ name: 'max', team: 'default', model: 'Opus 5.6', step: 'It looks.', at: at(1) }] };
  api.messages = [{ id: 'm1', author: 'lead', body: 'It begins.', created_at: at(9) }];
  api.economy = { now: NOW, subscriptions: [{ id: 'c1', name: 'Work', agents: ['lead', 'ada'] }], agents: [{ name: 'lead', program: 'claude-code', runs: true, worth_usd: 2 }] };
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  await page.clock.setFixedTime(NOW);
  await page.addInitScript(() => { if (location.protocol !== 'about:') localStorage.setItem('chepherd-token', 'x'); });
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const read = (page: Page) => page.locator('body').innerText();
const PLACES = {
  Home: '?project=shop#/', State: '?project=shop&more=1#/', Board: '?project=shop#/board', 'a ticket': '?project=shop#/ticket/9', Team: '?project=shop#/team/agents', 'who works now': '?project=shop#/team', 'its terminal': '#/agent/lead', 'its files': '#/agent/lead/files',
  'side by side': '#/watch/mine', 'the Team room': '?project=shop#/room', 'the conversation': '#/talk/lead',
};

for (const [size, width, height] of [['a phone', 390, 844], ['a computer', 1360, 900]] as const) {
  test(`a lead has the same name on every page of ${size}`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    for (const [name, where] of Object.entries(PLACES)) {
      await page.goto('about:blank');
      await page.goto(`${api.url}/app/${where}`);
      await expect(page.getByText(/Tech Lead/).filter({ visible: true }).first(), name).toBeVisible();
      if (name === 'State') await expect(page.getByTestId('q-who').getByRole('list')).toContainText('Tech Lead');
      if (name === 'Board') await expect(page.locator('[data-ticket="9"]')).toContainText('Tech Lead works on it');
      if (name === 'a ticket') await expect(page.getByTestId('ticket')).toContainText('The times come from the hours.');
      await expect(async () => expect(await read(page), name).not.toMatch(/(?<!@)\blead\b/)).toPass({ timeout: 4000 });
    }
    // What the others write when they want something of it: that is the only place.
    await page.goto(`${api.url}/app/#/agent/lead/about`);
    await expect(page.getByText('The others write to it as')).toBeVisible();
    await expect(page.getByText('@lead', { exact: true })).toBeVisible();
    await page.goto(`${api.url}/app/#/agent/ada/about`);
    await expect(page.getByRole('heading', { name: 'ada' }).first()).toBeVisible();
    await expect(page.getByText('The others write to it as'), 'it has one name').toHaveCount(0);
  });

  test(`a lead to whom a person gave a name has that one on every page of ${size}`, async ({ page }) => {
    api.sessions = JSON.parse(JSON.stringify(api.sessions).replaceAll('"lead"', '"Anna"'));
    for (const what of ['raci', 'board', 'sheets', 'home', 'course', 'economy', 'messages'] as const) (api as any)[what] = JSON.parse(JSON.stringify((api as any)[what]).replaceAll(/"lead"(?!:)/g, '"Anna"'));
    await page.setViewportSize({ width, height });
    for (const [name, where] of Object.entries(PLACES)) {
      await page.goto('about:blank');
      await page.goto(`${api.url}/app/${where.replace('/lead', '/Anna')}`);
      await expect(page.getByText(/\bAnna\b/).filter({ visible: true }).first(), name).toBeVisible();
      if (name === 'Team') await expect(page.locator('[data-agent="Anna"]').first(), 'what it is stands beside its name').toContainText('Tech Lead');
      if (name === 'Team') await expect(page.locator('[data-agent="Anna"] .face').first(), 'the sign has the letter of the name').toHaveText('A');
      if (name === 'the conversation') await expect(page.getByTestId('conversation').getByRole('heading', { level: 2 })).toHaveText('Anna');
    }
  });

  test(`no project is called "default" on ${size}`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    for (const where of ['#/', '#/team', '#/team/agents', '#/projects', '#/talk', '#/agent/max/about', '?project=default#/', '?project=default#/state', '?project=default#/board']) {
      await page.goto('about:blank');
      await page.goto(`${api.url}/app/${where}`);
      if (where === '#/talk') await agentsList(page); // there the list says of which project each one is
      await expect(page.getByText('Without a project').first(), where).toBeAttached();
      await expect(async () => {
        expect(await read(page), where).not.toMatch(/\bdefault\b/);
        expect(await page.title(), where).not.toContain('default');
      }).toPass({ timeout: 4000 });
    }
  });
}
