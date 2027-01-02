// What a person does with an agent or a team, wherever it stands on the page: the menu of it, the question before something that cannot be taken
// back, and the sheets. Any view calls it here; Dialogs.svelte shows it once for the whole page.
import { tick } from 'svelte';
import { calledOf, page } from '../lib/chats.svelte.js';
import { askOnto, canContinue } from '../lib/continue.svelte.js';
import { crewOf } from '../lib/crew.svelte.js';
import { go, here, open, plain, to } from '../lib/here.svelte.js';
import { inOneLine } from '../lib/home.svelte.js';
import { ITSELF, askModel, isItself, seenItself } from '../lib/itself.svelte.js';
import { callAgent, doing, done, keyboardTo, lifecycle, question } from '../lib/lifecycle.js';
import { live, needsNewLink, refresh, signOut } from '../lib/live.svelte.js';
import { isPast } from '../lib/moment.svelte.js';
import { choose as chooseProject } from '../lib/project.svelte.js';
import { flash } from '../lib/says.svelte.js';
import { openTicket, to as ticketAt } from '../lib/ticket.svelte.js';
import { want } from '../lib/work.svelte.js';
import { notArrived } from '../lib/written.svelte.js';
import { w } from '../words/index.js';

const a = w.agent;

let menu = $state.raw(null); // { label, x, y, items }
let asking = $state.raw(null); // { title, text, yes, danger?, onyes }: a question that stands open
let agent = $state.raw(null); // whose settings are open
let team = $state.raw(null); // { team, asksDelete }
let addTo = $state(''); // the team that gets one more agent
let others = $state(false); // the projects with other people

/** What is open now, for Dialogs.svelte. */
export const does = {
  get menu() { return menu; }, get asking() { return asking; }, get agent() { return agent; }, get team() { return team; }, get addTo() { return addTo; }, get others() { return others; },
};
/** Opens or closes the projects on which other people work too. */
export function withOthers(is = true) { others = is; }
export function closeAll() { menu = asking = agent = team = null; addTo = ''; }
export const closeMenu = () => { menu = null; };
export const closeAsking = () => { asking = null; };
/** A menu where it was asked for: showMenu('ann', x, y, [{ label, onpick }]). */
export function showMenu(label, x, y, items) { menu = { label, x, y, items }; }

/** The screen of an agent. */
export const showAgent = (name) => go(to('agents', 'terminal', name));
export const newWork = () => open(to('new'));
/** A ticket: its sheet lies over where one is. It says only what is now, so at an earlier moment the board of that moment shows the card. */
export function showTicket(project, number, { title = '', agent = '' } = {}) {
  if (!isPast()) { openTicket({ project, number, agent }, title); return; }
  want({ ticket: number });
  go(to('board'));
  if (here.project !== project && project !== 'default') chooseProject(project, { replace: true });
}

/** What a link to a ticket needs. That of an agent without a project is in the repository of this agent; null where nobody knows whose it is. */
export function ticketLink({ number, title = '' }, team, agent = '') {
  if (!team && !agent) return null;
  const project = team || 'default', of = team ? '' : agent;
  return { href: ticketAt({ project, number, agent: of }), onclick: (e) => { if (!plain(e)) return; e.preventDefault(); showTicket(project, number, { title, agent: of }); } };
}

/** Signs out. Who came in with a link hears before that they need another one, and who wrote something that has not arrived that it goes too. The next person here begins at Home, and not at what the last one asked. */
export function leave() {
  const out = async () => { asking = null; go(to('home'), { replace: true }); const no = await signOut(); if (no) flash(no); };
  const { loses, ...asks } = w.people.leaves, waits = notArrived();
  if (needsNewLink() || waits) asking = { ...asks, text: [waits && loses(waits), needsNewLink() && asks.text].filter(Boolean).join(' '), onyes: out }; else out();
}

export function agentSettings(name) {
  const s = live.sessions.find((x) => x.name === name);
  if (!s) { flash(a.gone(name)); return; }
  closeAll();
  agent = s;
}
export function teamSettings(name, asksDelete = false) {
  closeAll();
  team = { team: live.teams.find((x) => (x.name || x) === name) || { name, topology: 'hub' }, asksDelete };
}
export function addAgent(teamName) { closeAll(); addTo = teamName || 'default'; }
/** One more agent is started, or the sheet was closed without one. A phone shows it at once. */
export function added(name = '') { addTo = ''; refresh(); if (name && matchMedia('(max-width: 719px)').matches) showAgent(name); }

async function lifecycleOf(name, kind, anyway = false) {
  await tick(); // the menu or the question is gone, and what lies under it can have the keyboard
  if (kind !== 'stop' && kind !== 'delete') keyboardTo(name);
  const called = calledOf(name, true);
  flash(doing(kind, called), { stays: true });
  const ask = (q) => { asking = { ...q, onyes: () => { asking = null; lifecycleOf(name, kind, q.anyway); } }; };
  flash((await callAgent(name, kind, { anyway, ask, called })) || done(kind, called));
  refresh();
}

/** What can be done with an agent, the same everywhere (lib/lifecycle.js). */
export function agentMenu(name, x, y) {
  if (isItself(name)) { // It cannot be stopped or deleted here: the person would have nobody to speak with.
    showMenu(name, x, y, [
      { label: a.openTerminal, onpick: () => showAgent(ITSELF) },
      { label: a.openChat, onpick: () => page.showsChat(ITSELF) },
      { label: a.changeModel, onpick: () => askModel() },
      { label: a.again, disabled: seenItself()?.paid, onpick: () => lifecycleOf(ITSELF, 'restart') },
    ]);
    return;
  }
  const s = live.sessions.find((one) => one.name === name), on = crewOf(name)?.ticket;
  const pick = (kind) => {
    const q = question(kind, s, calledOf(name, true));
    if (q) asking = { ...q, onyes: () => { asking = null; lifecycleOf(name, kind); } };
    else lifecycleOf(name, kind);
  };
  showMenu(name, x, y, [
    ...(here.under.place === 'watch' || (here.tab === 'terminal' && here.under.part === name) ? [] : [{ label: w.frame.watch, onpick: () => showAgent(name) }]), // there its terminal is in front already
    { label: a.goOnWith, disabled: !canContinue(s), onpick: () => askOnto(name) },
    ...(on ? [{ label: inOneLine(`${w.home.ticket(on.number)} ${on.title}`, 40), onpick: () => showTicket(s?.team || 'default', on.number, { title: on.title, agent: s?.team ? '' : name }) }] : []),
    ...lifecycle(s).map((it) => ({ ...it, onpick: () => pick(it.kind) })),
    { label: a.settings, onpick: () => agentSettings(name) },
    ...(s?.team ? [{ label: a.teamSettings, onpick: () => teamSettings(s.team) }] : []),
  ]);
}
export function teamMenu(name, x, y) {
  showMenu(name, x, y, [
    { label: a.addAgent, onpick: () => addAgent(name) },
    { label: a.teamSettings, onpick: () => teamSettings(name) },
    ...(name !== 'default' && live.teams.some((t) => (t.name || t) === name) ? [{ label: a.deleteTeam, danger: true, onpick: () => teamSettings(name, true) }] : []),
  ]);
}
/** Under a button, or where the pointer was. */
export function menuAt(e, show, name) {
  e.preventDefault(); e.stopPropagation();
  if (e.type === 'contextmenu') { show(name, e.clientX, e.clientY); return; }
  const r = e.currentTarget.getBoundingClientRect();
  show(name, r.left, r.bottom);
}
