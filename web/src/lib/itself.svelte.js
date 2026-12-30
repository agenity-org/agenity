// Agenity itself beside the agents (docs/adr/0019): it runs as one of them, and is in no list of
// them. The daemon says of it apart from the others how it runs (GET /api/v1/sessions, "itself").
import { runsOn } from './chats.svelte.js';
import { sentence } from './lifecycle.js';

/** Its name. No agent can have it. */
export const ITSELF = 'Agenity';
export const isItself = (name) => name === ITSELF;
const API = '/api/v1/itself';

let is = $state.raw(null);
/** How it runs now, null where there is none. The dashboard reads it with the agents. */
export const seenItself = () => is;
export const setItself = (now) => { is = now || null; };

/** What it does, in words for the person. */
export const stateOf = (s) => (s.state === 'off' ? `It cannot answer now: ${s.why}`
  : { works: 'It answers at the moment', starts: 'It is starting' }[s.state] ?? 'Ready');
/** The word for a model that nobody has put to the questions of docs/adr/0019 yet. */
export const UNTRIED = 'not tried yet for this';
/** On what it runs: its program, its model, and the subscription or the source of the model. */
export const onWhat = (s) => [runsOn(s) || 'Above all your projects', s.untried && UNTRIED].filter(Boolean).join(' · ');
/** How much of its subscription is used, '' when nobody knows. */
export const usedOf = (s) => (s.used == null ? '' : `${Math.round(s.used)}% used`);
/** The same, with when it is fresh again. */
export function untilOf(s) {
  const fresh = new Date(s.reset);
  const today = fresh.toDateString() === new Date().toDateString();
  const when = s.used >= 1 && s.reset ? `, fresh again ${fresh.toLocaleString([], { ...(today ? {} : { weekday: 'long' }), hour: '2-digit', minute: '2-digit' })}` : '';
  return usedOf(s) + when;
}
/** What it does and how much is used, in one line. */
export const nowOf = (s) => [stateOf(s), usedOf(s)].filter(Boolean).join(' · ');
/** What an answer of a model costs, about. */
export function costOf(usd) {
  if (!usd) return '';
  return `about $${usd < 0.01 ? usd.toPrecision(1) : usd.toFixed(2)} an answer`;
}

/** One call: { got } or { trouble }, in words for the person. */
export async function asks(method, path, body) {
  try {
    const r = await fetch(path, { method, ...(body ? { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) } : {}) });
    const got = await r.json().catch(() => ({}));
    return r.ok ? { got } : { trouble: sentence(got.error) || `This did not work (${r.status}). Try again.` };
  } catch {
    return { trouble: 'No connection to Agenity. Try again.' };
  }
}
/** The models that there are for it, and what it did without a program: { got: { options, steps } } or { trouble }. */
export const readItself = () => asks('GET', API);
/** Lets it answer on this one from the next message on. */
export async function chooseModel({ program, model }) {
  const a = await asks('PUT', API, { program, model });
  if (a.got?.itself) is = a.got.itself;
  return a.trouble || '';
}

// The question on which model it answers. Whoever wants it asks here, the dashboard shows it.
let asked = $state(false);
export const asksModel = () => asked;
export const askModel = (yes = true) => { asked = yes; };
