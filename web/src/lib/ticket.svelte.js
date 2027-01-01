// The ticket whose sheet lies over the page. It stands in the address, /app/?project=shop#/ticket/7, so that
// it can be opened, sent and gone back to (docs/adr/0034, point 8), also at one step of its way: #/ticket/7/safe. `agent` is there only for agents without
// a project: each of them can have another repository. Where one is says lib/here.svelte.js.
import { away, here, open } from './here.svelte.js';
import { backToNow, isPast } from './moment.svelte.js';

let known = $state.raw(null); // what whoever opens it knows of it already: its title

const now = $derived(here.place === 'ticket' && here.of && Number(here.what) > 0 ? { project: here.of, number: Number(here.what), agent: here.agent, step: here.part } : null);

export const ticket = { get now() { return now; }, get title() { return known && now && known.number === now.number && known.project === now.project ? known.title : ''; } };

/** The address of a ticket. Its sheet says what is now, so there is no earlier moment in it. */
export function to({ project, number, agent = '', step = '' }) {
  const url = new URL(typeof location === 'undefined' ? 'http://localhost/app/' : location.href);
  url.searchParams.set('project', project);
  if (agent) url.searchParams.set('agent', agent); else url.searchParams.delete('agent');
  url.searchParams.delete('at');
  url.hash = `/ticket/${number}${step && `/${step}`}`;
  return url.pathname + url.search + url.hash;
}

export function openTicket(which, title = '', step = '') {
  known = { ...which, title };
  open(to({ ...which, step }), { replace: here.place === 'ticket' });
  if (isPast()) backToNow(); // the way back leads to that moment again
}

/** Closes it: the way back leads to where the person was. Its promise says when the address is that one again. */
export const closeTicket = () => away();
