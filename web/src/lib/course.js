// The course of a project: how it stood at each moment since its first ticket. The daemon counts
// (internal/ledger, docs/adr/0037) and gives all moments in one answer, GET /api/v1/teams/{name}/course.
// Here they are only looked up: nothing in this file knows what a point or a proof is.

/** The answer, unpacked: each line is there written as differences from one moment to the next. */
export function unpack(answer) {
  const c = answer?.course ?? {}, n = c.at?.length ?? 0;
  const running = (list, first = 0) => { const all = new Float64Array(n); let is = first; for (let i = 0; i < n; i++) all[i] = is += list?.[i] ?? 0; return all; };
  const at = running(c.at, c.from ?? 0).map((s) => s * 1000);
  const lines = Object.fromEntries(Object.entries(c.lines ?? {}).map(([name, list]) => [name, running(list)]));
  const late = new Map();
  for (let i = 0; i < (c.late?.length ?? 0); i += 2) late.set(c.late[i], c.late[i + 1] * 1000);
  const cards = new Map((answer?.cards ?? []).map((k) => [k.number, k]));
  const who = (i) => ({ name: c.names[i]?.[0] ?? '', model: c.names[i]?.[1] ?? '' });
  const tickets = (c.ways ?? []).map(([number, type, ...rest]) => {
    const steps = [];
    let from = 0;
    for (let i = 0; i < rest.length; i += 6) {
      from += rest[i];
      steps.push({ from, place: c.places[rest[i + 1]], points: rest[i + 2], guessed: !!rest[i + 3], back: rest[i + 4], ...who(rest[i + 5]) });
    }
    return { number, type: c.types[type] || 'story', title: cards.get(number)?.title ?? '', url: cards.get(number)?.url ?? '', steps };
  });
  const own = new Set(c.own ?? []);
  for (const t of tickets) if (own.has(t.number)) t.own = true; // Agenity itself has put it there, and it counts apart
  tickets.forEach((t, i) => { t.begun = c.begun?.[i] ?? -1; });
  const w = answer?.when ?? {}, when = w.likely || w.no ? { ...w, ends: w.ends ?? [], held: w.held ?? 0, of: w.of ?? 0, hours: w.hours ?? 0, done: w.done ?? 0 } : null;
  if (when) for (const key of ['at', 'likely', 'safe', 'since']) when[key] = w[key] ? +new Date(w[key]) : 0;
  return {
    /** When it is done, or why nobody can say (internal/ledger/when.go). null when nothing is left. */
    when,
    many: n, at, lines, tickets, days: answer?.days ?? [], error: answer?.error ?? '', asOf: answer?.as_of ? +new Date(answer.as_of) : 0,
    server: answer?.server ?? '', repo: answer?.repo ?? '', estimated: !!answer?.estimated,
    byNumber: new Map(tickets.map((t) => [t.number, t])),
    /** In work now, and nobody works on them (internal/runtimehttp/alone.go), each with one reason. */
    alone: (answer?.alone ?? []).map((a) => ({ ...a, since: a.since ? +new Date(a.since) : 0, until: a.until ? +new Date(a.until) : 0 })),
    /** What moves no line (internal/ledger/tally.go), for tallyAt; and what a person reads for a model. */
    checks: tally(answer?.checks), cost: tally(answer?.cost), took: tally(answer?.took), models: answer?.models ?? {},
    /** What happened at a moment. */
    event: (i) => ({ i, at: at[i], happened: at[i] - (late.get(i) ?? 0), kind: c.kinds[c.kind[i]], ticket: c.ticket[i], byPerson: c.by[i] === 1, ...who(c.by[i]) }),
  };
}

/** Sums with times of their own, unpacked: { at, sums: Map of a name to the rows that changed it and what it was from then on }. */
function tally(t) {
  const sums = new Map((t?.names ?? []).map((name) => [name, { rows: [], is: [] }])), names = [...sums.values()];
  let at = 0;
  return { sums, at: (t?.rows ?? []).map(([seconds, ...by], row) => {
    for (let i = 0; i < by.length; i += 2) { const s = names[by[i]]; s.is.push((s.is.at(-1) ?? 0) + by[i + 1]); s.rows.push(row); }
    return (at += seconds) * 1000;
  }) };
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
 * It goes through all moments, so it is made once and kept with the course: whoever comes back to the picture has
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
const drawn = new WeakMap(), banded = new WeakMap();

function kept(of, course, end, wide, makes) {
  const begin = course.at[0], grain = Math.max(1, (end - begin) / wide / 4), step = 2 ** Math.floor(Math.log2(grain)), until = Math.ceil(end / step) * step;
  const old = of.get(course);
  if (old?.until === until && old.wide === wide) return old.is;
  const px = new Uint16Array(course.many), scale = wide / Math.max(until - begin, 60_000);
  for (let i = 0; i < px.length; i++) px[i] = Math.max(0, Math.min(wide, Math.round((course.at[i] - begin) * scale)));
  const is = makes(px);
  of.set(course, { until, wide, is });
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
