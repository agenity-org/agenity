// What the daemon says of the projects of the tests. The courses are those with which the page is tested too
// (web/tests/courses.json): internal/ledger has counted them, with 200 moments of each, so that a screen that counts by
// itself, or stays behind, is found out.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

export type Counted = { at: number; lines: Record<string, number>; where: Record<string, [number, number, number]> };
const COURSES = JSON.parse(readFileSync(join(__dirname, '../../../web/tests/courses.json'), 'utf8')) as Record<string, { now: number; answer: any; moments: Counted[] }>;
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
  const shop = { name: 'bookshop', lead: 'ada', says: '25 of 40 points are proven, 2 agents are at work, and one question waits for you.', for_you: 1, at_work: 2, to_look_at: 1, proven: 25, of: 40, unit: 'points' };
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
  repo: REPO, server: 'Gitea', text: 'The basket shows what the **shipping** costs.', proven_when: 'somebody sees the cost before they sign in', rule: '', way: [], hands: [], pulls: [],
  proofs: [{ id: 'p2', at: ago(60 * 2), by: { person: true }, passed: true, words: 'I saw it in the basket.', shown: 'picture' }, { id: 'p1', at: ago(60 * 24 * 7), by: { agent: 'noor', model: 'Kimi K2.5' }, passed: false, words: 'The cost is missing.' }],
  talk: [{ id: 1, at: ago(60 * 2), agent: 'ada', text: 'It counts for all countries.' }],
});
/** The library of a project, as GET .../memory answers. */
export const memoryOf = () => ({
  library: { repo: REPO, sources: [{ source: 'repository', count: { decision: 3, commit: 41 }, read: ago(4) }, { source: 'tickets', count: { ticket: 12 }, read: ago(1) }], newest: [{ id: 'file:docs/adr/0003.md', title: 'Prices always with tax', kind: 'decision', url: `${REPO}/src/docs/adr/0003.md`, when: ago(60 * 30), there: true }] },
  found: { tax: { results: [{ id: 'file:docs/adr/0003.md@a1#L4', title: 'Prices always with tax', kind: 'decision', url: `${REPO}/src/docs/adr/0003.md`, head: 'The decision', text: 'Every price stands there with its tax.', parts: [{ text: 'Every price stands there with its ' }, { text: 'tax', hit: true }, { text: '.' }], when: ago(60 * 30), state: 'current' }] } } as Record<string, object>,
});
