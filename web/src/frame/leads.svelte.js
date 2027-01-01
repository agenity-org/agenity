// What leads to a conversation, and what a link in a message leads to. Any view calls it over `page` (lib/chats.svelte.js).
import { aloud } from '../lib/aloud.svelte.js';
import { choose, itself, loadChats, page } from '../lib/chats.svelte.js';
import { go, here, to } from '../lib/here.svelte.js';
import { live, onConnect } from '../lib/live.svelte.js';
import { size } from '../lib/size.svelte.js';
import { want } from '../lib/work.svelte.js';
import { choose as chooseProject } from '../lib/project.svelte.js';
import { newWork, showTicket } from './does.svelte.js';

const KEY = 'ws-beside';
let opened = $state((() => { try { return sessionStorage.getItem(KEY) === '1'; } catch { return false; } })());
function keep(is) { opened = is; try { if (is) sessionStorage.setItem(KEY, '1'); else sessionStorage.removeItem(KEY); } catch {} }

// Agents has the conversation in its middle, and the arrangements of panes need the width.
const room = () => size.talk && !['agents', 'watch'].includes(here.under.place);
/** The conversation stands beside the page, once the person has begun one there and until they close it. While there is nobody the page itself asks what to do. */
export const beside = () => opened && room() && !(live.none && !itself());
export const closeTalk = () => keep(false);

/** Shows the conversation with this agent: beside the place where one is, or in place of it. */
export function showTalk(name) {
  choose(name);
  if (room()) keep(true);
  else go(to('agents', 'chat', name));
}

/** Once, when the page begins. */
export function leads() {
  // Without a name there is nobody to speak with yet.
  page.showsChat = (name) => { if (!name) { newWork(); return; } showTalk(name); aloud.opens(name); };
  page.turnsTo = (name) => { choose(name); if (here.place === 'agents' && here.tab === 'chat') go(to('agents', 'chat', name)); };
  page.showsWork = (work) => {
    const project = live.sessions.find((s) => s.name === work.agent)?.team || 'default';
    if (work.ticket) { showTicket(project, work.ticket, { agent: project === 'default' ? work.agent : '' }); return; }
    want(work);
    go(to('agents', 'results', work.agent));
  };
  // What the agents wrote each other, about a ticket when one is named.
  page.showsRoom = (project, ticket) => {
    go(to('agents', 'room', ticket ? String(ticket.num) : ''));
    if (here.project !== project) chooseProject(project, { replace: true });
  };
  // The person asked Agenity for somebody else: where its chat is in front of them, theirs opens.
  // A live conversation goes on with them, whatever is in front of the person.
  onConnect(async (e) => {
    let whom = '';
    try { whom = JSON.parse(e.data).meta?.agent; } catch {}
    if (!whom || !itself()) return;
    const now = itself().name, speaks = aloud.live && aloud.agent === now;
    const shows = aloud.boxes.some((b) => b.name === now) && document.visibilityState === 'visible';
    if (!speaks && !shows) return;
    if (speaks) aloud.goesTo(whom);
    if (shows) { await loadChats(); showTalk(whom); }
  });
}
