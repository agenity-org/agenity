import { makerOf } from './signIn.js';
import words from '../words/works.js';

const w = words.back;

// comingBack says in words what an agent waits for that should run and does not
// (GET /api/v1/sessions, coming_back). '' for one that runs.
export function comingBack(s) {
  const c = s?.coming_back;
  if (!c) return '';
  if (s.halt?.kind === 'sign_in') return w.signIn(makerOf(s));
  const next = new Date(c.next_try);
  const when = next > new Date() ? w.atTime(next.toLocaleTimeString()) : w.itsTurn; // others may start before it
  switch (c.state) {
    case 'queued': return w.queued;
    case 'starting': return w.starting;
    case 'waiting': return w.waiting(when, c.reason);
    case 'stopped': return w.stopped(c.reason);
    case 'off': return w.off(c.reason);
    default: return w.not(c.reason);
  }
}
