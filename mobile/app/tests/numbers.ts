// The numbers of the work (GET /api/v1/progress, docs/adr/0066), for the tests of Home: the four projects with which the page is
// tested too (web/tests/numbers.ts), so that both show the same.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fills, NOW, READER } from '../../../web/tests/numbers';
import type { State } from './agenity';
import { homes } from './projects';

export { NOW };
export const NAMES = ['reader', 'contract', 'website', 'notes'];
const HOUR = 3_600_000;
/** The scores of a project as the daemon makes them. */
const scoresOf = () => JSON.parse(readFileSync(join(__dirname, '../../../web/tests/scores.json'), 'utf8')).shop.answer.scores;
/** An Agenity with these projects, and nothing else that waits. as: other names for them, those that a test has already. */
export function counts(state: State, names = NAMES, as: Record<string, string> = {}) {
  const api = { of: { plan: {} as any }, course: {} as Record<string, any> }, called = (name: string) => as[name] ?? name;
  fills(api, names);
  const my = api.of.plan;
  state.numbers = { now: my.now, top: my.top, projects: Object.fromEntries(names.map((name) => [called(name), { ...my.projects[name], name: called(name) }])), then: null, fails: 0 };
  if (Object.keys(as).length) return;
  const { all, bookshop } = homes(), one = { ...bookshop, questions: [], approvals: [], look: [], news: [], decided: [], for_you: 0, names };
  state.homes = { all: { ...all, names, questions: [], look: [], news: [], decided: [], projects: names.map((name) => ({ ...all.projects[0], name })), work: [] }, ...Object.fromEntries(names.map((name) => [name, { ...one, name, work: [{ name: 'ann', team: name, model: 'Opus 5.5', step: 'Reads the plan', at: new Date(NOW - HOUR).toISOString() }] }])) };
  state.courses = { reader: { ...READER, scores: scoresOf() } };
  state.chats = [state.chats[0], ...names.map((team, i) => ({ id: `id-${team}`, name: ['ann', 'bob', 'cat', 'dan'][i], team, lead: true, unread: 0, last: { text: 'It goes on.', at: new Date(NOW - HOUR).toISOString() } }))];
}
/** What GET /api/v1/progress answers, as web/tests/stand-in/plan.ts does it. */
export function numbersOf(state: State, query: URLSearchParams): [number, object] {
  const my = state.numbers!, of = query.get('project'), at = query.get('at');
  if (my.fails) return [my.fails, { error: 'The daemon does not answer now.' }];
  if (of && !my.projects[of]) return [404, { error: `There is no project "${of}" any more.` }];
  const now = at ? Date.parse(at) : my.now, then = at ? my.then?.(now) : null, { visit: _, ...since } = my.top.since;
  const projects = Object.values(my.projects).filter((p) => !of || p.name === of).map((p) => ({ ...p, ...then?.projects?.[p.name] }));
  const all = { now: new Date(now).toISOString(), projects, ...my.top, ...(at ? { past: true, since } : {}) };
  return [200, of ? { ...all, together: undefined, without: undefined } : { ...all, days: undefined, finished: undefined, many: undefined }];
}
