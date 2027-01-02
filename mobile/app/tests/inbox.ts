// The Inbox of the Agenity of the tests (internal/runtimehttp/inbox.go): what its Home says that waits for the person, what waits for
// a yes, and what a test lays into it. It says what stands in a list, in which order and how many, as the real one does.
import type { State } from './agenity';

const GROUPS = ['waits', 'time', 'read', 'later'], ACTS = ['question', 'approval', 'task'];
/** All that the person has not dealt with. */
function every(state: State): any[] {
  const of = (x: any) => ({ id: x.id, project: x.team, from: x.from, at: x.at, ticket: x.ticket, title: x.text, text: x.text, shown: `as-${x.id}`, path: [{ what: 'asked', who: x.from, at: x.at }, { what: 'came', at: x.at }] });
  const home = state.homes.all;
  return [
    ...state.asks.map((a) => ({ group: 'waits', path: [], ...a })),
    ...home.questions.map((q: any) => ({ ...of(q), kind: 'question', form: q.choices ? 'one' : 'text', acts: true, back: true, why: q.why, meanwhile: q.meanwhile, choices: q.choices, group: q.ticket ? 'waits' : 'time', ...(q.ticket ? { holds: { tickets: 1, points: 3 } } : {}) })),
    ...home.look.map((l: any) => ({ ...of(l), kind: 'look', form: 'keep', files: l.files, group: 'read', unread: true })),
    ...state.inbox,
  ].map((i) => ({ ...i, ...state.did[i.id] }));
}
export const itemOf = (state: State, id: string) => every(state).find((i) => i.id === id) ?? state.done.find((i) => i.id === id);
function counts(all: any[]) {
  const open = all.filter((i) => i.kind !== 'asked' && i.group && i.group !== 'later'), kinds: Record<string, number> = {};
  for (const i of open) kinds[i.kind] = (kinds[i.kind] ?? 0) + 1;
  return { open: open.length, asked: all.filter((i) => i.kind === 'asked').length, kinds };
}
export const countsOf = (state: State) => counts(every(state));
const time = (i: any) => Date.parse(i.ended ?? i.at);

/** GET /api/v1/inbox */
export function listOf(state: State, q: URLSearchParams) {
  const show = q.get('show') ?? 'open', project = q.get('project'), kind = q.get('kind'), before = q.get('before');
  const ours = (i: any) => project === null || i.project === project, all = every(state).filter(ours), groups: Record<string, number> = {};
  const stands = (i: any) => (show === 'asked' ? i.kind === 'asked' : i.kind !== 'asked' && !!i.group && (!q.get('on') || i.group !== 'later'));
  let items = (show === 'done' ? state.done.filter(ours) : all.filter(stands)).filter((i) => !kind || i.kind === kind);
  const many = items.length, page = show === 'open' ? many : 3;
  for (const i of items) if (show === 'open') groups[i.group] = (groups[i.group] ?? 0) + 1;
  items.sort((a, b) => (show === 'open' ? GROUPS.indexOf(a.group) - GROUPS.indexOf(b.group) : 0) || time(b) - time(a));
  if (before) items = items.filter((i) => time(i) < Date.parse(before));
  return { items: items.slice(0, page), more: items.length > page, all: many, groups, counts: counts(all) };
}
/** It is over: an answer is given, or it was read. */
function over(state: State, id: string, how: string, said = '', chose?: string[]) {
  state.done = [{ ...itemOf(state, id), acts: false, group: undefined, unread: false, how, says: said, said, chose, ended: new Date().toISOString() }, ...state.done.filter((i) => i.id !== id)];
  state.asks = state.asks.filter((a) => a.id !== id);
  state.inbox = state.inbox.filter((a) => a.id !== id);
  for (const h of Object.values(state.homes)) for (const list of ['questions', 'look']) h[list] = h[list].filter((x: any) => x.id !== id);
}
/** POST /api/v1/inbox/{id}/{what}: the status, and what the daemon says to it. */
export function does(state: State, id: string, what: string, given: any): [number, object] {
  const is = itemOf(state, id), { id: _, zone: __, ...says } = given;
  if (!is) return [404, { error: 'This is not there any more.' }];
  if (what !== 'read') state.gave.push({ id, ...(what === 'answer' ? {} : { what }), ...says });
  if (state.refuses) return [409, { error: state.refuses }];
  if (what === 'answer') { over(state, id, 'answered', [given.choices?.join(', '), given.text, given.number, given.date].filter((x) => x !== undefined).join(': '), given.choices); return [201, { item: itemOf(state, id) }]; }
  const now = (state.did[id] ??= {});
  if (what === 'say') now.thread = [...(is.thread ?? []), { id: given.id, me: true, text: given.text, at: new Date().toISOString() }];
  if (what === 'read') { now.unread = false; if (!ACTS.includes(is.kind) && is.kind !== 'asked' && is.form !== 'keep' && !is.choices?.length) over(state, id, 'read'); }
  if (what === 'later') Object.assign(now, given.until ? { later: given.until, group: 'later' } : { later: undefined, group: is.holds ? 'waits' : 'time' });
  return [200, itemOf(state, id)];
}
