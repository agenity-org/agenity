// What the stand-in for the daemon says about the limits (docs/adr/0080): some of them, one of each form. Which there are, and what each one steers, is
// proven in the daemon (internal/limits, internal/rules, internal/runtimehttp).
import type { Call, Says } from './call';

type Limit = { id: string; area: string; name: string; unit: string; shipped: number; least: number; most: number; looser: 'up' | 'down' | ''; means: string; all?: boolean; choices?: { value: number; name: string }[] };
const limit = (area: string, id: string, name: string, shipped: number, unit: string, most: number, looser: Limit['looser'], means: string, more: Partial<Limit> = {}): Limit => ({ id, area, name, unit, shipped, least: 1, most, looser, means, ...more });
const noOrYes = { least: 0, choices: [{ value: 0, name: 'no' }, { value: 1, name: 'yes' }] };
const LIMITS = [
  limit('You are asked', 'ask-first', 'You are asked before bigger work begins', 0, '', 1, 'down', 'Bigger work begins, and you read the plan meanwhile.', noOrYes),
  limit('You are asked', 'agents-ask', 'You are asked when an agent wants a yes or has a question', 0, '', 1, 'down', 'Agents reach people outside, spend money and delete on their own best answer, and you read it as a decision.', noOrYes),
  limit('You are asked', 'tools-ask', 'You are asked before a connected tool changes something', 0, '', 1, 'down', 'Agents use every connected tool on their own, also one that changes or deletes something.', noOrYes),
  limit('You are asked', 'steps-ask', 'You are asked before each run of a step with a key', 0, '', 1, 'down', 'A step that you have accepted runs without you, within its limits.', noOrYes),
  limit('You are asked', 'circles-ask', 'You are asked when the checks of a ticket fail again and again', 0, '', 1, 'down', 'The lead cuts such a ticket smaller, gives it to another agent or puts it aside, and you read that.', noOrYes),
  limit('You are asked', 'readers-ask', 'You are asked when nobody else can read or judge a change', 0, '', 1, 'down', 'Agenity starts a helper that reads, and without one the ticket waits.', noOrYes),
  limit('You are asked', 'proof-ask', 'You are asked when nobody else can look whether a ticket works', 0, '', 1, 'down', 'A helper looks, and work goes on upon a ticket at which nobody has looked.', noOrYes),
  limit('Quality', 'red-checks', 'Red checks in a row, then a ticket stands still', 3, 'times', 10, 'up', 'An agent tries longer before somebody looks at it, and that uses more tokens.'),
  limit('Quality', 'test-first', 'A builder waits for the test at most', 20, 'minutes', 240, '', ''),
  limit('Quality', 'test-changes', 'Who may allow that a test is changed', 0, '', 1, 'down', 'An agent can then allow it, and you do not see it before.', { least: 0, choices: [{ value: 0, name: 'Somebody who did not write it' }, { value: 1, name: 'Only you' }] }),
  limit('Quality', 'check-time', 'A check may take', 10, 'minutes', 240, 'up', 'A check that hangs keeps its place longer, and the others wait.', { all: true }),
  limit('Tokens', 'first-page', 'The first page of an agent has at most', 6000, 'letters', 20_000, 'up', 'Each agent reads more before it begins.'),
  limit('Tokens', 'models-day', 'Shared models cost at most', 10, '$ a day', 1000, 'up', 'More money can go in a day.', { all: true }),
  limit('Work', 'together', 'Agents at work at the same time', 5, 'agents', 50, 'up', 'More agents use the subscriptions at the same time.'),
  limit('Time', 'sprint-hours', 'A sprint lasts', 4, 'hours', 24, '', '', { least: 0, choices: [{ value: 0, name: 'No sprints' }, { value: 2, name: '2 hours' }, { value: 4, name: '4 hours' }, { value: 24, name: '24 hours' }] }),
];
const TECHNICAL = [['internal/runtime', 'pingEvery', '20 * time.Second', 'between two signs of life'], ['internal/runtime', 'maxFrame', '1 << 20', 'bytes of a packet'], ['internal/steps', 'mostOut', '64 << 10', 'bytes of what a step says'], ['internal/rest', 'later', '[]time.Duration{time.Hour, 24 * time.Hour}', 'the pauses between two tries'], ['cmd', 'talks', 'talker{ size: 4096, asks: func() bool { return true }… 863fa5dc', 'how others are heard']];

/** Its state: `api.of.limits` in a test. */
export const limits = () => ({
  set: {} as Record<string, Record<string, { is: number; was: number; by: string; at: string }>>, // what was changed, by project ('' for all) and limit
  told: [] as any[],
  may: true,
  no: '', // why nothing of this can be read
});

export function limitsSays(s: any, { method, path, query, body }: Call): Says {
  if (!path.startsWith('/rules/limits')) return undefined;
  const is = s.of.limits as ReturnType<typeof limits>, project: string = (method === 'GET' ? query.get('project') : body.project) ?? '';
  if (is.no) return [{ error: is.no }, 500];
  if (path.endsWith('/technical')) return [{ numbers: TECHNICAL.map(([where, name, value, what]) => ({ where, name, value, what })) }];
  const base = (l: Limit) => (project && is.set['']?.[l.id]?.is) || l.shipped, holds = (l: Limit) => is.set[l.all ? '' : project]?.[l.id]?.is ?? base(l);
  const mine = (is.set[project] ??= {}), says = (l: Limit, n: number) => l.choices?.find((c) => c.value === n)?.name ?? `${n} ${l.unit}`;
  const loosens = (l: Limit, to: number) => (l.looser === 'up' && to > holds(l)) || (l.looser === 'down' && to < holds(l));
  const answer = (): Says => [{
    project, areas: ['You are asked', 'Quality', 'Tokens', 'Work', 'Time'], technical: TECHNICAL.length, changed: Object.keys(mine).length, may: is.may,
    ...(project && { file: { path: '.agenity/rules/limits.md', waits: !!Object.keys(mine).length } }),
    limits: LIMITS.map((l) => {
      const set = mine[l.id], above = project && is.set['']?.[l.id];
      return { id: l.id, area: l.area, name: l.name, unit: l.unit, least: l.least, most: l.most, choices: l.choices, all: l.all, is: holds(l), ...(set ? { set: { base: String(base(l)), was: String(set.was), by: set.by, at: set.at } } : above && { above: { by: above.by, at: above.at } }) };
    }),
  }];
  if (method === 'GET') return answer();
  is.told.push(body);
  const one = LIMITS.find((l) => l.id === body.limit);
  if (path.endsWith('/back')) {
    const gone = LIMITS.filter((l) => mine[l.id] && (!body.limit || l === one)), loose = gone.filter((l) => loosens(l, base(l)));
    if (loose.length && !body.known) return [{ error: loose.map((l) => l.means).join(' '), loose: body.limit ? says(loose[0], base(loose[0])) : '' }, 409];
    for (const l of gone) delete mine[l.id];
    return answer();
  }
  if (!one) return [{ error: 'There is no such limit.' }, 409];
  if (!Number.isInteger(body.value) || body.value < one.least || body.value > one.most) return [{ error: `“${one.name}” is from ${one.least} to ${one.most}.` }, 409];
  if (loosens(one, body.value) && !body.known) return [{ error: one.means, loose: says(one, body.value) }, 409];
  if (body.value === base(one)) delete mine[one.id];
  else mine[one.id] = { is: body.value, was: holds(one), by: 'Ada', at: new Date().toISOString() };
  return answer();
}
