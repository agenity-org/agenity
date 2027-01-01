// Who stands on the page Agents (docs/adr/0078): one list for everybody, whatever starts them and wherever they run, and one way to say whom an address means.
import { doesNow, faceOf, forWhat, isWhat, placeOf } from '../../lib/agent.js';
import { byProject, calledOf, chatOf, chats, itselfAlways, runsOn } from '../../lib/chats.svelte.js';
import { crewOf } from '../../lib/crew.svelte.js';
import { isItself } from '../../lib/itself.svelte.js';
import { isStopped } from '../../lib/lifecycle.js';
import { live } from '../../lib/live.svelte.js';
import { w } from '../../words/index.js';
import { agentOf, automations, idOf, isAtWork, tabOf, whoRuns } from '../team/team.svelte.js';
import { startOf } from '../team/times.js';

/** The values of "State" in the filter. Those of OVER have a view of their own: one wants to see what is of this kind, and with whom one speaks is another question. */
export const STATES = ['now', 'stopped', 'scheduled', 'events', 'elsewhere', 'finished'], OVER = ['scheduled', 'events', 'elsewhere', 'finished'];
export const SIGNS = { scheduled: 'calendar', events: 'event', elsewhere: 'plug' };
const isOff = (s) => !!(s.exited || isStopped(s));

/** Whom a name or an ID in an address means: { name, id, kind: 'itself' | 'agent' | 'auto' | 'run', session, of }. An agent that has ended has its ID alone. null for none. */
export function whoIs(key) {
  if (!key) return null;
  if (isItself(key)) return { name: key, id: '', kind: 'itself' };
  const session = live.shown.find((s) => s.name === key) ?? agentOf(key);
  if (session) return { name: session.name, id: idOf(session), kind: 'agent', session };
  const of = automations.one(key);
  if (of) return { name: '', id: key, kind: 'auto', of };
  return chatOf(key) ? { name: key, id: '', kind: 'agent' } : { name: '', id: key, kind: key.startsWith('run-') ? 'run' : 'agent' };
}
/** What can be seen of them: nobody is led to a page with nothing on it. */
export const viewsOf = (who) => (!who ? ['chat', 'terminal'] : who.kind === 'itself' ? ['chat', 'terminal', 'record'] : who.kind === 'auto' ? ['chat', 'terminal', 'steps'] : ['chat', 'terminal', 'steps', 'results', 'record']);

const ticketOf = (name) => { const ticket = crewOf(name)?.ticket; return ticket ? `${w.home.ticket(ticket.number)} ${ticket.title}` : ''; };
const rowOf = (s, whole) => {
  const now = doesNow(s, w.frame), chat = chatOf(s.name);
  return {
    key: s.name, kind: 'agent', name: calledOf(s.name, whole), face: faceOf(s), says: now.needs ? now.says : ticketOf(s.name) || (now.works ? forWhat(s, 2) || now.says : now.says), title: [isWhat(s), placeOf(s), now.says].filter(Boolean).join(' · '),
    tone: now.needs ? 'needs' : now.works ? 'works' : '', off: isOff(s), fresh: chat?.unread ?? 0, menu: s.name,
  };
};
/** The list: Agenity itself, and by project whoever there is in it. `state` leaves only those of one kind. */
export function listOf(project, state) {
  const { all } = whoRuns(project), f = w.frame, above = itselfAlways(), known = new Set(live.sessions.map((s) => s.name));
  const teams = new Map(), into = (team, row) => teams.set(team, [...(teams.get(team) ?? []), row]);
  for (const s of all) into(s.team || 'default', rowOf(s, false));
  // A conversation stays when its agent has gone.
  for (const { of } of byProject(chats())) for (const c of of) if (!known.has(c.name) && (!project || (c.team || 'default') === project)) into(c.team || 'default', { key: c.name, kind: 'agent', name: calledOf(c.name), face: c, says: w.chat.cannot, tone: '', off: true, fresh: c.unread, menu: '' });
  const auto = (automations.all ?? []).map((a) => ({ key: a.id, kind: 'auto', is: tabOf(a), name: a.name, sign: SIGNS[tabOf(a)], says: startOf(a), title: a.does, tone: a.last?.state === 'failed' ? 'needs' : isAtWork(a.last) ? 'works' : '', off: !a.active, fresh: 0 }));
  const fits = (row) => !state || (row.kind === 'auto' ? row.is === state || (state === 'now' && row.tone === 'works') : state === 'now' ? !row.off : state === 'stopped' && row.off);
  return {
    itself: above && !state ? { key: above.name, kind: 'itself', name: calledOf(above.name), face: above, says: above.state === 'off' ? w.chat.cannot : above.state === 'works' ? f.works : f.knowsAll, title: runsOn(above), tone: above.state === 'works' ? 'works' : '', fresh: above.unread } : null,
    teams: [...teams].map(([team, rows]) => ({ team, rows: rows.filter(fits) })).filter((t) => t.rows.length), auto: auto.filter(fits),
    count: all.length,
  };
}
/** How many there are of each state, for the filter. */
export function countsOf(project) {
  const { all, run, runs } = whoRuns(project), of = (tab) => automations.all?.filter((a) => tabOf(a) === tab).length;
  return { now: run.length + runs.length, stopped: all.length - run.length, scheduled: of('scheduled'), events: of('events'), elsewhere: of('elsewhere') };
}
