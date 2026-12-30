import { makerOf } from './signIn.js';

// comingBack says in words what an agent waits for that should run and does not
// (GET /api/v1/sessions, coming_back). '' for one that runs.
export function comingBack(s) {
  const c = s?.coming_back;
  if (!c) return '';
  if (s.halt?.kind === 'sign_in') return `The ${makerOf(s)} sign-in has ended. Sign in again, then it starts by itself.`;
  const why = c.reason ? `: ${c.reason}` : '.';
  const next = new Date(c.next_try);
  const when = next > new Date() ? `at ${next.toLocaleTimeString()}` : 'when it is its turn'; // others may start before it
  switch (c.state) {
    case 'queued': return 'It starts when it is its turn.';
    case 'starting': return 'It is starting.';
    case 'waiting': return `It is started again ${when}. Now it does not run${why}`;
    case 'stopped': return c.reason ? `It is stopped${why}` : 'It is stopped. Start it to go on.';
    case 'off': return `It does not run. Agents do not come back by themselves here${why}`;
    default: return `It did not come back${why}`;
  }
}
