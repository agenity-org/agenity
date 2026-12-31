import { makerOf } from './signIn.js';

// Why an agent does not answer (GET /api/v1/sessions, halt): the sign-in to its subscription has
// ended, the plan's limit is reached, or its account does not have its model. '' for every other agent. One that waits for a
// sign-in to start has a halt, too.
export function agentHalt(s) {
  if (!s?.halt || s.exited || s.live === false && !s.coming_back || s.unknown) return '';
  return s.halt.kind === 'limit' ? `Limit reached, free again ${clock(s.halt.until)}` : s.halt.kind === 'model' ? 'Its model is not there' : s.halt.kind === 'plan' ? 'Its subscription is refused' : 'Sign-in ended';
}

/** Only this person can end that: they sign in again, pay, or connect another one. */
export const needsYou = (s) => !!agentHalt(s) && ['sign_in', 'plan'].includes(s.halt.kind) || s?.far?.state === 'sign_in' && !s.exited;

// What that means for the person who looks at the agent.
export function haltAdvice(s) {
  if (!agentHalt(s)) return '';
  if (s.halt.kind === 'model') return `Its account has no model "${s.stat_sheet?.model_tier ?? ''}". Its lead was told. An agent on another model can take its place.`;
  if (s.halt.kind === 'plan') return `${makerOf(s)} refuses its subscription: it has ended, or a payment is due. Pay it at the maker, or connect another one under Settings, Accounts.`;
  return s.halt.kind === 'limit'
    ? `${agentHalt(s)}. The agent goes on by itself then.`
    : `Its ${makerOf(s)} sign-in has ended. The agent goes on after you sign in again.`;
}

// timesHere writes the times in a line of Agenity as the person's clock shows them.
export const timesHere = (line) => line.replace(/at (\d{4}-\d\d-\d\dT[\d:]+Z)/g, (_, t) => clock(t));

// Which agents have got the message m of Talk and not answered it, and why. halt.answered
// is when an agent answered last.
export function notAnswered(m, sessions) {
  const at = Date.parse(m.created_at);
  const who = {};
  for (const s of sessions) {
    if (!m.delivered?.includes(s.name) || !agentHalt(s) || Date.parse(s.halt.answered) >= at) continue;
    const why = s.halt.kind === 'limit'
      ? `the limit of the ${makerOf(s)} plan is reached, free again ${clock(s.halt.until)}.`
      : s.halt.kind === 'model' ? 'its account does not have the model that it was started on.'
      : s.halt.kind === 'plan' ? `${makerOf(s)} refuses its subscription: it has ended, or a payment is due.`
      : `the ${makerOf(s)} sign-in has ended. Sign in again to get it.`;
    (who[why] ??= []).push(s.name);
  }
  return Object.entries(who).map(([why, names]) => `No answer yet from ${names.join(', ')}: ${why}`);
}

// "at 15:08" where the person is, with the day when that is not today.
export function clock(until) {
  const t = new Date(until);
  const time = t.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  if (t.toDateString() === new Date().toDateString()) return `at ${time}`;
  return `on ${t.toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short' })} at ${time}`;
}
