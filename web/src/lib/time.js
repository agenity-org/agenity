// Round times for an axis, by the clock of the person: full hours, midnights, first days of a month.
const midnight = (d) => { if (+d !== d.setHours(0, 0, 0, 0)) d.setDate(d.getDate() + 1); }; // the next one

// The first round time at or after a moment and the one after it, each with the word of words/state.js that says it.
const STEPS = [
  ...[1, 2, 3, 6, 12].map((n) => ({ says: 'hour', from: (d) => { if (+d !== d.setMinutes(0, 0, 0)) d.setHours(d.getHours() + 1); d.setHours(Math.ceil(d.getHours() / n) * n); }, next: (d) => d.setHours(d.getHours() + n) })),
  { says: 'day', from: midnight, next: (d) => d.setDate(d.getDate() + 1) },
  ...[2, 3, 4, 7, 14, 21].map((n) => ({ says: 'date', from: midnight, next: (d) => d.setDate(d.getDate() + n) })),
  ...[1, 2, 3, 6, 12].map((n) => ({ says: 'month', from: (d) => { midnight(d); if (d.getDate() > 1) d.setMonth(d.getMonth() + 1, 1); }, next: (d) => d.setMonth(d.getMonth() + n) })),
];

/** [{ at, says }]: at most `most` of them. Between full hours a midnight says its date. */
export function ticksOfTime(begin, until, most) {
  let all = [];
  for (const step of STEPS) { // the closest ones that fit, counted as they really fall
    const at = new Date(begin);
    all = [];
    for (step.from(at); +at <= until && all.length <= most; step.next(at)) all.push({ at: +at, says: step.says === 'hour' && !at.getHours() ? 'date' : step.says });
    if (all.length <= most) break;
  }
  return all.slice(0, most);
}
