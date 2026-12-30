// The project that the page is about. The address says it (here.svelte.js); where it says none, it is the one this browser had last, else the first one.
import { chooseProject, here } from './here.svelte.js';
import { projectsOf } from './home.svelte.js';
import { live } from './live.svelte.js';

const KEY = 'ws-project';

const all = $derived(projectsOf(live.sessions));
let last = $state((() => { try { return localStorage.getItem(KEY) || ''; } catch { return ''; } })());
const now = $derived(all.includes(here.project) ? here.project : all.includes(last) ? last : all[0] || '');

export const project = {
  get all() { return all; },
  /** '' while there is none. */
  get now() { return now; },
  /** Its lead, else the first of its agents with a repository. */
  get first() { return live.sessions.find((s) => s.team === now && s.plan && s.repo_url) || live.sessions.find((s) => s.team === now && s.repo_url); },
};

/** Another one, on the place where one is. */
export function choose(name, how) {
  last = name || last;
  try { localStorage.setItem(KEY, last); } catch {}
  chooseProject(name, how);
}
