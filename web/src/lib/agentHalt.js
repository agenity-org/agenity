// Why an agent that runs does not answer (GET /api/v1/sessions, halt): its sign-in to
// Claude has ended, or the plan's limit is reached. '' for every other agent.
export function agentHalt(s) {
  if (!s?.halt || s.exited || s.paused || s.live === false || s.unknown) return '';
  return s.halt.kind === 'limit' ? `Limit reached, free again ${clock(s.halt.until)}` : 'Sign-in ended';
}

// What that means for the person who looks at the agent.
export function haltAdvice(s) {
  if (!agentHalt(s)) return '';
  return s.halt.kind === 'limit'
    ? `${agentHalt(s)}. The agent goes on by itself then.`
    : 'Its Claude sign-in has ended. The agent goes on after you connect again.';
}

// Which agents have got the message m of Talk and not answered it, and why. halt.answered
// is when an agent answered last.
export function notAnswered(m, sessions) {
  const at = Date.parse(m.created_at);
  return sessions
    .filter((s) => m.delivered?.includes(s.name) && agentHalt(s) && !(Date.parse(s.halt.answered) >= at))
    .map((s) => s.halt.kind === 'limit'
      ? `${s.name} has not answered: the limit of the Claude plan is reached. It goes on by itself ${clock(s.halt.until)}.`
      : `${s.name} has not answered: the Claude sign-in has ended. It answers after you connect again.`);
}

// "at 15:08" where the person is, with the day when that is not today.
function clock(until) {
  const t = new Date(until);
  const time = t.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  if (t.toDateString() === new Date().toDateString()) return `at ${time}`;
  return `on ${t.toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short' })} at ${time}`;
}
