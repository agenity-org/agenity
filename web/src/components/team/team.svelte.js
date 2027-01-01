// What the page Team knows (docs/adr/0069): how the person wants to see who works, the last steps of everybody at work, all steps of the one that is
// open, and the automations with their runs. The daemon counts and shortens; nothing is counted here.
import { chatOf } from '../../lib/chats.svelte.js';
import { isStopped } from '../../lib/lifecycle.js';
import { onBack } from '../../lib/line.svelte.js';
import { live } from '../../lib/live.svelte.js';
import { byProject } from '../../lib/project.svelte.js';
import { ask } from '../../lib/setup.js';

// ---- how they are shown ----
const KEY = 'ws-team-shows', HOWS = ['steps', 'terminals', 'list'];
let how = $state((() => { try { const was = localStorage.getItem(KEY); return HOWS.includes(was) ? was : 'steps'; } catch { return 'steps'; } })());
export const shows = {
  get how() { return how; },
  set how(is) { how = is; try { localStorage.setItem(KEY, is); } catch { /* it holds until the page is loaded again */ } },
};

// ---- steps, as they are done ----
/** Follows the steps of all at work, or with `agent` those of one. `steps` gets { id, name, team, rev, steps }, `gone` an ID, and `again` is called when
 *  the stream has begun anew: something can be missing then. A gate that refuses is not asked: in an effect it begins again when it lets in.
 *  Returns what ends it. */
export function followSteps({ team = '', agent = '' }, { steps, gone = () => {}, again = () => {} }) {
  let stream, late, tries = 0, ends = false, was = false;
  const token = (() => { try { return localStorage.getItem('chepherd-token') || ''; } catch { return ''; } })();
  const asks = new URLSearchParams({ ...(team && { team }), ...(agent && { agent }), ...(token && { token }) });
  const read = (e) => { try { return JSON.parse(e.data); } catch { return null; } };
  function begin() {
    clearTimeout(late);
    stream?.close();
    if (live.refused || live.closed || live.needLogin || ends) return;
    stream = new EventSource(`/api/v1/steps/stream${asks.size ? `?${asks}` : ''}`);
    stream.onopen = () => { tries = 0; if (was) again(); was = true; };
    stream.addEventListener('steps', (e) => { const got = read(e); if (got) steps(got); });
    stream.addEventListener('gone', (e) => { const got = read(e); if (got) gone(got.id); });
    stream.onerror = () => { stream.close(); clearTimeout(late); late = setTimeout(begin, Math.min(60_000, 2000 * 2 ** tries++)); };
  }
  begin();
  const quiet = onBack(begin);
  return () => { ends = true; quiet(); clearTimeout(late); stream?.close(); };
}

let last = $state.raw({}); // by the ID of an agent: { steps, by, account_of, program_name }
export const lastOf = (id) => last[id];
/** Keeps the last steps of all at work up to date until the returned function is called. */
export function followAll() {
  let news = {}, frame = 0; // several come at once: the page draws them together
  const put = () => { frame = 0; const next = { ...last, ...news }; for (const [id, of] of Object.entries(news)) if (!of) delete next[id]; last = next; news = {}; };
  const soon = (id, of) => { news[id] = of; frame ||= requestAnimationFrame(put); };
  const end = followSteps({}, { steps: (got) => soon(got.id, got), gone: (id) => soon(id, null) });
  return () => { end(); cancelAnimationFrame(frame); };
}
/** All steps with those that have changed since. */
export function withNews(all, news) {
  const by = new Map(all.map((s) => [s.n, s]));
  for (const s of news) by.set(s.n, s);
  return [...by.values()].sort((a, b) => a.n - b.n);
}

/** Who there is in a project, '' for all of them: { all, run } of the agents, `runs` = [{ run, of }] of what comes by itself, and how many work now:
 *  `count`, undefined while nobody knows. Agents stay where they are while they work: by project, its lead first, then by name.
 *  Without a line they are as they were told last: how old that is says the page once, for all of it. */
export function whoRuns(project = '') {
  const all = live.sessions.filter((s) => !project || (s.team || 'default') === project)
    .sort((a, b) => byProject(a.team || '', b.team || '') || !!chatOf(b.name)?.lead - !!chatOf(a.name)?.lead || (a.name || '').localeCompare(b.name || ''));
  const run = all.filter((s) => !s.exited && !isStopped(s)), runs = (automations.all ?? []).flatMap((of) => (of.runs ?? []).filter(isAtWork).map((one) => ({ run: one, of })));
  return { all, run, runs, count: live.known ? run.length + runs.length : undefined };
}

/** The agent of the page that has this ID. */
export const agentOf = (id) => live.sessions.find((s) => idOf(s) === id);
export const idOf = (s) => s?.agent_id || s?.id || '';

// ---- automations ----
const REST = 30_000, BUSY = 5000;
let all = $state.raw(null), choices = $state.raw(null), trouble = $state('');
let shown = 0, timer = 0, quiet = null, turn = 0, team = '';
export const automations = {
  /** null before the first answer. */
  get all() { return all; }, get choices() { return choices; }, get trouble() { return trouble; },
  one: (id) => all?.find((a) => a.id === id),
  /** The run with this ID, and whose it is. */
  run(id) { for (const a of all ?? []) { const run = a.runs?.find((r) => r.id === id); if (run) return { run, of: a }; } return null; },
};
/** In which tab one stands: 'kagent' for an agent of others, whatever starts it. */
export const tabOf = (a) => (a.on?.agent ? 'kagent' : a.when?.clock ? 'scheduled' : 'events');
export const isAtWork = (run) => ['runs', 'said'].includes(run?.state);

export async function readAutomations() {
  clearTimeout(timer);
  const mine = ++turn;
  try {
    const got = await ask(`/automations${team ? `?team=${encodeURIComponent(team)}` : ''}`);
    if (mine === turn) { all = got.automations ?? []; choices = got.choices ?? null; trouble = ''; }
  } catch (why) { if (mine === turn) trouble = why.message; }
  if (shown && mine === turn) timer = setTimeout(() => (document.hidden ? later() : readAutomations()), all?.some((a) => a.runs?.some(isAtWork)) ? BUSY : REST);
}
function later() { timer = setTimeout(() => (document.hidden ? later() : readAutomations()), BUSY); }
/** Keeps those of a project, '' for all of them, up to date until the returned function is called. */
export function followAutomations(project = '') {
  if (project !== team) { team = project; all = null; trouble = ''; }
  if (shown++ === 0) quiet = onBack(readAutomations);
  readAutomations();
  return () => { if (--shown) return; clearTimeout(timer); quiet(); };
}
/** Does something with one, and shows how it is after that. It throws the words of the daemon. */
export async function tells(id, what, method = 'POST', body = undefined) {
  const got = await ask(`/automations${id ? `/${encodeURIComponent(id)}` : ''}${what ? `/${what}` : ''}`, method, body);
  turn++; // an answer that is on its way is from before
  const one = got.automation ?? got;
  if (method === 'DELETE') all = (all ?? []).filter((a) => a.id !== id);
  else if (one.id) all = all?.some((a) => a.id === one.id) ? all.map((a) => (a.id === one.id ? one : a)) : [...(all ?? []), one];
  if (shown) { clearTimeout(timer); timer = setTimeout(readAutomations, BUSY); }
  return got;
}
