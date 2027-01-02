// What an agent is and how it stands, in the few words of a list.
import { agentHalt, restOf, whyTheyRest } from './agentHalt.js';
import { calledOf, chatOf, modelOf, needsYou } from './chats.svelte.js';
import { stepOf } from './continue.svelte.js';
import { crewOf } from './crew.svelte.js';
import { isItself } from './itself.svelte.js';
import { atWork, isStopped } from './lifecycle.js';
import { makerOf } from './signIn.js';
import { w } from '../words/index.js';

/** An agent as Face wants it. */
export const faceOf = (s) => ({ name: s.name, team: s.team, lead: !!chatOf(s.name)?.lead, itself: isItself(s.name) });
/** What it is for in its project, in the words of "Who does what": "Frontend Developer". "" when it has no role. */
export function forWhat(s, most = 9) {
  const roles = crewOf(s.name)?.roles ?? (chatOf(s.name)?.lead ? [w.frame.lead] : []);
  return roles.length > most ? w.frame.andMore(roles.slice(0, most).join(', '), roles.length - most) : roles.join(', ');
}
/** What it is, beside its name: "Frontend Developer · Opus 5.6". Who is called what it is needs it no second time. */
export const isWhat = (s) => [calledOf(s.name) !== s.name ? '' : forWhat(s, 2), modelOf(s)].filter(Boolean).join(' · ') || w.frame.helper;
/** The place of an agent that runs on another computer. The daemon names it. */
export const placeOf = (s) => s?.far?.place ?? s?.where ?? '';

/** One word for how it stands: live, stopped, halted, offline, exited, or unknown while the daemon does not answer. */
export function statusLabel(s) {
  if (!s) return '';
  if (s.itself) return { off: 'halted', starts: 'offline' }[s.state] ?? 'live';
  if (s.exited) return 'exited';
  if (isStopped(s)) return 'stopped';
  if (agentHalt(s)) return 'halted';
  if (s.live === false) return 'offline';
  if (s.unknown) return 'unknown';
  return 'live';
}

/** What it does now, in words of `w` (words/frame.js), whether something holds it up, and whether the person has to do something about it. */
export function doesNow(s, w) {
  const rest = restOf(s), halt = rest ? whyTheyRest([rest], calledOf) : agentHalt(s);
  if (halt) return { says: halt, halts: true, needs: needsYou(s) };
  if (s.far?.state === 'sign_in' && !s.exited) return { says: w.signInThere(makerOf(s)), halts: true, needs: needsYou(s) };
  if (stepOf(s)) return { says: stepOf(s) };
  const is = statusLabel(s);
  if (is !== 'live') return { says: { exited: w.ended, stopped: w.stopped, offline: w.offline, unknown: w.unknown }[is] };
  if (atWork(s)) return { says: w.works, works: true };
  const m = Math.floor((s.idle_seconds ?? 0) / 60);
  return { says: m < 1 ? w.still : w.idle(m < 60 ? w.minutes(m) : m < 1440 ? w.hours(Math.floor(m / 60)) : w.days(Math.floor(m / 1440))) };
}

/** Who works for a lead now, of the conversations `chats`: a lead that waits for them looks idle. */
export const helpersOf = (chat, chats, sessions) => (!chat?.lead ? [] : (chats || []).filter((c) => c !== chat && c.team === chat.team && (c.state === 'works' || atWork(sessions.find((s) => s.name === c.name)))));
