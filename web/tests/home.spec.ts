// The first page, and the way of each kind of message to the person (docs/adr/0031). In a real browser
// with a stand-in for the daemon, on a computer and on a phone.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';

let api: StandIn;
let pageErrors: string[];
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
const SCREENS = { computer: { width: 1280, height: 860 }, phone: { width: 390, height: 780 } };

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop', plan: { goal: 'x' } }), agent('bob', { team: 'shop' })];
  api.home.shop = {
    says: '24 of 32 points are proven, and one agent is at work.', lead: 'ann', proven: 24, of: 32,
    work: [{ name: 'bob', team: 'shop', model: 'Kimi K3.1 Pro', ticket: { number: 12, title: 'The order page', url: 'https://git.example.org/ada/shop/issues/12' }, step: 'The page is there, and I check it on a small phone.', at: ago(4) }],
    waited: [{ day: '2026-12-30', asked: 2, hours: 3 }, { day: '2026-12-31', asked: 1, hours: 0.5 }],
  };
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const open = (page: Page, path = '/app/') => page.goto(api.url + path);
const home = (page: Page) => page.getByTestId('home');
const tab = (page: Page, name: string) => page.getByRole('tablist', { name: 'Views' }).getByRole('tab', { name });
const cards = (page: Page) => home(page).getByTestId('question');
const number = (page: Page) => tab(page, 'Home').getByLabel(/waits? for you/);
const fits = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth), 'nothing stands out of the screen').toBeLessThanOrEqual(page.viewportSize()!.width);
const asks = () => api.tells('ann', 'question', 'Which bank account gets the payments?', { why: 'The contract with the bank is yours.', meanwhile: 'All but the payment goes on.', choices: ['The one of the shop', 'A new one'], at: ago(20) });

for (const [screen, size] of Object.entries(SCREENS)) {
  test.describe(screen, () => {
    test.use({ viewport: size });

    for (const theme of ['light', 'dark']) {
      test(`the first page says how it stands and what waits, ${theme}`, async ({ page }, info) => {
        await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('ws-theme', t); }, theme);
        asks();
        api.tells('bob', 'look', 'The new drawing of the order page.', { ticket: 12 });
        api.tells('ann', 'decision', 'Prices are shown with tax.', { at: ago(90) });
        const done = api.tells('ann', 'finished', 'The menu is online.', { at: ago(60) });
        api.home.shop.news = [
          { id: 'msg-3', kind: 'decision', team: 'shop', by: 'ann', text: 'Prices are shown with tax.', at: ago(90) },
          { id: done.id, kind: 'finished', team: 'shop', by: 'ann', text: 'The menu is online.', at: done.at, ticket: { number: 11, title: 'Menu', url: 'https://git.example.org/ada/shop/issues/11' } },
          { id: 'ticket 9 shop', kind: 'ticket', team: 'shop', text: 'The list of cakes', at: ago(200), ticket: { number: 9, title: 'The list of cakes', url: 'https://git.example.org/ada/shop/issues/9' } },
        ];
        await open(page);
        await expect(tab(page, 'Home')).toHaveAttribute('aria-selected', 'true');
        await expect(page.getByTestId('home-says')).toHaveText('24 of 32 points are proven, and one agent is at work.');
        await expect(home(page).getByRole('img', { name: '75 percent of the points are proven' })).toBeVisible();
        await expect(page.getByTestId('home-number-you')).toHaveText('1 for you');
        await expect(page.getByTestId('home-number-work')).toHaveText('1 at work');
        await expect(page.getByTestId('home-number-look')).toHaveText('1 to look at');
        await expect(cards(page)).toBeInViewport(); // the first thing under the sentence, also on a phone
        await expect(cards(page)).toContainText('Tech Lead · 20 minutes ago');
        await expect(cards(page).getByRole('heading')).toHaveText('Which bank account gets the payments?');
        await expect(cards(page)).toContainText('The contract with the bank is yours.');
        await expect(cards(page)).toContainText('Until then: All but the payment goes on.');
        await expect(cards(page).getByRole('button')).toHaveText(['The one of the shop', 'A new one', 'Something else …', 'You decide']);
        await expect(page.getByTestId('home-waited')).toHaveText('In the last 2 days you were asked 3 times, and that waited 3.5 hours in all.');
        const works = page.getByTestId('home-works');
        await expect(works).toContainText('bob Kimi K3.1 Pro');
        await expect(works).toContainText('#12 The order page');
        await expect(works).toContainText('The page is there, and I check it on a small phone.');
        await expect(page.getByTestId('home-news')).toHaveText([/^Decided: Prices are shown with tax\..*Take back/s, /^Finished: The menu is online\..*#11/s, /^Done: The list of cakes.*#9/s]);
        await expect.poll(() => api.visits).toEqual(['shop']);
        // The number is on Home only, and it counts nothing else.
        await expect(number(page)).toHaveText('1');
        await expect(tab(page, 'Chat').getByLabel('Something new')).toBeVisible();
        await expect(page.getByRole('tablist', { name: 'Views' })).not.toContainText(/[2-9]/);
        await expect(page).toHaveTitle(/^\(1\) Agenity/);
        await fits(page);
        for (const b of await cards(page).getByRole('button').all()) expect((await b.boundingBox())!.height).toBeGreaterThanOrEqual(44);
        expect(await paleTexts(page, '[data-testid="home"]'), 'texts that are hard to read').toEqual([]);
        await page.screenshot({ path: info.outputPath(`home-${screen}-${theme}.png`) });
        await home(page).evaluate((e) => e.scrollTo(0, e.scrollHeight));
        await page.screenshot({ path: info.outputPath(`home-${screen}-${theme}-below.png`) });
      });
    }

    test('question: one tap answers it, and it goes away everywhere', async ({ page, context }) => {
      asks();
      await open(page);
      const other = await context.newPage(); // another device of theirs
      await other.goto(api.url + '/app/');
      await expect(number(other)).toHaveText('1');
      await cards(page).getByRole('button', { name: 'The one of the shop' }).click();
      await expect(home(page)).toContainText('Nothing waits for you. The team goes on.');
      await expect(number(page)).toHaveCount(0);
      await expect(number(other)).toHaveCount(0);
      await expect(other.getByTestId('home')).toContainText('Nothing waits for you.');
      await expect(page).toHaveTitle(/^Agenity/);
      expect(api.sent).toMatchObject([{ text: 'The one of the shop' }]);
      expect(typeof api.sent[0].zone).toBe('number');
      await other.close();
    });

    test('question: with own words, and what did not go out can be tried again', async ({ page }) => {
      asks();
      await open(page);
      await cards(page).getByRole('button', { name: 'Something else …' }).click();
      const field = cards(page).getByLabel('Your answer');
      await expect(field).toBeFocused();
      api.forYouNo = 'The answer could not be kept. The log says why.';
      await field.fill('That of my wife.');
      await field.press('Enter');
      await expect(cards(page).getByRole('alert')).toHaveText(api.forYouNo);
      await expect(field).toHaveValue('That of my wife.');
      await fits(page);
      api.forYouNo = '';
      await cards(page).getByRole('button', { name: 'Send' }).click();
      await expect(cards(page)).toHaveCount(0);
      expect(api.sent).toMatchObject([{ text: 'That of my wife.' }]);
    });

    test('question: somebody else was faster', async ({ page }) => {
      const q = asks();
      await open(page);
      await expect(cards(page)).toBeVisible();
      Object.assign(q, { ended: ago(0), how: 'answered', said: 'A new one' }); // this page has not heard it yet
      await cards(page).getByRole('button', { name: 'You decide' }).click();
      await expect(cards(page).getByRole('alert').or(home(page).getByText('Nothing waits for you.'))).toBeVisible();
      await expect(home(page)).toContainText('Nothing waits for you.');
      expect(api.sent).toEqual([]);
    });

    test('question: it stands in the chat too, and an answer there says what it is about', async ({ page }, info) => {
      const q = asks();
      await page.addInitScript(() => { localStorage.setItem('ws-chat', 'ann'); sessionStorage.setItem('ws-chat', '1'); });
      await open(page, '/app/#chat');
      const talk = page.getByTestId('conversation'), box = page.getByTestId('chat-box'), says = page.getByTestId('chat-answers');
      await expect(talk).toContainText('A question for you');
      await expect(talk.getByTestId('question')).toContainText('The contract with the bank is yours.');
      await expect(talk.getByTestId('question').getByRole('button')).toHaveText(['The one of the shop', 'A new one', 'Something else …', 'You decide']);
      await expect(says).toHaveCount(0);
      await box.fill('Is there another one?'); // they ask back
      await expect(says).toHaveText(/Does it answer a question\?/);
      await box.fill('The blue one');
      await expect(says).toContainText('Answers: Which bank account gets the payments?');
      await fits(page);
      await page.screenshot({ path: info.outputPath(`question-chat-${screen}.png`) });
      await says.getByRole('button', { name: 'It does not answer this' }).click();
      await page.getByTestId('chat-send').click();
      await expect(talk).toContainText('The blue one');
      await expect(number(page)).toHaveText('1'); // it was about something else
      await box.fill('That of the shop, please.');
      await page.getByTestId('chat-send').click();
      await expect(number(page)).toHaveCount(0);
      await expect(talk.getByTestId('question')).toHaveCount(0);
      expect(api.sent).toMatchObject([{ body: 'The blue one', answers: [] }, { body: 'That of the shop, please.', answers: [q.id] }]);
      // It does not stand right under the question, so it says to which one it belongs.
      await expect(page.getByTestId('message').last().getByRole('button', { name: 'Which bank account gets the payments?' })).toBeVisible();
    });

    test('question: nobody needs the answer any more, and it says why', async ({ page }) => {
      const q = asks();
      await page.addInitScript(() => { localStorage.setItem('ws-chat', 'ann'); sessionStorage.setItem('ws-chat', '1'); });
      await open(page, '/app/#chat');
      await expect(number(page)).toHaveText('1');
      const said = 'Ticket #12 is closed, so nobody needs the answer any more.';
      Object.assign(q, { ended: ago(0), how: 'closed', said });
      api.home.shop.news = [{ id: q.id, kind: 'question', team: 'shop', by: 'ann', text: q.text, said, at: ago(0), how: 'closed' }];
      api.news();
      await expect(number(page)).toHaveCount(0);
      await expect(page.getByTestId('conversation')).toContainText(said);
      await tab(page, 'Home').click();
      await expect(page.getByTestId('home-news')).toContainText('Needs no answer any more: Which bank account gets the payments?');
      await expect(page.getByTestId('home-news')).toContainText(said);
    });

    test('answer: whoever asks somebody at work reads at once what is known, and the answer comes under the same question', async ({ page }, info) => {
      api.messages = [
        { id: 'q1', author: 'operator', body: 'How far is the order page?', created_at: ago(3), delivered: ['ann'] },
        { id: 'q2', author: 'operator', body: 'And who pays?', created_at: ago(2), delivered: ['ann'] },
      ];
      await page.addInitScript(() => localStorage.setItem('ws-chat', 'ann'));
      await open(page, '/app/#chat');
      if (screen === 'phone') await page.getByTestId('chat-row').first().click();
      const asked = page.getByTestId('message').filter({ hasText: 'How far is the order page?' }).first();
      await expect(asked).toBeVisible();
      await expect(page.getByTestId('at-once')).toHaveCount(0);
      api.messages[0].at_once = { text: 'The order page, #12, is in work, and its tests run.', by: 'Agenity', at: ago(0) };
      api.messages[1].at_once = { text: 'Your Tech Lead is in the middle of a step and answers when this step is over.', at: ago(0) };
      api.news();
      const first = asked.getByTestId('at-once');
      await expect(first).toContainText('Agenity, for now');
      await expect(first).toContainText('The order page, #12, is in work, and its tests run.');
      await expect(first).toContainText('Tech Lead answers here when its step is over.');
      await expect(number(page)).toHaveCount(0);
      const plain = page.getByTestId('at-once').nth(1);
      await expect(plain.getByText('when its step is over'), 'it says that itself').toHaveCount(0);
      await fits(page);
      expect(await paleTexts(page, '[data-testid="conversation"]'), 'texts that are hard to read').toEqual([]);
      await page.screenshot({ path: info.outputPath(`at-once-${screen}.png`) });

      api.messages.push({ id: 'm3', author: 'ann', body: 'It is done.', created_at: ago(0), answers: 'q1' });
      api.news();
      const last = page.getByTestId('message').last();
      await expect(last).toContainText('It is done.');
      await expect(last.getByRole('button', { name: 'How far is the order page?' })).toBeVisible();
      await expect(first).toContainText('Agenity, for now');
      await expect(first, 'it has answered').not.toContainText('when its step is over');
    });

    test('answer: it raises no number, and stands under what they asked', async ({ page }, info) => {
      api.messages = [
        { id: 'q1', author: 'operator', body: 'When is it ready?', created_at: ago(30), delivered: ['ann'] },
        { id: 'm2', author: 'ann', body: 'I look at it.', created_at: ago(28) },
        { id: 'q3', author: 'operator', body: 'And the menu?', created_at: ago(20), delivered: ['ann'] },
      ];
      await page.addInitScript(() => localStorage.setItem('ws-chat', 'ann'));
      await open(page);
      await expect(home(page)).toBeVisible();
      Object.assign(api.tells('ann', 'answer', 'On Friday, when nothing comes between.'), { ended: ago(0) });
      api.messages.at(-1).answers = 'q1';
      api.news();
      await expect(tab(page, 'Chat').getByLabel('Something new')).toBeVisible();
      await expect(number(page)).toHaveCount(0);
      await tab(page, 'Chat').click();
      if (screen === 'phone') await page.getByTestId('chat-row').first().click();
      const last = page.getByTestId('message').last();
      await expect(last).toContainText('On Friday, when nothing comes between.');
      await last.getByRole('button', { name: 'When is it ready?' }).click();
      await expect(page.getByTestId('message').first()).toBeInViewport();
      await fits(page);
      await page.screenshot({ path: info.outputPath(`answer-${screen}.png`) });
    });

    test('decision: a line, no number, and they can take it back', async ({ page }) => {
      const d = api.tells('ann', 'decision', 'Prices are shown with tax.', { at: ago(5) });
      api.home.shop.news = [{ id: d.id, kind: 'decision', team: 'shop', by: 'ann', text: d.text, at: d.at }];
      await open(page);
      const line = page.getByTestId('home-news');
      await expect(line).toContainText('Decided: Prices are shown with tax.');
      await expect(number(page)).toHaveCount(0);
      await expect(tab(page, 'Chat').getByLabel('Something new')).toHaveCount(0); // nobody has to read it
      await line.getByRole('button', { name: 'Take back' }).click();
      await expect(line).toContainText('Taken back.');
      expect(d).toMatchObject({ how: 'taken back' });
      await line.getByRole('button', { name: 'Tech Lead' }).click();
      await expect(page.getByTestId('conversation')).toContainText('Decided for you');
      await expect(page.getByTestId('conversation')).toContainText('You have taken this back.');
    });

    test('decision: an older one can be taken back too', async ({ page }) => {
      const d = api.tells('ann', 'decision', 'The shop has no sign-in.', { at: ago(60 * 24 * 3) });
      await open(page);
      await expect(home(page)).toContainText('Nothing has changed.');
      await home(page).getByText('Decided for you before that: 1').click();
      await home(page).getByRole('button', { name: 'Take back' }).click();
      await expect.poll(() => d).toMatchObject({ how: 'taken back' });
    });

    test('look: a number of its own that is not red', async ({ page }) => {
      api.tells('bob', 'look', 'The new drawing of the order page.');
      await open(page);
      await expect(page.getByTestId('home-number-look')).toHaveText('1 to look at');
      await expect(page.getByTestId('look')).toContainText('The new drawing of the order page.');
      await expect(number(page)).toHaveCount(0);
      const red = await page.getByTestId('home-number-you').locator('b').evaluate((e) => getComputedStyle(e).color);
      expect(await page.getByTestId('home-number-look').locator('b').evaluate((e) => getComputedStyle(e).color)).toBe(red); // nothing is red here
    });

    test('finished, problem and progress: they raise nothing', async ({ page }) => {
      const done = api.tells('ann', 'finished', 'The menu is online.'), no = api.tells('ann', 'problem', 'The check of the form failed twice.');
      api.home.shop.news = [{ ...no, by: 'ann' }, { ...done, by: 'ann' }];
      await open(page);
      await expect(page.getByTestId('home-news')).toHaveText([/^A problem: The check/, /^Finished: The menu/]);
      await expect(number(page)).toHaveCount(0);
      await expect(tab(page, 'Chat').getByLabel('Something new')).toHaveCount(0);
      await expect(page.getByTestId('home-number-you')).toHaveText('0 for you');
    });

    test('a message without a kind stands in the chat and raises no number', async ({ page }) => {
      await open(page);
      await expect(home(page)).toBeVisible();
      api.messages.push({ id: 'k1', author: 'ann', body: 'Thanks, it goes on.', created_at: ago(0) });
      api.news();
      await expect(tab(page, 'Chat').getByLabel('Something new')).toBeVisible();
      await expect(number(page)).toHaveCount(0);
    });

    test('several projects have one page above them, with the same three numbers', async ({ page }, info) => {
      api.sessions.push(agent('cem', { team: 'blog', plan: { goal: 'y' } }));
      Object.assign(api.home, {
        '': { says: 'One agent is at work in your 2 projects, and 2 questions wait for you.' },
        blog: { lead: 'cem', says: 'There is no ticket yet, and nobody is at work: one question waits for you.' },
      });
      asks();
      api.tells('cem', 'question', 'Who may write in the blog?', { why: 'These are people that you know.' });
      await open(page);
      await expect(page.getByTestId('home-says')).toHaveText('One agent is at work in your 2 projects, and 2 questions wait for you.');
      await expect(page.getByTestId('home-number-you')).toHaveText('2 for you');
      await expect(cards(page)).toHaveCount(2);
      await expect(cards(page).last()).toContainText('Tech Lead · blog');
      await expect(cards(page).last().getByRole('button')).toHaveText(['Answer …', 'You decide']);
      await expect(page.getByTestId('home-project')).toHaveCount(2);
      await fits(page);
      await page.screenshot({ path: info.outputPath(`home-all-${screen}.png`), fullPage: true });
      await page.getByTestId('home-project').filter({ hasText: 'blog' }).click();
      await expect(home(page).getByRole('heading', { level: 1 })).toHaveText('blog');
      await expect(cards(page)).toHaveCount(1);
      await expect(number(page)).toHaveText('2'); // it is that of all projects
      await page.reload();
      await expect(home(page).getByRole('heading', { level: 1 })).toHaveText('blog');
      await home(page).getByLabel('Project').selectOption('All projects');
      await expect(cards(page)).toHaveCount(2);
    });

    test('while there is no project the page begins in the Chat with Agenity', async ({ page }) => {
      api.sessions = [];
      api.itself = {};
      await open(page);
      await expect(tab(page, 'Chat')).toHaveAttribute('aria-selected', 'true');
      if (screen === 'computer') await expect(page.getByRole('heading', { name: 'What shall we do?' })).toBeVisible();
      await tab(page, 'Home').click();
      await expect(home(page)).toContainText('There is no project yet.');
      await home(page).getByRole('button', { name: 'Say what you want to get done' }).click();
      await expect(page.getByRole('heading', { name: 'What shall we do?' })).toBeVisible();
    });
  });
}

test('the first page says when it cannot be read, and is there again by itself', async ({ page }) => {
  asks();
  let down = true;
  await page.route('**/api/v1/home*', (r) => (down ? r.abort() : r.fallback()));
  await open(page);
  await expect(home(page).getByRole('status')).toContainText(/answer/i);
  await home(page).getByRole('button', { name: 'Try again' }).click();
  await expect(home(page).getByRole('status')).toContainText(/answer/i);
  down = false;
  api.news();
  await expect(cards(page)).toHaveCount(1);
  // What was there stays when the next answer does not come.
  down = true;
  api.news();
  await expect(home(page).getByRole('status')).toContainText(/answer/i);
  await expect(cards(page)).toHaveCount(1);
});

test('the first page waits for a slow daemon, and says that', async ({ page }) => {
  asks();
  await page.route('**/api/v1/home', async (r) => { await new Promise((done) => setTimeout(done, 5000)); await r.fallback(); });
  await open(page);
  await expect(home(page).getByRole('status')).toHaveText('Loading …');
  await expect(cards(page)).toHaveCount(1, { timeout: 10_000 });
  await expect(home(page).getByRole('status')).toHaveCount(0);
});

test('a Git server that is silent, guessed points and a project without a ticket are said', async ({ page }) => {
  Object.assign(api.home.shop, { tickets: 'old', tickets_read: ago(12), guessed: 6 });
  await open(page);
  await expect(page.getByTestId('home-old')).toHaveText('The Git server does not answer. The tickets are as they were 12 minutes ago.');
  await expect(home(page)).toContainText('6 points are a guess: their tickets have no size yet.');
  api.home.shop = { says: 'There is no ticket yet, and nobody is at work now.', lead: 'ann' };
  api.news();
  await expect(page.getByTestId('home-says')).toHaveText('There is no ticket yet, and nobody is at work now.');
  await expect(home(page).getByRole('img', { name: /percent/ })).toHaveCount(0);
  await expect(home(page)).toContainText('Nobody is at work now.');
});

// Whoever shows the page of a moment that is over gives it that moment. It is all to read, and none to press.
test('a moment that is over shows what was then, and nothing can be answered there', async ({ page }) => {
  const q = asks();
  Object.assign(q, { ended: ago(0), how: 'answered', said: 'A new one' });
  api.home.shop = { ...api.home.shop, past: true, now: ago(60 * 26), says: '5 of 32 points were proven, 1 ticket was in work, and 1 question waited for you.', proven: 5,
    questions: [{ ...q, ended: undefined, at: ago(60 * 27) }], for_you: 1, work: [{ name: 'bob', team: 'shop', ticket: { number: 9, title: 'The list of cakes' }, since: ago(60 * 28) }],
    news: [{ id: 'x', kind: 'decision', team: 'shop', by: 'ann', text: 'Prices are shown with tax.', at: ago(60 * 27) }] };
  await open(page);
  await expect(home(page)).toContainText('How it was: ');
  await expect(home(page).getByRole('heading', { level: 2 })).toHaveText([/Waited for you then\s*1/, 'In work then', 'What was new then']);
  await expect(cards(page)).toContainText('The contract with the bank is yours.');
  await expect(cards(page).getByRole('button')).toHaveCount(0);
  await expect(page.getByTestId('home-works')).toContainText('#9 The list of cakes');
  await expect(page.getByTestId('home-works')).toContainText('since');
  await expect(home(page).getByRole('button', { name: 'Take back' })).toHaveCount(0);
  await expect(number(page)).toHaveCount(0); // the red number is that of now
});
