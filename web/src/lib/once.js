// How much of the work of a project was not done again (docs/adr/0081). The daemon counts it (internal/ledger/again.go); here it becomes parts of 100.

/** Of 100 tokens: { first, checks, again }, together 100. null while none was used. */
export function partsOf(once) {
  const all = once ? once.first + once.checks + once.again : 0;
  if (!all) return null;
  const go = Math.round((100 * (all - once.again)) / all), checks = Math.min(go, Math.round((100 * once.checks) / all));
  return { first: go - checks, checks, again: 100 - go };
}

/** The colour of it, by the numbers of the project: none while too few tickets are finished to judge by them. */
export function toneOf(once, { few, tell, stop }) {
  const all = once.first + once.checks + once.again, over = (n) => 100 * once.again > n * all;
  return !all || once.tickets < few ? '' : over(stop) ? 'bad' : over(tell) ? 'late' : 'good';
}
