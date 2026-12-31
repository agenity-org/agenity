// What a step says in one line and a second one, the same for every program (docs/adr/0069). What agents wrote stays as they wrote it.
import { w } from '../../words/index.js';
const t = w.team.step;

const SIGNS = {
  told: 'reply', thought: 'think', said: 'chat', gave: 'agents', asked: 'question', stopped: 'halt',
  file: 'text', search: 'find', web: 'look', ticket: 'board', known: 'library', command: 'terminal', agenity: 'plug', tool: 'plug', plan: 'task', merge: 'check', lesson: 'skill',
};
/** The sign before it. What it made has the one of the thing. */
export const signOf = (s) => (s.kind === 'made' && s.of === 'file' ? 'changes' : ['read', 'called', 'made'].includes(s.kind) ? SIGNS[s.of] : s.of === 'plan' ? SIGNS.plan : SIGNS[s.kind]) ?? 'info';

/** { title, more, thinks, wrong, needs } */
export function saysOf(s) {
  const tells = t[s.kind] ?? t.called;
  const [title, more] = tells(s);
  return {
    title: s.of === 'hidden' ? t.hidden : title, more: [more, s.ok === false ? s.why || t.failed : ''].filter(Boolean).join(' · '),
    thinks: s.kind === 'thought', wrong: s.ok === false || (s.kind === 'stopped' && !!s.title), needs: s.kind === 'asked',
  };
}

/** The steps under what somebody wrote to it: each message begins a part. [{ told, steps, took }], took in seconds. */
export function partsOf(steps, until) {
  const parts = [];
  for (const s of steps) {
    if (s.kind === 'told' || !parts.length) parts.push({ told: s.kind === 'told' ? s : null, steps: [], key: s.n });
    if (s.kind !== 'told') parts.at(-1).steps.push(s);
  }
  for (const [i, p] of parts.entries()) {
    const from = p.told ?? p.steps[0], to = parts[i + 1]?.told?.at, end = p.steps.at(-1);
    p.took = Math.max(0, ((end ? +new Date(end.at) + 1000 * (end.took ?? 0) : +new Date(to ?? until ?? from.at)) - +new Date(from.at)) / 1000);
  }
  return parts;
}
