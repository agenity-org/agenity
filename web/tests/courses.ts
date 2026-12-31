// Two projects as the daemon gives their course, with 200 moments of each as Fold counted them
// (courses.json; internal/ledger/page_test.go writes it): "shop", the example of the method, and
// "year", a real repository with 455 tickets, without its names. And small ones by hand.
import { readFileSync } from 'node:fs';

export type Counted = { at: number; lines: Record<string, number>; where: Record<string, [number, number, number]> };
type Project = { now: number; answer: any; moments: Counted[]; dated: any[] | null };
const COURSES: Record<string, Project> = JSON.parse(readFileSync(new URL('./courses.json', import.meta.url), 'utf8'));
export const REPO = 'https://github.com/example/app';

/** The answer of the daemon: the course until a time, with the titles of the tickets. */
export function courseOf(name: 'shop' | 'year', until = COURSES[name].now) {
  const { answer } = COURSES[name], c = answer.course;
  let at = c.from, n = 0;
  while (n < c.at.length && (at += c.at[n]) * 1000 <= until) n++;
  const cut = (list: number[]) => list.slice(0, n);
  const ways = c.ways.map(([number, type, ...rest]: number[]) => {
    const steps: number[] = [];
    for (let i = 0, from = 0; i < rest.length && (from += rest[i]) < n; i += 6) steps.push(...rest.slice(i, i + 6));
    return [number, type, ...steps];
  }).filter((w: number[]) => w.length > 2);
  let been = 0; // the rows of a tally until that time
  const until_ = ({ names, rows }: any) => { been = 0; return { names, rows: rows.filter(([s]: number[]) => (been += s) * 1000 <= until) }; };
  const begun = c.begun.filter((_: number, i: number) => ways.some((w: number[]) => w[0] === c.ways[i][0])).map((at: number) => (at < n ? at : -1));
  const late = (c.late ?? []).filter((_: number, i: number, all: number[]) => all[i - (i % 2)] < n);
  return {
    repo: REPO, server: 'GitHub', alone: [], models: { 'claude-opus-5-5': 'Opus 5.5', 'glm-5.2': 'GLM 5.2', 'kimi-k2.5': 'Kimi K2.5' },
    cards: ways.map(([number]: number[]) => ({ number, title: `Piece ${number}`, url: `${REPO}/issues/${number}` })),
    ...answer,
    checks: until_(answer.checks), cost: until_(answer.cost), took: until_(answer.took),
    days: answer.days.filter((d: any) => +new Date(`${d.day}T00:00:00+04:00`) <= until),
    course: { ...c, at: cut(c.at), ticket: cut(c.ticket), kind: cut(c.kind), by: cut(c.by), late, lines: Object.fromEntries(Object.entries<number[]>(c.lines).map(([k, l]) => [k, cut(l)])), ways, begun },
  };
}
/** The example as a page gets it that asks after every few events: what is new each time, and all of it where that does not go on (internal/ledger/page_test.go). */
export function partsOfShop() {
  const parts: any[] = JSON.parse(readFileSync(new URL('./course-in-parts.json', import.meta.url), 'utf8'));
  const known = new Set<number>();
  return parts.map((part) => {
    if (!part.after) known.clear();
    const news = part.course.ways.map(([number]: number[]) => number).filter((n: number) => !known.has(n));
    for (const n of news) known.add(n);
    return { repo: REPO, server: 'GitHub', alone: [], models: {}, cards: news.map((number: number) => ({ number, title: `Piece ${number}`, url: `${REPO}/issues/${number}` })), ...part };
  });
}
export const nowOf = (name: 'shop' | 'year') => COURSES[name].now;
/** The course at the first or the last of its moments that had a date for its end, as the daemon gave it then, and that moment. */
export function datedOf(name: 'shop' | 'year', which: 0 | -1) {
  const when = COURSES[name].dated!.at(which), now = +new Date(when.at);
  return { now, answer: { ...courseOf(name, now), when } };
}
export const countedOf = (name: 'shop' | 'year') => COURSES[name].moments;

/** The scores of three projects as the daemon makes them (scores.json; internal/ledger/scores_page_test.go writes it): "shop", whose security has just fallen, "young",
 *  one hour old, and "long", with 300 tickets in 70 days, another linter since one day and other rules since another. */
type Scored = 'shop' | 'young' | 'long';
const SCORED: Record<Scored, { now: number; answer: any }> = JSON.parse(readFileSync(new URL('./scores.json', import.meta.url), 'utf8'));
export const scoredNow = (name: Scored) => SCORED[name].now;
export function scoredOf(name: Scored) {
  const { answer } = SCORED[name];
  return structuredClone({
    repo: REPO, server: 'GitHub', alone: [], models: { 'claude-opus-5-5': 'Opus 5.5', 'glm-5.2': 'GLM 5.2', 'kimi-k2.5': 'Kimi K2.5' },
    cards: answer.course.ways.map(([number]: number[]) => ({ number, title: `Piece ${number}`, url: `${REPO}/issues/${number}` })), ...answer,
  });
}
/** Its scores alone, without the days after a time. */
export function scoresOf(name: Scored, until = Infinity) {
  const scores = structuredClone(SCORED[name].answer.scores);
  return { ...scores, days: scores.days.filter(([day]: [string]) => +new Date(`${day}T00:00:00+04:00`) + 86_400_000 <= until) };
}

/** A course by hand: at each moment [minutes since the one before, kind, ticket, place, points, sized].
 *  One that nobody has sized has the points of the usual one, as Fold gives them, and 1 while none is sized. */
export function small(from: number, steps: [number, string, number, string, number, boolean?][], extra: object = {}, own: number[] = []) {
  const places = ['', 'ready', 'work', 'review', 'built', 'proven', 'parked'], kinds = [...new Set(steps.map((s) => s[1]))];
  const names = ['scope', 'left', 'ready', 'work', 'review', 'built', 'proven', 'guessed', 'tickets', 'done', 'first', 'own', 'own_left'];
  const lines: Record<string, number[]> = Object.fromEntries(names.map((n) => [n, []]));
  const is = new Map<number, { place: string; points: number; guessed: boolean }>(), ways = new Map<number, number[]>(), last = new Map<number, number>();
  const before: Record<string, number> = {}, back = new Set<number>(); // those that were proven, and then no more
  steps.forEach(([, , ticket, place, points, sized = true], i) => {
    if (is.get(ticket)?.place === 'proven' && place !== 'proven') back.add(ticket);
    is.set(ticket, { place, points, guessed: !sized });
    const there = [...is].filter(([, t]) => t.place && t.place !== 'parked'), open = there.filter(([n]) => !own.includes(n)).map(([, t]) => t);
    const apart = (what: (t: any) => unknown) => there.filter(([n, t]) => own.includes(n) && what(t)).reduce((n, [, t]) => n + t.points, 0); // see ledger.TicketOwn
    const sum = (what: (t: any) => unknown) => open.filter(what).reduce((n, t) => n + t.points, 0);
    const now: Record<string, number> = { scope: sum(() => true), left: sum((t) => t.place !== 'proven'), ready: sum((t) => t.place === 'ready'), work: sum((t) => t.place === 'work'), review: sum((t) => t.place === 'review'), built: sum((t) => t.place === 'built'), proven: sum((t) => t.place === 'proven'), guessed: sum((t) => t.guessed), tickets: open.length, done: open.filter((t) => t.place === 'proven').length, first: there.filter(([n, t]) => t.place === 'proven' && !own.includes(n) && !back.has(n)).length, own: apart(() => true), own_left: apart((t) => t.place !== 'proven') };
    for (const n of names) { lines[n].push(now[n] - (before[n] ?? 0)); before[n] = now[n]; }
    ways.set(ticket, [...(ways.get(ticket) ?? [ticket, 0]), i - (last.get(ticket) ?? 0), places.indexOf(place), points, sized ? 0 : 1, 0, 0]);
    last.set(ticket, i);
  });
  return {
    repo: REPO, server: 'GitHub', cards: [...ways.keys()].map((number) => ({ number, title: `Piece ${number}`, url: `${REPO}/issues/${number}` })), days: [],
    course: { from: from / 1000, at: steps.map((s, i) => (i ? s[0] * 60 : 0)), ticket: steps.map((s) => s[2]), kind: steps.map((s) => kinds.indexOf(s[1])), by: steps.map(() => 0), lines, ways: [...ways.values()], own, kinds, names: [['', ''], ['', '']], types: [''], places },
    ...extra,
  };
}

/** The last moment of a course as the news behind all that was before it. */
export function lastOf(answer: any, after: string) {
  const c = answer.course, n = c.at.length - 1, end = (list: number[]) => list.slice(n);
  return {
    ...answer, after, cards: [],
    course: { ...c, from: c.from + c.at.reduce((a: number, b: number) => a + b, 0), at: [0], ticket: end(c.ticket), kind: end(c.kind), by: end(c.by), lines: Object.fromEntries(Object.entries<number[]>(c.lines).map(([k, l]) => [k, end(l)])), ways: c.ways.filter((w: number[]) => w[0] === c.ticket[n]) },
  };
}

/** A project of `events` moments and `tickets` tickets, for how fast it goes. Each ticket is made, begun, handed in, merged and proven, and begins again. */
export function long(events: number, tickets: number, end: number) {
  const steps: [number, string, number, string, number][] = [], kinds = ['ticket.created', 'work.started', 'work.submitted', 'work.built', 'proof.passed'], places = ['ready', 'work', 'review', 'built', 'proven'];
  for (let i = 0; i < events; i++) { const t = (i * 7) % tickets, round = Math.floor(i / tickets) % 5; steps.push([5, kinds[round], t + 1, places[round], 1 + (t % 8)]); }
  // The same as small(), but it adds up as it goes: that one counts all tickets again at each moment.
  const all = ['ready', 'work', 'review', 'built', 'proven'], where = new Map<number, string>(), now: Record<string, number> = {}, lines: Record<string, number[]> = {};
  for (const n of ['scope', 'left', ...all, 'guessed', 'tickets', 'done']) lines[n] = new Array(events).fill(0);
  const ways = new Map<number, number[]>(), last = new Map<number, number>();
  steps.forEach(([, , ticket, place, points], i) => {
    const was = where.get(ticket);
    const add = (n: string, by: number) => { lines[n][i] += by; now[n] = (now[n] ?? 0) + by; };
    if (was) { add(was, -points); if (was === 'proven') { add('done', -1); add('left', points); } } else { add('scope', points); add('left', points); add('tickets', 1); }
    add(place, points); if (place === 'proven') { add('left', -points); add('done', 1); }
    where.set(ticket, place);
    const way = ways.get(ticket) ?? [ticket, 0];
    way.push(i - (last.get(ticket) ?? 0), all.indexOf(place) + 1, points, 0, 0, 0);
    ways.set(ticket, way); last.set(ticket, i);
  });
  return {
    repo: REPO, server: 'GitHub', cards: [...ways.keys()].map((number) => ({ number, title: `Piece ${number} of a longer piece of work`, url: `${REPO}/issues/${number}` })), days: [],
    course: { from: Math.floor(end / 1000) - events * 300, at: steps.map((_, i) => (i ? 300 : 0)), ticket: steps.map((s) => s[2]), kind: steps.map((s) => kinds.indexOf(s[1])), by: steps.map(() => 0), lines, ways: [...ways.values()], kinds, names: [['', ''], ['', '']], types: [''], places: ['', ...all, 'parked'] },
  };
}
