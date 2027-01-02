// Four projects with their numbers (GET /api/v1/progress, docs/adr/0066), as the pages of Home get them: a large one with 300 tickets in 30 days,
// with a first plan and a new one, one where more comes in than is done, one that is as planned, and one in which nobody has sized a ticket.
import { small } from './small';
import { numbersFrom } from './stand-in/plan';

const HOUR = 36e5, DAY = 24 * HOUR;
export const NOW = Date.parse('2027-01-13T17:00:00+04:00');
const iso = (t: number) => new Date(t).toISOString();
/** Its course: 190 tickets in the first five days, others now and then, 50 at once on the 21st day, none in the last six hours; so many are proven that it goes down since. */
function readers() {
  const from = NOW - 30 * DAY, sizes = [3, 5, 2, 8, 1, 3, 5, 5, 8, 3], all: [number, string, number, string, number, boolean?][] = [];
  const wobble = (i: number) => ((i * 7919) % 97) / 97; // the same every time, and no straight line
  const comes = Array.from({ length: 300 }, (_, i) => (i < 190 ? (i + wobble(i)) / 38 : i < 240 ? 6 + ((i - 190 + wobble(i)) * 14) / 50 : i < 285 ? 21 + wobble(i) / 3 : 22 + ((i - 285) * 7.7) / 15));
  comes.forEach((day, i) => all.push([day, 'ticket.created', i + 1, 'ready', sizes[i % 10]]));
  for (let i = 0; i < 152; i++) { const day = 1.5 + 28.4 * Math.pow((i + wobble(i + 5)) / 152, 0.92); all.push([Math.max(day, comes[i] + 0.2), 'proof.passed', i + 1, 'proven', sizes[i % 10]]); }
  all.sort((a, b) => a[0] - b[0]);
  const steps = all.map((s, i) => [Math.round((s[0] - (all[i - 1]?.[0] ?? 0)) * 1440), ...s.slice(1)]) as typeof all;
  return small(from, steps, { when: { at: iso(NOW), likely: iso(NOW + 17 * DAY), safe: iso(NOW + 21 * DAY), hours: 720, done: 152, of: 40, held: 34 } }) as any;
}
export const READER = readers();
const kinds = [{ kind: 'bug', points: 41, tickets: 16 }, { kind: 'story', points: 34, tickets: 9 }, { kind: 'test', points: 12, tickets: 6 }, { kind: 'research', points: 5, tickets: 1 }];
const moved = (done: number, came: number, extra = {}) => ({ done, came, out: 0, sized: 0, left: came - done, tickets: Math.ceil(came / 3), kinds: [], ...extra });
const scores = (...all: (number | undefined)[]) => ['plan', 'code', 'security', 'pace', 'tokens', 'proof', 'once'].map((axis, i) => ({ axis, score: all[i] }));
/** What the tokens of its last stretches went into (docs/adr/0081), each [first, checks, again] of 100 thousand and how many tickets were finished, the one that runs now last. */
export const once = (hours: number, last: [number, number, number, number][], more: object = {}) => {
  const of = ([first, checks, again, tickets]: number[]) => ({ first: first * 1e5, checks: checks * 1e5, again: again * 1e5, repairs: Math.round(again / 4) * 1e5, tickets, read: 0, reread: 0 });
  const begins = NOW - 2.2 * HOUR, sum = last.reduce<number[]>((a, b) => a.map((n, i) => n + b[i]), [0, 0, 0, 0]);
  return { ...of(sum), few: 5, tell: 20, stop: 35, last: last.map((s, i) => { const from = begins - (last.length - 1 - i) * hours * HOUR, over = i < last.length - 1; return { from: iso(from), until: iso(from + hours * HOUR), over: over || undefined, ...of(s) }; }), ...more };
};
const line = (from: number, left: (part: number) => number) => ({ from: iso(from), to: iso(NOW), left: Array.from({ length: 48 }, (_, i) => Math.round(left(i / 47))) });

const since = { visit: iso(NOW - 5 * HOUR), today: iso(NOW - 17 * HOUR), week: iso(NOW - 7 * DAY) };
const base: any = numbersFrom('reader', READER, NOW, since), likely = Date.parse(base.end.likely), begin = Date.parse(base.line.from);
const was = (t: number) => { const { of, left, tickets } = numbersFrom('reader', READER, t, {}) as any; return { at: iso(t), of, left, tickets: tickets[1] }; };
const week = base.moved.week;
export const reader = {
  ...base,
  // In the week also one that was dropped, and two other sizes.
  moved: { ...base.moved, week: { ...week, came: week.came + 1, out: 3, dropped: 1, sized: 2 } },
  sprint: { from: iso(NOW - 2.2 * HOUR), until: iso(NOW + 1.8 * HOUR), goal: 40, proven: 13, of: 39, even: 21, steps: [[2.2, 39], [1.5, 37], [1, 34], [0.4, 29], [0.1, 26]].map(([h, left]) => ({ at: iso(NOW - h * HOUR), left })) },
  velocity: { hours: 4, last: [6, 9, 8, 11, 7, 10, 12, 9], mean: 9, trend: 'faster', needs: 11.2 },
  end: { ...base.end, plan: 2, days: 3, leaves: true },
  plans: [
    { nr: 1, state: 'stands', ...was(begin + 6 * DAY), ends: iso(likely - 7 * DAY), spread: 86400 },
    { nr: 2, state: 'stands', ...was(begin + 21.5 * DAY), ends: iso(likely - 3 * DAY), spread: 86400 },
  ],
  first_plan: undefined, came: moved(300, 92, { kinds, tickets: 32 }), as_of: undefined, scores: scores(78, 84, 100, 66, 71, 65, 84),
  once: once(4, [[44, 15, 41, 6], [47, 15, 38, 5], [51, 16, 33, 7], [53, 17, 30, 6], [57, 17, 26, 8], [61, 17, 22, 7], [64, 18, 18, 9], [67, 17, 16, 6], [71, 17, 12, 8]], {
    list: [
      { number: 141, title: 'Sign in with a link', ticket: 141, times: 4, tokens: 1_240_000, price: 310_000, repairs: [163, 171] }, { number: 88, title: 'The reader keeps its place', ticket: 88, times: 3, tokens: 870_000 },
      { number: 102, title: 'Export a paper as PDF', ticket: 102, times: 1, tokens: 0, price: 640_000, repairs: [158] },
      ...Array.from({ length: 9 }, (_, i) => ({ number: 60 - i, title: ['Fast search over papers', 'Words for the first page', 'A paper in two columns'][i % 3], ticket: 60 - i, times: 2, tokens: 90_000 - i * 9000 })),
    ], many: 14,
  }), price: { tokens: 41_200_000, points: 103, used: 60_000_000, one: 400_000 },
};
const contract = {
  name: 'contract', unit: 'points', trouble: undefined, of: 410, done: 122, left: 288, tickets: [41, 139], line: line(NOW - 12 * DAY, (x) => 190 + 98 * x),
  moved: { visit: moved(4, 9), today: moved(6, 12), week: moved(38, 96) }, velocity: { hours: 4, last: [5, 4, 3], mean: 4, trend: 'slower' },
  end: { is: 'grows', pace: { hours: 168, ...moved(38, 96) } }, plans: [{ nr: 1, state: 'stands', at: iso(NOW - 9 * DAY), of: 260, left: 210, tickets: 90, ends: iso(NOW + 8 * DAY), spread: 86400 }], first_plan: undefined,
  came: moved(60, 150, { kinds: [{ kind: 'bug', points: 110, tickets: 40 }, { kind: 'text', points: 40, tickets: 9 }], tickets: 49 }), scores: scores(61, 70, 82, 24, undefined, 48, 57), once: once(4, [[30, 20, 50, 4], [42, 15, 43, 5], [50, 12, 38, 6]]), price: { tokens: 90_000_000, points: 100, used: 120_000_000, one: 900_000 },
};
const website = {
  name: 'website', unit: 'points', trouble: undefined, of: 164, done: 120, left: 44, tickets: [51, 70], line: line(NOW - 20 * DAY, (x) => 150 - 106 * x),
  moved: { visit: moved(0, 0), today: moved(3, 0), week: moved(40, 4) }, sprint: { from: iso(NOW - HOUR), until: iso(NOW + 3 * HOUR), goal: 20, proven: 8, of: 19, even: 5, steps: [{ at: iso(NOW - HOUR), left: 19 }, { at: iso(NOW - HOUR / 2), left: 11 }] },
  velocity: { hours: 4, last: [7, 7, 8], mean: 7.3, trend: 'steady' }, end: { is: 'date', likely: iso(NOW + 4 * DAY), safe: iso(NOW + 6 * DAY), plan: 1, days: -1 }, scores: [...scores(90, 88, 95, 81, 77, 80).slice(0, 6), { axis: 'once', score: 96, of: 2 }], once: once(4, [[80, 16, 4, 2]]), price: { tokens: 10_000_000, points: 33, used: 12_000_000, one: 303_030 },
};
const notes = {
  name: 'notes', unit: 'tickets', trouble: undefined, of: 12, done: 5, left: 7, tickets: [5, 12], line: line(NOW - 3 * DAY, (x) => 12 - 5 * x),
  moved: { visit: moved(1, 0), today: moved(1, 0), week: moved(5, 12) }, velocity: { hours: 24, days: true, last: [2, 1], mean: 1.5 }, end: { is: 'early' }, first_plan: { is: 'unsized', sized: 2, tickets: 12 }, scores: scores(), once: once(24, [[6, 2, 1, 1], [0, 0, 0, 0]]), price: { tokens: 0, points: 0, used: 900_000 },
};
const three = [reader, contract, website], added = (span: 'visit' | 'today' | 'week') => { const all = three.map((p) => p.moved[span]); return { ...moved(0, 0), ...Object.fromEntries((['done', 'came', 'out', 'sized', 'left'] as const).map((k) => [k, all.reduce((n, m) => n + m[k], 0)])) }; };
const all = (key: 'of' | 'done' | 'left') => three.reduce((n, p) => n + p[key], 0);

const TITLES = ['Fast search over papers', 'Export a paper as PDF', 'The page of a paper opens empty on a phone', 'Words for the first page', 'Which reader do people use now', 'Sign in with a link'];
/** What was finished: `n` tickets, the newest first, one every two hours. */
export const finished = (n: number) => Array.from({ length: n }, (_, i) => {
  const at = NOW - (i + 0.4) * 2 * HOUR;
  return { number: 900 - i, title: TITLES[i % 6], url: '', kind: ['story', 'story', 'bug', 'text', 'research', 'test'][i % 6], points: [2, 2, 1, 3, 8, 1][i % 6], by: 'ann', at: iso(at), in: (['visit', 'today', 'week'] as const).filter((s) => at >= Date.parse(since[s])) };
});
const listed = finished(40);
const top = {
  since, once: { first: 840e5, checks: 270e5, again: 372e5, repairs: 93e5, tickets: 80, read: 0, reread: 0 },
  looks: { days: 7, by: [{ who: 'tests', times: 1840, found: 31 }, { who: 'browser', times: 212, found: 9 }, { who: 'security', times: 1796, found: 4 }, { who: 'reader', times: 14, found: 3, each: 4_100_000 }, { who: 'proof', times: 58, found: 0, each: 310_000 }] },
  took: [{ kind: 'bug', tickets: 31, half: 4300 }, { kind: 'story', tickets: 58, half: 17_300 }, { kind: 'test', tickets: 12, half: 5800 }, { kind: 'research', tickets: 2, half: 0 }],
  on: [{ id: 'a', name: 'Claude', whose: 'Ada', tokens: 88_000_000 }, { id: 'b', name: 'ChatGPT', whose: 'Ben', tokens: 40_800_000 }, { id: 'c', tokens: 3_000_000 }], on_nobody_knows: 60_200_000,
  price: { tokens: 141_200_000, points: 236, used: 192_000_000, one: 598_305 },
};
const days = Array.from({ length: 14 }, (_, i) => ({ day: iso(NOW - (13 - i) * DAY).slice(0, 10), done: [9, 14, 0, 12, 18, 11, 16, 20, 9, 13, 17, 12, 15, 10][i], came: [22, 6, 0, 9, 4, 12, 5, 0, 8, 3, 9, 14, 2, 4][i], left: -1 }));

/** Fills the stand-in with them. `one`: what only the answer for one project has. */
export function fills(api: any, names = ['reader', 'contract', 'website', 'notes']) {
  const my = api.of.plan, its: Record<string, any> = { reader, contract, website, notes };
  my.now = NOW;
  my.projects = Object.fromEntries(names.map((x) => [x, structuredClone(its[x])]));
  my.top = { ...top, days, finished: listed, many: { visit: listed.filter((f) => f.in.includes('visit')).length, today: listed.filter((f) => f.in.includes('today')).length, week: listed.length }, together: names.length > 1 ? { unit: 'points', of: all('of'), done: all('done'), left: all('left'), tickets: [0, 0], line: line(NOW - 30 * DAY, (x) => all('left') * (1.4 - 0.4 * x)), moved: { visit: added('visit'), today: added('today'), week: added('week') } } : undefined, without: names.includes('notes') ? 1 : 0 };
  api.course.reader = READER;
}
