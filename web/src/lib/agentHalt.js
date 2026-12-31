import { makerOf } from './signIn.js';
import state from '../words/state.js';
import w from '../words/works.js';

/** Why an agent cannot go on now, as the daemon says it (internal/runtimehttp/alone.go): the same for Home, Team, State and its
 *  conversation. null while it can, or while nobody knows. */
export const restOf = (s) => (s?.rest && !s.exited && !s.unknown && !s.continues ? { ...s.rest, who: s.name } : null);

/** Those who rest for the same reason stand in one sentence, in the order in which they come. */
export function restsTogether(all) {
  const by = new Map();
  for (const r of all) { const why = [r.why, r.halt, r.of, r.until].join('|'); by.set(why, [...(by.get(why) ?? []), r]); }
  return [...by.values()];
}

/** That sentence. `called` is what a person calls an agent: (its name, its project). */
export function whyTheyRest(all, called, now = Date.now()) {
  const [{ why, halt, of, most, until, team }] = all;
  return state.why({ why, halt, most, who: state.several(all.map((r) => called(r.who, r.team))), n: all.length, of: halt === 'money' ? called(of, team) : of, until: until ? +new Date(until) : 0 }, now);
}

// Why an agent does not answer (GET /api/v1/sessions, halt): the sign-in to its subscription has
// ended, the plan's limit is reached, or its account does not have its model. '' for every other agent. One that waits for a
// sign-in to start has a halt, too.
export function agentHalt(s) {
  if (!s?.halt || s.exited || s.live === false && !s.coming_back || s.unknown) return '';
  return ['limit', 'day'].includes(s.halt.kind) ? w.halt[s.halt.kind](clock(s.halt.until)) : w.halt[s.halt.kind] ?? w.halt.signIn;
}

// What that means for the person who looks at the agent.
export function haltAdvice(s, called = (name) => name) {
  const rest = restOf(s);
  if (rest && (rest.why === 'rests' || rest.halt === 'money')) return whyTheyRest([rest], called);
  if (!agentHalt(s)) return '';
  if (s.halt.kind === 'model') return w.advice.model(s.model_name ?? '');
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
      : s.halt.kind === 'day' ? w.silent.day(s.halt.of, clock(s.halt.until)) : s.halt.kind === 'money' ? w.silent.money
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
