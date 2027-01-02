// A course by hand, for the tests of the page and of the phone app. It reads no file, so both can have it.
export const REPO = 'https://github.com/example/app';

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
