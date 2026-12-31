// What each agent is for in its project, and the ticket that it is on (GET /api/v1/crew). It is asked while something on the page shows it.
import { onNews } from './chats.svelte.js';
import { onTicketNews } from './home.svelte.js';

const REST = 3000; // an agent at work is news many times a second
let all = $state.raw({}), boxes = $state.raw(null);
let shows = 0, quiet = [], timer = 0, last = 0;

/** { roles, ticket, team, tries } of an agent, undefined before the first answer. tries: the commands that a box runs for it. */
export const crewOf = (name) => all[name];
/** The same commands for one ticket of a project. */
export const triesAt = (team, number) => Object.values(all).flatMap((a) => (a.team === team && a.tries ? a.tries.filter((t) => t.ticket === number) : []));
/** { checks, runs, wait, why, help }: how full the boxes are, null when nobody waits for one. */
export const fullBoxes = () => boxes;

async function read() {
  timer = 0; last = Date.now();
  const r = await fetch('/api/v1/crew').catch(() => null);
  const got = r?.ok ? await r.json().catch(() => null) : null;
  if (got?.agents) { all = Object.fromEntries(got.agents.map((a) => [a.name, a])); boxes = got.boxes ?? null; } // without an answer what was known stays
}
function soon() { timer ||= setTimeout(read, Math.max(0, last + REST - Date.now())); }

/** Keeps it up to date until the returned function is called. */
export function followCrew() {
  if (shows++ === 0) { quiet = [onNews(soon), onTicketNews(soon)]; soon(); }
  return () => {
    if (--shows) return;
    for (const end of quiet) end();
    clearTimeout(timer); timer = 0;
  };
}
