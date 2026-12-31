import { makerOf } from './signIn.js';
import w from '../words/works.js';

// Why an agent does not answer (GET /api/v1/sessions, halt): the sign-in to its subscription has
// ended, the plan's limit is reached, or its account does not have its model. '' for every other agent. One that waits for a
// sign-in to start has a halt, too.
export function agentHalt(s) {
  if (!s?.halt || s.exited || s.live === false && !s.coming_back || s.unknown) return '';
  return s.halt.kind === 'limit' ? w.halt.limit(clock(s.halt.until)) : w.halt[s.halt.kind] ?? w.halt.signIn;
}

// What that means for the person who looks at the agent.
export function haltAdvice(s) {
  if (!agentHalt(s)) return '';
  if (s.halt.kind === 'model') return w.advice.model(s.stat_sheet?.model_tier ?? '');
  if (s.halt.kind === 'plan') return w.advice.plan(makerOf(s));
  return s.halt.kind === 'limit' ? w.advice.limit(agentHalt(s)) : w.advice.signIn(makerOf(s));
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
      ? w.silent.limit(makerOf(s), clock(s.halt.until))
      : s.halt.kind === 'model' ? w.silent.model : s.halt.kind === 'plan' ? w.silent.plan(makerOf(s)) : w.silent.signIn(makerOf(s));
    (who[why] ??= []).push(s.name);
  }
  return Object.entries(who).map(([why, names]) => w.silent.from(names, why));
}

// "at 15:08" where the person is, with the day when that is not today.
export function clock(until) {
  const t = new Date(until);
  const time = t.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  if (t.toDateString() === new Date().toDateString()) return w.at(time);
  return w.onAt(t.toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short' }), time);
}
