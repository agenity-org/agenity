// What the charts of a project show, from the tickets at its Git server (GET
// /api/v1/teams/{name}/progress). Nothing is stored: the points are a label at each ticket,
// and the times are when it was made and closed.

const HOUR = 3_600_000, DAY = 24 * HOUR;

// The steps in time that a project can be cut into, all at the full hour of the person's clock.
const STEPS = [
  { id: 'hour', name: 'hour', long: HOUR, from: (d) => d.setMinutes(0, 0, 0), next: (d) => d.setHours(d.getHours() + 1) },
  { id: 'part', name: '6 hours', long: 6 * HOUR, from: (d) => d.setHours(d.getHours() - (d.getHours() % 6), 0, 0, 0), next: (d) => d.setHours(d.getHours() + 6) },
  { id: 'day', name: 'day', long: DAY, from: (d) => d.setHours(0, 0, 0, 0), next: (d) => d.setDate(d.getDate() + 1) },
  { id: 'week', name: 'week', long: 7 * DAY, from: (d) => { d.setHours(0, 0, 0, 0); d.setDate(d.getDate() - ((d.getDay() + 6) % 7)); }, next: (d) => d.setDate(d.getDate() + 7) },
  { id: 'month', name: 'month', long: 30 * DAY, from: (d) => { d.setHours(0, 0, 0, 0); d.setDate(1); }, next: (d) => d.setMonth(d.getMonth() + 1) },
];
const MOST_BARS = 14;

/**
 * The state of the work and its way there.
 *   unit      "points", or "tickets" while nobody has estimated one
 *   left      [{ at, left, change }]: a step at each time that something changed
 *   speed     [{ from, to, done }]: what was done in each part of the time; `each` names a part
 *   pace      what is done in one part, over the last full ones; 0 while there are not enough
 */
export function progress(tickets, now = Date.now()) {
  const real = tickets.filter((t) => !t.dropped && (t.closed_at || t.column !== 'parked'));
  const unit = real.some((t) => t.points) ? 'points' : 'tickets';
  const size = (t) => (unit === 'points' ? t.points || 0 : 1);
  const counted = real.filter(size);
  const all = counted.reduce((n, t) => n + size(t), 0);
  const done = counted.reduce((n, t) => n + (t.closed_at ? size(t) : 0), 0);
  const p = {
    unit, all, done, open: all - done, tickets: real.length, ready: real.filter((t) => t.closed_at).length,
    without: real.length - counted.length, parked: tickets.filter((t) => t.column === 'parked' && !t.closed_at).length,
    left: [], speed: [], each: '', pace: 0, ends: 0,
  };
  if (!counted.length) return p;

  const changes = counted.flatMap((t) => [{ at: +new Date(t.created), by: size(t) }, ...(t.closed_at ? [{ at: +new Date(t.closed_at), by: -size(t) }] : [])]).sort((a, b) => a.at - b.at);
  let left = 0;
  for (const c of changes) {
    left += c.by;
    const last = p.left.at(-1);
    if (last?.at === c.at) { last.left = left; last.change += c.by; } else p.left.push({ at: c.at, left, change: c.by });
  }
  const begin = p.left[0].at;
  now = Math.max(now, p.left.at(-1).at);

  const step = STEPS.find((s) => (now - begin) / s.long <= MOST_BARS - 1) || STEPS.at(-1);
  p.each = step.name;
  const at = new Date(begin);
  step.from(at);
  while (+at <= now) {
    const from = +at;
    step.next(at);
    p.speed.push({ from, to: +at, done: counted.reduce((n, t) => n + (t.closed_at && +new Date(t.closed_at) >= from && +new Date(t.closed_at) < +at ? size(t) : 0), 0) });
  }
  // The part that runs now is not over, so it does not count for the pace.
  const full = p.speed.slice(0, -1).slice(-4);
  if (full.length >= 2) p.pace = full.reduce((n, s) => n + s.done, 0) / full.length;
  if (p.pace > 0 && p.open > 0) p.ends = now + (p.open / p.pace) * step.long;
  return p;
}

/** Round numbers for an axis from 0: at most five, the last one not below `most`. */
export function ticks(most) {
  if (!(most > 0)) return [0, 1];
  const rough = most / 4, ten = 10 ** Math.floor(Math.log10(rough));
  const step = Math.max(1, [1, 2, 5, 10].map((n) => n * ten).find((n) => n >= rough));
  return Array.from({ length: Math.ceil(most / step) + 1 }, (_, i) => i * step);
}

/** What the agents of the project have used, for each point that is done. */
export function costs(agents, done) {
  const sum = (key) => agents.reduce((n, a) => n + (a[key] || 0), 0);
  const c = { paid: sum('usd_used'), worth: sum('worth_usd'), tokens: sum('tokens') };
  return { ...c, all: c.paid + c.worth, each: done ? (c.paid + c.worth) / done : 0, tokensEach: done ? c.tokens / done : 0 };
}
