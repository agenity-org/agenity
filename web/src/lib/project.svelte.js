// The project that the page is about. The address says it (here.svelte.js); where it says none, it is the one this browser had last, else the first one.
import { chooseProject, here } from './here.svelte.js';
import { projectsOf } from './home.svelte.js';
import { live } from './live.svelte.js';
import { w } from '../words/index.js';

const KEY = 'ws-project';

const all = $derived(projectsOf(live.sessions));
let last = $state((() => { try { return localStorage.getItem(KEY) || ''; } catch { return ''; } })());
const now = $derived(all.includes(here.project) ? here.project : all.includes(last) ? last : all[0] || '');

export const project = {
  get all() { return all; },
  /** '' while there is none. */
  get now() { return now; },
  /** Its lead, else the first of its agents with a repository. Without a project, whoever has one. */
  get first() { const its = live.sessions.filter((s) => (s.repo_url || s.github_url) && (!now || s.team === now)); return its.find((s) => s.plan) || its[0]; },
};

export const projectName = w.home.called;

/** The order of projects in a list: the one that the page is about, the others by name, and last who is in none. */
export const byProject = (a, b) => turn(a) - turn(b) || a.localeCompare(b);
const turn = (name) => (!name || name === 'default' ? 2 : name === now ? 0 : 1);

/** Another one, on the place where one is. */
export function choose(name, how) {
  last = name || last;
  try { localStorage.setItem(KEY, last); } catch {}
  chooseProject(name, how);
}
