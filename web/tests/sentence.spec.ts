// One sentence under New work becomes the right thing (docs/adr/0083): a small task, a ticket, a new project or a routine. First the rules themselves,
// then the page with answers that are made up.
import { expect, test, type Page } from '@playwright/test';
import { becomes, nameIn, ticketOf, timesIn } from '../src/lib/sentence.js';
import { paleTexts } from './contrast';
import { bar, tooSmall } from './page';
import { agent, standIn, type StandIn } from './stand-in';

const WEEK = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'], WORKS = WEEK.slice(0, 5);

test.describe('the rules', () => {
  // What is said, what it becomes while all projects are in sight, and what in a project.
  const SAID: [string, string, string][] = [
    ['', '', ''],
    ['Print the allergens on the bag', '', ''],
    ['Repair the login', '', ''],
    ['Show the daily menu on the first page', '', ''],
    ['The page opens on Monday', '', ''],
    ['When a customer pays, send a mail', '', ''],
    ['What is open today?', 'task', 'task'],
    ['Which of the three prices is the best', 'task', 'task'],
    ['Is the shop ready for Friday?', 'task', 'task'],
    ['Could you compare the two contracts?', 'task', ''],
    ['Please translate the letter to the landlord', 'task', ''],
    ['Write a short letter to the landlord', 'task', ''],
    ['A website for my coffee shop, with the menu and the opening hours', 'project', ''],
    ['I want to build an app that counts my steps every day', 'project', ''],
    ['Can you make me a small game?', 'project', ''],
    ['Begin a new project for the band', 'project', 'project'],
    ['Send me the numbers of last week every Monday at 08:00', 'routine', 'routine'],
    ['Every morning: what came in over night?', 'routine', 'routine'],
    ['Look daily at 7 pm which tickets wait.', 'routine', 'routine'],
    ['Tell the lead which tickets wait, daily', 'routine', 'routine'],
  ];
  for (const [said, all, chosen] of SAID) {
    test(`"${said}" becomes ${all || 'what is usual'}, and in a project ${chosen || 'what is usual'}`, () => {
      expect([becomes(said), becomes(said, true)]).toEqual([all, chosen]);
    });
  }

  const TIMES: [string, { at: string; every: number; days: string[] }][] = [
    ['Send me the numbers every Monday at 08:00', { at: '08:00', every: 0, days: ['mon'] }],
    ['Every day at 7 pm tell me what is open', { at: '19:00', every: 0, days: WEEK }],
    ['Every Monday, Wednesday and Friday at 6:30 look at the prices', { at: '06:30', every: 0, days: ['mon', 'wed', 'fri'] }],
    ['Each Monday to Thursday at noon', { at: '12:00', every: 0, days: ['mon', 'tue', 'wed', 'thu'] }],
    ['Look on weekdays which mail came', { at: '08:00', every: 0, days: WORKS }],
    ['Look every weekend whether the shop answers', { at: '08:00', every: 0, days: ['sat', 'sun'] }],
    ['Clean the list every night', { at: '02:00', every: 0, days: WEEK }],
    ['Look at the page every hour', { at: '08:00', every: 1, days: WEEK }],
    ['Look at the page every 4 hours from 6 am', { at: '06:00', every: 4, days: WEEK }],
    ['Look at the page every 5 hours', { at: '08:00', every: 4, days: WEEK }], // a day has to begin anew with it
    ['Tell me the numbers weekly', { at: '08:00', every: 0, days: ['mon'] }],
    ['Look at the prices', { at: '08:00', every: 0, days: WORKS }], // the person said that it comes back
  ];
  for (const [said, is] of TIMES) test(`"${said}" comes ${is.every ? `every ${is.every} hours from` : 'at'} ${is.at}`, () => { expect(timesIn(said)).toEqual(is); });

  test('a routine is called by what it does, and a ticket by its beginning', () => {
    expect(nameIn('Please send me the numbers of last week every Monday at 08:00.')).toBe('Send me the numbers of last week');
    expect(nameIn('Every morning: which tickets wait for longer than two days and for whom')).toBe('Which tickets wait for longer than two days and…');
    expect(nameIn('every day')).toBe('Every day');
    expect(ticketOf('Print the allergens on the bag.')).toEqual({ title: 'Print the allergens on the bag', text: '', kind: 'story' });
    expect(ticketOf('The sum is wrong. It leaves out the tax.\nSee the bill of Monday.')).toEqual({ title: 'The sum is wrong', text: 'The sum is wrong. It leaves out the tax.\nSee the bill of Monday.', kind: 'bug' });
    expect(ticketOf('The login does not work on a phone').kind).toBe('bug');
    expect(ticketOf('Please write the text of the first page').kind).toBe('text');
    expect(ticketOf('Write a script that sorts the mail').kind).toBe('story');
    expect(ticketOf('Find out which printer is the cheapest').kind).toBe('research');
    const long = `${'Bread '.repeat(60)}and rolls`, is = ticketOf(long);
    expect(is.title.length).toBeLessThanOrEqual(101);
    expect(is.text, 'no word is lost').toBe(long);
  });
});

test.describe('on the page', () => {
  let api: StandIn, wrong: string[];
  const SHOP = { team: 'shop', repo_url: 'https://github.com/ada/shop' };
  test.beforeEach(async ({ page }) => {
    api = await standIn();
    api.itself = { state: 'idle' };
    api.claude = [{ id: 'c1', label: 'my account' }];
    api.providers = [{ id: 'github-ada', kind: 'github', repo_url: 'https://github.com', login: 'ada', display_name: 'ada at github.com', registered_at: '2026-01-01T00:00:00Z' }];
    api.sessions = [agent('cem', { ...SHOP, plan: { goal: 'Sell bread' } }), agent('ann', SHOP)];
    api.earlier = [{ account: 'github-ada', address: `${SHOP.repo_url}.git`, folder: 'shop' }];
    wrong = [];
    page.on('pageerror', (e) => wrong.push(e.message));
  });
  test.afterEach(async () => { await api.close(); expect(wrong, 'errors on the page').toEqual([]); });

  async function open(page: Page, { width = 1440, height = 900, theme = 'light', project = 'shop', hash = '#/new' } = {}) {
    await page.setViewportSize({ width, height });
    await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
    await page.goto(`${api.url}/app/?project=${project}${hash}`);
    await bar(page).waitFor({ state: 'attached' });
    const sheet = page.getByRole('dialog', { name: 'New work' });
    await expect(sheet.getByTestId('becomes')).toBeVisible();
    return { sheet, field: sheet.getByRole('textbox', { name: 'What do you want to get done?' }), as: sheet.getByTestId('as'), one: (name: string) => sheet.getByTestId('becomes').getByRole('radio', { name }) };
  }

  for (const width of [1440, 390]) {
    test(`a wish in a project is a ticket on the Board at once, and its lead has it with the number, ${width} wide`, async ({ page }) => {
      const { sheet, field, as, one } = await open(page, { width });
      await expect(one('Ticket')).toBeChecked();
      await field.fill('The sum is wrong. It leaves out the tax.');
      await expect(as).toHaveText('It is on the Board at once, as a ticket of the kind Bug.');
      await expect(sheet.getByTestId('goes-to')).toContainText('It goes to cem, the lead of shop');
      await field.press('Enter');
      await expect(page.getByTestId('message').filter({ hasText: 'The sum is wrong. It leaves out the tax.' })).toBeVisible();
      await expect(page.getByText(/^Ticket #\d+ is on the Board\.$/)).toBeVisible();
      expect(api.of.epics.asked).toEqual([['tickets', { repo: SHOP.repo_url, title: 'The sum is wrong', text: 'The sum is wrong. It leaves out the tax.', kind: 'bug' }]]);
      expect(api.sent).toMatchObject([{ body: expect.stringMatching(/^Ticket #\d+: The sum is wrong\. It leaves out the tax\.$/) }]);
      expect(api.launched).toEqual([]);
    });
  }

  test('a question is for Agenity itself: it stands in its chat, makes nothing, and the project stays', async ({ page }) => {
    const { field, as, one, sheet } = await open(page);
    await field.fill('What is open today?');
    await expect(one('Small task')).toBeChecked();
    await expect(as).toHaveText('Agenity itself does it now and answers in its chat. It belongs to no project.');
    await expect(sheet.locator('.project'), 'which project it is matters to nobody').toHaveCount(0);
    await field.press('Enter');
    await expect(page.getByTestId('message').filter({ hasText: 'What is open today?' })).toBeVisible();
    await expect(page.getByTestId('conversation')).toHaveAccessibleName(/Agenity/);
    await expect(page).toHaveURL(/project=shop/);
    expect(api.sent).toMatchObject([{ body: 'What is open today?' }]);
    expect([api.of.epics.asked, api.launched]).toEqual([[], []]);
  });

  test('a wrong guess costs one tap and loses no word, with the keyboard alone', async ({ page }) => {
    const { field, as, one, sheet } = await open(page);
    await expect(field).toBeFocused();
    await page.keyboard.type('What is open today?');
    await expect(one('Small task')).toBeChecked();
    while (!(await one('Small task').evaluate((e) => e === document.activeElement))) await page.keyboard.press('Tab');
    await page.keyboard.press('ArrowRight');
    await expect(one('Ticket')).toBeChecked();
    await expect(sheet.locator('.project')).toContainText('Project ada/shop');
    await expect(field).toHaveValue('What is open today?');
    await page.keyboard.press('ArrowRight');
    await expect(one('New project')).toBeChecked();
    await expect(sheet.locator('.project')).toContainText('A new project, what-open-today, on ada at github.com.');
    await expect(as).toHaveText('Your lead asks what it needs to know and begins. It starts more agents when the work needs them.');
    await field.pressSequentially(' And tomorrow?');
    await expect(one('New project'), 'what the person has said holds, whatever the words are').toBeChecked();
    await page.keyboard.press('Tab');
    while (!(await one('New project').evaluate((e) => e === document.activeElement))) await page.keyboard.press('Tab');
    await page.keyboard.press('ArrowLeft');
    await field.press('Enter');
    await expect(page.getByTestId('message').filter({ hasText: 'What is open today? And tomorrow?' })).toBeVisible();
    expect(api.of.epics.asked).toMatchObject([['tickets', { title: 'What is open today?', kind: 'story' }]]);
  });

  test('what comes back opens the form of a routine with its time and its words, and stays when the person goes back', async ({ page }) => {
    const { field, as, one, sheet } = await open(page);
    await field.fill('Send me the numbers of last week every Monday at 7:30');
    await expect(one('Routine')).toBeChecked();
    await expect(as).toHaveText('It comes back by itself: every Monday at 07:30. You see its form before it begins.');
    await sheet.getByRole('button', { name: 'Go on' }).click();
    const form = page.getByTestId('new-agent');
    await expect(form.getByLabel('Name')).toHaveValue('Send me the numbers of last week');
    await expect(form.getByLabel('At', { exact: true })).toHaveValue('07:30');
    await expect(form.getByRole('checkbox', { name: 'Mon' })).toBeChecked();
    await expect(form.getByRole('checkbox', { name: 'Tue' })).not.toBeChecked();
    await expect(form.getByLabel('What it does')).toHaveValue('Send me the numbers of last week every Monday at 7:30');
    await page.keyboard.press('Escape');
    await expect(form).toHaveCount(0);
    await expect(field, 'nothing is lost').toHaveValue('Send me the numbers of last week every Monday at 7:30');
    await sheet.getByRole('button', { name: 'Go on' }).click();
    await form.getByRole('button', { name: 'Create' }).click();
    await expect(page).toHaveURL(/#\/agents\/steps\/auto-/);
    await expect(sheet).toHaveCount(0);
    expect(api.of.history.told.at(-1)).toMatchObject({ team: 'shop', name: 'Send me the numbers of last week', when: { clock: { at: '07:30', days: ['mon'] } } });
    await page.goto(`${api.url}/app/?project=shop#/new`);
    await expect(field, 'it is a routine now').toHaveValue('');
  });

  test('where no ticket can be made the lead has it as a message, and the page says why', async ({ page }) => {
    api.of.epics.refuses = 'This repository has no tickets.';
    const { field } = await open(page);
    await field.fill('Print the allergens on the bag');
    await field.press('Enter');
    await expect(page.getByText('No ticket was made, and the lead has it as a message: This repository has no tickets.')).toBeVisible();
    expect(api.sent).toMatchObject([{ body: 'Print the allergens on the bag' }]);
  });

  test('what the daemon does not take is one ticket also after the second try', async ({ page }) => {
    const { field, sheet } = await open(page);
    let no = true;
    await page.route('**/api/v1/chats/cem/messages', (route) => (route.request().method() === 'POST' && no ? route.fulfill({ status: 409, json: { error: 'Not now.' } }) : route.continue()));
    await field.fill('Print the allergens on the bag');
    await field.press('Enter');
    await expect(sheet.getByRole('alert')).toHaveText('Not now.');
    no = false;
    await field.press('Enter');
    await expect(page.getByTestId('message').filter({ hasText: 'Print the allergens on the bag' })).toBeVisible();
    expect(api.of.epics.asked).toHaveLength(1);
  });

  test('only what can be done there is offered: without Agenity itself no small task, without a project no ticket and no routine', async ({ page }) => {
    api.itself = null;
    const { one, field } = await open(page);
    await expect(one('Ticket')).toBeVisible();
    await expect(one('Small task')).toHaveCount(0);
    await field.fill('What is open today?');
    await expect(one('Ticket')).toBeChecked();
    api.itself = { state: 'idle' };
    api.sessions = []; api.earlier = [];
    await page.reload();
    await expect(one('Small task')).toBeVisible();
    await expect(one('Ticket')).toHaveCount(0);
    await expect(one('Routine')).toHaveCount(0);
  });

  for (const theme of ['light', 'dark']) {
    for (const [width, height] of [[1440, 900], [390, 844]]) {
      test(`at ${width} in ${theme} each of the four has its room, can be hit and read`, async ({ page }) => {
        const { sheet, field, one } = await open(page, { width, height, theme });
        await field.fill('Print the allergens on the bag');
        for (const name of ['Small task', 'Ticket', 'New project', 'Routine']) {
          await sheet.getByTestId('becomes').getByText(name).click();
          await expect(one(name)).toBeChecked();
          await expect.poll(() => paleTexts(page, 'dialog'), 'the button may just be changing its colour').toEqual([]);
          expect(await tooSmall(sheet, 'button, a, select, summary, label')).toEqual([]);
          expect(await sheet.evaluate((e) => [...e.querySelectorAll('*')].filter((x) => x.scrollWidth > x.clientWidth + 1 && getComputedStyle(x).overflowX !== 'visible').length), 'nothing stands beside the sheet').toBe(0);
          await expect(field).toHaveValue('Print the allergens on the bag');
        }
      });
    }
  }
});
