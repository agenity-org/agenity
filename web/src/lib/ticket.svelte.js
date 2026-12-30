// The ticket whose sheet lies over the page. It stands in the address, /app/?project=shop#/ticket/7, so that
// it can be opened, sent and gone back to (docs/adr/0034, point 8). `agent` is there only for agents without
// a project: each of them can have another repository.
let now = $state.raw(read());
let known = $state.raw(null); // what whoever opens it knows of it already: its title

function read() {
  if (typeof location === 'undefined') return null;
  const number = Number(location.hash.match(/^#\/ticket\/(\d+)$/)?.[1]), of = new URL(location.href).searchParams;
  return number > 0 && of.get('project') ? { project: of.get('project'), number, agent: of.get('agent') ?? '' } : null;
}
if (typeof window !== 'undefined') for (const e of ['popstate', 'hashchange']) window.addEventListener(e, () => { now = read(); });

export const ticket = { get now() { return now; }, get title() { return known && now && known.number === now.number && known.project === now.project ? known.title : ''; } };

/** The address of a ticket. */
export function to({ project, number, agent = '' }) {
  const url = new URL(typeof location === 'undefined' ? 'http://localhost/app/' : location.href);
  url.searchParams.set('project', project);
  if (agent) url.searchParams.set('agent', agent); else url.searchParams.delete('agent');
  url.hash = `/ticket/${number}`;
  return url.pathname + url.search + url.hash;
}

export function openTicket(which, title = '') {
  known = { ...which, title };
  history[now ? 'replaceState' : 'pushState']({ ...history.state, ticket: true }, '', to(which));
  now = read();
}

/** Closes it: the way back leads to where the person was. Its promise says when the address is that one again. */
export async function closeTicket() {
  if (history.state?.ticket) {
    now = null;
    const there = new Promise((done) => window.addEventListener('popstate', done, { once: true }));
    history.back();
    return there;
  }
  const url = new URL(location.href);
  url.hash = '';
  for (const name of ['project', 'agent']) url.searchParams.delete(name);
  history.replaceState(history.state, '', url.pathname + url.search);
  now = null;
}
