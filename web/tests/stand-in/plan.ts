// What the stand-in for the daemon says about the plan and what came in (docs/adr/0066). Asked before everything else: see call.ts.
import type { Call, Says } from './call';

/** Its state: `api.of.plan` in a test. */
export const plan = () => ({
  projects: {} as Record<string, any>, // what it says of a project instead of what its course gives
  top: {} as Record<string, any>, // and beside the projects
  then: null as null | ((at: number) => any), // of a moment that is over: { projects, ...top }
  now: 0, // the moment it answers at, 0 for the clock
  asked: [] as string[],
  zone: undefined as number | undefined, // so many hours the clock of the page is before Greenwich; else it is the clock of who runs the tests
  late: 0, // so many milliseconds until it answers
  fails: 0, // it answers with this status
});

const DAY = 864e5;
const midnight = (now: number, zone?: number) => {
  if (zone !== undefined) return Math.floor((now + zone * 36e5) / DAY) * DAY - zone * 36e5;
  return new Date(now).setHours(0, 0, 0, 0);
};

/** The numbers of a project as they follow from its course until a moment. How the ledger counts them its own tests prove (internal/ledger/plan_test.go). */
export function numbersFrom(name: string, answer: any, now: number, since: Record<string, string>) {
  const c = answer?.course, l: Record<string, number[]> = Object.fromEntries(Object.entries<number[]>(c?.lines ?? {}).map(([key, more]) => { let sum = 0; return [key, more.map((n) => (sum += n))]; }));
  let at = (c?.from ?? 0) * 1000;
  const times: number[] = (c?.at ?? []).map((s: number) => (at += s * 1000)), n = times.filter((t) => t <= now).length;
  if (!n) return { name, unit: 'points', trouble: 'none', of: 0, done: 0, left: 0, tickets: [0, 0] };
  const line = (key: string, when: number) => { const i = times.filter((t) => t <= when).length - 1; return i < 0 ? 0 : l[key]?.[i] ?? 0; };
  const own = l.guessed?.[n - 1] === l.scope[n - 1], begin = times[0];
  const moved = Object.fromEntries(Object.entries(since).map(([id, from]) => {
    const past = Date.parse(from), done = line('proven', now) - line('proven', past), left = line('left', now) - line('left', past);
    return [id, { done, came: Math.max(0, left + done), out: 0, sized: 0, left, tickets: Math.ceil(Math.max(0, left + done) / 3), kinds: [] }];
  }));
  return {
    name, unit: own ? 'tickets' : 'points', of: line('scope', now), done: line('proven', now), left: line('left', now), tickets: [line('done', now), line('tickets', now)],
    line: { from: new Date(begin).toISOString(), to: new Date(now).toISOString(), left: Array.from({ length: 48 }, (_, i) => line('left', begin + ((now - begin) * i) / 47)) },
    moved, end: line('left', now) === 0 ? { is: 'done' } : answer.when?.likely ? { is: 'date', likely: answer.when.likely, safe: answer.when.safe } : { is: 'early' },
    first_plan: { is: 'today', at: new Date(midnight(now) + DAY).toISOString(), sized: 3, tickets: 3 }, velocity: { hours: 4, last: [], mean: 0 }, scores: [], price: { tokens: 0, points: 0, used: 0 },
  };
}

export function planSays(s: any, { path, query, res }: Call): Says {
  if (path !== '/progress') return undefined;
  const my = s.of.plan, names = [...new Set([...s.sessions.map((x: any) => x.team).filter(Boolean), ...Object.keys(s.rights ?? {})])].sort() as string[], of = query.get('project');
  my.asked.push(query.toString());
  const answer = (): [unknown, number?] => {
    if (my.fails) return [{ error: 'The daemon does not answer now.' }, my.fails];
    if (of !== null && !names.includes(of)) return [{ error: `There is no project "${of}" any more.` }, 404];
    const at = Date.parse(query.get('at') ?? '') || 0, now = at || my.now || s.now?.() || Date.now();
    const since: Record<string, string> = Object.fromEntries(Object.entries({ visit: now - DAY, today: midnight(now, my.zone), week: now - 7 * DAY }).filter(([id]) => !at || id !== 'visit').map(([id, t]) => [id, new Date(t).toISOString()]));
    const then = at ? my.then?.(at) : null;
    const projects = names.filter((x) => of === null || x === of).map((x) => {
      const course = typeof s.course[x] === 'function' ? {} : s.course[x]; // such a one counts how often it is asked
      return { ...numbersFrom(x, course, now, since), ...(at ? then?.projects?.[x] : my.projects[x]) };
    });
    return [{ now: new Date(now).toISOString(), past: at ? true : undefined, since, first_visit: undefined, projects, price: { tokens: 0, points: 0, used: 0 }, waits: at ? undefined : s.home[of ?? '']?.waits, ...my.top, ...(then ? { ...then, projects } : {}) }];
  };
  if (!my.late) return answer();
  setTimeout(() => { const [body, status = 200] = answer(); res.writeHead(status, { 'content-type': 'application/json' }); res.end(JSON.stringify(body)); }, my.late);
  return true;
}
