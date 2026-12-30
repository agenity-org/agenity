// "Continue with ...": a person gives the work of one agent to another model, or to another program, at
// any moment (internal/runtime/continue_with.go). The daemon does it step by step and says at the
// agent where it stands ("continues").
import { asks } from './itself.svelte.js';

const at = (name) => `/api/v1/sessions/${encodeURIComponent(name)}/continue`;

/** What there is to go on with: { got: { now, options, role? } } or { trouble }. */
export const readOnto = (name) => asks('GET', at(name));
/** Lets the agent go on with this one, or with what its role says. '' when it begins, else why not. */
export async function continueWith(name, { program, model, account, asRole }) {
  return (await asks('POST', at(name), asRole ? { as_role: true } : { program, model, account })).trouble || '';
}

/** Whether a person can move this agent: not one from elsewhere, not a shell, and none of the two that change places. */
export const canContinue = (s) => !!s && !s.external && !['external-a2a', 'sovereign-shell'].includes(s.agent) && !['next', 'before'].includes(s.shift);

/** Where an agent stands that goes on with another model, '' for every other one. */
export function stepOf(s) {
  const to = s?.continues?.with;
  return to ? { note: `Writes its note, then goes on as ${to}`, starts: `${to} starts`, reads: `${to} reads the note, then takes over` }[s.continues.step] ?? `Goes on as ${to} soon` : '';
}

// The agent for which a person is asked. Whoever wants it asks here, the dashboard shows it.
let whom = $state('');
export const asksOnto = () => whom;
export const askOnto = (name = '') => { whom = name; };
