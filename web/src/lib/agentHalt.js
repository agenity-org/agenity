// Why an agent does not answer (GET /api/v1/sessions, halt): its sign-in to Claude has
// ended, or the plan's limit is reached. '' for every other agent. One that waits for a
// sign-in to start has a halt, too.
export function agentHalt(s) {
  if (!s?.halt || s.exited || s.live === false && !s.coming_back || s.unknown) return '';
  return s.halt.kind === 'limit' ? `Limit reached, free again ${clock(s.halt.until)}` : 'Sign-in ended';
}

// What that means for the person who looks at the agent.
export function haltAdvice(s) {
  if (!agentHalt(s)) return '';
  return s.halt.kind === 'limit'
    ? `${agentHalt(s)}. The agent goes on by itself then.`
    : 'Its Claude sign-in has ended. The agent goes on after you sign in again.';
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
      ? `the limit of the Claude plan is reached, free again ${clock(s.halt.until)}.`
      : 'the Claude sign-in has ended. Sign in again to get it.';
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
