// What the answers of State are made of (docs/adr/0037): chosen and put in order from a course (course.js). The daemon has
// counted all of it. What a person reads stands in words/state.js. The page and the phone app show the same from here.
import { begunOf, tallyAt } from './course.js';

/** The sums whose name begins so, by the rest of their name, the largest first: [[name, n]]. */
export const named = (sums, from) => Object.entries(sums).filter(([name, n]) => n && name.startsWith(from)).map(([name, n]) => [name.slice(from.length), n]).sort((a, b) => b[1] - a[1]);

/**
 * What is begun and not proven, each with its age, the oldest first; before that what nobody works on, and before all what
 * waits for the person. Who worked on what is known only of now.
 */
export function stillOf(course, tickets, at, now) {
  const alone = new Map(at ? [] : course.alone.map((a) => [a.ticket, a])), first = (k) => (k.alone?.needs ? 2 : k.alone ? 1 : 0);
  return begunOf(course, tickets).map((k) => ({ ...k, age: Math.max(0, (at || now) - k.begins), alone: alone.get(k.number) })).sort((a, b) => first(b) - first(a) || b.age - a.age);
}

/** What each day (daysAt) has proven: [{ at, value }]. Below 0 more came back than was proven. */
export const provedOf = (days) => days.map((d, i) => ({ at: d.at, value: d.proven - (days[i - 1]?.proven ?? 0) }));

/** What it took, in tokens: { sums, used, models: [{ id, each, points }], uses: [[name, n]] }. The model that took the least for a point comes first. */
export function costOf(course, at) {
  const sums = tallyAt(course.cost, at);
  const models = named(sums, 'model.').map(([id, n]) => ({ id, points: sums[`points.${id}`] ?? 0, each: n / sums[`points.${id}`] })).filter((m) => m.points).sort((a, b) => a.each - b.each);
  return { sums, models, used: (sums.proven ?? 0) + (sums.open ?? 0) + (sums.dropped ?? 0) + (sums.none ?? 0), uses: named(sums, 'activity.') };
}

/** How long the proven ones took: { timed, spans: [[seconds, n]], sizes: [{ points, ms, many }], rises, handed: [[why, n]] }, from the first span that has one to the last. */
export function tookOf(course, at, lengths) {
  const sums = tallyAt(course.took, at), all = lengths.map((s) => [s, sums[`within.${s}`] ?? 0]);
  const sizes = named(sums, 'middle.').map(([size, s]) => ({ points: +size, ms: s * 1000, many: sums[`size.${size}`] })).sort((a, b) => a.points - b.points);
  return {
    timed: all.reduce((n, [, many]) => n + many, 0), spans: all.slice(all.findIndex(([, n]) => n), all.findLastIndex(([, n]) => n) + 1),
    sizes, rises: sizes.every((s, i) => !i || s.ms > sizes[i - 1].ms), handed: named(sums, 'handed.'),
  };
}

/**
 * When the possible courses end, in at most so many bars of whole hours: { bars: [{ from, to, many }], span, likely, safe }, all
 * in hours from when.at. Some courses can take very long: it goes until nearly all have ended, and never ends before the safe date.
 */
export function endsOf(when, most) {
  const HOUR = 3_600_000, likely = (when.likely - when.at) / HOUR, safe = (when.safe - when.at) / HOUR;
  const until = Math.max(1, safe, when.ends[Math.floor(when.ends.length * 0.97)]), size = Math.max(1, Math.ceil(until / most));
  const bars = Array.from({ length: Math.ceil((until + 0.01) / size) }, (_, i) => ({ from: i * size, to: (i + 1) * size, many: 0 }));
  for (const end of when.ends) { const bar = bars[Math.max(0, Math.ceil(end / size) - 1)]; if (bar) bar.many++; }
  return { bars, span: bars.length * size, likely, safe };
}
