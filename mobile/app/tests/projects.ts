// What the daemon says of the projects of the tests. The courses are those with which the page is tested too
// (web/tests/courses.json): internal/ledger has counted them, with 200 moments of each, so that a screen that counts by
// itself, or stays behind, is found out.
import { expect, type Page } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

export type Counted = { at: number; lines: Record<string, number>; where: Record<string, [number, number, number]> };
const COURSES = JSON.parse(readFileSync(join(__dirname, '../../../web/tests/courses.json'), 'utf8')) as Record<string, { now: number; answer: any; moments: Counted[]; dated: { at: string; likely: string; safe: string }[] }>;
const REPO = 'https://git.example/ada/bookshop', HOUR = 3_600_000;
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

/** A project as the daemon gives it, moved so that its last moment was two hours ago, and what the daemon has counted for its moments. */
export function courseOf(name: 'shop' | 'year') {
  const { answer, moments } = COURSES[name], c = answer.course;
  const end = c.at.reduce((a: number, b: number) => a + b, c.from) * 1000, by = Math.floor((Date.now() - 2 * HOUR - end) / 1000);
  return {
    answer: { ...answer, repo: REPO, server: 'Gitea', cards: c.ways.map(([number]: number[]) => ({ number, title: `Piece ${number}`, url: `${REPO}/issues/${number}` })), days: [], course: { ...c, from: c.from + by } },
    moments: moments.map((m) => ({ ...m, at: m.at + by * 1000 })).sort((a, b) => a.at - b.at),
  };
}

/** The example as a phone gets it that asks after every few events: what is new each time, and all of it where that does not go on (internal/ledger/page_test.go). */
export function partsOfShop() {
  const parts: any[] = JSON.parse(readFileSync(join(__dirname, '../../../web/tests/course-in-parts.json'), 'utf8')), known = new Set<number>();
  return parts.map((part) => {
    if (!part.after) known.clear();
    const news = part.course.ways.map(([number]: number[]) => number).filter((n: number) => !known.has(n));
    for (const n of news) known.add(n);
    return { repo: REPO, server: 'Gitea', alone: [], models: {}, cards: news.map((number: number) => ({ number, title: `Piece ${number}`, url: `${REPO}/issues/${number}` })), ...part };
  });
}
/** What is new in a course behind so many of its moments, for whoever has those. */
export function newsOf(answer: any, known: number, after: string) {
  const c = answer.course, news = (list: number[]) => list.slice(known), about = new Set(news(c.ticket));
  return {
    ...answer, after, cards: [],
    course: { ...c, from: c.from + c.at.slice(0, known).reduce((a: number, b: number) => a + b, 0), at: news(c.at), ticket: news(c.ticket), kind: news(c.kind), by: news(c.by), lines: Object.fromEntries(Object.entries<number[]>(c.lines).map(([k, l]) => [k, news(l)])), ways: c.ways.filter((w: number[]) => about.has(w[0])) },
  };
}

/** A project as it was at a time, from its own days (web/tests/courses.ts cuts the same), and when that is. */
export function countedOf(name: 'shop' | 'year', now = COURSES[name].now) {
  const { answer } = COURSES[name], c = answer.course;
  let at = c.from, n = 0;
  while (n < c.at.length && (at += c.at[n]) * 1000 <= now) n++;
  const cut = (list: number[]) => list.slice(0, n), tally = ({ names, rows }: { names: string[]; rows: number[][] }) => { let been = 0; return { names, rows: rows.filter(([s]) => (been += s) * 1000 <= now) }; };
  const ways = c.ways.map(([number, type, ...rest]: number[]) => { // each step has six numbers, the first says after how many moments
    const steps: number[] = [];
    for (let i = 0, from = 0; i < rest.length && (from += rest[i]) < n; i += 6) steps.push(...rest.slice(i, i + 6));
    return [number, type, ...steps];
  }).filter((w: number[]) => w.length > 2);
  return {
    now, answer: {
      ...answer, repo: REPO, server: 'Gitea', alone: [], models: { 'claude-opus-5-5': 'Opus 5.5', 'glm-5.2': 'GLM 5.2', 'kimi-k2.5': 'Kimi K2.5' }, cards: ways.map(([number]: number[]) => ({ number, title: `Piece ${number}`, url: `${REPO}/issues/${number}` })),
      checks: tally(answer.checks), cost: tally(answer.cost), took: tally(answer.took), days: answer.days.filter((d: { day: string }) => dayAt(d.day) <= now),
      course: { ...c, at: cut(c.at), ticket: cut(c.ticket), kind: cut(c.kind), by: cut(c.by), late: (c.late ?? []).filter((_: number, i: number, all: number[]) => all[i - (i % 2)] < n), lines: Object.fromEntries(Object.entries<number[]>(c.lines).map(([k, l]) => [k, cut(l)])), ways },
    },
  };
}
const dayAt = (day: string) => Date.parse(`${day}T00:00:00+04:00`);

/** An hour of a day from today, where the browser of the tests is (playwright.config.ts). */
export const time = (days: number, hour: number) => new Date((Math.floor((Date.now() + 4 * HOUR) / (24 * HOUR)) + days) * 24 * HOUR + (hour - 4) * HOUR);
/** When it is done, as the daemon says it (internal/ledger/when.go). */
export const endOf = (likely = time(1, 5), safe = time(3, 22)) => ({ at: time(0, 0).toISOString(), likely: likely.toISOString(), safe: safe.toISOString(), held: 17, of: 20 });
/** The project at the moment at which the daemon said for the first time when it is done. That moment is now. */
export function openOf(name: 'shop' | 'year') {
  const { dated: [first] } = COURSES[name], until = +new Date(first.at), by = Date.now() - until, { answer } = countedOf(name, until), later = (t: string) => new Date(+new Date(t) + by).toISOString();
  const tally = ({ names, rows }: { names: string[]; rows: number[][] }) => ({ names, rows: rows.map((r, i) => (i ? r : [r[0] + Math.floor(by / 1000), ...r.slice(1)])) });
  return {
    ...answer, when: { ...first, at: later(first.at), likely: later(first.likely), safe: later(first.safe) }, checks: tally(answer.checks), cost: tally(answer.cost), took: tally(answer.took),
    days: answer.days.map((d: { day: string }) => ({ ...d, day: new Date(dayAt(d.day) + by + 4 * HOUR).toISOString().slice(0, 10) })), course: { ...answer.course, from: answer.course.from + Math.floor(by / 1000) },
  };
}

/** What the daemon has counted for this time, or nothing where it has counted none: its moments are any times, and between two of them something can have happened. */
export function countedAt({ answer, moments }: ReturnType<typeof courseOf>, time: number) {
  let t = answer.course.from;
  const happened = answer.course.at.map((after: number) => (t += after) * 1000), until = (at: number) => happened.filter((x: number) => x <= at).length;
  return moments.find((m) => until(m.at) === until(time));
}

/** A project of many moments and tickets, for how fast it goes: each ticket is made, begun, handed in, merged, proven, and begins again. */
export function long(events: number, tickets: number) {
  const all = ['ready', 'work', 'review', 'built', 'proven'], kinds = ['ticket.created', 'work.started', 'work.submitted', 'work.built', 'proof.passed'];
  const lines: Record<string, number[]> = Object.fromEntries(['scope', 'left', ...all, 'guessed', 'tickets', 'done'].map((n) => [n, new Array(events).fill(0)]));
  const where = new Map<number, number>(), last = new Map<number, number>(), ways = new Map<number, number[]>(), kind: number[] = [], ticket: number[] = [];
  for (let i = 0; i < events; i++) {
    const t = ((i * 7) % tickets) + 1, points = 1 + (t % 8), was = where.get(t), is = was === undefined ? 0 : (was + 1) % 5;
    if (was === undefined) { lines.scope[i] += points; lines.left[i] += points; lines.tickets[i]++; } else { lines[all[was]][i] -= points; if (was === 4) { lines.left[i] += points; lines.done[i]--; } }
    lines[all[is]][i] += points;
    if (is === 4) { lines.left[i] -= points; lines.done[i]++; }
    const way = ways.get(t) ?? [t, 0];
    way.push(i - (last.get(t) ?? 0), is + 1, points, 0, 0, 0);
    ways.set(t, way); last.set(t, i); where.set(t, is); kind.push(is); ticket.push(t);
  }
  return {
    repo: REPO, server: 'Gitea', days: [], cards: [...ways.keys()].map((number) => ({ number, title: `Piece ${number} of a longer piece of work`, url: `${REPO}/issues/${number}` })),
    course: { from: Math.floor(Date.now() / 1000) - events * 300, at: kind.map((_, i) => (i ? 300 : 0)), ticket, kind, by: kind.map(() => 0), lines, ways: [...ways.values()], kinds, names: [['', ''], ['', '']], types: [''], places: ['', ...all, 'parked'] },
  };
}

const questions = () => [
  { id: 'q1', kind: 'question', team: 'bookshop', by: 'id-ada', from: 'ada', text: 'Shall the shipping cost be shown before the sign-in?', ticket: 2, repo: REPO, why: 'You know what your customers complain about.', meanwhile: 'It is shown in the basket.', choices: ['Before', 'In the basket'], at: ago(2), asked: ago(2) },
  { id: 'q2', kind: 'question', team: 'garden-sensors', by: 'id-noor', from: 'noor', text: 'How often shall the sensors send?', at: ago(90), asked: ago(90) },
];
/** GET /api/v1/home, for all projects and for each one. for_you is counted by the daemon, so it is here too. */
export function homes() {
  const asks = questions(), day = { since: ago(60 * 9), first: false, now: new Date().toISOString(), waited: [], kept: 0, more_news: 0, guessed: 0, tickets: '' };
  const shop = { name: 'bookshop', lead: 'ada', says: '25 of 40 points are proven, 2 agents are at work, and one question waits for you.', for_you: 1, at_work: 2, to_look_at: 1, proven: 25, of: 40, unit: 'points', left: Array.from({ length: 40 }, (_, i) => (i < 6 ? 8 + i * 4 : Math.max(15, 40 - Math.floor(i / 5) * 4))) };
  const garden = { name: 'garden-sensors', lead: 'noor', says: 'There is no ticket yet, and nobody is at work: one question waits for you.', for_you: 1, at_work: 0, to_look_at: 0, proven: 0, of: 0, unit: 'points' };
  const look = [{ id: 'l1', kind: 'look', team: 'bookshop', by: 'id-kim', from: 'kim', text: 'New drawing of the order page, for small phones.', repo: REPO, at: ago(25), asked: ago(25), files: [{ name: 'order.html', size: 4100 }] }];
  const work = [{ name: 'ada', team: 'bookshop', lead: true, model: 'Opus 5.6', step: 'Reads the plan', at: ago(3) }, { name: 'kim', team: 'bookshop', model: 'Kimi K2.5', ticket: { number: 6, title: 'Piece 6' }, step: 'The search answers in **40 ms**', at: ago(12) }];
  const news = [
    { id: 'd1', kind: 'decision', team: 'bookshop', by: 'ada', text: 'Prices always with tax.', at: ago(40) },
    { id: 'f1', kind: 'finished', team: 'bookshop', by: 'kim', text: 'The search finds a book by its title.', at: ago(70), ticket: { number: 1, title: 'Piece 1' } },
  ];
  const names = ['bookshop', 'garden-sensors'], one = { names, look: [], work: [], news: [], decided: [], projects: [] };
  return {
    all: { all: true, name: '', says: '2 agents are at work in your 2 projects, and 2 questions wait for you.', for_you: 2, at_work: 2, to_look_at: 1, proven: 0, of: 0, unit: '', ...one, ...day, questions: asks, look, work, news, projects: [shop, garden] },
    bookshop: { ...shop, ...one, ...day, questions: [asks[0]], look, work, news },
    'garden-sensors': { ...garden, ...one, ...day, questions: [asks[1]], tickets: 'none' },
  } as Record<string, any>;
}
/** One ticket, as GET .../tickets/{number} answers. */
export const sheetOf = () => ({
  repo: REPO, server: 'Gitea', card: { number: 2, type: 'bug', url: `${REPO}/issues/2` }, text: 'The basket shows what the **shipping** costs.', proven_when: 'somebody sees the cost before they sign in',
  rule: 'The case that failed works now where people use it, and a check holds it.', way: [], hands: [], models: { 'kimi-k2.5': 'Kimi K2.5' },
  pulls: [{ number: 9, title: 'The cost stands in the basket', url: `${REPO}/pulls/9`, into: 'main', open: false, merged: true, files: '3', added: 41, removed: 7 }],
  proofs: [{ id: 'p2', at: ago(60 * 2), by: { person: true }, passed: true, words: 'I saw it in the basket.', shown: 'picture' }, { id: 'p1', at: ago(60 * 24 * 7), by: { agent: 'noor', model: 'kimi-k2.5' }, passed: false, words: 'The cost is missing.' }],
  talk: [{ id: 1, at: ago(60 * 2), agent: 'ada', text: 'It counts for all countries.' }],
});
/** The library of a project, as GET .../memory and what lies below it answers. internal/memory has written it itself, for the page's tests too. */
export type Memory = { library: any; search: Record<string, any>; open: Record<string, any>; related: Record<string, any>; places: Record<string, string> };
/** State lies below the Home of a project: from any of the five places to it, and back to the bar. */
export async function toState(page: Page, name = 'bookshop') {
  await page.getByRole('tab', { name: 'Home' }).click();
  const row = page.getByTestId('project-row').filter({ hasText: name });
  await expect(row.or(page.getByRole('button', { name: 'How far it is' }))).toBeVisible();
  if (await row.isVisible()) await row.click();
  await page.getByRole('button', { name: 'How far it is' }).click();
  await expect(page.getByRole('heading', { name: 'State', exact: true })).toBeVisible();
}
/** What stands in the place in front: the places behind it are still in the page. */
export const front = (page: Page, id: string) => page.locator(`[data-testid="${id}"]:not([inert] *)`).filter({ visible: true });
/** Takes one thing of one kind in the filter, which stands on top of each place. */
export async function choose(page: Page, kind: string, is: string) {
  // A place that is being left is in front for a moment longer, so each try looks for the filter again.
  await expect(() => front(page, 'filter').click({ timeout: 1000 })).toPass();
  await page.getByTestId('filter-list').getByRole('button', { name: new RegExp(`^${kind}`) }).click();
  await page.getByTestId('filter-row').filter({ hasText: is }).click();
}
export const toBar = async (page: Page) => { await page.getByRole('button', { name: 'Back', exact: true }).click(); await expect(page.getByRole('heading', { name: 'State', exact: true })).toHaveCount(0); };
/** What a person has said and kept (docs/adr/0042), and the chat with the messages in which they said it. */
export function ownOf() {
  const at = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
  return [
    { id: 'own-a', kind: 'said', text: 'Write prices without cents.', from: 'ada', chat: 'ada', message: 'm4', at: at(30) },
    { id: 'own-b', kind: 'said', text: 'Ask me before you change the letters of the shop.', project: REPO, team: 'bookshop', from: 'kim', chat: 'kim', message: 'k1', at: at(50), changed: at(40) },
    { id: 'own-c', kind: 'kept', text: 'The **drawing** of the order page.', project: REPO, team: 'bookshop', from: 'kim', at: at(90), files: [{ name: 'order.html', size: 4100 }] },
  ] as any[];
}
export const memoryOf = () => JSON.parse(readFileSync(join(__dirname, '../../../web/tests/library.json'), 'utf8')) as Memory;
/** Twenty minutes after Agenity has read that project. */
export const THEN = new Date('2027-01-06T09:20:00Z');
