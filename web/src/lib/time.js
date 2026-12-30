// Round times for an axis, by the clock of the person: full hours, midnights, first days of a month.
const HOUR = 3_600_000, DAY = 24 * HOUR;
const midnight = (d) => d.setHours(0, 0, 0, 0);

// Each with the word of words/state.js that says it.
const STEPS = [
  ...[1, 2, 3, 6, 12].map((n) => ({ long: n * HOUR, says: 'hour', from: (d) => { d.setMinutes(0, 0, 0); d.setHours(Math.ceil(d.getHours() / n) * n); }, next: (d) => d.setHours(d.getHours() + n) })),
  { long: DAY, says: 'day', from: midnight, next: (d) => d.setDate(d.getDate() + 1) },
  ...[2, 7, 14].map((n) => ({ long: n * DAY, says: 'date', from: midnight, next: (d) => d.setDate(d.getDate() + n) })),
  ...[1, 2, 3, 6, 12].map((n) => ({ long: 30.5 * n * DAY, says: 'month', from: (d) => { d.setDate(1); midnight(d); }, next: (d) => d.setMonth(d.getMonth() + n) })),
];

/** [{ at, says }]: at most `most` of them, none at a side where its word has no room. */
export function ticksOfTime(begin, end, most) {
  const span = end - begin, step = STEPS.find((s) => span / s.long <= most) ?? STEPS.at(-1), at = new Date(begin), all = [];
  for (step.from(at); +at <= end - span * 0.04; step.next(at)) if (+at >= begin) all.push({ at: +at, says: step.says });
  return all;
}
