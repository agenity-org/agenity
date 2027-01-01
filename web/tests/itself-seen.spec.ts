// Agenity itself among the agents (docs/adr/0019): a person sees it there, opens its terminal, and
// chooses the model that it answers on.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { content, inPane, restsAt, show } from './page';

let api: StandIn;
let typed: string[]; // what arrived in its terminal
let opened: string[]; // the terminals that were opened, by agent
let pageErrors: string[];

test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  typed = []; opened = []; pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.routeWebSocket(/\/attach/, (ws) => {
    const url = new URL(ws.url()), name = url.pathname.split('/').at(-2)!, run = url.searchParams.get('run');
    opened.push(name);
    ws.send(JSON.stringify({ type: 'from', run, at: 0 }));
    ws.send(Buffer.from(`I am ${name}, ${run}\r\n`));
    ws.onMessage((m) => { if (name === 'Agenity' && !String(m).includes('"resize"')) typed.push(String(m)); });
    ws.onClose(() => ws.close());
  });
  api.itself = { program: 'Claude Code', model: 'Sonnet 5.6', account: 'my plan', used: 34.4, reset: new Date(Date.now() + 3 * 86_400_000).toISOString() };
  api.itselfOptions = [
    { program: 'claude-code', model: 'claude-opus-5-6', name: 'Opus 5.6', runs: 'Claude Code', from: 'Claude subscription', untried: true },
    { program: 'claude-code', model: 'claude-sonnet-5-6', name: 'Sonnet 5.6', runs: 'Claude Code', from: 'Claude subscription', usual: true, chosen: true },
    { program: 'claude-code', model: 'claude-haiku-4-5', name: 'Haiku 4.5', runs: 'Claude Code', from: 'Claude subscription', untried: true },
    { model: 'openrouter/moonshotai/kimi-k2.6', name: 'Kimi K2.6', from: 'OpenRouter', about_usd: 0.0074, untried: true },
    { model: 'openrouter/z-ai/glm-5.2', name: 'GLM-5.2', from: 'OpenRouter', about_usd: 0.0132, untried: true },
  ];
  api.sessions = [agent('lead', { team: 'shop', role: 'orchestrator' }), agent('tester', { team: 'shop' })];
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const card = (page: Page) => page.getByTestId('agent-itself');
const work = (page: Page) => page.getByTestId('itself-work');
const pane = (page: Page, name: string) => page.locator('.leaf', { has: page.locator(`.term-pane[data-agent="${name}"]`) });
const panes = (page: Page) => page.locator('.term-pane').evaluateAll((all) => all.map((e) => (e as HTMLElement).dataset.agent));
const line = (page: Page) => page.getByRole('textbox', { name: 'Write to Agenity' });
const question = (page: Page) => page.getByRole('dialog', { name: 'On which model does Agenity answer?' });
async function open(page: Page) {
  await page.goto(api.url + '/app/#agents');
  await expect(card(page)).toBeVisible();
}

test('Agenity itself is the first of the agents, with what a person can do with it', async ({ page }, info) => {
  await open(page);
  await expect(card(page)).toContainText('Claude Code · Sonnet 5.6 · on my plan');
  await expect(card(page)).toContainText('Ready · 34% used');
  const first = (await page.locator('.srow').first().boundingBox())!;
  expect((await card(page).boundingBox())!.y, 'it stands above them').toBeLessThan(first.y);
  await expect(page.locator('.srow', { hasText: 'Agenity' }), 'it belongs to no team').toHaveCount(0);
  await expect(page.locator('.sess-count')).toContainText('2 live');

  api.itself = { ...api.itself, state: 'works' };
  await expect(card(page)).toContainText('It answers at the moment');
  await page.getByRole('button', { name: 'More for Agenity', exact: true }).click();
  await expect(page.getByRole('menuitem')).toHaveText(['Open the terminal', 'Open the chat', 'Change the model', 'Start again']);
  await page.screenshot({ path: info.outputPath('itself-menu.png') });
  await page.keyboard.press('Escape');
  await card(page).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Start again' }).click();
  await expect(page.getByText('Agenity is restarted.')).toBeVisible();
  expect(api.calls.filter((c) => c.includes('/sessions/Agenity'))).toEqual(['POST /api/v1/sessions/Agenity/restart']);
  await card(page).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Open the chat' }).click();
  await expect(page.getByRole('heading', { name: 'Agenity', exact: true })).toBeVisible();
  await show(page, 'Terminals');
  await page.locator('[data-testid="agent-tile"][data-agent="Agenity"]').getByRole('link').click();
  await expect(work(page)).toContainText('I am Agenity');
});

test('a click shows its screen, and what a person types there goes to it as their word', async ({ page }, info) => {
  await page.setViewportSize({ width: 1920, height: 1080 }); // room for three that one can read
  await open(page);
  await expect.poll(() => panes(page)).toEqual(['lead', 'tester']);
  await card(page).click();
  await expect(work(page)).toContainText('I am Agenity, Agenity-1');
  await expect(work(page)).toContainText('Claude Code · Sonnet 5.6 · on my plan');
  await expect(work(page)).not.toContainText('not tried');
  await expect.poll(() => panes(page), 'the others keep their panes').toEqual(['Agenity', 'lead', 'tester']);
  await expect(page.getByTestId('itself-details')).toContainText(/34% used, fresh again \w+/);
  await page.screenshot({ path: info.outputPath('itself-terminal.png') });

  await work(page).locator('.xterm-screen').click();
  await page.keyboard.type('How far is the shop?');
  await expect(line(page)).toBeFocused();
  await expect(line(page)).toHaveValue('How far is the shop?');
  await page.keyboard.press('Enter');
  await expect.poll(() => api.messages.at(-1)).toMatchObject({ author: 'operator', body: 'How far is the shop?', delivered: ['Agenity'] });
  await expect(line(page)).toHaveValue('');
  // Pasted, or with a key that is no letter: nothing arrives in the terminal.
  await work(page).locator('.xterm-screen').click();
  await page.keyboard.press('Control+c');
  await page.keyboard.press('Enter');
  await page.locator('.term-pane[data-agent="Agenity"] .xterm-helper-textarea').evaluate((e) => {
    const data = new DataTransfer();
    data.setData('text/plain', 'pasted');
    e.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
  });
  expect(typed).toEqual([]);
  expect(await paleTexts(page, '.workspace, main'), 'texts that are hard to read').toEqual([]);

  // A new agent still gets its pane by itself, and the pane of Agenity can be closed.
  api.sessions = [...api.sessions, agent('reviewer', { team: 'shop' })];
  await expect.poll(() => panes(page)).toEqual(['Agenity', 'lead', 'tester', 'reviewer']);
  await page.reload();
  await expect.poll(() => panes(page), 'also after a reload').toEqual(['Agenity', 'lead', 'tester', 'reviewer']);
  await inPane(pane(page, 'Agenity'), 'Close pane');
  await expect.poll(() => panes(page)).toEqual(['lead', 'tester', 'reviewer']);
  api.sessions = [...api.sessions, agent('writer', { team: 'shop', created_at: '2026-01-01T00:01:00Z' })];
  await expect.poll(() => panes(page)).toEqual(['lead', 'tester', 'reviewer', 'writer']);
});

test('it can be chosen in a terminal like every agent', async ({ page }) => {
  await open(page);
  await show(page, 'Terminal');
  await pane(page, 'tester').locator('.agent-pill').click();
  const list = page.getByRole('menu', { name: /^Choose which agent this/ });
  await expect(list.getByRole('menuitemcheckbox').first()).toContainText('Agenity');
  await list.getByRole('menuitemcheckbox', { name: /Agenity/ }).click();
  await expect(work(page)).toContainText('I am Agenity');
  await expect.poll(() => panes(page)).toEqual(['lead', 'Agenity']);
  await show(page, 'Changes'); // it changes no files
  await page.locator('.agent-pill').click();
  await expect(list).toContainText('lead');
  await expect(list).not.toContainText('Agenity');
});

test('the model is chosen from what is connected, and says what an answer costs', async ({ page }, info) => {
  await open(page);
  await card(page).click();
  await work(page).getByRole('button', { name: 'Change the model' }).click();
  await expect(question(page).getByRole('group', { name: 'On your Claude subscription, with Claude Code' }).getByRole('radio')).toHaveCount(3);
  const perUse = question(page).getByRole('group', { name: 'Models that cost per use' });
  await expect(perUse.getByRole('radio')).toHaveCount(2);
  await expect(perUse).toContainText('OpenRouter · about $0.007 an answer · not tried yet for this');
  await expect(question(page).getByRole('radio', { name: 'Opus 5.6 not tried yet for this' })).toBeEnabled();
  await expect(question(page).getByRole('radio', { name: 'Sonnet 5.6 the usual one', exact: true })).toHaveCount(1);
  await expect(question(page)).toContainText('“Not tried yet” means: we have not tested how well this model passes on what you say. You can use it.');
  await expect(question(page).getByRole('radio', { name: /Sonnet/ })).toBeChecked();
  await expect(question(page)).toContainText('The choice counts from your next message on.');
  await expect(question(page)).not.toContainText(/API key/i);
  await page.screenshot({ path: info.outputPath('itself-model.png') });
  expect(await paleTexts(page, 'dialog'), 'texts that are hard to read').toEqual([]);

  await page.keyboard.press('Escape');
  await expect(question(page)).toHaveCount(0);
  expect(api.itselfChosen).toEqual([]);

  await work(page).getByRole('button', { name: 'Change the model' }).click();
  api.itselfNo = 'Agenity cannot answer on this model now. Choose another one.';
  await question(page).getByRole('radio', { name: /Opus 5.6/ }).check();
  await question(page).getByRole('button', { name: 'Use this model' }).click();
  await expect(question(page).getByRole('alert')).toHaveText(api.itselfNo);
  api.itselfNo = '';
  await question(page).getByRole('button', { name: 'Use this model' }).click();
  await expect(question(page)).toHaveCount(0);
  await expect(page.getByText('Agenity answers on Opus 5.6 from your next message on.')).toBeVisible();
  expect(api.itselfChosen.at(-1)).toEqual({ program: 'claude-code', model: 'claude-opus-5-6' });
  await expect(card(page)).toContainText('Claude Code · Opus 5.6 · on my plan');
  await expect(work(page)).toContainText('Claude Code · Opus 5.6 · on my plan · not tried yet for this');
  await expect(page.getByTestId('itself-details')).toContainText('not tried yet for this');
});

test('from Claude to GPT and to Kimi: each subscription brings its program', async ({ page }, info) => {
  api.itselfOptions.splice(3, 0,
    { program: 'codex', model: 'gpt-6.3-astra', name: 'GPT-6.3 Astra', runs: 'Codex', from: 'ChatGPT subscription', account: 'bob@example.org', untried: true },
    { program: 'opencode', model: 'glm-plan/glm-5.4', name: 'GLM-5.4', runs: 'OpenCode', from: 'GLM Coding Plan', untried: true },
    { program: 'opencode', model: 'kimi-plan/k3.1-pro', name: 'Kimi K3.1 Pro', runs: 'OpenCode', from: 'Kimi Code', account: 'my Kimi', untried: true });
  await open(page);
  await card(page).click();
  const to = async (group: string, name: string) => {
    await work(page).getByRole('button', { name: 'Change the model' }).click();
    await question(page).getByRole('group', { name: group }).getByRole('radio', { name }).check();
    if (name === 'GPT-6.3 Astra') await page.screenshot({ path: info.outputPath('itself-programs.png') });
    await question(page).getByRole('button', { name: 'Use this model' }).click();
    await expect(page.getByText(`Agenity answers on ${name} from your next message on.`)).toBeVisible();
  };
  await to('On your ChatGPT subscription, with Codex', 'GPT-6.3 Astra');
  await expect(card(page)).toContainText('Codex · GPT-6.3 Astra · on bob@example.org');
  await to('On your Kimi Code, with OpenCode', 'Kimi K3.1 Pro');
  await expect(work(page)).toContainText('OpenCode · Kimi K3.1 Pro · on my Kimi · not tried yet for this');
  await page.screenshot({ path: info.outputPath('itself-on-kimi.png') });
  expect(api.itselfChosen).toEqual([{ program: 'codex', model: 'gpt-6.3-astra' }, { program: 'opencode', model: 'kimi-plan/k3.1-pro' }]);
  await work(page).getByRole('button', { name: 'Change the model' }).click();
  await expect(question(page).getByRole('radio')).toHaveCount(8);
  await expect(question(page)).toContainText('To have more to choose from, connect another subscription under your picture, or a source of models that cost per use under Connectors.');
  await page.setViewportSize({ width: 390, height: 844 });
  const box = await restsAt(question(page));
  expect(box.x >= 0 && box.x + box.width <= 390 && box.y + box.height <= 844, 'it fits the screen of a phone').toBe(true);
  await page.screenshot({ path: info.outputPath('itself-programs-phone.png') });
});

test('on a model that costs per use there is no program: what it does stands there as text', async ({ page }, info) => {
  await open(page);
  await card(page).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Change the model' }).click();
  await question(page).getByRole('radio', { name: /Kimi K2.6/ }).check();
  const at = new Date().toISOString();
  api.itselfSteps = [
    { at, kind: 'on', text: 'Kimi K2.6 of OpenRouter' },
    { at, kind: 'hears', text: '[the person, in the chat] How far is the shop?' },
    { at, kind: 'uses', text: 'work {}' },
    { at, kind: 'gets', text: 'shop: lead, works; dev, works' },
    { at, kind: 'says', text: 'The shop is half done.' },
  ];
  await question(page).getByRole('button', { name: 'Use this model' }).click();
  await expect.poll(() => api.itselfChosen).toEqual([{ model: 'openrouter/moonshotai/kimi-k2.6' }]);
  await card(page).click();
  const log = page.getByRole('log', { name: 'What Agenity does' });
  await expect(log).toContainText('It saysThe shop is half done.');
  await expect(log).toContainText('It useswork {}');
  await expect(work(page).locator('.xterm')).toHaveCount(0);
  expect(opened, 'no terminal is asked for').not.toContain('Agenity');
  await page.screenshot({ path: info.outputPath('itself-steps.png') });
  api.itselfSteps = [...api.itselfSteps, { at: new Date(Date.now() + 1000).toISOString(), kind: 'fails', text: 'OpenRouter does not answer' }];
  await expect(log).toContainText('OpenRouter does not answer');
  await line(page).fill('And now?');
  await line(page).press('Enter');
  await expect.poll(() => api.messages.at(-1)).toMatchObject({ body: 'And now?', delivered: ['Agenity'] });
  await page.getByRole('button', { name: 'More for Agenity', exact: true }).click();
  await expect(page.getByRole('menuitem', { name: 'Start again' }), 'there is no program').toBeDisabled();
});

test('without any other agent its terminal is one click away too, and so is the way back', async ({ page }) => {
  api.sessions = [];
  await page.goto(api.url + '/app/#/agents/list');
  await expect(card(page)).toBeVisible();
  await expect(content(page).getByRole('button', { name: 'New work' })).toBeVisible();
  await card(page).getByRole('link').first().click();
  await expect(work(page)).toContainText('I am Agenity');
  await page.goBack();
  await expect(work(page)).toHaveCount(0);
  await expect(content(page).getByRole('heading', { name: 'There is no project yet' })).toBeVisible();
  // When it is not here any more, nobody looks for it.
  api.itself = null;
  await expect(card(page)).toHaveCount(0);
});

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  test('it has a tab, and its menu and the choice of the model fit the screen', async ({ page }, info) => {
    await open(page);
    await page.screenshot({ path: info.outputPath('itself-agents-phone.png') });
    await card(page).tap();
    await expect(page.getByTestId('phone-tabs').getByRole('tab', { name: 'Agenity' })).toHaveAttribute('aria-selected', 'true');
    await expect(work(page)).toContainText('I am Agenity');
    const small = await page.locator('button:visible, input:visible').evaluateAll((all) => all
      .map((e) => ({ of: e.getAttribute('aria-label') || e.textContent!.trim(), ...e.getBoundingClientRect().toJSON() }))
      .filter((b) => b.width < 40 || b.height < 40).map((b) => `${b.of} ${Math.round(b.width)}x${Math.round(b.height)}`));
    expect(small).toEqual([]);
    await page.screenshot({ path: info.outputPath('itself-terminal-phone.png') });
    await work(page).getByRole('button', { name: 'Change the model' }).tap();
    await expect(question(page).getByRole('radio')).toHaveCount(5);
    const box = await restsAt(question(page));
    expect(box.x).toBeGreaterThanOrEqual(0);
    expect(box.x + box.width).toBeLessThanOrEqual(390);
    expect(box.y + box.height).toBeLessThanOrEqual(844);
    await page.screenshot({ path: info.outputPath('itself-model-phone.png') });
    await question(page).getByRole('button', { name: 'Cancel' }).tap();
    expect(await page.evaluate(() => document.documentElement.scrollWidth), 'nothing stands out of the screen').toBeLessThanOrEqual(390);
  });
});
