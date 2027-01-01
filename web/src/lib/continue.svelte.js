// "Continue with ...": a person gives the work of one agent to another model, or to another program, at
// any moment (internal/runtime/continue_with.go). The daemon does it step by step and says at the
// agent where it stands ("continues").
import { asks } from './itself.svelte.js';
import words from '../words/works.js';

const at = (name) => `/api/v1/sessions/${encodeURIComponent(name)}/continue`;

/** What there is to go on with: { got: { now, options, role? } } or { trouble }. */
export const readOnto = (name) => asks('GET', at(name));
/** Lets the agent go on with this one, or with what its role says: { trouble, anyway }. trouble is '' when it begins, and with anyway in the next try it begins all the same. */
export async function continueWith(name, { program, model, account, asRole, place }, anyway = false) {
  const { trouble = '', anyway: again = false } = await asks('POST', at(name), { ...(place ? { place } : asRole ? { as_role: true } : { program, model, account }), ...(anyway && { anyway }) });
  return { trouble, anyway: again };
}

/** Whether a person can move this agent: not one from elsewhere, not a shell, and none of the two that change places. */
export const canContinue = (s) => !!s && !s.external && !['external-a2a', 'sovereign-shell'].includes(s.agent) && !['next', 'before'].includes(s.shift);

/** Where an agent stands that goes on with another model or in another place, '' for every other one. */
export function stepOf(s) {
  const to = s?.continues?.with, place = s?.continues?.place, w = words.continue;
  if (place) {
    const goes = place === 'here' ? w.comesBack : w.moves;
    return goes[s.continues.step] ?? goes.soon;
  }
  return to ? (w.step[s.continues.step] ?? w.step.soon)(to) : '';
}

// The agent for which a person is asked. Whoever wants it asks here, the dashboard shows it.
let whom = $state('');
export const asksOnto = () => whom;
export const askOnto = (name = '') => { whom = name; };
