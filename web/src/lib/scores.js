// The scores of a project: how good it is on some axes from 0 to 100 (docs/adr/0047). The daemon makes them (internal/ledger/scores.go) and gives them with
// the course; here they are only looked up. What has no score is a gap with its reason, and never a zero.

/** The axes in the order of the chart. Each has an address of its own: #/score/security. */
export const AXES = ['plan', 'code', 'security', 'pace', 'tokens', 'proof', 'once'];

/** So many tickets are finished where that is too few for a colour (docs/adr/0081), else null. Of one of `now` its parts say it, of one of Home the daemon. */
export function fewOf(a) {
  const p = a.parts?.find((p) => p.part === 'once.tickets');
  return a.of ?? (p && p.score !== null && p.n < p.of ? p.n : null);
}

const ends = (day) => { const d = new Date(`${day}T00:00`); d.setDate(d.getDate() + 1); return +d; }; // by the clock of the person

/**
 * What the answer has under "scores", unpacked, behind the days that the page has (`old`); null while there are none.
 * now: [{ axis, score, held, low, gap, parts: [{ part, score, n, of, by, why, need, have, at, tool, data, tickets, many, doing }] }], score null for a gap.
 * days: the same for each day that is over, without what is behind the numbers, with { day, begins, ends, version }.
 */
export function unpackScores(answer, old = null) {
  if (!answer) return old;
  const rules = answer.rules ?? old?.rules ?? [], byVersion = new Map([...(old?.rules ?? []), ...rules].map((r) => [r.version, r]));
  const days = (answer.days ?? []).map(([day, version, scores, parts]) => {
    let n = 0;
    const axes = byVersion.get(version).axes.map((a, i) => ({
      axis: a.axis, score: scores[i],
      parts: a.parts.map(({ part }) => { const is = parts[n++]; return typeof is === 'string' ? { part, score: null, why: is } : { part, score: is[0], n: is[1], of: is[2] }; }),
    }));
    return { day, version, begins: +new Date(`${day}T00:00`), ends: ends(day), axes };
  });
  const all = (list) => list ?? [];
  return {
    now: all(answer.now).map((a) => ({ ...a, score: a.score ?? null, parts: a.parts.map((p) => ({ ...p, score: p.score ?? null, at: p.at ? +new Date(p.at) : 0, tickets: all(p.tickets), doing: all(p.doing), many: p.many ?? 0 })) })),
    days: [...(old?.days ?? []).filter((d) => !days.length || d.day < days[0].day), ...days],
    rules: [...byVersion.values()], changes: all(answer.changes), fell: answer.fell ?? null,
  };
}

/** The scores at a time, 0 for now: { axes, rule, day }. Of an earlier moment they are those of the last day that was over then, null when there is none. */
export function scoresAt(scores, t) {
  if (!scores?.now.length) return null;
  if (!t) return { axes: scores.now, rule: scores.rules.at(-1), day: null };
  const day = scores.days.findLast((d) => d.ends <= t);
  return day ? { axes: day.axes, rule: scores.rules.find((r) => r.version === day.version), day } : null;
}

/** The way of an axis: [{ at, day, score, parts, isNow }] for each day until a time, and now. `at` is where it stands in a chart: when the day ended. */
export function wayOf(scores, axis, t, now) {
  const all = [], of = (axes) => { const { score, parts } = axes.find((a) => a.axis === axis) ?? { score: null, parts: [] }; return { score, parts }; };
  for (const d of scores.days) if (!t || d.ends <= t) all.push({ at: d.ends, day: d.begins, ...of(d.axes) });
  if (!t) all.push({ at: Math.max(now, (all.at(-1)?.at ?? 0) + 1), day: now, isNow: true, ...of(scores.now) });
  return all;
}

/** The days on which something of an axis began to be counted in another way: [{ at, parts }], all of it when `parts` is empty. */
export function changesOf(scores, axis, t) {
  const is = new Set(scores.rules.at(-1).axes.find((a) => a.axis === axis)?.parts.map((p) => p.part)), all = new Map();
  for (const { day, part } of scores.changes) {
    const at = +new Date(`${day}T00:00`);
    if ((part && !is.has(part)) || (t && at > t)) continue;
    const was = all.get(day) ?? { day, at, parts: [], all: false };
    all.set(day, { ...was, parts: part ? [...was.parts, part] : was.parts, all: was.all || !part });
  }
  return [...all.values()];
}

/** A line with gaps: the pieces of it, each a list of points that follow each other. */
export function pieces(way) {
  const all = [];
  let last = null;
  for (const p of way) {
    if (p.score === null) { last = null; continue; }
    if (!last) all.push((last = []));
    last.push(p);
  }
  return all;
}
