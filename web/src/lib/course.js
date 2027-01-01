// The course of a project: how it stood at each moment since its first ticket. The daemon counts
// (internal/ledger, docs/adr/0037) and gives all moments in one answer, GET /api/v1/teams/{name}/course.
// Here they are only looked up: nothing in this file knows what a point or a proof is.
import { unpackScores } from './scores.js';
import { unpackSprints } from './sprints.js';

/**
 * The answer, unpacked: each line is there written as differences from one moment to the next. An answer with `after` is only what is
 * new behind the mark of a course that the page has: then `had` is that course. It stays as it is, and this gives the whole one.
 */
export function unpack(answer, had = null) {
  const c = answer?.course ?? {}, goesOn = !!answer?.after, old = goesOn ? had : null;
  if (goesOn && had?.mark !== answer.after) throw new RangeError('This goes on from another course.');
  const first = old?.many ?? 0, before = old?.parts;
  let t = c.from ?? 0;
  const at = longer(old?.at, c.at, (s) => (t += s) * 1000);
  const lines = c.at?.length || !old ? Object.fromEntries(Object.entries(c.lines ?? {}).map(([name, list]) => { let is = old?.lines[name].at(-1) ?? 0; return [name, longer(old?.lines[name], list, (by) => (is += by))]; })) : old.lines;
  const late = longer(before?.late, c.at, () => 0);
  for (let i = 0; i < (c.late?.length ?? 0); i += 2) late[first + c.late[i]] = c.late[i + 1] * 1000;
  const people = (c.names ?? []).map(([name, model], i) => ({ byPerson: i === 1, name, model }));
  const by = (before?.by ?? []).concat((c.by ?? []).map((i) => people[i]));
  const kinds = (before?.kinds ?? []).concat((c.kind ?? []).map((i) => c.kinds[i])), about = (before?.about ?? []).concat(c.ticket ?? []);
  const cards = new Map(answer?.cards?.map((k) => [k.number, k])), byNumber = new Map(old?.byNumber), own = new Set(c.own ?? []);
  (c.ways ?? []).forEach(([number, type, ...rest], n) => {
    const steps = [], was = byNumber.get(number);
    let from = 0;
    for (let i = 0; i < rest.length; i += 6) {
      from += rest[i];
      const { name, model } = people[rest[i + 5]];
      steps.push({ from, place: c.places[rest[i + 1]], points: rest[i + 2], guessed: !!rest[i + 3], back: rest[i + 4], name, model });
    }
    byNumber.set(number, { number, type: c.types[type] || 'story', title: was?.title ?? '', url: was?.url ?? '', steps, begun: c.begun?.[n] ?? -1, own: own.has(number) }); // its own: Agenity itself has put it there, and it counts apart
  });
  for (const [number, { title, url }] of cards) if (byNumber.has(number)) byNumber.set(number, { ...byNumber.get(number), title, url: url ?? '' });
  const tickets = [...byNumber.values()].sort((a, b) => a.number - b.number);
  const w = answer?.when ?? {}, when = w.likely || w.no ? { ...w, ends: w.ends ?? [], held: w.held ?? 0, of: w.of ?? 0, hours: w.hours ?? 0, done: w.done ?? 0 } : null;
  if (when) for (const key of ['at', 'likely', 'safe', 'since']) when[key] = w[key] ? +new Date(w[key]) : 0;
  return {
    /** When it is done, or why nobody can say (internal/ledger/when.go). null when nothing is left. */
    when,
    many: at.length, at, lines, tickets, byNumber, days: [...(old?.days.slice(0, -1) ?? []), ...(answer?.days ?? [])], error: answer?.error ?? '', asOf: answer?.as_of ? +new Date(answer.as_of) : 0,
    server: answer?.server ?? '', repo: answer?.repo ?? '', estimated: !!answer?.estimated,
    /** In work now, and nobody works on them (internal/runtimehttp/alone.go), each with one reason. */
    alone: (answer?.alone ?? []).map((a) => ({ ...a, since: a.since ? +new Date(a.since) : 0, until: a.until ? +new Date(a.until) : 0 })),
    /** How good it is (lib/scores.js), null while nobody knows. */
    scores: unpackScores(answer?.scores, old?.scores),
    /** From when on repairs of our own work bring no points, 0 where that was always so (docs/adr/0081). */
    onceSince: answer?.once_since ? +new Date(answer.once_since) : old?.onceSince ?? 0,
    sprints: answer?.sprints ? unpackSprints(answer.sprints) : old?.sprints ?? null,
    /** What moves no line (internal/ledger/tally.go), for tallyAt; and what a person reads for a model. */
    checks: tally(answer?.checks, old?.checks), cost: tally(answer?.cost, old?.cost), took: tally(answer?.took, old?.took), models: { ...old?.models, ...answer?.models },
    /** What happened at a moment. */
    event: (i) => ({ i, at: at[i], happened: at[i] - late[i], kind: kinds[i], ticket: about[i], ...by[i] }),
    /** For the next answer that goes on from this one. */
    mark: answer?.mark ?? '', parts: { late, by, kinds, about },
  };
}

/** The numbers of a list with new ones behind them, in a list of its own; without new ones it is the same list. */
function longer(old, news, of) {
  if (old && !news?.length) return old;
  const first = old?.length ?? 0, all = new Float64Array(first + (news?.length ?? 0));
  if (old) all.set(old);
  for (let i = first; i < all.length; i++) all[i] = of(news[i - first]);
  return all;
}

/** Sums with times of their own, unpacked: { at, sums: Map of a name to the rows that changed it and what it was from then on }, behind those of `old`. */
function tally(t, old) {
  if (old && !t?.rows?.length) return old;
  const sums = new Map(old?.sums), names = (t?.names ?? []).map((name) => { const { rows = [], is = [] } = sums.get(name) ?? {}, own = { rows: rows.slice(), is: is.slice() }; sums.set(name, own); return own; });
  const first = old?.at.length ?? 0;
  let at = (old?.at.at(-1) ?? 0) / 1000;
  return { sums, at: (old?.at ?? []).concat((t?.rows ?? []).map(([seconds, ...by], row) => {
    for (let i = 0; i < by.length; i += 2) { const s = names[by[i]]; s.is.push((s.is.at(-1) ?? 0) + by[i + 1]); s.rows.push(first + row); }
    return (at += seconds) * 1000;
  })) };
}

/** Each sum as it stood at a time, 0 for now: { name: number }. */
export function tallyAt({ at, sums }, t) {
  const row = t ? last(at, t) : at.length - 1, all = {};
  for (const [name, s] of sums) all[name] = s.is[last(s.rows, row)] ?? 0;
  return all;
}

/** The place of the last one that is not after `t`, -1 when all are. */
export function last(list, t, of = (x) => x) {
  let a = 0, b = list.length;
  while (a < b) { const m = (a + b) >> 1; if (of(list[m]) <= t) a = m + 1; else b = m; }
  return a - 1;
}

/** The moment that counts at a time, by its place. 0 or nothing for the time is now. */
export const momentAt = (course, t) => (t ? last(course.at, t) : course.many - 1);

/** What is counted: "ticket" while nobody has sized one, for then each counts as one, else "point". */
export function unitOf(course) {
  const i = course.many - 1, l = course.lines;
  return i < 0 || (l.guessed[i] === l.scope[i] && l.tickets[i] > 0) ? 'ticket' : 'point';
}

/** How the lines stood at a moment. */
export const linesAt = (course, i) => Object.fromEntries(Object.entries(course.lines).map(([name, list]) => [name, i < 0 ? 0 : list[i]]));

/** [{ day, at, to, ...lines }]: each day until a time, by the clock of the person, as it stood when it ended; the last one as it stood at that time. */
export function daysAt(course, t) {
  const all = [];
  for (const { day } of course.days) {
    const at = +new Date(`${day}T00:00`), next = new Date(at);
    if (t && at > t) break;
    next.setDate(next.getDate() + 1);
    all.push({ day, at, to: +next, ...linesAt(course, momentAt(course, t ? Math.min(t, next - 1) : next - 1)) });
  }
  return all;
}

/** How a ticket stood at a moment, null when it was not there. */
export function stoodAt(ticket, i) {
  const n = last(ticket.steps, i, (s) => s.from);
  return n < 0 || !ticket.steps[n].place ? null : ticket.steps[n];
}

/** All tickets that were there at a moment, as they stood. */
export function ticketsAt(course, i) {
  const all = [];
  for (const t of course.tickets) { const s = stoodAt(t, i); if (s) all.push({ ...t, ...s, since: course.at[s.from] }); }
  return all;
}

/** Of these (ticketsAt), the ones that somebody has begun and nobody has proven, each with when that was. */
export const begunOf = (course, tickets) => tickets.filter((t) => ['work', 'review', 'built'].includes(t.place))
  .map((t) => ({ ...t, begins: t.begun < 0 ? t.since : course.at[t.begun] }));

/** Of these, the proven ones in the order in which that happened. */
export const provenOf = (course, tickets, i) => tickets.filter((t) => t.place === 'proven').map((t) => ({ ...t, proven: sinceWhen(course, t, i) })).sort((a, b) => a.proven - b.proven);

/** Since when a ticket has been where it stands at a moment. A change of its size is no new place. */
export function sinceWhen(course, ticket, i) {
  let n = last(ticket.steps, i, (s) => s.from);
  if (n < 0) return 0;
  while (n > 0 && ticket.steps[n - 1].place === ticket.steps[n].place) n--;
  return course.at[ticket.steps[n].from];
}

/**
 * A line with at most a few points for each pixel, for one that has 50,000: of each pixel the first,
 * the lowest, the highest and the last, so it looks the same as with all of them.
 * `px` is the pixel of each moment. Gives [[x, value]] in order; the value holds until the next x.
 */
export function thinned(px, list) {
  const out = [], many = px.length;
  for (let n = 0; n < many;) {
    const at = px[n], from = list[n];
    let value = from, low = from, high = from, lowFirst = true;
    for (n++; n < many && px[n] === at; n++) {
      value = list[n];
      if (value < low) { low = value; lowFirst = false; }
      if (value > high) { high = value; lowFirst = true; }
    }
    out.push([at, from]);
    if (low < Math.min(from, value) || high > Math.max(from, value)) out.push(...(lowFirst ? [[at, low], [at, high]] : [[at, high], [at, low]]));
    if (value !== out.at(-1)[1]) out.push([at, value]);
  }
  return out;
}

/**
 * What a picture of the course from its first moment until a time needs: { most, left, scope, unproven, marks }.
 * It goes through all moments, so it is made once and kept with them: whoever comes back to the picture has
 * it already, and the time that goes on makes a new one only when that would move something by a quarter of a pixel.
 */
export function drawing(course, end, wide) {
  return kept(drawn, course, end, wide, (px) => {
    const { left, scope, built } = course.lines, marks = []; // where something happened, as many as can be told apart
    let most = 1;
    for (let i = 0; i < px.length; i++) {
      if (!marks.length || px[i] - marks.at(-1) >= 8) marks.push(px[i]);
      if (scope[i] > most) most = scope[i];
    }
    return { most, marks, left: thinned(px, left), scope: thinned(px, scope), unproven: thinned(px, left.map((n, i) => n - built[i])) };
  });
}
/** The places of a scale from 0 up: at most four above it, on numbers that one reads easily. */
export function steps(most) {
  const rough = Math.max(1, most / 4), ten = 10 ** Math.floor(Math.log10(rough));
  const step = [1, 2, 2.5, 5, 10].map((n) => n * ten).find((n) => n >= rough && Number.isInteger(n)) ?? 10 * ten;
  return Array.from({ length: Math.floor(most / step) }, (_, i) => (i + 1) * step);
}

/** The same for a picture that goes up: `left` is what is proven, and `unproven` that with what waits for its proof on it. */
export function climbing(course, end, wide) {
  return kept(climbed, course, end, wide, (px) => {
    const { proven, built, scope } = course.lines;
    return { ...drawing(course, end, wide), left: thinned(px, proven), unproven: thinned(px, proven.map((n, i) => n + built[i])) };
  });
}
const drawn = new WeakMap(), climbed = new WeakMap(), banded = new WeakMap();

function kept(of, course, end, wide, makes) {
  const begin = course.at[0], grain = Math.max(1, (end - begin) / wide / 4), step = 2 ** Math.floor(Math.log2(grain)), until = Math.ceil(end / step) * step;
  const old = of.get(course.at);
  if (old?.until === until && old.wide === wide) return old.is;
  const px = new Uint16Array(course.many), scale = wide / Math.max(until - begin, 60_000);
  for (let i = 0; i < px.length; i++) px[i] = Math.max(0, Math.min(wide, Math.round((course.at[i] - begin) * scale)));
  const is = makes(px);
  of.set(course.at, { until, wide, is });
  return is;
}

/** The same for how much stood where, one on the other: { most, edges }, the edges over what is proven, waits for its proof, is in work, and over all. */
export function bandsOf(course, end, wide) {
  return kept(banded, course, end, wide, (px) => {
    const { proven, built, work, review, scope } = course.lines;
    const edges = [proven, proven.map((n, i) => n + built[i]), proven.map((n, i) => n + built[i] + work[i] + review[i]), scope].map((edge) => thinned(px, edge));
    return { edges, most: Math.max(1, ...edges[3].map(([, n]) => n)) };
  });
}

/**
 * Who had which ticket in work between two times: [{ name, tickets, rows, bars: [{ number, title, from, to, open, row }] }], whoever
 * worked last first. Two bars of one agent that lie over each other in time are in two rows.
 */
export function lanesOf(course, from, to) {
  const lanes = new Map();
  for (const t of course.tickets) {
    let bar = null;
    for (let i = 0; i < t.steps.length; i++) {
      const s = t.steps[i], begins = course.at[s.from], ends = t.steps[i + 1] ? course.at[t.steps[i + 1].from] : Infinity;
      if (begins > to) break;
      const has = s.place === 'work' || s.place === 'review' ? s.name : '';
      if (!has || bar?.name !== has) bar = null;
      if (!has || (ends <= from && !bar)) continue;
      if (!bar) { bar = { number: t.number, title: t.title, name: has, from: Math.max(begins, from) }; lanes.set(has, [...(lanes.get(has) ?? []), bar]); }
      bar.to = Math.min(ends, to);
      bar.open = ends > to;
    }
  }
  return [...lanes].map(([name, bars]) => {
    const rows = [];
    for (const b of bars.sort((a, b) => a.from - b.from)) { const free = rows.findIndex((end) => end <= b.from); b.row = free < 0 ? rows.length : free; rows[b.row] = b.to; }
    return { name, bars, rows: rows.length, tickets: new Set(bars.map((b) => b.number)).size, last: Math.max(...rows) };
  }).sort((a, b) => b.last - a.last || a.name.localeCompare(b.name));
}
